# FM1a /simplify notes

Reviewer: Claude Opus 5.5 (integrator); four angle agents (reuse, simplification, efficiency, altitude; Sonnet), the applied refactor checked by a blind Opus review (accept, 2026-12-13).

## Residuals

- FD-4 residual (→ FM1b): keystrokes of an opted-out file whose write-back Go refused four times are stored under the genesis of the last bytes read; if the file changes yet again before the next start, that document is an orphan and the keystrokes are not recovered.

Scope: the whole block diff (Go, webview, tests), four angles (reuse, simplification, efficiency, altitude), 2026-12-13.

## Applied

Behaviour unchanged; mutant anchors kept or moved with their id (`viewdoc`, `sharedhandle` moved by `#optedOutAt?.has`).

- Go: `checkClaimArgs` and `listedValid` shared by ClaimText, AdoptInPlace and the other path-pair checks (reuse 1, simplification 9); `checkTextSum` over `readTextLocked` for the read-and-compare sites (reuse 2); one ownership-drop tail shared by AdoptInPlace and `releaseLocked` (reuse 3); `splitPoint` for the point-prefixed decoders, fuzz targets re-run (reuse 5); `forgetDirs` checks `s.dirs[ev.Name]` before scanning (efficiency 10); `readDirEntries` shared by `walk` and `listDir` (reuse 4).
- TS: `#optedOutAt` optional, `#optedOutKnown` dropped (simplification 1); pure `boundOf` shared by `Budget.take` and `#boundOf`, dead `maxNodes` dropped (simplification 6, reuse 8); one exported `covers` (simplification 7); `documentIdsOf` in `fileIndex.ts` (simplification 10, reuse 7); `u16Prefixed` in `protocol.ts` (reuse 6); `typedFrom` (reuse 9); `CountingStorage extends MemoryStorage` (reuse 10); `sumOf` in `fakeDisk.ts` (reuse 11); `MAX_EDITABLE_BYTES` in `limits.ts` (reuse 12); `RefusedError.reason` a typed union, cast removed (altitude 1); fakeDisk's exclusion checked against Go's `optout.json` vectors (altitude 7); one `canSync` in `Sidebar.svelte` (altitude 8).

## Set aside

Dismissed:

- `#passes` counter to a boolean (simplification 2): the agent's own note shows a boolean alone is wrong (`#seenPaths` is set at the end of the pass); no gain.
- Banner arrays into one map, `#queuedDiscover` to a flag, the public `discover()` wrapper, the `later` default (simplification 3, 4, 5, 8): marginal; tests use `discover()`.
- Drop the plain-claim `optedOut` catch (altitude 3): kept as defence in depth (docs/autonomous-decisions.md, 2026-12-13).
- Revert `until`'s idle exit in `ed1kit.ts` (altitude 5): it only fails earlier, never passes wrongly (round-2 Opus review checked it on the 16 suites using the kit); reverting brings back mutants that fail only by timing out.
- Reopen the opted-out view through `onReopen` instead of `PendingText.close` (altitude 6): `onReopen` is asynchronous, which is exactly the window the third review round found lossy; the synchronous close is the design decision.

Filed (→ FM1b, discovery at scale and coherence; each perf change proven with FM1a-B1 and benchstat-style paired runs, rule 8)

- Efficiency 1-4, 5, 12 (webview): a pass re-reads every unpublished candidate (cache the verdict by size and mtime; have `OnListed` carry the changed paths); claim, mark and settle are three sequential calls per file (batched operations); the start recovery reads every owned or opted-out file and `#hasStored` loads whole documents (one `loadKeys` set first); the folder listed twice at start and on opt-out; the index scanned twice per pass.
- Efficiency 6-9, 11 (Go): `excluded` folds and matches every rule per path under `p.mu` (literal rules in a folded map, ASCII fast path); `List` holds `p.mu` through classification; `rebuild` recompiles every rule per change; `ownsFolded` folds every owned path per call; an overflow re-walks every folder.
- Altitude 2: one wire reason `excluded` read two ways (`path === r.plain`); split it where it is recorded or on the wire.
- Altitude 4: `ErrExcluded` and `ErrOptedOut` express one fact; one sentinel, one `p.optedOut(rel)` including the ownership rule (moves Go mutant anchors).

## Verified

- Blind Opus review of the applied refactor: accept (each helper keeps the previous behaviour and error contract; `walk` now drops a folder whose Close fails, practically unreachable; the bridge decoders' error texts unified, matched by no test, vector or doc; the fake disk is stricter, not more permissive).
- After the refactor: `go test -race` of internal/project and internal/bridge; the four touched fuzz targets 10 s each; vitest of src/workspace, src/store, src/net, src/ui, src/editor (1460 passed); svelte-check and Biome 0 errors; e2e `fm1a.spec.ts` on Chromium 6/6; Go mutants 11/11 and code mutants 17/17 killed (1014 s); pregate green.
- New test FM1a-V1 runs the fake disk's exclusion over Go's `optout.json` vectors; it found and fixed real drift (backslash separators, IG-4's built-ins).

## Gate tooling fix found by FM1ar2's first run

- `test-py` failed inside the gate only: `scripts/gate_pkgs_rule_test.py` inherited the running gate's `INKWELL_GATE_PARENT`, so its `gate.run()` calls became deferrals (reproduced by setting the variables; green without them, on main as here). Root fix: its setUp clears the `INKWELL_` variables like the three other gate tests; `gate_nested_test.py` gains a check that every test calling `gate.run()` does so (it fails on the previous file).

## Product gap found by FM1a-e2e's first run

- The native walk's SHEET-MU-01b (a guest in Ctrl+S mode) never saw the host's shared `sheet.csv`: in manual mode the follower wrote nothing at start, so a file that exists only as a peer's document never reached the disk nor Go's listing. Root fix (docs/autonomous-decisions.md, 2026-12-13): `startProjection` writes once at start when the sink has no copy (`absent`); `FileDocs.#follow` reads the disk copy first and passes `known` or `absent`, and a read that fails is neither (FM1a-P1, FM1a-P2, FM1a-T5c, FM1a-T5d; T5c and T5d red before).
- Incident: the diagnosing agent's `git checkout --` erased tree.go and project.go edits; replayed from the implementer's transcript and proven byte-identical with the gate's candidate digest before any further change.

## Inventory fix found by the pregate after the rebase on main

`mise run inventory` reported the FM1A_BENCH skip of `internal/project/watch_measure_test.go` as a skip with no
environment reason. An opt-in measure is an environment reason of the same kind as INKWELL_PERF, so `ENV_SKIP` in
`scripts/inventory.py` gains one narrow alternative, `_BENCH\b` (a variable declared in `.env.reference`, which
`lint:env` checks); `test_opt_in_measure_skip_is_allowed` proves that it passes and that a `_BENCHMARK` condition is
still reported. Reviewed inline (three-line tooling diff, no product code).
