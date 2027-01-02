//go:build fm1c4b1spec

// SPDX-License-Identifier: MPL-2.0

package policy_test

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"testing"

	"pgregory.net/rapid"

	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/policy"
	"github.com/oioio-space/inkwell/protocol/sig"
	"github.com/oioio-space/inkwell/protocol/trust"
)

// refVerdict is PD-4 to PD-8 read line by line, without the journal's code: nil if r enters a journal that holds in, or
// the first reason in the order of §4.4, [policy.ErrWaiting] when something that it names is not there.
func refVerdict(l *trust.List, in map[policy.Hash]policy.Record, r policy.Record) error {
	if slices.ContainsFunc(r.Members, func(m policy.Hash) bool { return !l.Has(m) }) {
		return policy.ErrWaiting // PD-4
	}
	if !l.EverAdmin(r.Author, r.Members) {
		return policy.ErrUnknownAuthor // PD-5
	}
	pub := append(l.BoundKeyAt(r.Author, r.Members), r.Author...)
	if sig.VerifyComposite(pub, "policy-op", message(l.Project(), r), r.Sig) != nil {
		return policy.ErrBadSignature // PD-6
	}
	lamport, past := uint64(1), map[policy.Hash]bool{}
	for walk := slices.Clone(r.Prev); len(walk) > 0; walk = walk[1:] {
		p, ok := in[walk[0]]
		if !ok {
			return policy.ErrWaiting // PD-7
		}
		lamport = max(lamport, p.Lamport+1)
		if !past[walk[0]] {
			past[walk[0]] = true
			walk = append(walk, p.Prev...)
		}
	}
	if r.Lamport != lamport {
		return policy.ErrBadLamport
	}
	own := 0
	for h := range past {
		if bytes.Equal(in[h].Author, r.Author) {
			own++
		}
	}
	if own > 1023 {
		return policy.ErrSpent // PD-8
	}
	return nil
}

// refAdmit gives each record of all that enters, whatever the order, and for each other the reason.
func refAdmit(l *trust.List, all []policy.Record) (in map[policy.Hash]policy.Record, out map[policy.Hash]error) {
	in, out = map[policy.Hash]policy.Record{}, map[policy.Hash]error{}
	for grown := true; grown; {
		grown = false
		for _, r := range all {
			h := r.Hash()
			if _, ok := in[h]; ok {
				continue
			}
			if out[h] = refVerdict(l, in, r); out[h] == nil {
				in[h], grown = r, true
				delete(out, h)
			}
		}
	}
	return in, out
}

// drawRecord is a record of any kind, before craft fills the rest: a restoration may name a gesture of all, or one that
// nobody has.
func drawRecord(rt *rapid.T, all []policy.Record, i int) policy.Record {
	r := trash(rapid.ByteRange(1, 3).Draw(rt, "gesture"), byte(i))
	switch r.Kind = rapid.SampledFrom([]policy.Kind{1, 1, 2, 3, 200}).Draw(rt, "kind"); r.Kind {
	case policy.Restore:
		r.Items, r.Gesture.Author = nil, policy.Author(newSigner("nobody").Public())
		if len(all) > 0 {
			if g := rapid.SampledFrom(all).Draw(rt, "restored").Gesture; g != (policy.Gesture{}) {
				r.Gesture = g
			}
		}
	case 200:
		r.Opaque, r.Items, r.Gesture = r.Gesture.ID[:i%2], nil, policy.Gesture{}
	}
	return r
}

