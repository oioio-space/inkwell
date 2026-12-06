# /simplify — PQ1f2

Diff: 818ba89..worktree `inkwell-PQ1c` (internal/transport/p2p, internal/identity, internal/app, docs/protocol/CHANGES.md).
These are the implementer's notes (Sonnet-tier delegate, not a review). The integrating session's `/simplify` review
completes the sections and alone arms the marker.

## mutation

No `protocol/*` package is touched (the codec is PQ1f1's), so step 5's gremlins obligation does not apply. The
mutation proof of the block is the gate's Go mutants P1-P10 (`internal/transport/p2p/pq1f2.mutants.toml`), all
killed by their named test in the gate's own runner (2026-12-06, before the gate run).

## Applied while implementing

- One exporter function (`channelBinding`, pqlink.go), used by the TCP/circuit muxer and by QUIC; the label is
  declared once.
- The TCP and circuit binding comes from the muxer (`boundMuxer`), which the upgrader hands the secured connection
  and its TLS role; `pqSecurity` keeps its return type, so `pqlink_test.go` and `pqstream_test.go` are untouched.
- Reused: `newStreamOn`/`negotiate` (proof stream, `na` at once), `connContext` (the proof ends with its connection
  or the node), the gater's `refused` hook (failures are logged and told like the KEX refusals), `betterConn`
  (`bestConn` factored out of `sessionConn`, so the session, moves and lobby pick connections the same way).
- One wait for every `/inkwell/*` handler (`heldBy`: node handlers and the probe set's), one for every opening
  (`openProven`: session, moves, bulk, lobby; the probe and the netsim filler call `awaitLink`).
- Sync and bulk stream limits per direction (spec §16.1 row « flux par pair et par sens »), counts from
  `protocol.MaxConnectionsPerPeer`; written as literals rather than through `probeStreamLimits`, whose generalization
  `unparam` refused (its inbound count is 4 at every call).

## Candidates for the review

- `linkKey` and `linkProven` repeat the « settled state of c » lookup: one helper returning the settled state would
  serve both.
- `testLinkProver`, a package variable only tests set, lets every existing test build a node without a prover. The
  alternative is passing `Options.LinkProof` in each test constructor (about ten files). Nil in a build: such a node
  does not start.
- `quicRole` reads the QUIC server role from the connection management scope that quic-go's `ConnContext` puts in an
  accepted connection's context (documented by quic-go: « not used for dialed connections »), which the node always
  installs (`AccountInitialConnectionWindow`). A wrong role fails closed (both ends open, or neither: the connection
  closes); `TestLinkProofQUICHolePunch` and the DCUtR sim tests prove the punched case.
- `ServeLinkProof` (test helper for raw hosts) repeats the outline of `runProof`; it shares `linkOf`, `bindingOf` and
  `exchangeProof`.

## Found outside the block's scope (to file with a PROGRESS block ID)

- `maxLobbyStreams = 2` per peer in total, where §16.1 says « salon 4 » per peer and per direction → COH1a (limits read from protocol/limits.json, one rule per limit).
- Bulk: §16.1 says « vrac 1 » per peer and per direction; the implementation allows 4 per direction (unchanged
  inbound maximum; the order admits 2 places, P-14) → COH1a.

## Opus review and cross-family code review (2026-12-06)

Opus: the diff read in full against §8.8; the role on each path is proven by TestLinkProofQUICHolePunch (both ends
see the punched QUIC connection as outbound, roles still come out server/client) and the TCP/circuit tests; no change.
DeepSeek ACCEPT (five minors) and Gemini 3.1 Pro ACCEPT (none). DeepSeek's minors, kept as they are: the QUIC role
rests on quic-go's documented ConnContext contract, which the hole-punch test pins; held streams served after a peer
cancel fail at their first read (no data read before the proof); proof streams are bounded by the per-peer connection
limit; bestConn prefers a proven link by design (§8.8.2: no stream on an unproven one); ExpectKey must not block, now
stated in its doc comment. [done]
