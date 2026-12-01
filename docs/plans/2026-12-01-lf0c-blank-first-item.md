# LF0c — a list item that starts blank keeps its content whatever the parse (standard tier)

**Defect.** The test « LF0 Markdown fixed parser equals the original on random edits »
(`frontend/src/editor/highlight.equivalence.test.ts`, block LF0a2) failed, deterministically, once E2E3b added French
text to §9.4 of `docs/protocol/spec.md`, one of its corpus files: `docs/protocol/spec.md seed 4 direct #5: spans
#4598: 110002-110004:ͼ14 ͼ1j | 109999-110001:ͼ1j`. The new text only supplies the context; the defect is the parser's.

**Cause (proven on a minimal case).** After a full parse of a list whose item starts with an empty first line, then a
paragraph, a blank line and an indented continuation (core: ``1. ␠\n   |\n\n   e\n8.``), an edit near it reparses
incrementally into `OrderedList(Item(Mark), Item(Mark,P), Item(Mark,P,P), Item(Mark))`, while a fresh parse gives
`OrderedList(Item(Mark), Item(Mark,P), Item(Mark,P))` and a top-level `Paragraph`. `@lezer/markdown` 1.8.1
(`dist/index.js:269`, `DefaultSkipMarkup[Type.ListItem]`) decides whether a blank-first item is still empty with
`bl.blankFirstLine && bl.children.length == 1`: in a fresh parse the item's paragraph is still a pending leaf block,
not in `children`, so the item looks empty and is closed at the blank line; in an incremental parse the paragraph is a
reused node already in `children`, so the item continues. The verdict depends on reuse. CommonMark
([list items](https://spec.commonmark.org/0.31.2/#list-items), rule 3, example 278) lets an item start with one
blank line; its content indent is the marker's width, so `   e` after the blank line belongs to the item and `8.` is
a new item: the incremental tree is right, the fresh parse is wrong.

**Rule.** A blank-first list item is empty only until its first non-blank content line passes the indent check;
from then on it is an ordinary item, whatever the parse. In the project's patch of `@lezer/markdown` 1.8.1
(`frontend/patches/@lezer__markdown@1.8.1.patch`, both `dist/index.cjs` and `dist/index.js`): the check reads the
item's state (`bl.blankFirstLine`, cleared on the first non-blank content line) instead of counting children. A second
blank line right after the marker still ends the item (`1. \n\n   a` is unchanged, CommonMark example 280).

**Proof (gate `gates/LF0c.toml`).** Revised after a blind review (7 points, `gates/LF0c/REVIEW.md`).
- Vitest, named (`frontend/src/editor/lf0c.test.ts`): the minimal case's incremental and fresh trees both equal the
  expected `OrderedList(Item(Mark), Item(Mark,P), Item(Mark,P,P), Item(Mark))`; every list example of CommonMark 0.31.2
  §5.2–§5.3 (vendored from its `spec.json` with its SHA-256 in `frontend/src/editor/testdata/commonmark-lists.json`)
  parses to the same tree fresh and incrementally after edits at each line start.
- The patch itself: the committed patch applied (`patch -p1`) to the package from `npm pack @lezer/markdown@1.8.1`
  (its integrity checked against the lockfile) gives `dist/index.js` and `dist/index.cjs` byte-equal to the installed
  ones; the same minimal case against the unpatched package still differs (the fixture catches the defect) — a network
  failure there is a tooling failure, not the red the gate wants.
- `frontend/pnpm-lock.yaml` updated with the patch's new hash; `pnpm install --frozen-lockfile` accepts it.
- The whole highlighting equivalence suite green; Biome, lints. The corpus with E2E3b's §9.4 text is proven by E2E3b's
  own run, which comes after. The library's own tests are not in its npm package (a gap, written in SIMPLIFY.md).

**Upstream.** The same defect is in `@lezer/markdown` upstream; reporting it (an issue, or a PR) is public and the
user's call, as for the Typst highlighter's upstream texts (→ LF1).
