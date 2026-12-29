# LOB2 freeze

Freeze set: `docs/plans/2026-12-29-lob2-loadercheck-without-wall-clock.md`, `gates/LOB2.toml`, this file and the LOB2
row of `docs/objectif-en-cours.md`. The implementation: `protocol/cmd/vectors/internal/loadercheck/{check,check_test}.go`,
the thin `testdata/loadercheck/main.go`, `loader_test.go`, the retired entry of `testdata/clock-bounds-legacy.json`,
`scripts/block_done.py`, `scripts/block_done_test.py`, and five guard overrides (plan, « Gate »).

## Caps (G-1)

Single runs of 2026-12-29 (go1.27.5, 20 CPUs; base: worktree `inkwell-LOB2` at 3ae703f5 plus the freeze set; witness:
a copy outside the tree with the implementation applied), each command verbatim with `bash -c` from the toml.

| Criterion | Cap (s) | Base | Witness |
| --- | --- | --- | --- |
| plan | 20 | 0 s, exit 0 | 0 s, exit 0 |
| structure | 20 | 0 s, exit 1, red_because matches | 0 s, exit 0 |
| moved | 230 | 0.1 s, exit 1, red_because matches | 0.5 s, exit 0 (52 cases) |
| cache | 200 | 1.8 s, exit 1, red_because matches | 2.8 s, exit 0 |
| slow-build | 400 | 60.3 s, exit 1, red_because matches | 65.3 s, exit 0 |
| catches | 200 | 3.0 s, exit 0 | 2.9 s, exit 0 |
| cv1-replay | 70 | 0.4 s, exit 0 | 0.7 s, exit 0 |
| step6 | 60 | 0.1 s, exit 1, red_because matches | 0.1 s, exit 0 |
| lint | 600 | exit 0 (rehearsal 1, base phase; 11 s for `mise run lint` in the tree) | 3.9 s, exit 0 (9 s on the first run) |
| inventory | 60 | after the candidate | |
| github, simplify-report | 180, 20 | after the candidate | |

Sum 2 060 s <= max_minutes 35 (2 100 s), counted by `scripts/gate.py` `criterion_caps`. A cap written once and run
twice (`cv1-replay`) holds two runs of under a second.

## Measured on the witness

- `lint` (the gate's command, `mise run lint`): exit 0 once the code is split and the seven findings fixed; before that,
  7 findings (3 errcheck, 2 modernize, 1 revive, 1 gofumpt on the tests) with the split already done. Complexity of the
  unsplit code: `checkFile` 37/52, `checkLoader` 37/69 (gocyclo/gocognit); after the split the maximum is 15/20.
- gremlins on the split package: 84 killed, 0 lived, 6 not covered, efficacy 100 %; `testdata/loadercheck`: « No
  results to report. », exit 0.
- `check_test.go`: SHA-256 `c84f9db55fe3fd6f18d907d48d8c0412c0fc2acb56eaf4c9a57f6dd74c950055`, the same from `main`'s
  blob by the recipe of LOB2-5 (before `gofumpt`: `2557beebcc33d0b765fd6fa91d297814ea0f1722cad7efdbe4c959678ec62f30`).
- Weakened witness (rule R6 without `ReadDir` and its case removed; `findings, _ :=`): `structure` fails on the digest,
  `moved` on 51 cases, `catches` on C2; `cache` and `cv1-replay` still pass.
- CV1 `loader-mutants` and `vectors`, and `scripts/block_done_test.py` (12 tests): exit 0.
