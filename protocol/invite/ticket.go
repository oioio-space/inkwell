// SPDX-License-Identifier: MPL-2.0

// Package invite encodes invitation tickets and lobby request/reply messages.
// It performs no network I/O and grants no authority without membership validation.
package invite

import (
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	transport "github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/trust"
)

const (
	// TicketTTL is how long a ticket can be redeemed.
	TicketTTL = transport.TicketLifetime
	// MaxTextLen bounds the invitation text, in bytes.
	MaxTextLen = transport.MaxTicketCharacters

	textPrefix      = "inkwell1:"
	textPrefixV2    = "inkwell2:"
	ticketVersion   = 1
	ticketVersionV2 = 2
	flagPerson      = 1 << 0
	maxAddrs        = 16
	maxAddrLen      = 255
	peerSegment     = "/p2p/"
)

var (
	// ErrMalformed marks a ticket, invitation text or lobby message that is not
	// valid.
	ErrMalformed = errors.New("invite: malformed")
	// ErrOldTicket marks an invitation text of version 1 read where version 2 is required (§8.3): the person is told
	// to ask for a new invitation, there is no fallback to a lobby without a pin. It comes wrapped in [ErrMalformed].
	ErrOldTicket = errors.New("invite: invitation of an earlier version")
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// Ticket is the right to join one project once, until Expires.
type Ticket struct {
	// Expires is the end of the ticket's validity, to the second.
	Expires time.Time
	// Person, if not nil, makes the newcomer another device of that person
	// instead of a new person.
	Person *trust.Hash
	// Host is the identity of the device to connect to.
	Host transport.PeerID
	// Addrs are addresses of the host, each ending with /p2p/<Host>.
	Addrs []string
	// Project is the project the ticket is for.
	Project trust.ProjectID
	// Secret proves the holder was given the ticket.
	Secret [16]byte
	// Role is what the newcomer will be allowed to do.
	Role trust.Role
}

// Expired reports whether the ticket is no longer valid at now.
func (t Ticket) Expired(now time.Time) bool { return !now.Before(t.Expires) }

// Text returns the invitation text of the ticket: "inkwell1:" and the base32
// of its encoding, at most [MaxTextLen] bytes. The addresses that do not fit
// (the last ones) or do not end with /p2p/<Host> are left out. Host must be a
// valid [transport.PeerID].
func (t Ticket) Text() string { return t.text(textPrefix, nil) }

// text is [Ticket.Text] under prefix: of version 1 when pin is nil, else of version 2 with the host's key pin.
func (t Ticket) text(prefix string, pin *[32]byte) string {
	raw := t.encode(nil, pin)
	suffix := peerSegment + string(t.Host)
	var keep []string
	room := (MaxTextLen-len(prefix))*5/8 - len(raw) - 1 // the largest encoding whose base32 fits, less the count byte
	for _, a := range t.Addrs {
		short, ok := strings.CutSuffix(a, suffix)
		if !ok || short == "" || len(short) > maxAddrLen || len(keep) == maxAddrs || room < 1+len(short) {
			continue
		}
		room -= 1 + len(short)
		keep = append(keep, short)
	}
	raw = append(raw, byte(len(keep))) // #nosec G115 -- at most maxAddrs (16).
	for _, a := range keep {
		raw = append(raw, byte(len(a))) // #nosec G115 -- at most maxAddrLen (255), checked above.
		raw = append(raw, a...)
	}
	return prefix + b32.EncodeToString(raw)
}

// encode appends the encoding of every field but the addresses: of version 1 when pin is nil, else of version 2,
// whose pin follows the host.
func (t Ticket) encode(b []byte, pin *[32]byte) []byte {
	var flags byte
	if t.Person != nil {
		flags |= flagPerson
	}
	version := byte(ticketVersion)
	if pin != nil {
		version = ticketVersionV2
	}
	b = append(b, version, flags, byte(t.Role))
	b = append(b, t.Project[:]...)
	if t.Person != nil {
		b = append(b, t.Person[:]...)
	}
	b = append(b, t.Secret[:]...)
	b = binary.BigEndian.AppendUint64(b, uint64(max(t.Expires.Unix(), 0))) // #nosec G115 -- clamped at 0.
	b = append(b, byte(len(t.Host)))                                       // #nosec G115 -- a valid PeerID (Text's contract) is about 52 bytes.
	b = append(b, t.Host...)
	if pin != nil {
		b = append(b, pin[:]...)
	}
	return b
}

// ParseText decodes an invitation text made by [Ticket.Text]. It tolerates
// what copying does to the text (case, spaces, line breaks) and refuses
// anything else: it does not check the expiry, see [Ticket.Expired].
func ParseText(s string) (Ticket, error) {
	raw, err := unwrapText(s, textPrefix)
	if err != nil {
		return Ticket{}, err
	}
	t, _, err := decodeTicket(raw, ticketVersion)
	return t, err
}

// TicketV2 is a ticket of version 2 (§8.3), which goes with /inkwell/lobby/2.0.0 (§8.9): a [Ticket] and the pin of its
// host's ML-DSA-65 key. The device that joins gives the pin as the host's expected key to the link proof of every
// connection it opens to the host (§8.8.3, rule 3), so its request, secret and key reach the pin's holder only.
type TicketV2 struct {
	Ticket
	// HostKeySHA256 is the SHA-256 of the host's ML-DSA-65 public key, the one it proves on every link; never all
	// zero.
	HostKeySHA256 [32]byte
}

// Text returns the invitation text of the ticket: "inkwell2:" and the base32 of its encoding, at most [MaxTextLen]
// bytes, with the addresses kept as [Ticket.Text] keeps them.
func (t TicketV2) Text() string { return t.text(textPrefixV2, &t.HostKeySHA256) }

// ParseTextV2 decodes an invitation text made by [TicketV2.Text], with the tolerances of [ParseText]. A text of
// version 1 is refused with [ErrOldTicket]; it does not check the expiry, see [Ticket.Expired].
func ParseTextV2(s string) (TicketV2, error) {
	raw, err := unwrapText(s, textPrefixV2)
	if err != nil {
		return TicketV2{}, err
	}
	t, pin, err := decodeTicket(raw, ticketVersionV2)
	if err != nil {
		return TicketV2{}, err
	}
	return TicketV2{Ticket: t, HostKeySHA256: pin}, nil
}

// unwrapText removes what copying does to an invitation text (spaces, line breaks), checks its length and its prefix
// (in any case) and returns its base32-decoded bytes.
func unwrapText(s, prefix string) ([]byte, error) {
	if len(s) > 2*MaxTextLen {
		return nil, fmt.Errorf("%w: text too long", ErrMalformed)
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
	if len(s) > MaxTextLen {
		return nil, fmt.Errorf("%w: text too long", ErrMalformed)
	}
	body, ok := cutPrefixFold(s, prefix)
	if !ok {
		if _, old := cutPrefixFold(s, textPrefix); old {
			return nil, fmt.Errorf("%w: %w", ErrMalformed, ErrOldTicket)
		}
		return nil, fmt.Errorf("%w: not an invitation", ErrMalformed)
	}
	raw, err := b32.DecodeString(strings.ToUpper(body))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMalformed, err) //nolint:errorlint // the cause is not API.
	}
	return raw, nil
}

