package app

import (
	"bytes"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
)

// fakeClock is a clock the test moves.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// revivalPeer is a device whose store holds blobs it was not told about (arrivals: no PutBlob, so no mark), on a
// clock the test moves.
func revivalPeer(t *testing.T) (*arrival, *fakeClock) {
	t.Helper()
	clock := &fakeClock{now: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)}
	a := newArrival(t, memnet.New(1, memnet.Faults{}), "a", FilesOptions{Blob: blob.Options{Now: clock.Now}}, false)
	return a, clock
}

// BN-13 step 1 (RestoreUnrevived, RestoreHistoricSize): ReviveBlob of a stored blob answers the size the store holds,
// never one the caller gave (it takes none); it marks the blob referenced for an hour as PutBlob does, until a
// SetReferenced names it (the index has caught up), whatever the index says before.
func TestReviveBlobHeldMarksRecent(t *testing.T) {
	content := data(3000, 7)
	t.Run("stored-size", func(t *testing.T) {
		a, _ := revivalPeer(t)
		h := a.stored(t, "pic.png", content).Hash
		size, err := a.files.ReviveBlob(h)
		want, serr := a.files.Blobs().Size(blob.Hash(h))
		if err != nil || serr != nil || size != want || size != int64(len(content)) {
			t.Errorf("ReviveBlob = %d, %v; want the store's size %d (%v) = %d", size, err, want, serr, len(content))
		}
	})
	t.Run("referenced", func(t *testing.T) {
		a, clock := revivalPeer(t)
		h := a.stored(t, "pic.png", content).Hash
		if err := a.files.SetReferenced(nil); err != nil { // the index is known and names nothing
			t.Fatal(err)
		}
		if a.files.referenced(blob.Hash(h)) {
			t.Fatal("a stored blob nothing refers to is referenced before the revival")
		}
		if _, err := a.files.ReviveBlob(h); err != nil {
			t.Fatal(err)
		}
		clock.advance(59 * time.Minute)
		if !a.files.referenced(blob.Hash(h)) {
			t.Error("a revived blob is not referenced at 59 minutes")
		}
		clock.advance(2 * time.Minute)
		if a.files.referenced(blob.Hash(h)) {
			t.Error("a revived blob is still referenced at 61 minutes: the mark lasts an hour")
		}
	})
	t.Run("indexed", func(t *testing.T) {
		a, _ := revivalPeer(t)
		h := a.stored(t, "pic.png", content).Hash
		if _, err := a.files.ReviveBlob(h); err != nil {
			t.Fatal(err)
		}
		if err := a.files.SetReferenced([][bridge.HashSize]byte{h}); err != nil {
			t.Fatal(err)
		}
		a.files.mu.Lock()
		_, marked := a.files.recent[blob.Hash(h)]
		a.files.mu.Unlock()
		if marked {
			t.Error("the mark outlives a SetReferenced that names the blob")
		}
		if err := a.files.SetReferenced(nil); err != nil {
			t.Fatal(err)
		}
		if a.files.referenced(blob.Hash(h)) {
			t.Error("a blob the index no longer names is referenced by a mark the index ended")
		}
	})
}

// BN-13 step 1: a hash the store lacks is an error wrapping blob.ErrNotFound, with size 0; nothing is marked and the
// store is unchanged.
func TestReviveBlobMissing(t *testing.T) {
	a, _ := revivalPeer(t)
	held := a.stored(t, "pic.png", data(500, 1)).Hash
	before, err := a.files.Blobs().List()
	if err != nil {
		t.Fatal(err)
	}
	missing := [bridge.HashSize]byte(blob.HashOf(data(500, 2)))
	size, err := a.files.ReviveBlob(missing)
	if !errors.Is(err, blob.ErrNotFound) || size != 0 {
		t.Errorf("ReviveBlob of a missing blob = %d, %v; want 0 and blob.ErrNotFound", size, err)
	}
	a.files.mu.Lock()
	marks := len(a.files.recent)
	a.files.mu.Unlock()
	if marks != 0 {
		t.Errorf("%d blobs marked recent by a revival that found nothing", marks)
	}
	if after, err := a.files.Blobs().List(); err != nil || len(after) != len(before) || !a.files.Blobs().Has(blob.Hash(held)) {
		t.Errorf("the store changed: %v then %v (%v)", before, after, err)
	}
}

