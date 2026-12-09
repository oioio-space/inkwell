# NI2bw: one epoch per connection (a `welcome` ends no epoch)

Status: step 1, 2026-12-08. Rigour: **standard**, complete where it touches peer state (model with mutants). Defect
found by the NI2br push (`fe:check` under load); `PROGRESS.md` « NI2bw ». Supersedes one sentence of NI2br's §9.3 (« un
`welcome` accepté d'un pair annoncé termine aussi l'époque »), keeps every other NI2br guarantee.

## Place on the coherence map (rule 6, `docs/architecture/coherence.md` §7)

Notion: **the epoch of a peer's sync session** (the life of automerge-repo's sync state with that peer). Owner: the
webview adapter, `WailsNetworkAdapter.ts` (`#announced`, `#gone`, `#acceptHandshake`, `#restart`); Go only restarts the
transport session (`Node.Resync`, P-18), which reaches the adapter as PeerDown then PeerUp. The map has no row for it
yet: the integrator adds « Époque d'un pair | l'adaptateur de la webview (`#acceptHandshake`) | une fin d'époque par
`welcome` en plus de celle de l'`arrive` | NI2bw ». No other place ends an epoch; none is added.

## Defect and cause

Two peers that connect at once both send `arrive` on PeerUp. Each accepts the other's `arrive` with the peer
unannounced (no `#gone`), answers `welcome` and announces it (epoch 1). Then each reads the `welcome` that answers its
own `arrive`; NI2br's rule (`#acceptHandshake`, `WailsNetworkAdapter.ts:672`) makes a `welcome` from an announced peer
run `#gone` and announce again (epoch 2). automerge-repo's `endSync` drops the peer from every `DocSynchronizer`
(`CollectionSynchronizer.js:156-163`), and a `repo.find` in flight then reaches `#checkDocUnavailable`
(`DocSynchronizer.js:298-318`): « Document … is unavailable ». Trace (`obs.test.ts` under load): announce 3095/3101 ms,
re-announce 3109 and 3253 ms, find fails 3254 ms. The model reproduces it: mutant `NoSilentLossWelcomeResets` (today's
rule) violates the new property `OneEpochPerOpen`.

Why NI2br made the `welcome` restart: finding 1 of `NoSilentLoss` (`WelcomeIgnored`). An `arrive` kept by the budget
and accepted late by the 20 s retry, after the peer's data, drops that data (admission reset, AH-3); the peer must send
it again, and its `welcome` was the only message left to say so. The `welcome` cannot tell that case from a crossing:
in both, the receiver has the peer announced and reads the `welcome` to its own `arrive`.

## Fix (adopted): the side that dropped restarts; a `welcome` ends no epoch

