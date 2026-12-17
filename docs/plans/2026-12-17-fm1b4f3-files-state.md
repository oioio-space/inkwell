# FM1b-4f3 — `files.svelte.ts` recovery: one guard, one way back to the file, one fixpoint

Tier: standard. Split from FM1b-4f (`docs/plans/2026-12-17-fm1b4-split.md`, triage). Gate: `gates/FM1b-4f3.toml`.
Base: main 24ea260d. Item R9 of the triage row is Go, not this file: split out (§0, → FM1b-4f3b).

## 0. Measured before design

- **F refuted, and its premise too.** FM1b4f3-D1 to -D3 pass on main: a published document never reaches `#retire`.
  Not only thanks to load order: `#recoverLeft` reaches `#retire` only through `#hasStored`, false for an admitted
  document (`#unheld`). Probe: first reconciliation failing at the disk and the loader not yet at the document (no
  handle, admitted): kept on main; with `!this.#unheld(id)` removed from `#hasStored` it is retired (probe red). D1–D3
  pass under that mutant: no test pins the guard.
- **The `#place` hang.** Mutant `ruledPlain` dropped from `#place`'s `local`: FM1a-T6 still runs at 120 s (killed by
  the cap) and Vitest's 5 s timeout never fires. Cause, by a counter in `#reconcile`: 6 000 reconciliations in 3 s.
  `#treeFacts` schedules a reconciliation after every refusal, known or new; a placement that sends a refused path
  again loops reconcile → tree → same refusal → reconcile, a chain of promise jobs that never yields to timers (MDN,
  microtasks). In the app, one placement fault would freeze the webview. With a progress guard (§1 L) the same mutant
  fails FM1a-T6, -T6e, -T6i, -T6l in 12 s, and `files.discover.test.ts` stays 66/66 (39 s).
- **`#keepTyped` loses keystrokes on a stop.** Keystrokes of an opted-out file live in a detached in-memory document
  until four refusals; a stop during the write-back loses them (probe: write held, stop, restart: file unchanged,
  0 records).
- **R9 is Go** (`internal/app/files.go`: `written`, `held`, `unsafe`, `outdated` per path), with a suspected defect:
  `materialize` retries written paths, so a path can be written and held for one version at once; when `BlobState`
  releases it (her file removed), `dueLocked` still sees it written, its copy not due before the next tree. Another
  language and a tier question (a blob copy is an automatic write on every device, `docs/engineering-principles.md`
  § 0): → FM1b-4f3b, the defect tested first there.

## 1. Items

**A. One admission guard, pinned.** D1–D3 kept. FM1b4f3-D4: the scan's case above (first listing fails, loader held:
both realistic, a transient Go stream error and the loader's four slots). FM1b4f3-D5: a marked copy of an admitted
document with no handle yet is not retired. `#hasStored` reads the storage only; the loop of marked copies is the one
guard before `#retire`, by `#unheld(id)`: a copy the repo holds is skipped with its mark kept (a live unpublished
copy keeps its write-ahead mark), an admitted one is unmarked, as today; the restart path of `#itemOf` calls
`#unheld` itself (behaviour unchanged).

**S. The scan through the loop** (`gates/FM1b-4b/SIMPLIFY.md` altitude 4). `#recoverLeft` marks each stored copy it
finds (`#mark`, which never marks an admitted document), then `LEFTOVERS_SCANNED` is saved, and `#recoverAtStart`
always runs `#recoverMarked`: `#retire` has one caller. A crash between the marks and the flag rescans next start;
marking is idempotent.

**K. Record first** (altitude 6, simplification 5, 7). One routine: save the record `{path, read, text}` unless
present, replay it on a detached document built from it (`typedFrom(genesis(read), text)`, as `#replayKept` does),
remove it once written, rewrite it with what four refusals left. `#keepTyped` and `#replayKept` call it;
`#returnToFile` flushes, keys the record by the stored copy's heads, then calls it: the merge runs on the detached
copy, so the stored copy's heads never move after its record is written and a crash leaves a copy naming its record
(`#retire` never doubles, FM1b4b-6u). `#backToFile` has one caller. A record whose text the file already holds is removed without a replay (a crash after Go's write, nothing
edited since). Residual (→ ES3, Go's compare-and-set acknowledgement, which can make the write and the record's
removal one step): a crash between Go's write and the record's removal, then an edit of the file while Inkwell is closed, replays
the record onto the edited file; one storage call wide, as `#replayKept`'s since FM1b-4b, where today the whole
four-attempt write-back is a window of loss.

