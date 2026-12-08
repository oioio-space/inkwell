// SPDX-License-Identifier: MPL-2.0

package conformance

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	transport "github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/attestwant"
	"github.com/oioio-space/inkwell/protocol/bridge"
)

func init() {
	decoderTable["attest_want_carrier"] = decoderSpec{check: (*referenceCase).attestWantCarrier}
	decoderTable["attest_want_limits"] = decoderSpec{check: (*referenceCase).attestWantLimits}
	decoderTable["bridge_want_attest"] = decoderSpec{hasInput: true, check: (*referenceCase).bridgeWantAttest}
}

// attestWantCarrier checks one frame of the multiplexer for ATTEST_WANT (spec §8.7 « Demande d'attestations », §1.4.2):
// accept (the channel and the raw document), reject (no channel byte, a body of 0 or more than 64 bytes) or ignore (a
// channel the receiver did not ask for, dropped and never sanctioned).
func (c *referenceCase) attestWantCarrier() error {
	var in struct {
		Channels []byte `json:"channels"`
	}
	if err := c.vector.Decode("context", &in); err != nil {
		return fmt.Errorf("context: %w", err)
	}
	// The carrier: a channel byte, then the raw document. A frame of a channel the receiver did not ask for is
	// dropped, never refused nor sanctioned; one of the channel with a bad body, or without a channel byte, is refused.
	if len(c.input) == 0 {
		c.err = fmt.Errorf("%w: no channel byte", attestwant.ErrMalformed)
		return nil // verify judges the reject
	}
	if c.input[0] != attestwant.Channel || !slices.Contains(in.Channels, c.input[0]) {
		if c.vector.Verdict != "ignore" {
			return fmt.Errorf("verdict ignore, want %s", c.vector.Verdict)
		}
		c.verdictChecked = true
		return c.matchExpect(map[string]any{"dropped": "unknown channel"})
	}
	doc, err := attestwant.DecodeBody(c.input[1:])
	if c.err = err; err != nil {
		return nil // verify judges the reject
	}
	return c.matchExpect(map[string]any{"channel": attestwant.Channel, "doc": doc})
}

// bridgeWantAttest checks a WantAttest envelope (spec Annex A.1, kind 18, webview to Go): the peer to ask and the
// document, which re-encode to the same bytes.
func (c *referenceCase) bridgeWantAttest() error {
	c.roundTrip = true
	e, err := bridge.Decode(c.input)
	if err == nil && e.Kind != bridge.WantAttest {
		err = fmt.Errorf("kind %v, want WantAttest", e.Kind)
	}
	var w bridge.Want
	if err == nil {
		w, err = bridge.DecodeWant(e.Payload)
	}
	if c.err = err; err != nil {
		return nil
	}
	c.encoded, c.err = bridge.Encode(e)
	return c.matchExpect(map[string]any{"peer": string(e.Peer), "doc": w.Doc})
}

type awEvent struct {
	Op    string          `json:"op"`
	AtMs  int64           `json:"at_ms"`
	N     int             `json:"n"`
	Doc   string          `json:"doc"`
	Want  json.RawMessage `json:"expect"`
	index int
}

// attestWantLimits runs a script of one peer's wants (spec §6.2, §9.4 step 3, §16.1 ATTEST_WANT and noted refusals
// rows, rule H): the limits the script states must be the reference's, the burst events are judged by the meters of
// package attestwant and the events of a waiting message by the schedule below.
func (c *referenceCase) attestWantLimits() error {
	var raw struct {
		SentCap   *int64 `json:"sent_cap"`
		ServedCap *int64 `json:"served_cap"`
		PeriodMs  *int64 `json:"period_ms"`
		HoldMs    *int64 `json:"hold_ms"`
		HistoryMs *int64 `json:"history_ms"`
	}
	if err := c.vector.Decode("context", &raw); err != nil {
		return fmt.Errorf("context: %w", err)
	}
	if raw.SentCap == nil || raw.ServedCap == nil || raw.PeriodMs == nil || raw.HoldMs == nil || raw.HistoryMs == nil {
		return errors.New("context: sent_cap, served_cap, period_ms, hold_ms and history_ms are required")
	}
	if *raw.SentCap != transport.AttestWantSentPerPeriod || *raw.ServedCap != transport.AttestWantServedPerPeriod ||
		ms(*raw.PeriodMs) != attestwant.Period || ms(*raw.HoldMs) != transport.AttestWantTimeout ||
		ms(*raw.HistoryMs) != transport.HistoryRequestInterval {
		return fmt.Errorf("context: limits %d, %d, %d ms, %d ms, %d ms; the reference's are %d, %d, %v, %v, %v",
			*raw.SentCap, *raw.ServedCap, *raw.PeriodMs, *raw.HoldMs, *raw.HistoryMs, transport.AttestWantSentPerPeriod,
			transport.AttestWantServedPerPeriod, attestwant.Period, transport.AttestWantTimeout, transport.HistoryRequestInterval)
	}
	var events []awEvent
	if err := c.vector.Decode("events", &events); err != nil {
		return fmt.Errorf("events: %w", err)
	}
	if len(events) == 0 {
		return errors.New("no events")
	}
	var (
		epoch  = time.Unix(0, 0)
		sent   = attestwant.NewSentMeter()
		served = attestwant.NewServedMeter()
		sched  = newAwSchedule()
	)
	for i, e := range events {
		var got any
		at := epoch.Add(ms(e.AtMs))
		switch e.Op {
		case "want_out":
			k := burst(sent, at, e.N)
			got = map[string]any{"sent": k, "deferred": e.N - k}
		case "want_in":
			k := burst(served, at, e.N)
			got = map[string]any{"served": k, "ignored": e.N - k}
		case "hold":
			got = append(sched.advance(e.AtMs), sched.hold(e.Doc, e.AtMs)...)
		case "tick":
			got = sched.advance(e.AtMs)
		case "history_answer":
			sched.advance(e.AtMs)
			sched.answer(e.Doc)
			got = []string{}
		default:
			return fmt.Errorf("event %d: unknown op %q", i, e.Op)
		}
		if err := awMatch(i, e, got); err != nil {
			return err
		}
	}
	return c.verdictIs(true) // a script is always accepted
}

