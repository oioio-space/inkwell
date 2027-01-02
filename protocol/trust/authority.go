// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"crypto/ed25519"
	"slices"
)

// DecisionHeads returns the heads of the decision journal this device holds (spec §4.2, SV-2), each once: the heads
// that cover subject's own decisions first, the others after. A [List] asks it for every op it issues, on the goroutine
// that issues, before it locks itself. So the source may query the list, but never issues an op (it would be asked
// again, without end), and the journal does not hold its own lock while it issues one. The list keeps no reference to
// the slice and does not modify it.
type DecisionHeads func(subject ed25519.PublicKey) []Hash

// Option configures a [List] at its creation.
type Option func(*List)

// WithDecisions makes heads the one source of [Op.Seen] for every op the list issues (SV-1).
func WithDecisions(heads DecisionHeads) Option { return func(l *List) { l.decisions = heads } }

// withSeen returns tmpl with the frontier of the decision journal in Seen: the source's first [MaxSeen] heads, sorted.
// Without a source tmpl is unchanged. The list must not be locked.
func (l *List) withSeen(tmpl Op) Op {
	if l.decisions == nil {
		return tmpl
	}
	heads := l.decisions(tmpl.Subject)
	tmpl.Seen = slices.SortedFunc(slices.Values(heads[:min(len(heads), MaxSeen)]), cmpHash)
	return tmpl
}

// Cut is a standing op that ends or suspends its subject's rights: a Remove, a role below admin or a suspension by
// another key, or the subject's own departure (SV-6).
type Cut struct {
	// Seen is the frontier of the decision journal its author had seen ([Op.Seen]).
	Seen []Hash
	// Hash is the op's hash.
	Hash Hash
}

// past returns the ops of frontier and their ancestors; false if frontier names an op that is not stored. The past of an
// empty frontier is empty.
func (v *view) past(frontier []Hash) (bitset, bool) {
	p := newBitset(len(v.nodes))
	for _, h := range frontier {
		i, ok := v.index[h]
		if !ok {
			return nil, false
		}
		p.or(v.anc[i][:len(p)]) // a skeleton's are longer: nothing past the last op.
		p.set(i)
	}
	return p, true
}

// InPast reports whether the op h is one of frontier or an ancestor of one (SV-3).
func (l *List) InPast(h Hash, frontier []Hash) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	v := l.current()
	p, ok := v.past(frontier)
	i, stored := v.index[h]
	return ok && stored && p.has(i)
}

// EverAdmin reports whether key was made admin in the past of frontier, by an op that took effect or not (SV-4).
func (l *List) EverAdmin(key ed25519.PublicKey, frontier []Hash) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	v := l.current()
	p, ok := v.past(frontier)
	if !ok {
		return false
	}
	for i, x := range v.subj {
		if x == string(key) && v.nodes[i].grant() && p.has(i) {
			return true
		}
	}
	return false
}

// AdminAt reports whether key is an admin, not suspended, at frontier (SV-5).
func (l *List) AdminAt(key ed25519.PublicKey, frontier []Hash) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	v := l.current()
	p, ok := v.past(frontier)
	s := v.decided[string(key)]
	return ok && v.adminIn(p, s.roles, s.self) && !v.suspendedIn(p, s.roles, s.susp)
}

// CutsOn returns the standing cuts on key that are not in the past of frontier, in ≺ order (SV-6): all of them when
// frontier has no past. The Seen of each is the op's own: the caller must not modify it.
func (l *List) CutsOn(key ed25519.PublicKey, frontier []Hash) []Cut {
	l.mu.Lock()
	defer l.mu.Unlock()
	v := l.current()
	p, ok := v.past(frontier)
	var out []Cut
	for i, x := range v.subj {
		if x != string(key) || !v.stands[i] || v.exc[i] || ok && p.has(i) {
			continue
		}
		if nd := v.nodes[i]; nd.op.Kind != OpResume && !nd.grant() {
			out = append(out, Cut{Hash: nd.hash, Seen: nd.op.Seen})
		}
	}
	return out
}