// TestFM1c4b1AdmissionMatchesReference: hostile and honest authors sign records of every kind, good and spoiled, at the
// frontiers of two replicas of the member list that change apart. Whatever the order in which records and member ops
// arrive, and come again, each answer is the reference's for what the device holds then; every device ends with the
// records that the reference admits, each after its parents.
func TestFM1c4b1AdmissionMatchesReference(t *testing.T) {
	signers := []*signer{newSigner("bob"), newSigner("carol"), newSigner("alice"), newSigner("will"), newSigner("nobody")}
	rapid.Check(t, func(rt *rapid.T) {
		bob := found(t, "bob")
		for i, s := range signers[1:4] {
			bob.member(trust.OpAdd, s, []trust.Role{trust.RoleAdmin, trust.RoleAdmin, trust.RoleWriter}[i])
		}
		carol := on(t, signers[1], bob.list.Project())
		carol.learn(bob)
		frontiers := [][]policy.Hash{bob.list.Frontier()}
		var all []policy.Record
		for i := range rapid.IntRange(1, 16).Draw(rt, "steps") {
			switch rapid.IntRange(0, 5).Draw(rt, "what") {
			case 0:
				by := rapid.SampledFrom([]*device{bob, carol}).Draw(rt, "replica")
				on := rapid.SampledFrom(signers[1:4]).Draw(rt, "subject")
				k := rapid.SampledFrom([]trust.OpKind{
					trust.OpRemove, trust.OpSuspend, trust.OpResume, trust.OpSetRole,
					trust.OpAdd,
				}).Draw(rt, "op")
				op := trust.Op{Kind: k, Subject: on.Public()}
				switch k {
				case trust.OpAdd:
					op.Key, op.Name, op.Role = on.MLDSAPublicKey(), on.name, trust.RoleAdmin
				case trust.OpSetRole:
					op.Role = trust.RoleWriter
				}
				if _, err := by.list.IssueWith(by, op); err == nil { // some make no sense there: refused.
					frontiers = append(frontiers, by.list.Frontier())
				}
				continue
			case 1:
				bob.learn(carol)
				carol.learn(bob)
				frontiers = append(frontiers, bob.list.Frontier())
				continue
			}
			var parents []policy.Record
			for range min(len(all), rapid.IntRange(0, 2).Draw(rt, "parents")) {
				p := rapid.SampledFrom(all).Draw(rt, "parent")
				if !slices.ContainsFunc(parents, func(o policy.Record) bool { return o.Hash() == p.Hash() }) {
					parents = append(parents, p)
				}
			}
			s := rapid.SampledFrom(append(signers[:3:3], signers...)).Draw(rt, "author")
			r := bob.craft(s, rapid.SampledFrom(frontiers).Draw(rt, "frontier"), parents, drawRecord(rt, all, i))
			spoil := rapid.IntRange(0, 11).Draw(rt, "spoil")
			switch spoil {
			case 0, 3:
				r.Lamport++
			case 4:
				r.Members = sortedHashes(append(r.Members, policy.Hash{1}))
			case 5:
				r.Prev = sortedHashes(append(r.Prev, policy.Hash{1}))
			}
			project := bob.list.Project()
			if spoil == 2 {
				project = trust.ProjectID{1}
			}
			if spoil <= 5 {
				r = signed(t, s, project, r)
			}
			if spoil == 1 || spoil >= 3 && spoil <= 5 { // with another fault: the first one in order answers.
				r.Sig = bytes.Clone(r.Sig)
				r.Sig[rapid.SampledFrom([]int{0, sigLen - 64}).Draw(rt, "half")] ^= 1
			}
			all = append(all, r)
		}
		bob.learn(carol)
		in, out := refAdmit(bob.list, all)
		for range 2 {
			d := on(t, bob.signer, bob.list.Project())
			ops := bob.list.Since(nil)
			order := rapid.Permutation(slices.Concat(all, make([]policy.Record, len(ops)))).Draw(rt, "order")
			for range 2 {
				next := 0
				for _, r := range order { // an empty record stands for the next member op.
					if r.Kind != 0 {
						held := map[policy.Hash]policy.Record{}
						for _, x := range d.journal.Records() {
							held[x.Hash()] = x
						}
						var want error
						if _, known := held[r.Hash()]; !known {
							want = refVerdict(d.list, held, r)
						}
						if _, err := d.journal.Apply(r); !errors.Is(err, want) {
							rt.Fatalf("Apply(%x) = %v with what the device holds, the reference says %v",
								short([]policy.Hash{r.Hash()}), err, want)
						}
						continue
					}
					if err := d.list.Apply(ops[next]); err != nil {
						rt.Fatal(err)
					}
					next++
					if rapid.Bool().Draw(rt, "retry") { // or a record comes again first.
						d.journal.Retry()
					}
				}
			}
			for range all { // the sync sends again what was told to wait.
				for _, r := range all {
					_, _ = d.journal.Apply(r)
				}
			}
			got := d.journal.Records()
			seen := map[policy.Hash]bool{}
			for _, r := range got {
				for _, p := range r.Prev {
					if !seen[p] {
						rt.Fatalf("a record is given before its parent %x", p[:4])
					}
				}
				seen[r.Hash()] = true
			}
			if len(got) != len(in) {
				rt.Fatalf("%d records stored, the reference admits %d", len(got), len(in))
			}
			for h := range in {
				if !seen[h] {
					rt.Fatalf("record %x is not stored, the reference admits it", h[:4])
				}
			}
			for _, r := range all {
				if _, err := d.journal.Apply(r); !errors.Is(err, out[r.Hash()]) {
					rt.Fatalf("Apply(%x) = %v, the reference says %v", short([]policy.Hash{r.Hash()}), err, out[r.Hash()])
				}
			}
		}
	})
}

