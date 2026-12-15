package project

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"os"
	"testing"

	"github.com/oioio-space/inkwell/protocol/blob"
)

// hersClaimed is a project where she published her own pic.png (claimed, settled), then a peer's version took the
// node: the tree lists the peer's bytes at the path, her claimed file holds it (BN-5).
func hersClaimed(t *testing.T) (*os.Root, *Project, []byte, TreeEntry) {
	t.Helper()
	base := newBase(t)
	p := create(t, base, "p")
	mine := []byte("\x89PNG\r\n\x1a\n\xff\xfe her picture, not UTF-8")
	writeUser(t, base, "pic.png", string(mine))
	sum, id := blobClaim(t, "pic.png", mine)
	if err := p.ClaimBlob("pic.png", sum, id, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.SettleClaim("pic.png", id, SettleAttested); err != nil {
		t.Fatal(err)
	}
	theirs := blobEntry("pic.png", []byte("the winning picture"))
	if _, err := p.ApplyTree([]TreeEntry{theirs}); err != nil {
		t.Fatal(err)
	}
	return base, p, mine, theirs
}

// visibleCopy is a project whose tree lists pic.png, written by Inkwell from the node's bytes.
func visibleCopy(t *testing.T) (*os.Root, *Project, []byte, TreeEntry) {
	t.Helper()
	base := newBase(t)
	p := create(t, base, "p")
	data := []byte("the node's picture")
	e := blobEntry("pic.png", data)
	if _, err := p.ApplyTree([]TreeEntry{e}); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteBlob(e.Path, e.Hash, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	return base, p, data, e
}

// G6, BN-5: « Prendre la leur » on her claimed blob moves it aside without decoding it (a png is not text), opted
// out, and the path passes to the node: Go drops the record of her bytes and the claimed mark.
func TestSetAsideClaimedBlob(t *testing.T) {
	base, p, mine, theirs := hersClaimed(t)
	outcome, name, err := p.SetAside("pic.png", "ma version", sha256.Sum256(mine))
	if err != nil || outcome != AsideMoved || name != "pic (ma version).png" {
		t.Fatalf("SetAside = %v, %q, %v; want moved to « pic (ma version).png »", outcome, name, err)
	}
	if got, err := base.ReadFile("p/pic (ma version).png"); err != nil || !bytes.Equal(got, mine) {
		t.Errorf("aside file = %q, %v; want her bytes", got, err)
	}
	if !p.OptedOut("pic (ma version).png") {
		t.Error("the aside file is not opted out (FD-7)")
	}
	p.mu.Lock()
	rec, owned := p.m.Files["pic.png"]
	claimed := p.claimed["pic.png"]
	p.mu.Unlock()
	if !owned || rec != "" || claimed {
		t.Errorf("record of pic.png = %q (owned %v), claimed %v; want the path the node's, nothing recorded", rec, owned, claimed)
	}
	if st, _, _, err := p.BlobState("pic.png"); err != nil || st != BlobAbsent {
		t.Errorf("BlobState after the set-aside = %v, %v; want absent", st, err)
	}
	// The copy is due: the node's bytes are written at the path.
	if err := p.WriteBlob(theirs.Path, theirs.Hash, bytes.NewReader([]byte("the winning picture"))); err != nil {
		t.Errorf("WriteBlob after the set-aside: %v", err)
	}
	// The record survives a restart: the path stays the node's.
	q := reopen(t, base, p)
	if st, _, _, err := q.BlobState("pic.png"); err != nil || st != BlobVisible {
		t.Errorf("BlobState after a restart = %v, %v; want visible", st, err)
	}
}

// BN-5: SetAside checks the bytes she was shown held (their SHA-256): other bytes stay where they are, and the
// node's own bytes are not hers.
func TestSetAsideBlobChangedSinceShown(t *testing.T) {
	base, p, mine, _ := hersClaimed(t)
	outcome, _, err := p.SetAside("pic.png", "ma version", sha256.Sum256([]byte("what she was shown")))
	if err != nil || outcome != AsideChanged {
		t.Errorf("SetAside with another sum = %v, %v; want AsideChanged", outcome, err)
	}
	if got, _ := base.ReadFile("p/pic.png"); !bytes.Equal(got, mine) {
		t.Errorf("pic.png = %q: moved or changed", got)
	}
	if _, err := base.Stat("p/pic (ma version).png"); err == nil {
		t.Error("an aside file exists after AsideChanged")
	}
	if st, _, _, _ := p.BlobState("pic.png"); st != BlobHeld {
		t.Errorf("BlobState = %v, want still held", st)
	}
	_, q, data, _ := visibleCopy(t)
	if outcome, _, err := q.SetAside("pic.png", "ma version", sha256.Sum256(data)); err != nil || outcome != AsideNotHers {
		t.Errorf("SetAside of the node's own bytes = %v, %v; want AsideNotHers", outcome, err)
	}
}

// BN-10, BN-11: BlobState is held for her claimed file, edited for an outside edit of a visible copy on its base,
// visible for the node's bytes, absent for no file, none for a text or an unlisted path; it never says « unsafe », which only Files knows.
func TestBlobState(t *testing.T) {
	_, p, mine, _ := hersClaimed(t)
	if st, sum, _, err := p.BlobState("pic.png"); err != nil || st != BlobHeld || sum != sha256.Sum256(mine) {
		t.Errorf("BlobState of her claimed file = %v, %x, %v; want held with her bytes' SHA-256", st, sum, err)
	}
	base, q, data, _ := visibleCopy(t)
	if st, sum, _, err := q.BlobState("pic.png"); err != nil || st != BlobVisible || sum != sha256.Sum256(data) {
		t.Errorf("BlobState of the visible copy = %v, %x, %v; want visible", st, sum, err)
	}
	edit := []byte("she drew on it")
	if err := base.WriteFile("p/pic.png", edit, 0o600); err != nil {
		t.Fatal(err)
	}
	if st, sum, _, err := q.BlobState("pic.png"); err != nil || st != BlobEdited || sum != sha256.Sum256(edit) {
		t.Errorf("BlobState of an outside edit = %v, %x, %v; want edited with her edit's SHA-256", st, sum, err)
	}
	if err := base.Remove("p/pic.png"); err != nil {
		t.Fatal(err)
	}
	if st, sum, _, err := q.BlobState("pic.png"); err != nil || st != BlobAbsent || sum != [32]byte{} {
		t.Errorf("BlobState of no file = %v, %x, %v; want absent", st, sum, err)
	}
	if _, err := q.ApplyTree([]TreeEntry{text("notes.typ"), blobEntry("pic.png", data)}); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"notes.typ", "main.typ", "nothing.png"} {
		if st, _, _, err := q.BlobState(rel); err != nil || st != BlobNone {
			t.Errorf("BlobState(%q) = %v, %v; want none", rel, st, err)
		}
	}
	for _, rel := range []string{"pic.png", "notes.typ", "nothing.png"} {
		if st, _, _, _ := q.BlobState(rel); st == BlobUnsafe {
			t.Errorf("BlobState(%q) = unsafe: the project never says it", rel)
		}
	}
}

// BN-5: a replacement claim (« Garder le mien ») is accepted only for a held path: never for the node's own bytes,
// a path the tree does not list as a blob, or no file.
func TestClaimBlobReplaceOnlyWhenHeld(t *testing.T) {
	base, p, data, _ := visibleCopy(t)
	sum, id := blobClaim(t, "pic.png", data)
	if err := p.ClaimBlobReplace("pic.png", sum, id, nil); !errors.Is(err, ErrNotHeld) {
		t.Errorf("replacement claim of the visible copy = %v, want ErrNotHeld", err)
	}
	writeUser(t, base, "other.png", "hers")
	osum, oid := blobClaim(t, "other.png", []byte("hers"))
	if err := p.ClaimBlobReplace("other.png", osum, oid, nil); !errors.Is(err, ErrNotHeld) {
		t.Errorf("replacement claim of a path the tree does not list = %v, want ErrNotHeld", err)
	}
	if got := pending(p); len(got) != 0 {
		t.Errorf("a refused replacement left a claim: %v", got)
	}
	// Her edit holds it: the replacement is accepted, pending, and marked hers.
	edit := []byte("her edit")
	if err := base.WriteFile("p/pic.png", edit, 0o600); err != nil {
		t.Fatal(err)
	}
	esum, eid := blobClaim(t, "pic.png", edit)
	if err := p.ClaimBlobReplace("pic.png", esum, eid, nil); err != nil {
		t.Fatalf("replacement claim of a held path: %v", err)
	}
	if c := pending(p)["pic.png"]; c.Doc != eid || !c.Replace {
		t.Errorf("pending claim = %+v, want the replacement %q", c, eid)
	}
}

// BN-5 (model mutant ReplaceHers), pinning FM1b-1's WriteBlob: her claimed file is never written over by a
// peer's version, and nothing is left behind.
func TestWriteBlobHoldsClaimedFile(t *testing.T) {
	base, p, mine, theirs := hersClaimed(t)
	if err := p.WriteBlob(theirs.Path, theirs.Hash, bytes.NewReader([]byte("the winning picture"))); !errors.Is(err, ErrExternalEdit) {
		t.Errorf("WriteBlob over her claimed file = %v, want ErrExternalEdit", err)
	}
	if got, _ := base.ReadFile("p/pic.png"); !bytes.Equal(got, mine) {
		t.Errorf("pic.png = %q, want her bytes", got)
	}
	noTemporaryLeft(t, base)
}

// BN-10 (model mutant OverwriteOutside), pinning FM1b-2a's WriteBlob: a visible copy she edited outside Inkwell is
// never written over by the next version, and nothing is left behind.
func TestWriteBlobHoldsOutsideEdit(t *testing.T) {
	base, p, _, _ := visibleCopy(t)
	edit := []byte("she drew on it")
	if err := base.WriteFile("p/pic.png", edit, 0o600); err != nil {
		t.Fatal(err)
	}
	next := []byte("the next version")
	e := blobEntry("pic.png", next)
	if _, err := p.ApplyTree([]TreeEntry{e}); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteBlob(e.Path, e.Hash, bytes.NewReader(next)); !errors.Is(err, ErrExternalEdit) {
		t.Errorf("WriteBlob over her outside edit = %v, want ErrExternalEdit", err)
	}
	if got, _ := base.ReadFile("p/pic.png"); !bytes.Equal(got, edit) {
		t.Errorf("pic.png = %q, want her edit", got)
	}
	noTemporaryLeft(t, base)
}

// noTemporaryLeft fails the test if the swap folder or the project folder holds anything but the expected files.
func noTemporaryLeft(t *testing.T, base *os.Root) {
	t.Helper()
	entries, err := os.ReadDir(base.Name() + "/p/.inkwell/swap")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("%d files left in .inkwell/swap", len(entries))
	}
	top, err := os.ReadDir(base.Name() + "/p")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range top {
		if n := e.Name(); n != "pic.png" && n != ".inkwell" && n != "main.typ" {
			t.Errorf("unexpected %q in the project folder", n)
		}
	}
}

