# PQ1d2b2b — /simplify notes

## Findings, applied

- **Bounded reply.** `internal/invite/flow.go:1049` reads one byte past `MaxReply` and rejects an oversized one-object reply as `ErrMalformed` at 1053–1054. The old `LimitReader(MaxReply)` was not exploitable: a valid Hello or Refused is far shorter than `MaxReply` (the Hello fields are str8), so any reply longer than `MaxReply` has trailing bytes and the strict decoder already refused it. The explicit `MaxReply+1` bound stays as defence in depth, so refusal no longer depends on the decoder remaining strict; its old-line mutant is equivalent for this reason, and `TestJoinerV2RefusesOversizedReply` asserts refusal itself.
- **Key comparison.** `internal/invite/flow.go:1138` uses `bytes.Equal` for the public key comparison, avoiding two temporary string conversions.
- **Lobby versions.** `internal/transport/p2p/lobby2.go:54` returns a wrapped `ErrLobbyVersion` for an unknown `LobbyVersion`; `CallLobby` propagates it and the p2p test asserts the refusal. Invalid offers no longer silently negotiate a partial set.

## Test review

- `TestJoinWindowLastsTheRequest` records the deadline when the stream is given up, after the joiner detaches the 2.0.0 body from the attempt deadline (§8.9.1). The three mutants killed by the old test (attempt deadline doubled, counted from first send, and attempt never stopped) are killed by the new test.
- Two tests were strengthened for mutants H2 and H4.

## Considered, not applied

- A connection to the host made before a pinned join is not re-proven; this is the residual addressed by the switch (→ PQ1d2c).
