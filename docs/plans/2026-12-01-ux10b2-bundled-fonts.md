# UX1-0b2 — the interface carries its fonts, and the header never overlaps (standard tier)

**Defect.** GitHub run 46372247338 (UX1-0b candidate, `ci-e2e`, WebKit on the `gh-ubuntu26` runner): UX1-0b-E1 found
11 facts the recording platform (the local Playwright container) never shows, in the pseudo-locale runs (en-XA, en-XS,
ar-XB): `header.title`, `header.subtitle` and `header/end.app.share` overlap `header.status` (H-20, 5.86 px), H-7
`header.status` unmeasured (covered), H-10 `insert.menu` ring area, H-24 four `insert.*.row` wrapping at 1.25 × their
font size. FOC1s judges a new fact off the recording platform as a failure, rightly.

**Root cause.** `--font-ui: "Adwaita Sans", "Inter", system-ui, sans-serif` (`frontend/src/theme/tokens.css:111`)
names fonts that neither test platform has: the Playwright container (`mcr.microsoft.com/playwright:v1.64.1-noble`)
and the runner (`playwright install --with-deps`) get only Playwright's packages (Liberation, FreeFont, IPA Gothic,
WenQuanYi, TLWG Loma, Unifont, Noto Color Emoji), so each falls to its own `sans-serif`, with a different WebKit build
and font stack. The product has the same defect: stock Ubuntu 24.04 has neither Adwaita Sans nor Inter and shows Ubuntu
Sans; Ubuntu 26.04 ships Adwaita Sans only in universe; Fedora has it. The decided look (Adwaita, `tokens.css` puts
Adwaita Sans first) is therefore real only on some distributions, and the layout varies with each fallback — which the
pseudo-locale's longer strings made visible as overlaps in the header, a product defect in its own right: a title must
truncate, whatever the font.

**Rule.**
1. **The interface carries its fonts.** Adwaita Sans (400, 600, 700, 800, 400 italic: the weights the styles use) and
   Adwaita Mono (400, 700) as woff2, from Fontsource 5.3.0 (upstream adwaita-fonts 49.0, OFL-1.1 without reserved
   names; [Fontsource][fs], [upstream][up]), committed in `frontend/src/theme/fonts/` with upstream's OFL text and a
   manifest of their SHA-256, as `internal/typst/fonts/` carries Inter; declared by `@font-face` with
   `font-display: block` (local files load at once, no fallback is ever laid out first). Every character the
   catalogs and the pseudo-locales write is in the fonts (checked with fontconfig's character sets); the pseudo-locale
   markers become ⁅ ⁆ (U+2045/2046), which the font has, instead of ⟦ ⟧, which it lacks and which fell back to each
   platform's own font. The CSP already allows `font-src 'self'` (`frontend/index.html:11`).
2. **Their licence travels with every copy** (OFL-1.1 §2): the tarball, the deb (`/usr/share/doc/inkwell/`) and the
   rpm (`/usr/share/licenses/inkwell/`) carry `fonts-OFL-Adwaita.txt`, and `fonts-OFL-Inter.txt` for Typst's Inter,
   which was missing there too.
3. **The header never overlaps.** The button groups never shrink below their content
   (`minmax(max-content, 1fr)`), the title column takes what is left (`minmax(0, max-content)`), and the title and
   subtitle end in an ellipsis with their full text as a tooltip (H-17 accepts a cut user text that has one).
4. **One re-baseline, decided by the user (2026-12-01).** A shipped font moves nearly every measure at once: on
   Chromium the harness finds 13 new defects (60 facts: the start panel overflowing at 640 px in every locale, focus
   rings partly hidden, a target too small) and a few values lower by 1–4 px. `findings.json` is re-recorded once on
   the recording platforms; each new defect is filed by hand under the UX1 block that will fix it (`filed`, as the
   shrink-only rule already allows); the values that got lower are accepted for that content only, which
   `docs/ux/elements/rebaselines.toml` names by its SHA-256 with the reason and this plan; `scripts/inventory.py`
   check 8 does not judge « got worse » for a listed content, and judges the next change again.

**Proof (gate `gates/UX1-0b2.toml`).** The seven files match the manifest, beside upstream's OFL text; Vitest V1–V3
(each file one `@font-face`, each `@font-face` a file, the stacks start with the two families); Python, the fonts cover
every catalog and the pseudo-locales, ⟦ ⟧ gone; the re-baseline's unit test; e2e F1 (each bundled face « loaded »
without any `load()` or `check()` call, so by layout; in Chromium the header title and an editor line drawn with a
custom font, CDP `CSS.getPlatformFontsForNode`) and H1 (no header overlap at 640 px with long texts, ellipsis and
tooltip); UX1-0a-E1/E2, UX1-0b-E1–E3 and the harness's T-tests, first attempt, under Chromium and under WebKit in the
container; `findings.json` judged by check 8 against UX1-0b (new facts filed, lower values only for the listed
content); the packaging lists the licences; a GitHub candidate run of UX1-0b + UX1-0b2 green; lints, `test:py`,
inventory.

**Alternatives set aside.** Recording facts per platform only (freezes the cross-distribution inconsistency and hides
the header overlap). Installing Adwaita fonts on the test platforms only (the product would still differ by distro).
Following the user's system UI font (`system-ui` first): the decided design puts Adwaita Sans first, and the layout
must hold either way (rule 2); a setting for it belongs to the accessibility work of UX1-E if asked. Bundling Noto for
the real scripts (size).

[fs]: https://fontsource.org/fonts/adwaita-sans
[up]: https://gitlab.gnome.org/GNOME/adwaita-fonts
