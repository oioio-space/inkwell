# FM1b-4f4 — cross-family review of plan, gate and ADR 0051 before the freeze

## Specification

Family: OpenAI Codex (gpt-6-luna, effort high, read-only), two rounds
Verdict: ACCEPT (round 2)

### Round 1 — REJECT (2 major, 1 minor)

| # | Finding | Taken as |
|---|---------|----------|
| 1 | DU-1 said 32–38 characters for the encoding of the 20 bytes while the CDDL, limits and gate said 22–28 for the id | the lengths were derived exhaustively (every count of leading zero bytes × first nonzero byte, and 16 × 0xff): the encoded id is 21 to 28 characters (15 zero bytes then 0x01 gives 21, which the draft's 22 would have refused), the whole URL 31 to 38; DU-1, CDDL `{21,28}`, §16.2, `MinDocumentURLBytes = 31`, vectors (`docurl-min`, `docurl-zero`) and the gate say the same |
| 2 | Point 9 of `docs/protocol/README.md`: the reason for no TLA+/Alloy model belongs in an ADR | ADR 0051 (parser differential, fast-check, Go fuzzing, mutants), cited by the plan, FREEZE.md and the CHANGES.md text; the gate requires it accepted and cited |
| 3 | The same ambiguity in §2.2 | fixed with 1 |

### Round 2 — ACCEPT

Both majors resolved; the reviewer recomputed the Base58Check lengths (21/31, 22/32, 28/38) and accepted ADR 0051.
One minor: FREEZE.md counted 9 go-mutants overlay runs where the gate lists 7 — corrected.

## Code

Family: OpenAI Codex (effort high, read-only), one round, on the final diff after /simplify
Verdict: ACCEPT

No finding: the Go and TS parsers accept the same DU-1/DU-2 language, the readers examined go through their owner,
and the named tests cover the rules, the FM1b4e-4 change included. The reviewer cited no line and ran no test; the
claims rest on the gate's criteria (code-mutants, go-mutants, the shared docurl vectors and ADR 0051's parser
differential), which the integrator replays in the full gate.
