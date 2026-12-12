# WK1 — review of the plan, gate and fix before the freeze (2026-12-12)

Free cross-family review (opencode free model, `scripts/opencode-free.sh`), one round, verdict CHANGES. Findings and what was done:

| # | Finding | Decision |
| --- | --- | --- |
| 1 | Root cause right and proven (bisect, synthetic page, bug 242740). | — |
| 2 | `restart.html` (`src/restart/main.ts`) has no such await. | Applied in the plan: restart imports no Automerge and makes one import, so it has no concurrent import of a pending module. The effect-level guard is `pkg01`, which CI5 runs on every change. |
| 3 | The public window opts out implicitly. | Applied: `main.ts`'s comment says the public window never loads Automerge. |
| 4 | `e2e` runs Chromium, not the target engine. | Agreed, by design: `e2e` proves the boot order keeps the app working; only `pkg01` exercises WebKitGTK 2.52. |
| 5 | No guard against a future top-level await. | Applied in the plan: the guard checks the effect, not a proxy. `pkg01` (PKG-01 on ubuntu:24.04) fails whatever module brings the next top-level await; CI5 puts it in CI. A text scan for top-level await in minified dependencies would be a weaker proxy. |
| 6 | No fast failing-first test. | Set aside: the synthetic page needs WebKitGTK 2.52 and passes on every newer engine, including Playwright's; the CI image route is CI5's. |
| 7 | Preload imports still race each other. | No change: the only top-level await is settled before they start (finding 5's guard covers a new one). |
| 8 | `pkg01` cap variance. | No change: 600 s against 95–110 s measured, more than 5×. |
| 9 | Workers load after mount. | Agreed, no change. |

Raw output: `~/inkwell-archive/2026-12-12/wk1-review.log`.
