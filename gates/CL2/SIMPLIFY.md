# CL2 — /simplify

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=medium`), 2026-12-30, on the staged diff over
e6baf43d (`frontend/src/editor/changeBefore.test.ts`, the comment and title fix of
`frontend/src/ui/history/own-actor.test.ts`, the plan, `gates/CL2.toml`, `gates/CL2/FREEZE.md`, `gates/CL2/REVIEW.md`);
the four angles (reuse, simplification, efficiency, altitude) worked through in turn, without subagents.

## Findings

11 findings: 3 applied, 8 set aside. The shape is right: one listener (`events`) states the rule for every path, one
table for the plain cases of `integrate`, no product code.

- Reuse: N1, N2, N3 set aside.
- Simplification: A1, A2, A3 applied; N4, N5 set aside.
- Efficiency: N6 set aside.
- Altitude: N7, N8 set aside.

## Applied

All in `frontend/src/editor/changeBefore.test.ts`; no title, pinned value or case changes.

- A1 Simplification (`waitingKey`): the editor's state was built with `EditorState.create` and handed over;
  `EditorView` takes `doc`, `selection` and `extensions` itself, as the neighbouring tests do. One import less.
- A2 Simplification (CL2-2 « fileWins over a conflict »): the event was compared in two halves, a projection of
  `[chained, brought]` and then `seen[0]?.patches`. One `toEqual` on the whole event, as in every other case; same
  values.
- A3 Simplification (CL2-3, CL2-4): the precondition « the key was written as of past heads » was the same five lines
  twice, over a helper used nowhere else (`changeNamed`). One helper, `expectConcurrentKey(handle, other)`.

## Set aside

- N1 The typed-character path (CodeMirror's `inputHandler`) of `waitingKey` also exists in `amSync.test.ts`,
  `typingDeadline.test.ts`, `extension.test.ts`, `heading-watch.test.ts` and `own-actor.test.ts`. None is exported, and
  importing a test file would run its tests. A shared testkit suits a coherence block (TY1's `/simplify`, N1): five
  files outside this diff.
- N2 `compact` has no existing equivalent: `patched` (`store/writeAt.test.ts`) replays patches on a text and checks the
  result, which a delete and re-insert of the same text passes. The exact list is what CL2 needs.
- N3 The change listener resembles those of `own-actor.test.ts` and `claim.test.ts`: those filter by actor and record
  times and claims; this one records whether `before` chains, the messages and the patches. The `Repo` and
  `repo.create` fixture is two lines, as in `merge.test.ts` and `amSync.test.ts`; `memoryRepo` (`history/testkit`) is
  for the history's document shape.
- N4 CL2-3 and CL2-4 expect the same two events but for one message. A table would hide what differs, the write that
  comes in (a peer's merge, this device's own change), and that is what the two rules name.
- N5 `view.destroy()` is skipped when an assertion fails (review, N5): harmless, the file ends there.
- N6 « several pieces » is the only slow case: 197 ms, below the 0.3 s bound. 66 000 characters is just above the
  64 Ki piece, so it cannot be smaller. Deriving the size from `CHUNK_CHARS` would save nothing: if the limit moves,
  the expected count of two turns red by itself.
- N7 CL2-0 asserts a library defect, not a product rule. It stays: it is the positive control of the other cases, and
  its title and comment say when to delete it (ES2).
- N8 ES1's tests also kill X1-X3 (review, N2). Replayed here with `writeAt.test.ts`, `merge.es1.test.ts`,
  `merge.test.ts`, `pendingText.test.ts` and `amSync.test.ts`: X1 fails ES1-E, R, C, H, I, F, M (seeds 2 and 6), P1, P4
  and P5; X2 fails ES1-C, H, I and M (seeds 2 and 6); X3 fails ES1-E alone. CL2 is not a duplicate: those tests see
  automerge#1270 (a wrong text in memory) or a document left unusable by a throw. Only ES1-P5 looks at the event, for
  `writeAt` alone, and it accepts any patches that lead to the right text. CL2 adds the event's `before`, the
  messages it brings and its exact patches, on each product path, so it stays red on an Automerge that fixes #1270 but
  not the event (3.6.0's patches, plan « Upstream »).

`own-actor.test.ts` (comment and title), the plan, `gates/CL2.toml`, `FREEZE.md` and `REVIEW.md` need no change. No
`protocol/*` package is touched, so there is no mutation run.

## Verified

After the fixes, on the final code:

- `gates/CL2.toml`, verbatim: `plan` exit 0; `vitest` exit 0 (21 s); `fe-check` exit 0 (8 s; svelte-check 0 errors,
  Biome prints 25 warnings); `clock-lint` exit 0 (7 s, 0 problems).
- `python3 -I scripts/gate-guard.py --base main`: exit 0, « gate guard: pass ».
- The weakened variants, replayed in a copy outside the tree since A2 and A3 touch assertions; the unmodified copy
  passes 9 of 9, and each variant fails exactly the tests `FREEZE.md` lists: X1 CL2-1, the five CL2-2, CL2-3 and CL2-4;
  X2 the five CL2-2; X3 CL2-3 and CL2-4; Y1 « fileWins over a conflict » alone.
- Not run: `lint`, `pregate`, `done`, the gate, the rehearsal, e2e, the application.
- `gates/CL2/REHEARSAL.md` records the test file as it was before these fixes (blob c496c2a4, now e87d4ccb): the
  rehearsal is to be run again before the freeze.