// TestFM1c4b1Admission is the part of the plan's table of cases that says what enters. Bob founds the project, and
// makes Alice an administrator.
func TestFM1c4b1Admission(t *testing.T) {
	for name, play := range map[string]func(t *testing.T, bob, alice *device){
		"removed before the decision arrives": func(t *testing.T, bob, alice *device) {
			r := alice.craft(alice.signer, alice.list.Frontier(), nil, trash(1, 7))
			bob.member(trust.OpRemove, alice.signer, 0)
			bob.put(r) // no key is bound to Alice today: the one of the decision's own past verifies it.
			alice.learn(bob)
			alice.put(r)
			bob.holds("bob", r)
			alice.holds("alice", r)
		},
		"decided knowing its removal": func(t *testing.T, bob, alice *device) {
			bob.member(trust.OpRemove, alice.signer, 0)
			bob.refuse("removed", bob.craft(alice.signer, bob.list.Frontier(), nil, trash(1, 7)), policy.ErrBadSignature)
			bob.holds("bob")
		},
		"decided while suspended": func(t *testing.T, bob, alice *device) {
			bob.member(trust.OpSuspend, alice.signer, 0)
			r := bob.craft(alice.signer, bob.list.Frontier(), nil, trash(1, 7))
			bob.put(r) // stored by all, and without effect: PD-9 (FM1c-4b2).
			bob.holds("bob", r)
		},
		"never an administrator": func(t *testing.T, bob, _ *device) {
			will := newSigner("will")
			bob.member(trust.OpAdd, will, trust.RoleWriter)
			bob.refuse("writer", bob.craft(will, bob.list.Frontier(), nil, trash(1, 7)), policy.ErrUnknownAuthor)
			bob.refuse("stranger", bob.craft(newSigner("nobody"), bob.list.Frontier(), nil, trash(1, 7)),
				policy.ErrUnknownAuthor)
		},
		"an administrator only later": func(t *testing.T, bob, _ *device) {
			will := newSigner("will")
			bob.member(trust.OpAdd, will, trust.RoleWriter)
			before := bob.list.Frontier()
			bob.member(trust.OpSetRole, will, trust.RoleAdmin)
			bob.refuse("at the frontier of before", bob.craft(will, before, nil, trash(1, 7)), policy.ErrUnknownAuthor)
			bob.put(bob.craft(will, bob.list.Frontier(), nil, trash(1, 7)))
		},
		"another project": func(t *testing.T, bob, _ *device) {
			other := found(t, "zoe")
			bob.refuse("replayed", other.craft(bob.signer, bob.list.Frontier(), nil, trash(1, 7)), policy.ErrBadSignature)
		},
		"half a signature": func(t *testing.T, bob, alice *device) {
			for _, mixed := range []signer{
				{ed: alice.ed, ml: newSigner("mallory").ml},
				{ed: newSigner("mallory").ed, ml: alice.ml},
			} {
				r := bob.craft(alice.signer, bob.list.Frontier(), nil, trash(1, 7))
				bob.refuse("one key of two", signed(t, &mixed, bob.list.Project(), r), policy.ErrBadSignature)
			}
		},
		"two contradictory decisions at once": func(t *testing.T, bob, alice *device) {
			a := alice.craft(alice.signer, alice.list.Frontier(), nil, trash(1, 7))
			b := a
			b.Kind = policy.Keep
			b = signed(t, alice.signer, bob.list.Project(), b)
			bob.put(a, b)
			bob.holds("bob", a, b)
		},
		"the same content signed twice": func(t *testing.T, bob, alice *device) {
			f := alice.list.Frontier()
			a, b := alice.craft(alice.signer, f, nil, trash(1, 7)), alice.craft(alice.signer, f, nil, trash(1, 7))
			bob.put(a, b) // ML-DSA draws: two signatures, so two records, both counted.
			bob.holds("bob", a, b)
		},
		"a kind of a later version": func(t *testing.T, bob, alice *device) {
			f := alice.list.Frontier()
			later := alice.craft(alice.signer, f, nil, policy.Record{Kind: 200, Opaque: []byte("what a later version says")})
			next := alice.craft(alice.signer, f, []policy.Record{later}, trash(1, 7))
			bob.put(later, next) // what follows it is not lost.
			bob.holds("bob", later, next)
			bob.refuse("a stranger's", alice.craft(newSigner("nobody"), f, nil, later), policy.ErrUnknownAuthor)
		},
		"one of its member ops unknown": func(t *testing.T, bob, alice *device) {
			one := bob.member(trust.OpAdd, newSigner("w1"), trust.RoleWriter)
			two := alice.member(trust.OpAdd, newSigner("w2"), trust.RoleWriter)
			r := bob.craft(alice.signer, []policy.Hash{one.Hash(), two.Hash()}, nil, trash(1, 7))
			for _, d := range []*device{bob, alice} { // the known one comes first for one of them, and last for the other.
				d.refuse("half of its frontier", r, policy.ErrWaiting)
			}
			bob.learn(alice)
			bob.put(r)
		},
		"a restoration of what nobody has here": func(t *testing.T, bob, _ *device) {
			for _, of := range []*signer{bob.signer, newSigner("nobody")} { // it says nothing of its gesture's author.
				bob.put(bob.craft(bob.signer, bob.list.Frontier(), nil, policy.Record{
					Kind: policy.Restore, Gesture: policy.Gesture{ID: gest(1), Author: policy.Author(of.Public())},
				}))
			}
		},
		"any total": func(t *testing.T, bob, _ *device) { // nothing depends on it.
			r := trash(1, 7)
			r.Total = math.MaxUint32
			bob.put(bob.craft(bob.signer, bob.list.Frontier(), nil, r))
		},
		"a wrong clock": func(t *testing.T, bob, alice *device) {
			f := alice.list.Frontier()
			first := alice.craft(alice.signer, f, nil, trash(1, 1))
			second := alice.craft(alice.signer, f, []policy.Record{first}, trash(1, 2))
			bob.put(first, second)
			for lamport, r := range map[uint64]policy.Record{2: trash(2, 1), 1: trash(2, 2), 4: trash(2, 3)} {
				parents := []policy.Record{first, second}
				if lamport == 2 {
					parents = nil
				}
				r = alice.craft(alice.signer, f, parents, r)
				r.Lamport = lamport
				bob.refuse(fmt.Sprint("lamport ", lamport), signed(t, alice.signer, bob.list.Project(), r), policy.ErrBadLamport)
			}
			// 1 + the greatest of its parents.
			bob.put(alice.craft(alice.signer, f, []policy.Record{first, second},
				trash(3, 4)))
		},
		"a form no bytes have": func(t *testing.T, bob, _ *device) {
			good := bob.craft(bob.signer, bob.list.Frontier(), nil, trash(1, 1))
			for what, f := range map[string]func(*policy.Record){
				"short signature":        func(r *policy.Record) { r.Sig = r.Sig[1:] },
				"no member op":           func(r *policy.Record) { r.Members = nil },
				"too large":              func(r *policy.Record) { r.Kind, r.Opaque = 9, make([]byte, 8192) },
				"another's gesture":      func(r *policy.Record) { r.Gesture.Author = policy.Author(newSigner("alice").Public()) },
				"a body of a later kind": func(r *policy.Record) { r.Opaque = []byte{1} },
				"a restore with nodes":   func(r *policy.Record) { r.Kind, r.Total = policy.Restore, 0 },
				"a restore with a body": func(r *policy.Record) {
					r.Kind, r.Items, r.Total, r.Opaque = policy.Restore, nil, 0, []byte{1}
				},
				"a restore with a total": func(r *policy.Record) { r.Kind, r.Items = policy.Restore, nil },
				"a later kind's gesture": func(r *policy.Record) { r.Kind, r.Items, r.Total = 4, nil, 0 },
			} {
				r := good
				f(&r)
				bob.refuse(what, r, policy.ErrMalformed)
			}
			bob.put(good)
			full := policy.Record{Kind: 9, Opaque: make([]byte, 8192-headLen-32-sigLen)}
			bob.put(bob.craft(bob.signer, bob.list.Frontier(), nil, full)) // 8192 bytes.
			full.Opaque = append(full.Opaque, 0)
			bob.refuse("8193 bytes", bob.craft(bob.signer, bob.list.Frontier(), nil, full), policy.ErrMalformed)
		},
	} {
		t.Run(name, func(t *testing.T) {
			ds := team(t, "bob", "alice")
			play(t, ds[0], ds[1])
		})
	}
}

