# RDV4 — /simplify review of the implementation diff

Scope: the witness diff over the freeze commit (internal/transport/p2p/node.go, internal/invite/mailbox.go,
go.mod, the guard-tag removal of the three frozen test files, internal/transport/p2p/rdv4.mutants.toml).

## Applied

- One bounding function: boundAddr is the single way a ticket-chosen byte becomes text, reused on all four sites
  (the refused address, the refused peer id, the named foreign peer, each dialed address) instead of four ad-hoc
  bounds; the gate's structure criterion pins each call.
- The dial summary derives everything from the DialError's typed parts (addresses re-encoded from the parsed
  multiaddr, causes through dialClass's closed switch); no string parsing, no duplicated class text.
- The mailbox reason check is three lines inside the existing error branch: json.RawMessage in the frame struct
  keeps decodeFrame unchanged and tolerant of non-string members on every frame type.

## Set aside

- Reusing internal/invite's rendezvousFault/faultClass for the dial classes: it classes HTTP/WebSocket causes of
  the rendezvous and lives behind ADR 0032's boundary; sharing would couple the transport to the invite channel
  for five switch cases. Each side keeps its own closed list.
- A table-driven closed reason map in mailbox.go: the table has one entry (« crowded »); a map would be more
  machinery than the rule. Revisit if the list grows.
- Bounding the expected id through boundAddr on the « connect to %s » and « not %s » paths: transport.ValidPeerID
  (64 printable bytes, TestValidPeerID) plus parseID's canonical round-trip already bound it; spec §8.4.4 says it
  may be cited as is (review round 3).

## Verified

- Error paths only — no hot path of HOT_PATHS touched; boundAddr is a single pass, boundDial preallocates its
  parts slice.
- go.mod: go-multihash moves from indirect to direct (the frozen RDV4-1 test builds an identity-multihash id);
  go mod tidy output committed as is.
- All RDV4 criteria green on the witness; 28/28 mutants killed; full go test of the two packages green.
- Late touches, each re-reviewed: RDV2's E7 mutant anchor updated to the rewritten error-frame line (replayed:
  still killed by TestRDV2_2ReadLoopTextCarriesNoServerByte); parseAddr's stranded doc comment restored (code
  review's SHOULD); inventory tags added to the plan's residual bullets. [done]

Reviewer: blind Orca worker (Claude Opus 5.6, effort medium) for the code review; the /simplify pass is the
integrating session's own (Claude, this file).
