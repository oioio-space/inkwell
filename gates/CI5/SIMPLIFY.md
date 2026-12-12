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
