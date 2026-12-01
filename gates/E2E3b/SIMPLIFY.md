# Diff: working tree of the E2E3b worktree (on `1646d2c`, the gate's freeze)

Reviewer: Opus 5.5 (block session), `/simplify` checklist (reuse, simplification, efficiency, altitude) on
`frontend/src/net/{scope.ts,admission.ts,WailsNetworkAdapter.ts}`, `frontend/src/workspace/workspace.svelte.ts`, the
new tests `frontend/src/net/{admission-hold.test.ts,scope.test.ts}`, the mutant catalogue, `docs/protocol/spec.md`
§9.4. Complete tier: two cross-family review rounds before the freeze (Gemini) and one code review after the smoke
(OpenRouter, Gemini's quota spent), all in `gates/E2E3b/REVIEW.md`. The code was written by an Opus agent from the
frozen plan and reviewed here.

## Applied

- Reuse: undecided messages go into §9.4's existing hold queue and its existing overflow reset and cooldown; no second
  queue. The session restart of AH-6 reuses the adapter's departure and re-arrival helpers.
- Altitude: the rule's two decisions live where they can be unit-tested — `openScope` and `bindScope` in `net/`, which
  `workspace.svelte.ts` calls — so AH-5 and AH-6's wiring are killed by their own mutants (M6, M7) in Vitest.
- Efficiency: the per-document bound uses a per-(peer, document) counter instead of scanning the queue for each message
  (round 1, finding 1); a drain asks each document's verdict once.
- Comments from the code review: an ephemeral cursor's rate budget is spent before the readiness check; a lone message
  above the frame limit resets at once; `judge` is asked once per document per drain.

## Set aside

- Code review 2 (a held message of another document waits for the next drain): AH-4 judges the arriving pair; the
  loader's « ready » and every scope change drain the rest, as the model's fairness on `Judge` assumes.
- Code review 5 (reset `syncRecv` on an epoch change): the counts are diagnostics that NI-4 C5 keeps across sessions.
- Code review 9 (an old `welcome` after a restart): accepting a handshake from an announced peer is already idempotent
  (`WailsNetworkAdapter.test.ts`, « treats an arrive from an announced peer as that peer coming back »).
- Code review 10 (clear a peer's cooldown on an epoch change): the cooldown sanctions that peer's overflow, which a
  scope change done by the user does not undo.
- The redundant « nothing left held » check after judging the pair (all of a document's messages share one verdict at
  that moment): kept because AH-4 states it and mutant M3 removes it together with the judge-first step.

## Verified

- The 7 named tests (T1–T6, R1) pass; R1 fails on the old code (the guest stays « checking », the host « synced »).
- `vitest run src/net src/workspace`: 26 files, 370 tests; svelte-check 0 errors; Biome clean.
- The gate's `code-mutants` script: M1 killed by T1 and R1, M2 by T2, M3 by T4, M4 and M5 by T3, M6 by T5, M7 by T6.
- The remaining criteria (formal, protocol, e2e, GitHub run) run in the gate.
