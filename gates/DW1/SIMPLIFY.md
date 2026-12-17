# DW1 — /simplify report

Reviewer: Claude Opus 5.5 (integrating session), inline review of the whole block diff (5 files, ~90 lines):
`cmd/inkwell/wc1_native_test.go`, `frontend/src/workspace/nativeCloseProbe.ts`,
`frontend/src/workspace/workspace.svelte.ts`, `scripts/heavy.sh`, `scripts/wc1-webkit.sh`. Angles: reuse,
simplification, efficiency, altitude.

## Applied

- [done] `scripts/heavy.sh`: the `INKWELL_HEAVY_CPU` explanation was written twice (header and inline above the
  `systemd-run` line); the inline copy is removed, the header is the one place that documents the variable.

## Set aside

- [obsolete: the probe needs the names of the unsettled waits and only `saveForClose` knows them; an optional `Set`
  costs nothing when absent and keeps the production path unchanged] `saveForClose(signal, pendingNames?)` adds a
  parameter used only by the native walk's probe.
- [obsolete: a test fixture held for at most one close deadline; a 10 ms poll is cheaper to read than an fsnotify
  watch and the store's own goroutine is the one that waits] the held disk write polls two files every 10 ms.
- [obsolete: `Promise.race` subscribes to `aborted`, so its later rejection after a successful save is handled; no
  unhandled rejection] the abort listener stays registered after a successful save until the 5 s timeout fires.

## Verified

- Reuse: `p.until` already accepts several space-separated event names (used by `seed` for `durable durable-failed`);
  `awaitNative`, `closeFailed` and `keys.close` are reused unchanged; no new helper duplicates an existing one.
- Altitude: the race is closed at its cause (the disk fault ended the save before the native view could render the
  saving banner); the fixture now holds the write until the banner (bit 2) is seen, instead of any deadline being
  raised. No deadline, count or assertion is weakened.
- Full-speed native walk (both tests, 13 subtests) green after the change; `go vet -tags wc1native ./cmd/inkwell` ok;
  Biome and svelte-check clean.
