package project

import (
	"context"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The watch tests wait on signals from the watcher itself (watchHooks), never
// on wall-clock silence: a report that must come has a ceiling (expect), and
// "nothing was reported" is read off the events that led to a later signal.

type eventKind int

const (
	evWatching eventKind = iota // the first refresh is done
	evDecided                   // one decision, after its single read
	evFlushed                   // the end of one flush
	evReported                  // onExternal was called
)

// event is one observation of the watcher, in the order it happened.
type event struct {
	kind              eventKind
	rel               string
	hash              string // evDecided: what the decision's read found
	report            bool   // evDecided: the decision reports rel
	consumed, pending int    // evFlushed
	checked, reported []string
}

// gate blocks the watching goroutine after the event that satisfies when.
type gate struct {
	when    func(event) bool
	release chan struct{}
}

// probe runs Watch on a Project and carries the watcher's events.
type probe struct {
	events chan event
	stop   chan struct{} // unblocks every hook at the end of the test
	gate   atomic.Pointer[gate]
}

// emit publishes e, then holds the watching goroutine if an armed gate wants e.
func (pr *probe) emit(e event) {
	select {
	case pr.events <- e:
	case <-pr.stop:
		return
	}
	if g := pr.gate.Load(); g != nil && g.when(e) && pr.gate.CompareAndSwap(g, nil) {
		select {
		case <-g.release:
		case <-pr.stop:
		}
	}
}

// block holds the watching goroutine right after the next event that satisfies
// when, until the returned release is called. Arm it before the action that
// provokes that event.
func (pr *probe) block(when func(event) bool) (release func()) {
	g := &gate{when: when, release: make(chan struct{})}
	pr.gate.Store(g)
	return sync.OnceFunc(func() { close(g.release) })
}

func isKind(k eventKind) func(event) bool {
	return func(e event) bool { return e.kind == k }
}

// newProbe wires p's hooks; run starts the watcher. The watcher is stopped,
// and waited for, when the test ends.
func newProbe(t *testing.T, p *Project) *probe {
	t.Helper()
	pr := &probe{events: make(chan event, 4096), stop: make(chan struct{})}
	p.watchHooks = &watchHooks{
		watching: func() { pr.emit(event{kind: evWatching}) },
		decided: func(rel, hash string, report bool) {
			pr.emit(event{kind: evDecided, rel: rel, hash: hash, report: report})
		},
		flushed: func(consumed int, checked, reported []string, pending int) {
			pr.emit(event{
				kind: evFlushed, consumed: consumed, pending: pending,
				checked: slices.Clone(checked), reported: slices.Clone(reported),
			})
		},
	}
	return pr
}

func (pr *probe) run(t *testing.T, p *Project) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- p.Watch(ctx, func(rel string) { pr.emit(event{kind: evReported, rel: rel}) }) }()
	t.Cleanup(func() {
		close(pr.stop)
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Watch returned %v after cancel", err)
		}
	})
}

// startWatch runs p.Watch and returns once its first refresh is done.
func startWatch(t *testing.T, p *Project) *probe {
	t.Helper()
	pr := newProbe(t, p)
	pr.run(t, p)
	expect(t, pr.events, isKind(evWatching), "the first refresh")
	return pr
}

// settle waits for the flush that follows the start-up refresh, which checks
// the files Watch found; it fails if that flush reports anything.
func (pr *probe) settle(t *testing.T) {
	t.Helper()
	seen := expect(t, pr.events, isKind(evFlushed), "the start-up flush")
	if got := reportsIn(seen); len(got) != 0 {
		t.Fatalf("the start-up flush reported %q, want nothing", got)
	}
}

// expect reads events up to and including the first that satisfies match, and
// returns them all. A timer is allowed here and nowhere else in this file: it
// is the ceiling on a signal that must come.
func expect(t *testing.T, events <-chan event, match func(event) bool, what string) []event {
	t.Helper()
	var seen []event
	ceiling := time.After(5 * time.Second)
	for {
		select {
		case e := <-events:
			seen = append(seen, e)
			if match(e) {
				return seen
			}
		case <-ceiling:
			t.Fatalf("no %s", what)
		}
	}
}

