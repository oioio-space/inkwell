//go:build fm1c4aspec

// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"pgregory.net/rapid"

	"github.com/oioio-space/inkwell/protocol/internal/testutil"
)

// What the member list tells a decision (spec §4.2, rules SV-3 to SV-7; block FM1c-4a).

// refQueries answers the four queries from their text: ancestors by a walk of Prev, the standing of the ops from the
// naive fold of reference_test.go, and « admin at a frontier » as the view of one more op put on that frontier.
type refQueries struct {
	m     *refModel
	res   refResult
	pasts map[string]map[Hash]bool // by frontier, so that the reference stays affordable under the race detector
}

func newRefQueries(l *List) refQueries {
	m := newRefModel(l)
	return refQueries{m: m, res: m.fold(m.all()), pasts: map[string]map[Hash]bool{}}
}

// past is SV-3: the ops of frontier and their ancestors; nil when frontier is empty or names an op not stored.
func (r refQueries) past(frontier []Hash) map[Hash]bool {
	name := fmt.Sprintf("%x", frontier)
	if _, ok := r.pasts[name]; !ok {
		r.pasts[name] = r.walk(frontier)
	}
	return r.pasts[name]
}

func (r refQueries) walk(frontier []Hash) map[Hash]bool {
	seen := map[Hash]bool{}
	for stack := slices.Clone(frontier); len(stack) > 0; {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		i, ok := r.m.index[x]
		if !ok {
			return nil
		}
		if !seen[x] {
			seen[x] = true
			stack = append(stack, r.m.nodes[i].op.Prev...)
		}
	}
	return seen
}

func (r refQueries) inPast(x Hash, frontier []Hash) bool { return r.past(frontier)[x] }

func (r refQueries) everAdmin(key string, frontier []Hash) bool {
	for x := range r.past(frontier) {
		if o := r.m.nodes[r.m.index[x]].op; o.Role == RoleAdmin && string(o.Subject) == key {
			return true
		}
	}
	return false
}

func (r refQueries) adminAt(key string, frontier []Hash) bool {
	if len(r.past(frontier)) == 0 {
		return false
	}
	if _, ranked := r.res.rank[key]; !ranked {
		return false
	}
	probe := *r.m
	probe.nodes = append(slices.Clone(r.m.nodes), &node{op: Op{Author: []byte(key), Prev: frontier}})
	i := len(probe.nodes) - 1
	roles := r.m.survivors(r.m.othersOn(r.m.all(), r.res, key))
	susp := r.m.suspOn(r.m.all(), r.res, key, false)
	return probe.lastIs(i, r.res.base[key]) && !probe.suspendedAt(i, roles, susp)
}

func (r refQueries) cutsOn(key string, frontier []Hash) []Cut {
	past := r.past(frontier)
	var out []Cut
	for i, n := range r.m.nodes {
		if r.m.subject(i) != key || !r.res.stands[i] || r.res.exc[i] || past[n.hash] {
			continue
		}
		if n.op.Kind == OpSuspend || (r.m.isRole(i) && !r.m.grant(i)) {
			out = append(out, Cut{Hash: n.hash, Seen: n.op.Seen})
		}
	}
	return out
}

// answers is every answer of a list on the keys, the ops and the frontiers given, in one comparable value.
type answers struct {
	Admin, Ever, In map[string]bool
	Cuts            map[string][]Cut
}

func ask(l *List, keys []*testSigner, ops []Hash, frontiers [][]Hash) answers {
	a := answers{Admin: map[string]bool{}, Ever: map[string]bool{}, In: map[string]bool{}, Cuts: map[string][]Cut{}}
	for k, s := range keys {
		for f, frontier := range frontiers {
			a.Admin[fmt.Sprint(k, " at ", f)] = l.AdminAt(s.Public(), frontier)
			a.Ever[fmt.Sprint(k, " at ", f)] = l.EverAdmin(s.Public(), frontier)
			a.Cuts[fmt.Sprint(k, " at ", f)] = l.CutsOn(s.Public(), frontier)
		}
	}
	for i, x := range ops {
		for f, frontier := range frontiers {
			a.In[fmt.Sprint(i, " at ", f)] = l.InPast(x, frontier)
		}
	}
	return a
}

