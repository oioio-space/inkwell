package p2p

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	libp2pprotocol "github.com/libp2p/go-libp2p/core/protocol"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/frame"
	"github.com/oioio-space/inkwell/protocol/linkproof"
	"github.com/oioio-space/inkwell/protocol/syncack"
)

// settle is how long a test waits for something that must not happen.
const settle = 400 * time.Millisecond

// TestExistingKeyDialChecksBoundKey (R-E1, §8.8.3 rule 3): P is a member under S's key; S's connection is proven and
// gets its session; the connection of the impostor, which proves another key under P's identity, is closed at its proof.
func TestExistingKeyDialChecksBoundKey(t *testing.T) {
	r := newScopeRig(t, rigOptions{})
	s, q := newRawPeer(t, 2), newRawPeer(t, 2)
	r.setP(s)
	r.setMember(true)
	r.expect(s, nil)
	cs := r.connect(s, true, true)
	if !r.awaitSession(cs) {
		t.Fatal("the honest device's connection got no session")
	}
	cq := r.connect(q, false, true)
	if !closedWithin(cq.rc, closeWait) {
		t.Error("the connection of a peer that proves another key than the bound one is open")
	}
	if !r.refusedWith(linkproof.ErrUnexpectedKey) {
		t.Error("the impostor's proof was not refused for its key")
	}
	if cs.rc.IsClosed() {
		t.Error("the honest connection was closed with the impostor's")
	}
}

// TestAdmittedWhileConnectedGetsSession (R-E3 keep, R-E4): S is connected and proven while P is not a member, so its
// opening is refused; P is then admitted under S's key: the connection is kept, with no new proof or dial, and gets its
// session at once.
func TestAdmittedWhileConnectedGetsSession(t *testing.T) {
	r := newScopeRig(t, rigOptions{})
	s := newRawPeer(t, 2)
	cs := r.connect(s, true, true)
	if !r.noSession(cs, settle) {
		t.Fatal("a stranger got a session")
	}
	r.setMember(true)
	r.expect(s, nil)
	if !r.awaitSession(cs) {
		t.Error("the peer admitted while connected got no session on its connection")
	}
	if cs.rc.IsClosed() || cs.lc.IsClosed() {
		t.Error("the connection of the peer admitted under its key was closed")
	}
	if n := len(r.connsOf()); n != 1 {
		t.Errorf("%d connections to the peer, want its one: no reconnection", n)
	}
	if n := len(r.L.h.Network().ConnsToPeer(r.p)); n != 1 || r.L.h.Network().ConnsToPeer(r.p)[0].Stat().Direction != network.DirInbound {
		t.Error("the node dialed the peer")
	}
}

// TestAdmissionClosesStrangerTimeImpostor (R-E3): the adversary connected as a stranger, proven, with a lobby stream
// whose handler waits; P's admission under S's key closes its connection and the stream with it, in the very call.
func TestAdmissionClosesStrangerTimeImpostor(t *testing.T) {
	r := newScopeRig(t, rigOptions{})
	s, q := newRawPeer(t, 2), newRawPeer(t, 2)
	r.setP(s)
	entered := make(chan struct{})
	ended := make(chan struct{})
	r.lobbyMu.Lock()
	r.lobbyHdl = func(ctx context.Context, _ transport.PeerID, _, _ []byte, _ transport.LobbyReply) bool {
		close(entered)
		<-ctx.Done()
		close(ended)
		return false
	}
	r.lobbyMu.Unlock()
	cq := r.connect(q, false, true)
	r.L.SetOpen(time.Now().Add(time.Minute)) // the invitation window: a stranger's lobby request is served
	cq.sendLobby(t, "hello")
	select {
	case <-entered:
	case <-time.After(wait):
		t.Fatal("the stranger's lobby request was not served")
	}
	r.setMember(true)
	r.expect(s, nil)
	if !cq.lc.IsClosed() {
		t.Error("the impostor's connection is open when Node.Expect returns")
	}
	select {
	case <-ended:
	case <-time.After(closeWait):
		t.Error("the lobby stream outlived its connection")
	}
}

