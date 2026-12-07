// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
	"pgregory.net/rapid"
)

// genDAG draws a random DAG of ops over a few keys: each op sees a random
// downward-closed view (so concurrency, merges and antedating all occur), is
// written by a key that was granted admin in that view, whether or not the
// grant took effect or was later revoked (so revoked admins backdate), and
// targets any key, the creator included. An op that the list refuses in its own past, as an unbound author or subject
// (K-1, §4.11.3), is dropped: sim, which holds the ops kept so far, is the judge.
func genDAG(rt *rapid.T, sim *List, genesis Op, keys []*testSigner) []Op {
	all := []Op{genesis}
	hashes := []Hash{genesis.Hash()}
	byHash := map[Hash]Op{hashes[0]: genesis}
	n := rapid.IntRange(8, 40).Draw(rt, "ops")
	for range n {
		view := map[Hash]bool{}
		var visit func(h Hash)
		visit = func(h Hash) {
			if view[h] {
				return
			}
			view[h] = true
			for _, p := range byHash[h].Prev {
				visit(p)
			}
		}
		for range rapid.IntRange(1, 2).Draw(rt, "views") {
			visit(hashes[rapid.IntRange(0, len(hashes)-1).Draw(rt, "base")])
		}
		referenced := map[Hash]bool{}
		granted := map[string]bool{}
		for h := range view {
			for _, p := range byHash[h].Prev {
				referenced[p] = true
			}
			if o := byHash[h]; o.Role == RoleAdmin {
				granted[string(o.Subject)] = true
			}
		}
		var prev []Hash
		for h := range view {
			if !referenced[h] {
				prev = append(prev, h)
			}
		}
		slices.SortFunc(prev, func(a, b Hash) int { return slices.Compare(a[:], b[:]) })
		var authors []*testSigner
		for _, k := range keys {
			if granted[string(k.Public())] {
				authors = append(authors, k)
			}
		}
		author := authors[rapid.IntRange(0, len(authors)-1).Draw(rt, "author")]
		op := Op{
			Kind:    rapid.SampledFrom([]OpKind{OpAdd, OpAdd, OpSetRole, OpRemove, OpRemove, OpSuspend, OpSuspend, OpResume}).Draw(rt, "kind"),
			Subject: keys[rapid.IntRange(0, len(keys)-1).Draw(rt, "subject")].Public(),
			Author:  author.Public(),
			Role:    rapid.SampledFrom([]Role{RoleAdmin, RoleAdmin, RoleWriter, RoleReader}).Draw(rt, "role"),
			Name:    rapid.SampledFrom([]string{"", "", "n1", "n2"}).Draw(rt, "name"),
			Prev:    prev,
		}
		if op.Kind == OpAdd {
			op.Person = rapid.SampledFrom([]Hash{{}, {}, {7}}).Draw(rt, "person")
		}
		// Lamport is 1 + the max over the parents, as a real author computes it.
		for _, p := range prev {
			op.Lamport = max(op.Lamport, byHash[p].Lamport+1)
		}
		if op.Kind == OpRemove || op.Kind == OpSuspend || op.Kind == OpResume {
			op.Role, op.Name, op.Person = 0, "", Hash{}
		}
		if (op.Kind == OpSuspend || op.Kind == OpResume) && bytes.Equal(op.Subject, op.Author) {
			// Nobody suspends itself: aim at the next key instead.
			op.Subject = keys[(slices.IndexFunc(keys, func(k *testSigner) bool { return bytes.Equal(k.Public(), op.Author) })+1)%len(keys)].Public()
		}
		op.sign(author, sim.Project())
		if sim.Apply(op) != nil {
			continue
		}
		h := op.Hash()
		all, hashes, byHash[h] = append(all, op), append(hashes, h), op
	}
	return all
}

func testKeys() []*testSigner {
	return []*testSigner{newSigner(1), newSigner(2), newSigner(3), newSigner(4), newSigner(5)}
}

// genList draws a DAG and applies it to a fresh list.
func genList(rt *rapid.T, keys []*testSigner) (*List, []Op) {
	genesis, id := mustGenesis(keys[0], "p", "u")
	sim := NewV3(id)
	if err := sim.Apply(genesis); err != nil {
		rt.Fatalf("Apply(genesis) = %v", err)
	}
	ops := genDAG(rt, sim, genesis, keys)
	l := NewV3(id)
	slices.SortFunc(ops, func(a, b Op) int { return int(a.Lamport) - int(b.Lamport) })
	for _, o := range ops {
		if err := l.Apply(o); err != nil {
			rt.Fatalf("Apply(generated op) = %v", err)
		}
	}
	return l, ops
}

