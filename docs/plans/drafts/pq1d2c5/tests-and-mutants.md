# PQ1d2c5 — tests and mutants (draft)

Rules R-E1 to R-E6: `spec.md` §4. Vectors: `vectors.md`. Each test names the rule it proves (method v2, rule 16: each
assertion at the cheapest layer that keeps its class of defect). The impostor in every p2p test is a node built with
P's Ed25519 seed and its own ML-DSA key (`provingNode(t, seedOfP, Options{LinkProof: other.prove})`): the stand-in for
a quantum forger of P's identity, on a real libp2p connection.

## 1. Model and vectors (layer: pure)

| Test / check | Where | Proves |
|---|---|---|
| `mise run formal` (`IV1PQLink*`: 4 sound runs, 11 mutants, 5 witnesses; §7) | `docs/protocol/tla/LinkEligibility.tla` | S1 `StreamBound` (plan's exit proof; R-E6 included), S2 `HolderExpected`, S3 `DeliveredBound` (R-E3's one step), L1 `HonestServed`, L2 `JoinerServed` |
| `TestLinkScopeVectors` | `protocol/cmd/vectors/linkproof_test.go` | the scripts A1-A9, R1-R10, R1b on a reference automaton written from §8.8.10 |
| `TestExpectAdmits` | `protocol/linkproof/linkproof_test.go` | the one comparison (bound, pin, both, none) used at the proof and at every gate (R-E1); a nil or empty key is admitted by none of them, the empty expectation included (B4) |
| `TestLinkScopeModel` (`pgregory.net/rapid` state machine) | `protocol/linkproof` (or `internal/transport/p2p`, wherever the per-identity state lives) | random orders of connect / proof end / change / open / serve / lose against a reference model that is LinkEligibility's actions in Go; S1 and S2 after every step |

## 2. Named Go tests (layer: real loopback libp2p, `internal/transport/p2p` unless noted)

| Plan item | Test | Rule | Kills |
|---|---|---|---|
| existing-key dial | `TestExistingKeyDialChecksBoundKey`: P already a member; H's dial is proven and gets its session; the impostor's dial is closed at its proof | R-E1, rule 3 | M5 |
| newly admitted, already connected | `TestAdmittedWhileConnectedGetsSession`: H connected as a stranger, its opening spent; admission; a session opens with no new connection | R-E3 keep, R-E4 | M6, M7 |
| newly admitted, already connected (impostor) | `TestAdmissionClosesStrangerTimeImpostor`: the impostor connected as a stranger with a lobby stream; admission of P under KH closes it and its stream in the same call | R-E3 | M1 |
| pre-pin (joiner) | `TestPrePinLinkToImpostorClosedAtPin` (`internal/app/lobby2_test.go`, beside `TestJoinV2PinMismatchSendsNothing`): the nearby probe's connection to the impostor; `join` sets the pin; that connection is closed before the Redeem, the Redeem goes on a fresh connection proven under the pin, the secret never reaches the impostor | R-E3, R-E1 | M1 |
| pre-pin (joiner, honest) | `TestPrePinLinkToHostKeptWithoutRedial` (`internal/app`): the same with the real host: no new dial, the Redeem runs on the existing connection | R-E3 keep | M7 |
| relay | `TestCircuitProvesItsOwnKey`: H direct and the impostor through a circuit, both proven while P is a stranger; admission closes the circuit only; no project stream on it, inbound or outbound | R-E1, R-E5 | M2 |
| relay server | `TestRelayServerConnCarriesNoScopedStream`: a configured relay whose PeerID is a member's; an inbound sync stream on that connection is reset | R-E6 | « needs no proof » read as proven |
| reconnect | `TestReconnectProvesAgain`: H proven, lost; the impostor connects next under P's identity; its stream is held, its proof fails, the stream is reset; H's own reconnection proves and is served | R-E5 | M4 |
| stream ordering | `TestHeldStreamJudgedWhenServed`: the impostor's stream arrives during its proof, the admission lands before the proof ends; at serve time the stream is refused and the connection closed; second case, the same stream opened just after the proof ends | R-E2 | M3, M8 |
| stream ordering | `TestRejudgeAtomicWithGates`: a hook parks a serve of the impostor's held stream and a read on its open lobby stream across `Node.Expect`; the gate takes `lpMu` and reads the new expectation, the read after `Expect` returns delivers nothing, no stream opens on the closed connection (run with `-race`) | R-E3 « same step », R-E2 at serve time | M9 |
| key rotation | `TestRebindClosesOldKeyLink`: P re-admitted under another key; the connection proven under the old key is closed | R-E3 | « re-judge on removal only » |
| both expectations | `TestPinConflictingBoundClosesLink` (extends `TestLinkProofBoundKeyAndPin` to a pin set after the proof) | rule 3, R-E3 | « one of two compared » |
| vectors on nodes | `TestLinkScopeVectorsOnNodes`: every `link_scope` script on real nodes | all | all |
| no key, no scope | `TestNilProvenKeyNeverBound` (review B4): a connection whose link state settled verified with a nil key (a test hook settles it so: no prover can) carries no scoped stream: a lobby stream with no expectation, a project stream with P a member, inbound, held then served, outbound; each refused | R-E1 (a key is compared, and there is none) | M16 |
| netsim readout | `TestLinksNotificationCarriesLinkScope` (`internal/bridge`): a `PeerLink` with distinct values in each link-scope counter maps each onto the same-named field of the wire entry (a swap, a constant or a dropped field fails) | the readout's source of truth (`spec.md` § 8) | (a counter the netsim JSON could write apart from the node) |

