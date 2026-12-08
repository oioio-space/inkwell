// SPDX-License-Identifier: MPL-2.0

package bridge

import (
	"encoding/binary"
	"fmt"
	"unicode/utf8"

	transport "github.com/oioio-space/inkwell/protocol"
)

// Kind says what an [Envelope] carries. It extends [transport.Kind]: the
// first three values are the transport's, and the others are the write
// enforcement of the webview (see [Attester]).
type Kind uint8

// The kinds of envelope. Towards Go the webview sends Message and Attest;
// towards the webview Go sends all the others.
const (
	// PeerUp reports that Peer is connected and allowed.
	PeerUp = Kind(1)
	// PeerDown reports that Peer is gone.
	PeerDown = Kind(2)
	// Message carries opaque bytes to or from Peer.
	Message = Kind(3)
	// Attest (webview to Go) asks the device to sign the heads of a
	// document. Peer is ignored; Payload is a [Heads] encoding.
	Attest Kind = 4
	// Attested (Go to webview) reports that Peer, a current writer, signed
	// the heads of a document. Payload is a [Heads] encoding. It reaches the
	// webview before the repo frames that Peer sent after the attestation.
	Attested Kind = 5
	// Revoked (Go to webview) reports that Peer is no longer a writer: its
	// attestations are void.
	Revoked Kind = 6
	// Sealed (Go to webview) reports that the member list is full: this
	// device signs no more, and the user must create a new project. Peer is
	// the local device.
	Sealed Kind = 7
	// Roles (Go to webview) reports the member list: the role and the
	// suspension of every device, so the webview knows who the admins are.
	// Peer is the local device; Payload is a [MemberRole] list, see
	// [EncodeRoles]. It is sent whenever the roles change.
	Roles Kind = 8
	// Suspended (Go to webview) reports a change of this device's own
	// suspension: Peer is the admin who made it, and Payload is one byte, 1 if
	// this device was suspended and 0 if it was let back.
	Suspended Kind = 9
	// Presence (webview to Go) carries the opaque bytes of an ephemeral
	// message (a cursor, a selection) to Peer, like Message but in the lossy
	// class: the router bounds what waits for a peer and drops the excess,
	// never resetting or resyncing the peer for it (spec §16.3, rule OB-3).
	// Peer is the destination; Payload is unchanged.
	Presence Kind = 13

	// WantAttest (webview to Go) asks Peer, the one that delivered a held uncovered
	// message, for the attestations it keeps for a document: ATTEST_WANT (spec §6.2).
	// Payload is a [Want] encoding.
	WantAttest Kind = 18

	// Links (Go to webview) reports the state of the link to each peer, see
	// [EncodeLinks]. Peer is the local device. Kinds 10 to 19, except 13 and 18, belong to the
	// protocol but are not carried by this package.
	Links Kind = 20
)

// String returns the name of k.
func (k Kind) String() string {
	switch k {
	case PeerUp:
		return "PeerUp"
	case PeerDown:
		return "PeerDown"
	case Message:
		return "Message"
	case Attest:
		return "Attest"
	case Attested:
		return "Attested"
	case Revoked:
		return "Revoked"
	case Sealed:
		return "Sealed"
	case Roles:
		return "Roles"
	case Suspended:
		return "Suspended"
	case Presence:
		return "Presence"
	case WantAttest:
		return "WantAttest"
	case Links:
		return "Links"
	}
	return fmt.Sprintf("Kind(%d)", uint8(k))
}

// Limits of a [Heads] encoding; they match the attestation limits of package
// trust.
const (
	// HashSize is the size of a change hash.
	HashSize = 32
	// MaxDoc bounds Heads.Doc, in bytes.
	MaxDoc = 256
	// MaxHeads bounds the number of heads.
	MaxHeads = transport.MaxHeads
)

// Heads names the heads of one document: the payload of Attest and Attested.
// Wire format: len(doc) u16 big endian | doc | heads, each [HashSize] bytes.
type Heads struct {
	// Doc is the document ID.
	Doc string
	// Heads are the change hashes; the order is kept.
	Heads [][HashSize]byte
}

func (h Heads) validate() error {
	if h.Doc == "" || len(h.Doc) > MaxDoc || !utf8.ValidString(h.Doc) || len(h.Heads) > MaxHeads {
		return fmt.Errorf("%w: heads fields", ErrMalformed)
	}
	return nil
}

// EncodeHeads serializes h. It returns an error wrapping [ErrMalformed] if h
// breaks the limits.
func EncodeHeads(h Heads) ([]byte, error) {
	if err := h.validate(); err != nil {
		return nil, err
	}
	b := make([]byte, 0, 2+len(h.Doc)+HashSize*len(h.Heads))
	b = appendStr16(b, h.Doc) // validate bounds it by MaxDoc.
	for _, x := range h.Heads {
		b = append(b, x[:]...)
	}
	return b, nil
}

// appendStr16 appends s as len u16 big endian | s. The caller bounds s well under 65536 bytes.
func appendStr16(b []byte, s string) []byte {
	b = binary.BigEndian.AppendUint16(b, uint16(len(s))) // #nosec G115 -- bounded by the caller.
	return append(b, s...)
}

