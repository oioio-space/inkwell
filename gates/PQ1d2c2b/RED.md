# PQ1d2c2b — red run (one run per criterion, tree before implementation)

| Criterion | Result | Reason |
|---|---|---|
| lint | green (after fixing a naked return in my own test) | — |
| pregate | green | — |
| classical-gone | red, 184 occurrences | every classical symbol/id/vector/spec line still present (rules T1–S1) |
| deadcode | green | nothing orphaned yet (meaningful after the removal) |
| protocol-named | red | `Decode` accepts op v1/v2 (`= 0, nil`), `DecodeAttestation` accepts v1, a message with a v1 op applies its valid sibling |
| go-named | red (8 tests) | classical list opens (D1), a refusal writes in the folder (D3), interrupted swap accepted (D5), v1 attestation not dropped/held (A1, A2), valid op applied from a bad message (P1), joiner offers lobby 1.0.0 (L4), ticket v1 text parsed (L3) |
| end-to-end | **green** | holds today: a classical history in a message is already refused by the mixed-list check; it is a guard, not a red criterion |
| fuzz | red | only `FuzzBuildListIsHybridOrRefused` (Decode accepts an op of version 0); the 8 decoder targets are green |
| go-mutants | red | K4, K6, K7, K9, K10 killed today; K1, K2, K3, K5 anchors do not exist yet (the implementation writes those lines, see the catalogue header) |
| frontend | green | packages/protocol + src/net, 354 tests (whole suite: 307 s, too long for the frame) |
| regression | red | stops at `protocol/trust` (the new tests above); the app packages were not reached (`&&` chain) |
| netsim 1 2 5 | green (399 s) | the hybrid path invites/joins/syncs; re-run after the removal |

## Review round 1 (DeepSeek V4 Pro, 2026-12-07) — criteria re-run: protocol-named, fuzz, go-mutants
- `TestDecodeRefusesClassicalSigalgInAttestationV2` is green today (decodeAttestationV2 already refuses sigalg 0/1): it is a pin; its value is mutant K11 (`case false:`), killed by it.
- fuzz: `FuzzDecodeAttestationV2` is now red for the right reason (seed #6: an accepted attestation has version 0, sigalg 0; want 2 and 2), besides `FuzzBuildListIsHybridOrRefused`.
- go-mutants: K4, K6, K7, K9, K10, K11 killed; K1, K2, K3, K5 still have no anchor (to be written by the implementation).
