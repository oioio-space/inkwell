# X04b — the X-04 heading correction runs in the app, and converges (standard tier, a product defect)

**Requirement.** X-04 (`docs/plans/2026-10-25-t11-interface.md:430`, « Cas croisés »): A makes a heading level 2 while
B makes it level 3; the end is one level, the same everywhere, never `=====`. Two people is the scenario, not a limit: a
fork of one device (an outside edit merged by `integrate` while typing) owes the same. Undo is not specified; a
correction is a history entry (`actionMessage("fix")`) that can be taken back there.

**Defect (proven).** `watchHeadings` (`frontend/src/history/normalize.ts:73`) returns when `patchInfo.source ===
"change"`; automerge-repo 2.5.6 sets exactly that on every `change` event (`dist/DocHandle.js:201-221`, `// TODO: pass
along the source`), and upstream `main` (3.0.0-beta.0) still does (`packages/automerge-repo/src/Document.ts:87-91`).
Node probe on the installed packages: `["change","change","change"]` for a local change, a peer's merge, a listener's
write. The guard (`86af030`, with X-04) assumed Automerge's own `PatchSource`; the only test called `normalizeHeadings`
directly, never the watch or `HistoryState.attach` (`history.svelte.ts:209-213`).

**Why not repair the event-based rule (decision, `docs/autonomous-decisions.md` 2026-12-03).** It elects one writer
from the event (`before`, the added changes). Two blind reviews broke it: a third device or a bundled change gives two
writers or none, and bundling hides the conflict from the elected writer (A < B; B gets A's `=`, types; A gets B's `==`
and that typing in one sync: the leaves are A's heads, nothing judged, `====` stays). Also: positions taken in the
listener are stale (a listener's `handle.change` is queued by xstate 5.33.3's `Mailbox` and runs after every listener;
probe), and headings are matched by title. So the judgment moves from the event to the merged state.

**Rules HW-1..HW-7 (one place: the doc comments of `normalize.ts`).**
- **HW-1 (when).** At `attach`, and on every `change` event whose patches touch a line's marker run, whatever `source`
  says. The listener body never throws into the handle: an error is reported (`console.error` with the document) and
  the handle's later listeners (amSync, the history) still run.
- **HW-2 (conflict, from the state: a level no one wrote).** A marker run is the maximal run of `=` or `#` opening a
  line, followed by a space or tab. Each character's op id is `A.getCursor(doc, ["text"], i)` (`counter@actor`); its
  *writer* is the actor's change with `startOp ≤ counter ≤ maxOp`. A run is in conflict when (a) two of its characters
  have concurrent writers (neither in the other's past) and (b) its length exceeds the run length every one of its
  writers had at its own heads (`A.view(doc, [hash])`, the line found by that writer's own character). (b) is exactly
  X-04's symptom: a level no one wrote. All writers count, not only the concurrent ones (integrator's principle:
  nothing is cut below a level someone wrote; a person who raised a merged run on a device without the fix wrote that
  level). Hence untouched: one actor's runs, levels raised one after the other, a run fixed by hand (`====` minus two
  characters: 2 ≤ A's 2), two people lowering by deleting different characters, A 3→2 by deletion with B 3→4.
- **HW-3 (what to delete, from the state alone).** Repeat while the run is in conflict (HW-2 on the remaining
  characters): among the characters with a concurrent writer, the smallest **raw** actor wins (a derived actor
  `13b22309…` is ordered by its own string: a fork of one device is decided like two people); every character whose
  writer is concurrent with one of the winner's writers **in this run** is deleted. The kept run is never longer than
  some writer's own run.
- **HW-4 (the write).** Inside `handle.change`, each target op id is resolved with `getCursorPosition` and deleted only if
  `getCursor` there returns the same op id (a deleted character's cursor resolves to its old position). Nothing left →
  no change. Concurrent deletions of one character merge. The message is `actionMessage("fix", …)` naming the cause:
  the winner's change hash and actor and the deleted characters' change hashes; the history names that person.
- **HW-5 (convergence, idempotence).** Deletions by op id commute; a character is deleted only while a concurrent one of a
  smaller raw actor is visible, so the smallest actor ever in conflict keeps its characters and every device ends on
  the same text, whatever the bundling, order or which devices are live; a state without conflict writes nothing (no
  loop). The predicate depends only on the run's op ids and the change graph (a writer's own run never changes), so
  every device judges one state alike; after a fix the run is no longer than a writer's, so nothing follows.
- **HW-6 (wiring).** `HistoryState.attach` arms the watch and scans once; `detach` stops it.
- **HW-7 (cost).** Characters are grouped by writer (concurrency per distinct change). « x is in y's past » is false
  at once when `x.maxOp ≥ y.startOp` (Lamport); otherwise it reads y's past, a bit set over the changes numbered in
  causal order, built once per writer by a walk that stops at every change whose past is already known (a later
  writer's walk ends at an earlier one's), so the attach scan reads the history about once, whoever wrote the
  headings (review 2026-12-03: 200 headings each raised later by another person over 24 000 changes, half of them
  written each by an author of their own: 527 ms per scan with the earlier walks, 109-111 ms now, index kept 10.9 MB;
  B1). The op → change index is built once on first need, then extended from each
  event's added changes. Views (HW-2 b) are taken only after (a) holds and a free bound is inconclusive (a writer whose
  currently visible characters in its past already number the run's length settles « no conflict »); one view per
  writer and line (one change may raise several headings), at most 16 writers per run, each run length cached by
  writer and line for the handle's life (it never changes). Not judged, left as is with `console.warn` once
  per document: a run longer than 64 characters or with more than 16 writers (more than ten people raising one heading
  at once, or a crafted run). Measured (node, installed packages): metadata of 20 001 changes 113-117 ms; a view with
  its text 1.7 ms on a 21 kB document, 74 ms on 1 MB; a 1000-change run 14 ms.

**History.** Several devices may each write a fix for one conflict: each is a « fix » entry deleting the same op ids;
the text changes once. Tests assert the same final text and the same deleted op set everywhere.

**Proof (gate `gates/X04b.toml`, frozen before the code).** Vitest, real `Repo`/`DocHandle`/Automerge, no mock.
`frontend/src/history/normalize.test.ts` uses only what `main` exports (`watchHeadings`, `normalizeHeadings`), so its
tests fail on `main` by assertion; `frontend/src/history/normalize.rules.test.ts` holds P1, B1-B2 and the tests of the
new exports; `frontend/src/ui/history/heading-watch.test.ts` holds T6 (the `own-actor.test.ts` rig, through `attach`).

| Test | Asserts |
|------|---------|
| S1 | automerge-repo 2.5.6 emits `source: "change"` for a local change and a merge alike |
| T1 | levels 2 and 3 at once, exchanged: same text, the smaller raw actor's level, same deleted op set; two more rounds: heads unchanged |
| T2 / T2b | typing a level, two people raising it one after the other, the fix's own event: nothing written / a fork of this device: one level |
| T3 / T3b / T3c | three devices, edits one at a time or bundled, every order (C smallest included): same text / a bundled unrelated smaller-actor change changes nothing |
| T3d | B receives A's `=` and types; A receives B's `==` and the typing in one sync: corrected |
| T3e / T3f / T3g | w ∥ z; P and Q raise after w only, concurrently: one fix deletes z then the larger of P, Q (the repeat) / a raise built on the winner's change, concurrent with the winner's later typing elsewhere: kept / a person who raised a merged `====` on a device without the fix: untouched (a writer wrote that level) |
| T4 / T4b / T4c / T4d / T4e | queued insertion before the heading / targets already deleted: no change / a key typed in the title / two equal titles, one in conflict / a target and the line's newline deleted by a queued write: only remaining targets, neighbours intact |
| T5 / T5b | a load into a handle without `text`, then `attach`: nothing / `handle.change` throwing: reported, a later listener runs |
| T6 | `attach` (both listener orders), a key waiting above the heading when the peer's level merges: corrected, key kept; a document opened in conflict: corrected; after `detach`: nothing |
| T7 | untouched: a run fixed by hand to exactly A's length (`====` → `==`, mixed authors), and two people lowering by deleting different characters |
| T8 | a forged change (actor `0000`, deps the document's first heads) inserting `=`: the fix's entry names that change and author as the cause |
| P1 | fast-check calling `normalize.ts`'s exported judgment and write on real Automerge docs: 2-4 actors, random insertions and deletions, unrelated typing, one-device forks (`changeAt`, derived actors), random full-state merges each fixed by the receiver, merges on devices without the fix with hand deletions, device deaths; live devices then sync: same text, no conflict (HW-2), quiet within 3 rounds; without hand deletions every remaining non-base marker character is of the smallest raw actor among the sides that reached them, and all of that side's characters remain (node simulation of this rule, raw actors, the length predicate over all writers, legacy hand deletions: 3 seeds × 1000 runs, 0 failures) |
| B1 / B2 / B3 | 20 000 changes, two writers in conflict: ≤ 500 ms (median of 5) / a run of 1000 concurrent changes and 64 forks over 20 000 changes (both beyond the caps, not judged): ≤ 500 ms each, heap growth ≤ 64 MB / a 1 MB document, two writers in conflict (two views): ≤ 500 ms |

**Code mutants** (`frontend/src/history/heading-watch.mutants.toml`): M1 source guard restored → T1, T6; M2 different
actors taken for concurrency → T2; M3 the largest actor wins → T1; M4 identity check removed → T4e; M5 positions as
indices from the listener's document → T4; M6 no-text guard removed → T5; M7 `attach` does not arm → T6; M8 one pass →
T3e; M9 only events adding another actor's change judged → T2b; M10 listener unwrapped → T5b; M11 no scan at `attach`
→ T6; M12 Lamport bound off by one (a change with `startOp = x.maxOp + 1`, a direct child, pruned) → T2 (the looser
direction only walks more: equivalent); M13 the winner's characters taken from all its changes → T3f; M14 the length predicate `≥` instead of `>` → T7 (equal
length); M15 only concurrent writers counted in the predicate → T3g.

**E2E X04b-E1** (`frontend/e2e/offline.spec.ts`, its relay rig; children and folder per test). Alice writes `= Titre`,
Bob gets it; each page's own claim gives its actor (`__inkwellClaims()`, `mine`); the relay stops, both show « Seul »;
Alice makes it `==`, Bob `===`. Vacuous unless, before the restart, each side has its own level and not the other's.
After the restart: equal texts, the line exactly the level of the smaller raw actor's side, heads unchanged 3 s later.
WebKit, retries 0, about 120 s.

**Files.** `normalize.ts`, the three test files (B1-B2 run only with `X04B_BENCH=1`, declared in `.env.reference`), the catalogue, `offline.spec.ts`; `PROGRESS.md` (X04b done). Out of
scope: CL2, TY1. **Sources.** automerge-repo 2.5.6 installed and https://github.com/automerge/automerge-repo;
`@automerge/automerge` 3.5.0 (`PatchSource`, `ChangeMetadata.startOp/maxOp`, `getCursor`/`getCursorPosition`; probes:
cursors are op ids, a deleted target resolves to its old position, concurrent deletes merge); xstate 5.33.3 `Mailbox`;
E2E3d plan (OA-1).
