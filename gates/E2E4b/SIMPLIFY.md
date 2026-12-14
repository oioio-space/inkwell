# E2E4b — /simplify

Reviewer: Claude Opus 5.5 (integrating session). Four Sonnet review agents (reuse, simplification, efficiency,
altitude) read the block's diff; Opus triaged their findings and applied the fixes (2026-12-14).

## Applied

- **`type` copied into seven tests** (reuse, simplification, efficiency): now one `typeAt` helper at the describe's
  scope.
- **Seed reset written three times** (reuse, simplification, efficiency): `both()`'s tail, the `beforeEach`, and
  `converged()`'s poll. They are now `seed()` (set the seed, then `same()`) and `same()` (Alice's and Bob's texts
  equal, both read in parallel). `converged()` reuses `same()`. The `beforeEach`'s extra single-cell wait went with
  this, since the full-text comparison implies it.
- **`const base = test` shadowing `test`** (reuse, simplification, altitude): the file-level alias is gone. The pair's
  test is the named `pairTest`, and `test` is rebound to it only inside the « on the shared pair » block, where the
  shadowing is said in a comment. The frozen `static` criterion recognises the SHEET-MU tests by the call
  `test("SHEET-MU-…"`, so calls cannot be renamed `pairTest(`. SHEET-MU-01b and the CSV tests keep the file's `test`.
- **`note(people)` in every test** (simplification, altitude): the `pair` annotation is pushed once, in the
  `beforeEach`. Tests destructure `{ pair: { alice, bob } }`.
- **`rawBrowser`, an `Object.create` wrapper over the browser, ordered by an unused `_unpatched` dependency**
  (altitude, simplification, reuse): replaced by an ownership rule in `fixtures.ts`. `keepForWorker(context)` marks a
  context as owned by a worker fixture, and `closeContexts` closes every other context the test opened. There is no
  second `newContext` and no fixture-ordering trick.
- **Pair teardown `try/finally`** (simplification): removed. `use()` does not throw when the test fails, so the code
  after it always runs.
- **The probe signature in `wc1_native_check.py`, made unconditional by the implementation** (altitude): it is a cause
  label again, added only when the walk is already refused. On its own, a retried read in a passing walk would have
  failed the walk with a misleading reason. A test covers both sides.
- **The close-case list kept in two files** (reuse): `CLOSE_CASES` lives in the script, and the test imports it.

## Set aside

- **Pair id from `workerIndex` instead of a random id** (reuse, simplification, altitude): rejected. The id must name
  the fixture's setup, not the worker. A pair rebuilt for every test in the same worker would keep the same
  `workerIndex`, and the gate's « three pairs » proof would pass vacuously.
- **Make the pair a generic fixture in `fixtures.ts`** (reuse, altitude): no second user yet, and `both()` depends on
  the sheet spec's URLs and seed. Revisit when another group needs a shared pair (one rule per place, not before).
- **Drop SHEET-MU-02d's `undo(alice).catch(...)` and move 02e's `grantPermissions` into the fixture** (efficiency):
  out of scope. The block moves scenarios without changing their actions (plan, E2E4b).
- **Run MU-01's assertions or MU-03's typing concurrently; skip the screenshot** (efficiency): these change the
  scenarios. Out of scope for the same reason.
- **The live shared pair slows SHEET-MU-01b** (efficiency): false positive. Tests of the extended `pairTest` get their
  own worker (a different fixture pool), so 01b never runs beside the pair.
- **A committed, trimmed real `native.jsonl` replacing the removed archive test** (altitude): the removed test read
  the author's local archive and was skipped on CI. The real-walk format is proven by `desktop-walk` in the candidate
  run (`github` criterion).

## Verified

After the fixes, the gate's `static`, `wc1` and `sheet-mu` criteria and `mise run fe:check` were run on the final tree
(results in the block's commit message).
