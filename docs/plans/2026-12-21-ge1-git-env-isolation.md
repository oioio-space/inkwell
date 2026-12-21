# GE1 — git in tests never writes into an inherited repository (2026-12-21)

Tier: light (tooling). Gate: `gates/GE1.toml`. Born from an incident during the NC2c draft (`PROGRESS.md`, GE1 entry).
Revision 1 (same day): the boundary moved from each test module to `scripts/heavy.sh`, after the Codex review
(`(scratch)/ge1-review-worker.md`, REVISE) and the integrator's decision.
Revision 2: the Opus review (`(scratch)/ge1-review-claude-opus.md`, REVISE): the guard admits heavy.sh
only, clearing only where heavy.sh is entered from outside a job, the uncovered set stated, `--timeout` and
`--exclusive` tested.
Revision 3: the second Opus round: `scripts/gotest-caged.sh` (a bare systemd-run cage) retired and the
goroutine-leak-check skill moved to heavy.sh; the guard reads each command on its own, sees a runner behind any `*.sh`
wrapper and behind `systemd-run` options with a separate value, and admits only when heavy.sh is one of that runner's
own wrappers (no substring); a runner under heavy.sh that exports `GIT_DIR` itself named; the CI host exception stated.

## Need

On 2026-12-21 a scratch runner exported `GIT_DIR` towards the main checkout, then ran `scripts/perf/refbuild_test.py`.
Its fixture runs `git -C <tmp> init`, `add -A`, `commit`: git locates the repository from `GIT_DIR` before the working
directory or `-C`, so the three commands wrote into the main repository (index overwritten, 4 entries; `.git/config`
reinitialised; repaired with `git read-tree HEAD`).

The defect is not one test. Grep of 2026-12-21 (`d4dd9b44`):
- 27 `scripts/**/*_test.py` modules build a git argv themselves (41 sites), each with its own `def git(...)`; the
  scripts they run (`candidate.sh`, `worktree.sh`, `gate.py`, `cover.sh`…) run git with the environment the test hands
  them; `scripts/gate-selftest.py` and `scripts/gate-guard.py --self-test` make temporary repositories too;
- three earlier instance fixes of the same cause already exist: `.githooks/pre-push` unsets `git rev-parse
  --local-env-vars` (« tests that create their own temporary repositories would then act on this one »),
  `netsim/affected_test.py` drops every `GIT_*`, `scripts/pkg/selftest.sh` unsets a hand list of five (« A git hook
  runs this with GIT_DIR and friends set »); every other path inherits everything;
- `scripts/perf/refbuild.py` (production) clones the checkout into a cache and adds a worktree there with
  `git clone` and `git --git-dir=… worktree add`, which an inherited `GIT_WORK_TREE` or `GIT_INDEX_FILE` misdirects.

Who exports the variables: git itself, to every hook (githooks(5): « Environment variables, such as GIT_DIR,
GIT_WORK_TREE, etc., are exported so that Git commands run by the hook can correctly locate the repository »; a commit
adds `GIT_INDEX_FILE`, and in a linked worktree `GIT_DIR` is absolute), a user or an agent by hand, and harnesses
(this session's shell carries `GIT_EDITOR=true`). The project runs Python tests from a hook (`.githooks/pre-push`
runs `mise run ci:core`, so `test:py`), from gates and from agents, so every path is real.

## What git honours (git 2.56.1, the installed one)

`git rev-parse --local-env-vars` lists the variables git itself clears before it runs in another repository:
`GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_CONFIG GIT_CONFIG_PARAMETERS GIT_CONFIG_COUNT GIT_OBJECT_DIRECTORY GIT_DIR
GIT_WORK_TREE GIT_IMPLICIT_WORK_TREE GIT_GRAFT_FILE GIT_INDEX_FILE GIT_NO_REPLACE_OBJECTS GIT_REPLACE_REF_BASE
GIT_PREFIX GIT_SHALLOW_FILE GIT_COMMON_DIR`. githooks(5) gives the idiom for a hook that works in a foreign repository:
`unset $(git rev-parse --local-env-vars); git -C ../foreign-repo …`. Beyond that list, other `GIT_*` change what git
does in any repository (`GIT_CONFIG_GLOBAL`, `GIT_CEILING_DIRECTORIES`, `GIT_EDITOR`, `GIT_SSH_COMMAND`…).

How others isolate:
- git's own test suite (`t/test-lib.sh`) unsets **every** `GIT_*` variable but the trace, debug and test-control ones
  (deny by default, since commit 95a1d12 « tests: scrub environment of GIT_* variables », 2011, now a `sed` filter),
  then sets `GIT_CONFIG_NOSYSTEM=1`, a fixed identity and `GIT_CEILING_DIRECTORIES="$TRASH_DIRECTORY/.."`; it does so
  once, in the harness every test sources, not in each test;
