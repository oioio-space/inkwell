package project

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// FM1b4d-1: BlobState hashes a file it has to read outside the project lock: while its read is held open, a call
// that takes p.mu (PendingClaims) returns, and BlobState then judges the file from that one read.
func TestBlobStateHashesOutsideLock(t *testing.T) {
	_, p, data, _ := visibleCopy(t)
	if !age(t, p, "pic.png") {
		t.Skip("no change time on this platform: a stat is never trusted, BlobState reads under the lock")
	}
	opened := make(chan struct{}, 1)
	release := make(chan struct{})
	free := sync.OnceFunc(func() { close(release) })
	t.Cleanup(free)
	var reads atomic.Int32
	hook := func(name string) {
		if name != "pic.png" {
			return
		}
		reads.Add(1)
		select {
		case opened <- struct{}{}:
		default:
		}
		<-release
	}
	openHook.Store(&hook)
	t.Cleanup(func() { openHook.Store(nil) })

	type state struct {
		st  BlobState
		sum [sha256.Size]byte
		err error
	}
	done := make(chan state, 1)
	go func() {
		st, sum, _, err := p.BlobState("pic.png")
		done <- state{st, sum, err}
	}()
	select {
	case <-opened:
	case <-time.After(5 * time.Second):
		t.Fatal("BlobState never opened the file")
	}
	claims := make(chan struct{})
	go func() {
		p.PendingClaims()
		close(claims)
	}()
	select {
	case <-claims:
	case <-time.After(time.Second):
		t.Error("PendingClaims waited for BlobState's read: the read holds the project lock")
	}
	free()
	select {
	case got := <-done:
		if got.err != nil || got.st != BlobVisible || got.sum != sha256.Sum256(data) {
			t.Errorf("BlobState = %v, %x, %v; want visible with the copy's SHA-256", got.st, got.sum, got.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("BlobState did not return within 5 s of its read's release")
	}
	if n := reads.Load(); n != 1 {
		t.Errorf("BlobState read the file %d times, want 1", n)
	}
}

// FM1b4d-2 (a guard): the file at the path changes as the warm-up opens it, to bytes of the same size: renamed over
// the path (another file: the warm-up reads nothing), or written in place (the same file: the warm-up reads the new
// bytes under its earlier stat, an entry never used, as the stat at use has another change time). BlobState judges
// the bytes now at the path, never the hashes of the file it stat'ed.
func TestBlobStateWarmChangedFile(t *testing.T) {
	for _, tc := range []struct {
		name  string
		write func(base *os.Root, theirs []byte) error
	}{
		{"renamed", func(base *os.Root, theirs []byte) error {
			if err := base.WriteFile("p/pic.new", theirs, 0o600); err != nil {
				return err
			}
			return base.Rename("p/pic.new", "p/pic.png")
		}},
		{"in place", func(base *os.Root, theirs []byte) error {
			return base.WriteFile("p/pic.png", theirs, 0o600)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, p, data, _ := visibleCopy(t)
			if !age(t, p, "pic.png") {
				t.Skip("no change time on this platform: the warm-up never reads")
			}
			theirs := bytes.Repeat([]byte("x"), len(data))
			var changed atomic.Bool
			hook := func(name string) {
				if name != "pic.png" || changed.Swap(true) {
					return
				}
				if err := tc.write(base, theirs); err != nil {
					t.Error(err)
				}
			}
			openHook.Store(&hook)
			t.Cleanup(func() { openHook.Store(nil) })
			st, sum, _, err := p.BlobState("pic.png")
			if !changed.Load() {
				t.Fatal("BlobState never opened the file")
			}
			if err != nil || st != BlobEdited || sum != sha256.Sum256(theirs) {
				t.Errorf("BlobState after the change = %v, %x, %v; want edited with the new bytes' SHA-256", st, sum, err)
			}
		})
	}
}

// FM1b4d-3 (a guard): a file written within the racy margin is read once by one BlobState: the warm-up stands aside
// for a stat that cannot be trusted, and the locked path reads it, as before.
func TestBlobStateRecentFileReadOnce(t *testing.T) {
	base, p, _, _ := visibleCopy(t)
	edit := []byte("she drew on it")
	if err := base.WriteFile("p/pic.png", edit, 0o600); err != nil {
		t.Fatal(err)
	}
	reads := countReads(t, "pic.png")
	if st, sum, _, err := p.BlobState("pic.png"); err != nil || st != BlobEdited || sum != sha256.Sum256(edit) {
		t.Fatalf("BlobState of her edit = %v, %x, %v; want edited", st, sum, err)
	}
	if n := reads.Load(); n != 1 {
		t.Errorf("one BlobState of a file just written read it %d times, want 1", n)
	}
}

// bigBlobProject is a project whose tree lists a 100 MiB blob at rel, with those bytes, not yet written.
func bigBlobProject(b *testing.B, rel string) (*os.Root, *Project, []byte, TreeEntry) {
	base := newBase(b)
	p := create(b, base, "p")
	data := bytes.Repeat([]byte("0123456789abcdef"), 100<<20/16)
	e := blobEntry(rel, data)
	if _, err := p.ApplyTree([]TreeEntry{e}); err != nil {
		b.Fatal(err)
	}
	return base, p, data, e
}

// BenchmarkBlobStateContended measures how long a call that takes p.mu (PendingClaims) waits while BlobState hashes a
// 100 MiB file it has not read before (claims-ns/op), the wait FM1b-4d removes.
func BenchmarkBlobStateContended(b *testing.B) {
	const rel = "big.bin"
	_, p, data, e := bigBlobProject(b, rel)
	if err := p.WriteBlob(rel, e.Hash, bytes.NewReader(data)); err != nil {
		b.Fatal(err)
	}
	if !age(b, p, rel) {
		b.Skip("no change time on this platform")
	}
	opened := make(chan struct{}, 1)
	hook := func(name string) {
		if name == rel {
			select {
			case opened <- struct{}{}:
			default:
			}
		}
	}
	openHook.Store(&hook)
	b.Cleanup(func() { openHook.Store(nil) })
	var waited time.Duration
	for b.Loop() {
		p.mu.Lock()
		delete(p.blobSums, rel)
		p.mu.Unlock()
		done := make(chan error, 1)
		go func() {
			_, _, _, err := p.BlobState(rel)
			done <- err
		}()
		<-opened
		start := time.Now()
		p.PendingClaims()
		waited += time.Since(start)
		if err := <-done; err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(waited.Nanoseconds())/float64(b.N), "claims-ns/op")
}

// startedReader signals on its first Read, so a benchmark knows its consumer is copying it.
type startedReader struct {
	r       *bytes.Reader
	started chan<- struct{}
}

func (s *startedReader) Read(b []byte) (int, error) {
	if s.started != nil {
		close(s.started)
		s.started = nil
	}
	return s.r.Read(b)
}

// BenchmarkWriteBlobContended measures how long a call that takes p.mu (PendingClaims) waits while WriteBlob copies
// a 100 MiB blob from a peer (claims-ns/op): the write path's lock hold, kept for FM1b-4g (plan §3).
func BenchmarkWriteBlobContended(b *testing.B) {
	const rel = "big.bin"
	base, p, data, e := bigBlobProject(b, rel)
	var waited time.Duration
	for b.Loop() {
		if err := base.Remove("p/" + rel); err != nil && !errors.Is(err, fs.ErrNotExist) {
			b.Fatal(err)
		}
		started := make(chan struct{})
		done := make(chan error, 1)
		go func() { done <- p.WriteBlob(rel, e.Hash, &startedReader{bytes.NewReader(data), started}) }()
		<-started
		start := time.Now()
		p.PendingClaims()
		waited += time.Since(start)
		if err := <-done; err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(waited.Nanoseconds())/float64(b.N), "claims-ns/op")
}

// BenchmarkBlobStateCached measures BlobState on an unchanged, trusted file whose hashes are cached: the banner's
// usual call, which the warm-up costs one lock and one stat more.
func BenchmarkBlobStateCached(b *testing.B) {
	base := newBase(b)
	p := create(b, base, "p")
	data := []byte("the node's picture")
	e := blobEntry("pic.png", data)
	if _, err := p.ApplyTree([]TreeEntry{e}); err != nil {
		b.Fatal(err)
	}
	if err := p.WriteBlob(e.Path, e.Hash, bytes.NewReader(data)); err != nil {
		b.Fatal(err)
	}
	if !age(b, p, e.Path) {
		b.Skip("no change time on this platform")
	}
	for b.Loop() {
		if _, _, _, err := p.BlobState(e.Path); err != nil {
			b.Fatal(err)
		}
	}
}
