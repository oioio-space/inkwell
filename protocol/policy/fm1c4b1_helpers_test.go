//go:build fm1c4b1spec

// SPDX-License-Identifier: MPL-2.0

package policy_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"errors"
	"slices"
	"testing"

	"github.com/oioio-space/inkwell/protocol/policy"
	"github.com/oioio-space/inkwell/protocol/sig"
	"github.com/oioio-space/inkwell/protocol/trust"
)

// signer is a test device's keys, made from its name.
type signer struct {
	ml   *mldsa.PrivateKey
	name string
	ed   ed25519.PrivateKey
}

func newSigner(name string) *signer {
	seed := sha256.Sum256([]byte("policy/" + name))
	ml, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed[:])
	if err != nil {
		panic(err)
	}
	return &signer{ed: ed25519.NewKeyFromSeed(seed[:]), ml: ml, name: name}
}

func (s *signer) Public() ed25519.PublicKey { return s.ed.Public().(ed25519.PublicKey) }
func (s *signer) MLDSAPublicKey() []byte    { return s.ml.PublicKey().Bytes() }
func (s *signer) SignComposite(d string, msg []byte) (byte, []byte, error) {
	b, err := sig.SignComposite(s.ml, s.ed, d, msg)
	return sig.SigalgComposite, b, err
}

// device is a device of the project: its keys, its member list and its journal.
type device struct {
	*signer
	t       testing.TB
	list    *trust.List
	journal *policy.Journal
}

// on gives s its own replica of the project id.
func on(t testing.TB, s *signer, id trust.ProjectID) *device {
	l := trust.NewV3(id)
	return &device{signer: s, t: t, list: l, journal: policy.New(l)}
}

// found starts a project by the device name.
func found(t testing.TB, name string) *device {
	t.Helper()
	s := newSigner(name)
	g, id, err := trust.GenesisV3(s, "book", "automerge:abc")
	if err != nil {
		t.Fatal(err)
	}
	d := on(t, s, id)
	if err := d.list.Apply(g); err != nil {
		t.Fatal(err)
	}
	return d
}

// team is a project of admins, the first one its founder, each on its own device and up to date.
func team(t testing.TB, names ...string) []*device {
	t.Helper()
	ds := []*device{found(t, names[0])}
	for _, n := range names[1:] {
		s := newSigner(n)
		ds[0].member(trust.OpAdd, s, trust.RoleAdmin)
		ds = append(ds, on(t, s, ds[0].list.Project()))
	}
	for _, d := range ds[1:] {
		d.learn(ds[0])
	}
	return ds
}

// member issues a member op from d.
func (d *device) member(k trust.OpKind, on *signer, r trust.Role) trust.Op {
	d.t.Helper()
	op := trust.Op{Kind: k, Subject: on.Public(), Role: r}
	if k == trust.OpAdd {
		op.Key, op.Name = on.MLDSAPublicKey(), on.name
	}
	got, err := d.list.IssueWith(d, op)
	if err != nil {
		d.t.Fatalf("%s: member op %d on %s: %v", d.name, k, on.name, err)
	}
	return got
}

// learn gives d the member ops of from.
func (d *device) learn(from *device) {
	d.t.Helper()
	if _, err := d.list.ApplyAll(from.list.Since(nil)); err != nil {
		d.t.Fatal(err)
	}
}

func node(b byte) policy.NodeID    { return policy.NodeID{b, 1} }
func req(b byte) policy.RequestID  { return policy.RequestID{b, 2} }
func gest(b byte) policy.GestureID { return policy.GestureID{b, 3} }

func items(nodes ...byte) []policy.Item {
	var out []policy.Item
	for _, n := range nodes {
		out = append(out, policy.Item{Node: node(n)})
	}
	return out
}

// trash is a record of gesture g that trashes nodes, before craft fills the rest.
func trash(g byte, nodes ...byte) policy.Record {
	return policy.Record{Kind: policy.Trash, Gesture: policy.Gesture{ID: gest(g)}, Items: items(nodes...)}
}

func sortedHashes(hs []policy.Hash) []policy.Hash {
	return slices.SortedFunc(slices.Values(hs), func(a, b policy.Hash) int { return bytes.Compare(a[:], b[:]) })
}

// craft signs any record by s over d's project, whatever the rules of the journal: its parents, its member ops and its
// Lamport are exact.
func (d *device) craft(s *signer, members []policy.Hash, parents []policy.Record, r policy.Record) policy.Record {
	d.t.Helper()
	r.Author, r.Members, r.Prev, r.Lamport = s.Public(), sortedHashes(members), nil, 1
	for _, p := range parents {
		r.Prev = append(r.Prev, p.Hash())
		r.Lamport = max(r.Lamport, p.Lamport+1)
	}
	r.Prev = sortedHashes(r.Prev)
	if r.Kind == policy.Trash || r.Kind == policy.Keep {
		r.Gesture.Author = policy.Author(s.Public())
		r.Total = max(r.Total, uint32(len(r.Items))) // #nosec G115 -- a few items.
	}
	return signed(d.t, s, d.list.Project(), r)
}

// signed signs r as it is: §4.4 read here once more, without the package's own signing.
func signed(t testing.TB, s *signer, project trust.ProjectID, r policy.Record) policy.Record {
	t.Helper()
	b, err := sig.SignComposite(s.ml, s.ed, "policy-op", message(project, r))
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = b
	return r
}

func message(project trust.ProjectID, r policy.Record) []byte {
	r.Sig = nil
	return append(bytes.Clone(project[:]), policy.Encode(r)...)
}

// put applies records that must be stored.
func (d *device) put(rs ...policy.Record) {
	d.t.Helper()
	for _, r := range rs {
		if _, err := d.journal.Apply(r); err != nil {
			d.t.Fatalf("Apply() = %v", err)
		}
	}
}

// refuse applies a record that must not be stored, for the reason target.
func (d *device) refuse(what string, r policy.Record, target error) {
	d.t.Helper()
	got, err := d.journal.Apply(r)
	if !errors.Is(err, target) || got != nil {
		d.t.Errorf("%s: Apply() = %d records, %v, want %v", what, len(got), err, target)
	}
}

// holds checks the records of d's journal, whatever their order.
func (d *device) holds(what string, want ...policy.Record) {
	d.t.Helper()
	got := hashes(d.journal.Records())
	if !slices.Equal(got, hashes(want)) {
		d.t.Errorf("%s: the journal holds %x, want %x", what, short(got), short(hashes(want)))
	}
}

func hashes(rs []policy.Record) []policy.Hash {
	out := make([]policy.Hash, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.Hash())
	}
	return sortedHashes(out)
}

func short(hs []policy.Hash) [][]byte {
	var out [][]byte
	for _, h := range hs {
		out = append(out, h[:4])
	}
	return out
}
