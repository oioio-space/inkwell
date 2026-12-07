package invite_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/go-cmp/cmp"
	"github.com/psanford/wormhole-william/rendezvous/rendezvousservertest"
	"github.com/psanford/wormhole-william/wormhole"
	"golang.org/x/crypto/hkdf"
	"golang.org/x/crypto/nacl/secretbox"
	"salsa.debian.org/vasudev/gospake2"

	transport "github.com/oioio-space/inkwell/protocol"
	p "github.com/oioio-space/inkwell/protocol/invite"

	"github.com/oioio-space/inkwell/internal/invite"
)

func testServer(t *testing.T) string {
	t.Helper()
	srv := rendezvousservertest.NewServer()
	t.Cleanup(srv.Close)
	return srv.WebSocketURL()
}

// recorder keeps what an exchange's hooks observe.
type recorder struct {
	mu  sync.Mutex
	obs []invite.Observed
}

func (r *recorder) Observe(o invite.Observed) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.obs = append(r.obs, o)
}

func (r *recorder) all() []invite.Observed {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]invite.Observed(nil), r.obs...)
}

// find returns the first observation that matches, waiting up to 10 s for it.
func (r *recorder) find(t *testing.T, match func(invite.Observed) bool) invite.Observed {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		for _, o := range r.all() {
			if match(o) {
				return o
			}
		}
	}
	t.Fatal("never observed")
	return invite.Observed{}
}

func what(role, w string) func(invite.Observed) bool {
	return func(o invite.Observed) bool { return o.Role == role && o.What == w }
}

// waitDone returns the offer's result, failing after 10 s.
func waitDone(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("the offer never ended")
		return nil
	}
}

func TestWormholeV2RoundTrip(t *testing.T) {
	w := invite.Wormhole{RendezvousURL: testServer(t)}
	ctx, cancel := withTimeout(t)
	defer cancel()
	pin := [32]byte{1, 2, 3}
	// A ticket v1, and a ticket v2 whose pin travels with it (spec §8.4.2).
	for _, want := range []invite.AnyTicket{{Ticket: sampleTicket()}, {Ticket: sampleTicket(), Pin: &pin}} {
		code, done, err := w.Offer(ctx, want)
		if err != nil {
			t.Fatalf("Offer() = %v", err)
		}
		got, err := w.Fetch(ctx, code)
		if err != nil {
			t.Fatalf("Fetch(%q) = %v", code, err)
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Fetch() mismatch (-want +got):\n%s", diff)
		}
		if err := waitDone(t, done); err != nil {
			t.Errorf("done = %v, want nil once received", err)
		}
	}
}

// TestWormholeV2RefusesV1Peer: wormhole-william's own client on the v2 AppID (an old or foreign client) is refused at
// the version phase, both ways, and no ticket travels (spec §8.4.7).
func TestWormholeV2RefusesV1Peer(t *testing.T) {
	url := testServer(t)
	w := invite.Wormhole{RendezvousURL: url}
	old := &wormhole.Client{AppID: invite.AppID, RendezvousURL: url}
	ctx, cancel := withTimeout(t)
	defer cancel()

	// Our joiner against its sender.
	code := p.NewCode("31", [3]byte{1, 2, 3})
	_, _, err := old.SendText(ctx, sampleTicket().Text(), wormhole.WithCode(code))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Fetch(ctx, code); !errors.Is(err, invite.ErrNeedsUpdate) {
		t.Errorf("Fetch against wormhole-william = %v, want ErrNeedsUpdate", err)
	}

	// Our host against its receiver.
	code, done, err := w.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	go func() {
		msg, err := old.Receive(ctx, code)
		if err != nil {
			got <- ""
			return
		}
		b, _ := io.ReadAll(msg)
		got <- string(b)
	}()
	if err := waitDone(t, done); !errors.Is(err, invite.ErrNeedsUpdate) {
		t.Errorf("Offer against wormhole-william: done = %v, want ErrNeedsUpdate", err)
	}
	if s := <-got; strings.Contains(s, "inkwell1:") {
		t.Errorf("wormhole-william received a ticket: %q", s)
	}
}

