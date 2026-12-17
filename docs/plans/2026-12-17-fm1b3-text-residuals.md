# FM1b-3 — the text residuals of FM1a2 §4

Tier: standard (the FM1b plan, `docs/plans/2026-12-14-fm1b-blobs-on-join.md` §2: « two named tests, each with a
mutant that removes its fix »). Gate `gates/FM1b-3.toml`, frozen before the code. Source of the two items: the blind
review of FM1a2 (`docs/plans/2026-12-13-fm1a2-main-red-after-fm1a.md` §4).

## 1. The two defects, with their proof

**R1 — OP1-E3 no longer tests what it was written for.** OP1-E3 (`frontend/e2e/ex0.spec.ts`) was written for the
first keystroke in an *unpublished* 1 MiB table (OP1 §6.1, K9b: the keystroke may come before the document is
built). Since FM1a (FD-4) the discovery pass publishes every found text file (`#discover` →
`#publishFile(items, true, …)`, `files.svelte.ts`), and the test reloads the page after writing the file, so the
file is published before the keystroke: the first-edit publication (`#publish`, ED-3, `free = false`) is never taken
end to end, and nothing tells the test so. The unit layer covers the path (OP1-T3, `files.op1.test.ts`), not with Go,
a real browser and a second person.

**R2 — a failed publication leaves the view stuck at « claim ».** `#publish` (`files.svelte.ts`) sets
`o.stage = "idle"` after `await this.#publishFile(…)` returns. When that rejects — `repo.flush` (storage) or
`disk.markNodeWritten` (Go) failing — the rejection goes to `#enqueue`'s catch (a console warning) and the stage stays
« claim »; the view's `onChange` enqueues a publication only at « idle », so no later keystroke publishes the file
until a listing arrives: her edits are not shared, and nothing says so. Retrying is safe: a claim of the same document
while pending is accepted again (`claimLocked`, `internal/project/tree.go`: `ErrClaimInFlight` only for another
document), the claim carries the view's current read and point (a merge since the failure updated both, and the retry
publishes the updated ones), and a failure after the nodes are written has already closed the view (`#close(true)`),
so `#publish` returns at once. Scope of the harm: with discovery on, the next listing's `#resume` publishes the
pending claim; the defect is that until a listing arrives, no keystroke publishes the file.

## 2. Design

- **R2 — the fix:** `#publish` resets the stage in a `finally`. Nothing else changes: the next change publishes
  again, in ED-3's order.
- **R1 — a hold for tests only:** two options of `FileDocsOptions`, wired by `workspace.svelte.ts` from
  `workspace/observe.ts` (and passed through by the unit rig `ed1kit.ts`):
  - `held?: (path) => boolean` — a discovery pass leaves the path to a first edit (`#discover` skips it as it skips
    a view read with other bytes); `observe.ts`'s `heldForTest` reads `globalThis.__inkwellHoldDiscovery`
    (an array of paths), and answers false unless the build is instrumented (`observing()`: development, or
    `VITE_E2E_OBSERVE=1`, what `mise run e2e:build` makes) — inert in the shipped build, as every hook of `observe.ts`;
  - `onPublished?: (path, firstEdit) => void` — read only: `observe.ts` records every publication as
    `[path, firstEdit]` behind `__inkwellPublished()`, so the e2e proves which path published the file and can wait
    for a discovery publication.
- After the fix, a failed publication is retried by the next keystroke or the next listing, whichever comes first;
  the text stays in the view meanwhile (nothing is lost, nothing is published twice: one claim, one node).
- **OP1-E3 splits in two** (same file, same rig):
  - **OP1-E3a** — the table held *before the file is written* (the global set on the live page with `evaluate`, and
    `page.addInitScript` so the hold survives the reload; a listing started by the write must not publish it): the
    first keystroke is kept, the file is published by that first edit (`__inkwellPublished()` holds
    `["first-edit.csv", true]` and no discovery entry for it), the other person sees it; the build wait (`ex0:doc`) is
    logged as today;
  - **OP1-E3b** — the already-built case: no hold; the test waits until `__inkwellPublished()` holds
    `["first-edit.csv", false]` (published at discovery) before it clicks — never a race with the discovery —, the
    keystroke goes to the published document, the other person sees it.
  - Each test starts and stops its own instances (shared ports); `e2e/durations.json` is refreshed for the longer
    file so the CI shards stay balanced.

Research: the reset-in-`finally` is the standard form of a state flag that must not outlive a failed async step
(MDN, https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Statements/try...catch); a hook compiled into the page but enabled only for an instrumented build, injected through
`page.addInitScript` before the page's own scripts, is Playwright's documented way to prepare a page across reloads
(https://playwright.dev/docs/api/class-page#page-add-init-script). Rejected: a Go-side switch (a second server
behaviour for tests), timing the keystroke against the discovery (a race, what OP1-E3 is now).

## 3. Proof (the gate)

| Test | Layer | Proves | Mutant (code-mutants) |
|---|---|---|---|
| FM1b3-1u | Vitest, `ed1kit` | a held path is not published by discovery; its first keystroke publishes it (`onPublished(path, true)`), the other device gets the text; a path not held is published by discovery (`onPublished(path, false)`) | `hold`: the discovery ignores `held` |
| FM1b3-2u | Vitest, `ed1kit`, discovery off (else `#resume` would rescue the claim and hide the mutant) | `repo.flush` rejected once, only for the call carrying that document: the view is back at « idle », the next keystroke publishes, the other device gets both keystrokes, one node; every wait well under the run's cap | `finally`: the stage reset only after success |
| FM1b3-3u | Vitest | `heldForTest` and `__inkwellPublished` are inert when the build is not instrumented | `inert`: `heldForTest` without the `observing()` check |
| OP1-E3a, OP1-E3b | e2e Chromium (exclusive rig, not a measure) | R1 end to end, with Go and a second person | — (the publication list is the self-check) |

Plus: Vitest of every dependent of the changed files green, the e2e build, Biome and svelte-check, the candidate run
on GitHub (WebKit shards, where OP1-E3 runs on CI), the `/simplify` report.
