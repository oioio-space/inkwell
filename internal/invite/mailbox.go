package invite

// inkwell's own client of magic-wormhole's mailbox server (spec §8.4.1, §8.4.5): JSON frames over a WebSocket, read
// by one loop under the bounds of §8.4.5. wormhole-william's rendezvous.Client is not used: it keeps every frame it
// receives until it ends, under the WebSocket's default read limit of 32 KiB (ADR 0032, amendment PQ1e).

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync"

	"github.com/coder/websocket"

	transport "github.com/oioio-space/inkwell/protocol"
)

// DefaultRendezvousURL is the public magic-wormhole mailbox server, over TLS (spec §8.4.1).
const DefaultRendezvousURL = "wss://relay.magic-wormhole.io/v1"

// ErrRendezvous marks a mailbox server that broke a bound of spec §8.4.5 or its protocol, or a connection to it
// that failed: the exchange ends.
var ErrRendezvous = errors.New("invite: rendezvous server")

// errRedirected marks a handshake the server answered with a redirect (3xx), never followed: the URL checkURL
// accepted is the only one dialed (spec §8.4.1). It is an [ErrRendezvous].
var errRedirected = fmt.Errorf("%w: redirect refused", ErrRendezvous)

// rendezvousClient makes the handshake and never follows a redirect: CheckRedirect keeps the 3xx answer, which the
// dial then refuses (spec §8.4.1). coder/websocket's Dial wraps CheckRedirect but returns what it returns.
var rendezvousClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}}

// frame is a message from the mailbox server; only the fields inkwell reads.
type frame struct {
	Type      string `json:"type"`
	Nameplate string `json:"nameplate"`
	Mailbox   string `json:"mailbox"`
	Side      string `json:"side"`
	Phase     string `json:"phase"`
	Body      string `json:"body"`
	Error     string `json:"error"`
}

// decodeFrame reads one frame of the server: a JSON object with a string type.
func decodeFrame(b []byte) (frame, error) {
	var f frame
	if err := json.Unmarshal(b, &f); err != nil || f.Type == "" {
		return frame{}, fmt.Errorf("%w: frame is not a typed JSON object", ErrRendezvous)
	}
	return f, nil
}

// frameBudget counts what an exchange reads from the server (spec §8.4.5).
type frameBudget struct {
	frames, bytes int
}

// take accounts for one frame of n bytes, and reports a bound it passes.
func (b *frameBudget) take(n int) error {
	b.frames++
	b.bytes += n
	switch { // a frame above MaxRendezvousFrame never gets here: the WebSocket's read limit refuses it
	case b.frames > transport.MaxRendezvousFrames:
		return fmt.Errorf("%w: more than %d frames", ErrRendezvous, transport.MaxRendezvousFrames)
	case b.bytes > transport.MaxRendezvousBytes:
		return fmt.Errorf("%w: more than %d bytes", ErrRendezvous, transport.MaxRendezvousBytes)
	}
	return nil
}

// checkURL refuses a rendezvous URL that is not wss://, but for ws:// to a loopback address (tests).
func checkURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: URL: %v", ErrRendezvous, err) //nolint:errorlint // the cause is not API.
	}
	switch u.Scheme {
	case "wss":
		return nil
	case "ws":
		if h := u.Hostname(); h == "localhost" || net.ParseIP(h).IsLoopback() {
			return nil
		}
	}
	return fmt.Errorf("%w: %s:// outside the loopback, wss:// only", ErrRendezvous, u.Scheme)
}

// mailbox is one connection to the server, for one exchange.
type mailbox struct {
	conn *websocket.Conn
	side string

	// replies receives the frames a request waits for; messages the mailbox's messages. Both are buffered for the
	// whole budget, so the read loop never blocks on them.
	replies  chan frame
	messages chan frame

	mu       sync.Mutex
	err      error         // why the read loop ended
	done     chan struct{} // closed when the read loop has ended
	quit     chan struct{} // closed by close: the read loop never waits on a channel after it
	quitOnce sync.Once
}

// dialMailbox connects to the server at rawURL, binds side to appID and starts the read loop.
func dialMailbox(ctx context.Context, rawURL, appID, side string) (*mailbox, error) {
	if err := checkURL(rawURL); err != nil {
		return nil, err
	}
	conn, resp, err := websocket.Dial(ctx, rawURL, &websocket.DialOptions{HTTPClient: rendezvousClient})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	switch {
	case resp != nil && resp.StatusCode/100 == 3: // kept by rendezvousClient, not followed; its Location is never quoted
		return nil, fmt.Errorf("%w: answered %d", errRedirected, resp.StatusCode)
	case err != nil:
		return nil, fmt.Errorf("%w: %v", ErrRendezvous, err) //nolint:errorlint // the cause is not API.
	}
	conn.SetReadLimit(transport.MaxRendezvousFrame)
	m := &mailbox{
		conn: conn, side: side,
		replies:  make(chan frame, transport.MaxRendezvousFrames),
		messages: make(chan frame, transport.MaxRendezvousFrames),
		done:     make(chan struct{}),
		quit:     make(chan struct{}),
	}
	go m.read() // #nosec G118 -- the read loop lives as long as the connection: close() ends it, not a request context
	if err := m.send(ctx, map[string]any{"type": "bind", "appid": appID, "side": side, "client_version": []string{"inkwell", "2"}}); err != nil {
		m.close()
		return nil, err
	}
	return m, nil
}

