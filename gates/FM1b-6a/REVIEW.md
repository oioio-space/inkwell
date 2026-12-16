# FM1b-6a — pre-freeze review

Reviewer: blind Opus (standard tier; Codex is out until 2027-01-06, and the agy quota and Grok credits are spent).
Two rounds, on the plan `docs/plans/2026-12-16-fm1b6a-accent-text-and-toast-life.md` and `gates/FM1b-6a.toml`, read
with the code and the spec they target.

## Round 1 — accept with changes

**Majors**

- **Focus counted twice.** `focusin` bubbles from every child, so focus moving between two buttons held the life a
  second time and the toast never expired. Applied: Toast keeps the booleans `hovered` and `focused`, as
  libadwaita's controllers fire once per widget. `focused` changes only on focus from or to outside the toast. The
  FM1b6a-3 case covers it, and so does the mutant `focusall`.
- **The `life` prop changing under a mounted Toast was not specified.** This happens with the notice queue, with
  ReplacedToast going from the offer to the blob toast, and with a toast replacing another. Applied:
  - Toast releases the old life and holds the new one if still hovered or focused;
  - a release at zero does nothing;
  - owners end the previous life, and notice's expiry acts only on its current life;
  - tests in FM1b6a-3 and FM1b6a-4.
- **The MEASURES line was absent.** Applied: the timings are taken on main c3f3648 in this worktree and written in the
  gate's header.

**Minors**

- **The FM1b6a-5 owner rule could not be checked as written.** The files store keeps a `setTimeout` for its clock, and
  Sheet has its 40 ms presence timer. Applied:
  - a concrete list of banned names and literals;
  - `toastMs(` required in each owner;
  - no `setTimeout` in notice or ExternalChangeToast;
  - the `{life}` shorthand accepted.
- **ExternalChangeToast and the Sheet notice had no behaviour test.** Applied: mounted and controller cases in
  FM1b6a-4. The Sheet notice's life moves into `SheetController`. ExternalChangeToast keeps its own life, which the
  Toast handover makes safe, rather than moving it into workspace as proposed; round 2 agreed.
- **The e2e run left out the specs that wait for toasts to go** (`openWith`, `project-change`). Applied: added to the
  run.
- **The `tokens.css` comment of `--accent-bg` is wrong.** Applied: it will be corrected in the block.

**Nits** — all applied:

- literal `holdMs = 12_000`, `leftMs = 8_000` and `colorScheme: "dark"` in the shape check;
- the plan's `undo7` renamed `undo5`, as in the gate;
- `workspace.svelte.ts` and `sheet.svelte.ts` added to the `vitest related` list.

## Round 2 — accept with changes

All three points were applied.

- **Minor: `focusall` could survive.** Its effect shows only if the clock runs past `ms` after the move between
  buttons. Applied: FM1b6a-3 asserts the toast is still there past `ms` after the move, then expires after `ms` once
  focus leaves.
- **Minor: the e2e check accepted `skipped`.** Applied: every e2e test must pass. Vitest keeps the two skips by design
  from other blocks (bench and memory tests), never for an FM1b6a test.
- **Nit: a hard-coded 5 000 would pass the duration ban.** Applied:
  - durations of 5, 7, 9, 10 and 12 thousand are banned in the owners;
  - in `sheet.svelte.ts` the ban applies only on lines naming `ms` or `notice`, because its `MAX_WIDTH = 5000` is a
    width;
  - FM1b6a-1 also covers the case of a release with nothing held.
