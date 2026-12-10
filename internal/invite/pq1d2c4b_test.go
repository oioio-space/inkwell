package invite_test

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/internal/invite"
)

// TestOnPendingPublishesFullSnapshot checks that each callback receives the actual full snapshot, additions and
// removals are published, and callbacks run without Host.mu held (the callback may query Pending).
func TestOnPendingPublishesFullSnapshot(t *testing.T) {
	p := newProject(t)
	updates := make(chan []invite.Pending, 32)
	cfg := p.config()
	cfg.OnPending = func(rows []invite.Pending) {
		_ = p.host.Pending() // Reentrant: this deadlocks if the publisher holds Host.mu.
		updates <- append([]invite.Pending(nil), rows...)
	}
	p.host = invite.NewHost(cfg)
	p.host.SetVisible(true, "")

	start := func(ctx context.Context, name string) (context.CancelFunc, <-chan error) {
		ctx, cancel := context.WithCancel(ctx)
		result := make(chan error, 1)
		dev := testDevice(t)
		go func() {
			_, err := p.joiner(dev, name).Ask(ctx, peerOf(p.admin), p.hostWords())
			result <- err
		}()
		return cancel, result
	}
	read := func(want func([]invite.Pending) bool) []invite.Pending {
		t.Helper()
		deadline := time.NewTimer(5 * time.Second)
		defer deadline.Stop()
		for {
			select {
			case rows := <-updates:
				if want(rows) {
					return rows
				}
			case <-deadline.C:
				t.Fatal("timed out waiting for the expected OnPending snapshot")
				return nil
			}
		}
	}
	contains := func(rows []invite.Pending, name string) bool {
		return slices.ContainsFunc(rows, func(row invite.Pending) bool { return row.Name == name })
	}

	_, mina := start(context.Background(), "Mina")
	_, noah := start(context.Background(), "Noah")
	two := read(func(rows []invite.Pending) bool {
		return len(rows) == 2 && contains(rows, "Mina") && contains(rows, "Noah")
	})
	for _, row := range two {
		if row.Words == [4]string{} || row.Peer == "" {
			t.Fatalf("OnPending omitted request fields: %+v", row)
		}
	}
	if err := p.host.Answer(two[0].ID, two[0].Words, false, 0); err != nil {
		t.Fatal(err)
	}
	one := read(func(rows []invite.Pending) bool { return len(rows) == 1 })
	if !contains(one, map[bool]string{true: "Noah", false: "Mina"}[two[0].Name == "Mina"]) {
		t.Fatalf("snapshot after answer = %+v, wrong request remains", one)
	}
	if err := p.host.Answer(one[0].ID, one[0].Words, false, 0); err != nil {
		t.Fatal(err)
	}
	read(func(rows []invite.Pending) bool { return len(rows) == 0 })
	for _, result := range []<-chan error{mina, noah} {
		select {
		case err := <-result:
			if err == nil {
				t.Fatal("declined Ask succeeded")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("declined Ask did not finish")
		}
	}

	cancel, cancelled := start(context.Background(), "Cancelled")
	read(func(rows []invite.Pending) bool { return contains(rows, "Cancelled") })
	cancel()
	read(func(rows []invite.Pending) bool { return !contains(rows, "Cancelled") })
	select {
	case err := <-cancelled:
		if err == nil {
			t.Fatal("cancelled Ask succeeded")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled Ask did not finish")
	}

	_, windowed := start(context.Background(), "Windowed")
	read(func(rows []invite.Pending) bool { return contains(rows, "Windowed") })
	p.host.SetVisible(false, "") // Ends the visibility window: every still-waiting Ask ends with NoAnswer.
	read(func(rows []invite.Pending) bool { return len(rows) == 0 })
	select {
	case err := <-windowed:
		if err == nil {
			t.Fatal("Ask whose window ended succeeded")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Ask did not finish when the visibility window ended")
	}
}

// TestOnPendingSnapshotsAreSerialized checks the ordering publish.Lock guarantees: a publisher reads its snapshot after
// it holds the lock. The first two callbacks are held while publishers queue behind them; the first request is then
// refused, and no callback that starts after that may still carry it (a snapshot read before the lock would).
func TestOnPendingSnapshotsAreSerialized(t *testing.T) {
	p := newProject(t)
	entered := make(chan []invite.Pending, 16)
	gates := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
	var calls atomic.Int32
	cfg := p.config()
	cfg.OnPending = func(rows []invite.Pending) {
		n := calls.Add(1)
		entered <- append([]invite.Pending(nil), rows...)
		if n <= 2 {
			<-gates[n-1]
		}
	}
	p.host = invite.NewHost(cfg)
	p.host.SetVisible(true, "")
	ask := func(name string) {
		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)
		dev := testDevice(t)
		go func() { _, _ = p.joiner(dev, name).Ask(ctx, peerOf(p.admin), p.hostWords()) }()
	}
	next := func() []invite.Pending {
		t.Helper()
		select {
		case rows := <-entered:
			return rows
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for a callback")
			return nil
		}
	}
	waitPending := func(n int) []invite.Pending {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			if rows := p.host.Pending(); len(rows) == n {
				return rows
			}
		}
		t.Fatalf("Pending() never showed %d requests", n)
		return nil
	}
	named := func(rows []invite.Pending, name string) int {
		return slices.IndexFunc(rows, func(r invite.Pending) bool { return r.Name == name })
	}

	ask("Mina")
	if rows := next(); len(rows) != 1 {
		t.Fatalf("first snapshot = %+v, want one request", rows)
	}
	ask("Noah") // these two publishers queue behind the held callback
	ask("Oscar")
	three := waitPending(3)
	select {
	case rows := <-entered:
		t.Fatalf("a second callback started while the first ran: %+v", rows)
	case <-time.After(300 * time.Millisecond):
	}
	gates[0] <- struct{}{}
	next() // the second callback, held in turn: it may legitimately still show the first request
	mina := three[named(three, "Mina")]
	if err := p.host.Answer(mina.ID, mina.Words, false, 0); err != nil {
		t.Fatal(err)
	}
	waitPending(2) // the refusal is now in the state; the publishers queued before it have not read it yet
	gates[1] <- struct{}{}
	for range 2 {
		if rows := next(); named(rows, "Mina") >= 0 || len(rows) != 2 {
			t.Fatalf("a callback that started after the refusal carries a stale snapshot %+v", rows)
		}
	}
}

// TestOnExpiredNamesTheRequestThatTimedOut (rule IV-4, ASK-UX): a request nobody answered within T_ask is reported to
// the host's webview, so the person who was asked is told; a request a person declined is not reported. Time is
// controlled: once the request waits, the clock reads T_ask later at the host's next reading of it, so the timer
// fires at once (no real 120 s wait).
func TestOnExpiredNamesTheRequestThatTimedOut(t *testing.T) {
	p := newProject(t)
	var armed, reads atomic.Int32
	cfg := p.config()
	cfg.Now = func() time.Time {
		if armed.Load() == 1 && reads.Add(1) > 1 { // the first reading after arming is the deadline's start
			return p.clock.Now().Add(invite.AskTimeout + time.Second)
		}
		return p.clock.Now()
	}
	pending := make(chan []invite.Pending, 4)
	expired := make(chan invite.Pending, 4)
	cfg.OnPending = func(rows []invite.Pending) {
		if len(rows) == 1 {
			armed.CompareAndSwap(0, 1)
		}
		pending <- rows
	}
	cfg.OnExpired = func(row invite.Pending) { expired <- row }
	p.host = invite.NewHost(cfg)
	p.host.SetVisible(true, "")

	zoe := testDevice(t)
	reply := make(chan invite.Reply, 1)
	go func() { rep, _ := serve(t, p, zoe, invite.Request{Kind: invite.KindAsk, Name: "Zoé"}); reply <- rep }()
	select {
	case row := <-expired:
		if row.Name != "Zoé" || row.Words == [4]string{} {
			t.Fatalf("OnExpired(%+v), want the request of Zoé with its words", row)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a request that timed out was not reported to OnExpired")
	}
	if rep := <-reply; rep.Reason != invite.ReasonNoAnswer {
		t.Fatalf("the timed-out Ask answered %+v, want NoAnswer (nobody decided: never a refusal)", rep)
	}

	// A person's decline is not an expiry.
	q := newProject(t)
	var declinedExpiry atomic.Bool
	qcfg := q.config()
	qcfg.OnExpired = func(invite.Pending) { declinedExpiry.Store(true) }
	q.host = invite.NewHost(qcfg)
	q.host.SetVisible(true, "")
	done := make(chan invite.Reply, 1)
	go func() {
		rep, _ := serve(t, q, testDevice(t), invite.Request{Kind: invite.KindAsk, Name: "Yan"})
		done <- rep
	}()
	row := waitPending(t, q.host, 1)[0]
	if err := q.host.Answer(row.ID, row.Words, false, 0); err != nil {
		t.Fatal(err)
	}
	<-done
	if declinedExpiry.Load() {
		t.Error("a declined request was reported as expired")
	}
}
