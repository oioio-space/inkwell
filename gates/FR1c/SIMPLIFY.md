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

## After the rebase on CT1 (2026-12-23)

`done` failed in `test:py`: SF1's sidecar-fetch reach analysis (`scripts/ci_image_test.py`) called `formal-checks` a
fetching job through tla-check.sh → formal_cache.py → gate.py → `mise run sidecar:fetch` (FR1c's REHEARSE_SETUP).
Root cause: formal_cache.py only *mentions* gate.py in its docstring, and the analysis's SCRIPT pattern, unlike its
`mise run` and fetcher patterns, followed a path quoted in backticks although its comment says a backticked name runs
nothing. Fix: SCRIPT skips a backticked path (no backtick command substitution of a script exists in the repository:
`git grep` found four mentions in messages), the mention is quoted, and a new case kills the reverted pattern.
Rejected: a sidecar cache step in `formal-checks` (it never fetches), or excluding gate.py from the analysis (would
hide a real call). [done]

## Rebase onto MQ2 (2026-12-23)

The block's code diff (scripts/gate.py, gate_rehearse_prepare_test.py and its mutants, ci_image_test.py,
formal_cache.py) is byte-identical before (f6a64d62..ca5bb5a8) and after (9e053052..ea54da1b) the rebase; mise.toml's
test:py line only gained MQ2's tests besides FR1c's own. This review still covers the code as committed. [done]
