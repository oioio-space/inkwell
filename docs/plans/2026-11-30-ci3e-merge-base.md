# CI3e — one rule for the base of a shrink-only list (light tier, tooling)

**Defect.** GitHub run 46364255643 (`candidate/ux10b`, `workflow_dispatch`, job `ci-frontend`, step `mise run
fe:check`): `node scripts/ux_elements.mjs --check` died on `git merge-base HEAD main` → `fatal: Not a valid object
name main`. **Root cause:** both guards of the shrink-only lists of `docs/ux/elements/` (`scripts/ux_elements.mjs`
`bases()`, `scripts/inventory.py` `guard_bases()`) name the local branch `main`, which exists in a developer's
checkout and in a CI run of a push to `main` (HEAD is `main`), but not in a CI checkout of any other branch:
`actions/checkout` creates one local branch, the one it checks out, and maps the others to `refs/remotes/origin/*`.
The two copies of the rule were written apart and drifted in their failure (the mjs throws, the py returns a finding).

**Rule (one implementation, `scripts/guard-bases.sh`).** The commits a shrink-only list is compared with, one per line:
1. the merge-base of HEAD with `main` when that branch exists, else with `origin/main`;
2. on main itself (merge-base = HEAD), also HEAD's parent, so that the last commit is judged too (a first commit has
   none);
3. fail closed — exit 1, the reason on stderr, nothing on stdout — when neither ref exists, when the repository is
   shallow, or when git gives no merge-base. Never a skipped comparison.

A shallow repository is refused outright rather than trusted when git happens to find a merge-base: its history is cut
at the shallow boundary (`git rev-parse --is-shallow-repository`), so HEAD's parent or the true merge-base may be
missing, and the comparison would run against the wrong commit without any error.

Both callers run the helper (`bash scripts/guard-bases.sh`, in the repository's folder) and keep no merge-base logic of
their own; their docstrings name the helper. A shared helper is cheap here: both already shell out to git.

**CI.** The `ci` job (parts `checks`, `frontend`, `e2e`) already checks out with `fetch-depth: 0`, which fetches every
branch and tag with full history, so `origin/main` and its merge-base with HEAD are there on a candidate, pull-request
or `main` run. The checkout comment now says the shrink-only guards need it too, so that nobody lowers the depth for
speed. The other jobs (`formal-checks`, `netsim`, `sandbox-stock`, `sidecars-arm64`) run neither guard.

**Out of scope, checked.** `scripts/gate.sh:20`, `scripts/gate.py` (`base_guard`, `changed_files`) and
`scripts/perf/*` also use `merge-base HEAD main`, but only on a developer's checkout (`mise run gate`, perf
measurements; no workflow runs them), where `main` exists (`scripts/worktree.sh` branches from it); `gate.sh` and
`gate.py` are guarded runner files (`scripts/gate-guard.py`). They keep their behaviour.

**Proof (`gates/CI3e.toml`).** `scripts/guard_bases_test.py` (test:py) builds throwaway clones of this checkout under
heavy.sh's TMPDIR (on disk, `/var/tmp`) with chosen refs: only `origin/main` → the merge-base; `main` and `origin/main`
→ `main` wins; HEAD = `origin/main` → HEAD and its parent; neither → error; a shallow clone → error; and
`inventory.check_ui_guards` in the same clones (no finding, then the « no merge-base » finding with the reason).
`frontend/src/ux/guard-bases.test.ts` (Vitest, so it runs in `ci-frontend`, the job that has `node_modules`) runs
`node scripts/ux_elements.mjs --check` in a clone with only `origin/main` (passes) and with neither ref (exit 1, the
helper's reason, no stack trace).

**Sources.** actions/checkout README, input `fetch-depth` (« 0 indicates all history for all branches and tags »),
https://github.com/actions/checkout#usage ; git-merge-base(1), https://git-scm.com/docs/git-merge-base ;
git-rev-parse(1) `--is-shallow-repository`, https://git-scm.com/docs/git-rev-parse .
