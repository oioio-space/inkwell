# E2E3g pre-freeze review

Standard tier: blind Opus review with the method's checklist (plan `docs/plans/2026-12-03-e2e3g-one-read.md`, the gate
draft and the replay evidence), 2026-12-03. Verdict: fix the gate before the freeze; cause and fix sound.

- Cause proven: the overlay replay fails 20 of 20 with the CI message at 0.22-0.23 s; the CI's 0.24 s leaves only the
  start-up `refresh` path. Rename-over saves are atomic and several writes in one debounce merge into one flush.
- Applied: residual paths (a writer pausing over two debounces; `hashDisk`'s chunked read of a large file) reworded and
  tagged → FW1; the history (460b582 added the hold for `os.WriteFile`; 4d24275 treated this same CI failure at
  start-up and created the second read); the root fix chosen is one read per decision and `refresh` only marking fresh
  files dirty, so every decision is made after a debounce; the test hook fires after the single read, inside the
  decision, under `p.mu`, never in `diskHash`, and blocks the watch goroutine until the test releases it; sentinel and
  event-count signals in `TestWatchIgnoresOtherFiles` and `TestExternalEditNotified`; caps raised to the standard 45 min
  ceiling, go-replay dropped (go-named runs each hook subtest 30 times); no-wall-clock forbids `watchDebounce` and
  `time.Sleep(` in `watch_test.go`; tier standard.

Freeze run on main at rest, 2026-12-03: go-named red (hook subtests absent), code-mutants red (catalogue absent),
no-wall-clock red (the current tests wait on wall-clock windows), simplify-report red (no report); go-stress 308 s,
go-project 86 s, go-consumers 129 s and lint green; inventory red only on main's red run, now filed → E2E3g.
