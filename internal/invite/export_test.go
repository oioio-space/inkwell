package invite

import (
	"context"
	"time"
)

// DecisionsWaiting returns how many requests of h wait for its admission lock, for the tests of rule IV-3.
func DecisionsWaiting(h *Host) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.waiting
}

// MaxTickets is the bound of the open invitations of a host.
const MaxTickets = maxTickets

// WelcomeBuilds returns how many times h encoded a Welcome, for the test of review finding 1.
func WelcomeBuilds(h *Host) int64 { return h.builds.Load() }

// Hooks lets a test play a server that knows K, observe an exchange or drive T_pair.
type Hooks = hooks

// WithHooks returns w with h.
func WithHooks(w Wormhole, h *Hooks) Wormhole {
	w.hooks = h
	return w
}

// Mailbox is a raw client of the mailbox server, for the tests of the bounds and of hostile clients.
type Mailbox = mailbox

// DialMailbox connects and binds side to appID.
var DialMailbox = dialMailbox

// OpenMailbox opens a mailbox by its id, without claiming its nameplate (a client that knows the id).
func OpenMailbox(ctx context.Context, m *Mailbox, id string) error {
	return m.send(ctx, map[string]any{"type": "open", "mailbox": id})
}

// AddMessage posts body at phase.
func AddMessage(ctx context.Context, m *Mailbox, phase, body string) error {
	return m.add(ctx, phase, body)
}

// MailboxEnded waits for the read loop to end and returns why, or nil after timeout.
func MailboxEnded(m *Mailbox, timeout time.Duration) error {
	select {
	case <-m.done:
		return m.failure()
	case <-time.After(timeout):
		return nil
	}
}

// CloseMailbox drops the connection.
func CloseMailbox(m *Mailbox) { m.close() }

// DecodeFrame reads one frame of the server.
func DecodeFrame(b []byte) error {
	_, err := decodeFrame(b)
	return err
}

// TakeFrames charges frames of the given sizes to a fresh budget and returns the first error.
func TakeFrames(sizes []int) error {
	var b frameBudget
	for _, n := range sizes {
		if err := b.take(n); err != nil {
			return err
		}
	}
	return nil
}

// CheckURL refuses a rendezvous URL that is not wss://, but for ws:// to the loopback.
var CheckURL = checkURL
