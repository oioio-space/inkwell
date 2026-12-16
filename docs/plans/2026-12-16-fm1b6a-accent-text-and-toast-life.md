# FM1b-6a — accent text that can be read, and one toast lifetime that waits for the person

Block FM1b-6a, standard tier, frontend only. It closes UX-FM1b5-1 (major) and UX-FM1b5-3 (minor) of
`docs/ux/walkthrough-2026-12-16-fm1b5.md`. UX-FM1b5-2 (« Pas sur cet appareil » until a reload) needs a notice from Go
and goes to FM1b-6b. Gate: `gates/FM1b-6a.toml`.

## 1. Root causes (each proved on main c3f3648)

**UX-FM1b5-1, accent text.** The « Actuelle » tag is styled `color: var(--accent-fg, var(--fg))`
(`frontend/src/ui/history/BlobVersions.svelte:149`). The tag sits on the drawer's plain surface. `--accent-fg` is
`#ffffff` (`src/theme/tokens.css`), so the tag is white on `rgb(235 235 237)`, about 1.2:1 (axe `color-contrast`,
serious).

This is one instance of a token misuse. In Adwaita, `accent_fg_color` is the text colour *on* an accent fill
(`accent_bg_color`, `suggested` buttons). Accent-coloured text on a plain surface is `accent_color`, which is
`--accent` here (libadwaita, « Named colors »: "accent_color … for text and icons on the window background";
`accent_fg_color` "for text on accent_bg_color").

A sweep of the whole frontend finds four uses of `--accent-fg`:
- two are right: `theme/adwaita.css .sug` and `BannerHost .suggested`, both on `--suggested-bg`;
- `BlobVersions .tag` is the defect above;
- `SearchPanel .btn.suggested` (`frontend/src/ui/search/SearchPanel.svelte:604-606`) is a second defect: white on
  `var(--accent)`. In dark mode `--accent` is `#81d0ff`, so the contrast is about 1.7:1.

**UX-FM1b5-3, toast lifetime.** No toast in the app pauses on hover or focus, and each owner picks its own duration.

| Owner | Duration | Timer |
|---|---|---|
| `ui/notice.svelte.ts` | 7 s | `setTimeout` |
| `workspace/files.svelte.ts` blob toast | 7 s (`TOAST_MS`) | `#timed` |
| `workspace/files.svelte.ts` « Annuler » | 10 s (`UNDO_MS`) | `#timed` |
| `ui/ExternalChangeToast.svelte` | 12 s | `setTimeout` |
| `ui/sheet/Sheet.svelte` notice | 9 s | `setTimeout` |

The design spec (§ Toasts, « Durées »; A-13) says: 5 s, or 10 s with an action, and the timer pauses on hover and on
focus. So the spec rule has no single home in the code, and `Toast.svelte` knows nothing of time.

## 2. Design

