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

// startHybridRuntime starts a runtime whose store holds, before Start, a version 3 genesis signed by the runtime's own
// device, as the application creates a project. Everything else is the application's real code.
func startHybridRuntime(t *testing.T, c carrier) (*Runtime, dirs) {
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
	g, _, err := ptrust.GenesisV3(dev, proj.Meta().Title, "")
	if err != nil {
		t.Fatal(err)
	}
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

// TestJoinV2HybridProject (§8.3, §8.4.2, §8.9): by text and by code, a runtime joins a hybrid one: an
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
			case l.Project() != host.inv.currentList().Project():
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
// the host closes at the link proof: the host's lobby sees no request, and the join fails in
// transport.
func TestJoinV2PinMismatchSendsNothing(t *testing.T) {
	host, _ := startHybridRuntime(t, nil)
	var requests atomic.Int32
	host.Node.HandleLobbyV2(func(ctx context.Context, from transport.PeerID, proven, req []byte, w transport.LobbyReply) bool {
		requests.Add(1)
		return host.inv.serveV2(ctx, from, proven, req, w)
	})
	inv, err := host.Session.Invite("writer")
	if err != nil {
		t.Fatal(err)
	}
	tk, err := invite.ParseTextV2(inv.Text)
	if err != nil || tk.HostKeySHA256 == [32]byte{} {
		t.Fatalf("ParseTextV2(host's text) = %v, pin %x", err, tk.HostKeySHA256)
	}
	wrong := sha256.Sum256([]byte("another ML-DSA key"))
	tk.HostKeySHA256 = wrong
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

// prePinLink starts a hybrid host and a guest that connects to it, and exchanges a lobby request with it, before the
// guest pins the host's key from a ticket (spec §8.8.10): the connection of a join under way that exists before its pin.
// It returns the host, the guest, the ticket, the number of requests the host's lobby had seen by then, and a counter of
// the ones it sees from now on.
func prePinLink(t *testing.T) (host, guest *Runtime, tk invite.Ticket, seen *atomic.Int32) {
	t.Helper()
	host, _ = startHybridRuntime(t, nil)
	seen = new(atomic.Int32)
	host.Node.HandleLobbyV2(func(ctx context.Context, from transport.PeerID, proven, req []byte, w transport.LobbyReply) bool {
		seen.Add(1)
		return host.inv.serveV2(ctx, from, proven, req, w)
	})
	inv, err := host.Session.Invite("writer")
	if err != nil {
		t.Fatal(err)
	}
	tk, err = invite.ParseTextV2(inv.Text)
	if err != nil || tk.HostKeySHA256 == [32]byte{} {
		t.Fatalf("ParseTextV2(host's text) = %v, pin %x", err, tk.HostKeySHA256)
	}
	guest, _ = startRuntime(t, nil, false)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	guest.Node.Allow(tk.Host, time.Now().Add(time.Minute)) // a device that joins lets in the host it contacts (IV-7)
	if err := guest.Node.Connect(ctx, tk.Host, tk.Addrs); err != nil {
		t.Fatalf("Connect(host) before the pin: %v", err)
	}
	// A request over the link, which carries it once its proof ended: the link is then proven and has carried a stream.
	_ = guest.Node.CallLobby(ctx, tk.Host, []transport.LobbyVersion{transport.LobbyV2}, nil, func(_ transport.LobbyVersion, s transport.LobbyStream) error {
		_, err := s.Write([]byte("before the pin"))
		return err
	})
	waitUntil(t, "the link to the host to carry a stream", func() bool { return guest.Node.LinkScope(tk.Host).ScopedConns == 1 })
	return host, guest, tk, seen
}

// TestPrePinLinkToImpostorClosedAtPin (R-E3, R-E1): a link to the host's PeerID that exists before the ticket's pin,
// proven under a key the pin does not name (the adversary that forged the host's identity), is closed by the pin itself,
// in the same step; the secret the joiner sends next never reaches it, nor any other link to that identity.
func TestPrePinLinkToImpostorClosedAtPin(t *testing.T) {
	_, guest, tk, seen := prePinLink(t)
	before := seen.Load()
	wrong := sha256.Sum256([]byte("another ML-DSA key"))
	unpin := guest.inv.exp.pin(tk.Host, wrong)
	defer unpin()
	f := guest.Node.LinkScope(tk.Host)
	if f.RejudgeClosed != 1 || !f.ConnectedBeforePin {
		t.Errorf("after the pin: %d links closed, connected before the pin %v; want the pre-pin link closed, in the pin's step", f.RejudgeClosed, f.ConnectedBeforePin)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	_, err := guest.inv.joiner("Bob").Redeem(ctx, tk, time.Now())
	if !errors.Is(err, invite.ErrNoAnswer) {
		t.Errorf("Redeem(the pin names another key) = %v, want a transport failure (ErrNoAnswer)", err)
	}
	if n := seen.Load(); n != before {
		t.Errorf("the host's lobby received %d requests after the pin, over links the pin refuses", n-before)
	}
}

// TestPrePinLinkToHostKeptWithoutRedial (R-E3 keep): a link to the host that exists before the ticket's pin, proven under
// the key the pin names, is kept by the pin: the second request (the Redeem) goes over it, no connection is dialed
// while the pin stands, and none is closed.
func TestPrePinLinkToHostKeptWithoutRedial(t *testing.T) {
	_, guest, tk, seen := prePinLink(t)
	before := seen.Load()
	unpin := guest.inv.exp.pin(tk.Host, tk.HostKeySHA256)
	defer unpin()
	f := guest.Node.LinkScope(tk.Host)
	if f.RejudgeClosed != 0 || !f.ConnectedBeforePin {
		t.Errorf("after the pin: %d links closed, connected before the pin %v; want the host's link kept", f.RejudgeClosed, f.ConnectedBeforePin)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if _, err := guest.inv.joiner("Bob").Redeem(ctx, tk, time.Now()); err != nil {
		t.Errorf("Redeem(over the kept link) = %v", err)
	}
	if seen.Load() == before {
		t.Error("the host's lobby saw no request from the Redeem")
	}
	f = guest.Node.LinkScope(tk.Host)
	if f.DialsAfterPin != 0 || f.RejudgeClosed != 0 || f.ScopedConns != 1 {
		t.Errorf("after the Redeem: %d dials after the pin, %d links closed, %d links carrying streams; want 0, 0, 1: the request went over the link that existed", f.DialsAfterPin, f.RejudgeClosed, f.ScopedConns)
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
}

func prefix(b []byte) []byte { return b[:min(4, len(b))] }
