# FM1b-6a — /simplify report

Reviewer: Claude Opus 5.5 (integrating session). It ran four review agents on the block's whole diff (vs 5117261):
reuse, simplification and efficiency on Sonnet, altitude on Opus. The fixes were applied by the implementing Sonnet
agent; the integrating session re-read the diff and replayed the gate's criteria.

## Applied

- **Toast held forever when its focused button is removed** (altitude 1). `focused` changed only on focus events.
  WebKit fires no `blur`/`focusout` when the focused element is removed (MDN, Element `blur` event; WebKit bug 243749;
  Firefox 126 stopped firing it too, bug 1885502; blink-dev intent to stop it in Chromium). WebKitGTK and WKWebView are
  inkwell's engines on Linux and macOS. A focused « Annuler » that disappears while the toast stays mounted (the offer
  withdrawn, the blob toast shown in its place) kept the new life held. Fix: `Toast.svelte` observes its own subtree
  (MutationObserver, childList + subtree) and clears `focused` once the active element is no longer inside it. Test:
  « FM1b6a-3 the focused button removed from the toast … ».
- **The toast-precedence choice was written twice** (simplification 2, efficiency 2). `ReplacedToast` and
  `FileDocs.toastLife` both chose between the « Annuler » offer and the blob toast, and the getter recomputed
  `replaced` on every sync. Fix:
  - `FileDocs` exposes `undoLife` and `toastLife`, each the life of its own value;
  - the workspace mirrors both;
  - `ReplacedToast`, which already decides what it shows, picks the life.
- **SearchPanel's suggested buttons** (altitude 4). They had a third copy of the suggested-button style, and the copy
  held the misuse. Fix: they use the shared `sug` class (`theme/adwaita.css`), and the local rule is gone.
- **The token rule covers the other half of the class** (altitude 5). FM1b6a-5 also rejects a CSS rule whose
  `background` is `var(--accent)` itself, the misuse SearchPanel had; a `color-mix` tint stays allowed.
- **Reuse** (reuse 1, 4, 6):
  - the fake `clock()` shared in `workspace/ed1kit.ts` (it had three copies);
  - pointer and focus helpers in `ui/testkit.svelte.ts`, beside `click` and `press`;
  - `Toast.test.ts` mounts with testkit's `render`;
  - `FileDocsOptions.later` is typed `Later`.

- **After the UX walkthrough** (`docs/ux/walkthrough-2026-12-16-fm1b6a.md`, UX-FM1b6a-1): giving SearchPanel's
  suggested buttons `btn sug` kept them grey. Its own scoped `.btn` (a local copy of the global one) won over the
  shared `.sug`. They now carry `sug` alone, like every other suggested button. A FM1b6a-5 test rejects `btn` with
  `sug` in any component: red on the first version, green after.

## Set aside

- **E2E real-time waits, about 22 s** (efficiency 1). The frozen gate requires `holdMs = 12_000` and `leftMs = 8_000`.
  `page.clock` would also freeze the app's network timers in the two-instance rig. The rule is already proved under
  fake timers in FM1b6a-3; the e2e is the person's path.
- **ExternalChangeToast restarts its life on a new merge notice** (efficiency 3). This is intended: a new notice is new
  information and gets its full time, as a new AdwToast would.
- **ExternalChangeToast's life lives in the component, not in `workspace`** (simplification 3, altitude 3). This was
  decided at the pre-freeze review (`gates/FM1b-6a/REVIEW.md`, round 1 and round 2). The Toast's life handover makes a
  life built after the first render safe, and the merge notice already expired only while this component was mounted
  before the block.
- **Toast owning `ms` and `onexpire` instead of owners passing a life** (simplification 4). Queued notices and the
  files store's clock-driven offer must expire without a mounted toast, and their tests drive an injected clock.
- **One `hasAction` predicate per owner, shared by `toastMs` and the template** (altitude 2). Each owner's action test
  is one expression next to its template's `{#if}`. A predicate shared between a `.svelte.ts` model and its template
  would add an indirection for three one-liners. Filed for review at FM1c if a fourth owner appears.
- **Ending the undo life as soon as `replaced` stops holding** (altitude 6). `replaced` is a getter computed from the
  tree, with no event to end the life on. The stale offer's life expires harmlessly, and since the focus fix nothing
  can hold it.
- **Stale-expiry guards** (`this.#life === life`, `this.#notice === n`; simplification 1). The previous life is always
  ended first, so the guards are redundant today. Round 1 of the pre-freeze review asked for them, and they cost one
  comparison.
- **The `focusin` `leaves` check** (simplification 5), and the duplicated `cancel` lines in `toastLife`
  (simplification 6). The mutant anchors `nofocus` and `holdnoop` of the frozen catalogue sit on those lines.
- **The duration repeated in comments and in `notice`'s defaults** (simplification 7). Each comment names `toastMs`
  next to the number; a constant alias would only rename `toastMs(false)`.
- **Test choreography helpers and a single owner table for FM1b6a-5** (simplification 8, 9). Each test reads as its
  scenario, which is what the gate's ids name. Moving the accent rule into `theme/` (reuse 10) would split FM1b6a-5
  from where the plan puts it.
- **A shared source walker** (reuse 5), and reusing the clock in toastLife.test.ts's `later` probe (reuse 7). The
  walkers return different shapes, and the probe records `later`'s arguments, which a clock does not.
- **The `box` name** (reuse 9, simplification 10). It is a `.svelte.ts` helper: a `.ts` test cannot hold `$state`, so
  it cannot be inlined, and the geometry `box` in `ux/i18n.test.ts` is file-local.

## Verified

- The integrating session replayed the gate's criteria on the code before the fixes:
  - vitest: 880 tests, FM1b6a-1 to 5 passed;
  - code-mutants: the control passed and all 8 mutants were killed;
  - types: Biome and svelte-check clean.
- Red proof of FM1b6a-6: with `.tag` set back to `var(--accent-fg, var(--fg))` and the app rebuilt, FM1b6a-6 failed on
  axe `color-contrast` in the light theme. The fixed file was then restored (`cmp`) and the app rebuilt.
- After the fixes, as the implementing agent reported:
  - vitest related: 880 passed, 2 skipped by design in other blocks;
  - the 8 mutants killed, every anchor still matching once (`undo5` by the « Annuler » 10 s test, through `undoLife`);
  - Biome and svelte-check clean;
  - fm1b6a.spec.ts and fm1b5.spec.ts 5 of 5 in Chromium.
  The full gate replays all of this on the committed candidate.
- FM1b6a-5's « at least N `--accent-fg` text rules » floor moved from 3 to 2. The scan must still find rules; SearchPanel
  no longer writes its own `--accent-fg` rule (it uses `sug`), so two remain: `adwaita.css .sug` and
  `BannerHost .suggested`.
- [done] Fix after the push of main failed in `fe:check` (H-2, element inventory): the two `sug` buttons of SearchPanel
  changed markup without a `data-el`. They now carry `search.findall` and `search.confirm`, and
  `docs/ux/elements/{static,pending}.json` were regenerated (`--write`, `--pending`, `--check`: 346 sites, ok).
  Attributes only, nothing to simplify. Full `mise run fe:check` exit 0 (234 test files passed).