- pre-commit (`pre_commit/git.py`, `no_git_env`) drops every `GIT_*` except a short allow-list of transport settings,
  because hooks export `GIT_WORK_TREE`, `GIT_DIR` and `GIT_INDEX_FILE` (« GIT_DIR: Causes git clone to clone wrong
  thing »); prek (its Rust port) does the same.

## Rule: one boundary, and the entrypoints outside it (split of responsibility)

1. **The harness boundary, `scripts/heavy.sh`.** Each mise test task calls it (`test`, `test:ci`, `test:py`,
   `fe:check`, `cover`, `e2e*`, `mutate:go`), gate criteria write it, and gate machinery (`gate_pkgs.py`,
   `go_mutants.py`, `block_done.py`) runs tests through it. Where heavy.sh is entered from outside a job (no held slot;
   plain, `--timeout` or `--exclusive`), right after its nested path and before the slot, it unsets every exported
   `GIT_*` but `GIT_TRACE*` and `GIT_DEBUG*`. So every test, every script a test runs and every job nested in it starts
   without an inherited repository. Deny by default (git's test-lib) is a superset of `git rev-parse
   --local-env-vars`; the implementation is the prefix rule (no `git` process per job), and the test asks the installed
   git for its list and checks that none of its names is a trace or debug switch, so a variable a later git adds is
   covered or the test turns red. No hermetic settings are added: heavy.sh also runs builds and measurements, which keep
   the user's git configuration.
2. **Nested calls keep their `GIT_*` (decision of the integrator, Opus finding 4).** `INKWELL_HEAVY_HELD` is set only
   by heavy.sh, so a nested call runs inside a job the outer call already cleaned: any `GIT_*` there was set by that job
   on purpose (a test's hermetic `GIT_CONFIG_GLOBAL=/dev/null` and identity, a temporary repository's hook variables)
   and must reach the nested job. Clearing it would make such a job silently use the user's real configuration.
3. **The agents' gate, `heavy-guard.sh`, admits test runners through heavy.sh only.** Before GE1 it also admitted
   `systemd-run` (and proposed it in its refusal message, as CLAUDE.md « Mémoire » did) and `memcap.sh`, and it did not
   see a runner behind `systemd-run`'s options at all: `timeout 300 systemd-run --user --scope … python3 -m unittest …`
   passed with an exported `GIT_DIR`, and would repeat the incident with GE1 green (Opus finding 1, replayed). Now the
   guard cuts the text into commands (at `;`, `&`, `|`, `(`, `)`, `$(`, backquotes, new lines) and, in each, finds a
   runner in command position behind any chain of wrappers: `timeout`, `systemd-run` and any `*.sh` script, each with
   options with or without a separate value (`--unit foo`, `-p MemoryMax=4G`), `env`, `VAR=value`, `rtk`, `mise x --`,
   `pnpm exec`, `npx`. The run is admitted only when `heavy.sh` is one of that runner's own wrappers (`timeout 300
   scripts/heavy.sh …`, `cd scripts/perf && ../heavy.sh …`, `systemd-run … scripts/heavy.sh …`); a `heavy.sh` elsewhere
   in the text (an `echo`, a comment) no longer admits (the substring check of revision 2). So `scripts/memcap.sh python3
   -m unittest …`, `systemd-run --user --scope --unit x python3 …` and `timeout -k 10 300 python3 …` (which passed every
   earlier version) are refused. The message proposes heavy.sh alone, and CLAUDE.md « Mémoire » drops the `systemd-run`
   alternative in its one place. `memcap.sh` stays what CLAUDE.md documents: a Go `-exec` under `mise run mutate:go`,
   inside heavy.sh. `scripts/gotest-caged.sh`, a bare systemd-run cage for `go test` from the bootstrap commit
   (`7c5126ac`), used only by the goroutine-leak-check skill, is retired; the skill runs `scripts/heavy.sh go test …`
   (with `INKWELL_HEAVY_MEM` and `GOMEMLIMIT` for a heavy package), so the narrowed rule holds in what the project tells
   agents to run. Applied to Claude, its sub-agents and Codex (`codex-guard.sh` calls it).
   The CI host is the one stated exception: `.github/workflows/ci.yml` runs `go test` under `systemd-run --user
   --scope` on purpose (the cgroup session scope is the subject of that job, checked by the frozen gates CI4b and
   CI4br) on a fresh runner checkout with no inherited `GIT_*`, and Go runs no git (rule 6); `structure` scans the
   agent-facing places (`scripts/`, `.claude/`, `.codex/`, CLAUDE.md, AGENTS.md, GEMINI.md, `docs/executors.md`,
   `docs/pitfalls.md`), not the workflows.
4. **Uncovered, stated (limits of the guard by design, see « Choices »).** heavy-guard matches runner words in command position after
   stripping quotes and here-documents, so it does not see a runner inside `bash -c "…"`, a here-document body or a
   runner script (`python3 scratch/runner.py`, the shape of the 2026-12-21 incident); opencode, Gemini and people are
   not guarded at all. A runner already under heavy.sh that exports `GIT_DIR` itself (a scratch runner setting it for
   all its children, the other half of the 2026-12-21 incident) keeps it: heavy.sh clears what is inherited at its
   entry, not what a job sets later, and a nested heavy.sh keeps it on purpose (point 2). There the rule is a written one (`docs/pitfalls.md` « Tests »: run tests through heavy.sh and
   never export `GIT_DIR`; scope it to one git call). Closing these would mean executing or parsing arbitrary shell (set aside below).
5. **Independent entrypoints that run git on another repository outside the harness** clear git's local variables
   themselves, with the githooks(5) idiom:
   - `scripts/perf/refbuild.py` (a gate's perf criterion, a person, a hook): `git_env()` = `os.environ` minus
     `git rev-parse --local-env-vars`, one environment for every child of the entrypoint (Opus finding 6): its git
     calls, the Go environment of the build vector (`go_env`'s default base) and the sidecar fetch (`mise run
     sidecar:fetch`); the checkout itself is found by `-C`, the cache clone and its worktree are foreign repositories;
   - `scripts/pkg/selftest.sh` (run by `pkg:lint`): `unset $(git rev-parse --local-env-vars)` replaces its hand list
     of five (which missed `GIT_CONFIG_PARAMETERS`, `GIT_PREFIX`, `GIT_IMPLICIT_WORK_TREE`…);
   - `.githooks/pre-push` already does the same (lines 15-17, an earlier fix of this cause, Opus finding 2) and stays:
     it covers `candidate_run.py --pre-push` and `netsim/affected.py`, which run outside heavy.sh; its `mise run ci:core`
     then goes through heavy.sh as well.
6. **Out of scope, with the reason** (grep of 2026-12-21): no Go code runs git (`os/exec` with `"git"`: none) and none
   imports go-git yet; `frontend/src/ux/guard-bases.test.ts` and `scripts/ux_elements.mjs` run git only in their own
   checkout (and under heavy.sh via `fe:check`); production scripts that work in the repository they run from
   (`gate.py`, `candidate_run.py` with its deliberate `GIT_INDEX_FILE`, `candidate.sh`, `worktree.sh`…) need a hook's
   variables, which name that same repository. The pre-commit hook does not call heavy.sh, so a partial commit's
   `GIT_INDEX_FILE` is untouched (checked by Opus). `structure` keeps the Go part true.

`netsim/affected_test.py`'s own `clean_env` stays (harmless, redundant under heavy.sh).

## Named tests (`scripts/heavy_git_env_test.py`)

- **GE1-1** A heavy job entered from outside a job, plain, `--timeout 30` and `--exclusive` (own slot locks, as
  `heavy_tmpdir_test.py`), sees none of the names `git rev-parse --local-env-vars` prints, nor `GIT_EDITOR`,
  `GIT_EXEC_PATH`, `GIT_PREFIX`, `GIT_CONFIG_GLOBAL`, `GIT_CEILING_DIRECTORIES`, `GIT_SSH_COMMAND`, nor a synthetic
  `GIT_FUTURE_CONTROL` (deny by default); it keeps `GIT_TRACE`, `GIT_TRACE2_EVENT`, `GIT_DEBUG_*` and non-git variables;
  no local variable is a trace or debug switch. A nested call (held slot) keeps every one of those `GIT_*`.
- **GE1-2** Trap witness through heavy.sh: a throwaway repository with one commit; a child that runs a plain
  `git init/add/commit` in a temporary directory, launched through heavy.sh with `GIT_DIR`, `GIT_WORK_TREE`,
  `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, `GIT_OBJECT_DIRECTORY` naming the trap, leaves the trap byte for byte unchanged and
  makes its own repository; the same child launched directly writes into the trap (the trap is live).
- **GE1-3** The incident: `refbuild_test.Reference` (two tests) launched through heavy.sh under the trap passes and
  leaves the trap unchanged.
- **GE1-4** The independent entrypoint: `refbuild.ensure_reference`, called outside heavy.sh by a process whose
  environment names the trap (the fixture repository itself is built clean), builds the reference and leaves the trap
  unchanged.
- **GE1-5** The agents' gate: heavy-guard.sh admits a run whose own wrappers include heavy.sh (`./scripts/heavy.sh
  timeout 300 …`, `--timeout -k 10 300`, `cd scripts/perf && ../heavy.sh …`, `systemd-run … scripts/heavy.sh go test`,
  `mise run test:py`), refuses the same run under `timeout 300 systemd-run --user --scope …`, `systemd-run … --unit ge1
  …`, `scripts/memcap.sh …`, `go test -exec …/memcap.sh …`, `scripts/gotest-caged.sh go test …`, `timeout -k 10 300 …`,
  or with heavy.sh only in an `echo` or a comment, and its refusal no longer proposes systemd-run.

## Mutants (criterion `mutants`)

On copies of `scripts/` and `.claude/hooks/`: the GE1 block of heavy.sh replaced, wrapped or moved, a redefinition
appended to refbuild.py, the guard loosened. Each must make the GE1 tests fail with the named test and subtest:
A `GIT_DIR` only (GE1-1 `path='outer'`), B git's local list only (`name='GIT_EDITOR'`), C nothing (GE1-2
`via='heavy'`), D cleared on the nested path too (`path='nested'`), E trace and debug cleared (`kept='GIT_TRACE'`),
F `git_env` returns `os.environ` (GE1-4), G block skipped under `--exclusive` (`path='exclusive'`) and H under
`--timeout` (`path='timeout'`) (the conditional survivors of the Opus review), I the guard admits `systemd-run` again and
J the guard no longer sees a runner behind `systemd-run` (`command='systemd-run --user --scope --unit …`), K the guard
admits on a substring again (`command='echo heavy.sh; …`), L the guard no longer sees a runner behind a `*.sh` wrapper
(`command='scripts/memcap.sh …`) (GE1-5). Measured: see « Able to pass »; caps 30 s per mutant, 480 s outer (12 × 30 =
360 s plus 120 s of margin).

## Structure (criterion `structure`)

Proves the wiring, not names: every run line of the mise test tasks calls heavy.sh as a word outside comments, and in
`test:py` every `python3` follows it (a `run` given as a string is handled too); `test:py` runs the GE1 tests;
heavy-guard is wired for Claude and Codex, has no whole-command (substring) admit, admits only on heavy.sh among the
runner's own wrappers, sees runners behind `systemd-run` and `*.sh` wrappers with their options, and no longer proposes
`systemd-run`; `scripts/gotest-caged.sh` is gone and no agent-facing file (`scripts/` but tests, `.claude/`, `.codex/`,
CLAUDE.md, AGENTS.md, GEMINI.md, `docs/executors.md`, `docs/pitfalls.md`) runs a test under a bare `systemd-run` or
`gotest-caged.sh`; CLAUDE.md
« Mémoire » no longer sanctions it; heavy.sh's GE1 block is exactly the unconditional deny-by-default loop (comments
then the loop, nothing around it) and sits right after the nested path and before the job's slot; refbuild.py's
`git_env` asks git for its list, `go_env` starts from it, and each git call and the sidecar fetch pass
`env=git_env()`; `pkg/selftest.sh` and `.githooks/pre-push` unset git's list before their work; no Go file both imports
`os/exec` and names `"git"`; `docs/pitfalls.md` says what GE1 changed. GE1-2 is the behavioural witness of the same
wiring.

## Guard override

Revision 3 touches, besides its own test: the removal of `scripts/gotest-caged.sh`,
`.claude/skills/goroutine-leak-check/SKILL.md`, `scripts/heavy.sh` (gate machinery), `.claude/hooks/heavy-guard.sh`,
`CLAUDE.md`, `scripts/perf/refbuild.py`, `scripts/pkg/selftest.sh`, `docs/pitfalls.md` and the `test:py` line of
`mise.toml`. Counted on the prototype with `scripts/gate-guard.py --base main`: see « Able to pass ». Each override
binds the exact old and new contents; the integrator adds them once the code is final (reason « GE1 — heavy.sh clears
inherited GIT_*; the guard admits heavy.sh only; entrypoints clear git's local variables; no test removed »; decision:
this plan). The CLAUDE.md change narrows a rule in its one place: the integrator's memory notes it (CLAUDE.md
« Cohérence de ce fichier »).

