// SPDX-License-Identifier: MPL-2.0

// Package policy is the journal of an inkwell project's signed decisions (spec §4.4): which files its administrators
// put in the trash, kept or restored. It is pure: it holds records and checks them against the project's member list
// ([trust.List]). Two devices that received the same records and the same member ops hold the same journal, whatever
// the order of arrival, until it is sealed ([ErrSealed]). It reads no clock, disk nor network.
//
// [Decode] and [Encode] are the one form of a record, and [Journal.Apply] takes those of peers.
package policy

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/sig"
	"github.com/oioio-space/inkwell/protocol/trust"
)

const (
	recordVersion = 1
	domain        = "policy-op"

	hashLen = len(trust.Hash{})
	idLen   = len(NodeID{})
	// headLen is the size of the fixed fields before the two frontiers, their two counts included.
	headLen = 3 + 8 + ed25519.PublicKeySize + 2
)

// Errors of this package. Use [errors.Is] to test them.
var (
	// ErrMalformed marks bytes that are not the one form of a record: the sender broke the protocol.
	ErrMalformed = errors.New("policy: malformed")
	// ErrUnknownVersion marks a record of a later version, or with a signature algorithm this build does not know: it is
	// ignored without sanction (§1.4.2). It does not wrap [ErrMalformed].
	ErrUnknownVersion = errors.New("policy: record of a later version, ignored")
)

// Hash identifies a record by the SHA-256 of its encoding, or a member op.
type Hash = trust.Hash

type (
	// NodeID names a node of the file index, a file or a folder.
	NodeID [16]byte
	// RequestID names a deletion request written on a node; zero: none.
	RequestID [16]byte
	// GestureID names a gesture among those of its author; it is drawn at random and never zero.
	GestureID [16]byte
	// Author is an Ed25519 public key as a comparable value.
	Author [ed25519.PublicKeySize]byte
)

// Gesture names one gesture of one administrator: the same ID by another author is another gesture.
type Gesture struct {
	Author Author
	ID     GestureID
}

// Kind is what a record does.
type Kind uint8

// The kinds of this version. A record of any later one is stored and has no effect here (§4.4, PD-3).
const (
	// Trash puts each node it names in the trash.
	Trash Kind = iota + 1
	// Keep keeps, or brings back, each node it names.
	Keep
	// Restore keeps every node that a Trash gesture names.
	Restore
)

// Item is a node a record names, with the deletion request that it settles, if any.
type Item struct {
	Node    NodeID
	Request RequestID
}

// Record is one signed decision (§4.4). Its slices are shared, never modified.
type Record struct {
	// Author is the administrator's device that signed.
	Author ed25519.PublicKey
	// Prev is the frontier of the journal and Members that of the member list, as the author saw them.
	Prev, Members []Hash
	// Items are the nodes of a Trash or a Keep, in ascending order of Node.
	Items []Item
	// Opaque is the body of a record of a later kind.
	Opaque []byte
	// Sig is the composite signature (§3.5).
	Sig []byte
	// Lamport is 1 + the greatest Lamport of Prev.
	Lamport uint64
	// Gesture is the gesture a Trash or a Keep belongs to, or the one that a Restore brings back.
	Gesture Gesture
	// Total is the number of nodes of the whole gesture, as its author announced it: a number to show, never to allocate.
	Total uint32
	// Kind is what the record does.
	Kind Kind
}

// Hash returns the record's hash.
func (r Record) Hash() Hash { return sha256.Sum256(Encode(r)) }

// Encode returns the one encoding of r (§4.4).
func Encode(r Record) []byte { return append(encodeBody(r), r.Sig...) }

// encodeBody is the record without its signature.
func encodeBody(r Record) []byte {
	b := make([]byte, 0, protocol.MaxDecisionBytes)
	b = append(b, recordVersion, sig.SigalgComposite, byte(r.Kind))
	b = binary.BigEndian.AppendUint64(b, r.Lamport)
	b = append(b, r.Author...)
	for _, hs := range [][]Hash{r.Prev, r.Members} {
		b = append(b, byte(len(hs))) // #nosec G115 -- at most MaxParents = 64, checked by valid.
		for _, h := range hs {
			b = append(b, h[:]...)
		}
	}
	switch r.Kind {
	case Trash, Keep:
		b = append(b, r.Gesture.ID[:]...)
		b = binary.BigEndian.AppendUint32(b, r.Total)
		for _, asked := range []bool{false, true} {
			at, n := len(b), uint16(0)
			b = append(b, 0, 0)
			for _, it := range r.Items {
				if (it.Request != RequestID{}) != asked {
					continue
				}
				n++
				b = append(b, it.Node[:]...)
				if asked {
					b = append(b, it.Request[:]...)
				}
			}
			binary.BigEndian.PutUint16(b[at:], n)
		}
	case Restore:
		b = append(append(b, r.Gesture.Author[:]...), r.Gesture.ID[:]...)
	default:
		b = append(b, r.Opaque...)
	}
	return b
}

