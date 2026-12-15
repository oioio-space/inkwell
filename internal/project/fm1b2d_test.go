package project

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/oioio-space/inkwell/protocol/blob"
)

// baseOf is the base this device recorded at the blob path rel (BN-11), under p.mu.
func baseOf(p *Project, rel string) ([32]byte, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b, ok := p.bases[rel]
	return b, ok
}

// wantBase fails unless the base of rel is want ((zero, false): none).
func wantBase(t *testing.T, p *Project, rel string, want [32]byte, has bool) {
	t.Helper()
	if got, ok := baseOf(p, rel); got != want || ok != has {
		t.Errorf("base of %s = %x (recorded %v), want %x (recorded %v)", rel, got, ok, want, has)
	}
}

// replaceOutside is how she replaces the visible copy of rel in her file manager.
func replaceOutside(t *testing.T, p *Project, rel string, data []byte) {
	t.Helper()
	if err := p.root.WriteFile(rel, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// BN-11: a visible copy written by WriteBlob records the node's `content` as its base, in the same record write as
// the SHA-256 (written); a file already holding the bytes is adopted with its base, and nothing is written
// (adopted); an edit landing during the write leaves base and record as they were (refused-at-recheck, BaseEarly);
// the base is read back from the record after a restart (reopened).
func TestBlobBaseRecordedWithWrite(t *testing.T) {
	t.Run("written", func(t *testing.T) {
		_, p, data, e := visibleCopy(t)
		wantBase(t, p, "pic.png", e.Hash, true)
		rec := rawRecord(t, p, "pic.png")
		if !bytes.Contains(rec, []byte(`"base":"`+hex.EncodeToString(e.Hash[:])+`"`)) || !bytes.Contains(rec, []byte(`"hash":"`+hashOf(data)+`"`)) {
			t.Errorf("record %s lacks the base and the SHA-256 of the copy together", rec)
		}
	})
	t.Run("adopted", func(t *testing.T) {
		base := newBase(t)
		p := create(t, base, "p")
		data := []byte("already there")
		e := blobEntry("pic.png", data)
		if _, err := p.ApplyTree([]TreeEntry{e}); err != nil {
			t.Fatal(err)
		}
		writeUser(t, base, "pic.png", string(data))
		if err := p.WriteBlob(e.Path, e.Hash, bytes.NewReader([]byte("never read"))); err != nil {
			t.Fatal(err)
		}
		wantBase(t, p, "pic.png", e.Hash, true)
		if got := readAt(t, p, "pic.png"); !bytes.Equal(got, data) {
			t.Errorf("pic.png = %q, want the adopted bytes untouched", got)
		}
	})
	t.Run("refused-at-recheck", func(t *testing.T) {
		_, p, _, e := visibleCopy(t)
		v2 := []byte("the second version")
		if _, err := p.ApplyTree([]TreeEntry{blobEntry("pic.png", v2)}); err != nil {
			t.Fatal(err)
		}
		before := rawRecord(t, p, "pic.png")
		p.hooks = &projHooks{afterPrepare: func(rel string) { writeAt(t, p, rel, hersBytes) }}
		if err := p.WriteBlob("pic.png", blobEntry("pic.png", v2).Hash, bytes.NewReader(v2)); !errors.Is(err, ErrExternalEdit) {
			t.Fatalf("WriteBlob = %v, want ErrExternalEdit", err)
		}
		wantBase(t, p, "pic.png", e.Hash, true)
		if after := rawRecord(t, p, "pic.png"); !bytes.Equal(after, before) {
			t.Errorf("record %s, want it unchanged %s", after, before)
		}
	})
	t.Run("reopened", func(t *testing.T) {
		base, p, _, e := visibleCopy(t)
		q := reopen(t, base, p)
		wantBase(t, q, "pic.png", e.Hash, true)
	})
}

// BN-11 (HoldWithoutDivergence): a visible copy changed outside Inkwell while the node's `content` is its base is
// « edited »: BlobState answers her bytes' SHA-256 and the base, and WriteBlob of that version leaves her bytes and
// no temporary.
func TestJudgeOutsideEditOnBase(t *testing.T) {
	_, p, data, e := visibleCopy(t)
	if st, sum, base, err := p.BlobState("pic.png"); err != nil || st != BlobVisible || sum != sha256.Sum256(data) || base != [32]byte{} {
		t.Errorf("BlobState of the unchanged copy = %v, %x, %x, %v; want visible, no base", st, sum, base, err)
	}
	mine := []byte("her drawing over it")
	replaceOutside(t, p, "pic.png", mine)
	st, sum, base, err := p.BlobState("pic.png")
	if err != nil || st != BlobEdited || sum != sha256.Sum256(mine) || base != e.Hash {
		t.Errorf("BlobState of an outside edit on the base = %v, %x, %x, %v; want edited, her SHA-256, the base %x", st, sum, base, err, e.Hash)
	}
	if err := p.WriteBlob(e.Path, e.Hash, bytes.NewReader(data)); !errors.Is(err, ErrExternalEdit) {
		t.Errorf("WriteBlob over the edit = %v, want ErrExternalEdit", err)
	}
	if got := readAt(t, p, "pic.png"); !bytes.Equal(got, mine) {
		t.Errorf("pic.png = %q, want her bytes", got)
	}
	checkClean(t, p, "pic.png")
}

// BN-11 (PublishOnDivergence), BN-5, BN-10: once the node's `content` is no longer the base (another version
// arrived), her edit is held, in either order; her claimed file stays held; an unchanged copy at a new version is
// visible and written.
func TestJudgeOutsideEditAfterNewVersion(t *testing.T) {
	v2 := []byte("a peer's second version")
	t.Run("edited-then-new-version", func(t *testing.T) {
		_, p, _, e := visibleCopy(t)
		mine := []byte("her drawing")
		replaceOutside(t, p, "pic.png", mine)
		if st, _, _, _ := p.BlobState("pic.png"); st != BlobEdited {
			t.Fatalf("BlobState = %v, want edited before the new version", st)
		}
		if _, err := p.ApplyTree([]TreeEntry{blobEntry("pic.png", v2)}); err != nil {
			t.Fatal(err)
		}
		st, _, base, err := p.BlobState("pic.png")
		if err != nil || st != BlobHeld || base != [32]byte{} {
			t.Errorf("BlobState after a new version = %v, base %x, %v; want held, no base", st, base, err)
		}
		if err := p.WriteBlob("pic.png", blobEntry("pic.png", v2).Hash, bytes.NewReader(v2)); !errors.Is(err, ErrExternalEdit) {
			t.Errorf("WriteBlob = %v, want ErrExternalEdit", err)
		}
		wantBase(t, p, "pic.png", e.Hash, true) // the base is the version this device wrote, not the node's
	})
	t.Run("new-version-then-edited", func(t *testing.T) {
		_, p, _, _ := visibleCopy(t)
		if _, err := p.ApplyTree([]TreeEntry{blobEntry("pic.png", v2)}); err != nil {
			t.Fatal(err)
		}
		if st, _, _, _ := p.BlobState("pic.png"); st != BlobVisible {
			t.Fatalf("BlobState of the unchanged copy at a new version = %v, want visible", st)
		}
		replaceOutside(t, p, "pic.png", []byte("her drawing"))
		if st, _, _, err := p.BlobState("pic.png"); err != nil || st != BlobHeld {
			t.Errorf("BlobState = %v, %v; want held: her edit of a copy the new version replaces", st, err)
		}
	})
	t.Run("her-claimed-file", func(t *testing.T) {
		_, p, _, _ := hersClaimed(t)
		if st, _, _, err := p.BlobState("pic.png"); err != nil || st != BlobHeld {
			t.Errorf("BlobState of her claimed file whose replacement lost = %v, %v; want held", st, err)
		}
		// Her edit claimed for publication while the node is still its base: the claim is hers, not « edited ».
		_, q, _, e := visibleCopy(t)
		mine := []byte("her drawing")
		replaceOutside(t, q, "pic.png", mine)
		sum, id := blobClaim(t, "pic.png", mine)
		if err := q.ClaimBlobReplace("pic.png", sum, id, nil); err != nil {
			t.Fatalf("ClaimBlobReplace of an edited file: %v", err)
		}
		if st, _, _, err := q.BlobState("pic.png"); err != nil || st != BlobHeld {
			t.Errorf("BlobState of her claimed edit (base %x) = %v, %v; want held", e.Hash, st, err)
		}
	})
	t.Run("unchanged-copy-written", func(t *testing.T) {
		_, p, _, _ := visibleCopy(t)
		e2 := blobEntry("pic.png", v2)
		if _, err := p.ApplyTree([]TreeEntry{e2}); err != nil {
			t.Fatal(err)
		}
		if err := p.WriteBlob("pic.png", e2.Hash, bytes.NewReader(v2)); err != nil {
			t.Fatal(err)
		}
		if got := readAt(t, p, "pic.png"); !bytes.Equal(got, v2) {
			t.Errorf("pic.png = %q, want the new version", got)
		}
		wantBase(t, p, "pic.png", e2.Hash, true)
	})
}

// BN-11: a publication records its base at SettleClaim, never at the claim: a found file's content once published
// (discovered), an edited path's replacement (replaced); between the claim and the settle the base is still the old
// one, also after a restart (cut-before-settle).
func TestBaseSetAtSettle(t *testing.T) {
	t.Run("discovered", func(t *testing.T) {
		base := newBase(t)
		p := create(t, base, "p")
		data := []byte("a file the pass found")
		writeUser(t, base, "pic.png", string(data))
		sum, id := blobClaim(t, "pic.png", data)
		if err := p.ClaimBlob("pic.png", sum, id, nil); err != nil {
			t.Fatal(err)
		}
		e := blobEntry("pic.png", data)
		if _, err := p.ApplyTree([]TreeEntry{e}); err != nil {
			t.Fatal(err)
		}
		if err := p.SettleClaim("pic.png", id, SettleAttested); err != nil {
			t.Fatal(err)
		}
		wantBase(t, p, "pic.png", e.Hash, true)
		wantBase(t, reopen(t, base, p), "pic.png", e.Hash, true)
	})
	t.Run("replaced", func(t *testing.T) {
		_, p, _, old := visibleCopy(t)
		mine := []byte("her replacement")
		replaceOutside(t, p, "pic.png", mine)
		sum, id := blobClaim(t, "pic.png", mine)
		if err := p.ClaimBlobReplace("pic.png", sum, id, nil); err != nil {
			t.Fatal(err)
		}
		wantBase(t, p, "pic.png", old.Hash, true) // not at the claim
		if err := p.SettleClaim("pic.png", id, SettleAttested); err != nil {
			t.Fatal(err)
		}
		wantBase(t, p, "pic.png", blob.HashOf(mine), true)
		mineEntry := blobEntry("pic.png", mine)
		if _, err := p.ApplyTree([]TreeEntry{mineEntry}); err != nil {
			t.Fatal(err)
		}
		if err := p.WriteBlob("pic.png", mineEntry.Hash, bytes.NewReader([]byte("never read"))); err != nil { // the arrival adopts her file
			t.Fatal(err)
		}
		if st, _, _, err := p.BlobState("pic.png"); err != nil || st != BlobVisible {
			t.Errorf("BlobState after the settle = %v, %v; want visible", st, err)
		}
		replaceOutside(t, p, "pic.png", []byte("and again"))
		if st, _, base, _ := p.BlobState("pic.png"); st != BlobEdited || base != blob.HashOf(mine) {
			t.Errorf("a second outside edit = %v, base %x; want edited on her published content", st, base)
		}
	})
	t.Run("cut-before-settle", func(t *testing.T) {
		base, p, _, old := visibleCopy(t)
		mine := []byte("her replacement")
		replaceOutside(t, p, "pic.png", mine)
		sum, id := blobClaim(t, "pic.png", mine)
		if err := p.ClaimBlobReplace("pic.png", sum, id, nil); err != nil {
			t.Fatal(err)
		}
		q := reopen(t, base, p)
		wantBase(t, q, "pic.png", old.Hash, true)
		if err := q.SettleClaim("pic.png", id, SettleAttested); err != nil {
			t.Fatal(err)
		}
		wantBase(t, q, "pic.png", blob.HashOf(mine), true)

		// A discovered file: no base before its settle.
		base2 := newBase(t)
		r := create(t, base2, "p")
		data := []byte("found")
		writeUser(t, base2, "found.png", string(data))
		fsum, fid := blobClaim(t, "found.png", data)
		if err := r.ClaimBlob("found.png", fsum, fid, nil); err != nil {
			t.Fatal(err)
		}
		wantBase(t, reopen(t, base2, r), "found.png", [32]byte{}, false)
	})
	t.Run("save-fails", func(t *testing.T) { // the settle's record write fails: base and claim stay as they were
		if runtime.GOOS == "windows" || os.Getuid() == 0 {
			t.Skip("needs a folder that refuses writes, which root and Windows do not")
		}
		_, p, _, old := visibleCopy(t)
		mine := []byte("her replacement")
		replaceOutside(t, p, "pic.png", mine)
		sum, id := blobClaim(t, "pic.png", mine)
		if err := p.ClaimBlobReplace("pic.png", sum, id, nil); err != nil {
			t.Fatal(err)
		}
		owned := filepath.Join(p.inkwell.Name(), ownedDir)
		var dirs []string
		if err := filepath.WalkDir(owned, func(path string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				dirs = append(dirs, path)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		for _, d := range dirs {
			if err := os.Chmod(d, 0o500); err != nil {
				t.Fatal(err)
			}
		}
		t.Cleanup(func() {
			for _, d := range dirs {
				_ = os.Chmod(d, 0o700)
			}
		})
		if err := p.SettleClaim("pic.png", id, SettleAttested); err == nil {
			t.Fatal("SettleClaim succeeded although its record cannot be written")
		}
		wantBase(t, p, "pic.png", old.Hash, true)
		if len(p.PendingClaims()) != 1 {
			t.Errorf("pending claims %+v, want the claim kept", p.PendingClaims())
		}
	})
	t.Run("lost-replacement", func(t *testing.T) {
		_, p, _, old := visibleCopy(t)
		mine := []byte("her replacement")
		replaceOutside(t, p, "pic.png", mine)
		sum, id := blobClaim(t, "pic.png", mine)
		if err := p.ClaimBlobReplace("pic.png", sum, id, nil); err != nil {
			t.Fatal(err)
		}
		if err := p.SettleClaim("pic.png", id, SettleRetired); err != nil {
			t.Fatal(err)
		}
		wantBase(t, p, "pic.png", old.Hash, true) // only an attested publication moves the base
	})
}

// BN-11: ApplyTree moving the node from p to q moves the base with the record: an outside edit at q is judged
// against it, p has none.
func TestBaseMovesWithRecord(t *testing.T) {
	base, p, data, e := visibleCopy(t)
	if _, err := p.ApplyTree([]TreeEntry{blobEntry("moved.png", data)}); err != nil {
		t.Fatal(err)
	}
	wantBase(t, p, "pic.png", [32]byte{}, false)
	wantBase(t, p, "moved.png", e.Hash, true)
	replaceOutside(t, p, "moved.png", []byte("her drawing"))
	if st, _, got, err := p.BlobState("moved.png"); err != nil || st != BlobEdited || got != e.Hash {
		t.Errorf("BlobState at the new path = %v, base %x, %v; want edited on the moved base", st, got, err)
	}
	wantBase(t, reopen(t, base, p), "moved.png", e.Hash, true)
}

// BN-11: « Prendre la leur » (SetAside) of an edited and of a held file clears the base with the record; the copy
// written next records the node's `content` as base.
func TestSetAsideClearsBase(t *testing.T) {
	t.Run("edited", func(t *testing.T) {
		_, p, data, e := visibleCopy(t)
		mine := []byte("her drawing")
		replaceOutside(t, p, "pic.png", mine)
		if outcome, _, err := p.SetAside("pic.png", "ma version", sha256.Sum256(mine)); err != nil || outcome != AsideMoved {
			t.Fatalf("SetAside of an edited file = %v, %v; want moved", outcome, err)
		}
		wantBase(t, p, "pic.png", [32]byte{}, false)
		if err := p.WriteBlob(e.Path, e.Hash, bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
		wantBase(t, p, "pic.png", e.Hash, true)
	})
	t.Run("held", func(t *testing.T) {
		_, p, mine, theirs := hersClaimed(t)
		if _, ok := baseOf(p, "pic.png"); !ok {
			t.Fatal("her published file has no base")
		}
		if outcome, _, err := p.SetAside("pic.png", "ma version", sha256.Sum256(mine)); err != nil || outcome != AsideMoved {
			t.Fatalf("SetAside of a held file = %v, %v; want moved", outcome, err)
		}
		wantBase(t, p, "pic.png", [32]byte{}, false)
		if err := p.WriteBlob(theirs.Path, theirs.Hash, bytes.NewReader([]byte("the winning picture"))); err != nil {
			t.Fatal(err)
		}
		wantBase(t, p, "pic.png", theirs.Hash, true)
	})
}

// adoptedPublication is a project where she replaced pic.png outside Inkwell, published it (claim, settle) and the
// tree gave the node her content, which the arrival adopted: her file is the node's own bytes (BN-11, product order
// of « Annuler »). It returns the first version's entry and her bytes.
func adoptedPublication(t *testing.T, settle bool) (*Project, TreeEntry, []byte) {
	t.Helper()
	_, p, _, old := visibleCopy(t)
	mine := []byte("her replacement")
	replaceOutside(t, p, "pic.png", mine)
	sum, id := blobClaim(t, "pic.png", mine)
	if err := p.ClaimBlobReplace("pic.png", sum, id, nil); err != nil {
		t.Fatal(err)
	}
	e := blobEntry("pic.png", mine)
	if _, err := p.ApplyTree([]TreeEntry{e}); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteBlob("pic.png", e.Hash, bytes.NewReader(mine)); err != nil {
		t.Fatal(err)
	}
	if settle {
		if err := p.SettleClaim("pic.png", id, SettleAttested); err != nil {
			t.Fatal(err)
		}
	}
	if st, _, _, err := p.BlobState("pic.png"); err != nil || st != BlobVisible {
		t.Fatalf("BlobState after the adoption = %v, %v; want visible", st, err)
	}
	return p, old, mine
}

// BN-11 (« Annuler »): UndoAside after her publication was adopted moves her bytes to the suffixed name (opted out)
// and frees the path, with record and base cleared, so that the base's bytes can be written back. Refused, with
// ErrUndoRefused and nothing moved, when another version arrived, when her bytes differ from sum, when she edited
// the file again, and when the file is held.
func TestUndoAsideAfterAdoption(t *testing.T) {
	t.Run("undone", func(t *testing.T) {
		p, old, mine := adoptedPublication(t, true)
		outcome, name, err := p.UndoAside("pic.png", "ma version", sha256.Sum256(mine))
		if err != nil || outcome != AsideMoved || name != "pic (ma version).png" {
			t.Fatalf("UndoAside = %v, %q, %v; want moved to « pic (ma version).png »", outcome, name, err)
		}
		if got := readAt(t, p, name); !bytes.Equal(got, mine) {
			t.Errorf("aside file = %q, want her bytes", got)
		}
		if !p.OptedOut(name) {
			t.Error("the aside file is not opted out")
		}
		if st, _, _, err := p.BlobState("pic.png"); err != nil || st != BlobAbsent {
			t.Errorf("BlobState = %v, %v; want the path free (absent)", st, err)
		}
		wantBase(t, p, "pic.png", [32]byte{}, false)
		p.mu.Lock()
		rec, owned := p.m.Files["pic.png"]
		p.mu.Unlock()
		if !owned || rec != "" {
			t.Errorf("record of pic.png = %q (owned %v); want nothing recorded", rec, owned)
		}
		// The webview republishes the base; the arrival writes it at the free path.
		if _, err := p.ApplyTree([]TreeEntry{old}); err != nil {
			t.Fatal(err)
		}
		if err := p.WriteBlob("pic.png", old.Hash, bytes.NewReader([]byte("the node's picture"))); err != nil {
			t.Fatal(err)
		}
		wantBase(t, p, "pic.png", old.Hash, true)
	})
	refused := map[string]func(t *testing.T, p *Project, mine []byte) (sum [32]byte){
		"another-version": func(t *testing.T, p *Project, mine []byte) [32]byte {
			if _, err := p.ApplyTree([]TreeEntry{blobEntry("pic.png", []byte("a peer's version"))}); err != nil {
				t.Fatal(err)
			}
			return sha256.Sum256(mine)
		},
		"bytes-differ": func(t *testing.T, p *Project, mine []byte) [32]byte {
			return sha256.Sum256([]byte("what she was shown"))
		},
		"edited-again": func(t *testing.T, p *Project, mine []byte) [32]byte {
			replaceOutside(t, p, "pic.png", []byte("drawn on again"))
			return sha256.Sum256([]byte("drawn on again"))
		},
	}
	for name, setup := range refused {
		t.Run(name, func(t *testing.T) {
			p, _, mine := adoptedPublication(t, true)
			sum := setup(t, p, mine)
			before := readAt(t, p, "pic.png")
			outcome, _, err := p.UndoAside("pic.png", "ma version", sum)
			if !errors.Is(err, ErrUndoRefused) || outcome == AsideMoved {
				t.Errorf("UndoAside = %v, %v; want ErrUndoRefused", outcome, err)
			}
			if got := readAt(t, p, "pic.png"); !bytes.Equal(got, before) {
				t.Errorf("pic.png = %q, want it untouched", got)
			}
			if _, err := p.root.Stat("pic (ma version).png"); err == nil {
				t.Error("an aside file exists after the refusal")
			}
		})
	}
	t.Run("before-adoption", func(t *testing.T) { // her content is the node's, the arrival has not adopted the file yet
		_, p, _, _ := visibleCopy(t)
		mine := []byte("her replacement")
		replaceOutside(t, p, "pic.png", mine)
		sum, id := blobClaim(t, "pic.png", mine)
		if err := p.ClaimBlobReplace("pic.png", sum, id, nil); err != nil {
			t.Fatal(err)
		}
		if err := p.SettleClaim("pic.png", id, SettleAttested); err != nil {
			t.Fatal(err)
		}
		if _, err := p.ApplyTree([]TreeEntry{blobEntry("pic.png", mine)}); err != nil {
			t.Fatal(err)
		}
		p.mu.Lock()
		claimed := p.claimed["pic.png"]
		p.mu.Unlock()
		if st, _, _, err := p.BlobState("pic.png"); err != nil || st != BlobVisible || !claimed {
			t.Fatalf("BlobState = %v (claimed %v), %v; want visible and still claimed", st, claimed, err)
		}
		if outcome, name, err := p.UndoAside("pic.png", "ma version", sha256.Sum256(mine)); err != nil || outcome != AsideMoved {
			t.Fatalf("UndoAside = %v, %q, %v; want moved", outcome, name, err)
		}
		if got := readAt(t, p, "pic (ma version).png"); !bytes.Equal(got, mine) {
			t.Errorf("aside file = %q, want her bytes", got)
		}
		p.mu.Lock()
		claimed = p.claimed["pic.png"]
		p.mu.Unlock()
		if claimed {
			t.Error("the claimed mark is left on the freed path")
		}
		wantBase(t, p, "pic.png", [32]byte{}, false)
	})
	t.Run("claim-pending", func(t *testing.T) { // adopted, not yet settled: the publication is not over
		p, _, mine := adoptedPublication(t, false)
		if _, _, err := p.UndoAside("pic.png", "ma version", sha256.Sum256(mine)); !errors.Is(err, ErrUndoRefused) {
			t.Errorf("UndoAside with the claim pending = %v, want ErrUndoRefused", err)
		}
	})
	t.Run("held", func(t *testing.T) {
		_, p, mine, _ := hersClaimed(t)
		if _, _, err := p.UndoAside("pic.png", "ma version", sha256.Sum256(mine)); !errors.Is(err, ErrUndoRefused) {
			t.Errorf("UndoAside of a held file = %v, want ErrUndoRefused", err)
		}
		if got := readAt(t, p, "pic.png"); !bytes.Equal(got, mine) {
			t.Errorf("pic.png = %q, want her bytes", got)
		}
	})
	t.Run("not-a-blob", func(t *testing.T) {
		_, p, _, _ := visibleCopy(t)
		if _, _, err := p.UndoAside("notes.typ", "ma version", [32]byte{1}); !errors.Is(err, ErrUndoRefused) {
			t.Errorf("UndoAside of a path with no blob node = %v, want ErrUndoRefused", err)
		}
	})
}

// BN-11: a record saved before the base existed (an older version of Inkwell) reopens as before: no base, so an
// outside edit is held; the adoption of the version the file already holds records the base, so the next edit is
// « edited ».
func TestBlobBaseUpgradeFromRecordWithoutBase(t *testing.T) {
	base, p, data, e := visibleCopy(t)
	p.mu.Lock()
	delete(p.bases, "pic.png")
	err := p.saveOwned("pic.png")
	p.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if rec := rawRecord(t, p, "pic.png"); bytes.Contains(rec, []byte(`"base"`)) {
		t.Fatalf("record %s still has a base", rec)
	}
	q := reopen(t, base, p)
	wantBase(t, q, "pic.png", [32]byte{}, false)
	replaceOutside(t, q, "pic.png", []byte("her drawing"))
	if st, _, _, err := q.BlobState("pic.png"); err != nil || st != BlobHeld {
		t.Errorf("BlobState of an edit with no base = %v, %v; want held, as before BN-11", st, err)
	}
	replaceOutside(t, q, "pic.png", data) // the node's bytes are back
	if err := q.WriteBlob(e.Path, e.Hash, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	wantBase(t, q, "pic.png", e.Hash, true)
}

// BN-11: a write that carries no base (a text written at a path that had a blob's copy) clears the base with the
// new record.
func TestBaseClearedByTextWrite(t *testing.T) {
	_, p, _, _ := visibleCopy(t)
	if _, err := p.ApplyTree([]TreeEntry{text("pic.png")}); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteProjection("pic.png", []byte("now a text")); err != nil {
		t.Fatal(err)
	}
	wantBase(t, p, "pic.png", [32]byte{}, false)
}
