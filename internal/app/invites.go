package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/oioio-space/inkwell/internal/i18n"
	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
	"github.com/oioio-space/inkwell/internal/trust"
)

const (
	// codeSetupTimeout bounds how long Invite waits for a Wormhole code.
	codeSetupTimeout = 8 * time.Second
	// fetchTimeout bounds how long Join waits for a ticket behind a code.
	fetchTimeout = 30 * time.Second
	// probeTimeout bounds the greeting of one nearby device.
	probeTimeout = 4 * time.Second
	// maxProbes bounds how many nearby devices are greeted at once.
	maxProbes = 8
)

// JoinRequestsEvent publishes the host's full waiting-request snapshot to the webview.
const JoinRequestsEvent = "invite:requests"

// JoinRequestExpiredEvent tells the host's webview that a request nobody answered within T_ask has ended; its payload
// is that [JoinRequest].
const JoinRequestExpiredEvent = "invite:expired"

// carrier carries a ticket as a short code; [invite.Wormhole] implements it.
type carrier interface {
	Offer(ctx context.Context, t invite.Ticket) (code string, done <-chan error, err error)
	Fetch(ctx context.Context, code string) (invite.Ticket, error)
}

// lobbyNode is what the invitations need from the network node.
type lobbyNode interface {
	Network
	HandleLobbyV2(h p2p.LobbyV2Handler)
	invite.LobbyCaller
	SetOpen(until time.Time)
	Allow(who transport.PeerID, until time.Time)
	Nearby() []p2p.Nearby
	Drop(who transport.PeerID)
	Hangup(who transport.PeerID)
}

// Invitation is what [Session.Invite] returns: the two ways to give a ticket.
type Invitation struct {
	// Expires is when the invitation stops working.
	Expires time.Time `json:"expires"`
	// Code is the short code to say aloud or type, empty if it could not be
	// made (the logs say why: « invitation without a code »).
	Code string `json:"code"`
	// Text is the invitation to copy and paste where there is no Internet.
	Text string `json:"text"`
	// Refused is the stable key of the reason no invitation was made, empty
	// when one was: [RefusedNotMember] or [RefusedNotAdmin]. A refusal is a
	// result, not an error, so the webview shows its own sentence of the key.
	Refused string `json:"refused,omitzero"`
}

// Keys of [Invitation.Refused].
const (
	// RefusedNotMember: this device is not in the member list of the project.
	RefusedNotMember = "notMember"
	// RefusedNotAdmin: this device is a member, but not an admin.
	RefusedNotAdmin = "notAdmin"
)

// NearbyPerson is a visible device found on the local network.
type NearbyPerson struct {
	// Peer identifies the device, for [Session.Ask].
	Peer string `json:"peer"`
	// Machine is the name of the machine.
	Machine string `json:"machine"`
	// Name is the name the person who shares chose, cleaned; empty when they chose none. A row shows Name, or
	// Machine when it is empty (spec §8.9.1).
	Name string `json:"name"`
	// Title is the title of the project it offers.
	Title string `json:"title"`
}

// JoinRequest is a request to join that waits for an answer.
type JoinRequest struct {
	// ID names the request in [Session.Answer].
	ID int `json:"id"`
	// Peer identifies the device.
	Peer string `json:"peer"`
	// Name is the name the person gave.
	Name string `json:"name"`
	// Words is the person's four English words (spec §8.9.6), whatever the interface language, to compare aloud with
	// them. [Session.Answer] must be given them back: an answer applies only to the request whose words were shown.
	Words [4]string `json:"words"`
}

// invites runs the invitations of a runtime: the tickets this device issues
// and serves, and the project it asks to join. The project it works on never
// changes: a join into another one is held, then written while the runtime
// closes (see [invites.hold]).
type invites struct {
	node    lobbyNode
	wiring  *Wiring
	dev     *identity.Device
	carrier carrier
	log     *slog.Logger
	ctx     context.Context
	cancel  context.CancelFunc
	now     func() time.Time
	store   *opStore
	list    *trust.List
	host    *invite.Host
	// exp holds the pin of a join under way (see [expectations]); nil in tests without a node.
	exp     *expectations
	machine string
	// chg is the project change of the image and folder the folder of the open project: a join
	// into another project is held in the first and installed beside the second.
	chg            *change
	folder         string
	onJoinRequests func([]JoinRequest)
	onExpired      func(JoinRequest)
	wg             sync.WaitGroup

	// joining serializes the joins.
	joining sync.Mutex

	// mu guards the fields below and every call to node.SetOpen and
	// node.Allow, so that the last window computed is the one set.
	mu sync.Mutex
	// letIn counts, per peer, the joins and greetings that let it in (rule IV-7).
	letIn map[transport.PeerID]int
}