## 3. Go mutants (catalogue `internal/transport/p2p/pq1d2c5.mutants.toml`, format of `pq1f2.mutants.toml`)

Anchors are written against the final code (an anchor found once, its replacement different); each mutant's named
test must fail in its own `go test -json` events. Planned set, one per plan mutant plus the model's two liveness ones:

| Id | Plan mutant | Code change (anchor to fix on the final code) | Killed by |
|---|---|---|---|
| M1 | retain a pre-admission link | the expectation setter re-judges nothing (the close loop skipped) | `TestAdmissionClosesStrangerTimeImpostor`, `TestPrePinLinkToImpostorClosedAtPin` |
| M2 | reuse relay proof under another key | the gate reads the key of the peer's best proven connection (`bestConn`) instead of the stream's `s.Conn()` | `TestCircuitProvesItsOwnKey` |
| M3 | allow project stream before comparison | an inbound stream on a proven connection is accepted on « admitted PeerID » alone (`acceptInbound`), the key not compared | `TestHeldStreamJudgedWhenServed` (its second case: the stream opens just after the proof ends), `TestLinkScopeVectorsOnNodes` (R3) |
| M4 | skip proof on reconnect | `linkProof(c)` returns a settled state when another connection of the same PeerID is proven | `TestReconnectProvesAgain` |
| M5 | check only PeerID | `Expect.Admits` returns true for any key | `TestExistingKeyDialChecksBoundKey`, `TestExpectAdmits` |
| M6 | (liveness, R-E4) | the setter does not call `startOpenLocked` for kept connections | `TestAdmittedWhileConnectedGetsSession` |
| M8 | (review: held stream) | `Serve` of a held stream skips the key comparison (the held path calls the handler on `awaitLink == nil` alone) | `TestHeldStreamJudgedWhenServed` |
| M9 | (review: split re-judgement) | `Node.Expect` stores the expectation, releases `lpMu`, then closes refused connections | `TestRejudgeAtomicWithGates` |
| M7 | (liveness; the literal reprove) | a connection proven before the current expectation is refused but not closed | `TestPrePinLinkToHostKeptWithoutRedial`, `TestAdmittedWhileConnectedGetsSession` |

Gremlins on `protocol/linkproof` (touched by `Expect.Admits`): ≥ 95 % (definition of « fini », step 5).

## 4. Netsim assertion (layer: real network, environment hypotheses only)

Netsim cannot forge an identity, so the impostor stays in the p2p tests above. What only the real network shows:
the joiner's connection to the host may exist before the pin (relay circuit, then a hole-punched direct one), and
pooled connections of both kinds carry the session. Scenarios **1** (cone NAT: circuit then direct) and **2**
(symmetric NAT: circuit only), as PQ1f2's gate, with three assertions on both instances' diagnostics counters
(readout channel: open question 5 of `spec.md`):

1. `scoped_refused_key = 0` and `rejudge_closed = 0`: on an honest network nothing is refused or closed for its key
   (the rule never costs the honest path; a regression to the literal reprove shows here as closes or extra dials);
2. every connection that carried a project stream has a proven key equal to the peer's bound key at the end
   (`proven_key_sha256` per connection against `liée(liste stockée, peer)`);
3. the join completes within the scenario's current budget with no extra dial attributed to the pin
   (`dials_after_pin` = 0 when a connection existed before it).

## 5. Gate sketch (to be measured before freezing: `gate-timings.md`)

Criteria: `formal` (`INKWELL_TLA_ONLY='^IV1PQLink'` part ≈ 85 s cold, Wide 68 s of it; the gate runs the whole `mise run formal`
with `INKWELL_FORMAL_NO_CACHE=1`), `vectors` (`link_scope` in `enforce`), the named tests above with `-race`, the Go
mutant catalogue, gremlins `protocol/linkproof`, netsim 1 2. Ceiling 45 min; split if the measure exceeds it.

## 6. Added at the gate draft (2026-12-08, `gates/PQ1d2c5.toml`, to review with the gate)

The two decided open points had no test, and six named tests had no mutant. Added:

