package app

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/psanford/wormhole-william/rendezvous/rendezvousservertest"

	"github.com/oioio-space/inkwell/internal/i18n"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
	"github.com/oioio-space/inkwell/internal/trust"
)

// memCarrier carries the texts of tickets in memory, as a code server would.
type memCarrier struct {
	tickets map[string]string
	mu      sync.Mutex
	n       int
}

func TestJoinRequestsMapsPendingSnapshot(t *testing.T) {
	pending := []invite.Pending{{ID: 7, Peer: "peer-7", Name: "Mina", Words: [4]string{"one", "two", "three", "four"}}}
	got := joinRequests(pending)
	want := []JoinRequest{{ID: 7, Peer: "peer-7", Name: "Mina", Words: [4]string{"one", "two", "three", "four"}}}
	if !slices.Equal(got, want) {
		t.Fatalf("joinRequests(%+v) = %+v, want %+v", pending, got, want)
	}
	if got := joinRequests(nil); got == nil || len(got) != 0 {
		t.Fatalf("joinRequests(nil) = %#v, want an empty full snapshot", got)
	}
}

func (m *memCarrier) Offer(ctx context.Context, t invite.Ticket) (string, <-chan error, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.n++
	code := "7-" + strings.Repeat("a", m.n) + "-code"
	if m.tickets == nil {
		m.tickets = make(map[string]string)
	}
	m.tickets[code] = t.Text()
	done := make(chan error, 1)
	go func() { <-ctx.Done(); done <- ctx.Err(); close(done) }()
	return code, done, nil
}

func (m *memCarrier) Fetch(_ context.Context, code string) (invite.Ticket, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tickets[code]
	if !ok {
		return invite.Ticket{}, errors.New("no such code")
	}
	return invite.ParseTextV2(t)
}

// testLANService is an mDNS service name of this test run alone: the tests do
// not see (or answer) the inkwell instances of the real network.
var testLANService = "_ink" + rand.Text()[:12] + "._udp"

// dirs are what a runtime keeps on disk: the identity directory and the
// project folder.
type dirs struct {
	home *os.Root
	proj *project.Project
}

// startRuntime starts a runtime on a new identity directory and a new project.
// Codes go through c.
func startRuntime(t *testing.T, c carrier, lan bool) (*Runtime, dirs) {
	t.Helper()
	return startRuntimeWith(t, c, lan, nil)
}

// startRuntimeWith is [startRuntime] with the application's OnJoinRequests hook.
func startRuntimeWith(t *testing.T, c carrier, lan bool, onJoinRequests func([]JoinRequest)) (*Runtime, dirs) {
	t.Helper()
	home, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = home.Close() })
	proj, _ := newProjectFolder(t)
	rt, err := Start(t.Context(), home, Options{Project: proj, RendezvousURL: NoCodes, LAN: lan, LANService: testLANService, CanRestart: true, OnJoinRequests: onJoinRequests})
	if err != nil {
		t.Fatal(err)
	}
	rt.inv.carrier = c
	t.Cleanup(func() { _ = rt.Close() })
	return rt, dirs{home, proj}
}

func (r *Runtime) role(of *Runtime) trust.Role {
	dev := of.inv.dev
	return r.inv.currentList().Role(dev.Public())
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// expectRepoUp waits for the PeerUp of peer on the bridge transport of r.
func expectRepoUp(t *testing.T, r *Runtime, peer transport.PeerID) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	for {
		ev, err := r.Repo.Recv(ctx)
		if err != nil {
			t.Fatalf("waiting for PeerUp of %s: %v", peer, err)
		}
		if ev.Kind == transport.PeerUp && ev.Peer == peer {
			return
		}
	}
}

// noNet is a Network with nobody on it.
type noNet struct{}

func (noNet) Local() transport.PeerID   { return "me" }
func (noNet) Addrs() []string           { return nil }
func (noNet) Peers() []transport.PeerID { return nil }
func (noNet) Connect(context.Context, transport.PeerID, []string) error {
	return transport.ErrUnknownPeer
}

