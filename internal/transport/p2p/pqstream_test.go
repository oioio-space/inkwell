package p2p

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"errors"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	"github.com/libp2p/go-libp2p/p2p/security/noise"
	libp2ptls "github.com/libp2p/go-libp2p/p2p/security/tls"
	"github.com/libp2p/go-libp2p/p2p/transport/tcp"
	ma "github.com/multiformats/go-multiaddr"
	mss "github.com/multiformats/go-multistream"

	"github.com/oioio-space/inkwell/internal/transport"
)

// secured is one link a node's stream security accepted: the peer and its TLS state.
type secured struct {
	peer peer.ID
	cs   tls.ConnectionState
}

// securedHook returns an Options.onSecured hook and the channel its links arrive on.
func securedHook() (func(peer.ID, tls.ConnectionState), <-chan secured) {
	ch := make(chan secured, 16)
	return func(p peer.ID, cs tls.ConnectionState) {
		select {
		case ch <- secured{p, cs}:
		default:
		}
	}, ch
}

// awaitSecured returns the TLS state of the first link to p that the hook reports.
func awaitSecured(t *testing.T, ch <-chan secured, p peer.ID) tls.ConnectionState {
	t.Helper()
	timeout := time.After(wait)
	for {
		select {
		case s := <-ch:
			if s.peer == p {
				return s.cs
			}
		case <-timeout:
			t.Fatalf("no stream link to %s secured within %v", p, wait)
			return tls.ConnectionState{}
		}
	}
}

// loopbackTCP returns n's first 127.0.0.1 TCP address, or "".
func loopbackTCP(n *Node) string {
	for _, a := range n.Addrs() {
		if strings.HasPrefix(a, "/ip4/127.0.0.1/tcp/") {
			return a
		}
	}
	return ""
}

// connVia returns the security protocol and remote address of n's first connection to p that matches use, waiting
// for one.
func connVia(t *testing.T, n *Node, p peer.ID, use func(ma.Multiaddr) bool) network.ConnectionState {
	t.Helper()
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		for _, c := range n.h.Network().ConnsToPeer(p) {
			if use(c.RemoteMultiaddr()) {
				return c.ConnState()
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no matching connection from %s to %s within %v", n.Local(), p, wait)
	return network.ConnectionState{}
}

func isTCP(a ma.Multiaddr) bool {
	_, err := a.ValueForProtocol(ma.P_TCP)
	return err == nil && !isCircuit(a)
}

// startTestRelay runs RunRelay on loopback with listen until the test ends and returns its addresses.
func startTestRelay(t *testing.T, listen []string, refuse func(peer.ID, error)) []string {
	t.Helper()
	ready := make(chan []string, 1)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	o := RelayOptions{Listen: listen, OnReady: func(addrs []string) { ready <- addrs }, onRefused: refuse}
	go func() { done <- RunRelay(ctx, ed25519.NewKeyFromSeed(append(make([]byte, 31), 100)), o) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("RunRelay returned %v after cancel, want nil", err)
		}
	})
	select {
	case addrs := <-ready:
		return addrs
	case err := <-done:
		t.Fatalf("RunRelay: %v", err)
	case <-time.After(wait):
		t.Fatal("RunRelay not ready")
	}
	return nil
}

