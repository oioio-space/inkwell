package trust

import (
	"crypto/sha256"
	"errors"
	"slices"
	"testing"

	"github.com/oioio-space/inkwell/protocol/sig"
)

// PQ1d2c2a (docs/plans/2026-12-07-pq1d2c-switch.md, « PQ1d2c2a — specification »): the one new function of the block,
// NewAttestationV2, is the writer of a hybrid list's attestations (spec §4.12). Red today because it does not exist
// (the package does not build until it does, as for PQ1d2c1).

// Spec §4.12: NewAttestationV2 writes version 2, sigalg 2, a composite signature in domain attest and no Ed25519
// signature; its heads are sorted and deduplicated as NewAttestation's; the hybrid list verifies it (also after a
// round trip through the wire encoding) and the signer made exactly one composite signature.
func TestNewAttestationV2VerifiesOnAHybridList(t *testing.T) {
	admin := &pqSigner{d: newPQ(t, 1)}
	l := hybridProject(t, admin)
	before := admin.signs // the genesis was signed too
	h1, h2 := sha256.Sum256([]byte("one")), sha256.Sum256([]byte("two"))
	a, err := NewAttestationV2(admin, l.Project(), "main", []Hash{h2, h1, h2}, 7)
	if err != nil {
		t.Fatalf("NewAttestationV2() = %v", err)
	}
	if a.Version != attestV2Version || a.Sigalg != sig.SigalgComposite || len(a.CompositeSig) == 0 || a.Sig != [64]byte{} {
		t.Errorf("attestation: version %d, sigalg %d, %d composite bytes, Ed25519 signature %v; want version 2, sigalg 2, a composite signature and no Ed25519 one",
			a.Version, a.Sigalg, len(a.CompositeSig), a.Sig != [64]byte{})
	}
	if !slices.IsSortedFunc(a.Heads, cmpHash) || len(a.Heads) != 2 || a.Doc != "main" || a.Seq != 7 || a.Project != l.Project() || !a.Signer.Equal(admin.Public()) {
		t.Errorf("attestation fields: heads %d (sorted %v), doc %q, seq %d", len(a.Heads), slices.IsSortedFunc(a.Heads, cmpHash), a.Doc, a.Seq)
	}
	if n := admin.signs - before; n != 1 {
		t.Errorf("the signer made %d composite signatures for the attestation, want 1", n)
	}
	if err := l.Verify(a); err != nil {
		t.Errorf("Verify(NewAttestationV2) = %v", err)
	}
	dec, err := DecodeAttestation(EncodeAttestation(a))
	if err != nil || l.Verify(dec) != nil {
		t.Errorf("after a round trip: %v, Verify = %v", err, l.Verify(dec))
	}
}

// Spec §4.12: the fields are validated before anything is signed (an empty document, too long a name or too many heads
// is ErrMalformed and the signer is never asked), and an attestation of a signer that is not bound on the list is
// refused by the list as for any v2.
func TestNewAttestationV2ValidatesBeforeSigning(t *testing.T) {
	admin := &pqSigner{d: newPQ(t, 1)}
	l := hybridProject(t, admin)
	before := admin.signs
	head := []Hash{sha256.Sum256([]byte("h"))}
	many := make([]Hash, MaxHeads+1) // distinct, or the deduplication would bring them under the bound
	for i := range many {
		many[i] = sha256.Sum256([]byte{byte(i), byte(i >> 8)})
	}
	for name, c := range map[string]struct {
		doc   string
		heads []Hash
	}{
		"empty document": {"", head},
		"long document":  {string(make([]byte, MaxDoc+1)), head},
		"too many heads": {"main", many},
	} {
		if _, err := NewAttestationV2(admin, l.Project(), c.doc, c.heads, 1); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: NewAttestationV2() = %v, want ErrMalformed", name, err)
		}
	}
	if n := admin.signs - before; n != 0 {
		t.Errorf("a refused attestation was signed %d times", n)
	}
	stranger := &pqSigner{d: newPQ(t, 9)}
	a, err := NewAttestationV2(stranger, l.Project(), "main", head, 1)
	if err != nil {
		t.Fatalf("NewAttestationV2(stranger) = %v", err)
	}
	if err := l.Verify(a); !errors.Is(err, ErrUnbound) {
		t.Errorf("Verify(unbound signer) = %v, want ErrUnbound", err)
	}
}