func TestWormholeV2WrongCode(t *testing.T) {
	w := invite.Wormhole{RendezvousURL: testServer(t)}
	ctx, cancel := withTimeout(t)
	defer cancel()
	code, done, err := w.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	nameplate, words, err := p.ParseCode(code)
	if err != nil {
		t.Fatal(err)
	}
	words[2]++
	if _, err := w.Fetch(ctx, p.NewCode(nameplate, words)); !errors.Is(err, invite.ErrWrongCode) {
		t.Errorf("Fetch(wrong code) = %v, want ErrWrongCode", err)
	}
	if err := waitDone(t, done); !errors.Is(err, invite.ErrWrongCode) {
		t.Errorf("done = %v, want ErrWrongCode", err)
	}
}

// TestWormholeV2RefusesTamperedKEMCiphertext: a server that knows K (a broken PAKE) flips a byte of enc in the
// Sealed: the joiner gets ErrSealedTicket and no ticket.
func TestWormholeV2RefusesTamperedKEMCiphertext(t *testing.T) {
	url := testServer(t)
	host := invite.Wormhole{RendezvousURL: url}
	joiner := invite.WithHooks(host, &invite.Hooks{Incoming: func(role, phase string, plain []byte) []byte {
		if phase == "0" && len(plain) == p.SealedMessageSize {
			plain = bytes.Clone(plain)
			plain[1+10] ^= 0x01
		}
		return plain
	}})
	ctx, cancel := withTimeout(t)
	defer cancel()
	code, _, err := host.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	got, err := joiner.Fetch(ctx, code)
	if !errors.Is(err, invite.ErrSealedTicket) {
		t.Errorf("Fetch(tampered enc) = %v, want ErrSealedTicket", err)
	}
	if got.Text() == sampleTicket().Text() {
		t.Error("a ticket was returned")
	}
}

// TestWormholeV2RejectsSwappedKey: a server that knows K replaces the joiner's Key by its own: the host seals to that
// key with T over that key, and the joiner refuses the Sealed.
func TestWormholeV2RejectsSwappedKey(t *testing.T) {
	url := testServer(t)
	mitm, err := p.GenerateJoinerKey()
	if err != nil {
		t.Fatal(err)
	}
	host := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{Incoming: func(role, phase string, plain []byte) []byte {
		if phase == "0" && len(plain) == p.KeyMessageSize {
			return p.KeyMessage(mitm.PublicKey())
		}
		return plain
	}})
	joiner := invite.Wormhole{RendezvousURL: url}
	ctx, cancel := withTimeout(t)
	defer cancel()
	code, _, err := host.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := joiner.Fetch(ctx, code); !errors.Is(err, invite.ErrSealedTicket) {
		t.Errorf("Fetch(swapped key) = %v, want ErrSealedTicket", err)
	}
}

// phaseKey is magic-wormhole's Kp(side, phase), written here from the spec (§8.4.1).
func phaseKey(t *testing.T, k []byte, side, phase string) *[32]byte {
	t.Helper()
	s, ph := sha256.Sum256([]byte(side)), sha256.Sum256([]byte(phase))
	var out [32]byte
	if _, err := io.ReadFull(hkdf.New(sha256.New, k, nil, []byte("wormhole:phase:"+string(s[:])+string(ph[:]))), out[:]); err != nil {
		t.Fatal(err)
	}
	return &out
}

func openBox(body string, key *[32]byte) ([]byte, bool) {
	b, err := hex.DecodeString(body)
	if err != nil || len(b) < 24 {
		return nil, false
	}
	var nonce [24]byte
	copy(nonce[:], b)
	return secretbox.Open(nil, b[24:], &nonce, key)
}

