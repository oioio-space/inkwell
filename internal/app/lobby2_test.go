package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
	"github.com/oioio-space/inkwell/internal/trust"
	ptrust "github.com/oioio-space/inkwell/protocol/trust"
)

// startHybridRuntime starts a runtime whose project has a hybrid member list: its store holds, before Start, a
// version 3 genesis signed by the runtime's own device, as the application will create from PQ1d2c on. Everything
// else is the application's real code.
func startHybridRuntime(t *testing.T, c carrier) (*Runtime, dirs) {
	t.Helper()
	rt, d := startWithGenesis(t, c, func(t *testing.T, dev *identity.Device, title string) trust.Op {
		g, _, err := ptrust.GenesisV3(dev, title, "")
		if err != nil {
			t.Fatal(err)
		}
		return g
	})
	if !trust.Hybrid(rt.inv.currentList()) {
		t.Fatal("the runtime did not load a hybrid list")
	}
	return rt, d
}

// startClassicalRuntime is [startHybridRuntime] for a project of an older version: its store holds, before Start, a
// classical (version 1) genesis, which the application still loads until PQ1d2c2b. The application itself creates no
// classical project any more (PQ1d2c2a).
func startClassicalRuntime(t *testing.T, c carrier) (*Runtime, dirs) {
	t.Helper()
	return startWithGenesis(t, c, func(_ *testing.T, dev *identity.Device, title string) trust.Op {
		g, _ := trust.Genesis(dev, title, "")
		return g
	})
}

// startWithGenesis starts a runtime whose store holds the genesis that genesis makes for its own device.
func startWithGenesis(t *testing.T, c carrier, genesis func(*testing.T, *identity.Device, string) trust.Op) (*Runtime, dirs) {
	t.Helper()
	home, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = home.Close() })
	dev, err := identity.LoadOrCreate(home)
	if err != nil {
		t.Fatal(err)
	}
	proj, _ := newProjectFolder(t)
	g := genesis(t, dev, proj.Meta().Title)
	parent, err := proj.OpenDir(".")
	if err != nil {
		t.Fatal(err)
	}
	root, err := proj.OpenDir(trustDir)
	if err != nil {
		t.Fatal(err)
	}
	st := &opStore{parent: parent, root: root}
	if err := errors.Join(st.save(g), st.close()); err != nil {
		t.Fatal(err)
	}
	rt, err := Start(t.Context(), home, Options{Project: proj, RendezvousURL: NoCodes, CanRestart: true})
	if err != nil {
		t.Fatal(err)
	}
	rt.inv.carrier = c
	t.Cleanup(func() { _ = rt.Close() })
	return rt, dirs{home, proj}
}

// TestJoinV2HybridProject (§8.3, §8.4.2, §8.9): by text and by code, a classical runtime joins a hybrid one: an
// "inkwell2:" ticket, the link proof under its pin, the host's v3 Add carrying the joiner's ML-DSA key, the streamed
// Welcome; after its restart the joiner's list is hybrid, binds each device to its own key, and the roles are the
// ticket's; the ticket is spent; each side then expects the other's bound key.
func TestJoinV2HybridProject(t *testing.T) {
	codes := &memCarrier{}
	host, _ := startHybridRuntime(t, codes)
	for _, by := range []string{"text", "code"} {
		t.Run(by, func(t *testing.T) {
			guest, d := startRuntime(t, codes, false)
			inv, err := host.Session.Invite("writer")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(inv.Text, "inkwell2:") || inv.Code == "" {
				t.Fatalf("Invite() = %+v, want an inkwell2: text and a code", inv)
			}
			given := inv.Text
			if by == "code" {
				given = inv.Code
			}
			res, err := guest.Session.Join(t.Context(), given)
			if err != nil || !res.Restart {
				t.Fatalf("Join(by %s) = %+v, %v; want a held join", by, res, err)
			}
			gdev, hdev := guest.inv.dev, host.inv.dev
			if got := host.inv.currentList().BoundKey(gdev.Public()); !bytes.Equal(got, gdev.MLDSAPublicKey()) {
				t.Error("the host's Add does not carry the joiner's ML-DSA key")
			}
			if host.role(guest) != trust.RoleWriter {
				t.Errorf("the host sees the joiner as %v, want writer", host.role(guest))
			}
			next := restartAfterJoin(t, guest, d.home, d.proj)
			l := next.inv.currentList()
			switch {
			case !trust.Hybrid(l) || l.Project() != host.inv.currentList().Project():
				t.Fatal("after its restart the joiner does not work on the host's hybrid list")
			case !bytes.Equal(l.BoundKey(gdev.Public()), gdev.MLDSAPublicKey()) || !bytes.Equal(l.BoundKey(hdev.Public()), hdev.MLDSAPublicKey()):
				t.Error("the joined list does not bind each device to its own ML-DSA key")
			case next.role(host) != trust.RoleAdmin:
				t.Errorf("the joiner sees the host as %v, want admin", next.role(host))
			}
			if got := next.inv.exp.expect(host.Node.Local()).Key; !bytes.Equal(got, hdev.MLDSAPublicKey()) {
				t.Error("the joiner does not expect the host's bound key on its links")
			}
			if got := host.inv.exp.expect(next.Node.Local()).Key; !bytes.Equal(got, gdev.MLDSAPublicKey()) {
				t.Error("the host does not expect the joiner's bound key on its links")
			}
			expectRepoUp(t, host, next.Node.Local()) // the links prove the keys each side expects
			expectRepoUp(t, next, host.Node.Local())
			late, _ := startRuntime(t, codes, false)
			if _, err := late.Session.Join(t.Context(), inv.Text); err == nil {
				t.Error("Join(a spent ticket v2) = nil, want an error")
			}
		})
	}
}

