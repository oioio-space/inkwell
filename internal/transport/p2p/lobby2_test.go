package p2p

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	ma "github.com/multiformats/go-multiaddr"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/frame"
	"github.com/oioio-space/inkwell/protocol/linkproof"
)

// readAll reads s to its end under a read deadline of d, renewed after each read.
func readAll(s transport.LobbyStream, d time.Duration) ([]byte, error) {
	var out []byte
	buf := make([]byte, 32<<10)
	for {
		_ = s.SetReadDeadline(time.Now().Add(d))
		n, err := s.Read(buf)
		out = append(out, buf[:n]...)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
	}
}

// askV2 runs one 2.0.0 exchange from b to a: req as the request frame, then the whole answer.
func askV2(ctx context.Context, b, a *Node, req []byte) ([]byte, error) {
	var got []byte
	err := b.CallLobby(ctx, a.Local(), []transport.LobbyVersion{transport.LobbyV2}, nil, func(_ transport.LobbyVersion, s transport.LobbyStream) error {
		if err := frame.Write(s, req); err != nil {
			return err
		}
		var err error
		got, err = readAll(s, wait)
		return err
	})
	return got, err
}

// TestLobbyV2ProvenKeyToHandler (§8.8.3 last paragraph, §8.9.2): on QUIC, TCP and a relayed circuit, the 2.0.0 handler
// receives the ML-DSA-65 key proven on the stream's connection, whatever the request says.
func TestLobbyV2ProvenKeyToHandler(t *testing.T) {
	for _, path := range []struct {
		name    string
		o       func(t *testing.T) Options
		use     func(ma.Multiaddr) bool
		connect func(t *testing.T, a, b *Node)
	}{
		{"quic", func(*testing.T) Options { return Options{} }, isQUIC, func(t *testing.T, a, b *Node) {
			if err := b.Connect(t.Context(), a.Local(), []string{loopbackQUIC(a)}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
		}},
		{"tcp", func(*testing.T) Options { return Options{} }, isTCP, func(t *testing.T, a, b *Node) {
			if err := b.Connect(t.Context(), a.Local(), []string{loopbackTCP(a)}); err != nil {
				t.Fatalf("Connect: %v", err)
			}
		}},
		{"circuit", func(t *testing.T) Options {
			return Options{Relays: startTestRelay(t, []string{"/ip4/127.0.0.1/udp/0/quic-v1"}, nil), RelayOnly: true}
		}, isCircuit, func(_ *testing.T, a, b *Node) {
			b.Want(map[transport.PeerID][]string{a.Local(): nil})
		}},
	} {
		t.Run(path.name, func(t *testing.T) {
			a, b := linkProofBetween(t, path.o(t), path.use, func(a, b *Node) { path.connect(t, a, b) })
			want := a.linkKey(provenConn(t, a, b.h.ID(), path.use)) // the key b proved, checked by linkProofBetween
			got := make(chan []byte, 1)
			a.HandleLobbyV2(func(_ context.Context, from transport.PeerID, proven, req []byte, w transport.LobbyReply) bool {
				if from != b.Local() || string(req) != "a request naming another key" {
					return false
				}
				got <- bytes.Clone(proven)
				_, err := w.Write([]byte("answered"))
				return err == nil
			})
			ans, err := askV2(t.Context(), b, a, []byte("a request naming another key"))
			if err != nil || string(ans) != "answered" {
				t.Fatalf("CallLobby() = %q, %v; want the answer", ans, err)
			}
			if p := <-got; !bytes.Equal(p, want) || len(p) == 0 {
				t.Error("the 2.0.0 handler did not receive the key proven on the stream's connection")
			}
		})
	}
}

// TestLobbyV2StreamedResponse (§8.9.5): an answer of 4 MiB, crosses a 2.0.0 stream written and
// read in pieces under the deadlines each caller renews; a side that stalls past its deadline is cut.
func TestLobbyV2StreamedResponse(t *testing.T) {
	a, b := linkProofBetween(t, Options{}, isQUIC, func(a, b *Node) {
		if err := b.Connect(t.Context(), a.Local(), []string{loopbackQUIC(a)}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
	})
	big := bytes.Repeat([]byte("0123456789abcdef"), (4<<20)/16)
	const piece = 16 << 10
	writeErr := make(chan error, 1)
	a.HandleLobbyV2(func(_ context.Context, _ transport.PeerID, _, _ []byte, w transport.LobbyReply) bool {
		for off := 0; off < len(big); off += piece {
			_ = w.SetWriteDeadline(time.Now().Add(300 * time.Millisecond))
			if _, err := w.Write(big[off:min(off+piece, len(big))]); err != nil {
				writeErr <- err
				return false
			}
		}
		writeErr <- nil
		return true
	})
	got, err := askV2(t.Context(), b, a, []byte("whole"))
	if err != nil || !bytes.Equal(got, big) {
		t.Fatalf("CallLobby(4 MiB) = %d bytes, %v; want %d", len(got), err, len(big))
	}
	if err := <-writeErr; err != nil {
		t.Fatalf("the host's writes: %v", err)
	}

	// The joiner stops reading: the host's write deadline cuts it.
	start := time.Now()
	_ = b.CallLobby(t.Context(), a.Local(), []transport.LobbyVersion{transport.LobbyV2}, nil, func(_ transport.LobbyVersion, s transport.LobbyStream) error {
		if err := frame.Write(s, []byte("stall")); err != nil {
			return err
		}
		if werr := <-writeErr; !errors.Is(werr, os.ErrDeadlineExceeded) { // read nothing meanwhile
			t.Errorf("a host whose reader stalls got %v, want its write deadline", werr)
		}
		return nil // the host has reset its side by now
	})
	if time.Since(start) > wait/2 {
		t.Errorf("the stalled reader was cut after %v", time.Since(start))
	}

	// The host stalls: the joiner's read deadline cuts it.
	a.HandleLobbyV2(func(ctx context.Context, _ transport.PeerID, _, _ []byte, w transport.LobbyReply) bool {
		_, _ = w.Write([]byte("first piece"))
		<-ctx.Done() // nothing more, until the joiner gives up
		return false
	})
	err = b.CallLobby(t.Context(), a.Local(), []transport.LobbyVersion{transport.LobbyV2}, nil, func(_ transport.LobbyVersion, s transport.LobbyStream) error {
		if err := frame.Write(s, []byte("x")); err != nil {
			return err
		}
		_, err := readAll(s, 300*time.Millisecond)
		return err
	})
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("a joiner whose host stalls got %v, want its read deadline", err)
	}
}

// TestLobbyVersionNegotiation (§8.9.7): a node serves the lobby version it has a handler for and answers `na` to the
// other; an unknown version is refused before any stream opens, a host with no 2.0.0 handler gives ErrLobbyVersion at
// once, and the 2.0.0 Hello and Ask land on a 2.0.0 host.
func TestLobbyVersionNegotiation(t *testing.T) {
	a, b := linkProofBetween(t, Options{}, isQUIC, func(a, b *Node) {
		if err := b.Connect(t.Context(), a.Local(), []string{loopbackQUIC(a)}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
	})
	var v2Calls atomic.Int32
	serveV2 := func(_ context.Context, _ transport.PeerID, _, req []byte, w transport.LobbyReply) bool {
		v2Calls.Add(1)
		_, err := w.Write(append([]byte("v2:"), req...))
		return err == nil
	}
	if err := b.CallLobby(t.Context(), a.Local(), []transport.LobbyVersion{transport.LobbyVersion(99)}, nil, func(transport.LobbyVersion, transport.LobbyStream) error { return nil }); !errors.Is(err, ErrLobbyVersion) {
		t.Fatalf("CallLobby(unknown version) = %v, want ErrLobbyVersion", err)
	}

	// A host with no handler serves nothing.
	start := time.Now()
	if _, err := askV2(t.Context(), b, a, []byte("hello")); !errors.Is(err, ErrLobbyVersion) {
		t.Errorf("a request to a host with no 2.0.0 handler = %v, want ErrLobbyVersion", err)
	}
	if time.Since(start) > wait/2 {
		t.Errorf("the refusal took %v, want it at once", time.Since(start))
	}

	// A hybrid host: 2.0.0.
	a.HandleLobbyV2(serveV2)
	for _, kind := range []string{"hello", "ask+key"} {
		if ans, err := askV2(t.Context(), b, a, []byte(kind)); err != nil || string(ans) != "v2:"+kind {
			t.Errorf("%s to a 2.0.0 host = %q, %v; want the 2.0.0 answer", kind, ans, err)
		}
	}
	if v2Calls.Load() != 2 {
		t.Errorf("the 2.0.0 handler served %d requests, want 2", v2Calls.Load())
	}
}

// TestLinkProofBoundKeyAndPin (§8.8.3 rule 3): when Node.Expect gives a peer both a bound key and a ticket pin, a peer
// proving a key that matches only one of them loses the connection at the link proof, no lobby stream served; a peer
// proving the key that matches both is proven.
func TestLinkProofBoundKeyAndPin(t *testing.T) {
	other := newProofKey(edKey(9))
	sha := func(k []byte) []byte { s := sha256.Sum256(k); return s[:] }
	for _, tt := range []struct {
		name   string
		expect func(peer []byte) linkproof.Expect
		proven bool
	}{
		{"pin-matches-bound-does-not", func(p []byte) linkproof.Expect {
			return linkproof.Expect{Key: other.public(), KeySHA256: sha(p)}
		}, false},
		{"bound-matches-pin-does-not", func(p []byte) linkproof.Expect {
			return linkproof.Expect{Key: p, KeySHA256: sha(other.public())}
		}, false},
		{"both-match", func(p []byte) linkproof.Expect { return linkproof.Expect{Key: p, KeySHA256: sha(p)} }, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b, kb := provingNode(t, 2, Options{})
			refuse, refused := refusals()
			a, _ := provingNode(t, 1, Options{onRefused: refuse})
			a.Expect(b.Local(), tt.expect(kb.public()))
			var served atomic.Int32
			a.HandleLobbyV2(func(_ context.Context, _ transport.PeerID, _, _ []byte, w transport.LobbyReply) bool {
				served.Add(1)
				_, err := w.Write([]byte("ok"))
				return err == nil
			})
			ctx, cancel := context.WithTimeout(t.Context(), wait)
			defer cancel()
			_ = b.Connect(ctx, a.Local(), []string{loopbackQUIC(a)}) // a refused link may fail or close after
			ans, err := askV2(ctx, b, a, []byte("request"))
			if tt.proven {
				if err != nil || string(ans) != "ok" || served.Load() != 1 {
					t.Errorf("a peer proving the key both expect: %q, %v, %d served; want the answer", ans, err, served.Load())
				}
				return
			}
			select {
			case err := <-refused:
				if !errors.Is(err, errLinkUnproven) || !errors.Is(err, linkproof.ErrUnexpectedKey) {
					t.Errorf("refusal %v, want errLinkUnproven and ErrUnexpectedKey", err)
				}
			case <-time.After(closeWait):
				t.Error("a peer proving a key that matches only one expectation was not refused")
			}
			if err == nil || served.Load() != 0 {
				t.Errorf("a lobby stream was served (%d) or answered (%v) on a refused link", served.Load(), err)
			}
		})
	}
}

// TestLobbyCallProvenKey (spec §8.9.6, AV-1; model mutant MA10): the key a lobby call hands its gate is the one proven on
// the connection the stream is opened on, read once as it opens, never looked up again by peer. One Ed25519 identity
// reaches the node on two connections, the first proving the key KA and the second another key KB (the model's forger Q:
// it holds the identity, not the host's ML-DSA key). The call is steered to each in turn (an idle stream on a connection
// gives it the most streams, which the swarm's order prefers): the gate's key is that connection's, the one whose host
// then reads the request.
func TestLobbyCallProvenKey(t *testing.T) {
	n, _ := provingNode(t, 1, Options{})
	ra, rb := newRawPeer(t, 2), newRawPeer(t, 2)
	if ra.h.ID() != rb.h.ID() || bytes.Equal(ra.k.public(), rb.k.public()) {
		t.Fatal("the two raw hosts must share an identity and prove different keys")
	}
	hold := make(chan struct{})
	t.Cleanup(func() { close(hold) })
	served := make(chan string, 4) // which raw host read a request
	for who, r := range map[string]*rawPeer{"A": ra, "B": rb} {
		r.h.SetStreamHandler(ProtocolLobbyV2, func(s network.Stream) {
			if _, err := frame.Read(s, MaxLobbyRequest); err == nil {
				served <- who
				_, _ = s.Write([]byte("ok"))
				_ = s.CloseWrite()
				_, _ = io.Copy(io.Discard, s)
			}
			_ = s.Close()
		})
		r.h.SetStreamHandler(heldProtocol, func(s network.Stream) { <-hold; _ = s.Reset() })
	}
	for _, r := range []*rawPeer{ra, rb} {
		r.proveHonestly(t, r.dial(t, n, loopbackQUIC(n)))
	}
	conns := map[string]network.Conn{} // the node's two connections, by the raw host at their other end
	deadline := time.Now().Add(wait)
	for len(conns) < 2 && time.Now().Before(deadline) {
		for _, c := range n.h.Network().ConnsToPeer(ra.h.ID()) {
			switch k := n.linkKey(c); {
			case bytes.Equal(k, ra.k.public()):
				conns["A"] = c
			case bytes.Equal(k, rb.k.public()):
				conns["B"] = c
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(conns) != 2 || conns["A"] == conns["B"] {
		t.Fatalf("the node holds %d proven connections to the identity, want two with the two keys", len(conns))
	}
	keys := map[string][]byte{"A": ra.k.public(), "B": rb.k.public()}

	for _, to := range []string{"A", "B", "B", "A"} {
		idle, err := newStreamOn(t.Context(), conns[to], heldProtocol) // the connection with the most streams wins
		if err != nil {
			t.Fatalf("hold a stream on connection %s: %v", to, err)
		}
		var proven []byte
		gate := func(key []byte) error { proven = bytes.Clone(key); return nil }
		err = n.CallLobby(t.Context(), ra.name(), []transport.LobbyVersion{transport.LobbyV2}, gate, func(_ transport.LobbyVersion, s transport.LobbyStream) error {
			if err := frame.Write(s, []byte("request")); err != nil {
				return err
			}
			_, err := readAll(s, wait)
			return err
		})
		_ = idle.Reset()
		if err != nil {
			t.Fatalf("CallLobby steered to %s = %v", to, err)
		}
		if got := <-served; got != to {
			t.Fatalf("CallLobby steered to %s reached the host at the other end of %s: the steering does not hold", to, got)
		}
		if !bytes.Equal(proven, keys[to]) {
			t.Errorf("AV-1: the gate of the call on connection %s was not given the key that connection proved", to)
		}
	}
}

// TestLobbyCallGate (AV-1, « no byte before the comparison »): the gate of a call is asked with the
// key the connection proved, before any stream is opened; when it refuses, no stream reaches the host, not even for the
// protocol negotiation (the opening of a stream writes its first bytes), and the gate's error is the call's.
func TestLobbyCallGate(t *testing.T) {
	n, _ := provingNode(t, 1, Options{})
	r := newRawPeer(t, 2)
	r.proveHonestly(t, r.dial(t, n, loopbackQUIC(n)))
	waitFor(t, "the node holds the proven connection", func() bool {
		for _, c := range n.h.Network().ConnsToPeer(r.h.ID()) {
			if bytes.Equal(n.linkKey(c), r.k.public()) {
				return true
			}
		}
		return false
	})
	// Streams that reached the raw host for the lobby: those that offer its protocol, and those opened and dropped
	// before a byte (the node's own streams to other protocols, identify and the like, are not the lobby's).
	var arrived atomic.Int32
	r.h.Network().SetStreamHandler(func(s network.Stream) {
		defer func() { _ = s.Reset() }()
		var got []byte
		buf := make([]byte, 256)
		for !bytes.Contains(got, []byte(ProtocolLobbyV2)) {
			_ = s.SetReadDeadline(time.Now().Add(time.Second))
			k, err := s.Read(buf)
			got = append(got, buf[:k]...)
			if err != nil {
				if len(got) == 0 {
					arrived.Add(1)
				}
				return
			}
		}
		arrived.Add(1)
	})
	versions := []transport.LobbyVersion{transport.LobbyV2}

	errStop := errors.New("the words differ")
	var asked []byte
	called := false
	err := n.CallLobby(t.Context(), r.name(), versions, func(provenKey []byte) error {
		asked = bytes.Clone(provenKey)
		return errStop
	}, func(transport.LobbyVersion, transport.LobbyStream) error {
		called = true
		return nil
	})
	if !errors.Is(err, errStop) || called {
		t.Fatalf("CallLobby with a refusing gate = %v (exchange run: %v), want the gate's error and no exchange", err, called)
	}
	if !bytes.Equal(asked, r.k.public()) {
		t.Error("AV-1: the gate was not asked with the key the connection proved")
	}

	// The control: with a gate that accepts, a stream does reach the host (it resets it, so the call fails).
	_ = n.CallLobby(t.Context(), r.name(), versions, func([]byte) error { return nil }, func(transport.LobbyVersion, transport.LobbyStream) error { return nil })
	waitFor(t, "the control stream reaches the host", func() bool { return arrived.Load() >= 1 })
	if got := arrived.Load(); got != 1 {
		t.Errorf("AV-1: %d streams reached the host over a refused call and an accepted one, want 1 (the accepted one)", got)
	}
}
