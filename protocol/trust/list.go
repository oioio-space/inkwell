// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"iter"
	"maps"
	"math"
	"math/bits"
	"slices"
	"sync"

	transport "github.com/oioio-space/inkwell/protocol"
)

// Resource bounds. A member list is tiny; these keep a hostile peer from
// growing it, and keep the fold cheap.
const (
	maxOps     = transport.MaxMemberOps
	maxPending = transport.MaxParentPendingObjects
)

// Member is one entry of the folded member list.
type Member struct {
	// Name is the display name chosen by the admin who added the member.
	Name string
	// Pub is the member's key.
	Pub ed25519.PublicKey
	// Person groups the devices of one person.
	Person Hash
	// SuspendedBy is the author of the suspension that holds, when Suspended.
	SuspendedBy ed25519.PublicKey
	// SuspendedOp is the hash of that suspension.
	SuspendedOp Hash
	// ResumedBy is the author of the resumption that ended the member's last
	// suspension, if the ≺-last live suspension op is a resumption.
	ResumedBy ed25519.PublicKey
	// Role is the member's current role, kept while suspended.
	Role Role
	// Suspended reports whether the member is suspended (rule S2).
	Suspended bool
}

type node struct {
	op   Op
	hash Hash
}

type pendingOp struct {
	op   Op
	hash Hash
	gen  uint64 // value of List.gen when the op was buffered.
	at   int    // index of the op in the [List.LoadAll] that buffered it.
}

func cmpNodes(a, b *node) int {
	return cmp.Or(
		cmp.Compare(a.op.Lamport, b.op.Lamport),
		bytes.Compare(a.op.Author, b.op.Author),
		bytes.Compare(a.hash[:], b.hash[:]),
	)
}

// List is the member list of one project: a hash-DAG of signed ops folded
// into a deterministic membership. The package documentation is the spec of
// the fold. A List is safe for concurrent use.
type List struct {
	ops     map[Hash]*node
	heads   map[Hash]struct{}
	view    *view
	pending []pendingOp
	gen     uint64 // incremented by every prunePending.
	id      ProjectID
	mu      sync.Mutex
	hybrid  bool // made by [NewV3]: version 3 ops and version 2 attestations only.
	// valid memoizes the Ed25519 keys found valid (§3.2), at most maxValidKeys.
	valid map[string]struct{}
	// skel is the order and ancestry of the stored ops with the admissions and
	// removals of each key, for the bindings of hybrid ops; nil when stale.
	skel *binder
	// load is set while [List.LoadAll] runs: the signatures are collected there instead of verified.
	load *loadState
}

// New returns an empty list for the project id. It stays empty until the
// genesis op, whose hash is id, is applied.
func New(id ProjectID) *List {
	return &List{id: id, ops: make(map[Hash]*node), heads: make(map[Hash]struct{})}
}

// Project returns the project the list belongs to.
func (l *List) Project() ProjectID { return l.id }

// Apply adds op to the list. It checks the structure and the signature
// (bound to the project), then the op's parents: if some are unknown the op
// waits in a bounded buffer, which only takes ops by keys that are admins in
// the current membership ([ErrUnknownAuthor] otherwise), refuses new ops when
// full ([ErrTooManyOps]) and forgets them after two [Sync.Tick]s, and is
// integrated when they arrive. An integrated op must have a correct Lamport
// and an author granted admin in its causal past ([ErrUnknownAuthor]). A
// sealed list refuses everything new ([ErrTooManyOps]). Applying a known op is
// a no-op. Whether an integrated op takes effect is decided by the fold,
// never by the order of arrival.
func (l *List) Apply(op Op) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err := l.apply(op)
	return err
}

// ApplyAll applies ops in turn and returns those that became part of the
// list (including buffered ops they released), plus the joined errors of the
// rejected ones.
func (l *List) ApplyAll(ops []Op) ([]Op, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var added []Op
	var errs []error
	for _, op := range ops {
		a, err := l.apply(op)
		added = append(added, a...)
		if err != nil {
			errs = append(errs, err)
		}
	}
	return added, errors.Join(errs...)
}

// Sealed reports whether the list holds the maximum number of ops. A sealed
// list stores nothing more, so membership can no longer change: Issue and
// Apply return [ErrTooManyOps]. Role, Members and Verify keep answering from
// the stored ops, so editing goes on.
func (l *List) Sealed() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sealed()
}

