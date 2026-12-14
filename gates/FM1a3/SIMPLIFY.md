# FM1a3 — /simplify

Reviewer: Claude Opus 5.5 (integrator), from four parallel Sonnet passes (reuse, simplification, efficiency,
altitude) on the block diff, 2026-12-14.

## Applied

- The test's `Memory` adapter extends `MemoryStorage` (`src/workspace/memoryStorage.ts`) instead of copying it; only
  the late-remove latch (`hold()`) and `chunks()` remain.
- One `incompressible(n)` and one `reloaded(storage, id)` in `memoryStorage.ts` (a test-only module), used by
  `removeDoc.test.ts` and FM1a3-A1, instead of two copies each.
- `fresh()` builds storage, repo, storage layer and id once for FM1a3-3..5.
- FM1a3-5 asserts the size relation it relies on (increment between one and two snapshots) instead of quoting
  measured byte counts in a comment that could go stale.
- `#removeStored`'s comment cut to one line.
- `#purgeOrphans` removes through `#removeStored` too (one door for a document's stored chunks; the blind Opus review
  showed a file released during the purge keeps its heads).

## Set aside

- `#removeStored`'s fallback to the raw `removeRange` when the repo has no storage layer: unreachable today (the repo
  and `FileDocs` share one storage in `workspace.svelte.ts` and `ed1kit.ts`), but its text is an anchor of the frozen
  gate (mutant M5); removing it would need a superseding gate for one dead branch.
- Three storage round trips per removal instead of one (`removeDoc` removes three ranges), twice per drop: a drop is
  rare and off the typing path.
- Parallel `removeRange` calls inside `removeDoc`: an upstream change, not ours to diverge on.
- Renaming or moving `removeDoc.test.ts`: the frozen gate names it.
- Two format suppressions (`biome-ignore format`), each on the one line a frozen gate criterion reads: the
  `#removeStored` call (mutant M5's anchor) and the `pnpm-workspace.yaml` patch entry (the `patch` criterion's
  single-quoted pattern). Found by the first gate run (`fe` red on the YAML line); the gate stays frozen.
- Trimming the patch comments: wording only; regenerating the patch changes its hash for no behaviour.

## Code review

Blind Opus review with checklist (Gemini's quota ran out, resets about 2026-12-20): ACCEPT, two minors, both
applied: the plan's « no data loss » for an in-flight compaction corrected (one case loses data, not a regression,
filed to UP1), and `#purgeOrphans` above.

## Verified

- `unit`: 464 tests, none failed; FM1a3-1..5 and FM1a3-A1 pass.
- `mutants`: M1..M5 each killed by its named test after the changes above.
