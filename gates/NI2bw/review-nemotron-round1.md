## Adversarial Review of NI2bw Specification Change and Frozen Gate

### 1. Spec Defects (major)

**S1. [Major] `docs/protocol/spec.md:3397-3420` — Late-arrive restart detection mechanism unspecified**  
The spec states "ce côté ne répond pas `welcome` : il DOIT redémarrer sa propre session" but does not define *how* the side detects it "dropped held messages". The model uses `dropped == q = "Y" /\ held # {}` (line 241) but the code's `#acceptHandshake` (WailsNetworkAdapter.ts:672-681) calls `#admission.reset(from)` unconditionally, clearing the hold queue *before* any check. No guard exists in the code to detect whether held messages were actually dropped vs. the queue being empty.

**S2. [Major] `docs/protocol/spec.md:3413-3414` — Contradiction: "un `arrive` n'est jamais répondu par un `arrive`" vs. late-restart path**  
The late-arrive restart sends an `arrive` (via `#restart` → `#sendHandshake(peer, "arrive")`) *in response to* the late retried `arrive`. This is an `arrive` answering an `arrive`, violating the stated rule. The spec must clarify this is an *own restart's* `arrive` (P-18), not a handshake response.

**S3. [Major] `docs/protocol/spec.md:3415-3417` — `Answered` property assumes `RearriveWhileAwaiting == TRUE` but no bound on concurrent unanswered arrives**  
The spec says "un propre redémarrage envoie un nouvel `arrive` même si le précédent reste sans réponse". The model allows this (`RearriveWhileAwaiting == TRUE`, line 106) but the code's `#restart` sends immediately (line 149). With `MaxSelf = 1` in the model, only one self-restart is explored; the gate does not bound how many concurrent unanswered `arrive`s can exist in the implementation.

**S4. [Major] `docs/protocol/spec.md:2679` — `#gone` bound "au plus deux `#gone` par redémarrage" may not hold with late-arrive restarts**  
`RestartsBounded` (NoSilentLoss.tla:494-496) allows `gones ≤ 2 * own`. A simultaneous open with late-arrive restarts on both sides: `own[X]=1, own[Y]=1, lateR=2` → `gones` could reach 4 (2 per side: one on own restart, one on peer's late arrive). But a transport loss *plus* a late-arrive restart could push `gones` to 3 for one side. The bound "au plus deux" is stated per restart, not per side per round; the invariant is global.

**S5. [Minor] `docs/protocol/spec.md:3401` — "Le pair n'est pas annoncé à l'envoi de son propre `arrive`" not enforced in code path**  
The code's `#sendHandshake` (line 849-859) does not call `#announce`; `#announce` is only called from `#acceptHandshake` (line 680). However, the `AnnounceOnSend` mutant (AnnounceOnSend.cfg) tests this. The spec sentence is correct but the gate's `ts-named` T3b only checks events, not that `#announce` wasn't called internally.

---

### 2. Model Defects (major)

**M1. [Major] `docs/protocol/tla/NoSilentLoss.tla:19-20, 141` — Asymmetric hold abstraction hides symmetric late-arrive chains**  
The model only holds X's data at Y (`held \subseteq Data`, line 141; `HeldOut(p)` only for Y, line 219). The plan explicitly acknowledges: "The model holds data at Y only; a chain of late answers needs a held drop at each late retry on alternate sides... bounded, not modelled symmetric". A scenario where both peers hold data and both accept late retried arrives (alternating) is not explored. This could reveal ping-pong or unbounded restarts not caught by the current mutants.

**M2. [Major] `docs/protocol/tla/NoSilentLoss.tla:241-242` — `dropped` condition assumes Y always holds data on late retry**  
`dropped == q = "Y" /\ held # {}` triggers restart whenever Y has *any* held data. But the code's `#admission.reset` clears the queue unconditionally (admission.ts:377-383). If the hold queue is empty (no data actually dropped), the side still restarts per the model, causing unnecessary restarts. The model should distinguish "acceptance dropped held data" from "acceptance cleared empty queue".

**M3. [Major] `docs/protocol/tla/NoSilentLoss.tla:494-496` — `RestartsBounded` does not account for late-arrive restarts increasing `gones` beyond 2 per own restart**  
`gones["X"] + gones["Y"] <= 2 * (own["X"] + own["Y"])`. Each `own` restart causes at most 2 `#gone` (one on self, one on peer's arrive). But a late-arrive restart increments `own` (line 254) and `lateR` (line 255). If a side has `own=1` (transport loss) and `lateR=1` (late arrive), `own=2` allows `gones=4`. However, the *per-restart* bound "au plus deux" in §8.7.3 is violated if one restart causes 3 `#gone` (e.g., own restart → `#gone`, peer's arrive → `#gone`, late arrive → `#gone`). The invariant is global, not per-restart.

**M4. [Major] `docs/protocol/tla/mutants/NoSilentLossAwaitNoCross.cfg:10` — `AwaitNoCross` mutant sets `WelcomeRestarts <- Restarts` (TRUE) but candidate A was "welcome ends no epoch"**  
The rejected candidate A (plan line 52) says "the awaited welcome ends no epoch". The mutant overrides `WelcomeRestarts` to TRUE, meaning the welcome *does* end the epoch in this mutant. This tests a different rule than the candidate. The deadlock found ("our arrive lost, we wait for welcome that never comes") might be masked because the welcome restarts the epoch, causing a different behavior.

**M5. [Minor] `docs/protocol/tla/NoSilentLoss.cfg:10` — `Budget = 1` does not match spec's "3 arrives in burst then 1 per 20s"**  
The model's arrive budget is 1 token (refilled at rate 1/20000). The spec (§9.3) and code (admission.ts:359) allow 3 tokens initially. With `Budget=1`, the model cannot explore the burst-refusal-retry path where 3 arrives are sent, the 4th is kept, and the retry accepts it 20s later. The mutant `RetryEarly` and `RetrySpins` test timing but not the burst capacity.

**M6. [Minor] `docs/protocol/tla/NoSilentLoss.tla:124` — `Hold = TRUE` but hold capacity is 1 message (`held \subseteq Data`)**  
Real AH-3 allows 4 per document, 1028 per peer. The model's single-message hold cannot trigger `HoldOverflow` (line 446) which requires `held # {}`. Overflow behavior (cooldown, `#scheduleReset`) is not exercised with the current constants.

---

### 3. Gate Defects (major)

**G1. [Major] `gates/NI2bw.toml:149-163` — `ts-named` T3b passes on current code but does not prove the rule**  
T3b: "a peer is not announced when our own arrive is sent". The current code *already* doesn't announce on send (`#sendHandshake` doesn't call `#announce`). The test checks `events` but not that `#announce` wasn't called. A future change adding eager announce (the `AnnounceOnSend` mutant) would be caught by the mutant kill (NW2), but T3b itself is not a strong assertion — it's a regression test for a bug that doesn't exist yet.

