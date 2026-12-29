# Pitfalls by tool

Known traps that concern one tool, moved out of `CLAUDE.md` « Pièges connus » (block CMD1, 2026-12-20) so that every
session does not re-read them; the traps that matter at any time stay there. Each section says when to read it. These
rules bind as much as those of `CLAUDE.md`.

## Native measurement

Read before running or judging a native performance measurement, or blaming a failure on load.

- A native measurement on a loaded machine (CI in parallel: "cadence slower than nominal"): run it again at rest, do
  not conclude; more generally, never attribute a failure to load without a reproduction at rest
  (`scripts/heavy.sh --exclusive`) (2026-11-15).

## Mutation testing (gremlins)

Read before running `mise run mutate:go` or `mise run done` (step 5), or judging a mutation score.

- gremlins marks the conditions of a `case` as "not covered": check with a manual mutation before writing a test.
- Its timeout is a multiple of the coverage run: without `GOFLAGS=-count=1` (set by `mutate:go` and `done`), the test
  cache makes that run instant and every mutant ends "timed out"; timeout coefficient 10.
- Each test binary is capped at 1.8 GB by `scripts/memcap.sh` (4 workers under the 8 GB of `heavy.sh`: a mutant that
  allocates without end fails alone); `done` refuses a run where more than 10 % of the mutants time out (they leave
  the score and can hide survivors).
- The `protocol` module is mutated from `protocol/` (`mutate:go` from the root does not see it; `done` does it).
- `scripts/block_done.py` streams the output of gremlins line by line; `scripts/watch-log.sh` reports the steps, the
  score per package and the mutant count.

## Gates

Read before writing a gate (`gates/<lot>.toml`) or running `mise run gate`.

- A gate has a deadline (`max_minutes`, rule G-1 of `scripts/gate.py`): the sum of the `timeout` caps of its criteria
  must fit in it, which a "whole suite" criterion does not (`fe:check` takes 307 s alone); the older gates are listed
  in `gates/legacy-no-deadline.txt`, a closed list.
- `gate -- --resume` can re-run more than the missing criterion: every gate, resumed or not, is launched detached
  (`CLAUDE.md` « Tâches longues »), never under a foreground `timeout`; after a stop,
  `rtk proxy pgrep -af 'go test|[.]test'`, then stop by PID (2026-12-03).
- `gates/guard-overrides.json` is indexed by content hash: changing a covered file needs a new, justified entry; every
  later edit of that file (a /simplify pass, a review fix, a marker comment) stales the id. The guard runs with two
  bases: the merge-base with main (`gate.py --base-guard`, the pre-push pregate) and the block's freeze commit (the
  rehearsal's witness half, the merged main), where the block's gate exists and its NEW scripts are dependencies too:
  write their overrides before `--rehearse`. `python3 -I scripts/guard_reid.py <decision> --freeze <commit>` adds, for each
  uncovered finding, an override at the current id on that base (a copy of the block's override of the same file and
  kind: the two bases give one file two ids, so nothing is moved between them; TB2b) and gives the guard's verdict by
  exit code; the finding kinds
  differ (« gate dependency changed », « timeout increased » — a marker appended to a `timeout=` line counts as one),
  never read a verdict from a filtered grep (TB1c1, 2026-12-29).
- `scripts/candidate.sh <name>` refuses an existing `candidate/<name>` (« already exists », exit 1): one name per
  run (`TB1c1`, `TB1c1-2`, …); a monitor on its log matches `exit` and « already » (TB1c1, 2026-12-29).
- The reports `gates/*/*.md` are versioned, only the raw logs stay ignored; a gate (`gate.py`) clears only the
  evidence of `gates/<lot>/` and keeps its `*.md`.

## Candidate runs (rule G-4)

Read before merging a block or pushing to `main`.

- A block that changes a path outside the closed list of `classify()` in `scripts/gate.py` (its gate file and its evidence, the
  ledger of deferred obligations, `PROGRESS.md`, `docs/exigences.md`, `docs/autonomous-decisions.md`; prose counts,
  tests read it) merges only after a GitHub run of its candidate branch that is green at the first try, on the exact
  tree.
- The tool: `scripts/candidate.sh <bloc> [commit] [N]`, one branch per run until CA1a, when `ci.yml` cancelled the
  runs of a same branch; then the criterion `scripts/candidate_run.py <bloc>` (rule G-4 of `scripts/gate.py`, CYC1 and
  CYC1r).
- CG4: `classify()` also accepts any gate's evidence, `gates/L.json` and `gates/L/<name>.md` (one level) for a lot `L`
  whose `gates/L.toml` exists, so a companion gate (NC2 with NC2m) or stacked blocks share one candidate run. Never
  exempt: another lot's `gates/L.toml`, `guard-overrides.json`, nested or non-`.md` paths (`gates/inventories/*.toml`
  is read by CI). Since CG5 the push (`--pre-push`) applies the same rule, `gates/L.toml` read in the run's head,
  so `main` taking another gate's evidence after a block's run no longer refuses its push. Since CG6 one classifier
  (`gate.classify`) serves every caller, each naming one owner: a lot owns only its gate file and its evidence grammar
  (never other code under `gates/<lot>/`), another lot's gate file is code at the push too, and a companion frozen after
  a shared run names that run in its own `GITHUB.md`.