// TestCircuitProvesItsOwnKey (R-E1, R-E5): S's direct connection and the adversary's, a second path to P's identity as
// a circuit is, are both proven while P is a stranger. Admission under S's key closes the adversary's alone; and
// with the expectation stored and no re-judgement (the gate alone), a project stream on the adversary's connection is
// not acknowledged though S's connection to the same identity is proven under the bound key.
func TestCircuitProvesItsOwnKey(t *testing.T) {
	t.Run("admission closes the circuit only", func(t *testing.T) {
		r := newScopeRig(t, rigOptions{})
		s, q := newRawPeer(t, 2), newRawPeer(t, 2)
		r.setP(s)
		cs := r.connect(s, true, true)
		cq := r.connect(q, false, true)
		r.setMember(true)
		r.expect(s, nil)
		if !closedWithin(cq.rc, closeWait) {
			t.Error("the adversary's connection survived the admission under S's key")
		}
		if cs.rc.IsClosed() {
			t.Error("S's connection was closed with the adversary's")
		}
		if !r.awaitSession(cs) {
			t.Error("S's connection got no session")
		}
	})
	t.Run("the gate reads the stream's own key", func(t *testing.T) {
		r := newScopeRig(t, rigOptions{})
		s, q := newRawPeer(t, 2), newRawPeer(t, 2)
		r.setP(s)
		cs := r.connect(s, true, true)
		cq := r.connect(q, false, true)
		r.setMember(true)
		r.L.storeExpectation(r.p, linkproof.Expect{Key: s.k.public(), Member: true})
		if !cs.ackOnSync(t) {
			t.Error("S's own project stream was not acknowledged")
		}
		if cq.ackOnSync(t) {
			t.Error("a project stream was acknowledged on a connection proven under another key than the bound one")
		}
	})
}

// TestRelayServerConnCarriesNoScopedStream (R-E6, §8.8.2): a configured relay server whose PeerID is a member's needs
// no proof, and carries no scoped stream: neither a stranger's lobby request nor a member's sync stream is served.
func TestRelayServerConnCarriesNoScopedStream(t *testing.T) {
	relay := newRawPeer(t, 2)
	var reads atomic.Int32
	r := newScopeRig(t, rigOptions{relayPeer: relay, options: Options{afterRead: func(network.Conn) { reads.Add(1) }}})
	r.setP(relay)
	r.setMember(true)                        // a member's PeerID
	r.L.SetOpen(time.Now().Add(time.Minute)) // the invitation window: a stranger's lobby request is served elsewhere
	c := r.connect(relay, true, false)
	if r.L.proofNeeded(c.lc) {
		t.Fatal("the connection to a configured relay needs a proof")
	}
	// A real lobby request: the stream is refused, whatever the negotiation says, and its request is never read.
	if s, err := newStreamOn(network.WithAllowLimitedConn(t.Context(), "test"), c.rc, ProtocolLobbyV2); err == nil {
		_ = frame.Write(s, []byte("hello"))
		_ = s.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, err := s.Read(make([]byte, 1)); err == nil {
			t.Error("the relay server's lobby stream was answered")
		}
	}
	select {
	case call := <-r.lobbies:
		t.Errorf("the lobby handler received a request from %s over a connection that proved nothing", call.from)
	case <-time.After(settle):
	}
	if got := reads.Load(); got != 0 {
		t.Errorf("the node read %d lobby requests from the connection to a relay server", got)
	}
	if c.ackOnSync(t) {
		t.Error("a member's sync stream was acknowledged on the connection to a relay server")
	}
	if !r.noSession(c, settle) {
		t.Error("a session runs on the connection to a relay server")
	}
}

