package p2p

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/quic-go/quic-go"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/linkproof"
	"github.com/oioio-space/inkwell/protocol/syncack"
)

// ProtocolLinkProof is the stream of the hybrid link proof (spec §8.8): the TLS client of every connection between
// two nodes opens it before any other /inkwell/* stream.
const ProtocolLinkProof = "/inkwell/linkproof/1.0.0"

// LinkProver returns the node's link proof as the end of TLS role role of the connection b (spec §8.8.1); it is
// identity.Device.LinkProof, so the ML-DSA-65 key never leaves the device's identity. It must be safe for concurrent
// use.
type LinkProver func(role linkproof.Role, b linkproof.Binding) ([]byte, error)

// testLinkProver, set by the package's tests only, gives a node built without Options.LinkProof a prover of its own.
// It is nil in a build: such a node does not start.
var testLinkProver func(key ed25519.PrivateKey) LinkProver

// Reasons a link is not proven; each closes the connection (spec §8.8.4).
var (
	// errLinkUnproven wraps every failure of a connection's link proof.
	errLinkUnproven = errors.New("p2p: link not proven")
	// errServerOpened is a link proof stream the TLS server opened: only the client opens it.
	errServerOpened = errors.New("the TLS server opened the link proof stream")
	// errTrailingBytes is a byte after the peer's proof on its stream.
	errTrailingBytes = errors.New("bytes after the link proof")
)

// tlsLink is what the TLS handshake of a connection gives its link proof: this end's TLS role and the connection's
// RFC 9266 channel binding.
type tlsLink struct {
	role     linkproof.Role
	exporter []byte
}

// linkOf returns the link of c: carried by its multiplexed connection on a TCP link or a relay circuit (boundMuxer),
// read from the QUIC connection otherwise.
func linkOf(c network.Conn) (tlsLink, error) {
	var l tlsLink
	if c.As(&l) {
		return l, nil
	}
	var qc *quic.Conn
	if !c.As(&qc) || qc == nil {
		return tlsLink{}, errors.New("the connection exposes no TLS state")
	}
	cb, err := channelBinding(qc.ConnectionState().TLS)
	if err != nil {
		return tlsLink{}, err
	}
	return tlsLink{role: quicRole(c, qc), exporter: cb}, nil
}

// quicRole returns this end's TLS role on the QUIC connection c, which quic-go does not expose. quic-go derives the
// context of a connection its server accepted from Transport.ConnContext, which « is not used for dialed
// connections »; the node's QUIC connection manager installs one (quicreuse.AccountInitialConnectionWindow) that
// stores the connection's management scope in it, and libp2p's QUIC listener refuses an accepted connection
// without it and makes it the connection's scope. So this end is the server exactly when its connection's scope is
// the one its QUIC context holds: a dialed connection's scope is the swarm's, never in its context. The libp2p
// direction would not do: a hole punch's server accepts the connection (libp2p's QUIC holePunch) though both ends
// dialed, and both see it outbound (spec §8.8.1).
func quicRole(c network.Conn, qc *quic.Conn) linkproof.Role {
	if s, err := network.UnwrapConnManagementScope(qc.Context()); err == nil && network.ConnScope(s) == c.Scope() {
		return linkproof.Server
	}
	return linkproof.Client
}

// bindingOf returns the connection both ends of l sign: its channel binding and the Ed25519 identities of its TLS
// handshake, client first; local is this end's.
func bindingOf(l tlsLink, local, remote ed25519.PublicKey) linkproof.Binding {
	b := linkproof.Binding{Exporter: l.exporter, Client: local, Server: remote}
	if l.role == linkproof.Server {
		b.Client, b.Server = remote, local
	}
	return b
}

// remoteKey returns the Ed25519 identity c's TLS handshake authenticated for the peer.
func remoteKey(c network.Conn) (ed25519.PublicKey, error) {
	pk := c.RemotePublicKey()
	if pk == nil {
		return nil, errors.New("no peer key")
	}
	raw, err := pk.Raw()
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("peer key of %d bytes: %w", len(raw), err)
	}
	return raw, nil
}

