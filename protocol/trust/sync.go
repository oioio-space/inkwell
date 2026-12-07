// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"slices"

	transport "github.com/oioio-space/inkwell/protocol"
)

// Wire limits of the sync protocol.
const (
	// MaxMessage is the largest sync message, in bytes.
	MaxMessage = 80 << 10
	// maxHave bounds the hashes of a Have message.
	maxHave = transport.MaxHaveHeads
	// chunkBytes is the soft size at which an Ops message is split.
	chunkBytes = 64 << 10

	// haveBudget is how many Have messages of one peer are answered per Tick.
	haveBudget = 2

	msgHave = 1
	msgOps  = 2
)

// Outbound is a message the caller must send on the trust channel.
type Outbound[P cmp.Ordered] struct {
	To   P
	Data []byte
}

// Sync replicates a [List] between peers, sending in peer identifier order. It
// is a pure state machine: the caller feeds it peer events and received
// messages, and sends what it returns; it does no I/O, owns no goroutine and
// has no clock. Loss, duplication and reordering are tolerated: every op is
// relayed on arrival, and calling [Sync.Tick] periodically re-announces the
// frontier so that anything lost is resent. A Have is answered with Ops, never
// with a Have, and at most twice per peer and Tick (the budget survives
// reconnections), so a peer cannot make the replicas echo each other or amplify
// traffic; each side learns what it lacks from its own announcements. A sealed
// list does not announce. A Sync is not safe for concurrent use.
type Sync[P cmp.Ordered] struct {
	list     *List
	peers    map[P]struct{}
	answered map[P]int // Haves answered since the last Tick.
}

// NewSync returns a Sync that replicates l using peer identifiers of type P.
func NewSync[P cmp.Ordered](l *List) *Sync[P] {
	return &Sync[P]{list: l, peers: make(map[P]struct{}), answered: make(map[P]int)}
}

// OnPeerUp registers p and announces our frontier to
// it, unless the list is sealed.
func (s *Sync[P]) OnPeerUp(p P) []Outbound[P] {
	s.peers[p] = struct{}{}
	return s.have(p)
}

// OnPeerDown forgets p.
func (s *Sync[P]) OnPeerDown(p P) {
	delete(s.peers, p)
}

// Tick re-announces our frontier to every peer (unless the list is sealed),
// resets the Have budgets and expires the old ops waiting for parents. Call it
// periodically.
func (s *Sync[P]) Tick() []Outbound[P] {
	clear(s.answered)
	s.list.prunePending()
	var out []Outbound[P]
	for _, p := range s.sortedPeers() {
		out = append(out, s.have(p)...)
	}
	return out
}

// Broadcast relays locally issued ops to every peer.
func (s *Sync[P]) Broadcast(ops ...Op) []Outbound[P] { return s.relay(ops, nil) }

// OnMessage handles one message received from a peer. The returned messages
// are valid even when err is not nil: an op that fails to apply does not stop the others.
// err holds only the [ErrMalformed] failures, and the caller should drop a
// peer only on those: the other refusals (an unknown author from out-of-order
// delivery, a full buffer, a sealed list) can happen to an honest peer, and
// [Sync] recovers from them by itself.
func (s *Sync[P]) OnMessage(from P, data []byte) ([]Outbound[P], error) {
	kind, have, ops, err := decodeMessage(data)
	if err != nil {
		return nil, err
	}
	if kind == msgHave {
		if s.answered[from] >= haveBudget {
			return nil, nil
		}
		s.answered[from]++
		return chunk(from, s.list.Since(have)), nil
	}
	added, err := s.list.ApplyAll(ops)
	return s.relay(added, &from), malformedOnly(err)
}

// malformedOnly keeps, among the errors joined in err by [List.ApplyAll], only
// those that mark a malformed op.
func malformedOnly(err error) error {
	joined, ok := err.(interface{ Unwrap() []error }) //nolint:errorlint // ApplyAll joins its errors; a joined error is the only shape to split.
	if !ok {
		return err
	}
	var bad []error
	for _, e := range joined.Unwrap() {
		if errors.Is(e, ErrMalformed) {
			bad = append(bad, e)
		}
	}
	return errors.Join(bad...)
}

func (s *Sync[P]) have(to P) []Outbound[P] {
	if s.list.Sealed() {
		return nil
	}
	f := s.list.Frontier()
	f = f[:min(len(f), maxHave)]
	b := []byte{msgHave}
	b = binary.BigEndian.AppendUint16(b, uint16(len(f))) // #nosec G115 -- bounded by maxHave.
	for _, h := range f {
		b = append(b, h[:]...)
	}
	return []Outbound[P]{{To: to, Data: b}}
}

// relay sends ops to every peer but except.
func (s *Sync[P]) relay(ops []Op, except *P) []Outbound[P] {
	if len(ops) == 0 {
		return nil
	}
	var out []Outbound[P]
	for _, p := range s.sortedPeers() {
		if except == nil || p != *except {
			out = append(out, chunk(p, ops)...)
		}
	}
	return out
}

func (s *Sync[P]) sortedPeers() []P { return slices.Sorted(maps.Keys(s.peers)) }

// chunk packs ops into Ops messages of about chunkBytes each.
func chunk[P cmp.Ordered](to P, ops []Op) []Outbound[P] {
	var out []Outbound[P]
	var cur []byte
	count := 0
	flush := func() {
		if count == 0 {
			return
		}
		b := []byte{msgOps}
		b = binary.BigEndian.AppendUint16(b, uint16(count)) // #nosec G115 -- bounded by chunkBytes / min op size.
		out = append(out, Outbound[P]{To: to, Data: append(b, cur...)})
		cur, count = nil, 0
	}
	for _, o := range ops {
		enc := Encode(o)
		if len(cur)+len(enc)+2 > chunkBytes {
			flush()
		}
		cur = binary.BigEndian.AppendUint16(cur, uint16(len(enc))) // #nosec G115 -- at most MaxOpV3Size.
		cur = append(cur, enc...)
		count++
	}
	flush()
	return out
}

// decodeMessage parses a sync message strictly.
func decodeMessage(b []byte) (kind byte, have []Hash, ops []Op, err error) {
	if len(b) > MaxMessage {
		return 0, nil, nil, fmt.Errorf("%w: message too large", ErrMalformed)
	}
	r := &reader{b: b}
	kind = r.u8()
	n := r.u16()
	switch kind {
	case msgHave:
		if n > maxHave {
			return 0, nil, nil, fmt.Errorf("%w: too many hashes", ErrMalformed)
		}
		have = r.hashes(n)
	case msgOps:
		for range n {
			enc := r.take(r.u16())
			if r.err != nil {
				break
			}
			o, derr := Decode(enc)
			if derr != nil {
				return 0, nil, nil, derr
			}
			ops = append(ops, o)
		}
	default:
		if r.err == nil {
			return 0, nil, nil, fmt.Errorf("%w: message kind %d", ErrMalformed, kind)
		}
	}
	if r.err != nil {
		return 0, nil, nil, r.err
	}
	if len(r.b) != 0 {
		return 0, nil, nil, fmt.Errorf("%w: trailing bytes", ErrMalformed)
	}
	return kind, have, ops, nil
}