// TestNonMemberProjectStreamRefusedBeforeAck (R-E1, membership): a peer whose proven key is the expected one, and who is
// no member, is let in by the invitation window for the lobby and for nothing else. Its project stream is refused
// before any acknowledgment, so none of its frames is ever read, queued, or delivered when it is admitted later; the
// connection stays, a stranger may be in the lobby. Admitted, the same connection gets its streams.
func TestNonMemberProjectStreamRefusedBeforeAck(t *testing.T) {
	r := newScopeRig(t, rigOptions{})
	s := newRawPeer(t, 2)
	r.setP(s)
	r.expect(s, nil) // the bound key, no membership
	r.L.SetOpen(time.Now().Add(time.Minute))
	cs := r.connect(s, true, true)
	if cs.ackOnSync(t) {
		t.Error("a non-member's sync stream was acknowledged during the invitation window")
	}
	if r.servedWithin(scopeProjectProtocol, cs, settle) {
		t.Error("a non-member's project stream was served")
	}
	if cs.lc.IsClosed() {
		t.Error("the refusal of a non-member's project stream closed its connection")
	}
	r.setMember(true)
	r.expect(s, nil)
	cs.open(t, scopeProjectProtocol)
	if !r.servedWithin(scopeProjectProtocol, cs, wait) {
		t.Error("the admitted member's project stream was not served on the connection that survived")
	}
}

// resetCode opens a stream of proto on c and returns the error code of the reset the node answers with, -1 for any
// other end: the reset may already come back with the negotiation.
func resetCode(c *sconn, proto string) int {
	st, err := newStreamOn(network.WithAllowLimitedConn(context.Background(), "test"), c.rc, libp2pprotocol.ID(proto))
	if err == nil {
		_ = st.SetReadDeadline(time.Now().Add(wait))
		_, err = st.Read(make([]byte, 1))
	}
	if se, ok := errors.AsType[*network.StreamError](err); ok && se.Remote {
		return int(se.ErrorCode)
	}
	return -1
}

// TestKeyRefusalNeverCarriesCode (§8.7.4, « Trois sortes de refus »): only a refusal for membership, on a connection
// whose key passed, carries the code; a refusal for the key is a plain reset and closes the connection, so that the
// code can never be the opener's licence to keep a connection that failed its proof.
func TestKeyRefusalNeverCarriesCode(t *testing.T) {
	r := newScopeRig(t, rigOptions{})
	s, q := newRawPeer(t, 2), newRawPeer(t, 2)
	r.setP(s)
	r.expect(s, nil) // the bound key, no membership
	r.L.SetOpen(time.Now().Add(time.Minute))
	cs := r.connect(s, true, true)
	if got := resetCode(cs, scopeProjectProtocol); got != int(syncack.NotMemberCode) {
		t.Errorf("reset code of the refusal for membership = %#x, want %#x", got, syncack.NotMemberCode)
	}
	if cs.lc.IsClosed() {
		t.Error("the refusal for membership closed the connection")
	}
	cq := r.connect(q, false, false) // the impostor: its stream is held behind its proof, which fails
	got := make(chan int, 1)
	go func() { got <- resetCode(cq, scopeProjectProtocol) }()
	q.proveQuietly(cq.rc)
	if got := <-got; got == int(syncack.NotMemberCode) {
		t.Errorf("a refusal for the key carried the code %#x", got)
	}
	if !closedWithin(cq.lc, closeWait) {
		t.Error("the connection of the key refusal is open")
	}
}

