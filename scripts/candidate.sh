#!/usr/bin/env bash
# Push one commit as N candidate branches and dispatch one GitHub CI run on each (2026-11-24).
# Usage: scripts/candidate.sh <name> [commit] [runs]   (commit: HEAD; runs: 1)
# Branches are candidate/<name> for one run, candidate/<name>-1 .. -N for several. .github/workflows/ci.yml has
# `concurrency: group: <workflow>-<ref>, cancel-in-progress: true`: several runs dispatched on ONE branch cancel each
# other (four of five were cancelled on candidate/sb2b1g-1), so each run needs its own branch. All refs go in one
# `git push`, so the pre-push CI runs once. Prints one « run: <id> » line per dispatched run (the format of the
# gates' GITHUB.md files) on stdout; progress goes to stderr.
#
# Usage: scripts/candidate.sh --image <name> [commit]   (block CI4a: a commit that changes the CI image's inputs)
# The image is built on GitHub by the push itself (.github/workflows/ci-image.yml), and ci.yml must then run on a tree
# that pins it, so the cycle is: push once (through the pre-push hook), wait for that head's image run, pin it in this
# worktree (scripts/ci_image.py pin), write the pin commit with `git commit-tree` (it exists on the candidate branch
# only; the integrator's port to main carries the same file through the hooks), push again (the hook runs again:
# no hook is ever skipped) and dispatch ci.yml. Prints « image: <run> » then « run: <id> ». It refuses when the
# inputs equal the pinned ones (nothing to build: use plain candidate.sh) and when the worktree's image inputs differ from
# the commit's (the pin is written in the worktree). Run again with the same arguments after a failure past the first
# push (the first image's package still private, a network error), it resumes: the branch whose head is the commit is
# not pushed again. CI_IMAGE_WAIT_S (default 600): how long to wait for the image run to appear.
set -euo pipefail
image=0
if [[ ${1:-} == --image ]]; then image=1; shift; fi
name=${1:-}
commit=${2:-HEAD}
runs=${3:-1}
[[ $# -le 3 && $name =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ && $runs =~ ^[1-9][0-9]?$ ]] ||
  { echo "usage: $0 [--image] <name> [commit] [runs 1-99]" >&2; exit 2; }
[[ $image -eq 0 || $runs -eq 1 ]] || { echo "candidate: --image takes one run" >&2; exit 2; }
sha=$(git rev-parse --verify --quiet "$commit^{commit}") || { echo "candidate: unknown commit $commit" >&2; exit 1; }
workflow=.github/workflows/ci.yml
# shellcheck disable=SC2016 # the literal GitHub expression is what is searched for
grep -q 'cancel-in-progress: true' "$workflow" && grep -qF 'group: ${{ github.workflow }}-${{ github.ref }}' "$workflow" ||
  echo "candidate: $workflow concurrency changed; one branch per run is kept anyway" >&2

branches=()
if [[ $runs -eq 1 ]]; then branches=("candidate/$name"); else
  for i in $(seq 1 "$runs"); do branches+=("candidate/$name-$i"); done
fi
refspecs=()
resume=0
for b in "${branches[@]}"; do
  remote=$(git ls-remote --heads origin "refs/heads/$b" | cut -f1)
  if [[ -n $remote ]]; then
    [[ $image -eq 1 && $remote == "$sha" ]] || { echo "candidate: $b already exists on origin" >&2; exit 1; }
    resume=1
  fi
  refspecs+=("$sha:refs/heads/$b")
done

# dispatch_ci BRANCH: starts ci.yml on BRANCH and prints « run: <id> », the id the dispatch itself answers (the
# pinned gh prints the created run's URL). The run list filtered by --branch or --event is not used: GitHub serves it
# from an index that lags; run 46930665030 (2026-12-02) was still absent from it minutes after it started, while the
# unfiltered list and the dispatch answer had it.
dispatch_ci() {
  local b=$1 out
  out=$(gh workflow run ci.yml --ref "$b" 2>&1) || { echo "$out" >&2; echo "candidate: dispatching ci.yml on $b failed" >&2; exit 1; }
  echo "$out" >&2
  [[ $out =~ /actions/runs/([0-9]+) ]] ||
    { echo "candidate: gh workflow run did not answer the created run for $b (use the gh mise.toml pins)" >&2; exit 1; }
  echo "run: ${BASH_REMATCH[1]}"
}

push_to() { "${CANDIDATE_PUSH:-scripts/qpush.sh}" origin "$1:refs/heads/$2" >&2; }

if [[ $image -eq 1 ]]; then
  guard=(python3 -I scripts/ci_image.py)
  inputs=$("${guard[@]}" inputs-hash --rev "$sha")
  pinned=$(git show "$sha:.github/ci-image-pin.env" | sed -n 's/^CI_IMAGE_INPUTS=//p')
  [[ $inputs != "$pinned" ]] ||
    { echo "candidate: the image inputs of ${sha:0:12} equal the pinned ones ($inputs): nothing to build, use scripts/candidate.sh $name" >&2; exit 1; }
  [[ $("${guard[@]}" inputs-hash) == "$inputs" ]] ||
    { echo "candidate: the worktree's image inputs differ from those of ${sha:0:12}; the pin is written in the worktree, check out that commit" >&2; exit 1; }
  b=${branches[0]}
  if [[ $resume -eq 1 ]]; then
    echo "candidate: $b already holds ${sha:0:12}: resuming after the push" >&2
  else
    echo "candidate: pushing ${sha:0:12} to $b (builds the image $inputs)" >&2
    push_to "$sha" "$b"
  fi
  wait_s=${CI_IMAGE_WAIT_S:-600}
  image_run=
  # The unfiltered run list, filtered here: --branch and --event read a lagging index (dispatch_ci), and --workflow
  # ci-image.yml answers 404 while the workflow is not on the default branch (the first image's round trip).
  for _ in $(seq 1 $((wait_s / 2 + 1))); do
    image_run=$(gh run list --limit 100 --json databaseId,headSha,event,workflowName \
      --jq ".[] | select(.headSha == \"$sha\" and .event == \"push\" and .workflowName == \"ci-image\") | .databaseId" | head -n 1)
    [[ -n $image_run ]] && break
    sleep 2
  done
  [[ -n $image_run ]] || { echo "candidate: no ci-image.yml run for the head ${sha:0:12} on $b after ${wait_s} s (CI_IMAGE_WAIT_S)" >&2; exit 1; }
  gh run watch "$image_run" --exit-status >&2 || { echo "candidate: the image run $image_run failed (gh run view $image_run --log-failed)" >&2; exit 1; }
  "${guard[@]}" pin "$image_run" >&2 ||
    { echo "candidate: pinning the image of run $image_run failed; fix the cause, then run the same command again: it resumes" >&2; exit 1; }
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  idx=$tmp/index
  GIT_INDEX_FILE=$idx git read-tree "$sha"
  GIT_INDEX_FILE=$idx git update-index --add --cacheinfo "100644,$(git hash-object -w .github/ci-image-pin.env),.github/ci-image-pin.env"
  tree=$(GIT_INDEX_FILE=$idx git write-tree)
  pin_commit=$(git commit-tree "$tree" -p "$sha" -m "ci-image: pin the image of run $image_run")
  echo "candidate: pushing the pin commit ${pin_commit:0:12} to $b" >&2
  push_to "$pin_commit" "$b"
  echo "image: $image_run"
  dispatch_ci "$b"
  exit 0
fi

echo "candidate: pushing ${#branches[@]} branch(es) at ${sha:0:12} (one pre-push CI)" >&2
"${CANDIDATE_PUSH:-scripts/qpush.sh}" origin "${refspecs[@]}" >&2

for b in "${branches[@]}"; do dispatch_ci "$b"; done
