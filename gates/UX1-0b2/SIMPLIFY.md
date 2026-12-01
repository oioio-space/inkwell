# Diff: working tree of the UX1-0b2 worktree (on `6ab6430`, the gate's freeze over UX1-0b's `05f25f6`)

Reviewer: Opus 5.5 (block session), `/simplify` checklist (reuse, simplification, efficiency, altitude) on the fonts
(`frontend/src/theme/fonts/`, `fonts.css`, `fonts.test.ts`, `tokens.css`, both entry points), the header
(`HeaderBar.svelte`), the markers (`frontend/src/ux/pseudo.ts`, `i18n.ts`, `frontend/e2e/ux/collect.ts`, tests), the
re-baseline (`frontend/src/ux/checks.ts` `shrinkList`, `frontend/e2e/ux/elements.spec.ts`, `scripts/inventory.py`
check 8, `docs/ux/elements/rebaselines.toml`), `scripts/ux_fonts_test.py`, `frontend/e2e/fonts.spec.ts`,
`.goreleaser.yaml`, `mise.toml`, `.env.reference`. Standard tier. Plan and gate reviewed blind by Opus before the freeze
(3 blockers, 4 majors, 4 minors; all applied but the About dialog credit, set aside below).

## Applied

- Reuse: the fonts follow Inter's precedent (`internal/typst/fonts/`: files and licence committed, no runtime
  download, no npm dependency); one `@font-face` per weight the styles use, nothing more.
- Reuse: the re-baseline is a mode of the existing update (`shrinkList`'s `rebaseline`) and a content-hash exemption in
  check 8, the pattern of `gates/guard-overrides.json`; new facts still go through the existing hand filing.
- Simplification: the header's fix is the grid's track sizing (`minmax(max-content, 1fr) minmax(0, max-content)
  minmax(max-content, 1fr)`) plus an ellipsis, no measuring script.
- The pseudo-locale markers moved to ⁅ ⁆ through the existing constants; a Python test pins that every catalog and
  pseudo-locale character is in the bundled fonts, so a future marker or language cannot silently fall back.
- Licences: the tarball, deb and rpm carry the OFL texts of Adwaita and of Typst's Inter (Inter's was missing).

## Set aside

- A font credit in the About dialog: OFL-1.1 §2 is met by the licence texts in every distributed copy; an About line
  needs new catalog messages and belongs with the About surface's own pass in UX1-D.
- Bundling Noto for the real-script locales (CJK alone is several MB per weight): their facts stay judged per
  platform by FOC1s's rule.
- `font-display: swap`: with local files `block` never shows invisible text for long, and no fallback is laid out
  first (which `swap` would do, moving the measures).

## Verified

- Vitest V1–V3 and the ux suite (42 tests), Python font coverage and the re-baseline test, lint, `test:py`: green.
- Chromium: 49 of 49 (fonts, header, UX1-0a E1/E2/S, UX1-0b E1–E3/T), `docs/ux` unchanged by the run; WebKit in the
  container: 5 of 5 (F1, H1, UX1-0a-E1, UX1-0b-E1, UX1-0b-E3).
- Re-baseline: 60 Chromium and 59 WebKit facts filed by hand under 15 defects (UX1-1, the shell's surface step);
  check 8 and the gate's `findings` criterion green against UX1-0b.
- GitHub candidate run: `gates/UX1-0b2/GITHUB.md` and criterion `github`.
