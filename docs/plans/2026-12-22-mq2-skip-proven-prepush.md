# MQ2 — the pre-push hook runs only what a push still needs (2026-12-22, revision 3)

Tier: standard (tooling). Gate: `gates/MQ2.toml`. Requirement W115 (« moins d'attente entre blocs prêts, sans retirer
de preuve »). Born from CG6's MQ1 decision (`docs/plans/2026-12-22-cg6-evidence-classifier.md`, « MQ1: measurement and
decision »): skip D when a candidate run proved the tip, keeping what a bookkeeping edit can change; decide A on its own
measurement. Rule 12 of method v2 (tooling on demonstrated return): ≈ 28 min per block, measured below. Revisions 1 to 3
answer blind reviews by Codex (gpt-6-luna) and Opus; « Revisions », at the end, maps each finding to its change.

## Problem (measured, `gates/MQ2/MEASURE.md`)

Since CYC1 (2026-12-20 12:00 → 2026-12-22 19:30), from the metrics store's push events and `gh run list`:

| Phase | Full local runs | Time | Failures it stopped | Failures it let through |
|---|---|---|---|---|
| A: pre-push CI of a `candidate/*` push | 32 | mean 20.9, median 20.8 min | 1 (WC1g, `fe:check`, 2.2 min) | 7 red candidate runs (desktop-walk ×2, netsim, ci-e2e-2, sandbox-tier-n, ci ×2) |
| D: pre-push CI of a push to `main` | 22 | mean 18.0, median 16.8 min | 0 defects of the tip (one `lint` stop at 0.5 min on CG5's 6d8441f4; the same commit passed 17 min later) | 2 red runs of `main` (desktop-walk, netsim) |

Both run the same `ci`/`ci:core` that GitHub runs on the same tree (B for A's head, E for D's tip). D's critical path
is the netsim (≈ 13.5 min) beside `fe:check` (≈ 8.5 min); the rest of `ci:core` ends within ≈ 3 min (MEASURE.md,
« D by task »). The pregate of `scripts/qpush.sh` (seconds) stopped 6 candidate pushes before A started; it is
unchanged here.

## Research (sources at the end)

- **Same tree, same verdict.** Git's own CI skipped any commit whose *tree* had already passed (Travis, then GitHub
  Actions, « skip if the commit or tree was already tested »), for no-op rebases and merges; never storing failures
  (flaky), and never in debug runs. MQ2 is that rule, narrowed to one task: the netsim, which GitHub ran on the run's
  head, when the tip differs from it only by CG6's exempt paths and the netsim selector calls them all inert.
- **The cache is only as sound as the declared inputs.** Bazel's remote cache reuses an action's result under a key of
  its declared inputs; an undeclared read turns the reuse into « a guess ». The netsim selector (CI1) is such a key: the
  hook already skips the netsim on its word whenever a pushed range touches none of its inputs. MQ2 asks the same key
  the same question on the run's head..tip, so it adds no trust the project does not already give; the gate's
  differential is the negative control of that key.
- **Not rocket science, bors, merge queues.** The rule is « test the exact tree that lands »; a queue tests the merge
  commit, not the PR head, so its checks do not carry over to a different SHA. Here the landing tree is the run's head
  plus exempt paths, rule G-4 since CYC1b; MQ2 adds nothing to what lands, it drops a local repeat.
- **Rejected, each weakens a proof or costs more than it gains:**
  - skipping on « no run needed »: the tree was never run, so a bookkeeping-only push to a red `main` would pass
    unchecked;
  - a lexical reader list (revision 0): a text search misses helpers, computed paths and runtime reads (Codex);
  - an inotify watcher in CI (revision 1): `go build`'s VCS stamping runs `git status`, which opens the exempt files on
    every run (Opus, measured);
  - a general skip map, `ci_map.py` (revision 2): it declares the formal models and the netsim, but the formal models
    are not on D's critical path (their user-wide verdict cache keeps them at ≈ 1 s per model after the block's own
    `done` and gate), so the map buys ≈ 0 s beyond the netsim. Every new `ci:core` task or `ci.yml` reshaping would
    have to keep it satisfied, or every main push silently falls back to the full CI (Opus R2);
  - `strace` or `LD_PRELOAD` tracing: needs ptrace in the runner's container and misses static binaries;
  - Zuul-style speculation: rule 1, set aside by CG6.

