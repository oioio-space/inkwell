package invite

// The invitation by code, version 2 (spec §8.4): inkwell runs magic-wormhole's client protocol itself (SPAKE2, the
// phases' secretbox, the moods) on its own mailbox client (mailbox.go), because wormhole-william sends one useful
// message per exchange; the messages inside the phases are protocol/invite's.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/hkdf"
	"golang.org/x/crypto/nacl/secretbox"
	"salsa.debian.org/vasudev/gospake2"

	transport "github.com/oioio-space/inkwell/protocol"
	p "github.com/oioio-space/inkwell/protocol/invite"
)

// AppID is the magic-wormhole application identifier of inkwell invitations (spec §20.9): a client with another
// one never meets their codes.
const AppID = p.AppIDV2

const (
	// maxCodeLen bounds a code: a nameplate, then words.
	maxCodeLen = p.MaxCodeLen
	// closeGrace bounds each write to the server, and the release and close sent at the end of an exchange.
	closeGrace = 2 * time.Second
	nonceSize  = 24
	phaseKey   = "wormhole:phase:"
	roleHost   = "host"
	roleJoiner = "joiner"
)

// Errors of the invitation by code (spec §8.4.4), besides [ErrRendezvous], [ErrMalformed], [ErrNeedsUpdate] and
// [ErrSealedTicket].
var (
	// ErrWrongCode marks an exchange whose version phase does not open: the other side typed another code, or the
	// server altered the messages. The code is spent.
	ErrWrongCode = errors.New("invite: wrong code")
	// ErrPeerSilent marks a host whose joiner went silent for T_pair (30 s) after its pake or after the Sealed.
	ErrPeerSilent = errors.New("invite: the other device stopped answering")
)

// codePattern matches the shape of a code such as "7-adroitness-absurd-aftermath", to tell it from invitation text;
// [Wormhole.Fetch] then checks its words.
var codePattern = regexp.MustCompile(`^[0-9]+(-[a-z]+)+$`)

// sidePattern is the form of a side (spec §8.4.1).
var sidePattern = regexp.MustCompile(`^[0-9a-f]{10}$`)

// LooksLikeCode reports whether s has the shape of a Wormhole code, to tell it from invitation text.
func LooksLikeCode(s string) bool {
	s = strings.TrimSpace(s)
	return len(s) <= maxCodeLen && codePattern.MatchString(s)
}

// Wormhole carries a [Ticket] over a short code: the code authenticates the two devices by SPAKE2, and inside its
// channel the ticket is sealed under a fresh X-Wing key of the joiner (spec §8.4), so that a recorded exchange stays
// closed if SPAKE2 or X25519 is broken later.
type Wormhole struct {
	// RendezvousURL is the WebSocket URL of the mailbox server: wss://, or ws:// to a loopback address. Empty means
	// [DefaultRendezvousURL].
	RendezvousURL string

	hooks *hooks
}

// hooks lets the tests play a server that knows K, observe what is sent, or drive T_pair.
type hooks struct {
	// Outgoing, if set, replaces the plaintext of an encrypted phase by zero or more plaintexts, each sent.
	Outgoing func(role, phase string, plain []byte) [][]byte
	// Incoming, if set, replaces the plaintext of an encrypted phase after it opened.
	Incoming func(role, phase string, plain []byte) []byte
	// ExtraPake, if set, may return one more pake body that this side adds after reading the peer's pake.
	ExtraPake func(role string, peerPake []byte) string
	// Timer, if set, replaces time.After for T_pair.
	Timer func(time.Duration) <-chan time.Time
	// NewKey, if set, replaces the joiner's X-Wing key generation.
	NewKey func() (*p.JoinerKey, error)
	// Observe, if set, sees each step: K, the mailbox, the joiner's key, the transcript, each body added.
	Observe func(Observed)
}

// Observed is one step of an exchange, for the tests.
type Observed struct {
	Role, Side, What, Phase, Body, Mailbox string
	K, Transcript                          []byte
	Key                                    *p.JoinerKey
}

func (w Wormhole) url() string {
	if w.RendezvousURL == "" {
		return DefaultRendezvousURL
	}
	return w.RendezvousURL
}

