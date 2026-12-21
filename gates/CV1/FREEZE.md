# CV1 — freeze notes

Base: `d4dd9b44` (main, CG4 merged). Plan: `docs/plans/2026-12-21-cv1-vectors-loader.md`. CV1, not COH-VEC: block ids
need a digit (inventory). The freeze commit carries the checker `protocol/cmd/vectors/testdata/loadercheck`, which the
`structure` criterion runs; the tests it constrains change only in step 2.

## Red on the base, for the right reason

Every criterion was run verbatim on the base and on a prototype outside the repository (replayed again by the Opus
reviewer in fresh copies):

| Criterion | Base | Prototype |
| --- | --- | --- |
| structure | red: the checker's rules R1-R6 report the hand-written readers (no single loader, a relative path, unbound results) | green |
| structure-mutants | red: the mutants' anchors exist only in the prototype | green, S1-S13 rejected, each by its rule |
| loader-mutants | red: `TestLoadVectorsFailures` missing | green, L1-L4 killed |
| vectors | red: `TestLoadVectorsFailures` missing | green |
| module | green (guard) | green |
| vet-lint | green (guard) | green |
| catalogue | green (guard: FM1b-4j5's mutant anchors) | green |
| fm1b4j5-replay | green (FM1b-4j5's frozen `ref-mutants` replayed, 9 mutants killed) | green |
| inventory | green | — |
| github, simplify-report | red until the candidate run and the reviews | — |

G-1 to G-4: no problem. Caps 985 s, set from measured times, within `max_minutes = 17`.

## Set aside

- Renaming `after` to `refAfter`: FM1b-4j5's frozen `ref-mutants` names `after`; renaming it would remove a replayable
  proof for a cosmetic gain.
- Aliasing, wrapping or deliberate evasion of the checker: CV1's risk is an accidental hand-written read, which the
  checker catches; deliberate evasion is for code review (plan, « Scope of the checker »).

## Drafting and reviews

Drafted by an Orca worker (Claude Sonnet); its claims were replayed by Opus. Reviews in `REVIEW.md`.
