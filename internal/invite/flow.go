package invite

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/transport"
	framing "github.com/oioio-space/inkwell/internal/transport/frame"
	"github.com/oioio-space/inkwell/internal/trust"
	limits "github.com/oioio-space/inkwell/protocol"
	p "github.com/oioio-space/inkwell/protocol/invite"
)

const (
	// VisibleFor is how long "visible to join" lasts, in the manner of
	// AirDrop's "Everyone for 10 minutes".
	VisibleFor = 10 * time.Minute
	// AskTimeout is how long a request to join waits for an answer (T_ask, rule IV-4).
	AskTimeout = p.AskTimeout
	// DecisionTimeout bounds a decision from the read of its request (an Ask: from its acceptance) to its signature
	// (D_dec, rule IV-3).
	DecisionTimeout = p.DecisionTimeout

	maxTickets = 16
	maxAsks    = 8
	// maxDeclined bounds the devices whose judgement (a person's refusal, or T_ask) is remembered (rule IV-4).
	maxDeclined = 64
)

// Errors returned by this package, besides [ErrMalformed]. Use [errors.Is].
var (
	// ErrExpired is returned for a ticket past its expiry.
	ErrExpired = errors.New("invite: ticket expired")
	// ErrNoAddress is returned when the host has no address to put in a ticket
	// yet (for instance a relay-only device before its relay reservation).
	ErrNoAddress = errors.New("invite: this device has no address yet, try again in a moment (is the relay reachable?)")
	// ErrTooMany is returned when too many invitations are open at once.
	ErrTooMany = errors.New("invite: too many open invitations")
	// ErrUnknownPerson is returned for a ticket meant for a person who is not a member.
	ErrUnknownPerson = errors.New("invite: unknown person")
	// ErrNoRequest is returned by [Host.Answer] for a request that is not waiting.
	ErrNoRequest = errors.New("invite: no such request")
	// ErrBadProject is returned when what a host sends is not a valid
	// project, or not the one the ticket is for.
	ErrBadProject = errors.New("invite: the host sent an invalid project")
	// ErrNoAnswer is returned when the host's reply did not arrive: the stream was reset, or closed, or the
	// connection ended (a transport failure, rule IV-5). The request may be sent again.
	ErrNoAnswer = errors.New("invite: no answer from the host")
	// ErrLate is what [HostConfig.Issue] returns for a signature that would come at or past its deadline (rule IV-3).
	ErrLate = errors.New("invite: the decision came past its deadline")
)

// RefusedError is returned to a would-be member whose request was refused.
type RefusedError struct {
	Reason Reason
}

func (e *RefusedError) Error() string {
	switch e.Reason {
	case ReasonDeclined:
		return "invite: the request was declined"
	case ReasonNoAnswer:
		return "invite: nobody answered the request"
	case ReasonBusy:
		return "invite: the host is busy"
	case ReasonFailed:
		return "invite: the host could not add you"
	default:
		return "invite: the invitation is not valid"
	}
}

// Pending is a request to join that waits for an answer; see [Host.Pending].
type Pending struct {
	// Name is the name the stranger gave, cleaned for display.
	Name string
	// Words is the stranger's four English words (spec §8.9.6), over its identity and the key proven on the link: what a
	// person compares aloud, and what [Host.Answer] must be given back for the answer to count.
	Words [4]string
	// Peer is the stranger's identity.
	Peer transport.PeerID
	// ID names the request in [Host.Answer].
	ID int
}

// answer is how a waiting Ask ended for a person: accepted with role, refused, or its window closed.
type answer struct {
	end  p.End
	role trust.Role
}

type pendingAsk struct {
	answer chan answer
	Pending
}

// HostConfig is what a [Host] needs from the application. Every field but
// OnOpen and Now is required.
type HostConfig struct {
	// List is the member list of the project.
	List *trust.List
	// Issue signs and applies an op for this device (an Add, for the host) once ok returned nil. ok runs where the
	// list's changes are serialized, right before the signature; its error is returned and nothing is signed. The
	// host's ok checks the decision's deadline ([ErrLate]) and that the Welcome still fits (rule IV-3).
	Issue func(tmpl trust.Op, ok func() error) (trust.Op, error)
	// KeyOf returns the key of a peer identity.
	KeyOf func(transport.PeerID) (ed25519.PublicKey, error)
	// Addrs returns the addresses where this device can be reached.
	Addrs func() []string
	// OnOpen, if not nil, is told until when strangers may connect: while a
	// ticket is outstanding or the host is visible. A zero time means never.
	OnOpen func(until time.Time)
	// Now returns the current time; the default is [time.Now].
	Now func() time.Time
	// OnPending receives a full, oldest-first snapshot whenever a stranger's Ask is added or removed.
	// It is always called without Host.mu held.
	OnPending func([]Pending)
	// OnExpired receives a request nobody answered within [AskTimeout], once, after it left the waiting list. The
	// joiner reads NoAnswer on the wire (rule IV-4); this is how the host's own person learns that it expired.
	// It is called without Host.mu held.
	OnExpired func(Pending)
	// Self is the identity of this device and SelfKey its key.
	Self transport.PeerID
	// Machine is the name of this machine, as shown in Hello.
	Machine string
	// SelfKey is this device's key.
	SelfKey ed25519.PublicKey
	// SelfBoundKey is this device's ML-DSA-65 public key: the key the list binds to it, which the tickets pin (spec
	// §8.3). It is required.
	SelfBoundKey []byte
}

