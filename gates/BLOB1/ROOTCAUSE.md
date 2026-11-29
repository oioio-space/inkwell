# BLOB1 — root cause of `TestServingSlotsAreReleased/one_slot` (main CI run 46286763233)

## Symptom

`internal/blob/service_limits_test.go:110`: "request 5 answered with blob.Busy, want a Slice: a slot was not
released", under `MaxServing: 1`, with a client that sends one request at a time.

## Cause

`Service.handle` (internal/blob/service.go) took a serving slot for a `Want` and released it in the serving
goroutine **after** `v.serve` returned, and `serve` sends the reply inside. The reply is visible to the peer
before `Send` returns. So the peer can read the `Slice`, send its next `Want`, and have the `Run` loop handle
that `Want` before the goroutine decrements `serving` and `servingBy[peer]`. The second request then finds the
slot still held and gets `Busy`. Nothing orders "slot released" before "peer sees the reply". This is a real
ordering bug, not a test artefact: a real network allows the same order at any time (`Send` returns after
the bytes are handed over).

The same bug hits the default configuration. A client that keeps two requests outstanding is told `Busy` by
the per-peer limit (`maxServingPerPeer = 2`), and two outstanding requests is exactly what the spec allows
it.

## Proof (deterministic)

The new `TestServingSlotsAreReleased` runs the server on a `tailHeld` lane. The bytes of a `Slice` reach the
client at once, but `Send` returns only after the server's `Run` loop has handled the request the client
sends next (it detects this when `Recv` is called again). This forces the interleaving every time, with no
dependence on timing.

On the unfixed code, `go test -count=20 -run TestServingSlotsAreReleased -v` (through `scripts/heavy.sh`) gave:

- `one slot, one request at a time`: **20/20 FAIL**, "reply 1 is a blob.Busy, want a Slice";
- `default slots, two requests at a time`: **20/20 FAIL**, the per-peer limit;
- `default slots, one request at a time`: 20/20 PASS, as predicted (the second slot of the peer hides it).

## What the spec says

`docs/protocol/spec.md` §8.1, « Appariement »: a requester has at most one request in progress per (peer,
hash) and at most 2 per peer. A request is in progress until its answer arrives. §10.6 (table « demandes de
vrac servies : 2 par pair, `max(8, 2 × n)` au total ») and §8.1 « BUSY » (« le serveur est à sa capacité pour
ce pair ») set the server's per-peer capacity equal to what a requester may have outstanding. A request that
the peer has already been answered is therefore not part of the server's capacity for that peer. Saying
`Busy` to a conforming requester because of an answered request breaks that equality. So "a client within
the spec's outstanding limit is not told Busy for its own answered requests" is a spec rule, not the test's
overclaim. (`MaxServing: 1` is below the spec's total of `max(8, 2n)`. It is a test knob that isolates the
rule.)

## Why not release the slot before sending

Releasing before `Send` would let a peer pipeline requests while slow-reading. Each request would take a
slot, read up to 1 MiB, release the slot, then block in `Send` holding the buffer. The number of buffered
reads would become unbounded, which breaks the DoS bound that the slot exists for (§10.6). Retrying after
`Busy` (`Fetch` waits out `Retry`) only hides the bug: each spurious `Busy` costs the requester one second
and counts towards "5 BUSY in a row = failure".

## Fix: hand the slot over

A slot still lasts until its reply has been sent, so the bound on reads and buffers does not change. In
addition, each peer's `load` counts the slots whose reply is **being sent** (`sending`). A `Want` that finds
no free slot, while one of the peer's own slots is sending, waits as that slot's successor (`next`, at most
one per sending slot: `len(next) ≤ sending`). When the send returns, the goroutine serves the successor on
the same slot instead of releasing it (`serveSlot`). Otherwise it is `Busy` as before.

This removes the cause because the order "peer sees reply → peer asks again" can only occur while the
reply's slot is in `sending`. That is exactly when the new request is accepted as a successor rather than
counted against capacity. The bounds stay the same: reads in progress ≤ slots (unchanged), waiting requests
≤ 2 per peer (a `Want` value each, no buffer), then `Busy`, then silence (32 `Busy` per peer). A successor
attaches only to a slot of the **same** peer, so another peer's traffic never takes it (§10.6 fairness).

## Tests

- `TestServingSlotsAreReleased` (3 cases, forced interleaving): red 20/20 before the fix, green 50/50 after.
- `TestHandOffIsBounded`: while 2 replies are being sent, a peer asking 5 more gets 2 waiting and 3 `Busy`.
  After the sends return, the 2 that waited are served. Both manual mutants are killed: `len(next) <=
  sending` (one extra waiter) and the hand-off disabled (`case false`).
- `TestSlotAccountingSurvivesReleases`: once one slot of a peer is released while the other still reads, the peer
  keeps its limit of 2, and a third request with both slots reading (none sending) is Busy, not handed off. It kills
  the two gremlins survivors of the first measurement, MG3 (`l.sending--` → `++`) and MG4 (`l.slots == 0` → `!=`,
  which reset a peer's limit: 3 slots for one peer).
- `TestServerLimitsConcurrentRequests` is unchanged and green. Its held requests are in the read phase, so
  they are not handed off.
