package app

import (
	"sync"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
	"github.com/oioio-space/inkwell/internal/trust"
	"github.com/oioio-space/inkwell/protocol/linkproof"
)

// expectations are the ML-DSA-65 keys this device expects its peers to prove on each connection (spec §8.8.3, rule 3),
// for p2p.Options.ExpectKey: the key the open list binds to a peer, when the list is hybrid (a classical list binds
// none), and the pin of a ticket v2 whose host this device is joining (§8.3), both when both apply.
type expectations struct {
	// list is the open project's member list; the runtime's project never changes.
	list *trust.List
	// pins is, per host of a join under way with a ticket v2, its pin.
	pins map[transport.PeerID][32]byte
	mu   sync.Mutex
}

func newExpectations(list *trust.List) *expectations {
	return &expectations{list: list, pins: make(map[transport.PeerID][32]byte)}
}

// expect is p2p.Options.ExpectKey: safe for concurrent use, it does not block on the network.
func (e *expectations) expect(peer transport.PeerID) linkproof.Expect {
	var out linkproof.Expect
	if pub, err := p2p.KeyFromID(peer); err == nil {
		out.Key = e.list.BoundKey(pub)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if pin, ok := e.pins[peer]; ok {
		out.KeySHA256 = pin[:]
	}
	return out
}

// pin expects host to prove the key whose SHA-256 is pin on every connection until the returned function is called:
// the joins are serialized, so one pin per host at a time.
func (e *expectations) pin(host transport.PeerID, pin [32]byte) (unpin func()) {
	e.mu.Lock()
	e.pins[host] = pin
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		delete(e.pins, host)
		e.mu.Unlock()
	}
}
