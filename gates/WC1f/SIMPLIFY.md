# WC1f — /simplify

Reviewer: the integrating Opus session, 2026-12-13, over the block's whole diff (`cmd/inkwell/wc1_native_test.go`,
`frontend/scripts/wc1-stored-text.mjs`, `frontend/src/workspace/nativeCloseProbe.ts`), the four
angles: reuse, simplification, efficiency, altitude.

## Applied

- Reuse: the walk opens the store through `project.Open` (the app's own layout of `.inkwell/`, no path written
  twice) and loads the chunks with `@automerge/automerge` in the exact order automerge-repo 2.5.6 uses
  (`StorageSubsystem.loadDocData`, then `loadIncremental`): no loader of its own.
- Simplification: `nativeStoreFault.Save` loses its third branch; a healthy store under a failing renderer is the
  plain `f.KV.Save` the method already ended with. The `cut-stored` event and its counter go.
- Altitude: the Force cases ask the store what it holds, the rule WC1 states, instead of inferring it from the timing
  of save events; no bound, retry or expected text is loosened, and the reopened text must still equal it exactly.

- After the first gate run (red: `native` and `fe`): under `mise run gate`, `node` on the walk's PATH is mise's shim,
  which reads its trust list from the XDG homes the walk replaces for the app (« Config files … are not trusted »,
  reproduced by hand; TMP2's cause 3, solved for go in `scripts/wc1-webkit.sh`). The loader is not under test, so
  `storedText` runs it without the walk's four `XDG_*_HOME`: reproduced green. `fe` was OP1r-H4's 1 MiB fixture under
  load, fixed on OP1r (d3002ce), on which this branch is rebased. That run's `mutant` was killed in all four Force
  cases.

## Set aside

- Putting the real node first on PATH in `scripts/wc1-webkit.sh`, as it does for go: that script is a dependency of
  frozen gates (base guard), and the walk's own frontend build already needs node on that PATH; `storedText` looks it
  up and fails the case by name if it is missing. Tried, then withdrawn before the gate.

- `chunks` as a map of two non-nil slices rather than two variables: one loop over both kinds, and non-nil slices so
  the JSON carries `[]`, never `null`, for an absent kind.
- One node process per Force case (four per walk, about 0.2 s each): a walk takes about 80 s; batching them would tie
  the cases together.
- `store.Open` (through `project.Open`) removes interrupted writes' temporary files before the reopen: the app's own
  open does the same first thing, so the reopen sees the same store.

## Verified

- `go vet -tags wc1native ./cmd/inkwell/` clean; Biome clean on the two frontend files; `pregate` green; a walk launched
  through `mise x` green after the XDG fix.
- GTK walk on this tree (based on OP1r 7932871, where `HungRendererForce` was red 5/5): every case green; the four
  Force cases logged « the store holds "Committed prefix" » (store, hang, crash, auto) and reopened that text.
