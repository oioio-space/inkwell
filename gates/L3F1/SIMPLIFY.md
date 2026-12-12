# L3F1 — /simplify

Diff: `frontend/e2e/ux/l3.spec.ts`, UX-L3-6 only.

- **Reuse:** the summaries are the app's own (`writing.comma`, `writing.font` in `fr.json`); `problems` and `panel`
  locators named once.
- **Simplification:** the loop over two sources became two explicit sequences: each waits for different counters and a
  different summary, and the frozen gate reads the values as literals (a wait must say what it waits for). The shared
  « summary only, no English » check is one local function.
- **Efficiency:** one wait per source on the panel's text replaces a wait that returned at once; no timeout changed.
- **Set aside:** Biome's two `useDomNodeTextContent` warnings (lines 111 and 140) predate the block and are outside
  its diff.