// readLinkProof reads the peer's proof from r: exactly protocol.LinkProofBytes, then the end of the stream. Fewer
// bytes, or any byte after them, is a violation (spec §8.8.4).
func readLinkProof(r io.Reader) ([]byte, error) {
	proof := make([]byte, protocol.LinkProofBytes)
	if _, err := io.ReadFull(r, proof); err != nil {
		return nil, fmt.Errorf("read the peer's proof: %w", err)
	}
	var extra [1]byte
	switch _, err := io.ReadFull(r, extra[:]); {
	case err == nil:
		return nil, errTrailingBytes
	case errors.Is(err, io.EOF):
		return proof, nil
	default:
		return nil, fmt.Errorf("read the end of the peer's proof: %w", err)
	}
}

// exchangeProof runs this end's side of the exchange on s (spec §8.8.2): it writes own, closes its side, then reads
// the peer's proof and verifies it as the end of TLS role role of the connection b, expecting e. It returns the
// peer's proven ML-DSA-65 key. Closing its side at once, before the peer's proof is in, lets a peer that waits for the
// end of this side before it verifies (as this end does) proceed: no order of the two ends deadlocks.
func exchangeProof(s io.ReadWriter, closeWrite func() error, own []byte, role linkproof.Role, b linkproof.Binding, e linkproof.Expect) ([]byte, error) {
	if _, err := s.Write(own); err != nil {
		return nil, fmt.Errorf("write the proof: %w", err)
	}
	if err := closeWrite(); err != nil {
		return nil, fmt.Errorf("close the proof stream: %w", err)
	}
	proof, err := readLinkProof(s)
	if err != nil {
		return nil, err
	}
	return linkproof.Verify(proof, role, b, e)
}

// linkState is the link proof of one connection between two nodes.
type linkState struct {
	c    network.Conn
	link tlsLink
	// broken is why the link could not be read; the proof then fails at once.
	broken error
	// in receives the stream the TLS client opened, on the server; claimed is set by the first one, so that a second
	// is reset without effect (spec §8.8.4).
	in      chan network.Stream
	claimed atomic.Bool
	// done is closed once the proof ended; key, the peer's proven ML-DSA-65 key, and err, why it failed, are set
	// before.
	done chan struct{}
	key  []byte
	err  error
	// seq orders the connection's states by age (Node.trackLocked); rejudged is set once the connection was closed
	// by the node's own rule (a change of the expectation, a stream refused for its key), under Node.lpMu: it is
	// counted once.
	seq      uint64
	rejudged bool
	// reported is set by the first report of a violation on the connection (refuseLink).
	reported atomic.Bool
}

func newLinkState(c network.Conn) *linkState {
	l, err := linkOf(c)
	return &linkState{c: c, link: l, broken: err, in: make(chan network.Stream, 1), done: make(chan struct{})}
}

// settle records the end of the proof and wakes its waiters.
func (st *linkState) settle(key []byte, err error) {
	st.key, st.err = key, err
	close(st.done)
}

// heldBy returns h behind the link proof (spec §8.8.2): a stream that arrives before the proof of its connection
// ends waits for it unread, then is served if the proof verified, or reset otherwise. await says when the proof of a
// connection ended and how; it returns at once for a connection that needs none (a relay server's).
func heldBy(ctx context.Context, await func(context.Context, network.Conn) error, h network.StreamHandler) network.StreamHandler {
	return func(s network.Stream) {
		if err := await(ctx, s.Conn()); err != nil {
			_ = s.Reset()
			return
		}
		h(s)
	}
}

// held returns h, a handler of scoped streams of kind k, behind the link proof and the scope of the connection (spec
// §8.8.2, §8.8.10): a stream that arrives before the proof of its connection ends waits for it unread, a stream of a
// proven connection runs at once, and either is judged when it is served, under the expectation of that moment: it is
// served if its connection's own proven key satisfies it, reset otherwise (the connection is closed when the key is
// the reason).
func (n *Node) held(k scopeKind, h network.StreamHandler) network.StreamHandler {
	return func(s network.Stream) {
		c := s.Conn()
		waited, gateErr := n.awaitGate(n.ctx, c, k)
		if gateErr != nil {
			n.log.Debug("p2p: scoped stream refused", "held", waited, "reason", gateErr)
			if errors.Is(gateErr, errScopeMember) {
				// The key passed: the peer is no member, which its opener learns from the code and answers without
				// closing anything (spec §8.7.4, « Trois sortes de refus »). A key refusal stays a plain reset.
				_ = s.ResetWithError(network.StreamErrorCode(syncack.NotMemberCode))
				return
			}
			_ = s.Reset()
			return
		}
		h(s)
	}
}