## Decision table (one function, `scripts/prepush_plan.py`)

`plan(root: Path, lines: list[str], env: Mapping[str, str]) -> tuple[str, str]` (task, reason); `class Refused`.
First matching row. `lines` is git's pre-push stdin; a « sending » line has a non-zero local sha.

| # | Condition | Hook runs | Why |
|---|---|---|---|
| 0 | no sending line | nothing (unchanged; the hook exits before the plan) | deletions only |
| 1 | rule G-4 refuses a `main` line (`candidate_run.push_verdict` problems), or deciding it raises | nothing, exit 1 (`Refused`, or the exception propagates: « Hook and plan ») | CYC1b; fail towards refusal |
| 2 | `INKWELL_PREPUSH_FULL=1` | full CI | debug or doubt, by hand |
| 3 | exactly one sending line, to `refs/heads/main`; `push_verdict` names the green run(s) that proved it, each with its head H; `candidate_run.tree_paths(root, tip)` empty; for each H, `affected.decide(affected.changed_paths(root, H, tip), root)` says skip | `mise run ci:core`, reason `proven by run <id>…; netsim: skip on <H>..<tip>` | the run ran the netsim on H; the tip differs only by paths the selector calls inert |
| 4 | every sending line to `refs/heads/candidate/*` | `mise run ci:publish` | B is the CI; what must hold before commits become public |
| 5 | anything else, or an exception in `tree_paths` or the selector | full CI (`ci`, narrowed to `ci:core` by the netsim selector on the pushed range, as today) | fail closed |

