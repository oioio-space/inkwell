# FM1b-2d (gates FM1b-2d2, FM1b-2d3) — /simplify

Reviewer: Claude Opus 5.5 (integrating session), with four Sonnet review agents (reuse, simplification, efficiency,
altitude) on the block's code diff from the freeze commit fbb449b (internal/project, internal/app, internal/bridge,
frontend/src, frontend/e2e/fm1b.spec.ts; about 6000 diff lines), after two rounds of Opus correctness review.

## Applied

- **One aside handler** (reuse 7, simplification 7): `OpSetAside` and `OpUndoAside` share one body in
  internal/bridge/storestream.go; the method is chosen by the op.
- **The claim record built once** (reuse 9, simplification 2) in claimBlob; mutant C4's anchor moved with it (a mutant
  the gate lets move and replays; killed).
- **One hex reader** (reuse 8): `hexHash32`, lower case only, serves `blobRef`, `validHash` and the saved bases
  (`parseBase` removed). The bases' reader accepted upper case where `validHash` did not; Go only writes lower case.
- **One reader of `content`'s values** (reuse 2, efficiency 2, 3): `contentOps` in fileIndex.ts returns the values
  winner-first by Automerge's rule; `contentAuthorOf` (BN-7) and `ownLostContents` (BN-5a) both use it, so the two
  can no longer disagree on the winner; `ownLostContents` returns at once under two values (the tree's hot path).
  Mutants `winner` and `creator` re-anchored, killed.
- **Webview helpers** (reuse 1, 4; simplification 9, 10, 11; altitude 10; efficiency 5, 7): `#writeContent`
  (actor bookkeeping and claim shape in one place), `#blobAt` (five linear scans), `#hold`; `#replaceContent` does the
  LostRace re-judgment itself, so `#publishEdited` and `#resumeReplace` no longer repeat it (only for a conditional
  write: « Garder le mien » reads nothing more). One edge changes: an unconditional resume whose node disappears
  meanwhile no longer re-reads the state; its banner closes at the next tree, which that disappearance brings.
  The index-apply loop is guarded by `#judged.size > 0` with one `get`. Anchors `keepnew`, `norejudge`, `resumeany`
  moved, each killed.
- **`toHex`** of `@inkwell/protocol` in `decodePendingClaims` (reuse 3).
- **E2E helpers** (reuse 10): `published`, `noQuestion`, `keptDigests` at module level in fm1b.spec.ts, on top of
  e2e/disk.ts; E2E-2 keeps the toast text inline because FM1b-2e's frozen static check looks for it in the test body.
- Not applied: `writeProjectionLocked` taking `*projectionWrite` (simplification 6) renames `want` in the body,
  which moves anchor P1 of fm1b2a.mutants.toml; the frozen old-anchors criterion does not list P1 among the anchors
  allowed to move.

## Set aside

- **No new op UndoAside, a fixed-length BlobState payload, a TLV tail for blob attributes, « edited » as a held
  predicate** (altitude 1, 3, 7, 9): each changes the wire format the frozen gates pin (vectors 33 « blob state:
  edited » and 34 « undo aside », « tree entry lost values », the op and refusal numbers in FM1b-2d's named tests).
  The current layout is bounded, fuzzed and vector-tested; reshaping it would need a superseding gate for no
  behavioural gain.
- **One optional base instead of a flag and a hash in the Go claim record** (simplification 1, altitude 2): the wire
  keeps its flag either way; the two Go fields are written together in one place (claimBlob) and read in one
  (PendingClaims), and the review mutants RB1 to RB4 pin both. Not worth the churn of tests written this block.
- **One record per path, in Go (`bases`, `lost`, `claimed`, `points`, `claims`) and in the webview (`#held`,
  `#readerHeld`, `#judged`, `#refusedEdits`)** (simplification 5, 8; altitude 4, 8): the right shape, but a
  restructuring of state that predates this block and that every blob path reads; → FM1c, which reworks the blob
  banners.
- **Banner labels as data and the reader's held edit on ED-17's reader source** (simplification 12, altitude 5): a
  UI refactor of shared components outside BN-11's need; → FM1c (minors UX-FM1b-3 to 10 live there).
- **`A.getConflicts` instead of the backend's `getAll`** (altitude 6): spec BN-5a and `contentAuthorOf` read
  `getAll`, which gives the op ids the winner rule needs; one shared reader (`contentOps`) now removes the duplicated
  rule instead.
- **Shared test fixtures in `workspace/ed1kit.ts`** (reuse 5, 6): the copies are in test files of earlier blocks
  (files.held, files.blob, files.discover); moving them is outside this diff.
- **`BlobState.String()`** (simplification 4, reuse 11): kept for a readable refusal message; the names are tied by
  the storestream vectors on both sides.
- **Efficiency 4 and 6** (cap `lost` while building it; re-judge reader-held paths only on promotion): bounded at 16
  values, and a role change is rare; no measured cost.

## Verified

After the cleanups, on the final tree, each by its frozen command (times on an idle machine):
- FM1b-2d2: bn5a-go-named 6 s; bn5a-go-mutants 8 killed, 9 s; go-named 2 s; go-mutants 17 killed, 29 s;
  old-mutants 53 killed, 81 s; old-anchors 386 anchors found once, 9 moved and replayed, 1 s; go-suite 142 s.
- FM1b-2d3: bn5a-vitest 10 tests, 4 s; bn5a-code-mutants 6 killed, 10 s; vitest 654 tests, 62 s; types 0 errors,
  6 s; code-mutants 89 s; old-code-mutants 14 killed, 185 s.
- By hand: Go review catalogue RB1–RB4, L1 killed; fm1b2d-undo 10 killed; TS review catalogue `resumeany`, `nobase`
  killed. golangci-lint 0 issues; Biome clean; FM1b-2e's static check on fm1b.spec.ts passes; `playwright --list`
  lists the 5 tests.

## Process notes

- Tests before code: the FM1b-2d webview tests were written after the code (no red phase observed); the gate's
  named tests and the mutant catalogues (fm1b2d.mutants.toml, 12 killed) were then run against it, and the Opus
  review replayed the old suites' mutants against the new suites. BN-5a was done red-first except
  `TestConcurrentLoserKeptAndAsked`, whose red was observed through an overlay disabling BN-5a (logs:
  scratchpad bn5a/red.txt, archived with the block).
- The extra catalogue `internal/project/fm1b2d-undo.mutants.toml` (UndoAside), outside the gates:
  `python3 -I scripts/go_mutants.py --catalogue internal/project/fm1b2d-undo.mutants.toml --want …` → 10 killed.
- The Opus code review (two rounds, REJECT then ACCEPT) found one major: a BN-11 publication resumed after a restart
  wrote `content` without the base check (LostRace); fixed at the root (the claim record carries its base;
  `TestResumeReplaceChecksBase`, FM1b2d2-T5, catalogues `fm1b2d2-review.mutants.toml` Go RB1–RB4, L1 and TS
  `resumeany`, `nobase`, all killed). It also led to the spec's settle wording being aligned with the implemented,
  more cautious rule (BN-5a, CHANGES row) after the freeze; the gates' spec criterion still passes.
- The cross-family code review comes after the smoke (method v2, rule 3).
- The person's name lives in the webview's localStorage; under Wails v3.1.0 on Linux the webview uses
  `webkit_network_session_get_default()` (pkg/application/linux_cgo.go), a persistent session, so the name survives
  a real restart. E2E-3's restarts therefore reopen their pages with the saved browser storage (helpers.ts `open`
  takes it) and `INKWELL_LAN=1` (a restarted instance listens on a new port, so the saved addresses are stale), as
  ask.spec.ts does; found by the smoke (E2E-3 « Seul » for 120 s, then E2E-5's « Rôle de Bob » absent).

## Cross-family code review (after the smoke)

Reviewer: Nemotron 3 Ultra (OpenRouter via opencode), read-only; brief and answer archived in
`~/inkwell-archive/2026-12-15/`. Round 1: ACCEPT, two minors.

1. Minor by the reviewer, treated as a defect: #publishEdited checks the base, then ReplaceBlob judges again; a tree
   arriving in between made Go record a claim without base, which an app stop before the G write would resume
   unconditionally. Root cause: Go inferred the claim's intent from its own judgment. Fixed: the webview tells Go the base it saw.
   PutBlob flag 3 (bit 1 added) carries the 32-byte base after the node id (flag 1 alone: « Garder le mien », no
   base; flag 2 alone or a cut base: malformed); Go's `PublishBlob` → `ClaimBlobPublish(…, base)` records exactly
   that base, `ClaimBlobReplace` never one, and the inference (`edited`) is gone. Red first:
   `TestPublishClaimKeepsWebviewBase` (« OnlyIfBase:false »), `TestPutBlobPublishCarriesBase` (« malformed »),
   FM1b2d2-T6 in files.resume.test.ts; written after the code and proved by their mutants only:
   `TestPublishBlobKeepsWebviewBase`, FM1b2d2-T6 of GoStorageAdapter. New vector « put blob: publish over a base »;
   review mutants Go RB5–RB7, TS `notsent`, `adapterdrop`, `encodenobase`, all killed. Every frozen criterion rerun
   green, FM1b-2e's e2e included (27 s).
2. Minor, covered by 1: `put` reads BlobState, then ClaimBlobReplace takes the lock again; the judgment that counts is
   the one under the lock in claimBlob.
