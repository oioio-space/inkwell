// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"errors"
	"slices"
	"testing"
)

// Spec §4.9 rule 6 (S2), [List.IssueWith]: a suspended member is not made admin, by an Add or by a SetRole: resume it
// first.
func TestIssueRefusesPromotingSuspended(t *testing.T) {
	a, b := newSigner(1), newSigner(2)
	l := project(t, a)
	mustIssue(t, l, a, OpAdd, b, RoleWriter)
	mustIssue(t, l, a, OpSuspend, b, 0)
	for _, k := range []OpKind{OpAdd, OpSetRole} {
		if _, err := issueT(l, a, k, b.Public(), RoleAdmin, ""); !errors.Is(err, ErrSuspended) {
			t.Errorf("Issue(kind %d, admin) of a suspended member = %v, want ErrSuspended", k, err)
		}
	}
}

// newestFirst returns hs in the order capPrev ranks standing heads, ≺-greatest first.
func newestFirst(l *List, hs []Hash) []Hash {
	v := l.current()
	out := slices.Clone(hs)
	slices.SortFunc(out, func(x, y Hash) int { return v.index[y] - v.index[x] })
	return out
}

// standingHeadsFirst issues an op on a list with more heads than MaxPrev, ten of them dead: it names all the others.
func standingHeadsFirst(t *testing.T) {
	t.Helper()
	a, b := newSigner(1), newSigner(2)
	l := project(t, a)
	addB := craft(t, l, a, OpAdd, b, RoleAdmin, "", l.Frontier())
	mustApply(t, l, addB)
	remB := craft(t, l, a, OpRemove, b, 0, "", h(addB))
	mustApply(t, l, remB)
	var standing []Hash
	for i := range MaxPrev - 4 {
		o := craft(t, l, a, OpAdd, key(40, i), RoleWriter, "", h(remB))
		mustApply(t, l, o)
		standing = append(standing, o.Hash())
	}
	// B, removed, wrote ten chains of three ops concurrently with its removal (a removed key's later ops are refused,
	// §4.11.3 K-1): ten dead heads, newer in ≺ than every standing head.
	for i := range 10 {
		p := h(addB)
		for j := range 3 {
			o := craft(t, l, b, OpAdd, key(41, 3*i+j), RoleWriter, "", p)
			mustApply(t, l, o)
			p = h(o)
		}
	}
	live := standing // MaxPrev - 4 standing heads, and 10 dead ones
	op, err := issueT(l, a, OpAdd, key(42, 0).Public(), RoleWriter, "")
	if err != nil {
		t.Fatalf("Issue() = %v", err)
	}
	for _, s := range live {
		if !slices.Contains(op.Prev, s) {
			t.Fatalf("a standing head is left out of the %d parents while dead heads take slots", len(op.Prev))
		}
	}
}

// [List.IssueWith], capPrev: past MaxPrev heads, the parents are the heads that stand before those that do not, and
// among them the ≺-greatest, so that dead floods do not crowd out the ops that count.
func TestCappedPrevPrefersStandingThenNewest(t *testing.T) {
	// The heads' hashes are random, and a wrong order passes by chance on about one list in seven: six lists.
	for range 6 {
		standingHeadsFirst(t)
	}

	// With more standing heads than MaxPrev, the ≺-greatest are kept.
	a := newSigner(1)
	l2 := project(t, a)
	var all []Hash
	for i := range MaxPrev + 6 {
		o := craft(t, l2, a, OpAdd, key(43, i), RoleWriter, "", h(l2.Since(nil)[0]))
		mustApply(t, l2, o)
		all = append(all, o.Hash())
	}
	op2, err := issueT(l2, a, OpAdd, key(44, 0).Public(), RoleWriter, "")
	if err != nil {
		t.Fatalf("Issue() = %v", err)
	}
	for _, old := range newestFirst(l2, all)[MaxPrev:] {
		if slices.Contains(op2.Prev, old) {
			t.Fatalf("a ≺-older head is kept while %d newer ones exist", MaxPrev)
		}
	}
}

