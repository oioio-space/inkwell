package project

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/oioio-space/inkwell/protocol/blob"
)

// concurrentLoss is BN-5a's setting: the node at pic.png held the first version, written by Inkwell; she replaced the
// file outside Inkwell and published it (a replacement claim); her own write was the node's `content` on this device
// for a moment (the tree gave it, the arrival adopted her file with no write). It returns her bytes, her claim's
// identity and the entry of a concurrent winner, stored nowhere (the tests only judge and write it).
func concurrentLoss(t *testing.T) (p *Project, mine []byte, id string, winner TreeEntry) {
	t.Helper()
	_, p, _, _ = visibleCopy(t)
	mine = []byte("her replacement")
	replaceOutside(t, p, "pic.png", mine)
	sum, id := blobClaim(t, "pic.png", mine)
	if err := p.ClaimBlobReplace("pic.png", sum, id, nil); err != nil {
		t.Fatal(err)
	}
	hers := blobEntry("pic.png", mine)
	if _, err := p.ApplyTree([]TreeEntry{hers}); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteBlob("pic.png", hers.Hash, bytes.NewReader(mine)); err != nil { // adopted: her bytes are the node's
		t.Fatal(err)
	}
	return p, mine, id, blobEntry("pic.png", []byte("the concurrent winner"))
}

// wantState fails unless pic.png is st.
func wantState(t *testing.T, p *Project, st BlobState) {
	t.Helper()
	if got, _, _, err := p.BlobState("pic.png"); err != nil || got != st {
		t.Errorf("BlobState = %v, %v; want %v", got, err, st)
	}
}

// wantPic fails unless pic.png holds data.
func wantPic(t *testing.T, p *Project, data []byte) {
	t.Helper()
	if got, err := p.root.ReadFile("pic.png"); err != nil || !bytes.Equal(got, data) {
		t.Errorf("pic.png = %q, %v; want %q", got, err, data)
	}
}

