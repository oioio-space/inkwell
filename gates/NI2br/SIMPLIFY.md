# NI2br /simplify review

Reviewer: four Sonnet reviewers (reuse, simplification, efficiency, altitude) on the full diff, findings triaged and
the result re-read by the Opus integrator, 2026-12-08; cross-family code review before it: `REVIEW-code.md`.

Diff: `internal/transport/p2p/{inbound,scope,stream}.go` (receiver restart on loss, R-E3 drop restart, discarded
successor closed), `frontend/src/net/{WailsNetworkAdapter,admission,simnet}.ts` (welcome from an announced peer ends
its epoch, kept arrive re-armed, monotonic clock), tests (`ni2br_test.go`, `ni2br_internal_test.go`,
`internal/app/ni2br_test.go`, `receiver-restart.test.ts`, `restart-resends.test.ts`, existing tests moved to P-18),
mutant catalogues (`ni2br.mutants.toml`, `scripts/netsim/mutants.toml` NR1-NR6), spec §8.7.5.

## Applied

- `endIsLoss` lists the clean ends (EOF at a frame boundary, OK, the node's own close) and counts every other end,
  a future one included, as a loss: the safe default of P-18 (a spurious restart costs one epoch, a missed one is a
  silent loss).
- `await` returns `(ps, prefix, end)` (the bool was derivable); `serveInbound` makes one `restartOnLoss` call.
- One `endOf(ctx, closed)` decides node close versus connection loss for `await`'s loop, its tail and `deliverEnd`,
  so the precedence is written once.
- `dropQueuedLocked` takes no lane flag: the peers owed a restart come from the sync queue only (spec §8.1: the bulk
  requester repairs), without one append per dropped frame.
- `resyncPeer(peer.ID)` serves `Resync` and the receiver restart: no name round trip.
- Tests: `rawHostOn` split out of `rawHostWith` (the copy `rawOn` removed), `nameFromSeed` shared, `untilFake` in
  `testkit.ts` used by `receiver-restart.test.ts` and `enforcement.test.ts`.
- `enforcement.test.ts` « un lecteur forge » runs on fake timers: the forger's AH-3 cooldown elapses by advancing the
  clock instead of 30 s of real time (92 s → 12 s for the file); every assertion and bound unchanged.

- After the first full gate (regression red on `TestSyncOrder/drain_replace_reconnect`, 25/200 before any fix):
  the test sent inside a's restart window (`Send` answers unknown peer before PeerUp, as specified); it now waits
  until a holds b announced and asserts that at least one side restarted (only the side that saw the loss restarts in
  Go; the webview handshake restarts the other). The traces also showed a production race: a Resync whose stream was
  lost between its read of `ps.out` and `lostOut`'s lock lost its restart; `lostOut` now leaves it owed
  (`resyncOwed`, announced by the next opening, as OB-6 does with no stream), test
  `TestNI2brResyncOnStaleStreamStaysOwed` (red 4/6 cases before), spec sentence added. 300/300 runs after.

## Set aside

- `restartPeer` keeps its live-connection scan: `Resync` checks only `ps.connected`, and the last-connection-closed
  case needs the real check.
- The reset of a stream that carried nothing is not read as clean on the receiver (altitude finding 6): the receiver
  cannot know whether unread bytes were in flight when the reset arrived; only the sender knows, so the sender closes
  a successor it never wrote on (`swapOut`).
- R-E3's restart stays at the drop site: the frames it drops were already read off the stream, so the stream-end
  hook cannot see them.
- The staleness guard (`sessionMark`) and the live-connection check stay with the receiver's restart rather than in
  `Resync`, whose other callers (OB-6) have other semantics.
- The retry timer is not scheduled from the token's due time (`pendingDueIn`): the re-arm while the `arrive` is kept is
  the behaviour the model pins (`RetryRearm == "kept"`), and NR mutants target it.
- `ReadEnd.IsLoss()` in `syncack`: the classification is the transport's rule, not the codec's; the explicit clean
  list above gives the safe default.
- The fault-file reader shared between `internal/app` and `internal/transport/p2p`: two build-tagged files of 26
  lines; sharing needs a new package for test hooks only.
- Further test-stub merges (`ni2brConn`/`closableConn`, `ni2brHost`/`openRecordingHost`, the three `device()`
  wirings): each needs a field added to an existing stub that other tests use; kept separate to stay inside the diff.

## Verified

- Every NI2br criterion command rerun after the fixes: go-named (`-race`, twice), go-mutants (R1-R10 killed, R1-R4,
  R6, R9 re-patched with the same ids and meaning), ts-named (23.6 s for `src/net`, cap 90 s), ts-mutants
  (`mutants.py --check` 0 problems, NR1-NR6 caught), lint, pregate, spec, regression; svelte-check 0 errors.
- `TestOB6ResyncWithNoStreamIsAnnouncedByTheNextOpening` `-count=100`: 0 failures (about 7 % before the `swapOut`
  close).
- Mutation of `protocol/*`: no `protocol` package touched.

## Follow-up after the push failed (fe:check under load)

- Cause: a second epoch at simultaneous connect (a `welcome` answering our own `arrive` runs `#gone` after the
  crossing `arrive` announced the peer) ends a `repo.find` in flight as unavailable. Traced in `obs.test.ts`. → NI2bw
- Applied: 12 tests wait for the handshake round (`net.settle()`, the existing helper) before their first `find`.
  No assertion or bound changed. Reuse, simplification, efficiency: nothing to change (one existing helper, one line
  per site). [done]
- Altitude: this does not fix the product. The root fix (one epoch per connection, §9.3 and its model) is block
  NI2bw in `PROGRESS.md`, the next block. → NI2bw
