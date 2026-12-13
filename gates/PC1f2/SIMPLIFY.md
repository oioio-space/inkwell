# PC1f — /simplify review

Reviewer: Claude Opus 5.5 (main session), 2026-12-14, inline on the whole block diff (one test file, 14 changed
lines, plus two guard overrides; four parallel agents judged out of proportion).

## Applied

- One helper, `childContext`, for both child launches of `restart_linux_test.go` (`TestRestartBarrier`,
  `TestFirstLaunchJoinRestarts`), instead of two fixed 90 s bounds: the same class of defect, fixed once.
- The child keeps its `select`, now on the answer or the stream's context: a closed stream ends the wait at once,
  with no clock of its own.

## Set aside

- A shared helper package for test deadlines: no other test in the repository derives a child's bound from
  `t.Deadline()`; `wc1_close_test.go`'s 5 s bound runs under `synctest` (controlled time), not the same class.
- Warming the sidecar caches before the window, or a fake clock: plan §3 (start-up would still be timed; the work
  is CPU, not timers).
- The probe's 5 s per-launch bound under extreme starvation (1 %): a product observation in plan §3, not this
  block's defect; nothing in this diff depends on it.

## Verified

- `go vet ./cmd/inkwell` clean; `scripts/gate-guard.py --base main` passes with the two overrides citing the plan.
- Starved runs with the fix (cold cache, 2 % CPU): 4/4 pass, 49-53 s (plan §4); without it, CI's signature.