func TestSessionWithoutProject(t *testing.T) {
	s := NewSession(noNet{})
	if _, err := s.Invite("writer"); err == nil {
		t.Error("Invite() on a session without project = nil")
	}
	if _, err := s.Join(t.Context(), "inkwell1:AA"); err == nil {
		t.Error("Join() on a session without project = nil")
	}
	if s.Visible() || len(s.Requests()) != 0 || len(s.Nearby(t.Context())) != 0 {
		t.Error("a session without project is visible or has requests")
	}
}

func TestJoinByTicketText(t *testing.T) {
	a, _ := startHybridRuntime(t, nil)
	b, bDirs := startHybridRuntime(t, nil)

	inv, err := a.Session.Invite("writer")
	if err != nil {
		t.Fatal(err)
	}
	if inv.Code != "" || !strings.HasPrefix(inv.Text, "inkwell2:") || len(inv.Text) > invite.MaxTextLen {
		t.Fatalf("Invite() = %+v, want text only", inv)
	}

	// A stranger with the right text but another identity cannot be mistaken
	// for a member before it redeems, and garbage is refused.
	for _, bad := range []string{"", "hello", "inkwell1:AAAA", "/ip4/127.0.0.1/tcp/1/p2p/12D3KooWAbc"} {
		if _, err := b.Session.Join(t.Context(), bad); err == nil {
			t.Errorf("Join(%q) = nil, want an error", bad)
		}
	}
	if _, err := a.Session.Join(t.Context(), inv.Text); err == nil {
		t.Error("Join(own invitation) = nil, want an error")
	}

	res, err := b.Session.Join(t.Context(), inv.Text)
	if err != nil {
		t.Fatalf("Join() = %v", err)
	}
	if res.Peer != a.Session.LocalPeer() || !res.Restart {
		t.Errorf("Join() = %+v, want the host %q and a restart", res, a.Session.LocalPeer())
	}
	if got := a.role(b); got != trust.RoleWriter {
		t.Errorf("host sees the joiner as %v, want writer", got)
	}
	// The joined project is the one of the next image, on its own folder (rule J-1).
	b = restartAfterJoin(t, b, bDirs.home, bDirs.proj)
	if got, want := b.inv.currentList().Project(), a.inv.currentList().Project(); got != want {
		t.Errorf("joiner works on project %v, want the host's %v", got, want)
	}
	if got := b.role(a); got != trust.RoleAdmin {
		t.Errorf("joiner sees the host as %v, want admin", got)
	}

	// Both bridges see each other, and the ticket is spent.
	expectRepoUp(t, a, b.Node.Local())
	expectRepoUp(t, b, a.Node.Local())
	c, _ := startRuntime(t, nil, false)
	if _, err := c.Session.Join(t.Context(), inv.Text); err == nil {
		t.Error("Join(replayed ticket) = nil, want an error")
	}
	if a.role(c) != 0 {
		t.Error("a replayed ticket made a member")
	}
	if got := a.Node.Peers(); len(got) != 1 {
		t.Errorf("host peers = %v, want only the joiner", got)
	}

	// The joined project is the one found again after another restart.
	joined := b.inv.folder
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := Start(t.Context(), bDirs.home, Options{Project: relaunch(t, b.Session.proj, joined), RendezvousURL: NoCodes})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = again.Close() })
	if got, want := again.inv.currentList().Project(), a.inv.currentList().Project(); got != want {
		t.Errorf("after a restart the joiner works on %v, want %v", got, want)
	}
}

func TestJoinByCode(t *testing.T) {
	codes := &memCarrier{}
	a, _ := startRuntime(t, codes, false)
	b, _ := startRuntime(t, codes, false)
	inv, err := a.Session.Invite("reader")
	if err != nil {
		t.Fatal(err)
	}
	if !invite.LooksLikeCode(inv.Code) {
		t.Fatalf("Invite() code = %q, want a code", inv.Code)
	}
	if _, err := b.Session.Join(t.Context(), inv.Code); err != nil {
		t.Fatalf("Join(code) = %v", err)
	}
	if got := a.role(b); got != trust.RoleReader {
		t.Errorf("host sees the joiner as %v, want reader", got)
	}
	if _, err := b.Session.Join(t.Context(), "9-unknown-code"); err == nil {
		t.Error("Join(unknown code) = nil")
	}
}

