// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"context"
	"errors"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// PQ1d2c1 specification (docs/plans/2026-12-07-pq1d2c-switch.md, PQ1d2c1), executable and red until it is built.
//
// The independence the plan counts on does not hold for a bare op: a hybrid op is verified under the key bound to its
// author in its causal past (§4.11.3 K-1), which the integration of its parents decides. The boundary is therefore two
// functions, both new, neither used by peer ingress:
//
//   - VerifyAll(ctx, project, checks): the pool. Each check is one op and the key to verify it under; the result is
//     index-aligned, nil only for a check that was verified and passed, at most GOMAXPROCS verifications at a time,
//     every check verified exactly once, whatever the scheduling. A check not verified because ctx ended carries
//     ctx's error: no false success, and an error already found is never replaced by it.
//   - (*List).LoadAll(ctx, ops): the open path's loader for ops read from the own store, parents first (what buildList
//     sorts). It integrates them in order as [List.ApplyAll] does, structure, Lamport and K-1/K-2 included, but defers
//     each signature to VerifyAll over the bound key the integration found. It returns nil when ApplyAll would
//     have stored every op with no error, and otherwise a *LoadError for the failing op of lowest index, structural or
//     signature, the very first error of the sequential loop. After an error the list is to be dropped.
//
// Peer ingress keeps [List.ApplyAll] and [Sync.OnMessage] unchanged: one op at a time, verified before it is stored or
// waits, a refused op not blocking the others.

// verifyOne is the seam through which the pool verifies one check: verifyV3 in production.
// (The implementation declares `var verifyOne = verifyV3` and the pool calls nothing else.)

// failedAt returns the index of the first error of the sequential reference (a fresh hybrid list, one [List.Apply]
// per op, as the open path does today through ApplyAll) and that error; -1, nil when every op applies.
func failedAt(id ProjectID, ops []Op) (int, error) {
	l := NewV3(id)
	for i, o := range ops {
		if err := l.Apply(o); err != nil {
			return i, err
		}
	}
	return -1, nil
}

// sentinels are the verdicts a stored op can get; two errors are the same verdict when they agree on all of them.
var sentinels = []error{ErrBadSignature, ErrWrongProject, ErrBadLamport, ErrUnknownAuthor, ErrUnbound, ErrKeyConflict, ErrMalformed, ErrTooManyOps}

func sameVerdict(a, b error) bool {
	for _, s := range sentinels {
		if errors.Is(a, s) != errors.Is(b, s) {
			return false
		}
	}
	return true
}

func tampered(o Op) Op {
	o.CompositeSig = bytes.Clone(o.CompositeSig)
	o.CompositeSig[len(o.CompositeSig)/2] ^= 1
	return o
}

// chainV3 is a hybrid list's ops, genesis first, in causal order: its admin devs[0] admits and removes devs[1:] n-1
// times, each op on the whole frontier (a chain, so Lamport equals the index).
func chainV3(t failer, devs []*pqDevice, n int) (ops []Op, id ProjectID) {
	src := projectV3(t, devs[0])
	in := make([]bool, len(devs))
	for i := 1; src.Len() < n; i++ {
		j := 1 + i%(len(devs)-1)
		k, r, key := OpAdd, RoleWriter, devs[j].mlPub()
		if in[j] {
			k, r, key = OpRemove, 0, nil
		}
		in[j] = !in[j]
		applyV3(t, src, craftV3(t, src, devs[0], nil, k, devs[j].pub(), r, key, src.Frontier()))
	}
	return src.Since(nil), src.Project()
}

func fourDevices(t testing.TB) []*pqDevice {
	return []*pqDevice{newPQ(t, 1), newPQ(t, 2), newPQ(t, 3), newPQ(t, 4)}
}