func (r refQueries) ask(keys []*testSigner, ops []Hash, frontiers [][]Hash) answers {
	a := answers{Admin: map[string]bool{}, Ever: map[string]bool{}, In: map[string]bool{}, Cuts: map[string][]Cut{}}
	for k, s := range keys {
		pub := string(s.Public())
		for f, frontier := range frontiers {
			a.Admin[fmt.Sprint(k, " at ", f)] = r.adminAt(pub, frontier)
			a.Ever[fmt.Sprint(k, " at ", f)] = r.everAdmin(pub, frontier)
			a.Cuts[fmt.Sprint(k, " at ", f)] = r.cutsOn(pub, frontier)
		}
	}
	for i, x := range ops {
		for f, frontier := range frontiers {
			a.In[fmt.Sprint(i, " at ", f)] = r.inPast(x, frontier)
		}
	}
	return a
}

// drawFrontiers draws frontiers over the ops: each op alone, sets of two to four of any ops (a hostile author need not
// name heads, nor sort them, nor name each once), the empty one and two that name an op nobody has.
func drawFrontiers(rt *rapid.T, hashes []Hash) [][]Hash {
	out := [][]Hash{nil, {{9}}, {hashes[len(hashes)-1], {9}}}
	for _, x := range hashes {
		out = append(out, []Hash{x})
	}
	for range 8 {
		out = append(out, rapid.SliceOfN(rapid.SampledFrom(hashes), 2, 4).Draw(rt, "frontier"))
	}
	return out
}

// SV-3 to SV-6 and SV-7 (one answer per set of ops): on any list, in any order of arrival, with questions asked while
// the ops still arrive, the four queries answer as the naive reference.
func TestFM1c4aQueriesMatchReference(t *testing.T) {
	keys := append(testKeys(), newSigner(6)) // the last one is in no list
	rapid.Check(t, func(rt *rapid.T) {
		sorted, ops := genList(rt, keys[:5])
		hashes := append(hashesOf(ops), Hash{9})
		frontiers := drawFrontiers(rt, hashes[:len(ops)])
		want := newRefQueries(sorted).ask(keys, hashes, frontiers)
		if d := cmp.Diff(want, ask(sorted, keys, hashes, frontiers), cmpopts.EquateEmpty()); d != "" {
			rt.Fatalf("in causal order (-reference +list):\n%s", d)
		}
		rng := rand.New(rand.NewPCG(rapid.Uint64().Draw(rt, "seed"), 1)) // #nosec G404 -- shuffling a test input.
		rng.Shuffle(len(ops), func(i, j int) { ops[i], ops[j] = ops[j], ops[i] })
		l := NewV3(sorted.Project())
		for i, o := range ops { // parents may miss: the op is refused, or waits
			_ = l.Apply(o)
			l.AdminAt(keys[i%len(keys)].Public(), frontiers[len(frontiers)-1])
			l.CutsOn(keys[i%len(keys)].Public(), nil)
		}
		half := slices.Concat(hashes, hashesOf(l.Since(nil)))
		part := newRefQueries(l).ask(keys, half, frontiers)
		if d := cmp.Diff(part, ask(l, keys, half, frontiers), cmpopts.EquateEmpty()); d != "" {
			rt.Fatalf("with a part of the ops (-reference +list):\n%s", d)
		}
		deliver(l, ops)
		if d := cmp.Diff(want, ask(l, keys, hashes, frontiers), cmpopts.EquateEmpty()); d != "" {
			rt.Fatalf("in another order (-reference +list):\n%s", d)
		}
	})
}

// SV-3, SV-4: an op's place in a past, and who was ever made admin there, depend on that past alone: once true or false
// on a known frontier, no later op changes it. Admission (A4) rests on it.
func TestFM1c4aPastNeverChanges(t *testing.T) {
	keys := testKeys()
	rapid.Check(t, func(rt *rapid.T) {
		full, ops := genList(rt, keys)
		cut := rapid.IntRange(1, len(ops)).Draw(rt, "cut")
		part := NewV3(full.Project())
		for _, o := range ops[:cut] { // genList sorts ops: parents first
			if err := part.Apply(o); err != nil {
				rt.Fatalf("Apply() = %v", err)
			}
		}
		known := hashesOf(ops[:cut])
		frontiers := drawFrontiers(rt, known)
		before, after := ask(part, keys, known, frontiers), ask(full, keys, known, frontiers)
		if d := cmp.Diff([]any{before.Ever, before.In}, []any{after.Ever, after.In}); d != "" {
			rt.Fatalf("an answer on a known past changed (-before +after):\n%s", d)
		}
	})
}