## Documentation

`docs/pitfalls.md` « Tests »: one item (the boundary, nested calls, the guard and its uncovered set, the entrypoints,
the incident). heavy.sh's usage text: one bullet. CLAUDE.md « Mémoire »: heavy.sh as the only way in.

## Choices and alternatives set aside

- **Per-module isolation (`gitenv.isolate()` in 46 test modules, draft 1)**: set aside after review. heavy.sh is
  already the enforced boundary for every test, so per-module wiring duplicated it, cost 62 guard overrides and needed
  its own static check; git's test-lib also isolates once in the harness.
- **Isolation in the `test:py` runner line only**: narrower than heavy.sh (gates and agents run test modules directly,
  through heavy.sh, as the incident did).
- **`unset $(git rev-parse --local-env-vars)` in heavy.sh**: a subset of deny by default (leaves `GIT_EDITOR`,
  `GIT_CONFIG_GLOBAL`, `GIT_SSH_COMMAND`…) and spawns git in every job; kept as the oracle of GE1-1 instead.
- **Hermetic settings in heavy.sh** (`GIT_CONFIG_GLOBAL=/dev/null`, identity, ceiling): heavy.sh also runs builds and
  measurements that may rely on the user's git configuration; the need is not to inherit a repository.
- **Deny by default in refbuild.py**: it runs in production, where the user's `GIT_SSH_COMMAND` or
  `GIT_CONFIG_GLOBAL` are legitimate; git's own definition of « another repository » is the local list.
