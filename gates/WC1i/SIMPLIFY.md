# WC1i — /simplify of the witness

Reviewed: the uncommitted witness on the freeze 6eb572fd (`cmd/inkwell/webprocess_env_gtk.go`,
`webprocess_env_other.go`, the `runWindow` call in `main.go`, `wc1i_env_linux_test.go` without its guard line,
`scripts/wc1_native_check.py` and its test). Blind Opus review (medium) and /simplify on the same diff, 2026-12-30:
verdict ACCEPT, no M, no S, four N.

Reviewer: blind Opus worker (medium), report WC1i-code-review-report.md, 2026-12-30 20:38.

## Applied

- N3: the comment on the `skipPluginScan` call now says what a failure costs: the first preview stays slower and
  deaf to a close meanwhile, which is the defect of this block.

## Set aside

- N1: `setenv` runs after the network threads have started (`startup.go`). A glibc older than 2.41 may move the C
  environment under a concurrent C `getenv`. Theoretical, not reproduced; the app already accepts it with the
  `os.Setenv` of `internal/transport/p2p/udpbuffers.go`, and the frozen `structure` criterion pins the call in
  `runWindow`.
- N2: `wc1i_env_linux_test.go` has no `!server && !gtk3` constraint, so a manual `go test -tags server ./cmd/inkwell`
  fails on it. No task, workflow, script or gate runs that package's tests with `server` or `gtk3`. FREEZE.md records
  that the witness only drops the guard line; adding a constraint would depart from the frozen text.
- N4: `scripts/wc1_native_check_test.py` reads `CASES` from the script, so a list that lost a close case would not show
  there. Pre-existing, outside this block.

## Verified

Replayed by the reviewer on the witness: plan, structure, verdict, contracts, opener verbatim (pass); native and
modes in the pinned image, exclusive (pass); gofmt, gofumpt, go vet (wc1native, server, Windows), golangci-lint,
clock lint, env reference, arch-exec: clean; 14 Python tests, 2 mutants of 2 caught.

## /simplify angles

| Angle | Result |
|---|---|
| Reuse | `bindGTK("libc.so.6", …)` would save four lines but ties the code to glibc's file name and mislabels errors as GTK; no C-environment helper exists in the repository. Kept as written. |
| Simplification | One function, one call, a one-line stub. Nothing to remove. |
| Efficiency | One symbol lookup and one call per launch; not a hot path. |
| Altitude | Right depth: WebKit settings do not stop the scan (measured in the plan); Wails exposes no hook; the environment variable is GStreamer's own switch. |
| Dead code | None. `test_sheet_mu_01b_failure_is_refused` overlaps the two new loops in part but also checks the parent's failure. |