func hashesOfCuts(cs []Cut) []Hash {
	out := make([]Hash, len(cs))
	for i, c := range cs {
		out[i] = c.Hash
	}
	return out
}

// inOrder returns the hashes of ops in ≺ order, as CutsOn gives them.
func inOrder(ops ...Op) []Hash {
	slices.SortFunc(ops, func(a, b Op) int { return cmpNodes(&node{op: a, hash: a.Hash()}, &node{op: b, hash: b.Hash()}) })
	return hashesOf(ops)
}

// The table of cases of docs/plans/2027-01-01-fm1c-4a-member-list-queries.md, one subtest per line. A is the creator,
// B, C and D are admins it made, in this order; C's answers are asked unless said otherwise.
func TestFM1c4aCases(t *testing.T) {
	a, b, c, d, x := newSigner(1), newSigner(2), newSigner(3), newSigner(4), newSigner(5)
	// start returns a list with its admins, its frontier, and apply, which puts an op on the parents given.
	type applier func(by CompositeSigner, k OpKind, on *testSigner, r Role, prev []Hash) Op
	start := func(t *testing.T) (l *List, base []Hash, put applier) {
		l = project(t, a)
		for _, s := range []*testSigner{b, c, d} {
			mustIssue(t, l, a, OpAdd, s, RoleAdmin)
		}
		return l, l.Frontier(), func(by CompositeSigner, k OpKind, on *testSigner, r Role, prev []Hash) Op {
			t.Helper()
			o := craft(t, l, by, k, on, r, "", prev)
			mustApply(t, l, o)
			return o
		}
	}
	// naming applies an op that by signs on prev and whose Seen holds the decisions given, whether by holds them or not.
	naming := func(t *testing.T, l *List, by *testSigner, k OpKind, on *testSigner, r Role, prev []Hash, seen ...Hash) Op {
		t.Helper()
		o := craft(t, l, by, k, on, r, "", prev)
		o.Seen = seen
		o.sign(by, l.Project())
		mustApply(t, l, o)
		return o
	}
	admin := func(t *testing.T, l *List, on *testSigner, frontier []Hash, want bool) {
		t.Helper()
		if got := l.AdminAt(on.Public(), frontier); got != want {
			t.Errorf("AdminAt = %v, want %v", got, want)
		}
	}
	cuts := func(t *testing.T, l *List, on *testSigner, want ...Op) {
		t.Helper()
		if d := cmp.Diff(inOrder(want...), hashesOfCuts(l.CutsOn(on.Public(), nil)), cmpopts.EquateEmpty()); d != "" {
			t.Errorf("CutsOn (-want +got):\n%s", d)
		}
	}

	t.Run("a list without ops, an empty frontier", func(t *testing.T) {
		l, base, _ := start(t)
		empty := NewV3(l.Project())
		for _, f := range [][]Hash{nil, {}, base} {
			if empty.AdminAt(a.Public(), f) || empty.EverAdmin(a.Public(), f) ||
				empty.InPast(base[0], f) || empty.CutsOn(a.Public(), f) != nil {
				t.Error("an empty list answers something")
			}
		}
		if l.AdminAt(a.Public(), nil) || l.EverAdmin(a.Public(), nil) || l.InPast(base[0], nil) {
			t.Error("the empty frontier is the past of something")
		}
	})
	t.Run("the frontier is in its past", func(t *testing.T) {
		l, base, put := start(t)
		o := put(a, OpAdd, x, RoleWriter, base)
		if !l.InPast(o.Hash(), h(o)) || !l.InPast(base[0], h(o)) || l.InPast(o.Hash(), base) {
			t.Error("InPast: want the op and its parent in the past of the op, and not the reverse")
		}
	})
	t.Run("an unknown or pending op", func(t *testing.T) {
		l, base, _ := start(t)
		first := craft(t, l, a, OpSetRole, c, RoleAdmin, "", base)
		ahead := fork(t, l)
		mustApply(t, ahead, first)
		second := craft(t, ahead, a, OpRemove, c, 0, "", h(first))
		mustApply(t, l, second) // waits for first
		if l.Pending() != 1 {
			t.Fatalf("Pending() = %d, want 1", l.Pending())
		}
		for name, f := range map[string][]Hash{
			"unknown": {{9}}, "pending": h(second), "known and unknown": {base[0], {9}}, "unknown and known": {{9}, base[0]},
		} {
			if l.AdminAt(a.Public(), f) || l.EverAdmin(a.Public(), f) || l.InPast(base[0], f) {
				t.Errorf("%s: a frontier not wholly stored gives a positive answer", name)
			}
		}
		if l.InPast(second.Hash(), base) || l.InPast(Hash{9}, base) {
			t.Error("an op that is not stored is in a past")
		}
		cuts(t, l, c)
		mustApply(t, l, first)
		cuts(t, l, c, second)
		if !l.InPast(first.Hash(), h(second)) || !l.EverAdmin(a.Public(), h(second)) {
			t.Error("the op integrated at last is not in the past")
		}
	})
	t.Run("never an admin", func(t *testing.T) {
		l, base, put := start(t)
		o := put(a, OpAdd, x, RoleWriter, base)
		admin(t, l, x, h(o), false)
		if l.EverAdmin(x.Public(), h(o)) {
			t.Error("EverAdmin of a writer")
		}
		cuts(t, l, x, o) // the op that made it a writer: harmless, no decision of a writer is admitted
	})
	t.Run("removed", func(t *testing.T) {
		l, base, put := start(t)
		r := put(a, OpRemove, c, 0, base)
		admin(t, l, c, base, true) // what it was there stays: CutsOn says what came since
		admin(t, l, c, h(r), false)
		if !l.EverAdmin(c.Public(), h(r)) {
			t.Error("EverAdmin after the removal = false")
		}
		cuts(t, l, c, r)
	})
	t.Run("the cuts a frontier has not seen", func(t *testing.T) {
		l, base, put := start(t)
		s := put(a, OpSuspend, c, 0, base)
		out := put(b, OpRemove, c, 0, h(s))
		for _, q := range []struct {
			frontier []Hash
			want     []Hash
		}{
			{base, inOrder(s, out)},
			{h(s), h(out)},
			{h(out), nil},
			{nil, inOrder(s, out)}, // a frontier that cannot be judged has seen nothing: no cut is forgotten
			{sortedHashes([]Hash{out.Hash(), {9}}), inOrder(s, out)},
		} {
			if d := cmp.Diff(q.want, hashesOfCuts(l.CutsOn(c.Public(), q.frontier)), cmpopts.EquateEmpty()); d != "" {
				t.Errorf("CutsOn at %x (-want +got):\n%s", q.frontier, d)
			}
		}
	})
	t.Run("demoted then promoted again", func(t *testing.T) {
		l, base, put := start(t)
		down := put(a, OpSetRole, c, RoleWriter, base)
		up := put(a, OpSetRole, c, RoleAdmin, h(down))
		admin(t, l, c, base, true)
		admin(t, l, c, h(down), false)
		admin(t, l, c, h(up), true)
		cuts(t, l, c, down) // it still counts against what C decided without having seen it
	})
	t.Run("two concurrent cuts", func(t *testing.T) {
		l, base, put := start(t)
		down, out := put(a, OpSetRole, c, RoleWriter, base), put(b, OpRemove, c, 0, base)
		admin(t, l, c, base, true)
		admin(t, l, c, h(out), false)
		admin(t, l, c, sortedHashes([]Hash{down.Hash(), out.Hash()}), false)
		// Rule 4 keeps the removal alone, so an op of C that sees only the demotion still finds C an admin, as in the
		// fold. Both cuts stand, but a decision made there has seen the demotion: it falls to the removal, whose honest
		// author cannot have held it; an accomplice's removal can name it (next case).
		admin(t, l, c, h(down), true)
		cuts(t, l, c, down, out)
	})
	t.Run("demoted, then removed by an accomplice", func(t *testing.T) {
		l, base, put := start(t)
		down := put(a, OpSetRole, c, RoleWriter, base)
		j := &stubJournal{}
		late := j.decide(c.Public(), h(down)) // C knows that it was demoted
		honest := fork(t, l)
		if j.stands(l, late) {
			t.Error("the decision of a demoted admin stands")
		}
		mustApply(t, honest, craft(t, honest, b, OpRemove, c, 0, "", base))
		admin(t, honest, c, h(down), true)
		if j.stands(honest, late) {
			t.Error("a removal that does not name the decision covers it")
		}
		r := naming(t, l, b, OpRemove, c, 0, base, j.ds[late].hash)
		admin(t, l, c, h(down), true)
		cuts(t, l, c, down, r)
		// The residual: B, still an admin, could have made C one again.
		if got := hashesOfCuts(l.CutsOn(c.Public(), h(down))); !slices.Equal(got, h(r)) || !j.stands(l, late) {
			t.Errorf("cuts the decision has not seen: %x, want the removal alone; it stands: %v, want true",
				got, j.stands(l, late))
		}
	})
	t.Run("a cut beats a concurrent grant", func(t *testing.T) {
		l, base, put := start(t)
		down := put(a, OpSetRole, c, RoleWriter, base)
		again := put(a, OpSetRole, c, RoleAdmin, h(down))
		out := put(b, OpRemove, c, 0, h(down))
		admin(t, l, c, h(again), false)
		cuts(t, l, c, down, out)
		if !l.EverAdmin(c.Public(), h(again)) {
			t.Error("EverAdmin reads the grant whether it took effect or not")
		}
	})
	t.Run("suspended, then resumed", func(t *testing.T) {
		l, base, put := start(t)
		s := put(a, OpSuspend, c, 0, base)
		r := put(a, OpResume, c, 0, h(s))
		admin(t, l, c, base, true)
		admin(t, l, c, h(s), false)
		admin(t, l, c, h(r), true)
		cuts(t, l, c, s) // S3(b): what C signed without having seen it stays dead after the resumption
	})
	t.Run("a resumption concurrent to a suspension", func(t *testing.T) {
		l, base, put := start(t)
		s := put(a, OpSuspend, c, 0, base)
		r, s2 := put(a, OpResume, c, 0, h(s)), put(b, OpSuspend, c, 0, h(s))
		admin(t, l, c, h(r), true)
		admin(t, l, c, sortedHashes([]Hash{r.Hash(), s2.Hash()}), false)
		cuts(t, l, c, s, s2)
	})
	t.Run("removed and added again while suspended", func(t *testing.T) {
		l, base, put := start(t)
		s := put(a, OpSuspend, c, 0, base)
		out := put(a, OpRemove, c, 0, h(s))
		in := put(a, OpAdd, c, RoleAdmin, h(out))
		admin(t, l, c, h(in), true) // S2: a readmission starts afresh
		admin(t, l, c, h(s), false) // at s, neither the removal nor the readmission has come
		cuts(t, l, c, s, out)
	})
	t.Run("an op the fold voided", func(t *testing.T) {
		l, base, put := start(t)
		out := put(a, OpRemove, b, 0, base)
		dead := put(b, OpRemove, c, 0, base) // B's own removal is concurrent
		admin(t, l, c, h(dead), true)
		cuts(t, l, c)
		cuts(t, l, b, out)
		if !l.InPast(dead.Hash(), h(dead)) {
			t.Error("a voided op is stored: it has its place in the past")
		}
	})
	t.Run("a cut on a senior", func(t *testing.T) {
		l, base, put := start(t)
		put(d, OpRemove, c, 0, base) // D is junior to C: no effect (rule 2)
		admin(t, l, c, base, true)
		cuts(t, l, c)
	})
	t.Run("the subject's own departure", func(t *testing.T) {
		l, base, put := start(t)
		out := put(c, OpRemove, c, 0, base)
		admin(t, l, c, base, true)
		admin(t, l, c, h(out), false)
		cuts(t, l, c, out)
	})
	t.Run("a departure that is not a « sortie » of §4.9", func(t *testing.T) {
		l, base, put := start(t)
		put(b, OpSetRole, c, RoleWriter, base)
		out := put(c, OpRemove, c, 0, l.Frontier()) // C leaves, demoted as far as it knows: no admin's departure
		rb := put(a, OpRemove, b, 0, base)          // voids the demotion, so C was an admin when it left
		wantRole(t, l, c, 0)
		cuts(t, l, c, out) // every standing self-cut counts
		cuts(t, l, b, rb)
	})
	t.Run("a second departure, antedated", func(t *testing.T) {
		l, base, _ := start(t)
		j := &stubJournal{}
		d := j.decide(c.Public(), base)
		removed := fork(t, l)
		first := naming(t, l, c, OpRemove, c, 0, base, j.ds[d].hash)
		if !j.stands(l, d) {
			t.Error("the decision fell with a departure that names it")
		}
		cuts(t, l, c, first, naming(t, l, c, OpSetRole, c, RoleWriter, base))
		if j.stands(l, d) {
			t.Error("both departures stand, and the second names no decision: the residual is gone, say so in the plan")
		}
		r := naming(t, removed, a, OpRemove, c, 0, base, j.ds[d].hash)
		naming(t, removed, c, OpSetRole, c, RoleWriter, base)
		cuts(t, removed, c, r) // someone removed cannot do it: the departure is concurrent to the removal, and dead
		if !j.stands(removed, d) {
			t.Error("someone removed undid what their removal had named")
		}
	})
	t.Run("a junior removes an admin that left", func(t *testing.T) {
		l, base, put := start(t)
		out := put(c, OpSetRole, c, RoleWriter, base)
		put(d, OpRemove, c, 0, h(out)) // rule 2's exception: it stands and kills nothing that C did
		wantRole(t, l, c, 0)
		cuts(t, l, c, out)
	})
	t.Run("the last admin stays", func(t *testing.T) {
		l := project(t, a)
		g := l.Frontier()
		mustApply(t, l, craft(t, l, a, OpRemove, a, 0, "", g))
		admin(t, l, a, l.Frontier(), true)
		cuts(t, l, a)
	})
}

