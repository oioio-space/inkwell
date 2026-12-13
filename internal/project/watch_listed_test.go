package project

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

// FD-12 (plan FM1a §3.3): Go reports listing changes, never content. These tests watch a project
// with a Listed callback, and wait on the signals of the watcher itself (the listed hook and the
// callback), never on wall-clock silence: a Listed that must come has a ceiling (expect).

// listedProbe carries what the watcher says about the listing.
type listedProbe struct {
	listed chan struct{}   // one per call of the OnListed callback
	why    chan [2]string  // one per time the watcher marked the listing: {reason, path}
	errs   chan error      // injected watcher errors
	log    *syncBuffer     // the log of the watcher
	opens  map[string]bool // content reads of the project's files, by name
	mu     sync.Mutex
}

// syncBuffer is a log buffer safe for the watcher goroutine and the test.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func (lp *listedProbe) opened(name string) bool {
	lp.mu.Lock()
	defer lp.mu.Unlock()
	return lp.opens[name]
}

// startListedWatch runs p.WatchWith with a Listed callback and returns once the first refresh is
// done. maxDirs, when positive, replaces MaxWatchedDirs for the run.
func startListedWatch(t *testing.T, p *Project, maxDirs int) (*probe, *listedProbe) {
	t.Helper()
	lp := &listedProbe{
		listed: make(chan struct{}, 64), why: make(chan [2]string, 4096), errs: make(chan error, 4),
		log: &syncBuffer{}, opens: map[string]bool{},
	}
	pr := newProbe(t, p)
	p.watchHooks.marked = func(why, rel string) { lp.why <- [2]string{why, rel} }
	p.watchHooks.errs = lp.errs
	p.watchHooks.maxDirs = maxDirs
	hook := func(name string) {
		lp.mu.Lock()
		lp.opens[name] = true
		lp.mu.Unlock()
	}
	openHook.Store(&hook)
	t.Cleanup(func() { openHook.Store(nil) })

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- p.WatchWith(ctx, func(rel string) { pr.emit(event{kind: evReported, rel: rel}) }, WatchOptions{
			OnListed: func() { lp.listed <- struct{}{} },
			Log:      slog.New(slog.NewTextHandler(lp.log, nil)),
		})
	}()
	t.Cleanup(func() {
		close(pr.stop)
		cancel()
		if err := <-done; err != nil {
			t.Errorf("WatchWith returned %v after cancel", err)
		}
	})
	expect(t, pr.events, isKind(evWatching), "the first refresh")
	return pr, lp
}

// expectListed waits for the next Listed push.
func expectListed(t *testing.T, lp *listedProbe, what string) {
	t.Helper()
	ceiling := tickCeiling()
	select {
	case <-lp.listed:
	case <-ceiling:
		t.Fatalf("no Listed for %s", what)
	}
}

// expectMark waits until the watcher marked the listing for a reason, and returns the paths it
// marked on the way.
func expectMark(t *testing.T, lp *listedProbe, why, rel string) {
	t.Helper()
	ceiling := tickCeiling()
	for {
		select {
		case m := <-lp.why:
			if m[0] == why && (rel == "" || m[1] == rel) {
				return
			}
		case <-ceiling:
			t.Fatalf("the listing was not marked for %s %q", why, rel)
		}
	}
}

// drainMarks returns what the watcher marked so far, without waiting.
func drainMarks(lp *listedProbe) [][2]string {
	var out [][2]string
	for {
		select {
		case m := <-lp.why:
			out = append(out, m)
		default:
			return out
		}
	}
}

// FD-12: a listed name that appears, goes or is renamed, a folder, and a file Go stops owning while
// it stays on disk, each make the watcher push Listed; a name the list never shows does not.
func TestWatchReportsListing(t *testing.T) {
	base, p := projectWith(t, "= A\n")
	writeUser(t, base, "old.md", "o\n")
	_, lp := startListedWatch(t, p, 0)

	writeUser(t, base, "new.md", "n\n")
	expectMark(t, lp, "name", "new.md")
	expectListed(t, lp, "a name that appears")

	if err := base.Rename("p/new.md", "p/renamed.md"); err != nil {
		t.Fatal(err)
	}
	expectMark(t, lp, "name", "renamed.md")
	expectListed(t, lp, "a name renamed")

	if err := base.Remove("p/renamed.md"); err != nil {
		t.Fatal(err)
	}
	expectMark(t, lp, "name", "renamed.md")
	expectListed(t, lp, "a name that goes")

	// What the list never shows is not news: hidden, temporary, and Inkwell's own folder.
	drainMarks(lp)
	writeUser(t, base, ".hidden", "h\n")
	writeUser(t, base, "save.md.tmp", "t\n")
	writeUser(t, base, ".inkwell/scratch", "s\n")
	writeUser(t, base, "visible.md", "v\n") // the sentinel, which arrives after
	expectMark(t, lp, "name", "visible.md")
	for _, m := range drainMarks(lp) {
		if strings.HasPrefix(m[1], ".") || strings.HasSuffix(m[1], ".tmp") {
			t.Errorf("the listing was marked for %q, which the list never shows", m[1])
		}
	}

	// A file Go stops owning stays on disk and is hers again: the pass has something to do.
	if err := claimFile(p, "visible.md", "v\n", "doc-v", true); err != nil {
		t.Fatal(err)
	}
	drainMarks(lp)
	if err := p.SettleClaim("visible.md", "doc-v", SettleRetired); err != nil {
		t.Fatal(err)
	}
	expectMark(t, lp, "released", "")
}

