# WC1f — the native walk's « typed cut stored » oracle

Tier: standard (test harness and a test probe; no product code). Gate: `gates/WC1f.toml`.

## 1. Defect

`TestWC1NativeRecovery/{Hung,Crashed,Stopped}RendererForce` (`cmd/inkwell/wc1_native_test.go`) force-close the app
after typing « x » while the renderer hangs, crashed or is stopped, reopen it, and expect the reopened text to be what
the store held: `Committed prefixx` if the typed cut reached the store, `Committed prefix` otherwise (WC1, decision of
2026-11-23 in `docs/autonomous-decisions.md`: « Force recovers what the store holds »).

The walk learns « the cut reached the store » from the event `cut-stored`, which `nativeStoreFault.Save` records for
**any** `snapshot` or `incremental` chunk saved after the fault is armed, of any document, whatever it carries.

## 2. Proof (2026-12-13)

- `main` bb38f70, CI run 49139968025: `StoppedRendererForce` red once, green on rerun (first sighting, filed as WC1f).
- Branch OP1r (7932871), which makes a 1 MiB open about 3× faster: local GTK walk, interleaved with `main`, three runs
  each plus two instrumented ones: `HungRendererForce` red 5/5 on OP1r, 0/4 on `main`; `CrashedRendererForce` red 3/5 on
  OP1r. CI run 49149980561 of `candidate/OP1r`: `HungRendererForce` and `FullDiskRetry` red, green on rerun.
- Instrumented `Save` (key, length, whether the bytes hold `Committed prefix` and `Committed prefixx`; scratch only, not
  committed). On OP1r, mode `hang`: the one chunk saved after arming is
  `<main doc>/snapshot/<one head>`, 346 bytes, `prefix=true prefixx=false`, so a re-save of the seeded state (the
  repo compacting what `durable` had already stored), and the walk still counted it as the cut: expected
  `Committed prefixx`, reopened `Committed prefix`. In the same run, mode `crash` saved a 352-byte snapshot with
  `prefixx=true` and passed. The app keeps exactly what the store holds in every case; the oracle is wrong.
- OP1r only moves when that compaction lands (the faster open ends `durable` before the repo's throttled save), which
  is why it turns a rare failure into a steady one. `FullDiskRetry` (state 1 for mask 2 within 1 s after the close
  request) passed in all eight local runs of both trees and on rerun; it stays filed with PC1f's class of one-off CI
  failures, not in this block.

## 3. Fix

The rule the cases check is WC1's own: Force keeps exactly what the store holds. The walk asks the store itself, once
the forced process has exited and before the reopen, instead of inferring it from save events.

- Probe (`frontend/src/workspace/nativeCloseProbe.ts`): `inspect()` adds `doc`, the main file's document id, so the
  `durable` answer of the seed names it (test page only).
- The walk, after the forced exit: opens the project's store (`store.Open` on `docs/Project/.inkwell`, the app gone),
  takes the main document's `snapshot` and `incremental` chunks (`LoadRange`), and has Automerge itself load them:
  `frontend/scripts/wc1-stored-text.mjs` (`@automerge/automerge`'s `loadIncremental` over each chunk, then the `text`
  field), run by node from `frontend/`. The case expects the reopened text to equal that text, and that text to be
  `Committed prefix` or `Committed prefixx` (anything else fails: the store lost or invented something).
- `nativeStoreFault` keeps its faults (ENOSPC, stuck write, healthy store under a failing renderer) and drops the
  `cut-stored` event. node is taken from the walk's PATH, where the walk's own frontend build already needs it
  (`scripts/wc1-webkit.sh`, a dependency of frozen gates, is unchanged); a missing node fails the case by name.

Why it is right: the storage keys cannot tell what a chunk carries. automerge-repo 2.5.6 names an incremental chunk
by the SHA-256 of its bytes (`keyHash(binary)`) and a snapshot by the SHA-256 of its heads (`headsHash`,
`dist/storage/keyHash.js`, `StorageSubsystem.js` l.195), so no key says « this holds the typed change ». Loading the
chunks with the library the app uses answers exactly the question the case asks, with no timing in it.

Rejected: counting only the main document's chunks (WC1f's first idea in `PROGRESS.md`): the proof's false positive
*is* the main document's own snapshot. Matching chunk keys to change hashes: keys are not change hashes (above).
Searching the bytes for the text: Automerge may compress columns (DEFLATE), so absence proves nothing. Decoding
chunks in Go: ADR 0011 keeps Automerge out of Go, and a hand-written decoder would be a second implementation to trust;
node loads them with the real one, out of the app's process.

## 4. Acceptance (gate `gates/WC1f.toml`)

Three GTK walks on this tree, every native case green, each Force case logging the stored text it judged by; the
mutant that makes the walk expect the typed cut whatever the store holds turns a Force case red; lint, pregate,
`fe:check`, inventory, `SIMPLIFY.md`. Red before the fix: on OP1r's tree `HungRendererForce` fails (5/5 above), and
the mutant's anchor is absent.
