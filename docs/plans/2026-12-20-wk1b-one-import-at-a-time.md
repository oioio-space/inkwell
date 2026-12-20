# WK1b — one application import at a time on WebKitGTK 2.52 (2026-12-20)

Standard tier: a product defect, the window stays empty on the R1 target engine (Ubuntu 24.04, WebKitGTK 2.52.6).
No peer bytes, no protocol rule. Follows WK1 (`docs/plans/2026-12-12-wk1-webkit-tla.md`), whose guard was incomplete.

## Defect and evidence

The `desktop-walk` job of candidate run 50599175407 (block FM1b-4j2b) failed on `TestWC1NativeRecovery/FullDiskRetry`:
the reopened app never sent `page-ready` within 20 s. The asset server log of that app stops after the 47 files of
`App`'s static graph; a passing app goes on to load 59 to 69.

- **Reproduced on the CI engine.** The walk ran in the pinned CI image, which has WebKitGTK 2.52.6, through
  `scripts/wc1-ci-image.sh` (new in this block). On the FM1b-4j2b tree, 22 of 28 cases failed in two walks.
- **Clean controls.** On `main` 81e0d057, 14 of 14 passed in the same image. On the host (WebKitGTK 2.54.3), the
  FM1b-4j2b tree passed 3 walks of 14 out of 14.
- **The page error.** A scratch build reported `unhandledrejection` to the asset server: `module code@…/setup-*.js`.
  At that offset, `remoteCursors.ts` reads `PERSON_COLORS` at module top level through an import of the
  `workspace.svelte` chunk, and the binding was not yet initialised. So the editor's `setup` chunk ran before a
  module it imports had finished evaluating.
- **The trigger.** In the same scratch build, starting `preloadStartup()` only after the root import had resolved made
  the walk pass 14 of 14 in the CI image.

## Root cause

[WebKit bug 242740](https://bugs.webkit.org/show_bug.cgi?id=242740), « ReferenceError when multiple modules are
simultaneously importing a module containing a top-level await », is fixed in WebKitGTK 2.54 by the new module loader
([write-up](https://webkit.org/?p=18227)). Under 2.52, two `import()` graphs evaluated at the same time can run a module
before a dependency that is still evaluating, whenever the graph holds an asynchronous module. Automerge's wasm
initialisation is one, and every chunk that imports it inherits the asynchronous evaluation.

WK1 settled Automerge's `await` before the concurrent imports started and judged that enough: « once it is done no
`import()` of the application graph meets a pending module ». FM1b-4j2b disproves it. Its new shared chunk moved
`remoteCursors` into `setup`, which `preloadStartup()` imports while the root import evaluates `workspace.svelte`, and
the window stayed empty with Automerge settled. WK1 itself had noted that « the race is in the engine whatever the
layout ». The guard has to remove the concurrency itself, not one pending module of it.

## Fix

**Rule W-1.** At most one `import()` of the application graph is evaluating at any time; the module graph is never
reached by two concurrent imports.

- `extensions/loader.ts` gains `oneAtATime(load)`, a promise chain through which every entry import goes: the startup
  preloads and the registry's on-demand loads. A failed import does not block the next one.
- `main.ts` starts the root import (with its catalog, which imports nothing) and calls `preloadStartup()` only once the
  root module has resolved, then mounts.
- The palette and shortcuts dialogs load through `oneAtATime` too. The wrap sits in their `loaders` map
  (`palette: () => oneAtATime(() => import("./Palette.svelte"))`). So does App's measurement-build import of
  `editor/setup`, because `setup` is the very chunk that raced.
- The chain holds only the `import()` promise, never what follows it (an entry's activation, a grammar build,
  `languageSupport`). A module evaluates without waiting on the chain: the only top-level awaits are in `main.ts` and
  `restart/main.ts`. A queued load therefore never waits on a load queued after it, and the chain cannot deadlock.
- `oneAtATime` is the default instance of a small factory (`importChain()`). The tests use fresh chains and pass them
  to `preloadStartup` and `globLoader`, so no test shares the app's chain.
- The i18n catalogs (`i18n/index.ts`, lazy `import.meta.glob`) load alongside the root on purpose. Each is a leaf
  module (`export default JSON.parse(…)`, no import), so it shares no module with any other graph. The `structure`
  criterion allows no other lazy glob.
- The measurement-build imports (`perf/nativeEarly`, `perf/typingCheck`, `perf/native`) go through `oneAtATime` too;
  only `mutant.ts` and tests are out of scope.

**Sources for the fix.** Chrome's guide to conditional async dependencies names the affected engines (Safari 15 to
26.6, the old JSC module loader) and recommends chaining the `import()` calls, so that the next one starts only after
the previous has finished
([guide](https://developer.chrome.com/docs/modern-web-guidance/guides/performance/conditional-async-dependencies)).
W-1 applies that chain to every import of the application graph, not to one pair of them.

**Cost.** The startup preloads start after `App`'s graph instead of alongside it, and run one after the other. They are
hints whose chunks `App` needs only once a file opens. An on-demand load asked during start-up (a dialog, a viewer) waits
behind at most the preloads already queued; PERF-START does not measure that case. PERF-START, paired against the merge-base, checks start-up.

Alternatives set aside:

- **Automerge's `/slim` entry with an explicit `initializeWasm`**, which removes the asynchronous module from the graph.
  automerge-repo 2.5.6 imports both `@automerge/automerge` and `/slim`, so a full removal needs aliases across the
  dependency and a change to every importer: wider than the defect, and a build-config risk (FM1b-1).
- **`manualChunks` that keep `remoteCursors` out of `setup`**: WK1 already set this kind of fix aside, because it
  hides the race for one layout.
- **`inlineDynamicImports`**, suggested in the bug thread: one bundle has no concurrent imports, but it loses every
  lazy chunk, and with them the start-up budget.
- **Dropping the preloads**: it gives up the faster first open that EX0b1 measured.

## Merge with FM1b-4j2b

WK1b is branched on FM1b-4j2b, whose tree triggers the race. Both frozen gates run on the same final tree, FM1b-4j2b's
commits followed by WK1b's, and share one candidate run on a branch `candidate/fm1b4j2b-<N>`. That run satisfies
FM1b-4j2b's `github` criterion: the branch, a frontend equal to the gated tree, UX-L2-4 passing first time under
WebKit. It also satisfies this gate's `github` criterion: every job of attempt 1 green, `desktop-walk` included. No
frozen check is removed, and the two blocks fast-forward into `main` together.

## Proof (`gates/WK1b.toml`)

| Criterion | Why |
| --- | --- |
| `walk252` | The native walk in the CI image (WebKitGTK 2.52.6), twice. It is red on the FM1b-4j2b tree before the fix (`gates/WK1b/FREEZE.md`) and must pass every case after it. |
| `vitest` | Named tests of W-1 on `oneAtATime`, the preloads and the registry's loader. |
| `code-mutants` | The four frozen mutants of W-1 (`mchain`, `mfail`, `mpreload`, `mglob`) each fail their test; preload-before-root is proven by `structure` and `walk252`. |
| `structure` | `main.ts` preloads after the root import, and no `import()` outside the allowed places bypasses `oneAtATime`. |
| `perf-start` | Start-up is no slower, paired against the merge-base. |
| `types`, `inventory`, `github`, `simplify-report` | The usual checks; `github` requires a first-try green candidate run, `desktop-walk` included. |
