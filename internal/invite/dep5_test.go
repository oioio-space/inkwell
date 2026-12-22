package invite_test

// DEP5: the behaviour changes of github.com/coder/websocket 1.8.16 that reach the mailbox client (mailbox.go: Dial,
// Read, Write, Close), each pinned against inkwell's own contract rather than the library's: a rendezvous server
// that breaks the handshake makes dialMailbox fail with ErrRendezvous, at once, without the library's error types or
// the server's body crossing the API, and without leaving a goroutine or a connection behind; close ends the
// connection with the closing handshake (plan docs/plans/2026-12-21-dep5-go-minor-patch.md, « coder/websocket »).

import (
	"context"
	"crypto/sha1" // #nosec G505 -- RFC 6455 §4.2.2 fixes SHA-1 for Sec-WebSocket-Accept; not a security use.
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"go.uber.org/goleak"

	"github.com/oioio-space/inkwell/internal/invite"
)

// noLeak fails t if a goroutine started during t outlives it and its servers (cleanups run last in, first out: this
// one runs after every cleanup registered later, the test servers' Close among them).
func noLeak(t *testing.T) {
	t.Helper()
	ignore := goleak.IgnoreCurrent()
	t.Cleanup(func() { goleak.VerifyNone(t, ignore) })
}

// wsURL returns the ws:// URL of srv.
func wsURL(srv *httptest.Server) string { return "ws" + strings.TrimPrefix(srv.URL, "http") }

// acceptKey is the Sec-WebSocket-Accept of key (RFC 6455 §4.2.2).
func acceptKey(key string) string {
	h := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11")) // #nosec G401 -- fixed by RFC 6455.
	return base64.StdEncoding.EncodeToString(h[:])
}

// switching is a 101 answer with accept as its Sec-WebSocket-Accept and the header lines extra.
func switching(accept, extra string) string {
	return "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n" + extra + "\r\n"
}

// rawServer answers the handshake with what reply writes on the hijacked connection; once the client has written
// (its bind), it writes then; it keeps the connection open and silent until the client drops it, when closed
// receives.
func rawServer(t *testing.T, reply func(r *http.Request) string, then []byte) (url string, closed <-chan struct{}) {
	t.Helper()
	gone := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = rw.WriteString(reply(r))
		_ = rw.Flush()
		if then != nil {
			if _, err := rw.ReadByte(); err == nil {
				_, _ = rw.Write(then)
				_ = rw.Flush()
			}
		}
		_, _ = io.Copy(io.Discard, rw) // until the client drops the connection, or the server closes
		gone <- struct{}{}
	}))
	t.Cleanup(srv.Close)
	return wsURL(srv), gone
}

// dialFails dials url and returns the error, failing t if the dial succeeds, is not ErrRendezvous or takes 2 s or
// more: a refused handshake fails at once (coder/websocket 1.8.15 read a failed 101's upgraded connection as a body
// until its 3 s timer, #591).
func dialFails(t *testing.T, url string) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	start := time.Now()
	m, err := invite.DialMailbox(ctx, url, invite.AppID, "0123456789")
	if err == nil {
		invite.CloseMailbox(m)
		t.Fatal("dialMailbox succeeded, want ErrRendezvous")
	}
	if !errors.Is(err, invite.ErrRendezvous) {
		t.Fatalf("dialMailbox = %v, want ErrRendezvous", err)
	}
	if d := time.Since(start); d >= 2*time.Second {
		t.Errorf("dialMailbox failed after %v, want at once (under 2 s)", d)
	}
	return err
}

// dropped fails t unless the client drops the connection of its refused handshake within 2 s.
func dropped(t *testing.T, closed <-chan struct{}) {
	t.Helper()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Error("the client kept the connection of a refused handshake open")
	}
}

// DEP5-1 (coder/websocket #587, a non-101 answer now matches ErrBadStatus): a rendezvous server answering 200 or 503
// with a body makes dialMailbox fail with ErrRendezvous; the error names the status but neither carries the body nor
// matches the library's ErrBadStatus (its cause is not API), and no goroutine is left behind.
func TestDEP5_1NonSwitchingAnswerFailsDial(t *testing.T) {
	const secret = "server-body-marker-7f3a"
	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			noLeak(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = io.WriteString(w, strings.Repeat(secret, 200)) // past the library's 1024-byte peek
			}))
			t.Cleanup(srv.Close)
			err := dialFails(t, wsURL(srv))
			// "got <status>" is coder/websocket's wording (« expected handshake response status code 101 but got
			// 200 »), our only way to name the status today: a change of that text is a test update, not a contract
			// break.
			if msg := err.Error(); strings.Contains(msg, secret) || !strings.Contains(msg, "got "+strconv.Itoa(status)) {
				t.Errorf("dialMailbox = %q, want the status %d and not the body", msg, status)
			}
			if errors.Is(err, websocket.ErrBadStatus) {
				t.Errorf("dialMailbox = %v matches websocket.ErrBadStatus: the library's error crossed the API", err)
			}
		})
	}
}

