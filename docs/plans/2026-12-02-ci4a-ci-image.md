# CI4a — the CI image: built, scanned, attested, public (standard tier, tooling)

**Decisions (the user's, `docs/design/decisions-utilisatrice.md`).**
- « Paquets système de la CI » (2026-12-01): the jobs' system packages are preinstalled in a project image, built by a
  workflow of this repository, published on `ghcr.io/oioio-space` and pinned by digest. No apt at test time.
- The package is **public** (2026-12-02).

CI4 is split at the standard tier's 2-page ceiling:
- **CI4a** (this plan): the image, its build, its pin and its round trip. `ci.yml` is untouched.
- **CI4b** (`docs/plans/2026-12-02-ci4b-jobs-on-image.md`): the jobs on the image.

Why CI4 exists: apt from the runner's mirror took up to 1018 s (run 46711098262), runner images were mixed (20261129.29.1
and 20261122.23.1), and `main` is red on 46752081590.

## 1. The image (`.github/ci-image/`)

- **`Dockerfile`**:
  - The final stage is `FROM mcr.microsoft.com/playwright:v<pin>-noble@sha256:…`, the version `frontend/package.json`
    pins. Today that is 1.64.1 (index `2f05f8a7…`, 0.99 GB compressed for amd64, measured). The base carries Node,
    git, zstd, `pwuser` (uid 1001) and every browser with its libraries ([pw-df]). It deletes `/ms-playwright-agent`, so
    the browsers are checked by revision.
  - A builder stage (`ubuntu:noble@sha256:…`) runs `scripts/netsim/build-iproute2.sh` (SHA-256-pinned tarball) into
    `/opt/iproute2`. Named contexts keep the main context small: `--build-context scripts=scripts`, supported by
    BuildKit and by podman ≥ 4.2.
  - One layer runs `apt-get update && apt-get upgrade -y && xargs -a packages.txt apt-get install -y
    --no-install-recommends`, then deletes the lists.
  - `ENV PATH=/opt/iproute2/sbin:… TC_LIB_DIR=…`.
  - `pwuser` gets NOPASSWD sudo, and `USER pwuser`.
  - `ARG CI_INPUTS` + `LABEL io.inkwell.ci-inputs=$CI_INPUTS`.
  - `LABEL org.opencontainers.image.source=https://github.com/oioio-space/inkwell` links the package to the repository
    ([ghcr-vis]).
- **`packages.txt`**:
  - today's `.github/apt/gtk.txt` without `dbus-user-session` (CI4b keeps the scope on the host);
  - from `netsim.txt`: `socat nftables iproute2` (`ip`);
  - Wails v3's `build-essential pkg-config` ([wails-deps]);
  - `kmod sudo python3 jq curl xz-utils unzip procps`, the runner tools the jobs use without naming them.

  CI4b removes `.github/apt/`.
- **`grype.yaml`**: `only-fixed: true` and `fail-on-severity: high`. Its only ignore rules cover package types `npm`
  and `binary` and the location `/ms-playwright/**`: Playwright's to fix, and its next release fixes them. A fixed high
  CVE in the deb packages that our `apt-get upgrade` owns therefore fails the build. A second, non-failing run without
  the config uploads the full report (`grype-full`).

## 2. The build workflow (`.github/workflows/ci-image.yml`)

**Triggers:**
- `push` to `candidate/**` touching an input: `.github/ci-image/**`, the workflow, `build-iproute2.sh`,
  `scripts/fetch_pinned.py`, `scripts/ci-image-smoke.sh` and `scripts/ci_image.py`;
- a weekly `schedule` from `main`, for security updates;
- `workflow_dispatch`, to rerun a failed push run;
- never `pull_request*`.

**Permissions, per job:** `permissions: {}` at the top. The one job that pushes gets exactly `contents: read`,
`packages: write`, `id-token: write` and `attestations: write`. Any other job gets at most `contents: read`.

**Actions**, pinned by SHA:
- `actions/checkout`, `actions/attest`, `actions/upload-artifact`;
- `jdx/mise-action` with `install: false`, only to get mise; then `mise install syft grype` installs only those two
  (wails3 needs GTK).

`create-storage-record: false` on both attest steps: storage records would need `artifact-metadata: write`, and the
registry copy plus GitHub's attestation API are enough.

**Steps, in order:**
1. `inputs` = `scripts/ci_image.py inputs-hash`: 16 hex characters of the SHA-256 of the Dockerfile, `packages.txt`,
   `build-iproute2.sh` and `fetch_pinned.py`.
