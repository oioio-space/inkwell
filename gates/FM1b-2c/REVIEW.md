# FM1b-2c — gate review before the freeze

Complete tier (automatic writes on several devices): cross-family review of `gates/FM1b-2c.toml` before its freeze.
Reviewers: Nemotron Ultra (OpenRouter free, opencode, read-only, worktree only) and a blind Opus agent, same brief
(archived with the raw answers in `~/inkwell-archive/2026-12-15/FM1b-2c/`).

## Round 1 (2026-12-15, draft red on 508984d)

Both REJECT.

Opus, applied:
1. Major. The github criterion compared the branch prefix `candidate/fm1b` case-sensitively, while
   `scripts/candidate.sh` keeps the case typed (`candidate/FM1a2` and `candidate/fm1a2` both exist on origin): now
   compared in lower case, and the header names the invocation.
2. Major. `TestForgedSliceFromAuthorRefused` (internal/app) runs in `INKWELL_HOST_TESTS` and lands in
   `go-test-json-tier-n`, never in `go-test-json-checks` (ci.yml:16, 419): both artifacts are read.
3. Major. B2 did not prove the bytes came through Carol: scenario 8 routes Alice-Bob through the relay
   (netsim.spec.ts « A-B relayed »), so cutting « the Alice-Bob link » was undefined. Now `topology.sh relay-down`
   before Alice publishes (mesh mode: the relay is their only path), and the result file carries
   `blobs.relayDownBeforePublish`, `blobs.aliceLinkSamples` 0 over `blobs.samples` >= 1 readings of Bob's links,
   read by the gate.
