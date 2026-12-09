// SPDX-License-Identifier: MPL-2.0

package invite

import (
	"encoding/binary"
	"fmt"
	"unicode/utf8"

	transport "github.com/oioio-space/inkwell/protocol"

	"github.com/oioio-space/inkwell/protocol/trust"
)

// Limits of the lobby protocol, which runs one request and one reply on a
// stream (see p2p.Node.HandleLobby).
const (
	// MaxRequest bounds an encoded [Request]; every request is far smaller.
	MaxRequest = transport.MaxLobbyRequest
	// MaxReply bounds an encoded [Reply] of one object, a Hello or a Refused: a kind byte and three strings of at most
	// maxFieldLen bytes (machine, title, name). A Welcome has its own bound (§8.9.1, MaxWelcomeV2Bytes).
	MaxReply = 1 + 3*(1+maxFieldLen)

	// maxFieldLen bounds the strings of a message (a one-byte length).
	maxFieldLen = 255
	// maxWelcomeOps bounds the ops of a Welcome: a member list holds at most
	// 1024 ops.
	maxWelcomeOps = transport.MaxMemberOps
)

// RequestKind says what a [Request] asks for.
type RequestKind byte

// The requests a stranger can make of a host.
const (
	// KindHello asks who the host is. Served only while it is visible.
	KindHello RequestKind = iota + 1
	// KindAsk asks the host's people to let the stranger join. Served only
	// while the host is visible.
	KindAsk
	// KindRedeem presents the secret of a ticket.
	KindRedeem
)

// Request is a message from a would-be member to a host.
type Request struct {
	// Name is how the stranger wants to be called; Ask and Redeem.
	Name string
	// Project and Secret identify the ticket; Redeem.
	Project trust.ProjectID
	Secret  [16]byte
	// Kind says what is asked.
	Kind RequestKind
}

// Encode returns the wire form of r.
func (r Request) Encode() []byte {
	b := []byte{byte(r.Kind)}
	switch r.Kind {
	case KindAsk:
		b = appendStr(b, r.Name)
	case KindRedeem:
		b = append(b, r.Project[:]...)
		b = append(b, r.Secret[:]...)
		b = appendStr(b, r.Name)
	}
	return b
}

// readRequest reads the fields of a request that precede its key (§8.2, §8.9.1); r keeps any overrun.
func readRequest(r *reader) (Request, error) {
	req := Request{Kind: RequestKind(r.u8())}
	switch req.Kind {
	case KindHello:
	case KindAsk:
		req.Name = r.str()
	case KindRedeem:
		copy(req.Project[:], r.take(len(req.Project)))
		copy(req.Secret[:], r.take(len(req.Secret)))
		req.Name = r.str()
	default:
		return Request{}, fmt.Errorf("%w: request kind %d", ErrMalformed, req.Kind)
	}
	return req, nil
}

// ReplyKind says what a [Reply] is.
type ReplyKind byte

// The replies of a host.
const (
	// ReplyHello tells who the host is.
	ReplyHello ReplyKind = iota + 1
	// ReplyWelcome admits the requester and gives it the project.
	ReplyWelcome
	// ReplyRefused says no, for one [Reason].
	ReplyRefused
)

// Reason tells why a request was refused. It is deliberately coarse: a ticket
// that is wrong, used, expired or for another project is always [ReasonInvalid].
type Reason byte

// The reasons of a [ReplyRefused], the registry of §20.7.
const (
	// ReasonInvalid: the ticket cannot be used.
	ReasonInvalid Reason = iota + 1
	// ReasonDeclined: a person of the project said no. Only a person's refusal says it (§8.2.2, IV-4).
	ReasonDeclined
	// ReasonBusy: too many requests are waiting.
	ReasonBusy
	// ReasonFailed: the host could not admit the requester.
	ReasonFailed
	// reasonReserved is the value 5 (once TooLarge): never assigned again, refused at decoding like any unassigned value.
	reasonReserved
	// ReasonNoAnswer says nobody decided: the Ask ended by T_ask or by the end of the window « visible » (§8.2.2, IV-4).
	ReasonNoAnswer
)

