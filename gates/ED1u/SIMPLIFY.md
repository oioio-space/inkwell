Reviewer: Claude Opus 5.5 (worker)

Scope: `git diff HEAD` on top of the freeze commit 97f70269, that is `frontend/e2e/ed1.spec.ts` (ED1-E2E-1 waits for
each side's name tag, then asserts the ADR 0026 bytes `C,"7"` on both disks; ED1-E2E-3 starts from those exact
bytes). Four angles: reuse, simplification, efficiency, altitude.

## Applied

- Opus review nit 4 (`opus-review.md`): the comment before the two tag waits read as if both were needed for Bob's
  bytes. Only the writer's state decides them; it now says « Bob's visible tag of Alice implies his model quotes;
  Alice's tag of Bob keeps the scenario symmetric ». Comment only; `structure` strips comments, so its regexes are
  unaffected.

## Set aside

- Reuse, moving `tagOf` into `frontend/e2e/sheetHelpers.ts`: no shared tag or presence helper exists in
  `frontend/e2e/` (`helpers.ts`, `sheetHelpers.ts` have none). `sheet.spec.ts:984-987` writes the same locator inline,
  page-wide rather than grid-scoped; migrating it is outside this block's scope, and the frozen `structure` criterion
  pins `const tagOf = (p: Page, name: string) => grid(p).locator(".tag", …)` in `ed1.spec.ts` itself. Two uses do
  not yet justify a shared helper.
- Simplification, dropping the wait on `tagOf(alice, "Bob")` (nit 4 shows it does not decide Bob's bytes): the frozen
  gate requires both waits between Bob's opening and his typing (`structure`), and it makes Alice's grid state known
  before her disk is read; kept.
- Simplification, merging the explanatory block comment (ADR 0026 rule) into the `tagOf` doc comment: they say
  different things (the quoting rule for the whole spec versus what the tag means); kept apart.
- Efficiency: no fixed sleep (`waitForTimeout` absent), every wait is a web-first assertion or `expect.poll` with an
  explicit timeout; no redundant poll (each disk is polled once per expected state). Nothing to change.
- Altitude: the fix sits at the test (the product follows ADR 0026; the expectation raced presence discovery), the
  right level; no product change.

## Gate defect found (escalated, fixed by the integrator)

The first freeze commit (eef799d7) had every command line over 120 columns rewrapped into a comment, its first two
characters replaced by `# ` (`# not re.search(`, `# AYWRIGHT_JSON_OUTPUT_NAME=…`, `# s.exit(…)`): run verbatim,
`structure` exited 1 (IndentationError) and the e2e criteria failed on a missing JSON report (exit 1, < 1 s each).
Escalated; the integrator restored the reviewed text in the freeze commit, now 97f70269. The criteria below were
extracted from `gates/ED1u.toml` as committed at 97f70269 (tomllib); the e2e runs had been started from a
reconstruction of the mangled lines, and each of the three commands was checked byte-identical to the committed one,
so these runs are verbatim runs of the frozen gate.

## Verified

Tree: worktree ED1u at 97f70269 plus the uncommitted `frontend/e2e/ed1.spec.ts` (with the comment change above).
Seconds include waits for a `heavy.sh` slot (two other blocks' heavy jobs were running).

| Criterion | Exit | Seconds | Result |
|-----------|------|---------|--------|
| structure | 0 | < 1 | `ED1u structure: present` |
| e2e-webkit | 0 | 513 | ED1-E2E-1 and ED1-E2E-3 passed 5 times each (playwright 489 s) |
| e2e-chromium | 0 | 529 | ED1-E2E-1 and ED1-E2E-3 passed 5 times each |
| `mise run fe:check` | 0 | 527 | Biome 834 files clean; svelte-check 0 errors, 0 warnings; Vitest 261 files passed, 2 skipped, 2692 tests passed |
