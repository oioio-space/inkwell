// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"testing"
)

// The reference executor of attestwant.json (block NI2a): a pure automaton written from the text of the spec (§6.2
// « Réconciliation », §8.7 carrier, §9.4 step 3, §16.1, rule H), independent of the generator and of any implementation.
// The rates are meters of tokens (burst = cap, refill = cap per 15 s), which is the spec's own choice of mechanism
// (« seaux à jetons », golang.org/x/time/rate); the vectors probe only points where a fixed 15 s window gives the same
// verdict.

type awVector struct {
	ID      string          `json:"id"`
	Decoder string          `json:"decoder"`
	Verdict string          `json:"verdict"`
	Input   string          `json:"input_hex"`
	Context json.RawMessage `json:"context"`
	Expect  map[string]any  `json:"expect"`
	Events  []awEvent       `json:"events"`
}

type awEvent struct {
	Op     string          `json:"op"`
	At     int             `json:"at_ms"`
	N      int             `json:"n"`
	Doc    string          `json:"doc"`
	Expect json.RawMessage `json:"expect"`
}

// awCarrierVerdict decodes a mux frame as the receiver of channels does: no channel byte or a body outside 1 to 64
// bytes is refused, a channel the receiver did not ask for is dropped without a sanction.
func awCarrierVerdict(in []byte, channels []int) (verdict string, got map[string]any) {
	if len(in) == 0 {
		return "reject", nil
	}
	if !slices.Contains(channels, int(in[0])) {
		return "ignore", map[string]any{"dropped": "unknown channel"}
	}
	body := in[1:]
	if len(body) < 1 || len(body) > 64 {
		return "reject", nil
	}
	return "accept", map[string]any{"channel": float64(in[0]), "doc": string(body)}
}

// awBridgeVerdict reads a WantAttest envelope (Annex A.1, kind 18): version 1, kind 18, peer str8 (1 to 64 bytes), then
// doc str16 (1 to 64 bytes) and nothing else.
func awBridgeVerdict(in []byte) (string, map[string]any) {
	if len(in) < 3 || in[0] != 1 || in[1] != 18 {
		return "reject", nil
	}
	n := int(in[2])
	if n < 1 || n > 64 || len(in) < 3+n+2 {
		return "reject", nil
	}
	peer, rest := string(in[3:3+n]), in[3+n:]
	dl := int(rest[0])<<8 | int(rest[1])
	if dl < 1 || dl > 64 || len(rest) != 2+dl {
		return "reject", nil
	}
	return "accept", map[string]any{"peer": peer, "doc": string(rest[2:])}
}

type awMeter struct {
	tokens, rate, cap float64
	last              int
}

func newAwMeter(capacity, periodMs int) *awMeter {
	return &awMeter{tokens: float64(capacity), rate: float64(capacity) / float64(periodMs), cap: float64(capacity)}
}

// take asks for n at time at and returns how many are granted.
func (m *awMeter) take(at, n int) int {
	m.tokens = math.Min(m.cap, m.tokens+m.rate*float64(at-m.last))
	m.last = at
	k := min(n, int(math.Floor(m.tokens)))
	m.tokens -= float64(k)
	return k
}

type awNode struct {
	ctx struct {
		SentCap, ServedCap, PeriodMs, HoldMs, HistoryMs int
	}
	out, in *awMeter
	clock   int
	holds   []awWait
	noted   map[string]bool // a refusal noted, until the answer
	lastReq map[string]int
	nextReq map[string]int // when a deferred history-request is due
}

type awWait struct {
	doc        string
	born, next int // the next want is due at `next`
}

// advance runs everything due up to `to`, earliest first, and lists it as the vectors do.
func (n *awNode) advance(to int) []string {
	got := []string{}
	for {
		best, kind, at := -1, "", math.MaxInt
		for i, h := range n.holds {
			if h.born+n.ctx.HoldMs <= to && h.born+n.ctx.HoldMs < at {
				best, kind, at = i, "expire", h.born+n.ctx.HoldMs
			}
			if h.next < h.born+n.ctx.HoldMs && h.next <= to && h.next < at {
				best, kind, at = i, "want", h.next
			}
		}
		for doc, due := range n.nextReq {
			if n.noted[doc] && due <= to && due < at {
				best, kind, at = -2, "history_request:"+doc, due
			}
		}
		if kind == "" {
			break
		}
		switch kind {
		case "want":
			n.holds[best].next += n.ctx.PeriodMs
			got = append(got, "want")
		case "expire":
			doc := n.holds[best].doc
			n.holds = slices.Delete(n.holds, best, best+1)
			n.noted[doc] = true
			got = append(got, "expire")
			if last, ok := n.lastReq[doc]; !ok || at-last >= n.ctx.HistoryMs {
				n.lastReq[doc], n.nextReq[doc] = at, at+n.ctx.HistoryMs
				got = append(got, "history_request")
			} else {
				n.nextReq[doc] = last + n.ctx.HistoryMs
			}
		default:
			doc := kind[len("history_request:"):]
			n.lastReq[doc], n.nextReq[doc] = at, at+n.ctx.HistoryMs
			got = append(got, "history_request")
		}
	}
	n.clock = to
	return got
}