// applied checks what Apply stores with r: r, then the records that waited for it.
func (d *device) applied(what string, r policy.Record, waited ...policy.Record) {
	d.t.Helper()
	got, err := d.journal.Apply(r)
	if err != nil || !slices.Equal(hashes(got), hashes(append(waited, r))) || got[0].Hash() != r.Hash() {
		d.t.Errorf("%s: Apply() = %d records, %v, want it and the %d that waited", what, len(got), err, len(waited))
	}
}

// TestFM1c4b1Waiting: a record that comes before its parent, or before its member ops, is stored when they come, once,
// unless two periods have passed.
func TestFM1c4b1Waiting(t *testing.T) {
	ds := team(t, "bob", "alice")
	bob, alice := ds[0], ds[1]
	f := alice.list.Frontier()
	first := alice.craft(alice.signer, f, nil, trash(1, 1))
	second := alice.craft(alice.signer, f, []policy.Record{first}, trash(2, 2))
	third := alice.craft(alice.signer, f, []policy.Record{second}, trash(3, 3))
	bob.refuse("before its parents", third, policy.ErrWaiting)
	bob.refuse("before its parent", second, policy.ErrWaiting)
	bob.refuse("twice is once", second, policy.ErrWaiting)
	bob.holds("nothing enters")
	bob.applied("the first", first, second, third)
	if got, err := bob.journal.Apply(first); got != nil || err != nil {
		t.Errorf("Apply(known) = %d records, %v, want nothing", len(got), err)
	}

	alice.member(trust.OpAdd, newSigner("will"), trust.RoleWriter)
	early := alice.craft(alice.signer, alice.list.Frontier(), []policy.Record{third}, trash(4, 4))
	bob.refuse("before its member op", early, policy.ErrWaiting)
	if got := bob.journal.Retry(); got != nil {
		t.Errorf("Retry() = %d records before the op came", len(got))
	}
	bob.learn(alice)
	if got := bob.journal.Retry(); !slices.Equal(hashes(got), hashes([]policy.Record{early})) {
		t.Errorf("Retry() = %d records, want the one that waited", len(got))
	}
	bob.holds("all four", first, second, third, early)
	alice.member(trust.OpAdd, newSigner("wanda"), trust.RoleWriter)
	again := alice.craft(alice.signer, alice.list.Frontier(), []policy.Record{early}, trash(5, 5))
	bob.refuse("before its member op too", again, policy.ErrWaiting)
	bob.learn(alice)
	bob.applied("it comes again before Retry", again) // and the copy that waited is the same record.
	bob.holds("each once", first, second, third, early, again)

	for _, periods := range []int{2, 1} { // the second time, the clock of the journal is not at its start.
		parent := alice.craft(alice.signer, f, nil, trash(byte(10+periods), 5))
		child := alice.craft(alice.signer, f, []policy.Record{parent}, trash(byte(20+periods), 6))
		bob.refuse("waits", child, policy.ErrWaiting)
		for range periods {
			bob.journal.Tick()
		}
		if periods == 1 {
			bob.applied("after one period", parent, child)
			continue
		}
		bob.applied("after two periods", parent)
		bob.applied("it may come again", child)
	}
	// Its periods run from its first arrival: to come again does not renew them.
	old := alice.craft(alice.signer, f, nil, trash(13, 5))
	twice := alice.craft(alice.signer, f, []policy.Record{old}, trash(23, 6))
	for range 2 {
		bob.refuse("waits", twice, policy.ErrWaiting)
		bob.journal.Tick()
	}
	bob.applied("two periods after its first arrival", old)

	// What waits is judged like the rest once its parent is here.
	parent := alice.craft(alice.signer, f, nil, trash(30, 1))
	bad := alice.craft(alice.signer, f, []policy.Record{parent}, trash(31, 1))
	bad.Lamport++
	bad = signed(t, alice.signer, bob.list.Project(), bad)
	bob.refuse("a wrong clock, not known yet", bad, policy.ErrWaiting)
	bob.applied("its parent alone", parent)
	bob.refuse("a wrong clock", bad, policy.ErrBadLamport)
	forged := alice.craft(alice.signer, f, []policy.Record{bad}, trash(32, 1))
	forged.Sig = bytes.Clone(forged.Sig)
	forged.Sig[9] ^= 1
	bob.refuse("a forged signature never waits for a parent", forged, policy.ErrBadSignature)

	// A record whose frontier removes its author verifies under today's key, and is refused on its own past.
	carol := newSigner("carol")
	bob.member(trust.OpAdd, carol, trust.RoleAdmin)
	alice.learn(bob)
	zed := on(t, newSigner("zed"), bob.list.Project())
	zed.learn(bob)
	zed.member0(bob, trust.OpRemove, carol)
	late := bob.craft(carol, zed.list.Frontier(), nil, trash(33, 1))
	bob.refuse("before the op that removes its author", late, policy.ErrWaiting)
	bob.learn(zed)
	if got := bob.journal.Retry(); got != nil {
		t.Errorf("Retry() = %d records, want none: no key is bound to a removed author", len(got))
	}
	bob.refuse("after it", late, policy.ErrBadSignature)
}