// DecodeHeads parses an encoding of [EncodeHeads], strictly. It returns an
// error wrapping [ErrMalformed] for a truncated or oversized encoding.
func DecodeHeads(b []byte) (Heads, error) {
	if len(b) < 2 {
		return Heads{}, fmt.Errorf("%w: truncated heads", ErrMalformed)
	}
	n := int(binary.BigEndian.Uint16(b))
	rest := b[2:]
	if n > len(rest) {
		return Heads{}, fmt.Errorf("%w: truncated document", ErrMalformed)
	}
	h := Heads{Doc: string(rest[:n])}
	rest = rest[n:]
	if len(rest)%HashSize != 0 {
		return Heads{}, fmt.Errorf("%w: heads of %d bytes", ErrMalformed, len(rest))
	}
	if cnt := len(rest) / HashSize; cnt > 0 {
		if cnt > MaxHeads {
			return Heads{}, fmt.Errorf("%w: %d heads", ErrMalformed, cnt)
		}
		h.Heads = make([][HashSize]byte, cnt)
		for i := range h.Heads {
			copy(h.Heads[i][:], rest[i*HashSize:])
		}
	}
	if err := h.validate(); err != nil {
		return Heads{}, err
	}
	return h, nil
}

// MaxMembers bounds the entries of a Roles payload: the member list holds at
// most 1024 ops, so at most that many devices.
const MaxMembers = transport.MaxMemberOps

// MemberRole is one device in a Roles payload.
type MemberRole struct {
	// Peer is the device.
	Peer transport.PeerID
	// Role is 1 for a reader, 2 for a writer and 3 for an admin (the values of
	// package trust's Role).
	Role uint8
	// Suspended reports whether the device is suspended.
	Suspended bool
}

// flagSuspended is the only flag of a roles entry.
const flagSuspended = 1

// EncodeRoles serializes rs, the payload of a Roles envelope. Wire format:
// count u16 big endian, then for each entry len(peer) u8 | peer | role u8 |
// flags u8 (bit 0: suspended). It returns an error wrapping [ErrMalformed] if
// rs breaks the limits.
func EncodeRoles(rs []MemberRole) ([]byte, error) {
	if len(rs) > MaxMembers {
		return nil, fmt.Errorf("%w: %d members", ErrMalformed, len(rs))
	}
	b := binary.BigEndian.AppendUint16(nil, uint16(len(rs))) // #nosec G115 -- bounded by MaxMembers.
	for _, r := range rs {
		if !transport.ValidPeerID(r.Peer) || r.Role < 1 || r.Role > 3 {
			return nil, fmt.Errorf("%w: member entry", ErrMalformed)
		}
		var flags byte
		if r.Suspended {
			flags = flagSuspended
		}
		b = append(appendPeer(b, r.Peer), r.Role, flags)
	}
	return b, nil
}

// DecodeRoles parses an encoding of [EncodeRoles], strictly. It returns an
// error wrapping [ErrMalformed] for a truncated or oversized list, an invalid
// peer, an unknown role or flag, or trailing bytes.
func DecodeRoles(b []byte) ([]MemberRole, error) {
	r := reader{b: b}
	n := r.count(MaxMembers)
	var out []MemberRole
	for range n {
		m := MemberRole{Peer: r.peer(), Role: r.u8()}
		flags := r.u8()
		if r.err == nil && (m.Role < 1 || m.Role > 3 || flags&^flagSuspended != 0) {
			r.err = fmt.Errorf("%w: member entry", ErrMalformed)
		}
		if r.err != nil {
			return nil, r.err
		}
		m.Suspended = flags&flagSuspended != 0
		out = append(out, m)
	}
	if err := r.done(); err != nil {
		return nil, err
	}
	return out, nil
}

// Want is the payload of a WantAttest envelope: the document whose attestations are asked for.
// Wire format: len(doc) u16 big endian | doc, and nothing else (spec Annex A.1, kind 18).
type Want struct {
	// Doc is the document ID, 1 to [MaxWantDoc] bytes (spec §5.2).
	Doc string
}

// MaxWantDoc bounds Want.Doc, in bytes: a document ID (spec §5.2), as for package attestwant's MaxDoc.
const MaxWantDoc = transport.MaxDocumentIDBytes

// EncodeWant serializes w. It returns an error wrapping [ErrMalformed] if the document is empty or longer
// than [MaxWantDoc].
func EncodeWant(w Want) ([]byte, error) {
	if len(w.Doc) < 1 || len(w.Doc) > MaxWantDoc {
		return nil, fmt.Errorf("%w: want of a document of %d bytes", ErrMalformed, len(w.Doc))
	}
	return appendStr16(make([]byte, 0, 2+len(w.Doc)), w.Doc), nil
}

// DecodeWant parses an encoding of [EncodeWant], strictly: no byte may be left over. It returns an error wrapping
// [ErrMalformed] for a truncated or oversized encoding.
func DecodeWant(b []byte) (Want, error) {
	r := reader{b: b}
	doc := string(r.take(int(r.u16())))
	if err := r.done(); err != nil {
		return Want{}, err
	}
	if len(doc) < 1 || len(doc) > MaxWantDoc {
		return Want{}, fmt.Errorf("%w: want of a document of %d bytes", ErrMalformed, len(doc))
	}
	return Want{Doc: doc}, nil
}
