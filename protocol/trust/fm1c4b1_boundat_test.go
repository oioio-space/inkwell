//go:build fm1c4b1spec

// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"crypto/mldsa"
	"errors"
	"slices"
	"testing"

	"pgregory.net/rapid"
)

// The key a decision is verified under (spec §4.4, PD-4; §4.11.3, K-1; block FM1c-4b1).

// refBoundAt is « liée(past(frontier), key) » read from its text: the ops of the past by a walk of Prev, their standing
// by the naive fold of that past alone, then the keys of the standing admissions that no standing Remove follows. Nil
// unless there is exactly one.
func refBoundAt(r refQueries, key string, frontier []Hash) []byte {
	var in []int
	for h := range r.past(frontier) {
		in = append(in, r.m.index[h])
	}
	slices.Sort(in)
	if len(in) == 0 {
		return nil
	}
	stands := r.m.fold(in).stands
	keys := map[string]bool{}
	for _, a := range in {
		o := r.m.nodes[a].op
		if o.Kind != OpGenesis && o.Kind != OpAdd || string(o.Subject) != key || !stands[a] {
			continue
		}
		if !slices.ContainsFunc(in, func(x int) bool {
			return r.m.nodes[x].op.Kind == OpRemove && r.m.subject(x) == key && stands[x] && r.m.sees(x, a)
		}) {
			keys[string(o.Key)] = true
		}
	}
	if len(keys) != 1 {
		return nil
	}
	for k := range keys {
		return []byte(k)
	}
	return nil
}

// TestFM1c4b1BoundKeyAtMatchesReference: on any list, hostile authors, forged signatures and admissions under a
// forger's key included, BoundKeyAt answers as the reference at any frontier; it is the key that verified each stored
// op at that op's own parents; and it answers the same with a part of the ops, once that part holds the frontier.
func TestFM1c4b1BoundKeyAtMatchesReference(t *testing.T) {
	devs := []*pqDevice{newPQ(t, 1), newPQ(t, 2), newPQ(t, 3)}
	forger := newPQ(t, 9)
	rapid.Check(t, func(rt *rapid.T) {
		l := projectV3(rt, devs[0])
		maker := map[Hash]*mldsa.PrivateKey{}
		for i := range rapid.IntRange(1, 14).Draw(rt, "steps") {
			by, subj := rapid.SampledFrom(devs).Draw(rt, "author"), rapid.SampledFrom(devs).Draw(rt, "subject")
			k := rapid.SampledFrom([]OpKind{OpAdd, OpAdd, OpSetRole, OpRemove, OpSuspend, OpResume}).Draw(rt, "kind")
			if i < 2 {
				by, subj, k = devs[0], devs[i+1], OpAdd // or most lists would hold the founder alone.
			}
			if (k == OpSuspend || k == OpResume) && subj == by {
				continue
			}
			var r Role
			var key []byte
			if k == OpAdd || k == OpSetRole {
				r = rapid.SampledFrom([]Role{RoleAdmin, RoleAdmin, RoleWriter}).Draw(rt, "role")
			}
			if k == OpAdd {
				key = rapid.SampledFrom([]*pqDevice{subj, subj, forger}).Draw(rt, "key").mlPub()
			}
			ml := rapid.SampledFrom([]*pqDevice{by, by, forger}).Draw(rt, "signed by").ml
			o := craftV3(rt, l, by, ml, k, subj.pub(), r, key, drawPrev(rt, l, Hash{}, false))
			if l.Apply(o) == nil && l.Has(o.Hash()) {
				maker[o.Hash()] = ml
			}
		}
		ops := l.Since(nil) // parents first.
		ref, hashes := newRefQueries(l), hashesOf(ops)
		half := len(ops)/2 + 1
		part := NewV3(l.Project())
		for _, o := range ops[:half] {
			applyV3(rt, part, o)
		}
		for i, o := range ops[1:] {
			if got := l.BoundKeyAt(o.Author, o.Prev); !bytes.Equal(got, maker[o.Hash()].PublicKey().Bytes()) {
				rt.Fatalf("op %d: BoundKeyAt(its author, its parents) = %x…, not the key that verified it", i+1, prefix(got))
			}
		}
		for _, f := range drawFrontiers(rt, hashes) {
			known := !slices.ContainsFunc(f, func(h Hash) bool { return !slices.Contains(hashes[:half], h) })
			for d, dev := range append(slices.Clone(devs), forger) {
				want := refBoundAt(ref, string(dev.pub()), f)
				if got := l.BoundKeyAt(dev.pub(), f); !bytes.Equal(got, want) {
					rt.Fatalf("BoundKeyAt(%d, %x) = %x…, the reference says %x…", d, f, prefix(got), prefix(want))
				}
				if got := part.BoundKeyAt(dev.pub(), f); known && !bytes.Equal(got, want) || !known && got != nil {
					rt.Fatalf("BoundKeyAt(%d, %x) = %x… with a part of the ops, want %x… (known: %v)", d, f, prefix(got),
						prefix(want), known)
				}
			}
		}
	})
}

