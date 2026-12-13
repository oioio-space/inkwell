# FM1a4 — /simplify review

Reviewer: Claude Opus 5.5 (integrating session), with four Sonnet reviewers (reuse, simplification, efficiency,
altitude) over the block diff: `frontend/e2e/fm1a.spec.ts`, `frontend/e2e/ex0.spec.ts`, `scripts/netsim/mutants.toml`
and `PROGRESS.md`.

## Applied

- Efficiency: `claimsOn` looked up the project folder (an `expect.poll` and a scan of the tree) and hashed 250 paths
  on every 10 ms poll, during the very claim phase it watches. `claimRecords` now builds the folder and the record
  paths once and returns a plain reader that is then polled.
- Altitude: the test read Go's private store format, and a store moved or renamed would have read as "no claims"
  (`marked` and `retired` trivially 0). The reader now asserts once that the store's folder exists, so such a
  change fails loudly.
- Altitude: the plan (§3) names the leak as general (other specs that write small files into the shared instance)
  and leaves it to FM1c's removal. Only `ex0.spec.ts`, whose megabytes PRS-37 paid for, is isolated here.
- Simplification: `ex0.spec.ts`'s `afterAll` had two guards and a dead reset. It is now one guard.

## Set aside

- A `CAROL_URL` constant in `ports.ts`, and a shared `ownInstance` fixture for the specs that start their own
  instance: both are refactors across about ten specs, outside this diff.
- A Go-level seam (a debug endpoint or a test with a controlled clock) instead of reading the store. The FD-4
  resumption is already proved at the model and Vitest layers (`FileDocs`, the FM1a maps). This test is the real
  path, and the store is what the restart itself reads; the format guard above covers drift.
- Polling `readdir` instead of the 250 records: the folder also holds the records of other paths (`chapter.typ` and
  others), so a non-empty listing is no pending bulk claim.
- Starting the `ex0.spec.ts` instance lazily so that `--grep OP1-E3` does not start it: about 2 s, in a selection
  nobody runs.
- `toBeLessThan(1)` instead of `toBe(0)`: kept on purpose, so that the frozen order check of `gates/FM1a-e2e.toml`
  (`toBeLessThan(` after Bob) still reads it.
- Inlining `before` and a `claims()` closure without arguments: the reader built once already removes the repeated
  arguments.

## Verified

- The order check of the gate's `kill-point` criterion passes on the reviewed text.
- The anchor of `FM1a4-ResumeRetires` still matches exactly once (`mutants.py --check`: 449 entries, 0 problems).
- Biome passes on both specs.