// BN-13 (RestoreUnrevived): a blob unreferenced for longer than the collection's age, with the index known, is
// removed by a pass; revived just before, the same pass keeps it, bytes intact.
func TestReviveSurvivesGCPass(t *testing.T) {
	content := data(2000, 3)
	run := func(t *testing.T, revive bool) (kept bool, a *arrival, h [bridge.HashSize]byte) {
		a, clock := revivalPeer(t)
		h = a.stored(t, "pic.png", content).Hash
		other := [bridge.HashSize]byte(blob.HashOf([]byte("another")))
		if err := a.files.SetReferenced([][bridge.HashSize]byte{other}); err != nil {
			t.Fatal(err)
		}
		a.files.collect() // the first pass sees the blob unreferenced and marks the date
		clock.advance(blob.UnreferencedTTL + 24*time.Hour)
		if revive {
			if _, err := a.files.ReviveBlob(h); err != nil {
				t.Fatal(err)
			}
		}
		a.files.collect()
		return a.files.Blobs().Has(blob.Hash(h)), a, h
	}
	t.Run("revived", func(t *testing.T) {
		kept, a, h := run(t, true)
		if !kept {
			t.Fatal("the pass removed a revived blob")
		}
		r, _, err := a.files.Blobs().Reader(blob.Hash(h))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = r.Close() }()
		var got bytes.Buffer
		if _, err := got.ReadFrom(r); err != nil || !bytes.Equal(got.Bytes(), content) {
			t.Errorf("revived blob bytes = %d bytes, %v; want the %d stored", got.Len(), err, len(content))
		}
	})
	t.Run("not-revived", func(t *testing.T) { // the control: the same setting removes the blob
		if kept, _, _ := run(t, false); kept {
			t.Error("the pass kept an unreferenced blob past the age: the test does not show the revival")
		}
	})
}

// BN-12: BlobsHeld answers, one per hash in the order asked, whether the store holds the blob, held and missing mixed,
// a hash repeated; one stat per hash, no blob read.
func TestBlobsHeld(t *testing.T) {
	a, _ := revivalPeer(t)
	one := a.stored(t, "a.png", data(300, 1)).Hash
	two := a.stored(t, "b.png", data(300, 2)).Hash
	absent := [bridge.HashSize]byte(blob.HashOf(data(300, 3)))
	asked := [][bridge.HashSize]byte{absent, one, two, absent, two}
	got, err := a.files.BlobsHeld(asked)
	if want := []bool{false, true, true, false, true}; err != nil || len(got) != len(want) || !equalBools(got, want) {
		t.Errorf("BlobsHeld = %v, %v; want %v", got, err, want)
	}
	if got, err := a.files.BlobsHeld(nil); err != nil || len(got) != 0 {
		t.Errorf("BlobsHeld of none = %v, %v; want none", got, err)
	}
}

func equalBools(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// BN-10, BN-13 (RestoreWritesDisk's alternative): versions A, B, then A again of one blob node, every blob stored: the
// visible copy holds A, then B, then A again, byte for byte; the third tree is not taken for « already written », and
// the revival of A in between writes no file.
func TestRestoreABARewrites(t *testing.T) {
	a, _ := revivalPeer(t)
	w := a.countWrites(nil)
	verA, verB := data(2500, 4), data(2600, 5)
	ea := a.stored(t, "pic.png", verA)
	eb := a.stored(t, "pic.png", verB)
	check := func(step string, want []byte, writes int) {
		t.Helper()
		if got, err := a.read(t, "pic.png"); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s: pic.png = %d bytes, %v; want the %d bytes of its version", step, len(got), err, len(want))
		}
		if _, ok := w.count("pic.png"); ok != writes {
			t.Errorf("%s: %d writes of the copy, want %d", step, ok, writes)
		}
	}
	a.setTree(t, ea)
	a.pass(t)
	check("A", verA, 1)
	a.setTree(t, eb)
	a.pass(t)
	check("B", verB, 2)
	if _, err := a.files.ReviveBlob(ea.Hash); err != nil { // the restore's first step
		t.Fatal(err)
	}
	check("after the revival", verB, 2) // the revival writes no file
	a.setTree(t, ea)                    // the restore's second step: G's content is A again
	a.pass(t)
	check("A again", verA, 3)
}
