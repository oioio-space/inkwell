# X04b /simplify review

Reviewer: Opus implementer; independent Opus review 2026-12-03, accepted

Diff: `frontend/src/history/normalize.ts` (rewritten: `ChangeIndex`, `judgeHeadings`, `deleteTargets`, `fixMessage`,
`fixCause`, `normalizeHeadings`, `watchHeadings`), `frontend/src/ui/history/history.svelte.ts` (the fix entry's title
names the person kept), `frontend/src/i18n/{en,fr}.json` + `messages.d.ts` (`history.heading.fixed` takes `{$name}`,
`history.heading.fixed.mine` for this device's person), tests (`normalize.test.ts`, `normalize.rules.test.ts`,
`ui/history/heading-watch.test.ts`, the X-04 test of `versions.test.ts`), `heading-watch.mutants.toml`,
`frontend/e2e/offline.spec.ts` (X04b-E1, children and folder per test), the plan's HW-7.

## Applied

- `deleteTargets` returned a count no caller read: now `void`, passed directly as the change callback.
- The judgment indexes the changes once per call, and only when a marker run exists: a document without headings
  never pays `getChangesMetaSince`.
- The rewrite drops the event-era code (`levels`, title matching, the `before` view, the actor election) and the
  `i18n` import from `normalize.ts`.
- `offline.spec.ts`: relay and instance start and the relay cut are two helpers (`up`, `cut`) shared by the existing
  test and X04b-E1; children are killed and awaited after each test (the next test reuses the ports).
- Review 1 (major): the own-run cache was keyed by change only, so one change raising two headings reused the first
  heading's length (`==== A\n=== B` kept, a level no one wrote). Now keyed by writer and character; T9 added; HW-7
  of the plan says « one view per writer and line ».
- Review 3 (cost): the attach scan of 200 headings each raised later by another person over 24 000 changes took
  517-531 ms (pre-review walk, fresh index, median of 5), above the 500 ms budget: every heading walked the history
  back to its base. A first fix (stop at the first change of x's actor, remember per x what each walk learnt) brought
  it to 105-110 ms, but only while the headings' bases shared an author; with bases each by an author of its own
  (accepted review, addition) it stayed at 527 ms. `inPast` now answers by Lamport at once when it can, else from y's
  past as a bit set over the changes numbered in causal order, built once per writer by a walk that stops at every
  change whose past is known: 109-111 ms on the same document, whoever wrote the headings, the index keeping 10.9 MB.
  B1 holds the case (title unchanged: 100 headings from one change, 100 each by its own author); HW-7 of the plan and
  `normalize.ts`'s doc comment say how.
- Review 4: `touchesMarker` carried each patch position through the later patches; Automerge emits a text's patches
  in document order (probe: 2000 random three-actor merges, 0 patches below the previous one), under which the
  carrying changes nothing, so it is gone; an event out of that order is judged whole. T10 covers a run completed by
  its space and by a newline, and a raise among other patches of one event.
- Review 7: en « Heading level made consistent: {$name}'s level kept »; this device's person gets
  « your level kept » / « le vôtre est gardé » (`history.heading.fixed.mine`), as `entryTitle` says « Vous ». T11
  (`actionTitle`) and T12 (`fixCause`, seven foreign label forms) added.
- Review 8: S1 failed twice in about 40 runs here (once in 15, then at run 27 of a loop) with « RangeError: duplicate seq 1 found for
  actor 0a01 ». Cause: S1 called `base()` twice; `A.from` stamps the wall clock, so two calls a second apart are two
  different changes of seq 1 by 0a01, which Automerge refuses to merge. A test defect: S1 now shares one base, and
  `base()`'s comment says to call it once per test. No other test calls it twice for documents that meet.
- P1's attach scan: in the final sync each live device also judges its own state (HW-6), else a device left alone
  after a merge without the fix had no event to judge.

- Cross-family review (DeepSeek V4 Pro, accept), finding 1: `#pastOf` sized y's bit set by y's number, assuming
  y's past is numbered below it. That holds: the index numbers changes as `getChangesMetaSince` returns them, which
  Automerge builds from the change graph's node indexes sorted (`get_build_indexes`, `change_indexes.sort_unstable()`,
  rust/automerge/src/change_graph.rs), and a change enters the graph only once its deps are in (probe: changes
  applied in reverse order come out `0a01:1, 11aa:1, 11aa:2`); an index fed later documents numbers new changes after
  the known ones. It is no longer assumed: the bit set is sized by every change indexed when it is built, and a
  number beyond it reads « not in the past » (y's past was all indexed by then). T14 feeds an index changes received
  in reverse order and documents that do not extend each other, and checks pasts, writers and the judgment.
- Finding 2: `writerOf`'s per-actor list stays in `seq` order whatever the feeding order (an out-of-order append
  re-sorts it); Automerge also refuses an actor's seq 2 before its seq 1 (probe: a forged seq 2 without seq 1 is
  rejected). T14 checks every op's writer after the mixed feeding.