// SV-5: an admin that is removed cannot decide through a key it makes admin without showing it. X's grant is voided by
// B's removal, no cut names X, and the past of the grant alone says « admin »: the answer comes from the whole list.
func TestFM1c4aPuppetOfARemovedAdmin(t *testing.T) {
	a, b, x := newSigner(1), newSigner(2), newSigner(5)
	l := project(t, a)
	mustIssue(t, l, a, OpAdd, b, RoleAdmin)
	base := l.Frontier()
	grant := craft(t, l, b, OpAdd, x, RoleAdmin, "", base)
	hidden := fork(t, l)
	mustApply(t, hidden, grant)
	if !hidden.AdminAt(x.Public(), h(grant)) {
		t.Fatal("before the removal, X is an admin at its grant")
	}
	mustApply(t, l, craft(t, l, a, OpRemove, b, 0, "", base))
	mustApply(t, l, grant)
	if l.AdminAt(x.Public(), h(grant)) {
		t.Error("X, granted by an admin whose removal did not see the grant, is an admin at the grant")
	}
	if got := l.CutsOn(x.Public(), nil); got != nil {
		t.Errorf("CutsOn(X) = %v: nothing names X", got)
	}
	if !l.EverAdmin(x.Public(), h(grant)) {
		t.Error("EverAdmin(X) = false: admission must not depend on the other ops")
	}
}

