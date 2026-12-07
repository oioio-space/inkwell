# DEP4 — /simplify review

Reviewer: Claude Opus 5.5 (integrator), 2026-12-07, on the whole diff of the block (worker: Codex gpt-6-luna, medium).

Scope: four `jdx/mise-action` pins (5.2.9 → 5.4.0, three workflow uses and the composite action `mise-tools`), root
`go.mod`/`go.sum` (xz 0.5.18, x/tools 0.53.0, blake3 1.5.3, indirect x/net 0.63.0 and x/telemetry from `go mod tidy`),
`protocol/go.mod`/`go.sum` (blake3 1.5.3), the x/tools pin of `scripts/deadcode.sh`, and the DEP4 section of
`docs/plans/2026-11-22-dep1.md`.

## Applied

- None needed: the diff is the version pins and their sums only; no code changed.

## Set aside

- Wails v3 3.1.0 from #14: left to WAILS1, its owner (library, CLI and webview runtime together; decision logged).
- blake3's `Hasher` grows about 15 KiB (buffers `MaxSIMD` chunks): our hot path calls `Sum256` and Bao on whole
  buffers, no long-lived `Hasher`; the gate's benchstat on `internal/blob` is the proof, not this note.
- xz 0.5.18 caps the default LZMA dictionary at 128 MiB: our only use is `internal/sidecar/fetch` (build-time archives
  of typst and tinymist, pinned by SHA-256); xz -9 needs 64 MiB.

## Verified

- Reuse, simplification, efficiency, altitude: nothing to reuse or simplify in a version bump; the deadcode pin keeps
  its single source (go.mod) and its history line.
- Every `jdx/mise-action` use in `.github/` is on the v5.4.0 tag's commit `3277a0f272901982804abc53abd93520db809be4`
  (read from the GitHub API on 2026-12-07); none on 5.2.9 is left.
- The Bao seek workaround (our upstream PR #29, not in 1.5.3) is unchanged.
- Invariants: no new dependency, no import of Automerge or libp2p moved; secrets none.
