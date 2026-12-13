package project

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"strings"
	"testing"
)

// genesisPoint stands for the webview's sync point: the heads of the file's genesis.
var genesisPoint = []byte(`["genesis"]`)

// ED-3 (plan 2026-12-03-ed1): ClaimText takes a user's text file only if it still decodes to the
// text the genesis holds; a file changed since it was read is refused, never taken over, and stays
// the user's.
func TestClaimTextRefusesChangedFile(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	if err := base.WriteFile("p/data.csv", []byte("a,b\r\n1,2\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	read, err := p.ReadProjectText("data.csv")
	if err != nil {
		t.Fatal(err)
	}
	if err := base.WriteFile("p/data.csv", []byte("a,b\r\n1,3\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err = p.ClaimText("data.csv", sha256.Sum256([]byte(read.Body)), genesisPoint, "doc", false)
	if !errors.Is(err, ErrExternalEdit) {
		t.Fatalf("ClaimText of a changed file = %v, want ErrExternalEdit", err)
	}
	if _, err := p.SyncPoint("data.csv"); !errors.Is(err, ErrNotOwned) {
		t.Errorf("a refused claim left the file owned: %v", err)
	}
	// The same text in another encoding or line ending is the same text: the claim holds.
	now, err := p.ReadProjectText("data.csv")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.ClaimText("data.csv", sha256.Sum256([]byte(now.Body)), genesisPoint, "doc", false); err != nil {
		t.Fatalf("ClaimText of the text as read: %v", err)
	}
	if err := p.ClaimText("absent.csv", sha256.Sum256(nil), genesisPoint, "doc", false); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ClaimText of an absent file = %v, want ErrNotExist", err)
	}
	if err := p.ClaimText("../x.csv", sha256.Sum256(nil), genesisPoint, "doc", false); !errors.Is(err, ErrNotOwned) {
		t.Errorf("ClaimText of a hostile path = %v, want ErrNotOwned", err)
	}
}

// ED-3, ED-8: a claimed file is owned, its sync point is the genesis's, and its bytes are the
// recorded hash, so the next outside edit merges from the genesis and a write keeps its format.
func TestClaimTextRecordsSyncPoint(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	if err := base.WriteFile("p/notes.md", []byte("# A\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.ClaimText("notes.md", sha256.Sum256([]byte("# A\n")), genesisPoint, "doc", false); err != nil {
		t.Fatal(err)
	}
	if got, err := p.SyncPoint("notes.md"); err != nil || string(got) != string(genesisPoint) {
		t.Errorf("SyncPoint = %q, %v; want the genesis point", got, err)
	}
	if err := p.ClaimText("notes.md", sha256.Sum256([]byte("# A\n")), nil, "doc", false); !errors.Is(err, ErrSyncPoint) {
		t.Errorf("ClaimText without a point = %v, want ErrSyncPoint", err)
	}
	if err := p.WriteProjectionAt("notes.md", []byte("# A\nb\n"), []byte(`["next"]`)); err != nil {
		t.Fatalf("write after the claim: %v", err)
	}
	if got, _ := base.ReadFile("p/notes.md"); string(got) != "# A\r\nb\r\n" {
		t.Errorf("notes.md = %q, want its CRLF kept", got)
	}
}

// ED-14 (tree.go apply): a tree gets a path holding a user's text file only once the user claimed
// it; an unclaimed file there is refused and kept.
func TestApplyTreeOwnsClaimedTextOnly(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	for _, name := range []string{"mine.md", "theirs.md"} {
		if err := base.WriteFile("p/"+name, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.ClaimText("mine.md", sha256.Sum256([]byte("x\n")), genesisPoint, "doc", false); err != nil {
		t.Fatal(err)
	}
	res, err := p.ApplyTree([]TreeEntry{text("mine.md"), text("theirs.md")})
	if err != nil {
		t.Fatal(err)
	}
	if got := rejectedPaths(res); len(got) != 1 || got[0] != "theirs.md" {
		t.Fatalf("rejected = %v, want only the unclaimed theirs.md", got)
	}
	if err := p.WriteProjection("theirs.md", []byte("peer\n")); !errors.Is(err, ErrNotOwned) {
		t.Errorf("write to the unclaimed file = %v, want ErrNotOwned", err)
	}
	if got, _ := base.ReadFile("p/theirs.md"); string(got) != "x\n" {
		t.Errorf("theirs.md = %q, the user's file changed", got)
	}
	if err := p.WriteProjection("mine.md", []byte("x\ny\n")); err != nil {
		t.Errorf("write to the claimed file: %v", err)
	}
}

// ED-14 (tree.go moveRenamed): a file Inkwell wrote is moved to a new path only while its disk
// hash is the recorded one; an outside edit keeps it where it is, untouched.
func TestMoveRenamedNeedsRecordedHash(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	if _, err := p.ApplyTree([]TreeEntry{text("a.md"), text("c.md")}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.md", "c.md"} {
		if err := p.WriteProjection(name, []byte("= "+name+"\n")); err != nil {
			t.Fatal(err)
		}
	}
	if err := base.WriteFile("p/a.md", []byte("edited outside\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	moved := []TreeEntry{
		{Path: "b.md", Type: NodeText, URL: text("a.md").URL},
		{Path: "d.md", Type: NodeText, URL: text("c.md").URL},
	}
	if _, err := p.ApplyTree(moved); err != nil {
		t.Fatal(err)
	}
	if got, err := base.ReadFile("p/a.md"); err != nil || string(got) != "edited outside\n" {
		t.Errorf("a.md = %q, %v: an outside edit was moved away", got, err)
	}
	if _, err := base.Stat("p/b.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("b.md exists (%v): the changed file was moved", err)
	}
	if got, err := base.ReadFile("p/d.md"); err != nil || string(got) != "= c.md\n" {
		t.Errorf("d.md = %q, %v: the unchanged file was not moved", got, err)
	}
}

// ED-14 « Prendre la leur » on a file of hers no document holds (ED1 rounds 3 and 4, B4): SetAside
// moves it only while it is what she had and the aside name is free, says what it did and where,
// and never makes Go own it. Where it did not move, a tree that lists the path is still refused: her
// bytes are never Inkwell's to overwrite. The aside name fits the byte limits whatever her name.
func TestSetAsideReportsTheMove(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	write := func(name, body string) {
		t.Helper()
		if err := base.WriteFile("p/"+name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		t.Helper()
		got, _ := base.ReadFile("p/" + name)
		return string(got)
	}
	write("notes.md", "hers\r\n")
	write("notes (aside).md", "another of hers\n")
	sum := sha256.Sum256([]byte("hers\n"))
	setAside := func(tag string, sum [32]byte) (AsideOutcome, string) {
		t.Helper()
		got, name, err := p.SetAside("notes.md", tag, sum)
		if err != nil {
			t.Fatalf("SetAside(%q): %v", tag, err)
		}
		return got, name
	}

	// The aside name is taken: hers moves to the next free name (ED1-K7, which supersedes
	// « taken » for one occupied name); Go owns nothing, and she writes the path again.
	if got, name := setAside("aside", sum); got != AsideMoved || name != "notes (aside 2).md" {
		t.Fatalf("SetAside onto a taken name = %v, %q; want moved, notes (aside 2).md", got, name)
	}
	write("notes.md", "hers\r\n")
	if _, owned := p.m.Files["notes.md"]; owned {
		t.Fatal("SetAside made Go own her file")
	}
	res, err := p.ApplyTree([]TreeEntry{text("notes.md")})
	if err != nil {
		t.Fatal(err)
	}
	if got := rejectedPaths(res); len(got) != 1 || got[0] != "notes.md" || res.Rejected[0].Reason != RejectTaken {
		t.Fatalf("rejected = %v, want her notes.md refused as taken", res.Rejected)
	}
	if read("notes.md") != "hers\r\n" || read("notes (aside).md") != "another of hers\n" || read("notes (aside 2).md") != "hers\r\n" {
		t.Fatal("a file of hers changed")
	}

	// Changed since it was read: nothing moves.
	if got, _ := setAside("free", sha256.Sum256([]byte("old\n"))); got != AsideChanged {
		t.Fatalf("SetAside of a changed file = %v, want changed", got)
	}

	// Unchanged and the name free: it moves, still hers, and the path is free for the tree.
	if got, name := setAside("free", sum); got != AsideMoved || name != "notes (free).md" {
		t.Fatalf("SetAside = %v, %q; want moved to notes (free).md", got, name)
	}
	if read("notes (free).md") != "hers\r\n" || read("notes.md") != "" {
		t.Fatalf("after the move: notes.md %q, aside %q", read("notes.md"), read("notes (free).md"))
	}
	if _, owned := p.m.Files["notes (free).md"]; owned {
		t.Error("the file set aside is owned by Go")
	}
	if res, err := p.ApplyTree([]TreeEntry{text("notes.md")}); err != nil || len(res.Rejected) != 0 {
		t.Fatalf("tree after the move: %v, %v", res.Rejected, err)
	}

	// A file Go owns is the tree's to move: SetAside leaves it.
	if got, _ := setAside("again", sha256.Sum256(nil)); got != AsideNotHers {
		t.Errorf("SetAside of an owned file = %v, want not hers", got)
	}
	if _, _, err := p.SetAside("../x.md", "y", sum); !errors.Is(err, ErrNotOwned) {
		t.Errorf("SetAside of a hostile path = %v, want ErrNotOwned", err)
	}

	// A name at the byte limit: the aside name is shortened, never refused.
	long := strings.Repeat("é", 125) + ".md" // 253 bytes
	write(long, "x\n")
	got, name, err := p.SetAside(long, "ma version", sha256.Sum256([]byte("x\n")))
	if err != nil || got != AsideMoved || len(name) > MaxNameLen || ValidatePath(name) != nil {
		t.Fatalf("SetAside of a 253-byte name = %v, %q (%d bytes), %v", got, name, len(name), err)
	}
}

// ED1-K7: SetAside takes the first free name of « stem (tag).ext », « stem (tag 2).ext » …
// « stem (tag 99).ext » and returns the one it used; « taken » means none of the 99 is free.
func TestSetAsidePicksTheNextFreeName(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	write := func(name, body string) {
		t.Helper()
		if err := base.WriteFile("p/"+name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		t.Helper()
		got, _ := base.ReadFile("p/" + name)
		return string(got)
	}
	write("data.csv", "hers\n")
	write("data (ma version).csv", "earlier\n")
	sum := sha256.Sum256([]byte("hers\n"))

	got, name, err := p.SetAside("data.csv", "ma version", sum)
	if err != nil || got != AsideMoved || name != "data (ma version 2).csv" {
		t.Fatalf("SetAside = %v, %q, %v; want moved to data (ma version 2).csv", got, name, err)
	}
	if read("data (ma version 2).csv") != "hers\n" || read("data (ma version).csv") != "earlier\n" || read("data.csv") != "" {
		t.Fatal("the files are not where they should be")
	}
	for _, rel := range []string{"data.csv", "data (ma version 2).csv", "data (ma version).csv"} {
		if _, owned := p.m.Files[rel]; owned {
			t.Errorf("Go owns %s", rel)
		}
	}

	// All 99 names taken: nothing moves.
	write("data.csv", "hers\n")
	for n := 3; n <= 99; n++ {
		write(SuffixedName("data.csv", "ma version", n), "x\n")
	}
	got, _, err = p.SetAside("data.csv", "ma version", sum)
	if err != nil || got != AsideTaken {
		t.Fatalf("SetAside with every name taken = %v, %v; want taken", got, err)
	}
	if read("data.csv") != "hers\n" || read("data (ma version 99).csv") != "x\n" {
		t.Fatal("something moved although no name was free")
	}
}

// ED1-K7 review 6: a candidate aside name that Go owns is never hers to take and never replaced, at
// every n alike (n = 1 used to answer « not hers » where n >= 2 was skipped), and « owned » is
// decided on [CollisionKey], so "Notes (Aside).md" owned also holds the name "notes (aside).md".
func TestED1KReview6OwnedCandidateIsSkippedAtEveryN(t *testing.T) {
	for _, c := range []struct{ name, owned string }{
		{"exact", "notes (aside).md"},
		{"case-folded", "Notes (Aside).md"},
		{"decomposed", "notes (asidé).md"},
	} {
		t.Run(c.name, func(t *testing.T) {
			base := newBase(t)
			p := create(t, base, "p")
			if _, err := p.ApplyTree([]TreeEntry{text(c.owned)}); err != nil {
				t.Fatal(err)
			}
			if err := base.WriteFile("p/notes.md", []byte("hers\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			tag := "aside"
			if c.name == "decomposed" {
				tag = "aséide"[:0] + "asidé"
			}
			got, name, err := p.SetAside("notes.md", tag, sha256.Sum256([]byte("hers\n")))
			if err != nil || got != AsideMoved || name != SuffixedName("notes.md", tag, 2) {
				t.Fatalf("SetAside with %q owned = %v, %q, %v; want moved to %q", c.owned, got, name, err, SuffixedName("notes.md", tag, 2))
			}
		})
	}
}

// ED1-K7 review 6: every candidate, whatever n and however long her name, is a valid listed path.
func TestED1KReview6EveryCandidateIsAValidPath(t *testing.T) {
	for _, rel := range []string{"a.md", "d/" + strings.Repeat("é", 120) + ".md", strings.Repeat("x", 251) + ".md"} {
		for n := 1; n <= maxAsideNames; n++ {
			c := SuffixedName(rel, "ma version", n)
			if c == "" {
				continue
			}
			if err := ValidatePath(c); err != nil || !listedPath(c) {
				t.Errorf("SuffixedName(%q, n=%d) = %q: %v", rel, n, c, err)
			}
		}
	}
}
