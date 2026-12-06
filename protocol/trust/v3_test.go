// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"reflect"
	"runtime"
	"testing"

	"github.com/oioio-space/inkwell/protocol/sig"
)

// pqDevice is a test device: its Ed25519 identity and its ML-DSA-65 key, both from fixed seeds.
type pqDevice struct {
	ed ed25519.PrivateKey
	ml *mldsa.PrivateKey
}

func newPQ(t testing.TB, seed byte) *pqDevice {
	t.Helper()
	s := make([]byte, ed25519.SeedSize)
	s[0], s[1] = seed, 0x33
	h := sha256.Sum256([]byte{'v', '3', seed})
	ml, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), h[:])
	if err != nil {
		t.Fatal(err)
	}
	return &pqDevice{ed: ed25519.NewKeyFromSeed(s), ml: ml}
}

func (d *pqDevice) pub() ed25519.PublicKey { return d.ed.Public().(ed25519.PublicKey) }

func (d *pqDevice) mlPub() []byte { return d.ml.PublicKey().Bytes() }

// signV3 makes o a version 3 op signed by its author d with the ML-DSA key ml (§4.11.2).
func signV3(t failer, o *Op, d *pqDevice, ml *mldsa.PrivateKey, project ProjectID) {
	t.Helper()
	o.Version, o.Sigalg, o.Author = opV3Version, sig.SigalgComposite, d.pub()
	if o.Kind == OpGenesis {
		project = ProjectID{}
	}
	s, err := sig.SignComposite(ml, d.ed, domainOp, append(bytes.Clone(project[:]), encodeBodyV3(*o)...))
	if err != nil {
		t.Fatalf("%v", err)
	}
	o.CompositeSig = s
}

func genesisV3(t failer, d *pqDevice) (Op, ProjectID) {
	t.Helper()
	g := Op{Kind: OpGenesis, Subject: d.pub(), Role: RoleAdmin, Name: "book", RootURL: "automerge:abc", Key: d.mlPub()}
	signV3(t, &g, d, d.ml, ProjectID{})
	return g, ProjectID(g.Hash())
}

func projectV3(t failer, d *pqDevice) *List {
	t.Helper()
	g, id := genesisV3(t, d)
	l := NewV3(id)
	if err := l.Apply(g); err != nil {
		t.Fatalf("Apply(genesis v3) = %v", err)
	}
	return l
}

// craftV3 signs an op by d with the ML-DSA key ml (nil: d's own) on the parents prev, whose Lamport numbers src
// holds, as an honest or a hostile replica would, bypassing every guard. An Add carries key.
func craftV3(t failer, src *List, d *pqDevice, ml *mldsa.PrivateKey, k OpKind, subj ed25519.PublicKey, r Role, key []byte, prev []Hash) Op {
	t.Helper()
	var lam uint64
	for _, p := range prev {
		lam = max(lam, src.ops[p].op.Lamport+1)
	}
	if ml == nil {
		ml = d.ml
	}
	o := Op{Kind: k, Subject: subj, Role: r, Key: key, Prev: sortedHashes(prev), Lamport: lam}
	if k == OpAdd {
		o.Name = "dev"
	}
	signV3(t, &o, d, ml, src.Project())
	return o
}

