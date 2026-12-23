//go:build rdv2rspec

package invite_test

// RDV2: the text of a rendezvous error never carries a byte the server chose (spec §8.4.4; plan
// docs/plans/2026-12-22-rdv2-handshake-error-text.md). net/http quotes an unparsable Location, coder/websocket quotes
// the handshake headers (Sec-WebSocket-Accept, Connection, Upgrade, Sec-WebSocket-Protocol) and a close frame's
// reason, and the mailbox server's error frame is free text; mailbox.go wrapped them all with %v or %s, so they
// reached the logs and the bridge. Each test plays a hostile server that puts rdvMarker where it can, and requires an
// ErrRendezvous whose text, and the text of every error in its chain, is inkwell's alone: the step and a class from a
// closed list (plan, « Design »). Freeze guard: the build tag of the first line, removed by the implementation
// (gates/RDV2.toml, criterion structure).

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"salsa.debian.org/vasudev/gospake2"

	transport "github.com/oioio-space/inkwell/protocol"
	p "github.com/oioio-space/inkwell/protocol/invite"

	"github.com/oioio-space/inkwell/internal/invite"
)

// rdvMarker is what a hostile server writes in every field it controls: an error that carries it carries the
// server's bytes.
const rdvMarker = "rdv2-server-marker-9b4d"

// faultText is the only shape of a rendezvous fault's text (plan, « Design »): inkwell's prefix, the step, and a class
// written in lowercase letters, digits, spaces and commas, so no quote, newline or byte of the server fits in it.
var faultText = regexp.MustCompile(`^invite: rendezvous server: (handshake|read|write): [a-z0-9 ,]{1,40}$`)

// deadlineCtx is a context whose deadline passes when done is closed, built by hand so no test ever waits on a
// real timer (TB1): after that, Err is context.DeadlineExceeded, which is what a timed-out context reports.
type deadlineCtx struct {
	context.Context
	done chan struct{}
}

func (c deadlineCtx) Deadline() (time.Time, bool) {
	select {
	case <-c.done:
		return time.Time{}, true
	default:
		return time.Time{}, false
	}
}

func (c deadlineCtx) Done() <-chan struct{} { return c.done }