// newInvites starts the invitations of the project of list, stored in store.
// store is closed by [invites.close].
func newInvites(ctx context.Context, node lobbyNode, w *Wiring, dev *identity.Device, list *trust.List, store *opStore, c carrier, log *slog.Logger, onJoinRequests func([]JoinRequest), onExpired func(JoinRequest)) *invites {
	ctx, cancel := context.WithCancel(ctx)
	inv := &invites{
		node: node, wiring: w, dev: dev, carrier: c, log: log,
		ctx: ctx, cancel: cancel, now: time.Now, store: store, list: list,
		machine: identity.MachineName(), onJoinRequests: onJoinRequests, onExpired: onExpired,
	}
	inv.host = inv.newHost(list)
	node.HandleLobbyV2(inv.serveV2)
	return inv
}

func (inv *invites) newHost(list *trust.List) *invite.Host {
	var onPending func([]invite.Pending) // nil without a hook: the Host then takes no snapshot at all
	if inv.onJoinRequests != nil {
		onPending = func(pending []invite.Pending) { inv.onJoinRequests(joinRequests(pending)) }
	}
	return invite.NewHost(invite.HostConfig{
		List:         list,
		Issue:        inv.wiring.IssueIf,
		KeyOf:        p2p.KeyFromID,
		Addrs:        inv.addrs,
		OnOpen:       inv.hostOpen,
		Now:          inv.now,
		Self:         inv.node.Local(),
		SelfKey:      inv.dev.Public(),
		SelfBoundKey: inv.dev.MLDSAPublicKey(),
		Machine:      inv.machine,
		OnPending:    onPending,
		OnExpired:    expiredHook(inv.onExpired),
	})
}

// joinRequests is the webview's view of the host's waiting requests, in the same order; never nil, so an empty
// snapshot reaches the webview as an empty list.
func joinRequests(pending []invite.Pending) []JoinRequest {
	requests := make([]JoinRequest, len(pending))
	for i, p := range pending {
		requests[i] = JoinRequest{ID: p.ID, Peer: string(p.Peer), Name: p.Name, Words: p.Words}
	}
	return requests
}

// expiredHook is the host's [invite.HostConfig.OnExpired] for a webview callback; nil without one.
func expiredHook(f func(JoinRequest)) func(invite.Pending) {
	if f == nil {
		return nil
	}
	return func(p invite.Pending) { f(joinRequests([]invite.Pending{p})[0]) }
}

func (inv *invites) currentHost() *invite.Host {
	inv.mu.Lock()
	defer inv.mu.Unlock()
	return inv.host
}

func (inv *invites) currentList() *trust.List {
	inv.mu.Lock()
	defer inv.mu.Unlock()
	return inv.list
}

// serveV2 is the lobby handler of the node (/inkwell/lobby/2.0.0).
func (inv *invites) serveV2(ctx context.Context, from transport.PeerID, proven, req []byte, w transport.LobbyReply) bool {
	return inv.currentHost().ServeV2(ctx, from, proven, req, w)
}

// hostOpen lets strangers connect until when the host serves them.
func (inv *invites) hostOpen(until time.Time) {
	inv.mu.Lock()
	defer inv.mu.Unlock()
	inv.node.SetOpen(until)
}

// untilClosed is the end of a window that lasts until it is closed: the join's
// own deadlines bound it (rule IV-7).
var untilClosed = time.Unix(1<<40, 0)

