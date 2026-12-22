Reviewer: Claude Opus 5.5 (integrator)

Scope: `git diff HEAD` of block WC1h after the freeze (91227347): cmd/inkwell (window_close.go, close_view_gtk.go,
desktop_close.go, main.go, wc1_native_test.go, the three spec tests with their tags removed), frontend
(GoStorageAdapter.ts, closePage.ts, workspace.svelte.ts, the two Vitest files with WC1H_SPEC removed),
scripts/wc1-webkit.sh, .env.reference. Angles: reuse, simplification, efficiency, altitude; skills go-style-guide,
use-modern-go. Frozen and untouched: gates/WC1h.toml, the plan, WindowClose.tla and its cfgs, the test bodies.

## Applied

- [done] Altitude: the H2 rule lives in `GoStorageAdapter.pendingWrites`. The adapter is the one place that knows each
  write's key and order; there is no ambient context, and no special case in saveForClose. `saveForClose` loses its
  try/finally: `awaitCloseWaits` names the rejecting wait, and an aborted hold now passes its real error on, so ClosePage
  logs it under its own attempt. Before, `throwIfAborted` in `finally` masked it.
- [done] Reuse: the hold's wait bookkeeping (`pendingNames`) moved into `awaitCloseWaits`, the single helper that both
  tags and tracks a wait, in place of the inline map in workspace.svelte.ts.
- [done] From the Opus code review: `holdWaits` (closePage.ts) builds the hold's waits and takes `pendingWrites()`
  before the flush, so each failure names the wait that caused it; one helper replaces the inline object in
  saveForClose.
- [done] Integrator, at `pregate`: the base guard asked for three overrides. `window_close.go`'s expire and
  late-report aborts now pass their cause, and the timeout frame and closeDeadline are unchanged. `wc1-tla.sh` and
  `wc1-webkit.sh` are WC1h's runner changes. An override's decision must be listed in some gate's `raw_results`, and
  the frozen `gates/WC1h.toml` lists none, so the overrides cite WC1's plan (listed by `gates/WC1.toml`), which WC1h
  extends, and name WC1h's plan in their reason. This is another freeze gap that a machine rehearsal (FR1) catches.

## Set aside

- The error-name filter `^[A-Za-z]{1,64}$` and the closed wait list appear in both TypeScript (`failureNames`) and Go
  (`pageErrorName`, `pageWaits`). This is deliberate: the page filters what it sends, and Go refuses what it receives.
  Each side of the bridge checks on its own, as for every frame from the webview. Kept.
- `#supersededSave` loops: it awaits the later saves of D, then checks again. Each pass waits for writes that leave
  `#writes` once they settle, so the loop ends when no later save of D is in flight. It is bounded only by the close
  deadline, as modelled (CloseResolves, HungNoExpire). Kept.
- `#docSaved` keeps one number per document saved during the session. That grows with the number of open documents,
  not of writes. Kept.
- A save of D in flight when `removeRange([D, "snapshot"])` runs writes its sequence back into `#docSaved` after the
  delete (Opus code review, round 2, nit). It is not a new hole: before the delete the entry held that value or a
  higher one. And nothing wanted is lost: `removeDoc` deletes all of D, and a document that lives on gets a full save
  after `SavedHeads.reset`, which the hold's flush awaits. A per-document removal floor would add state for no
  reachable loss. Kept.

## Verified

- Every gate criterion except github and simplify-report, run verbatim by the implementer, exits 0. The model took
  141 s, under load, within its 240 s budget.
- `go test ./cmd/inkwell` and the full Vitest suite (2 701 tests) pass.
- The native walk under Mutter passed locally, 27 of 27, in 93.7 s.
