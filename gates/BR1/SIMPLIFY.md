# BR1 — /simplify of the witness

Reviewed: the uncommitted witness on the freeze 742db61a (`internal/bridge/limiter.go`, `protocol.go`, `router.go`,
`storestream.go`). Blind Opus review (medium) and /simplify on the same diff, 2026-12-31: verdict ACCEPT, no M, no S,
three N.

Reviewer: blind Opus worker (medium), report BR1-code-review-report.md, 2026-12-31 02:22.

## Applied

- N1: the `Serve` comment of `router.go` rewrapped (a short line « frames for » left by the edit).

## Set aside

- N2: no test checks the log levels (the `AllWarn` mutant survives, known since spec review 2); by reading, the two
  `Error` sites of `storestream.go` stay `Error`, the eight others `Warn`. Levels are not a BR1 rule.
- N3: `WatchOptions(log)` gives the caller's logger to the project watcher, whose lines report folder events, not
  frames of the page: outside BR1-5.
- Reuse: `Router.warn` and `StoreServer.report` are one-line wrappers of `limiter.log`; a small type holding logger
  and limiter would remove both (about 20 lines, every call site). Set aside: two one-liners are clearer than a type
  for two users; to revisit if a third limited logger appears.
- Efficiency: for each frame of an unknown peer, `Peers()` copies and sorts under `omu`; a `Has(peer)` method would
  avoid it. Set aside: it changes the `Transport` interface and every implementation for a path that is already
  limited (one warning per reason, no queue created); unknown-peer frames are a fault, not the hot path.
- Altitude: let the transport refuse the frame. Set aside: it already does (`ErrUnknownPeer`), but only after the
  bridge has made the queue and the sender; the check belongs where that state is created.
- `msgOverhead = 64` stays a local constant: no protocol constant names the per-message overhead (plan, set aside).

## Verified

Replayed by the reviewer on the witness: criteria `plan`, `structure`, `tests`, `lint`, `suite`, `clock-lint`
verbatim and `scripts/lint.sh` (exit 0 each); BR1 tests 20 times and all of `internal/app` under `-race`, no failure;
8 of 9 mutants of the spec reviews caught (the survivor is the log-level mutant above); every message given to the
limited log helper is a constant; peer check and queue creation share one hold of `session.omu`. Dead code: none.
