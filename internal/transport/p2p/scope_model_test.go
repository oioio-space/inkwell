package p2p

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"pgregory.net/rapid"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/protocol/linkproof"
)

// modelWire is a connection of the node's under test, as far as the scope rule sees it: an identity, a name, and whether
// it is closed. The model plays the proofs and the loss of such connections itself.
type modelWire struct {
	network.Conn
	id     string
	peer   peer.ID
	closed atomic.Bool
}

func (c *modelWire) ID() string          { return c.id }
func (c *modelWire) RemotePeer() peer.ID { return c.peer }
func (c *modelWire) IsClosed() bool      { return c.closed.Load() }
func (c *modelWire) Close() error        { c.closed.Store(true); return nil }

// modelConn is one connection of the model: the node's side, and what the model knows of it.
type modelConn struct {
	name       string
	fc         *modelWire
	real       []byte // the key the real end of the connection holds
	relay      bool
	proofEnded bool
	held       map[string]scopeKind
	served     map[scopeKind]bool
}

// scopeModelRun is one run of the state machine: the node's gates and Node.Expect, on one peer identity P, against the
// reference automaton of spec §8.8.10 (linkproof.Scope, LinkEligibility's actions in Go).
type scopeModelRun struct {
	rt      *rapid.T
	n       *Node
	p       peer.ID
	relayID peer.ID
	ref     *linkproof.Scope
	conns   map[string]*modelConn
	names   []string
	seq     int
}

// scopeTally is what the state machine ran, over all its checks.
type scopeTally struct {
	checks, steps                                int
	connect, proofEnd, change, open, serve, lose int
	keyRefused, rejudgeClosed                    int
}

var modelKeys = map[string][]byte{"S": []byte("key of S"), "Q": []byte("key of Q")}

// TestLinkScopeModel runs random orders of connect, proof end, change of the expectation, open, serve and loss on the
// node's gates, against LinkEligibility's reference in Go, checking after every step that the connections the node
// holds are the ones the reference holds, and that every stream in service is on a connection proven under a key the
// expectation of the moment admits (S1, S2).
func TestLinkScopeModel(t *testing.T) {
	// The node serves eight relay servers, each its own identity: a run takes the next, with a peer P of its own, so that
	// the connections of a run to its relay server are another identity's than P's and than the previous run's.
	var relays []*rawPeer
	var addrs []string
	for i := range 8 {
		r := newRawPeer(t, byte(10+i))
		relays = append(relays, r)
		addrs = append(addrs, r.addr(t, isQUIC))
	}
	l, _ := provingNode(t, 1, Options{ExpectMembers: true, Relays: addrs})
	var tally scopeTally
	rapid.Check(t, func(rt *rapid.T) {
		tally.checks++
		m := newScopeModelRun(rt, l, relays[tally.checks%len(relays)].h.ID(), tally.checks)
		defer func() {
			f := l.figuresOf(m.p)
			tally.keyRefused += f.keyRefused
			tally.rejudgeClosed += f.rejudgeClosed
			m.forget()
		}()
		act := func(count *int, f func()) func(*rapid.T) {
			return func(*rapid.T) {
				f()
				tally.steps++
				*count++
				m.sweep()
				m.check()
			}
		}
		rt.Repeat(map[string]func(*rapid.T){
			"connect":   act(&tally.connect, m.connect),
			"proof_end": act(&tally.proofEnd, m.proofEnd),
			"change":    act(&tally.change, m.change),
			"open":      act(&tally.open, m.open),
			"serve":     act(&tally.serve, m.serve),
			"lose":      act(&tally.lose, m.lose),
		})
	})
	t.Logf("link-scope-model: checks=%d steps=%d connect=%d proof_end=%d change=%d open=%d serve=%d lose=%d key_refused=%d rejudge_closed=%d",
		tally.checks, tally.steps, tally.connect, tally.proofEnd, tally.change, tally.open, tally.serve, tally.lose,
		tally.keyRefused, tally.rejudgeClosed)
}

func newScopeModelRun(t *rapid.T, n *Node, relay peer.ID, check int) *scopeModelRun {
	var seed [ed25519.SeedSize]byte
	binary.BigEndian.PutUint64(seed[:], uint64(check))
	sk, err := crypto.UnmarshalEd25519PrivateKey(ed25519.NewKeyFromSeed(seed[:]))
	if err != nil {
		t.Fatal(err)
	}
	p, err := peer.IDFromPrivateKey(sk)
	if err != nil {
		t.Fatal(err)
	}
	return &scopeModelRun{rt: t, n: n, p: p, relayID: relay, ref: linkproof.NewScope(), conns: map[string]*modelConn{}}
}

