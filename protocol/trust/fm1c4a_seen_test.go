//go:build fm1c4aspec

// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"pgregory.net/rapid"
)

// The frontier of the decision journal in the ops a list issues (spec §4.2, rules SV-1 and SV-2; block FM1c-4a). The
// journal comes with FM1c-4b: stubJournal stands for it, decisions without signature nor entries.

type stubDecision struct {
	hash    Hash
	author  string
	prev    []int // decisions of smaller index
	members []Hash
}

type stubJournal struct{ ds []stubDecision }

// decide adds a decision by author, after the decisions prev, at the member frontier members, and returns its index.
func (j *stubJournal) decide(author ed25519.PublicKey, members []Hash, prev ...int) int {
	id := sha256.Sum256([]byte{'d', byte(len(j.ds)), byte(len(j.ds) >> 8)})
	j.ds = append(j.ds, stubDecision{hash: id, author: string(author), prev: prev, members: members})
	return len(j.ds) - 1
}

// past returns the decisions of from and their ancestors.
func (j *stubJournal) past(from ...int) map[int]bool {
	seen := map[int]bool{}
	for len(from) > 0 {
		i := from[len(from)-1]
		from = from[:len(from)-1]
		if !seen[i] {
			seen[i] = true
			from = append(from, j.ds[i].prev...)
		}
	}
	return seen
}

// heads is the contract of [DecisionHeads]: the heads that cover subject's decisions first, as capPrev picks parents.
func (j *stubJournal) heads(subject ed25519.PublicKey) []Hash {
	left := map[int]bool{}
	for i := range j.ds {
		left[i] = true
	}
	need := map[int]bool{}
	for i, d := range j.ds {
		for _, p := range d.prev {
			delete(left, p)
		}
		if d.author == string(subject) {
			need[i] = true
		}
	}
	var out []Hash
	for len(left) > 0 {
		best, gain := -1, -1
		for i := range len(j.ds) {
			if !left[i] {
				continue
			}
			g := 0
			for p := range j.past(i) {
				if need[p] {
					g++
				}
			}
			if g > gain {
				best, gain = i, g
			}
		}
		delete(left, best)
		for p := range j.past(best) {
			delete(need, p)
		}
		out = append(out, j.ds[best].hash)
	}
	return out
}

func (j *stubJournal) covers(seen []Hash, d int) bool {
	return slices.ContainsFunc(seen, func(x Hash) bool {
		return j.past(slices.IndexFunc(j.ds, func(o stubDecision) bool { return o.hash == x }))[d]
	})
}

// stands is rule D1 of ADR 0030, as FM1c-4b reads it from the four queries.
func (j *stubJournal) stands(l *List, d int) bool {
	o := j.ds[d]
	author := ed25519.PublicKey(o.author)
	return l.EverAdmin(author, o.members) && l.AdminAt(author, o.members) &&
		!slices.ContainsFunc(l.CutsOn(author, o.members), func(c Cut) bool { return !j.covers(c.Seen, d) })
}

// withJournal returns a list with the ops of l, whose decisions are j's.
func withJournal(t failer, l *List, j *stubJournal) *List {
	t.Helper()
	out := NewV3(l.Project(), WithDecisions(j.heads))
	if _, err := out.ApplyAll(l.Since(nil)); err != nil {
		t.Fatalf("ApplyAll() = %v", err)
	}
	return out
}

