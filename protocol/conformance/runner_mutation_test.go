// SPDX-License-Identifier: MPL-2.0

package conformance

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"
)

// The runners of the corpus (invite, lobby 2.0.0, sync ack, direct upgrade, admission, inbound, supersede, bridge
// links, trust lists) are the conformance suite's own judgement: a runner that lets a mismatch go makes every wrong
// implementation pass. Each test below feeds the shipped runners a corpus vector that is wrong in one place, and
// requires the runner to say so (block P3's method, gates/P3/SIMPLIFY.md « mutation protocol/conformance »).

// allVectors returns every embedded vector the suite enforces at this step, once: a vector of a later step is not
// held to the runner yet.
var allVectors = sync.OnceValue(func() []Vector {
	results, err := Run(CurrentStep, func(Vector) error { return nil })
	if err != nil {
		panic(err)
	}
	var out []Vector
	for _, r := range results {
		if r.Required {
			out = append(out, r.Vector)
		}
	}
	return out
})

// vectorsOf returns the vectors of one decoder.
func vectorsOf(t *testing.T, decoder string) []Vector {
	t.Helper()
	var out []Vector
	for _, v := range allVectors() {
		if v.Decoder == decoder {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		t.Fatalf("no %s vector in the corpus", decoder)
	}
	return out
}

// setFields returns a copy of v with the raw fields replaced; a nil raw value removes the field.
func setFields(v Vector, raw map[string]json.RawMessage) Vector {
	out := v
	out.Fields = maps.Clone(v.Fields)
	for k, r := range raw {
		if r == nil {
			delete(out.Fields, k)
			continue
		}
		out.Fields[k] = r
	}
	return out
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// variants returns the values that differ from raw in exactly one place: a scalar changed, an element of an array or
// a member of an object changed, an element added to or taken off an array. name is the member that holds raw. Two
// changes are no mistake of the implementation and are not made: a « note » is a comment, and fewer « keys » is a
// weaker claim (the listed devices are the only ones checked).
func variants(raw json.RawMessage, name string) []json.RawMessage {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	enc := func(x any) json.RawMessage {
		b, err := json.Marshal(x)
		if err != nil {
			panic(err)
		}
		return b
	}
	switch x := v.(type) {
	case string:
		return []json.RawMessage{enc(x + "-x")}
	case float64:
		return []json.RawMessage{enc(x + 1)}
	case bool:
		return []json.RawMessage{enc(!x)}
	case nil:
		return []json.RawMessage{enc("x")}
	case []any:
		out := []json.RawMessage{enc(append(slices.Clone(x), "x"))}
		if len(x) > 0 && name != "keys" {
			out = append(out, enc(x[:len(x)-1]))
		}
		for i := range min(len(x), 3) {
			elem, _ := json.Marshal(x[i])
			for _, e := range variants(elem, "") {
				var ev any
				_ = json.Unmarshal(e, &ev)
				y := slices.Clone(x)
				y[i] = ev
				out = append(out, enc(y))
			}
		}
		return out
	case map[string]any:
		var out []json.RawMessage
		for _, k := range slices.Sorted(maps.Keys(x)) {
			if k == "note" {
				continue
			}
			elem, _ := json.Marshal(x[k])
			for _, e := range variants(elem, k) {
				var ev any
				_ = json.Unmarshal(e, &ev)
				y := maps.Clone(x)
				y[k] = ev
				out = append(out, enc(y))
			}
		}
		return out
	}
	return nil
}

// mustFail requires Reference to report a failure on v.
func mustFail(t *testing.T, v Vector, what string) {
	t.Helper()
	if err := Reference(v); err == nil {
		t.Errorf("%s: %s: Reference = nil, want a failure", v.ID, what)
	}
}

// runnerDecoders are the decoders whose runners this file holds to account.
var runnerDecoders = []string{
	"lobby_decide", "lobby_retry", "lobby_reply_v2", "invite_v2_code", "invite_v2_nameplate", "invite_v2_pake", "invite_v2_transcript", "invite_v2_version",
	"invite_v2_key", "invite_v2_sealed", "invite_v2_end",
	"ticket_v2", "lobby_request_v2+bind", "lobby_welcome_v2", "lobby_welcome_timing", "lobby_welcome_budget",
	"admit_ledger", "inbound_lifecycle", "inbound_probe", "quic_window", "sync_supersede",
	"sync_ack", "sync_ack_responder", "sync_ack_opener", "sync_order", "sync_refusal",
	"directup_classify", "directup_role", "directup_ladder", "directup_bucket", "directup_select",
	"bridge_envelope", "trust_op_v3+verify", "trust_list", "trust_fold",
}

// Spec ADR 0034 « Verdict »: a vector whose verdict is the opposite of what the implementation gives fails, whatever
// the decoder and whichever way it goes.
func TestRunnersRefuseTheOppositeVerdict(t *testing.T) {
	for _, d := range runnerDecoders {
		for _, v := range vectorsOf(t, d) {
			if v.Verdict != "accept" && v.Verdict != "reject" {
				continue
			}
			opposite := map[string]string{"accept": "reject", "reject": "accept"}[v.Verdict]
			w := v
			w.Verdict = opposite
			mustFail(t, w, "verdict "+opposite)
		}
	}
}

// ignoredExpectation says whether a runner leaves the key of an expectation to another check: matchExpect skips the
// registered reason, which only lobby_decide compares.
func ignoredExpectation(decoder, key string) bool {
	return key == "reason" && decoder != "lobby_decide"
}

// undecodableOps are the trust_list vectors with an input no decoder reads (the op of a former version): its hash_hex is
// a comment, there is no hash to compare it with.
var undecodableOps = map[string]bool{"list-classical-refused": true}

// differsOnlyInHashes says whether two lists of expected ops differ, if at all, in their hash_hex.
func differsOnlyInHashes(t *testing.T, a, b json.RawMessage) bool {
	t.Helper()
	strip := func(raw json.RawMessage) string {
		var ops []map[string]any
		if err := json.Unmarshal(raw, &ops); err != nil {
			return string(raw)
		}
		for _, o := range ops {
			delete(o, "hash_hex")
		}
		return string(mustJSON(t, ops))
	}
	return strip(a) == strip(b)
}

// Spec ADR 0034 « Verdict »: every expectation of a vector is compared; one that the implementation does not meet,
// at the vector's top level or in one of its events, is a failure.
func TestRunnersRefuseWrongExpectations(t *testing.T) {
	eventKeys := []string{"expect", "leave", "prefix", "wake"}
	for _, d := range runnerDecoders {
		for _, v := range vectorsOf(t, d) {
			var expect map[string]json.RawMessage
			if raw, ok := v.Fields["expect"]; ok {
				if err := json.Unmarshal(raw, &expect); err != nil {
					t.Fatalf("%s: expect: %v", v.ID, err)
				}
			}
			for _, k := range slices.Sorted(maps.Keys(expect)) {
				if ignoredExpectation(d, k) {
					continue
				}
				for _, alt := range variants(expect[k], k) {
					if k == "ops" && undecodableOps[v.ID] && differsOnlyInHashes(t, expect[k], alt) {
						continue
					}
					e := maps.Clone(expect)
					e[k] = alt
					mustFail(t, setFields(v, map[string]json.RawMessage{"expect": mustJSON(t, e)}), "expectation "+k+" = "+string(alt))
				}
			}
			var events []map[string]json.RawMessage
			if raw, ok := v.Fields["events"]; ok {
				if err := json.Unmarshal(raw, &events); err != nil {
					t.Fatalf("%s: events: %v", v.ID, err)
				}
			}
			for i, ev := range events {
				for _, k := range eventKeys {
					for _, alt := range variants(ev[k], k) {
						es := slices.Clone(events)
						es[i] = maps.Clone(ev)
						es[i][k] = alt
						mustFail(t, setFields(v, map[string]json.RawMessage{"events": mustJSON(t, es)}), fmt.Sprintf("event %d %s = %s", i, k, alt))
					}
				}
			}
		}
	}
}

// Spec ADR 0034 « Verdict »: a name the runner does not know (a kind, a class, an op, a role, a bucket, an origin) is
// a broken vector, never a decision it makes up.
func TestRunnersRefuseUnknownNames(t *testing.T) {
	const bogus = "bogus"
	// context: the decoders whose context fields are names
	for decoder, keys := range map[string][]string{
		"lobby_decide":      {"kind", "ticket", "waiting", "end", "remembered"},
		"lobby_retry":       {"request", "result"},
		"inbound_lifecycle": {"lane"},
		"sync_ack_opener":   {"role"},
		"sync_refusal":      {"role"},
		"directup_classify": {"outcome"},
		"directup_ladder":   {"class"},
		"directup_bucket":   {"bucket"},
	} {
		for _, v := range vectorsOf(t, decoder) {
			var ctx map[string]json.RawMessage
			if err := v.Decode("context", &ctx); err != nil {
				t.Fatalf("%s: %v", v.ID, err)
			}
			for _, k := range keys {
				if _, ok := ctx[k]; !ok {
					continue
				}
				c := maps.Clone(ctx)
				c[k] = mustJSON(t, bogus)
				mustFail(t, setFields(v, map[string]json.RawMessage{"context": mustJSON(t, c)}), "context "+k+" = "+bogus)
			}
		}
	}
	// events: the decoders whose events carry names, where the field matters for the event
	always := func(map[string]any) bool { return true }
	for _, tc := range []struct {
		decoder, key string
		applies      func(map[string]any) bool
	}{
		{"admit_ledger", "op", always},
		{"admit_ledger", "class", func(e map[string]any) bool { return e["op"] == "identify" }},
		{"admit_ledger", "dir", func(e map[string]any) bool { return e["op"] == "open" }},
		{"admit_ledger", "origin", func(e map[string]any) bool { return e["op"] == "check" || e["dir"] == "in" }},
		{"admit_ledger", "conn", func(e map[string]any) bool { return e["op"] == "identify" || e["op"] == "close" }},
		{"inbound_lifecycle", "op", always},
		{"inbound_lifecycle", "err", func(e map[string]any) bool { return e["op"] == "read" }},
		{"sync_ack_opener", "op", always},
		{"sync_order", "op", always},
		{"lobby_welcome_budget", "op", always},
	} {
		for _, v := range vectorsOf(t, tc.decoder) {
			var events []map[string]any
			if err := v.Decode("events", &events); err != nil {
				t.Fatalf("%s: %v", v.ID, err)
			}
			for i, e := range events {
				if _, ok := e[tc.key]; !ok || !tc.applies(e) {
					continue
				}
				es := slices.Clone(events)
				es[i] = maps.Clone(e)
				es[i][tc.key] = bogus
				mustFail(t, setFields(v, map[string]json.RawMessage{"events": mustJSON(t, es)}), fmt.Sprintf("event %d %s = %s", i, tc.key, bogus))
			}
		}
	}
	// an address of directup_select
	for _, v := range vectorsOf(t, "directup_select") {
		var ctx struct {
			Addrs []string `json:"addrs"`
		}
		if err := v.Decode("context", &ctx); err != nil || len(ctx.Addrs) == 0 {
			continue
		}
		mustFail(t, setFields(v, map[string]json.RawMessage{"context": mustJSON(t, map[string]any{"addrs": append(slices.Clone(ctx.Addrs), bogus)})}), "address "+bogus)
	}
}

// Spec ADR 0034 « Verdict »: a vector that lacks what its runner replays (the events of a script, the context of a
// decision, the input of a key) is a broken fixture, never a script that passes by being empty.
func TestRunnersRefuseMissingParts(t *testing.T) {
	for _, tc := range []struct{ decoder, field string }{
		{"admit_ledger", "events"},
		{"inbound_lifecycle", "events"},
		{"sync_ack_opener", "events"},
		{"sync_order", "events"},
		{"lobby_welcome_budget", "events"},
		{"admit_ledger", "context"},
		{"inbound_lifecycle", "context"},
		{"lobby_decide", "context"},
		{"lobby_retry", "context"},
		{"sync_supersede", "context"},
		{"directup_bucket", "context"},
	} {
		for _, v := range vectorsOf(t, tc.decoder) {
			mustFail(t, setFields(v, map[string]json.RawMessage{tc.field: nil}), "no "+tc.field)
		}
	}
	// a public key is read from input_hex unless the vector lists the keys itself
	for _, v := range vectorsOf(t, "public_key") {
		if _, listed := v.Fields["keys_hex"]; listed {
			continue
		}
		if _, ok := v.Fields["expect"]; ok && len(v.Fields["input_hex"]) == 0 {
			continue
		}
		var expect map[string]json.RawMessage
		_ = v.Decode("expect", &expect)
		if _, ok := expect["keys_hex"]; ok {
			continue
		}
		mustFail(t, setFields(v, map[string]json.RawMessage{"input_hex": nil}), "no input_hex")
	}
}

// Spec §8.7.3: a decode event reports its whole frames (none is a valid count) and a truncated tail; a negative count,
// or no truncated tail, is not a decode.
func TestInboundLifecycleDecodeEventBounds(t *testing.T) {
	var done bool
	for _, v := range vectorsOf(t, "inbound_lifecycle") {
		var events []map[string]any
		if err := v.Decode("events", &events); err != nil {
			t.Fatal(err)
		}
		for i, e := range events {
			if e["op"] != "decode" {
				continue
			}
			with := func(k string, val any) Vector {
				es := slices.Clone(events)
				es[i] = maps.Clone(e)
				es[i][k] = val
				return setFields(v, map[string]json.RawMessage{"events": mustJSON(t, es)})
			}
			if err := Reference(with("deliver", 0)); err != nil {
				t.Errorf("%s: a decode that delivers no whole frame = %v, want it accepted", v.ID, err)
			}
			mustFail(t, with("deliver", -1), "deliver -1")
			mustFail(t, with("truncated", false), "no truncated tail")
			done = true
		}
	}
	if !done {
		t.Fatal("no decode event in the inbound_lifecycle corpus")
	}
}