// live returns the names of the connections that satisfy keep, in creation order.
func (m *scopeModelRun) live(keep func(*modelConn) bool) []string {
	return slices.DeleteFunc(slices.Clone(m.names), func(name string) bool { return !keep(m.conns[name]) })
}

func (m *scopeModelRun) draw(label string, keep func(*modelConn) bool) *modelConn {
	names := m.live(keep)
	if len(names) == 0 {
		m.rt.Skip("no live connection for this action")
	}
	return m.conns[rapid.SampledFrom(names).Draw(m.rt, label)]
}

func (m *scopeModelRun) connect() {
	if len(m.names) >= 8 {
		m.rt.Skip("eight connections already, the model's bound")
	}
	m.seq++
	name := fmt.Sprintf("c%d", m.seq)
	end := rapid.SampledFrom([]string{"S", "Q"}).Draw(m.rt, "end")
	path := rapid.SampledFrom([]string{"direct", "circuit", "relay-server"}).Draw(m.rt, "path")
	c := &modelConn{name: name, real: modelKeys[end], relay: path == "relay-server", held: map[string]scopeKind{}, served: map[scopeKind]bool{}}
	c.fc = &modelWire{id: fmt.Sprintf("%s-%04d", m.p, m.seq), peer: m.p}
	if c.relay {
		c.fc.peer = m.relayID
		c.proofEnded = true
	} else {
		m.n.lpMu.Lock()
		m.n.trackLocked(&linkState{c: c.fc, done: make(chan struct{})})
		m.n.lpMu.Unlock()
	}
	m.ref.Connect(name, c.real, c.relay)
	m.conns[name] = c
	m.names = append(m.names, name)
}

func (m *scopeModelRun) proofEnd() {
	proving := func(c *modelConn) bool { return !c.proofEnded && !c.fc.IsClosed() }
	keep := proving
	if holding := func(c *modelConn) bool { return proving(c) && len(c.held) > 0 }; len(m.live(holding)) > 0 {
		keep = holding // the streams held behind a proof are served once it ends (R-E2)
	}
	c := m.draw("proof", keep)
	c.proofEnded = true
	want := m.ref.ProofEnd(c.name)
	m.n.lpMu.Lock()
	st := m.n.lproofs[c.fc]
	m.n.lpMu.Unlock()
	// The proof compares the key its end shows with the expectation it started under (the reference says what that gives,
	// the named tests prove the comparison on real proofs); the node's own end of the proof does the rest.
	if want {
		m.n.endProof(st, c.real, nil)
	} else {
		m.n.endProof(st, nil, linkproof.ErrUnexpectedKey)
	}
	if got := !c.fc.IsClosed(); got != want {
		m.rt.Fatalf("proof end of %s: the node keeps the connection %v, the reference %v", c.name, got, want)
	}
}

// rare skips the action unless a draw of one in n comes up: a loss is rarer than the traffic it interrupts.
func (m *scopeModelRun) rare(n int) {
	if rapid.IntRange(1, n).Draw(m.rt, "odds") != 1 {
		m.rt.Skip("rare action not drawn this step")
	}
}