// burst asks the meter n times at the same instant and returns how many were granted.
func burst(m *attestwant.Meter, at time.Time, n int) int {
	granted := 0
	for range n {
		if m.Allow(at) {
			granted++
		}
	}
	return granted
}

// awMatch compares what an event produced with what the vector expects of it, as JSON.
func awMatch(i int, e awEvent, got any) error {
	have, err := json.Marshal(got)
	if err != nil {
		return err
	}
	var a, b any
	if err := json.Unmarshal(have, &a); err != nil {
		return err
	}
	if err := json.Unmarshal(e.Want, &b); err != nil {
		return fmt.Errorf("event %d: expect: %w", i, err)
	}
	if !jsonEqual(a, b) {
		return fmt.Errorf("event %d (%s at %d ms): got %s, want %s", i, e.Op, e.AtMs, have, e.Want)
	}
	return nil
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a) // keys of a map are sorted: equal values give equal bytes
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// awSchedule is the reference of the wait of an uncovered message (spec §9.4 step 3, §6.2, rule H): a want at the
// hold and every period, the refusal at the hold's deadline, noted until the peer answers, and a history-request at
// the refusal then every 60 s, at most one per document in 60 s.
type awSchedule struct {
	waits   []awWait
	noted   map[string]bool  // a refusal noted, until the answer
	lastReq map[string]int64 // when the last history-request of the document went
	nextReq map[string]int64 // when the next one is due while the refusal is noted
}

type awWait struct {
	doc        string
	born, next int64 // the next want is due at next
}

func newAwSchedule() *awSchedule {
	return &awSchedule{noted: map[string]bool{}, lastReq: map[string]int64{}, nextReq: map[string]int64{}}
}

// hold starts the wait of a message of doc at at (ms): a want goes at once.
func (s *awSchedule) hold(doc string, at int64) []string {
	s.waits = append(s.waits, awWait{doc: doc, born: at, next: at + attestwant.Period.Milliseconds()})
	return []string{"want"}
}

// answer ends the noted refusal of doc: the peer answered with a page.
func (s *awSchedule) answer(doc string) {
	delete(s.noted, doc)
	delete(s.nextReq, doc)
}

// advance runs everything due up to to (ms), earliest first, and lists it.
func (s *awSchedule) advance(to int64) []string {
	period, hold, history := attestwant.Period.Milliseconds(), transport.AttestWantTimeout.Milliseconds(), transport.HistoryRequestInterval.Milliseconds()
	got := []string{}
	for {
		var (
			kind string
			at   = to + 1
			idx  int
			doc  string
		)
		for i, w := range s.waits {
			if t := w.born + hold; t <= to && t < at {
				kind, at, idx = "expire", t, i
			}
			if w.next < w.born+hold && w.next <= to && w.next < at {
				kind, at, idx = "want", w.next, i
			}
		}
		for _, d := range slices.Sorted(maps.Keys(s.nextReq)) {
			if t := s.nextReq[d]; s.noted[d] && t <= to && t < at {
				kind, at, doc = "history_request", t, d
			}
		}
		switch kind {
		case "":
			return got
		case "want":
			s.waits[idx].next += period
			got = append(got, "want")
		case "expire":
			d := s.waits[idx].doc
			s.waits = slices.Delete(s.waits, idx, idx+1)
			s.noted[d] = true
			got = append(got, "expire")
			if last, ok := s.lastReq[d]; !ok || at-last >= history {
				s.lastReq[d], s.nextReq[d] = at, at+history
				got = append(got, "history_request")
			} else {
				s.nextReq[d] = last + history
			}
		case "history_request":
			s.lastReq[doc], s.nextReq[doc] = at, at+history
			got = append(got, "history_request")
		}
	}
}
