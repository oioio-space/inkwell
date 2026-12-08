package p2p

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/frame"
	"github.com/oioio-space/inkwell/protocol/linkproof"
)

// The scope of a proven connection (spec §8.8.10, block PQ1d2c5; model docs/protocol/tla/LinkEligibility.tla): a
// scoped stream, every /inkwell/* stream but the link proof's, runs only on a connection whose own proof verified and
// whose proven key the expectation now in force for the peer admits; a project stream also to a member. The node owns
// the expectations (Node.Expect): the change, the close of every proven connection whose key the new expectation
// refuses, and every per-stream gate are one step, under lpMu.

// scopeKind is the kind of a scoped stream (the model's lobby and project, and the link probe). The gate compares the
// key for every kind; a project stream also needs the peer to be a member, which the node holds in the record of the
// expectation (linkproof.Expect.Member).
type scopeKind = linkproof.ScopeKind

const (
	// scopeLobby is a lobby request: open to a stranger when no key is expected.
	scopeLobby = linkproof.ScopeLobby
	// scopeProject is a sync, bulk or fill stream: to a member only.
	scopeProject = linkproof.ScopeProject
	// scopeProbe is the link probe: not a project stream, it passes the key comparison and not the member condition.
	scopeProbe = linkproof.ScopeProbe
)

// Why the gate refuses a scoped stream.
var (
	// errScopeKey is a key the expectation of the moment refuses: the connection is closed, the peer is not, or no
	// longer, who the node expects.
	errScopeKey = errors.New("the key proven on the connection is not the one expected")
	// errScopeNoProof is a connection that carries no proof (to a relay server, spec §8.8.2): no scoped stream runs on it.
	errScopeNoProof = errors.New("the connection needs no proof, and carries no scoped stream")
	// errScopeMember is a project stream of a peer that is not a member: it is refused before any acknowledgment, and
	// the connection stays (a stranger may be in the lobby).
	errScopeMember = errors.New("the peer is not a member")
)

// scopeStat is what the node keeps, per peer, of the rule at work: the readout of the netsim scenarios, carried by
// transport.Link. Under lpMu.
type scopeStat struct {
	// keyRefused counts the scoped streams refused for their key (rule R-E1), rejudgeClosed the connections closed by
	// a change of the expectation (R-E3), counted apart: an honest peer can meet it.
	keyRefused, rejudgeClosed int
	// conns are the live connections that carried a scoped stream.
	conns map[network.Conn]struct{}
	// connectedBeforePin is set when a connection to the peer was up as its pin was set; dialsAfterPin counts the
	// connections a call of Connect dialed to it while a pin was set.
	connectedBeforePin bool
	dialsAfterPin      int
}

// statLocked returns the figures of p, creating them. The caller holds lpMu.
func (n *Node) statLocked(p peer.ID) *scopeStat {
	if n.scoped == nil {
		n.scoped = make(map[peer.ID]*scopeStat)
	}
	ss := n.scoped[p]
	if ss == nil {
		ss = &scopeStat{conns: make(map[network.Conn]struct{})}
		n.scoped[p] = ss
	}
	return ss
}

// proven reports whether the proof ended and verified. The caller holds lpMu or has seen done closed.
func (st *linkState) proven() bool {
	select {
	case <-st.done:
		return st.err == nil
	default:
		return false
	}
}

// settled reports whether the proof ended, verified or not.
func (st *linkState) settled() bool {
	select {
	case <-st.done:
		return true
	default:
		return false
	}
}

// scopeKindOf is the kind of the scoped stream of protocol proto that the node opens through openProven.
func scopeKindOf(proto protocol.ID) scopeKind {
	if proto == ProtocolLobbyV2 {
		return scopeLobby
	}
	return scopeProject
}

// scopeGate judges a scoped stream of kind k on c under the expectation of this moment (rule R-E1), opened by the
// node or accepted from the peer, once the proof of c ended. A key the expectation refuses closes c. It takes lpMu, the
// lock of Node.Expect: the verdict never reads an expectation that the re-judgement of c has not run against (R-E3).
func (n *Node) scopeGate(c network.Conn, k scopeKind) error {
	if !n.proofNeeded(c) {
		if k == scopeProbe {
			return nil // the first hop's loss figure of a link behind a relay, which carries nothing of the peer's
		}
		return errScopeNoProof
	}
	n.lpMu.Lock()
	err := n.gateLocked(c, k)
	n.lpMu.Unlock()
	return closeOnKey(c, err)
}