// TestDropQueuedDropsClosedConnectionsFrames: the frames that a connection the rule closed queued are dropped with it,
// their budget released; those of another connection stay.
func TestDropQueuedDropsClosedConnectionsFrames(t *testing.T) {
	gone, kept := &closableConn{}, &closableConn{}
	n := &Node{budget: frame.NewBudget(1 << 10), bulk: &Bulk{budget: frame.NewBudget(1 << 10)}}
	for _, c := range []network.Conn{gone, kept, gone} {
		if !n.budget.TryAcquire(10) || !n.bulk.budget.TryAcquire(10) {
			t.Fatal("no budget")
		}
		n.queue = append(n.queue, queued{cost: 10, conn: c})
		n.bulk.queue = append(n.bulk.queue, queued{cost: 10, conn: c})
	}
	n.queue = append(n.queue, queued{cost: 0}) // an event no connection read stays
	n.mu.Lock()
	n.dropQueuedLocked([]network.Conn{gone})
	n.mu.Unlock()
	if len(n.queue) != 2 || len(n.bulk.queue) != 1 || n.queue[0].conn != network.Conn(kept) {
		t.Errorf("queues after the drop: sync %d, bulk %d; want 2 and 1, the other connection's kept", len(n.queue), len(n.bulk.queue))
	}
	if n.budget.Held() != 10 || n.bulk.budget.Held() != 10 {
		t.Errorf("budget held after the drop: %d and %d, want 10 and 10", n.budget.Held(), n.bulk.budget.Held())
	}
}

// TestReconnectProvesAgain (R-E5): an identity's earlier proof is nothing for its next connection. S is proven and in
// session; the adversary connects under P's identity next to it, its stream held: its own proof fails, the stream is
// reset. Then S is lost, and S's reconnection proves itself and is served.
func TestReconnectProvesAgain(t *testing.T) {
	r := newScopeRig(t, rigOptions{})
	s, q := newRawPeer(t, 2), newRawPeer(t, 2)
	r.setP(s)
	r.setMember(true)
	r.expect(s, nil)
	cs := r.connect(s, true, true)
	if !r.awaitSession(cs) {
		t.Fatal("S got no session")
	}
	cq := r.connect(q, false, false) // no proof: the stream below is held behind it
	st := cq.open(t, scopeProjectProtocol)
	q.proveQuietly(cq.rc)
	if r.servedWithin(scopeProjectProtocol, cq, settle) {
		t.Error("a stream of the impostor's connection was served")
	}
	if !closedWithin(cq.rc, closeWait) {
		t.Error("the impostor's connection is open after its failed proof")
	}
	_ = st.Reset()
	_ = cs.rc.Close() // S is lost
	if !closedWithin(cs.lc, closeWait) {
		t.Fatal("L did not see the loss of S's connection")
	}
	again := newRawPeer(t, 2)
	again.k = s.k // the same device, back
	ca := r.connect(again, false, false)
	ca.open(t, scopeProjectProtocol)
	again.proveQuietly(ca.rc)
	if !r.servedWithin(scopeProjectProtocol, ca, wait) {
		t.Error("the honest reconnection was not served after its own proof")
	}
}

// TestHeldStreamJudgedWhenServed (R-E2): a stream is judged when it is served, under the expectation of that moment,
// never under the one its connection's proof started with. The adversary's proof verified before P's admission and
// settles after it: its held stream is refused at serve time; a stream opened just after the proof ended is refused too.
func TestHeldStreamJudgedWhenServed(t *testing.T) {
	for _, held := range []bool{true, false} {
		name := map[bool]string{true: "stream held during the proof", false: "stream opened after the proof"}[held]
		t.Run(name, func(t *testing.T) {
			r := newScopeRig(t, rigOptions{hold: true})
			s, q := newRawPeer(t, 2), newRawPeer(t, 2)
			r.setP(s)
			cq := r.connect(q, false, true) // the proof is verified, its end parked: the connection is proving
			if held {
				cq.open(t, scopeProjectProtocol)
			}
			if !r.holds.awaitReached(cq.lc) {
				t.Fatal("the proof did not reach its end")
			}
			r.setMember(true)
			r.expect(s, nil) // P is admitted under S's key while the adversary's proof is not settled
			if cq.rc.IsClosed() {
				t.Fatal("a connection still proving was judged by the change")
			}
			r.holds.release(cq.lc)
			if !held {
				// the state the stream waits for: the proof settled, the stream comes after it
				if !r.awaitSettled(cq) {
					t.Fatal("the proof did not settle")
				}
				// the connection is closed: the stream is refused either way
				_, _ = newStreamOn(network.WithAllowLimitedConn(t.Context(), "test"), cq.rc, scopeProjectProtocol)
			}
			if r.servedWithin(scopeProjectProtocol, cq, settle) {
				t.Error("a stream was served on a connection proven under another key than the bound one")
			}
			if !closedWithin(cq.rc, closeWait) {
				t.Error("the connection is open after its stream was refused for the key")
			}
		})
	}
}

