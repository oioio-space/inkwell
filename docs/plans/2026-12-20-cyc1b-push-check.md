# CYC1b — rule G-4 held at the push to `main`

Tier: light (tooling). Block row: `PROGRESS.md` CYC1b. Parent: CYC1r (`docs/plans/2026-12-20-cyc1-candidate-before-merge.md`).

## Need

CYC1r checks, when the gate runs, that a green candidate run tested the block's tree. Between that gate and the push
to `main`, three things can still put untested code on `main`:

1. a code commit made after the gate (a fix in a hurry, a review comment applied);
2. a rebase onto a `main` that took code since the candidate ran;
3. a commit made directly on `main`.

The gate never sees these. The push is the last point where they can be stopped, and only `main`'s tip matters: it
is what the GitHub run of `main` tests, and what the next block starts from.

## Rule (« not rocket science » for the tip)

The pre-push hook refuses a push to `refs/heads/main` unless one of these holds:

- **Bookkeeping only.** Every path that differs between the remote tip and the pushed tip is *exempt*: exempt for
  some lot L of the range under `exempt(path, L)` of `scripts/gate.py`. The lots of the range are the names L such
  that a changed path is `gates/L.toml`, `gates/L.json` or under `gates/L/`, and `gates/L.toml` exists at the pushed
  tip. Without that last condition, `gates/guard-overrides.json` would make « guard-overrides » a lot exempting its
  own file. The lot-free paths are exempt for every lot. They are `BOOKKEEPING` (`PROGRESS.md`, `docs/exigences.md`,
  and from this block `docs/autonomous-decisions.md`) and the gate runner's ledger (`LEDGER` in `scripts/gate.py`).
  `docs/autonomous-decisions.md` joins the list because decisions are logged between blocks, and nothing the CI runs
  reads it. A 2026-12-20 grep found only a comment in `frontend/src/history/normalize.ts` and the commands of old
  gates. The same addition lets a block that changes only that file skip rule G-4.
- **Tested tip.** Some lot L of the range has a `gates/L/GITHUB.md` at the pushed tip. Every run it names passes the
  run checks of CYC1r (`run_problems`: workflow_dispatch of ci.yml, `candidate/` branch, attempt 1, every job
  success). Each run's head commit equals the pushed tip outside `exempt(·, L)`. The comparison is commit against
  commit (`git diff --name-only -z --no-renames <head> <tip>`), not the working tree.

In the tested-tip comparison, every in-range lot's gate files are exempt, not only lot L's. A push that carries
block A's code and block B's freeze then passes on A's run. Several lots in one push pass when one lot's runs tested
the tip. The tip is then proven, even if an older lot's run
predates the later code. Pushing each block on its own stays the rule (CLAUDE.md, step 8), but nothing here depends
on it.

**No job removed.** Job keys are read without a YAML library (`python3 -I`): the lines after the top-level
`jobs:` line, up to the next top-level key, that match `^  ([A-Za-z0-9_-]+):` (two spaces, then the key). In both
cases, every job key under `jobs:` in the remote tip's `.github/workflows/ci.yml` must
still be present in the pushed tip's. Without this, a branch that deletes a job passes its own candidate run, since
that run executes the branch's workflow file. Retiring a job is rare. It is done with `--no-verify` and a line in the
block's plan.

**Remote tip all zeros** (a first push of `main`, or a new clone): the range starts at `merge-base(origin/main, tip)`.
With no `origin/main`, the whole tree is in range. A non-zero remote sha that is missing locally (a stale `origin`,
or a force-push over commits this clone never fetched) refuses the push, fail-closed, and the message says to fetch.
Only lines whose third field (the remote ref) is exactly `refs/heads/main` are checked. That includes
`git push origin HEAD:main` and a push of any local branch to `main`. Deletion lines (local sha all zeros), tags and
other remote refs are ignored.