// TestFM1c4b1BoundKeyAtCases names what a decision needs of it.
func TestFM1c4b1BoundKeyAtCases(t *testing.T) {
	a, b, c, q := newPQ(t, 1), newPQ(t, 2), newPQ(t, 3), newPQ(t, 9)
	l := projectV3(t, a)
	genesis := l.Frontier()
	addB := craftV3(t, l, a, nil, OpAdd, b.pub(), RoleAdmin, b.mlPub(), genesis)
	applyV3(t, l, addB)
	addC := craftV3(t, l, a, nil, OpAdd, c.pub(), RoleAdmin, c.mlPub(), h(addB))
	forC := craftV3(t, l, b, nil, OpAdd, c.pub(), RoleAdmin, q.mlPub(), h(addB))
	remB := craftV3(t, l, a, nil, OpRemove, b.pub(), 0, nil, h(addB))
	for _, o := range []Op{addC, forC, remB} {
		applyV3(t, l, o)
	}
	back := craftV3(t, l, a, nil, OpAdd, b.pub(), RoleAdmin, q.mlPub(), h(remB))
	applyV3(t, l, back)
	for _, x := range []struct {
		name     string
		of       *pqDevice
		frontier []Hash
		want     []byte
	}{
		{"before its removal, which the list holds", b, h(addB), b.mlPub()},
		{"after its removal", b, h(remB), nil},
		{"admitted again with another key", b, h(back), q.mlPub()},
		{"before its admission", b, genesis, nil},
		{"admitted by an administrator who stands there", c, h(forC), q.mlPub()},
		{"admitted by an administrator removed there", c, []Hash{forC.Hash(), remB.Hash()}, nil},
		{"two admissions with two keys", c, []Hash{addC.Hash(), forC.Hash()}, nil},
		{"one of the two falls with its author", c, []Hash{addC.Hash(), forC.Hash(), remB.Hash()}, c.mlPub()},
		{"the founder", a, genesis, a.mlPub()},
		{"no frontier", a, nil, nil},
		{"an op that is not stored", a, []Hash{genesis[0], {9}}, nil},
		{"nobody", q, h(back), nil},
	} {
		if got := l.BoundKeyAt(x.of.pub(), x.frontier); !bytes.Equal(got, x.want) {
			t.Errorf("%s: BoundKeyAt() = %x…, want %x…", x.name, prefix(got), prefix(x.want))
		}
	}
	got := l.BoundKeyAt(a.pub(), genesis)
	got[0] ^= 1
	if !bytes.Equal(l.BoundKeyAt(a.pub(), genesis), a.mlPub()) {
		t.Error("the caller can write the key that the list holds")
	}
	if empty := NewV3(l.Project()); empty.BoundKeyAt(a.pub(), genesis) != nil {
		t.Error("a list without its genesis binds a key")
	}
}

