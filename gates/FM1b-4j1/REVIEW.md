# FM1b-4j1 — cross-family reviews

## Specification

Family: OpenAI Codex (read-only), two rounds plus a confirmation of the round-2 fixes, on the plan, spec §9.4 AH-1 and
§9.5 PF-1..PF-5, `repo.cddl`, the H generator and its list, the 129 draft vectors, ADR 0052 and this gate, before
the freeze
Verdict: ACCEPT (confirmation after round 2)

### Round 1 — REJECT (3 major, minors)

| # | Finding | Taken as |
|---|---------|----------|
| M1 | The CDDL left the presence maps open | heartbeat, goodbye, update, snapshot and `snapshot-state` are closed; an unknown key is refused with `presence.key` |
| M2 | H was hand-listed and incomplete | H = Cc ∪ Default_Ignorable_Code_Point ∪ bidi controls − {U+200C, U+200D, U+FE0E, U+FE0F}, derived by `protocol/cmd/presence-h` from the pinned UCD 16.0.0 files into the single list `protocol/testdata/presence-h.json` (20 ranges, 4 235 code points); both implementations are tested against it on every code point |
| M3 | One coarse `__presence` reason | the PF-5 reason table (ten `presence.*` reasons), each reached by a vector, compared in the Go/TS differential |
| minors | vector count, G-1 margin, ADR 0052 proposed | 129 vectors counted from the draft; caps 2 510 s of 2 700 s; ADR accepted after this review |

### Round 2 — REJECT (2 major, 2 minor)

| # | Finding | Taken as |
|---|---------|----------|
| 1 | The H criterion only checks a pinned digest | it already regenerated and compared; it now fetches the two UCD files into the ignored `.task/ucd-16.0.0` (no file outside the repository), checks the release header, runs the generator (which checks the files' SHA-256 pins) and compares byte for byte |
| 2 | No reason for more than four state keys | `state` is closed on four named keys and CBOR duplicate keys are refused, so a fifth key is unknown: `presence.key` (vector `presence-snapshot-five-keys`); PF-5 now says so |
| 3 | The CDDL check looked for snippets | the whole presence block must equal its frozen copy |
| 4 | The Unicode release was not checked | release header check, in addition to the SHA-256 pins |

### Confirmation — ACCEPT

Codex re-read the four fixes in the files (the gate's `presence-h` criterion at its exact lines) and accepted them.

## Code

Family: OpenAI Codex (read-only), on the block's code diff (Go protocol/repo, protocol/cmd/repo-verdict, TS
frontend/packages/protocol) against spec §9.4 AH-1 and §9.5 PF-1..PF-5, after /simplify and with every criterion green
Verdict: ACCEPT (round 1, second pass)

The first pass read only the TS side (its reads of the Go files failed) and raised one point: `presenceName` and a
lone UTF-16 surrogate. Answer: the sender counts a lone surrogate as 3 bytes, which is exactly what TextEncoder writes
for it (U+FFFD); U+FFFD is not in H; Go strings decoded from CBOR are valid UTF-8 by the profile. So the byte bound
holds and no peer-visible divergence exists. The second pass read the Go code and the spec, and accepted.
