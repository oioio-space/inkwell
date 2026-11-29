# Diff : 915c25c.. (working tree of the CI3c worktree, uncommitted)

Reviewer: Opus (block session), 2026-11-29, `/simplify` with four read-only angle agents (reuse, simplification,
efficiency on Sonnet/Haiku, altitude on Sonnet), findings checked and applied by Opus. Scope: `scripts/heavy.sh`
(`job_tmpdir`), `scripts/heavy_tmpdir_test.py`, `scripts/gate.py`, `.env.reference`, `mise.toml`, the plan.

## Dropped before the review (measurement, plan § 1 and § 6)

- `scripts/verdict_cache.py` (store extracted from `formal_cache.py`), `scripts/test_cache.py` (svelte-check wrapper) and
  their tests were written in TDD and green, then deleted: svelte-check takes 4.7 s, Vitest's only sound key hits 12 % of
  commits, gremlins tens of seconds on rare hits. A shared module with one user is not kept for later [obsolete: deleted, plan § 6]; `formal_cache.py`
  and its tests are back to `main` byte for byte.

## Applied

- **Simplification.** `job_tmpdir` had four nested guards, an empty-string sentinel and a duplicated fd close: the
  checks moved to `lock_slot_tmpdir` (one early return per refusal), the fallback is a single `||` branch. The slot name
  is read from `INKWELL_HEAVY_SLOT`, exported just before, instead of being passed again as an argument.
- **Efficiency.** The leftover-process test polled `flock -n` every 50 ms in a new bash; the holder now prints a
  readiness line and the test reads it (one process, no sleep).
- The five hand mutants of the restructured function (ignore `INKWELL_FORMAL_NO_CACHE`, drop the symlink check, skip the
  emptying, one name for every slot, skip the folder lock) each turn `heavy_tmpdir_test.py` red; green restored.

## Set aside

- **Reuse: share `load_gate()` from `formal_cache_test.py`.** Importing one test module from another couples two
  suites for four lines; the new test keeps its own loader.
- **One bypass variable instead of two (simplification, altitude).** The task asks `gate.py` to set
  `INKWELL_TEST_NO_CACHE`; `INKWELL_FORMAL_NO_CACHE` also implying it keeps one switch for a person, as the plan says.
- **One stable `TMPDIR` for every slot (altitude).** Simpler, but a killed job's scratch could only be swept by age while
  gates run for hours; the per-slot name keeps the exact cleanup of 2026-11-23 (plan § 2).
- **Forks on the startup path (`mkdir`, `chmod`, `find`; efficiency).** A few milliseconds per job against jobs of
  seconds to hours; keeping the folder across jobs would leave scratch behind, which the per-job removal exists to avoid.
- **Fewer end-to-end `heavy.sh` launches in the test (efficiency).** The suite runs in under a second; sourcing the
  function alone would not exercise the slot locks it depends on.
- **Hand-maintained `test:py` list.** Existing practice, outside this diff.
