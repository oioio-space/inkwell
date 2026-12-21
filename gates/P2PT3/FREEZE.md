# P2PT3 — measurements before the freeze (2026-12-21)

Tree: branch P2PT3 at `9799211d` (main) with the freeze set only: the plan
`docs/plans/2026-12-21-p2pt3-connect-addresses-survive-identify.md`, the pointer added to P2PT2's plan (rule
P2PT2-1), `internal/transport/p2p/p2pt3_test.go` (build tag `p2pt3spec`),
`internal/transport/p2p/addrguard_p2pt3_internal_test.go` (build tag `p2pt3pin`),
`internal/transport/p2p/p2pt3.mutants.toml` (T1-T5), this gate, and the `PROGRESS.md` and `docs/objectif-en-cours.md`
rows. No production code. Each criterion command was run verbatim (`bash -c`, from the worktree root) on a development
machine shared with other sessions' heavy jobs. Durations are wall-clock, heavy.sh slot waits included. The spec worker
may not run golangci-lint, `pregate` or `done`, so those are the integrator's to run on the final freeze tree.

## The freeze keeps main green

| Check (no tag) | Result | Duration |
| --- | --- | --- |
| `go build ./...` | ok | 2 s |
| `go vet ./internal/transport/p2p/` | ok | 1 s, with `-tags p2pt3spec` too |
| criterion `go-p2p` (default build, every owner package, `-race`) | exit 0, `ok internal/transport/p2p 818.8 s` | 822.5 s |

`go-p2p` ran on the first draft. Since then only the tagged test files, the plans and the gate changed, so the default
build it tests is the same.

## Each criterion on the freeze tree (red for the right reason)

Run after both blind reviews (Codex, Opus), 2026-12-21 23:55.

| Criterion | Exit | Duration | Why |
| --- | --- | --- | --- |
| named | 1 | 5.1 s | `TestP2PT3_1ConnectAfterDisconnectDialsItsAddresses` and `TestP2PT3_1ReconnectThroughRelayDialsItsAddresses`: `Connect 2, identify's sweep between the host's address write and the swarm's read: … failed to dial: no addresses`; the `p2pt3pin` run: `g.pin undefined` (P2PT3-2's two tests) |
| stress | 1 | 57.9 s | `TestResumedLinkKeepsHybrid` ×1000: 5 failed, all `no addresses` (56.5 s); the P2PT3 part does not build (`g.pin undefined`) |
| structure | 1 | 0.0 s | four call sites of the host's `Connect` (`dcutr.go`, `dial.go`, `node.go`, `upgrade.go`), no `pin`, no `Addrs` override, both tags present |
| go-p2p | 0 | 822.5 s | above |
| go-mutants | 1 | 0.0 s | T1-T5: anchor found 0 times (the pin does not exist yet) |
| inventory | 0 | 4.4 s | 0 unfiled items (the plan's residuals carry → P2PT3 and → UP1) |
| candidate | 1 | 0.0 s | `gates/P2PT3/GITHUB.md names no « run: <id> » line` |
| simplify-report | 1 | 0.0 s | no `SIMPLIFY.md` yet |

Rules G-1 to G-4 (`deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem`, `candidate_problem`): all `None`.
Caps 3160 s <= 3300 s (`max_minutes = 55`).

## The gate can pass with the real tools (prototype)

The plan's § 4 design, as a build overlay on `main` (`addrguard.go`, `node.go`, `dial.go`, `upgrade.go`; the hole
punch not wired in the prototype), with both tags. The tree was never written.

| Run | Result | Duration |
| --- | --- | --- |
| named list (18 tests) | 18 passed | 6 s |
| `TestResumedLinkKeepsHybrid` ×1000 | 0 failed (main: 7; P2PT2's G1 overlay: 0) | 53 s |
| four P2PT3 tests ×20, `-cpu=1,2,4` | ok | 16 s |
| T1 Addrs ignores pins | killed: both P2PT3-1 tests (`no addresses`), `TestP2PT3_2GuardPinLivesForItsCall` | 1 s |
| T2 the dial does not pin | killed: both P2PT3-1 tests (`no addresses`) | 2 s |
| T3 a pin outlives its call | killed: `TestP2PT2_1HangupForgetsAfterRestore`, `TestP2PT2_1DropForgetsAfterRestore` | 1 s |
| T4 unpin removes every pin | killed: `TestP2PT3_2GuardPinLivesForItsCall` (`the first call ended: Addrs = []`) | 1 s |
| T5 pins not normalised | killed: `TestP2PT3_2GuardPinLivesForItsCall` (the `/p2p/<id>` form read a second time) | 2 s |

Second symptom (`TestUpgradeLateLinkClosed/kept_renewed_circuit`, plan § 1.1), `-race`. Alone ×200: 0 failures on
each of `main`, before P2PT2 and the prototype. Under load (four copies at once), `main` 12 failed in 2400, all
`no addresses`; before P2PT2 (6fecd24f^ files as an overlay) 0 in 2400; prototype 0 in 2400.

## Review findings and what changed

Codex (major): identify's last-disconnect read copies a pinned address into `RecentlyConnectedAddrTTL`, so for a wanted
peer it outlives the unpin, against « only then ». Chosen: restate P2PT3-2 and test the equivalence, rather than keep
pins out of identify's read. Keeping them out is not simple, because the peerstore API carries no provenance (the swarm
and identify make the same `Addrs` call). It is not needed either: that copy is the one identify makes today of the
host's own `TempAddrTTL` write. Plan § 3 now says « only then » of the pin itself and names the three readers.
`TestP2PT3_2IdentifyRecordsAPinAsTheHostWrite` proves the equivalence: for a wanted peer, identify's record, as today;
for a stranger, nothing.

Opus (8 minors):
1. Detection power at the lowest measured rate, about 0.3 %: 1 − 0.997^1000 ≈ 95 % (plan § 6).
2. The dial-loop sequence now has identify's read (1059) before the re-time (1070) (plan § 1, § 8; the sweep wrapper's
   comment).
3. The readers that see pins: the swarm's dial, `dcutr.go:186` (read only), identify's `Disconnected` (1059), from a
   grep of the build. Autorelay, the routed host and libp2p's hole puncher read too but are not enabled (plan § 3).
4. Pins are normalised as `pstoremem` stores addresses (`peer.SplitAddr`, another peer's address dropped,
   `addr_book.go:473-482`), proven by P2PT3-2 and killed as T5.
5. `errConnectInFlight` stays: the pin removes its first reason, and its second (the dial loop dials its own addresses
   only) remains. The implementation rewrites `Node.dial`'s comment (plan § 4).
6. The circuit address has a forced-order variant, `TestP2PT3_1ReconnectThroughRelayDialsItsAddresses` (direct links
   blocked, circuits closed, the same hold), red ×5 of 5 on `main` with `no addresses`, green on the prototype.
7. Rule P2PT2-1 is restated in one place, P2PT3's plan § 3, and P2PT2's plan points there.
8. Both test files' headers now say the implementation removes « this comment and the build line below ».