// Spec PQ1d2c1 P-1: on generated hybrid lists with 0..4 bad signatures and 0..3 structural faults (wrong Lamport,
// unknown parent, non-admin author) at random positions, LoadAll agrees with the
// sequential loop: nil exactly when it has no error, and otherwise an error of the same verdict at the same, lowest,
// index; with no error, the same ops, frontier and bound keys.
func TestLoadAllRapidParity(t *testing.T) {
	devs := fourDevices(t)
	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(2, 24).Draw(rt, "ops")
		ops, id := chainV3(rt, devs, n)
		// Structural faults, all validly signed so that only the structure refuses them, mixed with bad signatures: a
		// wrong Lamport, a parent that is not stored, an author that is not an admin (a role violation).
		for _, f := range rapid.SliceOfN(rapid.Custom(func(rt *rapid.T) [2]int {
			return [2]int{rapid.IntRange(1, n-1).Draw(rt, "fault-at"), rapid.IntRange(0, 2).Draw(rt, "fault-kind")}
		}), 0, 3).Draw(rt, "faults") {
			o, author := ops[f[0]], devs[0]
			switch f[1] {
			case 0:
				o.Lamport += 3
			case 1:
				o.Prev = []Hash{{1, 2, 3}}
			case 2:
				author = devs[1]
			}
			signV3(rt, &o, author, author.ml, id)
			ops[f[0]] = o
		}
		bad := rapid.SliceOfN(rapid.IntRange(0, n-1), 0, 4).Draw(rt, "bad")
		for _, i := range bad {
			ops[i] = tampered(ops[i])
		}
		at, want := failedAt(id, ops)
		l := NewV3(id)
		err := l.LoadAll(context.Background(), slices.Clone(ops))
		if (at < 0) != (err == nil) {
			rt.Fatalf("LoadAll() = %v, sequential error %v at %d", err, want, at)
		}
		if at < 0 {
			ref := NewV3(id)
			if _, err := ref.ApplyAll(ops); err != nil {
				rt.Fatalf("reference ApplyAll() = %v", err)
			}
			if !slices.Equal(hashesOf(l.Since(nil)), hashesOf(ref.Since(nil))) || !slices.Equal(l.Frontier(), ref.Frontier()) {
				rt.Fatal("LoadAll stored other ops or another frontier than ApplyAll")
			}
			for _, d := range devs {
				if !bytes.Equal(l.BoundKey(d.pub()), ref.BoundKey(d.pub())) {
					rt.Fatalf("bound key of %x differs", d.pub()[:4])
				}
			}
			return
		}
		var le *LoadError
		if !errors.As(err, &le) || le.Index != at || !sameVerdict(err, want) {
			rt.Fatalf("LoadAll() = %v, want index %d and the verdict of %v", err, at, want)
		}
	})
}

func hashesOf(ops []Op) []Hash {
	hs := make([]Hash, len(ops))
	for i, o := range ops {
		hs[i] = o.Hash()
	}
	return hs
}

// Spec PQ1d2c1 P-2 (deterministic first error): with three bad signatures, the error is the lowest index however the
// workers finish; here the lowest index is the slowest to verify, so any « first to finish » rule picks another.
func TestLoadAllFirstErrorIsLowestIndex(t *testing.T) {
	ops, id := chainV3(t, fourDevices(t), 30)
	for _, i := range []int{20, 7, 25} {
		ops[i] = tampered(ops[i])
	}
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(4))
	old := verifyOne
	defer func() { verifyOne = old }()
	verifyOne = func(o Op, p ProjectID, bound []byte) error {
		time.Sleep(time.Duration(30-o.Lamport) * 200 * time.Microsecond) // lower indexes finish last
		return verifyV3(o, p, bound)
	}
	for range 20 {
		var le *LoadError
		err := NewV3(id).LoadAll(context.Background(), slices.Clone(ops))
		if !errors.As(err, &le) || le.Index != 7 || !errors.Is(err, ErrBadSignature) {
			t.Fatalf("LoadAll() = %v, want ErrBadSignature at index 7", err)
		}
	}
}

// Spec PQ1d2c1 P-3 (structure stays in order): the lowest index wins between a structural refusal and a bad signature,
// whichever kind it is, because structure runs in order and only the signature is deferred.
func TestLoadAllStructureAndSignatureInIndexOrder(t *testing.T) {
	devs := fourDevices(t)
	ops, id := chainV3(t, devs, 12)
	badLamport := func(o Op) Op {
		o.Lamport += 5
		signV3(t, &o, devs[0], devs[0].ml, id) // a valid signature on a wrong Lamport
		return o
	}
	// A structural fault whose parent is stored (the genesis): refused for its Lamport alone, after the bad signature.
	lateStructure := func(o []Op) []Op {
		late := Op{Kind: OpAdd, Subject: devs[1].pub(), Role: RoleWriter, Key: devs[1].mlPub(), Name: "dev", Prev: []Hash{o[0].Hash()}, Lamport: 9}
		signV3(t, &late, devs[0], devs[0].ml, id)
		return append(o, late)
	}
	cases := []struct {
		name  string
		edit  func([]Op) []Op
		index int
		is    error
	}{
		{"structure first", func(o []Op) []Op { o[3] = badLamport(o[3]); o[9] = tampered(o[9]); return o }, 3, ErrBadLamport},
		{"signature first", func(o []Op) []Op { o[3] = tampered(o[3]); return o }, 3, ErrBadSignature},
		{"signature before a later structure", func(o []Op) []Op { o[4] = tampered(o[4]); return lateStructure(o) }, 4, ErrBadSignature},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ops := c.edit(slices.Clone(ops))
			at, want := failedAt(id, ops)
			var le *LoadError
			err := NewV3(id).LoadAll(context.Background(), ops)
			if !errors.As(err, &le) || le.Index != c.index || !errors.Is(err, c.is) || at != c.index || !sameVerdict(err, want) {
				t.Fatalf("LoadAll() = %v, want %v at %d (sequential: %v at %d)", err, c.is, c.index, want, at)
			}
		})
	}
}