// FD-12 (review round 1, item 2), WR-4: the size or date of a listed file Go does not own changes the
// listing, with no read of its content; an owned file's edit is the outside-edit path's, not the
// listing's.
func TestListedOnMetadata(t *testing.T) {
	base, p := projectWith(t, "= A\n")
	writeUser(t, base, "hers.md", "one\n")
	pr, lp := startListedWatch(t, p, 0)
	drainMarks(lp)

	writeUser(t, base, "hers.md", "one two three\n") // saved in place: same name, other size
	expectMark(t, lp, "meta", "hers.md")
	expectListed(t, lp, "a size change")
	if lp.opened("hers.md") {
		t.Error("the watcher read a file Go does not own")
	}

	// The owned main.typ is reported as an outside edit, and is not a listing change.
	writeOutside(t, base, "p/main.typ", "= A, edited elsewhere\n")
	expectReport(t, pr, MainFile)
	for _, m := range drainMarks(lp) {
		if m[1] == MainFile {
			t.Errorf("the listing was marked for the owned file: %v", m)
		}
	}
}

// FD-12: a folder that is created is subscribed at its Create event, and what is made in it is
// seen, including what was made before the subscription landed.
func TestWatchSubscribesNewFolder(t *testing.T) {
	base, p := projectWith(t, "= A\n")
	_, lp := startListedWatch(t, p, 0)
	drainMarks(lp)

	writeUser(t, base, "chapters/one/a.md", "a\n") // two new levels at once
	expectMark(t, lp, "name", "chapters/one/a.md")
	expectListed(t, lp, "a file in a new folder")
	drainMarks(lp)

	writeUser(t, base, "chapters/one/b.md", "b\n") // a file in a folder created earlier
	expectMark(t, lp, "name", "chapters/one/b.md")
	expectListed(t, lp, "a file in a folder subscribed on its creation")
	drainMarks(lp)

	writeUser(t, base, "chapters/one/a.md", "a, longer\n")
	expectMark(t, lp, "meta", "chapters/one/a.md")
	expectListed(t, lp, "a size change in a subscribed folder")
}

// FD-12: an overflow of the kernel's queue causes one full pass and a log line, and never stops the
// watcher: a later change is seen, an owned file's outside edit included.
func TestWatchOverflowRelists(t *testing.T) {
	base, p := projectWith(t, "= A\n")
	pr, lp := startListedWatch(t, p, 0)
	drainMarks(lp)

	lp.errs <- fsnotify.ErrEventOverflow
	expectMark(t, lp, "overflow", "")
	expectListed(t, lp, "an overflow")
	if got := lp.log.String(); !strings.Contains(got, "overflow") {
		t.Errorf("the log has no line for the overflow: %q", got)
	}

	// The watcher runs on: a new name, and an outside edit of an owned file, are both seen.
	writeUser(t, base, "after.md", "x\n")
	expectMark(t, lp, "name", "after.md")
	expectListed(t, lp, "a change after the overflow")
	writeOutside(t, base, "p/main.typ", "= A, after the overflow\n")
	expectReport(t, pr, MainFile)
}

// FD-12: past MaxWatchedDirs the folders left over cause one full pass and a log line, and the
// watcher keeps running on the folders it holds.
func TestWatchPastMaxWatchedDirsRelists(t *testing.T) {
	base, p := projectWith(t, "= A\n")
	for _, d := range []string{"a", "b", "c", "d"} {
		writeUser(t, base, d+"/x.md", "x\n")
	}
	pr, lp := startListedWatch(t, p, 3) // the project folder and two more
	expectListed(t, lp, "folders past the bound")
	expectMark(t, lp, "bound", "")
	if got := lp.log.String(); !strings.Contains(got, "MaxWatchedDirs") {
		t.Errorf("the log has no line for the bound: %q", got)
	}
	// The same bound is not told again at every tree change: that would loop with the pass it asks.
	if _, err := p.ApplyTree([]TreeEntry{text("n.md")}); err != nil {
		t.Fatal(err)
	}
	// The watcher still runs: the project folder is held.
	writeOutside(t, base, "p/main.typ", "= A, edited past the bound\n")
	expectReport(t, pr, MainFile)
	writeUser(t, base, "top.md", "t\n")
	expectMark(t, lp, "name", "top.md")
	for _, m := range drainMarks(lp) {
		if m[0] == "bound" {
			t.Errorf("the bound was told again: %v", m)
		}
	}
}

// MaxWatchedDirs is a local bound with a measured value (docs/plans/2026-12-12-fm1a-discovered-files.md
// §3.3, FD-12), under the floor of the kernel's per-user limit and over what ED-13's 256 files need.
func TestMaxWatchedDirsValue(t *testing.T) {
	if MaxWatchedDirs < 2*256 || MaxWatchedDirs > 8192/2 {
		t.Errorf("MaxWatchedDirs = %d, want between %d and %d", MaxWatchedDirs, 2*256, 8192/2)
	}
}

// tickCeiling is the ceiling on a signal of the watcher that must come.
func tickCeiling() <-chan time.Time { return time.After(5 * time.Second) }
