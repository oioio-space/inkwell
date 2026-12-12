# L3F1 — UX-L3-6 waits for the compilation it asserts on (standard tier, 2026-12-12)

## Defect (measured)

GitHub run 48984781070, shard 3: `UX-L3-6` (`frontend/e2e/ux/l3.spec.ts`) failed once, then passed on retry: no button
in the « Problèmes » panel within 5 s (line 195). The trace (`~/inkwell-archive/L3F1-2026-12-12/`) shows the wait on
`data-errors` matching `/./` passing 9 ms after Ctrl+S, before any compilation could end: the attribute already held
`"0"` from the previous result (`Problems.svelte` renders `data-errors={problems.errors}` once a preview exists, and
`/./` matches `"0"`). The panel was opened on the old, empty state; when the compilation took longer than 5 s on a
loaded runner, it stayed empty.

The second source (`#set text(font: "PoliceInexistante")`) gives a warning, not an error (the pinned typst:
`warning: unknown font family`), so a wait on errors cannot describe it.

## Fix

Each source waits for what only its own compilation shows: its French summary in the panel, opened first
(`writing.comma` « Il manque une virgule. », `writing.font` « Cette police n'est pas installée. »). A counter cannot
serve: UX-L3-5 leaves errors « 1 » (`absent.png`) on the same document, so even an exact « 1 » can be stale. The exact
counters stay as a second check (errors « 1 »; then errors « 0 » and warnings « 1 »). The other waits on these
attributes in `frontend/e2e` already use exact values (`"1"`, `"0"`, `/[1-9]/`). No timeout changes.

## Proof (gate `gates/L3F1.toml`)

- `waits`: no wait on `data-errors` or `data-warnings` in `frontend/e2e` accepts `"0"` together with other values
  (`/./` and the like), multi-line calls included: the stale-signal class, checked statically. Red on main.
- `own-output`: UX-L3-6 waits for both summaries in the panel and checks the font as one warning. Red on main.
- `ux-l3-6`: UX-L3-6 under WebKit as CI runs it (`mise run e2e:webkit`), five repeats, no retry. Green on main too
  (measured: 5 passed in 20 s; the race needs a loaded host and the CI order, which `--repeat-each` does not give): a
  regression run, not the proof.
- `biome`: the spec file.
