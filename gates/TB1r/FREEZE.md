# TB1r — measurements before the freeze (2026-12-22)

TB1r supersedes `gates/TB1.toml`, frozen on branch TB1 (a60e4b9e) and never on main. Cause: the frozen census called
`glob.translate`, Python 3.13+; the CI image runs Ubuntu noble's Python 3.12.3 (`podman run localhost/inkwell-ci:local
python3 --version`), and `lint:clock` failed on candidate run 51014053541 with `AttributeError: module 'glob' has no
attribute 'translate'`. Replayed before the fix: the census on this tree inside the CI image fails with that error.

Delta from TB1's freeze set, everything else identical (criteria byte-for-byte apart from the lot paths
`gates/TB1r/*`, `candidate_run.py TB1r` and `gates/TB1r/SIMPLIFY.md`):
- `scripts/clock_bounds.py`: `glob_regex(pattern)` replaces `glob.translate`; the `glob` import goes.
- `scripts/clock_bounds_test.py`: class `TsGlobs`, three tests: the files an `import.meta.glob` reaches; a truth table
  recorded from `glob.translate` (19 patterns x 26 paths, 52 matching pairs) that `glob_regex` must decide on every
  Python, the CI image's 3.12 included; the table equal to `glob.translate` where 3.13+ is present (skipped on 3.12).
- the plan: section « TB1r » in « Census »; block PV1 (the general guard) in PROGRESS.

Replayed after the fix, inside the CI image (Python 3.12.3, the worktree and the repository's .git mounted read-only):
`python3 -m unittest scripts/clock_bounds_test.py scripts/clock_lint_test.py` → 61 tests OK (1 skipped: no
glob.translate on 3.12); `python3 scripts/clock_lint.py --check` → the census runs on the whole tree, its one problem
being the ledger's census digest (expected: the census file changed); after `--write-ledger`, 0 problems, and the
ledger differs from TB1's only in its `census` digest (1b64e055… → 8c6eb9df…): the 1 808 sites and 970 entries are unchanged, so the census
classifies the tree exactly as before. On the workstation (Python 3.15): `glob_regex` agrees with `glob.translate` on
the tree's 26 `import.meta.glob` patterns over its 931 frontend paths, 0 differences.

Mutants of `glob_regex` (12, each a one-line change, run against `TsGlobs` through `heavy.sh`): 11 killed (`*` or `?`
crossing `/`; a middle `**` needing one segment; a last `**` as one segment; negation dropped; hidden names excluded;
an unclosed `[` read as a class, which hangs; a leading `]` or a `!` not skipped; `re.escape` dropped; the separator
dropped). One survives, equivalent on the stated domain: a middle `**` spanning empty segments (`(?:[^/]*/)*`) differs
only on paths with `//`, which a normalized file path never has.

The measurements below are TB1's, unchanged: the census's cost is the same within noise (one regex build per pattern).

## TB1 (the superseded freeze), measurements

Tree: branch TB1 rebased on main `c2a1b3a9`, with the freeze set only, staged: `scripts/clock_bounds.py` (the census,
`--census` only), `scripts/clock_bounds_test.py`, `docs/plans/2026-12-22-tb1-clock-bounds.md`, `gates/TB1.toml`, this
file and `gates/TB1/REVIEW.md`, the TB1-TB1g lines of `PROGRESS.md`, `docs/objectif-en-cours.md`. Python 3.15 (mise),
Linux 7.3.7. Fifth revision, after two blind reviews, three rounds of re-checks and the first freeze rehearsal
(« Review » below). Every criterion command was run verbatim (the toml's `command` written to a file and run with
`bash`, from the tree's root), three times, inside `scripts/heavy.sh --timeout 400`; the duration is timed inside the
slot, so a wait for a slot is not counted. The base is main plus the freeze set (the index, `git write-tree` then
`git archive`, extracted outside every repository); the witness is the worktree.

**Split by role (round 5).** The first rehearsal (rule G-5, `scripts/gate.py --rehearse TB1`) refused the witness
because the lint prototype was appended to `scripts/clock_bounds.py`, a freeze-delta file. The census stays exactly as
frozen; the lint is `scripts/clock_lint.py` (`--check`, `--write-ledger`, `--base-ledger`, `--changed`), which imports
the census and never changes it. The gate's commands call it (`lint-spec`, `repo-check`, `structure`'s `lint:clock`
run string); the ledger's digest stays the census's, the classifier.

## The census on the freeze tree

`timeout 60 python3 -I scripts/clock_bounds.py --census`: 930 files scanned, 376 holding a site, ≈ 7 s at rest.