// read is the only reader of the connection: it counts every frame against the budget and hands each to its channel.
func (m *mailbox) read() {
	var budget frameBudget
	var err error
	// The reason is set before the connection closes, so a request whose write fails on it reports the reason (send);
	// the connection closes before done, so a request after done never writes.
	defer func() {
		m.mu.Lock()
		m.err = err
		m.mu.Unlock()
		_ = m.conn.CloseNow()
		close(m.done)
	}()
	for {
		var b []byte
		if _, b, err = m.conn.Read(context.Background()); err != nil {
			err = fmt.Errorf("%w: %v", ErrRendezvous, err) //nolint:errorlint // the cause is not API.
			return
		}
		if err = budget.take(len(b)); err != nil {
			return
		}
		var f frame
		if f, err = decodeFrame(b); err != nil {
			return
		}
		to := m.replies
		switch f.Type {
		case "message":
			to = m.messages
		case "error":
			err = fmt.Errorf("%w: %s", ErrRendezvous, f.Error)
			return
		}
		select {
		case to <- f:
		case <-m.quit:
			err = fmt.Errorf("%w: closed", ErrRendezvous)
			return
		}
	}
}

// failure is why the read loop ended.
func (m *mailbox) failure() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err == nil {
		return fmt.Errorf("%w: connection closed", ErrRendezvous)
	}
	return m.err
}

// send writes one request. ctx decides whether it is sent, never how the connection ends: a WebSocket write whose
// context ends closes the connection at once, even after the write has completed, so a cancellation would drop it
// without the closing handshake close promises. The write itself is bounded by closeGrace.
func (m *mailbox) send(ctx context.Context, msg map[string]any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeGrace)
	defer cancel()
	id := make([]byte, 2)
	_, _ = rand.Read(id)
	msg["id"] = hex.EncodeToString(id)
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if err := m.conn.Write(ctx, websocket.MessageText, b); err != nil {
		m.mu.Lock()
		ended := m.err // set by the read loop before it closes the connection: then it is the cause
		m.mu.Unlock()
		if ended != nil {
			return ended
		}
		return fmt.Errorf("%w: %v", ErrRendezvous, err) //nolint:errorlint // the cause is not API.
	}
	return nil
}

// await returns the next reply of type typ; acks and other replies are dropped (already counted).
func (m *mailbox) await(ctx context.Context, typ string) (frame, error) {
	for {
		select {
		case f := <-m.replies:
			if f.Type == typ {
				return f, nil
			}
		case <-m.done:
			return frame{}, m.failure()
		case <-ctx.Done():
			return frame{}, ctx.Err()
		}
	}
}

// allocate claims a new nameplate and opens its mailbox; it returns the nameplate and the mailbox.
func (m *mailbox) allocate(ctx context.Context) (nameplate, mailbox string, err error) {
	if err := m.send(ctx, map[string]any{"type": "allocate"}); err != nil {
		return "", "", err
	}
	f, err := m.await(ctx, "allocated")
	if err != nil {
		return "", "", err
	}
	mailbox, err = m.claim(ctx, f.Nameplate)
	return f.Nameplate, mailbox, err
}

// claim claims nameplate and opens its mailbox, which it returns.
func (m *mailbox) claim(ctx context.Context, nameplate string) (string, error) {
	if err := m.send(ctx, map[string]any{"type": "claim", "nameplate": nameplate}); err != nil {
		return "", err
	}
	f, err := m.await(ctx, "claimed")
	if err != nil {
		return "", err
	}
	return f.Mailbox, m.send(ctx, map[string]any{"type": "open", "mailbox": f.Mailbox})
}

// add posts body at phase.
func (m *mailbox) add(ctx context.Context, phase, body string) error {
	return m.send(ctx, map[string]any{"type": "add", "phase": phase, "body": body})
}

// finish releases the nameplate, closes the mailbox with mood and drops the connection.
func (m *mailbox) finish(nameplate, mailboxID, mood string) {
	ctx, cancel := context.WithTimeout(context.Background(), closeGrace)
	defer cancel()
	if nameplate != "" {
		_ = m.send(ctx, map[string]any{"type": "release", "nameplate": nameplate})
	}
	_ = m.send(ctx, map[string]any{"type": "close", "mailbox": mailboxID, "mood": mood})
	m.close()
}

// close ends the connection with the WebSocket's closing handshake (a server may treat an abrupt end as a fault)
// and waits for the read loop.
func (m *mailbox) close() {
	m.quitOnce.Do(func() { close(m.quit) })
	_ = m.conn.Close(websocket.StatusNormalClosure, "")
	<-m.done
}