func (l *List) sealed() bool { return len(l.ops) >= maxOps }

func (l *List) apply(op Op) ([]Op, error) {
	if err := l.checkMix(op); err != nil {
		return nil, err
	}
	validate := op.validate
	if op.hybrid() {
		validate = op.validateV3Keys
	}
	if err := validate(l.keyOK); err != nil {
		return nil, err
	}
	h := op.Hash()
	if l.known(h) {
		return nil, nil
	}
	if op.Kind == OpGenesis && ProjectID(h) != l.id {
		return nil, ErrWrongProject
	}
	if err := l.verifyOnArrival(op); err != nil {
		return nil, err
	}
	if l.sealed() {
		return nil, ErrTooManyOps
	}
	if !l.hasAll(op.Prev) {
		return nil, l.wait(op, h)
	}
	if err := l.integrate(op, h); err != nil {
		return nil, err
	}
	added := []Op{op}
	for progress := true; progress && !l.sealed(); {
		progress = false
		for i := 0; i < len(l.pending) && !l.sealed(); i++ {
			p := l.pending[i]
			if !l.hasAll(p.op.Prev) {
				continue
			}
			l.pending = slices.Delete(l.pending, i, i+1)
			i--
			progress = true
			if l.integratePending(p) == nil {
				added = append(added, p.op)
			}
		}
	}
	return added, nil
}

// verifyOnArrival checks the signature that can be checked before the op's
// parents are: a classical op's, and a hybrid genesis's under its own key. Any
// other version 3 op is verified under the key bound in its past
// (integrateV3), or before it waits (wait).
func (l *List) verifyOnArrival(op Op) error {
	switch {
	case !op.hybrid():
		return op.verify(l.id)
	case op.Kind == OpGenesis:
		return l.verifySig(op, nil) // validated above
	}
	return nil
}

// wait buffers op, some of whose parents are unknown, if its author is a
// standing admin, its signature verifies under the key bound to its author in
// the current list (version 3, §4.11.5), and the buffer has room.
func (l *List) wait(op Op, h Hash) error {
	if !l.standingAdmin(op.Author) {
		return ErrUnknownAuthor // not worth a slot; Since resends it in causal order.
	}
	if op.hybrid() {
		if err := l.verifyPending(op); err != nil {
			return err // §4.11.5: checked before it may wait, dropped otherwise.
		}
	}
	if len(l.pending) >= maxPending {
		return ErrTooManyOps // refuse rather than evict: the buffer cannot be flushed by a flood.
	}
	l.pending = append(l.pending, pendingOp{op: op, hash: h, gen: l.gen, at: l.loadAt()})
	return nil
}

// standingAdmin reports whether key is an admin in the current membership, and
// not suspended. Only such keys get a slot in the pending buffer: a removed or
// suspended key cannot fill it.
func (l *List) standingAdmin(key ed25519.PublicKey) bool {
	v := l.current()
	i, ok := v.memberAt[string(key)]
	return ok && v.members[i].Role == RoleAdmin && !v.members[i].Suspended
}

// prunePending starts a new generation and drops the buffered ops that are
// more than one generation old, so an op waits at most two ticks for its
// parents.
func (l *List) prunePending() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.gen++
	l.pending = slices.DeleteFunc(l.pending, func(p pendingOp) bool { return l.gen-p.gen > 1 })
}

func (l *List) known(h Hash) bool {
	if _, ok := l.ops[h]; ok {
		return true
	}
	return slices.ContainsFunc(l.pending, func(p pendingOp) bool { return p.hash == h })
}

func (l *List) hasAll(hs []Hash) bool {
	for _, h := range hs {
		if _, ok := l.ops[h]; !ok {
			return false
		}
	}
	return true
}

// integrate stores op, whose parents are all known. The checks depend only on
// the op's causal past, so every replica reaches the same verdict.
func (l *List) integrate(op Op, h Hash) error {
	if op.Kind != OpGenesis {
		top := l.topLamport(op.Prev)
		if top == math.MaxUint64 || op.Lamport != top+1 {
			return ErrBadLamport
		}
		if op.hybrid() {
			if err := l.integrateV3(op); err != nil { // everAdmin included, on the same past
				return err
			}
		} else if !l.everAdmin(op.Author, op.Prev) {
			return ErrUnknownAuthor
		}
	}
	nd := &node{op: op, hash: h}
	l.ops[h] = nd
	for _, p := range op.Prev {
		delete(l.heads, p)
	}
	l.heads[h] = struct{}{}
	l.view = nil
	l.extendSkeleton(nd)
	return nil
}

