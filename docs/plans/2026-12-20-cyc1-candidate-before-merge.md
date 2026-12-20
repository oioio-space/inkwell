# CYC1 — a green candidate run before any code merge (2026-12-20)

Tier: light (tooling). Gate: `gates/CYC1.toml`. Asked by the owner on 2026-12-20 (« Fait tout les points », after the
review of the cycle measurements).

## Need, measured

From December's gate records and GitHub's run list (2026-12-20):

- the gate median fell from 9.6 min (November, 58 gates) to 6.6 min (December, 115 gates). The gates are not where
  time goes;
- 10 of the last 40 GitHub runs were not green, and 7 of those were on `main`. Each red `main` costs a diagnosis, a fix
  block and its gate, then blocks every push (`inventory`, CLAUDE.md « Pièges connus »);
- causes of the six reds of `main` since 2026-12-16:
  - E2E4f: WebKit specs;
  - sbom: a vite advisory, plus the first-frame measure of E2E4g-3 under WebKit;
  - the history merge under WebKit;
  - PRV-11: Go real-time;
  - UX-L2-4 and WK1b: WebKit 2.52.

  Four of the six show only in the CI environment (WebKit 2.52 of Ubuntu 24.04, its machines). Every block that went
  through `scripts/candidate.sh` before its merge (FM1b-4j2b, WK1b, E2E4g-3 …) caught its defect on the candidate
  branch, not on `main`;
- a candidate run costs one GitHub CI run (median 21 min, waited on while the next block is specified).

So the rule that already exists in prose (« Un bloc qui dépend du système … ne fusionne qu'après une exécution GitHub
verte de sa branche candidate ») is applied by judgement, and the judgement missed four times out of six. CYC1 turns it
into a gate rule checked by the machine, for every block that changes more than documentation and gate reports.

## Points (b) and (c) of CYC1

- (b) `codex exec` stopped twice without editing. Root cause, replayed: Codex's default tool output cap truncated
  large reads, and gpt-6-luna then issued an empty `exec_command` and ended its turn. Fix: `tool_output_token_limit =
  40000` in `~/.codex/config.toml`; after it, a probe edited and wrote its file. The project hooks were ruled out
  (they run: post-edit-check refused a non-gofumpt file in the same probe). Recorded in `docs/executors.md`.
- (c) No code. The fingerprint caches the row asked for already exist:
  - `scripts/formal_cache.py` reuses unchanged TLA+/Alloy models;
  - `scripts/suite_cache.py` reuses the fe:check suite (CI3l);
  - Go's own test cache works outside mutation, whose `-count=1` is required (gremlins' timeout, « Pièges connus »).

  Gates disable them on purpose (`INKWELL_FORMAL_NO_CACHE`, `INKWELL_TEST_NO_CACHE`). There is no measured gain left
  to take (rule 12).

## Design of (a)

- **Exempt paths** (`exempt(path, lot)` in `scripts/gate.py`; `candidate_run.py` imports it), for lot L — a closed
  list, everything else counts as code:
  - `gates/L.toml`, `gates/L.json` and `gates/L/**`: the block's own gate and evidence, written after its run;
  - the ledger the gate runner itself writes (`LEDGER` in `gate.py`) (already outside `candidate_digest`);
  - `PROGRESS.md` and `docs/exigences.md`: the integrator's bookkeeping, updated at the merge. Only `inventory` reads
    them, and `pregate` reruns it before every push; no test CI runs reads them (grep of the tracked Go, TS, e2e and
    Python files, 2026-12-20: the other mentions are comments).

  **Revision (CYC1r, 2026-12-20).** The first design exempted every `*.md` outside `docs/protocol/`, on the claim that
  no other prose is read by a test. The owner's `/code-review` disproved it: `frontend/src/extensions/commands.test.ts`
  reads `docs/design/spec.md` in Vitest, and a wider grep found `CHANGELOG.md` read by the package scripts, `README.md`
  and `docs/objectif-en-cours.md` read by tools. A rule « prose is never an input » cannot be kept true by hand, so the
  list is closed, the build-system principle that every file is an input unless declared otherwise ([Bazel
  hermeticity][bz]). The cost: a block that changes only documentation now needs a candidate run too; correctness
  over speed. The same review found that `gate.sh` runs the merge-base's `gate.py` (with `perf/archive.py` only) in a
  temporary folder, so a
  G-4 that loaded `candidate_run.py` beside it would crash every gate after the merge. `exempt` therefore lives in
  `gate.py`, the runner that judges, which G-4 uses from the merge-base. `candidate_run.py` imports the working tree's
  copy, so a branch could still widen the tree comparison by editing `gate.py`; what catches that is the base guard
  (`scripts/gate-guard.py`, run by `pregate` and every gate), which flags any change to `scripts/gate*.py` for a
  justified override and review.
- **Changed files.** `changed_files(root)` lists the working tree against the merge-base with `main`, and from CYC1
  on it also lists untracked, non-ignored files (`git ls-files --others --exclude-standard`). Gates run on
  uncommitted trees, so before this a block that only added files looked unchanged. The fix is at the shared helper,
  so G-2 gains it too.
- **Rule G-4 in `scripts/gate.py`**, next to G-2 and G-3 and in their style. If a changed file is not exempt for the
  lot, the gate must have a criterion whose whole command is
  `timeout -k 10 180 python3 -I scripts/candidate_run.py <lot>`. It must name this lot, and nothing may be chained
  or commented around it. Otherwise the gate refuses to start.
  - Legacy: a lot is exempt when `gates/<lot>.toml` exists in the commit `CANDIDATE_RULE_BASE`, a constant in
    `gate.py`. That is `main`'s head when CYC1 is frozen, and CYC1 itself is absent from it. There is no list file to
    edit: changing the constant changes `gate.py`, which is code, and is reviewed. When that commit is missing (a
    shallow clone), the gate refuses rather than guess.
