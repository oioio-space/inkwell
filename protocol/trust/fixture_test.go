// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"maps"
	"slices"
	"sync"
)

// Filling a list to its bound costs maxOps hybrid integrations, each a sweep over the op's whole past (§4.11.3, K-1):
// quadratic, about 0.8 s plain and 50 s under the race detector with atomic coverage, the flags of test:ci. Several
// tests need that same list, a project of one creator followed by a chain of SetRole ops of its own, so it is built
// once for the package and each test takes its own copy.

// sealedFixture is the list filled until the bound refuses an op, and what the fill ended with.
type sealedFixture struct {
	list *List
	err  error // what the last op of the fill returned: ErrTooManyOps.
}

// sealed is the project of newSigner(1) with newSigner(2) added as a writer, then [extend]ed by newSigner(1) up to
// maxOps+1 ops (the last one is refused), built once; tests take their own list with [sealedCopy] or [sealedPrefix].
var sealed = sync.OnceValue(func() sealedFixture {
	a := newSigner(1)
	g, id, err := GenesisV3(a, "book", "automerge:abc")
	if err != nil {
		panic(err)
	}
	l := NewV3(id)
	if err := l.Apply(g); err != nil {
		panic(err)
	}
	if _, err := issueT(l, a, OpAdd, newSigner(2).Public(), RoleWriter, ""); err != nil {
		panic(err)
	}
	return sealedFixture{list: l, err: extend(l, a, maxOps+1)}
})

// sealedCopy returns a list of its own with the maxOps ops of the fixture of [sealed].
func sealedCopy() *List { return sealed().list.copy(maxOps) }

// sealedPrefix returns a list of its own with the first n ops of the fixture of [sealed] in causal order: the ops are
// a chain, so every prefix is a list that was reached.
func sealedPrefix(n int) *List { return sealed().list.copy(n) }

// copy returns a list with the first n ops of l in causal order and nothing shared with it, l being a chain from its
// genesis. The ops are those l integrated and are not judged again; the skeleton and the fold are rebuilt on demand, as
// after any change. l holds no buffered op.
func (l *List) copy(n int) *List {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.pending) != 0 || l.load != nil {
		panic("trust: copy of a list with buffered ops")
	}
	c := NewV3(l.id)
	nodes := slices.SortedFunc(maps.Values(l.ops), cmpNodes)[:n]
	for _, nd := range nodes {
		cp := *nd
		c.ops[cp.hash] = &cp
	}
	c.heads[nodes[n-1].hash] = struct{}{}
	if l.valid != nil {
		c.valid = maps.Clone(l.valid)
	}
	c.gen = l.gen
	return c
}