// TestInviteV2SealsTicketUnderBothKeys (plan T8): the recorded Sealed body gives the ticket only with both K and the
// joiner's X-Wing key: K alone opens the outer box but not the Sealed, the X-Wing key alone opens nothing.
func TestInviteV2SealsTicketUnderBothKeys(t *testing.T) {
	rec := &recorder{}
	w := invite.WithHooks(invite.Wormhole{RendezvousURL: testServer(t)}, &invite.Hooks{Observe: rec.Observe})
	ctx, cancel := withTimeout(t)
	defer cancel()
	code, done, err := w.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Fetch(ctx, code); err != nil {
		t.Fatal(err)
	}
	if err := waitDone(t, done); err != nil {
		t.Fatal(err)
	}
	k := rec.find(t, what("host", "k")).K
	key := rec.find(t, what("joiner", "key")).Key
	tr := rec.find(t, what("joiner", "transcript")).Transcript
	wire := rec.find(t, func(o invite.Observed) bool {
		return o.Role == "host" && o.What == "add" && o.Phase == "0" && len(o.Body) == transport.InviteSealedBody
	})
	other, err := p.GenerateJoinerKey()
	if err != nil {
		t.Fatal(err)
	}
	sealed, ok := openBox(wire.Body, phaseKey(t, k, wire.Side, "0"))
	if !ok {
		t.Fatal("the Sealed body does not open under K's phase key: it left without its outer box")
	}
	if _, err := p.OpenSealedTicket(sealed, other, tr, k); !errors.Is(err, p.ErrSealedTicket) {
		t.Errorf("K alone (another X-Wing key): %v, want ErrSealedTicket", err)
	}
	wrongK := bytes.Repeat([]byte{1}, 32)
	if _, ok := openBox(wire.Body, phaseKey(t, wrongK, wire.Side, "0")); ok {
		t.Error("the outer box opened without K")
	}
	if _, err := p.OpenSealedTicket(sealed, key, tr, wrongK); !errors.Is(err, p.ErrSealedTicket) {
		t.Errorf("the X-Wing key alone (another K): %v, want ErrSealedTicket", err)
	}
	raw, _ := hex.DecodeString(wire.Body)
	if _, err := p.OpenSealedTicket(raw, key, tr, k); err == nil {
		t.Error("the wire body is itself a Sealed message")
	}
	got, err := p.OpenSealedTicket(sealed, key, tr, k)
	if err != nil || got.Text() != sampleTicket().Text() {
		t.Errorf("both keys: %v, %v", got.Text(), err)
	}
}

// TestWormholeV2RefusesReplayedPhase: a second, different body for the joiner's phase "0" (the same Key sealed
// twice under two nonces) is malformed for the host.
func TestWormholeV2RefusesReplayedPhase(t *testing.T) {
	url := testServer(t)
	host := invite.Wormhole{RendezvousURL: url}
	joiner := invite.WithHooks(host, &invite.Hooks{Outgoing: func(role, phase string, plain []byte) [][]byte {
		if phase == "0" {
			return [][]byte{plain, plain}
		}
		return [][]byte{plain}
	}})
	ctx, cancel := withTimeout(t)
	defer cancel()
	code, done, err := host.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = joiner.Fetch(ctx, code)
	if err := waitDone(t, done); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("done = %v, want ErrMalformed", err)
	}
}

// fakeServer is a mailbox server that sends welcome and, once the client's bind has arrived, what send writes: as a
// real server answers requests, so the bounds are met by the read loop of a mailbox dialMailbox returned.
func fakeServer(t *testing.T, send func(ctx context.Context, c *websocket.Conn)) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		_ = c.Write(ctx, websocket.MessageText, []byte(`{"type":"welcome","welcome":{}}`))
		if _, _, err := c.Read(ctx); err != nil { // the bind
			return
		}
		go func() { // read and drop the client's requests until it leaves
			defer cancel()
			for {
				if _, _, err := c.Read(ctx); err != nil {
					return
				}
			}
		}()
		send(ctx, c)
		<-ctx.Done()
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func dialFake(t *testing.T, url string) *invite.Mailbox {
	t.Helper()
	ctx, cancel := withTimeout(t)
	defer cancel()
	m, err := invite.DialMailbox(ctx, url, invite.AppID, "0123456789")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { invite.CloseMailbox(m) })
	return m
}

// ack is a valid server frame of n bytes.
func ack(n int) []byte {
	b := []byte(`{"type":"ack","id":""}`)
	return append(b[:len(b)-2], append([]byte(strings.Repeat("a", n-len(b))), `"}`...)...)
}

