package app

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
	"github.com/oioio-space/inkwell/internal/trust"
)

// PQ1d2c2b, « classical removed » (docs/plans/2026-12-07-pq1d2c-switch.md): the application has one member-list format.
// Bytes of the classical formats (op version 1 or 2, attestation version 1) are malformed or of an unknown version,
// from a folder and from a peer, and a refusal changes nothing and falls back to nothing. The fixtures are bytes
// written by the last version that knew the formats (protocol/testdata/legacy): no code of the new version builds them.
// Tests marked (holds) pass on the unchanged tree and pin what the removal must keep.

func legacyBytes(t testing.TB, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "protocol", "testdata", "legacy", rel))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// legacyHistory is a classical list as ops, parents first: its genesis and two Adds.
func legacyHistory(t testing.TB) [][]byte {
	t.Helper()
	var out [][]byte
	for _, n := range []string{"00.op", "01.op", "02.op"} {
		out = append(out, legacyBytes(t, filepath.Join("history", n)))
	}
	return out
}

// writeRaw puts raw op files, as an older version wrote them, in the trust folder of p.
func writeRaw(t testing.TB, p *project.Project, files ...[]byte) {
	t.Helper()
	for i, b := range files {
		name := filepath.Join(p.Path(), project.PrivateDir, trustDir, "legacy-"+string(rune('a'+i))+opExt)
		if err := os.WriteFile(name, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// privateState returns every file under the private folder of p (relative path to content, a directory as « path/ »):
// the probe of « the refusal wrote, moved and removed nothing ».
func privateState(t testing.TB, p *project.Project) map[string]string {
	t.Helper()
	root := filepath.Join(p.Path(), project.PrivateDir)
	out := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			out[rel+"/"] = ""
			return nil
		}
		b, err := os.ReadFile(path)
		out[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// requireRefused fails unless openTrust refused p as malformed, handed back neither a list nor a store, and left the
// private folder as it was.
func requireRefused(t *testing.T, p *project.Project, before map[string]string) {
	t.Helper()
	list, st, err := openTrust(p, newDevice(t))
	if err == nil {
		_ = st.close()
		t.Fatalf("openTrust accepted it: %d ops", list.Len())
	}
	if !errors.Is(err, trust.ErrMalformed) {
		t.Errorf("openTrust() = %v, want ErrMalformed (an op of an unknown version)", err)
	}
	if list != nil || st != nil {
		t.Error("a refused open handed back a list or a store")
	}
	if after := privateState(t, p); !maps.Equal(before, after) {
		t.Errorf("the refusal changed the private folder: %v became %v", slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
	}
}

// D1: a classical list on disk, a genesis alone or with its history, is refused and nothing is touched.
func TestOpenRefusesClassicalListOnDisk(t *testing.T) {
	for name, n := range map[string]int{"genesis only": 1, "genesis and history": 3} {
		t.Run(name, func(t *testing.T) {
			p := storedProject(t, nil)
			writeRaw(t, p, legacyHistory(t)[:n]...)
			requireRefused(t, p, privateState(t, p))
		})
	}
}

// D2: a hybrid list with a stray classical op file is refused the same way.
func TestOpenRefusesMixedListOnDisk(t *testing.T) {
	p := storedProject(t, hybridOps(t, 3))
	writeRaw(t, p, legacyHistory(t)[1])
	requireRefused(t, p, privateState(t, p))
}

// D3: classical ops and no genesis. Creating a project writes a genesis, so the refusal comes before the creation: the
// folder is not touched.
func TestOpenRefusesClassicalOpsWithoutGenesisWritesNothing(t *testing.T) {
	p := storedProject(t, nil)
	writeRaw(t, p, legacyHistory(t)[1:]...)
	requireRefused(t, p, privateState(t, p))
}

// D4 (holds): a tampered hybrid op keeps its own error.
func TestOpenTamperedHybridIsNotMalformed(t *testing.T) {
	ops := hybridOps(t, 6)
	ops[len(ops)-1].CompositeSig = slices.Clone(ops[len(ops)-1].CompositeSig)
	ops[len(ops)-1].CompositeSig[0] ^= 1
	list, st, err := openTrust(storedProject(t, ops), newDevice(t))
	if err == nil {
		_ = st.close()
		t.Fatalf("openTrust accepted a tampered op: %d ops", list.Len())
	}
	if !errors.Is(err, trust.ErrBadSignature) {
		t.Errorf("openTrust() = %v, want ErrBadSignature", err)
	}
}

// D5: an interrupted swap left a classical list set aside. Recovery puts it back, and the open then refuses it: the
// folder ends as it was before the swap.
func TestOpenAfterInterruptedSwapRefusesClassicalList(t *testing.T) {
	p := storedProject(t, nil)
	writeRaw(t, p, legacyHistory(t)...)
	before := privateState(t, p)
	priv := filepath.Join(p.Path(), project.PrivateDir)
	if err := os.Rename(filepath.Join(priv, trustDir), filepath.Join(priv, prevDir)); err != nil {
		t.Fatal(err)
	}
	requireRefused(t, p, before)
}

// D6 (holds): the archive of a take-over is a copy, never loaded: a classical archive beside a hybrid project does not
// stop it opening and does not change its list.
func TestClassicalArchiveIsNeverLoaded(t *testing.T) {
	ops := hybridOps(t, 3)
	p := storedProject(t, ops)
	dir := filepath.Join(p.Path(), project.PrivateDir, archiveDir, "20261201T000000.000000000Z")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for i, b := range legacyHistory(t) {
		if err := os.WriteFile(filepath.Join(dir, string(rune('a'+i))+opExt), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	list, st, err := openTrust(p, newDevice(t))
	if err != nil {
		t.Fatalf("openTrust(hybrid project with a classical archive) = %v", err)
	}
	t.Cleanup(func() { _ = st.close() })
	if list.Len() != len(ops) {
		t.Errorf("%d ops, want %d: the archive was read", list.Len(), len(ops))
	}
}

// D7: whatever bytes an op file holds, buildList either refuses them or builds a list of version 3 ops: it never
// builds a classical one.
func FuzzBuildListIsHybridOrRefused(f *testing.F) {
	f.Add(legacyBytes(f, "history/00.op"))
	f.Add(trust.Encode(hybridOps(f, 1)[0]))
	f.Add([]byte{2, 1, 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		op, err := trust.Decode(b)
		if err != nil {
			return
		}
		if op.Version != 3 {
			t.Fatalf("Decode accepted an op of version %d", op.Version)
		}
		if list, err := buildList([]trust.Op{op}); err == nil {
			for _, o := range list.Since(nil) {
				if o.Version != 3 {
					t.Fatalf("buildList kept an op of version %d", o.Version)
				}
			}
		}
	})
}

// forkHybrid returns another replica of the list l.
func forkHybrid(t *testing.T, l *trust.List) *trust.List {
	t.Helper()
	f := trust.NewV3(l.Project())
	if _, err := f.ApplyAll(l.Since(nil)); err != nil {
		t.Fatal(err)
	}
	return f
}

type hybridPair struct {
	admin, me *member
	saved     *[]trust.Op
}

// newHybridPair makes the project of an admin, admits me (and extra) and links them; me records what its store would save.
func newHybridPair(t *testing.T, net *memnet.Network, extra ...*identity.Device) hybridPair {
	t.Helper()
	admin, me := newDevice(t), newDevice(t)
	l := hybridList(t, admin)
	for _, d := range append([]*identity.Device{me}, extra...) {
		if _, err := l.IssueWith(admin, addOp(d, trust.RoleWriter, "member")); err != nil {
			t.Fatal(err)
		}
	}
	saved := new([]trust.Op)
	a := join(t, net, me, forkHybrid(t, l), WiringOptions{Save: func(o trust.Op) error { *saved = append(*saved, o); return nil }})
	x := join(t, net, admin, l)
	net.Link(a.id, x.id)
	next(t, a.w.Repo()) // PeerUp of the admin: the link is established.
	return hybridPair{admin: x, me: a, saved: saved}
}

// opsMessage is a sync message of ops, as the wire carries it (spec §6.1): the kind, the count, each op with its length.
func opsMessage(encs ...[]byte) []byte {
	b := []byte{2}
	b = binary.BigEndian.AppendUint16(b, uint16(len(encs)))
	for _, e := range encs {
		b = binary.BigEndian.AppendUint16(b, uint16(len(e)))
		b = append(b, e...)
	}
	return b
}

func headsOf(s string) []trust.Hash { return []trust.Hash{{s[0]}} }

// P1, P4: a message that carries a valid op and an op of version 1 is malformed as a whole: nothing of it is applied,
// buffered, saved or relayed, and the sender is dropped. (Before the removal the valid op was applied and the
// version 1 one refused.)
func TestPeerLegacyOpMessageChangesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		third := newDevice(t)
		pr := newHybridPair(t, net, third)
		c := join(t, net, third, forkHybrid(t, pr.me.list))
		net.Link(pr.me.id, c.id)
		synctest.Wait()
		good, err := forkHybrid(t, pr.admin.list).IssueWith(pr.admin.dev, addOp(newDevice(t), trust.RoleReader, "good"))
		if err != nil {
			t.Fatal(err)
		}
		before, nSaved := pr.me.list.Len(), len(*pr.saved)

		msg := opsMessage(trust.Encode(good), legacyHistory(t)[1])
		if err := pr.admin.node.Send(t.Context(), pr.me.id, append([]byte{wireTrust}, msg...)); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()

		if pr.me.list.Len() != before || pr.me.list.Pending() != 0 || pr.me.list.Has(good.Hash()) {
			t.Errorf("the list holds %d ops (was %d), %d pending, the valid op %v: a malformed message changed it", pr.me.list.Len(), before, pr.me.list.Pending(), pr.me.list.Has(good.Hash()))
		}
		if len(*pr.saved) != nSaved || c.list.Has(good.Hash()) {
			t.Error("a malformed message reached the store or another member")
		}
		select {
		case who := <-pr.me.node.drops:
			if who != pr.admin.id {
				t.Errorf("dropped %s, want the sender", who)
			}
		default:
			t.Error("the sender of a malformed message was not dropped")
		}
	})
}

// A1: an attestation of version 1 from a linked member is malformed: not stored, not relayed, the sender dropped. A
// version 2 one, sent first as the control, is stored and relayed.
func TestPeerLegacyAttestationIsMalformed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		third := newDevice(t)
		pr := newHybridPair(t, net, third)
		c := join(t, net, third, forkHybrid(t, pr.me.list))
		net.Link(pr.me.id, c.id)
		synctest.Wait()

		v2, err := trust.NewAttestationV2(pr.admin.dev, pr.me.list.Project(), "main", headsOf("b"), 2)
		if err != nil {
			t.Fatal(err)
		}
		if err := pr.admin.node.Send(t.Context(), pr.me.id, append([]byte{wireAttest}, trust.EncodeAttestation(v2)...)); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if len(pr.me.w.Attestations()) != 1 || len(c.w.Attestations()) != 1 {
			t.Fatalf("the control, a version 2 attestation: stored %d, relayed %d, want 1 and 1", len(pr.me.w.Attestations()), len(c.w.Attestations()))
		}
		if err := pr.admin.node.Send(t.Context(), pr.me.id, append([]byte{wireAttest}, legacyBytes(t, "attestation_v1.bin")...)); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if len(pr.me.w.Attestations()) != 1 || len(c.w.Attestations()) != 1 {
			t.Errorf("after a version 1 attestation: stored %d, relayed %d, want 1 and 1", len(pr.me.w.Attestations()), len(c.w.Attestations()))
		}
		select {
		case who := <-pr.me.node.drops:
			if who != pr.admin.id {
				t.Errorf("dropped %s, want the sender", who)
			}
		default:
			t.Error("the sender of an attestation of an unknown version was not dropped")
		}
	})
}

// A2: a connected peer that is not a member yet has its attestations held for its admission. One of version 1 is not
// held. The control, a version 2 one, is.
func TestLegacyAttestationIsNotHeld(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		pr := newHybridPair(t, net)
		stranger := newDevice(t)
		s := join(t, net, stranger, forkHybrid(t, pr.me.list))
		net.Link(pr.me.id, s.id)
		synctest.Wait()
		held := func() int {
			n := 0
			_ = pr.me.w.do(func() { n = len(pr.me.w.held[s.id]) })
			return n
		}
		v2, err := trust.NewAttestationV2(stranger, pr.me.list.Project(), "main", headsOf("b"), 2)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.node.Send(t.Context(), pr.me.id, append([]byte{wireAttest}, trust.EncodeAttestation(v2)...)); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if n := held(); n != 1 {
			t.Fatalf("control: %d version 2 attestations held, want 1 (the probe sees what is held)", n)
		}
		if err := s.node.Send(t.Context(), pr.me.id, append([]byte{wireAttest}, legacyBytes(t, "attestation_v1.bin")...)); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if n := held(); n != 1 {
			t.Errorf("%d attestations held after a version 1 one, want still 1", n)
		}
	})
}