**G2. [Major] `gates/NI2bw.toml:249-300` — `ts-mutants` criterion checks structure only, not that mutants are killed**  
The criterion verifies each test has a `withMutant` tagged NW1-NW5 and at least one `.rejects.toThrow(`. It does *not* run the mutants to confirm the test actually fails on the mutated code. The gate assumes "the named test passing is the kill" but the check is purely syntactic. A test with `.rejects.toThrow(` that never throws would pass this criterion.

**G3. [Major] `gates/NI2bw.toml:109-144` — `tla` criterion expects exactly 22 verdict lines but the model has 15 mutants + 5 witnesses + 2 sound = 22; however, `NoSilentLossRearm` is a sound *run*, not a mutant**  
The `want` list includes `NoSilentLossRearm` as a sound run (line 116) but the `NoSilentLossRearm.cfg` overrides `RetryEarly <- Early`. This is a *variant* of the sound model, not a mutant. The criterion counts it as one of the 22 verdicts. If TLC adds/removes a verdict line for this config (e.g., a new invariant checked), the count changes. The criterion should separate sound runs from mutants/witnesses.

**G4. [Major] `gates/NI2bw.toml:230-247` — `no-settle` checks exact counts of `settle()` calls but not that the *specific* 12 tagged lines are gone**  
The check counts `settle()` occurrences per file (lines 239-242). If a test is refactored and a `settle()` moves to a different line or file but the count stays the same, the criterion passes. The plan lists exact line numbers (drafts/ni2bw/tests.md:44-48); the gate should verify those specific lines are removed.

**G5. [Minor] `gates/NI2bw.toml:56-97` — `spec` criterion uses whitespace normalization but checks for exact French sentences**  
A spec reflow that rewords "seul un `arrive` termine l'époque du pair qui le reçoit" to "l'époque d'un pair ne se termine que sur un `arrive` qu'il reçoit" would fail the check despite semantic equivalence. The comment says "whitespace-normalised, so a reflow is no failure" but the check is substring-based on normalized text, not semantic.

**G6. [Minor] `gates/NI2bw.toml:314-321` — `netsim` criterion runs scenarios 5 and 8 "strict" but these are environment checks, not proofs**  
The plan states: "scenarios 6 and 7 carry known failures that this block neither causes nor fixes". Scenarios 5 and 8 are "an environment check of the arrival path". The gate treats them as pass/fail criteria but they do not verify the NI2bw rule; they only check the product doesn't regress the arrival path. This is documented but the criterion name "netsim" implies a stronger guarantee.

---

### Summary

| Category | Major | Minor |
|----------|-------|-------|
| Spec     | 4     | 1     |
| Model    | 4     | 2     |
| Gate     | 4     | 2     |

**Verdict: fix first** — The spec lacks a detectable condition for the late-arrive restart (S1), the model's asymmetric hold abstraction (M1) and unconditional `dropped` trigger (M2) miss symmetric late-arrive chains, and the gate's `ts-mutants` (G2) and `no-settle` (G4) checks are structural only. These must be addressed before freezing.

---

**freeze** or **fix first**: fix first