| Class | Go | Vitest | Playwright | Total |
| --- | --- | --- | --- | --- |
| liveness | 364 | 157 | 595 | 1 116 |
| cost | 63 | 38 | 29 | 130 |
| misuse | 162 | 39 | 89 | 290 |
| unattributed | 225 | 10 | 31 | 266 |
| fake | 677 | 5 | 0 | 682 |
| measure | 58 | 1 | 1 | 60 |
| interval | 89 | 45 | 1 | 135 |
| stub | 22 | 0 | 0 | 22 |
| relay | 45 | 5 | 5 | 55 |
| order | 2 | 0 | 0 | 2 |
| data | 412 | 0 | 0 | 412 |

Refused classes: 1 802 sites, 964 ledger groups (`scripts/clock_lint.py --write-ledger` on the witness). By slice: TB1a
63 sites in 28 files, TB1b 67 in 26, TB1c 589 in 128 (364 liveness, 225 unattributed), TB1d 793 in 139 (752 liveness
with the 5 synthetic runner defaults, 41 unattributed), TB1e 162 in 67, TB1f 39 in 21, TB1g 89 in 20. Liveness with a
value: 1 080 sites, 39 distinct values (5 s ×191, 60 s ×162, 10 s ×143, 30 s ×134). Waits on a runner's default: 180
(Playwright 106, Vitest 74). 425 sites reached through 42 relay helpers, 25 of them calls into product functions; 0
relays without a resolved call; 37 nesting violations; 60 derived from a product constant. Liveness by enclosing test:
854 sites in 420 tests of 187 files; 262 outside a test (Go 125, Playwright 102, Vitest 35; 7 in runner configs). Gate
caps 2 552 in 245 gates (639 without a green manifest, 10 rehearsed). The rebase on main (FR1 and the blocks merged
since) added 17 refused sites (+7 Vitest liveness, +4 Go cost, +6 Go misuse) against round 4's 1 785.

**Completeness, from outside the tool**: the `census` criterion's last step lists every Go test file and every
TypeScript test, spec and e2e module itself and checks that each line holding a time token is in the tool's
`accounted` export: « every time token of 930 scanned files is accounted », 0 files missing, 0 lines unaccounted.

