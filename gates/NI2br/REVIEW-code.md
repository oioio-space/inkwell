# NI2br code review (cross-family, after the smoke)

Reviewer: openrouter/nvidia/nemotron-3-ultra-550b-a55b:free via scripts/opencode-free.sh (free; no paid
OpenRouter, the owner's decision of 2026-12-08), on the full Go and webview diff and the plan; triage by the Opus
integrator. Raw answer: `review-code-nemotron.md`.

| # | Finding | Verdict | Evidence |
|---|---------|---------|----------|
| 1 | R-E3 bulk-queue drops make a sync restart | accepted, fixed | `dropQueuedLocked` added bulk peers to `lost`; now sync drops only, named test added (spec §8.1: the bulk requester repairs) |
| 2 | Discarded successor closed with FIN may lose peer data | rejected | `s` is our outbound stream: the peer writes only its ACK on it; nothing of ours was written (`swapOut` runs under `wsem` and returns before `ps.out = s`). `TestNI2brDiscardedSuccessorEndsClean` |
| 3 | `ReadDeadline` counted as a loss | rejected | the peer may have written frames on a stream given up at UpWait; P-18 restarts on any end that may hide unread bytes, and `restartPeer` needs a live connection; a spurious restart costs one epoch |
| 4 | mid-frame FIN read as clean | already fixed | `deliverEnd` → `readEnd` → `ReadReset`; `TestNI2brFinInsideFrameIsLoss`, `TestNI2brRestartCutsFrameByReset` |
| 5 | concurrent losses restart twice | rejected | `Resync` is paced (rule OB-6); the model bounds restarts (`RestartsBounded`) under that pacing |
| 6 | kept-arrive retry timer re-armed forever | rejected | the timer is cleared when the peer departs (`WailsNetworkAdapter.ts` peer removal and close) |
| 7 | no bulk-only drop test | accepted | added with #1 |
| 8 | no concurrent-loss test | rejected | covered by the model's `RestartsBounded` and OB-6 pacing tests |