// TestRejudgeAtomicWithGates (R-E3, « same step »; R-E2 at serve time): while Node.Expect stores an expectation and
// closes the connections it refuses, no gate decides: a gate that asks meanwhile waits for the end of the step. And a
// request read before the change but not yet delivered is not delivered after it.
func TestRejudgeAtomicWithGates(t *testing.T) {
	t.Run("a gate waits for the whole step", func(t *testing.T) {
		var mu sync.Mutex
		var inStep func()
		r := newScopeRig(t, rigOptions{options: Options{afterExpectStore: func() {
			mu.Lock()
			f := inStep
			mu.Unlock()
			if f != nil {
				f()
			}
		}}})
		s, q := newRawPeer(t, 2), newRawPeer(t, 2)
		r.setP(s)
		cq := r.connect(q, false, true)
		decided := make(chan error, 1)
		stepped := make(chan struct{})
		mu.Lock()
		inStep = func() {
			go func() {
				decided <- r.L.scopeGate(cq.lc, scopeLobby)
			}()
			close(stepped)
			select { // the step stays open a while: a gate that decides now read the new expectation, its connection not yet judged
			case err := <-decided:
				t.Errorf("a gate decided (%v) in the middle of the step", err)
				decided <- err
			case <-time.After(300 * time.Millisecond):
			}
		}
		mu.Unlock()
		r.setMember(true)
		r.expect(s, nil)
		<-stepped
		if !cq.lc.IsClosed() {
			t.Error("the refused connection is open when the step ends")
		}
		select {
		case err := <-decided:
			if err == nil {
				t.Error("the gate let a stream through on the connection the step closed")
			}
		case <-time.After(wait):
			t.Error("the gate never decided")
		}
		// The connection is counted once, as re-judged; the gate that met it already closed is not a second key refusal.
		if f := r.L.figuresOf(s.h.ID()); f.rejudgeClosed != 1 || f.keyRefused != 0 {
			t.Errorf("figures after the step: rejudge_closed %d, key_refused %d; want 1 and 0", f.rejudgeClosed, f.keyRefused)
		}
	})
	t.Run("a read request is not delivered after the change", func(t *testing.T) {
		parked, release := make(chan struct{}), make(chan struct{})
		var once sync.Once
		r := newScopeRig(t, rigOptions{options: Options{afterRead: func(network.Conn) {
			once.Do(func() { close(parked) })
			<-release
		}}})
		s, q := newRawPeer(t, 2), newRawPeer(t, 2)
		r.setP(s)
		cq := r.connect(q, false, true)
		r.L.SetOpen(time.Now().Add(time.Minute)) // the invitation window: a stranger's lobby request is served
		cq.sendLobby(t, "hello")
		select {
		case <-parked:
		case <-time.After(wait):
			t.Fatal("the lobby request was not read")
		}
		r.setMember(true)
		r.expect(s, nil) // while the request is read and not delivered
		close(release)
		select {
		case call := <-r.lobbies:
			t.Errorf("the request of %s was delivered after the change that refuses its connection", call.from)
		case <-time.After(settle):
		}
	})
}

