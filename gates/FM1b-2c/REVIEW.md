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
