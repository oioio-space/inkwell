package p2p

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	libp2pprotocol "github.com/libp2p/go-libp2p/core/protocol"
	libp2pquic "github.com/libp2p/go-libp2p/p2p/transport/quic"
	"github.com/libp2p/go-libp2p/p2p/transport/tcp"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/quic-go/quic-go"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/linkproof"
	"github.com/oioio-space/inkwell/protocol/syncack"
)

// closeWait bounds how long a test waits for a connection the link proof refused to close: the close follows the
// verdict at once.
const closeWait = 3 * time.Second

// heldProtocol is an /inkwell/* protocol a test registers behind a node's link proof (Node.held), to see whether
// and when the node serves a stream of it.
const heldProtocol = "/inkwell/test-held/1.0.0"

func edKey(seed byte) ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(append(make([]byte, 31), seed))
}

// provingNode is loopbackNode proving its links with a known ML-DSA-65 key, unless o has a prover.
func provingNode(t *testing.T, seed byte, o Options) (*Node, proofKey) {
	t.Helper()
	k := newProofKey(edKey(seed))
	if o.LinkProof == nil {
		o.LinkProof = k.prove
	}
	return loopbackNode(t, seed, o), k
}

// provenConn returns n's connection to p that matches use once its link proof verified, waiting for one.
func provenConn(t *testing.T, n *Node, p peer.ID, use func(ma.Multiaddr) bool) network.Conn {
	t.Helper()
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		for _, c := range n.h.Network().ConnsToPeer(p) {
			if use(c.RemoteMultiaddr()) && n.linkKey(c) != nil {
				return c
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no proven connection from %s to %s within %v", n.Local(), p, wait)
	return nil
}

func isQUIC(a ma.Multiaddr) bool {
	_, err := a.ValueForProtocol(ma.P_QUIC_V1)
	return err == nil && !isCircuit(a)
}

// closedWithin reports whether c is closed within d.
func closedWithin(c network.Conn, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for !c.IsClosed() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
	return true
}

// heldProbe registers heldProtocol on n behind its link proof. Each stream served sends, on served, whether n's link
// proof of its connection had verified when it was served; each stream handled, served or not, then sends on done.
func heldProbe(n *Node) (served <-chan bool, done <-chan struct{}) {
	sv, dn := make(chan bool, 4), make(chan struct{}, 4)
	h := n.held(scopeLobby, func(s network.Stream) {
		sv <- n.linkKey(s.Conn()) != nil
		_ = s.Close()
	})
	n.h.SetStreamHandler(heldProtocol, func(s network.Stream) {
		h(s)
		dn <- struct{}{}
	})
	return sv, dn
}

// rawPeer is a libp2p host with a node's security and muxer, whose link proof the test plays by hand.
type rawPeer struct {
	h host.Host
	k proofKey
}

func newRawPeer(t *testing.T, seed byte) *rawPeer {
	t.Helper()
	ed := edKey(seed)
	priv, err := crypto.UnmarshalEd25519PrivateKey(ed)
	if err != nil {
		t.Fatal(err)
	}
	h, err := libp2p.New(libp2p.Identity(priv), libp2p.NoTransports, libp2p.Transport(libp2pquic.NewTransport),
		libp2p.Transport(tcp.NewTCPTransport), security(nil, nil), muxer(),
		libp2p.ListenAddrStrings("/ip4/127.0.0.1/udp/0/quic-v1", "/ip4/127.0.0.1/tcp/0"),
		libp2p.DisableRelay(), libp2p.DisableMetrics())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	// It acknowledges the node's session as a node does: a refused session would close the connection (P-16).
	h.SetStreamHandler(ProtocolSync, func(s network.Stream) {
		if syncack.WriteAck(s) == nil {
			_, _ = io.Copy(io.Discard, s)
		}
		_ = s.Reset()
	})
	return &rawPeer{h: h, k: newProofKey(ed)}
}

func (r *rawPeer) name() transport.PeerID { return transport.PeerID(r.h.ID().String()) }

// addr is r's first loopback address that matches use, with its /p2p suffix.
func (r *rawPeer) addr(t *testing.T, use func(ma.Multiaddr) bool) string {
	t.Helper()
	for _, a := range r.h.Addrs() {
		if use(a) {
			return a.String() + "/p2p/" + r.h.ID().String()
		}
	}
	t.Fatal("the raw peer has no such address")
	return ""
}

// dial connects r to n at addr and returns the connection.
func (r *rawPeer) dial(t *testing.T, n *Node, addr string) network.Conn {
	t.Helper()
	ai, err := peer.AddrInfoFromP2pAddr(ma.StringCast(addr))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.h.Connect(t.Context(), *ai); err != nil {
		t.Fatalf("raw peer: Connect: %v", err)
	}
	return r.h.Network().ConnsToPeer(n.h.ID())[0]
}

// binding returns r's role and the binding of c, from r's end.
func (r *rawPeer) binding(t *testing.T, c network.Conn) (linkproof.Role, linkproof.Binding) {
	t.Helper()
	l, err := linkOf(c)
	if err != nil {
		t.Fatalf("raw peer: link: %v", err)
	}
	remote, err := remoteKey(c)
	if err != nil {
		t.Fatal(err)
	}
	return l.role, bindingOf(l, r.k.ed.Public().(ed25519.PublicKey), remote)
}

// openProof opens the link proof stream on c, as the TLS client does.
func openProof(t *testing.T, c network.Conn) network.Stream {
	t.Helper()
	s, err := newStreamOn(network.WithAllowLimitedConn(t.Context(), "test"), c, ProtocolLinkProof)
	if err != nil {
		t.Fatalf("open the link proof stream: %v", err)
	}
	_ = s.SetDeadline(time.Now().Add(wait))
	return s
}

// send writes p on s and closes s's write side.
func send(t *testing.T, s network.Stream, p []byte) {
	t.Helper()
	if _, err := s.Write(p); err != nil {
		t.Fatalf("write on the link proof stream: %v", err)
	}
	_ = s.CloseWrite()
}

// readNodeProof reads the node's proof on s and checks it as r's end of c sees it, returning it.
func (r *rawPeer) readNodeProof(t *testing.T, s network.Stream, c network.Conn) []byte {
	t.Helper()
	proof, err := readLinkProof(s)
	if err != nil {
		t.Fatalf("read the node's proof: %v", err)
	}
	role, b := r.binding(t, c)
	if _, err := linkproof.Verify(proof, role, b, linkproof.Expect{}); err != nil {
		t.Errorf("the node's proof does not verify at the raw peer: %v", err)
	}
	return proof
}

// proveHonestly runs r's honest end of the link proof on c as the TLS client.
func (r *rawPeer) proveHonestly(t *testing.T, c network.Conn) network.Stream {
	t.Helper()
	s := openProof(t, c)
	role, b := r.binding(t, c)
	own, err := r.k.prove(role, b)
	if err != nil {
		t.Fatal(err)
	}
	send(t, s, own)
	r.readNodeProof(t, s, c)
	return s
}

// TestChannelBindingIsRFC9266 (§8.8.1): on QUIC, TCP and a relayed circuit, both ends sign the RFC 9266 exporter of
// their connection: ExportKeyingMaterial("EXPORTER-Channel-Binding", empty context, 32) of its TLS state.
func TestChannelBindingIsRFC9266(t *testing.T) {
	type signed struct {
		mu       sync.Mutex
		bindings []linkproof.Binding
	}
	recorder := func(seed byte) (*signed, LinkProver) {
		k, s := newProofKey(edKey(seed)), &signed{}
		return s, func(role linkproof.Role, b linkproof.Binding) ([]byte, error) {
			s.mu.Lock()
			s.bindings = append(s.bindings, b)
			s.mu.Unlock()
			return k.prove(role, b)
		}
	}
	has := func(s *signed, cb []byte) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return slices.ContainsFunc(s.bindings, func(b linkproof.Binding) bool { return bytes.Equal(b.Exporter, cb) })
	}
	rfc9266 := func(t *testing.T, cs tls.ConnectionState) []byte {
		t.Helper()
		cb, err := cs.ExportKeyingMaterial("EXPORTER-Channel-Binding", nil, 32)
		if err != nil {
			t.Fatalf("ExportKeyingMaterial: %v", err)
		}
		return cb
	}
	tests := []struct {
		name string
		run  func(t *testing.T, oa, ob Options) (want []byte)
	}{
		{"quic", func(t *testing.T, oa, ob Options) []byte {
			a, b := loopbackNode(t, 1, oa), loopbackNode(t, 2, ob)
			if err := a.Connect(t.Context(), b.Local(), []string{loopbackQUIC(b)}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			provenConn(t, b, a.h.ID(), isQUIC)
			var qc *quic.Conn
			if !provenConn(t, a, b.h.ID(), isQUIC).As(&qc) {
				t.Fatal("no QUIC connection")
			}
			return rfc9266(t, qc.ConnectionState().TLS)
		}},
		{"tcp", func(t *testing.T, oa, ob Options) []byte {
			on, sec := securedHook()
			oa.onSecured = on
			a, b := loopbackNode(t, 1, oa), loopbackNode(t, 2, ob)
			if err := a.Connect(t.Context(), b.Local(), []string{loopbackTCP(b)}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
			provenConn(t, a, b.h.ID(), isTCP)
			provenConn(t, b, a.h.ID(), isTCP)
			return rfc9266(t, awaitSecured(t, sec, b.h.ID()))
		}},
		{"circuit", func(t *testing.T, oa, ob Options) []byte {
			relays := startTestRelay(t, []string{"/ip4/127.0.0.1/udp/0/quic-v1"}, nil)
			on, sec := securedHook()
			oa.onSecured = on
			oa.Relays, oa.RelayOnly, ob.Relays, ob.RelayOnly = relays, true, relays, true
			a, b := loopbackNode(t, 1, oa), loopbackNode(t, 2, ob)
			a.Want(map[transport.PeerID][]string{b.Local(): nil})
			provenConn(t, a, b.h.ID(), isCircuit)
			provenConn(t, b, a.h.ID(), isCircuit)
			return rfc9266(t, awaitSecured(t, sec, b.h.ID()))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sa, pa := recorder(1)
			sb, pb := recorder(2)
			want := tt.run(t, Options{LinkProof: pa}, Options{LinkProof: pb})
			if !has(sa, want) || !has(sb, want) {
				t.Errorf("%s: signed by a %t, by b %t; want the connection's RFC 9266 exporter signed at both ends", tt.name, has(sa, want), has(sb, want))
			}
		})
	}
}

// linkProofBetween connects two proving nodes with connect, then checks that each sees, on the connection that use
// matches, the ML-DSA-65 key the other proved (§8.8.2, §8.8.3), and that no link was refused. It returns the nodes.
func linkProofBetween(t *testing.T, o Options, use func(ma.Multiaddr) bool, connect func(a, b *Node)) (a, b *Node) {
	t.Helper()
	refuse, refused := refusals()
	o.onRefused = refuse
	a, ka := provingNode(t, 1, o)
	b, kb := provingNode(t, 2, o)
	connect(a, b)
	if got := a.linkKey(provenConn(t, a, b.h.ID(), use)); !bytes.Equal(got, kb.public()) {
		t.Error("a's connection to b does not carry the key b proved")
	}
	if got := b.linkKey(provenConn(t, b, a.h.ID(), use)); !bytes.Equal(got, ka.public()) {
		t.Error("b's connection to a does not carry the key a proved")
	}
	select {
	case err := <-refused:
		t.Errorf("a link was refused: %v", err)
	default:
	}
	return a, b
}

// TestLinkProofQUIC (§8.8.2, §8.8.3): two nodes on QUIC each verify the other's proof and see its key.
func TestLinkProofQUIC(t *testing.T) {
	_, _ = linkProofBetween(t, Options{}, isQUIC, func(a, b *Node) {
		if err := a.Connect(t.Context(), b.Local(), []string{loopbackQUIC(b)}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
	})
}

// TestLinkProofQUICHolePunch (§8.8.1): after a hole punch, where both ends dialed and both see the connection as
// outbound, the TLS roles still differ (the punch's server accepted the QUIC connection), so the proof verifies.
func TestLinkProofQUICHolePunch(t *testing.T) {
	_, _ = linkProofBetween(t, Options{}, isQUIC, func(a, b *Node) {
		punch := func(from, to *Node, client bool) error {
			from.mu.Lock() // a dial in flight, as Connect counts it: H-19 keeps its outbound direct link
			from.connecting[to.h.ID()]++
			from.mu.Unlock()
			ctx, cancel := context.WithTimeout(t.Context(), wait)
			defer cancel()
			ctx = network.WithForceDirectDial(network.WithSimultaneousConnect(ctx, client, "hole-punching"), "hole-punching")
			return from.h.Connect(ctx, peer.AddrInfo{ID: to.h.ID(), Addrs: []ma.Multiaddr{ma.StringCast(loopbackQUIC(to))}})
		}
		errs := make(chan error, 2)
		go func() { errs <- punch(a, b, false) }() // a waits for b's connection, as the punch's server
		time.Sleep(50 * time.Millisecond)
		go func() { errs <- punch(b, a, true) }()
		for range 2 {
			if err := <-errs; err != nil {
				t.Fatalf("simultaneous connect: %v", err)
			}
		}
		for n, want := range map[*Node]linkproof.Role{a: linkproof.Server, b: linkproof.Client} {
			for _, c := range n.h.Network().Conns() {
				if c.Stat().Direction != network.DirOutbound {
					t.Errorf("%s: a connection is %v, want both ends outbound (the case the libp2p direction cannot tell)", n.Local(), c.Stat().Direction)
				}
				if l, err := linkOf(c); err != nil || l.role != want {
					t.Errorf("%s: TLS role %v (%v), want %v", n.Local(), l.role, err, want)
				}
			}
		}
	})
}

// TestLinkProofTCP (§8.8.2, §8.8.3): two nodes on TCP each verify the other's proof and see its key.
func TestLinkProofTCP(t *testing.T) {
	_, _ = linkProofBetween(t, Options{}, isTCP, func(a, b *Node) {
		if err := a.Connect(t.Context(), b.Local(), []string{loopbackTCP(b)}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
	})
}

// TestLinkProofRelayedCircuit (§8.8.2, §8.8.3): two nodes linked only through a relay circuit each verify the
// other's proof and see its key.
func TestLinkProofRelayedCircuit(t *testing.T) {
	relays := startTestRelay(t, []string{"/ip4/127.0.0.1/udp/0/quic-v1"}, nil)
	_, _ = linkProofBetween(t, Options{Relays: relays, RelayOnly: true}, isCircuit, func(a, b *Node) {
		a.Want(map[transport.PeerID][]string{b.Local(): nil})
	})
}

// TestNoInkwellStreamBeforeProof (§8.8.2): a node opens no /inkwell/* stream to a peer whose proof it has not
// verified, and a stream the peer opens earlier is held unread, then served once the proof verifies.
func TestNoInkwellStreamBeforeProof(t *testing.T) {
	n, _ := provingNode(t, 1, Options{})
	served, _ := heldProbe(n)
	r := newRawPeer(t, 2)
	arrived := make(chan string, 16)
	for _, p := range []string{ProtocolSync, ProtocolBulk, ProtocolLobbyV2, ProtocolProbe} {
		r.h.SetStreamHandler(libp2pprotocol.ID(p), func(s network.Stream) {
			arrived <- p
			if p == ProtocolSync {
				_ = syncack.WriteAck(s)
			}
			_, _ = io.Copy(io.Discard, s)
		})
	}
	c := r.dial(t, n, loopbackQUIC(n))
	early, err := newStreamOn(t.Context(), c, heldProtocol)
	if err != nil {
		t.Fatalf("open the early stream: %v", err)
	}
	sync, err := newStreamOn(t.Context(), c, ProtocolSync)
	if err != nil {
		t.Fatalf("open the early sync stream: %v", err)
	}
	acked := make(chan error, 1)
	go func() {
		_ = sync.SetReadDeadline(time.Now().Add(wait))
		acked <- syncack.ReadAck(sync)
	}()
	s := openProof(t, c)
	select { // the peer withholds its proof: nothing may happen meanwhile
	case ok := <-served:
		t.Fatalf("a stream opened before the proof was served (proof verified: %t)", ok)
	case err := <-acked:
		t.Fatalf("the early sync stream was answered before the proof (%v)", err)
	case p := <-arrived:
		t.Fatalf("the node opened %s before it verified the peer's proof", p)
	case <-time.After(500 * time.Millisecond):
	}
	role, b := r.binding(t, c)
	own, err := r.k.prove(role, b)
	if err != nil {
		t.Fatal(err)
	}
	send(t, s, own)
	r.readNodeProof(t, s, c)
	select {
	case ok := <-served:
		if !ok {
			t.Error("the held stream was served before its connection's proof verified")
		}
	case <-time.After(wait):
		t.Fatal("the held stream was not served once the proof verified")
	}
	if err := <-acked; err != nil {
		t.Errorf("the early sync stream was not answered once the proof verified: %v", err)
	}
	select {
	case <-arrived:
	case <-time.After(wait):
		t.Error("the node opened no /inkwell/* stream once the proof verified")
	}
	_ = early.Reset()
}

// TestHeldStreamDroppedOnFailedProof (§8.8.2): a stream held for the proof ends with its connection when the proof
// fails; it is never served.
func TestHeldStreamDroppedOnFailedProof(t *testing.T) {
	n, _ := provingNode(t, 1, Options{})
	served, done := heldProbe(n)
	r := newRawPeer(t, 2)
	c := r.dial(t, n, loopbackQUIC(n))
	early, err := newStreamOn(t.Context(), c, heldProtocol)
	if err != nil {
		t.Fatalf("open the early stream: %v", err)
	}
	send(t, openProof(t, c), make([]byte, protocol.LinkProofBytes)) // a malformed proof
	select {
	case <-done:
	case <-time.After(wait):
		t.Fatal("the held stream was neither served nor dropped")
	}
	select {
	case <-served:
		t.Error("the held stream was served after its connection's proof failed")
	default:
	}
	if !closedWithin(c, closeWait) {
		t.Error("the connection is open after its proof failed")
	}
	_ = early.SetReadDeadline(time.Now().Add(wait))
	if _, err := early.Read(make([]byte, 1)); err == nil || errors.Is(err, io.EOF) {
		t.Errorf("held stream read: %v, want it reset with its connection", err)
	}
}

// TestBadProofClosesConnection (§8.8.3, §8.8.4): a malformed proof, one over another exporter, a reflected one, or
// one under a key other than the one expected (bound or pinned) closes the connection, and no stream is served.
func TestBadProofClosesConnection(t *testing.T) {
	other := newProofKey(edKey(9))
	pin := sha256.Sum256(other.public())
	tests := []struct {
		name   string
		expect linkproof.Expect
		want   error
		// play is the peer's end on the proof stream s of c; own is its honest proof.
		play func(t *testing.T, r *rawPeer, s network.Stream, c network.Conn, own []byte)
	}{
		{"malformed", linkproof.Expect{}, linkproof.ErrInvalid, func(t *testing.T, _ *rawPeer, s network.Stream, _ network.Conn, own []byte) {
			bad := bytes.Clone(own)
			bad[len(bad)-1] ^= 1
			send(t, s, bad)
		}},
		{"other-exporter", linkproof.Expect{}, linkproof.ErrInvalid, func(t *testing.T, r *rawPeer, s network.Stream, c network.Conn, _ []byte) {
			role, b := r.binding(t, c)
			b.Exporter = bytes.Repeat([]byte{1}, linkproof.ExporterBytes)
			p, err := r.k.prove(role, b)
			if err != nil {
				t.Fatal(err)
			}
			send(t, s, p)
		}},
		{"reflected", linkproof.Expect{}, linkproof.ErrInvalid, func(t *testing.T, r *rawPeer, s network.Stream, c network.Conn, _ []byte) {
			send(t, s, r.readNodeProof(t, s, c)) // the node's own proof, sent back
		}},
		{"unexpected-bound-key", linkproof.Expect{Key: other.public()}, linkproof.ErrUnexpectedKey, func(t *testing.T, _ *rawPeer, s network.Stream, _ network.Conn, own []byte) {
			send(t, s, own)
		}},
		{"unexpected-pinned-key", linkproof.Expect{KeySHA256: pin[:]}, linkproof.ErrUnexpectedKey, func(t *testing.T, _ *rawPeer, s network.Stream, _ network.Conn, own []byte) {
			send(t, s, own)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The peer is up on an honest first connection, so the node opens no session on the second one, whose
			// proof fails: only the link proof can close it (a failed session opening would close it too, P-16).
			r := newRawPeer(t, 2)
			up := make(chan struct{}, 1)
			r.h.SetStreamHandler(ProtocolSync, func(s network.Stream) {
				if syncack.WriteAck(s) == nil {
					up <- struct{}{}
					_, _ = io.Copy(io.Discard, s)
				}
				_ = s.Reset()
			})
			refuse, refused := refusals()
			n, _ := provingNode(t, 1, Options{onRefused: refuse})
			served, _ := heldProbe(n)
			first := r.dial(t, n, loopbackQUIC(n))
			r.proveHonestly(t, first)
			select {
			case <-up:
			case <-time.After(wait / 2): // short: a mutant that breaks every proof fails here, in each subtest
				t.Fatal("the node opened no session on the honest connection")
			}
			n.storeExpectation(r.h.ID(), tt.expect) // for the second connection only: the first is not re-judged here
			r2 := newRawPeer(t, 2)                  // the same peer, from another host: a second connection
			c := r2.dial(t, n, loopbackTCP(n))
			if _, err := newStreamOn(t.Context(), c, heldProtocol); err != nil {
				t.Fatalf("open the early stream: %v", err)
			}
			s := openProof(t, c)
			role, b := r2.binding(t, c)
			own, err := r2.k.prove(role, b)
			if err != nil {
				t.Fatal(err)
			}
			tt.play(t, r2, s, c, own)
			select {
			case err := <-refused:
				if !errors.Is(err, errLinkUnproven) || !errors.Is(err, tt.want) {
					t.Errorf("refusal %v, want errLinkUnproven and %v", err, tt.want)
				}
			case <-time.After(closeWait):
				t.Error("the bad proof was not refused")
			}
			if !closedWithin(c, closeWait) {
				t.Error("the connection is open after its proof failed: a fallback")
			}
			if first.IsClosed() {
				t.Error("the honest connection was closed with the refused one")
			}
			select {
			case <-served:
				t.Error("a stream was served on the refused connection")
			default:
			}
		})
	}
}

// TestMissingProofClosesAtDeadline (§8.8.2): a peer that never sends its proof, on a stream it opened or with none,
// loses the connection at D_proof (shortened here), not before.
func TestMissingProofClosesAtDeadline(t *testing.T) {
	const timeout = 600 * time.Millisecond
	for _, opens := range []bool{true, false} {
		t.Run(map[bool]string{true: "silent-stream", false: "no-stream"}[opens], func(t *testing.T) {
			refuse, refused := refusals()
			n, _ := provingNode(t, 1, Options{onRefused: refuse, linkProofTimeout: timeout})
			r := newRawPeer(t, 2)
			start := time.Now()
			c := r.dial(t, n, loopbackQUIC(n))
			if opens {
				openProof(t, c)
			}
			if !closedWithin(c, 5*time.Second) {
				t.Fatal("the connection is open long after D_proof")
			}
			if took := time.Since(start); took < timeout-100*time.Millisecond {
				t.Errorf("closed after %v, before D_proof (%v)", took, timeout)
			}
			if err := awaitRefusal(t, refused); !errors.Is(err, errLinkUnproven) {
				t.Errorf("refusal %v, want errLinkUnproven", err)
			}
		})
	}
}

// TestNaClosesAtOnce (§8.8.4): a peer that answers « na » to the link proof stream loses the connection at once,
// well before D_proof.
func TestNaClosesAtOnce(t *testing.T) {
	refuse, refused := refusals()
	n, _ := provingNode(t, 1, Options{onRefused: refuse, linkProofTimeout: 5 * time.Second})
	r := newRawPeer(t, 2) // it does not speak /inkwell/linkproof/1.0.0
	start := time.Now()
	if err := n.Connect(t.Context(), r.name(), []string{r.addr(t, isQUIC)}); err != nil {
		t.Logf("Connect: %v", err)
	}
	err := awaitRefusal(t, refused)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("refused after %v, want at once (D_proof is 5 s)", took)
	}
	if !errors.Is(err, errLinkUnproven) {
		t.Errorf("refusal %v, want errLinkUnproven", err)
	}
	for _, c := range n.h.Network().ConnsToPeer(r.h.ID()) {
		if !closedWithin(c, closeWait) {
			t.Error("the connection is open after « na »")
		}
	}
}

// TestSecondLinkProofStreamReset (§8.8.4): a second link proof stream on a proven connection is reset, and nothing
// else changes.
func TestSecondLinkProofStreamReset(t *testing.T) {
	refuse, refused := refusals()
	n, _ := provingNode(t, 1, Options{onRefused: refuse})
	r := newRawPeer(t, 2)
	c := r.dial(t, n, loopbackQUIC(n))
	r.proveHonestly(t, c)
	nc := provenConn(t, n, r.h.ID(), isQUIC)
	// The node resets the stream as it arrives: during its negotiation, or at its first read.
	s, err := newStreamOn(t.Context(), c, ProtocolLinkProof)
	if err == nil {
		_ = s.SetReadDeadline(time.Now().Add(wait))
		_, err = s.Read(make([]byte, 1))
	}
	if se, ok := errors.AsType[*network.StreamError](err); !ok || !se.Remote {
		t.Errorf("second link proof stream: %v, want a reset by the node", err)
	}
	if c.IsClosed() || nc.IsClosed() {
		t.Error("the second link proof stream closed the connection")
	}
	if !bytes.Equal(n.linkKey(nc), r.k.public()) {
		t.Error("the second link proof stream changed the proven key")
	}
	select {
	case err := <-refused:
		t.Errorf("the second link proof stream was a violation: %v", err)
	default:
	}
}

// TestActiveRelayTwoExportersClosesBoth (§8.8.5): an adversary that holds both Ed25519 identities ends two TLS legs,
// one with each node, and forwards each node's proof to the other: the legs' exporters differ, so both nodes close
// their connection to it.
func TestActiveRelayTwoExportersClosesBoth(t *testing.T) {
	refuseA, refusedA := refusals()
	refuseB, refusedB := refusals()
	a, _ := provingNode(t, 1, Options{onRefused: refuseA})
	b, _ := provingNode(t, 2, Options{onRefused: refuseB})
	asB, asA := newRawPeer(t, 2), newRawPeer(t, 1) // the adversary as b to a, as a to b
	legA := make(chan network.Stream, 1)
	asB.h.SetStreamHandler(ProtocolLinkProof, func(s network.Stream) { legA <- s })
	if err := a.Connect(t.Context(), b.Local(), []string{asB.addr(t, isQUIC)}); err != nil {
		t.Logf("a connects to the adversary: %v", err)
	}
	var sA network.Stream
	select {
	case sA = <-legA:
	case <-time.After(wait):
		t.Fatal("a opened no link proof stream to the adversary")
	}
	_ = sA.SetDeadline(time.Now().Add(wait))
	cB := asA.dial(t, b, loopbackQUIC(b))
	sB := openProof(t, cB)
	// Each node writes its proof at once; the adversary takes both before it forwards either, as a node that reads a
	// forwarded proof refuses it and resets its stream at once.
	pA, pB := make([]byte, protocol.LinkProofBytes), make([]byte, protocol.LinkProofBytes)
	if _, err := io.ReadFull(sA, pA); err != nil {
		t.Fatalf("read a's proof: %v", err)
	}
	if _, err := io.ReadFull(sB, pB); err != nil {
		t.Fatalf("read b's proof: %v", err)
	}
	send(t, sA, pB)
	send(t, sB, pA)
	for name, ch := range map[string]<-chan error{"a": refusedA, "b": refusedB} {
		if err := awaitRefusal(t, ch); !errors.Is(err, linkproof.ErrInvalid) {
			t.Errorf("%s: refusal %v, want linkproof.ErrInvalid (the other leg's exporter)", name, err)
		}
	}
	if !closedWithin(sA.Conn(), closeWait) || !closedWithin(cB, closeWait) {
		t.Error("a node kept its connection to the active relay")
	}
}

// TestTrailingBytesAfterProofClose (§8.8.4): a byte after the 5328 of a valid proof closes the connection.
func TestTrailingBytesAfterProofClose(t *testing.T) {
	refuse, refused := refusals()
	n, _ := provingNode(t, 1, Options{onRefused: refuse})
	r := newRawPeer(t, 2)
	c := r.dial(t, n, loopbackQUIC(n))
	s := openProof(t, c)
	role, b := r.binding(t, c)
	own, err := r.k.prove(role, b)
	if err != nil {
		t.Fatal(err)
	}
	send(t, s, append(own, 0))
	if err := awaitRefusal(t, refused); !errors.Is(err, errTrailingBytes) {
		t.Errorf("refusal %v, want errTrailingBytes", err)
	}
	if !closedWithin(c, closeWait) {
		t.Error("the connection is open after bytes beyond the proof")
	}
}

// TestServerOpenedLinkProofRefused (§8.8.4): a link proof stream the TLS server opens is a violation that closes the
// connection: the client opens it.
func TestServerOpenedLinkProofRefused(t *testing.T) {
	refuse, refused := refusals()
	n, _ := provingNode(t, 1, Options{onRefused: refuse})
	r := newRawPeer(t, 2)
	r.h.SetStreamHandler(ProtocolLinkProof, func(s network.Stream) { _, _ = io.Copy(io.Discard, s) }) // never answers
	r.h.Network().Notify(&network.NotifyBundle{ConnectedF: func(_ network.Network, c network.Conn) {
		go func() {
			if s, err := newStreamOn(context.Background(), c, ProtocolLinkProof); err == nil {
				_ = s.Close()
			}
		}()
	}})
	if err := n.Connect(t.Context(), r.name(), []string{r.addr(t, isQUIC)}); err != nil {
		t.Logf("Connect: %v", err)
	}
	if err := awaitRefusal(t, refused); !errors.Is(err, errServerOpened) {
		t.Errorf("refusal %v, want errServerOpened", err)
	}
	for _, c := range n.h.Network().ConnsToPeer(r.h.ID()) {
		if !closedWithin(c, closeWait) {
			t.Error("the connection is open after the server opened the link proof stream")
		}
	}
}

// TestRelayServerConnectionNotProven (§8.8.2): a node runs no proof on its connection to a relay server, which
// stays open, and circuits through that relay are proven.
func TestRelayServerConnectionNotProven(t *testing.T) {
	relays := startTestRelay(t, []string{"/ip4/127.0.0.1/udp/0/quic-v1"}, nil)
	ai, err := peer.AddrInfoFromP2pAddr(ma.StringCast(relays[0]))
	if err != nil {
		t.Fatal(err)
	}
	a, _ := linkProofBetween(t, Options{Relays: relays, RelayOnly: true}, isCircuit, func(a, b *Node) {
		a.Want(map[transport.PeerID][]string{b.Local(): nil})
	})
	conns := a.h.Network().ConnsToPeer(ai.ID)
	if len(conns) == 0 {
		t.Fatal("a has no connection to its relay")
	}
	for _, c := range conns {
		a.lpMu.Lock()
		st := a.lproofs[c]
		a.lpMu.Unlock()
		if st != nil || c.IsClosed() {
			t.Errorf("connection to the relay: link proof %t, closed %t; want no proof and open", st != nil, c.IsClosed())
		}
	}
}

// TestHeldInboundStreamsSpareOutboundBudget (§16.1, row « flux par pair et par sens » ; §8.8.2): the sync streams a
// peer opens toward the node, held while their connection is not proven, count against its inbound budget only, so
// the node still opens its own sync stream to that peer. This is the interleaving of a crash and restart, where the
// restarted peer's move arrives held before the node's own move opens.
func TestHeldInboundStreamsSpareOutboundBudget(t *testing.T) {
	n, _ := provingNode(t, 1, Options{})
	r := newRawPeer(t, 2)
	sessions := make(chan struct{}, 8)
	r.h.SetStreamHandler(ProtocolSync, func(s network.Stream) {
		if syncack.WriteAck(s) == nil {
			sessions <- struct{}{}
			_, _ = io.Copy(io.Discard, s)
		}
		_ = s.Reset()
	})
	session := func(why string) {
		t.Helper()
		select {
		case <-sessions:
		case <-time.After(wait):
			t.Fatalf("the node opened no sync stream %s", why)
		}
	}
	first := r.dial(t, n, loopbackQUIC(n))
	r.proveHonestly(t, first)
	session("on the proven connection")
	in, err := newStreamOn(t.Context(), first, ProtocolSync) // the peer's own session, inbound at the node
	if err != nil {
		t.Fatalf("open the peer's session: %v", err)
	}
	if err := syncack.ReadAck(in); err != nil {
		t.Fatalf("the peer's session was not accepted: %v", err)
	}
	// The same peer from another host: a second connection it never proves, whose sync streams the node holds.
	r2 := newRawPeer(t, 2)
	second := r2.dial(t, n, loopbackTCP(n))
	held := syncStreamsPerDirection - 1 // the inbound budget, with the session
	for i := range held {
		if _, err := newStreamOn(t.Context(), second, ProtocolSync); err != nil {
			t.Fatalf("open held stream %d: %v", i+1, err)
		}
	}
	deadline := time.Now().Add(wait)
	for heldAt(n, r.h.ID()) < held && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := heldAt(n, r.h.ID()); got != held {
		t.Fatalf("the node holds %d sync streams of the unproven connection, want %d (its inbound budget)", got, held)
	}
	if !n.Resync(r.name()) { // the node opens a new sync stream to the peer, as a move does
		t.Fatal("Resync = false for a connected peer")
	}
	session("while the peer's inbound budget is held")
}

// heldAt counts the sync streams of p that n holds on a TCP connection.
func heldAt(n *Node, p peer.ID) int {
	k := 0
	for _, c := range n.h.Network().ConnsToPeer(p) {
		if !isTCP(c.RemoteMultiaddr()) {
			continue
		}
		for _, s := range c.GetStreams() {
			if s.Protocol() == ProtocolSync {
				k++
			}
		}
	}
	return k
}

// FuzzReadLinkProof (§8.8.4): whatever the peer sends, in any chunks, the reader returns exactly the proof's
// protocol.LinkProofBytes when the stream holds that many and then ends, and an error otherwise, without panicking.
func FuzzReadLinkProof(f *testing.F) {
	f.Add(make([]byte, protocol.LinkProofBytes), uint16(4096))
	f.Add(make([]byte, protocol.LinkProofBytes+1), uint16(1))
	f.Add(make([]byte, protocol.LinkProofBytes-1), uint16(100))
	f.Add([]byte{}, uint16(0))
	f.Fuzz(func(t *testing.T, data []byte, chunk uint16) {
		got, err := readLinkProof(&chunked{data: data, n: max(1, int(chunk))})
		switch {
		case err == nil && (len(data) != protocol.LinkProofBytes || !bytes.Equal(got, data)):
			t.Fatalf("readLinkProof(%d bytes) = %d bytes, nil; want an error unless exactly %d", len(data), len(got), protocol.LinkProofBytes)
		case err != nil && len(data) == protocol.LinkProofBytes:
			t.Fatalf("readLinkProof(exactly %d bytes) = %v", len(data), err)
		}
	})
}

// chunked reads data at most n bytes at a time.
type chunked struct {
	data []byte
	n    int
}

func (c *chunked) Read(p []byte) (int, error) {
	if len(c.data) == 0 {
		return 0, io.EOF
	}
	k := copy(p, c.data[:min(len(c.data), c.n)])
	c.data = c.data[k:]
	return k, nil
}

// TestEndProofReportsVerdict (LPV1, spec §8.8.4): a failed proof is reported as a violation by its cause, never by
// the state of the connection when endProof runs. On a verdict the node resets the proof stream, the peer then fails
// its own proof and closes the connection: under load that close lands first (GitHub run 48984781070), and the node's
// own refusal was taken for a loss. Here endProof meets that state on purpose: the connection already closed.
func TestEndProofReportsVerdict(t *testing.T) {
	stopped, stop := context.WithCancel(t.Context())
	stop()
	verdict := func(e error) error { return fmt.Errorf("verify the peer's proof: %w", e) }
	ioErr := fmt.Errorf("read the peer's proof: %w", io.ErrClosedPipe)
	for _, tt := range []struct {
		name     string
		ctx      context.Context
		closed   bool
		err      error
		reported bool
	}{
		{"verdict-unexpected-key-closed", t.Context(), true, verdict(linkproof.ErrUnexpectedKey), true},
		{"verdict-invalid-closed", t.Context(), true, verdict(fmt.Errorf("%w: bad signature", linkproof.ErrInvalid)), true},
		{"trailing-bytes-closed", t.Context(), true, errTrailingBytes, true},
		{"io-error-closed", t.Context(), true, ioErr, false},
		{"io-error-open", t.Context(), false, ioErr, true},
		{"io-error-node-stopped", stopped, false, ioErr, false},
		{"verdict-node-stopped", stopped, false, verdict(linkproof.ErrUnexpectedKey), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got []error
			n := &Node{ctx: tt.ctx, refused: func(_ peer.ID, err error) { got = append(got, err) }}
			c := &modelWire{id: "c", peer: "P"}
			c.closed.Store(tt.closed)
			st := &linkState{c: c, done: make(chan struct{})}
			n.endProof(st, nil, tt.err)
			if !c.IsClosed() {
				t.Error("a failed proof left its connection open")
			}
			if st.err == nil || !errors.Is(st.err, errLinkUnproven) {
				t.Errorf("settled with %v, want errLinkUnproven", st.err)
			}
			if reported := len(got) == 1; reported != tt.reported || len(got) > 1 {
				t.Fatalf("reports %v, want reported %v", got, tt.reported)
			}
			if tt.reported && (!errors.Is(got[0], errLinkUnproven) || !errors.Is(got[0], tt.err)) {
				t.Errorf("report %v, want errLinkUnproven wrapping %v", got[0], tt.err)
			}
		})
	}
	t.Run("reported-once", func(t *testing.T) {
		var got []error
		n := &Node{ctx: t.Context(), refused: func(_ peer.ID, err error) { got = append(got, err) }}
		c := &modelWire{id: "c", peer: "P"}
		c.closed.Store(true)
		st := &linkState{c: c, link: tlsLink{role: linkproof.Client}, done: make(chan struct{})}
		n.endProof(st, nil, verdict(linkproof.ErrUnexpectedKey))
		n.refuseLink(st, fmt.Errorf("%w: %w", errLinkUnproven, errServerOpened)) // handleLinkProof's path, later
		if len(got) != 1 || !errors.Is(got[0], linkproof.ErrUnexpectedKey) {
			t.Errorf("reports %v, want the first refusal only", got)
		}
	})
}
