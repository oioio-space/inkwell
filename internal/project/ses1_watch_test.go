//go:build ses1rule

package project

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
)

// evDisk is a call of OnDisk, among the events of the watcher.
const evDisk eventKind = 100

// SES1 (a), rule AP-2 of the design spec §4.18, with the real watcher: each new state of an owned file another program
// leaves is told, one that returns to the recorded bytes included, and what Inkwell writes is not told again. The
// report to the webview (WR-4) is not in question: watch_test.go has it.
func TestSES1EachStateOnTheDiskIsTold(t *testing.T) {
	c := blobCase(t)
	pr := newProbe(t, c.p)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- c.p.WatchWith(ctx, func(rel string) { pr.emit(event{kind: evReported, rel: rel}) },
			WatchOptions{OnDisk: func(rel string) { pr.emit(event{kind: evDisk, rel: rel}) }})
	}()
	t.Cleanup(func() {
		close(pr.stop)
		cancel()
		if err := <-done; err != nil {
			t.Errorf("WatchWith returned %v after cancel", err)
		}
	})
	expect(t, pr.events, isKind(evWatching), "the first refresh")

	abs := filepath.Join(c.p.Path(), c.rel)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	hers, other := []byte("her version"), []byte("another of hers")
	// step waits for the flush whose decision read state, and counts the calls up to it.
	step := func(name, state string, want int, do func()) {
		t.Helper()
		do()
		read := false
		seen := expect(t, pr.events, func(e event) bool {
			read = read || e.kind == evDecided && e.rel == c.rel && e.hash == state
			return read && e.kind == evFlushed && e.pending == 0
		}, "decision of "+name)
		told := 0
		for _, e := range seen {
			if e.kind == evDisk && e.rel == c.rel {
				told++
			}
		}
		if told != want {
			t.Errorf("SES1-a %s: told %d times, want %d", name, told, want)
		}
	}
	remove := func() { must(os.Remove(abs)) }
	step("the start", hashOf(c.old), 0, func() {})
	step("edited", hashOf(hers), 1, func() { writeAt(t, c.p, c.rel, hers) })
	step("put back", hashOf(c.old), 1, func() { writeAt(t, c.p, c.rel, c.old) })
	step("edited the same way", hashOf(hers), 1, func() { writeAt(t, c.p, c.rel, hers) })
	step("put back again", hashOf(c.old), 1, func() { writeAt(t, c.p, c.rel, c.old) })
	step("deleted", goneMark, 1, remove)
	step("restored", hashOf(c.old), 1, func() { writeAt(t, c.p, c.rel, c.old) })
	step("emptied", emptyHash, 1, func() { writeAt(t, c.p, c.rel, nil) })
	step("restored once emptied", hashOf(c.old), 1, func() { writeAt(t, c.p, c.rel, c.old) })
	step("replaced by a link", unreadMark, 1, func() {
		remove()
		must(os.Symlink("elsewhere", abs))
	})
	step("restored after it", hashOf(c.old), 1, func() {
		remove()
		writeAt(t, c.p, c.rel, c.old)
	})
	release := pr.block(isKind(evFlushed))
	step("Inkwell's own write", hashOf(c.next), 0, func() { must(c.write()) })
	step("bytes taken as the recorded ones before the watcher read them", hashOf(hers), 1, func() {
		writeAt(t, c.p, c.rel, hers)
		must(c.p.Acknowledge(c.rel))
		release()
	})
	step("edited once more", hashOf(other), 1, func() { writeAt(t, c.p, c.rel, other) })
	step("set aside by Inkwell", goneMark, 0, func() {
		out, _, err := c.p.SetAside(c.rel, "ma version", sha256.Sum256(other))
		if err != nil || out != AsideMoved {
			t.Fatal(out, err)
		}
	})
	step("edited over the copy set aside", hashOf(hers), 1, func() { writeAt(t, c.p, c.rel, hers) })
}