// Spec PQ1d2c1 P-4 (cancellation): a cancelled context never yields success, before or during the load.
func TestLoadAllCancelledNeverSucceeds(t *testing.T) {
	ops, id := chainV3(t, fourDevices(t), 16)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := NewV3(id).LoadAll(ctx, slices.Clone(ops)); !errors.Is(err, context.Canceled) {
		t.Fatalf("LoadAll(cancelled) = %v, want context.Canceled", err)
	}
	old := verifyOne
	defer func() { verifyOne = old }()
	ctx, cancel = context.WithCancel(context.Background())
	var calls atomic.Int32
	verifyOne = func(o Op, p ProjectID, bound []byte) error {
		if calls.Add(1) == 3 {
			cancel()
		}
		return verifyV3(o, p, bound)
	}
	if err := NewV3(id).LoadAll(ctx, slices.Clone(ops)); err == nil {
		t.Fatal("LoadAll(cancelled during the pool) = nil: a false success on unverified ops")
	}
}

// pool helpers: n checks whose Lamport is their index, for a stubbed verifyOne.
func stubChecks(n int) []Check {
	cs := make([]Check, n)
	for i := range cs {
		cs[i] = Check{Op: Op{Version: opV3Version, Lamport: uint64(i)}, Bound: []byte{1}}
	}
	return cs
}

// Spec PQ1d2c1 P-5 (the pool verifies every check exactly once, index-aligned, whatever the finishing order).
func TestVerifyAllVerifiesEachCheckOnceAndAligned(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(4))
	old := verifyOne
	defer func() { verifyOne = old }()
	const n = 200
	var count [n]atomic.Int32
	failures := map[int]error{5: errors.New("five"), 20: errors.New("twenty"), n - 1: errors.New("last")}
	verifyOne = func(o Op, _ ProjectID, _ []byte) error {
		count[o.Lamport].Add(1)
		time.Sleep(time.Duration(n-o.Lamport) * 5 * time.Microsecond) // later indexes finish first
		return failures[int(o.Lamport)]
	}
	got := VerifyAll(context.Background(), ProjectID{}, stubChecks(n))
	if len(got) != n {
		t.Fatalf("VerifyAll returned %d results for %d checks", len(got), n)
	}
	for i := range n {
		if c := count[i].Load(); c != 1 {
			t.Fatalf("check %d verified %d times, want once", i, c)
		}
		if !errors.Is(got[i], failures[i]) {
			t.Fatalf("result %d = %v, want %v", i, got[i], failures[i])
		}
	}
}

// Spec PQ1d2c1 P-6 (bounded workers): never more than GOMAXPROCS verifications at once, and really parallel.
func TestVerifyAllBoundsItsWorkers(t *testing.T) {
	for _, procs := range []int{1, 3} {
		t.Run("procs="+string(rune('0'+procs)), func(t *testing.T) {
			defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(procs))
			old := verifyOne
			defer func() { verifyOne = old }()
			var live, peak atomic.Int32
			verifyOne = func(Op, ProjectID, []byte) error {
				n := live.Add(1)
				for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
				}
				time.Sleep(2 * time.Millisecond)
				live.Add(-1)
				return nil
			}
			if got := VerifyAll(context.Background(), ProjectID{}, stubChecks(64)); slices.ContainsFunc(got, func(e error) bool { return e != nil }) {
				t.Fatalf("VerifyAll() = %v, want all verified", got)
			}
			if p := int(peak.Load()); p > procs || (procs > 1 && p < 2) {
				t.Fatalf("peak of %d verifications at once with GOMAXPROCS %d", p, procs)
			}
		})
	}
}

// Spec PQ1d2c1 P-7: VerifyAll agrees with VerifyV3 check by check on real signatures, tampered ones included.
func TestVerifyAllRapidParity(t *testing.T) {
	devs := fourDevices(t)
	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(2, 20).Draw(rt, "ops")
		ops, id := chainV3(rt, devs, n)
		cs := make([]Check, n)
		for i, o := range ops {
			cs[i] = Check{Op: o, Bound: devs[0].mlPub()} // the admin authors every op
		}
		for _, i := range rapid.SliceOfN(rapid.IntRange(0, n-1), 0, 4).Draw(rt, "bad") {
			cs[i].Op = tampered(cs[i].Op)
		}
		got := VerifyAll(context.Background(), id, cs)
		for i, c := range cs {
			if want := VerifyV3(c.Op, id, c.Bound); !sameVerdict(got[i], want) || (got[i] == nil) != (want == nil) {
				rt.Fatalf("check %d: VerifyAll %v, VerifyV3 %v", i, got[i], want)
			}
		}
	})
}

