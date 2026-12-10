package p2p_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/p2p/net/swarm"
	ma "github.com/multiformats/go-multiaddr"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/frame"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
)

// lobbyPair returns two connected loopback nodes; admit decides who a admits.
func lobbyPair(t *testing.T, admit func(transport.PeerID) bool) (a, b *p2p.Node) {
	t.Helper()
	a = loopbackNode(t, 1, p2p.Options{Admit: admit})
	// b takes a for a member as a takes b: a pair of strangers opens no project session, a pair of members does. A
	// stranger's own window lets a connect.
	b = loopbackNode(t, 2, p2p.Options{Admit: func(transport.PeerID) bool { return admit == nil || admit(idOf(key(2))) }})
	b.SetOpen(time.Now().Add(time.Hour))
	return a, b
}

func connect(t *testing.T, from, to *p2p.Node) error {
	t.Helper()
	return from.Connect(t.Context(), to.Local(), loopbackAddrs(to, "/quic-v1"))
}

// lobbyAnswer adapts a whole-answer function to a 2.0.0 handler: the answer is written in one piece.
func lobbyAnswer(h func(ctx context.Context, from transport.PeerID, req []byte) ([]byte, bool)) p2p.LobbyV2Handler {
	return func(ctx context.Context, from transport.PeerID, _, req []byte, w transport.LobbyReply) bool {
		ans, ok := h(ctx, from, req)
		if !ok {
			return false
		}
		_, err := w.Write(ans)
		return err == nil
	}
}

// askLobby runs one 2.0.0 exchange from b to a: req as the request frame, then the whole answer.
func askLobby(ctx context.Context, b, a *p2p.Node, req []byte) ([]byte, error) {
	var got []byte
	err := b.CallLobby(ctx, a.Local(), []transport.LobbyVersion{transport.LobbyV2}, nil, func(_ transport.LobbyVersion, s transport.LobbyStream) error {
		if err := frame.Write(s, req); err != nil {
			return err
		}
		var buf [32 << 10]byte
		for {
			_ = s.SetReadDeadline(time.Now().Add(wait))
			n, err := s.Read(buf[:])
			got = append(got, buf[:n]...)
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
		}
	})
	return got, err
}

func connected(a, b *p2p.Node) bool {
	id, ok := p2p.LibP2PID(b.Local())
	return ok && a.Host().Network().Connectedness(id) == network.Connected
}

func TestLobbyRoundTrip(t *testing.T) {
	a, b := lobbyPair(t, nil)
	a.HandleLobbyV2(lobbyAnswer(func(_ context.Context, from transport.PeerID, req []byte) ([]byte, bool) {
		if from != b.Local() {
			return nil, false
		}
		return append([]byte("re:"), req...), true
	}))
	if err := connect(t, b, a); err != nil {
		t.Fatal(err)
	}
	got, err := askLobby(t.Context(), b, a, []byte("hello"))
	if err != nil || string(got) != "re:hello" {
		t.Errorf("askLobby() = %q, %v; want re:hello", got, err)
	}
	// Several requests in a row, each on its own stream.
	for range 3 {
		if _, err := askLobby(t.Context(), b, a, []byte("again")); err != nil {
			t.Fatalf("askLobby() = %v", err)
		}
	}
	// A big answer, up to the limit.
	big := bytes.Repeat([]byte{7}, 1<<20)
	a.HandleLobbyV2(lobbyAnswer(func(context.Context, transport.PeerID, []byte) ([]byte, bool) { return big, true }))
	if got, err := askLobby(t.Context(), b, a, nil); err != nil || !bytes.Equal(got, big) {
		t.Errorf("askLobby(big answer) = %d bytes, %v; want %d", len(got), err, len(big))
	}
}

func TestLobbyGivesNoAnswer(t *testing.T) {
	a, b := lobbyPair(t, nil)
	if err := connect(t, b, a); err != nil {
		t.Fatal(err)
	}
	ask := func(req []byte) error {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		_, err := askLobby(ctx, b, a, req)
		return err
	}
	if err := ask([]byte("x")); err == nil {
		t.Error("askLobby() without a handler = nil, want an error")
	}
	called := make(chan struct{}, 4)
	a.HandleLobbyV2(lobbyAnswer(func(context.Context, transport.PeerID, []byte) ([]byte, bool) {
		called <- struct{}{}
		return nil, false
	}))
	if err := ask([]byte("x")); err == nil {
		t.Error("askLobby() with a handler that does not answer = nil, want an error")
	}
	if len(called) != 1 {
		t.Errorf("handler called %d times, want 1", len(called))
	}
	if _, err := askLobby(t.Context(), b, a, make([]byte, p2p.MaxLobbyRequest+1)); err == nil {
		t.Error("askLobby(oversized request) = nil, want the host to reset the stream")
	}
	a.HandleLobbyV2(nil)
	if err := ask(nil); err == nil {
		t.Error("askLobby() after HandleLobbyV2(nil) = nil, want an error")
	}
	if err := b.CallLobby(t.Context(), "not-a-peer", []transport.LobbyVersion{transport.LobbyV2}, nil, nil); err == nil {
		t.Error("CallLobby(bad peer) = nil, want an error")
	}
}

