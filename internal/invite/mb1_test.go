package invite_test

import (
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/trust"
	limits "github.com/oioio-space/inkwell/protocol"
	pinvite "github.com/oioio-space/inkwell/protocol/invite"
)

// askV2 sends one Ask of the member dev to p's host, answered on w, and reports whether it was answered.
func askV2(t *testing.T, p *project, dev *identity.Device, w transport.LobbyReply) bool {
	return p.host.ServeV2(t.Context(), peerOf(dev), dev.MLDSAPublicKey(), requestV2(invite.KindAsk, invite.Ticket{}, dev.MLDSAPublicKey()), w)
}

// refillTime is the time the refill rate r takes to bring back bytes of the Welcome budget, rounded up (§8.9.5).
func refillTime(bytes int) time.Duration {
	return time.Duration((int64(bytes)*int64(time.Second) + limits.LobbyWelcomeRefillRate - 1) / limits.LobbyWelcomeRefillRate)
}

// budgetOfTwo makes p's member dev hold exactly two Welcomes in its bucket (IV-8, §8.9.5): it spends the full bucket,
// at most B / total Welcomes (more is an overdraw, which fails the test), then lets r bring back two Welcomes' worth.
// It returns a func that asks once as dev, answering on the given stream, and reports whether the Ask was answered.
func budgetOfTwo(t *testing.T, p *project, dev *identity.Device) func(w transport.LobbyReply) bool {
	t.Helper()
	ask := func(w transport.LobbyReply) bool { return askV2(t, p, dev, w) }
	wv, err := pinvite.NewWelcomeV2(p.list)
	if err != nil {
		t.Fatal(err)
	}
	total := wv.Total()
	n := 0
	for ask(&answerLog{}) {
		if n++; n > limits.LobbyWelcomeBudgetBytes/total {
			t.Fatalf("a full bucket served more than B / total = %d Welcomes", limits.LobbyWelcomeBudgetBytes/total)
		}
	}
	p.clock.Advance(refillTime(2 * total))
	return ask
}

var errHeld = errors.New("held, then failed")

// TestMB1_1SupersededAskNotCharged (rule IV-3 with IV-8, §8.9.5): four Asks of one member device that all wait for the
// admission lock are decided as one (the newest, by IV-3; the test asserts that exactly one is answered); the three it superseded are reset without a write and take nothing
// from the bucket, which still serves its second Welcome, then no more. The schedule is fixed: Carol's admission
// holds the lock (blocked in its signature, which then fails, so the list and Bob's Welcome do not change) until the
// four wait, which synctest.Wait observes without any clock. Without IV-3's supersession (mutant F1) two are answered.
func TestMB1_1SupersededAskNotCharged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t)
		bob, carol := testDevice(t), testDevice(t)
		p.member(t, bob)
		ask := budgetOfTwo(t, p, bob)
		tk, err := p.host.Invite(trust.RoleWriter, nil)
		if err != nil {
			t.Fatal(err)
		}
		release := make(chan struct{})
		free := sync.OnceFunc(func() { close(release) })
		defer free() // on a failed check, Carol is released, so the bubble does not end with a blocked goroutine
		// Carol's signature: it waits, then fails, so the list (and Bob's Welcome) stays as it is.
		p.beforeIssue = func(trust.Op) error {
			<-release
			return errHeld
		}
		var wg sync.WaitGroup
		wg.Go(func() { _, _ = serveRaw(t.Context(), p, carol, redeemOf(tk)) })
		synctest.Wait() // Carol holds the admission lock
		logs := make([]*answerLog, 4)
		served := make([]bool, 4)
		for i := range logs {
			logs[i] = &answerLog{}
			wg.Go(func() { served[i] = ask(logs[i]) })
		}
		synctest.Wait()
		if n := invite.DecisionsWaiting(p.host); n != 4 {
			t.Fatalf("%d requests wait for the admission lock, want the four", n)
		}
		free()
		wg.Wait()
		answered := 0
		for i, ok := range served {
			switch {
			case ok:
				answered++
			case len(logs[i].writes) != 0:
				t.Errorf("a superseded request wrote %d objects, want a reset without a write", len(logs[i].writes))
			}
		}
		if answered != 1 {
			t.Errorf("IV-3: four waiting requests of one device were answered %d times, want once (the newest)", answered)
		}
		if !ask(&answerLog{}) || ask(&answerLog{}) {
			t.Error("IV-8: after the four requests the bucket did not serve exactly one more Welcome, two in all: a request that was not answered was charged")
		}
	})
}

// heldReply is a stream whose first write waits until release is closed; entered is closed when it starts waiting.
type heldReply struct {
	answerLog
	entered, release chan struct{}
	once             sync.Once
}

func (r *heldReply) Write(b []byte) (int, error) {
	r.once.Do(func() {
		close(r.entered)
		<-r.release
	})
	return r.answerLog.Write(b)
}

// TestMB1_2StreamingWelcomeHoldsReservation (IV-8, §8.9.5: "réservé à la décision"): a Welcome whose stream has not
// written yet holds its whole reservation, so while it streams the bucket of two Welcomes serves one more request and
// resets the next; once the stream wrote everything, nothing comes back. It runs in a synctest bubble: a change that
// leaves a wait below unanswered fails at once as a deadlock instead of hanging until go test's timeout.
func TestMB1_2StreamingWelcomeHoldsReservation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t)
		bob := testDevice(t)
		p.member(t, bob)
		ask := budgetOfTwo(t, p, bob)
		held := &heldReply{entered: make(chan struct{}), release: make(chan struct{})}
		free := sync.OnceFunc(func() { close(held.release) })
		defer free() // on a failed check, the held stream is released too
		first := make(chan bool, 1)
		go func() { first <- ask(held) }()
		<-held.entered // decided and reserved: the stream is being written, the admission lock released
		if !ask(&answerLog{}) {
			t.Error("IV-8: with one Welcome streaming, the bucket of two did not serve the second")
		}
		if w := (&answerLog{}); ask(w) || len(w.writes) != 0 {
			t.Error("IV-8: with one Welcome streaming and one served, a third was not reset: the streaming one holds no reservation")
		}
		free()
		if !<-first {
			t.Fatal("the held Welcome reported no answer once released")
		}
		if ask(&answerLog{}) {
			t.Error("IV-8: a Welcome written whole gave bytes back")
		}
	})
}