**G. One own-genesis predicate** (reuse 4, simplification 3). `isOwnGenesisHash(projectId, documentId, hash)` in
`store/genesis.ts`: the hash derives the id. `isFileGenesis` is its metadata checks and it; `#purgeOrphans` asks it
of a single head; `genesisOfStored` finds the root with `isFileGenesis` on the decoded change, checks its `origin`
is the path, and returns `{ documentId, text }` (no genesis rebuilt), the type `#retire` takes.

**L. Reconcile on a new fact only.** `#treeFacts` schedules a reconciliation only when it recorded a path or reason it
did not hold; a known refusal coming back is a placement fault, logged (`console.warn`), never a loop. Worklist
iteration ends when no new fact is learnt (Møller and Schwartzbach); the guard makes a fault fail instead of hang.

**Closed.** [obsolete: the outside tag is read only from copies that reach `#retire`, never admitted (A); tagging
ExternalSync's merges would write a message no one reads into every published document, and move `untagged`'s anchor]
The tag set by `mergeOutside` itself (altitude 1).

## 2. Proof (rule 16: cheapest layer)

- Vitest, `workspace/files.fm1b4f3.test.ts`: D1–D5, K1 (a stop during an opted-out file's write-back keeps its
  keystrokes for the next start; red on main), K2 (a write-back that succeeds leaves no record), K3 (a record whose text the file already holds is removed
  without a replay: no keystroke applied twice; the boundary is exact text equality: a file equal to the record's text
  already holds what the person wrote, whoever wrote it, so nothing is lost), L1 (a refusal already known schedules no
  reconciliation: the count of reconciliations after a repeated known refusal stays at one);
  `store/genesis.fm1b4f3.test.ts`: G1 (fast-check: `isOwnGenesisHash` holds exactly for the genesis hash of the id,
  not for another file's genesis nor a later change). `vitest related` on the changed sources passes.
- Mutants `workspace/fm1b4f3.mutants.toml`: `unheld` (the loop ignores admission) → D5; `keeplate` (the record saved
  after the write-back) → K1; `keepstays` (not removed once written) → K2; `replayheld` (a record replayed onto a file holding its text) → K3; `reconcileknown` (`#treeFacts` reconciles on a
known refusal) → L1; `ownany` (the predicate ignores the id) →
  G1; `placeruled` (`#place` drops `ruledPlain` from `local`) → FM1a-T6, within 90 s (on main it never ends).
- Replayed, anchors re-pointed where the code moved: `fm1b4b.mutants.toml` (8, FM1b4b-1u to -7u), `discover` `keepdoc`,
  `flush`, `recover`, `giveback`, `recoverstart` (killers of `gates/FM1ar2.toml`), `op1r` `scanall`, `once`, `origin`,
  `nomark` (`gates/OP1r2.toml`). One the design makes equivalent (for instance `abandondrop`: under record first the
  first record survives a dropped rewrite) is retired with its reason (FM1b-4a's rule), named in `SIMPLIFY.md`.
- Structure: `#retire` and `#backToFile` one caller each; `#recoverLeft` never retires; no `fileDocumentId(` in
  `files.svelte.ts`; `#treeFacts`'s reconciliation conditional.

## 3. Out of scope

R9 and its suspected defect (→ FM1b-4f3b); what admission accepts (FM1b-4f4).

## 4. Sources

- Write-ahead: the change is in the log before anything acts on it, and recovery replays the log (SQLite, « How WAL
  Works », sqlite.org/wal.html; Mohan et al., ARIES, ACM TODS 1992). The outbox already is that log for refusals.
- Microtasks run until the queue is empty, those added meanwhile included: « a real risk of getting the event loop
  endlessly processing microtasks » (MDN, Microtask guide); Node's starvation note (nodejs.org, « The Node.js Event
  Loop », `process.nextTick`).
- Mutation tools count a timeout as detected (Stryker, « Mutant states and metrics »); here a hang costs the whole cap
  and freezes the app, so the code is made to fail fast instead (L), which beats counting the timeout.
- Fixpoint by new facts only: Møller and Schwartzbach, « Static Program Analysis », worklist algorithms
  (cs.au.dk/~amoeller/spa).