2. `docker build --load --build-arg CI_INPUTS=$inputs`.
3. `scripts/ci-image-smoke.sh` runs the image the way §5 describes and prints `ci-image smoke: ok`. An image that lacks
   a tool is never pushed.
4. syft writes a CycloneDX SBOM.
5. grype runs with `grype.yaml`, then the full report runs (non-failing, uploaded as `grype-full`).
6. Login with `GITHUB_TOKEN` on stdin, just before the push.
7. Push the tags `:<inputs>` and `:<inputs>-<YYYYMMDD>-<run_id>`.
8. `actions/attest` for provenance and for the SBOM (`sbom-path`), both `push-to-registry: true` ([att], [att-bp]).
9. Print `image: ghcr.io/oioio-space/inkwell-ci@sha256:<D>`, and upload the `image-ref` artifact.

On `schedule`, `scripts/ci_image.py stale` fails when the pin is older than 28 days.

`grype.yaml` is written in flow style, one ignore rule per line (`- package: {type: npm}`), so the gate can read it
without a YAML library.

## 3. The pin and its guard (`scripts/ci_image.py`)

The pin is `.github/ci-image-pin.env`, three lines:
- `CI_IMAGE=ghcr.io/oioio-space/inkwell-ci@sha256:<D>`;
- `CI_IMAGE_INPUTS=<16 hex>`;
- `CI_IMAGE_PINNED=<YYYY-MM-DD>`.

It sits outside `.github/ci-image/`, so a pin commit never triggers a rebuild. `ci.yml` reads it from CI4b on. This is
the digest `ci.yml` runs, kept in one file beside it: a pin commit never touches the workflow, and the staleness check
reads three lines without git history.

Subcommands:
- `inputs-hash`;
- `browsers` prints the WebKit and Chromium revisions of the pinned Playwright. It reads `browsers.json` from
  `frontend/node_modules` when that holds the pinned version, otherwise from `npm pack playwright-core@<pin>`.
- `pin <run-id>` reads the `image-ref` artifact, refuses an image outside `ghcr.io/oioio-space/inkwell-ci`, runs
  `gh attestation verify` ([gh-av]), and reads the `io.inkwell.ci-inputs` label, refusing it if it differs from the
  tree's hash. Only then does it write the three lines, with today's date.
- `pinned` prints `CI_IMAGE`.
- `stale [--days 28]`.
- `check`, **static**, run by `lint:actions` and so by `pregate` and `ci:checks`, fails when:
  - the pin file is not one digest of that repository;
  - the Playwright version in `FROM` differs from `package.json`;
  - a `FROM` is not pinned by digest.
- `verify-pin`: the pin's `CI_IMAGE_INPUTS` must equal `inputs-hash`. The gate runs it, and so does CI4b's `ci-image`
  job. It stays out of `lint:actions` and every pre-push task: a commit that changes an input necessarily precedes its
  new image, and it must pass the pre-push hook of the very push that builds that image.

## 4. Round trip, publication, local parity

**`scripts/candidate.sh --image <name> [commit]`**, run by the integrator from the block worktree:
1. It refuses when `inputs-hash` equals the pinned `CI_IMAGE_INPUTS`: there is nothing to build, so plain
   `candidate.sh` applies.
2. It pushes the commit to `candidate/<name>` once, through the pre-push hook, without dispatching.
3. It waits for that head's push-triggered `ci-image.yml` run (`gh run watch --exit-status`). If none appears within
   `CI_IMAGE_WAIT_S` (default 600 s), it fails naming the head.
4. It runs `ci_image.py pin <run-id>` in the block worktree, so the tree the gate judges holds the pin.
5. It writes the pin commit with `git commit-tree`. That commit exists only on the candidate branch; the integrator's
   port to `main` carries the same file through the normal hooks.
6. It pushes the branch again. The pin must reach the branch, so this second pre-push run is unavoidable;
   `--no-verify` is never used.
7. It dispatches `ci.yml`.

It prints `image: <id>` and `run: <id>`. It also refuses when the worktree's image inputs differ from the commit's
(the pin is written in the worktree). Run again with the same arguments after a failure past the first push, it
resumes: a branch whose head is the commit is not pushed again. This is how the first image is pinned: its package is
private until the one-time switch below, so the first `pin` fails; after the switch, the same command resumes.

Run ids come from GitHub's own answers, never from a filtered run list: GitHub serves `run list --branch/--event`
from an index that lagged by minutes on 2026-12-02 (run 46930665030 never « appeared »), and `--workflow ci-image.yml`
answers 404 while the workflow is not on the default branch. The dispatch's answer gives `ci.yml`'s run; the image run
is the unfiltered list's push run of `ci-image` whose head is the commit.