// TestFM1c4b1DepartureAfterAnEarlierOp: the verdict on a departure is its op's, not that of a place in the order: an op
// that comes late and is earlier in the order moves them all (§4.9, §4.11.3).
func TestFM1c4b1DepartureAfterAnEarlierOp(t *testing.T) {
	a, b, c := newPQ(t, 1), newPQ(t, 2), newPQ(t, 3)
	l := projectV3(t, a)
	genesis := l.Frontier()
	addB := craftV3(t, l, a, nil, OpAdd, b.pub(), RoleAdmin, b.mlPub(), genesis)
	late := craftV3(t, l, a, nil, OpAdd, c.pub(), RoleWriter, c.mlPub(), genesis)
	applyV3(t, l, addB)
	bLeaves := craftV3(t, l, b, nil, OpRemove, b.pub(), 0, nil, h(addB)) // honoured: a stays.
	applyV3(t, l, bLeaves)
	aLeaves := craftV3(t, l, a, nil, OpRemove, a.pub(), 0, nil, h(bLeaves)) // not honoured: nobody else is left.
	applyV3(t, l, aLeaves)
	ask := func(when string) {
		if got := l.BoundKeyAt(b.pub(), h(bLeaves)); got != nil {
			t.Errorf("%s: a key is bound to b, who left", when)
		}
		if got := l.BoundKeyAt(a.pub(), h(aLeaves)); !bytes.Equal(got, a.mlPub()) {
			t.Errorf("%s: no key is bound to a, the last administrator", when)
		}
	}
	ask("before")
	applyV3(t, l, late)
	ask("after an earlier op")
	d := newPQ(t, 4)
	again := craftV3(t, l, b, nil, OpAdd, d.pub(), RoleAdmin, d.mlPub(), h(bLeaves))
	if err := l.Apply(again); !errors.Is(err, ErrUnbound) {
		t.Errorf("an op that b signs after it left: %v, want ErrUnbound, as in any other order of arrival", err)
	}
}

// TestFM1c4b1LastPlacesInOrder: ops that waited enter in the order in which they came, so the last places of a list go
// to the first of them (§16.1).
func TestFM1c4b1LastPlacesInOrder(t *testing.T) {
	a := newSigner(1)
	l, src := sealedPrefix(maxOps-3), sealedPrefix(maxOps-3)
	parent := craft(t, src, a, OpSetRole, newSigner(2), RoleReader, "", src.Frontier())
	if err := src.Apply(parent); err != nil {
		t.Fatal(err)
	}
	var waits []Op
	for i := range byte(4) {
		waits = append(waits, craft(t, src, a, OpAdd, newSigner(10+i), RoleWriter, "", h(parent)))
	}
	for _, o := range append(slices.Clone(waits), parent) {
		if err := l.Apply(o); err != nil {
			t.Fatal(err)
		}
	}
	for i, o := range waits {
		if l.Has(o.Hash()) != (i < 2) {
			t.Errorf("waiting op %d: stored %v, want the first two alone", i, l.Has(o.Hash()))
		}
	}
}

// benchBoundAt asks for the founder's key at the end of a list of 1,000 ops about one member, which grow makes; each
// question is made cold by what before does.
func benchBoundAt(b *testing.B, grow func(l *List, a, x *pqDevice), before func(l *List)) {
	a, x := newPQ(b, 1), newPQ(b, 2)
	l := projectV3(b, a)
	grow(l, a, x)
	f := l.Frontier()
	if n := l.Len(); n < 1000 || l.BoundKeyAt(x.pub(), f) == nil {
		b.Fatalf("%d ops, want 1000 and the member present", n)
	}
	for b.Loop() {
		before(l)
		if l.BoundKeyAt(a.pub(), f) == nil {
			b.Fatal("no key at ", f)
		}
	}
}

// BenchmarkFM1c4b1BoundKeyAt is the dearest list known for one question: 1,000 changes of role of one member.
func BenchmarkFM1c4b1BoundKeyAt(b *testing.B) {
	benchBoundAt(b, func(l *List, a, x *pqDevice) {
		applyV3(b, l, craftV3(b, l, a, nil, OpAdd, x.pub(), RoleAdmin, x.mlPub(), l.Frontier()))
		for i := range 998 {
			applyV3(b, l, craftV3(b, l, a, nil, OpSetRole, x.pub(), Role(2+i%2), nil, l.Frontier()))
		}
	}, func(*List) {})
}

// BenchmarkFM1c4b1BoundKeyAtOutOfOrder is the first question after a member op that came out of order, which drops the
// order of the ops, in the dearest list known for it: an administrator who left and came back 499 times.
func BenchmarkFM1c4b1BoundKeyAtOutOfOrder(b *testing.B) {
	benchBoundAt(b, func(l *List, a, x *pqDevice) {
		for range 500 {
			if l.Len() > 1 {
				applyV3(b, l, craftV3(b, l, x, nil, OpRemove, x.pub(), 0, nil, l.Frontier()))
			}
			applyV3(b, l, craftV3(b, l, a, nil, OpAdd, x.pub(), RoleAdmin, x.mlPub(), l.Frontier()))
		}
	}, func(l *List) { l.skel = nil })
}