// keepMinePending is « Garder le mien » begun: her edit of a visible copy holds the path, and she keeps hers: PutBlob
// with replace claims it under the node, pending. It returns her bytes, the node's entry and the claim's identity.
func keepMinePending(t *testing.T) (*os.Root, *Project, []byte, TreeEntry, string) {
	t.Helper()
	base, p, _, theirs := visibleCopy(t)
	edit := []byte("she drew on it")
	if err := base.WriteFile("p/pic.png", edit, 0o600); err != nil {
		t.Fatal(err)
	}
	node, _, _ := blob.SplitClaimIdentity(mustIdentity(t, "pic.png", []byte("the node's picture")))
	c := blob.Content{Hash: blob.HashOf(edit), Size: int64(len(edit))}
	id := blob.ClaimIdentity(node, c)
	if err := p.ClaimBlobReplace("pic.png", hashOf(edit), id, nil); err != nil {
		t.Fatal(err)
	}
	return base, p, edit, theirs, id
}

// BN-3, FD-4 (review round 1, major 2): « Garder le mien » survives a restart at each of its steps.
func TestKeepMineResumesAfterRestart(t *testing.T) {
	setup := keepMinePending
	t.Run("after-putblob", func(t *testing.T) {
		base, p, edit, theirs, id := setup(t)
		q := reopen(t, base, p)
		c, ok := pending(q)["pic.png"]
		if !ok || c.Doc != id || !c.Replace {
			t.Fatalf("pending after a restart = %+v, want the replacement %q", c, id)
		}
		if st, _, _, err := q.BlobState("pic.png"); err != nil || st != BlobHeld {
			t.Errorf("BlobState after a restart = %v, %v; want held", st, err)
		}
		if err := q.WriteBlob(theirs.Path, theirs.Hash, bytes.NewReader([]byte("the node's picture"))); !errors.Is(err, ErrExternalEdit) {
			t.Errorf("WriteBlob of the old version = %v, want ErrExternalEdit", err)
		}
		if got, _ := base.ReadFile("p/pic.png"); !bytes.Equal(got, edit) {
			t.Errorf("pic.png = %q, want her bytes", got)
		}
	})
	t.Run("after-content-change", func(t *testing.T) {
		base, p, edit, _, id := setup(t)
		mineEntry := blobEntry("pic.png", edit)
		if _, err := p.ApplyTree([]TreeEntry{mineEntry}); err != nil { // the tree's `content` is her hash now
			t.Fatal(err)
		}
		q := reopen(t, base, p)
		before, err := base.Stat("p/pic.png")
		if err != nil {
			t.Fatal(err)
		}
		if err := q.WriteBlob(mineEntry.Path, mineEntry.Hash, bytes.NewReader(edit)); err != nil {
			t.Fatalf("WriteBlob of her version: %v", err)
		}
		after, err := base.Stat("p/pic.png")
		if err != nil || !os.SameFile(before, after) || !after.ModTime().Equal(before.ModTime()) {
			t.Errorf("WriteBlob of her own bytes wrote the file (same inode %v, mtime %v → %v)", err == nil && os.SameFile(before, after), before.ModTime(), after.ModTime())
		}
		if c, ok := pending(q)["pic.png"]; !ok || c.Doc != id || !c.Replace {
			t.Errorf("pending = %+v, want the replacement until SettleClaim", c)
		}
		if err := q.SettleClaim("pic.png", id, SettleAttested); err != nil {
			t.Fatal(err)
		}
		if got := pending(q); len(got) != 0 {
			t.Errorf("pending after SettleClaim = %v", got)
		}
		if st, _, _, _ := q.BlobState("pic.png"); st != BlobVisible {
			t.Errorf("BlobState after the settlement = %v, want visible", st)
		}
	})
}

