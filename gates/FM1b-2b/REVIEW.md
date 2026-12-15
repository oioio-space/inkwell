# FM1b-2b — cross-family review of the gate before the freeze

Complete tier. Codex is out of quota until 2027-01-06 and Antigravity until about 2026-12-20; OpenRouter is not
recharged (owner's choice). The cross-family reviewer is Nemotron (free, opencode, read-only brief), alongside a blind
Opus review. The gate author (architect, Opus) fixed what was real; the integrating session checked each major against
the code before acting. Raw outputs are kept outside the repository by the integrating session.

## Round 1 — both REJECT

| Reviewer | # | Finding | Triage and fix |
|---|---|---|---|
| Opus | M1 | `ErrNoSafeReplace` on the arrival path: `WriteBlob` failing inside `Files.materialize` lands in `Files.fetch`'s `default:` and is retried every `retryBroken` (5 min), with no banner | Real (checked in `internal/app/files.go`). The path is `unsafe` for that version, never retried until a new version or path, announced once through `NotifyExternal`; `BlobState` answers « unsafe » and the webview raises the « unsafe » banner. `TestArrivalUnsafeFolderNotRetried`, FM1b2b-T11; mutants A8, `unsafeblob` |
| Opus | M2 | No crash test for « Garder le mien » (putBlob with replace, change of `content`, `Referenced`, settlement) | Real. `TestKeepMineResumesAfterRestart` (`after-putblob`: the replacement claim pending, the path held, never written; `after-content-change`: her bytes adopted with no write); mutant P8 |
| Opus | m3 | `TestStoreServerDisplacedPendingUntilAck` and the acknowledgement vector are edited by the block, yet listed as guards | Moved to an « edited » list; new criterion `old-mutants` replays FM1b-2a's R1 against it, with the other earlier mutants on the rewritten files (28); go-named checks the vector's wireHex |
| Opus | m4 | A kept name used again while an acknowledgement is in flight: the late acknowledgement ends the new notice | Each notice carries a sequence number Go assigns, echoed by `OpAckDisplaced` (decision 21 revised). Subtest `kept-name-reused`, mutant R4, FM1b2b-T10 |
| Opus | m5 | Go mutants not measured | Overlay mutants timed: app 1.7 s, project 0.7 s, bridge 10.3 s; no split needed |
| Nemotron | 1, 4, 5 | The spec criterion requires draft sentences; `Service.Fetch` has no stored-size check; a path displaced twice loses a notice | Not defects of the gate: each is the intended red state, what the block adds |
| Nemotron | 2 | = Opus m3 | As above |
| Nemotron | 3 | Mutant ids do not map one to one to killing tests | Not a defect: one id is one fault at one anchor, and a test may kill several (A2 and A4, stated in the gate) |

Nemotron also wrote a stray file into `gates/` despite its read-only brief; the integrator removed it, and the round 2
brief says in bold that no file may be written.

## Round 2 — Nemotron ACCEPT, Opus REJECT on the wire proof

| # | Finding | Fix |
|---|---|---|
| M | « unsafe » was not pinned across the wire: no vector, and nothing proved the store server reaches `Files.BlobState` rather than the `Project.BlobState` that `Files` embeds | Vector « blob state: unsafe » required in go-named and vitest; `TestStoreServerBlobState` covers every state from the server's `Tree`; `TestStoreServerBlobStateThroughFiles` (internal/app, where the `writeBlob` seam lives) wires the server over `*app.Files` as `cmd/inkwell` does; mutants R5 (the encoder never answers « unsafe ») and A9 (`Files.BlobState` not overriding) |
| m1 | FM1b-2a's frontend mutants on the rewritten displaced code were not replayed; old-anchors let a moved anchor pass unreplayed | `code-mutants` replays `nodisplaced`, `nomoved`, `noack` against FM1b2a-T1..T3 (killed on 41ebbf7); old-anchors compares each catalogue with its BASE version and fails on a dropped mutant or a moved anchor no criterion replays |
| m2 | The notice vector check was loose | It requires the payload to start with the acknowledged path and a 0 byte after the number, and wireHex to be id 0, status 0x0c, then the payload |
| m3 | BN-8 visible copy edited outside, BN-9 holder fault count | `TestHeldPathNotRetried` subtest `visible-then-edited` (pushed once); `TestSizeFaultNeverRequestedAgain` asserts the proving holder's fault count unchanged and the partial map removed |
| m4 | A restart releases the unsafe mark | Subtest `restart`: a new `Files` over the same store tries the write once again |
| m5 | Counts and caps | go-named comment 24 new, 1 edited, 17 guards; 25 Go mutants (9 app); an internal/blob overlay mutant measured (0.5 s); both `gate_pkgs.py` calls of go-suite under a `timeout` counted in the sum (2680 s ≤ 2700 s) |

With the round 2 fixes applied and every criterion rerun on 41ebbf7 (red for its stated reason, or green as a guard),
the gate goes to the freeze.
