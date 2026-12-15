package app

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
	"github.com/oioio-space/inkwell/internal/trust"
	ptrust "github.com/oioio-space/inkwell/protocol/trust"
)

// PQ1d2c2a (docs/plans/2026-12-07-pq1d2c-switch.md, « PQ1d2c2a — specification »): every writer of the application
// produces version 3 ops and version 2 attestations, composite-signed, on a hybrid list. Tests that compile today and
// fail on an assertion until the writers are switched (creation, take-over, attestation, end to end), and tests that
// hold today and must keep holding (the issue paths already shaped by the list kind in PQ1d2a).

// requireV3 fails unless op is a version 3 op signed composite, as every op a hybrid list stores is (§4.11.1).
func requireV3(t testing.TB, what string, op trust.Op) {
	t.Helper()
	if op.Version != 3 || op.Sigalg != 2 || len(op.CompositeSig) == 0 {
		t.Errorf("%s: version %d, sigalg %d, %d composite bytes; want version 3, sigalg 2 and a composite signature",
			what, op.Version, op.Sigalg, len(op.CompositeSig))
	}
}

// addOp is the template that admits dev to a hybrid list: its Add carries the device's own ML-DSA key.
func addOp(dev *identity.Device, r trust.Role, name string) trust.Op {
	return trust.Op{Kind: trust.OpAdd, Subject: dev.Public(), Role: r, Name: name, Key: dev.MLDSAPublicKey()}
}

// replayHybrid applies the stored ops of l, as bytes only, to a fresh hybrid list: every signature is verified.
func replayHybrid(t testing.TB, l *trust.List) {
	t.Helper()
	r := trust.NewV3(l.Project())
	var ops []trust.Op
	for _, o := range l.Since(nil) {
		d, err := trust.Decode(trust.Encode(o))
		if err != nil {
			t.Fatalf("op %v does not round-trip: %v", o.Hash(), err)
		}
		ops = append(ops, d)
	}
	if _, err := r.ApplyAll(ops); err != nil || r.Len() != l.Len() {
		t.Fatalf("a replica applying the stored ops holds %d of %d, err %v", r.Len(), l.Len(), err)
	}
}

// hybridMember puts dev on net, wired to l with signer as its signing key (dev itself, or a classical view of it).
func hybridMember(t *testing.T, net *memnet.Network, dev *identity.Device, signer trust.CompositeSigner, l *trust.List) *member {
	t.Helper()
	id := p2p.IDFromKey(dev.Public())
	m := &member{dev: dev, id: id, list: l, adm: NewMembership(l)}
	m.node = &dropNode{Node: net.Join(id), net: net, drops: make(chan transport.PeerID, 8)}
	m.w = Wire(t.Context(), m.node, signer, l, m.adm, WiringOptions{})
	t.Cleanup(func() { _ = m.w.Close() })
	return m
}

func hybridList(t testing.TB, admin *identity.Device) *trust.List {
	t.Helper()
	g, id, err := ptrust.GenesisV3(admin, "book", "")
	if err != nil {
		t.Fatal(err)
	}
	l := trust.NewV3(id)
	if err := l.Apply(g); err != nil {
		t.Fatal(err)
	}
	return l
}

// storedOps returns the ops of the trust directory of the project folder dir, decoded from the bytes on disk.
func storedOps(t testing.TB, dir string) []trust.Op {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, project.PrivateDir, trustDir))
	if err != nil {
		t.Fatal(err)
	}
	var ops []trust.Op
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != opExt {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, project.PrivateDir, trustDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		op, err := trust.Decode(b)
		if err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		ops = append(ops, op)
	}
	return ops
}

// W-1 (creation): the first run of a project writes a version 3 genesis signed composite by the device, carrying its
// ML-DSA key, and makes a hybrid list; opening again writes nothing and gives the same project.
func TestCreateWritesHybridGenesis(t *testing.T) {
	dev := newDevice(t)
	proj, _ := newProjectFolder(t)
	list, st, err := openTrust(proj, dev)
	if err != nil {
		t.Fatalf("openTrust() = %v", err)
	}
	ops, rerr := st.readAll()
	if rerr != nil || len(ops) != 1 {
		t.Fatalf("the store holds %d ops after the creation, err %v; want the genesis only", len(ops), rerr)
	}
	g := ops[0]
	requireV3(t, "genesis", g)
	if g.Kind != trust.OpGenesis || string(g.Key) != string(dev.MLDSAPublicKey()) {
		t.Errorf("genesis kind %v, key of the device %v", g.Kind, string(g.Key) == string(dev.MLDSAPublicKey()))
	}
	if string(list.BoundKey(dev.Public())) != string(dev.MLDSAPublicKey()) {
		t.Error("the creator is not bound to its own ML-DSA key")
	}
	id := list.Project()
	if err := st.close(); err != nil {
		t.Fatal(err)
	}
	list2, st2, err := openTrust(proj, dev)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if again, _ := st2.readAll(); list2.Project() != id || len(again) != 1 {
		t.Errorf("reopen: project %v (was %v), %d stored ops; want the same project and one op", list2.Project(), id, len(again))
	}
	_ = st2.close()
}

