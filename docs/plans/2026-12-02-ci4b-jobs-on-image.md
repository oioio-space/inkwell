# CI4b — the CI jobs run on the image (standard tier, tooling)

**Decisions.** The user's (`docs/design/decisions-utilisatrice.md`, 2026-12-01 and 2026-12-02): no apt at test time, and
the image is public. CI4a (merged, `docs/plans/2026-12-02-ci4a-ci-image.md`) builds the image, pins it in
`.github/ci-image-pin.env` and guards it with `scripts/ci_image.py`. CI4b moves the jobs onto it and supersedes CI3k.

**Constraint.** A container is not the host:
- Docker's seccomp and AppArmor profiles refuse user namespaces ([docker-seccomp]);
- a job container has no systemd user manager;
- kernel modules are the host's.

The sandbox (ADR 0044) and netsim test exactly these, so each job is placed where its subject lives.

## 1. Per job

Every job runs on `runs-on: ubuntu-24.04`. Top-level permissions are `contents: read`; no job grants `id-token` or
`packages`.

| Job (id → name) | Where | Why |
|---|---|---|
| `ci-image` | host, permissions exactly `contents: read` + `attestations: read`, `GH_TOKEN` | Verifies the pin (§2) and outputs it. The container jobs `need` it; in [gha-ctx], `container` sees `needs` but not `env`. |
| `checks` → `ci` | **container** on `needs.ci-image.outputs.image`, `options: --privileged --init --ipc=host --user 1001` | Needs GTK dev, the validators and strace. `--privileged` removes Docker's seccomp and AppArmor, so `sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0` gives tier N as today. The VM is single-use and the job already has passwordless sudo, so this opens nothing new. The job runs `mise run ci:checks:image` (`ci:checks` without `cover:check`), and then `mise run sidecar:trace`. In `test:ci`, `scripts/test-pkgs.sh` leaves out `$INKWELL_HOST_TESTS`, and each module writes a gotestsum `--jsonfile`. It keeps the name `ci`, which frozen gates read. |
| `ci` → `ci-frontend`, `ci-e2e-1/2` | container, same options | The frontend and e2e parts only. |
| `netsim` | container, same options + `/lib/modules:/lib/modules:ro` | `sudo modprobe -a sch_netem nf_tables` loads the host's modules; there is no fallback. It never fired in runs 46752081590 and 46740527942, and a missing module now fails by name. |
| `sandbox-tier-n` (new) | **host**, no packages | Tier N's delegated scope needs the runner's systemd user manager. Steps: setup-go and the sidecars, the sysctl, then linger and `user@<uid>` started. It then installs a session bus from ready files in `.github/ci-host/`: `dbus.socket`, `dbus.service` running `/usr/bin/dbus-daemon --config-file=%h/.config/inkwell-ci/session.conf`, and a minimal `session.conf`, all derived from upstream ([dbus-units]). The runner has `dbus-daemon` but neither `dbus-user-session` nor a guaranteed `session.conf` ([ri]). It keeps the `/proc/self/cgroup` check under `systemd-run --user --scope`. Then `systemd-run --user --scope -- go test -json -short -timeout=8m -covermode=atomic -coverpkg=./... -coverprofile=coverage.host.out $INKWELL_HOST_TESTS`, and today's tier assertions. |
| `coverage` (new) | host | `needs: [checks, sandbox-tier-n]`. It runs `test -s` on `coverage.out`, `coverage.protocol.out`, `coverage.host.out` and the three `go-test.*.json`. Then `scripts/cover.sh --check` merges the profiles, reads the module from `go.mod`, and requires the host profile when `INKWELL_HOST_TESTS` is set. Codecov moves here. |
| `sandbox-stock`, `sidecars-arm64`, `formal*` | host, unchanged | `sandbox-stock` runs `$INKWELL_HOST_TESTS`. |

- **The host list.** `INKWELL_HOST_TESTS` = `./internal/sidecar/... ./internal/typst/... ./internal/language/...
  ./internal/app/...` is set in the workflow `env` and declared in `.env.reference`. It is unset locally, so
  `mise run ci` does not change. `test:ci` keeps `-short -timeout=8m -covermode=atomic -coverpkg=./...`, and the
  protocol module keeps `-race`. `go-test.*.json` join `.gitignore` and `scripts/clean-artifacts.sh`.
- **`-coverpkg=./...` on the bare host** builds no GTK. `go test` selects the covered packages among the dependencies of
  the packages it tests (`load.SelectCoverPackages` over `load.TestPackageList`, [go-coverpkg]), and the test graph of
  `$INKWELL_HOST_TESTS` has no package with `#cgo pkg-config` (`go list -deps -test`: only `net`, `os/user`,
  `runtime/cgo` use cgo). Measured on 2026-12-02 with an empty `GOCACHE` and `PKG_CONFIG=/bin/false`: the host
  packages' tests build with that flag (exit 0), while `go build ./cmd/inkwell` fails on wails' pkg-config (exit 1).
  The coverage proof holds: the profiles are `-covermode=atomic` both, `cover.sh` sums each block's counts across them,
  and the covered set of the two runs is the union of their dependency graphs, which is the graph of `./...`.