// TestTCPLinkIsTLSHybrid (T4, spec §1.4.3): two real nodes on loopback TCP secure their link with libp2p TLS 1.3, and
// its keys come from X25519MLKEM768.
func TestTCPLinkIsTLSHybrid(t *testing.T) {
	onA, securedA := securedHook()
	onB, securedB := securedHook()
	refuse, refused := refusals()
	a := loopbackNode(t, 1, Options{onSecured: onA, onRefused: refuse})
	b := loopbackNode(t, 2, Options{onSecured: onB, onRefused: refuse})
	if err := a.Connect(t.Context(), b.Local(), []string{loopbackTCP(b)}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	for _, side := range []struct {
		name string
		ch   <-chan secured
		peer peer.ID
	}{{"a→b", securedA, b.h.ID()}, {"b→a", securedB, a.h.ID()}} {
		cs := awaitSecured(t, side.ch, side.peer)
		if cs.CurveID != tls.X25519MLKEM768 || cs.Version != tls.VersionTLS13 || cs.DidResume {
			t.Errorf("TCP link %s: group %v, version %x, resumed %t; want a full X25519MLKEM768 TLS 1.3 handshake",
				side.name, cs.CurveID, cs.Version, cs.DidResume)
		}
	}
	if got := connVia(t, a, b.h.ID(), isTCP).Security; got != libp2ptls.ID {
		t.Errorf("TCP link security = %q, want %q", got, libp2ptls.ID)
	}
	select {
	case err := <-refused:
		t.Errorf("a hybrid TCP link was refused: %v", err)
	default:
	}
}

// TestClassicalOnlyTCPPeerIsRefused (outbound): our node dials, over TCP, a peer whose TLS offers classical groups
// only; the link gets no session, and the refusal is errClassicalKEX.
func TestClassicalOnlyTCPPeerIsRefused(t *testing.T) {
	refuse, refused := refusals()
	a := loopbackNode(t, 1, Options{onRefused: refuse})
	child := startKEXChild(t, "listen", "")
	if err := a.Connect(t.Context(), child.id, []string{child.want(t, "tcp ")}); err == nil {
		t.Errorf("Connect over TCP to a classical-only peer = nil, want an error")
	}
	err := awaitRefusal(t, refused)
	if !errors.Is(err, errClassicalKEX) {
		t.Fatalf("refusal reason %v, want errClassicalKEX", err)
	}
	notConnected(t, a, child.id)
}

// TestClassicalTCPPeerDialingUsIsRefused (inbound): a classical-only peer dials our TCP listener; refused with
// errClassicalKEX.
func TestClassicalTCPPeerDialingUsIsRefused(t *testing.T) {
	refuse, refused := refusals()
	a := loopbackNode(t, 1, Options{onRefused: refuse})
	child := startKEXChild(t, "dial", string(a.Local())+" "+loopbackTCP(a))
	err := awaitRefusal(t, refused)
	if !errors.Is(err, errClassicalKEX) {
		t.Fatalf("refusal reason %v, want errClassicalKEX", err)
	}
	notConnected(t, a, child.id)
}

// TestClassicalClientDialingRelayIsRefused: a classical-only client dials the relay's TCP listener (RunRelay's
// security option); the relay refuses it with errClassicalKEX.
func TestClassicalClientDialingRelayIsRefused(t *testing.T) {
	refuse, refused := refusals()
	addrs := startTestRelay(t, []string{"/ip4/127.0.0.1/tcp/0"}, refuse)
	info, err := peer.AddrInfoFromString(addrs[0])
	if err != nil {
		t.Fatalf("relay address %q: %v", addrs[0], err)
	}
	relayName, _ := peerName(info.ID)
	startKEXChild(t, "dial", string(relayName)+" "+addrs[0])
	err = awaitRefusal(t, refused)
	if !errors.Is(err, errClassicalKEX) {
		t.Fatalf("relay refusal reason %v, want errClassicalKEX", err)
	}
}

// TestCircuitLinkIsTLSHybrid (T5): two nodes linked only through a relay circuit; the circuit's own end-to-end
// handshake (the host's upgrader over the relayed stream) is TLS 1.3 with X25519MLKEM768, so the relay sees only
// TLS records. Only a dials, and the security protocol is read on b's inbound circuit: go-libp2p's circuit client
// wraps the circuits it dials in a connection whose ConnState reports no security protocol, while a circuit it
// accepts is the upgrader's own connection, which does.
func TestCircuitLinkIsTLSHybrid(t *testing.T) {
	relays := startTestRelay(t, []string{"/ip4/127.0.0.1/udp/0/quic-v1"}, nil)
	onA, securedA := securedHook()
	a := loopbackNode(t, 1, Options{Relays: relays, RelayOnly: true, onSecured: onA})
	b := loopbackNode(t, 2, Options{Relays: relays, RelayOnly: true})
	a.Want(map[transport.PeerID][]string{b.Local(): nil})
	cs := awaitSecured(t, securedA, b.h.ID())
	if cs.CurveID != tls.X25519MLKEM768 || cs.Version != tls.VersionTLS13 {
		t.Errorf("circuit a→b: group %v, version %x; want X25519MLKEM768 over TLS 1.3", cs.CurveID, cs.Version)
	}
	if got := connVia(t, b, a.h.ID(), isCircuit).Security; got != libp2ptls.ID {
		t.Errorf("circuit security on b's side = %q, want %q", got, libp2ptls.ID)
	}
}

// TestClassicalPeerThroughRelayIsRefused: a relay that checks nothing (a plain libp2p relay, as a hostile or old
// one would be) carries a classical-only peer's circuit to our node; our node refuses the circuit's end-to-end
// handshake with errClassicalKEX, so no relay can make a classical circuit possible.
func TestClassicalPeerThroughRelayIsRefused(t *testing.T) {
	priv, _, err := crypto.GenerateEd25519Key(nil)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := libp2p.New(libp2p.Identity(priv), libp2p.ListenAddrStrings("/ip4/127.0.0.1/tcp/0"),
		libp2p.EnableRelayService(), libp2p.ForceReachabilityPublic(), libp2p.DisableMetrics())
	if err != nil {
		t.Fatalf("plain relay: %v", err)
	}
	t.Cleanup(func() { _ = plain.Close() })
	relayAddr := plain.Addrs()[0].String() + "/p2p/" + plain.ID().String()

	refuse, refused := refusals()
	a := loopbackNode(t, 1, Options{Relays: []string{relayAddr}, onRefused: refuse})
	circuit := ""
	for deadline := time.Now().Add(wait); circuit == "" && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		for _, s := range a.Addrs() {
			if strings.Contains(s, "/p2p-circuit") {
				circuit = s
				break
			}
		}
	}
	if circuit == "" {
		t.Fatalf("no circuit address on the plain relay within %v: %v", wait, a.Addrs())
	}
	child := startKEXChild(t, "plain-dial", string(a.Local())+" "+circuit)
	err = awaitRefusal(t, refused)
	if !errors.Is(err, errClassicalKEX) {
		t.Fatalf("refusal reason %v, want errClassicalKEX", err)
	}
	notConnected(t, a, child.id)
}