| Test (`internal/transport/p2p`) | Proves | Kills |
|---|---|---|
| `TestRejudgeCloseCountedApart` | a re-judgement close raises `rejudge_closed`, not `scoped_refused_key`; a stream refused for its key raises `scoped_refused_key`, not `rejudge_closed` (decision 2026-12-07) | M10 |
| `TestLinkProbeNeedsKeyNotMembership` | a stranger's link probe on a proven link runs; a probe on a link whose key the expectation refuses does not (decision 2026-12-07: not a project stream, key compared) | M11, M12 |

| Id | Code change | Killed by |
|---|---|---|
| M10 | a re-judgement close counted as a key refusal | `TestRejudgeCloseCountedApart` |
| M11 | the link probe also requires membership | `TestLinkProbeNeedsKeyNotMembership` |
| M12 | the link probe skips the key comparison | `TestLinkProbeNeedsKeyNotMembership` |
| M13 | a key change re-judges nothing, only a removal closes | `TestRebindClosesOldKeyLink` |
| M14 | with a bound key and a pin, only the pin is compared | `TestPinConflictingBoundClosesLink` |
| M15 | a relay-server connection (no proof needed) read as proven | `TestRelayServerConnCarriesNoScopedStream` |

Fixed by the gate: `TestLinkScopeModel` lives in `internal/transport/p2p` (where `Node.Expect` and the proven keys
live), run with `-rapid.checks=200`; `TestLinkScopeVectorsOnNodes` runs each script as a subtest named by its id; a
mutant with several tests listed must make every one of them fail. Netsim (§4): scenarios 1, 2 and 5 (seed 20771) each
write `.task/netsim/results/<run>-linkscope.json` (schema in the gate's `netsim` criterion).

## 7. Review round 1 (2026-12-08, cross-family, `gates/PQ1d2c5.toml` before the freeze)

Findings checked against the model with TLC (`IV1PQLink*`, TLC 1.8.0, 2 workers, `heavy.sh`):

- **B1 (vacuity of `DeliveredBound`, `NoStale`): rejected, with a witness added.** `Deliver` fires only on a stream
  in `st` that `Bound` refuses, so S3 is implied by S1 in every model; it is the observable consequence (a byte read),
  not a separate guard. It is not vacuous: its pre-state (an open stream that an enabled change would refuse) is reached
  by the sound model in 4 states (new witness `IV1PQLinkWitnessRefusable`, `NoRefusable` violated), and M9 violates it
  in 6 states, one after `StreamBound` (5 states, ad-hoc run). `NoStale` is a witness: the sound model violates it in
  4 states, as listed; the reviewer's scenario (a stale proof, then a change that admits its key) is the rule working.
- **B2 (two proven connections, one key): accepted.** Vector A8; witness `IV1PQLinkWitnessTwoLinks` (Wide reaches
  `hd` and `hr` both proven with a project stream, 8 states); sound config `LinkEligibilityRebind.cfg` (`hd`, `hr`,
  bounds None/KH/KA: both kept at a matching change, both closed at a re-admission under KA); model mutant M17
  (`Keeps <- KeepsBestOnly`: only libp2p's best connection is re-judged) caught by `StreamBound` (7 states); Go M17.
- **B3 (R-E6 not in the model): accepted.** Slot `rs`: a relay server's connection with P's PeerID, up without a proof
  (`cs = "noproof"`), ended by A; in Host and Joiner. Model mutant M15 (`Gate <- GateNoProofAdmits`, today's
  `linkProven`) caught by `StreamBound` (3 states: a lobby stream on `rs` while P is a stranger). Overriding only the
  « proven » test is masked in the model (no key on `rs`, and `Bound` needs one), hence B4.
- **B4 (a proven connection with no key): accepted.** `TestNilProvenKeyNeverBound`; M16; `TestExpectAdmits` covers the
  nil key.
- **Probe vector: accepted.** A9.
- **Gate:** the TLC verdict lines are checked by exact count (22) as well as presence; `TestLinkScopeModel` must print
  rapid's « [rapid] OK, passed 200 tests » and one summary line, after `rapid.Check` returns:
  `link-scope-model: checks=<n> steps=<n> connect=<n> proof_end=<n> change=<n> open=<n> serve=<n> lose=<n> key_refused=<n> rejudge_closed=<n>`
  (completed property runs, actions run per kind, refusals for the key, re-judgement closes; thresholds in the gate);
  the netsim readout names its source of truth (`spec.md` § 8) and the gate recomputes it from the raw link entries.

| Id | Code change | Killed by |
|---|---|---|
| M15 (refined) | the gate's « needs no proof » branch admits at once, membership only (today's `linkProven`) | `TestRelayServerConnCarriesNoScopedStream` (both cases: a stranger's lobby stream, a member's sync stream) |
| M16 | `Expect.Admits` drops its nil-key guard: an empty expectation admits a nil key | `TestNilProvenKeyNeverBound`, `TestExpectAdmits` |
| M17 | the expectation setter re-judges only the connection libp2p would pick (`bestConnToPeer`), not every connection of P | `TestLinkScopeVectorsOnNodes` (A8) |
