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
	"strings"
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
	// WelcomeInterval is the least time between two Welcomes of a member's request to one peer (rule IV-8).
	WelcomeInterval = p.WelcomeInterval

	maxTickets = 16
	maxAsks    = 8
	// maxDeclined bounds the devices whose decline is remembered (rule IV-4).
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
	case ReasonBusy:
		return "invite: the host is busy"
	case ReasonFailed:
		return "invite: the host could not add you"
	case ReasonTooLarge:
		return "invite: the project is too large to join by invitation"
	default:
		return "invite: the invitation is not valid"
	}
}

// Pending is a request to join that waits for an answer; see [Host.Pending].
type Pending struct {
	// Name is the name the stranger gave, cleaned for display.
	Name string
	// Fingerprint is the stranger's four-word fingerprint, to compare aloud.
	Fingerprint string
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
// OnOpen, Now and Lang is required.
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
	// Self is the identity of this device and SelfKey its key.
	Self transport.PeerID
	// Machine is the name of this machine, as shown in Hello.
	Machine string
	// Lang is the language ("fr" or "en") of the fingerprints shown.
	Lang    string
	SelfKey ed25519.PublicKey
	// SelfBoundKey is this device's ML-DSA-65 public key: the key a hybrid list binds to it, which the tickets of a
	// hybrid list pin (spec §8.3). It is required for a hybrid list.
	SelfBoundKey []byte
}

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
	tickets []Ticket
	visible time.Time
	nextID  int
	// deciding is the admission lock (rule IV-3): it holds one token while a request is decided.
	deciding chan struct{}
	// queued is, per device key, the number of its newest request to decide; an older one is superseded.
	queued map[string]uint64
	// waiting counts the requests that wait for the admission lock.
	waiting int
	seq     uint64
	// welcomed is, per device key, when it was last sent a Welcome (rule IV-8).
	welcomed map[string]time.Time
	// declined is, per device key, when its Ask was last declined (rule IV-4).
	declined map[string]time.Time
	// budgets is, per member device key, its Welcome budget on a hybrid list (IV-8 version 2).
	budgets map[string]*p.Budget
	// builds counts the encodings of a Welcome (a test observes it).
	builds atomic.Int64
	// cached is the Welcome of the list when it held cachedLen ops: the list only grows, so its length names it.
	cached    []byte
	cachedLen int
	cacheMu   sync.Mutex
	mu        sync.Mutex
	// pin is the SHA-256 of cfg.SelfBoundKey, which the tickets of a hybrid list pin.
	pin [32]byte
	// hybrid: the list is hybrid, and the host serves /inkwell/lobby/2.0.0 only (spec §8.9.7).
	hybrid bool
}

// NewHost returns the host of the project of cfg.List.
func NewHost(cfg HostConfig) *Host {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Host{
		cfg: cfg, asks: make(map[int]*pendingAsk), deciding: make(chan struct{}, 1),
		queued: make(map[string]uint64), welcomed: make(map[string]time.Time), declined: make(map[string]time.Time),
		budgets: make(map[string]*p.Budget), hybrid: trust.Hybrid(cfg.List), pin: sha256.Sum256(cfg.SelfBoundKey),
	}
}

// Hybrid reports whether the host's list is hybrid: it then serves /inkwell/lobby/2.0.0 only, and its tickets are of
// version 2; otherwise /inkwell/lobby/1.0.0 only, with tickets of version 1 (spec §8.9.7).
func (h *Host) Hybrid() bool { return h.hybrid }