// topLamport returns the largest Lamport of the stored ops hs, 0 if hs is empty.
func (l *List) topLamport(hs []Hash) uint64 {
	var top uint64
	for _, h := range hs {
		top = max(top, l.ops[h].op.Lamport)
	}
	return top
}

// everAdmin reports whether key is the subject of a grant (the genesis, or an
// Add or SetRole with Role admin) in the causal past formed by from, whether
// or not that grant took effect. It is a cheap, order-independent filter: only
// keys once made admin can make the list store their ops.
func (l *List) everAdmin(key ed25519.PublicKey, from []Hash) bool {
	for n := range l.past(from) {
		if n.op.Role == RoleAdmin && bytes.Equal(n.op.Subject, key) { // a Remove has no Role.
			return true
		}
	}
	return false
}

// past yields, once each, the stored ops of from and their ancestors, in no
// particular order. Hashes of from that are not stored are skipped.
func (l *List) past(from []Hash) iter.Seq[*node] {
	return func(yield func(*node) bool) {
		seen := make(map[Hash]struct{})
		stack := slices.Clone(from)
		for len(stack) > 0 {
			h := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			n, ok := l.ops[h]
			if !ok {
				continue
			}
			if _, dup := seen[h]; dup {
				continue
			}
			seen[h] = struct{}{}
			if !yield(n) {
				return
			}
			stack = append(stack, n.op.Prev...)
		}
	}
}

// Issue creates, signs and applies an op of the given kind on behalf of s,
// which must currently be an admin. See [List.IssueWith] for the Person field.
func (l *List) Issue(s Signer, k OpKind, subject ed25519.PublicKey, r Role, name string) (Op, error) {
	return l.IssueWith(s, Op{Kind: k, Subject: subject, Role: r, Name: name})
}

// IssueWith is like [List.Issue] with the op's Kind, Subject, Role, Name and
// Person taken from tmpl (Person lets an Add admit another device of an
// existing person). The other fields are filled in. It returns
// [ErrTooManyOps] if the list is sealed, [ErrNotAdmin] if s is not an admin,
// [ErrSuspended] if s is suspended (what it signed would not stand) or if an
// Add would put a device in a person one of whose devices is suspended,
// [ErrOutranked] if the subject is senior to s (a senior may only be removed,
// demoted without a new name, suspended or resumed, and only once it is no
// longer admin) and [ErrLastAdmin] if s would remove or demote itself while no
// other admin exists. On a hybrid list ([NewV3]) s must be a [CompositeSigner] ([ErrClassical] otherwise) and the op
// is of version 3 (§4.11.1): an Add carries tmpl.Key, the subject's ML-DSA-65 key, and any other kind no key; on a
// classical list it is of version 1. Prev is the whole frontier, or, when it exceeds
// [MaxPrev], the heads covering the issuer's latest grant and the subject's
// ops, plus the newest other heads that stand.
func (l *List) IssueWith(s Signer, tmpl Op) (Op, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.ops) == 0 {
		return Op{}, ErrNoGenesis
	}
	if l.sealed() {
		return Op{}, ErrTooManyOps
	}
	v := l.current()
	frontier := l.capPrev(v, string(s.Public()), string(tmpl.Subject))
	op, err := l.build(v, s, tmpl, frontier, l.nextLamport(frontier), frontier)
	if err != nil {
		return Op{}, err
	}
	if err := l.wouldStand(op); err != nil {
		return Op{}, err
	}
	if _, err := l.apply(op); err != nil {
		return Op{}, err
	}
	return op, nil
}