**Precision**, by hand on a seeded random sample of 30 sites (Python `random.Random(20261222).sample` over the
census's non-gate sites), each read with its context: 28 right, 2 wrong, both fixed at the root in the freeze set
with a failing unit test first. The first,
`internal/transport/frame/progress_test.go:93`, `func (*deadlineBuffer) SetWriteDeadline(time.Time) error`, a fake
connection's method declaration taken as an I/O deadline: 17 such sites in the tree; a `func` line is a declaration,
never a call (`test_timer_shapes`, red at line 22, then green); liveness went from 1 042 to 1 025. The second,
`internal/transport/p2p/bulk_test.go:313`, a pacing `time.Sleep` inside `for b.Loop()` of a benchmark, counted as
misuse: rule 2 sends clock measurement to benchmarks, so a cost or misuse site inside a Go `Benchmark*` function is
`measure` (`bench`), a liveness bound there stays one (`test_benchmark_measures`, red with `cost`/`misuse`, then
green; a `census` fixture file freezes it): 5 sites in 3 files, cost 130 → 126, misuse 285 → 284. Checked by reading: the seven `fake` sites of the sample sit inside
`synctest.Test` bubbles or in helpers only bubbles call; the two `measure` sites are a `t.Fatalf` argument whose
condition (the line above) is itself classified; the two `unattributed` sites are configuration values (a keep-alive
interval compared with 30 s, a list of durations) — data, which the conservative class counts until a `clock-data`
marker says so; the nine sites on `func` lines that remain are one-line bodies or parameter defaults (`ms = 5000`),
real bounds.

**Round 3's new sites, by hand**: the 25 product calls (`WriteProgress` 20, 12 of them under fake clocks;
`EndChildren` 3; `openCsv` 2, a race on the product's default timeout) are bounds a test hands to product code; the
173 default waits wait on nothing but the default. Reading the 555 liveness sites first reported « outside a test »
found a defect: a Playwright test whose destructured parameters span lines (`test("…", async ({`, `browser,`,
`}) => {`) ended, for the indentation scan, at `}) => {`, so its body counted as outside. Fixed at the root with a
failing unit test first (`test_a_test_whose_parameters_span_lines_still_holds_its_body`): the test's call ends where
its bracket closes for good; 260 remain, each a helper, a hook, a `describe` body or a config.

Unit tests: `scripts/heavy.sh --timeout 60 python3 -m unittest scripts/clock_bounds_test.py`: 32 tests, OK.

## Each criterion: base (red for its `red_because`) and witness

The witness is the worktree: the freeze set as staged, plus the implementation's files, none of them in the freeze
delta: `scripts/clock_lint.py` (the lint), `testdata/clock-bounds-legacy.json` (1 802 sites in 964 groups, carrying
the census's digest), `testdata/clock-bounds.json` (no rows, factors `{"contention": 2, "host": {}}`), `mise.toml`
(`lint:clock` running `python3 -I scripts/clock_lint.py --check`, in `pregate` and `ci:checks:image`; the census's
tests in `test:py`), the rule's sentence in `docs/engineering-principles.md`, and five entries of
`gates/guard-overrides.json` (« Review », round 5). The git path of the lint (bases from `scripts/guard-bases.sh`) is
proven by `lint-spec`'s seven git fixtures, built with plumbing in temporary repositories.

| Criterion | Cap | expect | Base: exit; seconds (3 runs) | Why (the `red_because` matched) | Witness: exit; seconds (3 runs) |
| --- | --- | --- | --- | --- | --- |
| plan | 20 | pass | 0; 0.04, 0.04, 0.04 | the plan's eleven sections and seven slices | 0; 0.04, 0.04, 0.04 |
| census | 60 | pass | 0; 7.54, 6.78, 6.37 | the fixture sites classify as frozen; every time token of 930 files accounted | 0; 8.12, 9.83, 10.71 |
| py-tests | 60 (heavy.sh's own) | pass | 0; 0.13, 0.11, 0.11 | 32 census tests | 0; 0.15, 0.12, 0.12 |
| lint-spec | 120 | red | 1; 0.05, 0.05, 0.05 | « TB1 lint-spec: no scripts/clock_lint.py » | 0; 3.82, 6.12, 10.35 (59 of 59) |
| repo-check | 30 | red | 1; 0.00, 0.00, 0.00 | « TB1 repo-check: no scripts/clock_lint.py » | 0; 7.11, 6.68, 9.45 « 0 problem(s) » |
| ledger | 30 | red | 1; 0.05, 0.04, 0.04 | « TB1 ledger: no testdata/clock-bounds-legacy.json » | 0; 6.45, 6.48, 9.22 « 1802 sites in 964 entries » |
| structure | 20 | red | 1; 0.05, 0.04, 0.04 | « TB1 structure: [… lint:clock … » (no task, pregate and `ci:checks:image` without it, test:py without the tests, the rule not in the principles, no table) | 0; 0.04, 0.04, 0.04 |
| github | 180 | after-candidate | 1; 0.06, 0.05, 0.05 | runs on the base (`GITHUB.md names no « run: <id> » line`); judged after the candidate run (G-4) | — |
| simplify-report | 20 | after-candidate | 1; 0.03, 0.03, 0.03 | run after the review (as FR1), not judged on the base | — (written at step 3) |

`inventory` is no longer a criterion: on the rehearsal's base tree `gh run list` has no GitHub remote, so it could only
be red for a reason outside TB1; pregate runs it before every push and the gate's start, and `structure` pins that the
slices are filed in `PROGRESS.md`. Caps: every cap is at least 1.5 × the longest of its three runs (FR1, § 4.6), the
witness's last series under load average 6.7; the tightest ratio is `repo-check` (30 s against 9.45 s, 3.2×), then
`ledger` (30 s against 9.22 s, 3.3×) and `census` (60 s against 10.71 s, 5.6×). Sum 540 s ≤ `max_minutes` 10.

Each witness refusal names the intended cause (verbose replay of `lint-spec` on the final witness): `new-*` one line
at the site, with `via within` for the relay call and `default-test-timeout` and `default-hook-timeout` at
`vite.config.ts:2` for the runner defaults; `new-unattributed` names the token's line and the class;
`data-marker-on-site` « clock-data marks a site »; `row-subject-test` names `TestA` for both marked sites (« not among
the row's measured subjects »), `row-subject-test-named` passes; `marked-helper` « the site is outside a test » at
`p/n_test.go:11`; `ledger-grew`, `transfer-no-reason`, `transfer-unbalanced`, `transfer-classifier`,
`transfer-classifier-changed-file`, `git-ratchet`, `git-t3-no-reason` and `git-t3-real-at-base` « the ledger only
shrinks », with the three rules named, `git-t3-new-token` « T3 admits up to 1 at the base », while `transfer-conversion`, `transfer-classifier-reason` and `git-t3-flip`
pass; `git-main-judged` refuses the last commit on main through `HEAD~1`; `git-no-main` « neither main nor
origin/main » from `guard-bases.sh`; `git-bootstrap` passes with « predates the ledger »; `ledger-digest` « rewrite it
with --write-ledger »; each `row-*` case its row and field; `row-derived` passes and `row-derived-constant` names
`invite.TicketTTL`; `count-poll-differs` names 500 (50 × 10 ms); `nesting-*` « nesting ». The only extra lines are
consequences of the same fault: `row-image` and `row-value` also report the floor or the site's literal,
`row-derived-constant` the site's bound, `unknown-marker` the site then undeclared.

## Rules G-1 to G-4

`python3 -c "…[print(f, getattr(gate, f)('TB1', c, pathlib.Path('.'))) for f in ('deadline_problem',
'spec_tests_problem', 'gate_pkgs_problem', 'candidate_problem')]"` through `scripts/heavy.sh`: all four `None`. `timeout 120 python3 -I scripts/inventory.py`: « 0 unfiled item(s) ».
`gate-guard` on the witness (`scripts/gate-guard.py --base HEAD`, and the same inspection against main plus the new
freeze delta): pass with the five overrides of round 5.

## Review

Two blind reviews of the first draft (Opus: 12 findings; Codex `gpt-6-luna`: 5 points), both REVISE. Where each is
answered:

| Finding | Change | Where |
| --- | --- | --- |
| Opus 1, Codex 2: bounds through helper parameters | relay propagation: each call of a helper whose parameter reaches a site is a site (`via`) | tool `go_relays`/`ts_resolve`; plan « Census »; gate `census` fixture, `lint-spec` `new-relay-call` |
| Opus 2, Codex 2, Codex 5: missed shapes and files | primitives, not shapes: `SetDeadline` family, `.Sub()`, `.Seconds()`/`.Milliseconds()`, tuples, elapsed passed on, `Reset`, `…Cause`, `Date.now()-t0`, `expect(took<X)`, `setInterval`, imported sleepers, `node:timers/promises`, test-only packages and modules; token-accounting invariant with the `unattributed` class; « What the lint guarantees » | tool; plan « Census », « What the lint guarantees »; gate `census` (41 fixture sites, the outside accounting check) |
| Opus 3: runner defaults | synthetic sites under TB1d | tool `ts_config_sites`; plan « Census », « Slices »; gate `census`, `lint-spec` `new-runner-default` |
| Opus 4, Codex 4: slicing against the ratchet | transfer rule T1 (conversion) and T2 (classifier change), each with a reason | plan « The lint »; gate `lint-spec` six `transfer-*` cases |
| Opus 5, Opus 9, Opus 10: rows | `subjects` cover every marked file; count × step; derived rows; non-literal through declarations; evidence schema recomputed; field cases; measurement budget | plan « The declared-bounds table », « Measuring on the CI image »; gate `lint-spec` `row-*`, `count-poll-*` |
| Opus 6, Codex 1: p99 × 3 | α = 10⁻³; order statistic at N ≥ 999, Cantelli below; measured host factor; named contention 2; tiers weighed | plan « The floor of a declared bound »; gate `lint-spec` `row-floor`, `row-host`, `row-contention`, `structure` |
| Opus 7: base ledger | `scripts/guard-bases.sh`, fail closed, git fixtures | plan « The lint »; gate `lint-spec` `git-*` |
| Opus 8, Codex 3: never-refused classes | interval only linked to a failing deadline; AfterFunc by its body; order not a cost; elapsed uses followed | tool; plan « Census »; gate `census` fixture |
| Opus 11: nesting | rule 4 and the lint check | tool `ts_outer`, `go_test_timeout`; plan « The rule », « The lint »; gate `lint-spec` `nesting-*` |
| Opus 12: sources and 708/40 | 61266 corrected, tiers cited, statistics sources added; numbers recomputed | plan « Sources », « Census »; this file |

**Round 3.** Both re-checks of round 2 said REVISE (Opus: 4 and 5 partly resolved, new N1-N4; Codex: points 1, 3, 4):

| Finding | Change | Where |
| --- | --- | --- |
| Opus N1: Vitest waits | `vi.waitFor`, `vi.waitUntil`, `expect.poll` and global timers are primitives; defaults 1 000 ms (Vitest source) and the Playwright config's `expect.timeout`; `wait-timeout-arg`, `poll-default`, `fake` under fake timers | tool; plan « Census »; gate `census` fixture `frontend/src/w.test.ts` and the outside check |
| Opus 4, N2: T2 read as liveness-only | T2 for every refused class, stated; its case grows a misuse group | plan « The lint »; gate `lint-spec` |
| Opus N3: the per-file virtual proof flips | T3 (unattributed growth where the file read no clock at the base, read by `git show`), the asymmetry stated | plan « Census », « The lint », « What the lint guarantees » 5; gate `git-t3-*` |
| Opus 5: subjects per file | subjects `{file, test}` (`*` allowed), the site's enclosing test checked; a marked site outside a test refused unless in a config | tool `test` field; plan « The declared-bounds table »; gate `row-subject-test*`, `marked-helper` |
| Opus N4: α per row | α per subject test, the suite budget (415 tests, ≈ 0.4 at U) and what keeps CI green stated | plan « The floor of a declared bound » |
| Codex 1: completeness claimed, not bounded | a closed list of eight things the lint does not guarantee | plan « What the lint guarantees » |
| Codex 3: unresolved relays | `relay-uncalled` (unattributed) for a relay no call reaches; one-line bodies scanned | tool `go_relays`, `ts_sites`; gate `census` `p/f_test.go` |
| Codex 4: test calls into shared product code | product relays (Go package functions, shared TS module functions), each test call a site | tool; plan « Scope », « Bounds that travel »; gate `census` `r/wait.go`, `q/d_test.go` |

**Round 4.** Codex ACCEPT; Opus REVISE on two points:

| Finding | Change | Where |
| --- | --- | --- |
| Opus N5: T3 admits any new unattributed token | T3 capped at the tokens that flipped: the base content is classified as if it read the clock (`census(root, as_real=…)`) and each group may grow up to that count | tool `census`/`go_sites`/`go_scan_file` (`as_real`), unit test `test_as_real_counts_a_base_files_tokens_as_if_it_read_the_clock`; plan « The lint » (T3), « What the lint guarantees » 5; gate `lint-spec` `git-t3-new-token` (refused, « up to 1 at the base »), `git-t3-flip` still passes |
| Opus N6: `toPass`'s default | the plan says it: default 0 (Playwright 1.64.1, `options.timeout ?? expectConfig().toPass?.timeout ?? 0`), bounded by the test's timeout, declared by `expect.toPass.timeout`; a bare `toPass()` is `pass-default` (none today); the 106 default waits are all `expect.poll` | plan « Census », class table, « Sources »; `PROGRESS.md` TB1d |

**Round 5: the first freeze rehearsal** (FR1 merged, rule G-5; 12 findings, two causes, both from the spec predating
FR1):

| Finding | Change | Where |
| --- | --- | --- |
| 10 × « expect must be one of pass, red, after-candidate » | every criterion carries `expect`; each `red` a `red_because` checked against the base's log (all match); `github` `after-candidate` as in FR1's gate; `inventory` removed (needs GitHub, which the base tree lacks; pregate runs it; `structure` pins the filing) | `gates/TB1.toml`; this file's criteria table |
| witness: freeze-delta failed (`scripts/clock_bounds.py` differs) | split by role: the census stays as frozen, the lint moves to `scripts/clock_lint.py` (imports the census); the gate's `lint-spec`, `repo-check` and `structure` call it, `lint-spec` and `repo-check` red with a named reason when it is absent | `gates/TB1.toml`; plan « Census », « The lint », « Slices » |
| witness: gate-guard failed (`scripts/clock_bounds.py`, `mise.toml` tasks `pregate`, `ci:checks:image`, `test:py`, the rewritten `test:py` run line) | `scripts/clock_bounds.py` no longer changes; the four `mise.toml` findings and the new gate dependency `scripts/clock_lint.py` get five overrides in `gates/guard-overrides.json` (decision: the plan), each a check added, nothing removed, no timeout touched, as FR1 did for its `test:py` line; to review before merge | witness only |

The full response, finding by finding, is the worker's report to the integrator.

## Not measured, and why

- `github` and `simplify-report` green: they need the candidate run and the review.
- A green `repo-check` against main's ledger through `guard-bases.sh` on the real repository: main has no ledger
  before TB1 merges, so on TB1 itself the base « predates the ledger » by design; `lint-spec`'s git fixtures prove
  the default path (ratchet, last commit on main, no main, bootstrap).
- Rows with real evidence: the table is empty at TB1; the first rows and the host factors come with TB1c and TB1d,
  and `lint-spec` proves the recomputation on fixture evidence.