func awRunScript(v awVector) error {
	n := &awNode{noted: map[string]bool{}, lastReq: map[string]int{}, nextReq: map[string]int{}}
	if err := json.Unmarshal(v.Context, &struct {
		S *int `json:"sent_cap"`
		V *int `json:"served_cap"`
		P *int `json:"period_ms"`
		H *int `json:"hold_ms"`
		R *int `json:"history_ms"`
	}{&n.ctx.SentCap, &n.ctx.ServedCap, &n.ctx.PeriodMs, &n.ctx.HoldMs, &n.ctx.HistoryMs}); err != nil {
		return err
	}
	n.out, n.in = newAwMeter(n.ctx.SentCap, n.ctx.PeriodMs), newAwMeter(n.ctx.ServedCap, n.ctx.PeriodMs)
	for i, e := range v.Events {
		var want any
		if err := json.Unmarshal(e.Expect, &want); err != nil {
			return err
		}
		var got any
		switch e.Op {
		case "want_out":
			k := n.out.take(e.At, e.N)
			got = map[string]any{"sent": float64(k), "deferred": float64(e.N - k)}
		case "want_in":
			k := n.in.take(e.At, e.N)
			got = map[string]any{"served": float64(k), "ignored": float64(e.N - k)}
		case "hold":
			pre := n.advance(e.At)
			n.holds = append(n.holds, awWait{doc: e.Doc, born: e.At, next: e.At + n.ctx.PeriodMs})
			got = append(append([]any{}, toAny(pre)...), "want")
		case "tick":
			got = toAny(n.advance(e.At))
		case "history_answer":
			n.advance(e.At)
			delete(n.noted, e.Doc)
			delete(n.nextReq, e.Doc)
			got = []any{}
		default:
			return fmt.Errorf("event %d: unknown op %q", i, e.Op)
		}
		if !reflect.DeepEqual(got, want) {
			return fmt.Errorf("event %d (%s at %d ms): got %v, want %v", i, e.Op, e.At, got, want)
		}
	}
	return nil
}

func toAny(s []string) []any {
	out := make([]any, len(s))
	for i, x := range s {
		out[i] = x
	}
	return out
}

// Spec §6.2, §8.7, §9.4 step 3, §16.1 (ATTEST_WANT row), rule H: every vector of attestwant.json meets the reference.
func TestAttestWantVectors(t *testing.T) {
	raw, err := os.ReadFile("../../vectors/attestwant.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []awVector `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Vectors) == 0 {
		t.Fatal("no vector")
	}
	for _, v := range file.Vectors {
		t.Run(v.ID, func(t *testing.T) {
			switch v.Decoder {
			case "attest_want_carrier":
				var ctx struct {
					Channels []int `json:"channels"`
				}
				if err := json.Unmarshal(v.Context, &ctx); err != nil {
					t.Fatal(err)
				}
				in, err := hex.DecodeString(v.Input)
				if err != nil {
					t.Fatal(err)
				}
				verdict, got := awCarrierVerdict(in, ctx.Channels)
				if verdict != v.Verdict {
					t.Fatalf("verdict = %s, want %s", verdict, v.Verdict)
				}
				if v.Expect != nil && !reflect.DeepEqual(got, v.Expect) {
					t.Fatalf("expect = %v, want %v", got, v.Expect)
				}
			case "bridge_want_attest":
				in, err := hex.DecodeString(v.Input)
				if err != nil {
					t.Fatal(err)
				}
				verdict, got := awBridgeVerdict(in)
				if verdict != v.Verdict {
					t.Fatalf("verdict = %s, want %s", verdict, v.Verdict)
				}
				if v.Expect != nil && !reflect.DeepEqual(got, v.Expect) {
					t.Fatalf("expect = %v, want %v", got, v.Expect)
				}
			case "attest_want_limits":
				if err := awRunScript(v); err != nil {
					t.Fatal(err)
				}
			default:
				t.Fatalf("unknown decoder %q", v.Decoder)
			}
		})
	}
}