// chainOn is a list at its bound where every op but the genesis is about C: op i is what next says, for i from 1. The
// ops are a chain and are not signed: no query reads a signature.
func chainOn(next func(i int) (OpKind, Role)) (l *List, c *testSigner, order []Hash) {
	a, c := newSigner(1), newSigner(3)
	g, id := mustGenesis(a, "p", "u")
	l = NewV3(id)
	put := func(o Op) {
		x := o.Hash()
		l.ops[x] = &node{op: o, hash: x}
		l.heads = map[Hash]struct{}{x: {}}
		order = append(order, x)
	}
	put(g)
	for i := 1; i < maxOps; i++ {
		k, r := next(i)
		o := Op{
			Kind: k, Role: r, Subject: c.Public(), Author: a.Public(), Key: keyFor(k, c),
			Prev: order[len(order)-1:], Lamport: uint64(len(order)), Version: opV3Version, Sigalg: 2,
		}
		o.CompositeSig = g.CompositeSig
		put(o)
	}
	return l, c, order
}

// inAndOut is an admission as admin, 256 removals, each followed by a readmission, then suspensions, each followed by a
// resumption.
func inAndOut(i int) (OpKind, Role) {
	switch back := i%2 == 1; {
	case i <= 513 && back:
		return OpAdd, RoleAdmin
	case i <= 513:
		return OpRemove, 0
	case back:
		return OpResume, 0
	default:
		return OpSuspend, 0
	}
}