// mustIdentity is the identity of a claim of rel holding data, for a project of the all-zero id.
func mustIdentity(t *testing.T, rel string, data []byte) string {
	t.Helper()
	_, id := blobClaim(t, rel, data)
	return id
}

// BN-5 (code review round 2, finding 2): « Prendre la leur » after a « Garder le mien » cut by a restart retires the
// pending replacement in the same saved record, so that no resumption writes her bytes into the node's `content`
// against her last choice; the next restart finds no claim either.
func TestTakeTheirsRetiresKeepMine(t *testing.T) {
	base, p, edit, theirs, _ := keepMinePending(t)
	q := reopen(t, base, p)
	outcome, name, err := q.SetAside("pic.png", "ma version", sha256.Sum256(edit))
	if err != nil || outcome != AsideMoved {
		t.Fatalf("SetAside = %v, %q, %v; want moved", outcome, name, err)
	}
	if c, ok := pending(q)["pic.png"]; ok {
		t.Errorf("pending after « Prendre la leur » = %+v, want the replacement retired", c)
	}
	r := reopen(t, base, q)
	if c, ok := pending(r)["pic.png"]; ok {
		t.Errorf("pending after a restart = %+v, want the replacement retired", c)
	}
	if st, _, _, err := r.BlobState("pic.png"); err != nil || st != BlobAbsent {
		t.Errorf("BlobState after a restart = %v, %v; want absent, the copy due", st, err)
	}
	if err := r.WriteBlob(theirs.Path, theirs.Hash, bytes.NewReader([]byte("the node's picture"))); err != nil {
		t.Errorf("WriteBlob of the node's version: %v", err)
	}
}