// TestJoinByCodeOverWormhole is the join by code end to end (block PQ1e): two runtimes, the real Wormhole carrier
// (invitation v2, spec §8.4) on wormhole-william's test mailbox server, then the lobby; the joiner becomes a member.
func TestJoinByCodeOverWormhole(t *testing.T) {
	srv := rendezvousservertest.NewServer()
	t.Cleanup(srv.Close)
	codes := invite.Wormhole{RendezvousURL: srv.WebSocketURL()}
	a, _ := startRuntime(t, codes, false)
	b, _ := startRuntime(t, codes, false)
	inv, err := a.Session.Invite("writer")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := invite.ParseCode(inv.Code); err != nil {
		t.Fatalf("Invite() code = %q: %v", inv.Code, err)
	}
	if _, err := b.Session.Join(t.Context(), inv.Code); err != nil {
		t.Fatalf("Join(code) = %v", err)
	}
	if got := a.role(b); got != trust.RoleWriter {
		t.Errorf("host sees the joiner as %v, want writer", got)
	}
}

func TestOnlyAnAdminInvites(t *testing.T) {
	a, _ := startRuntime(t, nil, false)
	first, d := startRuntime(t, nil, false)
	b := joinedRuntime(t, first, d, a)
	// Rule N-2: a refusal is a result with a stable key, never an error, and
	// nothing is written.
	before := len(b.inv.currentList().Since(nil))
	if got, err := b.Session.Invite("reader"); err != nil || got.Refused != RefusedNotAdmin || got.Text != "" {
		t.Errorf("Invite() by a writer = %+v, %v, want Refused %q, no error", got, err, RefusedNotAdmin)
	}
	if got, err := b.Session.InviteDevice(); err != nil || got.Refused != RefusedNotAdmin || got.Text != "" {
		t.Errorf("InviteDevice() by a writer = %+v, %v, want Refused %q, no error", got, err, RefusedNotAdmin)
	}
	if after := len(b.inv.currentList().Since(nil)); after != before {
		t.Errorf("a refused invitation changed the member list: %d ops, was %d", after, before)
	}
	if _, err := a.Session.Invite("owner"); err == nil {
		t.Error("Invite(unknown role) = nil")
	}
}

func TestInviteDeviceKeepsPerson(t *testing.T) {
	a, _ := startRuntime(t, nil, false)
	b, _ := startRuntime(t, nil, false)
	inv, err := a.Session.InviteDevice()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Session.Join(t.Context(), inv.Text); err != nil {
		t.Fatal(err)
	}
	var mine, theirs trust.Hash
	for _, m := range a.inv.currentList().Members() {
		switch {
		case m.Pub.Equal(a.inv.dev.Public()):
			mine = m.Person
		case m.Pub.Equal(b.inv.dev.Public()):
			theirs = m.Person
			if m.Role != trust.RoleAdmin {
				t.Errorf("the second device is %v, want admin like the first", m.Role)
			}
		}
	}
	if mine == (trust.Hash{}) || mine != theirs {
		t.Errorf("persons %x and %x, want the same person on both devices", mine[:4], theirs[:4])
	}
}