// SV-7: once the list is folded, a query folds nothing. At the bound, thousands of questions leave that fold as it is;
// the gate's criterion « cost » bounds the time of each one.
func TestFM1c4aQueriesFoldNothing(t *testing.T) {
	l, c, order := chainOn(inAndOut)
	if !l.AdminAt(c.Public(), l.Frontier()) {
		t.Fatal("C, resumed, is an admin")
	}
	if n := len(l.CutsOn(c.Public(), nil)); n != 511 {
		t.Fatalf("%d cuts, want 256 removals and 255 suspensions", n)
	}
	v := l.view
	sweeps, swept := foldCost(t, v)
	for i := range order {
		f := order[max(0, i-63) : i+1]
		// C is an admin from its admission on, but right after a removal or a suspension.
		if got, want := l.AdminAt(c.Public(), f), i%2 == 1; got != want {
			t.Fatalf("AdminAt op %d = %v, want %v", i, got, want)
		}
		if got := l.EverAdmin(c.Public(), f); got != (i > 0) {
			t.Fatalf("EverAdmin at op %d = %v", i, got)
		}
		if !l.InPast(order[0], f) || (i+1 < len(order) && l.InPast(order[i+1], f)) {
			t.Fatalf("InPast at op %d", i)
		}
	}
	l.CutsOn(c.Public(), nil)
	if gotSweeps, gotSwept := foldCost(t, l.view); l.view != v || gotSweeps != sweeps || gotSwept != swept {
		t.Errorf("SV-7: the queries folded the list: %d sweeps over %d ops, were %d over %d",
			gotSweeps, gotSwept, sweeps, swept)
	}
	if diff := cmp.Diff(fold(l.ops).anc, l.view.anc); diff != "" {
		t.Errorf("SV-7: the queries changed the ancestors of the stored fold (-fresh +after):\n%s", diff)
	}
}