// requestIDs numbers the waiting requests of the whole process, so that an ID names one request for ever: a [Host]
// made later, or a retry, never reuses the ID of a request that ended.
var requestIDs atomic.Int64

// Host is the side of a device that takes people in: it issues tickets, serves
// the lobby protocol and answers requests to join. It is safe for concurrent
// use.
//
// A ticket is single-use and expires after [TicketTTL]; the secret is compared
// in constant time and nothing about a failed attempt is kept or logged.
// While the host is not visible only [KindRedeem], and a member's [KindAsk],
// are served: any other request gets no answer at all.
//
// The admission is repeatable (spec §8.2.1, ADR 0046): the requests are
// decided one at a time by [p.Decide], and a member's request is answered by
// the Welcome of the current list and changes nothing, so a device whose
// Welcome was lost gets it again by sending its request again.
type Host struct {
	cfg     HostConfig
	asks    map[int]*pendingAsk
	tickets []p.Ticket
	visible time.Time
	// name is the sharer's chosen name, cleaned, taken when the window was last opened (§8.9.1): what Hello says.
	name string
	// deciding is the admission lock (rule IV-3): it holds one token while a request is decided.
	deciding chan struct{}
	// queued is, per device key, the number of its newest request to decide; an older one is superseded.
	queued map[string]uint64
	// waiting counts the requests that wait for the admission lock.
	waiting int
	seq     uint64
	// judged counts the judgements kept in declined, to tell the oldest: `at` alone cannot, two judgements can share an
	// instant under a controlled clock.
	judged uint64
	// declined is, per device key, the last judgement on its Ask: when it ended and the reason answered (rule IV-4).
	declined map[string]judgement
	// budgets is, per member device key, its Welcome budget (rule IV-8).
	budgets map[string]*p.Budget
	mu      sync.Mutex
	// publish serializes callbacks, while snapshots are taken under mu and callbacks run without it.
	publish sync.Mutex
	// pin is the SHA-256 of cfg.SelfBoundKey, which its tickets pin.
	pin [32]byte
}

// NewHost returns the host of the project of cfg.List.
func NewHost(cfg HostConfig) *Host {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Host{
		cfg: cfg, asks: make(map[int]*pendingAsk), deciding: make(chan struct{}, 1),
		queued: make(map[string]uint64), declined: make(map[string]judgement),
		budgets: make(map[string]*p.Budget), pin: sha256.Sum256(cfg.SelfBoundKey),
	}
}

// Invite issues a ticket for the role, valid for [TicketTTL]: of version 2, pinning this device's ML-DSA-65 key
// (spec §8.3). A non-nil person makes it a ticket for another device of that
// person. Only an admin can issue a ticket ([trust.ErrNotAdmin] otherwise).
func (h *Host) Invite(role trust.Role, person *trust.Hash) (Ticket, error) {
	if h.cfg.List.Role(h.cfg.SelfKey) != trust.RoleAdmin {
		return Ticket{}, fmt.Errorf("invite: %w", trust.ErrNotAdmin)
	}
	if !role.Valid() {
		return Ticket{}, fmt.Errorf("invite: role %d: %w", role, ErrMalformed)
	}
	if person != nil && !slices.ContainsFunc(h.cfg.List.Members(), func(m trust.Member) bool { return m.Person == *person }) {
		return Ticket{}, ErrUnknownPerson
	}
	addrs := slices.Clone(h.cfg.Addrs())
	if len(addrs) == 0 {
		return Ticket{}, ErrNoAddress
	}
	t := p.Ticket{
		Project: h.cfg.List.Project(),
		Host:    h.cfg.Self,
		Addrs:   addrs,
		Role:    role,
		Person:  person,
	}
	if _, err := rand.Read(t.Secret[:]); err != nil {
		return Ticket{}, fmt.Errorf("invite: random secret: %w", err)
	}
	now := h.cfg.Now()
	t.Expires = now.Add(TicketTTL).Truncate(time.Second).UTC()

	h.mu.Lock()
	h.purgeLocked(now)
	if len(h.tickets) >= maxTickets {
		h.mu.Unlock()
		return Ticket{}, ErrTooMany
	}
	h.tickets = append(h.tickets, t)
	h.mu.Unlock()
	h.opened()
	return Ticket{Ticket: t, HostKeySHA256: h.pin}, nil
}

// Cancel withdraws the ticket t, if it is still outstanding.
func (h *Host) Cancel(t Ticket) {
	h.mu.Lock()
	h.tickets = slices.DeleteFunc(h.tickets, func(o p.Ticket) bool {
		return subtle.ConstantTimeCompare(o.Secret[:], t.Secret[:]) == 1
	})
	h.mu.Unlock()
	h.opened()
}

// Outstanding reports whether t can still be redeemed here: the host holds it and it has not
// expired. A redeemed, cancelled or expired ticket is not outstanding. The secret is compared
// with every ticket, in constant time.
func (h *Host) Outstanding(t Ticket) bool {
	now := h.cfg.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.purgeLocked(now)
	held := false
	for _, o := range h.tickets {
		if subtle.ConstantTimeCompare(o.Secret[:], t.Secret[:]) == 1 && o.Project == t.Project {
			held = true
		}
	}
	return held
}