4. Minor. B3 had no measure: now the count of `blob: peer misbehaved` and `blob: peer dropped` (internal/blob
   `misbehaved`, the app's logger, checked in internal/app/files.go) in every instance's log, `blobs.securityEvents` 0.
5. Minor. The test body capture ran to the first column-0 `});` and the hashes were word matches: the body now ends at
   the next `test(` or end of file, and E2E-1 must hold an `expect(` on each of sha256 and blake3.
6. Minor. The fixed-wait scan skipped helpers already on main: it now scans every line the block adds under
   frontend/e2e (diff from the merge base with main, plus untracked files).
7. Minor. The same-tree check ignored uncommitted files: `git status --porcelain` outside gates/ and docs/ must be
   empty.
8. Minor. « the runner's ext4 »: the checks job runs in a container; the claim is now « the runner's file system », and
   a skip of the native exchange test fails the criterion.

Nemotron, applied: the loose body capture and the fixed-wait scan (Opus 5 and 6). Set aside:
- « netsim unmeetable, the `blobs` variant does not exist »: that is the stated red reason; the block writes it.
- « the same tree outside gates/ and docs/ admits stale runs or main »: equal trees mean equal code, the first run on
  that code is the one judged, and main is excluded by the branch filter.
- « a new dispatch after a failure gets attempt 1 »: only the first completed run on this tree counts, so a later
  dispatch is never accepted.
- « duplicate build inside netsim »: kept, so the exclusive criterion stands alone on `--resume`; the cap is honest.
- « no measure of fm1b.spec.ts or the blobs variant »: they do not exist before the code; the header rule (a time
  above half its cap re-splits) applies at the gate.

## Round 2 (2026-12-15)

Opus: REJECT. The round-1 fixes hold, and it agrees with the Nemotron set-asides (ci.yml never runs on a candidate
branch other than by dispatch; same rule as gates/E2E4b.toml). Applied:
1. Major. B2 sampled Bob's links from the cut, while the stale Alice-Bob circuit may live up to 60 s after
   `relay-down` (clause C2's own bound, netsim.spec.ts « <= 60 s after relay-down »): an honest pass would be red for
   the wrong reason. Now the pass waits until Bob's links lose Alice (<= 60 s), then Alice publishes, and sampling runs
   from the publication to Bob's arrival; the gate reads `blobs.aliceGoneMs` <= 60000 and below `blobs.publishMs`.
   A relayed link counts as a link.
2. Minor. The fixed-wait scan missed wrappers: `sleep(` and `delay(` are matched too.
3. Minor. The shards' browser was assumed: each report's `config.projects` must be « webkit » alone
   (playwright.config.ts lets an environment variable override it).
4. Minor. The hash checks could be met by a comment: comments are stripped and the `expect(` must end in
   `toBe`/`toEqual`/`toStrictEqual`.
5. Minor. `PROGRESS.md`, excluded from the same-tree check, is now named in the comment.
6. Minor. Go results are keyed by (package, test).

Nemotron: ACCEPT. Its « major » is the stated red reason (the `blobs` variant and its measures are the block's code);
its minors confirm the branch case and the kept duplicate build; the fixed-wait patterns it names are matched.

Freeze: after round 2, with every round-2 finding applied; the quick criteria rerun red for their stated reasons and
the netsim judge rerun on the 2026-12-15 result files (red: no B1-B3, `blobs` measures absent).

# FM1b-2c — code review after the smoke

Same reviewers (blind Opus, Nemotron Ultra), read-only, on the block diff from the freeze commit 1df3f74.

## Round 1 (2026-12-15)

Both REJECT, on the same major. Applied:
1. Major (both). E2E-3 did not pin the order: Bob's own outside edit raises his two-choice banner before Alice's
   version reaches him, so the click could set aside his file against E2E-2's version, Alice's then arriving as a
   plain write: the case the test is named for (her version held on arrival, then « Prendre la leur ») never ran.
   Now `startInstance` takes a `log` file (frontend/e2e/instance.ts), and E2E-3 waits for Bob's
   `file of hers at a blob path, not replaced … path=logo.png` (internal/app/files.go, the held-on-arrival branch)
   and checks his file still holds his bytes before clicking.
2. Minor (Opus). « Nothing of his published » had no barrier: Bob now writes `after.txt` once the copies are settled,
   and the check runs after it reached Alice's disk.
3. Minor (Opus). « One node » was checked per path: no other `logo*` row on either side.
4. Minor (Opus). A failed reading of Bob's links counted as « Alice absent »: failed readings are counted apart and
   B2 requires none.
5. Minor (both). `topo("relay-up")` outside a `finally`: the cut, the publication and the waits are in
   `try { … } finally { topo("relay-up") }`.
Set aside:
- Opus 6, « staged `.fm1b-*` files left in Alice's docs root »: `renameSync` moves the staged file; nothing is left.
- Nemotron 2, « E2E-1 compares against Alice's disk, not the written bytes »: `holdsBytes(bobFile(name), want)`
  compares Bob's file with the constants first; the digest pair then compares the two disks.
- Nemotron 4 (kept-name regex), 5 (BN-5's losing replacement: proved in FM1b-2b's Go tests, not this e2e), 6
  (4 MiB reads: `holdsBytes` reads only once the size matches), 7 (the 30 s residual is filed under FM1b-4 in
  PROGRESS.md, where its gate will be written).

## Round 2 (2026-12-15)

Both ACCEPT; the round-1 major and minors hold, and every round-1 set-aside is confirmed. Opus minors, set aside:
- the held-on-arrival log line names the path, not the version (fix offered: log the hash); and B2 infers « the
  bytes came from Carol » from sampled link absence (fix offered: a log line naming the serving peer). Both are
  product log changes for a test: the order E2E-3 now waits on, the file still holding his bytes when it arrives,
  and the topology (relay down, symmetric NATs, Alice gone from Bob's links before the publication) carry the proof;
- the `after.txt` barrier orders document changes, not a later blob fetch on Alice's side: the final check reads
  Alice's file after it, and a fetch of Bob's bytes would need his claim to win, which no step of his makes;
- `publishMs` takes an epoch-sized value when the cut never ran: the gate then fails on `relayDownBeforePublish`.
Opus also notes the arrival is bimodal (1.0 s or 31.2 s): filed with the 30 s residual under FM1b-4, to measure as
a distribution. Nemotron's three minors need no change (its own words).
