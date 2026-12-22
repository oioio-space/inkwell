Reviewer: Claude Opus 5.5 (integrator session)

Scope: the implementation over the freeze 91a93201: `scripts/gate.py` (`REHEARSE_SETUP`), `mise.toml` (test:py),
`scripts/gate_rehearse_prepare_test.py`, `scripts/gate_rehearse_prepare.mutants.toml`, `gates/guard-overrides.json`
(6 entries). Four angles: reuse, simplification, efficiency, altitude.

## Applied

- [done] Altitude: the fix is at the root, the base tree runs the same project tasks as every worktree
  (`sidecar:fetch`, `fe:bindings`) instead of a copy of the archives or a special case in one criterion, and FR1c-1
  binds `REHEARSE_SETUP` to `scripts/worktree-prepare.sh` so the two lists cannot drift apart again.
- [done] Reuse: the sidecars are verified by the existing `cmd/sidecar-fetch` against the base tree's own manifest,
  not by new hashing code.
- [done] From the Opus re-check: `drift()` also sees `cp`, `tar`, `rsync`, `install`, `node` and `scripts/` paths
  outside the build chain (each probed: refused, the real script clean); the `build()` docstring says FR1-10 covers
  only the set-up loop.
- [done] Consistency, from `done` (scripts/scratch_guard_test.py): the base-tree test takes the system temp dir that
  heavy.sh gives each job (on disk, outside every repository) instead of choosing `~/.cache/inkwell/rehearse-tests`.

## Set aside

- Efficiency: `sidecar:fetch` adds about 14 s and `fe:bindings` 2.3 s to each base tree; both are needed for the base
  to be a real worktree, and the base tree is reused across criteria. [obsolete: measured, kept]

## Verified

- `python3 scripts/gate-guard.py --base main`: pass; the three FR1c tests pass (26.7 s through heavy.sh).
- Rehearsal of the freeze: 0 findings (gates/FR1c/REHEARSAL.md).