**Order in the hook.** The check runs first and takes seconds. It fails before the 30 min CI. It shares
`candidate_run.py`'s single 150 s deadline. A run checker error (gh down, budget spent) refuses the push and says why.
`--no-verify` stays the emergency bypass, as for the CI.

## Why strict on the tip (alternatives)

- **Per file, only the files the push changes** (the first draft): this accepts a block whose run tested an older
  `main`, missing code that `main` took since. That is the « tested on a base, not on the merge » gap that merge queues
  exist to close [mq] [bors].
- **A merge queue** (GitHub merge queue [mq], bors-ng [bors]) does this server-side. It needs a hosted queue and a
  pull-request flow. The project merges by `git merge --ff-only` from the main tree (CA1c) and has one block in
  flight (method v2, rule 1), so the queue would add a service for no case the hook misses. Set aside.
- **GitHub branch protection with required checks** checks the pushed commit only after the push. `main` would
  already be red. Set aside.

Not covered, by design: editing the steps inside a job of `ci.yml` still passes, since the candidate runs the branch's own
workflow. Such an edit is code, reviewed in the block's diff. Only removing a job key is refused mechanically.

The two tests of `scripts/pre_push_hook_test.py` that push `refs/heads/main` with a sha absent locally
(`test_a_push_with_code_reaches_the_ci`, `test_a_deletion_beside_a_code_push_reaches_the_ci`) now push a non-main ref.
The new rule rightly refuses their old input, and they still prove the CI is reached.

Cost of strictness: when `main` takes a non-exempt commit between a block's candidate run and its push, the
candidate runs again (about 20 min on GitHub). One block in flight makes this rare. Decisions and plans for a block go
on its branch, not on `main`, so they ride in its run.

## Named tests (`scripts/candidate_push_test.py`; a temporary repository with a bare `origin`, fake `gh` on PATH; each test's docstring starts with its id, then a space)

- PP-1: a push of exempt paths only passes with no run (no `gh` call). The cases are `PROGRESS.md`, `docs/autonomous-decisions.md`, and a
  freeze (`gates/L.toml` plus `gates/L/FREEZE.md`). A push that changes only `gates/guard-overrides.json` is refused.
- PP-2: a code push whose lot's green run has the pushed tip as head passes.
- PP-3: a code commit after the run is refused, and the message names the file.
- PP-4: a rebase onto a `main` that took code since the run is refused, and names `main`'s new file.
- PP-5: a push to a ref other than `main`, a tag and a deletion line are not checked (no `gh` call). A push of a
  non-main local ref to `refs/heads/main` is checked.
- PP-6: a red run, a re-run (attempt 2) and a non-candidate branch are refused (shared `run_problems`).
- PP-7: a code push with no `GITHUB.md` in range is refused with the reason.
- PP-8: a pushed `ci.yml` without one of the remote's job keys is refused, and names the job.
- PP-9: a remote tip of all zeros takes the range from `merge-base(origin/main, tip)`.
- PP-11: a non-zero remote sha missing locally refuses the push, and the message says to fetch.
- PP-12: a push that carries lot A's code, with A's green run at the tip, and lot B's freeze passes.
- PP-10: the hook wiring. `.githooks/pre-push` runs `candidate_run.py --pre-push` before `mise run` and stops on
  its failure (the hook run on a temporary repository with `mise` absent from PATH): a refused push to `main` never
  reaches the CI.

## Sources

- [bors] Graydon Hoare, « The Not Rocket Science Rule Of Software Engineering » (2014,
  https://graydon2.dreamwidth.org/1597.html): automatically maintain a repository of code that always passes all
  the tests, by testing the exact tree before it lands.
- [mq] GitHub Docs, « Managing a merge queue »
  (https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue):
  the queue tests the merge result with the latest base and the changes ahead of it.
- [githooks] git-scm, « githooks — pre-push » (https://git-scm.com/docs/githooks#_pre_push): stdin lines
  `<local ref> <local sha> <remote ref> <remote sha>`; a zero sha for a deleted or new ref.