// TestOpenWindow: a stranger gets in, and can use the lobby, only while the
// window is open; closing it closes the stranger's connection.
func TestOpenWindow(t *testing.T) {
	a, b := lobbyPair(t, admitNone)
	a.HandleLobbyV2(lobbyAnswer(func(context.Context, transport.PeerID, []byte) ([]byte, bool) { return []byte("ok"), true }))
	ask := func() error {
		// Every attempt dials afresh. A refused or swept stranger still holds its
		// side of the connection until a's close reaches it; Connect would return
		// at once on that dying connection and the request would fail on it,
		// whatever the window says.
		waitFor(t, "the stranger to see its previous connection closed", func() bool { return !connected(b, a) })
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if err := connect(t, b, a); err != nil {
			return err
		}
		_, err := askLobby(ctx, b, a, nil)
		return err
	}

	if err := ask(); err == nil {
		t.Fatal("a stranger used the lobby while the window was closed")
	}

	a.SetOpen(time.Now().Add(time.Hour))
	if err := ask(); err != nil {
		t.Fatalf("stranger during the window: %v", err)
	}
	a.SetOpen(time.Time{})
	waitFor(t, "the stranger's connection to close", func() bool { return !connected(a, b) })
	if err := ask(); err == nil {
		t.Error("a stranger used the lobby after the window was closed")
	}

	// A window that ends by itself closes connections too. The stranger gets in
	// while the end is far away and the window is shortened afterwards, so the
	// request never races the end of the window on a loaded machine.
	a.SetOpen(time.Now().Add(time.Hour))
	if err := ask(); err != nil {
		t.Fatalf("stranger during a window that ends by itself: %v", err)
	}
	a.SetOpen(time.Now().Add(300 * time.Millisecond))
	waitFor(t, "the window to expire and close the connection", func() bool { return !connected(a, b) })
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestNearby(t *testing.T) {
	plain := loopbackNode(t, 1, p2p.Options{})
	if got := plain.Nearby(); len(got) != 0 || plain.LANError() != nil {
		t.Errorf("a node without LAN: Nearby() = %v, LANError() = %v; want nothing", got, plain.LANError())
	}
	svc := testService()
	a := loopbackNode(t, 2, p2p.Options{LAN: true, LANService: svc})
	b := loopbackNode(t, 3, p2p.Options{LAN: true, LANService: svc})
	if err := errors.Join(a.LANError(), b.LANError()); err != nil {
		t.Skipf("mDNS is not available here: %v", err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		// Other nodes of the machine (other tests) may be seen too.
		found := a.Nearby()
		if i := slices.IndexFunc(found, func(n p2p.Nearby) bool { return n.ID == b.Local() }); i >= 0 && len(found[i].Addrs) > 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Skipf("mDNS multicast does not work on this machine: a sees %v", found)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// TestConnectIsNotRefusedByAnEarlierDialFailure pins the root cause of
// TestOpenWindow's failure on CI (run 47319651692: « dial backoff »): a dial
// the host's gate refused leaves a swarm backoff for minutes, and an explicit
// Connect made once the window opens must not be refused by it — the caller
// decides when to try again (an invitation's retries), as forgetDialFailures
// already does for this node's own dial loop. The backoff is added here so
// that the case does not depend on how the refusal reached the swarm.
func TestConnectIsNotRefusedByAnEarlierDialFailure(t *testing.T) {
	a, b := lobbyPair(t, nil)
	id, ok := p2p.LibP2PID(a.Local())
	if !ok {
		t.Fatal("a has no libp2p id")
	}
	backoff := b.Host().Network().(interface{ Backoff() *swarm.DialBackoff }).Backoff()
	for _, s := range loopbackAddrs(a, "/quic-v1") {
		addr, err := ma.NewMultiaddr(s)
		if err != nil {
			t.Fatal(err)
		}
		addr, _ = ma.SplitLast(addr) // the swarm keys its backoff by the address without /p2p
		backoff.AddBackoff(id, addr)
	}
	a.SetOpen(time.Now().Add(time.Hour))
	if err := connect(t, b, a); err != nil {
		t.Fatalf("Connect after an earlier refused dial: %v", err)
	}
}