// TestJoinV2PinMismatchSendsNothing (§8.3, §8.8.3): with a ticket v2 whose pin names another key, every connection to
// the host closes at the link proof: the host's lobby sees no request, on 2.0.0 or 1.0.0, and the join fails in
// transport.
func TestJoinV2PinMismatchSendsNothing(t *testing.T) {
	host, _ := startHybridRuntime(t, nil)
	var requests atomic.Int32
	host.Node.HandleLobbyV2(func(ctx context.Context, from transport.PeerID, proven, req []byte, w transport.LobbyReply) bool {
		requests.Add(1)
		return host.inv.serveV2(ctx, from, proven, req, w)
	})
	host.Node.HandleLobby(func(context.Context, transport.PeerID, []byte) ([]byte, bool) {
		requests.Add(1)
		return nil, false
	})
	inv, err := host.Session.Invite("writer")
	if err != nil {
		t.Fatal(err)
	}
	tk, err := invite.ParseAnyText(inv.Text)
	if err != nil || tk.Pin == nil {
		t.Fatalf("ParseAnyText(host's text) = %v, pin %v", err, tk.Pin)
	}
	wrong := sha256.Sum256([]byte("another ML-DSA key"))
	tk.Pin = &wrong
	guest, _ := startRuntime(t, nil, false)

	// One attempt, as IV-5 makes each: a transport failure.
	unpin := guest.inv.exp.pin(tk.Host, wrong)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	_ = guest.Node.Connect(ctx, tk.Host, tk.Addrs) // made, then closed at the link proof
	_, err = guest.inv.joiner("Bob").Redeem(ctx, tk, time.Now())
	cancel()
	unpin()
	if !errors.Is(err, invite.ErrNoAnswer) {
		t.Errorf("Redeem(a ticket pinning another key) = %v, want a transport failure (ErrNoAnswer)", err)
	}
	// The whole join, as the person makes it.
	ctx, cancel = context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	if _, err := guest.Session.Join(ctx, tk.Text()); err == nil {
		t.Error("Join(a ticket pinning another key) = nil, want a failure")
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("the host's lobby received %d requests over links its pin refused", n)
	}
	if host.role(guest) != 0 {
		t.Error("the joiner was admitted")
	}
}