- **`scripts/candidate_run.py <lot>`** is one shared checker, replacing the ~40-line inline Python each gate has
  copied since CI1c. It reads every `run: <id>` line of `gates/<lot>/GITHUB.md` (at least one), and each run must be:
  - a `workflow_dispatch` of `.github/workflows/ci.yml` in `oioio-space/inkwell`, on a `candidate/` branch;
  - `run_attempt` 1, since a re-run is not a first-try proof;
  - concluded `success`, with **every** job of attempt 1 `success`. A skipped job would let a run that missed its core
    jobs through; the twelve latest green dispatch runs skip none. Run 49878648442 shows why the check is per job:
    its conclusion was `success` while `desktop-install` had failed;
  - on a head that equals the gated tree, tracked and untracked files alike, except for exempt paths. Ignored files
    are not compared.

  A gate may still add its own checks of the run, such as a shard report or a named test. Those stay in the gate.
  The checker keeps within its criterion's 180 s: one deadline of 150 s bounds every `gh api` call and the `git fetch`
  of a run's head, and a call that runs out is reported as a problem, not killed silently by `timeout`. A run that a
  later fix superseded is kept in `GITHUB.md` as `superseded: <id> (<reason>)`, which the checker ignores, so the record
  of a red run is not erased. The local `git add -A` and `git diff` of the tree comparison stay outside the budget:
  they read the disk only. Every report, override and decision written after the candidate run must sit in the
  exempt list; the others (`gates/guard-overrides.json`, `docs/autonomous-decisions.md`, a plan's status) are written
  before the candidate push, or cost a new run.
- **Docs.** The CLAUDE.md « Pièges connus » bullet on candidate runs points to G-4, so the rule has one home. The
  `new-gate` skill tells the author to add the criterion.
- **Residual → CYC1b.** G-4 holds when the gate runs. It does not hold at the merge itself:
  - a code change committed after the gate;
  - a rebase onto a `main` that took code meanwhile;
  - a commit made directly on `main`.

  CYC1b closes this in the pre-push hook. A push to `main` whose non-exempt changes match no green candidate run named
  by a `GITHUB.md` of the pushed range is refused. CYC1b is the next block, right after CYC1.

## Set aside

- **GitHub branch protection with required status checks on `main`** ([docs][bp]) enforces the rule server-side. It
  keys on the exact commit, though. Our merge commits (the green manifest, PROGRESS) come after the candidate run, so
  every merge would need a second CI run. It would also block documentation pushes, and changing the repository's
  settings is outward-facing.
- **A merge queue** ([docs][mq]; bors, the « not rocket science rule » [nrs]) tests the exact merge result. It needs
  pull requests, which this project does not use (`git merge --ff-only`, CA1c). The tree comparison of
  `candidate_run.py` gives the same guarantee for code: what merges is what ran.
- **Running the e2e shards locally in the pinned CI image** (the row's first wording). `mise run e2e:webkit` already
  does it for WebKit, but the machine, the kernel and the GitHub runners' timing are not reproduced. Four of the six
  reds needed exactly those. The candidate run is the only test with them.

[bp]: https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches#require-status-checks-before-merging
[mq]: https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue
[nrs]: https://graydon2.dreamwidth.org/1597.html
[bz]: https://bazel.build/basics/hermeticity

## Named tests

`scripts/candidate_run_test.py` (fake `gh` on PATH, a temporary git repository):

- CR-1 a green run whose head equals the tree is accepted;
- CR-2 a tree that differs from the run's head only in exempt paths (`PROGRESS.md`, `docs/exigences.md`,
  `gates/L/x.log`, `gates/L.json`, the runner's ledger) is accepted, and a `superseded:` line is ignored;
- CR-3 refused when, after the run, the tree differs in:
  - a tracked code file;
  - `docs/protocol/spec.md`;
  - another lot's `gates/M.toml`, or `gates/inventories/S.toml`;
  - `notes.md` or `docs/design/spec.md` (prose is code unless listed);
- CR-4 an untracked code file is refused, and an ignored one is not compared;
- CR-5 refused, each on its own:
  - a missing `GITHUB.md` or no `run:` line;
  - an event other than `workflow_dispatch`;
  - another workflow;
  - `run_attempt` 2;
  - another repository;
  - a branch outside `candidate/`;
  - a conclusion other than `success`;
  - a job of attempt 1 that failed or was skipped under a `success` conclusion;
- CR-6 with two `run:` lines, a red second run is refused;
- CR-7 a `gh api` call or the fetch that outlives the deadline is reported as a problem naming the run.

`scripts/gate_candidate_rule_test.py` (a temporary git repository with a `main` branch):

- G4-1 a block that changes only exempt paths starts without the criterion; one that changes only `notes.md` does not;
- G4-2 a block that changes `scripts/x.py` without the criterion is refused, and the message names G-4;
- G4-3 the same block with the exact criterion starts. Refused: the call written only in a comment, chained with
  `|| true`, or naming another lot;
- G4-4 a gate present in the base commit is legacy and starts. A gate absent from it, the case of CYC1, is not;
- G4-5 the base commit missing: the gate refuses;
- G4-6 git cannot tell the changed files: the gate refuses;
- G4-7 a block whose only change is an untracked `scripts/new.py` triggers G-4.
- G4-8 the runner as `gate.sh` copies the merge-base's into an empty folder (`scripts/gate.py` and
  `scripts/perf/archive.py`, nothing else) applies G-4, refusing and accepting as G4-2 and G4-3;
- G4-9 a changed path with a non-ASCII name is reported as written, not in git's quoted form.
