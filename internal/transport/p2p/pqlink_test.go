package p2p

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	libp2ptls "github.com/libp2p/go-libp2p/p2p/security/tls"
	libp2pquic "github.com/libp2p/go-libp2p/p2p/transport/quic"
	"github.com/libp2p/go-libp2p/p2p/transport/tcp"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/quic-go/quic-go"

	"github.com/oioio-space/inkwell/internal/transport"
)

// kexChildEnv selects the helper mode of the test binary (TestMain): a node whose TLS stack offers classical groups
// only, since the test runs it under GODEBUG=tlsmlkem=0. « listen » prints its identity and loopback QUIC and TCP
// addresses; « dial » connects to the « <peer id> <address> » of $INKWELL_CHILD_ARG. Both print « refused <is
// classical> » for each link they refuse, and stop when their standard input closes. « plain-dial » is a plain
// libp2p host instead of a node (runPlainChild).
const kexChildEnv = "INKWELL_P2P_KEX_CHILD"

// runKEXChild is the helper process of kexChildEnv; it returns the process's exit code.
func runKEXChild(mode string) int {
	if mode == "plain-dial" {
		return runPlainChild()
	}
	o := Options{onRefused: func(_ peer.ID, err error) {
		fmt.Printf("refused %t\n", errors.Is(err, errClassicalKEX))
	}}
	n, err := New(context.Background(), ed25519.NewKeyFromSeed(append(make([]byte, 31), 60)), o)
	if err != nil {
		fmt.Fprintln(os.Stderr, "New:", err)
		return 1
	}
	defer func() { _ = n.Close() }()
	fmt.Printf("id %s\n", n.Local())
	fmt.Printf("addr %s\n", loopbackQUIC(n))
	fmt.Printf("tcp %s\n", loopbackTCP(n))
	if mode == "dial" {
		id, addr, _ := strings.Cut(os.Getenv("INKWELL_CHILD_ARG"), " ")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := n.Connect(ctx, transport.PeerID(id), []string{addr})
		cancel()
		fmt.Printf("dialed %v\n", err)
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
	return 0
}

// runPlainChild is the « plain-dial » helper: a plain libp2p host (QUIC, or TLS over TCP; none of our checks), as a
// peer running other software would be; it dials the « <peer id> <address> » of $INKWELL_CHILD_ARG. It never closes
// a classical link itself, so the check of the side it dials is the only one left: directly, or through a relay
// that checks nothing either.
func runPlainChild() int {
	h, err := libp2p.New(libp2p.NoTransports, libp2p.Transport(libp2pquic.NewTransport), libp2p.Transport(tcp.NewTCPTransport),
		libp2p.Security(libp2ptls.ID, libp2ptls.New), libp2p.EnableRelay(), libp2p.NoListenAddrs, libp2p.DisableMetrics())
	if err != nil {
		fmt.Fprintln(os.Stderr, "libp2p.New:", err)
		return 1
	}
	defer func() { _ = h.Close() }()
	fmt.Printf("id %s\naddr -\ntcp -\n", h.ID())
	id, addr, _ := strings.Cut(os.Getenv("INKWELL_CHILD_ARG"), " ")
	target, err := peer.Decode(id)
	if err != nil {
		fmt.Fprintln(os.Stderr, "peer id:", err)
		return 1
	}
	m, err := ma.NewMultiaddr(strings.TrimSuffix(addr, "/p2p/"+id))
	if err != nil {
		fmt.Fprintln(os.Stderr, "address:", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	err = h.Connect(ctx, peer.AddrInfo{ID: target, Addrs: []ma.Multiaddr{m}})
	cancel()
	fmt.Printf("dialed %v\n", err)
	_, _ = io.Copy(io.Discard, os.Stdin)
	return 0
}

// RunKEXChild runs the helper mode named by $INKWELL_P2P_KEX_CHILD, if any, and reports whether it did and its exit code.
func RunKEXChild() (int, bool) {
	mode := os.Getenv(kexChildEnv)
	if mode == "" {
		return 0, false
	}
	return runKEXChild(mode), true
}

// loopbackQUIC returns n's first 127.0.0.1 QUIC address, or "".
func loopbackQUIC(n *Node) string {
	for _, a := range n.Addrs() {
		if strings.HasPrefix(a, "/ip4/127.0.0.1/") && strings.Contains(a, "/quic-v1") {
			return a
		}
	}
	return ""
}

// kexChild is a classical-only node in a helper process.
type kexChild struct {
	lines chan string
	id    transport.PeerID
	addr  string
}

// startKEXChild starts a helper process in mode with arg under GODEBUG=tlsmlkem=0; it ends with the test.
func startKEXChild(t *testing.T, mode, arg string) *kexChild {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$") // #nosec G204 -- the test binary itself
	cmd.Env = append(os.Environ(), kexChildEnv+"="+mode, "INKWELL_CHILD_ARG="+arg, "GODEBUG=tlsmlkem=0")
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("StdinPipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the helper process: %v", err)
	}
	c := &kexChild{lines: make(chan string, 64)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			c.lines <- sc.Text()
		}
		close(c.lines)
	}()
	t.Cleanup(func() {
		_ = stdin.Close()
		<-done
		_ = cmd.Wait()
	})
	c.id = transport.PeerID(c.want(t, "id "))
	c.addr = c.want(t, "addr ")
	return c
}

// want returns the rest of the helper's next line that starts with prefix, skipping others.
func (c *kexChild) want(t *testing.T, prefix string) string {
	t.Helper()
	timeout := time.After(wait)
	for {
		select {
		case line, ok := <-c.lines:
			if !ok {
				t.Fatalf("helper process ended before a %q line", prefix)
			}
			if rest, found := strings.CutPrefix(line, prefix); found {
				return rest
			}
		case <-timeout:
			t.Fatalf("no %q line from the helper process within %v", prefix, wait)
		}
	}
}

// wait is how long a test waits for a handshake's outcome.
const wait = 10 * time.Second

// refusals returns a hook that records the reasons of a gater's refusals, and the channel they arrive on.
func refusals() (func(peer.ID, error), <-chan error) {
	ch := make(chan error, 16)
	return func(_ peer.ID, err error) {
		select {
		case ch <- err:
		default:
		}
	}, ch
}

// awaitRefusal returns the first refusal reason on ch.
func awaitRefusal(t *testing.T, ch <-chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(wait):
		t.Fatalf("no link refused within %v", wait)
		return nil
	}
}

