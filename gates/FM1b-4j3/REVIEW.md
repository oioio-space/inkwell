# FM1b-4j3 — reviews

## Specification

Reviewer: Claude Opus, blind (no access to the drafting reasoning), with the checklist of the standard tier (method v2
rule 3: standard and light blocks take a blind Opus review), on this gate, FREEZE.md, the catalogue, the plan, the
vectors and spec §1.3, §3.5, §4.3, §4.11.1-§4.11.3, §4.12, before the freeze
Verdict: ACCEPT (round 2)

### Round 1 — REJECT (2 major, 7 minor)

| # | Finding | Taken as |
|---|---------|----------|
| 1 | `tkind`/`tcarried` anchors would break when `op()`'s asserts gain reasons; the fixed seven were checked by id and killer only | anchors that survive the reasons; the gate's FIXED table compares killer, file, anchor, replacement |
| 2 | Nothing proved the per-vector tests assert the reason | `treasonA`/`treasonO` on the shared `assert`: every reason collapses, no verdict changes |
| 3 | `attv2-removed-signer` carries two faults (no bound key, no role) | reason frozen as the set `key\|role` |
| 4 | `opv3-nkey-huge` carries two faults | `length` kept: §4.11.1 cites this vector for the bound rule |
| 5 | Other vectors decoded: single fault each | none |
| 6 | A check ignoring `expect` of the accepted ops passes | `FM1b4j3-O3` negative controls (hash, project id) |
| 7 | L2 controls weak (count-only, `none` skipped) | swapped stored flags, `none` turned into a hash |
| 8 | One-copy check by names only | also `class Reader` and the two context literals |
| 9 | Caps: unbounded catalogue, cold cache | catalogue ≤ 16, warm-up inside `code-mutants` (300 s; sum 730 s) |

### Round 2 — ACCEPT

All nine resolved; two minor notes added to FREEZE.md (reasons through `assert`, literal contexts).

## Code

Reviewer: Claude Opus, blind, on the diff of `reference.ts`, `hybrid.fm1b4j3.test.ts`, the spec (§1.3, §1.4.2, §3.5,
§4.3, §4.11.1-§4.11.3, §4.12) and Go's `protocol/trust/listv3.go`; it ran the package suite (370 tests)
Verdict: ACCEPT (round 2)

### Round 1 — REJECT (1 major, 4 minor)

| # | Finding | Taken as |
|---|---------|----------|
| 1 | `admit` required the author to still be admin after folding its past; §4.11.3 (and Go, `listv3.go:199`) stores an op whose author *received* the admin role in its past | fixed: some op of the past gives the author role 3; the demoted-admin vector → FM1b-4j4 |
| 2 | Invalid UTF-8 and invalid public keys refused without a spec reason | `malformed/utf8`, `malformed/public-key`, through `assert` |
| 3 | `project_id_hex` reported for every op | only for a genesis |
| 4 | `outcome`/`tryAdmit` turned any exception into a refusal | `outcome` rethrows what is not a spec reason |
| 5 | No duplicate skip, no 1024 seal in `admit` | → FM1b-4j4 (Go-generated vectors first, then the reference) |

### Round 2 — ACCEPT

All fixes checked; the rethrow breaks no current path.
