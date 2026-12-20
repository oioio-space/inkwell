# WK1b /simplify

Reviewer: Claude Sonnet ×2 (reuse and simplification; efficiency and altitude), findings checked and applied by Claude
Opus

Scope: the WK1b code diff on c9adaaa5 (`extensions/loader.ts`, `loader.wk1b.test.ts`, `wk1b.mutants.toml`, `main.ts`,
`App.svelte`, `ui/command/dialogs.svelte.ts`).

## Applied

- [done] `preloadStartup`: the nested `if (typeof entry === "string") { … }` becomes `continue` plus two plain lines.
  The `mpreload` anchor stays exactly once.
- [done] `loader.wk1b.test.ts`: `importer()` returns `{ ...deferred, load }`, so call sites read `a.resolve(…)`.
- [done] The measurement-build imports (`perf/typingCheck`, `perf/native` in App.svelte, `perf/nativeEarly` in
  main.ts) go through `oneAtATime` too. W-1 now holds with no exception in the application, measurement builds
  included.
- [done] `extensions/index.ts`: the `activateStartup` comment said the entries load « from the page's start ». It now
  says they load once the root module has.

## Set aside

- [obsolete: a reuse search found no promise queue, mutex or `deferred()` helper in frontend/src, and
  `Promise.withResolvers` is out of the ES2023 target] a shared deferred helper for the test.
- [obsolete: the reviewer confirmed the catalog chunks are leaf modules with no import] chaining the i18n catalog
  import. It stays beside the root, as the plan says.
- [obsolete: the preloads must follow the root because they share its graph, and the chain's added latency is a few
  milliseconds on local Wails assets] a finer mechanism that serialises only evaluation and not the fetch.

## Verified

- [done] Altitude: one module-level chain, `oneAtATime`, covers Automerge's wasm, the roots, the registry
  (`globLoader`, which `warmCommands` reaches through `registry.loadCommand`), the dialogs and the preloads. Every
  other `import.meta.glob` is `eager: true`, except the i18n leaf catalogs.
- [done] Efficiency: `tail` holds a promise that resolves to `undefined` and keeps no module or scope alive.
- [done] After the changes: the four named tests pass; `structure` is ok; the four mutant anchors are each found once
  in loader.ts. `walk252` passed every one of the 12 subtests twice in the CI image (WebKitGTK 2.52.6), on the code
  before these cosmetic changes. The final gate reruns it on the final tree.
