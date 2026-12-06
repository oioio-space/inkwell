// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"cmp"
	"crypto/ed25519"
	"crypto/mldsa"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/protocol/sig"
)

// pqSigner is a [CompositeSigner] for a pqDevice; ml, when not nil, signs instead of the device's own ML-DSA key (an
// issuer whose composite key is not the one bound to it). signs counts the composite signatures made.
type pqSigner struct {
	d     *pqDevice
	ml    *mldsa.PrivateKey
	signs int
}

func (s *pqSigner) Public() ed25519.PublicKey { return s.d.pub() }

func (s *pqSigner) Sign(domain string, msg []byte) []byte {
	return ed25519.Sign(s.d.ed, signingMessage(domain, msg))
}

func (s *pqSigner) MLDSAPublicKey() []byte { return s.key().PublicKey().Bytes() }

func (s *pqSigner) SignComposite(domain string, msg []byte) (byte, []byte, error) {
	s.signs++
	sg, err := sig.SignComposite(s.key(), s.d.ed, domain, msg)
	return sig.SigalgComposite, sg, err
}

func (s *pqSigner) key() *mldsa.PrivateKey { return cmp.Or(s.ml, s.d.ml) }

var _ CompositeSigner = (*pqSigner)(nil)

// countingSigner is a classical [Signer] that counts its signatures.
type countingSigner struct {
	*testSigner
	signs int
}

func (s *countingSigner) Sign(domain string, msg []byte) []byte {
	s.signs++
	return s.testSigner.Sign(domain, msg)
}

// hybridProject starts a hybrid project by the composite signer s through GenesisV3.
func hybridProject(t *testing.T, s CompositeSigner) *List {
	t.Helper()
	g, id, err := GenesisV3(s, "book", "automerge:abc")
	if err != nil {
		t.Fatalf("GenesisV3() = %v", err)
	}
	l := NewV3(id)
	if err := l.Apply(g); err != nil {
		t.Fatalf("Apply(GenesisV3) = %v", err)
	}
	return l
}

// replica returns a hybrid list built from l's ops as bytes only: each one encoded, decoded and applied in causal
// order, as a peer receives them.
func replica(t *testing.T, l *List) *List {
	t.Helper()
	r := NewV3(l.Project())
	for _, op := range l.Since(nil) {
		got, err := Decode(Encode(op))
		if err != nil {
			t.Fatalf("Decode(Encode(op kind %d)) = %v", op.Kind, err)
		}
		if err := r.Apply(got); err != nil {
			t.Fatalf("replica Apply(op kind %d) = %v", op.Kind, err)
		}
	}
	return r
}

// Spec §4.11.1, §4.11.2: GenesisV3 makes a version 3 genesis, sigalg 2, carrying the signer's ML-DSA-65 key, signed over
// a ProjectID of 32 zeros; its hash is the ProjectID, and a replica binds the signer's key.
func TestIssueV3Genesis(t *testing.T) {
	d := newPQ(t, 1)
	s := &pqSigner{d: d}
	g, id, err := GenesisV3(s, "book", "automerge:abc")
	if err != nil {
		t.Fatalf("GenesisV3() = %v", err)
	}
	if g.Version != opV3Version || g.Sigalg != sig.SigalgComposite || g.Kind != OpGenesis {
		t.Errorf("GenesisV3() version %d sigalg %d kind %d, want 3, 2, genesis", g.Version, g.Sigalg, g.Kind)
	}
	if !bytes.Equal(g.Key, d.mlPub()) || !bytes.Equal(g.Author, d.pub()) || !bytes.Equal(g.Subject, d.pub()) {
		t.Error("GenesisV3() does not carry the signer's keys")
	}
	if id != ProjectID(g.Hash()) {
		t.Errorf("GenesisV3() ProjectID %x, want the genesis hash %x", id[:4], g.Hash())
	}
	// The signature is the composite one over 32 zero bytes and the body, under key || author (§4.11.2).
	pub := append(bytes.Clone(d.mlPub()), d.pub()...)
	msg := append(make([]byte, len(ProjectID{})), encodeBodyV3(g)...)
	if err := sig.VerifyComposite(pub, domainOp, msg, g.CompositeSig); err != nil {
		t.Errorf("the genesis signature does not verify over zeros || body: %v", err)
	}
	l := NewV3(id)
	if err := l.Apply(g); err != nil {
		t.Fatalf("Apply(GenesisV3) = %v", err)
	}
	wantBound(t, replica(t, l), d, d.mlPub())
	if l.Role(d.pub()) != RoleAdmin {
		t.Error("the genesis signer is not admin")
	}
}

