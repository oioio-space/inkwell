# NI2a — tests and mutants (draft)

Rule 16: the cheapest layer that keeps each defect class. Names are the keys of the gate (`gates/NI2a.toml`).

## 1. Go (internal/app; the fake webview stands for the webview's repo, controlled clock)

| Test | Rule it proves | Layer |
|---|---|---|
| `TestAttestWantAnswersHeldAttestations` | §6.2: a want for `doc` is answered, on the attest channel, with every attestation kept for `doc` and no other | integration on `Wiring` |
| `TestAttestWantServedCap` | §16.1: 128 served per peer per 15 s, the 129th ignored, served again a period later | controlled clock |
| `TestAttestWantSentCap` (added) | §16.1: 64 sent per peer per 15 s, the 65th deferred to the next period, never lost | controlled clock |
| `TestAttestWantIgnoredByOldPeer` | §1.4.2, §8.7: a want to a peer without channel 0x04 is dropped by the mux, no sanction, session up | integration, mux |
| `TestHistoryRequestCarriedToDeliveringPeer` | rule H, ADR 0011: the cadence is the webview's; Go only carries: a history-request the webview sends for a peer reaches that peer (the one that delivered the message), as the opaque bytes it was, and no other | integration, fake webview |

Decision (coordinator, 2026-12-08): `history-request` and its 60 s cadence live in the webview, which owns coverage (ADR 0011);
Go carries the message as opaque bytes. The cadence is proved in TypeScript; the Go test proves only the carrying.

## 2. TypeScript (frontend/src/net/attest-hold.test.ts, fake timers; titles are the gate's keys)

| Title | Rule |
|---|---|
| uncovered change waits and lands on its attestation (§9.4.3) | hold, re-judged at each attestation received |
| want at hold then every 15 s, ≤64/15 s (§6.2) | the want's schedule and sending cap |
| expiry refuses at 30 s, counted, history-request sent | rule H; the drop reason is `coverage expired`, counted in `admissionDrops` |
| hold bounds 4/doc 8 MiB (AH-3) | the hold's bounds |
| phantom head refused, no loop | a Byzantine head: one refusal, no endless want |
| revocation refuses held changes at once | plan review point 1, same step |
| expired uncovered change sends history-request, repeated every 60 s until answered | rule H, §16.1 « refus notés »: at the refusal, then every 60 s until the answer, at most one per (peer, document) per 60 s |

## 3. Mutants (anchors are written by the implementer on the final code, reviewed by Opus before the gate runs)

Go, `internal/app/ni2a.mutants.toml` (format of `pq1d2c5.mutants.toml`), ids G1..G8, killers in the gate's comment:
served cap = sent cap (G1, model EqualCaps); no served cap (G2, ServeUncapped); no sent cap (G3, WantUncapped); want not
sent (G4, NoWant); answer of every document (G5); unknown channel sanctions the peer (G6); history-request not repeated
(G7: a history-request carried to the wrong peer; G8: a history-request not carried).

TypeScript, `scripts/netsim/mutants.toml`, block `NI2a`, kind `vitest`, `name` = the exact title, ids NA1..NA11: hold
reverted to drop (NA1, DropUncovered: the NI-2 counterexample); no re-judgement at an attestation (NA2, NoRejudge); want
skipped (NA3, NoWant); want caps removed (NA4, WantUncapped); hold bounds removed (NA5, HoldUnbounded); no history-request
at the expiry (NA6, NoHistoryRequest); no expiry (NA7, NoExpiry); phantom head held again after its refusal (NA8);
revocation leaves the hold (NA9, RevokeLeavesHold); history-request never repeated (NA10, NoHistoryRequest); history-request without its 60 s bound (NA11, HistoryUncapped).

## 4. Netsim (environment hypotheses only)

Scenario 6, C2 strict, plus two clauses added to the scenario: C5 (Bob's webview: zero uncovered changes removed, read from `window.__inkwellCoverageStats` (`observeCoverageStats`, instrumented builds only), and its console has zero
`dropped frame: sync message dropped` and zero `dropped frame: coverage expired`; always strict: on today's code it can be
green even when the paste is lost, because `Coverage.filter` strips uncovered changes without logging when the message
keeps other parts, `Coverage.stats.removed`; see gate-timings.md « Red run ») and C6 (with `NETSIM_FAULT=drop-first-attest`: the fault file was consumed, the
hook fired; anti-vacuity). The hook: `internal/app/netsimfault_on.go` (`-tags netsimfault`; a release build compiles
`netsimfault_off.go`, always false) discards the next attestation Bob's Go receives once the scenario created
`INKWELL_NETSIM_FAULT_FILE` (run.sh gives Bob the path `<run dir>/fault-bob` when `NETSIM_FAULT` is set; scenario 6 creates
the file one second after the blackout begins, just before the paste). The hook run goes first in the gate.

Limits of the hook: it discards the first attestation received after the arming, whichever peer sent it; in scenario 6 the
only attester of that window is Alice. If a later change makes Alice attest something else first, C6 still reports the hook
fired, and C2 decides on the paste.
