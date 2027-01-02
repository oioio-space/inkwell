// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"crypto/ed25519"
	"fmt"
	"maps"
	"slices"

	"github.com/oioio-space/inkwell/protocol/sig"
)

// maxValidKeys bounds the memo of valid keys: a list names at most two keys per op.
const maxValidKeys = 2 * maxOps

// NewV3 returns an empty hybrid member list for the project id (§4.11): it stores version 3 ops only (R-0), each
// verified under the key bound to its author in its causal past (K-1), one key per device (K-2). It stays empty until
// the genesis op, whose hash is id, is applied. Its attestations are of version 2 (§4.12).
func NewV3(id ProjectID, opts ...Option) *List {
	l := &List{id: id, ops: make(map[Hash]*node), heads: make(map[Hash]struct{})}
	for _, o := range opts {
		o(l)
	}
	return l
}

// keyOK is [sig.ValidatePublicKey] memoized: the keys of a list are few, and checking one costs a scalar
// multiplication. A refused key is not kept.
func (l *List) keyOK(key []byte) error {
	if _, ok := l.valid[string(key)]; ok {
		return nil
	}
	if err := sig.ValidatePublicKey(key); err != nil {
		return err
	}
	if l.valid == nil {
		l.valid = make(map[string]struct{})
	}
	if len(l.valid) < maxValidKeys {
		l.valid[string(key)] = struct{}{}
	}
	return nil
}

// binder answers « liée » (§4.11.3) over a view: the positions of the admissions (genesis, Add) and of the Removes of
// each subject key.
type binder struct {
	v        *view
	adm, rem map[string][]int
}

func newBinder(v *view) *binder {
	b := &binder{v: v, adm: make(map[string][]int), rem: make(map[string][]int)}
	for i, nd := range v.nodes {
		switch {
		case nd.op.carries():
			b.adm[v.subj[i]] = append(b.adm[v.subj[i]], i)
		case nd.op.Kind == OpRemove:
			b.rem[v.subj[i]] = append(b.rem[v.subj[i]], i)
		}
	}
	return b
}

// boundIn is the definition of « liée » (§4.11.3) over the ops of in (a set closed under ancestors; nil: every op of
// the view) whose standing in that set is stands: the distinct keys carried by the admissions of key that stand, that
// no standing Remove of key in the set follows, sorted.
func (b *binder) boundIn(stands []bool, in bitset, key string) [][]byte {
	member := func(i int) bool { return (in == nil || in.has(i)) && stands[i] }
	var rems []int
	for _, r := range b.rem[key] {
		if member(r) {
			rems = append(rems, r)
		}
	}
	var keys [][]byte
	for _, i := range b.adm[key] {
		if !member(i) || slices.ContainsFunc(rems, func(r int) bool { return b.v.anc[r].has(i) }) {
			continue
		}
		if o := b.v.nodes[i].op; !slices.ContainsFunc(keys, func(k []byte) bool { return bytes.Equal(k, o.Key) }) {
			keys = append(keys, o.Key)
		}
	}
	slices.SortFunc(keys, bytes.Compare)
	return keys
}

// boundNow returns the bindings over the full fold of the stored ops: liée(liste stockée, ·).
func (l *List) boundNow(key []byte) [][]byte {
	v := l.current()
	return newBinder(v).boundIn(v.stands, nil, string(key))
}

// binder returns the binder over the skeleton of the stored ops (their order and ancestry, without the fold's sweep).
func (l *List) binder() *binder {
	if l.skel == nil {
		if l.cuts == nil {
			l.cuts = make(map[*node]cutInfo)
		}
		b := newBinder(&view{
			index: make(map[Hash]int, len(l.ops)), memo: l.cuts,
			rank: make(map[string]int), last: make(map[string]int), memberAt: make(map[string]int),
		})
		for _, nd := range slices.SortedFunc(maps.Values(l.ops), cmpNodes) {
			b.append(nd)
		}
		l.skel = b
	}
	return l.skel
}

// skeletonWords sizes every ancestry bitset of a skeleton for a list at its bound, so that appending an op never
// resizes the earlier ones.
const skeletonWords = (maxOps + 63) / 64

