package project

import (
	"errors"
	"testing"
)

// TestClaimBlobNeedsTheFileAsItWasRead: ClaimBlob records that the file belongs to the
// user, but only if it is still what was read when the hash was taken; a file
// that changed since, or vanished, is refused and nothing is recorded.
func TestClaimBlobNeedsTheFileAsItWasRead(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	if err := base.WriteFile("p/a.bin", []byte("read this"), 0o600); err != nil {
		t.Fatal(err)
	}
	read, id := blobClaim(t, "a.bin", []byte("read this"))

	if err := p.ClaimBlob("a.bin", hashOf([]byte("something else")), id, nil); err == nil {
		t.Error("ClaimBlob(wrong hash of an existing file) = nil, want an error")
	}
	if err := p.ClaimBlob("missing.bin", read, id, nil); err == nil {
		t.Error("ClaimBlob(missing file) = nil, want an error")
	}
	if err := p.ClaimBlob("missing.bin", "", id, nil); err == nil {
		t.Error("ClaimBlob(missing file, empty hash) = nil, want an error")
	}
	if p.claimed["a.bin"] || p.claimed["missing.bin"] {
		t.Error("a refused ClaimBlob left a claim")
	}
	if err := p.ClaimBlob("../escape", read, id, nil); !errors.Is(err, ErrNotOwned) {
		t.Errorf("ClaimBlob(bad path) = %v, want ErrNotOwned", err)
	}

	if err := p.ClaimBlob("a.bin", read, id, nil); err != nil {
		t.Fatalf("ClaimBlob(right hash) = %v", err)
	}
	if !p.claimed["a.bin"] {
		t.Error("ClaimBlob did not record the claim")
	}
	// Claimed and recorded: it is now one of the project's files, and a write
	// of the projection over it needs the person's acknowledgement.
	if err := base.WriteFile("p/a.bin", []byte("edited outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteProjection("a.bin", []byte("ours")); !errors.Is(err, ErrExternalEdit) {
		t.Errorf("WriteProjection over an outside edit of a claimed file = %v, want ErrExternalEdit", err)
	}
}
