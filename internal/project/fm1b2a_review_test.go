package project

import (
	"bytes"
	"errors"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/internal/filelock"
)

// FM1b-2a code review: the cases the review round found unproven (gates/FM1b-2a/REVIEW.md, « Code
// review »).

// openLabelled closes p and opens its folder again with every kept label drawn as label.
func openLabelled(t *testing.T, base *os.Root, p *Project, label string) *Project {
	t.Helper()
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	q, err := openWith(base, p.Dir(), hooked(&projHooks{random: func() string { return label }}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.Close() })
	return q
}

// TestSettleKeepsHersWhenFolderDeleted (§14.8 « Reprise »): her file displaced from img/a.png
// waits in the swap folder under the mark (a judge that failed once), then she deletes img/. The
// settlement cannot put it back, nor keep it beside the path: it keeps it under a fallback name
// in the nearest folder that exists (here the project folder), opted out and reported; the mark
// is cleared.
func TestSettleKeepsHersWhenFolderDeleted(t *testing.T) {
	c := blobCase(t)
	plantMark(t, c.p, c.rel, c.next, nil, hersBytes)
	if err := c.p.root.RemoveAll(path.Dir(c.rel)); err != nil {
		t.Fatal(err)
	}
	q := openLabelled(t, c.base, c.p, "FREE2222")
	got := collect(q)
	want := keptPrefix + "FREE2222.png"
	if b := readAt(t, q, want); !bytes.Equal(b, hersBytes) {
		t.Errorf("%s holds %q, want her bytes", want, b)
	}
	if !q.OptedOut(want) {
		t.Errorf("%s is not opted out", want)
	}
	if r := got.all(); len(r) != 1 || r[0] != [2]string{c.rel, want} {
		t.Errorf("reports %q, want (%s, %s)", r, c.rel, want)
	}
	checkClean(t, q, c.rel)
}

// TestSettleKeepsUnnamedSwapFilesWhenARecordIsUnreadable (§14.8 « Reprise »): a record that does
// not decode may be the one whose mark names a swap file of hers; so when one is skipped, the swap
// files no mark names are kept at a visible name, never removed (a temporary of Inkwell's bytes
// kept by mistake is a harmless duplicate, a loss is not).
func TestSettleKeepsUnnamedSwapFilesWhenARecordIsUnreadable(t *testing.T) {
	c := textCase(t)
	if err := c.p.records.Save(ownedKey("lost.md"), []byte("not a record")); err != nil {
		t.Fatal(err)
	}
	if err := c.p.swap.WriteFile(strings.Repeat("C", swapNameLen), hersBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	q := openLabelled(t, c.base, c.p, "FREE2222")
	want := keptPrefix + "FREE2222"
	if b := readAt(t, q, want); !bytes.Equal(b, hersBytes) {
		t.Errorf("%s holds %q, want the unnamed swap file's bytes", want, b)
	}
	if !q.OptedOut(want) {
		t.Errorf("%s is not opted out", want)
	}
	checkClean(t, q, c.rel)
}

// TestCloseWaitsForWriteInFlight (§14.8 « Un seul processus par projet »): Close, called while a
// projection write is held before its publication, does not return until the write is released,
// so the write publishes under the lease; a write after Close answers ErrLeaseLost. No wall
// clock: the held write waits until Close either returns (the fault) or is seen parked on p.mu.
func TestCloseWaitsForWriteInFlight(t *testing.T) {
	c := textCase(t)
	lease := filepath.Join(c.p.Path(), inkwellDir, leaseFile)
	held := func() bool { // a second opener's lock: ErrHeld while c.p holds the lease
		f, err := os.OpenFile(lease, os.O_RDWR, 0)
		if err != nil {
			t.Error(err)
			return false
		}
		defer func() { _ = f.Close() }()
		return errors.Is(filelock.TryLock(f), filelock.ErrHeld)
	}
	closed := make(chan error, 1)
	returnedEarly := false
	c.p.hooks = &projHooks{
		beforePublish: func(string) {
			go func() { closed <- c.p.Close() }()
			for !closeWaitsOnMutex() {
				select {
				case err := <-closed:
					returnedEarly = true
					t.Errorf("Close returned (%v) while a write was held", err)
					return
				default:
					runtime.Gosched()
				}
			}
		},
		afterPublish: func(string) {
			if !held() {
				t.Error("the lease was released while the write was in flight")
			}
		},
	}
	if err := c.write(); err != nil {
		t.Errorf("write during Close = %v, want it to complete under the lease", err)
	}
	if !returnedEarly {
		if err := <-closed; err != nil {
			t.Errorf("Close = %v", err)
		}
	}
	if held() {
		t.Error("the lease is still held after Close")
	}
	c.p.hooks = nil
	if err := c.write(); !errors.Is(err, ErrLeaseLost) {
		t.Errorf("write after Close = %v, want ErrLeaseLost", err)
	}
}

// closeWaitsOnMutex reports whether a goroutine is inside (*Project).Close, in sync.Mutex.Lock.
func closeWaitsOnMutex() bool {
	buf := make([]byte, 1<<20)
	buf = buf[:runtime.Stack(buf, true)]
	for g := range bytes.SplitSeq(buf, []byte("\n\n")) {
		if bytes.Contains(g, []byte("(*Project).Close(")) && bytes.Contains(g, []byte("sync.(*Mutex).Lock")) {
			return true
		}
	}
	return false
}