// IssueBatch issues the ops of tmpls, in this order, on behalf of s: one op
// per template, each with the checks of [List.IssueWith] against the list as
// it is before the batch, and each following the previous one. It is all or
// nothing: if one op is refused, or if the batch would seal the list, which
// would leave it half done, nothing is issued and the error is that of the
// first refusal ([ErrTooManyOps] for the seal). It is how a person is
// suspended on all of its devices.
func (l *List) IssueBatch(s Signer, tmpls []Op) ([]Op, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(tmpls) == 0 {
		return nil, nil
	}
	if len(l.ops) == 0 {
		return nil, ErrNoGenesis
	}
	if len(l.ops)+len(tmpls) >= maxOps {
		return nil, ErrTooManyOps
	}
	v := l.current()
	subjects := make([]string, len(tmpls))
	for i, t := range tmpls {
		subjects[i] = string(t.Subject)
	}
	frontier := l.capPrev(v, string(s.Public()), subjects...)
	prev, lamport := frontier, l.nextLamport(frontier)
	ops := make([]Op, 0, len(tmpls))
	for _, tmpl := range tmpls {
		op, err := l.build(v, s, tmpl, prev, lamport, frontier)
		if err != nil {
			return nil, err
		}
		ops = append(ops, op)
		prev, lamport = []Hash{op.Hash()}, op.Lamport+1
	}
	if err := l.wouldStand(ops...); err != nil {
		return nil, err
	}
	for _, op := range ops {
		if _, err := l.apply(op); err != nil {
			return nil, err // not reachable: the ops were checked and the list has room.
		}
	}
	return ops, nil
}

// build checks tmpl against the view v and returns it as an op signed by s,
// with the given parents and Lamport number. seen is the frontier of the ops
// that v holds, which the departure of an admin is judged on.
func (l *List) build(v *view, s Signer, tmpl Op, prev []Hash, lamport uint64, seen []Hash) (Op, error) {
	if tmpl.Kind == OpGenesis {
		return Op{}, ErrMalformed
	}
	me, subj := string(s.Public()), string(tmpl.Subject)
	i, ok := v.memberAt[me]
	switch {
	case !ok || v.members[i].Role != RoleAdmin:
		return Op{}, ErrNotAdmin
	case v.members[i].Suspended:
		return Op{}, ErrSuspended
	}
	if r, ranked := v.rank[subj]; ranked && subj != me && r < v.rank[me] {
		if i, member := v.memberAt[subj]; !tmpl.excCut() || (member && v.members[i].Role == RoleAdmin) {
			return Op{}, ErrOutranked
		}
	}
	if tmpl.Kind == OpAdd && tmpl.Person != (Hash{}) && slices.ContainsFunc(v.members, func(m Member) bool { return m.Suspended && m.Person == tmpl.Person }) {
		return Op{}, ErrSuspended
	}
	if j, member := v.memberAt[subj]; member && v.members[j].Suspended && tmpl.Role == RoleAdmin && (tmpl.Kind == OpAdd || tmpl.Kind == OpSetRole) {
		return Op{}, ErrSuspended // a suspended member must not be made admin: resume it first.
	}
	op := tmpl
	op.Author = bytes.Clone(s.Public())
	op.Subject = bytes.Clone(tmpl.Subject)
	op.Prev, op.Lamport = prev, lamport
	if tmpl.Kind == OpRemove {
		op.Role, op.Person, op.Name = 0, Hash{}, ""
	}
	if err := l.shape(&op, s); err != nil {
		return Op{}, err
	}
	leaves := subj == me && (op.Kind == OpRemove || op.Role != RoleAdmin)
	if leaves && (!v.otherAdminSeenBy(seen, me) || !v.otherActiveAdmin(me)) {
		return Op{}, ErrLastAdmin
	}
	if err := l.signFor(&op, s); err != nil {
		return Op{}, err
	}
	return op, nil
}

// wouldStand folds the list with ops added, without storing them, and returns
// [ErrNotStanding] if one of them would not stand: an op the issuer signs must
// take effect, not sit in the list as a dead op that spends the budget.
func (l *List) wouldStand(ops ...Op) error {
	trial := maps.Clone(l.ops)
	for _, o := range ops {
		h := o.Hash()
		trial[h] = &node{op: o, hash: h}
	}
	v := fold(trial)
	for _, o := range ops {
		if !v.stands[v.index[o.Hash()]] {
			return ErrNotStanding
		}
	}
	return nil
}

// nextLamport returns the Lamport number of an op whose parents are prev.
func (l *List) nextLamport(prev []Hash) uint64 {
	var n uint64
	for _, p := range prev {
		n = max(n, l.ops[p].op.Lamport+1)
	}
	return n
}