// SV-1: the frontier comes from the one source given at the list's creation, for every kind of op and every way to
// issue it, whatever the template holds; the source is asked about the op's subject, and may query the list meanwhile.
// What it returns stays its own, in its own order.
func TestFM1c4aEveryOpCarriesTheFrontier(t *testing.T) {
	a, b, c := newSigner(1), newSigner(2), newSigner(3)
	g, id := mustGenesis(a, "p", "u")
	var l *List
	var heads, given, asked []Hash // asked holds the subjects, a key being as long as a hash
	l = NewV3(id, WithDecisions(func(subject ed25519.PublicKey) []Hash {
		if !l.mu.TryLock() {
			t.Error("the source is asked while the list is locked: a journal that queries the list would wait for ever")
		} else {
			l.mu.Unlock()
		}
		asked = append(asked, Hash(subject))
		return heads // the journal's own slice
	}))
	mustApply(t, l, g)
	check := func(name string, ops []Op, err error, subjects ...*testSigner) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var want []Hash
		for i, s := range subjects {
			want = append(want, Hash(s.Public()))
			if !slices.Equal(ops[i].Seen, sortedHashes(heads)) {
				t.Errorf("%s: op %d carries %v, want %v", name, i, ops[i].Seen, heads)
			}
			if got, err := Decode(Encode(ops[i])); err != nil || !slices.Equal(got.Seen, ops[i].Seen) || !l.Has(got.Hash()) {
				t.Errorf("%s: op %d is not stored as it is sent: %v", name, i, err)
			}
		}
		if !slices.Equal(asked, want) {
			t.Errorf("%s: the source was asked about %x, want %x", name, asked, want)
		}
		if !slices.Equal(heads, given) {
			t.Errorf("%s: the list changed the slice of the source to %x, was %x", name, heads, given)
		}
		asked = nil
		given = append(given, Hash{byte(200 - len(given))}) // one more, in descending order
		heads = slices.Clone(given)
	}
	for i, tmpl := range []Op{
		{Kind: OpAdd, Subject: b.Public(), Role: RoleAdmin, Key: keyOf(b.Public())},
		{Kind: OpAdd, Subject: c.Public(), Role: RoleWriter, Key: keyOf(c.Public())},
		{Kind: OpSetRole, Subject: c.Public(), Role: RoleReader},
		{Kind: OpSuspend, Subject: c.Public()},
		{Kind: OpResume, Subject: c.Public(), Seen: []Hash{{7}}}, // not the caller's to fill
		{Kind: OpRemove, Subject: c.Public()},
	} {
		subject := b
		if i > 0 {
			subject = c
		}
		op, err := l.IssueWith(a, tmpl)
		check(fmt.Sprintf("IssueWith, kind %d", tmpl.Kind), []Op{op}, err, subject)
	}
	op, err := l.Issue(a, OpSetRole, b.Public(), RoleAdmin, "B")
	check("Issue", []Op{op}, err, b)
	tmpls := []Op{
		{Kind: OpSuspend, Subject: b.Public()},
		{Kind: OpAdd, Subject: c.Public(), Role: RoleReader, Key: keyOf(c.Public())},
		{Kind: OpResume, Subject: b.Public()},
	}
	ops, err := l.IssueBatch(a, tmpls)
	check("IssueBatch", ops, err, b, c, b)
	for i, tmpl := range tmpls {
		if tmpl.Seen != nil {
			t.Errorf("IssueBatch: the caller's template %d was written: Seen = %v", i, tmpl.Seen)
		}
	}
	op, err = l.Issue(b, OpRemove, b.Public(), 0, "")
	check("a departure", []Op{op}, err, b)
}

// SV-1: an app opens its stored list with LoadAll; the source given at the creation serves there too, and a refused
// load does not lose it.
func TestFM1c4aSourceSurvivesALoad(t *testing.T) {
	a, b := newSigner(1), newSigner(2)
	stored := project(t, a)
	l := NewV3(stored.Project(), WithDecisions(func(ed25519.PublicKey) []Hash { return []Hash{{5}} }))
	bad := stored.Since(nil)
	bad[0].CompositeSig = make([]byte, len(bad[0].CompositeSig))
	if l.LoadAll(t.Context(), bad) == nil {
		t.Fatal("a genesis with a zero signature is loaded")
	}
	if err := l.LoadAll(t.Context(), stored.Since(nil)); err != nil {
		t.Fatal(err)
	}
	if o := mustIssue(t, l, a, OpAdd, b, RoleWriter); !slices.Equal(o.Seen, []Hash{{5}}) {
		t.Errorf("Seen = %v after a load", o.Seen)
	}
}