// TestMailboxFrameOverReadLimitCloses: a frame of 8192 bytes passes, one of 8193 closes the exchange (spec §8.4.5).
func TestMailboxFrameOverReadLimitCloses(t *testing.T) {
	ok := dialFake(t, fakeServer(t, func(ctx context.Context, c *websocket.Conn) {
		_ = c.Write(ctx, websocket.MessageText, ack(transport.MaxRendezvousFrame))
	}))
	if err := invite.MailboxEnded(ok, 500*time.Millisecond); err != nil {
		t.Errorf("a frame of %d bytes ended the exchange: %v", transport.MaxRendezvousFrame, err)
	}
	big := dialFake(t, fakeServer(t, func(ctx context.Context, c *websocket.Conn) {
		_ = c.Write(ctx, websocket.MessageText, ack(transport.MaxRendezvousFrame+1))
	}))
	if err := invite.MailboxEnded(big, 5*time.Second); !errors.Is(err, invite.ErrRendezvous) {
		t.Errorf("a frame of %d bytes: %v, want ErrRendezvous", transport.MaxRendezvousFrame+1, err)
	}
}

// TestMailboxFrameCountCapped: the 65th frame of an exchange (acks, pongs, unknown kinds, all counted) ends it.
func TestMailboxFrameCountCapped(t *testing.T) {
	m := dialFake(t, fakeServer(t, func(ctx context.Context, c *websocket.Conn) {
		for i := range transport.MaxRendezvousFrames { // with the welcome: 65 frames
			typ := []string{"ack", "pong", "unknown-kind"}[i%3]
			_ = c.Write(ctx, websocket.MessageText, []byte(`{"type":"`+typ+`"}`))
		}
	}))
	if err := invite.MailboxEnded(m, 5*time.Second); !errors.Is(err, invite.ErrRendezvous) {
		t.Errorf("65 frames: %v, want ErrRendezvous", err)
	}
	if err := invite.TakeFrames(make([]int, transport.MaxRendezvousFrames)); err != nil {
		t.Errorf("64 frames: %v, want nil", err)
	}
}

// TestMailboxByteBudgetCapped: 65 537 bytes of frames, each under 8192, end the exchange.
func TestMailboxByteBudgetCapped(t *testing.T) {
	m := dialFake(t, fakeServer(t, func(ctx context.Context, c *websocket.Conn) {
		for range 9 {
			_ = c.Write(ctx, websocket.MessageText, ack(8000))
		}
	}))
	if err := invite.MailboxEnded(m, 5*time.Second); !errors.Is(err, invite.ErrRendezvous) {
		t.Errorf("72 000 bytes: %v, want ErrRendezvous", err)
	}
	if err := invite.TakeFrames([]int{transport.MaxRendezvousBytes - 100, 101}); !errors.Is(err, invite.ErrRendezvous) {
		t.Errorf("65 537 bytes: %v, want ErrRendezvous", err)
	}
}

// TestMailboxSendAfterEndReportsCause: once the read loop has ended the exchange (here on the byte budget), a request
// fails with the loop's reason, not with the write on the connection the loop closed. A server that breaks a bound
// before the client's bind makes dialMailbox fail the same way.
func TestMailboxSendAfterEndReportsCause(t *testing.T) {
	m := dialFake(t, fakeServer(t, func(ctx context.Context, c *websocket.Conn) {
		for range 9 {
			_ = c.Write(ctx, websocket.MessageText, ack(8000))
		}
	}))
	ended := invite.MailboxEnded(m, 5*time.Second)
	if !errors.Is(ended, invite.ErrRendezvous) {
		t.Fatalf("72 000 bytes: %v, want ErrRendezvous", ended)
	}
	if err := invite.AddMessage(t.Context(), m, "0", "00"); !errors.Is(err, ended) {
		t.Errorf("AddMessage after the end = %v, want the read loop's %v", err, ended)
	}
}