// member0 issues on d's replica a member op of by, which by's own replica does not know.
func (d *device) member0(by *device, k trust.OpKind, on *signer) {
	d.t.Helper()
	if _, err := d.list.IssueWith(by, trust.Op{Kind: k, Subject: on.Public()}); err != nil {
		d.t.Fatal(err)
	}
}

// TestFM1c4b1WaitingBound: 256 records wait, the next one does not; and nobody but a present administrator, by a
// signature that verifies, takes one of these places.
func TestFM1c4b1WaitingBound(t *testing.T) {
	if protocol.MaxParentPendingObjects != 256 {
		t.Fatalf("MaxParentPendingObjects = %d", protocol.MaxParentPendingObjects)
	}
	ds := team(t, "bob", "alice", "gone", "paused")
	bob, alice := ds[0], ds[1]
	will := newSigner("will")
	bob.member(trust.OpAdd, will, trust.RoleWriter)
	bob.member(trust.OpRemove, ds[2].signer, 0)
	bob.member(trust.OpSuspend, ds[3].signer, 0)
	alice.learn(bob)
	f := alice.list.Frontier()
	parent := alice.craft(alice.signer, f, nil, trash(1, 1))
	alice.member(trust.OpAdd, newSigner("xavier"), trust.RoleWriter)
	unknown := alice.list.Frontier()
	// What waited and is refused leaves its place at once.
	first := alice.craft(alice.signer, f, nil, trash(3, 3))
	bad := alice.craft(alice.signer, f, []policy.Record{first}, trash(3, 4))
	bad.Lamport++
	bob.refuse("waits for the first", signed(t, alice.signer, bob.list.Project(), bad), policy.ErrWaiting)
	bob.applied("the first alone", first)
	flood := func(s *signer, members []policy.Hash, parents ...policy.Record) (out []policy.Record) {
		for i := range 256 {
			out = append(out, bob.craft(s, members, parents, trash(byte(i), byte(i))))
		}
		return out
	}
	forger := *alice.signer
	forger.ml = newSigner("mallory").ml
	for what, rs := range map[string][]policy.Record{
		"stranger": flood(newSigner("nobody"), unknown), "writer": flood(will, unknown), "forger": flood(&forger, unknown),
		"removed": flood(ds[2].signer, unknown), "suspended": flood(ds[3].signer, unknown),
		"suspended, its member ops known": flood(ds[3].signer, f, parent),
	} {
		for _, r := range rs {
			bob.refuse(what, r, policy.ErrWaiting)
		}
	}
	waits := append(flood(alice.signer, f, parent), alice.craft(alice.signer, f, []policy.Record{parent}, trash(2, 200)))
	bob.refuse("waits", waits[0], policy.ErrWaiting)
	for _, r := range waits { // the first one again: it holds one place.
		bob.refuse("waits", r, policy.ErrWaiting)
	}
	bob.applied("the parent", parent, waits[:256]...)
}