// capPrev returns the parents of a new op by issuer on subjects: the whole
// frontier if it fits in MaxPrev. Otherwise heads that together cover, as far
// as MaxPrev allows, the issuer's latest surviving grant (which also covers
// every cut on the issuer, so the op stands) and every standing op by or on
// the subject and every exit (a stray exit would erase what it is concurrent
// to, rule 3b). An uncovered op would be concurrent to the new op and could be
// killed by it (rule 3b), undoing what it had decided. The remaining slots go
// to the ≺-greatest heads, those that stand first so that dead floods do not
// crowd them out.
func (l *List) capPrev(v *view, issuer string, subjects ...string) []Hash {
	heads := l.frontier()
	if len(heads) <= MaxPrev {
		return heads
	}
	slices.SortFunc(heads, func(a, b Hash) int {
		ia, ib := v.index[a], v.index[b]
		if sa, sb := v.stands[ia], v.stands[ib]; sa != sb {
			if sa {
				return -1
			}
			return 1
		}
		return ib - ia // ≺-greatest first.
	})
	need := newBitset(len(v.nodes))
	for i := range v.nodes {
		exit := v.isSelfCut(i) && v.selfCut(i).exit
		// A suspension of the issuer that the new op did not see would kill it (S3), and
		// so would not seeing the resumption that lifted it (S2).
		susp := v.stands[i] && v.nodes[i].op.suspension() && v.subj[i] == issuer
		about := v.stands[i] && (slices.Contains(subjects, v.auth[i]) || slices.Contains(subjects, v.subj[i]))
		if exit || susp || about {
			need.set(i)
		}
	}
	grant := v.last[issuer]
	need.set(grant)
	covers := func(h Hash) int { // how many needed ops the head covers.
		j := v.index[h]
		c := 0
		if need.has(j) {
			c++
		}
		for w := range need {
			c += bits.OnesCount64(need[w] & v.anc[j][w])
		}
		return c
	}
	var prev []Hash
	chosen := make(map[Hash]bool)
	pick := func(ok func(Hash) bool) bool {
		best, bestGain := -1, 0
		for i, h := range heads {
			if g := covers(h); !chosen[h] && g > bestGain && ok(h) {
				best, bestGain = i, g
			}
		}
		if best < 0 {
			return false
		}
		h := heads[best]
		prev, chosen[h] = append(prev, h), true
		j := v.index[h]
		need.andNot(v.anc[j])
		need.unset(j)
		return true
	}
	pick(func(h Hash) bool { // the head covering the issuer's grant comes first.
		j := v.index[h]
		return j == grant || v.anc[j].has(grant)
	})
	for len(prev) < MaxPrev && pick(func(Hash) bool { return true }) {
	}
	for _, h := range heads {
		if len(prev) == MaxPrev {
			break
		}
		if !chosen[h] {
			prev = append(prev, h)
		}
	}
	slices.SortFunc(prev, cmpHash)
	return prev
}

// Role returns the current role of pub, or 0 for a non-member.
func (l *List) Role(pub ed25519.PublicKey) Role {
	l.mu.Lock()
	defer l.mu.Unlock()
	v := l.current()
	if i, ok := v.memberAt[string(pub)]; ok {
		return v.members[i].Role
	}
	return 0
}

// Members returns a copy of the current members, the genesis author first and
// the others in the order of their admission.
func (l *List) Members() []Member {
	l.mu.Lock()
	defer l.mu.Unlock()
	ms := l.current().members
	out := make([]Member, len(ms))
	for i, m := range ms {
		out[i] = m
		out[i].Pub = bytes.Clone(m.Pub)
		out[i].SuspendedBy = bytes.Clone(m.SuspendedBy)
		out[i].ResumedBy = bytes.Clone(m.ResumedBy)
	}
	return out
}

// Suspended reports whether pub is a member and is suspended (rule S2): its
// role is kept, but the writes it signs are refused ([List.Verify] returns
// [ErrSuspended]) until a resume.
func (l *List) Suspended(pub ed25519.PublicKey) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	v := l.current()
	i, ok := v.memberAt[string(pub)]
	return ok && v.members[i].Suspended
}

// Has reports whether the op with hash h is integrated.
func (l *List) Has(h Hash) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, ok := l.ops[h]
	return ok
}

// Len returns the number of integrated ops.
func (l *List) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.ops)
}

// Pending returns the number of ops waiting for unknown parents.
func (l *List) Pending() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.pending)
}

// Frontier returns the hashes of the ops no other op follows, ascending.
func (l *List) Frontier() []Hash {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.frontier()
}