- The pre-push hook checks it again at the push to `main` (CYC1b; since MQ2 through `scripts/prepush_plan.py`, which
  calls `candidate_run.push_verdict`): `main` only takes a tip tested as is, so a plan or a fix of a block goes on its
  branch before its candidate run. The same for a retrospective tooling fix after a merge (`c4b97fd3`, 2026-12-29,
  refused at the push): it goes on the next block's branch and rides its run, never alone on `main`.
- Since MQ2 the hook runs only what the push still needs: `ci:publish` (`lint:actions`, gitleaks over the pushed
  commits) for a candidate push, `ci:core` for a push to `main` that the runs proved from a clean tree equal to the
  tip (the netsim proven by the run), the full CI otherwise; `INKWELL_PREPUSH_FULL=1` forces the full CI.
- Why: the local machine shows neither AppArmor, nor arm64, nor the WebKit and the machines of the CI (SB2a1; 4 of the
  6 failures of `main` from 16 to 20 December 2026).

## Worktrees and deleting directories

Read before creating, merging or removing a worktree, or deleting any directory.

- About 1 GB each (global OOM, 2026-11-12): at most one per active block, about three checkouts in all (method v2,
  rule 1); the worktree of a block is removed as soon as the block is merged.
- `scripts/worktree.sh <bloc> [base]` creates one with `mise.toml` trusted, `mise.local.toml` linked and the sidecars
  fetched, locked from birth (`git worktree add --lock`, ORC2); only the integrator removes it, with
  `scripts/worktree.sh --remove <bloc>` (archive under `~/inkwell-archive`, then `remove --force --force`, branch
  deleted once merged). `.claude/hooks/worktree-guard.sh` (Claude, Codex) and `opencode.json` refuse every other `git
  worktree unlock|remove|move` and a twice-forced `add` (it re-adds a locked path unlocked), since a lock is advisory:
  on 2026-12-12 an unattended agent ran `git worktree unlock` on CI5's hand-set lock; `prune` stays allowed (it never
  touches a locked entry).
- Before declaring a file or a decision lost, search the archive (`~/inkwell-archive`, by worktree id) and the agent
  sessions: `orca-ide search '<words>' --since <iso>` (full text of every agent session on the host). The PR1 « lost »
  alarm of 2026-12-12 was false (ORC4, 2026-12-29).
- Before removing a worktree or a directory, list the ignored files too (`git status --porcelain --ignored`):
  "ignored" does not mean "regenerable" (2026-11-08); uncommitted changes are archived outside the repository first.
- A block is committed on its branch in its worktree (`pre-commit-simplify.sh` judges the repository that `git -C` or
  `cd` targets), rebased on `main`, then merged with `git merge --ff-only` from the main tree (CA1c, 2026-12-11);
  `port-worktree.sh` is retired: its `--3way` patch lost W80/W81.

## Netsim

Read before writing the gate of a block that touches the arrival of a device, the invitation or synchronisation.

- That gate contains the network-simulation scenario concerned (`e2e:netsim:impaired`, `NETSIM_SCENARIOS`) (PC1b).

## Property-test failures (`testdata/rapid/`)

Read before cleaning a tree after a red property-test run.

- `testdata/rapid/` holds **versioned** failure cases, replayed as non-regression: never delete the directory; remove
  only the untracked files a red run just created (`git clean -n -- <dir>` first) (2026-11-16).

## Tests

Read before writing a test double or a peer message in a test, or accepting tests an agent rewrote.

- Simulated I/O stream: `io.BytesIO`, never a `MagicMock` whose `read()` always returns the same value
  (`shutil.copyfileobj` loops forever; `/tmp` is a tmpfs, so in RAM; 2026-11-08).
- Peer messages built in a test: `encodeCBOR` of `@inkwell/protocol`, never `cbor-x` (tags refused by the profile);
  `targetId` everywhere.
- Tests rewritten by an agent can lose a check without any test turning red: the Opus review replays against the new
  suite the mutants the old one killed (E2E3g, 2026-12-03).
- A test, or a script it runs, may run git in a temporary directory: it is safe only under `scripts/heavy.sh`, which,
  entered from outside a job, drops every inherited `GIT_*` but the trace and debug switches (GE1); inside a job a
  nested call keeps what the job set. git honours `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`… before the working
  directory, and a hook exports them: on 2026-12-21 an exported `GIT_DIR` made `refbuild_test.py` overwrite the main
  checkout's index. `heavy-guard.sh` admits test runners through heavy.sh only (no bare `systemd-run`, no `memcap.sh`),
  but cannot see a runner inside quotes, a here-document or a runner script, nor guard opencode, Gemini or a person:
  there, run through heavy.sh by hand and never export `GIT_DIR`. A tool that runs git on another repository outside
  the harness clears `git rev-parse --local-env-vars` itself (`refbuild.py`, `pkg/selftest.sh`, `.githooks/pre-push`).
- A helper process a test starts must not outlive the test while holding its stdout or stderr: a runner that captures
  them (`capture_output=True`: the clock harness, a gate criterion) waits for the last writer to close them. A shell
  `sh -c 'echo … > fifo; sleep 30'` killed at cleanup leaves the `sleep` behind for 30 s: TB2b's first measurement
  took a minute per run for a 2-second file (2026-12-29). Write `exec sleep 30` (the kill reaches the sleep), or point
  the helper's output at `/dev/null`, and time one `drive` of the file with captured output before a 99-run measure.

## Automerge

Read before touching the CRDT code of the webview.

- Traps of Automerge and automerge-repo (derived actors, `source` always "change"): skill `inkwell-stack`.
