# E2E3c — blind review before the freeze (Opus, 2026-12-01; light tier, Gemini's quota spent)

Checklist: does the rule fix the proven cause without hiding a product defect; is « the newest session is the list's
first session option » true; can each criterion pass with the real tools and is each red now for the right reason; can
the rule criterion pass while the spec still races; are 5 repetitions per engine meaningful.

Verdict on the cause: confirmed; the name arrives only with Bob's claim (CL1 C-3), nothing hides a product defect.

Findings (all applied before the freeze):

1. High — « the list's first session option » was wrong as worded: a `kind:"now"` row sits on top and is also an
   `option` (`frontend/src/history/graph.ts`, `HistoryRow.svelte`). → the plan and the gate name
   `[role="option"][data-kind="session"]`.
2. High — `body.find("__inkwellClaims")` passed on any mention. → a shared `claimsHeard(a, b)` helper (as
   `preview.spec.ts` waits) was first proposed, then set aside by the integrator: in this document Bob already has an
   older session under another actor whose claim Alice holds, so a « Bob's claim held » wait passes before the new
   actor's claim arrives. The spec instead awaits the newest session's name to be Bob's (what the claim brings, seen as
   the person sees it) before clicking that same session; the gate requires that order on one variable.
3. Medium — only `name: /^Bob/ }).first()` was banned. → any option picked by a Bob name (role name or filter) is
   banned; the name assertion must be on the variable holding the picked session.
4. Medium — 5 repetitions per engine are weak proof of a race seen at an unmeasured rate. → kept as a smoke test and
   said so in the plan; the guarantee is the order the rule criterion enforces.
5. Low — a claim-only change could form its own session above Bob's. → checked: claim-only sessions are not listed
   (`claimOnly`, `frontend/src/ui/history/history.svelte.ts:392`).

Red now for the right reason: the rule criterion fails on main (the name pick, no session pick, no awaited name).