func (c deadlineCtx) Err() error {
	select {
	case <-c.done:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

// chainTexts returns the text of err and of every error in its chain (Unwrap() error and Unwrap() []error).
func chainTexts(err error) []string {
	if err == nil {
		return nil
	}
	out := []string{err.Error()}
	switch u := err.(type) { //nolint:errorlint // walking the chain itself.
	case interface{ Unwrap() error }:
		out = append(out, chainTexts(u.Unwrap())...)
	case interface{ Unwrap() []error }:
		for _, e := range u.Unwrap() {
			out = append(out, chainTexts(e)...)
		}
	}
	return out
}

// carriesNoServerByte fails t unless err is an ErrRendezvous whose text is want and no error of its chain carries
// rdvMarker.
func carriesNoServerByte(t *testing.T, err error, want string) {
	t.Helper()
	if !errors.Is(err, invite.ErrRendezvous) {
		t.Fatalf("err = %v, want ErrRendezvous", err)
	}
	for _, s := range chainTexts(err) {
		if strings.Contains(s, rdvMarker) {
			t.Errorf("an error of the chain carries the server's bytes: %q", s)
		}
	}
	if msg := err.Error(); msg != want || !faultText.MatchString(msg) {
		t.Errorf("err = %q, want %q (inkwell's text alone)", msg, want)
	}
}

// RDV2-1: a handshake the server breaks with its own bytes in a header (a 101 whose Sec-WebSocket-Accept, Connection,
// Upgrade or Sec-WebSocket-Protocol is the marker), with an unparsable Location, or with another status, fails with
// a fault that names the step and the class, never the header, the Location or the body.
func TestRDV2_1HandshakeTextCarriesNoServerByte(t *testing.T) {
	const refused = "invite: rendezvous server: handshake: refused"
	right := func(r *http.Request) string { return acceptKey(r.Header.Get("Sec-WebSocket-Key")) }
	for name, c := range map[string]struct {
		reply func(r *http.Request) string
		want  string
	}{
		"accept": {func(*http.Request) string { return switching(rdvMarker, "") }, refused},
		"connection": {func(r *http.Request) string {
			return "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: " + rdvMarker +
				"\r\nSec-WebSocket-Accept: " + right(r) + "\r\n\r\n"
		}, refused},
		"upgrade": {func(r *http.Request) string {
			return "HTTP/1.1 101 Switching Protocols\r\nUpgrade: " + rdvMarker + "\r\nConnection: Upgrade" +
				"\r\nSec-WebSocket-Accept: " + right(r) + "\r\n\r\n"
		}, refused},
		"subprotocol": {func(r *http.Request) string {
			return switching(right(r), "Sec-WebSocket-Protocol: "+rdvMarker+"\r\n")
		}, refused},
		// net/http parses the Location before CheckRedirect and fails, quoting it: no answer comes back.
		"location": {func(*http.Request) string {
			return "HTTP/1.1 302 Found\r\nLocation: /%zz-" + rdvMarker + "\r\nContent-Length: 0\r\n\r\n"
		}, "invite: rendezvous server: handshake: failed"},
		// Another status: the class names it as a number, never the body (DEP5-1 keeps « got 503 »).
		"status": {func(*http.Request) string {
			body := strings.Repeat(rdvMarker, 8)
			return "HTTP/1.1 503 " + rdvMarker + "\r\nContent-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
		}, "invite: rendezvous server: handshake: expected 101, got 503"},
	} {
		t.Run(name, func(t *testing.T) {
			url, _ := rawServer(t, c.reply, nil)
			carriesNoServerByte(t, dialFails(t, url), c.want)
		})
	}
	// A server that never answers: the context's end is the class, and stays in the chain for errors.Is (its text is
	// Go's own), whether the deadline passed or the caller cancelled.
	for name, c := range map[string]struct {
		ctx func(context.Context) (context.Context, context.CancelFunc)
		end error
	}{
		"deadline": {func(ctx context.Context) (context.Context, context.CancelFunc) {
			d := deadlineCtx{ctx, make(chan struct{})}
			var once sync.Once
			return d, func() { once.Do(func() { close(d.done) }) }
		}, context.DeadlineExceeded},
		"canceled": {context.WithCancel, context.Canceled},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := c.ctx(t.Context())
			defer cancel()
			// The server's reply callback runs once the request has arrived: the context ends in flight, with the
			// server silent, and no timer is armed (TB1).
			url, _ := rawServer(t, func(*http.Request) string { cancel(); return "" }, nil)
			m, err := invite.DialMailbox(ctx, url, invite.AppID, "0123456789")
			if err == nil {
				invite.CloseMailbox(m)
				t.Fatal("dialMailbox succeeded against a silent server")
			}
			carriesNoServerByte(t, err, "invite: rendezvous server: handshake: "+c.end.Error())
			if !errors.Is(err, c.end) {
				t.Errorf("err = %v, want %v in its chain", err, c.end)
			}
		})
	}
	// No server at the address: the class says so, for the person or a log to act on (plan, « Design »).
	t.Run("connection-refused", func(t *testing.T) {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := l.Addr().String()
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
		carriesNoServerByte(t, dialFails(t, "ws://"+addr+"/v1"), "invite: rendezvous server: handshake: connection refused")
	})
	// A TLS server whose certificate names the marker: Go's verification error quotes the certificate's names, chosen
	// by the server; the class names the refusal alone.
	t.Run("certificate", func(t *testing.T) {
		srv := httptest.NewUnstartedServer(http.NotFoundHandler())
		srv.TLS = &tls.Config{Certificates: []tls.Certificate{markerCertificate(t)}, MinVersion: tls.VersionTLS13}
		srv.StartTLS()
		t.Cleanup(srv.Close)
		_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		carriesNoServerByte(t, dialFails(t, "wss://localhost:"+port+"/v1"),
			"invite: rendezvous server: handshake: certificate refused")
	})
}