// BN-5, FD-4 (code review round 2, finding 4): a replacement claim retired while the tree still gives the path its
// blob node ends the claim alone: the path stays the node's, her file holds it (held), and the arrival never writes
// over it; a restart finds it so. Her file changed since the claim, so the replacement is not resumed.
func TestRetiredReplacementLeavesThePathHeld(t *testing.T) {
	base, p, _, theirs, id := keepMinePending(t)
	changed := []byte("she drew on it again")
	if err := base.WriteFile("p/pic.png", changed, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.SettleClaim("pic.png", id, SettleRetired); err != nil {
		t.Fatal(err)
	}
	q := p
	for i := range 2 {
		if i == 1 {
			q = reopen(t, base, p)
		}
		if c, ok := pending(q)["pic.png"]; ok {
			t.Errorf("run %d: pending = %+v, want the replacement retired", i, c)
		}
		if st, sum, _, err := q.BlobState("pic.png"); err != nil || st != BlobHeld || sum != sha256.Sum256(changed) {
			t.Errorf("run %d: BlobState = %v, %x, %v; want held by her changed file", i, st, sum, err)
		}
		if err := q.WriteBlob(theirs.Path, theirs.Hash, bytes.NewReader([]byte("the node's picture"))); !errors.Is(err, ErrExternalEdit) {
			t.Errorf("run %d: WriteBlob of the node's version = %v, want ErrExternalEdit", i, err)
		}
		if got, _ := base.ReadFile("p/pic.png"); !bytes.Equal(got, changed) {
			t.Errorf("run %d: pic.png = %q, want her changed bytes", i, got)
		}
	}
}