// TestCanceledRequestKeepsClosingHandshake: a request whose context has ended fails with the context's error and
// leaves the connection alone, so close still ends it with the WebSocket's closing handshake: the server never sees
// an abrupt drop (one right after an add crashed wormhole-william's test server, 2026-12-06). The context decides
// whether a request is sent, never how the connection ends.
func TestCanceledRequestKeepsClosingHandshake(t *testing.T) {
	ended := make(chan websocket.StatusCode, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		for {
			if _, _, err := c.Read(r.Context()); err != nil {
				ended <- websocket.CloseStatus(err) // -1 for a connection dropped without the handshake
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	for i := range 32 { // the WebSocket picks at random between a canceled context and its write lock
		m := dialFake(t, url)
		if err := invite.AddMessage(canceled, m, "x", "00"); !errors.Is(err, context.Canceled) {
			t.Errorf("attempt %d: AddMessage(canceled) = %v, want context.Canceled", i, err)
		}
		invite.CloseMailbox(m)
		if got := <-ended; got != websocket.StatusNormalClosure {
			t.Fatalf("attempt %d: the server saw the connection end with %v, want the closing handshake (%v)",
				i, got, websocket.StatusNormalClosure)
		}
	}
}

// TestDefaultRendezvousIsTLS: the default server is wss://relay.magic-wormhole.io/v1; ws:// is refused outside the
// loopback.
func TestDefaultRendezvousIsTLS(t *testing.T) {
	if invite.DefaultRendezvousURL != "wss://relay.magic-wormhole.io/v1" {
		t.Errorf("DefaultRendezvousURL = %q", invite.DefaultRendezvousURL)
	}
	for url, ok := range map[string]bool{
		"wss://relay.magic-wormhole.io/v1": true, "ws://127.0.0.1:4000/v1": true, "ws://[::1]:4000/v1": true,
		"ws://localhost:4000/v1": true, "ws://relay.magic-wormhole.io:4000/v1": false, "http://example.org/": false,
	} {
		if err := invite.CheckURL(url); (err == nil) != ok {
			t.Errorf("CheckURL(%q) = %v", url, err)
		}
	}
	ctx, cancel := withTimeout(t)
	defer cancel()
	w := invite.Wormhole{RendezvousURL: "ws://relay.magic-wormhole.io:4000/v1"}
	if _, _, err := w.Offer(ctx, sampleTicket()); !errors.Is(err, invite.ErrRendezvous) {
		t.Errorf("Offer over ws:// = %v, want ErrRendezvous", err)
	}
}

// TestWormholeV2HostAbandonsSilentJoiner: a joiner that sends pake then nothing: after T_pair (a timer the test
// fires) the host's done is ErrPeerSilent.
func TestWormholeV2HostAbandonsSilentJoiner(t *testing.T) {
	url := testServer(t)
	fire := make(chan time.Time, 2)
	var asked []time.Duration
	var mu sync.Mutex
	rec := &recorder{}
	host := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{
		Observe: rec.Observe,
		Timer: func(d time.Duration) <-chan time.Time {
			mu.Lock()
			asked = append(asked, d)
			mu.Unlock()
			return fire
		},
	})
	joiner := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{Outgoing: func(string, string, []byte) [][]byte {
		return nil // silent after its pake
	}})
	ctx, cancel := withTimeout(t)
	defer cancel()
	code, done, err := host.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	jctx, jcancel := context.WithCancel(ctx)
	defer jcancel()
	go func() { _, _ = joiner.Fetch(jctx, code) }()
	rec.find(t, what("host", "k"))
	fire <- time.Now()
	if err := waitDone(t, done); !errors.Is(err, invite.ErrPeerSilent) {
		t.Errorf("done = %v, want ErrPeerSilent", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(asked) == 0 || asked[0] != transport.InvitePeerSilence {
		t.Errorf("T_pair asked %v, want %v", asked, transport.InvitePeerSilence)
	}
}

// TestWormholeV2JoinerSendsKeyAtOnce: the joiner sends its version and its Key before the host's version reaches it
// (here never: the host's version is dropped).
func TestWormholeV2JoinerSendsKeyAtOnce(t *testing.T) {
	url := testServer(t)
	rec := &recorder{}
	host := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{Outgoing: func(_, phase string, plain []byte) [][]byte {
		if phase == "version" {
			return nil
		}
		return [][]byte{plain}
	}})
	joiner := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{Observe: rec.Observe})
	ctx, cancel := withTimeout(t)
	defer cancel()
	code, _, err := host.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	jctx, jcancel := context.WithCancel(ctx)
	defer jcancel()
	go func() { _, _ = joiner.Fetch(jctx, code) }()
	for _, phase := range []string{"version", "0"} {
		rec.find(t, func(o invite.Observed) bool { return o.Role == "joiner" && o.What == "add" && o.Phase == phase })
	}
}

// TestWormholeV2HostSendsNothingAfterSealed: after Sealed, a malformed phase "1" makes the host close: ErrMalformed,
// and no host message follows the Sealed (no Abort after Sealed, spec §8.4.3).
func TestWormholeV2HostSendsNothingAfterSealed(t *testing.T) {
	url := testServer(t)
	rec := &recorder{}
	host := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{Observe: rec.Observe})
	joiner := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{Outgoing: func(_, phase string, plain []byte) [][]byte {
		if phase == "1" {
			return [][]byte{{0x09}}
		}
		return [][]byte{plain}
	}})
	ctx, cancel := withTimeout(t)
	defer cancel()
	code, done, err := host.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = joiner.Fetch(ctx, code)
	if err := waitDone(t, done); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("done = %v, want ErrMalformed", err)
	}
	sealed := false
	for _, o := range rec.all() {
		if o.Role != "host" || o.What != "add" {
			continue
		}
		if sealed {
			t.Errorf("the host sent phase %s after Sealed", o.Phase)
		}
		sealed = sealed || (o.Phase == "0" && len(o.Body) == transport.InviteSealedBody)
	}
	if !sealed {
		t.Error("the host never sealed")
	}
}

