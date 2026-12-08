# NI2br Code Review — Correctness Defects Against Rule P-18

**Rule P-18 (NI2br):** "Whoever sees a loss restarts its own session; the handshake restarts the other side."

---

## 1. BLOCKER: Bulk lane frame drops incorrectly trigger sync restart

**File:** `internal/transport/p2p/scope.go` (lines 1585–1590, 1602–1622)  
**Hunk:** `dropQueuedLocked` returns peers for both sync and bulk queues; `Expect` calls `restartPeer` for all.

**Scenario:**  
R-E3 closes a connection whose expectation changed. It drops queued frames from **both** sync and bulk lanes. `dropQueuedLocked` collects the peer ID for every dropped frame (sync + bulk) and returns the deduped list. The caller then invokes `restartPeer` for each peer, which calls `n.Resync(name)` — a **sync-session** restart.

**Why it breaks P-18:**  
Spec §8.1: "The bulk lane is outside the rule: its requester repairs." A bulk frame drop must **not** cause a sync restart. The sync restart is wasteful (extra Automerge exchange per shared document) and violates the layering: the bulk requester should re-request, not the sync protocol.

**Confidence:** High — the code explicitly iterates `n.bulk.queue` and adds peers to `lost` (line 1613, 1618–1619). No lane check exists.

**Test gap:** `TestNI2brRuleCloseDropRestarts` only queues a sync Message frame. No test covers bulk-frame drops.

---

## 2. MAJOR: Discarded acknowledged successor assumes no peer data — silent loss risk

**File:** `internal/transport/p2p/stream.go` (lines 1641–1647)  
**Hunk:** `swapOut` discards successor stream `s` with `s.Close()` (FIN) instead of `s.Reset()`, assuming "Nothing was written on s".

**Scenario:**  
1. Sender opens new stream `s`, peer acknowledges it (ACK received).  
2. Before sender installs `s` (in `swapOut`), session moves on (new connection, new stream).  
3. Sender calls `swapOut`, sees `ps.out != old`, discards `s` with `Close()` (FIN).  
4. **Peer may have already written data on `s`** after its ACK — the protocol permits this.  
5. Peer's data is lost; sender reads FIN (clean end), **no restart** triggered.

**Why it breaks P-18:**  
The peer (receiver of the FIN) sees a clean stream end (`ReadEOF` → `endIsLoss=false`) and does not restart. The sender never reads the data. Silent data loss.

**Confidence:** Medium-High — the comment claims "rien n'y a été écrit" but the protocol does not forbid peer writes on an acknowledged stream before the sender installs it. The test `TestNI2brDiscardedSuccessorEndsClean` only verifies no restart; it does not verify data wasn't lost.

---

## 3. MAJOR: `endIsLoss` classifies `ReadDeadline` as loss even for never-announced peer

**File:** `internal/transport/p2p/inbound.go` (lines 658–673)  
**Hunk:** `endIsLoss` returns `true` for `syncack.ReadDeadline` with comment "given up at UpWait: the peer was never announced".

**Scenario:**  
An inbound stream waits for its turn (`UpWait`), the lifecycle deadline expires, `await` returns `ReadDeadline`. `restartOnLoss` sees `endIsLoss=true` and calls `restartPeer`. `restartPeer` checks for live connections and returns early if none — but the peer **was never announced**, so it has no `peerState`, no session, and no live connection (the stream's connection may still exist but the peer isn't admitted). The restart attempt is spurious.

**Why it breaks P-18:**  
Spurious restart costs one sync epoch (OB-6 pacing, Automerge exchange). The rule says "whoever **sees a loss** restarts" — a deadline on an unannounced peer is not a loss of the peer's making; it's a local policy timeout.

**Confidence:** High — the code path is explicit. The guard in `restartPeer` (live connection check) prevents actual `Resync` but the attempt is still made.

**Test gap:** No test for `ReadDeadline` on unannounced peer. Mutant R3 only tests "stream waiting its turn restarts nothing" by no-oping `restartOnLoss` entirely, not by checking the `ReadDeadline` classification.

---

## 4. MAJOR: `deliverEnd` misclassifies mid-frame truncation (`io.ErrUnexpectedEOF`) as clean `ReadEOF`

**File:** `internal/transport/p2p/inbound.go` (lines 801–813)  
**Hunk:** `deliverEnd` returns `ReadEOF` for `errors.Is(err, io.EOF)`. `io.ErrUnexpectedEOF` (mid-frame FIN) is **not** `io.EOF`, so it falls through to `readEnd(err)`. **But** `readEnd` is not shown in the diff; if it does not explicitly handle `io.ErrUnexpectedEOF` as a loss, the truncation becomes a silent data loss.

**Scenario:**  
Peer writes a full frame, then half a second frame, then `CloseWrite()` (FIN inside frame). Reader calls `frame.ReadReserve`, gets `io.ErrUnexpectedEOF`. `deliverEnd` passes it to `readEnd`. If `readEnd` returns `ReadOK`/`ReadNodeClosed` (not a loss), `endIsLoss` returns `false`, no restart.

**Why it breaks P-18:**  
Spec §8.7.5: "A FIN inside a frame is no clean end... so it is a loss." Test `TestNI2brFinInsideFrameIsLoss` expects a restart. **If `readEnd` is correct, the test passes; if not, silent loss.** The diff does not show `readEnd` changes, so correctness depends on pre-existing code not reviewed here.

