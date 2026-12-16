# FM1b-6c — the other readers of G's history, checked after FM1b-6b

Tier: light (analysis, no code change). Date: 2026-12-16.

## 1. Question

FM1b-6b found that the snapshots of one Automerge document share its backend, and that `getChanges`,
`getChangesSince`, `getAllChanges` and `getChangesMetaSince` read to the backend's end, past the snapshot's heads
(`@automerge/automerge` `implementation.js`: `getChangesMetaSince(state, heads)` is `handle.getChangesMeta(heads)`).
A reader that records `A.getHeads(snapshot)` as « read up to » and reads on from it later gets some changes twice.
`UrlHistory` was the reader that showed it (UX-FM1b6a-2). Its `/simplify` (`gates/FM1b-6b/SIMPLIFY.md`) left FM1b-6c
three questions:
- do the other readers have the same double read?
- should there be one shared « changes since a frontier » helper?
- can `FileDocs.#reconcile` report a false « removed »?

The walkthrough of FM1b-6b already confirmed in the app that the versions list opens in both orientations, 7 runs of 7
(`docs/ux/walkthrough-2026-12-16-fm1b6b.md`).

## 2. The readers

The four readers that keep state across reads hold even when a change is read twice:

| Reader | What it does with a change read twice | Verdict |
|---|---|---|
| `workspace/observe.ts` `observeClaims` | skipped: `known` holds each hash recorded | holds |
| `history/normalize.ts` `ChangeIndex.cover` | skipped: `#byHash` holds each change indexed | holds |
| `workspace/files.svelte.ts` `#claimsOf` (`stepsOf(g, heads)`) | `claimsOf` keeps each actor's newest claim; a reread set is a superset, the same newest wins | holds |
| `history/analysis.ts` job (`getChangesSince(job.doc, sent)`) | the worker's `A.applyChanges` ignores a change it already has (probe: the same 2 changes applied twice leave 2 changes, value unchanged) | holds |

The other two read once and keep no state. `#wroteHere` (`ui/history/history.svelte.ts`) answers a yes or no on a
change event's `after`, synchronously. `stepsOf(doc)` without `since` reads the whole history each time.

**A shared helper:** set aside. Each stateful reader already keeps the identity it needs (hash, actor, idempotent
apply). A helper would add a second record of the same thing without removing a defect.

## 3. `#reconcile` and « removed »

`removedBlobs` and `removed` are computed only in `#removed(g)`. It reads the history and the current node ids from
the same `g`, taken synchronously, after any await (`#resume` takes `g` after `pendingClaims()`). The history's
frontier is then the backend's end, which a snapshot taken at that moment equals. A false « removed » would need a
node made in a change the history read but absent from `g.nodes`, and that cannot happen. Nothing to fix.

## 4. The replacement notice after `#reconcile`'s await

A probe placed Bob's replacement inside the pass's `listPaths` await. The pass's toast (BN-14) came before the new
version's tree reached the disk. BN-14 tells « à chaque mise à jour de G », a move of G's winning value, not the
arrival of bytes. A large file can take long to arrive, and telling the replacement at G's update is the rule. The
versions list follows the bytes on their own since FM1b-6b (`StatusStored`). This is conforming behaviour, not a
defect, so no test or code change was made.

The toast names the path the pass placed. A rename that comes in the same window would leave the toast naming the old
path. That window belongs to the rename of nodes (U7, EXT-09), which is FM1c's.

## 5. Result

No defect was found, and FM1b-6c closes without code. The FM1b-6c items of `gates/FM1b-6b/SIMPLIFY.md` are answered
here.
