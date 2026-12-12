# WAILS1 — /simplify (2026-12-12)

Diff: the three Wails pins and their locks (`go.mod`, `go.sum`, `mise.toml`, `mise.lock`, `frontend/package.json`,
`frontend/pnpm-lock.yaml`), and the WC1 verdict (`scripts/wc1_native_check.py` and its tests).

- **Reuse:** the verdict stays the one script TMP2, CI5 and this gate share; no second judge in the gate.
- **Simplification, applied:** the excused parent is derived from `FM1` (`rpartition("/")`), not spelled twice.
- **Efficiency:** nothing on a hot path; the dependency graph shrinks (`go mod tidy` drops `adrg/xdg`,
  `mattn/go-colorable`, `mattn/go-isatty`; adds `golang.org/x/term`).
- **Altitude:** the review's finding is fixed in the shared verdict, so CI5's `desktop-walk` job gains the stricter
  rule too, rather than a local check in this gate only.
- **Set aside:** the required-case check and the any-failure check overlap for a required case that fails; both stay,
  since the first also catches a required case that never ran.
- **Security, secrets, style:** no Go source changes; no secret; the upgrade's security question (GHSA-r5j2-ghh9-2jqw)
  is answered in the plan.