// quicState returns the TLS state of n's QUIC connection to p, waiting for one.
func quicState(t *testing.T, n *Node, p peer.ID) tls.ConnectionState {
	t.Helper()
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		for _, c := range n.h.Network().ConnsToPeer(p) {
			var qc *quic.Conn
			if c.As(&qc) {
				return qc.ConnectionState().TLS
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no QUIC connection from %s to %s within %v", n.Local(), p, wait)
	return tls.ConnectionState{}
}

// notConnected fails t if n is connected to p.
func notConnected(t *testing.T, n *Node, p transport.PeerID) {
	t.Helper()
	id, _ := parseID(p)
	if got := n.h.Network().Connectedness(id); got == network.Connected {
		t.Errorf("%s is connected to %s after the refusal, want no link", n.Local(), p)
	}
}

func TestRequireHybridKEX(t *testing.T) {
	done := tls.ConnectionState{HandshakeComplete: true}
	with := func(f func(*tls.ConnectionState)) tls.ConnectionState {
		cs := done
		f(&cs)
		return cs
	}
	tests := []struct {
		name string
		cs   tls.ConnectionState
		want error
	}{
		{name: "X25519MLKEM768", cs: with(func(cs *tls.ConnectionState) { cs.CurveID = tls.X25519MLKEM768 })},
		{name: "X25519", cs: with(func(cs *tls.ConnectionState) { cs.CurveID = tls.X25519 }), want: errClassicalKEX},
		{name: "P-256", cs: with(func(cs *tls.ConnectionState) { cs.CurveID = tls.CurveP256 }), want: errClassicalKEX},
		{name: "SecP256r1MLKEM768", cs: with(func(cs *tls.ConnectionState) { cs.CurveID = tls.SecP256r1MLKEM768 }), want: errClassicalKEX},
		{name: "zero", cs: done, want: errClassicalKEX},
		{name: "resumed", cs: with(func(cs *tls.ConnectionState) { cs.CurveID, cs.DidResume = tls.X25519MLKEM768, true }), want: errClassicalKEX},
		{name: "handshake not complete", cs: tls.ConnectionState{CurveID: tls.X25519MLKEM768}, want: errClassicalKEX},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := requireHybridKEX(tc.cs); !errors.Is(got, tc.want) || (tc.want == nil) != (got == nil) {
				t.Errorf("requireHybridKEX(%v, resumed %t, complete %t) = %v, want %v", tc.cs.CurveID, tc.cs.DidResume, tc.cs.HandshakeComplete, got, tc.want)
			}
		})
	}
}