// W-3 (the secondary creation writer): the genesis of a take-over is version 3, carrying the device's key.
func TestTakeOverGenesisIsHybrid(t *testing.T) {
	dev := newDevice(t)
	g, err := takeOverGenesis(dev, project.Meta{Title: "Mon livre"})
	if err != nil {
		t.Fatalf("takeOverGenesis() = %v", err)
	}
	requireV3(t, "take-over genesis", g)
	if string(g.Key) != string(dev.MLDSAPublicKey()) {
		t.Error("take-over genesis does not carry the device's key")
	}
}

// W-4 (issue paths): through the wiring of a hybrid list every op kind the application issues, single (IssueWith) and
// batch (IssueBatch), is a version 3 op, composite-signed, with the key of the request on an Add and none otherwise;
// a replica built from the bytes accepts all of them.
func TestHybridWiringIssuesOnlyV3(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		admin, d2, d3, d4 := newDevice(t), newDevice(t), newDevice(t), newDevice(t)
		l := hybridList(t, admin)
		a := hybridMember(t, net, admin, admin, l)
		add := func(d *identity.Device, role trust.Role, key []byte) trust.Op {
			return trust.Op{Kind: trust.OpAdd, Subject: d.Public(), Role: role, Name: "d", Key: key}
		}
		var issued []trust.Op
		for _, d := range []*identity.Device{d2, d3, d4} {
			op, err := a.w.IssueWith(add(d, trust.RoleWriter, d.MLDSAPublicKey()))
			if err != nil {
				t.Fatalf("IssueWith(Add) = %v", err)
			}
			if string(op.Key) != string(d.MLDSAPublicKey()) {
				t.Errorf("the Add of %v does not carry the key of the request", d.Public()[:2])
			}
			issued = append(issued, op)
		}
		for _, tmpl := range []trust.Op{
			{Kind: trust.OpSetRole, Subject: d2.Public(), Role: trust.RoleReader},
			{Kind: trust.OpSuspend, Subject: d3.Public()},
			{Kind: trust.OpResume, Subject: d3.Public()},
		} {
			op, err := a.w.IssueWith(tmpl)
			if err != nil {
				t.Fatalf("IssueWith(%v) = %v", tmpl.Kind, err)
			}
			if op.Key != nil {
				t.Errorf("%v carries a key", tmpl.Kind)
			}
			issued = append(issued, op)
		}
		batch, err := a.w.IssueBatch([]trust.Op{{Kind: trust.OpSuspend, Subject: d2.Public()}, {Kind: trust.OpSuspend, Subject: d4.Public()}})
		if err != nil || len(batch) != 2 {
			t.Fatalf("IssueBatch() = %d ops, %v", len(batch), err)
		}
		if op, err := a.w.IssueWith(trust.Op{Kind: trust.OpRemove, Subject: d4.Public()}); err != nil {
			t.Fatalf("IssueWith(Remove) = %v", err)
		} else {
			issued = append(issued, op)
		}
		for _, op := range slices.Concat(issued, batch) {
			requireV3(t, fmt.Sprintf("issued op of kind %d", op.Kind), op)
		}
		replayHybrid(t, l)
	})
}

// W-6 (attestation): on a hybrid list the heads a writer vouches for are attested in version 2, composite-signed, the
// list verifies it, and it is the attestation the wiring stores and gossips.
func TestHybridWiringAttestsV2(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		admin := newDevice(t)
		l := hybridList(t, admin)
		a := hybridMember(t, net, admin, admin, l)
		heads := []trust.Hash{{1}, {2}}
		if err := a.w.AttestHeads("main", heads); err != nil {
			t.Fatalf("AttestHeads() = %v", err)
		}
		got := a.w.Attestations()
		if len(got) != 1 {
			t.Fatalf("the wiring holds %d attestations, want 1", len(got))
		}
		at := got[0]
		if at.Version != 2 || at.Sigalg != 2 || len(at.CompositeSig) == 0 {
			t.Errorf("attestation: version %d, sigalg %d, %d composite bytes; want version 2, sigalg 2, a composite signature", at.Version, at.Sigalg, len(at.CompositeSig))
		}
		if err := l.Verify(at); err != nil {
			t.Errorf("the hybrid list refuses the attestation the app wrote: %v", err)
		}
	})
}