// TestWormholeV2RefusesReflectedPake: the server echoes the host's own pake under the joiner's side: malformed.
func TestWormholeV2RefusesReflectedPake(t *testing.T) {
	url := testServer(t)
	host := invite.Wormhole{RendezvousURL: url}
	joiner := invite.WithHooks(host, &invite.Hooks{ExtraPake: func(_ string, peerPake []byte) string {
		return p.PakeBody(peerPake)
	}})
	ctx, cancel := withTimeout(t)
	defer cancel()
	code, done, err := host.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = joiner.Fetch(ctx, code)
	if err := waitDone(t, done); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("done = %v, want ErrMalformed", err)
	}
}

// hostile opens the host's mailbox as another client, without claiming its nameplate.
func hostile(t *testing.T, url, side, mailbox string) *invite.Mailbox {
	t.Helper()
	ctx, cancel := withTimeout(t)
	defer cancel()
	m, err := invite.DialMailbox(ctx, url, invite.AppID, side)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { invite.CloseMailbox(m) })
	if err := invite.OpenMailbox(ctx, m, mailbox); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestWormholeV2CountsEveryForeignMessage: ignored phases, identical replays and a malformed side all count toward
// the 8 messages: the 9th is malformed.
func TestWormholeV2CountsEveryForeignMessage(t *testing.T) {
	url := testServer(t)
	rec := &recorder{}
	host := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{Observe: rec.Observe})
	ctx, cancel := withTimeout(t)
	defer cancel()
	_, done, err := host.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	mbox := rec.find(t, what("host", "mailbox")).Mailbox
	a := hostile(t, url, "aaaaaaaaaa", mbox)
	b := hostile(t, url, "NOT-A-SIDE", mbox)
	for i := range 9 {
		m, phase, body := a, "x-ignored", "00"
		switch i % 3 {
		case 1:
			phase, body = "replayed", "11"
		case 2:
			m = b
		}
		if err := invite.AddMessage(ctx, m, phase, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := waitDone(t, done); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("done = %v, want ErrMalformed", err)
	}
}

// TestWormholeV2PeerSideIsFirstValidPake: a valid pake from a malformed side and a malformed pake from a well-formed
// side are ignored; the peer is the first valid pake's side, and the exchange succeeds.
func TestWormholeV2PeerSideIsFirstValidPake(t *testing.T) {
	url := testServer(t)
	rec := &recorder{}
	host := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{Observe: rec.Observe})
	ctx, cancel := withTimeout(t)
	defer cancel()
	code, done, err := host.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	mbox := rec.find(t, what("host", "mailbox")).Mailbox
	guess := gospake2.SPAKE2Symmetric(gospake2.NewPassword("1-guess-guess-guess"), gospake2.NewIdentityS(invite.AppID))
	if err := invite.AddMessage(ctx, hostile(t, url, "BAD SIDE!!", mbox), "pake", p.PakeBody(guess.Start())); err != nil {
		t.Fatal(err)
	}
	asym := append([]byte{0x41}, make([]byte, 32)...)
	if err := invite.AddMessage(ctx, hostile(t, url, "bbbbbbbbbb", mbox), "pake", p.PakeBody(asym)); err != nil {
		t.Fatal(err)
	}
	got, err := invite.Wormhole{RendezvousURL: url}.Fetch(ctx, code)
	if err != nil || got.Text() != sampleTicket().Text() {
		t.Fatalf("Fetch() = %v, %v", got.Text(), err)
	}
	if err := waitDone(t, done); err != nil {
		t.Errorf("done = %v, want nil", err)
	}
}