// L1 (holds): a runtime serves /inkwell/lobby/2.0.0 and no other version: a request that offers version 1 is refused
// before any stream opens, and 2.0.0 is served.
func TestAppServesLobbyV2Only(t *testing.T) {
	host, _ := startRuntime(t, nil, false)
	other, _ := startRuntime(t, nil, false)
	if err := host.Session.SetVisible(true, ""); err != nil {
		t.Fatal(err)
	}
	defer other.inv.openForJoin(host.Node.Local())()
	if err := other.Node.Connect(t.Context(), host.Node.Local(), host.inv.addrs()); err != nil {
		t.Fatal(err)
	}
	noop := func(transport.LobbyVersion, transport.LobbyStream) error { return nil }
	if err := other.Node.CallLobby(t.Context(), host.Node.Local(), []transport.LobbyVersion{1}, nil, noop); !errors.Is(err, transport.ErrLobbyVersion) {
		t.Errorf("a request offering only lobby 1.0.0 = %v, want ErrLobbyVersion", err)
	}
	var chosen transport.LobbyVersion
	err := other.Node.CallLobby(t.Context(), host.Node.Local(), []transport.LobbyVersion{transport.LobbyV2}, nil, func(v transport.LobbyVersion, _ transport.LobbyStream) error {
		chosen = v
		return nil
	})
	if err != nil || chosen != transport.LobbyV2 {
		t.Errorf("the lobby chose version %d, %v; want 2.0.0", chosen, err)
	}
}