// Spec §4.11.2, §4.11.3: an Add issued on a hybrid list is a version 3 op carrying exactly the template's key, signed
// under the issuer's bound key; a replica binds that key to the subject. A key missing, of another size, or a subject
// that is not a valid Ed25519 key, is refused before anything is signed or stored.
func TestIssueV3AddCarriesKey(t *testing.T) {
	admin := &pqSigner{d: newPQ(t, 1)}
	l := hybridProject(t, admin)
	dev := newPQ(t, 2)
	add, err := l.IssueWith(admin, Op{Kind: OpAdd, Subject: dev.pub(), Role: RoleWriter, Name: "dev", Key: dev.mlPub()})
	if err != nil {
		t.Fatalf("IssueWith(Add) = %v", err)
	}
	if add.Version != opV3Version || add.Sigalg != sig.SigalgComposite || len(add.CompositeSig) == 0 {
		t.Errorf("IssueWith(Add) version %d sigalg %d, want a version 3 op with sigalg 2", add.Version, add.Sigalg)
	}
	if !bytes.Equal(add.Key, dev.mlPub()) {
		t.Error("IssueWith(Add) does not carry the template's key")
	}
	if err := VerifyV3(add, l.Project(), admin.MLDSAPublicKey()); err != nil {
		t.Errorf("the Add does not verify under the issuer's bound key: %v", err)
	}
	r := replica(t, l)
	wantBound(t, r, dev, dev.mlPub())
	if r.Role(dev.pub()) != RoleWriter {
		t.Errorf("replica Role(dev) = %v, want writer", r.Role(dev.pub()))
	}

	other := newPQ(t, 3)
	small := make([]byte, ed25519.PublicKeySize) // the identity point: a small-order key, refused (§3.2)
	small[0] = 1
	for name, tmpl := range map[string]Op{
		"no key":        {Kind: OpAdd, Subject: other.pub(), Role: RoleWriter, Name: "x"},
		"short key":     {Kind: OpAdd, Subject: other.pub(), Role: RoleWriter, Name: "x", Key: other.mlPub()[:len(other.mlPub())-1]},
		"long key":      {Kind: OpAdd, Subject: other.pub(), Role: RoleWriter, Name: "x", Key: append(other.mlPub(), 0)},
		"small subject": {Kind: OpAdd, Subject: small, Role: RoleWriter, Name: "x", Key: other.mlPub()},
	} {
		before, signs := l.Len(), admin.signs
		if _, err := l.IssueWith(admin, tmpl); !errors.Is(err, ErrMalformed) {
			t.Errorf("IssueWith(%s) = %v, want ErrMalformed", name, err)
		}
		if l.Len() != before || admin.signs != signs {
			t.Errorf("IssueWith(%s) stored or signed: %d ops (want %d), %d signatures (want %d)", name, l.Len(), before, admin.signs, signs)
		}
	}
}

