# TMP2 — /simplify of the block diff (2026-12-12)

Diff: `scripts/wc1-webkit.sh` (runtime folder for sockets only, work folder on disk, real go on PATH,
`--native-only`), `frontend/src/workspace/nativeCloseProbe.ts` (`publish` asks for the document), and
`cmd/inkwell/wc1_native_test.go` (`nativeFixture` on disk). Reviewed by the integrating Opus session; the diff is
small and in one script, one probe and one test helper, so no review agents were started.

- **Reuse:** the probe uses the existing `PendingText.ready()` instead of a wait of its own; the script keeps one
  `trap` for both folders; `mise which go` instead of a hard-coded tool path.
- **Simplification:** `--native-only` reuses `native_walk` unchanged and returns before the browser legs; no second
  script.
- **Efficiency:** the case folders (about 130 MB of sidecars each) moved from the tmpfs runtime folder to TMPDIR on
  disk; only sockets stay in `/run/user/<uid>`.
- **Altitude:** the sandbox failure is fixed where the runtime folder is chosen (sockets in the standard runtime
  place), not by disabling WebKit's sandbox or unsetting TMPDIR; the probe's failure is fixed by asking for the
  document as a typed key does, not by a longer wait.

Applied: `nativeFixture` moved to `os.MkdirTemp("", …)` (the first trial left it under XDG_RUNTIME_DIR, in RAM).
Set aside: none.
