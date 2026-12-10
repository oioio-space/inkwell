package p2p

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"io"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	libp2pprotocol "github.com/libp2p/go-libp2p/core/protocol"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/frame"
	"github.com/oioio-space/inkwell/protocol/linkproof"
	"github.com/oioio-space/inkwell/protocol/syncack"
)

// The tests of block PQ1d2c5 (spec §8.8.10) run a real node, L, against raw libp2p hosts that hold the identity of one
// peer P: S is the honest device (it proves its own ML-DSA key), Q the adversary that forges P's Ed25519 identity and
// proves a key of its own (the stand-in for a quantum forger, on a real connection). A raw host plays its end of the
// link proof by hand and opens the streams a test asks for; L is the node under test.

// Test protocols behind L's scope (Node.held), one for a lobby-kind stream and one for a project-kind one.
const (
	scopeLobbyProtocol   = "/inkwell/test-scope-lobby/1.0.0"
	scopeProjectProtocol = "/inkwell/test-scope-project/1.0.0"
)

// holdProofs parks the end of the proofs of L's connections, between the verification of the peer's proof and the
// moment its connection settles as proven, until the test releases them (Options.beforeSettle).
type holdProofs struct {
	mu   sync.Mutex
	gate map[network.Conn]chan struct{}
	// reached closes when the node's proof of a connection arrives at its end and waits there.
	reached map[network.Conn]chan struct{}
	stop    chan struct{}
}

func newHoldProofs(t *testing.T) *holdProofs {
	h := &holdProofs{gate: make(map[network.Conn]chan struct{}), reached: make(map[network.Conn]chan struct{}), stop: make(chan struct{})}
	t.Cleanup(func() { close(h.stop) })
	return h
}

func (h *holdProofs) of(c network.Conn) chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	g := h.gate[c]
	if g == nil {
		g = make(chan struct{})
		h.gate[c] = g
	}
	return g
}

// awaitReached waits until the proof of c waits at its end, and reports whether it did within wait.
func (h *holdProofs) awaitReached(c network.Conn) bool {
	h.mu.Lock()
	ch := h.reached[c]
	if ch == nil {
		ch = make(chan struct{})
		h.reached[c] = ch
	}
	h.mu.Unlock()
	select {
	case <-ch:
		return true
	case <-time.After(wait):
		return false
	}
}

func (h *holdProofs) hook(c network.Conn) {
	h.mu.Lock()
	ch := h.reached[c]
	if ch == nil {
		ch = make(chan struct{})
		h.reached[c] = ch
	}
	h.mu.Unlock()
	select {
	case <-ch:
	default:
		close(ch)
	}
	select {
	case <-h.of(c):
	case <-h.stop:
	}
}

func (h *holdProofs) release(c network.Conn) {
	g := h.of(c)
	select {
	case <-g:
	default:
		close(g)
	}
}

// scopeRig is the node under test and what it knows of P.
type scopeRig struct {
	t         *testing.T
	L         *Node
	p         peer.ID
	name      transport.PeerID
	member    atomic.Bool  // Options.Admit's answer for P once its connection is up
	handshake atomic.Bool  // Options.Admit lets P in while a connection of P is being made, member or not,
	baseline  atomic.Int32 // but only until that connection is one of L's: the conns of P L had before it
	holds     *holdProofs  // nil: proofs settle as they end
	refuse    <-chan error

	served   map[string]chan network.Conn // the streams a test protocol served, by protocol
	lobbies  chan lobbyCall
	lobbyMu  sync.Mutex
	lobbyHdl func(ctx context.Context, from transport.PeerID, proven, req []byte, w transport.LobbyReply) bool
}

// lobbyCall is a lobby request the handler of L received.
type lobbyCall struct {
	from   transport.PeerID
	proven []byte
	req    []byte
}

type rigOptions struct {
	hold      bool
	options   Options
	relayPeer *rawPeer // a configured relay server whose PeerID is P's
}

// newScopeRig starts L and registers its test protocols. A node under test never admits P unless the test says it is a
// member: only the handshake of P's connection is let in (handshake), as the invitation window lets in a stranger.
func newScopeRig(t *testing.T, ro rigOptions) *scopeRig {
	t.Helper()
	r := &scopeRig{t: t, served: map[string]chan network.Conn{}, lobbies: make(chan lobbyCall, 8)}
	refuse, refused := refusals()
	r.refuse = refused
	o := ro.options
	o.onRefused = refuse
	o.Admit = r.admit
	o.ExpectMembers = true // the rig tells the node who is a member, as the application does
	if ro.hold {
		r.holds = newHoldProofs(t)
		o.beforeSettle = r.holds.hook
	}
	if ro.relayPeer != nil {
		o.Relays = []string{ro.relayPeer.addr(t, isQUIC)}
	}
	r.L, _ = provingNode(t, 1, o)
	for proto, k := range map[string]scopeKind{scopeLobbyProtocol: scopeLobby, scopeProjectProtocol: scopeProject} {
		ch := make(chan network.Conn, 16)
		r.served[proto] = ch
		r.L.h.SetStreamHandler(libp2pprotocol.ID(proto), r.L.held(k, func(s network.Stream) {
			ch <- s.Conn()
			_ = s.Close()
		}))
	}
	r.L.HandleLobbyV2(func(ctx context.Context, from transport.PeerID, proven, req []byte, w transport.LobbyReply) bool {
		r.lobbies <- lobbyCall{from: from, proven: proven, req: req}
		r.lobbyMu.Lock()
		h := r.lobbyHdl
		r.lobbyMu.Unlock()
		if h != nil {
			return h(ctx, from, proven, req, w)
		}
		_, err := w.Write([]byte("ok"))
		return err == nil
	})
	return r
}