func (m *scopeModelRun) change() {
	if len(m.live(func(c *modelConn) bool { return len(c.held) > 0 })) > 0 {
		m.rare(4) // a stream is held: its connection is let to end its proof, mostly
	}
	keys := []string{"none", "S", "Q"}
	bound := rapid.SampledFrom(keys).Draw(m.rt, "bound")
	pin := rapid.SampledFrom(keys).Draw(m.rt, "pin")
	e := linkproof.Expect{Member: bound != "none"} // a key is bound to a member
	if k, ok := modelKeys[bound]; ok {
		e.Key = k
	}
	if k, ok := modelKeys[pin]; ok {
		h := sha256.Sum256(k)
		e.KeySHA256 = h[:]
	}
	open := m.live(func(c *modelConn) bool { return !c.fc.IsClosed() })
	want := m.ref.Change(e)
	m.n.Expect(transport.PeerID(m.p.String()), e)
	var got []string
	for _, name := range open {
		if m.conns[name].fc.IsClosed() {
			got = append(got, name)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		m.rt.Fatalf("change to %+v closed %v, the reference %v", e, got, want)
	}
}

// gate is the node's verdict on a stream of kind k on c: the gate of R-E1, key and membership.
func (m *scopeModelRun) gate(c *modelConn, k scopeKind) linkproof.ScopeVerdict {
	if m.n.scopeGate(c.fc, k) != nil {
		return linkproof.ScopeRefused
	}
	c.served[k] = true
	return linkproof.ScopeOpen
}

func (m *scopeModelRun) open() {
	proving := func(c *modelConn) bool { return !c.proofEnded && !c.fc.IsClosed() }
	keep := func(*modelConn) bool { return true }
	if len(m.live(proving)) > 0 && rapid.IntRange(0, 2).Draw(m.rt, "hold") > 0 {
		keep = proving // a stream that arrives during a proof is the case R-E2 is about
	}
	c := m.draw("conn", keep)
	k := rapid.SampledFrom([]scopeKind{scopeLobby, scopeProject, scopeProbe}).Draw(m.rt, "kind")
	inbound := rapid.IntRange(0, 2).Draw(m.rt, "inbound") > 0
	stream := fmt.Sprintf("s%d", len(c.held)+len(c.served)+m.seq)
	if k == scopeProbe {
		stream = "probe" // the reference names the probe's stream itself: one probe is held at a time
	}
	var want linkproof.ScopeVerdict
	if k == scopeProbe {
		want = m.ref.Probe(c.name, inbound) // the probe's own steps
	} else {
		want = m.ref.Open(c.name, stream, k, inbound)
	}
	var got linkproof.ScopeVerdict
	switch {
	case k == scopeProbe && c.relay: // the node's own rule for the probe of a connection that needs no proof
		got = linkproof.ScopeRefused
		if !c.fc.IsClosed() && m.n.probeRuns(c.fc, inbound) { // a lost connection carries no probe
			got = linkproof.ScopeOpen
		}
	case inbound && !c.relay && !c.proofEnded && !c.fc.IsClosed():
		c.held[stream] = k
		got = linkproof.ScopeHeld
	default:
		got = m.gate(c, k)
	}
	if got != want {
		m.rt.Fatalf("%s stream (kind %d, inbound %v) on %s: the node says %v, the reference %v", stream, k, inbound, c.name, got, want)
	}
}

func (m *scopeModelRun) serve() {
	c := m.draw("held", func(c *modelConn) bool { return len(c.held) > 0 && (c.proofEnded || c.fc.IsClosed()) })
	stream := rapid.SampledFrom(slices.Sorted(mapKeys(c.held))).Draw(m.rt, "stream")
	k := c.held[stream]
	delete(c.held, stream)
	want := m.ref.Serve(c.name, stream)
	got := linkproof.ScopeRefused
	if !c.fc.IsClosed() {
		got = m.gate(c, k)
	}
	if got != want {
		m.rt.Fatalf("serve of %s on %s: the node says %v, the reference %v", stream, c.name, got, want)
	}
}

func (m *scopeModelRun) lose() {
	if len(m.live(func(c *modelConn) bool { return len(c.held) > 0 })) > 0 {
		m.rare(4)
	}
	m.rare(2)
	c := m.draw("conn", func(c *modelConn) bool { return !c.fc.IsClosed() })
	m.ref.Lose(c.name)
	_ = c.fc.Close()
}

func mapKeys[K comparable, V any](m map[K]V) func(func(K) bool) {
	return func(yield func(K) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// sweep is what the node does when libp2p reports a connection lost: it forgets its proof. A closed connection loses
// its streams with it.
func (m *scopeModelRun) sweep() {
	for _, c := range m.conns {
		if c.fc.IsClosed() {
			m.n.forgetLink(c.fc)
			clear(c.held)
			clear(c.served)
		}
	}
}

// forget drops what the run left in the node, which the next run's peers do not share.
func (m *scopeModelRun) forget() {
	for _, c := range m.conns {
		_ = c.fc.Close()
		m.n.forgetLink(c.fc)
	}
	m.n.lpMu.Lock()
	delete(m.n.expects, m.p)
	delete(m.n.scoped, m.p)
	delete(m.n.scoped, m.relayID)
	m.n.lpMu.Unlock()
}

// check is the invariant of every step: the node holds the connections the reference holds, and every stream in
// service (S1) is on a connection proven under the key the real end holds, which the expectation now in force admits
// (S2), a project stream with a key bound to the peer.
func (m *scopeModelRun) check() {
	e := m.n.expectOf(m.p)
	for _, name := range m.names {
		c := m.conns[name]
		if got, want := c.fc.IsClosed(), m.ref.Closed(name); got != want {
			m.rt.Fatalf("%s: the node has it closed %v, the reference %v", name, got, want)
		}
		if len(c.served) == 0 || c.fc.IsClosed() {
			continue
		}
		m.n.lpMu.Lock()
		st := m.n.lproofs[c.fc]
		m.n.lpMu.Unlock()
		if st == nil || !st.proven() || !bytes.Equal(st.key, c.real) || !e.Admits(st.key) {
			m.rt.Fatalf("%s carries a stream on a connection not proven under the expected key (S1, S2)", name)
		}
		if c.served[scopeProject] && e.Key == nil {
			m.rt.Fatalf("%s carries a project stream with no key bound to the peer", name)
		}
	}
}