// TestExpectKeyFollowsOpenList (§8.8.3 rule 3): the node's ExpectKey gives a member of the open hybrid list its bound
// key, the host of a join under way its ticket's pin, a host that is both its both, anyone else nothing; and nothing
// for any peer of a classical list.
func TestExpectKeyFollowsOpenList(t *testing.T) {
	h, _ := startHybridRuntime(t, nil)
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	member, err := identity.LoadOrCreate(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.wiring.IssueWith(trust.Op{Kind: trust.OpAdd, Subject: member.Public(), Role: trust.RoleWriter, Name: "m", Key: member.MLDSAPublicKey()}); err != nil {
		t.Fatal(err)
	}
	m, stranger := p2p.IDFromKey(member.Public()), p2p.IDFromKey(newDevice(t).Public())
	pin := sha256.Sum256([]byte("pin"))
	e := h.inv.exp
	if got := e.expect(m); !bytes.Equal(got.Key, member.MLDSAPublicKey()) || got.KeySHA256 != nil {
		t.Errorf("a member: %x…, pin %x; want its bound key and no pin", prefix(got.Key), got.KeySHA256)
	}
	if got := e.expect(stranger); got.Key != nil || got.KeySHA256 != nil {
		t.Error("a stranger has an expected key")
	}
	unpin := e.pin(stranger, pin)
	if got := e.expect(stranger); got.Key != nil || !bytes.Equal(got.KeySHA256, pin[:]) {
		t.Error("the host of a join under way is not expected under its pin")
	}
	unpin()
	defer e.pin(m, pin)()
	if got := e.expect(m); !bytes.Equal(got.Key, member.MLDSAPublicKey()) || !bytes.Equal(got.KeySHA256, pin[:]) {
		t.Error("a member that hosts a join under way is not expected under both its bound key and the pin")
	}
	if got := e.expect(stranger); got.KeySHA256 != nil {
		t.Error("a pin outlived its join")
	}

	c, _ := startClassicalRuntime(t, nil)
	if _, err := c.wiring.IssueWith(trust.Op{Kind: trust.OpAdd, Subject: member.Public(), Role: trust.RoleWriter, Name: "m"}); err != nil {
		t.Fatal(err)
	}
	for _, peer := range []transport.PeerID{m, c.Node.Local(), stranger} {
		if got := c.inv.exp.expect(peer); got.Key != nil || got.KeySHA256 != nil {
			t.Errorf("a classical list expects a key of %s", peer)
		}
	}
}

// TestClassicalProjectUnchanged (§8.9.7): a runtime started as production starts today, on a classical genesis, serves
// 1.0.0 only, gives "inkwell1:" texts and expects no key of any peer: the 2.0.0 path is dormant.
func TestClassicalProjectUnchanged(t *testing.T) {
	c, _ := startClassicalRuntime(t, nil)
	if trust.Hybrid(c.inv.currentList()) || c.inv.currentHost().Hybrid() {
		t.Fatal("the list of a project of an older version is hybrid")
	}
	inv, err := c.Session.Invite("writer")
	if err != nil || !strings.HasPrefix(inv.Text, "inkwell1:") {
		t.Fatalf("Invite() = %.12q, %v; want an inkwell1: text", inv.Text, err)
	}
	other, _ := startRuntime(t, nil, false)
	if got := c.inv.exp.expect(other.Node.Local()); got.Key != nil || got.KeySHA256 != nil {
		t.Error("a classical runtime expects a key of a peer")
	}
	if err := c.Session.SetVisible(true); err != nil {
		t.Fatal(err)
	}
	defer other.inv.openForJoin(c.Node.Local())() // as a join lets its host in (IV-7)
	if err := other.Node.Connect(t.Context(), c.Node.Local(), c.inv.addrs()); err != nil {
		t.Fatal(err)
	}
	noop := func(transport.LobbyVersion, transport.LobbyStream) error { return nil }
	if err := other.Node.CallLobby(t.Context(), c.Node.Local(), []transport.LobbyVersion{transport.LobbyV2}, noop); !errors.Is(err, transport.ErrLobbyVersion) {
		t.Errorf("a 2.0.0 request to a classical runtime = %v, want ErrLobbyVersion", err)
	}
	var chosen transport.LobbyVersion
	_ = other.Node.CallLobby(t.Context(), c.Node.Local(), []transport.LobbyVersion{transport.LobbyV2, transport.LobbyV1}, func(v transport.LobbyVersion, _ transport.LobbyStream) error {
		chosen = v
		return nil
	})
	if chosen != transport.LobbyV1 {
		t.Errorf("a classical runtime's lobby chose version %d, want 1.0.0", chosen)
	}
}

func prefix(b []byte) []byte { return b[:min(4, len(b))] }