// Spec §4.11.1: every other kind issued on a hybrid list is a version 3 op carrying no key, accepted by a replica, and
// IssueWith's refusals are those of a classical list.
func TestIssueV3EveryKind(t *testing.T) {
	admin := &pqSigner{d: newPQ(t, 1)}
	l := hybridProject(t, admin)
	a2, b, c := newPQ(t, 2), newPQ(t, 3), newPQ(t, 4)
	for _, d := range []*pqDevice{a2, b, c} {
		r := RoleWriter
		if d == a2 {
			r = RoleAdmin
		}
		if _, err := l.IssueWith(admin, Op{Kind: OpAdd, Subject: d.pub(), Role: r, Name: "d", Key: d.mlPub()}); err != nil {
			t.Fatalf("IssueWith(Add) = %v", err)
		}
	}
	var person Hash
	for _, m := range l.Members() {
		if m.Pub.Equal(b.pub()) {
			person = m.Person
		}
	}
	steps := []struct {
		name string
		tmpl Op
	}{
		{"SetRole", Op{Kind: OpSetRole, Subject: b.pub(), Role: RoleReader}},
		{"Suspend", Op{Kind: OpSuspend, Subject: c.pub()}},
		{"Resume", Op{Kind: OpResume, Subject: c.pub()}},
		{"Remove", Op{Kind: OpRemove, Subject: c.pub()}},
	}
	for _, st := range steps {
		op, err := l.IssueWith(admin, st.tmpl)
		if err != nil {
			t.Fatalf("IssueWith(%s) = %v", st.name, err)
		}
		if op.Version != opV3Version || op.Key != nil {
			t.Errorf("IssueWith(%s): version %d, key of %d bytes, want version 3 and no key", st.name, op.Version, len(op.Key))
		}
	}
	// A person's devices suspended together (IssueBatch), the batch all version 3.
	d2 := newPQ(t, 5)
	if _, err := l.IssueWith(admin, Op{Kind: OpAdd, Subject: d2.pub(), Role: RoleWriter, Name: "d2", Key: d2.mlPub(), Person: person}); err != nil {
		t.Fatalf("IssueWith(Add of the person's second device) = %v", err)
	}
	batch, err := l.IssueBatch(admin, []Op{{Kind: OpSuspend, Subject: b.pub()}, {Kind: OpSuspend, Subject: d2.pub()}})
	if err != nil || len(batch) != 2 {
		t.Fatalf("IssueBatch(suspend a person) = %d ops, %v", len(batch), err)
	}
	for _, op := range batch {
		if op.Version != opV3Version || op.Key != nil {
			t.Errorf("IssueBatch op: version %d, key of %d bytes, want version 3 and no key", op.Version, len(op.Key))
		}
	}
	r := replica(t, l)
	if r.Len() != l.Len() || !slices.Equal(r.Frontier(), l.Frontier()) {
		t.Errorf("replica has %d ops, want %d with the same frontier", r.Len(), l.Len())
	}
	if r.Role(b.pub()) != RoleReader || r.Role(c.pub()) != 0 {
		t.Errorf("replica roles: b %v (want reader), c %v (want none)", r.Role(b.pub()), r.Role(c.pub()))
	}

	// Refusals unchanged.
	writer := &pqSigner{d: d2}
	if _, err := l.IssueWith(writer, Op{Kind: OpRemove, Subject: a2.pub()}); !errors.Is(err, ErrNotAdmin) {
		t.Errorf("IssueWith(by a writer) = %v, want ErrNotAdmin", err)
	}
	if _, err := l.IssueWith(&pqSigner{d: a2}, Op{Kind: OpSetRole, Subject: admin.Public(), Role: RoleReader}); !errors.Is(err, ErrOutranked) {
		t.Errorf("IssueWith(junior demotes the creator) = %v, want ErrOutranked", err)
	}
	solo := hybridProject(t, &pqSigner{d: newPQ(t, 9)})
	self := &pqSigner{d: newPQ(t, 9)}
	if _, err := solo.IssueWith(self, Op{Kind: OpRemove, Subject: self.Public()}); !errors.Is(err, ErrLastAdmin) {
		t.Errorf("IssueWith(the last admin leaves) = %v, want ErrLastAdmin", err)
	}
	many := make([]Op, maxOps-l.Len())
	for i := range many {
		many[i] = Op{Kind: OpSuspend, Subject: b.pub()}
	}
	if _, err := l.IssueBatch(admin, many); !errors.Is(err, ErrTooManyOps) {
		t.Errorf("IssueBatch(that would seal the list) = %v, want ErrTooManyOps", err)
	}
}