- **sidecar:trace** stays in `checks`, because the host has no strace and apt is excluded. Under `--privileged` no
  Docker filter sits between the traced binaries and the kernel. Those binaries run bare: typst is the static musl
  build, tinymist is the gnu build on noble's glibc.
- **mDNS tests** (`internal/transport/p2p`) stay in the container: the bridge's `eth0` is multicast-capable, and
  `IP_MULTICAST_LOOP` delivers within the namespace. If they skip, the gate is red and they move to the host job.
- **Known difference.** The e2e instances use the per-process memory bound (ADR 0042); `sandbox-tier-n` proves the
  aggregate scope.
- **GHCR outage.** The run is red; rerun once GitHub's status shows the incident.
- **Cost.** About five pulls of roughly 1.4 GB, free ([ghcr-bill]); the apt and browser Actions caches disappear.

## 2. Verification (job `ci-image`)

1. A sparse checkout of `scripts/ci_image.py`, its inputs (the Dockerfile, `packages.txt`, `build-iproute2.sh`,
   `fetch_pinned.py`), `frontend/package.json` and the pin file.
2. `python3 -I scripts/ci_image.py verify-pin` (the pin's inputs equal the tree's).
3. `image=$(python3 -I scripts/ci_image.py pinned)`. No pattern is re-implemented in YAML.
4. `gh attestation verify "oci://$image" --repo … --signer-workflow …/.github/workflows/ci-image.yml
   --deny-self-hosted-runners --format json`, once per predicate (SLSA provenance, then CycloneDX) ([gh-av]). Each
   certificate's `sourceRepositoryRef` must match `^refs/heads/(main|candidate/.+)$`. The job then prints its own line,
   `ci-image: verified <predicate> <D> ref=<ref>`, since `--format json` prints no success sentence.
5. The `io.inkwell.ci-inputs` label, read with `skopeo inspect`, must equal `ci_image.py inputs-hash`.

The job passes no `credentials:`: pulls are anonymous, which also serves fork PRs. `ci_image.py check` (static) gains
two refusals in `ci.yml` code:
- any image reference;
- `apt-get`, `apt install`, `install-deps` or `--with-deps`.

## 3. Removed, kept, retired, overrides

**Removed** [CI4]:
- `.github/actions/apt-packages/`, `scripts/ci-apt.sh`, `scripts/ci_apt_test.py` (and its `test:py` entry), `.github/apt/` [CI4];
- `.env.reference`'s CI3h stub variables and `APT_CONFIG` [CI4];
- `e2e:build`'s `install-deps --dry-run`; in CI, an absent browser fails instead of being downloaded [CI4];
- in `ci.yml`: the browser caches, the iproute2 cache and build, netsim's apt lines, and the scope step of the checks
  part (moved to `sandbox-tier-n`) [CI4].

**Retired gates** [CI4]. CI3h's frozen gate names scripts this block removes, and the gate-guard self-test requires that
every script and task a gate names exists. New closed list, `gates/retired.txt`, modelled on
`gates/legacy-no-deadline.txt`:
- one line per gate whose subject a later block removed, e.g. `CI3h  # CI4b: <reason>` [CI4];
- the self-test skips the existence check for a listed gate;
- a line is added only by the block that removes the subject, and the self-test case « retired gates » proves both the
  skip and the refusal for an unlisted gate.
- **Absence assertions** (review of the implementation, Opus, 2026-12-02). CI4b's own `removed` criterion names
  `scripts/ci-apt.sh` and `scripts/ci_apt_test.py` to assert they are gone, so the existence check would refuse the very
  gate that proves the removal. The exemption is the narrowest that keeps that proof: a missing script is accepted in a
  live gate only when (a) the gate is the block that retired a lot, read from the line's `# BLOCK:` comment, (b) the
  retired lot's gate names that script, and (c) every mention is a whole quoted literal (`"scripts/x.sh"`), the form of
  data, never of a call. A broader rule (« any quoted path is data ») was refused: `bash "scripts/x.sh"` is a call. The
  self-test case « absence assertions » proves the pass and five refusals (another gate, a call, quoted and called, a
  script the retired gate never named, a retired line without a block). The base guard keeps every gate, retired ones
  included, in its dependency closure: the removal shows as findings, overridden below.

**Guard overrides** [CI4]. Written once `mise.toml` and `ci.yml` are final, one reviewed entry per finding the guard
reports, each citing this plan:
- gate dependency changed: `scripts/ci-apt.sh`, `scripts/ci_apt_test.py`, `scripts/cover.sh`, `scripts/ci_image.py`;
- gate machinery changed: `scripts/gate-guard.py`;
- test file deleted: `scripts/ci_apt_test.py`;
- mise tasks changed: `test:ci`, `test:py`, `e2e:build`;
- timeout expressions rewritten: `test:ci`'s, and `ci.yml`'s `timeout-minutes` (the new `checks` job, the moved tier
  assertion).