// TestOfferCodeHasThreeWords (decision D8): every code is a nameplate and three PGP words, odd, even, odd; a two-word
// code is refused before any exchange.
func TestOfferCodeHasThreeWords(t *testing.T) {
	w := invite.Wormhole{RendezvousURL: testServer(t)}
	shape := regexp.MustCompile(`^[0-9]+-[a-z]+-[a-z]+-[a-z]+$`)
	for range 8 {
		ctx, cancel := withTimeout(t)
		code, done, err := w.Offer(ctx, sampleTicket())
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		if _, _, err := p.ParseCode(code); err != nil || !shape.MatchString(code) {
			t.Errorf("code %q: %v", code, err)
		}
		cancel()
		if err := waitDone(t, done); !errors.Is(err, context.Canceled) {
			t.Errorf("withdrawn offer: done = %v, want context.Canceled", err)
		}
	}
	never := invite.Wormhole{RendezvousURL: "ws://127.0.0.1:1/v1"} // any dial would fail with ErrRendezvous
	ctx, cancel := withTimeout(t)
	defer cancel()
	if _, err := never.Fetch(ctx, "7-adroitness-absurd"); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("Fetch(two words) = %v, want ErrMalformed", err)
	}
}

func TestWormholeOfferCancel(t *testing.T) {
	w := invite.Wormhole{RendezvousURL: testServer(t)}
	offerCtx, withdraw := withTimeout(t)
	_, done, err := w.Offer(offerCtx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	withdraw()
	select {
	case err := <-done:
		if err == nil {
			t.Error("done = nil after the offer was withdrawn")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("done never fired after cancel")
	}
}

func TestLooksLikeCode(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"7-adroitness-absurd-aftermath", true},
		{" 12-a-b-c ", true},
		{"inkwell1:ABCD", false},
		{"guitarist-revenge", false},
		{"7-", false},
		{"", false},
		{"/ip4/1.2.3.4", false},
	}
	for _, tt := range tests {
		if got := invite.LooksLikeCode(tt.in); got != tt.want {
			t.Errorf("LooksLikeCode(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func FuzzMailboxFrames(f *testing.F) {
	for _, s := range []string{
		`{"type":"welcome","welcome":{}}`, `{"type":"message","side":"0123456789","phase":"pake","body":"00"}`,
		`{"type":"error","error":"crowded"}`, `{}`, `[]`, `{"type":1}`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		err := invite.DecodeFrame(b)
		if err != nil && !errors.Is(err, invite.ErrRendezvous) {
			t.Fatalf("unclassified error %v", err)
		}
		sizes := []int{len(b) % 9000, 8192, 8192}
		if err := invite.TakeFrames(sizes); err != nil {
			t.Fatalf("three frames refused: %v", err)
		}
	})
}

// joinerAdds returns the phases the joiner added after its pake.
func joinerAdds(rec *recorder) []string {
	var out []string
	for _, o := range rec.all() {
		if o.Role == "joiner" && o.What == "add" && o.Phase != "pake" {
			out = append(out, o.Phase)
		}
	}
	return out
}

// TestJoinerSendsNothingAfterHostAbort: an Abort received ends the exchange; the joiner answers it with nothing
// (spec §8.4.3; InvitationCode.tla C2, « rien après un Abort »).
func TestJoinerSendsNothingAfterHostAbort(t *testing.T) {
	url := testServer(t)
	host := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{Incoming: func(_, phase string, plain []byte) []byte {
		if phase == "version" {
			return []byte(`{"app_versions":{}}`) // the host sees another version: Abort Update at its phase "0"
		}
		return plain
	}})
	rec := &recorder{}
	joiner := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{Observe: rec.Observe})
	ctx, cancel := withTimeout(t)
	defer cancel()
	code, done, err := host.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := joiner.Fetch(ctx, code); !errors.Is(err, invite.ErrNeedsUpdate) {
		t.Errorf("Fetch() = %v, want ErrNeedsUpdate (the host's Abort)", err)
	}
	if err := waitDone(t, done); !errors.Is(err, invite.ErrNeedsUpdate) {
		t.Errorf("done = %v, want ErrNeedsUpdate", err)
	}
	if got := joinerAdds(rec); !slices.Equal(got, []string{"version", "0"}) {
		t.Errorf("the joiner added %v, want only its version and Key", got)
	}
}

