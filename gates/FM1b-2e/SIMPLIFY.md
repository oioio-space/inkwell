# FM1b-2e — /simplify

Reviewer: Claude Opus 5.5 (integrating session). FM1b-2e adds no product code: its diff is frontend/e2e/fm1b.spec.ts
(FM1b2-E2E-1 to 5) and frontend/e2e/helpers.ts. The spec was in the diff the four review agents of FM1b-2d's
/simplify read (gates/FM1b-2d/SIMPLIFY.md, reuse 10); the helpers change came after it, from the smoke, and was
reviewed here line by line.

## Applied

- **Module-level e2e helpers** (FM1b-2d's reuse 10): `published(p)`, `noQuestion(p)`, `keptDigests(dir, filter?)`
  on top of e2e/disk.ts instead of four copies of the toast locator, three of the « Garder » absence check and two
  digest mappings. E2E-2 keeps the toast text inline: FM1b-2e's frozen static check looks for it in the test body.
- **`open(browser, url, dark, state?)`** in helpers.ts: one optional parameter passed to `newContext`
  (`storageState`), instead of a second opening helper; a reopened page keeps the webview storage a restarted app
  keeps (Wails v3.1.0 on Linux uses WebKit's default, persistent network session).

## Set aside

- A static check refusing a test that stops both instances and restarts them without `INKWELL_LAN` (proposed by the
  diagnosis): one spec does it, with a comment; a rule for a single occurrence is not worth its upkeep.

## Verified

- FM1b-2e's e2e criterion, by its frozen command after `mise run e2e:build`: static check « fm1b.spec.ts well
  formed », FM1b2-E2E-1 to 5 passed on Chromium (27 s), on the tree of commit a512c5d.
- Root causes of the two smoke failures, proven before the fix (scratchpad diag logs, archived): E2E-3, both
  instances « Seul » for 120 s because a restarted instance listens on a new port and the saved addresses are stale
  (fix: `INKWELL_LAN=1` on the restarts, as ask.spec.ts); E2E-5, Bob listed as the machine's name after E2E-3's
  restarts reopened fresh contexts (fix: reopen with the saved storage). E2E-5 alone passed in 5.8 s, which isolated
  the inter-test state. No assertion, timeout or retry was loosened.
