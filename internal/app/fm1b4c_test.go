package app

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
)

// Block FM1b-4c (plan docs/plans/2026-12-17-fm1b4c-holder-wait.md, spec §4.10.2 BN-8): a blob no peer had waits
// the time already waited since its first `missing`, at least 1 s, at most retryNoPeer, and Run wakes when it is due.

// countingBulk counts the messages its node receives from one peer: Carol's count of Bob's asks.
type countingBulk struct {
	transport.Transport
	from transport.PeerID
	n    atomic.Int64
}

func (c *countingBulk) Recv(ctx context.Context) (transport.Event, error) {
	ev, err := c.Transport.Recv(ctx)
	if err == nil && ev.Kind == transport.Message && ev.Peer == c.from {
		c.n.Add(1)
	}
	return ev, err
}

// upperJitter draws every wait at its upper end, w: the tests' schedule is fixed.
func upperJitter(f *Files) { f.jitter = func(w time.Duration) time.Duration { return w } }

// relayed sets up Alice, who holds a blob, Carol, linked to Alice, and Bob, linked to Carol only; Carol's asks from
// Bob are counted. Bob's Files is tuned by tune after upperJitter.
func relayed(t *testing.T, tune func(*Files)) (alice, bob, carol *filesPeer, asks *countingBulk, e project.TreeEntry) {
	t.Helper()
	net := memnet.New(1, memnet.Faults{})
	alice = newFilesPeer(t, net, "a", FilesOptions{Timeout: time.Second})
	asks = &countingBulk{Transport: net.JoinBulk("c"), from: "b"}
	carol = startFilesPeer(t, asks, "c", FilesOptions{Timeout: time.Second}, nil)
	bob = startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{Timeout: time.Second}, func(f *Files) {
		upperJitter(f)
		if tune != nil {
			tune(f)
		}
	})
	net.Link("a", "c")
	net.Link("b", "c")
	e = alice.addBlob(t, "x.bin", data(40_000, 41))
	_ = alice.files.SetReferenced(hashes([]project.TreeEntry{e}))
	synctest.Wait()
	return alice, bob, carol, asks, e
}

// FM1b4c-1: Bob asked Carol before she held the blob; she holds it at 3 s; Bob holds it by 8 s, not at 30 s.
func TestHolderLateReachedSoon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, bob, carol, _, e := relayed(t, nil)
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(3 * time.Second)
		_, _ = carol.files.SetTree([]project.TreeEntry{e})
		time.Sleep(time.Second)
		synctest.Wait()
		if st := carol.files.Status(); st.Stored != 1 {
			t.Fatalf("Carol does not hold the blob at 4 s: %+v", st)
		}
		time.Sleep(4 * time.Second)
		synctest.Wait()
		if st := bob.files.Status(); st.Stored != 1 {
			t.Errorf("Bob does not hold the blob 8 s after his tree, 5 s after Carol: %+v", st)
		}
	})
}

// FM1b4c-2: no peer ever holds the blob: in the first 30 s Bob asks Carol 4 to 8 times (with the jitter at w: at 0, 1,
// 2, 4, 8 and 16 s), neither once per second nor once.
func TestHolderWaitBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, bob, _, asks, e := relayed(t, nil)
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(30 * time.Second)
		synctest.Wait()
		if n := asks.n.Load(); n < 4 || n > 8 {
			t.Errorf("Carol got %d asks from Bob in the first 30 s, want 4 to 8", n)
		}
	})
}

// FM1b4c-3: no peer holds the blob and no peer comes or goes: the wait stops growing at retryNoPeer, so Bob asks
// Carol at least 15 times between 10 and 20 min (one every 30 s: 20).
func TestHolderWaitCapped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, bob, _, asks, e := relayed(t, nil)
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		before := asks.n.Load()
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		if n := asks.n.Load() - before; n < 15 {
			t.Errorf("Carol got %d asks from Bob between 10 and 20 min, want at least 15", n)
		}
	})
}

// FM1b4c-4: a blob that waited for a holder, then arrived with no peer change, leaves its old failure behind; it
// never wakes Run: over the next minute Run pumps at most 5 times, and never 6 times in one instant.
func TestHolderWaitNoSpin(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var counting atomic.Bool
		var pumps atomic.Int64
		var last time.Time
		var inInstant int
		_, bob, carol, _, e := relayed(t, func(f *Files) {
			f.onPump = func(ctx context.Context) {
				if counting.Load() {
					pumps.Add(1)
				}
				// From the start: a loop holds the controlled clock at its instant, so a later check would never run.
				if now := time.Now(); now.Equal(last) {
					inInstant++
				} else {
					last, inInstant = now, 1
				}
				if inInstant > 5 {
					t.Error("Run pumped 6 times in one instant: it loops on a wake-up in the past")
					<-ctx.Done()
				}
			}
		})
		_, _ = bob.files.SetTree([]project.TreeEntry{e})
		time.Sleep(3 * time.Second)
		_, _ = carol.files.SetTree([]project.TreeEntry{e})
		time.Sleep(5 * time.Second)
		synctest.Wait()
		if st := bob.files.Status(); st.Stored != 1 {
			t.Fatalf("Bob does not hold the blob: %+v", st)
		}
		counting.Store(true)
		time.Sleep(time.Minute)
		synctest.Wait()
		if n := pumps.Load(); n > 5 {
			t.Errorf("Run pumped %d times in the minute after the blob arrived, want at most 5", n)
		}
	})
}

// FM1b4c-5: the default draw of a wait w lies in [w/2, w].
func TestHolderWaitJitter(t *testing.T) {
	for _, w := range []time.Duration{time.Second, 7 * time.Second, retryNoPeer} {
		for range 1000 {
			if d := equalJitter(w); d < w/2 || d > w {
				t.Fatalf("equalJitter(%v) = %v, want within [%v, %v]", w, d, w/2, w)
			}
		}
	}
}
