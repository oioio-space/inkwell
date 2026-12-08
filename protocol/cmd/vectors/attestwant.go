// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/binary"
	"strings"
)

// The ATTEST_WANT carrier and its limits (spec §6.2 « Réconciliation », §8.7 transitional carrier, §9.4 step 3, §16.1
// ATTEST_WANT row and « refus notés » row, rule H; block NI2a). Written from the text of the spec and of the plan
// docs/plans/2026-12-08-ni2a-attest-repair.md, not from any implementation. Status proposed, enforced from step 3, scope
// transport: until session 2.0 the want rides channel 0x04 of the mux on the current sync stream (internal/transport/mux);
// the webview never sees it, the Go runner does.

// awFrame is a mux frame: the channel byte, then the body (here the raw document id of the want).
func awFrame(doc string) []byte { return append([]byte{0x04}, doc...) }

func awCarrier(id, desc, verdict string, in []byte, channels []int, expect map[string]any) vector {
	return vector{
		ID: id, Status: "proposed", Enforce: "step-3", Desc: desc, Decoder: "attest_want_carrier", Verdict: verdict, Scope: "transport",
		Context: map[string]any{"channels": channels}, Input: hx(in), Expect: expect,
	}
}

// awScript is a script of one peer's wants (decoder attest_want_limits): the limits of §16.1 in context, then events,
// each with its expected result. `at_ms` is the time on the node's clock; a burst is `n` requests at that time.
//
// Probes are chosen so that every faithful meter gives the same verdict: a token bucket (golang.org/x/time/rate, burst =
// refill per 15 s) as well as a fixed 15 s window. A burst is at most 50 ms after the previous burst (a bucket regains a token only after 117 ms at 128 per 15 s), never at the edge of
// a period, and an « available again » probe is a full period after the last use.
func awScript(id, desc string, events ...event) vector {
	return vector{
		ID: id, Status: "proposed", Enforce: "step-3", Desc: desc, Decoder: "attest_want_limits", Verdict: "accept", Scope: "transport",
		Context: map[string]any{"sent_cap": 64, "served_cap": 128, "period_ms": 15000, "hold_ms": 30000, "history_ms": 60000},
		Events:  events,
	}
}

// awBurst: want_out (the node asks), want_in (the node is asked); the expected counts add up to n.
func awOut(at, n, sent int) event {
	return event{"op": "want_out", "at_ms": at, "n": n, "expect": map[string]any{"sent": sent, "deferred": n - sent}}
}

func awIn(at, n, served int) event {
	return event{"op": "want_in", "at_ms": at, "n": n, "expect": map[string]any{"served": served, "ignored": n - served}}
}

// awHold: a message waits uncovered (the want goes at once). awTick: the clock reaches at_ms; expect lists, in order,
// what happens: "want" (a want to the delivering peer), "expire" (the 30 s refusal, noted), "history_request".
func awHold(at int) event {
	return event{"op": "hold", "at_ms": at, "doc": "d1", "expect": []string{"want"}}
}

func awTick(at int, expect ...string) event {
	if expect == nil {
		expect = []string{}
	}
	return event{"op": "tick", "at_ms": at, "expect": expect}
}

func awAnswer(at int, doc string) event {
	return event{"op": "history_answer", "at_ms": at, "doc": doc, "expect": []string{}}
}

// awEnvelope is the net-stream envelope of kind 18 (WantAttest, Annex A.1): version 1, kind 18, peer str8, then the payload.
func awEnvelope(peer string, payload []byte) []byte {
	return append(append([]byte{1, 18, u8(len(peer))}, peer...), payload...)
}

// awStr16 is `doc str16`: a big-endian length, then the bytes.
func awStr16(doc string) []byte {
	return append(binary.BigEndian.AppendUint16(nil, u16(len(doc))), doc...)
}

// awBridge is a WantAttest envelope vector (decoder bridge_want_attest, webview to Go): not transport scope, the webview
// writes it.
func awBridge(id, desc, verdict string, in []byte, expect map[string]any) vector {
	return vector{
		ID: id, Status: "proposed", Enforce: "step-3", Desc: desc, Decoder: "bridge_want_attest", Verdict: verdict,
		Input: hx(in), Expect: expect,
	}
}

