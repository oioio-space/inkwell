# NI2bw: named tests (draft, before the gate is frozen)

Plan: `docs/plans/2026-12-08-ni2bw-one-epoch.md`. Rule: spec §9.3 (« une époque par connexion »), §8.7.3 (bound).
Each test names the rule it proves and must be red on f76b840 (today's `#acceptHandshake`) for the reason given.
Layer (rule 16): the scripted adapter (`scripted()` of `receiver-restart.test.ts`, one adapter, frames driven by hand)
for the handshake rules; `SimNet` with Vitest fake timers (`vi.useFakeTimers`, `advanceTimersByTimeAsync`) and real
automerge-repo 2.5.6 for the end-to-end effect. No real-time wait, no `net.settle()` in any of them.

## New file `frontend/src/net/one-epoch.test.ts`

| # | Name | Model counterpart | Red today because |
|---|---|---|---|
| T1 | `NI2bw: two devices that connect at once each announce the other once and end no epoch (§9.3)` — SimNet, `link("X","Y")` (both PeerUp in one step, the arrives cross), advance 500 ms; events of each adapter exactly `["up:Y"]` / `["up:X"]` | `OneEpochPerOpen`, `WitnessCross` | each side logs `up, down, up` (the welcome ends the epoch) |
| T2 | `NI2bw: a find started at the crossing resolves (§9.3)` — SimNet, fake timers; `Y.repo.find(url of X's doc)` issued in the `peer-candidate` handler of Y (the crossing announce, before X's welcome is read); advance 2 s; the handle is ready with X's heads | the defect of `obs.test.ts` (announce 3095, re-announce 3109, unavailable 3254 ms) | the welcome's `#gone` ends the find as « Document … is unavailable » |
| T3 | `NI2bw: a welcome from an announced peer ends no epoch and is never answered (§9.3)` — scripted: `arrive` → `["welcome"]`, `["up:peer"]`; then `welcome` → events unchanged, no handshake sent | `WelcomeResets` (mutant) | today: `down:peer, up:peer` |
| T3b | `NI2bw: a peer is not announced when our own arrive is sent (§9.3)` — scripted: PeerUp; one `arrive` sent, no `up:peer` until the peer's handshake | `AnnounceOnSend` (mutant) | passes today; guards against the eager announce |
| T4 | `NI2bw: a retried arrive whose acceptance dropped held messages restarts the dropper's session, and the dropped change is resent (§9.3, P-18)` — the scenario of NI2br's late-welcome test (`receiver-restart.test.ts:115`): Y's budget spent, X's third restart kept, X sends, Y holds, the 20 s retry accepts; Y sends no `welcome` for it but its own `arrive` (and logs `down:X`, then `up:X` on X's `welcome`); Y ends with `[0, 7, 1]` | `WelcomeIgnored`, `WitnessLateArrive` | Y answers `welcome` |
| T5 | `NI2bw: a retried arrive that dropped nothing is answered by a welcome (no extra epoch, §9.3)` — scripted: 3 arrives, a 4th kept, nothing held, advance 20 s; the last handshake sent is `welcome`, the peer's events gain one `down, up` (the arrive's own end of epoch) and no more | `RestartsBounded` (two `#gone` per restart) | passes today; guards against « every retry answers arrive » |
| T6 | `NI2bw: an arrive read in order is answered by a welcome even when it drops held messages (§9.3)` — scripted: a held message (document not ready), then `arrive` within the budget; the answer is `welcome` | `NoPingPong` | passes today; guards the in-order path |
| T7 | `NI2bw: a device whose own arrive is unanswered announces the peer on the peer's arrive (§9.3)` — scripted: PeerUp (own `arrive` sent), then the peer's `arrive` (the own one was lost and the peer restarted); `up:peer` at once, `welcome` sent, no further `welcome` needed | `AwaitNoCross` (mutant: the brief's candidate deadlocks) | passes today; guards against the rejected candidate |
| T8 | `NI2bw: an own restart sends a new arrive while the previous one is unanswered (a lost welcome, §9.3)` — scripted: PeerUp, PeerDown, PeerUp with no handshake read between; two `arrive`s sent | `LostWelcomeNoRetry`, `Answered` | passes today; guards against « one arrive outstanding is enough » |
| T9 | `NI2bw: the late restart's arrive is answered by one welcome, and nothing answers that welcome (no ping-pong, §9.3)` — continuing T4: X answers Y's `arrive` with one `welcome` and ends its epoch once (`down:Y, up:Y`); Y announces X on that `welcome` (`up:X`) and sends nothing back; no further handshake in 60 s of fake time | `NoPingPong`, `RestartsBounded`, `OneEpochPerOpen` | today Y answers the late `arrive` with `welcome` and X's late `welcome` ends a second epoch |
| T10 | `NI2bw: the end of a cooldown sends no arrive when the peer is announced again (§9.3)` — scripted (review round 1): the hold overflows (AH-3: `#gone`, cooldown, `#scheduleReset`'s timer armed); the admission clock (`performance.now`, stubbed apart from the fake `setTimeout`) passes the cooldown's end before the timer fires; the peer's `arrive` is accepted (`up:peer`, `welcome` sent); the timer then fires: no `arrive` sent. Second half: without the peer's handshake, the timer sends its `arrive` (the cooldown's own restart is kept) | `NoSilentLossSym`, `ResetBare` (mutant NW6: the timer sends its `arrive` whatever) | today the timer sends `arrive` from the live epoch; the peer drops our held data and its `welcome` ends nothing |

## Tests whose assertion changes (superseded rule, not weakened)

- `receiver-restart.test.ts:204` « a welcome is never answered and an arrive never answered by an arrive »: the
  middle step expects `["up:peer"]` unchanged after the `welcome` (was `down, up`: NI2br's rule, superseded by §9.3).
- `receiver-restart.test.ts:115` « a late welcome from an announced peer restarts the session »: becomes T4 (renamed;
  same scenario, same end state, plus the `arrive` answer). The Opus review replays NI2br's ts-mutants
  (`gates/NI2br.toml` `ts-mutants`) against the new suite (CLAUDE.md, E2E3g).
- `WailsNetworkAdapter.test.ts:77` « announces a peer only after the repo handshake »: `expect(seen).toEqual(["b"])`
  exactly, without `net.settle()` and without the comment on the crossed arrives (stronger).
- `WailsNetworkAdapter.test.ts:94` « emits peer-disconnected on PeerDown and re-handshakes on reconnect »: the
  `settle()` at :103 and its comment go; `events` before the partition is exactly `["up:b"]`.

## The 12 `net.settle()` tagged NI2bw: all removable, as proof

Each is a wait for « the handshake round ends » before the first `find`; with one epoch per connection the `find`
survives the round, so the line goes (and, where the test then awaits `find`, that await is the proof). The gate's
`no-settle` criterion checks that no `NI2bw` tag is left in `frontend/src` and pins each removed wait by its place: the
line before it and the statement after it follow each other within three lines with no wait between (review round 1).

| File | Line | Test |
|---|---|---|
| `src/net/WailsNetworkAdapter.test.ts` | 358 | NI-4 C4: counts the sync messages sent to and accepted from each peer |
| `src/net/WailsNetworkAdapter.test.ts` | 379 | NI-4 C5: converged peers exchange no sync message, and the counts survive a reconnect |
| `src/net/WailsNetworkAdapter.test.ts` | 412 | convergence under link flaps (seeded): 3 peers converge |
| `src/net/enforcement.test.ts` | 91, 162, 182, 193, 217, 284, 307, 543 | the enforcement scenarios (each awaits `find` next) |
| `src/obs/obs.test.ts` | 74 | the editor observation test of the trace |

Untagged waits on the same cause, removable too: `WailsNetworkAdapter.test.ts:90` and `:103`. The other `settle()`
calls (`admission-sharing`, `fileAdmission`, `receiver-restart`, `enforcement.test.ts:261, :549`, `obs.test.ts:91`)
wait for something else (a convergence, a delivery after a change) and stay.

Each `withMutant` case (NW1-NW6 of the gate) runs the test's own check on the mutated copy inside the callback,
`await expect(check(m)).rejects.toThrow(/§9.3 .../)`: the matcher names the rule (the check's assertion messages carry
it), and the `withMutant` call itself is awaited outside any `expect(` so that an anchor found zero or two times fails
the test.

## Gate sketch (for `gates/NI2bw.toml`, skill `new-gate`)

lint, pregate, spec (§9.3 text and CHANGES), tla (the `NoSilentLoss` family: 2 sound runs, 15 mutants, 5 witnesses,
exact verdict lines), ts-named (T1-T9 and the four changed tests, no `NI2bw` tag left), ts-mutants (Stryker on
`#acceptHandshake` and the retry path of `#schedulePending`: the late-answer condition, the `welcome` branch),
regression (`fe:check` of `src/net` and `src/obs`, under `heavy.sh`, run twice under load as the defect was found
there). No Go and no netsim criterion (the transport is not touched; PC1b).
