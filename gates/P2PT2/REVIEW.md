# P2PT2 review

## Specification

Blind reviews of the plan `docs/plans/2026-12-21-p2pt2-forget-on-last-disconnect.md`, `gates/P2PT2.toml`, the mutant
catalogue and the draft, against the pinned go-libp2p fork (identify, connection events emitter, swarm, pstoremem).

Reviewer: Codex gpt-6-luna (high)
Round 1: REVISE, blocker: the guard's decision and its inner write were not atomic against `ClearAddrs` (check passes,
cleanup clears, write resurrects); major: the TTL filter is wider than « identify only ». Fixed: one critical section
under the guard's mutex with `ClearAddrs`, lock order proven in the plan, a test pausing between decision and write;
the contract narrowed to every `RecentlyConnectedAddrTTL` write, with a caller census. Round 2: REVISE, blocker:
`SetAddr`, `SetAddrs` and `ConsumePeerRecord` bypassed the guard. Fixed: every address-inserting method of pstoremem
goes through one write helper under the mutex, named tests and mutants G10-G14. Round 3: lock order acyclic, the named
criterion green, 14/14 mutants killed.
Verdict: ACCEPT

Reviewer: Claude Opus 5.5 (high, then medium)
Round 1: root cause proven on the pinned sources, guard complete for identify writes, lock order acyclic, no trust
boundary widened; minors (a third interleaving to state, a stale lock comment in dial.go, the stress comment's power)
applied. Round 2, after the Codex rounds: `ConsumePeerRecord` under the mutex is lock-safe (pstoremem calls nothing
back, identify does not call it), the method census is complete, named and go-mutants replayed (14/14). One nit left
for `/simplify`: a writer goroutine stays parked on the failure-only `Fatal` paths of the ordering tests.
Verdict: ACCEPT

## Code

Reviewer: Codex gpt-6-luna (high), blind, on the final diff after `/simplify`

No correctness findings: AddAddr, AddAddrs, SetAddr, SetAddrs and ConsumePeerRecord all route through `write`;
guarded writes and ClearAddrs share `g.mu`; the lock order (Node.mu and identify's addrMu, then `g.mu`, then the
swarm and pstoremem locks) shows no inversion; cleanup paths leave no parked goroutine. The targeted P2PT2 and
Hangup tests passed under `-race`. Integrator re-read of the production diff (addrguard.go, node.go, dial.go):
agrees.

Verdict: ACCEPT
