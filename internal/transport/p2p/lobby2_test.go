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
	err := b.CallLobby(ctx, a.Local(), []transport.LobbyVersion{transport.LobbyV2}, func(_ transport.LobbyVersion, s transport.LobbyStream) error {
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

// TestLobbyV2StreamedResponse (§8.9.5): an answer of 4 MiB, past MaxLobbyResponse, crosses a 2.0.0 stream written and
// read in pieces under the deadlines each caller renews; a side that stalls past its deadline is cut.
func TestLobbyV2StreamedResponse(t *testing.T) {
	a, b := linkProofBetween(t, Options{}, isQUIC, func(a, b *Node) {
		if err := b.Connect(t.Context(), a.Local(), []string{loopbackQUIC(a)}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
	})
	big := bytes.Repeat([]byte("0123456789abcdef"), (4<<20)/16)
	if len(big) <= MaxLobbyResponse {
		t.Fatal("the answer must exceed the 1.0.0 bound")
	}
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
	_ = b.CallLobby(t.Context(), a.Local(), []transport.LobbyVersion{transport.LobbyV2}, func(_ transport.LobbyVersion, s transport.LobbyStream) error {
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
	err = b.CallLobby(t.Context(), a.Local(), []transport.LobbyVersion{transport.LobbyV2}, func(_ transport.LobbyVersion, s transport.LobbyStream) error {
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

// TestLobbyVersionNegotiation (§8.9.7): a node serves the lobby versions it has a handler for and answers `na` to the
// other; the ticketless Hello and Ask, offered 2.0.0 then 1.0.0, land on the version the host serves, each request
// written for that version; a request offered 2.0.0 only to a 1.0.0 host fails at once and never reaches 1.0.0.
func TestLobbyVersionNegotiation(t *testing.T) {
	a, b := linkProofBetween(t, Options{}, isQUIC, func(a, b *Node) {
		if err := b.Connect(t.Context(), a.Local(), []string{loopbackQUIC(a)}); err != nil {
			t.Fatalf("Connect: %v", err)
		}
	})
	var v1Calls, v2Calls atomic.Int32
	serveV1 := func(_ context.Context, _ transport.PeerID, req []byte) ([]byte, bool) {
		v1Calls.Add(1)
		return append([]byte("v1:"), req...), true
	}
	serveV2 := func(_ context.Context, _ transport.PeerID, _, req []byte, w transport.LobbyReply) bool {
		v2Calls.Add(1)
		_, err := w.Write(append([]byte("v2:"), req...))
		return err == nil
	}
	both := []transport.LobbyVersion{transport.LobbyV2, transport.LobbyV1}
	if err := b.CallLobby(t.Context(), a.Local(), []transport.LobbyVersion{transport.LobbyVersion(99)}, func(transport.LobbyVersion, transport.LobbyStream) error { return nil }); !errors.Is(err, ErrLobbyVersion) {
		t.Fatalf("CallLobby(unknown version) = %v, want ErrLobbyVersion", err)
	}
	// call offers versions and writes, for the version chosen, the request kind+suffix (the Ask of 2.0.0 carries
	// the key); it returns the version chosen and the answer.
	call := func(versions []transport.LobbyVersion, kind string) (transport.LobbyVersion, string, error) {
		var chosen transport.LobbyVersion
		var ans []byte
		err := b.CallLobby(t.Context(), a.Local(), versions, func(v transport.LobbyVersion, s transport.LobbyStream) error {
			chosen = v
			req := kind
			if v == transport.LobbyV2 && kind == "ask" {
				req += "+key"
			}
			if err := frame.Write(s, []byte(req)); err != nil {
				return err
			}
			if v == transport.LobbyV1 {
				r, err := frame.Read(s, MaxLobbyResponse)
				ans = r
				return err
			}
			r, err := readAll(s, wait)
			ans = r
			return err
		})
		return chosen, string(ans), err
	}

	// A classical host: 1.0.0 only.
	a.HandleLobby(serveV1)
	for _, kind := range []string{"hello", "ask"} {
		if v, ans, err := call(both, kind); err != nil || v != transport.LobbyV1 || ans != "v1:"+kind {
			t.Errorf("%s offered 2.0.0 then 1.0.0 to a 1.0.0 host = version %d, %q, %v; want 1.0.0", kind, v, ans, err)
		}
	}
	start := time.Now()
	if _, _, err := call([]transport.LobbyVersion{transport.LobbyV2}, "redeem"); !errors.Is(err, ErrLobbyVersion) {
		t.Errorf("a 2.0.0-only request to a 1.0.0 host = %v, want ErrLobbyVersion", err)
	}
	if time.Since(start) > wait/2 {
		t.Errorf("the refusal took %v, want it at once", time.Since(start))
	}
	if n := v1Calls.Load(); n != 2 {
		t.Errorf("the 1.0.0 handler served %d requests, want the 2 offered both versions (never the 2.0.0-only one)", n)
	}

	// A hybrid host: 2.0.0 only.
	a.HandleLobby(nil)
	a.HandleLobbyV2(serveV2)
	for _, kind := range []string{"hello", "ask"} {
		want := "v2:" + kind
		if kind == "ask" {
			want += "+key"
		}
		if v, ans, err := call(both, kind); err != nil || v != transport.LobbyV2 || ans != want {
			t.Errorf("%s offered 2.0.0 then 1.0.0 to a 2.0.0 host = version %d, %q, %v; want 2.0.0, %q", kind, v, ans, err, want)
		}
	}
	if _, _, err := call([]transport.LobbyVersion{transport.LobbyV1}, "redeem"); !errors.Is(err, ErrLobbyVersion) {
		t.Errorf("a 1.0.0-only request to a 2.0.0 host = %v, want ErrLobbyVersion", err)
	}
	if v1Calls.Load() != 2 || v2Calls.Load() != 2 {
		t.Errorf("handlers served %d (1.0.0) and %d (2.0.0) requests, want 2 and 2", v1Calls.Load(), v2Calls.Load())
	}
}

// TestLinkProofBoundKeyAndPin (§8.8.3 rule 3): when ExpectKey gives a peer both a bound key and a ticket pin, a peer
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
			a, _ := provingNode(t, 1, Options{onRefused: refuse, ExpectKey: func(p transport.PeerID) linkproof.Expect {
				if p == b.Local() {
					return tt.expect(kb.public())
				}
				return linkproof.Expect{}
			}})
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
