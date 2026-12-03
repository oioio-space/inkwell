# E2E3d pre-freeze review

Standard tier: blind Opus review with the checklist of the method (no cross-family review required; Gemini quota spent).

Reviewer: Opus, blind (plan `docs/plans/2026-12-03-e2e3d-own-actor.md` and the gate draft only), 2026-12-03.
Verdict: freeze after small changes; no blocking finding. Root cause confirmed against automerge-rs `js/automerge-3.5.0`
(`get_isolated_actor_index` always derives from the base actor, ids never nest); claims always go through `claimActor`
under the base actor; every other reader of authorship reads `session.actor` from `stepsOf`.

Findings, all applied before the freeze:
1. The two open items found in passing carry a block: `watchHeadings` → X04b, paint stall → TY1 (filed in PROGRESS).
2. The derived-id format is internal to automerge-rs: OA-1 accepts it for good; D1 adds a real level-2 change.
3. Prefix collision of a random own actor with `13b22309`: `myActor`/`myActors` mapped through `authorActor` too; T4 case.
4. Threat model names the fresh sequence space of a derived id; no power beyond writing under the base actor.
5. Mutant M8 (`typingWaits` always false), killed by R1 and T2.
6. P1 covers levels of 128 and more (multi-byte LEB128).
7. The mutant copy skips coverage and report folders.
8. `typingWaits` reuses `Waiting.waiting` (a rebase in flight counts); T2 asserts it.

Freeze run on main at rest, 2026-12-03: vitest and code-mutants red (named tests and catalogue absent), e2e-webkit
(114 s) and netsim (260 s) green, inventory red only on main's CI run superseded by the next push and on a wording the
inventory read as a residual (reworded), simplify-report red (no report yet).