// Spec §4.11.3 R-0: a hybrid list refuses to issue with a classical signer, which signs nothing, and stores nothing; a classical list
// issues version 1 even to a composite signer. Lists never mix.
func TestIssueV3NeverMixes(t *testing.T) {
	admin := &pqSigner{d: newPQ(t, 1)}
	l := hybridProject(t, admin)
	classical := &countingSigner{testSigner: &testSigner{priv: admin.d.ed}}
	dev := newPQ(t, 2)
	before := l.Len()
	if _, err := l.IssueWith(classical, Op{Kind: OpAdd, Subject: dev.pub(), Role: RoleWriter, Name: "x", Key: dev.mlPub()}); !errors.Is(err, ErrClassical) {
		t.Errorf("hybrid IssueWith(classical signer) = %v, want ErrClassical", err)
	}
	if _, err := l.IssueBatch(classical, []Op{{Kind: OpAdd, Subject: dev.pub(), Role: RoleWriter, Name: "x", Key: dev.mlPub()}}); !errors.Is(err, ErrClassical) {
		t.Errorf("hybrid IssueBatch(classical signer) = %v, want ErrClassical", err)
	}
	if l.Len() != before || classical.signs != 0 {
		t.Errorf("the hybrid list stored %d ops from a classical signer, which signed %d times", l.Len()-before, classical.signs)
	}

	g, id := Genesis(admin, "book", "automerge:abc")
	c := New(id)
	if err := c.Apply(g); err != nil {
		t.Fatal(err)
	}
	signs := admin.signs
	op, err := c.IssueWith(admin, Op{Kind: OpAdd, Subject: dev.pub(), Role: RoleWriter, Name: "x", Key: dev.mlPub()})
	if err != nil {
		t.Fatalf("classical IssueWith(composite signer) = %v", err)
	}
	if op.hybrid() || op.Key != nil || op.CompositeSig != nil || admin.signs != signs {
		t.Errorf("a classical list issued a version %d op (key %d bytes, %d composite signatures)", op.Version, len(op.Key), admin.signs-signs)
	}
}

// Spec §4.11.3 K-1, K-2: an issuer whose composite key is not the key bound to it, and an Add of a second key for a
// bound device, get an error and leave the list unchanged.
func TestIssueV3UnboundSignerStoresNothing(t *testing.T) {
	d := newPQ(t, 1)
	l := hybridProject(t, &pqSigner{d: d})
	dev := newPQ(t, 2)
	if _, err := l.IssueWith(&pqSigner{d: d}, Op{Kind: OpAdd, Subject: dev.pub(), Role: RoleWriter, Name: "x", Key: dev.mlPub()}); err != nil {
		t.Fatalf("IssueWith(Add) = %v", err)
	}
	len0, front0 := l.Len(), l.Frontier()
	unchanged := func(what string) {
		t.Helper()
		if l.Len() != len0 || !slices.Equal(l.Frontier(), front0) {
			t.Errorf("%s changed the list: %d ops (want %d)", what, l.Len(), len0)
		}
	}
	wrong := &pqSigner{d: d, ml: newPQ(t, 7).ml} // signs with a key that is not bound to d
	third := newPQ(t, 3)
	if _, err := l.IssueWith(wrong, Op{Kind: OpAdd, Subject: third.pub(), Role: RoleWriter, Name: "x", Key: third.mlPub()}); err == nil {
		t.Error("IssueWith(by an issuer signing under an unbound key) = nil, want an error")
	}
	unchanged("an unbound issuer")
	if _, err := l.IssueWith(&pqSigner{d: d}, Op{Kind: OpAdd, Subject: dev.pub(), Role: RoleReader, Name: "x", Key: third.mlPub()}); !errors.Is(err, ErrKeyConflict) {
		t.Errorf("IssueWith(a second key for a bound device) = %v, want ErrKeyConflict", err)
	}
	unchanged("a second key")
}