func (l *List) frontier() []Hash {
	hs := slices.Collect(maps.Keys(l.heads))
	slices.SortFunc(hs, cmpHash)
	return hs
}

// Since returns, in a valid application order, the ops that a replica whose
// frontier is have lacks. Hashes in have that this list does not know are
// ignored, so the answer may then include ops the replica already holds.
func (l *List) Since(have []Hash) []Op {
	l.mu.Lock()
	defer l.mu.Unlock()
	covered := make(map[Hash]struct{})
	for n := range l.past(have) {
		covered[n.hash] = struct{}{}
	}
	var missing []*node
	for h, n := range l.ops {
		if _, ok := covered[h]; !ok {
			missing = append(missing, n)
		}
	}
	slices.SortFunc(missing, cmpNodes)
	out := make([]Op, len(missing))
	for i, n := range missing {
		out[i] = n.op
	}
	return out
}

func (l *List) current() *view {
	if l.view == nil {
		l.view = fold(l.ops)
	}
	return l.view
}

// loadState is what [List.LoadAll] collects while it integrates: the signatures to verify afterwards, each with the
// index of the op of ops it answers for.
type loadState struct {
	at     int // index of the op being applied.
	checks []Check
	idx    []int
}

// LoadError is the error of [List.LoadAll]: the op at Index of its input, the first that failed, and why.
type LoadError struct {
	Index int
	Err   error
}

func (e *LoadError) Error() string { return fmt.Sprintf("trust: op %d: %v", e.Index, e.Err) }

func (e *LoadError) Unwrap() error { return e.Err }

// verifySig verifies the signature of op under bound, or, during [List.LoadAll], keeps it for the pool.
func (l *List) verifySig(op Op, bound []byte) error {
	if st := l.load; st != nil {
		st.checks = append(st.checks, Check{Op: op, Bound: bound})
		st.idx = append(st.idx, st.at)
		return nil
	}
	return verifyV3(op, l.id, bound)
}

// loadAt is the index to which a buffered op is attributed: that of the op being applied.
func (l *List) loadAt() int {
	if l.load == nil {
		return 0
	}
	return l.load.at
}

// integratePending integrates the buffered op p, whose signature checks answer for the op that buffered it.
func (l *List) integratePending(p pendingOp) error {
	if st := l.load; st != nil {
		defer func(at int) { st.at = at }(st.at)
		st.at = p.at
	}
	return l.integrate(p.op, p.hash)
}

// LoadAll is the load of a device's own store: ops, parents first, go into the empty list l as [List.ApplyAll] puts
// them, structure, Lamport and the bindings (K-1, K-2) judged in order, but the signatures are verified afterwards, in
// the pool of [VerifyAll], under the keys that integration found. It returns nil when ApplyAll would have returned no
// error, and otherwise the *[LoadError] of the op of lowest index that failed, structurally or by its signature: the
// first error of the sequential loop. After an error the list is empty again. Peer ingress never goes through it: a
// peer's op is verified before it is stored or buffered ([List.Apply]).
func (l *List) LoadAll(ctx context.Context, ops []Op) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.ops) != 0 || len(l.pending) != 0 {
		return &LoadError{Err: errors.New("LoadAll needs an empty list")}
	}
	st := &loadState{}
	l.load = st
	defer func() { l.load = nil }()
	structIdx, structErr := -1, error(nil)
	for i, op := range ops {
		st.at = i
		if _, err := l.apply(op); err != nil {
			structIdx, structErr = i, err
			break
		}
	}
	checks := st.checks
	errs := VerifyAll(ctx, l.id, checks)
	sigIdx, sigErr := -1, error(nil)
	for k, err := range errs {
		if err != nil && (sigErr == nil || st.idx[k] < sigIdx) {
			sigIdx, sigErr = st.idx[k], err
		}
	}
	switch {
	case structErr != nil && (sigErr == nil || structIdx < sigIdx):
		l.reset()
		return &LoadError{Index: structIdx, Err: structErr}
	case sigErr != nil:
		l.reset()
		return &LoadError{Index: sigIdx, Err: sigErr}
	}
	return nil
}

// reset empties l, as it was made.
func (l *List) reset() {
	l.ops, l.heads = make(map[Hash]*node), make(map[Hash]struct{})
	l.view, l.pending, l.skel, l.gen = nil, nil, nil, 0
}