// cutPrefixFold is [strings.CutPrefix] under Unicode case folding.
func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) < len(prefix) || !strings.EqualFold(s[:len(prefix)], prefix) {
		return s, false
	}
	return s[len(prefix):], true
}

// decodeTicket is the inverse of the encoding of [Ticket.Text] (version 1) and [TicketV2.Text] (version 2, whose pin
// it returns).
func decodeTicket(raw []byte, version byte) (Ticket, [32]byte, error) {
	r := &reader{b: raw}
	var t Ticket
	var pin [32]byte
	if v := r.u8(); v != version {
		return Ticket{}, pin, fmt.Errorf("%w: version %d", ErrMalformed, v)
	}
	flags := r.u8()
	t.Role = trust.Role(r.u8())
	copy(t.Project[:], r.take(len(t.Project)))
	if flags&^flagPerson != 0 {
		return Ticket{}, pin, fmt.Errorf("%w: unknown flags", ErrMalformed)
	}
	if flags&flagPerson != 0 {
		var p trust.Hash
		copy(p[:], r.take(len(p)))
		t.Person = &p
	}
	copy(t.Secret[:], r.take(len(t.Secret)))
	exp := r.u64()
	t.Host = transport.PeerID(r.take(int(r.u8())))
	if version == ticketVersionV2 {
		copy(pin[:], r.take(len(pin)))
	}
	n := int(r.u8())
	if r.err != nil {
		return Ticket{}, pin, r.err
	}
	if exp > 1<<62 {
		return Ticket{}, pin, fmt.Errorf("%w: expiry out of range", ErrMalformed)
	}
	t.Expires = time.Unix(int64(exp), 0).UTC() // #nosec G115 -- bounded above.
	if !t.Role.Valid() {
		return Ticket{}, pin, fmt.Errorf("%w: role", ErrMalformed)
	}
	if t.Secret == [16]byte{} {
		return Ticket{}, pin, fmt.Errorf("%w: empty secret", ErrMalformed)
	}
	if version == ticketVersionV2 && pin == [32]byte{} {
		return Ticket{}, pin, fmt.Errorf("%w: empty host key pin", ErrMalformed)
	}
	if !transport.ValidPeerID(t.Host) || strings.Contains(string(t.Host), "/") {
		return Ticket{}, pin, fmt.Errorf("%w: host", ErrMalformed)
	}
	if n > maxAddrs {
		return Ticket{}, pin, fmt.Errorf("%w: %d addresses", ErrMalformed, n)
	}
	for range n {
		a := string(r.take(int(r.u8())))
		if r.err != nil {
			return Ticket{}, pin, r.err
		}
		if !validAddr(a) {
			return Ticket{}, pin, fmt.Errorf("%w: address", ErrMalformed)
		}
		t.Addrs = append(t.Addrs, a+peerSegment+string(t.Host))
	}
	if r.err != nil || len(r.b) != 0 {
		return Ticket{}, pin, fmt.Errorf("%w: length", ErrMalformed)
	}
	return t, pin, nil
}

// validAddr reports whether a is printable ASCII starting with "/", the form
// the transport accepts to dial.
func validAddr(a string) bool {
	if a == "" || a[0] != '/' {
		return false
	}
	return !slices.ContainsFunc([]byte(a), func(c byte) bool { return c <= ' ' || c > '~' })
}