func attestWantVectors() []vector {
	typical := "4NMNnkMhL8jXrdJ9jamS58PAVdXu" // a real document id: 28 bytes
	withWant := []int{1, 2, 3, 4}
	oldPeer := []int{1, 2, 3}
	const peer = "12D3KooWQK1wnefoLrcVHbbnf5tLzbopUd3K3bFAoJpA7YJgL5pV"
	return []vector{
		awBridge("aw-bridge-want", "WantAttest (kind 18, webview → Go) : peer = le pair à interroger, payload = doc str16 (1–64), rien d'autre (Annexe A.1).",
			"accept", awEnvelope(peer, awStr16(typical)), map[string]any{"peer": peer, "doc": typical}),
		awBridge("aw-bridge-want-doc-1", "Document d'un octet : la borne basse.", "accept", awEnvelope(peer, awStr16("d")),
			map[string]any{"peer": peer, "doc": "d"}),
		awBridge("aw-bridge-want-doc-64", "Document de 64 octets : la borne haute.", "accept", awEnvelope(peer, awStr16(strings.Repeat("d", 64))),
			map[string]any{"peer": peer, "doc": strings.Repeat("d", 64)}),
		awBridge("aw-bridge-want-doc-empty", "Document de 0 octet : refusé.", "reject", awEnvelope(peer, awStr16("")), nil),
		awBridge("aw-bridge-want-doc-65", "Document de 65 octets : refusé.", "reject", awEnvelope(peer, awStr16(strings.Repeat("d", 65))), nil),
		awBridge("aw-bridge-want-no-payload", "Payload vide : refusé.", "reject", awEnvelope(peer, nil), nil),
		awBridge("aw-bridge-want-truncated", "Longueur du document supérieure aux octets présents : refusé.", "reject",
			awEnvelope(peer, append(binary.BigEndian.AppendUint16(nil, 28), "4NMNnk"...)), nil),
		awBridge("aw-bridge-want-trailing", "Un octet après le document : refusé.", "reject", awEnvelope(peer, append(awStr16(typical), 0)), nil),
		awBridge("aw-bridge-want-no-peer", "Enveloppe sans pair (str8 de 0 octet) : refusée, le pair est celui qu'on interroge.", "reject",
			awEnvelope("", awStr16(typical)), nil),

		awCarrier("aw-carrier-doc", "ATTEST_WANT sur le canal 0x04 : le corps est l'identifiant brut du document (28 octets), sans préfixe de longueur.",
			"accept", awFrame(typical), withWant, map[string]any{"channel": 4, "doc": typical}),
		awCarrier("aw-carrier-doc-1", "Document d'un octet : la borne basse.", "accept", awFrame("d"), withWant,
			map[string]any{"channel": 4, "doc": "d"}),
		awCarrier("aw-carrier-doc-64", "Document de 64 octets : la borne haute.", "accept", awFrame(strings.Repeat("d", 64)), withWant,
			map[string]any{"channel": 4, "doc": strings.Repeat("d", 64)}),
		awCarrier("aw-carrier-doc-empty", "Corps vide (0 octet) : refusé, un document a 1 à 64 octets (§5.2).", "reject", awFrame(""), withWant, nil),
		awCarrier("aw-carrier-doc-65", "Document de 65 octets : refusé.", "reject", awFrame(strings.Repeat("d", 65)), withWant, nil),
		awCarrier("aw-carrier-no-channel", "Trame sans octet de canal : le mux la jette (§1.4.2).", "reject", nil, withWant, nil),
		awCarrier("aw-carrier-old-peer", "Un pair sans le canal 0x04 : la trame est ignorée, ni refusée ni sanctionnée ; l'attente du demandeur finit à son expiration (§1.4.2).",
			"ignore", awFrame(typical), oldPeer, map[string]any{"dropped": "unknown channel"}),

		awScript("aw-sent-cap-64", "64 demandes émises par 15 s : la 65e attend, et repart une période après.",
			awOut(0, 64, 64), awOut(50, 1, 0), awOut(15100, 1, 1)),
		awScript("aw-served-cap-128", "128 demandes servies par 15 s : la 129e est ignorée, et la suivante une période après est servie.",
			awIn(0, 128, 128), awIn(20, 1, 0), awIn(15100, 1, 1)),
		awScript("aw-served-twice-sent", "Un pair honnête dans sa borne n'est jamais ignoré : deux de ses périodes (2 × 64) tombent dans une période du serveur, servies = 2 × émises (§16.1) ; la 129e est ignorée.",
			awIn(0, 64, 64), awIn(10, 64, 64), awIn(20, 1, 0)),
		awScript("aw-want-schedule", "Une modification non couverte : demande au dépôt en attente, puis toutes les 15 s, rien au-delà ; à 30 s, refus noté (règle H).",
			awHold(0), awTick(14999), awTick(15000, "want"), awTick(29999), awTick(30000, "expire", "history_request"),
			awTick(44999), awTick(45000)),
		awScript("aw-history-request-repeats", "Refus noté : history-request aussitôt au pair qui avait livré, refaite toutes les 60 s sans réponse, arrêtée par la réponse (§5.5 règle H).",
			awHold(0), awTick(15000, "want"), awTick(30000, "expire", "history_request"), awTick(89999),
			awTick(90000, "history_request"), awAnswer(95000, "d1"), awTick(150000)),
		awScript("aw-history-request-once-per-60s", "Au plus une history-request par (pair, document) et par 60 s : un second refus du même couple moins de 60 s après la première demande attend, le refus noté restant jusqu'à la réponse.",
			awHold(0), awTick(15000, "want"), awTick(30000, "expire", "history_request"), awHold(30001),
			awTick(45001, "want"), awTick(60001, "expire"), awTick(89999), awTick(90000, "history_request")),
	}
}
