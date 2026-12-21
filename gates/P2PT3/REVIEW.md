# P2PT3 review

## Specification

Blind reviews of the plan `docs/plans/2026-12-21-p2pt3-connect-addresses-survive-identify.md`, `gates/P2PT3.toml`,
the mutant catalogue `internal/transport/p2p/p2pt3.mutants.toml` and the tagged spec tests, against the pinned
go-libp2p fork (basic_host Connect, swarm addrsForDial, identify's last-disconnect handler).

Reviewer: Codex gpt-6-luna (high)
Round 1: REVISE, major: the `Addrs` override is not seen by the swarm alone; identify's last-disconnect handler reads
`Addrs` too, so for a wanted peer a pin-only address could be copied into `RecentlyConnectedAddrTTL` and outlive the
unpin, against P2PT3-2 as then written. Fixed: P2PT3-2 restated so that identify treats a pin exactly as it treats the
host's own `TempAddrTTL` write (a wanted peer keeps it, a stranger's write stays filtered by P2PT2-3), specified by
`TestP2PT3_2IdentifyRecordsAPinAsTheHostWrite`, with mutant T5. Round 2: root cause and forced ordering confirmed on
the pinned sources; both tagged commands replayed red for the intended reasons (`no addresses` on direct and relay,
`pin` absent); G-1 to G-4 None; 1000 stress runs give about 95 % detection at the measured rate. Minor left: the
dial-loop interleaving has no forced-order test of its own; it shares the single `Node.connect` seam that the
structure criterion enforces.
Verdict: ACCEPT

Reviewer: Claude Opus 5.5 (high)
Round 1: cause proven (Connect's temporary write expired by identify's sweep before the swarm reads it), the pin as
the local form of upstream go-libp2p #1992 (dial with explicit addresses) rightly preferred to a new TTL class, a
context API or a fork patch; leaf lock order acyclic; eight minors (normalisation through `peer.SplitAddr`, the defer
on every return path, concurrent pins of one peer, the relay case, the stress power stated, comment wording) applied
before Codex round 2.
Verdict: ACCEPT

## Code

Reviewer: Codex gpt-6-luna (high), blind, on the final diff after `/simplify`

No findings. `Addrs` reads the inner peerstore before it takes `pinMu`, then deduplicates against that fresh result;
`pinMu` calls nothing while held; the per-call pointer keeps concurrent pins of one peer independent; `Node.connect`
unpins in a defer on every return path. `Node.connect` is the package's only call of the host's Connect, and dial.go,
upgrade.go and dcutr.go all go through it (P2PT3-1, -2). Replayed the second symptom of plan § 1.1:
`TestUpgradeLateLinkClosed/kept_renewed_circuit`, four parallel `-race` copies at `-count=100` under heavy.sh, 400 of
400 passed. The integrator re-read the production diff and agrees.

Verdict: ACCEPT
