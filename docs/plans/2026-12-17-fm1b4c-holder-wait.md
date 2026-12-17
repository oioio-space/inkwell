# FM1b-4c — a relayed file reaches the joiner seconds after its relay holds it

Tier: standard (`docs/plans/2026-12-17-fm1b4-split.md`: no new exchange between devices). Gate `gates/FM1b-4c.toml`,
frozen before the code. Source: the residual « A relayed blob can wait 30 s » of `gates/FM1b-2c/SIMPLIFY.md`
(→ FM1b-4c), against W111 (`docs/exigences.md`: every gesture immediate or showing where it is). Second version,
after round 1 (blind Opus review and Codex, both REJECT; round 2: Opus ACCEPT with minors, taken: a wake-up loop on stale failures, a bound false under the
jitter, unseeded jitter making mutant kills a matter of chance).

## 1. Root cause

In scenario 8 `blobs` (Alice publishes while only Carol can reach Bob), Bob held the files 1.0 s or 31.2 s after the
publication (bimodal, FM1b-2c runs). Code and spec BN-8 (`docs/protocol/spec.md` §4.10.2): Bob asks Carol before she
holds the blob; she answers `missing`; the blob goes « en attente d'un détenteur » and leaves it only when a peer
connects or leaves, or after a **fixed** 30 s (`retryNoPeer`, `internal/app/files.go`). Nothing tells Bob that Carol
holds it a second later (BN-7: « Aucune annonce de détention (HAVE) n'est envoyée »). Two lines carry the fixed wait:
`fetch` sets `failed[ref].until = now + retryNoPeer`, and `Run` sleeps `retryNoPeer` between pumps whatever the
earliest due retry is, so even a shorter wait would not be acted on before 30 s.

Another path, not this block's (→ FM1c, the arrival's progress): an author still « up » in Bob's bulk transport but
silent makes each attempt of a round wait the service's `Timeout` (30 s) before the next holder is asked; B2's
« no link to Alice » reading (the app's link list) does not see the service's `up` set.

## 2. Options (research: IPFS Bitswap spec, https://specs.ipfs.tech/bitswap-protocol/; AWS « Exponential Backoff And Jitter », https://aws.amazon.com/blogs/architecture/exponential-backoff-and-jitter/)

| Option | Delay once a holder has it | Cost | Change |
|---|---|---|---|
| A. Wait proportional to the time already waited: w = min(max(1 s, time since the first `missing`), 30 s), drawn in [w/2, w] | ≤ the time already waited (≤ the relay's own arrival) + the transfer | at most 12 rounds per blob in its first 30 s, then at most 2 per 30 s; no state on any peer | `internal/app/files.go`, BN-8's text |
| A'. Doubling 1, 2, 4… s with the same jitter | up to 2 × the time waited (the jitter halves the past, not the next wait) | as A | as A |
| B. Holder announcement or kept want (Bitswap: a server keeps each peer's wantlist and sends a block when it arrives) | ≈ 0 | per-peer want state to bound and defend, a new message, vectors, models, mutants | new exchange: complete tier |

Chosen: **A**. The wait never exceeds the time already waited, so once the relay holds the file the joiner asks
again within that same time: Bob ≤ 2 × Carol's arrival + transfer, a bound A' does not give under jitter (round-1
review: ≈ 3 × with a 3.5 % excess per file). No new exchange, no state a peer can grow. B stays the answer if A's
measured distribution misses B4 (then a new block, complete tier). Jitter (equal: a floor at w/2) spreads the rounds
of joiners that hit the same relay; it is injectable so that tests run with a fixed draw.

Cost bound: the waits grow by at least 1.5 × once past 1 s, so a blob no peer holds takes at most 12 rounds in the
30 s after its first `missing` (2 at 1 s, then ⌈log1.5 30⌉ = 9, plus the first), then at most 2 per 30 s (a draw in [15 s, 30 s]); each round asks at
most 64 peers (BN-7). A peer change resets every « no peer » wait (BN-8, unchanged), so the first 30 s start again.
For N waiting blobs that is ≤ 12 × N × 64 asks in 30 s against N × 64 today, bounded at once by `maxFetching` (8 in
flight).

## 3. Design

- `failure` gains `since` (the first `missing` since the last peer change). `fetch`, on `blob.ErrNoPeer`: `since`
  kept (or now), `until = now + jitter(min(max(1 s, now − since), retryNoPeer))`.
- `jitter` is a field of `Files` (default: uniform in [w/2, w] from `math/rand/v2`), set by the tests in-package.
- `pump` starts a blob when `!now.Before(until)` (a timer firing exactly at `until` starts it), and returns the
  earliest `until` strictly after now among the blobs it would start but for `until` (none when paused; a blob held
  back by `maxFetching` alone never sets a wake-up in the past); `Run` sleeps until then,
  bounded by `retryNoPeer`. A written, flying, refused or held blob never sets the wake-up, though its old failure
  stays in `failed` (as today, until the next peer change). A hook on each pump, unexported, lets FM1b4c-4 fail fast on a loop.
- `retryNoPeer` (peer change: a peer connects or leaves) deletes the « no peer » failures, `since` included, as today.
- BN-8's row « en attente d'un détenteur » reads: « un pair se connecte ou part, ou l'attente : le temps déjà attendu
  depuis le premier `missing` (au moins 1 s, au plus 30 s, `retryNoPeer`), tirée dans [w/2, w] » ; CHANGES.md records
  it (no wire change).

## 4. Proof

Go tests in `internal/app/fm1b4c_test.go`, `testing/synctest` (controlled clock), memnet; Bob's jitter fixed to w (the
upper end) unless said; Carol's asks counted by a counting `transport.Transport` around her bulk node (a
`newFilesPeer` variant taking the transport); the window starts at Bob's `SetTree`.

| Id | Test | Mutant (`internal/app/fm1b4c.mutants.toml`) |
|---|---|---|
| FM1b4c-1 | `TestHolderLateReachedSoon`: Alice–Carol and Bob–Carol linked, not Alice–Bob; Bob takes the tree at 0, Carol at 3 s; Bob holds the file by 8 s (today: 30 s) | `fixed` (until = now + `retryNoPeer`), `timer` (`Run` sleeps `retryNoPeer`) |
| FM1b4c-2 | `TestHolderWaitBounded`: Carol never takes the tree; she answers at most 8 of Bob's asks in [0, 30 s] and at least 4 | `flat` (w = 1 s at every round) |
| FM1b4c-3 | `TestHolderWaitCapped`: Carol never takes the tree, no peer change; Bob asks her at least 15 times between 10 and 20 min | `uncapped` (no 30 s cap) |
| FM1b4c-4 | `TestHolderWaitNoSpin`: a blob that waited once, then arrived with no peer change (Carol takes the tree late, as in FM1b4c-1); the pump hook fails the test and cancels `Run` at its 6th pump within one instant of the controlled clock; then over the next minute `Run` pumps at most 5 times | `stale` (the wake-up taken over every entry of `failed`, a written blob's included) |
| FM1b4c-5 | `TestHolderWaitJitter`: the default draw of w lies in [w/2, w] for w in {1 s, 7 s, 30 s}, 1000 draws each | `jitter` (a draw in [0, w]) |
| guard | `TestAllowedGatesServing` (the wait ends after a suspension, within 2 × `retryNoPeer`) | — |

Measure (exit criterion): scenario 8 `blobs`, seeds 20771 to 20774, strict, before (main's Go code with the new
pass) and after. The pass polls Carol's folder in the same loop as Bob's and records `carolMs` and `bobMs` (from the
publication). New clause **B4**: `bobMs` ≤ 2 × `carolMs` + 5 s (A's bound; the 5 s: Carol→Bob's 4 MiB transfer,
≈ 1 s in FM1b-2c's fast runs, the 1 s floor of the wait, and one poll step, > 1 s since it hashes two folders). The
distributions before and after go in `gates/FM1b-4c/SIMPLIFY.md`; the seeds red before are in
`gates/FM1b-4c/FREEZE.md`.

## 5. Out of scope

The UI's waiting line for a file without a holder (W111's « montre où il en est ») and the silent-author path of §1
(→ FM1c); BN-7's order and its 64-peer round are untouched.