func (w Wormhole) observe(o Observed) {
	if w.hooks != nil && w.hooks.Observe != nil {
		w.hooks.Observe(o)
	}
}

func (w Wormhole) after(d time.Duration) <-chan time.Time {
	if w.hooks != nil && w.hooks.Timer != nil {
		return w.hooks.Timer(d)
	}
	return time.After(d)
}

// Offer publishes the text of t, a ticket of either version, and returns the code to give to the other person. done receives one value, nil once the other
// side has read the ticket, and is then closed; canceling ctx withdraws the offer (done then receives ctx.Err()).
// Offer returns as soon as the code is known.
func (w Wormhole) Offer(ctx context.Context, t TicketText) (code string, done <-chan error, err error) {
	ex, err := w.open(ctx, roleHost)
	if err != nil {
		return "", nil, err
	}
	nameplate, mbox, err := ex.mb.allocate(ctx)
	if err != nil {
		ex.mb.close()
		return "", nil, fmt.Errorf("invite: wormhole offer: %w", err)
	}
	var words [3]byte
	if _, err := rand.Read(words[:]); err != nil {
		ex.mb.close()
		return "", nil, err
	}
	code = p.NewCode(nameplate, words)
	ex.nameplate, ex.mailbox = nameplate, mbox
	if err := ex.start(ctx, code); err != nil {
		ex.finish(err)
		return "", nil, err
	}
	out := make(chan error, 1)
	go func() {
		defer close(out)
		err := ex.host(ctx, t)
		ex.finish(err)
		out <- err
	}()
	return code, out, nil
}

// Fetch receives the ticket offered with code, of either version (spec §8.4.2). It does not check the expiry.
func (w Wormhole) Fetch(ctx context.Context, code string) (AnyTicket, error) {
	code = strings.TrimSpace(code)
	nameplate, _, err := p.ParseCode(code)
	if err != nil {
		return AnyTicket{}, err
	}
	// The joiner's own timer (spec §8.4.3): it gives up 30 s after the code was typed, whatever ctx allows.
	giveUp := w.after(transport.InviteFetchTimeout)
	ex, err := w.open(ctx, roleJoiner)
	if err != nil {
		return AnyTicket{}, err
	}
	mbox, err := ex.mb.claim(ctx, nameplate)
	if err != nil {
		ex.mb.close()
		return AnyTicket{}, fmt.Errorf("invite: wormhole fetch: %w", err)
	}
	ex.nameplate, ex.mailbox = nameplate, mbox
	if err := ex.start(ctx, code); err != nil {
		ex.finish(err)
		return AnyTicket{}, err
	}
	t, err := ex.joiner(ctx, giveUp)
	ex.finish(err)
	return t, err
}

// exchange is one side of one exchange (spec §8.4.3).
type exchange struct {
	w                  Wormhole
	mb                 *mailbox
	role, side         string
	nameplate, mailbox string
	spake              gospake2.SPAKE2
	own                []byte // this side's SPAKE2 message
	peer               string // the peer's side, once fixed (spec §8.4.1)
	peerPake, k        []byte
	seen, ready        map[string]string // the peer's bodies by phase; those not yet read
	foreign            int               // messages from any other side (spec §8.4.5)
}

func (w Wormhole) open(ctx context.Context, role string) (*exchange, error) {
	s := make([]byte, 5)
	if _, err := rand.Read(s); err != nil {
		return nil, err
	}
	side := hex.EncodeToString(s)
	mb, err := dialMailbox(ctx, w.url(), AppID, side)
	if err != nil {
		return nil, fmt.Errorf("invite: wormhole: %w", err)
	}
	return &exchange{w: w, mb: mb, role: role, side: side, seen: map[string]string{}, ready: map[string]string{}}, nil
}

// start sends this side's pake.
func (ex *exchange) start(ctx context.Context, code string) error {
	ex.w.observe(Observed{Role: ex.role, Side: ex.side, What: "mailbox", Mailbox: ex.mailbox})
	ex.spake = gospake2.SPAKE2Symmetric(gospake2.NewPassword(code), gospake2.NewIdentityS(AppID))
	ex.own = ex.spake.Start()
	return ex.addRaw(ctx, "pake", p.PakeBody(ex.own))
}