// TestJoinerAbortsOnlyAfterItsKey: a joiner that fails before it has sent its version and Key sends no Abort (the
// host waits for its version, not for a phase "1"; spec §8.4.3).
func TestJoinerAbortsOnlyAfterItsKey(t *testing.T) {
	url := testServer(t)
	rec := &recorder{}
	broken := errors.New("no randomness")
	joiner := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{
		Observe: rec.Observe,
		NewKey:  func() (*p.JoinerKey, error) { return nil, broken },
	})
	ctx, cancel := withTimeout(t)
	defer cancel()
	code, _, err := invite.Wormhole{RendezvousURL: url}.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := joiner.Fetch(ctx, code); !errors.Is(err, broken) {
		t.Errorf("Fetch() = %v, want the key failure", err)
	}
	if got := joinerAdds(rec); len(got) != 0 {
		t.Errorf("the joiner added %v before its Key, want nothing", got)
	}
}

// TestJoinerGivesUpAfterThirtySeconds: the joiner's own timer (spec §8.4.3: the joiner gives up 30 s after the code
// was typed; InvitationCode.tla's joiner timer) ends a wait for the host, whatever the caller's context: here the
// host's phase "0" never comes and the test fires the timer.
func TestJoinerGivesUpAfterThirtySeconds(t *testing.T) {
	url := testServer(t)
	host := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{Outgoing: func(_, phase string, plain []byte) [][]byte {
		if phase == "0" {
			return nil
		}
		return [][]byte{plain}
	}})
	fire := make(chan time.Time, 1)
	var asked []time.Duration
	var mu sync.Mutex
	rec := &recorder{}
	joiner := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{
		Observe: rec.Observe,
		Timer: func(d time.Duration) <-chan time.Time {
			mu.Lock()
			asked = append(asked, d)
			mu.Unlock()
			return fire
		},
	})
	ctx, cancel := withTimeout(t)
	defer cancel()
	code, _, err := host.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	res := make(chan error, 1)
	go func() {
		_, err := joiner.Fetch(context.Background(), code) // no deadline from the caller
		res <- err
	}()
	rec.find(t, func(o invite.Observed) bool { return o.Role == "joiner" && o.What == "add" && o.Phase == "0" })
	fire <- time.Now()
	select {
	case err := <-res:
		if !errors.Is(err, invite.ErrPeerSilent) {
			t.Errorf("Fetch() = %v, want ErrPeerSilent", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the joiner never gave up")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || asked[0] != transport.InviteFetchTimeout {
		t.Errorf("joiner timer asked %v, want one of %v", asked, transport.InviteFetchTimeout)
	}
}

// TestWrongCodeIsKnownFromTheHostVersion: a wrong code ends with « scary » and no message at the host's phase "0"
// (spec §8.4.4, first row). This is no oracle: the joiner already learns the guess failed from the host's version
// phase, which does not open under its K, before any phase "0"; and the code is spent either way (one exchange per
// code, §8.4.1).
func TestWrongCodeIsKnownFromTheHostVersion(t *testing.T) {
	url := testServer(t)
	rec := &recorder{}
	host := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{Observe: rec.Observe})
	joiner := invite.WithHooks(invite.Wormhole{RendezvousURL: url}, &invite.Hooks{Observe: rec.Observe})
	ctx, cancel := withTimeout(t)
	defer cancel()
	code, done, err := host.Offer(ctx, sampleTicket())
	if err != nil {
		t.Fatal(err)
	}
	nameplate, words, _ := p.ParseCode(code)
	words[0]++
	if _, err := joiner.Fetch(ctx, p.NewCode(nameplate, words)); !errors.Is(err, invite.ErrWrongCode) {
		t.Errorf("Fetch(wrong code) = %v, want ErrWrongCode", err)
	}
	if err := waitDone(t, done); !errors.Is(err, invite.ErrWrongCode) {
		t.Errorf("done = %v, want ErrWrongCode", err)
	}
	for _, o := range rec.all() {
		if o.What == "add" && (o.Phase == "0" && o.Role == "host" || o.Phase == "1") {
			t.Errorf("%s added phase %s after a wrong code", o.Role, o.Phase)
		}
	}
}
