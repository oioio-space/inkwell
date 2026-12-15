package project

import (
	"crypto/sha256"
	"sync/atomic"
	"testing"
	"time"
)

// countReads counts the opens of rel's content (openHook) until the test ends.
func countReads(t *testing.T, rel string) *atomic.Int32 {
	t.Helper()
	var n atomic.Int32
	hook := func(name string) {
		if name == rel {
			n.Add(1)
		}
	}
	openHook.Store(&hook)
	t.Cleanup(func() { openHook.Store(nil) })
	return &n
}

// age sets rel's modification time an hour back: a stat old enough to be trusted (racyMargin). It reports whether
// the platform tells the change time: without it no stat is trusted, and every check reads the file (fail closed).
func age(t *testing.T, p *Project, rel string) (trusted bool) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	if err := p.root.Chtimes(rel, old, old); err != nil {
		t.Fatal(err)
	}
	_, known := changeTime(p.statOf(rel))
	return known
}

// BN-10, ED-14: BlobState reads a file once while its stat stands (the same file, size, modification and change
// time, old enough to be trusted); a file written since, within the racy margin, is read at each call.
func TestBlobStateReadsUnchangedFileOnce(t *testing.T) {
	base, p, data, _ := visibleCopy(t)
	want := int32(1)
	if !age(t, p, "pic.png") {
		want = 2
	}
	reads := countReads(t, "pic.png")
	for range 2 {
		if st, sum, _, err := p.BlobState("pic.png"); err != nil || st != BlobVisible || sum != sha256.Sum256(data) {
			t.Fatalf("BlobState of the visible copy = %v, %x, %v; want visible", st, sum, err)
		}
	}
	if n := reads.Load(); n != want {
		t.Errorf("two BlobState of an unchanged file read it %d times, want %d", n, want)
	}
	edit := []byte("she drew on it")
	if err := base.WriteFile("p/pic.png", edit, 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if st, sum, _, err := p.BlobState("pic.png"); err != nil || st != BlobEdited || sum != sha256.Sum256(edit) {
			t.Fatalf("BlobState of her edit = %v, %x, %v; want edited with her edit's SHA-256", st, sum, err)
		}
	}
	if n := reads.Load(); n != want+2 {
		t.Errorf("%d reads after two BlobState of a file just written; want %d: each reads it (racy margin)", n, want+2)
	}
}

// BN-5: a replacement claim whose read stat is trusted judges her file from the bytes read, with no second read.
func TestClaimBlobReplaceTrustedReadNoReread(t *testing.T) {
	base, p, _, _ := visibleCopy(t)
	edit := []byte("her edit")
	if err := base.WriteFile("p/pic.png", edit, 0o600); err != nil {
		t.Fatal(err)
	}
	trusted := age(t, p, "pic.png")
	info, err := p.root.Lstat("pic.png")
	if err != nil {
		t.Fatal(err)
	}
	read := StatAt(info, time.Now())
	reads := countReads(t, "pic.png")
	sum, id := blobClaim(t, "pic.png", edit)
	if err := p.ClaimBlobReplace("pic.png", sum, id, read); err != nil {
		t.Fatalf("replacement claim of her held file: %v", err)
	}
	if n := reads.Load(); trusted && n != 0 {
		t.Errorf("the replacement claim read her file %d times, want none: its stat is the read's", n)
	} else if !trusted && n == 0 {
		t.Error("the replacement claim trusted a read with no change time: it must read her file")
	}
}
