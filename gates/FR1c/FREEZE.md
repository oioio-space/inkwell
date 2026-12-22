# FR1c — measurements before the freeze (2026-12-22)

Revision 1 (after the blind reviews): FR1c-1 rewritten to see every step of `scripts/worktree-prepare.sh` (plan § 4),
`py` and `mutants` replayed on the witness with it; the FR1b section rewritten from measurements on FR1b's committed tip
(« Combined with FR1b » below); MB1's base log fails in three packages.

Gate `gates/FR1c.toml`, plan `docs/plans/2026-12-22-fr1c-rehearsal-sidecars.md`. Every command was run **verbatim**
(the gate's text, through `sh -c` as `scripts/gate.py` does, `GIT_*` removed, `INKWELL_HEAVY_WAIT_FILE` set so the
heavy.sh slot wait is read and left out of the work time), on:

- **base**: the `FR1c` worktree at `main` 508f2a32 plus the freeze set only (this file's siblings: the toml, the plan,
  FR1's plan § 4.5.2, `PROGRESS.md`, `coherence.md`), no implementation;
- **witness**: `~/inkwell-scratch/fr1c-witness` (a `git clone --shared` of the same commit, outside the tree) with the
  freeze set and the witness implementation: `scripts/gate.py` (two `REHEARSE_SETUP` entries and the comment),
  `mise.toml` (`test:py` runs the new file), `scripts/gate_rehearse_prepare_test.py` (FR1c-1..3, FR1c-1 as of revision 1),
  `scripts/gate_rehearse_prepare.mutants.toml` (5 mutants). Patch: `~/inkwell-scratch/fr1c-spec/witness-impl.patch`.

This is a by-hand record: the freeze set is not staged here (a delegated worker never stages), so the rule G-5 record
`gates/FR1c/REHEARSAL.md` is still to be made by the integrator with `python3 scripts/gate.py --rehearse FR1c` after
`git add` of the freeze set, before the freeze commit (skill `new-gate`, step 4).

## Final round (the toml as frozen, caps included)

| criterion | expect | base | witness (work, cap) |
|---|---|---|---|
| py | red | exit 1, `missing FR1c-1` | exit 0, 32.8 s / 70 |
| mutants | red | exit 1, `FR1c mutants: catalogue ids/kills [], expected […]` (after an 85.1 s slot wait) | exit 0, 69.0 s / 110: control green, 5/5 killed by a FAIL of the named test |
| replay | red | exit 1, `typst is not embedded in this build (open typst.gz: file does not exist)` and Vitest `Event bindings module not found at import specifier './bindings/github.com/wailsapp/wails/v3/internal/eventcreate'`, set-up problems `[]` | exit 0, 24.0 s / 60: `ok internal/sidecar`, Vitest 21/21 |
| runner-tests | pass | exit 0, 38.2 s (109 tests) | exit 0, 39.3 s / 90 |
| github | after-candidate | exit 1, runnable: `candidate_run FR1c: gates/FR1c/GITHUB.md names no « run: <id> » line` | not witnessed |
| simplify-report | after-candidate | exit 1, runnable: `FR1c simplify-report: no /simplify report` | not witnessed |

Each red base log matches its `red_because`; none matches `gate.py`'s `HARNESS` pattern (no traceback, no « No such
file or directory », no « command not found »). G-1..G-4 on the toml (`deadline_problem`, `spec_tests_problem`,
`gate_pkgs_problem`, `candidate_problem`, and `preflight_problems`): all `None` / `[]`.

## Caps: three measures of work on the witness (same command text, earlier caps 45 / 90 / 45 / 75)

| criterion | runs (s) | 1.5 x longest | cap |
|---|---|---|---|
| py | 26.1, 26.2, 43.5 | 65.3 | 70 |
| mutants | 41.5, 70.4, 49.9 | 105.6 | 110 |
| replay | 17.1, 37.3, 21.2 | 56.0 | 60 |
| runner-tests | 37.7, 55.2, 39.1 | 82.8 | 90 |

