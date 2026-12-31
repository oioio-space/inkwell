package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
)

// FM1c-1 (design spec §4.16.1, AR-2; walkthrough UX-FM1c1-2): a copy that cannot be written is tried again, at the next
// tree and after a growing wait, so that a person who frees their disk need not restart the application.

// refusals bounds what a full disk refuses: past it the stand-ins succeed, so that a hot loop, in which virtual time
// never advances, ends and fails the test instead of running it to its timeout.
const refusals = 1000

// fullDisk is a receiver whose visible copies fail while broken is set, for the first limit writes.
type fullDisk struct {
	bob    *filesPeer
	broken atomic.Bool
	writes atomic.Int64
	limit  int64
	// entries is the tree bob was told.
	entries []project.TreeEntry
}

func (d *fullDisk) breakWrites(f *Files) {
	write := f.writeBlob
	f.writeBlob = func(rel string, h [32]byte, src io.Reader) error {
		if d.writes.Add(1) <= d.limit && d.broken.Load() {
			return syscall.ENOSPC
		}
		return write(rel, h, src)
	}
}

// newFullDisk has bob told a tree of one file of alice's, with his disk refusing the copy.
func newFullDisk(t *testing.T) *fullDisk {
	t.Helper()
	net := memnet.New(1, memnet.Faults{})
	alice := newFilesPeer(t, net, "a", FilesOptions{})
	d := &fullDisk{limit: refusals}
	d.broken.Store(true)
	d.bob = startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, d.breakWrites)
	net.Link("a", "b")
	d.entries = []project.TreeEntry{alice.addBlob(t, "big.bin", data(40_000, 51))}
	_ = alice.files.SetReferenced(hashes(d.entries))
	synctest.Wait()
	d.tree()
	return d
}

func (d *fullDisk) tree() {
	_, _ = d.bob.files.SetTree(d.entries)
	synctest.Wait()
}

// awaited is how many paths bob still awaits, after the given time.
func (d *fullDisk) awaited(after time.Duration) int {
	time.Sleep(after)
	synctest.Wait()
	return len(d.bob.files.Status().Awaited)
}

func TestFM1c1AR2FailedCopyIsRetriedAtTheNextTree(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newFullDisk(t)
		if n := d.awaited(0); n != 1 {
			t.Fatalf("awaited = %d, want the refused copy", n)
		}
		d.broken.Store(false)
		d.tree()
		if n := d.awaited(0); n != 0 {
			t.Errorf("awaited = %d after a tree on a healed disk, want the copy written", n)
		}
	})
}

func TestFM1c1AR2FailedCopyIsRetriedByItself(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newFullDisk(t)
		d.broken.Store(false)
		if n := d.awaited(retryNoPeer); n != 0 {
			t.Errorf("awaited = %d on a healed disk, want the copy written within %v", n, retryNoPeer)
		}
	})
}

// The retries of a disk that stays full grow apart: no hot loop.
func TestFM1c1AR2FailedCopyRetriesGrowApart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newFullDisk(t)
		d.awaited(10 * time.Minute)
		if n, most := d.writes.Load(), int64(30); n > most {
			t.Errorf("%d writes in 10 min on a full disk, want at most %d", n, most)
		}
	})
}

// newRefusedCopies has bob hold n files of a tree, with his disk refusing every copy.
func newRefusedCopies(t *testing.T, n int) *fullDisk {
	t.Helper()
	net := memnet.New(1, memnet.Faults{})
	d := &fullDisk{limit: refusals}
	d.broken.Store(true)
	d.bob = startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, d.breakWrites)
	for i := range n {
		d.put(t, fmt.Sprintf("f%03d.bin", i))
	}
	d.tree()
	return d
}

// One wait serves all the refused copies: few try the disk, and one written lets the others go.
func TestFM1c1AR2RefusedCopiesAreAllWrittenWithinOneWaitOfTheHeal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newRefusedCopies(t, 300)
		d.awaited(5 * time.Minute)
		before := d.writes.Load()
		if n := d.awaited(time.Minute); n != 300 {
			t.Fatalf("awaited = %d on a full disk, want the 300 refused copies", n)
		}
		if n, most := d.writes.Load()-before, int64(3*maxFetching); n > most {
			t.Errorf("%d writes a minute on a full disk, want at most %d", n, most)
		}
		d.broken.Store(false)
		if n := d.awaited(retryNoPeer); n != 0 {
			t.Errorf("awaited = %d one wait after the disk healed, want none", n)
		}
		// The success ended the wait: a later fault starts again from the shortest one.
		d.broken.Store(true)
		d.put(t, "later.bin")
		d.tree()
		d.broken.Store(false)
		if n := d.awaited(2 * minHolderWait); n != 0 {
			t.Errorf("awaited = %d after a new fault healed, want it written within %v", n, 2*minHolderWait)
		}
	})
}

// put has bob hold one more file, listed by the tree he is told next.
func (d *fullDisk) put(t *testing.T, rel string) {
	t.Helper()
	body := []byte(rel)
	h, err := d.bob.files.blobs.PutBytes(body)
	if err != nil {
		t.Fatal(err)
	}
	d.entries = append(d.entries, project.TreeEntry{Path: rel, Type: project.NodeBlob, Hash: h, Size: int64(len(body))})
}