- also reported once the code was final, each judged a consequence of this plan (reviewed one by one, 2026-12-02):
  - mise task `ci:checks`: now `ci:checks:image` + `cover:check`, the same set of tasks (§1, the split);
  - `test:py`'s run line, as a timeout expression: its `timeout 300` and `timeout 120` are unchanged; the list of
    tests changed (`ci_apt_test.py` out, `cover_test.py` and `test_pkgs_test.py` in);
  - the timeouts of `scripts/ci-apt.sh` (3) and `scripts/ci_apt_test.py` (6): the files are deleted;
  - gate dependencies changed: `scripts/ci_image_test.py` (the named tests, added only), `scripts/clean-artifacts.sh`
    (`go-test.*.json`), and the new `scripts/cover_test.py` and `scripts/test-pkgs.sh` that the frozen gate names;
  - `ci.yml`'s `timeout-minutes` count: the new jobs `ci-image` (10), `sandbox-tier-n` (30, the sidecar fetch 5),
    `coverage` (15); every cap of the jobs that existed is unchanged (35, 35, 50, 3, 45, 5, 25, 20, 30, 5, 1, 20).

**Freeze.** The gate commit is pushed together with the code. The self-test in `test:py` requires
`scripts/test-pkgs.sh`, `scripts/cover_test.py` and `ci:checks:image` to exist, so a frozen gate pushed alone would turn
`main` red.

**Residuals** [CI4]:
- **CI3k**: superseded [obsolete: superseded by CI4].
- **CI3i**: `release.yml` moves onto the image. That changes how shipped artifacts are built, so it is a separate block;
  `sandbox-probe.yml` keeps its strace install → CI3i.
- **CI3j**: GHCR retention, keeping the pinned version and the 10 newest → CI3j.

## 4. Proof (`gates/CI4b.toml`)

- Static checks of `ci.yml` (per-job permissions, `runs-on`, container options), the split, the removals,
  `.github/ci-host`, and `gates/retired.txt` (closed, CI3h only).
- The gate-guard self-test.
- The named guard tests.
- Lints.
- `github`: one green `ci.yml` run on `candidate/ci4b*` with this tree. It checks:
  - two `ci-image: verified` lines for the pinned D;
  - each container job pulled D, with « Initialize containers » ≤ 180 s;
  - `e2e:build` ≤ 240 s;
  - no real apt or dpkg output and no browser download;
  - the trace step passed, with a non-empty artifact;
  - the tier N and scope lines in `sandbox-tier-n`.

**Coverage does not drop.**
1. **Test set.** The passing packages in the JSON files of `checks` and `sandbox-tier-n` are exactly the packages with
   test files. Every skip reason is on an allow-list of reasons that already hold on today's host runner: short mode,
   other platforms, opt-in tests, the kernel version, data-dependent cases. An mDNS, sandbox-tier, root, socket,
   `/proc` or link skip fails.
2. **Figures.** Every package and the total are at least the lowest of up to three green runs with this tree's Go
   sources, minus 0.1 point. That 0.1 is the spread over five runs of 2026-12-01. The baselines are `main`'s; if `main`'s
   Go sources have moved, the integrator dispatches the pre-CI4b `ci.yml` on `candidate/ci4b-base` and names it
   `baseline: <id>`.

**Risks:**
- A runner tool missing from the image: add it to CI4a's `packages.txt` with a re-pin, in this block.
- `cmd/inkwell` tests may want a session bus: wrap the checks in `dbus-run-session`.

## 5. Review

**Blind Opus review of CI4, the findings applied here:**
- 2 (CI verification): applied.
- 4: applied.
- 5: applied.
- 9 (no credentials): applied.
- 10: applied.

**Blind check of the CI4b drafts (2026-12-02), 10 findings:**
1. `gates/retired.txt`, a closed list, with the self-test case: applied.
2. The guard overrides listed as the guard reports them: applied.
3. Verification through `ci_image.py pinned` and `verify-pin`, with a full sparse checkout: applied.
4. A `ci-image: verified` line per predicate, counted by the gate: applied.
5. A shipped `session.conf` and ready unit files; linger, `user@<uid>` and the cgroup check kept: applied.
6. `runs-on: ubuntu-24.04` on every container job: applied.
7. `test:ci`'s flags asserted; `go-test.*.json` ignored and cleaned: applied.
8. The freeze pushed with the code: applied.
9. `modprobe -a`; `go-test.protocol.json` checked; the allow-list wording; a `timeout` on every evaluator: applied.
10. Exact `ci-image` permissions, checked per job: applied.

[docker-seccomp]: https://docs.docker.com/engine/security/seccomp/
[gha-ctx]: https://docs.github.com/en/actions/reference/workflows-and-actions/contexts#context-availability
[ghcr-bill]: https://docs.github.com/en/billing/concepts/product-billing/github-packages
[gh-av]: https://cli.github.com/manual/gh_attestation_verify
[ri]: https://github.com/actions/runner-images/blob/main/images/ubuntu/Ubuntu2404-Readme.md
[dbus-units]: https://gitlab.freedesktop.org/dbus/dbus/-/tree/main/bus/systemd-user
[go-coverpkg]: https://go.googlesource.com/go/+/refs/tags/go1.27.4/src/cmd/go/internal/test/test.go
