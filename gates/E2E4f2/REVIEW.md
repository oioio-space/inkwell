# E2E4f2 — review of the plan and the gate before the freeze

Standard tier: blind Opus review with a checklist (Codex out until 2027-01-06, agy quota out, Grok without credits).

## Round 1 — REJECT (1 blocker, 1 major, 1 minor, 2 notes)

| # | Finding | Applied |
|---|---|---|
| B1 | `docs/ux/elements/static.json` not regenerated after `Problems.svelte` changed: `lint:elements` (pregate, `fe:check`) fails | regenerated with `node scripts/ux_elements.mjs --write`; the gate's `elements` criterion checks it |
| M1 | No named test red on the old code for the loop error: FM1b6b-6 met it once in three runs on CI, by chance | E2E4f2-1 (window `error` listener) plus FM1b6b-6 ×3 under WebKit in the gate. The first E2E4f2-1 (window resizes) passed on `main`'s code under both engines and was replaced by the real trigger: an item of the bar growing past the free room, so the fit hides a sibling at the delivered depth (plan §3); red on `main`'s `StatusBar.svelte` under Chromium and WebKit, green with the fix |
| m1 | A press on the counter at zero still runs `app.problem-next` (its `data-cmd` is gone, its click handler is not) | `next` runs only when `count > 0`; said in a comment |
| N1 | `Grid.svelte` also changes layout in a ResizeObserver callback | recorded in `SIMPLIFY.md` (set aside, with the reason) |
| N2 | With the deferral the fit lands one frame after the size change | recorded in `SIMPLIFY.md` (accepted, with the reason) |

## Round 2 — ACCEPT (5 minors)

| # | Finding | Applied |
|---|---|---|
| m1 | The static check accepted a synchronous `refit` beside the frame | the observer's callback holds exactly one `refit(`, after `requestAnimationFrame(` (checked: the fixed file passes, `main`'s fails) |
| m2 | Going back to `before` rests on the bar keeping at least `RESHOW_MARGIN` of free room at 900 px | said in the test's comment (about 270 px there); a filled bar fails the test, it cannot pass |
| m3 | `before` could be read while a reshow is still one frame away | the test waits for the same hidden count across a frame first |
| m4 | The `github` criterion checks job conclusions, not that E2E4f2-1 ran in a shard | note: the local `e2e-webkit` and `e2e-chromium` criteria run it by name |
| m5 | `bind:clientWidth` (Svelte's own observer) flips `narrow` inside its delivery | recorded in `SIMPLIFY.md` with N1 |
