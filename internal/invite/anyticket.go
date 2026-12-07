package invite

import (
	"errors"

	p "github.com/oioio-space/inkwell/protocol/invite"
)

// AnyTicket is an invitation ticket of either version (spec §8.3): Pin, the SHA-256 of the host's ML-DSA-65 key, is
// set for a ticket v2, which goes with the lobby of hybrid lists (/inkwell/lobby/2.0.0), and nil for a ticket v1.
type AnyTicket struct {
	// Pin is the host's key pin of a ticket v2; nil for a ticket v1.
	Pin *[32]byte
	Ticket
}

// Text returns the invitation text of t: "inkwell2:" for a ticket v2, "inkwell1:" for a ticket v1.
func (t AnyTicket) Text() string {
	if t.Pin == nil {
		return t.Ticket.Text()
	}
	return p.TicketV2{Ticket: t.Ticket, HostKeySHA256: *t.Pin}.Text()
}

// TicketText is what carries an invitation text: a [Ticket] or an [AnyTicket].
type TicketText interface {
	Text() string
}

// ParseAnyText reads an invitation text of either version, by its prefix (spec §8.3), with the tolerances of
// [ParseText]. It does not check the expiry.
func ParseAnyText(s string) (AnyTicket, error) {
	t2, err := p.ParseTextV2(s)
	if err == nil {
		return AnyTicket{Ticket: t2.Ticket, Pin: &t2.HostKeySHA256}, nil
	}
	if !errors.Is(err, p.ErrOldTicket) {
		return AnyTicket{}, err
	}
	t1, err := p.ParseText(s)
	if err != nil {
		return AnyTicket{}, err
	}
	return AnyTicket{Ticket: t1}, nil
}

// anyOf is the ticket a Sealed message carried (spec §8.4.2).
func anyOf(s p.SealedTicket) AnyTicket { return AnyTicket{Ticket: s.Ticket, Pin: s.Pin} }
