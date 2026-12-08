package p2p_test

import (
	"context"
	"crypto/sha256"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
	"github.com/oioio-space/inkwell/protocol/linkproof"
)

// refusalPair is a node a that takes b for a member and a node b that takes no one for one, whose window lets a stay:
// a's opening is refused for membership (spec §8.7.4, « Trois sortes de refus »). admit decides b's membership.
func refusalPair(t *testing.T, admit *atomic.Bool, window time.Duration) (a, b *p2p.Node) {
	t.Helper()
	s := newSimNet(t)
	a = s.node(t, 1, "1.0.0.1", p2p.Options{})
	b = s.node(t, 2, "1.0.0.2", p2p.Options{Admit: func(transport.PeerID) bool { return admit.Load() }})
	b.SetOpen(time.Now().Add(window))
	s.connect(t, a, b)
	return a, b
}

func connsBetween(a, b *p2p.Node) []network.Conn {
	id, _ := p2p.LibP2PID(b.Local())
	return a.Host().Network().ConnsToPeer(id)
}

// TestMemberRefusalKeepsConnection (P-16, refusal for membership): the refuser resets the opening with the code, and
// the opener parks it: the connection stays, a lobby exchange runs on it past the 15 s an opening is allowed, one
// opening was made, no dial, no event.
func TestMemberRefusalKeepsConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var admit atomic.Bool
		a, b := refusalPair(t, &admit, time.Hour)
		b.HandleLobbyV2(lobbyAnswer(func(context.Context, transport.PeerID, []byte) ([]byte, bool) { return []byte("ok"), true }))
		time.Sleep(20 * time.Second)
		conns := connsBetween(a, b)
		if len(conns) != 1 {
			t.Fatalf("connections after the refusal = %d, want the one that carried it", len(conns))
		}
		if got := a.Openings(); got != 1 {
			t.Errorf("openings = %d, want 1", got)
		}
		if _, err := askLobby(t.Context(), a, b, []byte("hello")); err != nil {
			t.Errorf("lobby exchange on the connection kept after the refusal: %v", err)
		}
		if after := connsBetween(a, b); len(after) != 1 || after[0] != conns[0] {
			t.Error("the connection was closed or replaced")
		}
		expectQuietFor(t, a, time.Second)
	})
}

// TestMemberRefusalRearmedByInbound (R-E4, rule P-17): b takes a for a member later; its own opening is accepted by a,
// whose accepted stream re-arms its parked opening, and both reach PeerUp on the same connection, with no dial.
func TestMemberRefusalRearmedByInbound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var admit atomic.Bool
		a, b := refusalPair(t, &admit, time.Hour)
		time.Sleep(20 * time.Second)
		conns := connsBetween(a, b)
		admit.Store(true)
		b.Expect(a.Local(), linkproof.Expect{Member: true}) // the change offers b the opening it owes (R-E4)
		expectUp(t, a, b)
		if after := connsBetween(a, b); len(after) != 1 || after[0] != conns[0] {
			t.Error("a connection was dialed, or the first one replaced")
		}
		if got := a.Openings(); got != 2 {
			t.Errorf("openings of a = %d, want the refused one and the re-armed one", got)
		}
	})
}

// TestStrangerRefusalGrantsNoTenure (IV-6): the refusal keeps the connection only for as long as its own rule does: the
// window of a stranger ends, and the connection closes with it.
func TestStrangerRefusalGrantsNoTenure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var admit atomic.Bool
		a, b := refusalPair(t, &admit, time.Minute)
		time.Sleep(30 * time.Second)
		if len(connsBetween(a, b)) != 1 {
			t.Fatal("the connection did not survive the refusal inside the window")
		}
		time.Sleep(time.Minute) // the window ends at 60 s
		if n := len(connsBetween(a, b)); n != 0 {
			t.Errorf("connections after the window's end = %d, want 0", n)
		}
	})
}

// TestRefuserNoRetryStorm (spec §8.7.4): nothing retries on its own, however long the refusal stands; each event that
// re-arms the opening makes exactly one opening.
func TestRefuserNoRetryStorm(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var admit atomic.Bool
		a, b := refusalPair(t, &admit, 24*time.Hour)
		time.Sleep(10 * time.Minute)
		if got := a.Openings(); got != 1 {
			t.Fatalf("openings after 10 minutes of refusal = %d, want 1", got)
		}
		key := a.ProvenKey(b.Local())
		pin := sha256.Sum256(key)
		// Three records that differ, and that the connection's proven key satisfies: each is a change, so each re-arms.
		records := []linkproof.Expect{{Member: true}, {Member: true, Key: key}, {Member: true, Key: key, KeySHA256: pin[:]}}
		for rearm := uint64(1); rearm <= 3; rearm++ {
			a.Expect(b.Local(), records[rearm-1]) // an event that re-arms (R-E4), refused again
			time.Sleep(time.Minute)
			if got := a.Openings(); got != 1+rearm {
				t.Errorf("openings after %d re-arms = %d, want %d", rearm, got, 1+rearm)
			}
		}
	})
}
