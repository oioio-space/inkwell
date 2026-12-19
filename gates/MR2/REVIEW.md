# MR2 — reviews of the plan and the gate before the freeze

Reviewer: Codex (cross-family, subscription quota), read-only, on the draft plan
`docs/plans/2026-12-19-mr2-merge-status.md`, gate `gates/MR2.toml` and `gates/MR2/FREEZE.md`. Triage by the
integrating session.

## Round 1 — REJECT

Taken:

1. §1 overstated the evidence. Taken: (a) lost click and (b) `find` waiting are both stated as open hypotheses,
   neither observed; the 15 s wait is a property of the code (`AbortSignal.timeout(15_000)`), not an observed cause.
   The exclusions are worded « ruled out for the observed path », each with its code reference (`detach()` and
   `rows` in `history.svelte.ts`, `disabled={history.readOnly}` in `HistoryPanel.svelte`, `opts.skip` in
   `versions.ts` and its only source `history.skip`, assigned nowhere in production; `removeFromCache`'s two call
   sites in `files.svelte.ts`, on file-genesis ids only).
2. « Every exit visible » left out the early returns and an unexpected error. Taken: `readOnly` shows
   `history.readonly` (the disabled buttons' title, same reason in the same words); `!handle`/`!repo` show a new key
   `history.merge.unavailable` (« introuvable » would blame the variant). An unexpected error clears `merging` and the
   « Fusion… » notice, sets `error` (the panel's `role="alert"` line, as `refresh()` does), and is rethrown after the
   cleanup: `merge` returns its promise, so the defect still reaches the unhandled-rejection reporting, as `#try`'s
   rethrow does today. Tests MR2-7 (early exits) and MR2-8 (unexpected error).
3. A file switched while a merge is pending. Taken: `detach()` clears `merging`; the merge still lands in the main
   document captured at the click (the variant belongs to it, the person asked for it, a CRDT change is saved and
   synced whether shown or not), and its end writes no `merging`, `notice` or `error` on the new view. Cancelling on
   detach set aside: a requested action lost silently. Test MR2-9.
4. `refresh()` during a pending merge must not clear the status. Taken: it does not today (it writes `error` and
   `busy` only, `history.svelte.ts:440-465`); test MR2-10 keeps it so.
5. The e2e criterion summed the two exit codes, and the test did not tie the « fusionnée » row to this run. Taken:
   `rc1` and `rc2` kept apart, the criterion fails if either is non-zero; `structure` requires the « fusionnée » row
   to be matched by the variable the name was filled from (checked red on main, green on a synthetic body).
6. Mutants for the new behaviours. Taken: `earlyexit` (MR2-7), `rejectclean` (MR2-8), `detachclear` (MR2-9),
   `refreshkeeps` (MR2-10), ids still exact (nine); `code-mutants` cap 600 → 900 s (ten runs of at most 90 s); caps
   sum 2 370 s ≤ 2 700 s.

Set aside:

- `inventory` red on the base: resolved outside the block (every `origin/candidate/*` branch deleted, bundled under
  `~/inkwell-archive/`, `PROGRESS.md` updated by the integrating session).
- A locale switch while the « Fusion… » notice is shown: every history notice is a string fixed when shown, as today;
  the state lasts seconds; one rule for all notices rather than a one-off here.
- Merging into the stale (captured) handle after `detach()` as a defect: it is the chosen rule, see 3.

## Round 2 (Codex, REJECT; both findings taken by the integrator before the freeze)

- major — plan §2, MR2-8: whether a stale alert is cleared was unstated. Taken: a new `merge` clears `error` and
  `notice` when it starts; MR2-8 also checks that a following successful merge clears `error`.
- major — gate `structure`: the « fusionnée » check searched a whole statement for the variable. Taken: it now
  requires a `getByRole("option", { name: … })` argument that holds both the filled variable and « fusionnée ».
- minor — FREEZE: no problem found (caps 2 370 s ≤ 2 700 s, mutant map matches MR2-1..10).

Both round-2 findings are narrow wording/check fixes, not design questions (method v2 rule 3: no third round).

## Code review, round 1 (Codex, REJECT; findings refuted by the integrator)

- major — `history.svelte.ts` `mergeNotice`: « a TooBig on an already-merged variant shows "already merged" ».
  Refuted: `mergeVariant` returns `why: "merged"` at `versions.ts:247`, before any `mayWrite` (lines 249-252), so a
  merged entry never reaches the size check; and `why` is assigned only when `mergeVariant` returns
  (`history.svelte.ts:878`), so a thrown `TooBig` leaves it undefined and `writeNotice`'s `history.refused` is shown
  (MR2's TooBig test covers it). The two outcomes cannot combine.
- minor — MR2-8 does not test the page's unhandled-rejection reporting. Set aside: the spec keeps today's behaviour
  (the rejection still reaches the page as before MR2); MR2-8 proves the part MR2 adds (cleanup, alert, rejection).
- minor — no mutant for the TooBig/merged interaction. Set aside: the interaction is unreachable (above).

## Code review, round 2 (Codex, ACCEPT)

Confirmed the round-1 refutation against the code; checked the pending token and A→B→A (MR2-9), `mergePending` in
the panel, the error path (MR2-8), MR2-1..10 against the spec, the nine mutants' targets, the per-run e2e name and
its two locators, no weakened assertion, the three i18n keys. One optional minor (MR2-9 could also assert a stale
merge never overwrites an `error` set on the returned view) — set aside: the same `here()` token guards `error` and
`notice`, and MR2-9 asserts the notice path through it.