// L5 (holds): a host that answers `na` to 2.0.0 ends the attempt (ActionStop): it is never sent again, and never as 1.0.0.
func TestNaToLobbyV2IsFinalNotRetried(t *testing.T) {
	for _, kind := range []invite.RequestKind{invite.KindRedeem, invite.KindAsk, invite.KindHello} {
		res := resultOf(errors.Join(invite.ErrHostNeedsUpdate, transport.ErrLobbyVersion))
		if n := invite.NextAttempt(kind, res, 1, 0); n.Action != invite.ActionStop {
			t.Errorf("kind %v: after `na` the next action is %v, want ActionStop", kind, n.Action)
		}
	}
}

// End to end, real nodes: a project is created, a device joins and restarts, and that linked member injects what an old
// version would send: a version 1 attestation, then a message with a classical history. The host drops the sender and
// neither its list, its stored ops, its attestations nor its next open change.
func TestLegacyInjectionChangesNothingEndToEnd(t *testing.T) {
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
	next := restartAfterJoin(t, guest, gd.home, gd.proj)
	expectRepoUp(t, host, next.Node.Local())
	expectRepoUp(t, next, host.Node.Local())
	hashes := func() []string {
		var hs []string
		for _, o := range storedOps(t, hd.proj.Path()) {
			hs = append(hs, o.Hash().String())
		}
		slices.Sort(hs)
		return hs
	}
	liveOps, storedBefore := host.inv.currentList().Len(), hashes()
	send := func(channel byte, payload []byte) {
		t.Helper()
		if err := next.Node.Send(t.Context(), host.Node.Local(), append([]byte{channel}, payload...)); err != nil {
			t.Fatal(err)
		}
	}
	send(chanAttest, legacyBytes(t, "attestation_v1.bin"))
	send(chanTrust, opsMessage(legacyHistory(t)...))
	gone := func() (g bool) {
		_ = host.wiring.do(func() { g = !host.wiring.isActive(next.Node.Local()) })
		return g
	}
	waitUntil(t, "the host to drop the sender of malformed objects", gone)

	if l := host.inv.currentList(); l.Len() != liveOps || l.Pending() != 0 {
		t.Errorf("the host's list holds %d ops and %d pending, want %d and none", l.Len(), l.Pending(), liveOps)
	}
	if !slices.Equal(hashes(), storedBefore) {
		t.Error("the host's stored ops changed")
	}
	if n := len(host.wiring.Attestations()); n != 0 {
		t.Errorf("the host holds %d attestations", n)
	}
	_ = host.Close()
	re := startIn(t, hd.home, relaunch(t, hd.proj, hd.proj.Path()), false)
	if l := re.inv.currentList(); l.Len() != liveOps {
		t.Errorf("after the restart the host's list holds %d ops, want %d", l.Len(), liveOps)
	}
}

