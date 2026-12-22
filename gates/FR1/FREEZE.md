# FR1 — freeze notes

Base: `9799211d` (main, P2PT2 merged). Plan: `docs/plans/2026-12-21-fr1-freeze-rehearsal.md`. FR1 predates its own rule
G-5 (its gate runs from the merge-base's `gate.py`, which has no G-5), so its rehearsal is by hand, here, with the
procedure of plan § 4.5: a base half on B + D outside the worktree, a witness half on the prototype in the worktree.

## Base half (B + D, every criterion verbatim, 2026-12-22)

B = `9799211d`, D = `gates/FR1.toml`, `gates/inventories/FR1.toml` (schema 2, SHA-256 `1528afa3…3651a7`, pinned in
`fixtures`),
the plan; tree at `${XDG_CACHE_HOME:-~/.cache}/inkwell/rehearse/FR1/base`, built by `git clone --shared --no-checkout`,
`read-tree`, `git archive`, refs `main` and `origin/main` pinned to B, removed afterwards.

| Criterion | expect | Exit | Seconds | Last line | Reason matched / matches "" |
| --- | --- | --- | --- | --- | --- |
| structure | red | 1 | 0.0 | `FR1 structure: ['scripts/gate.py: no --rehearse argument', …` | yes / no |
| py | red | 1 | 0.0 | `missing FR1-1` | yes / no |
| mutants | red | 1 | 90.6 | `FR1 mutants: catalogue ids/kills [], expected [...]` (after its heavy.sh slot: the time is the slot wait, which the base half's script does not separate) | yes / no |
| runner-tests | pass | 0 | 22.7 | `OK` (89 tests; a loaded machine) | n/a |
| heavy-cap | red | 1 | 0.0 | `missing test_wait_file` | yes / no |
| fixtures | red | 1 | 0.0 | `FR1 fixtures: no --rehearse-fixtures mode in scripts/gate.py` | yes / no |
| github | after-candidate | 1 | 0.1 | `… gates/FR1/GITHUB.md names no « run: <id> » line …`: executable | n/a |
| simplify-report | after-candidate | 1 | 0.0 | `FR1 simplify-report: no /simplify report`: executable | n/a |

## Witness half (the prototype in this worktree, uncommitted)

The prototype: `scripts/gate.py` (rule G-5 `freeze_problem`, `freeze_delta`, `--rehearse [--at]`, `--check-freeze`,
`--preflight`, `--prune-rehearsals`, `--rehearse-fixtures`, the record and trailer with `waited=` read from the run's
wait file as the union of its pid-keyed intervals, the phase deadline that counts work only with at most
`max_minutes` of waits credited, a phase stopped `slot-starved` past that, reuse of results without a finding only,
`queue_free` anchored on `heavy.sh [--exclusive] --timeout`, `REHEARSE_INPUTS` and `REHEARSE_SETUP` with `pnpm install
--offline`), the wait file of `scripts/heavy.sh` (`INKWELL_HEAVY_WAIT_FILE`, pid-keyed lines, closed by `cleanup()` for
a job that never ran; `test_wait_file` and `test_wait_file_closes_every_wait` in `scripts/heavy_cap_test.py`), tests
FR1-1 to FR1-20 in `scripts/gate_rehearse_test.py`, the 33
mutants of `scripts/gate_rehearse.mutants.toml`, the refusals of `.claude/hooks/gate-freeze.sh`, and G-5 turned off
beside G-4 in the six runner tests whose fixtures have no project history.

Measured 2026-12-22, each criterion verbatim, the heavy.sh slot wait read from a wait file the measuring script set
(`INKWELL_HEAVY_WAIT_FILE`) and left out:

| Criterion | Exit | Measures of work (s) | Notes |
| --- | --- | --- | --- |
| py | 0 | 27.6, 27.5, 27.6; witness half 27.5 of work (443.1 s, 415.6 s of it waiting for a slot) (20 tests) | the witness run's wait file, live: `queued 2084281 1797900267493321`, then `2084281 415.595290`, left out; cap 45 |
| mutants | 0 | 154.9, 182.1, 155.5; witness half 154.6 | control run green, 33 mutants each killed by a FAIL of its named test, run alone; inner cap 60 s; cap 280 |
| runner-tests | 0 | 10.4, 11.5 (2026-12-21); witness half 10.7 (89 tests) | `run_until` changed (its `extension`): the guard is green |
| heavy-cap | 0 | 28.0, 28.0, 28.0; witness half 28.0 (6 tests) | cap 45; the other heavy.sh tests (`heavy_git_env`, `heavy_scope`, `heavy_tmpdir`, `scratch`, `codex_guard`): 37 tests OK |
| fixtures | 0 | 28.7, 28.8, 29.6; witness half 30.1; 67.9 (Opus review 6, no slot wait, load average 6); 34.4 (D.4, load average 2.5) | 13 fixtures, none failed, each defect caught on its signature; earlier runs of 42.9 s and 59.0 s (2026-12-22) are covered too; CPU contention is not discounted, so the 67.9 s measure counts: cap 105 (>= 1.5 x 67.9 = 101.9) |
| structure | 1 | 0.0 | only the wiring of plan § 8: pre-commit, pregate, `test:py`, the two method lines, the new-gate skill |
| github, simplify-report | 1 | 0.0, 0.0 | after-candidate: executable, not witnessed |

So every witness obligation of FR1 is met except `structure`, which waits for the wiring (plan § 8); FR1's freeze
records it as a known open witness obligation, not as a pass.

Superseded measures of this prototype, kept for the record: `py` 6.4, 6.5, 6.5 s (19 tests), then 11.0 s (20 tests,
before the wait-file and deadline cases); `mutants` 148.3, 148.0, 148.1 s (22 mutants, each on the whole suite), then
274.8, 276.1, 279.8 s and 312.8 s verbatim under load, past its cap / 1.5 (300 s of a 450 s cap): FR1's own cap rule
caught it, the fix ran each mutant on its named test alone (38 s with 25 mutants), then 94.4, 94.0, 90.2 s (30
mutants, cap 150); `py` 20.1, 20.1, 20.9 s (cap 40); `heavy-cap` 17.8, 17.6, 17.8 s (5 tests, cap 30); `fixtures`
30.8, 32.5, 32.2 s, then 41.3, 42.9, 42.6 s.

Found while prototyping (each fixed in the plan, the gate or the code before these measures):
- two criteria with the same command shared one key and one log: the key now carries the criterion's id;
- the witness digest included the toml, so a toml edit reran every witness criterion: the digest leaves the toml out,
  as D's key part does (FR1-18);
- the draft's retention (logs deleted by the first passing gate run) would have refused every second gate run of a
  lot: logs stay, pruned after 30 days;
- the mutants' kill rule refused a mutant that FR1-7 did catch, because another test errored: the rule now asks that
  the named test fail on an assertion and not error;
- `structure` required `freeze_problem(lot, config, root):` exactly, which an extra keyword parameter breaks; it now
  accepts `freeze_problem(lot, config, root` followed by `,` or `)`;
- the base tree builder pinned `main` only, where the fixtures pin `main` and `origin/main` apart (DEP3 reads
  `origin/main`): it now takes the refs to pin;
- the cap check counted heavy.sh slot waits (review 3, finding 1): first `heavy-wait=` lines read from the output,
  which a criterion could forge, now a wait file only the outermost heavy.sh writes (review 4);
- the first wait file was written only once the slot was held, so a wait longer than the phase's remaining budget
  still killed the job in the queue (FR1-7's first run: every criterion `exit deadline`): heavy.sh now writes
  `queued <epoch µs>` when it starts waiting, and the runner counts a pending wait up to now;
- FR1-6's timing regexes allowed 0.9 s only where the runs took 1.0 s on a loaded machine: they accept 0.9 or 1.x s,
  the threshold (cap / 1.5) unchanged;
- the `heavy-cap` criterion first expected its named test to fail on the base, but the test file is not in D (as for
  `py`): it checks for `test_wait_file` first, red on « missing test_wait_file »;
- D.3 round: the control run of `mutants` (the whole suite, 27.6 s) sat under an inner 30 s cap: now 60 s;
  `test_wait_file_closes_every_wait` first took 40 s, its exclusive case blocked behind a killed sleeper whose child
  still held the slot lock: the cases were reordered (10.5 s); its killed-in-the-queue case first saw an exclusive
  sleeper's own `queued` line and signalled the job before its traps were set (exit -15): the sleepers run without the
  variable;
- measuring under a coordinator hold: `timeout` puts its child in its own process group, so killing the measuring
  script's group left the next `mutants` run going; it was stopped by signalling `timeout` itself (a run interrupted,
  not a measure kept).

## heavy.sh wait file

`scripts/heavy_cap_test.py` on the real heavy.sh with a private `XDG_RUNTIME_DIR` and `INKWELL_HEAVY_SLOTS=1`:
- `test_wait_file`: a job queued behind a sleeper writes `queued <pid> <epoch µs>` then `<pid> <wait>` (> 1 s); a job
  that did not queue writes nothing; `--exclusive` always writes both; a nested call (`INKWELL_HEAVY_HELD=1`) writes
  nothing; no command sees `INKWELL_HEAVY_WAIT_FILE`;
- `test_wait_file_closes_every_wait`: an exclusive job refused on load (exit 75) closes its line; two concurrent calls
  (two slots, both held by an exclusive sleeper) write one pair each, under their own pids; a job killed in the queue
  (exit 143) closes its line from `cleanup()`. With that `cleanup()` line removed by hand, the test fails (`1 != 2 :
  ['queued 1855731 …']`), then heavy.sh restored byte-identical.

Live, on this machine: the witness half's `py` held `queued 2084281 1797900267493321` in its wait file while it waited,
then `2084281 415.595290`. `shellcheck -x` clean.

## pnpm offline (review 3, finding 3)

`pnpm install --frozen-lockfile --offline` in a scratch copy of `frontend/` (package.json, lockfile, workspace file,
patches): exit 0 in 0.28 s from the store; with an empty `--store-dir`: exit 1, `ERR_PNPM_NO_OFFLINE_TARBALL`, which the
base half reports as « base tree set-up failed ».

## Base tree with the frontend (review 2, finding 1)

WK1's `fe` criterion (`timeout -k 10 700 mise run fe:check`) on B + D in the base tree outside the worktree, nothing
linked: tree 1.0 s, `pnpm install --frozen-lockfile --offline` from the store 0.5 s, then `fe:bindings`,
`sidecar:fetch` (« rebuilt from the download cache ») and the check: exit 0 in 539.1 s, 2 692 Vitest tests passed,
including a heavy.sh slot wait while other heavy jobs ran; `mise config ls` from the tree lists only the global config
and the tree's own `mise.toml`; 481 MB.

## Static rules

G-1 to G-4 (`deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem`, `candidate_problem`): no problem. Caps
815 s within `max_minutes = 14` (840 s): structure 20, py 45, mutants 280, runner-tests 120, heavy-cap 45, fixtures 105,
github 180, simplify-report 20 (rechecked after D.4: G-1 to G-4 None). Rule G-5 of the prototype refuses FR1 itself while `FREEZE_RULE_BASE` is today's main: it becomes
FR1's freeze commit as it lands on main, which holds `gates/FR1.toml` (plan § 4.3, § 8); blocks frozen on branches
before it (RDV1, P2PT3) rehearse with `--rehearse --at` (PROGRESS.md).
