//go:build rdv2rspec

package app

// RDV2, the application's side (plan docs/plans/2026-12-22-rdv2-handshake-error-text.md): a rendezvous server that
// breaks the handshake with its own bytes reaches neither the invitation the webview receives (Invitation, which no
// longer carries a free-text CodeError) nor the logs, nor the text of a join's error (Wails' transport logs it as the
// message of its record). What the logs keep is inkwell's bounded text: the invitation without a code says why. Freeze
// guard: the build tag of the first line, removed by the implementation (gates/RDV2.toml, criterion structure).

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	p "github.com/oioio-space/inkwell/protocol/invite"

	"github.com/oioio-space/inkwell/internal/invite"
)

// rdv2Marker is what the hostile server writes in its Sec-WebSocket-Accept.
const rdv2Marker = "rdv2-app-marker-41c7"

// syncBuffer is a log sink safe for the runtime's goroutines.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// hostileRendezvous answers every handshake with a 101 whose Sec-WebSocket-Accept is rdv2Marker.
func hostileRendezvous(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: " + rdv2Marker + "\r\n\r\n")
		_ = rw.Flush()
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1"
}

// rdv2Runtime is a runtime whose codes go through the hostile server, its logs kept at Debug.
func rdv2Runtime(t *testing.T) (*Runtime, *syncBuffer) {
	t.Helper()
	rt, _ := startRuntime(t, invite.Wormhole{RendezvousURL: hostileRendezvous(t)}, false)
	logs := &syncBuffer{}
	rt.inv.log = slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return rt, logs
}

// RDV2-4: the invitation made while the code server breaks the handshake is the text alone; what crosses the bridge
// (its JSON) carries no byte of the server and no free-text reason; the logs keep inkwell's bounded reason under
// « invitation without a code », and no byte of the server.
func TestRDV2_4InvitationCarriesNoServerText(t *testing.T) {
	rt, logs := rdv2Runtime(t)
	inv, err := rt.Session.Invite("writer")
	if err != nil {
		t.Fatalf("Invite = %v, want the invitation text without a code", err)
	}
	if inv.Code != "" || inv.Text == "" {
		t.Fatalf("Invite = code %q, text %d bytes; want no code and the text", inv.Code, len(inv.Text))
	}
	bridge, err := json.Marshal(inv)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(bridge, []byte(rdv2Marker)) {
		t.Errorf("the invitation sent to the webview carries the server's bytes: %s", bridge)
	}
	if bytes.Contains(bridge, []byte(`"codeError"`)) {
		t.Errorf("the invitation sent to the webview carries a free-text reason: %s", bridge)
	}
	log := logs.String()
	if strings.Contains(log, rdv2Marker) {
		t.Errorf("the logs carry the server's bytes:\n%s", log)
	}
	// At Info, as the person's own logs keep it (the default level): kept at Debug, it would say nothing there.
	if !strings.Contains(log, `level=INFO msg="invitation without a code"`) ||
		!strings.Contains(log, `err="invite: wormhole: invite: rendezvous server: handshake: refused"`) {
		t.Errorf("the logs do not say why the invitation has no code, in inkwell's words:\n%s", log)
	}
}

// RDV2-5: joining with a code while the code server breaks the handshake fails with an error whose text (which Wails'
// transport logs as the message of its record) carries no byte of the server, and nothing the runtime logs does.
func TestRDV2_5JoinErrorCarriesNoServerText(t *testing.T) {
	rt, logs := rdv2Runtime(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err := rt.Session.Join(ctx, p.NewCode("7", [3]byte{1, 2, 3}))
	// The exact text: anything else (a hung server's timeout included) is a defect, and it carries no server byte.
	const want = "invite: wormhole: invite: rendezvous server: handshake: refused"
	if err == nil || err.Error() != want {
		t.Fatalf("Join = %v, want %q", err, want)
	}
	if log := logs.String(); strings.Contains(log, rdv2Marker) {
		t.Errorf("the logs carry the server's bytes:\n%s", log)
	}
}