// openForJoin lets the devices it contacts, and only them, connect until the
// returned function is called (rule IV-7): never for a fixed time counted
// before the request, which would close the host's connection while it still
// decides.
func (inv *invites) openForJoin(peers ...transport.PeerID) (closeWindow func()) {
	inv.mu.Lock()
	if inv.letIn == nil {
		inv.letIn = make(map[transport.PeerID]int)
	}
	for _, p := range peers {
		if inv.letIn[p]++; inv.letIn[p] == 1 {
			inv.node.Allow(p, untilClosed)
		}
	}
	inv.mu.Unlock()
	return func() {
		inv.mu.Lock()
		defer inv.mu.Unlock()
		for _, p := range peers {
			if inv.letIn[p]--; inv.letIn[p] == 0 {
				delete(inv.letIn, p)
				inv.node.Allow(p, time.Time{})
			}
		}
	}
}

// addrs returns the addresses to put in a ticket, the most useful first: on
// the network (QUIC before TCP), then on this machine, then through a relay.
func (inv *invites) addrs() []string {
	addrs := slices.Clone(inv.node.Addrs())
	rank := func(a string) int {
		r := 0
		switch {
		case strings.Contains(a, "/p2p-circuit"):
			r += 4
		case strings.HasPrefix(a, "/ip4/127.") || strings.HasPrefix(a, "/ip6/::1/"):
			r += 2
		}
		if !strings.Contains(a, "/quic-v1") {
			r++
		}
		return r
	}
	slices.SortStableFunc(addrs, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })
	return slices.Compact(addrs)
}

// invite issues a ticket and offers it as a code.
func (inv *invites) invite(role trust.Role, person *trust.Hash) (Invitation, error) {
	t, err := inv.currentHost().Invite(role, person)
	if errors.Is(err, trust.ErrNotAdmin) {
		// Demoted between the check of the session and the one of the host: the
		// same refusal, as a result, never an error (N-2).
		return Invitation{Refused: cmp.Or(inv.refusal(), RefusedNotAdmin)}, nil
	}
	if err != nil {
		return Invitation{}, fmt.Errorf("invite: %w", err)
	}
	out := Invitation{Expires: t.Expires, Text: t.Text()}
	if inv.carrier == nil { // codes are turned off: the text alone
		return out, nil
	}
	code, err := inv.offer(t)
	if err != nil { // the invitation works without a code; err's text is inkwell's (internal/invite bounds the server's)
		inv.log.Info("invitation without a code", "err", err)
		return out, nil
	}
	out.Code = code
	return out, nil
}

// Answers of [Session.InvitationState].
const (
	// InvitationOpen: the ticket is held, the invitation works.
	InvitationOpen = "open"
	// InvitationUsed: the ticket was redeemed or withdrawn.
	InvitationUsed = "used"
	// InvitationExpired: the ticket reached its end.
	InvitationExpired = "expired"
)

// state says what became of the invitation text made by this device (rule J-8).
func (inv *invites) state(text string) (string, error) {
	t, err := invite.ParseTextV2(strings.TrimSpace(text))
	if err != nil {
		return "", fmt.Errorf("invitation state: %w", err)
	}
	switch {
	case t.Expired(inv.now()):
		return InvitationExpired, nil
	case inv.currentHost().Outstanding(t):
		return InvitationOpen, nil
	}
	return InvitationUsed, nil
}

// offer publishes t as a code, which stays valid until t expires or is
// received.
func (inv *invites) offer(t invite.Ticket) (string, error) {
	ctx, cancel := context.WithDeadline(inv.ctx, t.Expires)
	type result struct {
		err  error
		code string
	}
	res := make(chan result, 1)
	inv.wg.Go(func() {
		defer cancel()
		code, done, err := inv.carrier.Offer(ctx, t)
		res <- result{err, code}
		if err != nil {
			return
		}
		if err := <-done; err != nil { // nil once received
			inv.log.Debug("code offer ended", "err", err)
		}
	})
	select {
	case r := <-res:
		return r.code, r.err
	case <-time.After(codeSetupTimeout):
		cancel()
		return "", errors.New("the code server did not answer")
	}
}

