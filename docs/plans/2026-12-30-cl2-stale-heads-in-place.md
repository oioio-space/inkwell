# CL2 — a stale `before` after an in-place write as of past heads

Tier: **standard** (the webview's document core, ADR 0011). Gate: `gates/CL2.toml`. Outcome: **proved not a
defect** in Inkwell. The library behaviour the block suspected is real in the pinned Automerge, and no product path
reaches it any more. No product change; the block leaves a regression test.

**Requirement.** After a write as of past heads (the merge of an outside edit, the editor's rebase of waiting keys,
the landing of pending text), the `before` of the handle's `change` event is the document as it was, so
`A.diff(before, after)` (the event's `patches`) and `A.getChangesMetaSince(after, getHeads(before))` report what
that write brought and nothing this device had already written.

## Refutation (probe on a real `Repo` and `DocHandle`, 2026-12-30, main e6baf43d)

Suspicion (E2E3d's code review, 2026-12-03): `integrate` and `rebaseWaiting` isolate a change in place,
`progressDocument` sets the input document's heads to the isolation heads, and `DocHandle` hands that object out as
`before`. It was right on the day it was written. ES1 (2026-12-17, `66085d6f`) then moved every such write to
`writeAt`, which calls `changeAt` on a clone and applies the resulting changes to the live document.

Setup: « base », then this device's change « one »; a write at the heads of « base », inserting `>`. For each event:
is `before` at the heads the handle held after the previous event, and which messages
`getChangesMetaSince(after, getHeads(before))` returns.

| Path | `before` chained | messages | patches |
|------|------------------|----------|---------|
| `handle.update(d => A.changeAt(d, stale, …).newDoc)` (library, in place) | **no** | `["one","stale"]` | `del text/5 ×4`, `splice text/0 ">"`, `splice text/6 "one\n"` |
| `writeAtHandle` | yes | `["stale"]` | `splice text/0 ">"` |
| `integrate`, plain and `fileWins` without a conflict | yes | `["disk"]` | the outside edit alone |
| `integrate`, `fileWins` over a conflict on the line | yes | `["disk", null]` (the edit, then its correction) | to `BASE\n` |
| `integrate` with `skip`; growth in three pieces | yes | `["disk"]`; `["disk","disk","disk"]` | the outside edit alone |
| `amSync` `rebaseWaiting` over a peer's change | yes, both events | `["peer"]`, `[null]` | each its own insert |
| `amSync` `rebaseWaiting` over this device's claim (netsim's case) | yes, both events | `["claim"]`, `[null]` | each its own insert |

Verbatim, the reproducing line (short heads):
`PROBE raw-changeAt [{"beforeIsPreviousState":false,"beforeHeads":["3c757106"],"preHeads":["4d73fcd8"],…,
"after":["4d73fcd8","6c12a982"],"metaSince":["one","stale"]}]`.

## Cause of the library behaviour, and why Inkwell is out of its reach

- `@automerge/automerge` 3.5.0, `dist/mjs/implementation.js`: `_change` isolates at `scope` and passes
  `heads = scope` to `progressDocument(doc, source, heads, …)`, whose last lines are `state.heads = heads;
  return nextDoc;`. The input document then reads at the isolation heads.
- `@automerge/automerge-repo` 2.5.6, `dist/DocHandle.js`: the state subscription takes `const before =
  this.#prevDocState` (the same object the update callback received) and `#checkForChanges` computes
  `A.diff(after, A.getHeads(before), A.getHeads(after))`, emitted with `patchInfo: { before, after }`.
- Inkwell: `frontend/src/store/writeAt.ts` calls `changeAt` on `A.clone(doc, …)` only and lands the changes with
  `A.applyChanges(doc, …)`, whose `progressDocument` receives the document's own heads. Its callers are all the
  writes as of past heads: `store/merge.ts` (`integrate`), `editor/amSync.ts` (`rebaseWaiting`),
  `store/pendingText.ts` (`writeAtHandle`). The Biome plugin `frontend/biome-plugins/no-direct-change-at.grit`
  (ES1, C1) refuses `changeAt` in any other product module.
- The readers of the event are therefore fed right values: `history.svelte.ts` `#wroteHere` and `history/normalize.ts`
  `watchHeadings` (`patches` and `patchInfo.after`, `normalize.ts:333-334`), `store/externalSync.ts:149` and
  `ui/sheet/Sheet.svelte:162` (`patches`). The editor's `reconcile` diffs from its own `reconciledHeads`, not from
  `before`. `workspace/observe.ts` `observeClaims` also counts each claim once by change hash (E2E4e), so netsim's one
  claim per device could not double even with a stale `before`.

## Rules

- **CL2-1** A write by `writeAtHandle` emits one event: `before` is the previous document, it brings that write's
  changes alone and its `patches` are that write's alone.
- **CL2-2** `integrate` brings the outside edit's change and, with `fileWins` on a conflict, its correction, and its
  `patches` go from the previous text to the new one (plain, `fileWins` with and without a conflict, `skip`, several
  pieces).
- **CL2-3** A rebase of waiting keys over a peer's change brings the peer's change, then the keys, each once, each
  event's `patches` being its own insert.
- **CL2-4** A rebase of waiting keys over this device's own claim brings the claim, then the keys, each once, each
  event's `patches` being its own insert.
- **CL2-0** (canary and positive control, not a product rule; → ES2) The pinned library's in-place `changeAt` does
  report the earlier change again, in the messages and in the patches. It shows the other four would see the defect.
  It turns red when Automerge is upgraded to a release whose `before` is right, in that upgrade's own run, and is
  deleted there; CL2-1..4 stay.

## Upstream (researched 2026-12-30)

- `@automerge/automerge` **3.6.0** (stable, npm 2026-12-18) fixes **the heads of `before` only**: commit
  [f786360958](https://github.com/automerge/automerge/commit/f786360958256403a59c361fb5c701cbabe1b4ef)
  (authored 2026-12-11, « Leave the document given to changeAt at its own heads »), with
  [f071c56a80](https://github.com/automerge/automerge/commit/f071c56a80dc4e96af351358ed76af5479214d5b) and
  [f566bac6b5](https://github.com/automerge/automerge/commit/f566bac6b5de160571e464f15dd9ee6d74333e05). A node
  script (`before` and messages only) gives, on 3.5.0, `{"beforeIsPre":false,"meta":["one","stale"]}` and, on 3.6.0,
  `{"beforeIsPre":true,"meta":["stale"]}`.
- **The event's `patches` still delete and re-insert this device's earlier text** (blind review of CL2, the same
  `handle.update(d => A.changeAt(d, stale, …))`):

  ```
  3.5.0 PATCHES CL2-0 [["del",5,4],["splice",0,">"],["splice",6,"one\n"]]
  3.6.0 PATCHES CL2-0 [["del",5,4],["splice",0,">"],["splice",6,"one\n"]]
  3.6.0, same event, A.diff on a document loaded from its bytes: [["splice",0,">"]]
  ```

  Mechanism (3.6.0 `dist/mjs/implementation.js:992-1002`): `diff` returns `state.mostRecentPatch.patches` when
  `mostRecentPatch.before` and `.after` equal the heads asked for. With `before` now right they do match, so
  automerge-repo receives the cached patches of the isolated write. The patches of `progressDocument` are those of
  the in-place write.
- `@automerge/automerge-repo` 3.0.0 (`dist/DocumentState.js`) reads `beforeHeads` before it runs the mutator. It is a
  major release with a new handle API.
- **Decision: no version bump in CL2.** Nothing a person sees depends on it. The bump of Automerge belongs to **ES2**
  (`writeAt` becomes one in-place `changeAt` again). Its release condition (a stable Automerge ≥ 3.6.0) is met, but that
  is not sufficient: a direct in-place `changeAt` is acceptable only when CL2-1..4 and ES1-P* are green, **and that is
  not the case on 3.6.0** (CL2-1 and the patches of CL2-2..4 see the re-insertion above, except the « several pieces »
  and « fileWins over a conflict » cases, which stay green on 3.6.0; the review also saw ES1-P4 red, a piece that
  throws, not diagnosed). Rejected: a `pnpm` patch of 3.5.0 (a fork to keep, for a path nothing takes); copying the
  document before each write (cost on every write, for the same reason).

## Proof

| Test (`frontend/src/editor/changeBefore.test.ts`) | Rule |
|------|------|
| CL2-0 canary (→ ES2): the library's changeAt in place | CL2-0 |
| CL2-1 writeAtHandle brings its own change alone | CL2-1 |
| CL2-2 integrate brings the outside edit alone: plain, fileWins with no conflict, skip, several pieces | CL2-2 |
| CL2-2 integrate with fileWins over a conflict brings the edit and its correction | CL2-2 |
| CL2-3 a rebase of a waiting key over a peer's change | CL2-3 |
| CL2-4 a rebase over this device's own claim | CL2-4 |

ES1's tests also fail on each of the variants X1-X3 below (and on Y1, ES1-I and ES1-M report the corrective write);
what CL2 adds is the event's `before`, messages and `patches`.

**Weakened variants** (run at the freeze in a copy outside the tree, not a criterion: there is no fix to mutate):
results in `gates/CL2/FREEZE.md`.

## Guard, performance, files

- Guard: no finding expected; no `gates/guard-overrides.json` entry (no frozen test, gate or threshold is touched).
- Performance: no product code changes, no document copy added.
- Files: this plan, `gates/CL2.toml`, `gates/CL2/FREEZE.md`, the test above, the CL2 row of
  `docs/objectif-en-cours.md`, `frontend/src/ui/history/own-actor.test.ts` (comments of E2E3d-T7 and the T7b title
  said the app isolates in place as `integrate` does, false since ES1; T7b stays a valid robustness case on 3.5.0),
  the ES2 line of `PROGRESS.md`, `docs/autonomous-decisions.md`.

## Sources

- Pinned code: `@automerge/automerge` 3.5.0 `dist/mjs/implementation.js` (`_change`, `progressDocument`);
  `@automerge/automerge-repo` 2.5.6 `dist/DocHandle.js` (`#checkForChanges`).
- Upstream code: the npm tarballs of `@automerge/automerge` 3.6.0 and `@automerge/automerge-repo` 3.0.0; the three
  commits above; `npm view @automerge/automerge time` (2026-12-30).
- `docs/plans/2026-12-17-es1-changeat-replay.md` (ES1: `writeAt`, ES2).
