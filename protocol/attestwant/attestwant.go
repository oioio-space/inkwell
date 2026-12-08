// SPDX-License-Identifier: MPL-2.0

// Package attestwant is the pure core of ATTEST_WANT, the request with which a receiver pulls the attestations of a
// document that the coverage of an uncovered change waits for (spec §6.2 « Réconciliation », §8.7 « Demande
// d'attestations », §9.4 step 3, §16.1; block NI2a).
//
// Until session 2.0 the want rides channel [Channel] of the multiplexer of the sync stream: the frame is the channel
// byte and the raw document identifier, with no length prefix (the str16 form belongs to the CONTROL frame of
// session 2.0). A peer without the channel ignores the frame and the requester's wait ends at its expiry (§1.4.2).
// The package does no I/O and reads no clock: a [Meter] takes the time it judges.
package attestwant

import (
	"errors"
	"fmt"
	"time"

	transport "github.com/oioio-space/inkwell/protocol"
)

const (
	// Channel is the channel of the multiplexer that carries ATTEST_WANT (spec §8.7), next to REPO 0x01, trust 0x02
	// and attestations 0x03.
	Channel = 0x04
	// MinDoc bounds the document identifier of a want from below, in bytes (spec §5.2).
	MinDoc = 1
	// MaxDoc bounds the document identifier of a want from above, in bytes (spec §5.2); the bridge's MaxWantDoc is
	// the same bound.
	MaxDoc = transport.MaxDocumentIDBytes
)

// ErrMalformed is wrapped by the errors of the decoders for a frame that is not valid: a document of 0 or more
// than [MaxDoc] bytes, a frame without a channel byte.
var ErrMalformed = errors.New("attestwant: malformed")

// Valid reports whether doc is a document identifier a want may name: 1 to [MaxDoc] bytes.
func Valid(doc string) bool { return len(doc) >= MinDoc && len(doc) <= MaxDoc }

// EncodeBody returns the body of the frame of channel [Channel] that asks for the attestations of doc: the raw
// identifier. It returns an error wrapping [ErrMalformed] if doc is not [Valid].
func EncodeBody(doc string) ([]byte, error) {
	if !Valid(doc) {
		return nil, fmt.Errorf("%w: document of %d bytes", ErrMalformed, len(doc))
	}
	return []byte(doc), nil
}

// DecodeBody returns the document that body, the content of a frame of channel [Channel], asks for. It returns an
// error wrapping [ErrMalformed] for a body of 0 or more than [MaxDoc] bytes.
func DecodeBody(body []byte) (string, error) {
	if !Valid(string(body)) {
		return "", fmt.Errorf("%w: document of %d bytes", ErrMalformed, len(body))
	}
	return string(body), nil
}

// Period is the period of the per-peer caps and of the repetition of a want (spec §6.2, §16.1).
const Period = transport.ReconcilePeriod

// Meter is the token bucket of one peer's wants (spec §16.1: « seaux à jetons »): it holds at most its capacity,
// starts full, regains its capacity per [Period], and one token pays for one want. It reads no clock; the caller says
// when. A Meter is not safe for concurrent use.
type Meter struct {
	tokens   float64
	capacity float64
	perNs    float64
	last     time.Time
}

// NewSentMeter returns the meter of the wants a node sends one peer: [transport.AttestWantSentPerPeriod] per [Period].
func NewSentMeter() *Meter { return newMeter(transport.AttestWantSentPerPeriod) }

// NewServedMeter returns the meter of the wants a node serves one peer: [transport.AttestWantServedPerPeriod] per
// [Period], twice what an honest peer sends, since the periods of two nodes are not aligned (spec §16.1).
func NewServedMeter() *Meter { return newMeter(transport.AttestWantServedPerPeriod) }

func newMeter(capacity int) *Meter {
	return &Meter{tokens: float64(capacity), capacity: float64(capacity), perNs: float64(capacity) / float64(Period)}
}

// Allow reports whether a want may go at now, and if so pays for it. A time before the last judged one counts as
// the last one.
func (m *Meter) Allow(now time.Time) bool {
	if !m.last.IsZero() && now.After(m.last) {
		m.tokens = min(m.capacity, m.tokens+m.perNs*float64(now.Sub(m.last)))
	}
	if m.last.IsZero() || now.After(m.last) {
		m.last = now
	}
	if m.tokens < 1 {
		return false
	}
	m.tokens--
	return true
}