// kinds is one record of each kind, before craft fills the rest.
func kinds(i byte) []policy.Record {
	return []policy.Record{
		trash(i, i),
		{Kind: policy.Keep, Gesture: policy.Gesture{ID: gest(i)}, Items: items(i)},
		{Kind: policy.Restore, Gesture: policy.Gesture{ID: gest(i), Author: policy.Author(newSigner("bob").Public())}},
		{Kind: 200},
	}
}

// chain is n records of s, of every kind in turn, each after the one before, the first after parents.
func (d *device) chain(s *signer, n int, parents ...policy.Record) []policy.Record {
	out, f := make([]policy.Record, 0, n), d.list.Frontier()
	for i := range n {
		out = append(out, d.craft(s, f, parents, kinds(byte(i))[i%4]))
		parents = out[i:]
	}
	return out
}

// TestFM1c4b1AuthorCap: the 1024th record of a chain is stored and the 1025th refused, each kind counting like any
// other, by the records of its author in its own past and not in order of arrival, so that two devices never keep
// different parts of one author's records.
func TestFM1c4b1AuthorCap(t *testing.T) {
	ds := team(t, "bob", "alice")
	bob, alice, f := ds[0], ds[1], ds[0].list.Frontier()
	all := bob.chain(bob.signer, 1023)
	bob.put(all...)
	last := bob.craft(bob.signer, f, all[1022:], trash(1, 1))
	bob.put(last)
	for _, r := range kinds(2) {
		past := bob.craft(bob.signer, f, []policy.Record{last}, r)
		bob.refuse(fmt.Sprint("the 1025th, of kind ", r.Kind), past, policy.ErrSpent)
	}
	fork := bob.craft(bob.signer, f, all[1021:1022], trash(1, 3)) // a second 1023rd, which every device stores.
	bob.put(fork)
	join := alice.craft(alice.signer, f, []policy.Record{last, fork}, trash(1, 4))
	bob.put(join) // another author's past does not count against it.
	bob.refuse("through another's", bob.craft(bob.signer, f, []policy.Record{join}, trash(1, 5)), policy.ErrSpent)
}