// noiseOnlyHost is a TCP-only libp2p host that offers Noise as its only security protocol.
func noiseOnlyHost(t *testing.T) (peer.AddrInfo, func(context.Context, peer.AddrInfo) error) {
	t.Helper()
	h, err := libp2p.New(libp2p.NoTransports, libp2p.Transport(tcp.NewTCPTransport),
		libp2p.Security(noise.ID, noise.New), libp2p.ListenAddrStrings("/ip4/127.0.0.1/tcp/0"),
		libp2p.DisableRelay(), libp2p.DisableMetrics())
	if err != nil {
		t.Fatalf("Noise-only host: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return peer.AddrInfo{ID: h.ID(), Addrs: h.Addrs()}, h.Connect
}

// TestNoiseOnlyPeerIsRefused (T6): a peer offering Noise only gets no link, dialing us or dialed by us.
func TestNoiseOnlyPeerIsRefused(t *testing.T) {
	a := loopbackNode(t, 1, Options{})
	info, connect := noiseOnlyHost(t)
	addr := info.Addrs[0].String() + "/p2p/" + info.ID.String()
	name, _ := peerName(info.ID)
	ctx, cancel := context.WithTimeout(t.Context(), wait)
	defer cancel()
	if err := a.Connect(ctx, name, []string{addr}); err == nil {
		t.Errorf("our node's Connect to a Noise-only peer = nil, want an error")
	}
	tcpAddr, err := ma.NewMultiaddr(strings.TrimSuffix(loopbackTCP(a), "/p2p/"+string(a.Local())))
	if err != nil {
		t.Fatalf("our TCP address: %v", err)
	}
	if err := connect(ctx, peer.AddrInfo{ID: a.h.ID(), Addrs: []ma.Multiaddr{tcpAddr}}); err == nil {
		t.Errorf("a Noise-only peer's Connect to our node = nil, want an error")
	}
	notConnected(t, a, name)
}

// TestNoiseIsOfferedByNoNodeOrRelay: on the raw TCP listener of a node and of a relay, multistream-select refuses
// /noise and accepts /tls/1.0.0, so an attacker who strips TLS from the negotiation finds nothing to fall back to.
func TestNoiseIsOfferedByNoNodeOrRelay(t *testing.T) {
	a := loopbackNode(t, 1, Options{})
	relay := startTestRelay(t, []string{"/ip4/127.0.0.1/tcp/0"}, nil)
	for name, addr := range map[string]string{"node": loopbackTCP(a), "relay": relay[0]} {
		host := dialAddr(t, addr)
		for proto, offered := range map[string]bool{string(noise.ID): false, libp2ptls.ID: true} {
			c, err := net.DialTimeout("tcp", host, wait)
			if err != nil {
				t.Fatalf("%s: dial %s: %v", name, host, err)
			}
			_ = c.SetDeadline(time.Now().Add(wait))
			err = mss.SelectProtoOrFail(proto, c)
			_ = c.Close()
			switch {
			case offered && err != nil:
				t.Errorf("%s: selecting %s = %v, want it offered", name, proto, err)
			case !offered && !errors.Is(err, mss.ErrNotSupported[string]{}):
				t.Errorf("%s: selecting %s = %v, want « not supported »", name, proto, err)
			}
		}
	}
}

// dialAddr returns the host:port of a /ip4/…/tcp/… multiaddr.
func dialAddr(t *testing.T, addr string) string {
	t.Helper()
	m, err := ma.NewMultiaddr(addr)
	if err != nil {
		t.Fatalf("address %q: %v", addr, err)
	}
	ip, err1 := m.ValueForProtocol(ma.P_IP4)
	port, err2 := m.ValueForProtocol(ma.P_TCP)
	if err1 != nil || err2 != nil {
		t.Fatalf("address %q is not /ip4/…/tcp/…", addr)
	}
	return net.JoinHostPort(ip, port)
}

// TestSimultaneousConnectTCPIsTLSHybrid (T7): a DCUtR direct dial on TCP gives the dialer the role dcutr.go chose
// (network.WithSimultaneousConnect); as the TLS server on its own outbound connection (the role the TCP transport
// gives the non-client, upgrading as inbound), our node still requires X25519MLKEM768. The other end is a TLS client
// built by the same security option, over a raw TCP connection the test accepts.
func TestSimultaneousConnectTCPIsTLSHybrid(t *testing.T) {
	onA, securedA := securedHook()
	a := loopbackNode(t, 1, Options{onSecured: onA})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	bKey := ed25519.NewKeyFromSeed(append(make([]byte, 31), 2))
	bPriv, err := crypto.UnmarshalEd25519PrivateKey(bKey)
	if err != nil {
		t.Fatal(err)
	}
	bID, err := peer.IDFromPrivateKey(bPriv)
	if err != nil {
		t.Fatal(err)
	}
	bSec, err := newPQSecurity(libp2ptls.ID, bPriv, nil, nil, nil)
	if err != nil {
		t.Fatalf("newPQSecurity: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	bAddr, err := ma.NewMultiaddr("/ip4/127.0.0.1/tcp/" + strconv.Itoa(port))
	if err != nil {
		t.Fatal(err)
	}
	a.h.Peerstore().AddAddr(bID, bAddr, peerstore.TempAddrTTL)

	ctx, cancel := context.WithTimeout(network.WithSimultaneousConnect(t.Context(), false, "hole-punching"), wait)
	defer cancel()
	go func() { _, _ = a.h.Network().DialPeer(ctx, bID) }()

	raw, err := l.Accept()
	if err != nil {
		t.Fatalf("Accept: %v", err)
	}
	defer func() { _ = raw.Close() }()
	_ = raw.SetDeadline(time.Now().Add(wait))
	if err := mss.SelectProtoOrFail(libp2ptls.ID, raw); err != nil {
		t.Fatalf("our node, dialing as the simultaneous-connect server, did not accept TLS: %v", err)
	}
	sc, err := bSec.SecureOutbound(ctx, raw, a.h.ID())
	if err != nil {
		t.Fatalf("TLS client over our node's outbound connection: %v", err)
	}
	if got := tlsStateOf(sc).CurveID; got != tls.X25519MLKEM768 {
		t.Errorf("client side of the simultaneous connect: group %v, want X25519MLKEM768", got)
	}
	if cs := awaitSecured(t, securedA, bID); cs.CurveID != tls.X25519MLKEM768 {
		t.Errorf("our node as the simultaneous-connect server: group %v, want X25519MLKEM768", cs.CurveID)
	}
}