- Finding 3: `touchesMarker`'s bail-out at 64 positions only traded a full judgment for cheap line lookups (a
  paste of many lines then judged the whole document); it is removed, an event out of document order is still
  judged whole. Correctness is the same either way: a full judgment covers every run.

- UX walkthrough, UX-X04b-2 (severity 2): every device writes its own correction (kept: convergence needs it), so
  both entries showed, one by « Bob », one by « Vous ». At display, fix sessions with the same label (it names the
  cause: the change kept and the changes that lost) are one entry, the first (`oneEntryPerFix` in `log.ts`, applied
  by the history model's single `entriesOf`, which also replaces its two copies of the bookkeeping filter); the entry
  is made by « Inkwell » (`authorOf`, `history.app`), the subject the interface already uses for the app (« Garder la
  version d'Inkwell »), in the row, the diff and the Activity feed. T16 (log: same cause collapsed, another cause
  kept, plain sessions untouched) and T15 (model: both devices' fixes, one entry, by Inkwell) added.
- UX-X04b-1 (severity 2): the title was cut before the name at 1100×640. Shorter: fr « Niveau de titre : celui de
  {$name} gardé » / « le vôtre gardé », en « Heading level: {$name}'s kept » / « yours kept »; rows stay on one line
  as every other row does. The UX spec's option name follows the new wording (`/^Niveau de titre :/`), and two unused
  imports left from its copy of offline.spec.ts are removed.

## Set aside

- The fix label is JSON (`[{kept:{change,actor},lost:[…]}]`): it names the cause (HW-4, T8); the history renders it
  through `fixCause`, and a label of another form is shown as it is.
- The old X-04 test of `versions.test.ts` asserted the replaced election rule (exactly one device writes, the larger
  actor's level); it now asserts the frozen rule (both judge, the smaller actor's level, one text): a rule change
  decided in `docs/autonomous-decisions.md` (2026-12-03), not a weakening.
- `ChangeIndex.cover` re-sorts an actor's list if a change arrives out of `seq` order: impossible on a handle, kept
  because `judgeHeadings` is exported and may be handed an unrelated document.
- B1-B3 all run only with `X04B_BENCH=1` (the gate requires it of B1-B2; B3 too, so a loaded machine never times it).
- Manual mutant O4 (no fallback for patches out of document order) survives: equivalent while Automerge keeps its
  patch order (probe above); the fallback stays as the safe side. O6 (a known past never reused, every walk to the
  root) and O7 (the Lamport early answer removed) survive: cost only, equivalent in behaviour.
- B2's heap bound was read across its five timed judgments without a collection, so it counted the garbage of the
  earlier ones and of earlier tests (72-78 MB reads, passing or not with the collector's timing). It is now read for
  one judgment from a collected heap (62.0 MB, Automerge's metadata conversion), plus what its index keeps once
  collected (9.3 MB); both against the same 64 MB. A collection is reached through `v8.setFlagsFromString` and
  `vm.runInNewContext("gc")`, the test's only way without changing the gate's command.

## Verified

- Red first, on `main`'s `normalize.ts` and `history.svelte.ts` (swapped in, then restored): T1, T2, T2b, T3, T3b,
  T3c, T3d, T3e, T3f, T4, T4c, T4d, T4e, T5b, T8 failed by assertion (the merged run stays `====`/`=====`, nothing
  reported, no fix entry); T6 failed (`inktro\n==== Titre` instead of `=== Titre`); X04b-E1 failed on WebKit
  (`Received: "==== Titre"`, expected `"== Titre"`). Green on `main` by vacuity (main never corrects): S1, T2's first
  two parts, T3g, T4b, T5, T7; their rules are proved by the mutants. Review round: T9 red on the change-only cache
  (O1), T10 red on O2 and O3, T13 red on the inverted actor shortcut of the intermediate walk, B1's attach case red on the pre-review walk and on
  the intermediate one (527 ms > 500 ms each, the half of the headings with their own authors).
- P1's oracle (review 2): the marker characters people deleted are recorded (`gone`); « all the smallest raw actor's
  characters that no one deleted remain » is checked on every run, « only the base's and its own » and « level ≥ 1 »
  when nothing was deleted. Seeds 1, 2, 3, 4 × 1000 runs: all pass.
- Gate criteria run from the worktree root on the final tree (2026-12-03):
  - `vitest`: exit 0 in 11 s; 139 passed, 0 failed, 3 skipped (B1-B3 without the variable); svelte-check 943 files,
    0 errors. P1: seeds 1-4 × 1000 runs pass on the final walk.
  - `code-mutants`: exit 0 in 52 s; M1 by T1 and T6, M2 by T2, M3 by T1, M4 by T4e, M5 by T4, M6 by T5, M7 by T6, M8 by
    T3e, M9 by T2b, M10 by T5b, M11 by T6, M12 by T2 (its anchor is now the Lamport early answer; T2 gained a base two
    changes back through a direct child), M13 by T3f, M14 by T7, M15 by T3g.
  - Manual overlay mutants (same mechanism, catalogue in the scratchpad): O1 own-run cache by change only, killed by
    T9; O2 `at <= from + n` → `<`, killed by T10; O3 no newline spots, killed by T10; O5 a known past not merged into
    the walk's, killed by T2, T3e, T3f, T13; O4, O6, O7 equivalent (above).
  - `bench`: exit 0; B1 (conflict over 20 000 changes 96 ms; the 200-heading attach scan 111 ms, index 10.9 MB), B2
    (the 64-fork run 93 ms, one judgment 62.0 MB, index 9.3 MB; the 1000-change run is skipped before any index),
    B3 passed; each ≤ 500 ms (median of 5) and ≤ 64 MB. The criterion took 48 s on the final tree at load 1.3-3
    (46-78 s across earlier runs at load 2-6, another session's work on the machine): the document building dominates
    (B1 13-38 s, B2 29-36 s). Above half its 120 s cap only under load; the cap is not raised.
  - `fe-check`: exit 0.
  - `e2e-x04`: exit 0 in 23 s on the final product code; X04b-E1 passed on WebKit.
  - `e2e-webkit` (history.spec.ts + ex0b1.spec.ts): exit 0 in 127 s, 8 passed, on the final tree.
  - UX-X04b spec (`e2e/ux/UX-X04b.spec.ts`: one heading-fix entry per side, its title not cut): passed on WebKit
    (16.3 s) and Chromium (15.2 s), retries 0. UX overlay mutants (scratchpad catalogue): every device's fix shown,
    killed by T15; the fix credited to the person, killed by T15; the collapse keeping every fix, killed by T16 and
    T15.
  - The existing relay test of `offline.spec.ts` after the refactor, WebKit, retries 0: passed (12.3 s).
- Not run here: `inventory` and the full gate.
