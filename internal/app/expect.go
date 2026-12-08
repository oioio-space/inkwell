package app

import (
	"sync"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
	"github.com/oioio-space/inkwell/internal/trust"
	"github.com/oioio-space/inkwell/protocol/linkproof"
)

// Expecter is implemented by transports that hold the keys expected of the peers ([p2p.Node.Expect]): they judge every
// connection and every scoped stream under them (spec §8.8.10).
type Expecter interface {
	Expect(who transport.PeerID, e linkproof.Expect)
}

// expectations are the ML-DSA-65 keys this device expects its peers to prove on each connection (spec §8.8.3, rule 3):
// the key the open list binds to a peer, whether it is a member, and the pin of a ticket whose host this device is joining (§8.3), both when
// both apply. It computes them; the node holds them (p2p.Node.Expect), so that a change reaches every connection of the
// peer in the step that makes it (§8.8.10): the list and the pins call [expectations.refresh] when they change.
type expectations struct {
	// list is the open project's member list; the runtime's project never changes.
	list *trust.List
	// pins is, per host of a join under way with a ticket v2, its pin.
	pins map[transport.PeerID][32]byte
	// node, if not nil, is told each expectation; told is the peers it holds one for, which are told again when they
	// have none any more. The node ignores a record it holds already.
	node Expecter
	told map[transport.PeerID]struct{}
	mu   sync.Mutex
}

func newExpectations(list *trust.List) *expectations {
	return &expectations{list: list, pins: make(map[transport.PeerID][32]byte), told: make(map[transport.PeerID]struct{})}
}

// expect is the expectation for peer now: safe for concurrent use, it does not block on the network.
func (e *expectations) expect(peer transport.PeerID) linkproof.Expect {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.expectLocked(peer)
}

func (e *expectations) expectLocked(peer transport.PeerID) linkproof.Expect {
	var out linkproof.Expect
	if pub, err := p2p.KeyFromID(peer); err == nil {
		out.Key = e.list.BoundKey(pub)
		out.Member = e.list.Role(pub) > 0
	}
	if pin, ok := e.pins[peer]; ok {
		out.KeySHA256 = pin[:]
	}
	return out
}

// attach gives the node the expectations from now on, and tells it those that stand.
func (e *expectations) attach(node Expecter) {
	e.mu.Lock()
	e.node = node
	e.mu.Unlock()
	e.refresh()
}

// refresh tells the node every expectation that changed since it was last told: the members of the list, the hosts
// of the joins under way, and the peers that no longer have one. The node re-judges the connections of each in the
// same step. Calls are serialized, so that the last one tells the latest state.
func (e *expectations) refresh() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.node == nil {
		return
	}
	peers := make(map[transport.PeerID]struct{})
	for _, m := range e.list.Members() {
		if id := p2p.IDFromKey(m.Pub); id != "" {
			peers[id] = struct{}{}
		}
	}
	for host := range e.pins {
		peers[host] = struct{}{}
	}
	for id := range e.told {
		peers[id] = struct{}{}
	}
	for id := range peers {
		now := e.expectLocked(id)
		if now.IsZero() {
			delete(e.told, id)
		} else {
			e.told[id] = struct{}{}
		}
		e.node.Expect(id, now)
	}
}

// pin expects host to prove the key whose SHA-256 is pin on every connection until the returned function is called:
// the joins are serialized, so one pin per host at a time. A connection to host that is up already is judged at once:
// kept if it proved that key, closed otherwise.
func (e *expectations) pin(host transport.PeerID, pin [32]byte) (unpin func()) {
	e.mu.Lock()
	e.pins[host] = pin
	e.mu.Unlock()
	e.refresh()
	return func() {
		e.mu.Lock()
		delete(e.pins, host)
		e.mu.Unlock()
		e.refresh()
	}
}
