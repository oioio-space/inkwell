# FM1a2 — main red after FM1a: a node written before its document, and a mark never set (standard)

CI run 49081596062 of `main` (`3b96073`, FM1a merged), WebKit e2e shards 2 and 4: OP1-E3 failed twice, UX-PC1b2-2
failed twice, FMT-29, PR1a-E2E2 and EX0b1-E1 flaky with the header stuck on « Vérification… » for 60 s at the
join. The run before (`ff79f7e`) was green. Rigour: standard (a correction of FM1a's publication order and of an
end-to-end observation mark; the protocol and the models are unchanged).

## 1. A node written before its document is durable (« Vérification… » forever)

Evidence (diagnosis 2026-12-13, logs `scratchpad/diag/s12.log`, `s14.log`): after `sheet.spec.ts` CSV-DIALECT, which
writes `tabs.csv` in Alice's folder and deletes it, Alice's G holds the node `tabs.csv`, but her storage holds no
chunk of its document (`loadRange` empty) and her handle is `unavailable`. Every later join hears a request for it
and no one has it: `peerSyncState` sees `mine === undefined` and says « checking » until the test times out.

Cause, read in the code: `#publishFile` (`frontend/src/workspace/files.svelte.ts`) holds the discovered file's
genesis, marks the node written and writes it, but never makes the document durable. The genesis comes from
automerge-repo's `Repo.import`, which updates the handle before registering it with the storage subsystem
(`@automerge/automerge-repo` 2.5.6, `dist/Repo.js` lines 656-664), so the import itself is never saved: the document
reaches the storage only at its next change. A page closed in between leaves a node of G whose document exists
nowhere. FM1a made it reachable: every file found in the folder is now published from its genesis alone.

Fix: `#publishFile` awaits `repo.flush` of the claimed documents before marking any node written. `flush` saves each
document through `StorageSubsystem.saveDoc`, which awaits the adapter's `save`, and `GoStorageAdapter.save` resolves
on Go's reply, so the order « document durable, then node » holds. `Repo.flush` is automerge-repo's API for
this (« Writes Documents to a disk », `dist/Repo.d.ts`, marked experimental; `#dropDoc` already relies on it), and
the order is the one the FM1a chain (claim → mark node written → node → settle) assumed of its first step.

Not retained: making the sync indicator ignore an `unavailable` document. It would hide this defect, and it is a
separate question of the indicator's honesty (a document no connected peer holds), filed in SI2.

## 2. OP1-E3: the « document built » mark is not set when the document already exists

`OP1-E3` reads the `ex0:doc` mark to measure how long the first keystroke waited for the document; its comment
already states « 0 when the document was built before it ». `Workspace.#show` set the mark only when a pending
document became ready. Since FM1a the discovery publishes the file, so in WebKit the document often exists before
the click: no mark, `NaN`. Fix: `#show` calls `markDocBuilt` (`src/perf/openMarks.ts`), which sets the mark at once when the opened file
already has its document, and on readiness otherwise.

## 3. Proof (gate `gates/FM1a2.toml`)

- **FM1a2-T1** (Vitest, `files.discover.test.ts`): when G gains a discovered file's node, its document is already in
  the storage. Red before the fix (`[false]`). Mutant FM1a2-NoFlush (`scripts/netsim/mutants.toml`) turns it red.
