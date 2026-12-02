# CI4a — reviews before the freeze (Opus, blind, 2026-12-02; Gemini's quota spent)

## Round 1 — the whole CI4 plan and gate (before the split)

Ten findings, all accepted (the plan's « Review » section gives each change; CI4a carries 1, 2 (the pin), 3, 6, 7, 8 and
9, CI4b carries 2 (verification in CI), 4, 5, 9 (no credentials) and 10):

1. High — the image smoke read `/ms-playwright-agent`, which the base image deletes: check the browser folders by the
   revisions of the pinned `browsers.json`, and uid 1001 is `pwuser`.
2. High — the pin was not tied to the tree's image inputs: `CI_IMAGE_INPUTS` beside the pin, the provenance's
   workflow ref restricted, the image label compared with the checkout's hash.
3. Medium-high — netsim's `ip` was missing from the image: `iproute2` in the package list, `ip`, `unshare`, `curl`
   and the pinned `tc` checked by the smoke.
4. Medium — coverage waited for every e2e shard: the checks part gets its own job id.
5. Medium — the coverage proof could not see skipped tests: gotestsum's package and skip lists.
6. Medium — the staleness check was blind in a shallow checkout: `CI_IMAGE_PINNED` beside the pin.
7. Medium — grype's policy: `only-fixed`, ignore rules scoped to the base's npm and binary content, a full report
   uploaded; the registry login just before the push.
8. Medium — the two-push cycle had no tool: `scripts/candidate.sh --image`.
9. Low — the plan predated the user's « public » decision: anonymous pulls, the one-time visibility switch owned by the
   integrator (no REST endpoint exists for it), checked by an anonymous pull.
10. Low — `sidecar:trace` and the log scan's apt regex.

The plan then exceeded the standard tier's two pages and was split into CI4a (the image) and CI4b (the jobs on it).

## Round 2 — CI4a's gate after the split

Seven findings, all accepted:

1. High — the pin-versus-inputs comparison in `lint:actions` would block the pre-push hook of the very push that
   changes an input: split into a static `check` (hooks) and `verify-pin` (the gate, and CI4b's verification job); a
   named test pushes through a real hook.
2. High — the build triggers missed the smoke script and the guard the `github` criterion compares: both added;
   `--image` refuses when the inputs are unchanged; `workflow_dispatch` runs accepted on `candidate/ci4a*`.
3. Medium — how the pin reaches the block's tree: the integrator runs `ci_image.py pin <run-id>` in the worktree; the
   gate checks the pin's date against the run's.
4. Medium — attestations were only counted: each payload decoded, SLSA provenance v1 and an SBOM predicate, subject
   digest equal to the pinned one.
5. Medium — the candidate-image criterion searched names already present in `candidate.sh`: replaced by the stub-gh
   test's full ordered call log.
6. Low-medium — actions and permissions: mise-action named in the plan, `create-storage-record` decided, permissions
   checked per job.
7. Low — robust parsing (grype.yaml, unittest names with docstrings, `test:py` through tomllib), every command capped.

Kept as designed: the pin commit on a candidate branch is written with `git commit-tree` (as every candidate commit is);
the commit that reaches `main` goes through the hooks.
