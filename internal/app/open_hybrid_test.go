package app

import (
	"cmp"
	"errors"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
	"github.com/oioio-space/inkwell/internal/trust"
	ptrust "github.com/oioio-space/inkwell/protocol/trust"
)

// PQ1d2c1 (docs/plans/2026-12-07-pq1d2c-switch.md): the open path may verify the stored signatures in a bounded pool
// (ptrust.List.LoadAll), but it refuses what it refuses today and peer ingress stays per op. The tests below hold on
// today's code and must hold after it; the red ones are in protocol/trust (verify_parallel_test.go).

func benchDevice(tb testing.TB) *identity.Device {
	tb.Helper()
	root, err := os.OpenRoot(tb.TempDir())
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = root.Close() })
	dev, err := identity.LoadOrCreate(root)
	if err != nil {
		tb.Fatal(err)
	}
	return dev
}

// classicalOps is hybridOps for a classical (version 1) list: today's open, the reference PERF-START must not lose to.
func classicalOps(tb testing.TB, n int) []trust.Op {
	tb.Helper()
	admin := benchDevice(tb)
	g, id := trust.Genesis(admin, "Mon livre", "")
	l := trust.New(id)
	if err := l.Apply(g); err != nil {
		tb.Fatal(err)
	}
	others := make([]*identity.Device, 8)
	in := make([]bool, len(others))
	for i := range others {
		others[i] = benchDevice(tb)
	}
	for i := 0; l.Len() < n; i++ {
		j := i % len(others)
		kind, role := trust.OpAdd, trust.RoleWriter
		if in[j] {
			kind, role = trust.OpRemove, 0
		}
		in[j] = !in[j]
		if _, err := l.Issue(admin, kind, others[j].Public(), role, "device"); err != nil {
			tb.Fatalf("op %d: %v", l.Len(), err)
		}
	}
	return l.Since(nil)
}

// hybridOps returns the ops, genesis first, of a hybrid list of n ops that a fresh device administers: it admits and
// removes eight other devices in turn, each op on the whole frontier.
func hybridOps(tb testing.TB, n int) []trust.Op {
	tb.Helper()
	newDev := func() *identity.Device { return benchDevice(tb) }
	admin := newDev()
	g, id, err := ptrust.GenesisV3(admin, "Mon livre", "")
	if err != nil {
		tb.Fatal(err)
	}
	l := trust.NewV3(id)
	if err := l.Apply(g); err != nil {
		tb.Fatal(err)
	}
	others := make([]*identity.Device, 8)
	in := make([]bool, len(others))
	for i := range others {
		others[i] = newDev()
	}
	for i := 0; l.Len() < n; i++ {
		j := i % len(others)
		tmpl := trust.Op{Kind: trust.OpAdd, Subject: others[j].Public(), Role: trust.RoleWriter, Name: "device", Key: others[j].MLDSAPublicKey()}
		if in[j] {
			tmpl = trust.Op{Kind: trust.OpRemove, Subject: others[j].Public()}
		}
		in[j] = !in[j]
		if _, err := l.IssueWith(admin, tmpl); err != nil {
			tb.Fatalf("op %d: %v", l.Len(), err)
		}
	}
	return l.Since(nil)
}

// storedProject makes a project whose trust store holds exactly ops.
func storedProject(tb testing.TB, ops []trust.Op) *project.Project {
	tb.Helper()
	base, err := os.OpenRoot(tb.TempDir())
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = base.Close() })
	p, err := project.Create(base, "Mon livre", "")
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = p.Close() })
	parent, err := p.OpenDir(".")
	if err != nil {
		tb.Fatal(err)
	}
	root, err := p.OpenDir(trustDir)
	if err != nil {
		tb.Fatal(err)
	}
	st := &opStore{parent: parent, root: root}
	for _, o := range ops {
		if err := st.save(o); err != nil {
			tb.Fatal(err)
		}
	}
	if err := st.close(); err != nil {
		tb.Fatal(err)
	}
	return p
}

// PQ1d2c1 O-1: opening a project whose store holds a hybrid op with a bad signature is refused, wherever the op is
// in the list, with the error today's open gives (trust.ErrBadSignature, wrapped as « applying stored trust ops »),
// the same on every attempt: the verdict does not depend on the scheduling of any verification.
func TestOpenHybridRejectsBadStoredSignature(t *testing.T) {
	ops := hybridOps(t, 12)
	dev := newDevice(t)
	for name, at := range map[string]int{"leaf": len(ops) - 1, "middle": 5} {
		t.Run(name, func(t *testing.T) {
			bad := slices.Clone(ops)
			sig := slices.Clone(bad[at].CompositeSig)
			sig[len(sig)/2] ^= 1
			bad[at].CompositeSig = sig
			p := storedProject(t, bad)
			for range 5 {
				_, st, err := openTrust(p, dev)
				if err == nil {
					_ = st.close()
					t.Fatal("openTrust accepted a stored op with a bad signature")
				}
				if !errors.Is(err, trust.ErrBadSignature) || !strings.Contains(err.Error(), "applying stored trust ops") {
					t.Fatalf("openTrust() = %v, want « applying stored trust ops » wrapping ErrBadSignature", err)
				}
			}
		})
	}
	list, st, err := openTrust(storedProject(t, ops), dev)
	if err != nil {
		t.Fatalf("openTrust(intact hybrid store) = %v", err)
	}
	t.Cleanup(func() { _ = st.close() })
	if !trust.Hybrid(list) || list.Len() != len(ops) {
		t.Fatalf("intact store: hybrid %v with %d ops, want hybrid with %d", trust.Hybrid(list), list.Len(), len(ops))
	}
}

