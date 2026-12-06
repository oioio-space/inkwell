// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/oioio-space/inkwell/protocol/sig"
)

// Spec §3.5, §4.11.1, §4.12, §1.4.2: the total size is the only check before an unassigned sigalg makes the object
// ignored: at the bound exactly and with nothing after the sigalg, it is ignored; one byte more, it is malformed.
func TestUnknownSigalgSizeBoundaries(t *testing.T) {
	for _, c := range []struct {
		name    string
		version byte
		max     int
		decode  func([]byte) error
	}{
		{"op v3", opV3Version, MaxOpV3Size, func(b []byte) error { _, err := Decode(b); return err }},
		{"attestation v2", attestV2Version, MaxAttestationV2Size, func(b []byte) error { _, err := DecodeAttestation(b); return err }},
	} {
		for _, n := range []int{2, c.max} {
			b := make([]byte, n)
			b[0], b[1] = c.version, 9
			if err := c.decode(b); !errors.Is(err, ErrUnknownSigalg) {
				t.Errorf("%s of %d bytes, sigalg 9: %v, want ErrUnknownSigalg", c.name, n, err)
			}
		}
		b := make([]byte, c.max+1)
		b[0], b[1] = c.version, 9
		if err := c.decode(b); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s of %d bytes: %v, want ErrMalformed", c.name, len(b), err)
		}
	}
}

// signedAttestationV2 returns a version 2 attestation of heads by d, signed under its own ML-DSA key.
func signedAttestationV2(t *testing.T, d *pqDevice, project ProjectID, heads []Hash) Attestation {
	t.Helper()
	a := Attestation{Version: attestV2Version, Sigalg: sig.SigalgComposite, Project: project, Signer: d.pub(), Seq: 1, Doc: "main", Heads: heads}
	s, err := sig.SignComposite(d.ml, d.ed, domainAttest, a.bodyV2())
	if err != nil {
		t.Fatal(err)
	}
	a.CompositeSig = s
	return a
}

func manyHashes(n int) []Hash {
	hs := make([]Hash, n)
	for i := range hs {
		hs[i] = sha256.Sum256([]byte{byte(i), byte(i >> 8)})
	}
	slices.SortFunc(hs, cmpHash)
	return hs
}

