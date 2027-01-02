// SPDX-License-Identifier: MPL-2.0

package policy

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/trust"
)

// Errors of [Journal.Apply]. Use [errors.Is] to test them.
var (
	// ErrWaiting marks a record that names a member op or a record not received yet. It is not refused: the journal
	// keeps it if it can, and otherwise takes it when it comes again.
	ErrWaiting = errors.New("policy: waiting for what the record names")
	// ErrUnknownAuthor marks a record whose author never was an administrator in what it names of the member list.
	ErrUnknownAuthor = errors.New("policy: unknown author")
	// ErrBadSignature marks a signature that does not verify, for this project, under the key bound to the author.
	ErrBadSignature = errors.New("policy: bad signature")
	// ErrBadLamport marks a record whose Lamport is not 1 + the greatest of its parents.
	ErrBadLamport = errors.New("policy: bad lamport")
	// ErrSpent marks a record past the [protocol.MaxDecisionsPerAuthor] its author may sign.
	ErrSpent = errors.New("policy: no decision left for this author")
	// ErrSealed is returned when the journal holds [protocol.MaxDecisions]: it stores nothing more.
	ErrSealed = errors.New("policy: the journal is sealed")
)

// bitset is a set of positions in the journal.
type bitset []uint64

func newBitset(n int) bitset { return make(bitset, (n+63)/64) }

func (b bitset) has(i int) bool { return b[i/64]>>(i%64)&1 == 1 }
func (b bitset) set(i int)      { b[i/64] |= 1 << (i % 64) }

// or adds o, no longer than b, to b.
func (b bitset) or(o bitset) {
	b = b[:len(o)]
	for i, w := range o {
		b[i] |= w
	}
}

// entry is a stored record with the positions of its ancestors.
type entry struct {
	rec  Record
	hash Hash
	past bitset
}

// waiting is a record kept until what it names arrives.
type waiting struct {
	rec      Record
	hash     Hash
	period   int
	verified bool // the signature, under the key bound at the member ops it names.
}

// Journal is the decisions of one project, over its member list. It is safe for concurrent use. It queries the list and
// never issues a member op.
type Journal struct {
	list    *trust.List
	index   map[Hash]int
	by      map[Author][]int
	recs    []entry // in order of arrival: a record follows its parents.
	pending []waiting
	period  int
	mu      sync.Mutex
}

// New returns the empty journal of the project of list.
func New(list *trust.List) *Journal {
	return &Journal{list: list, index: make(map[Hash]int), by: make(map[Author][]int)}
}

// Apply takes a record from a peer or from the disk and returns the records that became part of the journal: r, and
// those that waited for it. A record already held gives nothing. The errors that are functions of the record and of
// what it names ([ErrMalformed], [ErrUnknownAuthor], [ErrBadSignature], [ErrBadLamport], [ErrSpent]) are the same on
// every device; [ErrWaiting] and [ErrSealed] are this one's state. Only [ErrMalformed] is a violation of the peer that
// sent r (§6.1).
func (j *Journal) Apply(r Record) ([]Record, error) {
	if err := r.valid(); err != nil {
		return nil, err
	}
	enc := Encode(r)
	if len(enc) > protocol.MaxDecisionBytes || len(r.Sig) != protocol.CompositeSignatureBytes {
		return nil, fmt.Errorf("%w: size", ErrMalformed)
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	w := waiting{rec: r, hash: sha256.Sum256(enc), period: j.period}
	if _, ok := j.index[w.hash]; ok {
		return nil, nil
	}
	if err := j.admit(&w); err != nil {
		if errors.Is(err, ErrWaiting) {
			j.wait(w)
		}
		return nil, err
	}
	return append([]Record{r}, j.settle()...), nil
}

// admit checks w against what it names (§4.4, PD-4 to PD-8) and stores it. Every refusal but the seal is a function
// of w and its past.
func (j *Journal) admit(w *waiting) error {
	r := w.rec
	if !w.verified {
		if !j.list.InPast(r.Members[0], r.Members) { // false when any op of the frontier is not stored (SV-3).
			return ErrWaiting
		}
		if !j.list.EverAdmin(r.Author, r.Members) {
			return ErrUnknownAuthor
		}
		if !r.verify(j.list.Project(), j.list.BoundKeyAt(r.Author, r.Members)) {
			return ErrBadSignature
		}
		w.verified = true
	}
	e := entry{rec: r, hash: w.hash, past: newBitset(len(j.recs))}
	var lamport uint64
	for _, h := range r.Prev {
		i, ok := j.index[h]
		if !ok {
			return ErrWaiting
		}
		e.past.or(j.recs[i].past)
		e.past.set(i)
		lamport = max(lamport, j.recs[i].rec.Lamport)
	}
	if r.Lamport != lamport+1 {
		return ErrBadLamport
	}
	own := 0
	for _, i := range j.by[Author(r.Author)] {
		if e.past.has(i) {
			own++
		}
	}
	if own >= protocol.MaxDecisionsPerAuthor {
		return ErrSpent
	}
	if len(j.recs) >= protocol.MaxDecisions {
		return ErrSealed
	}
	j.store(e)
	return nil
}

// store adds e, whose checks passed.
func (j *Journal) store(e entry) {
	i := len(j.recs)
	j.recs = append(j.recs, e)
	j.index[e.hash] = i
	a := Author(e.rec.Author)
	j.by[a] = append(j.by[a], i)
}

// wait keeps w until what it names arrives, if there is room and if its author is an administrator here and now: nobody
// else can make this device hold bytes that it cannot judge.
func (j *Journal) wait(w waiting) {
	author := w.rec.Author
	if len(j.pending) >= protocol.MaxParentPendingObjects ||
		slices.ContainsFunc(j.pending, func(p waiting) bool { return p.hash == w.hash }) ||
		j.list.Role(author) != trust.RoleAdmin || j.list.Suspended(author) ||
		!w.verified && !w.rec.verify(j.list.Project(), j.list.BoundKey(author)) {
		return
	}
	j.pending = append(j.pending, w)
}

// settle stores the waiting records whose parents and member ops are all here, and drops those that are refused.
func (j *Journal) settle() []Record {
	var added []Record
	for again := true; again; {
		again = false
		kept := j.pending[:0]
		for _, w := range j.pending {
			if _, held := j.index[w.hash]; held {
				continue // it came again, once all that it names was here.
			}
			switch err := j.admit(&w); {
			case err == nil:
				added, again = append(added, w.rec), true
			case errors.Is(err, ErrWaiting):
				kept = append(kept, w)
			}
		}
		clear(j.pending[len(kept):])
		j.pending = kept
	}
	return added
}

// Retry takes the waiting records whose member ops have arrived and returns them. The caller calls it when the member
// list changed.
func (j *Journal) Retry() []Record {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.settle()
}

// Tick ends a synchronization period: a record that waited for [protocol.ParentPendingPeriods] is forgotten.
func (j *Journal) Tick() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.period++
	j.pending = slices.DeleteFunc(j.pending, func(w waiting) bool {
		return j.period-w.period >= protocol.ParentPendingPeriods
	})
}

// Records returns the records held, each after its parents.
func (j *Journal) Records() []Record {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]Record, len(j.recs))
	for i, e := range j.recs {
		out[i] = e.rec
	}
	return out
}