// Invite issues a ticket for the role, valid for [TicketTTL]: of version 2, pinning this device's ML-DSA-65 key, for
// a hybrid list, of version 1 otherwise (spec §8.3). A non-nil person makes it a ticket for another device of that
// person. Only an admin can issue a ticket ([trust.ErrNotAdmin] otherwise).
func (h *Host) Invite(role trust.Role, person *trust.Hash) (AnyTicket, error) {
	if h.cfg.List.Role(h.cfg.SelfKey) != trust.RoleAdmin {
		return AnyTicket{}, fmt.Errorf("invite: %w", trust.ErrNotAdmin)
	}
	if !role.Valid() {
		return AnyTicket{}, fmt.Errorf("invite: role %d: %w", role, ErrMalformed)
	}
	if person != nil && !slices.ContainsFunc(h.cfg.List.Members(), func(m trust.Member) bool { return m.Person == *person }) {
		return AnyTicket{}, ErrUnknownPerson
	}
	addrs := slices.Clone(h.cfg.Addrs())
	if len(addrs) == 0 {
		return AnyTicket{}, ErrNoAddress
	}
	t := Ticket{
		Project: h.cfg.List.Project(),
		Host:    h.cfg.Self,
		Addrs:   addrs,
		Role:    role,
		Person:  person,
	}
	if _, err := rand.Read(t.Secret[:]); err != nil {
		return AnyTicket{}, fmt.Errorf("invite: random secret: %w", err)
	}
	now := h.cfg.Now()
	t.Expires = now.Add(TicketTTL).Truncate(time.Second).UTC()

	h.mu.Lock()
	h.purgeLocked(now)
	if len(h.tickets) >= maxTickets {
		h.mu.Unlock()
		return AnyTicket{}, ErrTooMany
	}
	h.tickets = append(h.tickets, t)
	h.mu.Unlock()
	h.opened()
	out := AnyTicket{Ticket: t}
	if h.hybrid {
		out.Pin = new(h.pin)
	}
	return out, nil
}

// Cancel withdraws the ticket t, if it is still outstanding.
func (h *Host) Cancel(t AnyTicket) {
	h.mu.Lock()
	h.tickets = slices.DeleteFunc(h.tickets, func(o Ticket) bool {
		return subtle.ConstantTimeCompare(o.Secret[:], t.Secret[:]) == 1
	})
	h.mu.Unlock()
	h.opened()
}

