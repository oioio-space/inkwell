# FM1b-4j4 — freeze notes

Base: `5d780627` (main, FM1b-4j2b and WK1b merged). Plan: `docs/plans/2026-12-20-fm1b4j4-list-edge-vectors.md`.

## Red on the base, for the right reason

Each criterion was run on the base with the gate's own commands (`.task/fm1b4j4/run-crit.sh`):

| Criterion | Exit | Time | Reason |
| --- | --- | --- | --- |
| structure | 1 | 0 s | no `list-demoted-admin`, no `hybrid_seal.json`, the generator does not write it, the spec has no duplicate sentence and cites neither vector, no freeze commit yet |
| go-protocol | 1 | 34 s | `TestListV3Vectors/list-demoted-admin` and `TestListV3Vectors/list-sealed` passed 0 times (the vectors do not exist); nothing else failed |
| go-mutants | 1 | 0 s | `gseal` survived: no vector reaches 1024 ops, so Go's seal is untested by the corpus |
| vitest-protocol | 1 | 3 s | 370 tests, all passed; no D1, S1, S2 or S3 |
| code-mutants | 1 | 0 s | no TypeScript catalogue yet |

`types` and `inventory` are the project's usual checks (green on main); `simplify-report` needs the reports.

## Caps

The measured times on the base are 34 s for go-protocol and 3 s for vitest. The caps leave room for the following:

- **go-protocol, 300 s.** The new vectors add about 1060 ML-DSA verifications in Go, at about 160 µs each (ADR 0048).
- **vitest-protocol, 180 s.** The TypeScript reference verifies about 1030 composite signatures and sweeps a list of
  1024 ops, at least five times per run: FM1b4j-C1 reads every vector file, then S1, S2 and S3 and their variants. This
  is not measured before the code exists; the implementation measures it.
- **code-mutants, 600 s.** Five mutants plus four control runs, at most 60 s each (540 s).
- **go-mutants, 240 s** for the one test.

If the implementation measures over a cap, the vector shape is revisited; the cap is not raised.

## Reasons fixed by this gate

- `list-sealed`:
  - 1026 inputs and 1025 distinct ops;
  - exactly one duplicate, placed before the 1024th distinct op;
  - every input stored except the last.
- `list-demoted-admin`:
  - at least 4 ops stored and 1 refused;
  - one device without a bound key.
- **Mutants.**
  - `gseal`, `tcurrent`: frozen exactly.
  - `tdup`, `tseal`, `tsealoff`, `tsealfirst`: id, killer and file frozen, anchor written with the code.
- `protocol/trust/v3_vectors_test.go` may change after the freeze, only to read `hybrid_seal.json` too (structure
  checks the diff: at most the `for` line removed, every added line names `hybrid_seal.json` or FM1b-4j4). Changing it at
  the freeze would break `main`: the file does not exist yet, and `casesOf` fails on a missing file.
- S2 checks the verdict of one op, not only whether the list holds it. The reference exports the outcome of applying one
  op to a list: `held`, `stored`, or a refusal with its reason. A held op re-applied to a sealed list must be `held`.
  Through the list alone, « held » and « refused because sealed » leave the same list, so `tsealfirst` would be
  equivalent. §6.1 makes the difference normative: a held object is ignored, not refused.