// ticket reads what a person gave to join: an invitation text or a code.
func (inv *invites) ticket(ctx context.Context, codeOrText string) (invite.Ticket, error) {
	s := strings.TrimSpace(codeOrText)
	if !invite.LooksLikeCode(s) {
		return invite.ParseTextV2(s)
	}
	if inv.carrier == nil {
		return invite.Ticket{}, errors.New("codes are turned off")
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	return inv.carrier.Fetch(ctx, s)
}

// join redeems the ticket and holds the project it leads to.
func (inv *invites) join(ctx context.Context, codeOrText string) (JoinResult, error) {
	if inv.ctx.Err() != nil {
		return JoinResult{}, errLeaving // stopped (see [invites.stop])
	}
	t, err := inv.ticket(ctx, codeOrText)
	if err != nil {
		return JoinResult{}, err
	}
	inv.joining.Lock()
	defer inv.joining.Unlock()
	switch {
	case inv.ctx.Err() != nil:
		return JoinResult{}, errLeaving
	case t.Host == inv.node.Local():
		return JoinResult{}, fmt.Errorf("%w: this is your own invitation", invite.ErrMalformed)
	case t.Expired(inv.now()):
		return JoinResult{}, invite.ErrExpired
	}
	if inv.exp != nil {
		// Every connection to the host, from the first, proves the pinned key (spec §8.3), or closes.
		defer inv.exp.pin(t.Host, t.HostKeySHA256)()
	}
	return inv.enter(ctx, t.Host, t.Addrs, invite.KindRedeem, func(ctx context.Context, first time.Time) (*invite.Joined, error) {
		return inv.joiner(identity.MachineName()).Redeem(ctx, t, first) // a retry resends the first request (IV-5)
	})
}

// ask asks the nearby device peer, which is visible, to let this one join,
// and waits for a person to answer.
func (inv *invites) ask(ctx context.Context, peer transport.PeerID, name, hostWords string) (JoinResult, error) {
	if err := invite.CheckEntry(hostWords); err != nil {
		return JoinResult{}, askCoded(err) // what the person typed does not read: nothing is connected
	}
	nearby := inv.node.Nearby()
	i := slices.IndexFunc(nearby, func(n p2p.Nearby) bool { return n.ID == peer })
	if i < 0 {
		return JoinResult{}, askCoded(fmt.Errorf("join: %w: this device is not nearby anymore", invite.ErrNoAnswer))
	}
	addrs := nearby[i].Addrs
	inv.joining.Lock()
	defer inv.joining.Unlock()
	res, err := inv.enter(ctx, peer, addrs, invite.KindAsk, func(ctx context.Context, _ time.Time) (*invite.Joined, error) {
		// Name or machine, as a host's person is shown to a joiner: the rule is invite.Hello.Shown.
		return inv.joiner(cmp.Or(identity.CleanName(name), identity.MachineName())).Ask(ctx, peer, hostWords)
	})
	return res, askCoded(err)
}

// askCoded gives the webview the reason an Ask ended without admission as an error code, never a text (rule L-9): a
// refusal of the host by its reason, a transport that ended the retries (the host does not answer), a host of another
// version, a reply that does not verify, the words typed (they do not read, or they are not those of the device reached:
// AV-1, AV-2 of §8.9.6). Any other error (a cancellation, a close) is returned as it is.
func askCoded(err error) error {
	if err == nil {
		return nil
	}
	if r, ok := errors.AsType[*invite.RefusedError](err); ok {
		switch r.Reason {
		case invite.ReasonDeclined: // a person refused
			return i18n.Coded(i18n.CodeAskDeclined, err)
		case invite.ReasonNoAnswer: // nobody decided: T_ask, or the end of the window; never read as a refusal
			return i18n.Coded(i18n.CodeAskNoAnswer, err)
		case invite.ReasonBusy:
			return i18n.Coded(i18n.CodeAskBusy, err)
		case invite.ReasonFailed:
			return i18n.Coded(i18n.CodeAskFailed, err)
		}
		return i18n.Coded(i18n.CodeJoinInvalid, err) // not a reason an Ask can end with: the host's reply is not a valid one
	}
	switch {
	case errors.Is(err, invite.ErrEntryIllegible): // what the person typed does not read (AV-2)
		return i18n.Coded(i18n.CodeAskWordsIllegible, err)
	case errors.Is(err, invite.ErrWordsDiffer): // the device reached is not the one whose words were typed (AV-1)
		return i18n.Coded(i18n.CodeAskWordsDiffer, err)
	case errors.Is(err, invite.ErrHostNeedsUpdate):
		return i18n.Coded(i18n.CodeHostUpdate, err)
	case errors.Is(err, invite.ErrNoAnswer): // the transport ended every retry, or there was no connection at all
		return i18n.Coded(i18n.CodeAskUnreachable, err)
	case errors.Is(err, invite.ErrBadProject), errors.Is(err, invite.ErrMalformed):
		return i18n.Coded(i18n.CodeJoinInvalid, err)
	}
	return err
}

// enter connects to host, which this device lets in until it returns (rule
// IV-7), has it admit this device with admit, a request of kind, and holds the
// project it joined ([invites.hold]). After a transport failure it reconnects
// and sends the request again, as [invite.NextAttempt] says (rule IV-5); each
// attempt waits for its reply until [invite.Deadline] after its send. The
// connection is dropped if that fails. The caller holds inv.joining.
func (inv *invites) enter(ctx context.Context, host transport.PeerID, addrs []string, kind invite.RequestKind, admit admitFunc) (JoinResult, error) {
	if err := inv.chg.leaving(); err != nil {
		return JoinResult{}, err // a request started while this one waited its turn (rule N-13)
	}
	defer inv.openForJoin(host)()
	cctx, cancel := context.WithTimeout(ctx, invite.Deadline(kind)) // the connection is bounded as a request is
	err := inv.node.Connect(cctx, host, addrs)
	cancel()
	if err != nil {
		return JoinResult{}, fmt.Errorf("join: %w: %w", invite.ErrNoAnswer, err) // no connection is no answer: the host is not reachable
	}
	joined, err := inv.attempts(ctx, host, addrs, kind, admit)
	if err != nil {
		inv.node.Drop(host)
		return JoinResult{}, fmt.Errorf("join: %w", err)
	}
	res, err := inv.hold(joined, addrs)
	if err != nil {
		inv.node.Drop(host)
		return JoinResult{}, err
	}
	return res, nil
}

// admitFunc sends one attempt of a join's request; first is the time of its first send.
type admitFunc func(ctx context.Context, first time.Time) (*invite.Joined, error)

// attempts sends the request of admit to the connected host, and again after each transport failure, by
// [invite.NextAttempt] (rule IV-5). The start budget counts from the first send; the connection before it is not
// counted. A failed reconnection is left to the next attempt, which then fails in transport at once.
func (inv *invites) attempts(ctx context.Context, host transport.PeerID, addrs []string, kind invite.RequestKind, admit admitFunc) (*invite.Joined, error) {
	first := inv.now()
	for n := 1; ; n++ {
		actx, cancel := context.WithTimeout(ctx, invite.Deadline(kind)) // this attempt's own deadline (IV-7)
		joined, err := admit(actx, first)
		cancel()
		if ctx.Err() != nil {
			return nil, ctx.Err() // the person cancelled
		}
		next := invite.NextAttempt(kind, resultOf(err), n, inv.now().Sub(first))
		switch next.Action {
		case invite.ActionDone:
			return joined, nil
		case invite.ActionStop:
			return nil, err
		}
		inv.log.Info("join: no answer, trying again", "attempt", n, "after", next.After, "err", err)
		if err := sleep(ctx, next.After); err != nil {
			return nil, err
		}
		cctx, cancel := context.WithDeadline(ctx, first.Add(invite.Deadline(kind))) // within the start budget
		if err := inv.node.Connect(cctx, host, addrs); err != nil {                 // the same connection if it still stands
			inv.log.Info("join: reconnect failed", "err", err)
		}
		cancel()
	}
}

// sleep waits for d, or until ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// resultOf is what an attempt that returned err gave (rule IV-5).
func resultOf(err error) invite.Result {
	switch {
	case err == nil:
		return invite.ResultWelcome
	case errors.Is(err, invite.ErrNoAnswer):
		return invite.ResultTransport
	}
	if _, ok := errors.AsType[*invite.RefusedError](err); ok {
		return invite.ResultRefused
	}
	return invite.ResultInvalidReply
}

func (inv *invites) joiner(name string) invite.Joiner {
	return invite.Joiner{
		Caller: inv.node, KeyOf: p2p.KeyFromID, Name: name, Self: inv.dev.Public(), Key: inv.dev.MLDSAPublicKey(),
	}
}

// refusal returns the key of why this device cannot invite, or "" if it can.
func (inv *invites) refusal() string {
	list := inv.currentList()
	var key string
	switch {
	case standingOf(list, inv.dev.Public()) != StandingMember:
		key = RefusedNotMember
	case list.Role(inv.dev.Public()) != trust.RoleAdmin:
		key = RefusedNotAdmin
	default:
		return ""
	}
	inv.log.Info("invitation refused", "reason", key, "err", trust.ErrNotAdmin)
	return key
}

// probeTargets are the nearby devices worth greeting: those not linked already. A
// linked peer is known, and a failed greeting must not hang up a working link.
func probeTargets(found []p2p.Nearby, linked []transport.PeerID) []p2p.Nearby {
	return slices.DeleteFunc(found, func(n p2p.Nearby) bool { return slices.Contains(linked, n.ID) })
}

// nearby greets the visible devices of the local network.
func (inv *invites) nearby(ctx context.Context) []NearbyPerson {
	found := probeTargets(inv.node.Nearby(), inv.node.Peers())
	found = found[:min(len(found), maxProbes)]
	if len(found) == 0 {
		return nil
	}
	ids := make([]transport.PeerID, len(found))
	for i, n := range found {
		ids[i] = n.ID
	}
	defer inv.openForJoin(ids...)()
	var (
		mu  sync.Mutex
		out []NearbyPerson
		wg  sync.WaitGroup
	)
	for _, n := range found {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, probeTimeout)
			defer cancel()
			if err := inv.node.Connect(ctx, n.ID, n.Addrs); err != nil {
				return
			}
			h, err := inv.joiner("").Hello(ctx, n.ID)
			if err != nil {
				inv.node.Hangup(n.ID) // not visible, or not an inkwell that answers; a member stays wanted
				return
			}
			mu.Lock()
			out = append(out, NearbyPerson{Peer: string(n.ID), Machine: h.Machine, Name: h.Name, Title: h.Title})
			mu.Unlock()
		})
	}
	wg.Wait()
	slices.SortFunc(out, func(a, b NearbyPerson) int { return cmp.Compare(a.Peer, b.Peer) })
	return out
}

