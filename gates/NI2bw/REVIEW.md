# NI2bw: reviews before the freeze

## Cross-family review, round 1 (2026-12-09)

Reviewer: NVIDIA Nemotron (free model, through opencode, read-only on this worktree). Scope: the spec and CHANGES diff
(§9.3, §8.7.3, §8.7.9), the plan, `NoSilentLoss.tla`/`.cfg` and its mutants, the README rows, the test and timing
drafts, `gates/NI2bw.toml`, `WailsNetworkAdapter.ts` and `admission.ts`. Verdict: « fix first », 17 findings. Full
text: `review-nemotron-round1.md`. Each finding was checked against the files, and every claim about behaviour with
TLC (scratch runs on the pinned jar under `scripts/heavy.sh`, then `mise run formal`). Triage by the integrator (Opus),
fixes by the formal-modeler (Opus).

| # | Finding | Verdict | Evidence and action |
|---|---|---|---|
| S1 | §9.3 does not say how a side knows its late acceptance « dropped held messages »; the code resets the queue unconditionally | accepted | §9.3 now defines it: the peer's hold queue (AH-3) is not empty at the acceptance, before its reset (the model's `dropped == held[q] # {}`); plan, fix 2 |
| S2 | « an `arrive` is never answered by an `arrive` » reads as contradicted by the late restart | accepted (wording) | §9.3: an `arrive` is never the answer to a handshake; the dropper's is its own restart (P-18), at most one per kept `arrive`; `NoPingPong` holds in every sound run |
| S3 | no bound on concurrent unanswered `arrive`s | rejected | each is an own restart's: `NoPingPong` (arrives ≤ own restarts) and `RestartsBounded` bound them, the receiver's budget paces them; also the 2-token, 2-self-restart run below: no error |
| S4 | « at most two `#gone` per restart » is a per-restart claim; `RestartsBounded` proved a sum | accepted | the sum did not see NI2br's third `#gone`: mutant `WelcomeResetsBound` passes it (3 ≤ 2 × 2) but violates the new charge (depth 8: three `#gone`, two charged). `RestartsBounded` now charges every `#gone` to an own restart or an accepted `arrive`, at most one each, none to a `welcome`; §8.7.3 names the two |
| S5 | « not announced on our own `arrive` » not enforced in the code | rejected | the code never announces on send; the observable is the `peer-candidate` event that `#announce` emits, which T3b checks and its `withMutant` NW2 (announce on send) must turn red |
| M1 | the hold at Y only hides symmetric late chains | accepted, and it found a defect | new constants `Writers`, `Holders`; run `NoSilentLossSym` (both write and hold) violated `NoSilentLoss` at depth 18: X's hold overflows, after the cooldown X accepts Y's `arrive` and writes, then `#scheduleReset`'s timer sends a bare `arrive` from that live epoch; Y drops X's held change and its `welcome` ends nothing (NI2br's `welcome` rule hid it). Fix: the end of a cooldown sends no `arrive` when the peer is announced again (`ResetSkipsAnnounced`, §9.3 « tout `arrive` part d'un côté dont l'époque est terminée »), mutant `ResetBare`, test T10 with `withMutant` NW6. With it `NoSilentLossSym` keeps every property (`RestartsBounded` with `2 × late ≤ own` included) and both sides make a late restart in one run (`WitnessLateBoth`, depth 20) |
| M2 | the model restarts whenever Y holds data, even with nothing dropped | rejected | the model restarts only when the hold is not empty at the acceptance, which is the drop (S1's condition); an empty hold answers `welcome` (T5) |
| M3 | `RestartsBounded` is global, not per restart | accepted | same fix as S4 |
| M4 | `AwaitNoCross` sets `WelcomeRestarts <- Restarts`, so the awaited `welcome` ends the epoch | partly accepted | misread: `WelcomeEnds` excludes the awaited `welcome`; but the two NI2br overrides blurred what the mutant shows. It is now `AwaitMode <- Strict` alone, every other rule as adopted: `NoSilentLoss` violated at depth 9 (X's `arrive` lost, Y restarts, X answers and waits for a `welcome` that never comes) |
| M5 | `Budget = 1` hides the burst of 3 | rejected with a run | the refill is nondeterministic, so 1 token reaches accept, keep and late retry; deeper run, `Budget = 2`, `MaxSelf = 2`, safety: no error, 3 574 462 distinct states, depth 37, and the late path reached (depth 18); README |
| M6 | a one-message hold cannot overflow | rejected | `HoldOverflow` is a fault enabled whenever the hold is not empty, so it stands for any capacity; `WitnessSharedSlot` reaches the reset path; the model's comment now says so |
| G1 | T3b passes today and proves nothing | rejected | it is a guard by design (`tests.md`: « passes today »); its `withMutant` NW2 makes it prove the rule |
| G2 | `ts-mutants` checks syntax only; mutants are not run | partly accepted | misread: `withMutant` imports the edited copy and the test's own check runs on it, so the test passing is the kill (Vitest runs every case in this criterion). Real gap: a bare `.rejects.toThrow()` or an `expect(withMutant(...))` would count a stray error or a missing anchor as a kill. The criterion now refuses both and wants, after each tagged `withMutant`, a `.rejects.toThrow(` whose matcher names §9.3 or P-18; tried on four synthetic files (the right shape passes, each of the three cheats is named) |
| G3 | the 22-line count mixes sound runs and mutants | rejected | TLC prints one verdict line per run whatever it checks, and sound and mutant lines are different exact strings; now 26 lines |
| G4 | `no-settle` counts calls, not the removed sites | accepted | stripping a tag, or swapping a kept wait for a removed one, kept the counts. Each of the 14 sites is now pinned by the line before it and the statement after it (at most three lines apart, nothing that waits between), the 4 kept settles in place, counts exact; red today for 26 reasons, green on a simulated final tree |
| G5 | `spec` pins exact French sentences | rejected | intended: the gate freezes the decided text; a reworded rule must change the gate |
| G6 | the netsim criterion is no proof of the rule | rejected | the gate says so (« an environment check ... not a proof of the rule », PC1b); the rule's proofs are `tla`, `ts-named`, `ts-mutants` |

After the fixes, `mise run formal`: the 26 `NoSilentLoss*` verdicts as pinned (3 sound, 17 mutants, 6 witnesses);
`NoSilentLoss` 201 886 distinct states (depth 30, 95 s), `NoSilentLossSym` 493 077 (depth 39, 433 s), `NoSilentLossRearm` 201 886 (91 s); 671 s for the family on 8 workers, exit 0 (`INKWELL_TLA_ONLY='^NoSilentLoss' INKWELL_TLA_WORKERS=8 timeout 900 mise run formal`; Alloy reused); the `tla` criterion's check passes on those lines and its cap is now 1000 s (sum 2525 s). `python3 scripts/gate-guard.py --base HEAD`: pass (the `tla-check.sh` entry of
`gates/guard-overrides.json` renewed). `mise run pregate`: pass (inventory 0 unfiled, base guard pass). A second round goes to the same family on the
new diff (the model change of M1 is a design change: method v2, rule 3).

## Round 2 (free model via opencode, 2026-12-09): verdict « freeze »

Scope: the round-1 fixes, chiefly the symmetric run and the rule that no `arrive` leaves a live epoch.

- R2-1 to R2-5 (major as worded): `#scheduleReset` still sends an `arrive` from a live epoch; `#acceptHandshake` never restarts the dropper; `admission.reset` does not report whether the hold queue was non-empty; no tracking of an unanswered own `arrive`; `#restart` mirrors no awaiting state. **Accepted as the implementation checklist of step 2, not as spec or gate defects.** The code is unchanged at freeze by design (the gate is red until it exists). T1–T10 and NW1–NW6 prove each item once it is written. R2-3 fixes the API: `reset` must say whether it dropped held messages. R2-4 and R2-5 need no ghost state in the product: `OneEpochPerOpen` and `Answered` are model properties, and the named tests check their observable effect (one `peer-candidate` per round; every own `arrive` answered).
- R2-6 (stub tests pass `ts-named`): rejected. `ts-named` runs the tests, and each title's assertions are pinned in the source. `ts-mutants` requires each test to fail under its mutant, so an empty body is caught.
- R2-7 (line numbers in `no-settle`): rejected. The `:90`-style numbers are comments. The check matches the anchor strings around each removed wait, not positions.
- R2-8 (no-op mutant): rejected. Each `withMutant` must make its test reject with a §9.3/P-18 message, so a no-op mutant fails the criterion.
- R2-9 (spec presence check): rejected. The same answer as round 1 G5: normative correctness is this review's job, and the model is pinned by `tla`.
- R2-10 (a mutant config could override the wrong operator): rejected. `tla` pins the exact violation line of each mutant, and the line names the violated property, so an override of the wrong operator gives another line or a pass.
