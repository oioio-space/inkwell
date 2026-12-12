# WK1 — /simplify of the block diff (2026-12-12)

Diff: `frontend/src/main.ts`, +10 −1 (the boot awaits `import("@automerge/automerge")` before `preloadStartup()`).
Reviewed by the integrating Opus session; the diff is one statement and its comment, so no review agents were
started.

- **Reuse:** no existing Automerge initialisation helper (`grep initializeWasm`, `import("@automerge/automerge")`:
  none outside this line). Nothing to call instead.
- **Simplification:** one `if (!isPublic)` block replaces the former one-line guard; the await and the preload share
  the condition, so no second branch was added.
- **Efficiency:** the root import (`App`) needs Automerge before it can mount, so the critical path does not grow;
  only the speculative preloads start after the wasm instead of alongside it. The `VITE_PERF_NATIVE` import above is
  awaited sequentially, so it never runs concurrently with these imports.
- **Altitude:** the defect is an engine bug (WebKit 242740) triggered by concurrent imports of a pending module; the
  change removes the concurrency at the single place that starts it, rather than steering chunk layout
  (`manualChunks`) or dropping the preload. The effect-level guard is `pkg01`, put in CI by CI5.

Applied: none beyond the review's comment line. Set aside: none.