If a push run fails and is rerun through `workflow_dispatch`, the integrator runs `ci_image.py pin <run-id>` in the
block worktree after that run.

**Weekly images.** `main`'s scheduled run builds a refreshed digest from unchanged inputs; nothing pins it
automatically. When `stale` fails (28 days), or sooner for a security fix, the integrator:
1. opens a light block;
2. runs `ci_image.py pin <scheduled run-id>` there (the label equals the tree's hash, since the inputs are unchanged);
3. runs `scripts/candidate.sh <name>` for a `ci.yml` run on the new digest;
4. ports the change to `main`.

**Publication.** A package owned by a personal account is private by default and does not inherit the repository's
visibility; GitHub's REST API cannot change it ([rest-pkg], [ghcr-vis]). The **integrator** owns the one-time switch:
- after the first image run, Package settings → Change visibility → Public;
- if the session has no browser, it asks the user for that one click (her decision is already taken);
- visibility is per package, so every later version is public.

Proof: an anonymous registry token reads D's manifest. Public pulls are free ([ghcr-bill]).

**Local parity.** `mise run ci-image:build` (podman, same contexts, `inkwell-ci:local`). `e2e:webkit` runs WebKit from
the pinned image (`ci_image.py pinned`) instead of `mcr…/playwright`. Only our layers download, since the base layers
are shared.

## 5. Proof (`gates/CI4a.toml`, which spells out each check)

- Static checks of the image definition, the workflow (per-job permissions), the pin file and the tasks.
- `check` and `verify-pin` on the tree.
- The guard's named tests, `--image`'s call log, refusal, timeout and real pre-push hook among them.
- A local podman build smoke run as `pwuser`, with the workflow's own smoke script.
- Lints.
- `github`: one green `ci-image.yml` run on `candidate/ci4a*` with this tree's inputs. It checks:
  - the smoke ran before the push;
  - one digest D, and `grype-full` uploaded;
  - a pin of D, with this tree's inputs and a date no earlier than the run;
  - decoded provenance and SBOM attestations for D;
  - an anonymous pull of D.

**Risk:** a tool a job uses without naming it may be missing from the image. CI4b's candidate run finds it; it is added
to `packages.txt` with a re-pin.

## 6. Review

**Blind Opus review of CI4 (2026-12-02), the findings applied here:**
1. Browsers checked by revision, uid 1001 = `pwuser`: applied.
2. `CI_IMAGE_INPUTS`, `verify-pin`, the label read by `pin`: applied.
3. `iproute2`; the smoke checks `ip`, `unshare`, `curl` and the `tc` path: applied.
6. `CI_IMAGE_PINNED`, with a shallow-clone stale test: applied.
7. grype `only-fixed` with scoped ignores, a full report, login before the push: applied.
8. `candidate.sh --image`: applied.
9. The one-time public switch, proven by an anonymous pull: applied.

**Blind check of `gates/CI4a.toml` (2026-12-02), 7 findings:**
1. A static `check` plus a separate `verify-pin`, no `--no-verify`, one push before the build, a real pre-push hook in
   a test: applied.
2. Two more trigger paths; `--image` refuses an unchanged image; push or dispatch accepted; the « no run appears »
   test; weekly pinning: applied.
3. The integrator's `pin` step, and `CI_IMAGE_PINNED` checked against the run's date: applied.
4. Attestations decoded: SLSA provenance v1 and an SBOM, both with subject D: applied.
5. The full ordered call log instead of a name search: applied.
6. `jdx/mise-action` named, `create-storage-record: false`, permissions checked per job: applied.
7. `grype.yaml` in flow style, a docstring-safe test regex, `test:py` read with tomllib, a `timeout` on every
   command: applied.

[ghcr-vis]: https://docs.github.com/en/packages/learn-github-packages/configuring-a-packages-access-control-and-visibility
[ghcr-bill]: https://docs.github.com/en/billing/concepts/product-billing/github-packages
[rest-pkg]: https://docs.github.com/en/rest/packages/packages
[att]: https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/use-artifact-attestations
[att-bp]: https://github.com/actions/attest-build-provenance
[gh-av]: https://cli.github.com/manual/gh_attestation_verify
[pw-df]: https://github.com/microsoft/playwright/blob/main/utils/docker/Dockerfile.noble
[wails-deps]: https://github.com/wailsapp/wails/blob/master/v3/internal/doctor/packagemanager/apt.go
