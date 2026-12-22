# DC1 — freeze notes

Base B: `508f2a32` (main, DEP5 merged). Plan: `docs/plans/2026-12-22-dc1-deadcode-stale-baseline.md`. Freeze delta D:
`gates/DC1.toml`, the plan, the objectif row of `docs/objectif-en-cours.md`, this file. These are hand measurements
for the freeze; the machine rehearsal of rule G-5 (`python3 scripts/gate.py --rehearse DC1`, which writes
`gates/DC1/REHEARSAL.md`) is the integrator's step before the freeze commit.

Trees, both outside every worktree, under `${XDG_CACHE_HOME:-~/.cache}/inkwell/dc1-freeze/`, each built by
`git clone --shared --no-checkout` of the common git dir, `read-tree 508f2a32`, `git archive 508f2a32` extracted, and
`mise trust`; D copied into both:

- `base`: B + D;
- `witness`: B + D + the prototype (uncommitted, never in the block worktree): `scripts/deadcode.sh` (two-way jq
  difference, `--report`/`--baseline`, stale lines named, `-whylive` hint on stderr), `scripts/deadcode_test.py`
  (DC1-1..4), `scripts/deadcode-baseline.txt` without the six lines and their comments (13 lines removed), and
  `scripts/deadcode_test.py` added to `test:py` in `mise.toml`.

Each criterion's command run verbatim with `bash -c` from the tree's root (scratch runner reading `gates/DC1.toml`),
sequentially, three times per tree, 2026-12-22 around 08:12 CET, development machine idle, no other heavy job (the
heavy.sh slot of `fixture` taken at once).

## Base half (B + D)

| Criterion | expect | Exits | Seconds (3 runs) | Last line | red_because matched / matches "" |
| --- | --- | --- | --- | --- | --- |
| structure | red | 1, 1, 1 | 0.0, 0.0, 0.0 | `DC1 structure: ['scripts/deadcode.sh: no --report option', 'scripts/deadcode.sh: no --baseline option', …` | yes / no |
| fixture | red | 1, 1, 1 | 0.0, 0.0, 0.0 | `missing DC1-1` | yes / no |
| baseline | red | 1, 1, 1 | 0.0, 0.0, 0.0 | `DC1 baseline: still lists ['protocol/invite.OpenSealed', …` (the six, and their comments) | yes / no |
| replay | red | 1, 1, 1 | 1.6, 1.6, 1.6 | `DC1 replay: exit 0, stale named [], other [], stderr ''` (the one-way check ignores `--baseline` and passes) | yes / no |
| deadcode | pass | 0, 0, 0 | 10.1, 2.9, 2.3 | `Finished in …` (the one-way check: green with the six stale lines, the defect) | n/a |
| lint-sh | pass | 0, 0, 0 | 1.9, 1.9, 1.8 | shellcheck clean | n/a |
| inventory | after-candidate | 1, 1, 1 | 1.5, 1.5, 1.6 | `ci: gh run list failed: … none of the git remotes … point to a known GitHub host`: executable; the scratch clone has no GitHub remote. In the block worktree: exit 0, 0 unfiled items | n/a |
| github | after-candidate | 1, 1, 1 | 0.0, 0.1, 0.0 | `candidate_run DC1: gates/DC1/GITHUB.md names no « run: <id> » line …`: executable | n/a |
| simplify-report | after-candidate | 1, 1, 1 | 0.0, 0.0, 0.0 | `DC1 simplify-report: no /simplify report`: executable | n/a |

## Witness half (B + D + prototype)

| Criterion | Exits | Seconds (3 runs) | Last line |
| --- | --- | --- | --- |
| structure | 0, 0, 0 | 0.0, 0.0, 0.0 | (silent) |
| fixture | 0, 0, 0 | 0.2, 0.2, 0.2 | `OK` (4 tests) |
| baseline | 0, 0, 0 | 0.0, 0.0, 0.0 | (silent) |
| replay | 0, 0, 0 | 1.6, 1.7, 1.6 | `DC1 replay: main's baseline fails, the six stale lines named` |
| deadcode | 0, 0, 0 | 2.9, 2.3, 2.4 | `✓ deadcode: the baseline is exactly the unreachable exported functions` |
| lint-sh | 0, 0, 0 | 2.0, 1.9, 1.9 | shellcheck clean |

Every `pass` and `red` criterion is green on the witness, so all are witnessed (each cap <= 600 s: required).

## Prototype evidence

- Real analyzer, x/tools v0.54.0, main's tree: 37 exported unreachable names, baseline 43, the 6 stale lines are
  exactly the DC1 six; no new name. The prototype against main's baseline: exit 1, the six named
  `✗ stale baseline line, now reachable or gone: …`, the `-whylive` hint on stderr.
- Hand mutants of the prototype, each run against `scripts/deadcode_test.py`: stale difference removed → DC1-1, DC1-4
  fail; new difference replaced by `empty` → DC1-2, DC1-4 fail; `exit 1` → `exit 0` → DC1-1, DC1-2, DC1-4 fail. 3/3
  killed.
- A first fixture used `queue.Pending` as an « unexported » name: the script counts it (the rule reads the last segment
  only, unchanged by DC1); the fixture now uses `queue.pending`.

## Caps (rule G-1; cap >= 1.5 x the longest of three green runs)

| Criterion | Longest green (s) | Cap (s) |
| --- | --- | --- |
| structure | 0.0 | 20 |
| fixture | 0.2 | 60 |
| baseline | 0.0 | 20 |
| replay | 1.7 | 180 (runs the analyzer: a cold build cache, DEP5r's cap for the same command) |
| deadcode | 10.1 (first run, cold) | 180 (DEP5r's cap) |
| lint-sh | 2.0 | 120 |
| inventory | 1.6 (worktree) | 60 |
| github | after-candidate | 180 |
| simplify-report | after-candidate | 20 |

Sum 840 s <= 900 s (`max_minutes = 15`). G-rules on the block worktree (`deadline_problem`, `spec_tests_problem`,
`gate_pkgs_problem`, `candidate_problem`): all None. G-5 (`freeze_problem`): « REHEARSAL.md is missing », expected
before the integrator's rehearsal; no `red_because` matches the empty string.