- **A `sitecustomize` hook**: `python3 -I` ignores it, and it covers Python only.
- **Clearing on the nested path too** (revision 1): strips the `GIT_*` a job sets on purpose for its own children; the
  outer call already cleaned what was inherited.
- **Keeping `systemd-run` as a sanctioned way in, with its own clearing**: `systemd-run` is a system binary with no hook
  of ours; a second sanctioned path would need its own clearing and tests. heavy.sh already builds on it (scope,
  MemoryMax), so `systemd-run … scripts/heavy.sh …` still works for a property heavy.sh lacks.
- **Keeping `gotest-caged.sh` and teaching it to clear `GIT_*`**: a second cage beside heavy.sh, without its slots,
  `--exclusive` or tests; heavy.sh with `INKWELL_HEAVY_MEM` already does what it did.
- **Closing the uncovered set** (runners in quotes, here-documents, runner scripts): would mean parsing or tracing
  arbitrary shell in a PreToolUse hook; brittle, and the guard exists for memory, not for proof. Stated instead.

## Sources

- githooks(5), « Environment variables, such as GIT_DIR, GIT_WORK_TREE, etc., are exported… » and the foreign
  repository idiom: https://git-scm.com/docs/githooks ; the patch that added it:
  https://lore.kernel.org/git/CAPig+cQo3sEJHcQkS6O03Hw5+8NzrMaHwqcR5WwjmVK2s0bcyw@mail.gmail.com/T/
