package project

import (
	"testing"
)

// BN-11 (model BlobArrival, KeepUnwrittenAsked, QuestionOnlyOnDivergence): her edited file published from the path
// (PutBlob, a pending claim) whose node write lost to another version is held; when the node's `content` comes back to
// her base nothing diverges any more, so it is edited again (published, never kept asked), still with her bytes and her
// claim; a version other than the base holds it again.
func TestLostWriteRejudgedAtBase(t *testing.T) {
	_, p, _, old := visibleCopy(t)
	mine := []byte("her replacement")
	replaceOutside(t, p, "pic.png", mine)
	wantState(t, p, BlobEdited)
	sum, id := blobClaim(t, "pic.png", mine)
	if err := p.ClaimBlobPublish("pic.png", sum, id, nil, old.Hash); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ApplyTree([]TreeEntry{blobEntry("pic.png", []byte("another version"))}); err != nil { // her write lost
		t.Fatal(err)
	}
	wantState(t, p, BlobHeld)
	if _, err := p.ApplyTree([]TreeEntry{old}); err != nil { // the content is her base again
		t.Fatal(err)
	}
	wantState(t, p, BlobEdited)
	wantPic(t, p, mine)
	if c := p.PendingClaims(); len(c) != 1 || c[0].Doc != id {
		t.Errorf("pending claims %+v, want her claim %q kept", c, id)
	}
	if _, err := p.ApplyTree([]TreeEntry{blobEntry("pic.png", []byte("a third version"))}); err != nil {
		t.Fatal(err)
	}
	wantState(t, p, BlobHeld)
}