// readLink reads the proof of c in one step under lpMu: whether it ended, whether it verified, and the key it proved.
// The three helpers below are views of it.
func (n *Node) readLink(c network.Conn) (settled, proven bool, key []byte) {
	n.lpMu.Lock()
	defer n.lpMu.Unlock()
	st := n.lproofs[c]
	if st == nil || !st.settled() {
		return false, false, nil
	}
	if st.err != nil {
		return true, false, nil
	}
	return true, true, st.key
}

// linkSettled reports whether the proof of c ended: for a connection that needs none, it always has.
func (n *Node) linkSettled(c network.Conn) bool {
	if !n.proofNeeded(c) {
		return true
	}
	settled, _, _ := n.readLink(c)
	return settled
}

// proofNeeded reports whether c needs a link proof: every connection but one to a relay server, which speaks no
// protocol of its own (spec §8.8.2); a circuit through a relay is a connection to its far end, which proves.
func (n *Node) proofNeeded(c network.Conn) bool {
	_, relay := n.relays[c.RemotePeer()]
	return !relay
}

// linkProof returns the link proof of c, starting it on the first call (from the connection notifee, before any
// stream of c is accepted); nil if c needs none or is closed. It is safe for concurrent use.
func (n *Node) linkProof(c network.Conn) *linkState {
	if !n.proofNeeded(c) {
		return nil
	}
	n.lpMu.Lock()
	st := n.lproofs[c]
	if st != nil || c.IsClosed() {
		n.lpMu.Unlock()
		return st
	}
	st = newLinkState(c)
	n.trackLocked(st)
	n.lpMu.Unlock()
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		n.settleProof(st, nil, transport.ErrClosed)
		return st
	}
	n.wg.Go(func() { n.proveLink(st) })
	n.mu.Unlock()
	return st
}

// forgetLink drops the link proof of c, once c is closed.
func (n *Node) forgetLink(c network.Conn) {
	n.lpMu.Lock()
	delete(n.lproofs, c)
	if ss := n.scoped[c.RemotePeer()]; ss != nil {
		delete(ss.conns, c)
		if len(ss.conns) == 0 && !ss.connectedBeforePin && ss.keyRefused+ss.rejudgeClosed+ss.dialsAfterPin == 0 {
			delete(n.scoped, c.RemotePeer())
		}
	}
	n.lpMu.Unlock()
}