// W-7 (end to end, real nodes): a project created by the application is hybrid; a joiner is admitted with its own
// ML-DSA key; roles change (single ops and a batch); the writer attests; both peers restart. Every op in each
// project folder, read from the bytes on disk, is version 3 composite-signed; every attestation received is version 2;
// the reloaded lists are hybrid and equal to the live ones.
func TestHybridProjectEndToEnd(t *testing.T) {
	codes := &memCarrier{}
	host, hd := startRuntime(t, codes, false)
	guest, gd := startRuntime(t, codes, false)
	inv, err := host.Session.Invite("writer")
	if err != nil {
		t.Fatal(err)
	}
	if res, err := guest.Session.Join(t.Context(), inv.Text); err != nil || !res.Restart {
		t.Fatalf("Join = %+v, %v", res, err)
	}
	gdev := guest.inv.dev
	if string(host.inv.currentList().BoundKey(gdev.Public())) != string(gdev.MLDSAPublicKey()) {
		t.Fatal("the host's Add does not carry exactly the joiner's ML-DSA key")
	}
	next := restartAfterJoin(t, guest, gd.home, gd.proj)
	expectRepoUp(t, host, next.Node.Local())
	expectRepoUp(t, next, host.Node.Local())
	who := string(next.Node.Local())
	for _, role := range []string{"reader", "writer"} {
		if err := host.Session.SetRole(who, role); err != nil {
			t.Fatalf("SetRole(%s) = %v", role, err)
		}
	}
	if err := host.Session.Suspend(who); err != nil {
		t.Fatalf("Suspend() = %v", err)
	}
	if err := host.Session.Resume(who); err != nil {
		t.Fatalf("Resume() = %v", err)
	}
	if err := host.wiring.AttestHeads("main", []trust.Hash{{1}}); err != nil {
		t.Fatalf("AttestHeads() = %v", err)
	}
	waitUntil(t, "the joiner to hold the host's attestation", func() bool { return len(next.wiring.Attestations()) > 0 })
	for _, rt := range []*Runtime{host, next} {
		for _, a := range rt.wiring.Attestations() {
			if a.Version != 2 || a.Sigalg != 2 {
				t.Errorf("an attestation of version %d, sigalg %d is held; want version 2", a.Version, a.Sigalg)
			}
		}
	}
	live := host.inv.currentList().Len()
	hostFolder, guestFolder := hd.proj.Path(), next.inv.folder
	_ = host.Close()
	_ = next.Close()
	for who, dir := range map[string]string{"host": hostFolder, "joiner": guestFolder} {
		ops := storedOps(t, dir)
		if len(ops) < 5 { // genesis, Add, two SetRole, Suspend, Resume (the host holds all, the joiner what it synced)
			t.Errorf("%s: %d ops on disk, want at least 5", who, len(ops))
		}
		for _, o := range ops {
			requireV3(t, fmt.Sprintf("%s stored op of kind %d", who, o.Kind), o)
		}
	}
	re := startIn(t, hd.home, relaunch(t, hd.proj, hostFolder), false)
	if l := re.inv.currentList(); l.Len() != live {
		t.Errorf("after the restart the host's list holds %d ops, want %d", l.Len(), live)
	}
}

// W-8 (take-over of a history): a take-over archives the old list and replaces it with the new genesis alone (PC1a
// rules N-5, N-7, N-8): the old ops are never applied to the new list. On a folder whose stored history is another
// project's, after the take-over and a reopen: the list holds that one genesis (a new project, not the old one), and
// the archive holds the old ops unchanged.
func TestTakeOverOfAHistoryStartsANewProject(t *testing.T) {
	old := hybridOps(t, 4)
	proj := storedProject(t, old)
	dev := newDevice(t)
	list, st, err := openTrust(proj, dev)
	if err != nil {
		t.Fatalf("openTrust(a stored history) = %v", err)
	}
	oldID := list.Project()
	g, err := takeOverGenesis(dev, proj.Meta())
	if err != nil {
		t.Fatalf("takeOverGenesis() = %v", err)
	}
	if err := finishTakeOver(st, g, time.Now(), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("finishTakeOver() = %v", err)
	}
	if err := st.close(); err != nil {
		t.Fatal(err)
	}
	next, st2, err := openTrust(proj, dev)
	if err != nil {
		t.Fatalf("reopen after the take-over: %v", err)
	}
	defer func() { _ = st2.close() }()
	if next.Len() != 1 || next.Project() == oldID || next.Project() != trust.ProjectID(g.Hash()) {
		t.Errorf("after the take-over: %d ops, new project %v; want a list of the one new genesis", next.Len(), next.Project() != oldID)
	}
	requireV3(t, "take-over genesis on disk", g)
	archived, err := os.ReadDir(filepath.Join(proj.Path(), project.PrivateDir, archiveDir))
	if err != nil || len(archived) != 1 {
		t.Fatalf("archive folders: %d, %v; want 1", len(archived), err)
	}
	kept, err := os.ReadDir(filepath.Join(proj.Path(), project.PrivateDir, archiveDir, archived[0].Name()))
	nOps := 0
	for _, e := range kept {
		if filepath.Ext(e.Name()) == opExt {
			nOps++
		}
	}
	if err != nil || nOps != len(old) {
		t.Errorf("the archive holds %d op files, %v; want the %d old ops", nOps, err, len(old))
	}
}