// DEP5-2 (coder/websocket #591, no body read after a failed 101): a server that answers 101 with a wrong
// Sec-WebSocket-Accept and then holds the connection silent makes dialMailbox fail with ErrRendezvous at once (1.8.15
// read the upgraded connection as a body until a 3 s timer), and the client drops the connection (no connection or
// goroutine left).
func TestDEP5_2FailedSwitchFailsAtOnce(t *testing.T) {
	noLeak(t)
	url, closed := rawServer(t, func(*http.Request) string {
		return switching(acceptKey("not the client's key"), "")
	}, nil)
	_ = dialFails(t, url) // the dial's contract is checked inside
	dropped(t, closed)
}

// DEP5-3 (coder/websocket #610, handshake headers parsed lazily; #591 for the timing): a 101 with the right
// Sec-WebSocket-Accept but an extension the client never offered (inkwell dials without compression) fails the dial
// with ErrRendezvous at once and drops the connection, alone or after empty list elements.
func TestDEP5_3UnofferedExtensionFailsDial(t *testing.T) {
	for name, ext := range map[string]string{
		"deflate":     "permessage-deflate",
		"unknown":     "x-unknown; p=1",
		"after-empty": ", ,permessage-deflate;",
	} {
		t.Run(name, func(t *testing.T) {
			noLeak(t)
			url, closed := rawServer(t, func(r *http.Request) string {
				return switching(acceptKey(r.Header.Get("Sec-WebSocket-Key")), "Sec-WebSocket-Extensions: "+ext+"\r\n")
			}, nil)
			_ = dialFails(t, url) // the dial's contract is checked inside
			dropped(t, closed)
		})
	}
}

// DEP5-4 (coder/websocket #583, Close rewrites an over-long reason or an invalid code): inkwell's close still sends
// StatusNormalClosure with an empty reason, the case the rewrite leaves unchanged, and the server sees the closing
// handshake.
func TestDEP5_4CloseSendsNormalClosure(t *testing.T) {
	noLeak(t)
	got := make(chan websocket.CloseError, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		for {
			if _, _, err := c.Read(r.Context()); err != nil {
				var ce websocket.CloseError
				if !errors.As(err, &ce) {
					ce = websocket.CloseError{Code: -1, Reason: err.Error()}
				}
				got <- ce
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	m, err := invite.DialMailbox(ctx, wsURL(srv), invite.AppID, "0123456789")
	if err != nil {
		t.Fatal(err)
	}
	invite.CloseMailbox(m)
	select {
	case ce := <-got:
		if ce.Code != websocket.StatusNormalClosure || ce.Reason != "" {
			t.Errorf("the server saw %v %q, want %v with no reason", ce.Code, ce.Reason, websocket.StatusNormalClosure)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server never saw the connection end")
	}
}

// DEP5-5 (regression guard for the read loop, not evidence about coder/websocket #583): a server that ends the
// exchange with a close frame, here code 4000 and a reason that is not UTF-8, ends the read loop with ErrRendezvous.
// #583's repair of such a reason to U+FFFD changes no byte inkwell reports (CloseError quotes its reason with %q, so
// the text is valid on 1.8.15 too); the plan's assessed impact, not this test, is the argument for #583.
func TestDEP5_5ServerCloseEndsReadLoop(t *testing.T) {
	noLeak(t)
	url, _ := rawServer(t, func(r *http.Request) string {
		return switching(acceptKey(r.Header.Get("Sec-WebSocket-Key")), "")
	}, []byte{0x88, 4, 0x0f, 0xa0, 0xff, 0xfe}) // after the bind: FIN close, code 4000, reason 0xff 0xfe
	m := dialFake(t, url)
	err := invite.MailboxEnded(m, 5*time.Second)
	if !errors.Is(err, invite.ErrRendezvous) {
		t.Fatalf("read loop ended with %v, want ErrRendezvous", err)
	}
}