// BN-5a (model BlobArrival, ConcurrentLoserAsked): the tree's entry lists the hashes of this device's own losing
// values of the node's `content` (Lost). A file whose bytes are one of them is held, whatever its record and whether
// its claim is pending or settled (SettledIsOwned); with none listed, a later write saw hers and the winner is written
// over her unchanged file, nothing asked (AskOnSequential); « Prendre la leur » sets her file aside and the winner's
// copy becomes record and base, so the conflict that remains asks nothing.
func TestJudgeOwnLostValueHeld(t *testing.T) {
	t.Run("pending", func(t *testing.T) {
		p, mine, _, winner := concurrentLoss(t)
		winner.Lost = [][32]byte{blob.HashOf(mine)}
		if _, err := p.ApplyTree([]TreeEntry{winner}); err != nil {
			t.Fatal(err)
		}
		wantState(t, p, BlobHeld)
	})
	t.Run("settled", func(t *testing.T) {
		p, mine, id, winner := concurrentLoss(t)
		if err := p.SettleClaim("pic.png", id, SettleAttested); err != nil {
			t.Fatal(err)
		}
		winner.Lost = [][32]byte{blob.HashOf(mine)}
		if _, err := p.ApplyTree([]TreeEntry{winner}); err != nil {
			t.Fatal(err)
		}
		wantState(t, p, BlobHeld)
		err := p.WriteBlob("pic.png", winner.Hash, bytes.NewReader([]byte("the concurrent winner")))
		if !errors.Is(err, ErrExternalEdit) {
			t.Errorf("WriteBlob of the winner over her settled losing file = %v, want ErrExternalEdit", err)
		}
		wantPic(t, p, mine)
	})
	t.Run("sequential-overwrite", func(t *testing.T) {
		p, _, id, winner := concurrentLoss(t)
		if err := p.SettleClaim("pic.png", id, SettleAttested); err != nil {
			t.Fatal(err)
		}
		if _, err := p.ApplyTree([]TreeEntry{winner}); err != nil { // no lost value: a later write saw hers
			t.Fatal(err)
		}
		wantState(t, p, BlobVisible)
		data := []byte("the concurrent winner")
		if err := p.WriteBlob("pic.png", winner.Hash, bytes.NewReader(data)); err != nil {
			t.Fatalf("WriteBlob of a version that saw hers = %v, want written", err)
		}
		wantPic(t, p, data)
		wantState(t, p, BlobVisible)
	})
	t.Run("lost-reset", func(t *testing.T) { // each tree says it again: a value no longer listed holds nothing
		p, mine, id, winner := concurrentLoss(t)
		if err := p.SettleClaim("pic.png", id, SettleAttested); err != nil {
			t.Fatal(err)
		}
		winner.Lost = [][32]byte{blob.HashOf(mine)}
		if _, err := p.ApplyTree([]TreeEntry{winner}); err != nil {
			t.Fatal(err)
		}
		wantState(t, p, BlobHeld)
		winner.Lost = nil // a later write saw hers
		if _, err := p.ApplyTree([]TreeEntry{winner}); err != nil {
			t.Fatal(err)
		}
		wantState(t, p, BlobVisible)
		data := []byte("the concurrent winner")
		if err := p.WriteBlob("pic.png", winner.Hash, bytes.NewReader(data)); err != nil {
			t.Fatalf("WriteBlob once no lost value is listed = %v, want written", err)
		}
		wantPic(t, p, data)
	})
	t.Run("take-theirs", func(t *testing.T) {
		p, mine, id, winner := concurrentLoss(t)
		if err := p.SettleClaim("pic.png", id, SettleAttested); err != nil {
			t.Fatal(err)
		}
		winner.Lost = [][32]byte{blob.HashOf(mine)}
		if _, err := p.ApplyTree([]TreeEntry{winner}); err != nil {
			t.Fatal(err)
		}
		if outcome, _, err := p.SetAside("pic.png", "ma version", sha256.Sum256(mine)); err != nil || outcome != AsideMoved {
			t.Fatalf("SetAside of her losing file = %v, %v; want moved", outcome, err)
		}
		data := []byte("the concurrent winner")
		if err := p.WriteBlob("pic.png", winner.Hash, bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
		wantPic(t, p, data)
		wantBase(t, p, "pic.png", winner.Hash, true)
		p.mu.Lock()
		rec := p.m.Files["pic.png"]
		p.mu.Unlock()
		if rec != hashOf(data) {
			t.Errorf("record = %s, want the winner's %s", rec, hashOf(data))
		}
		if _, err := p.ApplyTree([]TreeEntry{winner}); err != nil { // the conflict stays in G, still listed
			t.Fatal(err)
		}
		wantState(t, p, BlobVisible)
	})
}

// BN-5a: a claim's settle records her `content` as the base of the path only when the node's `content` is then her
// version (current); a version that came concurrently (moved) leaves the base as it was, and the settle never makes
// her file Inkwell's alone: it stays held.
func TestSettleBaseOnlyIfCurrent(t *testing.T) {
	setup := func(t *testing.T) (*Project, []byte, string, TreeEntry) {
		t.Helper()
		_, p, _, old := visibleCopy(t)
		mine := []byte("her replacement")
		replaceOutside(t, p, "pic.png", mine)
		sum, id := blobClaim(t, "pic.png", mine)
		if err := p.ClaimBlobReplace("pic.png", sum, id, nil); err != nil {
			t.Fatal(err)
		}
		return p, mine, id, old
	}
	t.Run("current", func(t *testing.T) {
		p, mine, id, _ := setup(t)
		if _, err := p.ApplyTree([]TreeEntry{blobEntry("pic.png", mine)}); err != nil {
			t.Fatal(err)
		}
		if err := p.SettleClaim("pic.png", id, SettleAttested); err != nil {
			t.Fatal(err)
		}
		wantBase(t, p, "pic.png", blob.HashOf(mine), true)
	})
	t.Run("moved", func(t *testing.T) {
		p, mine, id, old := setup(t)
		winner := blobEntry("pic.png", []byte("the concurrent winner"))
		winner.Lost = [][32]byte{blob.HashOf(mine)}
		if _, err := p.ApplyTree([]TreeEntry{winner}); err != nil {
			t.Fatal(err)
		}
		if err := p.SettleClaim("pic.png", id, SettleAttested); err != nil {
			t.Fatal(err)
		}
		wantBase(t, p, "pic.png", old.Hash, true)
		wantState(t, p, BlobHeld)
		winner.Lost = nil // even once no lost value is listed, the settle alone did not make the file Inkwell's
		if _, err := p.ApplyTree([]TreeEntry{winner}); err != nil {
			t.Fatal(err)
		}
		wantState(t, p, BlobHeld)
		wantPic(t, p, mine)
	})
}

// BN-11 (LostRace across a restart): the replacement claim of her file published from the path (BlobEdited) keeps,
// with the claim, the base it replaces, saved in the record so that a restart resumes the write of `content` only
// while the node is still at that base; the mark keeps it. « Garder le mien » (a held file, her explicit act) has none.
func TestResumeReplaceChecksBase(t *testing.T) {
	pending := func(t *testing.T, p *Project) PendingClaim {
		t.Helper()
		c := p.PendingClaims()
		if len(c) != 1 {
			t.Fatalf("pending claims %+v, want one", c)
		}
		return c[0]
	}
	t.Run("published", func(t *testing.T) {
		base, p, _, old := visibleCopy(t)
		mine := []byte("her replacement")
		replaceOutside(t, p, "pic.png", mine)
		wantState(t, p, BlobEdited)
		sum, id := blobClaim(t, "pic.png", mine)
		if err := p.ClaimBlobPublish("pic.png", sum, id, nil, old.Hash); err != nil {
			t.Fatal(err)
		}
		if c := pending(t, p); !c.OnlyIfBase || c.Base != old.Hash {
			t.Errorf("pending claim %+v, want only if the node is at the base %x", c, old.Hash)
		}
		if err := p.MarkNodeWritten("pic.png", id); err != nil {
			t.Fatal(err)
		}
		q := reopen(t, base, p)
		if c := pending(t, q); !c.OnlyIfBase || c.Base != old.Hash || !c.NodeWritten || !c.Replace {
			t.Errorf("pending claim after a restart %+v, want marked, a replacement, only if at the base %x", c, old.Hash)
		}
	})
	t.Run("keep-mine", func(t *testing.T) {
		base, p, _, _ := visibleCopy(t)
		mine := []byte("her replacement")
		replaceOutside(t, p, "pic.png", mine)
		if _, err := p.ApplyTree([]TreeEntry{blobEntry("pic.png", []byte("another version"))}); err != nil {
			t.Fatal(err)
		}
		wantState(t, p, BlobHeld)
		sum, id := blobClaim(t, "pic.png", mine)
		if err := p.ClaimBlobReplace("pic.png", sum, id, nil); err != nil {
			t.Fatal(err)
		}
		if c := pending(t, reopen(t, base, p)); c.OnlyIfBase || c.Base != ([32]byte{}) || !c.Replace {
			t.Errorf("pending claim of « Garder le mien » %+v, want an unconditional replacement", c)
		}
	})
}

// BN-11 (LostRace): the claim of a publication keeps the base the webview saw, which Go is told, never infers: a
// version that came between the webview's look and the claim (the path now held, not edited) leaves the claim
// conditional on that base, so that neither the live write nor a resumption after a restart writes over it.
func TestPublishClaimKeepsWebviewBase(t *testing.T) {
	base, p, _, old := visibleCopy(t)
	mine := []byte("her replacement")
	replaceOutside(t, p, "pic.png", mine)
	wantState(t, p, BlobEdited)
	if _, err := p.ApplyTree([]TreeEntry{blobEntry("pic.png", []byte("another version"))}); err != nil {
		t.Fatal(err)
	}
	wantState(t, p, BlobHeld)
	sum, id := blobClaim(t, "pic.png", mine)
	if err := p.ClaimBlobPublish("pic.png", sum, id, nil, old.Hash); err != nil {
		t.Fatal(err)
	}
	q := reopen(t, base, p)
	c := q.PendingClaims()
	if len(c) != 1 || !c[0].Replace || !c[0].OnlyIfBase || c[0].Base != old.Hash {
		t.Errorf("pending claims after a restart %+v, want one replacement only if the node is at the base %x", c, old.Hash)
	}
}