// PQ1d2c1 O-2: a peer's op is verified before it is stored or saved. A message [bad signature, good] through the
// wiring leaves the bad op out of the list and out of the Save hook, and the good one in both (a refused op does not
// block the others); the open path's atomic loader has no part in ingress.
func TestWiringPeerOpVerifiedBeforeSave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		admin, me := newDevice(t), newDevice(t)
		list := newProject(t, admin)
		if _, err := list.Issue(admin, trust.OpAdd, me.Public(), trust.RoleWriter, "me"); err != nil {
			t.Fatal(err)
		}
		var saved []trust.Op
		a := join(t, net, me, fork(t, list), WiringOptions{Save: func(o trust.Op) error { saved = append(saved, o); return nil }})
		x := join(t, net, admin, list)
		net.Link(a.id, x.id)
		next(t, a.w.Repo()) // PeerUp of the admin: the link is established.

		issue := func(name string) trust.Op {
			o, err := fork(t, list).Issue(admin, trust.OpAdd, newDevice(t).Public(), trust.RoleReader, name)
			if err != nil {
				t.Fatal(err)
			}
			return o
		}
		good, bad := issue("good"), issue("bad")
		bad.Sig[0] ^= 1
		s := trust.NewSync[transport.PeerID](fork(t, list))
		s.OnPeerUp(a.id)
		for _, m := range s.Broadcast(bad, good) {
			if err := x.node.Send(t.Context(), a.id, append([]byte{chanTrust}, m.Data...)); err != nil {
				t.Fatal(err)
			}
		}
		synctest.Wait()

		if !a.list.Has(good.Hash()) || a.list.Has(bad.Hash()) {
			t.Fatalf("list holds good %v, bad %v; want good only", a.list.Has(good.Hash()), a.list.Has(bad.Hash()))
		}
		if !slices.ContainsFunc(saved, func(o trust.Op) bool { return o.Hash() == good.Hash() }) || slices.ContainsFunc(saved, func(o trust.Op) bool { return o.Hash() == bad.Hash() }) {
			t.Fatalf("Save got %d ops: want the good op and never the bad one", len(saved))
		}
	})
}

// BenchmarkOpenHybrid1024 is the cold open of a project whose store holds a full hybrid list of 1024 ops (the bound,
// transport.MaxMemberOps): read, decode, order and integrate every stored op, each signature verified.
//   - Sequential is today's open written out (readAll, then ApplyAll on a fresh list): the baseline, runnable before
//     and after PQ1d2c1, the control that moves with the machine's load.
//   - Open is the application's open (openTrust): the one PQ1d2c1 speeds up.
//   - Classical is the same open of a classical list of 1024 ops: what PERF-START has today and PQ1d2c2's switch
//     must not make slower (ADR 0038, paired comparison).
func BenchmarkOpenHybrid1024(b *testing.B) {
	// Built on first use: the gate runs one sub-benchmark per invocation, in rotated order.
	hybrid := sync.OnceValues(func() ([]trust.Op, *project.Project) {
		ops := hybridOps(b, 1024)
		return ops, storedProject(b, ops)
	})
	b.Run("Sequential", func(b *testing.B) {
		ops, p := hybrid()
		parent, err := p.OpenDir(".")
		if err != nil {
			b.Fatal(err)
		}
		root, err := p.OpenDir(trustDir)
		if err != nil {
			b.Fatal(err)
		}
		st := &opStore{parent: parent, root: root}
		b.Cleanup(func() { _ = st.close() })
		b.ReportAllocs()
		b.ReportMetric(float64(runtime.GOMAXPROCS(0)), "procs")
		for b.Loop() {
			stored, err := st.readAll()
			if err != nil {
				b.Fatal(err)
			}
			i := slices.IndexFunc(stored, func(o trust.Op) bool { return o.Kind == trust.OpGenesis })
			l := trust.NewV3(trust.ProjectID(stored[i].Hash()))
			slices.SortStableFunc(stored, func(x, y trust.Op) int { return cmp.Compare(x.Lamport, y.Lamport) })
			if _, err := l.ApplyAll(stored); err != nil || l.Len() != len(ops) {
				b.Fatalf("ApplyAll: %v, %d of %d ops", err, l.Len(), len(ops))
			}
		}
	})
	open := func(p *project.Project, want int) func(*testing.B) {
		return func(b *testing.B) {
			b.ReportAllocs()
			b.ReportMetric(float64(runtime.GOMAXPROCS(0)), "procs")
			for b.Loop() {
				l, st, err := openTrust(p, nil) // nil signer: the store already has its genesis
				if err != nil || l.Len() != want {
					b.Fatalf("openTrust: %v", err)
				}
				if err := st.close(); err != nil {
					b.Fatal(err)
				}
			}
		}
	}
	b.Run("Open", func(b *testing.B) {
		ops, p := hybrid()
		open(p, len(ops))(b)
	})
	b.Run("Classical", func(b *testing.B) { open(storedProject(b, classicalOps(b, 1024)), 1024)(b) })
}