// myRoleAndPerson returns this device's role and person in the project.
func (inv *invites) myRoleAndPerson() (trust.Role, trust.Hash, error) {
	for _, m := range inv.currentList().Members() {
		if m.Pub.Equal(inv.dev.Public()) {
			return m.Role, m.Person, nil
		}
	}
	return 0, trust.Hash{}, trust.ErrNotAdmin
}

// close stops the invitations and releases what they hold.
func (inv *invites) close() error {
	inv.stop()
	return inv.store.close()
}

// stop ends the lobby, the invitation host and the joins under way; the store stays open.
func (inv *invites) stop() {
	inv.node.HandleLobbyV2(nil)
	inv.cancel()
	inv.wg.Wait()
}

// takeOver returns the write of a take-over of the project of m by this device (rule N-5): its
// genesis is signed and checked here, in memory; [finishTakeOver] archives the list and installs
// it once [Runtime.Close] stopped everything else. Nothing is written and nothing is adopted:
// the running session keeps its project until the restart (rule N-11).
func (inv *invites) takeOver(m project.Meta) (changeWrite, error) {
	g, err := takeOverGenesis(inv.dev, m)
	if err != nil {
		return nil, err
	}
	return func(st *opStore) error { return finishTakeOver(st, g, inv.now(), inv.log) }, nil
}

// finishChange runs the recorded change write of c on the member-list store, under the
// invitation lock: once [invites.stop] returned, nothing else writes the list (rule N-13).
func (inv *invites) finishChange(c *change) error {
	inv.joining.Lock()
	defer inv.joining.Unlock()
	return c.finish(inv.store)
}
