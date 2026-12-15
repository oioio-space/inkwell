package app

import (
	"bytes"
	"crypto/sha256"
	"slices"
	"testing"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/trust"
	pblob "github.com/oioio-space/inkwell/protocol/blob"
)

// concurrentLoser is BN-5a's device: she replaced pic.png outside Inkwell and published it (« Garder le mien »'s
// sequence for an edited file: her bytes stored, the claim of her `content`, the tree giving it, adopted with no
// write, the claim settled), then a concurrent winner arrived, whose tree entry lists her version among this device's
// lost values. It returns the device and the winner's entry; the announcements are listened to from before the winner.
func concurrentLoser(t *testing.T) (*editedCopy, project.TreeEntry) {
	t.Helper()
	pid := trust.ProjectID{7}
	c := newEditedCopy(t, FilesOptions{Project: pid}, herPicture)
	c.restart(t)
	c.wakeups(t, 1)
	node, err := pblob.NodeID(pid, pblob.Content{Hash: c.entry.Hash, Size: c.entry.Size}, "pic.png")
	if err != nil {
		t.Fatal(err)
	}
	h, size, err := c.files.ReplaceBlob("pic.png", node)
	if err != nil {
		t.Fatal(err)
	}
	c.setTree(t, project.TreeEntry{Path: "pic.png", Type: project.NodeBlob, Hash: h, Size: size})
	c.pass(t)
	mine := pblob.Content{Hash: blob.HashOf(herPicture), Size: int64(len(herPicture))}
	if err := c.files.SettleClaim("pic.png", pblob.ClaimIdentity(node, mine), project.SettleAttested); err != nil {
		t.Fatal(err)
	}
	if st, _, _, err := c.files.BlobState("pic.png"); err != nil || st != project.BlobVisible {
		t.Fatalf("BlobState after her publication settled = %v, %v; want visible", st, err)
	}
	c.h, c.w = c.listen(), c.countWrites(nil)
	winner := c.stored(t, "pic.png", []byte("the concurrent winner's picture"))
	winner.Lost = [][32]byte{h}
	c.setTree(t, winner)
	return c, winner
}

// BN-5a (ED-14): her outside edit published and its claim settled, a concurrent winner arrives with her version among
// the lost values. Her file is never written over at the next wake-ups (the held attempt once), it is pushed once to
// the webview's banner, and BlobState is held. « Garder le mien » (ReplaceBlob) is accepted for that path; « Prendre
// la leur » (SetAside) moves her file aside and the winner is written once.
func TestConcurrentLoserKeptAndAsked(t *testing.T) {
	t.Run("held", func(t *testing.T) {
		c, _ := concurrentLoser(t)
		c.wakeups(t, 3)
		if calls, ok := c.w.count("pic.png"); calls != 1 || ok != 0 {
			t.Errorf("WriteBlob of her losing pic.png called %d times (%d wrote); want the refused attempt once", calls, ok)
		}
		if got, err := c.read(t, "pic.png"); err != nil || !bytes.Equal(got, herPicture) {
			t.Errorf("pic.png = %q, %v; want her bytes untouched", got, err)
		}
		if got := c.h.got(); !slices.Equal(got, []string{"pic.png"}) {
			t.Errorf("announced %q, want pic.png once", got)
		}
		if st, sum, _, err := c.files.BlobState("pic.png"); err != nil || st != project.BlobHeld || sum != sha256.Sum256(herPicture) {
			t.Errorf("BlobState = %v, %x, %v; want held with her sum", st, sum, err)
		}
	})
	t.Run("keep-mine", func(t *testing.T) {
		c, winner := concurrentLoser(t)
		c.wakeups(t, 1)
		node, err := pblob.NodeID(trust.ProjectID{7}, pblob.Content{Hash: c.entry.Hash, Size: c.entry.Size}, "pic.png")
		if err != nil {
			t.Fatal(err)
		}
		h, _, err := c.files.ReplaceBlob("pic.png", node)
		if err != nil || h != blob.HashOf(herPicture) {
			t.Errorf("ReplaceBlob of her held losing file = %x, %v; want her bytes accepted", h, err)
		}
		if h == winner.Hash {
			t.Error("ReplaceBlob stored the winner")
		}
	})
	t.Run("take-theirs", func(t *testing.T) {
		c, _ := concurrentLoser(t)
		c.wakeups(t, 1)
		outcome, _, err := c.files.SetAside("pic.png", "ma version", sha256.Sum256(herPicture))
		if err != nil || outcome != project.AsideMoved {
			t.Fatalf("SetAside of her losing file = %v, %v; want moved", outcome, err)
		}
		c.wakeups(t, 3)
		if calls, ok := c.w.count("pic.png"); ok != 1 {
			t.Errorf("WriteBlob of pic.png called %d times (%d wrote); want the winner written once", calls, ok)
		}
		if got, err := c.read(t, "pic.png"); err != nil || !bytes.Equal(got, []byte("the concurrent winner's picture")) {
			t.Errorf("pic.png = %q, %v; want the winner", got, err)
		}
		if st, _, _, err := c.files.BlobState("pic.png"); err != nil || st != project.BlobVisible {
			t.Errorf("BlobState after « Prendre la leur » = %v, %v; want visible", st, err)
		}
	})
}

// BN-11 (LostRace): PublishBlob claims her edited file with the base the webview says it saw, never one Go infers:
// the pending claim keeps exactly that base (its write of `content` is only over it).
func TestPublishBlobKeepsWebviewBase(t *testing.T) {
	pid := trust.ProjectID{7}
	c := newEditedCopy(t, FilesOptions{Project: pid}, herPicture)
	wantEdited(t, c.files, herPicture, c.entry.Hash)
	node, err := pblob.NodeID(pid, pblob.Content{Hash: c.entry.Hash, Size: c.entry.Size}, "pic.png")
	if err != nil {
		t.Fatal(err)
	}
	seen := [32]byte(blob.HashOf([]byte("the version the webview saw")))
	if _, _, err := c.files.PublishBlob("pic.png", node, seen); err != nil {
		t.Fatal(err)
	}
	if got := c.files.PendingClaims(); len(got) != 1 || !got[0].Replace || !got[0].OnlyIfBase || got[0].Base != seen {
		t.Errorf("pending claims %+v, want one replacement only over the webview's base %x", got, seen)
	}
}