func TestFoldOrderIndependent(t *testing.T) {
	keys := testKeys()
	rapid.Check(t, func(rt *rapid.T) {
		ref, ops := genList(rt, keys)
		for range 4 {
			rng := rand.New(rand.NewPCG(rapid.Uint64().Draw(rt, "seed"), 1)) // #nosec G404 -- shuffling a test input.
			perm := slices.Clone(ops)
			rng.Shuffle(len(perm), func(i, j int) { perm[i], perm[j] = perm[j], perm[i] })
			l := NewV3(ref.Project())
			deliver(l, perm)
			if d := cmp.Diff(ref.Members(), l.Members()); d != "" {
				rt.Fatalf("members differ (-ref +perm):\n%s", d)
			}
			if d := cmp.Diff(ref.Frontier(), l.Frontier()); d != "" {
				rt.Fatalf("frontier differs:\n%s", d)
			}
			if ref.Len() != l.Len() || ref.Pending() != l.Pending() || ref.Sealed() != l.Sealed() {
				rt.Fatalf("len/pending/sealed differ: %d/%d/%v vs %d/%d/%v", ref.Len(), ref.Pending(), ref.Sealed(), l.Len(), l.Pending(), l.Sealed())
			}
		}
	})
}

// TestIssuedOpsStand checks that an op that IssueWith or IssueBatch returns
// takes effect: the list never keeps a dead op for its issuer.
func TestIssuedOpsStand(t *testing.T) {
	keys := testKeys()
	rapid.Check(t, func(rt *rapid.T) {
		l, _ := genList(rt, keys)
		kinds := []OpKind{OpAdd, OpSetRole, OpRemove, OpSuspend, OpResume}
		draw := func(label string) Op {
			o := Op{
				Kind:    rapid.SampledFrom(kinds).Draw(rt, label+"kind"),
				Subject: rapid.SampledFrom(keys).Draw(rt, label+"subject").Public(),
				Role:    rapid.SampledFrom([]Role{RoleAdmin, RoleWriter, RoleReader}).Draw(rt, label+"role"),
			}
			if o.Kind == OpAdd {
				o.Key = keyOf(o.Subject)
			}
			return o
		}
		issuer := rapid.SampledFrom(keys).Draw(rt, "issuer")
		if rapid.Bool().Draw(rt, "batch") {
			if ops, err := l.IssueBatch(issuer, []Op{draw("a"), draw("b")}); err == nil {
				wantStands(rt, l, ops...)
			}
			return
		}
		if op, err := l.IssueWith(issuer, draw("")); err == nil {
			wantStands(rt, l, op)
		}
	})
}

// deliver applies ops in the given order, then resends them, as the sync
// protocol does, until nothing new is stored: an op whose parents are missing
// and whose author is unknown is refused rather than buffered.
func deliver(l *List, ops []Op) {
	for range len(ops) + 1 {
		before := l.Len()
		for _, o := range ops {
			_ = l.Apply(o) // refused ops come back in the next round.
		}
		if l.Len() == before {
			return
		}
	}
}

// TestAdminAtMatchesTheFullScan: adminAt answers as the scan of every op of surv and self (the ≺-latest one that i sees
// is a grant), whatever the order of surv, self being in ≺ order as decide builds it; the scan of self from its end that
// stops at the first op seen is the same answer at a cost of one test per op instead of one per earlier op.
func TestAdminAtMatchesTheFullScan(t *testing.T) {
	keys := testKeys()
	rapid.Check(t, func(rt *rapid.T) {
		list, _ := genList(rt, keys)
		v := list.current()
		n := len(v.nodes)
		draw := func(label string) []int {
			return rapid.SliceOfNDistinct(rapid.IntRange(0, n-1), 0, n, func(i int) int { return i }).Draw(rt, label)
		}
		surv, self := draw("surv"), draw("self")
		slices.Sort(self)
		for i := range n {
			last := -1
			for _, group := range [][]int{surv, self} {
				for _, j := range group {
					if v.anc[i].has(j) {
						last = max(last, j)
					}
				}
			}
			want := last >= 0 && v.nodes[last].grant()
			if got := v.adminAt(i, surv, self); got != want {
				rt.Fatalf("adminAt(%d, %v, %v) = %v, want %v", i, surv, self, got, want)
			}
		}
	})
}