// SetVisible opens or closes the window "visible to join": for [VisibleFor],
// the host answers Hello and takes requests to join. Opening takes name, the one the person chose, which Hello says
// (cleaned; empty when none) until the next opening (§8.9.1); a closing ignores it. The end of the window, by itself or
// by this call, ends the requests that wait with NoAnswer (rule IV-4).
func (h *Host) SetVisible(on bool, name string) {
	h.mu.Lock()
	if on {
		h.visible = h.cfg.Now().Add(VisibleFor)
		// The host cleans, so the wire never carries an uncleaned name; the joiner cleans again, the wire being
		// untrusted (§8.9.1).
		h.name = identity.CleanName(name)
	} else {
		h.visible, h.name = time.Time{}, ""
		for _, a := range h.asks {
			select {
			case a.answer <- answer{end: p.EndWindow}:
			default: // already answered
			}
		}
	}
	h.mu.Unlock()
	h.opened()
}

// Rename changes the name Hello says (cleaned as at the opening) while the window is open: the next Hello carries it.
// It never opens the window and never moves its end; while the window is closed it changes nothing, the person's
// next opening taking its own name (§8.9.1, §8.9.6; model AskName).
func (h *Host) Rename(name string) {
	clean := identity.CleanName(name)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.openLocked() {
		h.name = clean
	}
}

// Visible reports whether the window "visible to join" is open.
func (h *Host) Visible() bool {
	visible, _ := h.visibleName()
	return visible
}

// visibleName reads, under one lock, whether the window is open and the name it serves now (§8.9.1).
func (h *Host) visibleName() (bool, string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.openLocked(), h.name
}

// openLocked is the one place that tests the window "visible to join"; h.mu is held.
func (h *Host) openLocked() bool { return h.cfg.Now().Before(h.visible) }

// VisibleUntil returns when the window "visible to join" closes; it is in the
// past or zero when the window is closed.
func (h *Host) VisibleUntil() time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.visible
}

// Pending returns the requests that wait for an answer, oldest first.
func (h *Host) Pending() []Pending {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.pendingLocked()
}

func (h *Host) pendingLocked() []Pending {
	out := make([]Pending, 0, len(h.asks))
	for _, a := range h.asks {
		out = append(out, a.Pending)
	}
	slices.SortFunc(out, func(a, b Pending) int { return a.ID - b.ID })
	return out
}

// publishPending sends a current full snapshot without holding mu. Re-read after acquiring publish so concurrent
// changes cannot publish an older snapshot after a newer one.
func (h *Host) publishPending() {
	if h.cfg.OnPending == nil {
		return
	}
	h.publish.Lock()
	defer h.publish.Unlock()
	h.mu.Lock()
	rows := h.pendingLocked()
	h.mu.Unlock()
	h.cfg.OnPending(rows)
}

