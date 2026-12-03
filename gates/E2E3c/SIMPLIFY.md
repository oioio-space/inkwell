# E2E3c — /simplify review

Reviewer: Opus (integrator session), 2026-12-01

Scope: `frontend/e2e/ex0b1.spec.ts`, the history step of EX0b1-E1 (one locator, one web-first assertion, one click).

## Applied

- The newest session is held in one locator (`newest`) that both the name assertion and the click use: the session
  clicked is the one whose name was checked, with no second query that could resolve elsewhere.
- The 20 s bound moved from the click (which waited on a wrong match) to the name assertion (which waits on the event
  the product promises); no bound was raised.

## Set aside

- A shared `claimsHeard` helper over `__inkwellClaims` (reuse with `preview.spec.ts`): it would pass on Bob's older
  actor's claim in this document, before the claim of the actor that wrote the new text (plan, « Rule »).
- Selecting the session by its key (`data-key`): the key is not known to the spec without reading the analysis; the
  newest-first order plus the awaited name says the same thing in the person's terms.

## Verified

- `rule` criterion green on the edited spec, red on main before it; Biome clean.
- Claim-only sessions are not listed (`frontend/src/ui/history/history.svelte.ts:392`), so no claim row can sit above
  Bob's session; the « now » row is excluded by `data-kind="session"`.
