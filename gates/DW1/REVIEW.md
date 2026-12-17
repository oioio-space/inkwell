# DW1 — reviews of the plan and the gate before the freeze

Reviewer: blind Opus, read-only, no tests run.

## Round 1 — REJECT

1. major: `structure` matched the first `fault-release`, which the fix removes before the close: red with the right
   fix. Fixed: ordered matches on the calls (remove before `keys.close`, write after the banner).
2. major: three walks on one core pass `go test`'s default 10 min. Fixed: `-timeout` scales with `WC1_NATIVE_COUNT`.
3. major: `saveForClose` checks its signal only after its waits settle, so the probe could not report a held wait.
   Fixed: an optional `pending` set; the probe races the save against its signal; `seed` waits 10 s.
4. minor: a second form of the race (the banner rendered and replaced between two polls). Named in the plan.
5. checked: the hold keeps W-6's checks; the store stream's one-request queue and W-4's deadline. Noted in the plan.
6. major: nothing proved that a close held a write. Fixed: `fault-held`, awaited by the test at each close.
7. minor: `walk` judged `FullDiskRetry` only. Fixed: every subtest three times, the six Recovery cases present.
8. checked: the `walk` bash and the caps.
9. minor: the CPU quota must be on `heavy.sh`'s `systemd-run` line. Checked by `structure`; no cap in CI, said.

## Round 2 — REJECT

1. major: the typed key's throttled save can be held before the first close (`fault-armed` is written before
   `inputCut`), the close's flush queued behind it on the one-request store stream, so no new `fault-held` comes:
   « a new one per close » would race the other way. Taken: a held write is one seen more times than at the last
   release; `fault-held` is recorded once per held write.
2. minor: the first `requestRecovery` removes an absent release: `ErrNotExist` ignored.
3. minor: when the abort wins, the probe's `finally` runs while the save is pending: harmless, said.
4. accepted: the regexes, `walk`, the 10 s `seed`, the caps.