// Answer accepts the request id with role, or refuses it, as the answer to the four words shown. It applies only to
// the request that waits under id (an ID is never reused in the process, so it names that request alone: not one of
// an earlier Host, not the retry that replaced it) and only if shown are its [Pending.Words]; the words then bind the
// answer to what the person saw. Anything else is [ErrNoRequest] and signs nothing.
func (h *Host) Answer(id int, shown [4]string, accept bool, role trust.Role) error {
	if accept && !role.Valid() {
		return fmt.Errorf("invite: role %d: %w", role, ErrMalformed)
	}
	end := p.EndDecline
	if accept {
		end = p.EndAccept
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	a, ok := h.asks[id]
	if !ok || a.Words != shown {
		return ErrNoRequest // ended (rule IV-4), or not the request whose words were shown
	}
	select {
	case a.answer <- answer{end: end, role: role}:
		return nil
	default:
		return ErrNoRequest // already answered
	}
}

// opened tells OnOpen until when strangers may connect.
func (h *Host) opened() {
	if h.cfg.OnOpen == nil {
		return
	}
	now := h.cfg.Now()
	h.mu.Lock()
	h.purgeLocked(now)
	until := h.visible
	for _, t := range h.tickets {
		if t.Expires.After(until) {
			until = t.Expires
		}
	}
	h.mu.Unlock()
	if !until.After(now) {
		until = time.Time{}
	}
	h.cfg.OnOpen(until)
}

// purgeLocked forgets the expired tickets.
func (h *Host) purgeLocked(now time.Time) {
	h.tickets = slices.DeleteFunc(h.tickets, func(t p.Ticket) bool { return t.Expired(now) })
}

// ServeV2 answers one lobby request of version 2.0.0 from peer from, for p2p.Node.HandleLobbyV2, by the rules of spec
// §8.9: proven is the ML-DSA-65 key proven on the stream's connection, the only key an Add may carry (§8.9.2); the
// answer is written to w, a Welcome streamed op by op under the delays of §8.9.5 and, for a member, its byte budget
// (IV-8). It returns false to reset the stream: for a request that does not decode, for Hello and a stranger's Ask
// while the host is not visible, for a request superseded by a newer one of the same device, when ctx (the stream)
// ends while a request waits, for a request that names another key than the proven one or a member whose link is not
// proven under its bound key, for a member whose budget does not hold the Welcome, and for a write past its deadline.
func (h *Host) ServeV2(ctx context.Context, from transport.PeerID, proven, req []byte, w transport.LobbyReply) bool {
	r, err := p.DecodeRequestV2(req)
	if err != nil {
		return false
	}
	if r.Kind == KindHello {
		b, ok := h.hello()
		return ok && h.writeSmall(w, b)
	}
	key, ok := h.requester(from)
	if !ok {
		return r.Kind == KindRedeem && h.writeSmall(w, refuse(ReasonInvalid))
	}
	bound, err := r.BindIn(h.cfg.List, key, proven) // §8.9.2, before IV-1 to IV-4
	if err != nil || bound == nil {
		return false
	}
	rq := request{from: from, name: r.Name, read: h.cfg.Now(), key: key, bound: bound}
	var o outcome
	switch r.Kind {
	case KindAsk:
		rq.words = identity.FingerprintV2(key, bound)
		o = h.ask(ctx, rq)
	case KindRedeem:
		o = h.redeem(ctx, rq, r.Project, r.Secret)
	default:
		return false
	}
	return h.sendV2(w, o)
}

// request is one lobby request being decided.
type request struct {
	read time.Time
	from transport.PeerID
	name string
	// key is the requester's authenticated identity.
	key ed25519.PublicKey
	// bound is the ML-DSA-65 key proven on the link, which its Add carries.
	bound []byte
	// words is the four words an Ask shows.
	words [4]string
}

// outcome is how a request ends: d's answer, with the Welcome to stream and its reservation in the requester's budget.
type outcome struct {
	key   ed25519.PublicKey
	v2    *p.WelcomeV2
	grant *p.Grant
	d     p.Decision
}

// hello is the answer to Hello: who this host is, while it is visible; no answer otherwise.
func (h *Host) hello() ([]byte, bool) {
	visible, name := h.visibleName()
	if p.Decide(p.Situation{Stage: p.StageHello, Visible: visible}).Answer != p.AnswerHello {
		return nil, false
	}
	return Reply{Kind: ReplyHello, Machine: h.cfg.Machine, Title: genesis(h.cfg.List.Since(nil)).Name, Name: name}.Encode(), true
}

func refuse(why Reason) []byte { return Reply{Kind: ReplyRefused, Reason: why}.Encode() }

// requester returns the authenticated key of from, if it is a valid one.
func (h *Host) requester(from transport.PeerID) (ed25519.PublicKey, bool) {
	key, err := h.cfg.KeyOf(from)
	return key, err == nil && identity.ValidatePublicKey(key) == nil
}

// redeem decides a Redeem request of the ticket (project, secret).
func (h *Host) redeem(ctx context.Context, rq request, project trust.ProjectID, secret [16]byte) outcome {
	return h.decide(ctx, rq, p.StageRedeem, rq.read, func(s *p.Situation) (trust.Op, *p.Ticket) {
		t, held := h.ticket(project, secret)
		s.Ticket = held
		return trust.Op{Kind: trust.OpAdd, Subject: rq.key, Role: t.Role, Name: identity.CleanName(rq.name), Person: personOf(t.Person), Key: rq.bound}, &t
	})
}

func personOf(h *trust.Hash) trust.Hash {
	if h == nil {
		return trust.Hash{}
	}
	return *h
}

// ticket returns the outstanding ticket of project whose secret is secret. The
// secret is compared with every ticket, in constant time.
func (h *Host) ticket(project trust.ProjectID, secret [16]byte) (p.Ticket, bool) {
	now := h.cfg.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.purgeLocked(now)
	found := -1
	for i, t := range h.tickets {
		if subtle.ConstantTimeCompare(t.Secret[:], secret[:]) == 1 {
			found = i
		}
	}
	if found < 0 || h.tickets[found].Project != project {
		return p.Ticket{}, false
	}
	return h.tickets[found], true
}

// consume removes the ticket whose secret is secret.
func (h *Host) consume(secret [16]byte) {
	h.mu.Lock()
	h.tickets = slices.DeleteFunc(h.tickets, func(o p.Ticket) bool {
		return subtle.ConstantTimeCompare(o.Secret[:], secret[:]) == 1
	})
	h.mu.Unlock()
}

// ask decides an Ask request: a member's at once (IV-2), a stranger's once a person answered.
func (h *Host) ask(ctx context.Context, rq request) outcome {
	add := trust.Op{Kind: trust.OpAdd, Subject: rq.key, Name: identity.CleanName(rq.name), Key: rq.bound}
	if h.cfg.List.Role(rq.key) > 0 {
		return h.decide(ctx, rq, p.StageAsk, rq.read, func(*p.Situation) (trust.Op, *p.Ticket) { return add, nil })
	}
	a, d := h.addAsk(rq)
	if a == nil {
		return outcome{key: rq.key, d: d}
	}
	ans := h.await(ctx, a)
	if ans.end == p.EndTimeout && h.cfg.OnExpired != nil {
		h.cfg.OnExpired(a.Pending)
	}
	if ans.end != p.EndAccept {
		d := p.Decide(p.Situation{Stage: p.StageAnswer, End: ans.end})
		if ans.end == p.EndDecline || ans.end == p.EndTimeout { // a judgement on this device, not the window's end
			h.remember(rq.key, d.Reason)
		}
		return outcome{key: rq.key, d: d}
	}
	return h.decide(ctx, rq, p.StageAnswer, h.cfg.Now(), func(s *p.Situation) (trust.Op, *p.Ticket) {
		s.End = p.EndAccept
		op := add
		op.Role = ans.role
		return op, nil
	})
}

// await waits for the end of the waiting Ask a (rule IV-4): a person's answer, [AskTimeout], the end of the window
// « visible », or the end of ctx (its stream). On return a is no longer pending.
func (h *Host) await(ctx context.Context, a *pendingAsk) answer {
	deadline := h.cfg.Now().Add(AskTimeout)
	for {
		h.mu.Lock()
		end, visible := deadline, h.visible
		h.mu.Unlock()
		if visible.Before(end) {
			end = visible
		}
		timer := time.NewTimer(end.Sub(h.cfg.Now()))
		var ans answer
		select {
		case ans = <-a.answer:
		case <-timer.C:
			switch now := h.cfg.Now(); {
			case !now.Before(deadline):
				ans.end = p.EndTimeout
			case !h.Visible():
				ans.end = p.EndWindow
			default:
				continue // the window was extended
			}
		case <-ctx.Done():
			ans.end = p.EndStream
		}
		timer.Stop()
		h.mu.Lock()
		delete(h.asks, a.ID)
		select {
		case first := <-a.answer: // a person answered before the timer or the stream: that came first
			ans = first
		default:
		}
		h.mu.Unlock()
		h.publishPending()
		return ans
	}
}

// judgement is the last end of a device's Ask that a person or T_ask decided: when it ended, and the reason answered.
type judgement struct {
	at     time.Time
	n      uint64 // the order of the judgements: the oldest has the smallest
	reason Reason
}

// remember keeps, for [AskTimeout], the reason answered to key's Ask (Declined after a person's refusal, NoAnswer after
// T_ask), replacing an earlier one of the same device; at most maxDeclined keys, the oldest forgotten first.
func (h *Host) remember(key ed25519.PublicKey, reason Reason) {
	now := h.cfg.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	maps.DeleteFunc(h.declined, func(_ string, j judgement) bool { return now.Sub(j.at) >= AskTimeout })
	if _, known := h.declined[string(key)]; !known && len(h.declined) >= maxDeclined {
		oldest := ""
		for k, j := range h.declined {
			if oldest == "" || j.n < h.declined[oldest].n {
				oldest = k
			}
		}
		delete(h.declined, oldest)
	}
	h.judged++
	h.declined[string(key)] = judgement{at: now, n: h.judged, reason: reason}
}

// addAsk registers a stranger's waiting request when [p.Decide] says so, and
// returns it; otherwise it returns nil and the decision.
func (h *Host) addAsk(rq request) (*pendingAsk, p.Decision) {
	h.mu.Lock()
	now := h.cfg.Now()
	s := p.Situation{Stage: p.StageAsk, Visible: now.Before(h.visible)}
	if j, ok := h.declined[string(rq.key)]; ok && now.Sub(j.at) < AskTimeout {
		// Judged less than T_ask ago, and that answer was lost: the same reason, the people not asked again (IV-4).
		s.Remembered = j.reason
	}
	switch {
	case len(h.asks) >= maxAsks:
		s.Waiting = p.WaitingFull
	default:
		for _, a := range h.asks {
			if a.Peer == rq.from {
				s.Waiting = p.WaitingSamePeer
			}
		}
	}
	d := p.Decide(s)
	if d.Answer != p.AnswerWait {
		h.mu.Unlock()
		return nil, d
	}
	a := &pendingAsk{
		ID: int(requestIDs.Add(1)), Peer: rq.from, Name: identity.CleanName(rq.name), Words: rq.words,
		answer: make(chan answer, 1),
	}
	h.asks[a.ID] = a
	h.mu.Unlock()
	h.publishPending()
	return a, d
}

// decide decides, under the admission lock, the request rq at stage, read (an Ask: accepted) at since (rule IV-3).
// prepare completes the situation (the ticket) and returns the Add to sign and the ticket it consumes. The Welcome is a
// stream whose bounds the sealed list keeps (§8.9.1), and a member's is reserved in its budget before anything changes
// (IV-8, §8.9.5): a budget that does not hold it ends the request without an answer.
func (h *Host) decide(ctx context.Context, rq request, stage p.Stage, since time.Time, prepare func(*p.Situation) (trust.Op, *p.Ticket)) outcome {
	key := rq.key
	release, ok := h.lock(ctx, key)
	if !ok {
		return outcome{key: key} // superseded, or the stream ended first
	}
	defer release()
	now := h.cfg.Now()
	s := p.Situation{
		Stage: stage, Member: h.cfg.List.Role(key) > 0, Visible: h.Visible(), SignOK: true,
		Elapsed: now.Sub(since), // the byte budget below bounds the Welcomes (IV-8)
	}
	tmpl, t := prepare(&s)
	d := p.Decide(s)
	if d.Sign {
		deadline := since.Add(DecisionTimeout)
		_, err := h.cfg.Issue(tmpl, func() error {
			if !h.cfg.Now().Before(deadline) {
				return ErrLate
			}
			return nil
		})
		if err != nil {
			s.SignOK = false
			d = p.Decide(s)
		}
	}
	o := outcome{key: key, d: d}
	if d.Answer == p.AnswerWelcome {
		w, err := p.NewWelcomeV2(h.cfg.List)
		if err != nil {
			return outcome{key: key}
		}
		g, ok := h.budgetOf(key).Reserve(h.cfg.Now(), w.Total(), d.Sign)
		if !ok {
			return outcome{key: key} // reset without an answer, nothing changed (§8.9.5)
		}
		o.v2, o.grant = &w, g
	}
	if d.Consume { // with the Add signed, or a member's Welcome (IV-2): the ticket has served
		h.consume(t.Secret)
		// The window may close with the ticket, and closing it drops the strangers that are not members:
		// the requester is one now.
		defer h.opened()
	}
	return o
}

// budgetOf returns the Welcome budget of the member device key (IV-8), full when first asked for: a host
// that restarts starts full (§8.9.5). There is one per device that was ever given a Welcome, at most one per member
// the list ever had.
func (h *Host) budgetOf(key ed25519.PublicKey) *p.Budget {
	h.mu.Lock()
	defer h.mu.Unlock()
	b, ok := h.budgets[string(key)]
	if !ok {
		b = new(p.Budget)
		h.budgets[string(key)] = b
	}
	return b
}

// lock takes the admission lock for a request of key. It fails when ctx ends first, or when a newer request of key
// arrived meanwhile (it supersedes this one, rule IV-3).
func (h *Host) lock(ctx context.Context, key ed25519.PublicKey) (release func(), ok bool) {
	h.mu.Lock()
	h.seq++
	mine := h.seq
	h.queued[string(key)] = mine
	h.waiting++
	h.mu.Unlock()
	select {
	case h.deciding <- struct{}{}:
		ok = true
	case <-ctx.Done():
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.waiting--
	newest := h.queued[string(key)] == mine
	if newest {
		delete(h.queued, string(key))
	}
	// select picks at random among ready cases: a stream that ended may still have won the token (review finding 3).
	if ok && (!newest || ctx.Err() != nil) {
		<-h.deciding
		ok = false
	}
	return func() { <-h.deciding }, ok
}

// sendV2 writes the answer of o: a Refused, or the Welcome streamed op by op, each write under the
// deadline of §8.9.5 ([p.WelcomeDeadline]: D_obj after the last whole object, and the body's total from the header);
// the bytes it did not write go back to the budget. It returns false to reset the stream.
func (h *Host) sendV2(w transport.LobbyReply, o outcome) bool {
	switch o.d.Answer {
	case p.AnswerRefused:
		return h.writeSmall(w, refuse(o.d.Reason))
	case p.AnswerWelcome:
		_ = w.SetWriteDeadline(h.cfg.Now().Add(limits.LobbyWelcomeObjectTimeout)) // the header is one object
		var header time.Time
		written, err := o.v2.Send(w, func(total int) {
			now := h.cfg.Now()
			if header.IsZero() {
				header = now
			}
			_ = w.SetWriteDeadline(p.WelcomeDeadline(header, now, total))
		})
		o.grant.End(h.cfg.Now(), written)
		return err == nil
	}
	return false
}

// writeSmall writes a one-object answer (Hello, Refused), within D_obj.
func (h *Host) writeSmall(w transport.LobbyReply, b []byte) bool {
	_ = w.SetWriteDeadline(h.cfg.Now().Add(limits.LobbyWelcomeObjectTimeout))
	_, err := w.Write(b)
	return err == nil
}

// genesis returns the genesis op among ops, or the zero op if there is none.
func genesis(ops []trust.Op) trust.Op {
	if i := slices.IndexFunc(ops, isGenesis); i >= 0 {
		return ops[i]
	}
	return trust.Op{}
}

func isGenesis(op trust.Op) bool { return op.Kind == trust.OpGenesis }

// LobbyCaller opens a lobby stream to a connected host, offering versions in order (spec §8.9.7), and runs exchange on
// the version the host chose; a host that serves none of them gives [transport.ErrLobbyVersion]. gate, if not nil, is
// asked with the key the host proved on the connection the stream is about to open on, before it opens, and its error
// ends the call ([transport.LobbyGate]). It is implemented by p2p.Node.
type LobbyCaller interface {
	CallLobby(ctx context.Context, to transport.PeerID, versions []transport.LobbyVersion, gate transport.LobbyGate, exchange func(transport.LobbyVersion, transport.LobbyStream) error) error
}

// Joiner is the side of a device that wants to join a project.
type Joiner struct {
	// Caller reaches the host on /inkwell/lobby/2.0.0.
	Caller LobbyCaller
	// KeyOf returns the key of a peer identity.
	KeyOf func(transport.PeerID) (ed25519.PublicKey, error)
	// Now returns the current time, which the delays of a streamed Welcome count on; the default is [time.Now].
	Now func() time.Time
	// Name is how this device wants to be called.
	Name string
	// Self is this device's key.
	Self ed25519.PublicKey
	// Key is this device's ML-DSA-65 public key, which its request carries and its admission must bind.
	Key []byte
}

// Words returns the four English words the host shows for this device's request (spec §8.9.6): over [Joiner.Self], the
// identity the link authenticates to the host, and [Joiner.Key], the key the request carries (see [Joiner.call]). The
// words a person reads aloud are thus those of the request that is sent.
func (j Joiner) Words() [4]string { return identity.FingerprintV2(j.Self, j.Key) }

// ErrHostNeedsUpdate is returned when the host serves another version of the lobby than the one the invitation
// needs: it runs another version of inkwell (spec §8.9.7). It is not worth another attempt.
var ErrHostNeedsUpdate = errors.New("invite: the host must update inkwell")

// Joined is a project this device was admitted to, verified.
type Joined struct {
	// List is the member list, checked up to the genesis.
	List *trust.List
	// Host is the device that admitted this one.
	Host transport.PeerID
	// RootURL is the document URL of the project, as its genesis states.
	RootURL string
}

// Hello is what a visible host says about itself.
type Hello struct {
	// Machine, Title and Name are cleaned for display (§8.9.1). Name is the one the host's person chose, empty when
	// none or when nothing of it is displayable.
	Machine, Title, Name string
}

// Shown is how a person is told who shares: the name the host's person chose, the machine's name when there is none
// (§8.9.1).
func (h Hello) Shown() string { return cmp.Or(h.Name, h.Machine) }

// both is the lobby versions a device offers (spec §8.9.7): 2.0.0 only, there is no other to fall back to.
var both = []transport.LobbyVersion{transport.LobbyV2}

// Hello asks the connected host who it is. A host that is not visible does not
// answer, which is an error here.
func (j Joiner) Hello(ctx context.Context, host transport.PeerID) (Hello, error) {
	res, err := j.call(ctx, host, Request{Kind: KindHello}, nil, nil)
	if err != nil {
		return Hello{}, err
	}
	if res.reply.Kind != ReplyHello {
		return Hello{}, fmt.Errorf("%w: unexpected reply", ErrMalformed)
	}
	return Hello{
		Machine: identity.CleanName(res.reply.Machine), Title: identity.CleanName(res.reply.Title),
		Name: identity.CleanName(res.reply.Name),
	}, nil
}

// Redeem presents ticket t to its host, which must be connected, and checks
// what comes back: the member list must lead from the project's genesis (the
// project of the ticket) to a membership of this device, with the host as
// admin. The ticket goes on /inkwell/lobby/2.0.0 only, with no other version to fall back to (spec §8.3), and its
// Welcome must admit this device under its own key (§8.9.3). now is when the request was first sent: a retry (rule IV-5) sends
// the same request, which the host answers even past the ticket's expiry once
// this device is a member (rule IV-2).
func (j Joiner) Redeem(ctx context.Context, t Ticket, now time.Time) (*Joined, error) {
	if t.Expired(now) {
		return nil, ErrExpired
	}
	res, err := j.call(ctx, t.Host, Request{Kind: KindRedeem, Project: t.Project, Secret: t.Secret, Name: j.Name}, &t.Project, nil)
	if err != nil {
		return nil, err
	}
	return j.joined(res, t.Host, t.Person)
}

// Ask asks the connected host to let this device join, on the lobby version it
// serves, and waits for a person of the project to answer. The project is not
// known in advance, so it is only checked to be coherent: the host's own genesis
// certifies it, and the person who accepted compared fingerprints.
//
// entry is what this device's person typed from the host's screen: the four words of the host. On each attempt, before
// the first byte of the request, they are compared with the words of the identity and the key that the connection
// carrying the request's stream proved (spec §8.9.6, AV-1). Words that differ write nothing, reset the stream and end
// the request with [ErrWordsDiffer], which is not worth another attempt; an entry that does not read is
// [ErrEntryIllegible], before anything is connected. The list that comes back must bind the host to the key that was
// compared (§8.9.3, step 8).
func (j Joiner) Ask(ctx context.Context, host transport.PeerID, entry string) (*Joined, error) {
	if err := p.CheckEntry(entry); err != nil {
		return nil, err
	}
	id, err := j.KeyOf(host)
	if err != nil {
		return nil, fmt.Errorf("invite: host key: %w", err)
	}
	res, err := j.call(ctx, host, Request{Kind: KindAsk, Name: j.Name}, nil, &askLink{id: id, entry: entry})
	if err != nil {
		return nil, err
	}
	return j.joined(res, host, nil)
}

// decodeAnswer decodes a reply that is not a Welcome; a Refused is a [*RefusedError].
func decodeAnswer(b []byte) (Reply, error) {
	rep, err := DecodeReply(b)
	if err != nil {
		return Reply{}, err
	}
	if rep.Kind == ReplyRefused {
		return Reply{}, &RefusedError{Reason: rep.Reason}
	}
	return rep, nil
}

// answerOf is what a lobby exchange gave: the list of a Welcome, verified as it arrived, or a one-object reply (Hello).
type answerOf struct {
	list  *trust.List
	reply Reply
}

// askLink is what an Ask is checked against: the identity the host's connection authenticated (resolved from its peer)
// and what the person typed from the host's screen.
type askLink struct {
	id    ed25519.PublicKey
	entry string
}

// call sends req to host on /inkwell/lobby/2.0.0: the request carries this device's key and the answer is read from
// its first byte, a Welcome verified as it arrives (§8.9.3) against project (nil for an Ask). For an Ask, link names
// the host: before the first byte of the stream, the words of its identity and of the key proven on the stream's own
// connection must be the person's entry (§8.9.6, AV-1), else nothing is written and the verdict is final. ctx's
// deadline, the attempt's (IV-5, IV-7), bounds the exchange until the answer's first byte, the header (§8.9.1); the
// body then runs under its own delays (§8.9.5), and only a cancellation of ctx stops it. A failure of the transport or
// a delay is [ErrNoAnswer] (IV-5 tries again); a Welcome that does not verify is final ([ErrBadProject], « invitation
// non valable »), and so is a host of another version ([ErrHostNeedsUpdate]).
func (j Joiner) call(ctx context.Context, host transport.PeerID, req Request, project *trust.ProjectID, link *askLink) (answerOf, error) {
	var answered atomic.Bool
	cctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	stop := context.AfterFunc(ctx, func() {
		if !answered.Load() || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			cancel()
		}
	})
	defer stop()
	var res answerOf
	var final error // a verdict on the answer, not a failure of the transport
	want := p.Joiner{Project: project, Public: j.Self, Key: j.Key}
	var gate transport.LobbyGate
	if link != nil {
		// The transport asks before it opens the stream, whose opening writes the first bytes of the negotiation: the
		// words of the connection's identity and of the key it proved must be the person's entry (AV-1), or nothing is
		// written and the verdict is final. Step 8 then holds the host to the very key that was compared (AV-3).
		gate = func(provenKey []byte) error {
			if err := askCheck(link.id, provenKey, link.entry); err != nil {
				final = fmt.Errorf("invite: asking %s: %w", host, err)
				return final
			}
			want.Host, want.HostKey = link.id, provenKey
			return nil
		}
	}
	err := j.Caller.CallLobby(cctx, host, both, gate, func(_ transport.LobbyVersion, s transport.LobbyStream) error {
		if err := framing.Write(s, p.RequestV2{Request: req, Key: j.Key}.Encode()); err != nil {
			return err
		}
		var kind [1]byte
		if _, err := io.ReadFull(s, kind[:]); err != nil {
			return err
		}
		answered.Store(true)
		var terr error
		res, final, terr = j.readV2(s, kind[0], want)
		return cmp.Or(terr, final)
	})
	switch {
	case final != nil:
		return answerOf{}, final
	case errors.Is(err, transport.ErrLobbyVersion):
		return answerOf{}, fmt.Errorf("%w: %w", ErrHostNeedsUpdate, err)
	case err != nil:
		return answerOf{}, fmt.Errorf("invite: asking %s: %w: %w", host, ErrNoAnswer, err)
	}
	return res, nil
}

// readV2 reads the rest of an answer whose first byte is kind: a Welcome verified as it arrives against want, each read
// under the deadline of §8.9.5, or a one-object reply that ends with the stream. It returns the answer, or a verdict on it
// (wrapped in [ErrBadProject], or a [*RefusedError]), or a failure of the stream (a delay, a reset, a lost link).
func (j Joiner) readV2(s transport.LobbyStream, kind byte, want p.Joiner) (res answerOf, verdict, failure error) {
	now := cmpNow(j.Now)
	if kind != byte(ReplyWelcome) {
		_ = s.SetReadDeadline(now().Add(limits.LobbyWelcomeObjectTimeout))
		rest, err := io.ReadAll(io.LimitReader(s, MaxReply+1))
		if err != nil {
			return answerOf{}, nil, err
		}
		if len(rest)+1 > MaxReply { // include the kind byte read before this body
			return answerOf{}, fmt.Errorf("%w: reply exceeds %d bytes", ErrMalformed, MaxReply), nil
		}
		rep, err := decodeAnswer(append([]byte{kind}, rest...))
		return answerOf{reply: rep}, err, nil
	}
	var header time.Time
	l, err := p.ReadWelcomeV2(io.MultiReader(bytes.NewReader([]byte{kind}), s), want, func(total int) {
		t := now()
		if header.IsZero() {
			header = t
		}
		_ = s.SetReadDeadline(p.WelcomeDeadline(header, t, total))
	})
	if _, bad := errors.AsType[*p.WelcomeError](err); bad {
		return answerOf{}, fmt.Errorf("%w: %w", ErrBadProject, err), nil
	}
	if err != nil {
		return answerOf{}, nil, err
	}
	return answerOf{list: l}, nil, nil
}

// cmpNow is now, or [time.Now] when nil.
func cmpNow(now func() time.Time) func() time.Time {
	if now == nil {
		return time.Now
	}
	return now
}

// joined ends the exchange of an admission: its answer must be a Welcome, which was verified as it arrived.
func (j Joiner) joined(res answerOf, host transport.PeerID, person *trust.Hash) (*Joined, error) {
	if res.list == nil {
		return nil, fmt.Errorf("%w: unexpected reply", ErrMalformed)
	}
	return j.check(res.list, host, person)
}

// check ends the verification of a list this device was admitted to: the host is one of its
// admins, this device a member, of the ticket's person when the ticket names one.
func (j Joiner) check(list *trust.List, host transport.PeerID, person *trust.Hash) (*Joined, error) {
	hostKey, err := j.KeyOf(host)
	if err != nil {
		return nil, fmt.Errorf("invite: host key: %w", err)
	}
	if err := identity.ValidatePublicKey(hostKey); err != nil {
		return nil, err
	}
	switch {
	case list.Role(hostKey) != trust.RoleAdmin:
		return nil, fmt.Errorf("%w: the host is not an admin", ErrBadProject)
	case list.Role(j.Self) == 0:
		return nil, fmt.Errorf("%w: this device is not a member", ErrBadProject)
	}
	if person != nil {
		ok := slices.ContainsFunc(list.Members(), func(m trust.Member) bool {
			return m.Person == *person && bytes.Equal(m.Pub, j.Self)
		})
		if !ok {
			return nil, fmt.Errorf("%w: wrong person", ErrBadProject)
		}
	}
	return &Joined{List: list, Host: host, RootURL: genesis(list.Since(nil)).RootURL}, nil
}