func sortedHashes(hs []Hash) []Hash {
	out := append([]Hash(nil), hs...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if cmpHash(out[j], out[i]) < 0 {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func applyV3(t failer, l *List, o Op) {
	t.Helper()
	if err := l.Apply(o); err != nil {
		t.Fatalf("Apply(kind %d by %x) = %v", o.Kind, o.Author[:4], err)
	}
}

func wantBound(t testing.TB, l *List, d *pqDevice, want []byte) {
	t.Helper()
	if got := l.BoundKey(d.pub()); !bytes.Equal(got, want) {
		t.Errorf("BoundKey(%x) = %x…, want %x…", d.pub()[:4], prefix(got), prefix(want))
	}
}

func prefix(b []byte) []byte { return b[:min(len(b), 4)] }

// Spec §4.11.1: encode then decode is the identity for every kind; the hash is SHA-256 of the encoding and the
// ProjectID the genesis's hash.
func TestOpV3RoundTrip(t *testing.T) {
	a, b := newPQ(t, 1), newPQ(t, 2)
	l := projectV3(t, a)
	g, id := l.Since(nil)[0], l.Project()
	if ProjectID(sha256.Sum256(Encode(g))) != id {
		t.Fatal("ProjectID is not the SHA-256 of the genesis encoding")
	}
	tip := []Hash{sha256.Sum256([]byte("tip"))}
	ops := []Op{g}
	for _, o := range []Op{
		craftV3(t, l, a, nil, OpAdd, b.pub(), RoleWriter, b.mlPub(), h(g)),
		craftV3(t, l, a, nil, OpSetRole, b.pub(), RoleReader, nil, h(g)),
		craftV3(t, l, a, nil, OpRemove, b.pub(), 0, nil, h(g)),
		craftV3(t, l, a, nil, OpSuspend, b.pub(), 0, nil, h(g)),
		craftV3(t, l, a, nil, OpResume, b.pub(), 0, nil, h(g)),
	} {
		o.Seen, o.SeenListing = tip, tip
		signV3(t, &o, a, a.ml, id)
		ops = append(ops, o)
	}
	for _, o := range ops {
		enc := Encode(o)
		got, err := Decode(enc)
		if err != nil {
			t.Fatalf("Decode(kind %d) = %v", o.Kind, err)
		}
		if !reflect.DeepEqual(got, o) {
			t.Errorf("kind %d: decoded %+v, want %+v", o.Kind, got, o)
		}
		if got.Hash() != Hash(sha256.Sum256(enc)) {
			t.Errorf("kind %d: Hash is not SHA-256 of the encoding", o.Kind)
		}
	}
}

// bytesAllocated returns the bytes that f allocates per call, on average over n calls.
func bytesAllocated(n int, f func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for range n {
		f()
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / uint64(n) // #nosec G115 -- n is a small positive count.
}

// Spec §4.11.1, §1.3: an announced length (nkey, nprev, nseen, nseen_listing, name, root_url) larger than the bytes
// left is refused before any allocation of that size.
func TestOpV3DecodeBoundsBeforeAllocation(t *testing.T) {
	a, b := newPQ(t, 1), newPQ(t, 2)
	l := projectV3(t, a)
	g := l.Frontier()
	add := Encode(craftV3(t, l, a, nil, OpAdd, b.pub(), RoleWriter, b.mlPub(), g))
	const head = 4 + 8 + 3*32 // version, sigalg, kind, role, lamport, author, subject, person
	name := head
	root := name + 2 + len("dev")
	prev := root + 2
	seen := prev + 1 + 32
	listing := seen + 1
	nkey := listing + 1
	for _, c := range []struct {
		field     string
		patch     func([]byte)
		cut       int    // truncated right after the announced length: whatever it announces, few bytes are left.
		announced uint64 // the bytes the announced length would allocate.
	}{
		{"name", func(x []byte) { binary.BigEndian.PutUint16(x[name:], 0xFFFF) }, name + 2, 0xFFFF},
		{"root_url", func(x []byte) { binary.BigEndian.PutUint16(x[root:], 0xFFFF) }, root + 2, 0xFFFF},
		{"nprev", func(x []byte) { x[prev] = 64 }, prev + 1, 64 * 32},
		{"nseen", func(x []byte) { x[seen] = 64 }, seen + 1, 64 * 32},
		{"nseen_listing", func(x []byte) { x[listing] = 64 }, listing + 1, 64 * 32},
		{"nkey", func(x []byte) { binary.BigEndian.PutUint16(x[nkey:], 0xFFFF) }, nkey + 2, 0xFFFF},
	} {
		field := c.field
		x := bytes.Clone(add)
		c.patch(x)
		x = x[:c.cut]
		if _, err := Decode(x); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: Decode = %v, want ErrMalformed", field, err)
		}
		if got := bytesAllocated(50, func() { _, _ = Decode(x) }); got >= c.announced {
			t.Errorf("%s: Decode allocates %d bytes per call before refusing, want less than the %d announced", field, got, c.announced)
		}
	}
}

// Spec §3.5, §4.11.1, §4.11.5: an unassigned sigalg (3 to 255) makes the op ignored, not malformed, after the size
// check only; 0 and 1 make it malformed.
func TestOpV3UnknownSigalgIgnored(t *testing.T) {
	for s := range 256 {
		in := []byte{opV3Version, byte(s), 0xEE} // nothing after the sigalg is read
		_, err := Decode(in)
		switch {
		case s == int(sig.SigalgComposite):
			if !errors.Is(err, ErrMalformed) {
				t.Errorf("sigalg 2, truncated: %v, want ErrMalformed", err)
			}
		case s < 2:
			if !errors.Is(err, ErrMalformed) || errors.Is(err, ErrUnknownSigalg) {
				t.Errorf("sigalg %d: %v, want ErrMalformed", s, err)
			}
		default:
			if !errors.Is(err, ErrUnknownSigalg) || errors.Is(err, ErrMalformed) {
				t.Errorf("sigalg %d: %v, want ErrUnknownSigalg only", s, err)
			}
		}
	}
	big := make([]byte, MaxOpV3Size+1)
	big[0], big[1] = opV3Version, 9
	if _, err := Decode(big); !errors.Is(err, ErrMalformed) {
		t.Errorf("sigalg 9 at %d bytes: %v, want ErrMalformed (size first)", len(big), err)
	}
}

// Spec §4.11.2: the genesis is signed with a ProjectID of 32 zeros under its own carried key || author; under any
// other key or project it is refused.
func TestGenesisV3(t *testing.T) {
	a, q := newPQ(t, 1), newPQ(t, 9)
	g, id := genesisV3(t, a)
	if err := NewV3(id).Apply(g); err != nil {
		t.Fatalf("Apply(genesis) = %v", err)
	}
	if err := VerifyV3(g, id, q.mlPub()); err != nil {
		t.Errorf("VerifyV3(genesis) depends on the bound key passed: %v", err)
	}
	overProject := g
	signV3(t, &overProject, a, a.ml, ProjectID{})
	s, err := sig.SignComposite(a.ml, a.ed, domainOp, append(bytes.Clone(id[:]), encodeBodyV3(overProject)...))
	if err != nil {
		t.Fatal(err)
	}
	overProject.CompositeSig = s
	otherKey := g
	signV3(t, &otherKey, a, q.ml, ProjectID{})
	swapped := g
	swapped.Key = q.mlPub()
	for name, o := range map[string]Op{"signed over its ProjectID": overProject, "signed under another key": otherKey, "key swapped after signing": swapped} {
		if VerifyV3(o, id, nil) == nil {
			t.Errorf("%s: verified", name)
		}
		if err := NewV3(ProjectID(o.Hash())).Apply(o); err == nil {
			t.Errorf("%s: applied", name)
		}
	}
}

// Spec §4.11.3 R-0: a v1 op, even signed by an admin, is never stored in a hybrid list; nor a v3 op in a classical one.
func TestListV3RefusesClassicalOps(t *testing.T) {
	a := newPQ(t, 1)
	l := projectV3(t, a)
	v1 := &testSigner{a.ed}
	o := Op{Kind: OpAdd, Subject: newSigner(5).Public(), Author: a.pub(), Role: RoleWriter, Prev: l.Frontier(), Lamport: 1}
	o.sign(v1, l.Project())
	if err := l.Apply(o); !errors.Is(err, ErrMalformed) || !errors.Is(err, ErrClassical) {
		t.Errorf("v1 Add by the admin: %v, want ErrMalformed and ErrClassical", err)
	}
	if l.Has(o.Hash()) || l.Len() != 1 {
		t.Error("a v1 op was stored in a hybrid list")
	}
	g1, id1 := Genesis(v1, "book", "automerge:abc")
	if err := NewV3(id1).Apply(g1); !errors.Is(err, ErrClassical) {
		t.Errorf("v1 genesis in a hybrid list: %v, want ErrClassical", err)
	}
	g3, id3 := genesisV3(t, a)
	if err := New(id3).Apply(g3); !errors.Is(err, ErrClassical) {
		t.Errorf("v3 genesis in a classical list: %v, want ErrClassical", err)
	}
}

// Spec §4.11.3 K-1, « liée »: a removed admin's Add binds nothing, and a removed admin has no bound key.
func TestListV3BindsOnlyStandingAdmissions(t *testing.T) {
	a, b, c := newPQ(t, 1), newPQ(t, 2), newPQ(t, 3)
	l := projectV3(t, a)
	addB := craftV3(t, l, a, nil, OpAdd, b.pub(), RoleAdmin, b.mlPub(), l.Frontier())
	applyV3(t, l, addB)
	wantBound(t, l, b, b.mlPub())
	remB := craftV3(t, l, a, nil, OpRemove, b.pub(), 0, nil, h(addB))
	addC := craftV3(t, l, b, nil, OpAdd, c.pub(), RoleAdmin, c.mlPub(), h(addB)) // concurrent to B's removal
	applyV3(t, l, remB)
	applyV3(t, l, addC) // stored (B was an admin in its past) but it does not stand
	wantBound(t, l, b, nil)
	wantBound(t, l, c, nil)
	byC := craftV3(t, l, c, nil, OpSetRole, c.pub(), RoleReader, nil, []Hash{remB.Hash(), addC.Hash()})
	if err := l.Apply(byC); !errors.Is(err, ErrUnbound) {
		t.Errorf("op of a device admitted by a removed admin: %v, want ErrUnbound", err)
	}
	byB := craftV3(t, l, b, nil, OpSetRole, b.pub(), RoleReader, nil, []Hash{remB.Hash(), addC.Hash()})
	if err := l.Apply(byB); !errors.Is(err, ErrUnbound) {
		t.Errorf("op of a removed admin: %v, want ErrUnbound", err)
	}
}

// Spec §4.11.3 K-1: an op whose past holds two standing admissions of its author with different keys is refused,
// whichever key signed it; one that sees only one of them is stored.
func TestListV3ConflictingAdmissionsRefuse(t *testing.T) {
	a, b, c, q := newPQ(t, 1), newPQ(t, 2), newPQ(t, 3), newPQ(t, 9)
	l := projectV3(t, a)
	addB := craftV3(t, l, a, nil, OpAdd, b.pub(), RoleAdmin, b.mlPub(), l.Frontier())
	applyV3(t, l, addB)
	cGood := craftV3(t, l, a, nil, OpAdd, c.pub(), RoleAdmin, c.mlPub(), h(addB))
	cBad := craftV3(t, l, b, nil, OpAdd, c.pub(), RoleAdmin, q.mlPub(), h(addB))
	applyV3(t, l, cGood)
	applyV3(t, l, cBad)
	if got := l.BoundKey(c.pub()); got != nil {
		t.Errorf("BoundKey of a device with two keys = %x…, want none", prefix(got))
	}
	both := []Hash{cGood.Hash(), cBad.Hash()}
	for name, ml := range map[string]*mldsa.PrivateKey{"its own key": c.ml, "the other key": q.ml} {
		o := craftV3(t, l, c, ml, OpSetRole, b.pub(), RoleWriter, nil, both)
		if err := l.Apply(o); !errors.Is(err, ErrUnbound) {
			t.Errorf("op of C seeing both admissions, under %s: %v, want ErrUnbound", name, err)
		}
	}
	applyV3(t, l, craftV3(t, l, c, nil, OpSetRole, b.pub(), RoleWriter, nil, h(cGood)))
}

// Spec §4.11.3 K-2: an Add of K carrying another key than liée(passé, K) is refused; with the same key it is valid.
func TestListV3OneKeyPerDevice(t *testing.T) {
	a, b, q := newPQ(t, 1), newPQ(t, 2), newPQ(t, 9)
	l := projectV3(t, a)
	addB := craftV3(t, l, a, nil, OpAdd, b.pub(), RoleWriter, b.mlPub(), l.Frontier())
	applyV3(t, l, addB)
	other := craftV3(t, l, a, nil, OpAdd, b.pub(), RoleAdmin, q.mlPub(), h(addB))
	if err := l.Apply(other); !errors.Is(err, ErrKeyConflict) {
		t.Errorf("Add of B with another key: %v, want ErrKeyConflict", err)
	}
	applyV3(t, l, craftV3(t, l, a, nil, OpAdd, b.pub(), RoleAdmin, b.mlPub(), h(addB)))
	wantBound(t, l, b, b.mlPub())
}

// Spec §4.11.3 K-2: after a standing Remove of K, an Add of K with a new key is valid and K signs under it, not under
// its old key.
func TestListV3RemoveClearsBinding(t *testing.T) {
	a, b, q := newPQ(t, 1), newPQ(t, 2), newPQ(t, 9)
	l := projectV3(t, a)
	addB := craftV3(t, l, a, nil, OpAdd, b.pub(), RoleAdmin, b.mlPub(), l.Frontier())
	applyV3(t, l, addB)
	rem := craftV3(t, l, a, nil, OpRemove, b.pub(), 0, nil, h(addB))
	applyV3(t, l, rem)
	wantBound(t, l, b, nil)
	again := craftV3(t, l, a, nil, OpAdd, b.pub(), RoleAdmin, q.mlPub(), h(rem))
	applyV3(t, l, again)
	wantBound(t, l, b, q.mlPub())
	if err := l.Apply(craftV3(t, l, b, b.ml, OpSetRole, a.pub(), RoleAdmin, nil, h(again))); err == nil {
		t.Error("B signed under its old key after its new admission")
	}
	applyV3(t, l, craftV3(t, l, b, q.ml, OpAdd, newPQ(t, 4).pub(), RoleWriter, newPQ(t, 4).mlPub(), h(again)))
}

// Spec §4.11.3: a SetRole of a device without liée(passé, K) is refused (no member without a key).
func TestListV3SetRoleNeedsBoundKey(t *testing.T) {
	a, b, x := newPQ(t, 1), newPQ(t, 2), newPQ(t, 7)
	l := projectV3(t, a)
	if err := l.Apply(craftV3(t, l, a, nil, OpSetRole, x.pub(), RoleWriter, nil, l.Frontier())); !errors.Is(err, ErrUnbound) {
		t.Errorf("SetRole of a never admitted key: %v, want ErrUnbound", err)
	}
	addB := craftV3(t, l, a, nil, OpAdd, b.pub(), RoleWriter, b.mlPub(), l.Frontier())
	applyV3(t, l, addB)
	applyV3(t, l, craftV3(t, l, a, nil, OpSetRole, b.pub(), RoleReader, nil, h(addB)))
}

// Spec §4.11.5: an op whose parents are missing waits only once its signature verifies under liée(liste courante,
// auteur); otherwise it is dropped and never counted pending. Once its parents arrive it is verified again on its
// own past (K-1).
func TestListV3PendingVerifiedBeforeBuffering(t *testing.T) {
	a, b, q, d := newPQ(t, 1), newPQ(t, 2), newPQ(t, 9), newPQ(t, 4)
	src := projectV3(t, a)
	addB := craftV3(t, src, a, nil, OpAdd, b.pub(), RoleAdmin, b.mlPub(), src.Frontier())
	applyV3(t, src, addB)
	l := fork3(t, src)
	gap := craftV3(t, src, a, nil, OpAdd, d.pub(), RoleWriter, d.mlPub(), h(addB))
	applyV3(t, src, gap) // l does not have it: ops on top of it wait
	for name, o := range map[string]Op{
		"bad signature":  craftV3(t, src, b, q.ml, OpSetRole, d.pub(), RoleReader, nil, h(gap)),
		"no bound key":   craftV3(t, src, q, nil, OpSetRole, d.pub(), RoleReader, nil, h(gap)),
		"by a non-admin": craftV3(t, src, d, nil, OpSetRole, d.pub(), RoleReader, nil, h(gap)),
	} {
		if err := l.Apply(o); err == nil {
			t.Errorf("%s: buffered", name)
		}
	}
	if l.Pending() != 0 {
		t.Fatalf("Pending() = %d after refused ops, want 0", l.Pending())
	}
	good := craftV3(t, src, b, nil, OpSetRole, d.pub(), RoleReader, nil, h(gap))
	applyV3(t, l, good)
	if l.Pending() != 1 {
		t.Fatalf("Pending() = %d, want 1", l.Pending())
	}
	applyV3(t, l, gap)
	if !l.Has(good.Hash()) || l.Pending() != 0 {
		t.Fatal("the waiting op was not integrated with its parent")
	}

	// B is removed then admitted again with a new key; an op of B under the new key, on a past where B's key is the
	// old one, passes the check before waiting but is refused once its parents arrive.
	l2 := fork3(t, src)
	rem := craftV3(t, src, a, nil, OpRemove, b.pub(), 0, nil, h(addB))
	applyV3(t, l2, rem)
	again := craftV3(t, l2, a, nil, OpAdd, b.pub(), RoleAdmin, q.mlPub(), h(rem))
	applyV3(t, l2, again)
	side := craftV3(t, src, a, nil, OpSetRole, d.pub(), RoleWriter, nil, h(gap)) // B still holds its old key here
	applyV3(t, src, side)
	stale := craftV3(t, src, b, q.ml, OpSetRole, d.pub(), RoleReader, nil, h(side))
	applyV3(t, l2, stale)
	if l2.Pending() != 1 {
		t.Fatalf("Pending() = %d, want 1 (verified under the current binding)", l2.Pending())
	}
	applyV3(t, l2, side)
	if l2.Has(stale.Hash()) {
		t.Error("an op signed under a key not bound in its past was stored once its parents arrived")
	}
}

// fork3 returns an independent hybrid replica holding the ops of l.
func fork3(t testing.TB, l *List) *List {
	t.Helper()
	f := NewV3(l.Project())
	if _, err := f.ApplyAll(l.Since(nil)); err != nil {
		t.Fatalf("ApplyAll() = %v", err)
	}
	return f
}

// Spec §4.12: an attestation v2 verifies under liée(liste stockée, signer) only; a removed signer's is refused.
func TestAttestationV2UnderBoundKey(t *testing.T) {
	a, b, q := newPQ(t, 1), newPQ(t, 2), newPQ(t, 9)
	l := projectV3(t, a)
	addB := craftV3(t, l, a, nil, OpAdd, b.pub(), RoleWriter, b.mlPub(), l.Frontier())
	applyV3(t, l, addB)
	heads := []Hash{sha256.Sum256([]byte("head"))}
	mk := func(d *pqDevice, ml *mldsa.PrivateKey) Attestation {
		at := Attestation{Version: attestV2Version, Sigalg: sig.SigalgComposite, Project: l.Project(), Signer: d.pub(), Seq: 1, Doc: "main", Heads: heads}
		s, err := sig.SignComposite(ml, d.ed, domainAttest, at.bodyV2())
		if err != nil {
			t.Fatal(err)
		}
		at.CompositeSig = s
		return at
	}
	if err := l.Verify(mk(b, b.ml)); err != nil {
		t.Errorf("B's attestation under its bound key: %v", err)
	}
	if err := l.Verify(mk(b, q.ml)); !errors.Is(err, ErrBadSignature) {
		t.Errorf("B's attestation under another key: %v, want ErrBadSignature", err)
	}
	applyV3(t, l, craftV3(t, l, a, nil, OpRemove, b.pub(), 0, nil, h(addB)))
	if err := l.Verify(mk(b, b.ml)); !errors.Is(err, ErrUnbound) {
		t.Errorf("a removed signer's attestation: %v, want ErrUnbound", err)
	}
	dec, err := DecodeAttestation(EncodeAttestation(mk(a, a.ml)))
	if err != nil || l.Verify(dec) != nil {
		t.Errorf("the creator's attestation after a round trip: %v", err)
	}
}

// Spec §4.12: an attestation v1 is refused against a hybrid list, without sanction.
func TestAttestationV2RefusesV1(t *testing.T) {
	a := newPQ(t, 1)
	l := projectV3(t, a)
	v1, err := NewAttestation(&testSigner{a.ed}, l.Project(), "main", []Hash{sha256.Sum256([]byte("head"))}, 1)
	if err != nil {
		t.Fatal(err)
	}
	err = l.Verify(v1)
	if !errors.Is(err, ErrClassical) || errors.Is(err, ErrMalformed) {
		t.Errorf("attestation v1 on a hybrid list: %v, want ErrClassical without ErrMalformed", err)
	}
}
