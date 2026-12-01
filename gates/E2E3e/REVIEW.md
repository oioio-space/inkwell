# E2E3e — cross-family reviews before the freeze (2026-12-01; Gemini's quota spent, OpenRouter per method v2)

## Round 1 — the plan (deepseek/deepseek-v4-pro, 0.048 USD)

The handling of each finding is in the plan's « Review » section (F1–F10).

**Findings (severity per defect, no praise)**

1. **Overflow still judges a peer from its queue, cutting honest slow peers.**  
   OB‑1 states “the router never judges a peer from its queue: no count, no timer”, yet the 4 MiB bound triggers a Resync when exceeded. If the link is genuinely slow (but not dead) and presence messages are not conflated (E2E3f deferred), the queue fills with ephemeral traffic and the honest peer is resynced—the very “cut” that the root cause meant to eliminate. The plan itself admits “reachable only when the webview produces 4 MiB more than the link takes; … once presence is conflated (OB‑4)”. Until OB‑4 lands, a slow peer can still be punished.  
   **Severity:** High.  
   **Fix:** Include presence conflation (OB‑4) in the same slice, or exempt presence messages from the byte budget entirely, making them lossy at the outbox level so they never provoke overflow. If deferral is mandatory, state the limitation in the spec and add back‑pressure from the router to the webview for presence overload instead of resyncing the peer.

2. **Removal of `hold`/`isHeld` enables resource‑exhaustion and resync storms.**  
   With `Node.Reset`, `held`, `isHeld`, and `resetBackoff` deleted (OB‑5), a malicious peer that intentionally stops reading—or that repeatedly triggers overflow—can reconnect instantly, causing tight loops of “overflow → Resync → PeerDown/PeerUp → new connection → overflow”. Each loop replays the sync protocol, amplifying bandwidth and CPU. The old hold dampened this; the new design has zero cooldown.  
   **Severity:** High.  
   **Fix:** Introduce a per‑peer resync rate‑limiter (e.g., at most one full Resync per 10 s) or a short admission cooldown after a Resync (distinct from the removed “reader” hold) that is based on the number of recent resyncs, not on a generic count of pending messages. The transport’s dial backoff (`dial.go:19‑22`) does not apply because Resync keeps the same connection.

3. **Overflow on a second large message cancels the in‑flight write and resyncs, risking a resync loop.**  
   The LARGE lane admits “one object at a time”. When a second oversized message arrives while the first is still being written, the plan empties the outbox, cancels the current write, and calls `Resync`. The sync protocol will re‑send the first message, which may again coincide with a second arrival, repeating the cycle.  
   **Severity:** Medium.  
   **Fix:** Instead of overflowing, **drop** the second oversized message (log + `resets` counter) and let the transport’s write idle rule or the sender’s retry handle it. Overflow should be reserved for when the *inline* byte budget is truly exhausted, not for LARGE‑lane contention. If this is too rare to matter, document why.

4. **The 4 MiB aggregate bound per peer conflicts with the credit‑per‑locus design (spec §16.2).**  
   Spec §16.2 states “au plus 1 message en attente de crédit par (pair, document)” and “16 Mio (impl.)”. The plan’s single `InlineWindow` of 4 MiB lumps all documents together. During initial sync of many documents, the sum of pending changes can easily exceed 4 MiB, causing overflow that resets the peer even though each document’s credit window is still open.  
   **Severity:** Medium.  
   **Fix:** Either increase the peer‑level byte budget to a multiple of `InlineWindow` (e.g., 16 MiB, matching the old impl limit) or track the bound per‑document / per‑credit scope, summing only messages that are being sent ahead of credit. Align with the spec’s existing “16 Mio” implementation note.

5. **Spec §10.3 and §16.3 updates include presence conflation that is not implemented in E2E3e.**  
   The plan’s “amend spec §10.3, §16.3, Annex A.1” reflects the final state (OB‑4). In E2E3e, presence is still sent as ordinary relayed messages, not coalesced by key, yet the spec text “coalescée par Go … la plus ancienne remplacée” would be inaccurate.  
   **Severity:** Medium.  
   **Fix:** Split the spec diffs: for E2E3e remove `outboxDepth` language, add the overflow rule, and state that presence is un‑coalesced and counted toward the byte bound; defer the conflation paragraphs to E2E3f. A gate check on spec conformance should verify that every claim about the implementation is true at this slice.

6. **Netsim coverage does not exercise presence‑flood overflow on a slow link.**  
   Scenarios 7, 6, 2 check sync under slowness but do not inject a burst of ephemeral messages sufficient to hit the 4 MiB bound in the absence of conflation. The defect that an honest peer can be resynced by presence overload is untested.  
   **Severity:** Medium.  
   **Fix:** Add a netsim scenario (or extend existing) that sends e.g. 200 cursor updates/s to a 1 KiB/s link and asserts `resyncs == 0`. This test can be gated behind the conflation slice, but a placeholder with a known failure comment ensures the gap is visible.

7. **`TestOB1BurstNeverResyncsAnHonestPeer` may violate the 4 MiB bound without noticing.**  
   The test sends 10 000 messages to a peer and expects no resync. In the new design, if the test’s message payloads are larger than ~ (4 MiB/10 000 − 64) ≈ 355 B, the queue overflows and the test fails for the wrong reason. The plan does not bound the payload sizes.  
   **Severity:** Low.  
   **Fix:** Explicitly set the test payloads to a size that keeps the total ≤ 4 MiB (e.g., 100 B each), and document the chosen size. Alternatively, make the test adapt to the bound by computing the maximum safe number of messages.