**Confidence:** Medium — hinges on unseen `readEnd` implementation. Mutant R6 only tests `ReadEOF` boundary, not `ErrUnexpectedEOF`.

---

## 5. MINOR: `restartOnLoss` sessionMark comparison race — duplicate restarts on concurrent losses

**File:** `internal/transport/p2p/inbound.go` (lines 625, 680–691)  
**Hunk:** `opened := n.sessionLocked(p)` captured under `n.mu`, later compared `n.sessionLocked(p) == opened` under `n.mu` again.

**Scenario:**  
Two inbound streams from the same session end in loss concurrently (e.g., connection lost). Both capture `opened` with same `downs` count. Both see `current == true` and call `restartPeer`. Both trigger `Resync`. The `downs` counter increments only when the restart's PeerDown is processed (asynchronously), so both see the same value.

**Why it breaks P-18:**  
Two restarts for one loss event. The model allows bounded duplicates (`RestartsBounded`: three `#gone` per own restart) but the code has no explicit deduplication. Under load, this could exceed the bound.

**Confidence:** Medium — the race window is real; the model assumes pacing bounds it, but the code lacks a guard (e.g., "already restarting" flag on `peerState`).

---

## 6. MINOR: Webview `#schedulePending` re-arms timer indefinitely for kept `arrive` with no peer activity

**File:** `frontend/src/net/WailsNetworkAdapter.ts` (lines 94–103)  
**Hunk:** Timer callback re-schedules itself if `this.#admission.kept(from)` is true.

**Scenario:**  
Peer sends `arrive`, budget refuses, `arrive` kept. Timer fires every 20s, sees `kept==true`, re-arms. Peer never sends another `arrive` (e.g., crashed, or network partition). Timer runs forever.

**Why it breaks P-18:**  
Resource leak (timer never stops). Not a correctness violation of the sync rule, but a liveness/DoS issue. The plan says "the retry is re-armed while the `arrive` is kept" — intentional, but no bound when peer is gone.

**Confidence:** High — code is explicit. Mitigated by connection close cleanup (not shown in diff).

---

## 7. TEST GAP: No test for bulk-lane frame drops NOT triggering sync restart

**Expected:** A test in `ni2br_internal_test.go` or `ni2br_test.go` that queues bulk frames, triggers R-E3 close with another connection alive, and asserts **no** `PeerDown`/`PeerUp` for that peer.

**Why it matters:** Without this test, defect #1 passes CI. The mutant R4 ("R-E3's drop restarts nothing") would be killed by existing tests (they expect a restart for sync frames), but a bulk-only drop test is missing.

---

## 8. TEST GAP: No test for multiple concurrent losses on same session (RestartsBounded)

**Expected:** A test opening multiple streams on one connection, losing the connection, and verifying ≤3 restarts (per model's `RestartsBounded`).

**Why it matters:** Defect #5 could allow unbounded restarts under concurrency. Current tests (`TestNI2brReceiverRestartsPaced`) serialize resets.

---

## 9. TEST GAP: No test for `welcome` from unannounced peer

**Expected:** A scripted-socket test delivering a `welcome` before any `arrive`, verifying the peer is announced once (no `#gone`, no down/up cycle).

**Why it matters:** The new `#acceptHandshake` logic processes welcomes from unannounced peers (no early return). Behavior should be "announce peer, no `#gone`". Not tested.

---

## 10. TEST GAP: No verification that `readEnd` classifies `io.ErrUnexpectedEOF` as loss

**Expected:** A unit test for `readEnd(io.ErrUnexpectedEOF)` → `ReadReset` (or equivalent loss code).

**Why it matters:** Defect #4 hinges on this. `TestNI2brFinInsideFrameIsLoss` is an integration test; a unit test isolates the classification.

---

## Summary Table

| # | Severity | File | Defect |
|---|----------|------|--------|
| 1 | **Blocker** | `scope.go` | Bulk drops trigger sync restart (violates §8.1) |
| 2 | **Major** | `stream.go` | Discarded successor FIN assumes no peer data — silent loss |
| 3 | **Major** | `inbound.go` | `ReadDeadline` on unannounced peer = spurious restart |
| 4 | **Major** | `inbound.go` | `deliverEnd` may misclassify mid-frame FIN (depends on `readEnd`) |
| 5 | Minor | `inbound.go` | Concurrent losses → duplicate restarts (no dedup) |
| 6 | Minor | `WailsNetworkAdapter.ts` | Indefinite timer re-arm for dead peer |
| 7–10 | Test gaps | — | Missing tests for bulk lane, concurrent losses, unannounced welcome, `ErrUnexpectedEOF` classification |

---

## Recommendations

1. **Fix #1:** In `dropQueuedLocked`, only collect peers from `n.sync.queue`. Bulk lane drops are handled by the requester.
2. **Fix #2:** In `swapOut`, either (a) verify `s` has no unread data before `Close()`, or (b) use `Reset()` and accept the spurious restart (safer per end-to-end principle).
3. **Fix #3:** In `endIsLoss`, return `false` for `ReadDeadline` (or add a "peer was announced" check in `restartOnLoss`).
4. **Fix #4:** Verify `readEnd` returns a loss code for `io.ErrUnexpectedEOF`; add unit test.
5. **Fix #5:** Add `restarting` flag on `peerState` to deduplicate concurrent `restartOnLoss` calls.
6. **Fix #6:** Cancel pending timer when peer connection closes / `#gone` is called.
7. **Add tests** for gaps #7–10.