**Accent text.**
- `BlobVersions .tag` becomes `color: var(--accent)` (#0461be light, about 5.2:1 on the drawer; #81d0ff dark).
- `SearchPanel .btn.suggested` becomes `background: var(--suggested-bg)`, the token every other suggested button uses.
- A static test holds the rule for the class: in every `.svelte` and `.css` file under `frontend/src`, a CSS rule that
  sets `color: var(--accent-fg…)` also sets `background: var(--suggested-bg)` (or `background-color`).
- The comment of `--accent-bg` in `src/theme/tokens.css` calls it "the text colour of an accent on a plain surface",
  the very confusion behind the defect. It is corrected: `--accent` is text on a plain surface, and `--accent-fg` is
  text on an accent fill.

**One toast lifetime, as AdwToast keeps it.** libadwaita's `adw-toast-widget.c` keeps an inhibit count:
- hover, press and focus-within each call `inhibit_hide`, and the first one removes the timeout;
- `uninhibit_hide` back to zero calls `start_timeout`, which starts the **full** timeout again, not the time left;
- the default timeout is 5 s ("Toasts cannot disappear while being hovered, pressed (on touchscreen), or have keyboard
  focus inside them", `property.Toast.timeout`).

We keep these semantics exactly. A new module, `frontend/src/ui/toastLife.ts`, holds:
- `toastMs(action: boolean)`: 5 000 or 10 000, the one place the spec's durations live;
- `toastLife(ms, onExpire, later?)`, which returns `{ hold(), release(), end() }`:
  - `hold` increments the count and, on the first hold, cancels the timer;
  - `release` decrements the count and, back to zero, starts `ms` again; at zero already it does nothing;
  - `end` cancels for good, and any later `hold` or `release` does nothing;
  - `later` is the injectable clock the files store already uses.

`Toast.svelte` gains an optional `life` prop. Like libadwaita's motion and focus controllers, which fire once for
the whole widget, it keeps two booleans:
- `hovered` comes from `pointerenter` / `pointerleave`;
- `focused` is set on a `focusin` from outside the toast and cleared on a `focusout` to outside it (its
  `relatedTarget`). Focus moving from one of its buttons to another changes nothing.

The toast holds its life once, when `hovered || focused` becomes true, and releases it when that becomes false.

When `life` changes under a mounted toast, the toast releases the old life if it held it and holds the new one if
still hovered or focused. This happens when the notice queue puts the next notice up, when `ReplacedToast` goes from
the offer to the blob toast, and when a toast replaces another. Unmounting releases what it holds.

Each owner `end`s the previous life when it replaces or hides its toast, so a stale life never expires anything.
`notice`'s expiry, like the files store's `this.#toast?.toast === toast`, acts only if its life is still the current
one.

Every owner builds its timer with `toastLife(toastMs(hasAction), …)` and passes it to the `Toast` it renders:

| Owner | Action | Duration | `life` it passes |
|---|---|---|---|
| `notice` | none | 5 s | `notice.life` (`STAYS` stays an explicit `ms`) |
| files store, blob toast `replacedBy` / `replacedMany` | « Versions précédentes » / « Voir l'activité » | 10 s | `files.toastLife` |
| files store, blob toast `gone` | none | 5 s | `files.toastLife` |
| files store, « Annuler » offer | yes | 10 s | `files.toastLife` while the offer shows |
| `ExternalChangeToast` | « Voir » when ranges exist | 10 s with ranges, else 5 s | its own (`$state`, built in its effect per notice) |
| Sheet notice | per `n.action` | 10 s with an action, else 5 s | `SheetController.noticeLife`, built by its `notice` setter (the effect in `Sheet.svelte` goes) |

The files store's two lifetimes reach the page through one getter. `FileDocs.toastLife` returns the life of what
`ReplacedToast` shows: the « Annuler » offer while `replaced` holds, else the blob toast. The workspace mirrors it as
`workspace.toastLife` next to `replaced` and `blobToast`.

Pausing the toast therefore pauses the « Annuler » offer it shows. That is TO-1's intent: the action stays while the
person is on it.

## 3. Proof (rule 16: cheapest layer that keeps the class)

Vitest. Each test's title starts with its id.
- **FM1b6a-1** `toastLife`: expiry after `ms`; a hold stops expiry, past `ms`; release restarts the full `ms`; two holds
  need two releases; a release with nothing held does nothing; `end` stops expiry, and a later hold or release does
  nothing.
- **FM1b6a-2** `toastMs(false) === 5000` and `toastMs(true) === 10000`.
- **FM1b6a-3** `Toast.svelte` mounted with a life:
  - pointerenter holds it past its `ms` and pointerleave lets it expire after `ms`;
  - focus on its button holds it, and focus moving out lets it expire;
  - focus moving from one button to the other keeps it past `ms`, and focus then leaving lets it expire after `ms`
    (counted once, held across the move);
  - its `life` swapped while hovered: the old one is released (it expires on its own clock unless ended), the new one
    held; once the pointer leaves, the new one expires after its `ms`;
  - unmounting while hovered releases the hold.
- **FM1b6a-4** owners:
  - `notice.show` hides at 5 s, not before;
  - a notice held and closed with a queued one behind it: once released, the queued notice lives its full 5 s;
  - the files store's `replacedBy` toast lives 10 s, `gone` 5 s, and its « Annuler » offer 10 s;
  - `ExternalChangeToast` mounted: 10 s with ranges, 5 s without;
  - `SheetController.notice`: 10 s with an action, 5 s without;
  - each owner, held through its life, survives past its `ms`.
- **FM1b6a-5** static, the class rule:
  - every `<Toast` in `frontend/src` passes `life=` (or the `{life}` shorthand);
  - in the owners (`notice.svelte.ts`, `files.svelte.ts`, `ExternalChangeToast.svelte`, `Sheet.svelte`,
    `sheet.svelte.ts`) no `TOAST_MS`, `UNDO_MS` or `SHOW_MS`;
  - no duration literal (5, 7, 9, 10 or 12 thousand, with or without `_`):
    - anywhere in the first four;
    - in `sheet.svelte.ts`, on any line naming `ms` or `notice` (its `MAX_WIDTH = 5000` is a width);
  - no `setTimeout` in `notice.svelte.ts` and `ExternalChangeToast.svelte`;
  - each owner calls `toastMs(`;
  - every `--accent-fg` text rule sits on `--suggested-bg`.
- **FM1b6a-6** e2e (Chromium, the FM1b rig): « Versions précédentes » on `logo.png` passes axe `color-contrast` on
  `[data-testid="history-drawer"]` in the light theme and in the dark one (UX-FM1b5-1).
- **FM1b6a-7** e2e (Chromium, the FM1b rig): Alice's « logo.png mis à jour pour tout le monde » toast, with
  « Annuler », hovered for 12 s, is still there; once the pointer leaves, it is still there at 8 s and gone by 11 s
  (UX-FM1b5-3).

**Mutants** (a catalogue, each run against Vitest `-t FM1b6a-`):
- `holdnoop`: hold does not cancel → FM1b6a-1;
- `resumeleft`: release does not restart → FM1b6a-1;
- `onecount`: hold is not counted → FM1b6a-1;
- `actionms`: `toastMs` drops the action → FM1b6a-2;
- `noenter`: Toast ignores pointerenter → FM1b6a-3;
- `nofocus`: Toast ignores focusin → FM1b6a-3;
- `focusall`: Toast releases on every focusout, even one staying inside → FM1b6a-3;
- `undo5`: the undo offer lives as a toast without action → FM1b6a-4.

Existing tests that encode an old duration (`ui/notice.test.ts`, 7 000) move to the spec's value. The value comes from
the spec; the test is not weakened.

Every e2e test must pass; none may be skipped. The run also replays `openWith.spec.ts` and `project-change.spec.ts`. Both wait for toasts to go or count them, and
a pointer left on a toast now keeps it.

## 4. Out of scope

- UX-FM1b5-2 → FM1b-6b.
- UX-FM1b5-4 (a second toast replaces the first one after 100 ms: a queue for the files store's toasts) → FM1c, as
  the walkthrough routed it.
- A touchscreen press (AdwToast's third inhibitor) is not separate here: a press brings focus to the button pressed, so
  the focus hold covers it.

## Sources

- libadwaita, `src/adw-toast-widget.c` (`inhibit_hide`, `uninhibit_hide`, `start_timeout`), read via the GitHub mirror
  GNOME/libadwaita, 2026-12-16.
- libadwaita docs, `property.Toast.timeout` (default 5 s; hover, press and focus pause it).
- libadwaita docs, « Named colors » / CSS variables (`accent_color` vs `accent_fg_color`).
- WCAG 2.2 SC 1.4.3 (4.5:1 for text under 18.66 px bold).
