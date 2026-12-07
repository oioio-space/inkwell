package trust

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/oioio-space/inkwell/protocol/sig"
)

// PQ1d2c2b « classical removed »: the decoders know one format. Bytes written by the last version that knew the classical
// ones (testdata/legacy) are malformed, a sync message that carries one is malformed as a whole, and a version 3 op
// whose sigalg names a classical signature (0 or 1) is malformed while an unassigned one is its own error (§4.11.5).

func legacy(t testing.TB, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "testdata", "legacy", rel))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDecodeRefusesClassicalOps(t *testing.T) {
	for _, n := range []string{"00.op", "01.op", "02.op"} {
		if o, err := Decode(legacy(t, filepath.Join("history", n))); !errors.Is(err, ErrMalformed) {
			t.Errorf("Decode(classical op %s) = %v, %v; want ErrMalformed", n, o.Version, err)
		}
	}
	b := legacy(t, "history/01.op")
	b[0] = 2
	if _, err := Decode(b); !errors.Is(err, ErrMalformed) {
		t.Errorf("Decode(op of version 2) = %v, want ErrMalformed", err)
	}
	a := newPQ(t, 1)
	g, _ := genesisV3(t, a)
	for _, version := range []byte{0, 1, 2, 4} { // a version 3 body under another version byte
		b := Encode(g)
		b[0] = version
		if _, err := Decode(b); !errors.Is(err, ErrMalformed) {
			t.Errorf("a version 3 body under version byte %d: Decode = %v, want ErrMalformed", version, err)
		}
	}
	for sigalg, want := range map[byte]error{0: ErrMalformed, 1: ErrMalformed, 0xFF: ErrUnknownSigalg} {
		b := Encode(g)
		b[1] = sigalg
		if _, err := Decode(b); !errors.Is(err, want) {
			t.Errorf("a version 3 op with sigalg %d: Decode = %v, want %v", sigalg, err, want)
		}
	}
}

func TestDecodeRefusesClassicalAttestation(t *testing.T) {
	if a, err := DecodeAttestation(legacy(t, "attestation_v1.bin")); !errors.Is(err, ErrMalformed) {
		t.Errorf("DecodeAttestation(version 1) = version %d, %v; want ErrMalformed", a.Version, err)
	}
}

// A version 2 attestation names the composite signature only: sigalg 0 (none) and 1 (Ed25519) are classical and
// malformed, an unassigned one is its own error (§4.12). The control, untouched, decodes with sigalg 2. Review
// 2026-12-07: nothing pinned this case, so removing it from decodeAttestationV2 would have survived (mutant K11).
func TestDecodeRefusesClassicalSigalgInAttestationV2(t *testing.T) {
	admin := &pqSigner{d: newPQ(t, 1)}
	l := hybridProject(t, admin)
	att, err := NewAttestationV2(admin, l.Project(), "main", []Hash{{1}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	good := EncodeAttestation(att)
	if a, err := DecodeAttestation(good); err != nil || a.Sigalg != sig.SigalgComposite {
		t.Fatalf("control: DecodeAttestation(version 2, sigalg 2) = sigalg %d, %v", a.Sigalg, err)
	}
	for sigalg, want := range map[byte]error{0: ErrMalformed, sig.SigalgEd25519: ErrMalformed, 0xFF: ErrUnknownSigalg} {
		b := bytes.Clone(good)
		b[1] = sigalg
		if a, err := DecodeAttestation(b); !errors.Is(err, want) || a.Signer != nil {
			t.Errorf("version 2 attestation with sigalg %d: DecodeAttestation = %v, %v; want %v and nothing decoded", sigalg, a.Sigalg, err, want)
		}
	}
}

// A sync message with a valid op and a classical one is malformed as a whole: the list is not touched.
func TestSyncMessageWithClassicalOpChangesNothing(t *testing.T) {
	a := newPQ(t, 1)
	l := projectV3(t, a)
	good := craftV3(t, l, a, nil, OpAdd, newPQ(t, 3).pub(), RoleWriter, newPQ(t, 3).mlPub(), l.Frontier())
	msg := []byte{msgOps, 0, 2}
	for _, e := range [][]byte{Encode(good), legacy(t, "history/01.op")} {
		msg = append(msg, byte(len(e)>>8), byte(len(e)))
		msg = append(msg, e...)
	}
	s := NewSync[string](l)
	s.OnPeerUp("peer")
	before := l.Len()
	out, err := s.OnMessage("peer", msg)
	if !errors.Is(err, ErrMalformed) || len(out) != 0 {
		t.Errorf("OnMessage = %v outbound, %v; want ErrMalformed and nothing relayed", len(out), err)
	}
	if l.Len() != before || l.Has(good.Hash()) || l.Pending() != 0 {
		t.Errorf("the list holds %d ops (was %d), the valid op %v, %d pending", l.Len(), before, l.Has(good.Hash()), l.Pending())
	}
}

// §1.4.2: a version above the one read is ErrMalformed for the decoder (nothing is read) and also ErrUnknownVersion, which
// the link layer tells from a former version (malformed only, the sender is dropped).
func TestUnknownHigherVersionIsToldFromFormerOnes(t *testing.T) {
	a := newPQ(t, 1)
	g, _ := genesisV3(t, a)
	for version, higher := range map[byte]bool{0: false, 1: false, 2: false, 4: true, 0xFF: true} {
		b := Encode(g)
		b[0] = version
		_, err := Decode(b)
		if !errors.Is(err, ErrMalformed) || errors.Is(err, ErrUnknownVersion) != higher {
			t.Errorf("Decode(op of version %d) = %v; want ErrMalformed, unknown version %v", version, err, higher)
		}
	}
	admin := &pqSigner{d: a}
	att, err := NewAttestationV2(admin, hybridProject(t, admin).Project(), "main", []Hash{{1}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	for version, higher := range map[byte]bool{0: false, 1: false, 3: true, 0xFF: true} {
		b := EncodeAttestation(att)
		b[0] = version
		_, err := DecodeAttestation(b)
		if !errors.Is(err, ErrMalformed) || errors.Is(err, ErrUnknownVersion) != higher {
			t.Errorf("DecodeAttestation(version %d) = %v; want ErrMalformed, unknown version %v", version, err, higher)
		}
	}
}
