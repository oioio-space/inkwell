// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"crypto/mldsa"
	"slices"
	"testing"

	"pgregory.net/rapid"
)

// drawPrev draws the parents of a new op among the stored ops of l: a few of them, plus mine when it is stored.
func drawPrev(rt *rapid.T, l *List, mine Hash, haveMine bool) []Hash {
	stored := slices.SortedFunc(func(yield func(Hash) bool) {
		for h := range l.ops {
			if !yield(h) {
				return
			}
		}
	}, cmpHash)
	n := rapid.IntRange(1, min(3, len(stored))).Draw(rt, "nprev")
	var prev []Hash
	for i := range n {
		h := stored[rapid.IntRange(0, len(stored)-1).Draw(rt, "prev"+string(rune('0'+i)))]
		if !slices.Contains(prev, h) {
			prev = append(prev, h)
		}
	}
	if haveMine && !slices.Contains(prev, mine) {
		prev = append(prev, mine)
	}
	return sortedHashes(prev)
}

var opKinds = []OpKind{OpAdd, OpSetRole, OpRemove, OpSuspend, OpResume}

// pastSet returns the positions of the strict causal past of the op at position i, and its standing evaluated on it.
func pastSet(v *view, i int) ([]int, []bool) {
	in := v.anc[i].positions()
	return in, v.sweep(in).stands
}

// Spec §4.11.6, §4.11.9: on generated op sequences (honest and Byzantine authors, admissions carrying the subject's
// key or the forger's, an Ed25519 forger Q signing in anyone's name with its own ML-DSA key), the stored list
// satisfies the properties of alloy/KeyBinding.als: NoClassical, RemovedAdminBindsNothing (every stored op is signed
// under a key that a standing admission of its author in its past carries), NoImpersonation (an op in the name of a
// device admitted with its own key only is made with that key), OneKeyPerDevice (along a causal chain, a device's
// admissions carry one key, until a standing Remove).
func TestListV3KeyBindingProperties(t *testing.T) {
	devs := []*pqDevice{newPQ(t, 1), newPQ(t, 2), newPQ(t, 3)}
	q := newPQ(t, 9) // the forger's ML-DSA key; it signs the Ed25519 half in anyone's name
	rapid.Check(t, func(rt *rapid.T) {
		l := projectV3(rt, devs[0])
		maker := map[Hash]*mldsa.PrivateKey{l.Since(nil)[0].Hash(): devs[0].ml}
		for range rapid.IntRange(1, 12).Draw(rt, "steps") {
			by := devs[rapid.IntRange(0, len(devs)-1).Draw(rt, "author")]
			subj := devs[rapid.IntRange(0, len(devs)-1).Draw(rt, "subject")]
			k := opKinds[rapid.IntRange(0, len(opKinds)-1).Draw(rt, "kind")]
			if (k == OpSuspend || k == OpResume) && subj == by {
				continue
			}
			var r Role
			var key []byte
			if k == OpAdd || k == OpSetRole {
				r = Role(rapid.IntRange(1, 3).Draw(rt, "role"))
			}
			if k == OpAdd {
				key = subj.mlPub()
				if rapid.Bool().Draw(rt, "misbound") {
					key = q.mlPub()
				}
			}
			ml := by.ml
			if rapid.Bool().Draw(rt, "forged") {
				ml = q.ml
			}
			o := craftV3(rt, l, by, ml, k, subj.pub(), r, key, drawPrev(rt, l, Hash{}, false))
			if l.Apply(o) == nil && l.Has(o.Hash()) {
				maker[o.Hash()] = ml
			}
		}
		v := l.current()
		all := make([]int, len(v.nodes))
		for i := range all {
			all[i] = i
		}
		for i, nd := range v.nodes {
			o := nd.op
			if o.Version != opV3Version {
				rt.Fatalf("NoClassical: op %d is of version %d", i, o.Version)
			}
			if o.Kind == OpGenesis {
				continue
			}
			signed := maker[nd.hash].PublicKey().Bytes()
			in, stands := pastSet(v, i)
			// RemovedAdminBindsNothing.
			if !slices.ContainsFunc(in, func(a int) bool {
				ad := v.nodes[a].op
				return ad.carries() && v.subj[a] == v.auth[i] && stands[a] && bytes.Equal(ad.Key, signed)
			}) {
				rt.Fatalf("RemovedAdminBindsNothing: op %d is signed under a key no standing admission of its author carries", i)
			}
			// NoImpersonation.
			own := slices.IndexFunc(devs, func(d *pqDevice) bool { return string(d.pub()) == v.auth[i] })
			honest := !slices.ContainsFunc(all, func(a int) bool {
				ad := v.nodes[a].op
				return ad.carries() && v.subj[a] == v.auth[i] && v.stands[a] && !bytes.Equal(ad.Key, devs[own].mlPub())
			})
			standing := !slices.ContainsFunc(in, func(a int) bool {
				return v.nodes[a].op.carries() && v.subj[a] == v.auth[i] && !v.stands[a]
			})
			if honest && standing && !bytes.Equal(signed, devs[own].mlPub()) {
				rt.Fatalf("NoImpersonation: op %d in the name of an honestly admitted device was made by the forger", i)
			}
			// OneKeyPerDevice.
			if !o.carries() {
				continue
			}
			for _, a := range in {
				ad := v.nodes[a].op
				if !ad.carries() || v.subj[a] != v.subj[i] || !stands[a] {
					continue
				}
				cleared := slices.ContainsFunc(in, func(r int) bool {
					return v.nodes[r].op.Kind == OpRemove && v.subj[r] == v.subj[i] && stands[r] && v.anc[r].has(a)
				})
				if !cleared && !bytes.Equal(ad.Key, o.Key) {
					rt.Fatalf("OneKeyPerDevice: admission %d carries another key than its admission %d", i, a)
				}
			}
		}
	})
}
