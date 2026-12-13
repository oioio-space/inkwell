# FM1a4r — review of the supersession before the freeze

Reviewer: Gemini (gemini-3.8-flash, API key; cross-family, Codex absent until 2027-01-06).

## Round 1 — ACCEPT

The reviewer judged the defect real and outside the block's code: the unanchored Playwright filter `ex0.spec.ts` is
a regular expression that also ran `e2e/ux/ex0.spec.ts`, whose `ux-ex0-*` files are FM1c's general leak. It judged
the anchored criterion red on main's code for the right reason, and nothing weakened.

1. Minor, applied: the filter is anchored at both ends, `e2e/ex0\.spec\.ts$`. `--list` selects 5 tests in 1 file.
2. Minor, set aside: the scratch folder `.task/fm1a4/` is kept, not renamed after FM1a4r. FM1a2r kept FM1a2's the
   same way, and no tool reads the scratch folder by the gate's name.
