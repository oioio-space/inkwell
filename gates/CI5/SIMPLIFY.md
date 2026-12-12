# CI5 — /simplify of the block diff (2026-12-12)

Diff: three jobs in `.github/workflows/ci.yml` (desktop-pkg, desktop-install, desktop-walk), three packages in the CI
image (`mutter`, `dbus-daemon`, `libgl1-mesa-dri`), `scripts/wc1_native_check.py` and its test (in `test:py`), and
`scripts/wc1-webkit.sh` skipping the apt-based Playwright install for `--native-only` in CI. Reviewed by the integrating
Opus session.

- **Reuse:** the jobs call the existing `pkg:build`, `scripts/pkg/build-prev.sh`, `scripts/pkgtest/run.sh` and
  `wc1-webkit.sh --native-only` instead of new scripts; the cache steps and the container options are the `ci` job's;
  the walk's verdict, written inline in TMP2's gate, is now one script that both CI and later gates call.
- **Simplification:** one job per environment (image for builds and the compositor, stock runner for podman); no apt
  in `ci.yml` (`ci_image.py check`).
- **Efficiency:** desktop-walk starts beside desktop-pkg; only desktop-install waits on the packages. Debian 13 and
  Fedora 44 stay in `release.yml`, off every push.
- **Altitude:** the defects stayed unseen because nothing ran the installed app on the target engine; the jobs run the
  very checks that would have caught WK1 and TMP2, rather than a proxy (a version check, a text scan).

Applied: the gate's apt check skips desktop-install, whose apt runs inside `pkg:test`'s own container; the walk's
threshold is the measured 12 cases. Set aside: none.

## Candidate round 1 (run 48927400879)

The first GitHub run showed the window draws on Ubuntu 24.04 (WK1 confirmed) and two defects the local machine hid:

- **SAV-03b read French texts on an English runner.** The app takes its language from the locale
  (`internal/i18n/system.go`); the walk asserts the French « Non enregistré ». Root cause: the test inherited the
  machine's locale. Fix: `nativeProcessStart` pins `LC_ALL=fr_FR.UTF-8` and `LANGUAGE=fr` for the app it starts, like
  it already pins the rendezvous off. Replayed locally under `LANG=en_US.UTF-8 LC_ALL=en_US.UTF-8`: 12 passed,
  SHEET-MU-01b failing for FM1, as on a French machine. Set aside: making the walk language-neutral (asserting
  message keys instead of texts), which would stop checking what a person reads.
- **PKG-01 found quic-go's UDP receive-buffer warning in the app log.** That is a product question (how the app
  reports a kernel limit), not CI's: block QB1, before CI5's next candidate. The pattern is not widened.

The image pin moves to the image built with the compositor packages (`mutter`, `dbus-daemon`, `libgl1-mesa-dri`).

## Candidate round 2 (run 48935935903)

All three desktop jobs and the whole run green on 584d2d6 (rebased on QB1). Between the rounds an Orca automation
agent (opencode, « resources high ») removed this worktree, then committed d327164 here with `--no-verify` and
force-pushed `candidate/ci5`: it filtered the quic-go line out of PKG-01's log check through `grep -q … | grep -iv`,
which can never fail, so it disabled the check. The commit was dropped (archived in ~/inkwell-archive/2026-12-12/),
the automation disabled; the candidate measured here never contained it.