- `git rev-parse --local-env-vars`: https://git-scm.com/docs/git-rev-parse ; output of git 2.56.1 above.
- `GIT_CEILING_DIRECTORIES`, discovery: https://git-scm.com/book/en/v2/Git-Internals-Environment-Variables
- git's `t/test-lib.sh` (master, read 2026-12-21: the `sed` scrub and `GIT_CEILING_DIRECTORIES="$TRASH_DIRECTORY/.."`):
  https://github.com/git/git/blob/master/t/test-lib.sh ; commit 95a1d12:
  https://code.googlesource.com/git/+/95a1d12e9b9faddc02187ca28fdeb4fddd354c59%5E%21/
- pre-commit `no_git_env`: https://github.com/pre-commit/pre-commit/blob/main/pre_commit/git.py ; issue #300:
  https://github.com/pre-commit/pre-commit/issues/300
- prek's `git.rs`: https://docs.rs/crate/prek/0.3.9/source/src/git.rs

## Able to pass (prototype before the freeze)

Prototype in a copy of a clone of `d4dd9b44` (drafter's scratch report, « Revision 3 », replayed by the Opus
confirmation review): each criterion run verbatim, red on the base for the right reason (GE1-1: each variable « reached
the job »; GE1-2 to GE1-4: the trap's bytes changed, « wrote into the repository GIT_DIR names »; 77 right-reason
failures in all), green on the prototype; mutants A-L each killed by its named test and subtest in 19 to 44 s (under
contention), within the 480 s cap; `gate-guard.py --base main` counts 9 overrides; G-1 to G-4 pass (sum 2 110 s).

Freeze: the freeze commit carries `scripts/heavy_git_env_test.py` (red on the base for the right reason) with the gate.
Without it, `gate-guard.py --self-test` (in `test:py`) refuses the gate, which names a script the tree lacks (« gates/
GE1.toml py: script scripts/heavy_git_env_test.py »): seen on the base copy, `suite` red for that reason only.
