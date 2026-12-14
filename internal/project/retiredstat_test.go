package project

import (
	"errors"
	"os"
	"testing"
	"time"
)

// retiredFile returns a project in which a.png was claimed then retired, with a clock set to now.
func retiredFile(t *testing.T, now time.Time) (*Project, *os.Root, string, string) {
	t.Helper()
	base := newBase(t)
	p := create(t, base, "p")
	p.now = func() time.Time { return now }
	writeUser(t, base, "a.png", "one")
	sum, id := blobClaim(t, "a.png", []byte("one"))
	if err := p.ClaimBlob("a.png", sum, id, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.SettleClaim("a.png", id, SettleRetired); err != nil {
		t.Fatal(err)
	}
	return p, base, sum, id
}

// unchanged reports whether the project takes a.png for the verified retired file.
func unchanged(t *testing.T, p *Project, base *os.Root) bool {
	t.Helper()
	info, err := base.Stat("p/a.png")
	if err != nil {
		t.Fatal(err)
	}
	return p.RetiredUnchanged("a.png", info)
}

// Racy timestamp (https://git-scm.com/docs/racy-git): a stat whose modification time is not strictly older than
// the check minus the margin is not cached, because a write in the same timestamp tick would leave it as it is.
func TestRetiredStatRacyIsNotCached(t *testing.T) {
	p, base, sum, id := retiredFile(t, time.Now())
	if err := p.ClaimBlob("a.png", sum, id, nil); !errors.Is(err, ErrRetired) {
		t.Fatalf("ClaimBlob of a retired path = %v, want ErrRetired", err)
	}
	if unchanged(t, p, base) {
		t.Fatal("a stat younger than the margin was cached")
	}
	p.now = func() time.Time { return time.Now().Add(time.Hour) } // the file is now old enough
	if err := p.ClaimBlob("a.png", sum, id, nil); !errors.Is(err, ErrRetired) {
		t.Fatalf("second ClaimBlob = %v, want ErrRetired", err)
	}
	if !unchanged(t, p, base) {
		t.Fatal("a stat older than the margin was not cached")
	}
}

// The margin is strict: a modification time exactly one margin behind the check is still racy.
func TestRetiredStatMarginIsStrict(t *testing.T) {
	p, base, sum, id := retiredFile(t, time.Now())
	info, err := base.Stat("p/a.png")
	if err != nil {
		t.Fatal(err)
	}
	p.now = func() time.Time { return info.ModTime().Add(racyMargin) }
	if err := p.ClaimBlob("a.png", sum, id, nil); !errors.Is(err, ErrRetired) {
		t.Fatalf("ClaimBlob = %v, want ErrRetired", err)
	}
	if unchanged(t, p, base) {
		t.Fatal("a modification time exactly one margin behind was cached")
	}
}

// The margin of the retired cache is measured from the time of the stat, not from the end of the check.
func TestRetiredStatMarginIsFromTheStat(t *testing.T) {
	p, base, sum, id := retiredFile(t, time.Now())
	info, err := base.Stat("p/a.png")
	if err != nil {
		t.Fatal(err)
	}
	at := info.ModTime().Add(100 * time.Millisecond)
	p.now = func() time.Time { // each reading is an hour later than the one before: the first is the stat's
		at = at.Add(time.Hour)
		return at.Add(-time.Hour)
	}
	if err := p.ClaimBlob("a.png", sum, id, nil); !errors.Is(err, ErrRetired) {
		t.Fatalf("ClaimBlob = %v, want ErrRetired", err)
	}
	if unchanged(t, p, base) {
		t.Fatal("a stat taken within the margin was cached because the check ended later")
	}
}