// TestQUICLinkNegotiatesX25519MLKEM768 (spec §1.4.3): two real nodes on loopback QUIC establish their link's keys
// with the hybrid group.
func TestQUICLinkNegotiatesX25519MLKEM768(t *testing.T) {
	refuse, refused := refusals()
	a := loopbackNode(t, 1, Options{onRefused: refuse})
	b := loopbackNode(t, 2, Options{onRefused: refuse})
	if err := a.Connect(t.Context(), b.Local(), []string{loopbackQUIC(b)}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	cs := quicState(t, a, b.h.ID())
	if cs.CurveID != tls.X25519MLKEM768 || cs.Version != tls.VersionTLS13 {
		t.Errorf("link a→b: group %v, version %x; want X25519MLKEM768 over TLS 1.3", cs.CurveID, cs.Version)
	}
	if got := quicState(t, b, a.h.ID()).CurveID; got != tls.X25519MLKEM768 {
		t.Errorf("link b→a: group %v, want X25519MLKEM768", got)
	}
	select {
	case err := <-refused:
		t.Errorf("a hybrid link was refused: %v", err)
	default:
	}
}

// TestClassicalOnlyPeerIsRefused (outbound): our node dials a peer whose TLS offers classical groups only; the link
// gets no session, and the refusal is errClassicalKEX.
func TestClassicalOnlyPeerIsRefused(t *testing.T) {
	refuse, refused := refusals()
	a := loopbackNode(t, 1, Options{onRefused: refuse})
	child := startKEXChild(t, "listen", "")
	if err := a.Connect(t.Context(), child.id, []string{child.addr}); err == nil {
		t.Errorf("Connect to a classical-only peer = nil, want an error")
	}
	err := awaitRefusal(t, refused)
	if !errors.Is(err, errClassicalKEX) {
		t.Fatalf("refusal reason %v, want errClassicalKEX", err)
	}
	notConnected(t, a, child.id)
}

// TestClassicalPeerDialingUsIsRefused (inbound): a classical-only peer dials our QUIC listener; our gater refuses
// the link with errClassicalKEX. The peer is a plain libp2p host, which keeps the link open, so our gater always
// sees it (TestRelayLinkRequiresHybrid says why a peer that refuses first would not do).
func TestClassicalPeerDialingUsIsRefused(t *testing.T) {
	refuse, refused := refusals()
	a := loopbackNode(t, 1, Options{onRefused: refuse})
	child := startKEXChild(t, "plain-dial", string(a.Local())+" "+loopbackQUIC(a))
	err := awaitRefusal(t, refused)
	if !errors.Is(err, errClassicalKEX) {
		t.Fatalf("refusal reason %v, want errClassicalKEX", err)
	}
	notConnected(t, a, child.id)
}

// TestTLSMLKEMOffIsRefused: a node run under GODEBUG=tlsmlkem=0 (crypto/tls then drops the hybrid group from its
// defaults) refuses its own link rather than keep a silent classical one, and its peer never holds the link. The
// peer refuses it only if its QUIC server hands it over before the dialer's close arrives, so a refusal, when there
// is one, must be errClassicalKEX; TestClassicalPeerDialingUsIsRefused proves that refusal on its own.
func TestTLSMLKEMOffIsRefused(t *testing.T) {
	refuse, refused := refusals()
	a := loopbackNode(t, 1, Options{onRefused: refuse})
	child := startKEXChild(t, "dial", string(a.Local())+" "+loopbackQUIC(a))
	if got := child.want(t, "refused "); got != "true" {
		t.Errorf("the node under tlsmlkem=0 refused its link as classical = %s, want true", got)
	}
	if got := child.want(t, "dialed "); got == "<nil>" {
		t.Errorf("the node under tlsmlkem=0 dialed with no error, want its own refusal")
	}
	notConnected(t, a, child.id)
	select {
	case err := <-refused:
		if !errors.Is(err, errClassicalKEX) {
			t.Errorf("our refusal reason %v, want errClassicalKEX", err)
		}
	default:
	}
}

// TestRelayLinkRequiresHybrid: the relay's gater (RunRelay) refuses a classical QUIC link with errClassicalKEX and
// keeps a hybrid one. The classical client is a plain libp2p host, which never refuses the link itself: a client
// that did would close it as soon as its own handshake completed, and quic-go's server drops a connection closed
// before it hands it over, so the relay's gater would not always see it.
func TestRelayLinkRequiresHybrid(t *testing.T) {
	refuse, refused := refusals()
	addr := startTestRelay(t, []string{"/ip4/127.0.0.1/udp/0/quic-v1"}, refuse)[0]
	info, err := peer.AddrInfoFromString(addr)
	if err != nil {
		t.Fatalf("relay address %q: %v", addr, err)
	}
	relayName, _ := peerName(info.ID)

	startKEXChild(t, "plain-dial", string(relayName)+" "+addr)
	err = awaitRefusal(t, refused)
	if !errors.Is(err, errClassicalKEX) {
		t.Fatalf("relay refusal reason %v, want errClassicalKEX", err)
	}

	n := loopbackNode(t, 2, Options{Relays: []string{addr}})
	if got := quicState(t, n, info.ID).CurveID; got != tls.X25519MLKEM768 {
		t.Errorf("hybrid node's link to the relay: group %v, want X25519MLKEM768", got)
	}
	select {
	case err := <-refused:
		t.Errorf("the relay refused a hybrid link: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	if got := n.h.Network().Connectedness(info.ID); got != network.Connected {
		t.Errorf("hybrid node's connectedness to the relay = %v, want Connected", got)
	}
}

// TestResumedLinkKeepsHybrid: our links never resume a TLS session (go-libp2p disables session tickets on both
// sides): a second link between the same two nodes, after the first closed, is a full hybrid handshake. An upstream
// change that enabled resumption fails here, and a resumed state is refused anyway (TestRequireHybridKEX).
func TestResumedLinkKeepsHybrid(t *testing.T) {
	a := loopbackNode(t, 1, Options{})
	b := loopbackNode(t, 2, Options{})
	for i := range 2 {
		if err := a.Connect(t.Context(), b.Local(), []string{loopbackQUIC(b)}); err != nil {
			t.Fatalf("Connect %d: %v", i+1, err)
		}
		cs := quicState(t, a, b.h.ID())
		if cs.DidResume || cs.CurveID != tls.X25519MLKEM768 {
			t.Errorf("link %d: resumed %t, group %v; want a full X25519MLKEM768 handshake", i+1, cs.DidResume, cs.CurveID)
		}
		if err := a.h.Network().ClosePeer(b.h.ID()); err != nil {
			t.Fatalf("ClosePeer: %v", err)
		}
		deadline := time.Now().Add(wait)
		for a.h.Network().Connectedness(b.h.ID()) == network.Connected && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
	}
}

// BenchmarkLinkHandshake measures one QUIC link between two nodes on loopback, handshake and predicate included
// (reported, not judged: method v2 rule 8). Each iteration dials a fresh responder: one responder would refuse the
// 17th handshake from 127.0.0.1 (its admission bucket, RF-5: a burst of 16, one back every 5 s), which is not what
// this measures.
func BenchmarkLinkHandshake(b *testing.B) {
	ctx := b.Context()
	n1, err := New(ctx, ed25519.NewKeyFromSeed(append(make([]byte, 31), 1)), Options{})
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = n1.Close() }()
	responder := ed25519.NewKeyFromSeed(append(make([]byte, 31), 2))
	for b.Loop() {
		b.StopTimer()
		n2, err := New(ctx, responder, Options{})
		if err != nil {
			b.Fatal(err)
		}
		info := peer.AddrInfo{ID: n2.h.ID()}
		for _, a := range n2.h.Addrs() {
			if strings.HasPrefix(a.String(), "/ip4/127.0.0.1/") && strings.Contains(a.String(), "/quic-v1") {
				info.Addrs = append(info.Addrs, a)
			}
		}
		b.StartTimer()
		if err := n1.h.Connect(ctx, info); err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		_ = n2.Close()
		if err := n1.h.Network().ClosePeer(info.ID); err != nil {
			b.Fatal(err)
		}
		n1.h.Peerstore().ClearAddrs(info.ID)
		b.StartTimer()
	}
}