// closeOnKey closes c if err is a refusal for its key, and returns err.
func closeOnKey(c network.Conn, err error) error {
	if errors.Is(err, errScopeKey) {
		_ = c.Close()
	}
	return err
}

// gateLocked is the gate of R-E1 for a stream on c: the verdict of judgeConnLocked, and the connection noted as one
// that carried a scoped stream. A project stream of a stranger is refused and the connection stays (a stranger may be
// in the lobby). The caller holds lpMu.
func (n *Node) gateLocked(c network.Conn, k scopeKind) error {
	if err := n.judgeConnLocked(c, k, false); err != nil {
		return err
	}
	n.statLocked(c.RemotePeer()).conns[c] = struct{}{}
	return nil
}

// judgeConnLocked is the one judgement of rules R-E1 and R-E3 of c under the expectation of this moment: the
// connection must be proven and not judged yet, its own key must be admitted, and for a project stream the peer must
// be a member, read in the same record. A key refusal marks c judged and counts one (the caller closes c). A stranger
// is refused with errScopeMember; it also marks c judged and counts one apart from the key refusals when
// strangerCloses, the case of a frame read on c (the caller closes c), and leaves c alone otherwise. The caller holds
// lpMu.
func (n *Node) judgeConnLocked(c network.Conn, k scopeKind, strangerCloses bool) error {
	st := n.lproofs[c] // the stream's own connection
	if st == nil || !st.proven() || st.rejudged {
		return fmt.Errorf("%w: the connection is not proven", errLinkUnproven)
	}
	p := c.RemotePeer()
	if !n.expects[p].Admits(st.key) {
		n.rejudgeLocked(st, &n.statLocked(p).keyRefused)
		return fmt.Errorf("%w (%w)", errScopeKey, errLinkUnproven)
	}
	if k == scopeProject && !n.memberLocked(p) {
		if strangerCloses {
			// A project frame of a peer that is no member (any more): nothing is delivered. It is the re-judgement of the
			// connection under the status of the moment, counted as one (R-E3), once.
			ss := n.statLocked(p)
			n.rejudgeLocked(st, &ss.rejudgeClosed)
		}
		return errScopeMember
	}
	return nil
}

// rejudgeLocked marks st judged, so that it is judged and counted once, and counts it in counter. The caller holds
// lpMu.
func (n *Node) rejudgeLocked(st *linkState, counter *int) {
	st.rejudged = true
	*counter++
}

// memberLocked reports whether p is a member: the record of its expectation says so when the application keeps the
// records (Options.ExpectMembers), Options.Admit otherwise. The caller holds lpMu.
func (n *Node) memberLocked(p peer.ID) bool {
	if n.opts.ExpectMembers {
		return n.expects[p].Member
	}
	return n.member(p)
}

// awaitScoped returns once c carries a scoped stream of kind k: its proof ended and verified, and the gate lets the
// stream through; the failure otherwise.
func (n *Node) awaitScoped(ctx context.Context, c network.Conn, k scopeKind) error {
	_, err := n.awaitGate(ctx, c, k)
	return err
}

// awaitGate is awaitScoped, and says whether it had to wait for the proof. A connection proven already, the common
// case, is judged in one step under lpMu: the proof is read and the gate runs under the one lock; the wait for an
// unsettled proof is outside it.
func (n *Node) awaitGate(ctx context.Context, c network.Conn, k scopeKind) (waited bool, err error) {
	if !n.proofNeeded(c) {
		return false, n.scopeGate(c, k)
	}
	n.lpMu.Lock()
	proven := n.lproofs[c] != nil && n.lproofs[c].proven()
	if proven {
		err = n.gateLocked(c, k)
	}
	n.lpMu.Unlock()
	if proven {
		return false, closeOnKey(c, err)
	}
	if err := n.awaitLink(ctx, c); err != nil {
		return true, err
	}
	return true, n.scopeGate(c, k)
}

// awaitProbe is awaitScoped for the link probe, which passes the key comparison and not the member condition (decision
// of 2026-12-07: it is not a project stream).
func (n *Node) awaitProbe(ctx context.Context, c network.Conn) error {
	return n.awaitScoped(ctx, c, scopeProbe)
}

