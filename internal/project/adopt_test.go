package project

import (
	"crypto/sha256"
	"errors"
	"os"
	"testing"
)

// adoptSetup makes a project where Go owns the suffixed copy "a (Bob).md" of a peer's document, and
// her own file "a.md" holds the genesis text.
func adoptSetup(t *testing.T) (*Project, *os.Root) {
	t.Helper()
	base := newBase(t)
	p := create(t, base, "p")
	if _, err := p.ApplyTree([]TreeEntry{text("a (Bob).md")}); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteProjection("a (Bob).md", []byte("one\n")); err != nil {
		t.Fatal(err)
	}
	writeUser(t, base, "a.md", "one\n")
	return p, base
}

func adopt(p *Project, body, copyBody string) error {
	return p.AdoptInPlace("a.md", sha256.Sum256([]byte(body)), genesisPoint, "d1", "a (Bob).md", sha256.Sum256([]byte(copyBody)))
}

func exists(base *os.Root, rel string) bool {
	_, err := base.Stat("p/" + rel)
	return err == nil
}

// FD-6, ED-15: « Resynchroniser » on her file that is the genesis of the document projected at a
// suffixed path claims her path, unbinds the copy and deletes it, in one operation.
func TestAdoptInPlaceClaimsUnbindsAndDeletes(t *testing.T) {
	p, base := adoptSetup(t)
	if err := adopt(p, "one\n", "one\n"); err != nil {
		t.Fatal(err)
	}
	if !owns(p, "a.md") || owns(p, "a (Bob).md") {
		t.Errorf("owns a.md = %v, a (Bob).md = %v; want true, false", owns(p, "a.md"), owns(p, "a (Bob).md"))
	}
	if exists(base, "a (Bob).md") || !exists(base, "a.md") {
		t.Errorf("the copy exists = %v, her file = %v; want false, true", exists(base, "a (Bob).md"), exists(base, "a.md"))
	}
	if c := pending(p)["a.md"]; c.Doc != "d1" || c.NodeWritten {
		t.Errorf("pending claim = %+v, want d1 not written", c)
	}
}

// ED-7: the copy edited since the webview read it stays, and nothing else changes; so does her
// file edited since it was read.
func TestAdoptInPlaceRefusesEditedFiles(t *testing.T) {
	p, base := adoptSetup(t)
	writeUser(t, base, "a (Bob).md", "one\nedited\n")
	if err := adopt(p, "one\n", "one\n"); !errors.Is(err, ErrExternalEdit) {
		t.Fatalf("adopt with an edited copy = %v, want ErrExternalEdit", err)
	}
	if owns(p, "a.md") || !owns(p, "a (Bob).md") || !exists(base, "a (Bob).md") || len(pending(p)) != 0 {
		t.Error("a refused adoption changed the claim or the copy")
	}
	if err := adopt(p, "other\n", "one\nedited\n"); !errors.Is(err, ErrExternalEdit) {
		t.Fatalf("adopt with her file changed = %v, want ErrExternalEdit", err)
	}
	if owns(p, "a.md") || !exists(base, "a (Bob).md") {
		t.Error("a refused adoption changed the claim or the copy")
	}
}

// FD-6: an opted-out path is never claimed, a copy Go does not own is never removed, and a path
// is not its own copy.
func TestAdoptInPlaceRefusals(t *testing.T) {
	p, base := adoptSetup(t)
	if err := p.SetOptOut("a.md", false); err != nil {
		t.Fatal(err)
	}
	if err := adopt(p, "one\n", "one\n"); !errors.Is(err, ErrOptedOut) {
		t.Errorf("adopt of an opted-out path = %v, want ErrOptedOut", err)
	}
	if !owns(p, "a (Bob).md") || !exists(base, "a (Bob).md") {
		t.Error("a refused adoption removed the copy")
	}
	if err := p.LiftOptOut("a.md", false); err != nil {
		t.Fatal(err)
	}
	writeUser(t, base, "mine (Bob).md", "one\n")
	err := p.AdoptInPlace("a.md", sha256.Sum256([]byte("one\n")), genesisPoint, "d1", "mine (Bob).md", sha256.Sum256([]byte("one\n")))
	if !errors.Is(err, ErrNotOwned) || !exists(base, "mine (Bob).md") {
		t.Errorf("adopt over a copy Go does not own = %v (copy kept %v), want ErrNotOwned", err, exists(base, "mine (Bob).md"))
	}
	if err := p.AdoptInPlace("a.md", sha256.Sum256([]byte("one\n")), genesisPoint, "d1", "a.md", [32]byte{}); !errors.Is(err, ErrNotOwned) {
		t.Errorf("adopt of a path over itself = %v, want ErrNotOwned", err)
	}
}