// Outstanding reports whether t can still be redeemed here: the host holds it and it has not
// expired. A redeemed, cancelled or expired ticket is not outstanding. The secret is compared
// with every ticket, in constant time.
func (h *Host) Outstanding(t AnyTicket) bool {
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
// the host answers Hello and takes requests to join. Its end, by itself or by
// this call, declines the requests that wait (rule IV-4).
func (h *Host) SetVisible(on bool) {
	h.mu.Lock()
	if on {
		h.visible = h.cfg.Now().Add(VisibleFor)
	} else {
		h.visible = time.Time{}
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

// Visible reports whether the window "visible to join" is open.
func (h *Host) Visible() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.cfg.Now().Before(h.visible)
}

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
	out := make([]Pending, 0, len(h.asks))
	for _, a := range h.asks {
		out = append(out, a.Pending)
	}
	slices.SortFunc(out, func(a, b Pending) int { return a.ID - b.ID })
	return out
}

// Answer accepts the request id with role, or refuses it.
func (h *Host) Answer(id int, accept bool, role trust.Role) error {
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
	if !ok {
		return ErrNoRequest // ended (rule IV-4)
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
	h.tickets = slices.DeleteFunc(h.tickets, func(t Ticket) bool { return t.Expired(now) })
}

// Serve answers one lobby request of version 1.0.0 from peer from, for
// p2p.Node.HandleLobby, by the rules of spec §8.2 ([p.Decide]). It returns
// false to give no answer at all (the stream is reset): for a request that does
// not decode, for Hello and a stranger's Ask while the host is not visible, for
// a request superseded by a newer one of the same device, for a second Welcome
// to one peer within [p.WelcomeInterval], when ctx (the stream) ends while a
// request waits, and for every request to the host of a hybrid list, which
// serves /inkwell/lobby/2.0.0 only (spec §8.9.7).
func (h *Host) Serve(ctx context.Context, from transport.PeerID, req []byte) ([]byte, bool) {
	if h.hybrid {
		return nil, false
	}
	r, err := DecodeRequest(req)
	if err != nil {
		return nil, false
	}
	rq := request{from: from, name: r.Name, read: h.cfg.Now()}
	switch r.Kind {
	case KindHello:
		return h.hello()
	case KindAsk:
		key, ok := h.requester(from)
		if !ok {
			return nil, false
		}
		rq.key, rq.fp = key, identity.Fingerprint(key, h.cfg.Lang)
		return h.replyV1(h.ask(ctx, rq))
	case KindRedeem:
		key, ok := h.requester(from)
		if !ok {
			return refuse(ReasonInvalid), true
		}
		rq.key = key
		return h.replyV1(h.redeem(ctx, rq, r.Project, r.Secret))
	}
	return nil, false
}

// ServeV2 answers one lobby request of version 2.0.0 from peer from, for p2p.Node.HandleLobbyV2, by the rules of spec
// §8.9: proven is the ML-DSA-65 key proven on the stream's connection, the only key an Add may carry (§8.9.2); the
// answer is written to w, a Welcome streamed op by op under the delays of §8.9.5 and, for a member, its byte budget
// (IV-8 version 2). It returns false to reset the stream: in the cases of [Host.Serve], for a request that names
// another key than the proven one or a member whose link is not proven under its bound key, for a member whose budget
// does not hold the Welcome, for a write past its deadline, and for every request to the host of a classical list.
func (h *Host) ServeV2(ctx context.Context, from transport.PeerID, proven, req []byte, w transport.LobbyReply) bool {
	if !h.hybrid {
		return false
	}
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
		rq.fp = identity.FingerprintV2(key, bound, h.cfg.Lang)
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
	// bound is, on 2.0.0, the ML-DSA-65 key proven on the link, which its Add carries; nil on 1.0.0.
	bound []byte
	// fp is the fingerprint an Ask shows.
	fp [4]string
}

// v2 reports whether r came on /inkwell/lobby/2.0.0.
func (r request) v2() bool { return r.bound != nil }

// outcome is how a request ends: d's answer, with, on 1.0.0, the encoded Welcome, and on 2.0.0 the Welcome to stream
// and its reservation in the requester's budget.
type outcome struct {
	key     ed25519.PublicKey
	welcome []byte
	v2      *p.WelcomeV2
	grant   *p.Grant
	d       p.Decision
}

// hello is the answer to Hello: who this host is, while it is visible; no answer otherwise.
func (h *Host) hello() ([]byte, bool) {
	if p.Decide(p.Situation{Stage: p.StageHello, Visible: h.Visible()}).Answer != p.AnswerHello {
		return nil, false
	}
	return Reply{Kind: ReplyHello, Machine: h.cfg.Machine, Title: genesis(h.cfg.List.Since(nil)).Name}.Encode(), true
}

func refuse(why Reason) []byte { return Reply{Kind: ReplyRefused, Reason: why}.Encode() }

// requester returns the authenticated key of from, if it is a valid one.
func (h *Host) requester(from transport.PeerID) (ed25519.PublicKey, bool) {
	key, err := h.cfg.KeyOf(from)
	return key, err == nil && identity.ValidatePublicKey(key) == nil
}

// redeem decides a Redeem request of the ticket (project, secret).
func (h *Host) redeem(ctx context.Context, rq request, project trust.ProjectID, secret [16]byte) outcome {
	return h.decide(ctx, rq, p.StageRedeem, rq.read, func(s *p.Situation) (trust.Op, *Ticket) {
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
func (h *Host) ticket(project trust.ProjectID, secret [16]byte) (Ticket, bool) {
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
		return Ticket{}, false
	}
	return h.tickets[found], true
}

// consume removes the ticket whose secret is secret.
func (h *Host) consume(secret [16]byte) {
	h.mu.Lock()
	h.tickets = slices.DeleteFunc(h.tickets, func(o Ticket) bool {
		return subtle.ConstantTimeCompare(o.Secret[:], secret[:]) == 1
	})
	h.mu.Unlock()
}

// ask decides an Ask request: a member's at once (IV-2), a stranger's once a person answered.
func (h *Host) ask(ctx context.Context, rq request) outcome {
	add := trust.Op{Kind: trust.OpAdd, Subject: rq.key, Name: identity.CleanName(rq.name), Key: rq.bound}
	if h.cfg.List.Role(rq.key) > 0 {
		return h.decide(ctx, rq, p.StageAsk, rq.read, func(*p.Situation) (trust.Op, *Ticket) { return add, nil })
	}
	a, d := h.addAsk(rq)
	if a == nil {
		return outcome{key: rq.key, d: d}
	}
	ans := h.await(ctx, a)
	if ans.end != p.EndAccept {
		d := p.Decide(p.Situation{Stage: p.StageAnswer, End: ans.end})
		if ans.end == p.EndDecline || ans.end == p.EndTimeout { // a judgement on this device, not the window's end
			h.rememberDecline(rq.key)
		}
		return outcome{key: rq.key, d: d}
	}
	return h.decide(ctx, rq, p.StageAnswer, h.cfg.Now(), func(s *p.Situation) (trust.Op, *Ticket) {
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
		return ans
	}
}

// rememberDecline keeps, for [AskTimeout], that key's Ask was declined; at most maxDeclined keys, the oldest
// forgotten first.
func (h *Host) rememberDecline(key ed25519.PublicKey) {
	now := h.cfg.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	maps.DeleteFunc(h.declined, func(_ string, at time.Time) bool { return now.Sub(at) >= AskTimeout })
	if len(h.declined) >= maxDeclined {
		oldest := ""
		for k, at := range h.declined {
			if oldest == "" || at.Before(h.declined[oldest]) {
				oldest = k
			}
		}
		delete(h.declined, oldest)
	}
	h.declined[string(key)] = now
}

// addAsk registers a stranger's waiting request when [p.Decide] says so, and
// returns it; otherwise it returns nil and the decision.
func (h *Host) addAsk(rq request) (*pendingAsk, p.Decision) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.cfg.Now()
	s := p.Situation{Stage: p.StageAsk, Visible: now.Before(h.visible)}
	if at, ok := h.declined[string(rq.key)]; s.Visible && ok && now.Sub(at) < AskTimeout {
		// Declined less than T_ask ago, and that answer was lost: the same answer, the people not asked again (IV-4).
		return nil, p.Decide(p.Situation{Stage: p.StageAnswer, End: p.EndDecline})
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
		return nil, d
	}
	h.nextID++
	a := &pendingAsk{
		ID: h.nextID, Peer: rq.from, Name: identity.CleanName(rq.name), Fingerprint: strings.Join(rq.fp[:], " · "),
		answer: make(chan answer, 1),
	}
	h.asks[a.ID] = a
	return a, d
}

// decide decides, under the admission lock, the request rq at stage, read (an Ask: accepted) at since (rule IV-3).
// prepare completes the situation (the ticket) and returns the Add to sign and the ticket it consumes. On 2.0.0 the
// Welcome is a stream whose bounds the sealed list keeps (§8.9.1), and a member's is reserved in its budget before
// anything changes (IV-8 version 2, §8.9.5): a budget that does not hold it ends the request without an answer.
func (h *Host) decide(ctx context.Context, rq request, stage p.Stage, since time.Time, prepare func(*p.Situation) (trust.Op, *Ticket)) outcome {
	key := rq.key
	release, ok := h.lock(ctx, key)
	if !ok {
		return outcome{key: key} // superseded, or the stream ended first
	}
	defer release()
	now := h.cfg.Now()
	s := p.Situation{
		Stage: stage, Member: h.cfg.List.Role(key) > 0, Visible: h.Visible(), SignOK: true,
		Elapsed: now.Sub(since), SinceWelcome: -1,
	}
	if !rq.v2() { // IV-8 version 1; version 2 is the budget below
		h.mu.Lock()
		if last, ok := h.welcomed[string(key)]; ok {
			s.SinceWelcome = now.Sub(last)
		}
		h.mu.Unlock()
	}
	tmpl, t := prepare(&s)
	var welcome []byte
	switch {
	case rq.v2():
		s.FitsNow, s.Fits = true, true
	case p.SizeMatters(s): // no list is encoded for a request refused before any size (review finding 1)
		welcome = h.welcome()
		s.FitsNow, s.Fits = len(welcome) <= MaxReply, fitsAdd(welcome)
	}
	d := p.Decide(s)
	if d.Sign {
		deadline := since.Add(DecisionTimeout)
		_, err := h.cfg.Issue(tmpl, func() error {
			switch {
			case !h.cfg.Now().Before(deadline):
				return ErrLate
			case !rq.v2() && !fitsAdd(h.welcome()): // the list grew from elsewhere since the decision (review finding 2)
				return errNoRoom
			}
			return nil
		})
		switch {
		case errors.Is(err, errNoRoom):
			s.Fits = false
			d = p.Decide(s)
		case err != nil:
			s.SignOK = false
			d = p.Decide(s)
		case !rq.v2():
			welcome = h.welcome()
		}
	}
	o := outcome{key: key, d: d, welcome: welcome}
	if rq.v2() && d.Answer == p.AnswerWelcome {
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

// budgetOf returns the Welcome budget of the member device key (IV-8 version 2), full when first asked for: a host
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

// errNoRoom says that the Welcome would not fit with one more op.
var errNoRoom = errors.New("invite: the Welcome would not fit with the Add")

// fitsAdd reports whether welcome, plus one Add of at most [trust.MaxOpSize] bytes and its length, fits in [MaxReply].
func fitsAdd(welcome []byte) bool { return len(welcome)+4+trust.MaxOpSize <= MaxReply }

// welcome returns the Welcome of the current list, built once per state of the list.
func (h *Host) welcome() []byte {
	h.cacheMu.Lock()
	defer h.cacheMu.Unlock()
	if n := h.cfg.List.Len(); n != h.cachedLen || h.cached == nil {
		h.builds.Add(1)
		ops := h.cfg.List.Since(nil)
		h.cached, h.cachedLen = Reply{Kind: ReplyWelcome, RootURL: genesis(ops).RootURL, Ops: ops}.Encode(), len(ops)
	}
	return h.cached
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

// replyV1 encodes the answer of o on 1.0.0; o.welcome is the Welcome of the current list.
func (h *Host) replyV1(o outcome) ([]byte, bool) {
	switch o.d.Answer {
	case p.AnswerRefused:
		return refuse(o.d.Reason), true
	case p.AnswerWelcome:
		if len(o.welcome) > MaxReply { // the list grew while this request was decided: never send an oversize Welcome
			return refuse(ReasonTooLarge), true
		}
		if !o.d.Sign { // IV-8 bounds the Welcomes a member can ask again; an admission's is given once
			now := h.cfg.Now()
			h.mu.Lock()
			maps.DeleteFunc(h.welcomed, func(_ string, at time.Time) bool { return now.Sub(at) >= WelcomeInterval })
			h.welcomed[string(o.key)] = now
			h.mu.Unlock()
		}
		return o.welcome, true
	}
	return nil, false
}

// sendV2 writes the answer of o on 2.0.0: a Refused, or the Welcome streamed op by op, each write under the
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

// writeSmall writes a one-object answer (Hello, Refused) on 2.0.0, within D_obj.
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

// Lobby is how a would-be member talks to a host it is connected to, on /inkwell/lobby/1.0.0; it is implemented by
// p2p.Node.
type Lobby interface {
	AskLobby(ctx context.Context, to transport.PeerID, req []byte) ([]byte, error)
}

// LobbyCaller opens a lobby stream to a connected host, offering versions in order (spec §8.9.7), and runs exchange on
// the version the host chose; a host that serves none of them gives [transport.ErrLobbyVersion]. It is implemented by
// p2p.Node.
type LobbyCaller interface {
	CallLobby(ctx context.Context, to transport.PeerID, versions []transport.LobbyVersion, exchange func(transport.LobbyVersion, transport.LobbyStream) error) error
}

// Joiner is the side of a device that wants to join a project.
type Joiner struct {
	// Lobby reaches the host on 1.0.0, for a ticket v1.
	Lobby Lobby
	// Caller reaches the host on the version it serves: 2.0.0 for a ticket v2, 2.0.0 or 1.0.0 without a ticket (Hello,
	// Ask).
	Caller LobbyCaller
	// KeyOf returns the key of a peer identity.
	KeyOf func(transport.PeerID) (ed25519.PublicKey, error)
	// Now returns the current time, which the delays of a streamed Welcome count on; the default is [time.Now].
	Now func() time.Time
	// Name is how this device wants to be called.
	Name string
	// Self is this device's key.
	Self ed25519.PublicKey
	// Key is this device's ML-DSA-65 public key, which its request on 2.0.0 carries and its admission must bind.
	Key []byte
}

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
	// Machine and Title are cleaned for display.
	Machine, Title string
}

// both are the versions offered without a ticket, 2.0.0 first (spec §8.9.7).
var both = []transport.LobbyVersion{transport.LobbyV2, transport.LobbyV1}

// Hello asks the connected host who it is, on the lobby version it serves. A host that is not visible does not
// answer, which is an error here.
func (j Joiner) Hello(ctx context.Context, host transport.PeerID) (Hello, error) {
	res, err := j.call(ctx, host, both, Request{Kind: KindHello}, nil)
	if err != nil {
		return Hello{}, err
	}
	if res.reply.Kind != ReplyHello {
		return Hello{}, fmt.Errorf("%w: unexpected reply", ErrMalformed)
	}
	return Hello{Machine: identity.CleanName(res.reply.Machine), Title: identity.CleanName(res.reply.Title)}, nil
}

// Redeem presents ticket t to its host, which must be connected, and checks
// what comes back: the member list must lead from the project's genesis (the
// project of the ticket) to a membership of this device, with the host as
// admin. A ticket v2 goes on /inkwell/lobby/2.0.0 only, never falling back to
// 1.0.0 (spec §8.3), and its Welcome must admit this device under its own key
// (§8.9.3). now is when the request was first sent: a retry (rule IV-5) sends
// the same request, which the host answers even past the ticket's expiry once
// this device is a member (rule IV-2).
func (j Joiner) Redeem(ctx context.Context, t AnyTicket, now time.Time) (*Joined, error) {
	if t.Expired(now) {
		return nil, ErrExpired
	}
	req := Request{Kind: KindRedeem, Project: t.Project, Secret: t.Secret, Name: j.Name}
	if t.Pin != nil {
		res, err := j.call(ctx, t.Host, []transport.LobbyVersion{transport.LobbyV2}, req, &t.Project)
		if err != nil {
			return nil, err
		}
		return j.joined(res, t.Host, &t.Project, t.Person)
	}
	rep, err := j.exchange(ctx, t.Host, req)
	if err != nil {
		return nil, err
	}
	return j.verify(rep, t.Host, &t.Project, t.Person)
}

// Ask asks the connected host to let this device join, on the lobby version it
// serves, and waits for a person of the project to answer. The project is not
// known in advance, so it is only checked to be coherent: the host's own genesis
// certifies it, and the person who accepted compared fingerprints.
func (j Joiner) Ask(ctx context.Context, host transport.PeerID) (*Joined, error) {
	res, err := j.call(ctx, host, both, Request{Kind: KindAsk, Name: j.Name}, nil)
	if err != nil {
		return nil, err
	}
	return j.joined(res, host, nil, nil)
}

func (j Joiner) exchange(ctx context.Context, host transport.PeerID, req Request) (Reply, error) {
	b, err := j.Lobby.AskLobby(ctx, host, req.Encode())
	if err != nil {
		return Reply{}, fmt.Errorf("invite: asking %s: %w: %w", host, ErrNoAnswer, err)
	}
	return decodeAnswer(b)
}

// decodeAnswer decodes a reply that is not a Welcome of 2.0.0; a Refused is a [*RefusedError].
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

// answerOf is what a lobby exchange gave: a reply, or on 2.0.0 the list of a Welcome, verified as it arrived.
type answerOf struct {
	list  *trust.List
	reply Reply
}

// call sends req to host, offering versions, and reads its answer on the version the host chose: on 1.0.0 one reply
// frame; on 2.0.0 the request carries this device's key and the answer is read from its first byte, a Welcome
// verified as it arrives (§8.9.3) against project (nil for an Ask). ctx's deadline, the attempt's (IV-5, IV-7), bounds
// the exchange until the answer's first byte, the header (§8.9.1); the body then runs under its own delays (§8.9.5),
// and only a cancellation of ctx stops it. A failure of the transport or a delay is [ErrNoAnswer] (IV-5 tries again);
// a Welcome that does not verify is final ([ErrBadProject], « invitation non valable »), and so is a host of another
// version ([ErrHostNeedsUpdate]).
func (j Joiner) call(ctx context.Context, host transport.PeerID, versions []transport.LobbyVersion, req Request, project *trust.ProjectID) (answerOf, error) {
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
	err := j.Caller.CallLobby(cctx, host, versions, func(v transport.LobbyVersion, s transport.LobbyStream) error {
		if v == transport.LobbyV1 {
			if err := framing.Write(s, req.Encode()); err != nil {
				return err
			}
			b, err := framing.Read(s, MaxReply)
			if err != nil {
				return err
			}
			answered.Store(true)
			res.reply, final = decodeAnswer(b)
			return final
		}
		if err := framing.Write(s, p.RequestV2{Request: req, Key: j.Key}.Encode()); err != nil {
			return err
		}
		var kind [1]byte
		if _, err := io.ReadFull(s, kind[:]); err != nil {
			return err
		}
		answered.Store(true)
		var terr error
		res, final, terr = j.readV2(s, kind[0], project)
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

// readV2 reads the rest of a 2.0.0 answer whose first byte is kind: a Welcome verified as it arrives, each read under
// the deadline of §8.9.5, or a one-object reply that ends with the stream. It returns the answer, or a verdict on it
// (wrapped in [ErrBadProject], or a [*RefusedError]), or a failure of the stream (a delay, a reset, a lost link).
func (j Joiner) readV2(s transport.LobbyStream, kind byte, project *trust.ProjectID) (res answerOf, verdict, failure error) {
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
	l, err := p.ReadWelcomeV2(io.MultiReader(bytes.NewReader([]byte{kind}), s), p.Joiner{Project: project, Public: j.Self, Key: j.Key}, func(total int) {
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

// joined checks the answer of an admission on either version: a Welcome of 1.0.0 is verified here; one of 2.0.0 was
// verified as it arrived, and the host must be one of its admins, as on 1.0.0.
func (j Joiner) joined(res answerOf, host transport.PeerID, project *trust.ProjectID, person *trust.Hash) (*Joined, error) {
	if res.list == nil {
		return j.verify(res.reply, host, project, person)
	}
	return j.check(res.list, host, person)
}

// verify checks a Welcome of 1.0.0 and builds the member list from it.
func (j Joiner) verify(rep Reply, host transport.PeerID, project *trust.ProjectID, person *trust.Hash) (*Joined, error) {
	if rep.Kind != ReplyWelcome {
		return nil, fmt.Errorf("%w: unexpected reply", ErrMalformed)
	}
	i := slices.IndexFunc(rep.Ops, isGenesis)
	if i < 0 {
		return nil, fmt.Errorf("%w: no genesis", ErrBadProject)
	}
	genesis := rep.Ops[i]
	id := trust.ProjectID(genesis.Hash())
	if project != nil && id != *project {
		return nil, fmt.Errorf("%w: another project", ErrBadProject)
	}
	list := trust.New(id)
	if _, err := list.ApplyAll(rep.Ops); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadProject, err)
	}
	switch {
	case list.Pending() > 0 || list.Len() != len(rep.Ops):
		return nil, fmt.Errorf("%w: incomplete or repeated ops", ErrBadProject)
	case rep.RootURL != genesis.RootURL:
		return nil, fmt.Errorf("%w: root url", ErrBadProject)
	}
	return j.check(list, host, person)
}

// check ends the verification of a list this device was admitted to, on either version: the host is one of its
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