func (ex *exchange) addRaw(ctx context.Context, phase, body string) error {
	ex.w.observe(Observed{Role: ex.role, Side: ex.side, What: "add", Phase: phase, Body: body})
	return ex.mb.add(ctx, phase, body)
}

// key derives Kp(side, phase) (spec §8.4.1, magic-wormhole's phase key).
func (ex *exchange) key(side, phase string) (*[32]byte, error) {
	s, ph := sha256.Sum256([]byte(side)), sha256.Sum256([]byte(phase))
	var k [32]byte
	r := hkdf.New(sha256.New, ex.k, nil, []byte(phaseKey+string(s[:])+string(ph[:])))
	if _, err := io.ReadFull(r, k[:]); err != nil {
		return nil, err
	}
	return &k, nil
}

// send seals plain at phase under this side's phase key.
func (ex *exchange) send(ctx context.Context, phase string, plain []byte) error {
	plains := [][]byte{plain}
	if h := ex.w.hooks; h != nil && h.Outgoing != nil {
		plains = h.Outgoing(ex.role, phase, plain)
	}
	k, err := ex.key(ex.side, phase)
	if err != nil {
		return err
	}
	for _, pt := range plains {
		var nonce [nonceSize]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return err
		}
		if err := ex.addRaw(ctx, phase, hex.EncodeToString(secretbox.Seal(nonce[:], pt, &nonce, k))); err != nil {
			return err
		}
	}
	return nil
}

// errBox marks a body that does not open under the peer's phase key.
var errBox = errors.New("invite: message does not open")

// openBody opens the peer's body at phase.
func (ex *exchange) openBody(phase, body string) ([]byte, error) {
	b, err := hex.DecodeString(body)
	if err != nil || strings.ToLower(body) != body || len(b) < nonceSize+secretbox.Overhead {
		return nil, fmt.Errorf("%w: body of phase %s", ErrMalformed, phase)
	}
	k, err := ex.key(ex.peer, phase)
	if err != nil {
		return nil, err
	}
	var nonce [nonceSize]byte
	copy(nonce[:], b)
	plain, ok := secretbox.Open(nil, b[nonceSize:], &nonce, k)
	if !ok {
		return nil, errBox
	}
	if h := ex.w.hooks; h != nil && h.Incoming != nil {
		plain = h.Incoming(ex.role, phase, plain)
	}
	return plain, nil
}

// bodyBound is the bound of the peer's body at phase, in hex characters (spec §8.4.5), and whether it is exact.
func (ex *exchange) bodyFits(phase, body string) bool {
	n := len(body)
	switch phase {
	case "pake":
		return n <= transport.MaxInvitePakeBody
	case "version":
		return n <= transport.MaxInviteVersionBody
	case "0":
		if ex.role == roleHost {
			return n == transport.InviteJoinerKeyBody
		}
		return n == transport.InviteSealedBody || n == transport.MaxInviteEndBody
	case "1":
		return ex.role == roleHost && n <= transport.MaxInviteEndBody
	}
	return false
}

// accept takes one message of the mailbox (spec §8.4.1, §8.4.4, §8.4.5).
func (ex *exchange) accept(f frame) error {
	if f.Side == ex.side {
		return nil // the server's echo of our own message
	}
	if ex.foreign++; ex.foreign > transport.MaxInviteMessages {
		return fmt.Errorf("%w: more than %d messages", ErrMalformed, transport.MaxInviteMessages)
	}
	if !sidePattern.MatchString(f.Side) {
		return nil
	}
	if ex.peer == "" {
		if f.Phase == "pake" {
			if m, err := p.DecodePakeBody(f.Body, ex.own); err == nil {
				ex.peer, ex.peerPake = f.Side, m
				ex.seen["pake"] = f.Body
				ex.ready["pake"] = f.Body
			}
		}
		return nil
	}
	if f.Side != ex.peer {
		return nil
	}
	if prev, ok := ex.seen[f.Phase]; ok {
		if prev == f.Body {
			return nil
		}
		return fmt.Errorf("%w: phase %s twice with another body", ErrMalformed, f.Phase)
	}
	numeric := f.Phase != "" && strings.Trim(f.Phase, "0123456789") == ""
	known := f.Phase == "pake" || f.Phase == "version" || f.Phase == "0" || (f.Phase == "1" && ex.role == roleHost)
	switch {
	case !known && numeric:
		return fmt.Errorf("%w: phase %s", ErrMalformed, f.Phase)
	case !known:
		return nil
	case !ex.bodyFits(f.Phase, f.Body):
		return fmt.Errorf("%w: body of phase %s out of bounds", ErrMalformed, f.Phase)
	}
	ex.seen[f.Phase], ex.ready[f.Phase] = f.Body, f.Body
	return nil
}

