# FR1d — measurements before the freeze (2026-12-23)

Witness: the worktree's implementation (`scripts/gate.py`, `scripts/gate_rehearse_guard_test.py`,
`scripts/gate_rehearse_guard.mutants.toml`, FR1's catalogue anchor, `mise.toml` test:py, the new-gate skill), not
staged. Each criterion run verbatim (`bash -c` of its command, cwd the worktree, `MISE_TRUSTED_CONFIG_PATHS` set),
three times, on a machine with no other heavy job.

| Criterion | Exit (×3) | Duration (×3) | Cap | Last lines |
| --- | --- | --- | --- | --- |
| py | 0, 0, 0 | 0.9, 1.0, 0.9 s | 30 s | `OK` (2 tests) |
| mutants | 0, 0, 0 | 5.0, 5.2, 5.1 s | 30 s (inner 20 s) | control passes; 7 of 7 killed by their named test |
| runner-tests | 0, 0, 0 | 19.9, 19.8, 19.7 s | 90 s | `OK` |

Red on the base: checked before the freeze with `main`'s `scripts/gate.py` under the new tests (a copy outside the
worktree): FR1d-1 fails (3 failures, 1 error), FR1d-2 passes, so FR1d-1 proves the change and FR1d-2 guards FR1-17's
refusals; on B + D, `py` stops at « missing FR1d-1 » (no test file) and `mutants` at « FR1d mutants: catalogue ids »
(no catalogue). The rehearsal (`gates/FR1d/REHEARSAL.md`) replays both halves.
