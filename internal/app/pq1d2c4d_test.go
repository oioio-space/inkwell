package app

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/internal/i18n"
	"github.com/oioio-space/inkwell/internal/invite"
)

// helloName reads the name the host of rt says in a Hello now (empty with ok false when it does not answer).
func helloName(t *testing.T, rt, from *Runtime) (name string, ok bool) {
	t.Helper()
	key := from.inv.dev.MLDSAPublicKey()
	req := invite.RequestV2{Kind: invite.KindHello, Key: key}.Encode()
	var out bytes.Buffer
	if !rt.inv.currentHost().ServeV2(t.Context(), from.Node.Local(), key, req, nullReply{&out}) {
		return "", false
	}
	rep, err := invite.DecodeReply(out.Bytes())
	if err != nil {
		t.Fatalf("Hello reply does not decode: %v", err)
	}
	return rep.Name, true
}

// TestSetVisibleNameThroughSession (§8.9.1, block PQ1d2c4d): the binding gives a change of name to the host's Hello
// while the window is open, without moving its end; while it is closed it opens nothing; with no project it is refused.
func TestSetVisibleNameThroughSession(t *testing.T) {
	host, _ := startRuntime(t, nil, false)
	other, _ := startRuntime(t, nil, false)
	s := host.Session
	if err := s.SetVisible(true, "Marc"); err != nil {
		t.Fatal(err)
	}
	until := s.VisibleUntil()
	if name, ok := helloName(t, host, other); !ok || name != "Marc" {
		t.Fatalf("Hello before the rename = %q (%v), want Marc", name, ok)
	}
	if err := s.SetVisibleName("Léa"); err != nil {
		t.Fatalf("SetVisibleName while visible = %v", err)
	}
	if name, _ := helloName(t, host, other); name != "Léa" {
		t.Errorf("Hello after SetVisibleName(Léa) says %q, want Léa", name)
	}
	if got := s.VisibleUntil(); !got.Equal(until) {
		t.Errorf("SetVisibleName moved the window's end from %v to %v", until, got)
	}

	if err := s.SetVisible(false, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetVisibleName("Zoé"); err != nil {
		t.Errorf("SetVisibleName while closed = %v, want nil", err)
	}
	if s.Visible() {
		t.Error("SetVisibleName opened the window")
	}
	if _, ok := helloName(t, host, other); ok {
		t.Error("a closed window answered Hello after SetVisibleName")
	}

	if err := (&Session{}).SetVisibleName("x"); !errors.Is(err, errNoProject) {
		t.Errorf("SetVisibleName without a project = %v, want errNoProject", err)
	}
}

// TestNearbyFollowsRename (§8.9.1): over two real runtimes on the LAN, a host that renames while visible shows the new
// name in the joiner's next Nearby() row, its window unchanged. This test never skips: a machine without mDNS fails it.
func TestNearbyFollowsRename(t *testing.T) {
	a, _ := startRuntime(t, nil, true)
	b, _ := startRuntime(t, nil, true)
	if err := errors.Join(a.Node.LANError(), b.Node.LANError()); err != nil {
		t.Fatalf("mDNS is not available here (this test never skips): %v", err)
	}
	row := func(want string) {
		t.Helper()
		var last NearbyPerson
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			for _, n := range b.Session.Nearby(t.Context()) {
				if n.Peer == a.Session.LocalPeer() {
					if n.Name == want {
						return
					}
					last = n
				}
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Fatalf("Nearby() lists %+v for the host, want the name %q", last, want)
	}
	if err := a.Session.SetVisible(true, "Marc"); err != nil {
		t.Fatal(err)
	}
	row("Marc")
	until := a.Session.VisibleUntil()
	if err := a.Session.SetVisibleName("Léa"); err != nil {
		t.Fatal(err)
	}
	row("Léa")
	if got := a.Session.VisibleUntil(); !got.Equal(until) {
		t.Errorf("the rename moved the window's end from %v to %v", until, got)
	}
}

// TestHeldChangeRefusalIsCoded (rule L-9, UX-VER-4): while a Welcome is held, and once a take-over is requested, every
// request that the held change refuses carries the code restart-pending, so the webview reads an actionable text and
// not « erreur interne »; errLeaving still matches.
func TestHeldChangeRefusalIsCoded(t *testing.T) {
	check := func(t *testing.T, s *Session, state string) {
		t.Helper()
		refused := map[string]error{}
		_, refused["Join"] = s.Join(t.Context(), "inkwell:not-a-ticket")
		_, refused["TakeOver"] = s.TakeOver(t.Context())
		_, refused["Invite"] = s.Invite("writer")
		_, refused["InviteDevice"] = s.InviteDevice()
		_, refused["Ask"] = s.Ask(t.Context(), "peer", "Ana", legibleEntry)
		for name, err := range refused {
			if !errors.Is(err, errLeaving) {
				t.Errorf("%s: %s = %v, want errLeaving", state, name, err)
			}
			if got := codeOfErr(err); got != i18n.CodeRestartPending {
				t.Errorf("%s: %s has the code %q, want %q", state, name, got, i18n.CodeRestartPending)
			}
		}
	}
	t.Run("a held Welcome", func(t *testing.T) {
		host, _ := startRuntime(t, nil, false)
		guest, _ := startRuntime(t, nil, false)
		holdJoin(t, guest, host)
		check(t, guest.Session, "a held Welcome")
	})
	t.Run("a requested take-over", func(t *testing.T) {
		rt, _ := startRuntime(t, nil, false)
		var ran bool
		if err := rt.Session.requestChange(t.Context(), ChangeTakeOver, marker(&ran)); err != nil {
			t.Fatal(err)
		}
		check(t, rt.Session, "a requested take-over")
	})
}