// Spec PQ1d2c1 P-8 (cancellation of the pool): a check never verified carries the context's error, never nil; a
// check verified before the cancellation keeps its own verdict, so a pending error is not dropped.
func TestVerifyAllCancellationKeepsFoundErrors(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(2))
	old := verifyOne
	defer func() { verifyOne = old }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errBad := errors.New("bad")
	var mu sync.Mutex
	done := map[int]bool{}
	verifyOne = func(o Op, _ ProjectID, _ []byte) error {
		mu.Lock()
		done[int(o.Lamport)] = true
		if len(done) == 3 {
			cancel()
		}
		mu.Unlock()
		return errBad // every verification that runs fails
	}
	got := VerifyAll(ctx, ProjectID{}, stubChecks(40))
	for i, e := range got {
		switch {
		case done[i] && !errors.Is(e, errBad):
			t.Errorf("check %d was verified and failed, result %v: the error was dropped", i, e)
		case !done[i] && !errors.Is(e, context.Canceled):
			t.Errorf("check %d was never verified, result %v, want context.Canceled (nil would be a false success)", i, e)
		}
	}
	if len(done) >= 40 {
		t.Fatal("the cancellation stopped nothing")
	}
}

// Spec PQ1d2c1 P-9 (peer ingress is unchanged): a message of [good, bad signature, good] through Sync stores the two
// good ops and not the bad one, relays only the good ones, and the bad op is never stored before it is verified. An
// atomic « all or nothing » load (LoadAll) behind OnMessage would store none or stop at the bad one.
func TestSyncIngressVerifiesPerOpBeforeStoring(t *testing.T) {
	devs := []*pqDevice{newPQ(t, 1), newPQ(t, 2), newPQ(t, 3), newPQ(t, 4)}
	src := projectV3(t, devs[0])
	g := src.Since(nil)[0]
	add := func(d *pqDevice) Op {
		return craftV3(t, src, devs[0], nil, OpAdd, d.pub(), RoleWriter, d.mlPub(), []Hash{g.Hash()})
	}
	good1, bad, good2 := add(devs[1]), tampered(add(devs[3])), add(devs[2])
	snd := NewSync[string](src)
	snd.OnPeerUp("r")
	out := snd.Broadcast(good1, bad, good2)

	r := NewV3(src.Project())
	applyV3(t, r, g)
	rs := NewSync[string](r)
	rs.OnPeerUp("p")
	var relayed [][]byte
	for _, m := range out {
		back, _ := rs.OnMessage("p", m.Data)
		for _, b := range back {
			relayed = append(relayed, b.Data)
		}
	}
	if !r.Has(good1.Hash()) || !r.Has(good2.Hash()) {
		t.Fatalf("a good op was refused because of the bad one: Has = %v, %v", r.Has(good1.Hash()), r.Has(good2.Hash()))
	}
	if r.Has(bad.Hash()) || r.Len() != 3 {
		t.Fatalf("the bad op was stored: Has = %v, %d ops", r.Has(bad.Hash()), r.Len())
	}
	for _, d := range relayed {
		if bytes.Contains(d, Encode(bad)) {
			t.Fatal("the bad op was relayed to the other peers")
		}
	}
}

// Spec PQ1d2c1 P-10: an op whose parents are unknown (so it would wait) is verified before it may wait: a bad
// signature takes no slot of the buffer, a good one does.
func TestSyncIngressVerifiesBeforeWaiting(t *testing.T) {
	devs := []*pqDevice{newPQ(t, 1), newPQ(t, 2)}
	src := projectV3(t, devs[0])
	g := src.Since(nil)[0]
	first := craftV3(t, src, devs[0], nil, OpAdd, devs[1].pub(), RoleWriter, devs[1].mlPub(), []Hash{g.Hash()})
	applyV3(t, src, first)
	child := craftV3(t, src, devs[0], nil, OpSetRole, devs[1].pub(), RoleReader, nil, []Hash{first.Hash()})

	r := NewV3(src.Project())
	applyV3(t, r, g) // r lacks first: child would wait
	if err := r.Apply(tampered(child)); err == nil || len(r.pending) != 0 {
		t.Fatalf("Apply(bad op with unknown parent) = %v with %d waiting: stored before verified", err, len(r.pending))
	}
	if err := r.Apply(child); err != nil || len(r.pending) != 1 {
		t.Fatalf("Apply(good op with unknown parent) = %v with %d waiting, want it to wait", err, len(r.pending))
	}
}