// A journal asks from its own goroutine while ops arrive and while the list issues one: the race detector judges, and
// no answer on a stored frontier may move.
func TestFM1c4aQueriesWhileOpsArrive(t *testing.T) {
	a, b, c := newSigner(1), newSigner(2), newSigner(3)
	var l *List
	g, id := mustGenesis(a, "p", "u")
	l = NewV3(id, WithDecisions(func(subject ed25519.PublicKey) []Hash { // a source that asks the list
		if l.EverAdmin(subject, l.Frontier()) {
			return manyHashes(2)
		}
		return nil
	}))
	mustApply(t, l, g)
	mustIssue(t, l, a, OpAdd, b, RoleAdmin)
	at := l.Frontier()
	done := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for {
				if !l.AdminAt(b.Public(), at) || !l.EverAdmin(b.Public(), at) || !l.InPast(at[0], at) {
					t.Error("an answer on a stored frontier moved")
					return
				}
				l.CutsOn(c.Public(), at)
				select {
				case <-done:
					return
				default:
				}
			}
		})
	}
	mustIssue(t, l, a, OpAdd, c, RoleAdmin)
	for range 10 {
		mustIssue(t, l, a, OpSuspend, c, 0)
		if o := mustIssue(t, l, a, OpResume, c, 0); len(o.Seen) != 2 {
			t.Errorf("Seen = %v, want the two heads of the source", o.Seen)
		}
	}
	close(done)
	wg.Wait()
}