// append adds nd, ≺-greater than every op of the skeleton, at its end: the skeleton is the start of [fold] (the ops in
// ≺ order, their positions, keys and ancestors), which a sweep over a subset needs, without the sweep over every op nor
// the members.
func (b *binder) append(nd *node) {
	v := b.v
	i := len(v.nodes)
	v.nodes = append(v.nodes, nd)
	v.index[nd.hash] = i
	v.auth = append(v.auth, string(nd.op.Author))
	v.subj = append(v.subj, string(nd.op.Subject))
	anc := make(bitset, skeletonWords)
	for _, p := range nd.op.Prev {
		j := v.index[p] // parents precede in ≺.
		anc.or(v.anc[j])
		anc.set(j)
	}
	v.anc = append(v.anc, anc)
	if i == 0 {
		v.creator = v.auth[0] // the genesis is the only op of Lamport 0.
	}
	switch {
	case nd.op.carries():
		b.adm[v.subj[i]] = append(b.adm[v.subj[i]], i)
	case nd.op.Kind == OpRemove:
		b.rem[v.subj[i]] = append(b.rem[v.subj[i]], i)
	}
}

// extendSkeleton keeps the skeleton of a hybrid list up to date with the stored op nd: appended when nd is ≺-greater
// than every op (a list arriving in ≺ order, as [List.Since] gives it), rebuilt on the next need otherwise.
func (l *List) extendSkeleton(nd *node) {
	if l.skel == nil {
		return
	}
	if v := l.skel.v; len(v.nodes) > 0 && cmpNodes(v.nodes[len(v.nodes)-1], nd) > 0 {
		l.skel = nil
		return
	}
	l.skel.append(nd)
}

// BoundKey returns liée(liste stockée, pub) of §4.11.3: the ML-DSA-65 key that the standing admissions of pub in the
// stored list carry, unless a standing Remove of pub follows them; nil when there is none, or several different
// ones.
func (l *List) BoundKey(pub ed25519.PublicKey) []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.ops) == 0 {
		return nil
	}
	return bytes.Clone(single(l.boundNow(pub)))
}

// BoundKeyAt returns liée(past(frontier), key) of §4.11.3, the key K-1 verifies an op of key under when its parents are
// frontier: a decision of key that names frontier is verified under it (§4.4). It is nil when there is none, or several
// different ones, or when frontier names an op that is not stored. Once frontier is stored, the answer never changes.
func (l *List) BoundKeyAt(key ed25519.PublicKey, frontier []Hash) []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.binder()
	past, ok := b.v.past(frontier)
	if !ok {
		return nil
	}
	return bytes.Clone(single(b.boundIn(b.v.sweep(past.positions()).stands, past, string(key))))
}

// single returns the only key of keys, or nil.
func single(keys [][]byte) []byte {
	if len(keys) != 1 {
		return nil
	}
	return keys[0]
}

// verifyPending is the check of §4.11.5 before an op waits for its parents: its signature verifies under the key bound
// to its author in the current list; without such a key, or with a bad signature, it is dropped.
func (l *List) verifyPending(op Op) error {
	bound := single(l.boundNow(op.Author))
	if bound == nil {
		return ErrUnbound
	}
	return l.verifySig(op, bound)
}

// integrateV3 applies the rules of §4.11.3 to op, whose parents are all stored: K-1 (verified under the single key
// bound to its author in its past), the SetRole of a bound device only, and K-2 (an Add carries the key already bound
// to its subject, if any). The standing of the past's ops is swept once, for both keys. An op that waited for its
// parents is verified again here, on its own past.
func (l *List) integrateV3(op Op) error {
	if op.Kind == OpGenesis {
		return nil // verified under its own key before.
	}
	b := l.binder()
	past, _ := b.v.past(op.Prev) // its parents are stored.
	in := past.positions()
	if !slices.ContainsFunc(in, func(i int) bool { // §4.11.3: the author received the admin role in the op's past.
		o := b.v.nodes[i].op
		return o.Role == RoleAdmin && b.v.subj[i] == string(op.Author)
	}) {
		return ErrUnknownAuthor
	}
	stands := b.v.sweep(in).stands
	bound := single(b.boundIn(stands, past, string(op.Author)))
	if bound == nil {
		return ErrUnbound
	}
	if err := l.verifySig(op, bound); err != nil {
		return err
	}
	subject := b.boundIn(stands, past, string(op.Subject))
	switch op.Kind {
	case OpSetRole:
		if len(subject) != 1 {
			return fmt.Errorf("%w: SetRole of a device without a bound key", ErrUnbound)
		}
	case OpAdd:
		if slices.ContainsFunc(subject, func(k []byte) bool { return !bytes.Equal(k, op.Key) }) {
			return ErrKeyConflict
		}
	}
	return nil
}