// faults is what can be wrong in a record, in the order of §4.4 in which the admission answers.
var faults = []struct {
	name string
	want error
}{
	{"an unknown member op", policy.ErrWaiting},
	{"an unknown author", policy.ErrUnknownAuthor},
	{"a forged signature", policy.ErrBadSignature},
	{"an unknown parent", policy.ErrWaiting},
	{"a wrong clock", policy.ErrBadLamport},
	{"an author who has spent all", policy.ErrSpent},
}

// faulty is a record of d with the faults of is, last being the 1024th of its chain; false if no record has them all.
func (d *device) faulty(last policy.Record, is ...int) (policy.Record, bool) {
	s, has := d.signer, func(i int) bool { return slices.Contains(is, i) }
	if has(1) && has(5) {
		return policy.Record{}, false
	}
	if has(1) {
		s = newSigner("nobody")
	}
	var parents []policy.Record
	if has(5) {
		parents = []policy.Record{last}
	}
	r := d.craft(s, d.list.Frontier(), parents, trash(1, 1))
	if has(0) {
		r.Members = sortedHashes(append(r.Members, policy.Hash{1}))
	}
	if has(3) {
		r.Prev = sortedHashes(append(r.Prev, policy.Hash{1}))
	}
	if has(4) {
		r.Lamport++
	}
	r = signed(d.t, s, d.list.Project(), r)
	if has(2) {
		r.Sig = bytes.Clone(r.Sig)
		r.Sig[9] ^= 1
	}
	return r, true
}