// errSilent marks T_pair's end.
var errSilent = fmt.Errorf("%w: T_pair", ErrPeerSilent)

// recv waits for the peer's body at phase.
func (ex *exchange) recv(ctx context.Context, phase string, deadline <-chan time.Time) (string, error) {
	for {
		if b, ok := ex.ready[phase]; ok {
			delete(ex.ready, phase)
			return b, nil
		}
		select {
		case f := <-ex.mb.messages:
			if err := ex.accept(f); err != nil {
				return "", err
			}
		case <-ex.mb.done:
			return "", ex.mb.failure()
		case <-deadline:
			return "", errSilent
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}

// recvOpen waits for the peer's body at phase and opens it.
func (ex *exchange) recvOpen(ctx context.Context, phase string, deadline <-chan time.Time) ([]byte, error) {
	body, err := ex.recv(ctx, phase, deadline)
	if err != nil {
		return nil, err
	}
	return ex.openBody(phase, body)
}

// finishPake computes K from the peer's pake.
func (ex *exchange) finishPake(ctx context.Context, deadline <-chan time.Time) error {
	if _, err := ex.recv(ctx, "pake", deadline); err != nil {
		return err
	}
	k, err := ex.spake.Finish(ex.peerPake)
	if err != nil {
		return fmt.Errorf("%w: SPAKE2: %v", ErrMalformed, err) //nolint:errorlint // the cause is not API.
	}
	ex.k = k
	ex.w.observe(Observed{Role: ex.role, Side: ex.side, What: "k", K: k})
	if h := ex.w.hooks; h != nil && h.ExtraPake != nil {
		if body := h.ExtraPake(ex.role, ex.peerPake); body != "" {
			return ex.addRaw(ctx, "pake", body)
		}
	}
	return nil
}

// checkVersion opens and reads the peer's V.
func (ex *exchange) checkVersion(ctx context.Context, deadline <-chan time.Time) error {
	v, err := ex.recvOpen(ctx, "version", deadline)
	if errors.Is(err, errBox) {
		return ErrWrongCode
	}
	if err != nil {
		return err
	}
	return p.DecodeVersion(v)
}

// abortFor is the Abort reason that answers err (spec §8.4.3), or 0 for none.
func abortFor(err error) p.AbortReason {
	switch {
	case err == nil, errors.Is(err, ErrWrongCode), errors.Is(err, ErrPeerSilent), errors.Is(err, ErrRendezvous),
		errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return 0
	case errors.Is(err, ErrNeedsUpdate):
		return p.AbortUpdate
	}
	return p.AbortInvalid
}

// host runs the host's side after its pake (spec §8.4.3).
func (ex *exchange) host(ctx context.Context, t TicketText) (err error) {
	sealed := false
	defer func() {
		// Before Sealed, an Abort at phase "0"; after it, the host sends nothing more (spec §8.4.3).
		if r := abortFor(err); r != 0 && !sealed && ex.k != nil {
			_ = ex.send(ctx, "0", p.AbortMessage(r))
		}
	}()
	if err := ex.finishPake(ctx, nil); err != nil {
		return err
	}
	pair := ex.w.after(transport.InvitePeerSilence)
	if err := ex.send(ctx, "version", p.VersionMessage()); err != nil {
		return err
	}
	if err := ex.checkVersion(ctx, pair); err != nil {
		return err
	}
	msg, err := ex.recvOpen(ctx, "0", pair)
	if err != nil {
		if errors.Is(err, errBox) {
			return fmt.Errorf("%w: phase 0 does not open", ErrMalformed)
		}
		return err
	}
	pk, err := p.DecodeKeyMessage(msg)
	if err != nil {
		return err
	}
	tr := p.Transcript(ex.nameplate, ex.side, ex.peer, ex.own, ex.peerPake, pk)
	ex.w.observe(Observed{Role: ex.role, Side: ex.side, What: "transcript", Transcript: tr[:]})
	s, err := p.SealTicket(pk, tr[:], ex.k, t.Text())
	if err != nil {
		return err
	}
	if err := ex.send(ctx, "0", s); err != nil {
		return err
	}
	sealed = true
	end, err := ex.recvOpen(ctx, "1", ex.w.after(transport.InvitePeerSilence))
	if err != nil {
		if errors.Is(err, errBox) {
			return fmt.Errorf("%w: phase 1 does not open", ErrMalformed)
		}
		return err
	}
	switch r, err := p.DecodeEnd(end, true); {
	case err != nil:
		return err
	case r == p.EndUpdate:
		return fmt.Errorf("%w: the other device asked for an update", ErrNeedsUpdate)
	case r == p.EndInvalid:
		return fmt.Errorf("%w: the other device refused the sealed ticket", ErrMalformed)
	}
	return nil
}

// joiner runs the joiner's side after its pake (spec §8.4.3).
func (ex *exchange) joiner(ctx context.Context, giveUp <-chan time.Time) (t AnyTicket, err error) {
	// An Abort goes at phase "1", the joiner's next phase, so only once its version and Key are sent; never in
	// answer to the host's Abort (spec §8.4.3: nothing after an Abort).
	sentKey, aborted := false, false
	defer func() {
		if r := abortFor(err); r != 0 && sentKey && !aborted {
			_ = ex.send(ctx, "1", p.AbortMessage(r))
		}
	}()
	if err := ex.finishPake(ctx, giveUp); err != nil {
		return AnyTicket{}, err
	}
	newKey := p.GenerateJoinerKey
	if h := ex.w.hooks; h != nil && h.NewKey != nil {
		newKey = h.NewKey
	}
	key, err := newKey()
	if err != nil {
		return AnyTicket{}, err
	}
	ex.w.observe(Observed{Role: ex.role, Side: ex.side, What: "key", Key: key})
	if err := ex.send(ctx, "version", p.VersionMessage()); err != nil {
		return AnyTicket{}, err
	}
	if err := ex.send(ctx, "0", p.KeyMessage(key.PublicKey())); err != nil {
		return AnyTicket{}, err
	}
	sentKey = true
	if err := ex.checkVersion(ctx, giveUp); err != nil {
		return AnyTicket{}, err
	}
	msg, err := ex.recvOpen(ctx, "0", giveUp)
	if err != nil {
		if errors.Is(err, errBox) {
			return AnyTicket{}, fmt.Errorf("%w: phase 0 does not open", ErrMalformed)
		}
		return AnyTicket{}, err
	}
	if p.IsAbort(msg) {
		aborted = true
		r, err := p.DecodeEnd(msg, false)
		if err == nil && r == p.EndUpdate {
			err = fmt.Errorf("%w: the other device asked for an update", ErrNeedsUpdate)
		} else if err == nil {
			err = fmt.Errorf("%w: the other device refused the exchange", ErrMalformed)
		}
		return AnyTicket{}, err
	}
	tr := p.Transcript(ex.nameplate, ex.peer, ex.side, ex.peerPake, ex.own, key.PublicKey())
	ex.w.observe(Observed{Role: ex.role, Side: ex.side, What: "transcript", Transcript: tr[:]})
	sealed, err := p.OpenSealed(msg, key, tr[:], ex.k)
	if err != nil {
		return AnyTicket{}, err
	}
	return anyOf(sealed), ex.send(ctx, "1", p.DoneMessage())
}

// finish closes the mailbox with the mood of err (spec §8.4.3).
func (ex *exchange) finish(err error) {
	mood := "happy"
	switch {
	case errors.Is(err, ErrWrongCode):
		mood = "scary"
	case err != nil:
		mood = "errory"
	}
	nameplate := ex.nameplate
	if ex.role == roleJoiner {
		nameplate = "" // the host allocated it and releases it
	}
	ex.mb.finish(nameplate, ex.mailbox, mood)
}
