# FM1b-6b — pre-freeze review

Reviewer: blind Opus (standard tier; Codex is out until 2027-01-06, and the agy quota and Grok credits are spent).
Two rounds, on the plan `docs/plans/2026-12-16-fm1b6b-versions-list-holds.md` and `gates/FM1b-6b.toml`, read with
the code they target.

## Round 1 — reject

**Blocker**

- **FM1b6b-1 contradicted the design.** The test asked that an older doc read be compared with a whole read of that
  doc, but the design keeps `#seen` on the newer one. As written, the `ancestry` mutant could survive, and so could a
  « whole » read that resets BN-14's notices. Applied: every read's return value is asserted; an older doc gives
  « unchanged », with the records still the newest doc's.

**Majors**

- **UX-FM1b5-2's wiring was unguarded.** Applied:
  - FM1b6b-3 goes through `fakeDisk.pushStored()` and never assigns `blobsStored` (static check);
  - static checks hold `SetOnStored(storeServer.NotifyStored)` in `main.go` and `onStored` in `workspace.svelte.ts`;
  - FM1b6b-2 and FM1b6b-5 decode real frames.
- **The e2e was not shown to be red.** Applied: 31 probed runs on main (`gates/FM1b-6b/REDPROOF.md`). Neither e2e
  test was red, and UX-FM1b6a-2's trigger was not reproduced. The block no longer claims to close UX-FM1b6a-2: it
  goes to FM1b-6c. The two e2e tests are guards; Vitest and Go carry the classes.

**Minors**

- `removed()` against an older doc: with no change to `#reconcile`, every caller passes a doc taken just before the
  call. Set aside, with the stale-pass question, to FM1b-6c.
- First actor of `removed()` under concurrency: applied. FM1b6b-1 compares keys only, with no id named concurrently.
- Status bounds: applied. `maxStatus` and the TS decoder's bound are in the code surface.
- `#gone` sticking: applied. A Stored notice clears it, with a case in FM1b6b-3.
- A push lost during a reconnection: applied. `onStored` fires again when the stream reopens, with a case in FM1b6b-2.
- G-1 arithmetic and the inner caps of code-mutants: applied (2010 s ≤ 2100 s; inner caps 400 s inside 440 s).
- Stale pass after a G replacement (`#reconcile`): set aside to FM1b-6c. No probed run read a doc out of order, so a
  change there would be unproved.

## Round 2 — reject; text fixes, one more check, one more mutant; no design change

Every point of round 1 was found resolved or soundly set aside. One exception: the wiring of point 2 was half closed.
Round 2 also settled round 1's `#reconcile` point: `FileDocs.start` sets `#index` once, so G is never replaced within
a FileDocs.

**Majors**

- **The `UrlHistory` case is unreachable in the app.** Every caller of `update` runs in FileDocs' serial `#enqueue`
  chain, over one `DocHandle` whose doc only grows. Applied:
  - the plan, `REDPROOF.md` and the decisions call the change hardening, not the cause of UX-FM1b6a-2;
  - FM1b-6c's lead becomes the drawer's other keyed lists (« Activité », the text history).
- **The e2e is green on the freeze candidate.** Applied: it is listed with the guards, and its test titles and header
  say « guard ».
- **The workspace mirror of `stored` was proved by no test that can go red.** Applied:
  - FM1b6b-3 splits into (a), the component re-asking, and (b), FileDocs over ed1kit: `pushStored` raises `stored` and
    clears `#gone`, with a mutant `keepgone`;
  - the getter's one-line body (`return this.#fileDocs?.stored ?? 0;`) is held by a static check, next to the two other
    one-line wirings.

**Minors** (all applied)

- `ancestry` is described once, as the catalogue will anchor it.
- How `#gone` becomes reactive: `blobVersions` reads `stored`.
- The adapter reconnects lazily, so a lost push is recovered at the next request, which the open list's next ask is.
- `REDPROOF.md` gives the menu-path runs in which Bob lost (at least 9), and the walkthrough's ratios as written
  (4 of 4, 1 of 1).
- The e2e cap line uses the measured 24 to 30 s, and the stale estimate is gone. Caps total 1990 s ≤ 2100 s.
- `PROGRESS.md` no longer promises a red e2e for each item of FM1b-6b.

Two rounds are spent. Every point left was a text fix or one added check, with no design question, so the gate is
frozen after these edits.