1. A `welcome` never ends an epoch (it announces the peer if it is not yet; admission reset unchanged).
2. A **retried** `arrive` (accepted by `#schedulePending`'s timer) whose acceptance dropped held messages of the peer is
   not answered: the side that dropped restarts its own session with the existing `#restart(peer)` (`#gone`, the peer
   unannounced, its own `arrive`; today used by `scopeChanged`). That is rule P-18 applied to the webview's own drop:
   whoever sees a loss restarts its own session; the peer, which has us announced, ends its epoch on that `arrive`,
   answers `welcome` and sends again (§5.5 rule L).
   An in-order acceptance never needs it: the `arrive` precedes on its FIFO stream every frame of the epoch that follows
   it, so what it drops belongs to an epoch its sender already ended. « Dropped held messages » is observable: the hold
   queue of that peer (AH-3) is not empty at the acceptance, before `#admission.reset` empties it (conservative: data
   held from before the kept `arrive` also counts, which costs at most one extra restart).
3. (Review round 1, found by the symmetric model.) Every `arrive` leaves a side whose epoch has ended: the end of a
   cooldown (`#scheduleReset`'s timer) sends no `arrive` when the peer is announced again. Between the cooldown's end
   and the timer, a handshake of the peer can be accepted (the model's `Unblock` then `ResetFire`; the witness
   `WitnessSharedSlot` already reached it); the epoch it began follows everything the cooled side dropped, so nothing
   is owed. A bare `arrive` from that live epoch makes the peer drop the data it holds of us, and its `welcome` ends
   nothing: a silent loss (`ResetBare`, `NoSilentLossSym`, depth 18). NI2br's `welcome` rule hid it. Cost: one
   `arrive` fewer in that case (`#scheduleReset`'s timer checks `#announced`); the alternative, `#restart` there, ends
   an epoch the peer's handshake just began and charges a third `#gone` to the overflow's restart (§8.7.3).

Cost: one own restart only after a late retry that dropped data (budget exhausted, three `arrive`s in 60 s); no byte,
field or identifier changes. No ping-pong: an `arrive` is never the answer to a handshake; the late restart happens at
most once per kept `arrive` (one per peer), paced by the budget (1 per 20 s). `RestartsBounded` tightens from three
`#gone` per own restart to two. Rejected variant: answer the late `arrive` with `arrive` while announcing the peer at
once; it leaves a side announced while its own `arrive` is unanswered, a state no other path has, for no gain.

## Alternatives weighed

| Option | Verdict | Reason |
|---|---|---|
| A. The brief's candidate: no announce while our own `arrive` is unanswered; announce on its `welcome` (`AwaitNoCross`) | rejected | **Not live.** Our `arrive` lost (`LoseCur`: only the receiver restarts, decision 3 of NI2br), the receiver's restart sends `arrive`; we answer it but wait for a `welcome` that never comes. TLC: `NoSilentLoss` violated. There is no sender-side `arrive` retry to cover it: the only retry (`#schedulePending`) is the receiver's, for a refused `arrive`. |
| A'. Announce on the crossing `arrive`, keep the wait; the awaited `welcome` ends nothing (`AwaitKeep`) | rejected | The kept-`arrive` case comes back: with an empty budget the late acceptance drops data and its `welcome` is the awaited one, so nothing restarts (TLC scratch run: `NoSilentLoss` violated, depth 21). It needs a further rule (an accepted `welcome` forgets a kept `arrive`, `AwaitKeepSupersede`: safe, 226 122 states) and a wait state per peer, and a side that restarts twice within a round trip still lives a second epoch (`OneEpochPerOpen` violated, depth 12). |
| B. Epoch id (nonce) in `arrive`/`welcome`; a `welcome` resets only when the welcomer's id changed | rejected | Exact, as TCP's SYN-ACK acknowledges an ISN (RFC 9293 §3.5): the id must change only when the welcomer drops held data, i.e. it carries the same one bit as option 2 above, at the cost of a CBOR field (§9.2.3, `repo.cddl`), vectors and a per-peer id on both sides. |
| C. Tie-break by peer id (BGP collision detection, RFC 4271 §6.8; WebRTC « perfect negotiation » polite peer; libp2p's retired multistream simultaneous-open extension) | rejected | Those resolve two *connections* or two *offers* to one. Here the transport already has one session; the double epoch comes from what a `welcome` means, not from who leads. A tie-break would still need the late-`welcome` signal. |
| D. Keep held messages when accepting a handshake | rejected (already in NI2br) | Rewrites AH-3 and leaves the two ends in different epochs after a late `arrive`. |

The adopted fix is TCP's answer in spirit: in SYN-SENT, a crossing SYN moves to SYN-RECEIVED and **one** connection
results (RFC 9293 §3.5, figure 7); a connection is reset only by the side that holds the reason (an unacceptable
segment). Here the side that holds the reason (it dropped data) is the welcomer, so it signals with the message that
already means « restart » (`arrive`), and the `welcome` keeps one meaning: « accepted ».

## Model (`NoSilentLoss.tla`, README « NoSilentLoss »)

New rule operators: `WelcomeRestarts == FALSE`, `LateAnswer == "restart"`, and, for the rejected candidates,
`AwaitMode`, `SupersedeKept`, `AnnounceOnSend`, `RearriveWhileAwaiting`, `ResetSkipsAnnounced`; constants `Writers`
and `Holders` (who sends changes, who may hold the other's data). New properties: `OneEpochPerOpen` (§9.3: in a
handshake round, which an own restart of either side opens, simultaneous open included, each side starts at most one
epoch), `Answered` (liveness: every own `arrive` is answered by an accepted handshake); `RestartsBounded` gains the
per-restart charge of §8.7.3 (every `#gone` charged to an own restart or an accepted `arrive`, at most one each, none
to a `welcome`). Runs: `NoSilentLoss` (X writes, Y holds), `NoSilentLossSym` (both write and hold, review round 1),
`NoSilentLossRearm`. Mutants: `WelcomeResets` (today) → `OneEpochPerOpen`; `WelcomeResetsBound` (the same) →
`RestartsBounded` (the sum bound alone misses it); `WelcomeIgnored` (late retry answered by `welcome`) →
`NoSilentLoss`; `ResetBare` (today's `#scheduleReset`, symmetric constants) → `NoSilentLoss`; `AnnounceOnSend`
(announce on one's own `arrive`: safe, but two epochs per round) → `OneEpochPerOpen`; `LostWelcomeNoRetry` (no new
`arrive` while one is unanswered) → `Answered`; `AwaitNoCross` (candidate A, every other rule as adopted) →
`NoSilentLoss`. Witnesses: `WitnessCross` (a simultaneous open happens), `WitnessLateArrive` (the late path is
reached), `WitnessLateBoth` (late restarts on both sides in one run, symmetric constants). Verdicts and state counts:
README. Review round 1: `gates/NI2bw/REVIEW.md`.

## Spec and version

§9.3 rewritten (epochs, late `arrive`, no wait for the `welcome`); §8.7.3 one sentence (at most two `#gone` per
restart, was three); §8.7.9 the model's new properties and mutants; `CHANGES.md` « Bloc NI2bw ». **No version
change**: `/inkwell/sync/2.0.0` stays; no byte, field, code or identifier changes, only which of the two existing
messages answers a late `arrive` and what a `welcome` ends. A peer on NI2br's rule meeting an NI2bw peer still
converges except on the late path (its late acceptance answers `welcome`, which the NI2bw peer ignores); no version was
published (owner's decision, 2026-12-07), as for PQ1d2c4c.

## Gates (`gates/NI2bw.toml`, to freeze before the code)

TS (Vitest, `SimNet`, fake timers): `docs/plans/drafts/ni2bw/tests.md` (T1-T10, T3b). Criteria: `lint`, `pregate`, `spec`
(the §9.3, §8.7.3 and §8.7.9 sentences, CHANGES, the model README, ids still at 2.0.0), `tla` (the `^NoSilentLoss` family:
the exact 26 verdict lines, 3 sound runs, 17 mutants, 6 witnesses, and the rule operators of the sound model), `ts-named`
(the eleven new titles, the retained ones, two rewritten assertions checked in the source), `no-settle` (the 14 waits are
gone, each pinned by its place: proof the product no longer needs them), `ts-mutants` (six `withMutant` cases NW1-NW6,
one per rule, each in the test that proves it, with a matcher that names the rule), `regression` (protocol module, Biome, the consumers of the adapter), `netsim` (scenarios 5 and 8,
strict: an environment check of the arrival path; scenarios 6 and 7 carry known failures that this block neither
causes nor fixes). Mutation: Stryker on `#acceptHandshake` and `#schedulePending` is not in the gate (the six
`withMutant` cases are); the Opus review replays NI2br's ts-mutants against the new suite. No Go change.

### What NI2bw supersedes in `gates/NI2br.toml` (frozen, not edited)

Precedent: NI2br over NI2b, « on the owner's word » (first line of `gates/NI2br.toml`); NI2bw does the same for one
sentence of §9.3 (decision of 2026-12-08, `PROGRESS.md` « NI2bw »). A rerun of NI2br's gate after this block is red in
four criteria, each for the rule this block replaces, and in no other:
- `tla`: pins 18 verdict lines in the `^(NoSilentLoss|NI2b)` selection, now 28 (26 `NoSilentLoss*` and the two `NI2b*`),
  so « unexpected » lines; and `WelcomeRestarts == TRUE`, now `FALSE`;
- `spec`: pins « un `welcome` accepté d'un pair annoncé termine aussi l'époque, sans réponse » and « Époques (règle P-18,
  §8.7.3, bloc NI2br). », both rewritten;
- `ts-named`: pins the title « a late welcome from an announced peer restarts the session: ... », now T4 under its new
  title (the old title is gone);
- `ts-mutants`: NR2 (« a welcome from an announced peer ignored ») is the new product's behaviour, so its test (the old
  late-welcome title) is gone; the implementer retires the entry (`retired = "..."`, `scripts/netsim/mutants.py` format)
  or re-anchors it if the edit still applies; `mutants.py --check` (in `pregate`) judges it on the final code.
NI2bw's gate carries the new pins (the 26 verdicts, `WelcomeRestarts == FALSE`, the new title, NW1-NW6), and NI2br's
`regression` and other criteria stay green. `scripts/gate-guard.py --base HEAD` does **not** complain about NI2br's gate
(it guards a gate's own file and its dependencies; one dependency changed, `scripts/tla-check.sh`, with an entry in
`gates/guard-overrides.json` and this plan as decision). The red rerun of NI2br is recorded here, not guarded; no
criterion of NI2bw runs NI2br's gate (method v2, rule 6).

## Residual risks

- The symmetric run (`NoSilentLossSym`) has one change per side and the main run one writer; two faults were checked on
  NI2br's model only (README « NoSilentLoss »). The budget is scaled from 3 to 1 token with a nondeterministic refill:
  a deeper run with 2 tokens is recorded in the README; a larger burst only adds accepted `arrive`s before the keep
  [NI2bw].
- The frozen gate `gates/NI2br.toml` (`tla`) lists 18 verdicts and `WelcomeRestarts == TRUE`; it goes red if rerun
  after this change, as NI2b's did after NI2br [NI2bw].

## Sources

- [RFC 9293](https://www.rfc-editor.org/rfc/rfc9293.html) §3.5 (simultaneous open, figure 7; old duplicate SYN, figure 8).
- [RFC 4271](https://www.rfc-editor.org/rfc/rfc4271.html) §6.8 (BGP connection collision detection).
- [MDN, WebRTC perfect negotiation](https://developer.mozilla.org/en-US/docs/Web/API/WebRTC_API/Perfect_negotiation)
  (polite and impolite peers resolve glare).
- [libp2p simultaneous open](https://github.com/libp2p/specs/blob/master/connections/simopen.md) (deprecated, 2023);
  [go-libp2p #2330](https://github.com/libp2p/go-libp2p/issues/2330).
- [Saltzer, Reed, Clark, End-to-end arguments](https://web.mit.edu/Saltzer/www/publications/endtoend/endtoend.pdf).
- automerge-repo 2.5.6 (pinned): `CollectionSynchronizer.js:156-163` (`removePeer` → `endSync`),
  `DocSynchronizer.js:298-318` (`#checkDocUnavailable`). Code at f76b840: `WailsNetworkAdapter.ts:636-681`,
  `admission.ts:355-383`.

## TLC heap (2026-12-09, found by the first gate run)

The gate's `tla` criterion failed on its 1000 s cap: `NoSilentLossSym` finished its search in 6.5 min, but its final
liveness check ran past 8 min, where it takes 27 s alone. The GC log shows the cause: about 1.5 GB of the 2 GB heap
stays live, and TLC runs back-to-back full collections (135 in a 7-min run, 57 s of pauses, one every 0.5 s at the
end). Any extra memory pressure then stretches the run without bound. `scripts/tla-check.sh` now defaults to a 4 GB
heap (`INKWELL_TLA_XMX`): 8 full collections, 11 s of pauses, 6 min 34 s. `heavy.sh` still caps the job at 8 GB, and
no run, bound or cap changed. TLC's own guidance is to give the JVM most of the memory it may use, sized to the
model (<https://lamport.azurewebsites.net/tla/current-tools.pdf>, « Running TLC »).