// reportsIn returns the files reported among events.
func reportsIn(events []event) []string {
	var out []string
	for _, e := range events {
		if e.kind == evReported {
			out = append(out, e.rel)
		}
	}
	return out
}

// expectReport waits for the next report and returns it with the events that
// led to it; it fails on a report of another file than rel.
func expectReport(t *testing.T, pr *probe, rel string) []event {
	t.Helper()
	seen := expect(t, pr.events, isKind(evReported), "report of "+rel)
	if got := reportsIn(seen); !slices.Equal(got, []string{rel}) {
		t.Fatalf("reported %q, want exactly [%q]", got, rel)
	}
	return seen
}

// decidedHash returns the hash of the last decision of rel among events.
func decidedHash(t *testing.T, events []event, rel string) string {
	t.Helper()
	for _, e := range slices.Backward(events) {
		if e.kind == evDecided && e.rel == rel {
			return e.hash
		}
	}
	t.Fatalf("no decision of %q among %d events", rel, len(events))
	return ""
}

// notifiedHash returns the hash p last reported for rel.
func notifiedHash(p *Project, rel string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.notified[rel]
}

func writeOutside(t *testing.T, base *os.Root, name, text string) {
	t.Helper()
	if err := base.WriteFile(name, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func projectWith(t *testing.T, text string) (*os.Root, *Project) {
	t.Helper()
	base := newBase(t)
	p := create(t, base, "p")
	if err := p.WriteProjection(MainFile, []byte(text)); err != nil {
		t.Fatal(err)
	}
	return base, p
}

func TestExternalEditNotified(t *testing.T) {
	base, p := projectWith(t, "= A\n")
	pr := startWatch(t, p)
	pr.settle(t)

	releaseFlush := pr.block(func(e event) bool { return e.kind == evFlushed && len(e.reported) > 0 })
	writeOutside(t, base, "p/main.typ", "= A, edited elsewhere\n")
	seen := expectReport(t, pr, MainFile)
	h1 := decidedHash(t, seen, MainFile)
	flushed := expect(t, pr.events, isKind(evFlushed), "the flush of the report")
	c0 := flushed[len(flushed)-1].consumed

	// The same content, saved again while the watcher is held after report 1
	// (so none of its events was read yet), is not news.
	writeOutside(t, base, "p/main.typ", "= A, edited elsewhere\n")
	releaseFlush()
	checked := expect(t, pr.events, func(e event) bool {
		return e.kind == evFlushed && e.consumed > c0 && e.pending == 0
	}, "a settled flush after the second save")
	if got := reportsIn(checked); len(got) != 0 {
		t.Fatalf("the same content was reported again: %q", got)
	}
	if got := decidedHash(t, checked, MainFile); got != h1 {
		t.Fatalf("last decision read %q, want the reported content %q", got, h1)
	}
	for _, e := range checked {
		if e.kind == evFlushed && !slices.Equal(e.checked, []string{MainFile}) && len(e.checked) > 0 {
			t.Errorf("a flush checked %q, want only main.typ", e.checked)
		}
	}

	// A new content is.
	writeOutside(t, base, "p/main.typ", "= A, edited again\n")
	expectReport(t, pr, MainFile)
}

// TestTruncateThenWriteIsOneEdit covers a writer that truncates the file and
// writes it only after a flush saw the empty file: the empty file is held, not
// reported, and rewriting the same content is not news.
func TestTruncateThenWriteIsOneEdit(t *testing.T) {
	base, p := projectWith(t, "= A\n")
	pr := startWatch(t, p)
	pr.settle(t)

	releaseFlush := pr.block(isKind(evFlushed))
	f, err := base.OpenFile("p/main.typ", os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	seen := expect(t, pr.events, isKind(evFlushed), "the flush that saw the truncate")
	if got := reportsIn(seen); len(got) != 0 {
		t.Fatalf("the empty file was reported: %q", got)
	}
	if last := seen[len(seen)-1]; last.pending != 1 {
		t.Fatalf("pending after the truncate's flush = %d, want 1 (held)", last.pending)
	}

	if _, err := f.WriteString("= A\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	releaseFlush()
	seen = expect(t, pr.events, func(e event) bool { return e.kind == evFlushed && e.pending == 0 }, "the flush after the write")
	if got := reportsIn(seen); len(got) != 0 {
		t.Fatalf("the rewritten content was reported: %q", got)
	}
}

// TestEmptiedFileIsReported checks that a file still empty at the decision
// after the hold is reported (WR-2).
func TestEmptiedFileIsReported(t *testing.T) {
	base, p := projectWith(t, "= A\n")
	pr := startWatch(t, p)
	pr.settle(t)

	writeOutside(t, base, "p/main.typ", "")
	expectReport(t, pr, MainFile)
}

// TestWatchDecidesOnOneRead (WR-1): the decision uses the one read it made. The
// watcher is held right after that read, the file is truncated under it, and
// the decision must still be the one its read called for: reported once, with
// the content it read, and the save that finishes later is not news again.
func TestWatchDecidesOnOneRead(t *testing.T) {
	const text = "= A, edited elsewhere\n"
	decision := func(e event) bool { return e.kind == evDecided && e.hash != "" }

	// truncateUnderDecision runs the common part once the decision is held
	// after its read: truncate, let the decision finish, hold the flush, finish
	// the save, and check that nothing but the decision's own read was reported.
	truncateUnderDecision := func(t *testing.T, base *os.Root, pr *probe, p *Project, releaseDecision func(), seen []event) {
		t.Helper()
		d := seen[len(seen)-1]
		if d.hash == emptyHash {
			t.Fatalf("the decision read the empty file, want the saved content")
		}
		releaseFlush := pr.block(func(e event) bool { return e.kind == evFlushed && len(e.reported) > 0 })
		f, err := base.OpenFile("p/main.typ", os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		releaseDecision()
		flushed := expect(t, pr.events, isKind(evFlushed), "the flush of the decision")
		if got := reportsIn(flushed); !slices.Equal(got, []string{MainFile}) {
			t.Fatalf("reports after the truncate under the decision = %q, want [main.typ]", got)
		}
		if got := notifiedHash(p, MainFile); got != d.hash {
			t.Fatalf("recorded %q as reported, but the decision read %q: it decided on a second read", got, d.hash)
		}
		if !d.report {
			t.Fatalf("the decision that read %q did not report it", d.hash)
		}
		c0 := flushed[len(flushed)-1].consumed

		writeOutside(t, base, "p/main.typ", text)
		releaseFlush()
		after := expect(t, pr.events, func(e event) bool {
			return e.kind == evFlushed && e.consumed > c0 && e.pending == 0
		}, "a settled flush after the save finished")
		if got := reportsIn(after); len(got) != 0 {
			t.Fatalf("the finished save was reported again: %q", got)
		}
	}

	t.Run("startup", func(t *testing.T) {
		base, p := projectWith(t, "= A\n")
		writeOutside(t, base, "p/main.typ", text) // edited while closed
		pr := newProbe(t, p)
		release := pr.block(decision)
		pr.run(t, p)
		seen := expect(t, pr.events, decision, "decision of the start-up edit")
		truncateUnderDecision(t, base, pr, p, release, seen)
	})

	t.Run("flush", func(t *testing.T) {
		base, p := projectWith(t, "= A\n")
		pr := startWatch(t, p)
		pr.settle(t)
		release := pr.block(decision)
		writeOutside(t, base, "p/main.typ", text)
		seen := expect(t, pr.events, decision, "decision of the outside save")
		truncateUnderDecision(t, base, pr, p, release, seen)
	})
}

// TestExternalEditViaRename covers editors that save by writing a temporary
// file and renaming it over the original.
func TestExternalEditViaRename(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	if err := p.WriteProjection(MainFile, []byte("x")); err != nil {
		t.Fatal(err)
	}
	pr := startWatch(t, p)

	writeOutside(t, base, "p/.main.typ.swp", "saved by an editor")
	if err := base.Rename("p/.main.typ.swp", "p/main.typ"); err != nil {
		t.Fatal(err)
	}
	expectReport(t, pr, MainFile)
}

func TestExternalEditWhileClosedNotified(t *testing.T) {
	base, p := projectWith(t, "x")
	writeOutside(t, base, "p/main.typ", "edited offline")
	pr := newProbe(t, p)
	pr.run(t, p)
	expectReport(t, pr, MainFile)
}

func TestProjectionIgnoresOwnWrites(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	pr := startWatch(t, p)

	// Prove the watcher is live: an outside edit is reported, then acknowledged.
	writeOutside(t, base, "p/main.typ", "outside")
	expectReport(t, pr, MainFile)
	flushed := expect(t, pr.events, isKind(evFlushed), "the flush of the report")
	c0 := flushed[len(flushed)-1].consumed
	if err := p.Acknowledge(MainFile); err != nil {
		t.Fatal(err)
	}

	for _, text := range []string{"one", "two", "three", ""} {
		if err := p.WriteProjection(MainFile, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	own := expect(t, pr.events, func(e event) bool {
		return e.kind == evFlushed && e.consumed > c0 && e.pending == 0
	}, "a settled flush after the own writes")
	if got := reportsIn(own); len(got) != 0 {
		t.Fatalf("Inkwell's own writes were reported: %q", got)
	}
	if got, want := decidedHash(t, own, MainFile), hashOf(nil); got != want {
		t.Fatalf("last decision read %q, want the last own write %q", got, want)
	}

	// The same text as the one we published earlier, written from outside, is
	// still news once Inkwell has moved on.
	if err := p.WriteProjection(MainFile, []byte("current")); err != nil {
		t.Fatal(err)
	}
	writeOutside(t, base, "p/main.typ", "outside")
	seen := expectReport(t, pr, MainFile)
	if got, want := decidedHash(t, seen, MainFile), hashOf([]byte("outside")); got != want {
		t.Fatalf("the report came from a read of %q, want the outside content %q", got, want)
	}
}

// TestWatchIgnoresOtherFiles is the sentinel: files that are not owned come
// and go, then an owned file is edited; the watcher reports that one only and
// never looks at the others.
func TestWatchIgnoresOtherFiles(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	pr := startWatch(t, p)

	writeOutside(t, base, "p/notes.txt", "not ours")
	if err := base.Remove("p/notes.txt"); err != nil {
		t.Fatal(err)
	}
	writeOutside(t, base, "p/main.typ", "edited")
	seen := expectReport(t, pr, MainFile)
	for _, e := range seen {
		if e.kind == evFlushed && slices.ContainsFunc(e.checked, func(rel string) bool { return rel != MainFile }) {
			t.Errorf("a flush checked %q, want only main.typ", e.checked)
		}
		if e.kind == evDecided && e.rel != MainFile {
			t.Errorf("a decision on %q, want only main.typ", e.rel)
		}
	}
}

// TestDeletedFileNotified checks that a file Inkwell wrote and that is removed
// outside is reported once, and reported again after it came back and went.
func TestDeletedFileNotified(t *testing.T) {
	base, p := projectWith(t, "= A\n")
	pr := startWatch(t, p)

	if err := base.Remove("p/main.typ"); err != nil {
		t.Fatal(err)
	}
	expectReport(t, pr, MainFile)

	// Back with the content Inkwell wrote: not news; a second deletion is.
	writeOutside(t, base, "p/main.typ", "= A\n")
	back := expect(t, pr.events, func(e event) bool {
		return e.kind == evDecided && e.rel == MainFile && e.hash != goneMark
	}, "decision of the file that came back")
	if got := reportsIn(back); len(got) != 0 {
		t.Fatalf("the first deletion was reported again, or the file that came back with the same content was: %q", got)
	}
	if d := back[len(back)-1]; d.report {
		t.Fatalf("the file that came back with the content Inkwell wrote was reported (hash %q)", d.hash)
	}
	if err := base.Remove("p/main.typ"); err != nil {
		t.Fatal(err)
	}
	expectReport(t, pr, MainFile)
}