// L3: an invitation text of version 1 ("inkwell1:") is malformed: refused before any connection, so nothing is let in,
// connected or held. (Before the removal it was redeemed on lobby 1.0.0.)
func TestJoinTicketV1IsMalformed(t *testing.T) {
	guest, _ := startRuntime(t, nil, false)
	res, err := guest.Session.Join(t.Context(), string(legacyBytes(t, "ticket_v1.txt")))
	if !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("Join(inkwell1: text) = %+v, %v; want ErrMalformed", res, err)
	}
	if res.Restart || res.Peer != "" {
		t.Errorf("an old invitation led to %+v", res)
	}
}

// §1.4.2: an op or an attestation of a version above the one this build reads is ignored without sanction (a newer peer
// may send it), unlike one of a former version, which is malformed and drops the sender. Nothing of it is applied.
func TestPeerHigherVersionIsIgnoredWithoutSanction(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		third := newDevice(t)
		pr := newHybridPair(t, net, third)
		c := join(t, net, third, forkHybrid(t, pr.me.list))
		net.Link(pr.me.id, c.id)
		synctest.Wait()
		good, err := forkHybrid(t, pr.admin.list).IssueWith(pr.admin.dev, addOp(newDevice(t), trust.RoleReader, "good"))
		if err != nil {
			t.Fatal(err)
		}
		before := pr.me.list.Len()
		next := trust.Encode(good)
		next[0] = 4
		if err := pr.admin.node.Send(t.Context(), pr.me.id, append([]byte{wireTrust}, opsMessage(next)...)); err != nil {
			t.Fatal(err)
		}
		a, err := trust.NewAttestationV2(pr.admin.dev, pr.me.list.Project(), "main", headsOf("b"), 2)
		if err != nil {
			t.Fatal(err)
		}
		att := trust.EncodeAttestation(a)
		att[0] = 3
		if err := pr.admin.node.Send(t.Context(), pr.me.id, append([]byte{wireAttest}, att...)); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if pr.me.list.Len() != before || pr.me.list.Has(good.Hash()) || len(pr.me.w.Attestations()) != 0 {
			t.Errorf("an object of a higher version changed something: %d ops (was %d), %d attestations", pr.me.list.Len(), before, len(pr.me.w.Attestations()))
		}
		select {
		case who := <-pr.me.node.drops:
			t.Errorf("dropped %s for an object of a higher version, want it ignored without sanction", who)
		default:
		}
	})
}