// warnings counts the warnings logged.
type warnings struct {
	slog.Handler
	n atomic.Int64
}

func (w *warnings) Enabled(_ context.Context, l slog.Level) bool { return l >= slog.LevelWarn }

func (w *warnings) Handle(context.Context, slog.Record) error {
	w.n.Add(1)
	return nil
}

// fullStore is a receiver of n versions that already failed to be written, whose store has no room left.
type fullStore struct {
	bob     *filesPeer
	asks    atomic.Int64 // attempts: each asks the free space once
	warns   warnings
	entries []project.TreeEntry
}

// newFullStore tells bob the tree of n versions his disk refused before. Past refusals attempts the disk has room, so
// that a hot loop ends.
func newFullStore(t *testing.T, n int) *fullStore {
	t.Helper()
	d := &fullStore{warns: warnings{Handler: slog.DiscardHandler}, entries: make([]project.TreeEntry, n)}
	for i := range d.entries {
		d.entries[i] = project.TreeEntry{
			Path: fmt.Sprintf("f%05d.bin", i), Type: project.NodeBlob, Hash: sha256.Sum256(fmt.Append(nil, i)), Size: 1000,
		}
	}
	o := FilesOptions{}
	o.Blob.FreeSpace = func() (uint64, error) {
		if d.asks.Add(1) > refusals {
			return 1 << 62, nil
		}
		return 0, nil
	}
	net := memnet.New(1, memnet.Faults{})
	d.bob = startFilesPeer(t, net.JoinBulk("b"), "b", o, func(f *Files) {
		f.log = slog.New(&d.warns)
		for _, e := range d.entries {
			f.failed[blob.Ref{Hash: e.Hash, Size: e.Size}] = failure{since: f.now(), unwritable: true}
		}
	})
	d.tree()
	return d
}

func (d *fullStore) tree() {
	_, _ = d.bob.files.SetTree(d.entries)
	synctest.Wait()
}

// attempts is how many attempts were made during the given time.
func (d *fullStore) attempts(during time.Duration) int64 {
	before := d.asks.Load()
	time.Sleep(during)
	synctest.Wait()
	return d.asks.Load() - before
}

// A full disk is one cause, however many files it stops: the attempts are bounded per wait of the disk, not per file.
func TestFM1c1AR2FiveHundredFailedCopiesShareTheWaitOfTheDisk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newFullStore(t, 500)
		if n := d.asks.Load(); n > maxFetching {
			t.Fatalf("%d attempts at the first tree, want at most %d", n, maxFetching)
		}
		// The waits grow 1, 2, 4, 8, 16 then 30 s: at most 6 end within the first minute, 3 within each next one.
		for minute, most := range []int64{6 * maxFetching, 3 * maxFetching, 3 * maxFetching} {
			if n := d.attempts(time.Minute); n > most {
				t.Fatalf("minute %d: %d attempts, want at most %d", minute+1, n, most)
			}
		}
		before := d.asks.Load()
		d.tree()
		if n := d.asks.Load() - before; n == 0 || n > maxFetching {
			t.Errorf("%d attempts at a new tree, want 1 to %d", n, maxFetching)
		}
		if w, most := d.warns.n.Load(), d.asks.Load()/maxFetching; w == 0 || w > most {
			t.Errorf("%d warnings for %d attempts, want one per wait of the disk, at most %d", w, d.asks.Load(), most)
		}
	})
}

// Copies that can never be written must not keep the others from their turn: those tried longest ago try first.
func TestFM1c1AR2PathsNeverWritableDoNotStarveAHealedOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const never = 4 * maxFetching
		net := memnet.New(1, memnet.Faults{})
		var mu sync.Mutex
		var healed string
		var tried []string // the paths written to, in order
		b := startFilesPeer(t, net.JoinBulk("b"), "b", FilesOptions{}, func(f *Files) {
			write := f.writeBlob
			f.writeBlob = func(rel string, h [32]byte, src io.Reader) error {
				mu.Lock()
				tried = append(tried, rel)
				refuse := len(tried) <= refusals && rel != healed
				mu.Unlock()
				if refuse {
					return syscall.ENOSPC
				}
				return write(rel, h, src)
			}
		})
		entries := make([]project.TreeEntry, never+1)
		for i := range entries {
			rel, body := fmt.Sprintf("f%03d.bin", i), fmt.Append(nil, "file ", i)
			h, err := b.files.blobs.PutBytes(body)
			if err != nil {
				t.Fatal(err)
			}
			entries[i] = project.TreeEntry{Path: rel, Type: project.NodeBlob, Hash: h, Size: int64(len(body))}
		}
		_, _ = b.files.SetTree(entries)
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		// Healed: a path the last round left out, which an order that repeats that round never reaches.
		mu.Lock()
		last := tried[len(tried)-maxFetching:]
		healed = entries[slices.IndexFunc(entries, func(e project.TreeEntry) bool { return !slices.Contains(last, e.Path) })].Path
		mu.Unlock()
		time.Sleep((never/maxFetching + 1) * retryNoPeer)
		synctest.Wait()
		if n := len(b.files.Status().Awaited); n != never {
			t.Errorf("awaited = %d, want the %d copies never writable, the healed one written", n, never)
		}
	})
}
