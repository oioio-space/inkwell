# DW1 — the native walk's recovery case races the close it observes

Tier: standard (a test harness of WC1 and its probe; no product rule changes). Gate: `gates/DW1.toml`. Run: GitHub CI
50021514903 on `main` 8bbc0d0f/2e17da9a, job `desktop-walk`, first attempt red, the rerun of the same commit green;
first red of this job in about 60 runs since CI5.

## 1. Failures and causes

Method v2 rule 16: a real-time test that fails under load is redone on a controlled time. Reproduced on `main` with the
walk under a CPU quota (`systemd-run --user --scope -p CPUQuota=…`): 2 cores, 0 of 5 walks red; 1 core (≈ 230 s a
walk, the CI's ≈ 240 s), 1 of 5 red (`~/inkwell-archive/scratch/walk-local/`).

| Where | What fails | Cause |
|---|---|---|
| `TestWC1NativeRecovery/FullDiskRetry`, `requestRecovery`, second close (local, 1 core) | `GTK view state = 12, expected mask 2`: the saving banner (bit 2) is never seen; the native view goes from « active » straight to the dialog | The `disk` fault (`nativeStoreFault`) answers ENOSPC at once. `closeCoordinator.watchView` renders the state it reads, not every transition (`cmd/inkwell/close_view.go`): when the attempt has failed before its loop runs, the view goes from nothing to the dialog, by design (the last state wins). The test asks to see a hold that its own fault ends before a render: it races the product. On the first close of the same run the banner was seen (state 3). The evidence fits a second form as well: the banner rendered through `InvokeAsync` and replaced between two `native-state` polls (each a round trip through the page). Both are the test racing a hold its own fault ends at once |
| the same case, `seed` (CI) | `timed out waiting for durable` after `write`, 5 s after the app's start, before the fault is armed | Not reproduced in 10 local walks. The probe's `durable` runs `saveForClose(AbortSignal.timeout(5000))`, which checks the signal only once its three waits (`repo.flush`, the Go writes pending, the projection's `writeAll` in automatic saving) have settled: a held wait keeps the probe silent, and `seed`'s own 5 s bound ends first, so the walk only knows the answer did not come |

## 2. Fixes

- **The disk fault holds, then fails, under the test's control.** While `fault-armed` exists and `fault-release` does
  not, a store write records `fault-held` (once per held write) and waits (polling the two files every 10 ms); once
  `fault-release` exists it returns ENOSPC, as now; once `fault-armed` is gone it saves. `requestRecovery` removes
  `fault-release` (absent the first time: `ErrNotExist` ignored), sends the close, awaits a held write — `fault-held`
  seen more times than at the last release, so the typed key's throttled save, held before the close with the close's
  own flush queued behind it on the one-request store stream, counts, while a close that holds nothing fails the test
  — awaits the banner (W-6, « Enregistrement… » during the
  hold), then creates `fault-release` and awaits the abort and the dialog. The store stream serves one request at a
  time (`internal/bridge/storestream.go`), so a held write also queues the page's later store requests until the
  release, as the `store` mode's hung write already does; the cuts are taken on the Go side, so the banner does not
  wait on the store. If W-4's 5 s deadline came first, the close would still fail into the dialog. The `store`, `hang`, `crash` and `auto` cases are unchanged. Alternatives set aside:
  accepting the dialog without the banner in the disk case (drops W-6's check where the hold is real); a longer poll
  bound (a guess, and the hold can still end before a render); latching a « banner shown » event (the product may
  rightly never show it when the failure comes first).
- **`durable` answers even when it fails.** `saveForClose` takes an optional `pending` set, filled with the names of
  its waits (`flush`, `writes`, `projection`) and emptied as each settles; no other caller passes it. The probe races
  the save against its 5 s signal and, on the abort or an error, sends `durable-failed` with the error, the elapsed
  time and the waits still pending. `seed` waits 10 s for `durable` or `durable-failed` and fails at once on the
  latter with that evidence. When the abort wins, the probe's `finally` (`resumeAfterClose`) runs while the save is
  still pending, which is harmless: `seed` fails at once. This is diagnosis: the cause of the CI timeout is filed as DW1b if a walk
  shows it again (→ DW1b), not guessed.
- **A repetition on a slow machine.** `scripts/wc1-webkit.sh` reads `WC1_NATIVE_COUNT` (default 1, `go test
  -count`, with `-timeout` 10 min per count), and `scripts/heavy.sh` adds `-p CPUQuota=$INKWELL_HEAVY_CPU` to its
  `systemd-run` scope when set (no cap in CI or without user systemd, as for memory), so the walk can be repeated on
  one core without editing either script.

## 3. Proof (gate `gates/DW1.toml`)

The race is rare: on `main`, under one core, 1 of 10 whole walks failed, 0 of 20 runs of `FullDiskRetry` alone and 0
of 5 runs of the close cases followed by it (`gates/DW1/FREEZE.md`). No repetition the gate can afford is red on
`main` with confidence, so the red is structural and the repetition shows no regression:

- `structure` (red on `main`): the disk fault records `fault-held` and waits for `fault-release`; `requestRecovery`
  removes the release before the close, awaits `fault-held` and the banner, then creates the release; the probe
  sends `durable-failed` on the abort; `seed` fails on it; the walk's `-timeout` scales with the count; the CPU quota
  is on `heavy.sh`'s `systemd-run` line.
- `walk`: the whole native walk three times in one run under one core (`WC1_NATIVE_COUNT=3`,
  `INKWELL_HEAVY_CPU=100%`): every Close and Recovery subtest passed three times, none failed, and each
  `FullDiskRetry` held a write at each of its two closes (asserted by the test itself).
- `vet` (`go vet -tags wc1native ./cmd/inkwell`), `types`, `inventory`, `simplify-report`.