No slot wait in these rounds; the second one ran beside a `fe:check` and FR1b's rehearsal tests (load 5 to 6.6), and
that contention is kept, as FR1 rules (Opus review 6). An earlier set of three (26.8 / 26.4 / 27.0, 42.0 / 42.9 /
44.3, 19.4 / 17.4 / 19.0) on a quieter machine set caps the second set exceeded: they were raised, never the reverse.
Sum: 70 + 110 + 60 + 90 + 180 + 20 = 530 s <= `max_minutes` 9 (540 s), rule G-1. The mutants loop's inner cap per run
is 75 s (control run 26 to 44 s). Every pass and red criterion is capped at <= 600 s, so all are witnessed.

## Set-up costs, measured in a fresh clone (`~/inkwell-scratch/fr1c-witness`, before the implementation)

- `go run ./cmd/sidecar-fetch` into an empty directory, from the download cache: 38.2 s (first compile), 13.6 s;
  « rebuilt from the download cache » for both sidecars; `mise run sidecar:fetch` again with the archives present:
  0.89 s (« up to date »).
- `mise run fe:bindings`: 2.88 s, 2.30 s (686 packages, 6 services).

## Defect replay before any code (same base as above, 2026-12-22)

`replay`'s text with a 300 s cap, on the base: 37.3 s, the same two failures as the final round; on the witness:
17.3 s, green. MB1's own base log, the origin of the block:
`/home/mathieu/GolandProjects/inkwell/.git/inkwell-rehearse/MB1/b36fdddbf7b92ca39315c8561954552e86d984f7f815776c9d5be3ab7ebed5d9.log`
(`internal/app`, `internal/sidecar` and `internal/typst` fail on the absent `typst.gz`, every other package `ok`).

## Revision 1 on the witness

FR1c-1 now reads every step of the preparation script (the build-input chain and the tool calls outside it) against
declared tables, and proves on five synthetic scripts that a new step, a missing declared step, no chain or two chains
are reported. Witness, verbatim: `py` exit 0, 26.6 s (cap 70); `mutants` exit 0, 41.1 s (cap 110), control green and
5/5 killed by their named test (the three FR1c-1 mutants by the command equality or the `git cat-file -e HEAD:<trigger>`
check). Caps unchanged: FR1c-1 costs milliseconds.

## Combined with FR1b

FR1b is committed on branch FR1b (freeze 6d5fc30e, implementation 7a9ca760: clock seams in `scripts/gate.py`) and lands
first. Three-way `git merge-file`, base 508f2a32, FR1c's witness files against FR1b's tip: `scripts/gate.py` 0
conflicts (FR1b's `wall = time.time` and FR1c's `fe:bindings` step both in the result), `mise.toml` 0,
`docs/architecture/coherence.md` 0, FR1's plan 0, **`PROGRESS.md` 1**: FR1b's line and FR1c's line are both inserted
right after FR1's; resolved by keeping both, FR1b's first. The resolved file differs from FR1b's tip by FR1c's one line.

Two scratch trees outside the repository, each a `git clone --shared --branch FR1b` (HEAD 7a9ca760):

- **combined** (`~/inkwell-scratch/fr1c-combined`): FR1b's tip + FR1c's freeze set + the witness implementation, merged
  as above. Verbatim: `py` exit 0, 25.8 s; `mutants` exit 0, 41.7 s, control green, 5/5 killed; `replay` exit 0,
  17.3 s, set-up problems `[]`, `ok internal/sidecar`, Vitest 21/21; `runner-tests` exit 0, 18.2 s, 109 tests (FR1b's
  `gate_rehearse_test.py` on the merged `gate.py`; 38 s before FR1b, whose virtual clock removes the real waits).
- **combined base** (`~/inkwell-scratch/fr1c-combined-base`): FR1b's tip + FR1c's freeze set only. Verbatim: `py`
  exit 1 `missing FR1c-1`; `mutants` exit 1 `FR1c mutants: catalogue ids/kills [], expected […]`; `replay` exit 1, set-up
  problems `[]`, `typst is not embedded in this build` and Vitest's `Event bindings module not found`; `runner-tests`
  exit 0, 18.1 s, 109 tests; `github` and `simplify-report` exit 1, runnable (no run line, no report). No red log
  matches the `HARNESS` pattern.

Every result is under its cap; the caps, set on the slower pre-FR1b `runner-tests`, stay as they are.