func TestLanAskAndAnswer(t *testing.T) {
	a, _ := startRuntime(t, nil, true)
	b, _ := startRuntime(t, nil, true)
	c, cDirs := startRuntime(t, nil, true)
	if err := errors.Join(a.Node.LANError(), b.Node.LANError(), c.Node.LANError()); err != nil {
		t.Skipf("mDNS is not available here: %v", err)
	}
	if err := a.Session.SetVisible(true, ""); err != nil {
		t.Fatal(err)
	}
	if !a.Session.Visible() || a.Session.VisibleUntil().IsZero() {
		t.Fatal("not visible after SetVisible(true)")
	}

	near := nearbyHost(t, b)
	if near[0].Peer != a.Session.LocalPeer() || near[0].Title != "Mon livre" || near[0].Machine == "" {
		t.Fatalf("Nearby() = %+v, want the host with its title", near)
	}

	// The host declines first.
	errc := make(chan error, 1)
	go func() {
		_, err := b.Session.Ask(context.Background(), near[0].Peer, "Bob", hostWordsOf(t, a))
		errc <- err
	}()
	var reqs []JoinRequest
	waitUntil(t, "the request", func() bool { reqs = a.Session.Requests(); return len(reqs) == 1 })
	if reqs[0].Name != "Bob" || reqs[0].Peer != b.Session.LocalPeer() || reqs[0].Words == [4]string{} {
		t.Errorf("Requests() = %+v, want Bob with four words", reqs)
	}
	if err := a.Session.Answer(reqs[0].ID, "refuse", reqs[0].Words); err != nil {
		t.Fatal(err)
	}
	if err := <-errc; err == nil {
		t.Error("Ask() refused = nil")
	}
	if a.role(b) != 0 {
		t.Error("a refused request made a member")
	}

	// Bob asking again within T_ask gets the same answer, the people not asked again: a lost
	// Declined does not put the question again (rule IV-4).
	_, err := b.Session.Ask(t.Context(), near[0].Peer, "Bob", hostWordsOf(t, a))
	if r, ok := errors.AsType[*invite.RefusedError](err); !ok || r.Reason != invite.ReasonDeclined {
		t.Errorf("IV-4 Ask() again after a decline = %v, want declined", err)
	}
	if reqs := a.Session.Requests(); len(reqs) != 0 {
		t.Errorf("IV-4 a declined device asking again is shown to the people: Requests() = %+v", reqs)
	}

	// Then the host accepts another device as a reader.
	near = nearbyHost(t, c)
	resc := make(chan JoinResult, 1)
	go func() {
		res, err := c.Session.Ask(context.Background(), near[0].Peer, "Carol", hostWordsOf(t, a))
		resc <- res
		errc <- err
	}()
	waitUntil(t, "the second device's request", func() bool { reqs = a.Session.Requests(); return len(reqs) == 1 })
	if reqs[0].Name != "Carol" || reqs[0].Peer != c.Session.LocalPeer() {
		t.Errorf("Requests() = %+v, want Carol", reqs)
	}
	if err := a.Session.Answer(reqs[0].ID, "reader", reqs[0].Words); err != nil {
		t.Fatal(err)
	}
	if err := <-errc; err != nil {
		t.Fatalf("Ask() accepted = %v", err)
	}
	if got := a.role(c); got != trust.RoleReader {
		t.Errorf("host sees the joiner as %v, want reader", got)
	}
	// As for an invitation text, the answer is held and Inkwell restarts on the joined project
	// (PC1b, rule J-1), where the two devices link at the addresses the nearby device was seen at.
	if res := <-resc; !res.Restart || res.Peer != a.Session.LocalPeer() || res.Folder != "Mon livre (2)" {
		t.Errorf("J-1 a nearby device's answer is held for the restart: Ask() = %+v", res)
	}
	c = restartAfterJoin(t, c, cDirs.home, cDirs.proj)
	if got, want := c.inv.currentList().Project(), a.inv.currentList().Project(); got != want {
		t.Errorf("J-1 the image the join restarted works on project %v, want the host's %v", got, want)
	}
	expectRepoUp(t, c, a.Node.Local())
	if err := a.Session.Answer(99, "reader", [4]string{}); err == nil {
		t.Error("Answer(unknown request) = nil")
	}
	if err := a.Session.Answer(1, "owner", [4]string{}); err == nil {
		t.Error("Answer(unknown role) = nil")
	}
}

// joinSnapshots records the snapshots Options.OnJoinRequests receives.
type joinSnapshots struct {
	mu    sync.Mutex
	snaps [][]JoinRequest
}

func (j *joinSnapshots) record(r []JoinRequest) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.snaps = append(j.snaps, r)
}

func (j *joinSnapshots) last() []JoinRequest {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.snaps) == 0 {
		return nil
	}
	return j.snaps[len(j.snaps)-1]
}