// awaitLink returns once the link proof of c ended: nil if it verified, or if c needs none; its failure otherwise
// (the connection is then closed). ctx bounds the wait.
func (n *Node) awaitLink(ctx context.Context, c network.Conn) error {
	if !n.proofNeeded(c) {
		return nil
	}
	st := n.linkProof(c)
	if st == nil {
		return fmt.Errorf("%w: the connection is closed", errLinkUnproven)
	}
	select {
	case <-st.done:
		return st.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// linkKey returns the ML-DSA-65 key the peer of c proved, or nil if c's proof did not verify (yet).
func (n *Node) linkKey(c network.Conn) []byte {
	_, _, key := n.readLink(c)
	return key
}

// proveLink runs the link proof of st's connection within D_proof (spec §8.8.2), and closes the connection if it fails:
// there is no fallback (spec §8.8.4).
func (n *Node) proveLink(st *linkState) {
	ctx, done := n.connContext(st.c)
	defer done()
	ctx, cancel := context.WithTimeout(ctx, n.linkProofTimeout())
	defer cancel()
	key, err := n.runProof(ctx, st)
	if hook := n.opts.beforeSettle; err == nil && hook != nil {
		hook(st.c)
	}
	n.endProof(st, key, err)
}

// endProof ends the proof of st's connection with the outcome of the exchange: a failure closes the connection (there
// is no fallback, spec §8.8.4) and is reported as a violation by its cause: a verdict on the peer's proof always, any
// other error unless the connection was already closed (lost with it). The state of the connection never decides a
// verdict: the node's own reset of the proof stream makes the peer close it, which can land first (LPV1). The proof is
// then settled, under the lock the gates and Node.Expect take, so that what they decide and what they use is one state.
func (n *Node) endProof(st *linkState, key []byte, err error) {
	if err != nil {
		err = fmt.Errorf("%w: %w", errLinkUnproven, err)
		if isVerdict(err) || !st.c.IsClosed() {
			n.refuseLink(st, err)
		} else {
			_ = st.c.Close()
		}
	}
	n.settleProof(st, key, err)
	if st.c.IsClosed() { // closed before linkProof registered it, its notifee may have run already
		n.forgetLink(st.c)
	}
}

// isVerdict reports whether err judges the bytes the peer sent on the proof stream, as opposed to a local or I/O
// failure: a cut connection never surfaces as one of these.
func isVerdict(err error) bool {
	return errors.Is(err, linkproof.ErrUnexpectedKey) || errors.Is(err, linkproof.ErrInvalid) ||
		errors.Is(err, errTrailingBytes)
}

// refuseLink closes st's connection for a violation and reports it, once per connection (endProof and
// handleLinkProof can both judge one), and not once the node is stopping.
func (n *Node) refuseLink(st *linkState, err error) {
	_ = st.c.Close()
	if n.ctx.Err() == nil && st.reported.CompareAndSwap(false, true) {
		n.refused(st.c.RemotePeer(), err)
	}
}

// settleProof records the end of the proof of st under lpMu.
func (n *Node) settleProof(st *linkState, key []byte, err error) {
	n.lpMu.Lock()
	defer n.lpMu.Unlock()
	st.settle(key, err)
}

// trackLocked registers the proof state of a connection, numbering it by age. The caller holds lpMu.
func (n *Node) trackLocked(st *linkState) {
	n.lpSeq++
	st.seq = n.lpSeq
	n.lproofs[st.c] = st
}

// runProof is one end's side of the link proof of st's connection: the TLS client opens the stream, the server takes
// the one the client opened (handleLinkProof); each writes its proof at once and verifies the peer's.
func (n *Node) runProof(ctx context.Context, st *linkState) ([]byte, error) {
	if st.broken != nil {
		return nil, st.broken
	}
	local := n.pub
	remote, err := remoteKey(st.c)
	if err != nil {
		return nil, err
	}
	b := bindingOf(st.link, local, remote)
	own, err := n.prover(st.link.role, b)
	if err != nil {
		return nil, fmt.Errorf("sign the proof: %w", err)
	}
	var s network.Stream
	if st.link.role == linkproof.Client {
		// A peer that does not speak the protocol answers « na » at once: the error closes the connection at once.
		s, err = newStreamOn(network.WithAllowLimitedConn(ctx, "inkwell link proof"), st.c, ProtocolLinkProof)
		if err != nil {
			return nil, fmt.Errorf("open the proof stream: %w", err)
		}
	} else {
		select {
		case s = <-st.in:
		case <-ctx.Done():
			return nil, fmt.Errorf("no proof stream: %w", ctx.Err())
		}
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = s.SetDeadline(deadline)
	}
	stop := context.AfterFunc(ctx, func() { _ = s.Reset() }) // the connection's loss ends the exchange
	defer stop()
	// The expectation of the moment the exchange starts: the gates judge the key again, at each stream (§8.8.10).
	key, err := exchangeProof(s, s.CloseWrite, own, st.link.role, b, n.expectOf(st.c.RemotePeer()))
	if err != nil {
		_ = s.Reset()
		return nil, err
	}
	_ = s.Close()
	return key, nil
}

// handleLinkProof takes the link proof stream the TLS client opened: on the server, the first one goes to the
// proof; a second one is reset without effect; one the TLS server opened is a violation (spec §8.8.4).
func (n *Node) handleLinkProof(s network.Stream) {
	st := n.linkProof(s.Conn())
	switch {
	case st == nil:
		_ = s.Reset()
	case st.link.role == linkproof.Client && st.broken == nil:
		_ = s.Reset()
		n.refuseLink(st, fmt.Errorf("%w: %w", errLinkUnproven, errServerOpened))
	case !st.claimed.CompareAndSwap(false, true):
		_ = s.Reset()
	default:
		st.in <- s
	}
}

// linkProofTimeout is D_proof, or the shorter one a test set.
func (n *Node) linkProofTimeout() time.Duration {
	if n.opts.linkProofTimeout > 0 {
		return n.opts.linkProofTimeout
	}
	return protocol.LinkProofTimeout
}

// linkProofVerified reports whether the proof of c ended and verified: false for a connection that needs none, which
// proves nothing (spec §8.8.10, rule R-E6).
func (n *Node) linkProofVerified(c network.Conn) bool {
	if !n.proofNeeded(c) {
		return false
	}
	_, proven, _ := n.readLink(c)
	return proven
}
