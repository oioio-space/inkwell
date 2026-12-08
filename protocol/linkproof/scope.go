// SPDX-License-Identifier: MPL-2.0

package linkproof

import (
	"slices"
)

// ScopeKind is the kind of a scoped stream (§8.8.10): every /inkwell/* stream but the link proof's.
type ScopeKind uint8

// The kinds of scoped stream.
const (
	// ScopeLobby is a lobby request: open to a stranger when no key is expected.
	ScopeLobby ScopeKind = iota + 1
	// ScopeProject is a sync, bulk or fill stream, and the node's own session opening: to a member only.
	ScopeProject
	// ScopeProbe is the link probe: it passes the key comparison, not the member condition.
	ScopeProbe
)

// ScopeVerdict is what the rule says of a stream, or of the node's own opening.
type ScopeVerdict uint8

// The verdicts of [Scope].
const (
	// ScopeNone says nothing was owed: no opening is due on the connection, which may be closed.
	ScopeNone ScopeVerdict = iota
	// ScopeOpen says the stream is opened, or served.
	ScopeOpen
	// ScopeRefused says the stream is refused: reset, and the connection closed when the key is the reason.
	ScopeRefused
	// ScopeHeld says an inbound stream arrived during the proof: it waits, unread, to be served.
	ScopeHeld
)

// String returns the verdict's name, as the vectors write it.
func (v ScopeVerdict) String() string {
	switch v {
	case ScopeOpen:
		return "open"
	case ScopeRefused:
		return "refused"
	case ScopeHeld:
		return "held"
	default:
		return "none"
	}
}

type scopeState uint8

const (
	scopeProving scopeState = iota + 1
	scopeProven
	scopeNoProof // up to a configured relay server: no proof is needed, so none is made (§8.8.2)
	scopeClosed
)

type scopeConn struct {
	state scopeState
	real  []byte // the key the real end of the connection holds, which its proof would show
	key   []byte // the key proven on this connection, once proven
	snap  Expect // the expectation the proof started under
	held  map[string]ScopeKind
	due   bool // an opening of the project session is owed on this connection
}

// Scope is the reference automaton of §8.8.10 for the connections to one peer identity: the rules R-E1 to R-E6, one
// action per method, written as the operators of the model docs/protocol/tla/LinkEligibility.tla. It holds no
// network: a test or a conformance runner plays the events and compares the verdicts. A connection is named by
// the caller; the keys are the bytes [Expect] compares.
type Scope struct {
	e     Expect
	conns map[string]*scopeConn
}

// NewScope returns the automaton of a peer with no connection and no expectation.
func NewScope() *Scope { return &Scope{conns: make(map[string]*scopeConn)} }

// Expectation returns the expectation now in force.
func (s *Scope) Expectation() Expect { return s.e }

// Connect brings up the connection conn, whose real end holds key. A connection to a relay server needs no proof; any
// other one starts proving, under the expectation of now (R-E5: it inherits nothing).
func (s *Scope) Connect(conn string, key []byte, relayServer bool) {
	c := &scopeConn{state: scopeProving, real: key, snap: s.e, held: make(map[string]ScopeKind)}
	if relayServer {
		c.state, c.snap = scopeNoProof, Expect{}
	}
	s.conns[conn] = c
}

// ProofEnd ends the proof of conn: its real end's key is compared with the expectation the proof started under, and
// the connection is then proven, or closed with its held streams. It reports whether conn is proven.
func (s *Scope) ProofEnd(conn string) bool {
	c := s.conns[conn]
	if c == nil || c.state != scopeProving {
		return false
	}
	if !c.snap.Admits(c.real) {
		c.close()
		return false
	}
	c.state, c.key, c.due = scopeProven, c.real, true
	return true
}

// close ends the connection with its streams.
func (c *scopeConn) close() {
	c.state, c.key, c.due = scopeClosed, nil, false
	clear(c.held)
}