// Decode parses one record: its total size, version and algorithm first, then each field in order, every announced
// count checked against the bytes left before anything is allocated. Exactly one encoding of a record decodes.
func Decode(b []byte) (Record, error) {
	if len(b) > protocol.MaxDecisionBytes || len(b) < 2 {
		return Record{}, fmt.Errorf("%w: %d bytes", ErrMalformed, len(b))
	}
	switch v, alg := b[0], b[1]; {
	case v > recordVersion:
		return Record{}, fmt.Errorf("%w: version %d", ErrUnknownVersion, v)
	case v != recordVersion || alg == 0 || alg == sig.SigalgEd25519:
		return Record{}, fmt.Errorf("%w: version %d, sigalg %d", ErrMalformed, v, alg)
	case alg != sig.SigalgComposite:
		return Record{}, fmt.Errorf("%w: sigalg %d", ErrUnknownVersion, alg)
	}
	signed := len(b) - protocol.CompositeSignatureBytes
	if signed < headLen {
		return Record{}, fmt.Errorf("%w: truncated", ErrMalformed)
	}
	d := &reader{b: b[2:signed]}
	r := Record{Sig: bytes.Clone(b[signed:]), Kind: Kind(d.take(1)[0])}
	r.Lamport = binary.BigEndian.Uint64(d.take(8))
	r.Author = bytes.Clone(d.take(ed25519.PublicKeySize))
	r.Prev = d.hashes()
	r.Members = d.hashes()
	switch r.Kind {
	case Trash, Keep:
		r.Gesture.Author = Author(r.Author)
		r.Gesture.ID = GestureID(d.take(idLen))
		r.Total = binary.BigEndian.Uint32(d.take(4))
		r.Items = d.items()
	case Restore:
		r.Gesture.Author = Author(d.take(ed25519.PublicKeySize))
		r.Gesture.ID = GestureID(d.take(idLen))
	default:
		r.Opaque = bytes.Clone(d.take(len(d.b)))
	}
	if d.bad || len(d.b) != 0 {
		return Record{}, fmt.Errorf("%w: fields", ErrMalformed)
	}
	if err := r.valid(); err != nil {
		return Record{}, err
	}
	return r, nil
}

// valid checks the values of the fields of r, the size of its encoding excepted.
func (r Record) valid() error {
	bad := func(what string) error { return fmt.Errorf("%w: %s", ErrMalformed, what) }
	switch {
	case r.Kind == 0:
		return bad("kind 0")
	case r.Lamport == 0:
		return bad("lamport 0")
	case sig.ValidatePublicKey(r.Author) != nil:
		return bad("author")
	case len(r.Prev) > protocol.MaxParents || !ascending(r.Prev):
		return bad("prev")
	case len(r.Members) == 0 || len(r.Members) > protocol.MaxParents || !ascending(r.Members):
		return bad("members")
	case r.Kind <= Restore && r.Gesture.ID == GestureID{}:
		return bad("gesture 0")
	case r.Kind == Restore && sig.ValidatePublicKey(r.Gesture.Author[:]) != nil:
		return bad("gesture author")
	case r.Kind < Restore && (len(r.Items) == 0 || uint64(r.Total) < uint64(len(r.Items))):
		return bad("total")
	case r.Kind < Restore && r.Gesture.Author != Author(r.Author):
		return bad("gesture of another author")
	case r.Kind <= Restore && len(r.Opaque) != 0, r.Kind >= Restore && (len(r.Items) != 0 || r.Total != 0),
		r.Kind > Restore && r.Gesture != Gesture{}:
		return bad("a field of another kind")
	}
	for i := 1; i < len(r.Items); i++ {
		if cmpID(r.Items[i-1].Node, r.Items[i].Node) >= 0 {
			return bad("a node named twice")
		}
	}
	return nil
}

func cmpHash(a, b Hash) int { return bytes.Compare(a[:], b[:]) }
func cmpID(a, b NodeID) int { return bytes.Compare(a[:], b[:]) }

// ascending reports whether hs is in strictly ascending order.
func ascending(hs []Hash) bool {
	for i := 1; i < len(hs); i++ {
		if cmpHash(hs[i-1], hs[i]) >= 0 {
			return false
		}
	}
	return true
}

// reader takes fields from the front of b. Past the end it sets bad and gives zeros.
type reader struct {
	b   []byte
	bad bool
}

func (d *reader) take(n int) []byte {
	if n > len(d.b) {
		d.b, d.bad = nil, true
		return make([]byte, min(n, 64)) // every fixed field is at most 32 bytes.
	}
	out := d.b[:n]
	d.b = d.b[n:]
	return out
}

func (d *reader) hashes() []Hash {
	n := int(d.take(1)[0])
	if n > protocol.MaxParents {
		d.b, d.bad = nil, true
		return nil
	}
	out := make([]Hash, n)
	for i := range out {
		out[i] = Hash(d.take(hashLen))
	}
	return out
}

// items reads the nodes without a request, then those with one, each list in strictly ascending order, a request never
// zero, and merges them by node: the same items in any other form do not decode.
func (d *reader) items() []Item {
	var out []Item
	for _, size := range []int{idLen, 2 * idLen} {
		n := int(binary.BigEndian.Uint16(d.take(2)))
		if n*size > len(d.b) {
			d.b, d.bad = nil, true
			return nil
		}
		from := len(out)
		out = slices.Grow(out, n)
		for range n {
			it := Item{Node: NodeID(d.take(idLen))}
			if size > idLen {
				it.Request = RequestID(d.take(idLen))
				d.bad = d.bad || it.Request == RequestID{}
			}
			d.bad = d.bad || len(out) > from && cmpID(out[len(out)-1].Node, it.Node) >= 0
			out = append(out, it)
		}
	}
	slices.SortFunc(out, func(a, b Item) int { return cmpID(a.Node, b.Node) })
	return out
}

// verify checks the signature of r (§3.5) under the ML-DSA-65 key bound and the author's: the project, then the record
// without its signature, in domain policy-op.
func (r Record) verify(project trust.ProjectID, bound []byte) bool {
	pub := append(bytes.Clone(bound), r.Author...)
	return sig.VerifyComposite(pub, domain, append(bytes.Clone(project[:]), encodeBody(r)...), r.Sig) == nil
}