- **FM1a2-T2** (Vitest, `src/perf/openMarks.test.ts`): `markDocBuilt` marks `ex0:doc` at once for a file opened
  with its document built, and on readiness for a pending one (deterministic, whichever way OP1-E3's race goes).
  Mutant FM1a2-NoReadyMark turns it red. OP1-E3 itself was red in each of its runs on `main` before the fix (CI run
  49081596062, both attempts; locally four of four); the gate runs it three times.
- The reproduction: CI's shard 2 of 4 in WebKit, listed as `ci.yml` lists it, in Playwright's own order on one pair of
  instances (CSV-DIALECT leaves `tabs.csv`'s node before FMT-29, PR1a-E2E2 and UX-PC1b2-2 join). Locally on `main`
  this shard failed in that order (diagnosis `s2.log`); with the fix it passed 112 of 112.
- No regression: Vitest of `src/workspace`, `src/net` and `src/store`, `fe:check`, inventory. The merge waits for a
  green GitHub run of the candidate branch (`scripts/candidate.sh`): the local WebKit container is not CI's machine
  (shard 4 locally: 7 failures, mostly time budgets, not compared with `main` yet; CI's shard 4 had only OP1-E3).

## 4. Review findings filed elsewhere (blind Opus review, 2026-12-13)

- automerge-repo 2.5.6 keeps a document's « last saved heads » after `removeDoc` (and after the raw `removeRange` of
  `#dropDoc`): a document removed and imported again with the same heads in the same session is never saved again.
  Proven at the library level (probe: imported, flushed, removed, imported again, flushed: not in the storage); not
  reached from the application in this block's tests (the dropped document's heads differ from the genesis seeded
  again). → **FM1a3**: library patch (`removeDoc` forgets the heads and chunk infos; `#dropDoc` through it) and an
  upstream issue (the owner decides on the upstream text).
- OP1-E3 no longer forces the unpublished first-edit path it was written for: since FM1a a found file is published at
  discovery, so the « keystroke before the document is built » case is a race. → **FM1b** (an OP1 case with the
  document held unpublished, plus the already-built case).
- A flush that fails leaves an opened view at stage « claim » for the session (pre-existing pattern of `#publish`).
  → **FM1b**.
- A node of G already orphaned (its document held nowhere) keeps every join at « Vérification… », and `#resume`
  attests such a claim without checking the document. → **SI2** (the indicator's state for a document no connected
  person holds).

## 5. A third red found by the gate: E2E3j-P1's generator (2026-12-13)

The gate's `fe-check` failed once on `src/history/log.test.ts` E2E3j-P1 (fast-check seed 709375637; the history code
is identical on `main`, so the defect predates FM1a2 and can turn any run red at random). Replayed deterministically
from the seed. Cause, in the test's generator: a carried claim (CS-5: its own clock is not believed, `sessionsOf`
gives it the time of its dependencies) kept its own time as the « honest » time a later uncarried claim may take. In
the counterexample, Alice's carried claim h1 (9 min after Bob's h0) is believed at h0's time by `sessionsOf`, but the
generator let her later uncarried claim h3 (depending on h1) take 9 min: h3 then brought a time the stripped history
does not have, and Bob's next edit, 2 min behind it, became « skewed » only with the claims present. The code follows
CS-5; the oracle did not. Fix: the generator's honest time of a carried claim is the latest honest time of its
dependencies, as CS-5 says. No case inside the property's statement is lost: the seed passes, five fresh runs pass,
and the mutants P1 must kill (M1, M2, M7 of `frontend/src/history/claim-session.mutants.toml`) still turn it red.

## 6. Gate superseded: FM1a2r (2026-12-13)

SI2 merged first (`7c2e0d9`) and added `frontend/e2e/si2.spec.ts`; FM1a2's frozen `repro` recomputed shard 2 from the
tree under test, so FMT-29 left it and the criterion read « FMT-29: absent » although the 112 tests of the new shard
all passed. `gates/FM1a2r.toml` replays the exact shard 2 of `main` `3b96073` (`frontend/e2e/lists/main-3b96073-shard2.list`,
116 tests); every other criterion is FM1a2's. Reviewed by Gemini (accept, `gates/FM1a2r/REVIEW.md`), which also
corrected §3's order: Playwright runs spec files alphabetically, so FMT-29 and PR1a-E2E2 run before CSV-DIALECT and
only UX-PC1b2-2 joins after `tabs.csv`'s node is written; it is the shard's victim of defect 1, as in run 49081596062.

