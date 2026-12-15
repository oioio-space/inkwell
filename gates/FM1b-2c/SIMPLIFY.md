# FM1b-2c — /simplify

Reviewer: Claude Opus 5.5 (integrating session), with four Sonnet review agents (reuse, simplification, efficiency,
altitude) on the block diff from the freeze commit 1df3f74 (frontend/e2e/fm1b.spec.ts, the `blobs` pass of
frontend/e2e/netsim.spec.ts, the unused `nodesOf` import of files.svelte.ts, a run.sh comment).

## Applied

- **One BLAKE3, declared** (altitude 1, reuse 2): both specs reached `@noble/hashes` through
  `../packages/protocol/node_modules/...` (and the first netsim draft through the pnpm store), a path pnpm's layout
  can move. `@noble/hashes` 2.4.0 is now a frontend devDependency, the version and integrity already locked for
  packages/protocol (no new package; `pnpm add --offline`). The product's own BLAKE3 is not reused on purpose: the
  tests check it independently.
- **Shared byte and digest helpers in e2e/disk.ts** (reuse 1, 2, 7; simplification 1; efficiency 1): `seededBytes`
  (one xorshift32 generator; netsim built 4 Mi boxed numbers through `Array.from`), `digestsOf` (SHA-256 and BLAKE3),
  `readBytes` (the binary twin of `readDisk`), `holdsBytes` (size first, so a poll reads a 4 MiB file only once it may
  match; efficiency 2, 7, 8).
- **fm1b.spec.ts** (simplification 2-4, efficiency 6-7): project folders resolved once after the join, not by a
  `projectDir` poll at each use; E2E-1 compares Bob's digests with Alice's disk once per file (the extra pair against
  the written bytes was the same check); one `keptLogos(dir)` for the suffixed copies.
- **blobsPass** (simplification 5, 7, 8; efficiency 3, 4): one `links()` reading per sample; `relayDownBeforePublish`
  is `tDown > 0` (the cut precedes the publication by construction, so the comparison added nothing); B1 builds rows
  and derives both `ok` and the text from them, comparing digest objects with `isDeepStrictEqual`; the three project
  folders and the security-event count come from one list of names. The file bytes derive from the run's seed.

## Set aside

- Lifting `status(p)`, `keepMine` and the join sequence into helpers.ts (reuse 3, 5, 6): the same inline code lives in
  eight earlier specs (fm1a, ed1, save, si2…); a shared helper is a cross-spec cleanup outside this diff, and
  `joinAs` does not open the « Partager » panel this join needs.
- `mkdtempSync(tmpdir())` (reuse 8, altitude 6): every e2e job runs under scripts/heavy.sh, which gives it its own
  TMPDIR on disk (heavy.sh « Each job gets its own TMPDIR, on disk »), removed when the job ends, so these folders are
  neither in RAM nor left behind. Applied from it: the explicit `home:` of Alice's instance is dropped, since
  `startInstance` makes the same temporary profile when none is given.
- Bob's and Carol's waits in parallel (efficiency 5): Carol's poll ends at once (measured 0.0 s after Bob, both
  seeds); no time to gain.
- The `blobs` variant as its own `test(...)` with a shared three-device setup (altitude 3): the frozen gate runs it as
  scenario 8's variant through run.sh, and the setup it shares is scenario 8's; a refactor of the scenario outside the
  block.
- `NETSIM_DOCS_<WHO>` exported by run.sh (altitude 4): the docs layout `<run>/<who>-docs` is already derived the same
  way by the scenario's other helpers; one more variable would duplicate it.
- A peer name in the link metrics instead of inferring Alice from the single relayed link (altitude 5): product code
  for a test; the inference is asserted (exactly one relayed link, with a peer id, else « metrics missing »).

## Verified

- e2e criterion of gates/FM1b-2c.toml after the changes: « fm1b.spec.ts well formed », « FM1b2-E2E-1 to 3 passed on
  Chromium ».
- netsim criterion before the changes: both seeds strict, C1 and B1-B3 pass (Bob 1.0 s and 31.2 s after the
  publication, 0 of 2 and 0 of 32 readings with a link to Alice, 0 security events); rerun after them below.
- Biome clean on the changed files.
- netsim criterion after them: both seeds strict, C1 and B1-B3 pass (71 s each).
- After the code review's fixes (gates/FM1b-2c/REVIEW.md): e2e criterion green; netsim both seeds strict, C1 and
  B1-B3 pass, `blobs` = aliceGoneMs 31201 / 31203, publishMs 31203 / 31204, aliceLinkSamples 0 of 32, securityEvents 0.
  A run in between was red for its own measure: the publication was timed before the files were written and
  Alice's departure from the start of the wait, so both came out equal to the millisecond; both are now measured
  from the cut, the publication once both files are in her folder.

## Residual

- **A relayed blob can wait 30 s** (→ FM1b-4). In both seeds of the second run Bob held the files 31.2 s after the
  publication (the first run: 1.0 s and 31.2 s). Cause, from the code and spec BN-7/BN-8: Bob asks Carol before
  Carol holds the blob, Carol answers `missing`, the blob goes « en attente d'un détenteur », and it is asked again
  only when a peer connects or after `retryNoPeer` (30 s, internal/app/files.go); « Aucune annonce de détention
  (HAVE) n'est envoyée ». It is within B2's bound of 120 s and the spec's design, but a joiner waiting 30 s for an
  image a connected peer got a second later goes against W111. Options to weigh, with a measure: a growing wait
  (1, 2, 4… up to 30 s) in place of the fixed one, local and without a protocol change; or a holder announcement
  like Bitswap's HAVE, which BN-7 excludes today.

## Candidate run 49467281147: red on persistence.spec.ts

Shard e2e-3 (WebKit) failed « what is typed lands in main.typ and survives a fresh browser and a second process »,
twice (retry), and it failed on Chromium here too; `main` is green on it. Bisected (FM1b-1 caebf20 green, FM1b-2a
41ebbf7 red): the test started a second process over the folder of Alice's instance while she still ran. FM1b-2a's
lease (spec §14 point 8, choice 20) makes that second process exit at once with `exitProjectBusy` (5), so
`startInstance` waited its 30 s for a `/health` that never came. The product is right; the test relied on two
processes sharing one folder. Fix, test only: the test runs its own instance, checks that a concurrent second process
is refused with code 5 (`launchAgain`, the lease end to end), stops it, then starts the second process over the same
folder and reads the text back. No assertion dropped: every one of the old test stays, and the refusal is new (a
build without the lease would start the second process, `launchAgain` would kill it after 10 s, code null: red).
Review of the change (reuse: `launchAgain` and `startInstance` of instance.ts; `mainTyp`/`onDisk` take the docs folder
with Alice's as default, so the RT1 test is unchanged): nothing else to simplify. persistence.spec.ts: 2 passed on
Chromium (27.9 s).