`candidate_run.push_verdict(root, local, remote) -> (problems, runs)`: today's `push_problems`, plus `runs: dict[str,
str]`, the id → head sha of each run that proved the tip (empty when no run was needed). `pre_push` calls it, so the
gate mode, the `--pre-push` CLI and the plan share one G-4 path. `candidate_run.tree_paths(root, sha) -> list[str]`
(exists): the paths where the working tree (tracked and untracked, not ignored) differs from `sha`, the plan's only
tree comparison. The plan imports the selector as a module (`import affected`, from `scripts/netsim`) and calls
`candidate_run.push_verdict`, `candidate_run.tree_paths`, `affected.changed_paths` and `affected.decide` as attributes
of their modules (pinned by the gate's `structure` criterion), so one decision path exists and each mutant reaches it.

Row 3 skips exactly what the existing hook already skips on the selector's word, the netsim; every other task of
`ci:core` (`fe:check`, the Go and Python suites, every linter and scanner, the formal models) still runs locally. A
selector failure (`go list` failing, a crash) gives row 5, as the selector itself fails towards running.

## Hook and plan (the contract)

`.githooks/pre-push` keeps its early exit for deletions, then runs `python3 -I scripts/prepush_plan.py` on git's
stdin; it no longer calls `candidate_run.py --pre-push` itself (the plan holds G-4):

- exit 0 and one line naming a task of the closed set `ci`, `ci:core`, `ci:publish`: the hook runs it
  (`mise run "$task"`; `ci` narrowed by `scripts/netsim/affected.py --pre-push` exactly as today); the task's exit is
  the hook's, so a failed `ci:core` or `ci:publish` refuses the push (MQ2-1, MQ2-3);
- exit 1 (`Refused`, the G-4 problems on stderr): the hook refuses (exit 1);
- anything else (a crash, an uncaught exception, `python3` missing, another code, an empty or unknown task): the hook
  refuses when any sending line targets `refs/heads/main`, and runs the full CI otherwise (MQ2-4).

Inside the plan the order is fixed: G-4 first, its exceptions not caught (so a crash, so a refusal for `main`; mutant G
catches them and is killed by MQ2-4 « push_verdict raises »); then the switch; then `tree_paths` and the selector,
whose exceptions give row 5 with the exception in the reason. The hook prints `pre-push plan: <task> (<reason>)`; only
row 3's reason starts with « proven by run », which the tests use to tell row 3's `ci:core` from the selector's. The
hook exports `INKWELL_PUSHED_SHAS`, the local shas of the sending lines, for `ci:publish`. `scripts/qpush.sh` records
`plan=<task>` and whether row 3 applied in its end event, so the weekly look (rule 15) measures the gain.

## What proves the netsim on GitHub

- `candidate_run` already requires every job of the run, attempt 1, to succeed.
- `ci.yml`'s job `netsim` runs `mise run e2e:netsim:impaired` with no `if:` on its step, no `continue-on-error` in the
  job and no swallowed failure (`|| true`, `|| :`, `set +e`). MQ2-5 checks this on the real `ci.yml` and that each
  hole, written into a copy, is reported. `ci.yml` is not exempt, so the run's `ci.yml` is the tip's.
- Every path rule G-4 lets a tip change after its run (`gate.classify`: `BOOKKEEPING`, `LEDGER`, the lot's gate file
  and evidence) is inert for `affected.is_input` with no Go package, and none is in `INPUT_FILES`. MQ2-6 checks this
  from `gate.py`'s own constants, so a new bookkeeping file is covered as soon as CG6's grammar names it.

## The differential (gate criterion `differential`, the negative control)

Once per gate run, not in CI. The tree is copied once per variant and each copy is committed afresh (`git init -b
main`), so a read through git's object store sees the copy's content. In the variants every exempt-looking file is
rewritten, deleted, or renamed: `PROGRESS.md`, the two `docs/` files, and `gates/deferred.jsonl`, `gates/*.toml`,
`gates/*.json`, `gates/*/*.md` of every lot, 970 files today. That set is deliberately broader than CG6's grammar: it
includes other lots' gate files and `gates/guard-overrides.json`, which are code under `gate.classify` (Opus R2 3). On
each copy the netsim selector's Go input set (`affected.go_packages`, which runs `go list`) must equal the base copy's,
and its decision on the variant's changed paths must be « skip ». A positive control (`cmd/inkwell/main.go` edited) must
make it run, so the control is not vacuous. It covers reads, `stat` and existence checks, listings and git-object reads
by the key, wherever they happen. Measured: 18–20 s, green today [MQ2]. MQ2-6 carries the proof that every exempt
path is inert for the selector; the differential is a cheap negative control of that key, not the proof itself.

A first version also compared the keys of `fe:check` (`suite_cache`, CI3l) and of the formal models (`formal_cache`,
CI3b). The formal closures did not move, but `fe:check`'s key did: its highlighting corpus parses `docs/exigences.md`
and `docs/autonomous-decisions.md`. So `fe:check` must stay local, which row 3 does.

## A: decision (D3, `ci:publish`)

Drop the full local CI of `candidate/*` pushes; keep what must hold before commits become public or a run is spent,
as `ci:publish` = `lint:actions` + `scan:secrets:pushed` (≈ 1 s; MEASURE.md):

- `lint:actions` (actionlint, zizmor, `ci_image.py check`): a broken or unsafe workflow is the one defect B cannot
  report usefully (the run does not start, or runs the flaw with the repository's token);
- `scan:secrets:pushed`: `gitleaks git --redact --log-opts="$INKWELL_PUSHED_SHAS --not --remotes=origin" .`, failing
  when the variable is empty. It scans exactly the commits the push publishes, including one no ref names: the image
  pin `candidate.sh --image` writes with `git commit-tree`, which a full-history `gitleaks git .` misses (measured:
  exit 0 on such a commit, exit 1 with `--log-opts`; MQ2-7 with the real gitleaks). A remote not named `origin` makes
  the scan wider, never narrower. `ci:core` keeps the full-history `scan:secrets`.

Expected cost: A stopped 1 of 32 candidates early (2.2 min instead of a ≈ 23 min red run), ≈ 0.7 min per block; gain
≈ 20 min per block, and the machine is free while B runs (rule 2). A candidate pushed beside any other ref keeps the
full CI. Reversible by one row; to revisit if the weekly look shows red candidate runs a local check would have stopped
in minutes.

## Files

New: `scripts/prepush_plan.py`, `scripts/prepush_plan_test.py` (written with this plan, MQ2-1..7). Changed:
`.githooks/pre-push` (the contract; header), `scripts/candidate_run.py` (`push_verdict`), `scripts/qpush.sh`
(`plan=`), `mise.toml` (`ci:publish`, `scan:secrets:pushed`; `test:py` runs the new tests), `.env.reference`
(`INKWELL_PREPUSH_FULL`, `INKWELL_PUSHED_SHAS`), `scripts/pre_push_hook_test.py` (docstring: a candidate push runs
`ci:publish`). `.github/workflows/ci.yml` and `scripts/netsim/affected.py` are unchanged; `scripts/gate.py`'s comment
(« rerun on the pushed tree by pregate and the pre-push ci:core ») stays true. Docs: method v2 rule 13,
`docs/pitfalls.md` (push section), `.claude/skills/new-gate/SKILL.md` (G-4 paragraph), CLAUDE.md step 8 (the owner's
wording, below). Guard override: `scripts/candidate_run.py`, named by earlier gates (CYC1b, CG4, CG5, CG6), reason
starting « MQ2 — ».

## Decision of the owner (2026-12-22)

The owner accepted the change of CLAUDE.md step 8: the push reruns locally the checks whose verdict can change, and
the clean copy is GitHub's run. Revision 3 names the task: « le push relance localement les contrôles dont le verdict
peut changer (`ci:core`, le netsim étant prouvé par l'exécution GitHub) ; la copie propre est l'exécution GitHub ». The
integrator writes it in step 8 (`lint:claude-md`). The `structure` criterion checks the concept, not a task name: step
8 says the clean copy is GitHub's run, which proves the netsim, and no longer promises that the push reruns
`mise run ci` on a clean copy.

## Residuals

- The skip trusts exactly the declared inputs of the netsim selector (CI1, `gates/CI1.toml`,
  `scripts/netsim/affected.py`), which the hook already trusts to skip the netsim at every push whose range touches
  none of its inputs. A read that the selector does not declare is its existing residual, not a new one. Examples: a
  `stat`, an existence check, or a git-object read made by the netsim harness itself rather than by the selector. The
  differential proves the selector itself does not move with any exempt change. E reruns every task on `main` after
  the push, so a miss shows as a red `main` run, watched by the weekly look [MQ2].
- The netsim's binaries carry Go's VCS stamp (`vcs.revision`, `vcs.time`, `vcs.modified`), which differs between the
  run's head and the tip by construction. `internal/version` reads it only for `--version` and the About screen
  (`cmd/inkwell/startup.go`, `internal/app/about.go`), and no netsim scenario judges either [MQ2].
- The proof of the netsim is GitHub's environment, not this machine's. Accepted by G-4 since CYC1 (B is the proof); E
  reruns it on `main`. A local-only defect class would show as a red E: watched by the weekly look [MQ2].
- If `fe:check` (≈ 8.5 min, now D's critical path) is ever to be skipped, two things are needed. First, frozen copies
  of the two documents in its corpus, so that its key no longer reads them. Second, a general declaration of skippable
  tasks, like revision 2's map, built when it has more than one task to carry. Both belong to their own block, if the
  weekly look shows that the wait matters [MQ2].
- Readers of exempt paths in `pregate` only (`inventory`, `gate.py --preflight`) are unchanged: `qpush.sh` runs them
  [MQ2].

## Revisions

Revision 1 (blind reviews of 2026-12-22, Codex and Opus, both REVISE):

| Finding | Change |
|---|---|
| Codex: the lexical reader proof is unsound | dropped (revision 3 skips only the netsim, on CI1's key) |
| Opus 1 [blocking] G-4 fails closed | « Hook and plan »: G-4's exceptions propagate; the hook refuses a `main` push on any outcome but exit 0 with a known task; MQ2-4 raise, crash and unknown-task cases; mutant G |
| Opus 2 keep `lint:actions` before publication | `ci:publish` = `lint:actions` + `scan:secrets:pushed`, timed (MEASURE.md) |
| Opus 3 gitleaks on the published commits | `scan:secrets:pushed` with `--log-opts` over `INKWELL_PUSHED_SHAS`; MQ2-7 with the real gitleaks and an unreferenced commit |
| Opus 4 govulncheck | runs in `ci:core`, with grype |
| Opus 5 globs and type-wide readers | answered by the differential |
| Opus 6 swallowed failures | MQ2-5 refuses `continue-on-error` and `\|\| true` on the netsim step |
| Opus 7 the fake mise never fails | `FAKE_MISE_FAIL`; MQ2-1 and MQ2-3 assert exit 1 when the chosen task fails |
| Opus 8 rule texts made false | `structure` checks CLAUDE.md step 8's concept; the owner decided step 8 |
| Opus 9 types and one tree comparison | signatures typed above; `tree_paths` the only comparison; `structure` checks the callee's module name |
| Opus 10 always-true test guards | MQ2-2 asserts each edit applied; MQ2-5 asserts each hole was written |
| Opus 11 caps unrehearsed | the gate's header: the named-tests and mutants caps are rehearsed on the witness (G-5), each ≥ 1.5 × the rehearsed time, before the freeze |

Revision 2 (re-checks, both REVISE): the watcher was dropped (Opus R1 1: `go build`'s VCS stamping trips it; R1 2: the
existing keys carry the same trust), declarations were checked statically (R1 3), the differential answered Codex's
`stat` and git-object point, and it found `fe:check`'s key reading two bookkeeping documents. The owner accepted the
step-8 change.

Revision 3 (re-check of revision 2, REVISE on proportionality; integrator's decision: the lean rule):

| Finding | Change |
|---|---|
| Opus R2 1 the D gain is the netsim alone; the map costs lasting upkeep for ≈ 0 s | row 3 runs the existing `ci:core` when the runs prove the tip, `tree_paths` is empty and the selector says skip on each head..tip. Dropped: `scripts/ci_map.py`, `gates/MQ2/MAP.md`, the `table` criterion, the `ci:evidence` task, mutant D, and the formal half of the differential. Mutant F now means « the selector is not asked on head..tip ». Added: MQ2-5 (ci.yml's netsim job), MQ2-6 (every exempt path inert, none in `INPUT_FILES`), and MQ2-2 cases « an exempt path becomes a netsim input » and « the selector fails on head..tip » |
| Opus R2 2 step 8 pinned to a task name | `structure` checks the concept; the owner-decision wording names `ci:core` (decision unchanged) |
| Opus R2 3 the differential's perturbation is broader than the grammar | named in the criterion's comment and in « The differential » |

## Sources

- Git CI, skipping already-tested trees: SZEDER Gábor, « Travis CI: skip commits with successfully built and tested
  trees » (https://lore.kernel.org/git/20171231101205.7466-4-szeder.dev@gmail.com/T/); Jeff King on no-op rebases and
  merges (https://lore.kernel.org/git/20170714122401.uahk2fzvcjj3nwve@sigill.intra.peff.net/); the GitHub Actions port
  (https://lore.kernel.org/git/20201009072922.GC24813@szeder.dev/); its removal with Travis (2022,
  https://patchwork.kernel.org/project/git/patch/patch-03.10-10ea16766f1-20220714T193808Z-avarab@gmail.com/).
- Bazel: « Debugging Remote Cache Hits » (https://bazel.build/remote/cache-remote), « Hermeticity »
  (https://bazel.build/basics/hermeticity); VirtusLab, « What Makes a Cache Hit » (https://bazel.virtuslab.com/book/2~4~3/).
- bors and the not-rocket-science rule: https://github.com/graydon/bors, https://bors.tech/homu-io; Jane Street,
  « Making never break the build scale » (https://blog.janestreet.com/making-never-break-the-build-scale/).
- GitHub merge queue (checks run on the merge-group commit, a different SHA):
  https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue.
- Chromium/Skia CQ reuse of successful tryjobs across trivial patchsets: Skia `tryjobs_verifier.go`
  (https://skia.googlesource.com/buildbot/+/333a87d1ef8a/skcq/go/verifiers/tryjobs_verifier.go).
- Go's VCS stamping (`-buildvcs`, `debug.BuildInfo` settings): https://pkg.go.dev/cmd/go#hdr-Compile_packages_and_dependencies
  and https://pkg.go.dev/runtime/debug#BuildSetting; gitleaks `git --log-opts` (https://github.com/gitleaks/gitleaks#git).
- In the repository: plans of CYC1, CYC1b, CG4 (« Readers »), CG5, CG6 (« MQ1 »), CI3b
  (`docs/plans/2026-11-24-ci3b-formal-cache.md`), CI3l (`docs/plans/2026-12-07-ci3l-suite-cache.md`), the CI study
  (`docs/plans/2026-11-08-ci-cd-study.md`) and `gates/CI1.toml` (the netsim selector); method v2 rules 1, 2, 12, 13,
  15; `gates/MQ2/MEASURE.md`.