// [List.IssueWith], capPrev: when more heads than MaxPrev cover ops the new op must see, the issuer's latest grant is
// covered first and no more than MaxPrev parents are named, so the op stands.
func TestCappedPrevCoversIssuerGrantFirst(t *testing.T) {
	a, b, x := newSigner(1), newSigner(2), newSigner(3)
	l := project(t, a)
	g := l.Since(nil)[0]
	addX := craft(t, l, a, OpAdd, x, RoleWriter, "", h(g))
	addB := craft(t, l, a, OpAdd, b, RoleAdmin, "", h(g)) // B's grant, the oldest head: last in the order
	mustApply(t, l, addX)
	mustApply(t, l, addB)
	for i := range MaxPrev + 6 { // concurrent renamings of X: every head is about X
		mustApply(t, l, craft(t, l, a, OpSetRole, x, RoleWriter, "x"+string(rune('a'+i%26))+string(rune('a'+i/26)), h(addX)))
	}
	op, err := issueT(l, b, OpSetRole, x.Public(), RoleReader, "")
	if err != nil {
		t.Fatalf("Issue() by B = %v", err)
	}
	if len(op.Prev) > MaxPrev || !slices.Contains(op.Prev, addB.Hash()) {
		t.Errorf("%d parents, B's grant included: %v", len(op.Prev), slices.Contains(op.Prev, addB.Hash()))
	}
}

// [List.IssueWith], capPrev: a head about the subject is named even when MaxPrev newer heads that say nothing of it
// stand, also when the head covering the most is the ≺-greatest of all. The order of the heads is set by their Lamport
// numbers alone, whatever their hashes.
func TestCappedPrevNamesOldHeadOnSubject(t *testing.T) {
	a, x := newSigner(1), newSigner(2)
	l := project(t, a)
	add := func(k OpKind, subject CompositeSigner, name string, prev []Hash) Op {
		o := craft(t, l, a, k, subject, RoleWriter, name, prev)
		mustApply(t, l, o)
		return o
	}
	g := h(l.Since(nil)[0])
	addX := add(OpAdd, x, "", g)
	old := add(OpSetRole, x, "old", h(addX)) // Lamport 2
	top := addX
	for _, name := range []string{"one", "two", "three"} { // Lamport 2 to 4: the ≺-greatest head, about X
		top = add(OpSetRole, x, name, h(top))
	}
	base := add(OpAdd, key(47, 0), "", h(add(OpAdd, key(47, 1), "", g)))
	for i := range MaxPrev { // Lamport 3: newer than old, and not about X
		add(OpAdd, key(48, i), "", h(base))
	}
	op, err := issueT(l, a, OpSetRole, x.Public(), RoleReader, "")
	if err != nil {
		t.Fatalf("Issue() = %v", err)
	}
	for _, want := range []Op{old, top} {
		if !slices.Contains(op.Prev, want.Hash()) {
			t.Errorf("the head %q about the subject is left out of the %d parents", want.Name, len(op.Prev))
		}
	}
}

// Spec §4.9 rule 3(b): an exit of y that nothing spares kills y's concurrent op, whatever the size of the list (the
// sweep of spared reads up to the last op, here at a multiple of 64 ops).
func TestExitWithoutSparingAtSixtyFourOps(t *testing.T) {
	a, b := newSigner(1), newSigner(2)
	l := project(t, a)
	addB := craft(t, l, a, OpAdd, b, RoleAdmin, "", l.Frontier())
	mustApply(t, l, addB)
	i := craft(t, l, b, OpAdd, key(45, 0), RoleWriter, "", h(addB))
	k := craft(t, l, b, OpRemove, b, 0, "", h(addB)) // B's exit, concurrent to i
	mustApply(t, l, i)
	mustApply(t, l, k)
	prev := []Hash{i.Hash(), k.Hash()}
	slices.SortFunc(prev, cmpHash)
	for n := 0; l.Len() < 64; n++ { // A's ops see both: none spares i
		o := craft(t, l, a, OpAdd, key(46, n), RoleWriter, "", prev)
		mustApply(t, l, o)
		prev = h(o)
	}
	if l.Role(key(45, 0).Public()) != 0 {
		t.Error("B's op concurrent to its unspared exit took effect")
	}
}
