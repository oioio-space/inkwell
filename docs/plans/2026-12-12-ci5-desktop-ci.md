# CI5 — the desktop in GitHub CI (2026-12-12)

Light tier (tooling, no product code). Gate: `gates/CI5.toml`.

## Why

GitHub CI ran neither the package test nor the native walk, so two defects stayed unseen. WK1: the installed app showed
an empty window on Ubuntu 24.04 (WebKitGTK 2.52.6) for 8 days; PKG-01 of `pkg:test` catches it
(`docs/plans/2026-12-12-wk1-webkit-tla.md`). TMP2: WC1's native walk (`scripts/wc1-webkit.sh --native-only`) was broken
for 2 weeks. Both are fixed; CI must now run both.

## Where: the stock runner or the CI image

- The stock `ubuntu-24.04` runner has what the package test needs and nothing of what the build needs. Its image lists
  Podman 4.9.3 and Xvfb, and no GTK 4, WebKitGTK or mutter ([runner-images README][ri]). It is the R1 target: the
  distribution's `libwebkitgtk-6.0-4` is 2.52.6 in noble-updates ([packages.ubuntu.com][pu]). 4 vCPU, 16 GB, 14 GB disk
  ([hosted runners][hr]).
- The CI image has the build libraries (`libgtk-4-dev`, `libwebkitgtk-6.0-dev`, `build-essential`, Playwright's
  Chromium) and the rule of CI4a, the user's decision of 2026-12-01: no apt at test time (apt took up to 1018 s on run
  46711098262, `docs/plans/2026-12-02-ci4a-ci-image.md`). `ci_image.py check` enforces it on `ci.yml`: a first version
  of this job that ran `apt-get` there failed `mise run lint:actions`. `release.yml`, which may use apt, is not where the
  candidate runs go (`scripts/candidate.sh` dispatches `ci.yml`). The image lacks only `mutter` (and Podman, which a
  container job cannot use: no sub-uid range, as `release.yml` notes).
- Decision: split by what each side has. Three jobs of `ci.yml`, in parallel where they can be:
  - `desktop-pkg` (image): `mise run pkg:build` plus `scripts/pkg/build-prev.sh prev`, uploaded as artifact;
  - `desktop-install` (stock runner, after `desktop-pkg`): root Podman, `PKG_DISTROS=ubuntu:24.04`, PKG-01 to PKG-11, with
    the distribution's WebKitGTK inside a clean container, nothing built or installed on the host (so no apt);
  - `desktop-walk` (image): `wc1-webkit.sh --native-only` under a private D-Bus and headless mutter, judged by
    `scripts/wc1_native_check.py`.
- The image gains `mutter`, `dbus-daemon` and `libgl1-mesa-dri` in `packages.txt` (CI4a flow: `scripts/candidate.sh
  --image ci5`). One job on the stock runner with apt was the alternative: simpler, about 1.5 min of apt, but it breaks
  the decision above and the guard.
- Debian 13 and Fedora 44 stay in `release.yml`: they would add about 100 s each to the chain and the defect class (the
  distribution's WebKit) is Ubuntu's today.

## One verdict for the native walk

`gates/TMP2.toml`'s `native` criterion judged `native.jsonl` inline, and a frozen gate cannot change. The same judgement
now lives in `scripts/wc1_native_check.py` (every case passes except `TestWC1NativeClose/SHEET-MU-01b`, red for FM1 and
not for the sandbox exit or the early probe read), with `scripts/wc1_native_check_test.py` in `test:py`; the CI job and
loops call it. When FM1 lands the case passes and the check accepts that too. `wc1-webkit.sh` no longer runs
`playwright install --with-deps webkit` for `--native-only` (an apt call the walk does not need).

## Time

Measured: the slowest job of the last green `main` run (48914646848) is `ci-e2e-1`, 1595 s, so the run lasts about 27
min; `sandbox-stock` 224 s. Locally `pkg:build` 30-40 s warm, `pkg:test` on ubuntu about 100 s, the walk about 45 s after
`e2e:build`. Estimates for GitHub, unmeasured until the candidate run: `desktop-pkg` 9 min cold, 6 warm (container start
<= 180 s as CI4b measured, cgo build, previous package); `desktop-install` 4 min; `desktop-walk` 10 min. Wall time about
14 min after the image is pinned, inside the 27 min of the longest job; about 23 runner-minutes more per run, parallel.
The gate fails a desktop job past 25 min.

## Not covered

SHEET-MU-01b stays red until FM1, accepted by name. Fedora's and Debian's package tests stay at release time.

[ri]: https://github.com/actions/runner-images/blob/main/images/ubuntu/Ubuntu2404-Readme.md
[pu]: https://packages.ubuntu.com/noble-updates/libwebkitgtk-6.0-dev
[hr]: https://docs.github.com/en/actions/reference/runners/github-hosted-runners