// markerCertificate is a self-signed certificate whose subject and only name carry rdvMarker: a client that verifies
// it for localhost refuses it with an error that quotes that name.
func markerCertificate(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: rdvMarker},
		DNSNames:     []string{rdvMarker + ".example"},
		NotBefore:    time.Now().Add(-time.Hour), // clock-data: certificate validity, a fixed window, never waited on
		NotAfter:     time.Now().Add(time.Hour),  // clock-data: certificate validity, a fixed window, never waited on
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// serverFrame is one unmasked frame from the server: FIN, opcode op, payload b (RFC 6455 §5.2).
func serverFrame(op byte, b []byte) []byte {
	out := []byte{0x80 | op}
	switch {
	case len(b) < 126:
		out = append(out, byte(len(b)))
	case len(b) < 1<<16:
		out = append(out, 126)
		out = binary.BigEndian.AppendUint16(out, uint16(len(b)))
	default:
		out = append(out, 127)
		out = binary.BigEndian.AppendUint64(out, uint64(len(b)))
	}
	return append(out, b...)
}

// RDV2-2: once the handshake is done, the read loop ends on what the server sends with a fault that names the step
// and the class: a close frame's code as a number, never its reason; an error frame's existence, never its text (here
// a line break and a forged log record); a frame past the read limit by its bound, never the library's text.
func TestRDV2_2ReadLoopTextCarriesNoServerByte(t *testing.T) {
	errorFrame, err := json.Marshal(map[string]string{"type": "error", "error": rdvMarker + "\nlevel=ERROR msg=forged"})
	if err != nil {
		t.Fatal(err)
	}
	tooBig := append([]byte(`{"type":"ack","id":"`+rdvMarker), make([]byte, transport.MaxRendezvousFrame)...)
	for name, c := range map[string]struct {
		then []byte
		want string
	}{
		"close-reason": {
			serverFrame(0x8, append([]byte{0x0f, 0xa0}, rdvMarker...)),
			"invite: rendezvous server: read: closed with status 4000",
		},
		"error-frame": {serverFrame(0x1, errorFrame), "invite: rendezvous server: read: error frame"},
		"too-big":     {serverFrame(0x1, tooBig), "invite: rendezvous server: read: frame too large"},
	} {
		t.Run(name, func(t *testing.T) {
			url, _ := rawServer(t, func(r *http.Request) string {
				return switching(acceptKey(r.Header.Get("Sec-WebSocket-Key")), "")
			}, c.then)
			m := dialFake(t, url)
			carriesNoServerByte(t, invite.MailboxEndedWhy(m), c.want)
		})
	}
}

// nameplateServer is a mailbox server that allocates nameplate, records the type of every request it receives and
// answers claim; it never ends an exchange on its own.
type nameplateServer struct {
	mu    sync.Mutex
	types []string
}

func (s *nameplateServer) saw(typ string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.types, typ)
}

