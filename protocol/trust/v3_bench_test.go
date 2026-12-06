// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// worstListV3 builds a hybrid list at its bound (maxOps ops): three admins (the creator and two it admits) re-admit
// and remove the same eight devices over and over, each op naming up to eight random heads, so that every op has a
// wide past full of admissions and removals of the keys it binds.
func worstListV3(b *testing.B) []Op {
	b.Helper()
	admins := []*pqDevice{newPQ(b, 1), newPQ(b, 2), newPQ(b, 3)}
	var devs []*pqDevice
	for i := range 8 {
		devs = append(devs, newPQ(b, byte(10+i)))
	}
	l := projectV3(b, admins[0])
	for _, a := range admins[1:] {
		applyV3(b, l, craftV3(b, l, admins[0], nil, OpAdd, a.pub(), RoleAdmin, a.mlPub(), l.Frontier()))
	}
	rng := rand.New(rand.NewPCG(1, 2)) // #nosec G404 -- a deterministic test input.
	for l.Len() < maxOps {
		by := admins[rng.IntN(len(admins))]
		d := devs[rng.IntN(len(devs))]
		heads := l.Frontier()
		rng.Shuffle(len(heads), func(i, j int) { heads[i], heads[j] = heads[j], heads[i] })
		prev := heads[:min(len(heads), 1+rng.IntN(8))]
		k, r, key := OpAdd, RoleWriter, d.mlPub()
		if rng.IntN(2) == 0 {
			k, r, key = OpRemove, 0, nil
		}
		_ = l.Apply(craftV3(b, l, by, nil, k, d.pub(), r, key, prev)) // refused ops are part of the load
	}
	return l.Since(nil)
}

// BenchmarkIntegrateFullListV3 integrates, into a fresh hybrid list, every op of a list at its bound, as a Welcome or
// a first sync does (§4.11.3 K-1 and K-2 judged on each op's past).
func BenchmarkIntegrateFullListV3(b *testing.B) {
	ops := worstListV3(b)
	id := ProjectID(ops[0].Hash())
	b.ReportMetric(float64(len(ops)), "ops")
	for b.Loop() {
		l := NewV3(id)
		if _, err := l.ApplyAll(slices.Clone(ops)); err != nil {
			b.Fatal(err)
		}
		if l.Len() != len(ops) {
			b.Fatalf("%d of %d ops stored", l.Len(), len(ops))
		}
	}
}
