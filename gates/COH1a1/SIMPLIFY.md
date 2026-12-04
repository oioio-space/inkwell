# COH1a1 /simplify review

Reviewer: Opus implementer draft (the session's agent), awaiting the integrator's review

Scope: the whole COH1a1 diff against 6851f7a (webview only; no Go). Owner: `store/visit.ts` (`Mine`, `mineFrom`,
`mineOf`, `mineInMemory`; `myActors` made private). Readers: `history/log.ts` (`personOfMine`, `history`),
`history/people.ts` (`Directory.mine`, `authorBook`, `sessionAuthor`), `history/analysis.ts` and its worker,
`ui/history/history.svelte.ts`, `store/fileIndex.ts` (`createdByMine`), `workspace/files.svelte.ts` (`#isMine`, the
in-memory fallback), `workspace/workspace.svelte.ts` (FileDocs' actors), `workspace/observe.ts` (claims observer).
Tests: `store/mine.test.ts` (named property, ten seeds) and the history tests moved from raw `Set`s to `mineFrom`.
Checklists: simplify, helper-ergonomics (no exported Go API), secret-guard (nothing secret), vuln-guard (no new input
surface: « mine » stays local to the device, no peer field enters it).

## Applied

- One comparison of « mine »: `mineFrom` normalises both sides with `authorActor` once; the three rebuilds
  (`log.ts:247`, `people.ts:52`, `people.ts:102`) and `authorOf`'s own set parameter are gone, and `people.ts` no
  longer imports `authorActor`.
- `Mine` carries `actors` so the history worker rebuilds the same verdict with `mineFrom` instead of a raw `Set`; a
  raw `Set` no longer type-checks as « mine » (it has no `actors`), so a reader cannot bypass the owner by accident.
- FileDocs: `#isMine` is `createdByMine` (store/fileIndex, next to `creatorOf`), the in-memory fallback is
  `mineInMemory` (same comparison), and `#writeNode` adds the raw actor: the owner normalises, the caller no longer
  does it twice.
- Claims observer: asks `mineOf(handle.url)` (a claim under an actor derived from mine was reported « not mine »),
  read lazily once a claim is seen rather than on every change event.

## Set aside

- `workspace.svelte.ts` still builds FileDocs' `{ has, add }` adapter by hand over `mineOf` and `rememberActor`
  (two lines); a `mineStore(doc)` helper in `store/visit` would fold it with `mineInMemory`, but the frozen map wants
  the workspace to name `mineOf` and the gain is two lines. No block: no behaviour or duplicate rule left.
- `mineOf(doc)` parses the stored actors at each `has` call through the workspace adapter, as `myActors` did before:
  unchanged cost, no measure says it matters (FileDocs calls it per homonym group only). → COH1a (perf follows a
  measure, rule 8; none taken).
- `history.svelte.ts` `#wroteHere` and the claim lookup compare `authorActor(this.myActor)`: that is « this device's
  current actor wrote this change », not « mine », and is left as is.
- M02 (a person's other devices join « mine » only through the signed device group, ADR 0017) is the planned next
  block on this owner (plan §2): `mineOf` is where it plugs in. → M02

## Verified

- Failing first: `store/mine.test.ts` red on the unchanged readers with `TypeError: mineOf is not a function`.
- Mutant: `mineFrom`'s `has` comparing raw actors (`own.has(actor)`) is killed by the named test (seed 1, a real
  derived actor `13b22309 03 …`).
- Gate criteria: see the report (map, vitest named, fe-check, e2e Chromium and WebKit).