func newNameplateServer(t *testing.T, nameplate string) (*nameplateServer, string) {
	t.Helper()
	s := &nameplateServer{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		for {
			_, b, err := c.Read(r.Context())
			if err != nil {
				return
			}
			var req struct {
				Type string `json:"type"`
			}
			_ = json.Unmarshal(b, &req)
			s.mu.Lock()
			s.types = append(s.types, req.Type)
			s.mu.Unlock()
			var reply map[string]string
			switch req.Type {
			case "allocate":
				reply = map[string]string{"type": "allocated", "nameplate": nameplate}
			case "claim":
				reply = map[string]string{"type": "claimed", "mailbox": "mb0"}
			default:
				continue
			}
			out, _ := json.Marshal(reply)
			if err := c.Write(r.Context(), websocket.MessageText, out); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	return s, wsURL(srv) + "/v1"
}

// longestCode is the longest code of nameplate: each word the longest of its column (lengths add up).
func longestCode(nameplate string) string {
	var b [3]byte
	for i := range b {
		for x := range 256 {
			c := b
			c[i] = byte(x)
			if len(p.NewCode(nameplate, c)) > len(p.NewCode(nameplate, b)) {
				b = c
			}
		}
	}
	return p.NewCode(nameplate, b)
}

// RDV2-3: the host makes a code only of a nameplate that gives a code every joiner accepts (spec §8.4.1: digits, the
// whole code at most 64 characters, whatever words are drawn, so at most 30 digits); any other nameplate ends the
// offer with ErrRendezvous before the nameplate is claimed, and its bytes reach neither the code nor the error. A
// nameplate of 30 digits is accepted (guard against refusing too much).
func TestRDV2_3HostRefusesForeignNameplate(t *testing.T) {
	// The protocol's own refusal (protocol/invite.CheckNameplate), kept in the chain: its text is constant.
	const refused = "invite: rendezvous server: allocate: invite: malformed: nameplate is not 1 to 30 ASCII digits"
	for name, nameplate := range map[string]string{
		"marker":    rdvMarker,
		"31-digits": strings.Repeat("7", 31),
		"empty":     "",
		"signed":    "+42",
	} {
		t.Run(name, func(t *testing.T) {
			s, url := newNameplateServer(t, nameplate)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			code, done, err := invite.Wormhole{RendezvousURL: url}.Offer(ctx, sampleTicket())
			if err == nil {
				cancel()
				if err := <-done; err != nil { // the offer ends with its cancelled context
					t.Logf("the offer ended: %v", err)
				}
				t.Fatalf("Offer made the code %q of the nameplate %q, want ErrRendezvous", code, nameplate)
			}
			if code != "" || !errors.Is(err, invite.ErrRendezvous) || !errors.Is(err, p.ErrMalformed) ||
				!strings.HasSuffix(err.Error(), refused) {
				t.Errorf("Offer = %q, %v; want no code and an ErrRendezvous and ErrMalformed ending %q", code, err, refused)
			}
			for _, txt := range chainTexts(err) {
				if strings.Contains(txt, rdvMarker) {
					t.Errorf("an error of the chain carries the server's bytes: %q", txt)
				}
			}
			if s.saw("claim") {
				t.Error("the nameplate was claimed before it was checked")
			}
		})
	}
	t.Run("30-digits", func(t *testing.T) {
		nameplate := strings.Repeat("7", 30)
		if c := longestCode(nameplate); len(c) != p.MaxCodeLen {
			t.Fatalf("the longest code of 30 digits has %d characters, want %d (the bound is exact)", len(c), p.MaxCodeLen)
		} else if _, _, err := p.ParseCode(c); err != nil {
			t.Fatalf("ParseCode(%q) = %v: a joiner refuses the longest code of 30 digits", c, err)
		}
		_, url := newNameplateServer(t, nameplate)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		code, done, err := invite.Wormhole{RendezvousURL: url}.Offer(ctx, sampleTicket())
		if err != nil {
			t.Fatalf("Offer with a nameplate of 30 digits = %v, want a code", err)
		}
		cancel()
		if err := <-done; err != nil { // the offer ends with its cancelled context
			t.Logf("the offer ended: %v", err)
		}
		if np, _, err := p.ParseCode(code); err != nil || np != nameplate {
			t.Errorf("code %q: nameplate %q, %v; want %q and a code a joiner accepts", code, np, err, nameplate)
		}
	})
}

// RDV2-7: a numeric phase beyond §8.4.2 from the peer (or forged by the server: a message frame's phase is
// plaintext) ends the exchange with ErrMalformed whose text names the condition, never the number, which the sender
// chose up to the frame's bound (spec §8.4.4).
func TestRDV2_7UnknownPhaseIsNotQuoted(t *testing.T) {
	url := testServer(t)
	rec := &recorder{}
	host := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{Observe: rec.Observe})
	ctx, cancel := withTimeout(t)
	defer cancel()
	_, done, err := host.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	peer := hostile(t, url, "aaaaaaaaaa", rec.find(t, what("host", "mailbox")).Mailbox)
	guess := gospake2.SPAKE2Symmetric(gospake2.NewPassword("1-guess-guess-guess"), gospake2.NewIdentityS(invite.AppID))
	if err := invite.AddMessage(ctx, peer, "pake", p.PakeBody(guess.Start())); err != nil {
		t.Fatal(err)
	}
	phase := "9" + strings.Repeat("7", 3999) // digits only: a numeric phase no step of §8.4.2 knows
	if err := invite.AddMessage(ctx, peer, phase, "00"); err != nil {
		t.Fatal(err)
	}
	err = waitDone(t, done)
	const want = "invite: malformed: numeric phase outside §8.4.2"
	if !errors.Is(err, invite.ErrMalformed) || !strings.HasSuffix(fmt.Sprint(err), want) {
		t.Fatalf("done = %.200v, want an ErrMalformed ending %q", err, want)
	}
	for _, s := range chainTexts(err) {
		if strings.Contains(s, "9777") {
			t.Errorf("an error of the chain quotes the peer's phase (%d bytes)", len(s))
		}
	}
}