// admit is Options.Admit: P is a member once the test says so; until then only a handshake the test makes passes,
// and every call outside a handshake, the node's own (is this peer admitted?), says no.
func (r *scopeRig) admit(p transport.PeerID) bool {
	if r.name != "" && p != r.name {
		return true
	}
	return r.member.Load() || (r.handshake.Load() && int32(len(r.L.h.Network().ConnsToPeer(r.p))) <= r.baseline.Load())
}

// setP names the peer P of the rig, once a raw host of its identity exists.
func (r *scopeRig) setP(raw *rawPeer) {
	r.p, r.name = raw.h.ID(), raw.name()
}

// setMember makes P a member of L's list: Options.Admit says yes from now on.
func (r *scopeRig) setMember(on bool) { r.member.Store(on) }

// sconn is a connection from a raw host to L: the host's end, and L's end once seen.
type sconn struct {
	raw *rawPeer
	rc  network.Conn
	lc  network.Conn // nil if L's end was gone before it was seen
}

// connect makes raw dial L over QUIC (a direct link) or TCP (another path to the same identity), and plays raw's end of
// the link proof by hand unless prove is false. It returns once L's end of the connection is seen, if it still lives.
func (r *scopeRig) connect(raw *rawPeer, quic bool, prove bool) *sconn {
	r.t.Helper()
	if r.p == "" {
		r.setP(raw)
	}
	r.baseline.Store(int32(len(r.L.h.Network().ConnsToPeer(r.p))))
	r.handshake.Store(true)
	addr := loopbackTCP(r.L)
	if quic {
		addr = loopbackQUIC(r.L)
	}
	rc := raw.dial(r.t, r.L, addr)
	c := &sconn{raw: raw, rc: rc}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && c.lc == nil {
		for _, lc := range r.L.h.Network().ConnsToPeer(r.p) {
			if lc.RemoteMultiaddr().Equal(rc.LocalMultiaddr()) {
				c.lc = lc
			}
		}
		if c.lc == nil {
			time.Sleep(5 * time.Millisecond)
		}
	}
	r.awaitArrival(c)
	r.handshake.Store(false)
	if prove {
		raw.proveQuietly(rc)
		if r.holds == nil && c.lc != nil {
			r.awaitSettled(c)
		}
	}
	return c
}

// awaitSettled waits until the proof of c ended on L, or c was closed, and reports whether the proof ended.
func (r *scopeRig) awaitSettled(c *sconn) bool {
	for deadline := time.Now().Add(wait); time.Now().Before(deadline) && !c.lc.IsClosed() && !r.L.linkSettled(c.lc); {
		time.Sleep(5 * time.Millisecond)
	}
	return r.L.linkSettled(c.lc)
}