// Spec §4.12, §1.3: an attestation v2 holds up to 64 heads; a count beyond the bound, or beyond the bytes left, is
// refused before any allocation of that size; so is a version 1 count beyond its bound.
func TestAttestationDecodeBounds(t *testing.T) {
	a := newPQ(t, 1)
	full := EncodeAttestation(signedAttestationV2(t, a, ProjectID{1}, manyHashes(MaxHeads)))
	if got, err := DecodeAttestation(full); err != nil || len(got.Heads) != MaxHeads {
		t.Fatalf("attestation v2 with %d heads: %v", MaxHeads, err)
	}
	nheads := 2 + 32 + 32 + 8 + 2 + len("main") // offset of nheads in a version 2 attestation
	for _, c := range []struct {
		name      string
		n         uint16
		left      int    // bytes kept after nheads
		announced uint64 // the bytes the announced count would allocate
	}{
		{"64 heads, 100 bytes left", 64, 100, 64 * 32},
		{"65535 heads", 0xFFFF, 100, 0xFFFF * 32},
	} {
		x := bytes.Clone(full[:nheads+2+c.left])
		binary.BigEndian.PutUint16(x[nheads:], c.n)
		if _, err := DecodeAttestation(x); !errors.Is(err, ErrMalformed) {
			t.Errorf("v2, %s: %v, want ErrMalformed", c.name, err)
		}
		if got := bytesAllocated(20, func() { _, _ = DecodeAttestation(x) }); got >= c.announced {
			t.Errorf("v2, %s: %d bytes allocated per call, want less than %d", c.name, got, c.announced)
		}
	}
	v1, err := NewAttestation(&testSigner{a.ed}, ProjectID{1}, "main", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	x := EncodeAttestation(v1)
	at := 1 + 32 + 32 + 8 + 2 + len("main")
	binary.BigEndian.PutUint16(x[at:], 0xFFFF)
	if _, err := DecodeAttestation(x); !errors.Is(err, ErrMalformed) {
		t.Errorf("v1, 65535 heads: %v, want ErrMalformed", err)
	}
	if got := bytesAllocated(20, func() { _, _ = DecodeAttestation(x) }); got >= 0xFFFF*32 {
		t.Errorf("v1, 65535 heads: %d bytes allocated per call before refusing", got)
	}
}

// Spec §4.11.1: Seen and SeenListing hold up to 64 hashes each and are empty in a genesis.
func TestOpV3FrontierBounds(t *testing.T) {
	a, b := newPQ(t, 1), newPQ(t, 2)
	l := projectV3(t, a)
	full := manyHashes(MaxSeen)
	o := craftV3(t, l, a, nil, OpRemove, b.pub(), 0, nil, l.Frontier())
	o.Seen, o.SeenListing = full, full
	signV3(t, &o, a, a.ml, l.Project())
	if got, err := Decode(Encode(o)); err != nil || len(got.Seen) != MaxSeen || len(got.SeenListing) != MaxSeen {
		t.Errorf("op v3 with %d hashes in each frontier: %v", MaxSeen, err)
	}
	over := o
	over.Seen = manyHashes(MaxSeen + 1)
	if err := over.validateV3(); !errors.Is(err, ErrMalformed) {
		t.Errorf("Seen of %d hashes: %v, want ErrMalformed", MaxSeen+1, err)
	}
	g := l.Since(nil)[0]
	g.Seen, g.SeenListing = full[:1], full[:1]
	if err := g.validateV3(); !errors.Is(err, ErrMalformed) {
		t.Errorf("genesis with frontiers: %v, want ErrMalformed", err)
	}
}

// Spec §4.11.1, §1.3: a count of hashes is bounded by the bytes left, not only by 64, before anything is allocated;
// and the classical decoder refuses a count beyond 64 before allocating it.
func TestDecodeHashCountsBeforeAllocation(t *testing.T) {
	a, b := newPQ(t, 1), newPQ(t, 2)
	l := projectV3(t, a)
	add := Encode(craftV3(t, l, a, nil, OpAdd, b.pub(), RoleWriter, b.mlPub(), l.Frontier()))
	prev := 4 + 8 + 3*32 + 2 + len("dev") + 2 // offset of nprev
	x := bytes.Clone(add[:prev+1+100])
	x[prev] = 64
	if got := bytesAllocated(20, func() { _, _ = Decode(x) }); got >= 64*32 {
		t.Errorf("op v3, 64 parents announced, 100 bytes left: %d bytes allocated per call", got)
	}
	l1 := project(t, newSigner(1))
	v1 := Encode(craft(t, l1, newSigner(1), OpAdd, newSigner(2), RoleWriter, "", l1.Frontier()))
	at := 3 + 8 + 3*32 + 2 + 2 // offset of the parents' count in a version 1 op without name nor root
	y := bytes.Clone(v1[:at+1])
	y[at] = 0xFF
	if _, err := Decode(y); !errors.Is(err, ErrMalformed) {
		t.Errorf("op v1, 255 parents: %v, want ErrMalformed", err)
	}
	if got := bytesAllocated(20, func() { _, _ = Decode(y) }); got >= 255*32 {
		t.Errorf("op v1, 255 parents announced: %d bytes allocated per call before refusing", got)
	}
}

// Spec §4.3, §4.12: the first byte of an attestation is its version (1, or 2), never a byte of its project, so a
// classical attestation whose ProjectID starts with 0x02 is read as version 1; which version a list accepts is decided
// by the list (R-0), not by that byte.
func TestAttestationVersionByteNotProject(t *testing.T) {
	a := newSigner(1)
	l := project(t, a)
	id := l.Project()
	if id[0] == attestV2Version {
		t.Fatal("fixture: the project id must not start with the version byte by chance")
	}
	var two ProjectID
	two[0] = attestV2Version
	v1, err := NewAttestation(a, two, "main", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	enc := EncodeAttestation(v1)
	got, err := DecodeAttestation(enc)
	if err != nil || got.Version == attestV2Version || got.Project != two || enc[0] != attestVersion {
		t.Fatalf("v1 attestation of project 02…: %v, version %d, first byte %d", err, got.Version, enc[0])
	}
	own, err := NewAttestation(a, id, "main", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Verify(own); err != nil {
		t.Errorf("v1 attestation on its classical list: %v", err)
	}
	hl := projectV3(t, newPQ(t, 1))
	onHybrid, err := NewAttestation(a, hl.Project(), "main", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := hl.Verify(onHybrid); !errors.Is(err, ErrClassical) {
		t.Errorf("v1 attestation on a hybrid list of the same project: %v, want ErrClassical", err)
	}
}

// The memo of valid keys holds every valid key it checks, up to maxValidKeys, never more.
func TestKeyMemoBounded(t *testing.T) {
	l := NewV3(ProjectID{1})
	for i := range maxValidKeys + 3 {
		if err := l.keyOK(key(60, i).Public()); err != nil {
			t.Fatal(err)
		}
		if want := min(i+1, maxValidKeys); len(l.valid) != want {
			t.Fatalf("after %d keys the memo holds %d, want %d", i+1, len(l.valid), want)
		}
	}
	if err := l.keyOK(make([]byte, 32)); err == nil || len(l.valid) != maxValidKeys {
		t.Errorf("an invalid key: %v, memo %d", err, len(l.valid))
	}
}

// The skeleton of a hybrid list is always its stored ops in ≺ order, also when concurrent ops of one Lamport arrive in
// reverse ≺ order (appended when ≺-greatest, rebuilt otherwise).
func TestSkeletonFollowsPrecedes(t *testing.T) {
	a := newPQ(t, 1)
	src := projectV3(t, a)
	g := src.Since(nil)[0]
	for i := range 6 {
		d := newPQ(t, byte(20+i))
		applyV3(t, src, craftV3(t, src, a, nil, OpAdd, d.pub(), RoleWriter, d.mlPub(), h(g)))
	}
	ops := src.Since(nil) // ≺ order
	slices.Reverse(ops[1:])
	l := NewV3(src.Project())
	for _, o := range ops {
		applyV3(t, l, o)
		if l.skel == nil {
			continue
		}
		want := slices.SortedFunc(func(yield func(*node) bool) {
			for _, n := range l.ops {
				if !yield(n) {
					return
				}
			}
		}, cmpNodes)
		if !slices.Equal(l.skel.v.nodes, want) {
			t.Fatalf("after %d ops the skeleton is not the stored ops in ≺ order", l.Len())
		}
	}
	if l.Len() != len(ops) {
		t.Fatalf("%d of %d ops stored", l.Len(), len(ops))
	}
}
