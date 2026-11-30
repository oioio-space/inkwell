#!/usr/bin/env bash
# The commits a shrink-only list is compared with, one per line (block CI3e, docs/plans/2026-11-30-ci3e-merge-base.md):
# - the merge-base of HEAD with `main` when that branch exists, else with `origin/main` (a CI checkout of a candidate
#   or pull-request branch has no local main, only origin/main: GitHub run 46364255643);
# - on main itself (merge-base HEAD = HEAD), also HEAD~1, so that the last commit is judged too (a first commit has
#   no parent);
# - fails closed (exit 1, the reason on stderr, nothing on stdout) when neither ref exists, when the repository is
#   shallow (git rev-parse --is-shallow-repository: its cut history may lack the true merge-base or HEAD's parent),
#   or when git gives no merge-base. Never a skipped comparison.
# Runs in the repository it is started in. The only implementation of the rule: scripts/ux_elements.mjs and
# scripts/inventory.py run it.
set -euo pipefail
fail() {
  echo "guard-bases: $*" >&2
  exit 1
}
if git rev-parse --verify -q 'refs/heads/main^{commit}' >/dev/null; then
  ref=main
elif git rev-parse --verify -q 'refs/remotes/origin/main^{commit}' >/dev/null; then
  ref=origin/main
else
  fail "neither main nor origin/main exists (a CI checkout needs fetch-depth: 0)"
fi
[[ $(git rev-parse --is-shallow-repository) == false ]] ||
  fail "shallow clone: its history cannot give a trusted merge-base (a CI checkout needs fetch-depth: 0)"
mb=$(git merge-base HEAD "$ref") || fail "no merge-base of HEAD with $ref"
echo "$mb"
if [[ $mb == "$(git rev-parse HEAD)" ]] && parent=$(git rev-parse --verify -q 'HEAD~1^{commit}'); then
  echo "$parent"
fi