// awaitArrival waits until L has taken in the connection c, the event of its peer's arrival included: what L asks
// Options.Admit while it does is still part of the handshake.
func (r *scopeRig) awaitArrival(c *sconn) {
	if c.lc == nil {
		return
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		r.L.lpMu.Lock()
		linked := r.L.lproofs[c.lc] != nil || !r.L.proofNeeded(c.lc)
		r.L.lpMu.Unlock()
		r.L.mu.Lock()
		ps := r.L.peers[r.p]
		arrived := ps != nil && ps.connected
		r.L.mu.Unlock()
		if linked && arrived {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// proveQuietly plays r's honest end of the link proof on c, ignoring what the node does with it: the node may
// close c as soon as it verified a proof it refuses.
func (r *rawPeer) proveQuietly(c network.Conn) {
	l, err := linkOf(c)
	if err != nil {
		return
	}
	remote, err := remoteKey(c)
	if err != nil {
		return
	}
	b := bindingOf(l, r.k.ed.Public().(ed25519.PublicKey), remote)
	own, err := r.k.prove(l.role, b)
	if err != nil {
		return
	}
	s, err := newStreamOn(network.WithAllowLimitedConn(context.Background(), "test"), c, ProtocolLinkProof)
	if err != nil {
		return
	}
	_ = s.SetDeadline(time.Now().Add(wait))
	if _, err := s.Write(own); err != nil {
		return
	}
	_ = s.CloseWrite()
	_, _ = readLinkProof(s)
}

// open opens a stream of proto on c from the raw host's end, as the far end of a connection does.
func (c *sconn) open(t *testing.T, proto string) network.Stream {
	t.Helper()
	s, err := newStreamOn(network.WithAllowLimitedConn(t.Context(), "test"), c.rc, libp2pprotocol.ID(proto))
	if err != nil {
		t.Fatalf("open %s: %v", proto, err)
	}
	return s
}

// servedWithin reports whether a stream of the test protocol proto was served on c within d (no wait at 0: only what
// was served already). The stream is c's if it arrived on c's own connection, or on another connection of L to the same
// remote socket: libp2p can hold two connections to one raw host (one L dialed, one the raw host did), and the
// multiaddress cannot tell the two ends of the stream's connection apart.
func (r *scopeRig) servedWithin(proto string, c *sconn, d time.Duration) bool {
	mine := func(lc network.Conn) bool {
		return lc == c.lc || c.lc != nil && lc.RemotePeer() == c.lc.RemotePeer() && lc.RemoteMultiaddr().Equal(c.lc.RemoteMultiaddr())
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	for {
		var lc network.Conn
		select {
		case lc = <-r.served[proto]:
		default:
			if d == 0 {
				return false
			}
			select {
			case lc = <-r.served[proto]:
			case <-timer.C:
				return false
			}
		}
		if mine(lc) {
			return true
		}
	}
}

// session returns the connection L's session with P runs on, nil if none.
func (r *scopeRig) session() network.Conn {
	r.L.mu.Lock()
	defer r.L.mu.Unlock()
	if ps := r.L.peers[r.p]; ps != nil && ps.up && ps.out != nil {
		return ps.out.Conn()
	}
	return nil
}

// sessionWithin reports whether L's session with P runs on c at some moment within d.
func (r *scopeRig) sessionWithin(c *sconn, d time.Duration) bool {
	for deadline := time.Now().Add(d); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if s := r.session(); s != nil && s == c.lc {
			return true
		}
	}
	return false
}

// awaitSession waits until L's session with P runs on c.
func (r *scopeRig) awaitSession(c *sconn) bool { return r.sessionWithin(c, wait) }

// noSession reports that L has no session with P on c for d.
func (r *scopeRig) noSession(c *sconn, d time.Duration) bool { return !r.sessionWithin(c, d) }

// expect is Node.Expect(P, ...) with keys named by their holders.
func (r *scopeRig) expect(bound, pin *rawPeer) {
	e := linkproof.Expect{Member: r.member.Load()}
	if bound != nil {
		e.Key = bound.k.public()
	}
	if pin != nil {
		h := sha256.Sum256(pin.k.public())
		e.KeySHA256 = h[:]
	}
	r.L.Expect(r.name, e)
}

// sendLobby opens a lobby stream on c from the raw host and writes the request frame; the stream is returned.
func (c *sconn) sendLobby(t *testing.T, req string) network.Stream {
	t.Helper()
	s := c.open(t, ProtocolLobbyV2)
	if err := frame.Write(s, []byte(req)); err != nil {
		t.Fatalf("write the lobby request: %v", err)
	}
	return s
}

// lobbyHandler is the raw host's answer to a lobby request of L (L's CallLobby): it reads the request frame and writes ok.
func answerLobby(r *rawPeer) {
	r.h.SetStreamHandler(ProtocolLobbyV2, func(s network.Stream) {
		if _, err := frame.Read(s, MaxLobbyRequest); err == nil {
			_, _ = s.Write([]byte("ok"))
			_ = s.CloseWrite()
			_, _ = io.Copy(io.Discard, s)
		}
		_ = s.Close()
	})
}

// callLobby has L send a lobby request to P, as the joiner does its Redeem.
func (r *scopeRig) callLobby(ctx context.Context) error {
	return r.L.CallLobby(ctx, r.name, []transport.LobbyVersion{transport.LobbyV2}, nil, func(_ transport.LobbyVersion, s transport.LobbyStream) error {
		if err := frame.Write(s, []byte("request")); err != nil {
			return err
		}
		_, err := readAll(s, wait)
		return err
	})
}

// refusedWith waits for a refusal of the link proof that wraps want.
func (r *scopeRig) refusedWith(want error) bool {
	select {
	case err := <-r.refuse:
		return errors.Is(err, want)
	case <-time.After(closeWait):
		return false
	}
}

// connsOf returns the open connections of L to P.
func (r *scopeRig) connsOf() []network.Conn {
	return slices.DeleteFunc(r.L.h.Network().ConnsToPeer(r.p), network.Conn.IsClosed)
}

// ackOnSync opens a sync stream on c from the raw host and reports whether L acknowledged it (served it).
func (c *sconn) ackOnSync(t *testing.T) bool {
	t.Helper()
	s, err := newStreamOn(network.WithAllowLimitedConn(t.Context(), "test"), c.rc, ProtocolSync)
	if err != nil {
		return false
	}
	_ = s.SetReadDeadline(time.Now().Add(2 * time.Second))
	acked := syncack.ReadAck(s) == nil
	_ = s.Reset()
	return acked
}

// pinOf is the SHA-256 a ticket pins for key.
func pinOf(key []byte) []byte {
	h := sha256.Sum256(key)
	return h[:]
}