// TestFM1c4b1Sealed: the 8192nd record enters, and nothing after it. Of two faults the first in order answers, and the
// seal last, so that every device gives the same answer, sealed or not.
func TestFM1c4b1Sealed(t *testing.T) {
	if protocol.MaxDecisions != 8192 || protocol.MaxDecisionsPerAuthor != 1024 {
		t.Fatalf("MaxDecisions = %d, MaxDecisionsPerAuthor = %d", protocol.MaxDecisions, protocol.MaxDecisionsPerAuthor)
	}
	ds := team(t, "bob", "a1", "a2", "a3", "a4", "a5", "a6", "a7")
	bob := ds[0]
	chains := make([][]policy.Record, len(ds))
	var wg sync.WaitGroup
	for i, d := range ds {
		wg.Go(func() { chains[i] = bob.chain(d.signer, 1024) })
	}
	wg.Wait()
	all := slices.Concat(chains...)
	bob.put(all[:8191]...)
	for i := range faults {
		for j := i; j < len(faults); j++ {
			if r, ok := bob.faulty(all[1023], i, j); ok {
				bob.refuse(faults[i].name+", then "+faults[j].name, r, faults[i].want)
			}
		}
	}
	waits := bob.craft(bob.signer, bob.list.Frontier(), all[8191:], trash(1, 1))
	bob.refuse("waits for the last", waits, policy.ErrWaiting)
	bob.applied("the 8192nd", all[8191]) // and the one that waited for it finds no room.
	bob.refuse("the 8193rd", waits, policy.ErrSealed)
	for i, f := range faults {
		r, _ := bob.faulty(all[1023], i)
		bob.refuse("sealed, "+f.name, r, f.want)
	}
	if got, err := bob.journal.Apply(all[0]); got != nil || err != nil {
		t.Errorf("Apply(known) = %d records, %v on a sealed journal, want nothing", len(got), err)
	}
	if n := len(bob.journal.Records()); n != 8192 {
		t.Errorf("%d records", n)
	}
}

// TestFM1c4b1Concurrent: records come from several goroutines while the member list changes (run with -race).
func TestFM1c4b1Concurrent(t *testing.T) {
	ds := team(t, "bob", "alice", "carol")
	bob := ds[0]
	var all []policy.Record
	for _, d := range ds {
		all = append(all, bob.chain(d.signer, 6)...)
	}
	r := on(t, newSigner("zed"), bob.list.Project())
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			for range len(all) {
				for _, x := range all {
					_, _ = r.journal.Apply(x)
				}
			}
		})
	}
	wg.Go(func() {
		for _, op := range bob.list.Since(nil) {
			_ = r.list.Apply(op)
			r.journal.Retry()
			r.journal.Tick()
		}
	})
	wg.Wait()
	for _, x := range all { // parents first: nothing is left to wait for.
		if _, err := r.journal.Apply(x); err != nil {
			t.Error(err)
		}
	}
	r.holds("in the end", all...)
}

// BenchmarkFM1c4b1Apply is the admission of one record by a journal of 1,023 decisions of the same author.
func BenchmarkFM1c4b1Apply(b *testing.B) {
	bob := found(b, "bob")
	all := bob.chain(bob.signer, 1023)
	bob.put(all...)
	for b.Loop() {
		b.StopTimer()
		r := bob.craft(bob.signer, bob.list.Frontier(), all[1021:1022], trash(1, 1))
		b.StartTimer()
		if _, err := bob.journal.Apply(r); err != nil {
			b.Fatal(err)
		}
	}
}