// Change sets the expectation to e and returns the connections it closes, sorted (R-E3, one step): a removal (a bound
// key or a membership that goes) closes every connection that carries a proof, and any other change every proven connection whose
// key e no longer admits; a proven connection that e admits is kept, owed an opening again (R-E4). A connection that
// needs no proof is not the rule's to close.
func (s *Scope) Change(e Expect) []string {
	removal := s.e.Removes(e)
	s.e = e
	var closed []string
	for name, c := range s.conns {
		switch {
		case c.state == scopeProven && (removal || !e.Admits(c.key)), c.state == scopeProving && removal:
			c.close()
			closed = append(closed, name)
		case c.state == scopeProven:
			c.due = true
		}
	}
	slices.Sort(closed)
	return closed
}

// gate is R-E1 for a stream of kind k on c under the expectation now: the verdict. A key the expectation refuses closes
// the connection.
func (s *Scope) gate(c *scopeConn, k ScopeKind) ScopeVerdict {
	switch {
	case c == nil || c.state != scopeProven:
		return ScopeRefused // closed, proving, or needing no proof (R-E6)
	case !s.e.Admits(c.key):
		c.close()
		return ScopeRefused
	case k == ScopeProject && !s.e.Member:
		return ScopeRefused // not a member
	}
	return ScopeOpen
}

// Open judges the stream named stream of kind k that the local node opens (inbound false) or that the far end opens
// (inbound): on a proven connection, the gate of R-E1; on a connection still proving, an inbound stream is held
// (R-E2); anywhere else it is refused.
func (s *Scope) Open(conn, stream string, k ScopeKind, inbound bool) ScopeVerdict {
	c := s.conns[conn]
	if c != nil && c.state == scopeNoProof && k == ScopeProbe {
		return probeNoProof(inbound)
	}
	if c != nil && c.state == scopeProving && inbound {
		c.held[stream] = k
		return ScopeHeld
	}
	return s.gate(c, k)
}

// Probe judges the link probe on conn, opened by the local node (inbound false) or by the far end (inbound). On a
// connection that needs no proof (a relay server's), only the probe the node opens runs, in the Relay role: it is
// never answered, and the Member role plays no part there. Anywhere else it is a scoped stream of kind [ScopeProbe].
func (s *Scope) Probe(conn string, inbound bool) ScopeVerdict {
	return s.Open(conn, "probe", ScopeProbe, inbound)
}

// probeNoProof is the rule of [Scope.Probe] on a connection that needs no proof.
func probeNoProof(inbound bool) ScopeVerdict {
	if inbound {
		return ScopeRefused
	}
	return ScopeOpen
}

// Serve judges a held stream once the proof ended, under the expectation of that moment (R-E2); a connection closed
// meanwhile took its held streams with it, which is a refusal.
func (s *Scope) Serve(conn, stream string) ScopeVerdict {
	c := s.conns[conn]
	if c == nil {
		return ScopeRefused
	}
	k, ok := c.held[stream]
	if !ok {
		return ScopeRefused
	}
	delete(c.held, stream)
	return s.gate(c, k)
}

// Attempt is the opening of the project session the node owes on conn: it consumes the debt, and the gate decides;
// ScopeNone if nothing is owed.
func (s *Scope) Attempt(conn string) ScopeVerdict {
	c := s.conns[conn]
	if c == nil || c.state != scopeProven || !c.due {
		return ScopeNone
	}
	c.due = false
	return s.gate(c, ScopeProject)
}

// Lose ends conn, whoever ends it: its proven key goes with it (R-E5).
func (s *Scope) Lose(conn string) {
	if c := s.conns[conn]; c != nil {
		c.close()
	}
}

// Closed reports whether conn is closed, or was never opened.
func (s *Scope) Closed(conn string) bool {
	c := s.conns[conn]
	return c == nil || c.state == scopeClosed
}