// Reply is a message from a host to a would-be member.
type Reply struct {
	// Machine, Title and Name describe the host; Hello. Name is the one its person chose, empty when none. They
	// come from another machine: show them through [CleanName] (§8.9.1).
	Machine string
	Title   string
	Name    string
	// Kind says what the reply is.
	Kind ReplyKind
	// Reason is set for Refused.
	Reason Reason
}

// Encode returns the wire form of r.
func (r Reply) Encode() []byte {
	b := []byte{byte(r.Kind)}
	switch r.Kind {
	case ReplyHello:
		b = appendStr(b, r.Machine)
		b = appendStr(b, r.Title)
		b = appendStr(b, r.Name)
	case ReplyRefused:
		b = append(b, byte(r.Reason))
	}
	return b
}

// DecodeReply parses a Hello or a Refused received from another machine. It is strict: the kind, the reason and the
// strings must be valid, and the whole input must be consumed. A Welcome is a stream of its own (ReadWelcomeV2).
func DecodeReply(b []byte) (Reply, error) {
	if len(b) > MaxReply {
		return Reply{}, fmt.Errorf("%w: reply too long", ErrMalformed)
	}
	r := &reader{b: b}
	rep := Reply{Kind: ReplyKind(r.u8())}
	switch rep.Kind {
	case ReplyHello:
		rep.Machine = r.str()
		rep.Title = r.str()
		rep.Name = r.str()
	case ReplyRefused:
		rep.Reason = Reason(r.u8())
		if rep.Reason < ReasonInvalid || rep.Reason > ReasonNoAnswer || rep.Reason == reasonReserved {
			return Reply{}, fmt.Errorf("%w: reason %d", ErrMalformed, rep.Reason)
		}
	default:
		return Reply{}, fmt.Errorf("%w: reply kind %d", ErrMalformed, rep.Kind)
	}
	if err := r.done(); err != nil {
		return Reply{}, err
	}
	return rep, nil
}

// appendStr appends s with a one-byte length, cut to maxFieldLen bytes at a
// rune boundary.
func appendStr(b []byte, s string) []byte {
	if len(s) > maxFieldLen {
		s = s[:maxFieldLen]
		for len(s) > 0 && !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
	}
	b = append(b, byte(len(s))) // #nosec G115 -- cut to maxFieldLen (255) above.
	return append(b, s...)
}

// reader reads big-endian fields and remembers the first overrun.
type reader struct {
	err error
	b   []byte
}

func (r *reader) take(n int) []byte {
	if r.err != nil || n > len(r.b) {
		if r.err == nil {
			r.err = fmt.Errorf("%w: truncated", ErrMalformed)
		}
		return make([]byte, min(n, 8)) // callers read at most a few bytes of a failed take
	}
	out := r.b[:n:n]
	r.b = r.b[n:]
	return out
}

func (r *reader) u8() byte { return r.take(1)[0] }

func (r *reader) u16() int { return int(binary.BigEndian.Uint16(r.take(2))) }

func (r *reader) u64() uint64 { return binary.BigEndian.Uint64(r.take(8)) }

// str reads a string with a one-byte length that must be valid UTF-8.
func (r *reader) str() string {
	s := r.take(int(r.u8()))
	if r.err == nil && !utf8.Valid(s) {
		r.err = fmt.Errorf("%w: not UTF-8", ErrMalformed)
	}
	return string(s)
}

// done returns the first error of the reader, or one if bytes are left.
func (r *reader) done() error {
	if r.err != nil {
		return r.err
	}
	if len(r.b) != 0 {
		return fmt.Errorf("%w: %d trailing bytes", ErrMalformed, len(r.b))
	}
	return nil
}
