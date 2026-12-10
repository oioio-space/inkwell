package app

import (
	"context"
	"crypto/ed25519"
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
	"github.com/oioio-space/inkwell/internal/trust"
)

// The joiner's side of block IV1 (spec §8.2.3, rules IV-5 and IV-7).

// lossyLobby closes the connection to the host right after the first exchange succeeds and before it returns, as a
// relayed circuit closing would (NS8): the joiner reads the Welcome and learns nothing of it.
type lossyLobby struct {
	lobbyNode
	mu   sync.Mutex
	lost bool
}

func (l *lossyLobby) CallLobby(ctx context.Context, to transport.PeerID, versions []transport.LobbyVersion, gate transport.LobbyGate, exchange func(transport.LobbyVersion, transport.LobbyStream) error) error {
	err := l.lobbyNode.CallLobby(ctx, to, versions, gate, exchange)
	l.mu.Lock()
	defer l.mu.Unlock()
	if err != nil || l.lost {
		return err
	}
	l.lost = true
	l.Hangup(to)
	return errors.New("connection closed before the Welcome was returned")
}

// TestJoinRetriesAfterLostWelcome: the joiner whose Welcome was lost reconnects, sends its Redeem again and joins,
// and the host signed one Add for it.
func TestJoinRetriesAfterLostWelcome(t *testing.T) {
	host, _ := startHybridRuntime(t, nil)
	guest, _ := startHybridRuntime(t, nil)
	lossy := &lossyLobby{lobbyNode: guest.inv.node}
	guest.inv.node = lossy // before the join: nothing else reads it
	res, err := guest.Session.Join(t.Context(), invitation(t, host))
	if err != nil || !res.Restart {
		t.Fatalf("IV-5 lost Welcome: the join after its Welcome was lost = %+v, %v; want joined", res, err)
	}
	lossy.mu.Lock()
	lost := lossy.lost
	lossy.mu.Unlock()
	if !lost {
		t.Fatal("IV-5 lost Welcome: no reply was lost, the test proves nothing")
	}
	adds := 0
	for _, op := range host.inv.currentList().Since(nil) {
		if op.Kind == trust.OpAdd && op.Subject.Equal(guest.inv.dev.Public()) {
			adds++
		}
	}
	if adds != 1 || host.role(guest) != trust.RoleWriter {
		t.Errorf("IV-5 lost Welcome: the host signed %d Adds for the joiner, role %v; want one, writer", adds, host.role(guest))
	}
}

// windowNode is a lobby node that records each window and each lobby attempt. Its first attempt fails at once as a
// reset stream; the next ones get no answer, and record when their attempt's deadline ended them: the joiner bounds
// the wait for an answer's first byte by the attempt's deadline (spec §8.9.1), then lets a 2.0.0 body run under its
// own delays, so the deadline shows as the instant the stream is given up, not as a deadline of its context.
type windowNode struct {
	mu       sync.Mutex
	windows  []openWindow
	attempts []attempt
}

type openWindow struct {
	at, until time.Time
	peer      transport.PeerID // "" for a window open to every peer (SetOpen)
}

type attempt struct{ sent, deadline time.Time }

func (f *windowNode) Local() transport.PeerID { return "joiner" }
func (f *windowNode) Addrs() []string         { return nil }
func (f *windowNode) Connect(context.Context, transport.PeerID, []string) error {
	return nil
}
func (f *windowNode) Peers() []transport.PeerID        { return nil }
func (f *windowNode) HandleLobbyV2(p2p.LobbyV2Handler) {}

func (f *windowNode) CallLobby(ctx context.Context, _ transport.PeerID, _ []transport.LobbyVersion, _ transport.LobbyGate, _ func(transport.LobbyVersion, transport.LobbyStream) error) error {
	f.mu.Lock()
	i := len(f.attempts)
	f.attempts = append(f.attempts, attempt{sent: time.Now()})
	f.mu.Unlock()
	if i == 0 {
		time.Sleep(time.Second)
		return errors.New("stream reset")
	}
	<-ctx.Done()
	f.mu.Lock()
	f.attempts[i].deadline = time.Now()
	f.mu.Unlock()
	return ctx.Err()
}
func (f *windowNode) Nearby() []p2p.Nearby    { return nil }
func (f *windowNode) Drop(transport.PeerID)   {}
func (f *windowNode) Hangup(transport.PeerID) {}

func (f *windowNode) SetOpen(until time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.windows = append(f.windows, openWindow{at: time.Now(), until: until})
}

func (f *windowNode) Allow(who transport.PeerID, until time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.windows = append(f.windows, openWindow{at: time.Now(), until: until, peer: who})
}

// TestJoinWindowLastsTheRequest (D2): while an Ask is pending no window ends before it does, the window closes once
// it returns, and each attempt waits for its own deadline from its send.
func TestJoinWindowLastsTheRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		root, err := os.OpenRoot(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = root.Close() }()
		dev, err := identity.LoadOrCreate(root)
		if err != nil {
			t.Fatal(err)
		}
		node := &windowNode{}
		inv := &invites{node: node, dev: dev, log: slog.New(slog.DiscardHandler), now: time.Now, chg: &change{}}
		// An Ask names its host by a peer id that holds a key: it compares the host's words with the person's entry.
		hostID := p2p.IDFromKey(ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)).Public().(ed25519.PublicKey))
		start := time.Now()
		_, err = inv.enter(t.Context(), hostID, nil, invite.KindAsk, func(ctx context.Context, _ time.Time) (*invite.Joined, error) {
			return inv.joiner("Zoé").Ask(ctx, hostID, legibleEntry)
		})
		ended := time.Now()
		if !errors.Is(err, invite.ErrNoAnswer) {
			t.Fatalf("enter() = %v, want no answer from the host", err)
		}
		node.mu.Lock()
		defer node.mu.Unlock()
		var host []openWindow
		for _, w := range node.windows {
			switch {
			case w.peer == hostID:
				host = append(host, w)
			case w.until.After(w.at):
				t.Errorf("IV-7 join window: at %v a window opened to %q until %v: a join lets in its host only", w.at.Sub(start), w.peer, w.until.Sub(start))
			}
		}
		if len(host) == 0 {
			t.Fatal("IV-7 join window: the host was never let in")
		}
		for _, w := range host[:len(host)-1] {
			if w.until.Before(ended) {
				t.Errorf("IV-7 join window: at %v the host's window was set to end at %v, before the request ended at %v",
					w.at.Sub(start), w.until.Sub(start), ended.Sub(start))
			}
		}
		if last := host[len(host)-1]; !last.until.IsZero() || last.at.Before(ended) {
			t.Errorf("IV-7 join window: the host's last window = %+v, want closed once the request ended", last)
		}
		if len(node.attempts) != 2 {
			t.Fatalf("IV-5: %d attempts, want 2 (the second starts at 3 s, a third would start past 150 s)", len(node.attempts))
		}
		for i, a := range node.attempts[1:] { // the first fails at once, before its deadline
			if got := a.deadline.Sub(a.sent); got != invite.Deadline(invite.KindAsk) {
				t.Errorf("IV-7 join window: attempt %d waits %v from its send, want its own deadline %v", i+2, got, invite.Deadline(invite.KindAsk))
			}
		}
	})
}