// askAndCheckSnapshots has b ask host a (peer) and proves the hook saw the snapshot with the waiting request, then
// the empty one once it is answered.
func askAndCheckSnapshots(t *testing.T, a, b *Runtime, peer string, got *joinSnapshots) {
	t.Helper()
	errc := make(chan error, 1)
	go func() {
		_, err := b.Session.Ask(context.Background(), peer, "Bob", hostWordsOf(t, a))
		errc <- err
	}()
	var reqs []JoinRequest
	waitUntil(t, "the request", func() bool { reqs = a.Session.Requests(); return len(reqs) == 1 })
	waitUntil(t, "the snapshot with the request", func() bool { return len(got.last()) == 1 })
	if r := got.last()[0]; r.Name != "Bob" || r.Peer != b.Session.LocalPeer() || r.Words != reqs[0].Words {
		t.Errorf("snapshot = %+v, want Bob's request %+v", r, reqs[0])
	}
	if err := a.Session.Answer(reqs[0].ID, "refuse", reqs[0].Words); err != nil {
		t.Fatal(err)
	}
	if err := <-errc; codeOfErr(err) != i18n.CodeAskDeclined {
		t.Errorf("Ask after the refusal = %v, want %s", err, i18n.CodeAskDeclined)
	}
	waitUntil(t, "the empty snapshot after the answer", func() bool {
		got.mu.Lock()
		defer got.mu.Unlock()
		return len(got.snaps) > 0 && len(got.snaps[len(got.snaps)-1]) == 0
	})
}

// fixedNearby reports one device as nearby, as mDNS would on a network that carries multicast.
type fixedNearby struct {
	lobbyNode
	found []p2p.Nearby
}

func (f fixedNearby) Nearby() []p2p.Nearby { return f.found }

// TestOnJoinRequestsReceivesSnapshots proves Options.OnJoinRequests reaches the host, without multicast: the joiner
// is told where the host listens (loopback) instead of discovering it.
func TestOnJoinRequestsReceivesSnapshots(t *testing.T) {
	var got joinSnapshots
	a, _ := startRuntimeWith(t, nil, false, got.record)
	b, _ := startRuntime(t, nil, false)
	var loopback []string
	for _, addr := range a.Node.Addrs() {
		if strings.HasPrefix(addr, "/ip4/127.0.0.1/") {
			loopback = append(loopback, addr)
		}
	}
	if len(loopback) == 0 {
		t.Fatalf("the host does not listen on loopback with LAN off: Addrs() = %v", a.Node.Addrs())
	}
	b.inv.node = fixedNearby{lobbyNode: b.inv.node, found: []p2p.Nearby{{ID: transport.PeerID(a.Session.LocalPeer()), Addrs: loopback}}}
	if err := a.Session.SetVisible(true, ""); err != nil {
		t.Fatal(err)
	}
	askAndCheckSnapshots(t, a, b, a.Session.LocalPeer(), &got)
}

// TestOnJoinRequestsReceivesSnapshotsOverMDNS is the same through real discovery, where multicast works.
func TestOnJoinRequestsReceivesSnapshotsOverMDNS(t *testing.T) {
	var got joinSnapshots
	a, _ := startRuntimeWith(t, nil, true, got.record)
	b, _ := startRuntime(t, nil, true)
	if err := errors.Join(a.Node.LANError(), b.Node.LANError()); err != nil {
		t.Skipf("mDNS is not available here: %v", err)
	}
	if err := a.Session.SetVisible(true, ""); err != nil {
		t.Fatal(err)
	}
	near := nearbyHost(t, b)
	askAndCheckSnapshots(t, a, b, near[0].Peer, &got)
}

// nearbyHost waits until r sees a nearby host, and returns what it sees; it skips the test where
// mDNS multicast does not work.
func nearbyHost(t *testing.T, r *Runtime) []NearbyPerson {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		if near := r.Session.Nearby(t.Context()); len(near) > 0 {
			return near
		}
		if time.Now().After(deadline) {
			t.Skip("mDNS multicast does not work on this machine")
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func TestNotVisibleIsInvisible(t *testing.T) {
	a, _ := startRuntime(t, nil, true)
	b, _ := startRuntime(t, nil, true)
	if err := errors.Join(a.Node.LANError(), b.Node.LANError()); err != nil {
		t.Skipf("mDNS is not available here: %v", err)
	}
	// Whatever mDNS shows, a host that is not visible answers no greeting.
	time.Sleep(2 * time.Second)
	// Other inkwell instances of the machine (a parallel test run, a running app) are on the same
	// mDNS segment and may answer: only this host must be missing.
	for _, n := range b.Session.Nearby(t.Context()) {
		if n.Peer == a.Session.LocalPeer() {
			t.Errorf("Nearby() = %+v lists a host that is not visible", n)
		}
	}
	if _, err := b.Session.Ask(t.Context(), a.Session.LocalPeer(), "Bob", hostWordsOf(t, a)); err == nil {
		t.Error("Ask() to a host that is not visible = nil")
	}
}
