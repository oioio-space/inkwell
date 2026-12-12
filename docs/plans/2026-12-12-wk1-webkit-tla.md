# WK1 — empty window on Ubuntu 24.04 (2026-12-12)

Standard tier: a product defect that blocks R1's first promise (the package works on Ubuntu 24.04 as installed). No
peer bytes, no protocol rule.

## Defect and evidence

On Ubuntu 24.04, with libwebkitgtk-6.0 2.52.6, the installed package opens an empty window. `pkg:test` fails on
« PKG-01 the screen is blank or unreadable (1 colours) ». The Svelte frontend never mounts and `#app` stays empty.
The console, read through WebKit's remote inspector, shows `Unhandled Promise Rejection: TypeError: The superclass is
not a constructor`.

- **Bisect, over 11 package builds:** the last good commit is `9863b0e`. The first bad one is `32cef66` (ED1,
  2026-12-04), which changed how the frontend is split into chunks.
- **Same frontend on a newer engine:** it mounts under WebKitGTK 2.54.3 (Fedora).
- **Evidence:** `~/inkwell-archive/2026-12-12/wk1/` holds the bisect logs, screenshots, the good and bad `dist`, and
  the console capture.

## Root cause

[WebKit bug 242740](https://bugs.webkit.org/show_bug.cgi?id=242740), « [JSC] ReferenceError when multiple modules
are simultaneously importing a module containing a top-level await ». It was fixed in April 2026, when the module
loader was rewritten to follow the specification ([write-up](https://webkit.org/?p=18227)), and the fix shipped in
WebKitGTK 2.54. Ubuntu 24.04 ships 2.52.6.

- **The module with the pending await:** `@automerge/automerge` 3.5.0 initialises its wasm with a top-level `await`
  (chunk `positions`). It is the only top-level await in the application's module graph.
- **The concurrent imports:** `main.ts` calls `preloadStartup()`, which fires `import()` of the drawer, grid, editor,
  card, image and markdown chunks. In the same tick it imports `App`. Both paths reach `positions`.
- **What fails:** on 2.52 the second importer runs a dependant of `positions` before its await settles. The `people`
  chunk's `class … extends` then meets an undefined superclass.
- **What ED1 changed (probable, not proven):** ED1's chunking put such a top-level `class extends` of a `positions`
  export into a chunk that both paths share. The race is in the engine whatever the layout, so the fix removes the concurrent imports instead of relying on chunks.
- **Not a module cycle:** a strongly-connected-component pass over the static chunk imports of both builds finds no
  cycle.
- **Reproduction:** a synthetic page reproduces it on 2.52.6 (« Cannot access 'P' before initialization »). In that
  page, `a.js` and `b.js` both import a class from `people.js`, which extends a class exported by `tla.js`, the
  module with the top-level await. The page passes when the first import is sequential, and passes on 2.54.3.

## Fix

Before any other application import starts, `main.ts` awaits `import("@automerge/automerge")`, then calls
`preloadStartup()`. Once the wasm has settled, no `import()` of the application graph meets a pending module.

- **The supported fix:** Chrome's guidance for conditional async dependencies recommends the same thing: settle the
  async dependency in one place before the code that needs it
  ([guide](https://developer.chrome.com/docs/modern-web-guidance/guides/performance/conditional-async-dependencies)).
- **Startup cost:** none on the critical path. `App` needs Automerge before it can mount, so the window could not
  show text earlier. Only the preloads start after the wasm instead of alongside it.

Alternatives set aside:

- **Automerge's `/slim` entry with an explicit `initializeWasm`:** it touches every Automerge importer, which is much
  wider than the defect.
- **`manualChunks` that keep `people` out of the shared chunk:** it hides the race for one class and leaves it open
  for the next.
- **Dropping the preload:** it gives up the faster first open that EX0b1 measured.

## Proof (`gates/WK1.toml`)

| Criterion | Why |
| --- | --- |
| `pkg01` | `pkg:build` then `pkg:test` on ubuntu:24.04, whose PKG-01 screenshot check fails on `main` (1 colour) and passes with the fix (826 colours). |
| `e2e` | Chromium start-up, save and shell specs: the boot order change keeps the app working. |
| `fe` | `fe:check` (Biome, svelte-check, Vitest). |
| `lint`, `pregate` | The usual cheap checks. |

The `pkg01` check is the test that fails before the fix and passes after it. CI5 puts `pkg:test` in CI so the R1
target engine is exercised on every change.

## Other entry points

`restart.html` (`src/restart/main.ts`) imports no Automerge and makes a single import. The public presentation window
(`isPublic`) never loads Automerge. Workers load Automerge after the window has mounted. None of them meets a pending
module through concurrent imports. The guard against a future top-level await checks the effect, not a proxy: PKG-01
fails on ubuntu:24.04 whatever module brings it, and CI5 runs `pkg:test` in CI. Review: `gates/WK1/REVIEW.md`.