// BenchmarkFM1c4aPerDecision is the cost of what a journal at its bound (8,192 decisions, spec §4.4) asks per decision,
// each at a frontier of 64 ops, on the worst list found for it: an admin suspended 1,022 times, and for EverAdmin a
// writer given the same role again and again, so that the whole list is read in vain.
func BenchmarkFM1c4aPerDecision(b *testing.B) {
	then := func(r Role, k OpKind, again Role) func(i int) (OpKind, Role) {
		return func(i int) (OpKind, Role) {
			if i == 1 {
				return OpAdd, r
			}
			return k, again
		}
	}
	l, c, order := chainOn(then(RoleAdmin, OpSuspend, 0))
	never, _, same := chainOn(then(RoleWriter, OpSetRole, RoleWriter))
	pub := c.Public()
	late := func(of []Hash, i int) []Hash { at := len(of) - 1 - i%16; return of[at-63 : at+1] }
	l.AdminAt(pub, order) // the fold itself is BenchmarkFoldAtCap
	never.AdminAt(pub, same)
	for name, query := range map[string]func(i int){
		"AdminAt":   func(i int) { l.AdminAt(pub, late(order, i)) },
		"EverAdmin": func(i int) { never.EverAdmin(pub, late(same, i)) },
		"InPast":    func(i int) { l.InPast(order[i%len(order)], late(order, i)) },
		"CutsOn":    func(i int) { l.CutsOn(pub, order[:64]) },
	} {
		b.Run(name, func(b *testing.B) {
			i := 0
			for b.Loop() {
				query(i)
				i++
			}
		})
	}
}

// queryCase is a case of trustquery.json (spec §4.2, « Vecteurs »): the questions and answers of one list.
type queryCase struct {
	Queries []struct {
		Ask      string   `json:"ask"`
		Key      string   `json:"key_hex"`
		Op       string   `json:"op_hex"`
		Frontier []string `json:"frontier_hex"`
		Answer   bool     `json:"answer"`
		Cuts     []struct {
			Hash string   `json:"hash_hex"`
			Seen []string `json:"seen_hex"`
		} `json:"cuts"`
	} `json:"queries"`
}

// SV-3 to SV-7: the corpus, its ops applied in the order given and in the reverse one.
func TestFM1c4aVectors(t *testing.T) {
	unhex := func(t *testing.T, in []string) (out []Hash) {
		for _, s := range in {
			out = append(out, Hash(testutil.Unhex(t, s)))
		}
		return out
	}
	asked := map[string]int{}
	for _, v := range casesOf(t, "trustquery.json", "trust_query") {
		t.Run(v.ID, func(t *testing.T) {
			var exp queryCase
			raw, err := json.Marshal(v.Expect)
			if err != nil {
				t.Fatal(err)
			}
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&exp); err != nil {
				t.Fatal(err)
			}
			var ops []Op
			for _, in := range v.Inputs {
				o, err := Decode(testutil.Unhex(t, in))
				if err != nil {
					t.Fatal(err)
				}
				ops = append(ops, o)
			}
			for _, order := range []string{"given", "reverse"} {
				l := NewV3(ProjectID(testutil.Unhex(t, ctxString(v, "project_hex"))))
				deliver(l, ops)
				for i, q := range exp.Queries {
					f, key := unhex(t, q.Frontier), testutil.Unhex(t, q.Key)
					asked[q.Ask]++
					got := false
					switch q.Ask {
					case "admin_at":
						got = l.AdminAt(key, f)
					case "ever_admin":
						got = l.EverAdmin(key, f)
					case "in_past":
						got = l.InPast(Hash(testutil.Unhex(t, q.Op)), f)
					case "cuts_on":
						var want []Cut
						for _, c := range q.Cuts {
							want = append(want, Cut{Hash: Hash(testutil.Unhex(t, c.Hash)), Seen: unhex(t, c.Seen)})
						}
						if d := cmp.Diff(want, l.CutsOn(key, f), cmpopts.EquateEmpty()); d != "" {
							t.Errorf("%s order, query %d, cuts_on (-want +got):\n%s", order, i, d)
						}
						continue
					default:
						t.Fatalf("query %d: %q", i, q.Ask)
					}
					if got != q.Answer {
						t.Errorf("%s order, query %d, %s = %v, want %v", order, i, q.Ask, got, q.Answer)
					}
				}
				slices.Reverse(ops)
			}
		})
	}
	for _, q := range []string{"admin_at", "ever_admin", "in_past", "cuts_on"} {
		if asked[q] == 0 {
			t.Errorf("the corpus never asks %s", q)
		}
	}
}
