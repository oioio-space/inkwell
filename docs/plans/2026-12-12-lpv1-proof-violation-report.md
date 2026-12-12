# LPV1 — a link proof verdict is always reported (standard tier, 2026-12-12)

## Defect (measured)

GitHub run 48984781070 (job `ci`, E2E4a2's candidate, no Go change): `TestLinkProofBoundKeyAndPin/bound-matches-pin-does-not`
failed with « a peer proving a key that matches only one expectation was not refused ». The test had passed in the run
before and locally. A diagnosis (instrumented copy, outside the tree) reproduced it under CPU load in 5 of 6 parallel
copies (40 iterations each) and none unloaded (100 iterations).

Cause, in `internal/transport/p2p/linkproof.go`: `runProof` resets the proof stream as soon as `exchangeProof` fails.
The peer then fails its own proof and closes the connection. `endProof` decides « lost with its connection: no
violation » from `st.c.IsClosed()` when it runs. Under load the peer's close lands first, so the node's own refusal is
taken for a loss: `n.refused` (the log of the attack, and `onRefused`) is skipped. The connection is still closed and
nothing is served (`st.settle` runs on every path), so no security property is lost; the report is.

## Fix

Classify the outcome by its cause, not by the connection's state at the time (the usual Go way: `errors.Is` on
sentinel errors, https://go.dev/blog/go1.13-errors). A verdict on the peer's proof (`linkproof.ErrUnexpectedKey`,
`linkproof.ErrInvalid`, `errTrailingBytes`) is a violation whatever the connection's state: the peer sent those bytes.
Any other error is a loss when the connection is closed, a violation otherwise (as today). Nothing is reported once the
node is stopping, and a connection is reported at most once (`linkState`, compare-and-swap), since two paths can now
report it. `handleLinkProof`'s `errServerOpened` (the TLS server opened the proof stream: a verdict on the peer's
stream) had the same `IsClosed` guard and goes through the same rule. `linkproof.ErrInvalid` is also what `Verify`
returns for malformed local inputs (the verifier's role, binding sizes); such a local bug would now be logged as a
refusal even on a closed connection, which is the louder and so the better failure.

Set aside:
- computing `lost` before the reset in `runProof`: it narrows the window and keeps the race (the peer may close for
  its own reasons between the read and the check);
- a longer `closeWait` in the test: it silences the symptom (CLAUDE.md, golden rule).

## Proof (gate `gates/LPV1.toml`)

- `named`: `TestEndProofReportsVerdict` calls `endProof` with the connection already closed, the race's outcome made
  deterministic (rule 16: the cheapest layer that keeps the defect class). Verdicts are reported; an I/O error on a
  closed connection is not, on an open one it is; nothing once the node is stopping; a connection once.
- `pkg`: the whole package, with the real-network refusal tests.
- `lint`, `pregate`.

A proof cut short (`io.ErrUnexpectedEOF`, the peer's side ended before the proof's length) keeps today's rule (a loss
when the connection is closed), though spec §8.8.4 and `readLinkProof` call fewer bytes a violation: whether every
transport (QUIC, relayed circuits) surfaces a cut connection as a reset rather than an end of stream must be measured
first, since logging an innocent drop as an attack is the worse error → LPV2.
