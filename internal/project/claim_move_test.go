package project

import (
	"bytes"
	"testing"
)

// The user creates P and it is claimed (a free claim refuses a path a tree already lists, FD-4); a squatter then
// lists P with its own hash Ha, then Ha at Q: the user's claimed file is moved to Q if moveRenamed trusts the
// tree's ref, not the disk content.
func TestMoveRenamedSparesClaimedFile(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	mine := []byte("user's real plot")
	writeUser(t, base, "figs/plot.png", string(mine))
	sum, id := blobClaim(t, "figs/plot.png", mine)
	if err := p.ClaimBlob("figs/plot.png", sum, id, nil); err != nil {
		t.Fatalf("ClaimBlob: %v", err)
	}
	if err := p.SettleClaim("figs/plot.png", id, SettleAttested); err != nil { // settled: no claim in flight shields the file
		t.Fatal(err)
	}
	sq := blobEntry("figs/plot.png", []byte("attacker"))
	if _, err := p.ApplyTree([]TreeEntry{sq}); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteBlob(sq.Path, sq.Hash, bytes.NewReader([]byte("attacker"))); err == nil {
		t.Fatal("claimed file overwritten")
	}
	mv := sq
	mv.Path = "elsewhere/x.png"
	if _, err := p.ApplyTree([]TreeEntry{mv}); err != nil {
		t.Fatal(err)
	}
	if got, err := base.ReadFile("p/elsewhere/x.png"); err == nil && bytes.Equal(got, mine) {
		t.Error("the user's claimed file was moved by a tree whose ref never matched its content")
	}
	if got, _ := base.ReadFile("p/elsewhere/x.png"); bytes.Equal(got, []byte("attacker")) {
		t.Error("claimed file overwritten after move")
	}
}