// whileLive runs deliver, under lpMu, if c may still deliver what it reads: it is proven under a key the expectation of
// this moment admits and its peer is a member (rule R-E3: no byte is delivered after a change that refuses its
// connection). It reports whether it ran; if not, the caller closes c. The caller may hold Node.mu, which comes
// before lpMu; deliver may take no other lock.
func (n *Node) whileLive(c network.Conn, deliver func()) bool {
	if !n.proofNeeded(c) {
		return false
	}
	n.lpMu.Lock()
	defer n.lpMu.Unlock()
	if n.judgeConnLocked(c, scopeProject, true) != nil {
		return false
	}
	deliver()
	return true
}

// Expect sets what the node expects of the peer who (spec §8.8.3 rule 3, §8.8.10): the key a member list binds to it,
// the SHA-256 a ticket pins, both when both apply, and whether it is a member; the zero value expects nothing. It is
// the one place the expectations live. In the same step, under the lock the gates take, every proven connection of the
// peer whose own key e refuses is closed with its streams, and the frames it queued are dropped; one it admits is
// kept, without a new proof, and offered at once what the peer's new status allows (a session to a member just
// admitted). A bound key or a membership that goes (a removal) closes every connection of the peer. The close is no
// violation: an honest peer can meet it; it is counted apart from key refusals and logged. A record equal to the one held
// is no event: the connections are judged anew, and none is offered anything. e is copied.
func (n *Node) Expect(who transport.PeerID, e linkproof.Expect) {
	p, ok := parseID(who)
	if !ok || p == n.h.ID() {
		return
	}
	e = linkproof.Expect{Key: bytes.Clone(e.Key), KeySHA256: bytes.Clone(e.KeySHA256), Member: e.Member}
	// The frames of the connections the step closes are dropped in the step: Recv takes mu, which comes before lpMu, so
	// it cannot return one of them between the close and the drop.
	n.mu.Lock()
	n.lpMu.Lock()
	same := n.expects[p].Equal(e)
	old := n.storeLocked(p, e)
	if hook := n.opts.afterExpectStore; hook != nil {
		hook() // a test hook, in the middle of the step
	}
	closed, kept := n.judgeLocked(p, old, e)
	n.lpMu.Unlock()
	lost := n.dropQueuedLocked(closed)
	n.mu.Unlock()
	for _, p := range lost { // rule P-18: the receiver restarts its own session with a peer whose frames it dropped
		n.restartPeer(p)
	}
	if len(closed) > 0 {
		n.log.Info("p2p: link not proven: the expectation for the peer changed", "closed", len(closed))
	}
	if !same { // a record told again is no event: it re-judges, and offers nothing
		n.offerOpenings(p, kept)
	}
}

// storeLocked records e as the expectation for p and returns the one it replaces. The caller holds lpMu.
func (n *Node) storeLocked(p peer.ID, e linkproof.Expect) (old linkproof.Expect) {
	old = n.expects[p]
	if n.expects == nil {
		n.expects = make(map[peer.ID]linkproof.Expect)
	}
	if e.IsZero() {
		delete(n.expects, p)
	} else {
		n.expects[p] = e
	}
	if old.KeySHA256 == nil && e.KeySHA256 != nil && len(n.connsLocked(p)) > 0 {
		n.statLocked(p).connectedBeforePin = true
	}
	return old
}

// judgeLocked is the second half of the one step of Expect: every connection of p judged under e, which replaced old.
// It returns the connections it closed and the proven ones it kept. The caller holds lpMu.
func (n *Node) judgeLocked(p peer.ID, old, e linkproof.Expect) (closed, kept []network.Conn) {
	removal := old.Removes(e)
	for _, c := range n.connsLocked(p) {
		st := n.lproofs[c]
		switch {
		case removal || (st.proven() && !e.Admits(st.key)):
			_ = c.Close()
			n.rejudgeLocked(st, &n.statLocked(p).rejudgeClosed)
			closed = append(closed, c)
		case st.proven():
			kept = append(kept, c)
		}
	}
	return closed, kept
}

