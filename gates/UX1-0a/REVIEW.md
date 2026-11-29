# UX1-0a - blind pre-freeze review

Review of the step plan `docs/plans/2026-11-29-ux10-harness.md` and the draft `gates/UX1-0a.toml`, 2026-11-29,
verdict « freeze after fixes ». Each finding, then what changed; the changed criteria were rerun once (witnesses,
round 3).

## Majors

1. **findings.json could grow.** → H-12 and `structure`: one entry per `{check, el}` with `runs` (run → measured
   value; a run names its engine). Applied with a correction: « exactly the three status-bar entries » held only for
   the step-1 measures. Measured again with majors 4 and 5 applied (witnesses round 3), the shell also has three header
   texts under 4.5:1 at 640 px and a focus ring under 3:1 on every Tab stop, so at UX1-0a the list holds exactly: H-8
   `status.problems`, `status.words`, `status.zoom` (→ UX1-1); H-7 `header.status`, `header.title`, `header.subtitle`,
   640 px runs only (→ UX1-1); H-10 the Tab stops, at most 31, `cause = "--focus-ring"` (→ FOC1). The ring is one
   token (`tokens.css:72`, against spec §2.2) and fails WCAG 1.4.11: the integrator filed it under block FOC1, a
   one-line fix to `2px solid var(--accent)` right after UX1-0a, which removes the finding. Once a merge-base copy exists, a `{check, el, run}` absent
   from it fails, and a value lower than the merge-base's fails (every UX1-0a measure is worse when lower).
2. **« pending.json only shrinks » was not checked.** → H-2 and `structure`: its counts equal static.json's unmarked
   sites, and against `git show <merge-base>:docs/ux/elements/pending.json` a new file or a higher count fails.
3. **BarButton and MenuButton do not spread rest props.** True (step 1 read `CommandButton` only). → `BarButton`
   sets `` data-el={`format.${command.id}`} `` on its `CommandButton` itself, an attribute-only change. `MenuButton`:
   applied differently from the review's wording, with the reason: its only names (`name`, `label`) are translated
   texts, so a `data-el` built from them would change under PL-1 (UX1-0b) and at every live language switch, and the
   element would lose its record. It takes `...rest` with the `data-*` index type and spreads it on its button, as
   `CommandButton` does; a named edit of three anchors, checked exactly by `structure`; its eleven callers then pass
   `data-el` as an attribute. H-1 lists `CommandButton` and `MenuButton` as forwarding, not `BarButton`. Dry-run on a
   prototype (`BarButton`, `MenuButton`, `LocationMenu`, `HeaderBar`): no H-3 problem; red on one extra attribute in
   `MenuButton`; Biome and svelte-check on the prototype in witnesses round 3.
4. **The box-shadow ring and its colour.** → H-10: a `box-shadow` ring is parsed for its spread (≥ 2 px); the ring
   colour keeps its alpha (`--focus-ring` is `2px solid color-mix(in srgb, var(--accent-bg) 75%, transparent)`,
   computed as `color(srgb … / 0.75)`) and is composited over the unfocused pixels where it is drawn before the 3:1
   test; `outline-style: auto` is measured on pixels (focused against unfocused, a 2 px perimeter changed by 3:1).
   Seed S15 (a 1 px spread, and a 2 px ring at 0.3 alpha); mutant UA15 (the ring's alpha ignored); Vitest title
   `UX1-0a H-10 a box-shadow ring is read for its spread and composited colour, outline auto on pixels`. The ring of
   today's shell measured by the probe (witnesses round 3).
5. **H-7 was circular** (contrast from the same computed styles it judges). → H-7 is measured on pixels: one
   screenshot per run with every chrome text made transparent, then per text node the computed colour (alpha times
   every ancestor's opacity) composited over each pixel of its box, and the minimum ratio kept; a box the screenshot
   cannot cover is « unmeasured », a finding. Disabled controls are exempt from 1.4.3 and 1.4.11 (inactive
   components), measured and never a finding. Seeds S14 (alpha), S16 (gradient: the minimum, not the average), S17
   (disabled exempt, enabled not); mutant UA14 (alpha and opacity ignored); Vitest title `UX1-0a H-7 the minimum over
   the pixels behind the text, alpha and ancestor opacity composited, disabled exempt`. Measured on today's shell
   (witnesses round 3).
6. **A literal data-el never seen at run time went unnoticed.** → H-5 and `structure`: every literal shell `data-el`
   of static.json is a key of runtime.json or is listed in `surfaces.toml` `[not_visual]` with a reason.
7. **Measures on an unsettled page.** → new rule H-15: `reducedMotion: "reduce"`, `document.fonts.ready`, every
   finite animation of `document.getAnimations()` finished (5 s at most, else the run fails naming it); infinite ones
   (a caret, a spinner) are named and never awaited. Found while doing it: the probe hung on `animation.finished` of
   an infinite animation, so « wait until all have finished » is limited to finite ones.

## Minors

- **H-3 scope.** → untracked files included; any change under `frontend/src` outside `.svelte` attribute additions,
  MenuButton's named edit and `frontend/src/ux/**` fails; `frontend/package.json` checked as the exact `check:elements`
  edit (its script path spelt in parts: gate-guard's self-test). Each red case dry-run (witnesses round 3).
- **H-9.** → `aria-hidden` subtrees, `<kbd>` text and punctuation dropped before the label-in-name comparison; the
  name is « Playwright's injected script, the same in Chromium and WebKit, not the engine's accessibility tree ».
- **H-8.** → « inline link » and « a dialog » defined; WCAG 2.5.8's spacing exception is deliberately not adopted
  (A-7 is stricter).
- **Alpha seed and mutant.** → S14 and UA14 (major 5).
- **H-10 overlays and composites.** → in a state with an overlay open, it is still open after the Tab walk; each
  composite is walked once with its arrow keys. Seeds S18 and S19. E2E seeds are now S1..S19 in `e2e`.
- **Docs check scope.** → rules 11..54 are looked for inside the « Chaque élément » section only (rules 1..10 above it
  share the numbering style); dry-run on a pasted copy (witnesses round 3).
- **UA12 wording.** → plan and gate both say « LocationBar's data-el removed (the command buttons of the header and
  of every bar it draws) ».
- **Slices of W65's G2/G3 and of EL-1's runtime half.** → plan §1: EL-1's runtime half is UX1-0a (H-5, H-6); G2 and
  G3's measuring half is UX1-0c, with EL-13 and EL-14.
- **WebKit cap.** → timed once (witnesses round 3) and the cap set from it.

The deadline stays within 45 minutes (header of the gate; G-1 recomputed).
