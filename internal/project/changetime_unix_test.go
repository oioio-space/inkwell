//go:build linux || darwin

package project

import (
	"errors"
	"testing"
	"time"
)

// Tests that need a change time (changetime_linux.go, changetime_darwin.go): there it must be known.

// FD-4: a file rewritten with other bytes of the same size, its modification time restored, is hashed again and
// refused as changed: the change time moved (subtest "other change time, same size and time" of
// TestClaimBlobStatOfTheRead, which needs a platform with a change time).
func TestClaimBlobStatOfTheRead_otherChangeTime(t *testing.T) {
	const read = "read"
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "a.png", read)
	info, err := base.Stat("p/a.png") // what the caller saw as it opened the file
	if err != nil {
		t.Fatal(err)
	}
	if _, known := changeTime(info); !known {
		t.Fatal("no change time on this platform")
	}
	sum, id := blobClaim(t, "a.png", []byte(read))
	mod := info.ModTime()
	info = StatAt(info, mod.Add(time.Hour)) // the stat was taken far past the racy margin
	if err := base.WriteFile("p/a.png", []byte("READ"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := base.Chtimes("p/a.png", mod, mod); err != nil { // restores the mtime only
		t.Fatal(err)
	}
	if err := p.ClaimBlob("a.png", sum, id, info); !errors.Is(err, ErrExternalEdit) {
		t.Errorf("ClaimBlob after other change time, same size and time = %v, want %v", err, ErrExternalEdit)
	}
	if owns(p, "a.png") || len(pending(p)) != 0 {
		t.Error("a refused claim left a record")
	}
}

// FD-4: the stat shortcut trusts the caller's read only when it is safe: the change time known on both stats (a
// platform with none cannot see a restored modification time) and the modification time more than the racy margin
// behind now (a write in the same timestamp tick leaves the stat as it is). Otherwise the file is hashed again.
func TestReadStatTrusted(t *testing.T) {
	base := newBase(t)
	create(t, base, "p")
	writeUser(t, base, "a.png", "read")
	info, err := base.Stat("p/a.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, known := changeTime(info); !known {
		t.Fatal("no change time on this platform")
	}
	mod := info.ModTime()
	for _, tc := range []struct {
		name string
		now  time.Time
		want bool
	}{
		{"past the margin", mod.Add(racyMargin + time.Nanosecond), true},
		{"exactly at the margin", mod.Add(racyMargin), false},
		{"within the margin", mod.Add(racyMargin - time.Nanosecond), false},
		{"clock behind the file", mod.Add(-time.Hour), false},
	} {
		if got := readStatTrusted(info, info, tc.now); got != tc.want {
			t.Errorf("%s: readStatTrusted = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// FD-4, racy margin (https://git-scm.com/docs/racy-git): it is measured from the time the stat was taken, not from
// the claim. A file stat'ed within the margin of its modification time and claimed long after (a slow read) is
// hashed again, because a write in the same tick could have left the stat as it is.
func TestClaimBlobMarginIsFromTheStatNotTheClaim(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "a.png", "read")
	info, err := base.Stat("p/a.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, known := changeTime(info); !known {
		t.Fatal("no change time on this platform")
	}
	mod := info.ModTime()
	p.now = func() time.Time { return mod.Add(100 * time.Millisecond) }
	f, read, err := p.OpenFile("a.png") // stat time: 0.1 s after the modification time
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	p.now = func() time.Time { return mod.Add(time.Hour) } // the claim comes long after
	sum, id := blobClaim(t, "a.png", []byte("zzzz"))       // not the file's bytes, the same stat
	if err := p.ClaimBlob("a.png", sum, id, read); !errors.Is(err, ErrExternalEdit) {
		t.Errorf("ClaimBlob of a stat taken within the margin = %v, want ErrExternalEdit (hashed again)", err)
	}
}

// Restored modification time (cp -p, touch -r, unzip): other bytes of the same size with the old modification
// time keep the size and mtime, but not the change time, which no user can set.
func TestRetiredStatRestoredModTimeIsDetected(t *testing.T) {
	p, base, sum, id := retiredFile(t, time.Now().Add(time.Hour))
	if err := p.ClaimBlob("a.png", sum, id, nil); !errors.Is(err, ErrRetired) {
		t.Fatalf("ClaimBlob = %v, want ErrRetired", err)
	}
	before, err := base.Stat("p/a.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, known := changeTime(before); !known {
		t.Fatal("no change time on this platform")
	}
	if !unchanged(t, p, base) {
		t.Fatal("the verified stat was not cached")
	}
	if err := base.WriteFile("p/a.png", []byte("two"), 0o600); err != nil { // same size, other bytes
		t.Fatal(err)
	}
	if err := base.Chtimes("p/a.png", before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	if unchanged(t, p, base) {
		t.Fatal("the same size and modification time were trusted although the change time moved")
	}
}