// connsLocked returns the open connections of p that carry a proof and were not closed by the node's own rule, oldest
// first. The caller holds lpMu.
func (n *Node) connsLocked(p peer.ID) []network.Conn {
	var sts []*linkState
	for c, st := range n.lproofs {
		if c.RemotePeer() == p && !c.IsClosed() && !st.rejudged {
			sts = append(sts, st)
		}
	}
	slices.SortFunc(sts, func(a, b *linkState) int { return cmp.Compare(a.seq, b.seq) })
	conns := make([]network.Conn, len(sts))
	for i, st := range sts {
		conns[i] = st.c
	}
	return conns
}

// dropQueuedLocked drops the frames that the closed connections queued for the application and not yet delivered: a
// connection the rule closed is not heard from again. It returns the peers whose sync frames it dropped, whom the
// caller asks to restart (rule P-18) once it holds no lock; the bulk lane is outside that rule, its requester repairs
// (spec §8.1). The caller holds mu.
func (n *Node) dropQueuedLocked(closed []network.Conn) (lost []peer.ID) {
	if len(closed) == 0 {
		return nil
	}
	for _, c := range closed {
		if slices.ContainsFunc(n.queue, func(it queued) bool { return it.conn == c }) {
			lost = append(lost, c.RemotePeer())
		}
	}
	drop := func(q []queued, budget *frame.Budget) []queued {
		return slices.DeleteFunc(q, func(it queued) bool {
			if it.conn == nil || !slices.Contains(closed, it.conn) {
				return false
			}
			budget.Release(it.cost)
			return true
		})
	}
	n.queue = drop(n.queue, n.budget)
	if n.bulk != nil {
		n.bulk.queue = drop(n.bulk.queue, n.bulk.budget)
	}
	slices.Sort(lost)
	return slices.Compact(lost)
}

// offerOpenings offers the connections kept by a change what the peer's status now allows (rule R-E4): the opening
// of its session. A peer admitted while connected spent its opening before its admission, and libp2p reports no
// new connectedness.
func (n *Node) offerOpenings(p peer.ID, kept []network.Conn) {
	if len(kept) == 0 {
		return
	}
	admitted := n.admitted(p) // before mu
	n.mu.Lock()
	defer n.mu.Unlock()
	ps := n.peers[p]
	if ps == nil || n.closed {
		return
	}
	ps.admitted = admitted
	ps.rearmGen++ // one wake-up per event, however many connections are kept
	for _, c := range kept {
		n.rearmLocked(ps, c)
	}
}

// expectOf returns the expectation now in force for p.
func (n *Node) expectOf(p peer.ID) linkproof.Expect {
	n.lpMu.Lock()
	defer n.lpMu.Unlock()
	return n.expects[p]
}

// noteDial counts the connection c, which the node just got, as a dial after the pin if a call of Connect dialed it
// while a ticket pinned its peer.
func (n *Node) noteDial(c network.Conn) {
	p := c.RemotePeer()
	if c.Stat().Direction != network.DirOutbound {
		return
	}
	n.mu.Lock()
	dialed := n.connecting[p] > 0
	n.mu.Unlock()
	if !dialed {
		return
	}
	n.lpMu.Lock()
	defer n.lpMu.Unlock()
	if n.expects[p].KeySHA256 != nil {
		n.statLocked(p).dialsAfterPin++
	}
}

// scopeFigures are the figures of the rule for the peer p (transport.Link).
type scopeFigures struct {
	keyRefused, rejudgeClosed, scopedConns, scopedUnbound, dialsAfterPin int
	connectedBeforePin                                                   bool
}

// figuresOf returns the figures of p: its scoped connections are the live ones that carried a scoped stream, and
// unbound those whose proven key the current expectation does not admit.
func (n *Node) figuresOf(p peer.ID) scopeFigures {
	n.lpMu.Lock()
	defer n.lpMu.Unlock()
	ss := n.scoped[p]
	if ss == nil {
		return scopeFigures{}
	}
	f := scopeFigures{
		keyRefused: ss.keyRefused, rejudgeClosed: ss.rejudgeClosed, scopedConns: len(ss.conns),
		connectedBeforePin: ss.connectedBeforePin, dialsAfterPin: ss.dialsAfterPin,
	}
	e := n.expects[p]
	for c := range ss.conns {
		if c.IsClosed() { // a closed connection is neither scoped nor unbound
			delete(ss.conns, c)
			f.scopedConns--
			continue
		}
		if st := n.lproofs[c]; st == nil || !st.proven() || !e.Admits(st.key) {
			f.scopedUnbound++
		}
	}
	return f
}