8. **TLA+ model may already assume presence conflation, missing the E2E3e defect.**  
   The model includes presence keys and a `RingOldest` mutant; it likely models OB‑4. Without a configuration that disables conflation, the `HonestNoResync` invariant will hold even though the real E2E3e code can break it. The match between model and code is therefore incomplete.  
   **Severity:** Low.  
   **Fix:** Add a model configuration (`BridgeOutboxNoConflation`) that treats every message as a plain payload (no key dedup), and check that `HonestNoResync` *fails* under a presence burst. This proves the model can detect the defect that conflation fixes.

9. **Cancelling the outbox’s write‑in‑progress may leave the stream replacement in a torn state.**  
   When overflow is detected, `enqueue` cancels the outbox context (implied) to stop the writer goroutine. The writer may be in the middle of `frame.WriteProgress`; its cancellation triggers `sendFailed` which replaces the stream. However, the cancellation and the `Resync` call are not serialised, so two concurrent stream replacements could race, or the old stream’s resources (libp2p, yamux) may not be fully unwound before the new one is created.  
   **Severity:** Medium.  
   **Fix:** Route the overflow through a single goroutine per peer (e.g., the outbox writer) that enters a “draining” state, refuses new messages, finishes or aborts the current write, and then calls `Resync`. The router’s `enqueue` merely signals the outbox to drain.

10. **Removal of `isHeld` may unintentionally weaken admission for peers that should be temporarily barred.**  
    `isHeld` was used in `admitted` (line 774) to keep a reset peer out. Deleting it means a peer that was just dropped for misbehaviour (e.g., GOAWAY) can reconnect immediately. While Drop/GOAWAY have their own path, other callers (if any) that relied on the hold to prevent re‑entry lose that safeguard.  
    **Severity:** Medium.  
    **Fix:** Audit all admission paths: replace `isHeld` with a more targeted block for peers that have triggered an overflow or a transport failure recently (e.g., keep a set of “recently problematic” peers with expiry). This preserves the “no hold for slowness” principle while preventing abuse.

Each of these findings has a concrete fix. Implementing them will align the plan with its stated guarantees and avoid regressions.

## Round 2 — the revised plan, the gate and the model (deepseek/deepseek-v4-pro, 0.025 USD)

**Findings** (severity, concrete fix; file and line from plan/gate/model excerpts)

---

**1. (High)** The plan leaves the webview’s `#scheduleReset` (WailsNetworkAdapter.ts:360,559,566) “untouched”, but the gate never checks that this inbound‑admission reset does not fire when the bridge outbox fills under the new rules. A slow‑reading honest peer could still be cut by the webview, re‑introducing the defect.
→ **Fix**: Add a Vitest or Playwright E2E case that fills the outbox without causing a transport cut, and assert that no PeerDown/PeerUp is emitted from the webview side.

**2. (Medium)** The static criterion (gate line 212‑213) searches only for the exact strings `outboxDepth`, `isHeld`, `Resetter`, `Node.Reset`. A hold/reset under a fresh name (e.g. `held`, `admitBlock`) would pass. The code‑mutant `RefuseWhileHeld` guards against admission reading the cadence, but not a new non‑cadence‑based refusal.
→ **Fix**: Forbid any token containing `held` or `hold` in `internal/transport/p2p/` and `internal/bridge/` via the static check, or add a test that repeatedly opens a stream during the cadence and confirms admission never fails.

**3. (Low)** The E2E log filter (`e2e` criteria lines 269, 283) uses the pattern `does not read|overflow|refus|resetting`. A refusal logged as “peer not admitted” or “backoff” would be missed.
→ **Fix**: Extend the regex to `does not read|overflow|refus|resetting|backoff|not admitted`, and assert that the count of `admitted` lines matches expectations.

**4. (Medium)** Netsim scenario‑7 seeds are limited to “1 2 3” (gate line 301). Rare resync interleavings on a slow relay may not appear in only three seeds, even though the TLA+ model claims absence.
→ **Fix**: Increase seeds to 10 or run a randomised exploration for a longer period; or formally prove that the implementation refines the model (not done today).

**5. (Medium)** The code‑mutant catalogue (excerpt lines 26‑27, `M‑PresenceAsSync`) does not include a mutant where presence overflow (hitting its own bound) is incorrectly treated like sync overflow and triggers a resync. A coding mistake could escape if the test `TestOB3PresenceBurstOnASlowLink` only checks for no reset/cut, not specifically that no `owed` is set.
→ **Fix**: Add a mutant `PresenceOverflowResync` that sets `owed` when `PresIn` reaches bound, and ensure `TestOB3PresenceBurstOnASlowLink` (or a new assertion) kills it.

### Handling of round 2 (integrator)

1. Set aside: the webview's `#scheduleReset` is E2E3b's AH-3 (a hold queue overflow of inbound messages), not fed by
   the bridge outbox; it has its own named tests, and EX0b1-E1's log check would show its PeerDown.
2. Set aside: a name ban cannot catch a refusal under any name; the behaviour is proven instead by
   `TestOB6ResyncIsPacedNeverRefused` (an invitation admitted during the cadence) and the model's `NeverRefused` with
   its mutant `RefuseWhileHeld`.
3. Applied: the three log filters also match « backoff » and « not admitted ».
4. Set aside: the model is the guarantee (exhaustive, liveness checked); netsim checks the real slow link and arrival,
   seeds 1–3 as the plan states; more seeds would be test inflation without a new defect class.
5. Applied: code mutant `PresenceOverflowResync` (presence beyond its bound marks the peer owed), killed by
   `TestOB3PresenceBurstOnASlowLink`, which must assert no resync and no owed state.

Open question of the model, decided: a transport cut (OB-1, no progress for 90 s) is not paced by OB-6; each cut
already costs 90 s without progress, which bounds any storm; only `Resync` (OB-5) is paced.
