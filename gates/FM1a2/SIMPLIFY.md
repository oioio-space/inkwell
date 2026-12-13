# FM1a2 — /simplify review of the block's diff

Reviewer: Claude Opus 5.5 (integrating session), inline: three source files, 20 changed lines, plus two tests and two
mutants.

## Applied

- The mark rule moved out of `Workspace.#show` into `markDocBuilt` (`src/perf/openMarks.ts`), next to `markStep` and
  `OPEN_STEPS`, which own every other `ex0:*` mark: one place for the marks, and a pure function a unit test reaches
  without the workspace (FM1a2-T2), instead of a second `onReady` branch in `#show`.

- E2E3j-P1's generator (plan §5): the carried claim's honest time comes from its dependencies, written with the
  same `depsOf`/`honestTimes` expression as the uncarried branch below it rather than a new helper (two uses, three
  lines each, in one test).

## Set aside

- Flushing only the live claims (Gemini round 2, finding 4): a claim whose node G already removed is flushed and then
  dropped. G is read after the write-ahead mark on purpose (a removal that lands meanwhile must be seen), so moving the
  flush after `gone` would reorder the durability step against the mark; the path is rare and its cost one save.
- A single `flush` per publication already batches every claimed document; no per-item loop.

## Verified

- Reuse: `repo.flush` is the API `#dropDoc` already relies on; `markStep` and `OPEN_STEPS` are reused, no new mark name.
- Efficiency: one storage round trip per publication batch (250 discovered files: one `flush` call); nothing added to
  the opening path beyond one branch.
- Altitude: the order « document durable, then node » is enforced at the one publication path (`#publishFile`, both a
  first edit's and a discovery's), not in the indicator that showed the symptom.
- Mutation: FM1a2-NoFlush and FM1a2-NoReadyMark caught (`mise run netsim:mutants -- FM1a2`).
- E2E3j-P1 after the generator fix: mutants M1, M2, M7 replayed against the new test, each turns E2E3j-P1 red.