// Spec §4.11.1 (review of PQ1d2b2a): a version 3 op carries its seen lists, which a cut, a suspension or an exit fills;
// every op IssueWith signs on a hybrid list, with or without them, is accepted by the list and by a replica.
func TestIssueV3WithSeenListsApplies(t *testing.T) {
	admin := &pqSigner{d: newPQ(t, 1)}
	l := hybridProject(t, admin)
	b, c := newPQ(t, 2), newPQ(t, 3)
	for _, d := range []*pqDevice{b, c} {
		if _, err := l.IssueWith(admin, Op{Kind: OpAdd, Subject: d.pub(), Role: RoleWriter, Name: "d", Key: d.mlPub()}); err != nil {
			t.Fatalf("IssueWith(Add) = %v", err)
		}
	}
	seen := func() []Hash { return slices.SortedFunc(slices.Values(l.Frontier()), cmpHash) }
	for _, tmpl := range []Op{
		{Kind: OpSuspend, Subject: b.pub()},
		{Kind: OpResume, Subject: b.pub()},
		{Kind: OpSuspend, Subject: c.pub(), Seen: seen()},
		{Kind: OpResume, Subject: c.pub(), Seen: seen(), SeenListing: seen()},
		{Kind: OpSetRole, Subject: b.pub(), Role: RoleReader, SeenListing: seen()},
		{Kind: OpRemove, Subject: c.pub(), Seen: seen(), SeenListing: seen()},
	} {
		op, err := l.IssueWith(admin, tmpl)
		if err != nil {
			t.Fatalf("IssueWith(kind %d, %d seen, %d seen listing) = %v", tmpl.Kind, len(tmpl.Seen), len(tmpl.SeenListing), err)
		}
		if !slices.Equal(op.Seen, tmpl.Seen) || !slices.Equal(op.SeenListing, tmpl.SeenListing) {
			t.Errorf("IssueWith(kind %d) did not keep the template's seen lists", tmpl.Kind)
		}
	}
	if r := replica(t, l); r.Len() != l.Len() {
		t.Errorf("replica has %d ops, want %d", r.Len(), l.Len())
	}
}

// Review of PQ1d2b2a: an op that the list would refuse is refused before it is signed, a genesis as any other op.
func TestIssueV3ValidatesBeforeSigning(t *testing.T) {
	s := &pqSigner{d: newPQ(t, 1)}
	long := strings.Repeat("n", MaxName+1)
	for name, args := range map[string][2]string{"long name": {long, "automerge:abc"}, "long root": {"book", strings.Repeat("u", MaxRootURL+1)}} {
		if _, _, err := GenesisV3(s, args[0], args[1]); !errors.Is(err, ErrMalformed) {
			t.Errorf("GenesisV3(%s) = %v, want ErrMalformed", name, err)
		}
	}
	if s.signs != 0 {
		t.Errorf("GenesisV3 signed %d invalid geneses, want none", s.signs)
	}
	l := hybridProject(t, s)
	dev, signs := newPQ(t, 2), s.signs
	if _, err := l.IssueWith(s, Op{Kind: OpAdd, Subject: dev.pub(), Role: RoleWriter, Name: long, Key: dev.mlPub()}); !errors.Is(err, ErrMalformed) {
		t.Errorf("IssueWith(Add with a long name) = %v, want ErrMalformed", err)
	}
	if _, err := l.IssueWith(s, Op{Kind: OpKind(9), Subject: dev.pub()}); !errors.Is(err, ErrMalformed) {
		t.Errorf("IssueWith(kind 9) = %v, want ErrMalformed", err)
	}
	if s.signs != signs {
		t.Errorf("IssueWith signed %d invalid ops, want none", s.signs-signs)
	}
}