// SV-2: past 64 heads, the op carries the first 64 of the source, which are those that cover its subject's decisions,
// each op of a batch those of its own subject.
func TestFM1c4aSubjectFirstPastSixtyFourHeads(t *testing.T) {
	a, b, c := newSigner(1), newSigner(2), newSigner(3)
	j := &stubJournal{}
	plain := project(t, a)
	mustIssue(t, plain, a, OpAdd, b, RoleAdmin)
	mustIssue(t, plain, a, OpAdd, c, RoleAdmin)
	at := plain.Frontier()
	l := withJournal(t, plain, j)
	first := j.decide(b.Public(), at)
	for range MaxSeen { // heads of A's, enough to leave the others out if the order were theirs
		j.decide(a.Public(), at)
	}
	ofB := []int{j.decide(a.Public(), at, first), j.decide(b.Public(), at), j.decide(b.Public(), at)}
	ofC := []int{j.decide(c.Public(), at), j.decide(c.Public(), at)}
	for range MaxSeen {
		j.decide(a.Public(), at)
	}
	check := func(o Op, s *testSigner, ds ...int) {
		t.Helper()
		if len(o.Seen) != MaxSeen || !strictlyAscending(o.Seen) {
			t.Fatalf("%d heads, ascending: %v", len(o.Seen), strictlyAscending(o.Seen))
		}
		if want := sortedHashes(j.heads(s.Public())[:MaxSeen]); !slices.Equal(o.Seen, want) {
			t.Error("Seen is not the first 64 heads of the source")
		}
		for _, d := range ds {
			if covered, stands := slices.Contains(o.Seen, j.ds[d].hash), j.stands(l, d); !covered || !stands {
				t.Errorf("decision %d of the subject: covered %v, standing %v", d, covered, stands)
			}
		}
	}
	ops, err := l.IssueBatch(a, []Op{{Kind: OpSuspend, Subject: b.Public()}, {Kind: OpSuspend, Subject: c.Public()}})
	if err != nil {
		t.Fatal(err)
	}
	check(ops[0], b, ofB...)
	check(ops[1], c, ofC...)
	check(mustIssue(t, l, a, OpRemove, b, 0), b, ofB...)
	if !j.stands(l, first) {
		t.Error("the decision covered by another's head fell")
	}
}

