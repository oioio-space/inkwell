# /simplify — CI4a

Diff: worktree CI4 against main b12d33f (`.github/ci-image/*`, `.github/workflows/ci-image.yml`,
`.github/ci-image-pin.env`, `scripts/ci_image.py`, `scripts/ci_image_test.py`, `scripts/ci-image-smoke.sh`,
`scripts/candidate.sh`, `scripts/candidate_test.py`, `mise.toml`, `.env.reference`, the plan, `gates/CI4a/*`). `ci.yml` is
untouched. The gate is `gates/CI4ar.toml`.

Reviewer: Opus (review and fixes of the Sonnet implementation, 2026-12-02).

## Applied
- `ci-image.yml`: `on:` is back at the top in block style (CI4ar reads the step order from `jobs:` on). The digest is
  the registry's answer for the run's unique tag (`docker buildx imagetools inspect <repo>:<inputs>-<date>-<run> --format
  '{{json .Manifest}}'`, checked against `^sha256:[0-9a-f]{64}$`), not text parsed out of `docker push`'s output.
- `ci_image.py pin`: `gh attestation verify` also takes `--signer-workflow oioio-space/inkwell/.github/workflows/ci-image.yml`
  (only that workflow's attestations count, not any workflow of the repository). Its skopeo failure says that the
  package is private until the one-time switch after the first image.
- `ci_image.py stale` refuses a `CI_IMAGE_PINNED` in the future (a hand-written date skipped the check forever). Dates
  are UTC (`utc_today`), the calendar of GitHub's runs that the gate compares `CI_IMAGE_PINNED` with. The unused `today`
  parameter is gone.
- `candidate.sh`, dispatched run (the coordinator's report, run 46930665030): the cause is that `gh run list --branch` and
  `--event` read an index that GitHub keeps late. Minutes after that run started, the filtered list was still `[]`, while
  the unfiltered list had it (measured with `gh run list` and `gh api …/runs?branch=…`, 2026-12-02 17:0x UTC). `dispatch_ci`
  now takes the run id from the dispatch's own answer (the gh that mise.toml pins, 2.103.3, prints the created run's URL)
  and fails clearly when that answer has no URL. No list is polled.
- `candidate.sh --image` had the same flaw, and a second one: `gh run list --workflow ci-image.yml` answers HTTP 404
  while the workflow is not on the default branch, which is the case for CI4a's own first image. It now reads the
  unfiltered list (`--limit 100`) and selects the push run of `ci-image` whose `headSha` is the commit.
- `candidate.sh --image` resumes: when the run is repeated with the same arguments and the branch's head is the commit, it
  does not push again. The first image needs this: its package is private until the switch, so the first `pin` fails;
  after the switch, the same command finishes. Any other existing branch is still refused. It also refuses a worktree
  whose image inputs differ from the commit's, because the pin is written in the worktree and committed onto the commit.
  The temporary index lives in a `mktemp -d` folder, not at a `mktemp -u` name (which is open to a race).
- Pin file: the provisional `CI_IMAGE_INPUTS` was the tree's hash, so `candidate.sh --image` would have refused to build
  the very first image (« inputs equal the pinned ones »). It is now zeros, like the digest: no image exists yet.
  Consequence: `verify-pin` (in `pin-and-tasks`) is red until the round trip writes the real pin. That is correct.
- `packages.txt`: `bison` and `flex` removed. They are build tools of iproute2, which the builder stage installs
  itself; the final image ships `/opt/iproute2`, built ahead of time.
- Tests: the stubs now behave like GitHub on 2026-12-02 (the URL is in the dispatch answer, filtered lists lag, a 404
  on `--workflow ci-image.yml`, `run watch` fails only with `--exit-status`). A stub that used a non-raw f-string turned
  `\1` into a control character; it is now raw. New tests:
  `test_ci4a_candidate_image_stops_when_the_image_run_fails`, `…_refuses_a_tree_other_than_the_commit`,
  `…_resumes_after_a_failed_pin`, and in `candidate_test.py` `test_the_run_is_the_one_the_dispatch_answers` (it reproduces
  the report's sequence: red on main's `candidate.sh`, which timed out polling the list, green now). Strengthened tests:
  the pin-file test checks the refusal message and that no traceback appears; the stale test covers 28 days, which
  passes, and a future date, which fails; the no-run test names the message and checks there is no watch, download
  or dispatch; the pin test checks the exact verify call.
- Plan § 4 records resume, how the first pin happens, and why run ids never come from a filtered list.

## Set aside
- Scanning `sbom:` (syft's output) with grype instead of a second read of the image: it would be faster, but nothing has
  measured it here. To weigh it on CI4b's first runs.
- Splitting the scans out of the pushing job, so that syft, grype and mise do not run with `id-token: write`: the image
  (about 3.6 GB) would have to go between jobs as an artifact. The registry token only exists after the scans (login
  sits just before the push).
- `stale` running when the build fails (`!cancelled()`): the run fails in either case, and it changes no decision.
- Reading the label over the registry HTTP API instead of skopeo: skopeo reads the config in one call; the HTTP route
  needs token handling and a walk through the index.
- `docker/*` actions: the gate allows only `actions/*` and `jdx/mise-action`.

## Verified
- Hand mutation (`scratchpad/ci4a/mutate.py`, every mutant applied to the code and then restored, the named test run
  each time). Before the fixes, 23 mutants: 18 killed and 5 survived. Survivors: a pin file missing a line (the test
  passed on a KeyError traceback); stale at `>=` (28 days not tested); the wait timeout ignored (the test's
  « head in stderr » matched the push message); `select(.headSha == …)` dropped (the stub ignored the filter); `run watch`
  without `--exit-status` (no test). After the fixes, 29 mutants, **29 killed, 0 survived**. The mutants: verify-pin
  accepts a mismatch (two tests); check accepts an unpinned FROM; check ignores the Playwright version; pin file with
  another repository, a repeated line, a missing line; stale ignored, off by one, accepts a future date; inputs-hash
  forgets fetch_pinned.py, covers the pin file; browsers ignores the version; pin ignores a failed attestation, writes
  before verifying, dates the pin wrongly, accepts another repository, ignores the label; candidate dispatches before
  the pin commit, skips the unchanged-image refusal, bypasses the hook (`--no-verify`), ignores the wait timeout, takes
  another head's run, takes another event's run, waits on the `--workflow`-filtered list, ignores a failed image run,
  pins a worktree other than the commit, cannot resume, resumes on another head.
- CI4ar criteria run from the worktree root. `dockerfile`, `build-workflow`, `guard-tests` (the 16 named tests among
  19), `image-smoke` (podman build, run as uid 1001, the workflow's smoke script; 3 637 814 351 bytes; the label
  `io.inkwell.ci-inputs` = inputs-hash `a85df2c1e41d46a4`, USER pwuser), `lint-actions` (actionlint, zizmor: no findings,
  `ci_image.py check`), `lint-yaml`, `lint-sh`, `lint-env`, `test-py` (126 + 368 tests OK) and `inventory` all pass.
  `pin-and-tasks` passes except `verify-pin`, red until the first pin (above). `github` is the integrator's round trip.
- Action pins: `actions/attest` v4.2.2 = `1e69f48a…` (a commit, `gh api repos/actions/attest/git/ref/tags/v4.2.2`).
  checkout, upload-artifact and mise-action carry the same SHAs as `ci.yml`.