// TestRebindClosesOldKeyLink (R-E3, key rotation): P re-admitted under another key: the connection proven under the
// old key is closed in the call, and S's new connection, which proves the old key, is closed at its proof.
func TestRebindClosesOldKeyLink(t *testing.T) {
	r := newScopeRig(t, rigOptions{})
	s, other := newRawPeer(t, 2), newRawPeer(t, 2)
	r.setP(s)
	r.setMember(true)
	r.expect(s, nil)
	cs := r.connect(s, true, true)
	if !r.awaitSession(cs) {
		t.Fatal("S got no session")
	}
	r.expect(other, nil)
	if !cs.lc.IsClosed() {
		t.Error("the connection proven under the old key is open after the key changed")
	}
	again := newRawPeer(t, 2)
	again.k = s.k
	ca := r.connect(again, true, true)
	if !closedWithin(ca.rc, closeWait) {
		t.Error("a connection proving the old key is open")
	}
}

// TestPinConflictingBoundClosesLink (§8.8.3 rule 3, R-E3): a pin set after the proof, on a peer that is a member, is
// compared as well as the bound key: a connection proven under the bound key, with a pin for another key, is closed; and
// a connection proven under the pinned key, the bound key being another, is closed too.
func TestPinConflictingBoundClosesLink(t *testing.T) {
	for _, tc := range []struct {
		name       string
		pinIsProof bool // the pin is the proven key's (the bound key is another), else the bound key is
	}{{"bound matches, pin differs", false}, {"pin matches, bound differs", true}} {
		t.Run(tc.name, func(t *testing.T) {
			r := newScopeRig(t, rigOptions{})
			s, other := newRawPeer(t, 2), newRawPeer(t, 2)
			r.setP(s)
			r.setMember(true)
			r.expect(s, nil)
			cs := r.connect(s, true, true)
			if !r.awaitSession(cs) {
				t.Fatal("S got no session")
			}
			if tc.pinIsProof {
				r.expect(other, s)
			} else {
				r.expect(s, other)
			}
			if !cs.lc.IsClosed() {
				t.Error("a connection that satisfies one of the two expectations is open")
			}
		})
	}
}

// TestRejudgeCloseCountedApart (decision 2026-12-07): a connection closed by a change of the expectation counts as a
// re-judgement close, not as a stream refused for its key; a stream refused for its key counts as that, not as a
// re-judgement close.
func TestRejudgeCloseCountedApart(t *testing.T) {
	t.Run("a change closes", func(t *testing.T) {
		r := newScopeRig(t, rigOptions{})
		s, q := newRawPeer(t, 2), newRawPeer(t, 2)
		r.setP(s)
		cq := r.connect(q, false, true)
		r.setMember(true)
		r.expect(s, nil)
		if !cq.lc.IsClosed() {
			t.Fatal("the impostor's connection is open")
		}
		if f := r.L.figuresOf(r.p); f.rejudgeClosed != 1 || f.keyRefused != 0 {
			t.Errorf("after a re-judgement close: rejudgeClosed %d, keyRefused %d; want 1, 0", f.rejudgeClosed, f.keyRefused)
		}
	})
	t.Run("a stream is refused", func(t *testing.T) {
		r := newScopeRig(t, rigOptions{})
		s, q := newRawPeer(t, 2), newRawPeer(t, 2)
		r.setP(s)
		cq := r.connect(q, false, true)
		r.setMember(true)
		r.L.storeExpectation(r.p, linkproof.Expect{Key: s.k.public(), Member: true})
		if cq.ackOnSync(t) {
			t.Fatal("a stream was acknowledged on a connection proven under another key")
		}
		if f := r.L.figuresOf(r.p); f.keyRefused != 1 || f.rejudgeClosed != 0 {
			t.Errorf("after a refusal for the key: keyRefused %d, rejudgeClosed %d; want 1, 0", f.keyRefused, f.rejudgeClosed)
		}
	})
}