// SV-1: while the journal is empty, an op has the bytes it has today, and the caller's Seen is not one of its own.
func TestFM1c4aEmptyFrontierSameBytes(t *testing.T) {
	a, b := newSigner(1), newSigner(2)
	plain := project(t, a)
	for name, empty := range map[string][]Hash{"nil": nil, "no head": {}} {
		l := NewV3(plain.Project(), WithDecisions(func(ed25519.PublicKey) []Hash { return empty }))
		mustApplyAll(t, l, fork(t, plain).Since(nil))
		today := craft(t, l, a, OpAdd, b, RoleWriter, "B", l.Frontier()) // built by hand, Seen absent
		got, err := l.IssueWith(a, Op{
			Kind: OpAdd, Subject: b.Public(), Role: RoleWriter, Name: "B", Key: keyOf(b.Public()), Seen: []Hash{{7}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(encodeBodyV3(got), encodeBodyV3(today)) || got.Seen != nil {
			t.Errorf("%s: the op differs from today's, Seen %v", name, got.Seen)
		}
	}
}

// SV-2: a source that breaks its contract (a head given twice) gets nothing signed nor stored.
func TestFM1c4aRepeatedHeadIsRefused(t *testing.T) {
	a, b := newSigner(1), newSigner(2)
	plain := project(t, a)
	l := NewV3(plain.Project(), WithDecisions(func(ed25519.PublicKey) []Hash { return []Hash{{1}, {1}} }))
	mustApplyAll(t, l, plain.Since(nil))
	signs := a.signs
	if _, err := issueT(l, a, OpAdd, b.Public(), RoleWriter, ""); !errors.Is(err, ErrMalformed) {
		t.Errorf("Issue() = %v, want ErrMalformed", err)
	}
	if l.Len() != 1 || a.signs != signs {
		t.Error("an op was signed or stored")
	}
}

// SV-1 (« the member fold ignores Seen »): the same history with and without frontiers gives the same members.
func TestFM1c4aFoldIgnoresSeen(t *testing.T) {
	a, b, c, d := newSigner(1), newSigner(2), newSigner(3), newSigner(4)
	run := func(seen []Hash) []Member {
		l := project(t, a)
		put := func(by CompositeSigner, k OpKind, on *testSigner, r Role, prev []Hash) []Hash {
			o := craft(t, l, by, k, on, r, "", prev)
			o.Seen = seen
			o.sign(by, l.Project())
			mustApply(t, l, o)
			return h(o)
		}
		base := put(a, OpAdd, c, RoleAdmin, put(a, OpAdd, b, RoleAdmin, l.Frontier()))
		put(a, OpRemove, b, 0, base)
		put(b, OpAdd, d, RoleWriter, base) // dead: concurrent to B's removal
		put(a, OpSuspend, c, 0, put(c, OpSetRole, c, RoleAdmin, base))
		return l.Members()
	}
	opts := cmpopts.IgnoreFields(Member{}, "Person", "SuspendedOp") // hashes of ops, which hold Seen
	if d := cmp.Diff(run(nil), run(manyHashes(MaxSeen)), opts); d != "" {
		t.Errorf("members differ (-without +with):\n%s", d)
	}
}

// What FM1c-4b relies on: an op issued by a device kills no decision that the device held and that stood, whoever took
// it, on any list, at any frontier. So « Alice trashes, Bob removes or suspends Alice, the file stays trashed ».
func TestFM1c4aHeldDecisionsOutliveTheOp(t *testing.T) {
	keys := testKeys()
	rapid.Check(t, func(rt *rapid.T) {
		plain, _ := genList(rt, keys)
		var admins []*testSigner
		for _, k := range keys {
			if plain.standingAdmin(k.Public()) {
				admins = append(admins, k)
			}
		}
		if len(admins) == 0 {
			rt.Skip("no admin left")
		}
		j := &stubJournal{}
		hashes := slices.SortedFunc(slices.Values(hashesOf(plain.Since(nil))), cmpHash)
		for range rapid.IntRange(1, 12).Draw(rt, "decisions") {
			held := rapid.IntRange(0, max(0, len(j.ds)-1))
			prev := rapid.SliceOfNDistinct(held, 0, min(2, len(j.ds)), rapid.ID[int]).Draw(rt, "prev")
			one := []Hash{rapid.SampledFrom(hashes).Draw(rt, "member")}
			at := rapid.SampledFrom([][]Hash{plain.Frontier(), one}).Draw(rt, "members")
			j.decide(rapid.SampledFrom(keys).Draw(rt, "author").Public(), at, prev...)
		}
		l := withJournal(rt, plain, j)
		before := make([]bool, len(j.ds))
		for d := range j.ds {
			before[d] = j.stands(l, d)
		}
		by, on := rapid.SampledFrom(admins).Draw(rt, "issuer"), rapid.SampledFrom(keys).Draw(rt, "subject")
		kind := rapid.SampledFrom([]OpKind{OpRemove, OpSuspend, OpSetRole}).Draw(rt, "kind")
		role := Role(0)
		if kind == OpSetRole {
			role = RoleWriter
		}
		if _, err := issueT(l, by, kind, on.Public(), role, ""); err != nil {
			rt.Skip(err.Error())
		}
		for d := range j.ds {
			if before[d] && !j.stands(l, d) {
				rt.Fatalf("decision %d by %x stood, and fell with an op whose issuer held it", d, j.ds[d].author[:4])
			}
		}
	})
}

// The three endings of one removal: the decision held stands; the one the removal had not seen falls; the one the
// removed admin takes afterwards, at an old frontier, falls.
func TestFM1c4aDecisionAndRemoval(t *testing.T) {
	a, b := newSigner(1), newSigner(2)
	for _, kind := range []OpKind{OpRemove, OpSuspend} {
		j := &stubJournal{}
		plain := project(t, a)
		mustIssue(t, plain, a, OpAdd, b, RoleAdmin)
		l := withJournal(t, plain, j)
		at := l.Frontier()
		held := j.decide(b.Public(), at)
		cut := mustIssue(t, l, a, kind, b, 0)
		late, after := j.decide(b.Public(), at, held), j.decide(b.Public(), h(cut), held)
		got := []bool{j.stands(l, held), j.stands(l, late), j.stands(l, after)}
		if !slices.Equal(got, []bool{true, false, false}) {
			t.Errorf("kind %d: held, unseen, afterwards stand = %v, want true, false, false", kind, got)
		}
	}
}