// TestLinkProbeNeedsKeyNotMembership (decision 2026-12-07): the link probe is not a project stream: a stranger's probe
// on a connection proven under a key the expectation admits runs; one on a connection whose key the expectation refuses
// does not, and the connection is closed.
func TestLinkProbeNeedsKeyNotMembership(t *testing.T) {
	r := newScopeRig(t, rigOptions{})
	s, other := newRawPeer(t, 2), newRawPeer(t, 2)
	r.setP(s)
	cs := r.connect(s, true, true)
	if r.L.admitted(r.p) {
		t.Fatal("P is a member: the test says nothing of the probe's membership condition")
	}
	ctx, cancel := context.WithTimeout(t.Context(), wait)
	defer cancel()
	if err := r.L.awaitProbe(ctx, cs.lc); err != nil {
		t.Errorf("a stranger's probe on a proven connection: %v, want it to run", err)
	}
	r.L.storeExpectation(r.p, linkproof.Expect{Key: other.k.public()})
	if err := r.L.awaitProbe(ctx, cs.lc); !errors.Is(err, errScopeKey) {
		t.Errorf("a probe on a connection whose key the expectation refuses: %v, want errScopeKey", err)
	}
	if !closedWithin(cs.rc, closeWait) {
		t.Error("the connection is open after a probe was refused for its key")
	}
}

// TestNilProvenKeyNeverBound (R-E1, B4): a connection whose proof settled verified with no key (no prover can: a test
// settles it so) is bound to nothing, whatever the expectation, empty included: no scoped stream, lobby or project,
// inbound, held then served, or outbound, is judged to run on it.
func TestNilProvenKeyNeverBound(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind scopeKind
	}{{"lobby, no expectation", scopeLobby}, {"project, a member", scopeProject}, {"probe", scopeProbe}} {
		t.Run(tc.name, func(t *testing.T) {
			r := newScopeRig(t, rigOptions{})
			s := newRawPeer(t, 2)
			r.setP(s)
			r.setMember(tc.kind == scopeProject)
			r.expect(nil, nil) // a member, for the project stream, with no key expected: the key alone must refuse
			c := r.connect(s, true, true)
			r.settleWithoutKey(c.lc)
			ctx, cancel := context.WithTimeout(t.Context(), wait)
			defer cancel()
			if err := r.L.awaitScoped(ctx, c.lc, tc.kind); err == nil {
				t.Error("a connection with no proven key carries a scoped stream (outbound)")
			}
		})
	}
	t.Run("held then served", func(t *testing.T) {
		r := newScopeRig(t, rigOptions{})
		s := newRawPeer(t, 2)
		r.setP(s)
		r.setMember(true)
		r.expect(nil, nil)
		c := r.connect(s, true, false)
		fresh := &linkState{c: c.lc, done: make(chan struct{})} // a proof of its own, the real one never ends
		r.L.lpMu.Lock()
		r.L.trackLocked(fresh)
		r.L.lpMu.Unlock()
		c.open(t, scopeProjectProtocol)
		time.Sleep(100 * time.Millisecond)
		r.L.settleProof(fresh, nil, nil) // verified, with no key
		if r.servedWithin(scopeProjectProtocol, c, settle) {
			t.Error("a held stream was served on a connection with no proven key")
		}
	})
	t.Run("inbound", func(t *testing.T) {
		r := newScopeRig(t, rigOptions{})
		s := newRawPeer(t, 2)
		r.setP(s)
		c := r.connect(s, true, true)
		r.settleWithoutKey(c.lc)
		// the connection may be closed by now: the stream is not served either way
		_, _ = newStreamOn(network.WithAllowLimitedConn(t.Context(), "test"), c.rc, scopeLobbyProtocol)
		if r.servedWithin(scopeLobbyProtocol, c, settle) {
			t.Error("an inbound stream was served on a connection with no proven key")
		}
	})
}

// settleWithoutKey overwrites the key of the settled proof of lc with none: a connection proven with no key.
func (r *scopeRig) settleWithoutKey(lc network.Conn) {
	r.t.Helper()
	r.L.lpMu.Lock()
	defer r.L.lpMu.Unlock()
	st := r.L.lproofs[lc]
	if st == nil || !st.proven() {
		r.t.Fatal("the proof did not settle")
	}
	st.key = nil
}
