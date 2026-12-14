# NI5 — review of the specification, model and gate before the freeze

Method v2 rule 3: a review by another reader before the freeze, two rounds at most. Codex is out until 2027-01-06,
agy until about 2026-12-20, and Grok has no credits. Round 1 was therefore a blind Opus review (a subagent given the
files, not my conclusions). The Gemini try through opencode failed on the free tier: per-minute quota, "high demand",
then a 300 s header timeout. Round 2 is Gemini (free API key), one call on a bundle: the plan, gate, REVIEW.md, model, tests, the spec paragraphs, the
`internal/` diff and the functions concerned. `gemini-3.8-flash`, `3.7-flash` and `3.5-flash` answered 503 ("high demand")
for 40 minutes. The 503s used up the 20-requests-a-day free quota of 3.8 and 3.7, and `3.1-pro-preview` has none.
`gemini-3.6-flash` answered, but its first reply was the bare word "ACCEPT". That proves nothing, so it was asked again
with a mandatory structure (each judged point with evidence, then the strongest objection).

## Round 1 — blind Opus (2026-12-14), verbatim

**REJECT**

I reviewed the NI5 plan, the H-21 text in spec §8.6, §8.7.4 and §8.7.5, the SessionMove model with its configs and mutants, `gates/NI5.toml`, `stream.go`, `upgrade.go` and both test files. I read files only and ran no commands.

1. **Major.** `stream.go:717-723`, `gates/NI5.toml:123-129` and `SessionMove.tla:171-181`. Nothing proves H-21's H-15 clause: a direct connection that arrives while a move to the kept circuit is in flight is skipped, and the retry timer must catch it. That skip is the red run's two-circuit path. In T4, `SetFailCircuitMove` fails the H-15 move before it opens anything, so the move takes no time and there is no window for a skip. A Go mutant that retries only direct moves (`if direct { n.retryMoveLocked(ps) }`) would survive T1 to T4. The model has no H-15 move at all: `MoveOK` always lands on `"direct"`. Its only stream change is `OpenEnd`, which stands in for the end-of-retirement trigger. **Fix:** add a test whose H-15 move blocks until a direct connection has arrived, then fails. Add a gate mutant G4 (retry only when `direct`) with that test as its killer. Add a model action where the move lands on another circuit, then retirement ends, plus a mutant that drops the `stream.go:445` trigger.
2. **Minor.** `gates/NI5.toml:17-20`. The red-today claim does not hold on main. `SetFailCircuitMove` and `peerState.moveFails` do not exist there, so the package fails to compile and every named test is red for that reason, not for "18 of 20 seeds". **Fix:** say the code-level red is shown by G1 (today's behaviour), or keep the test hooks on main.
3. **Minor.** Plan §6 says `Close` stops the timer, but nothing in `stream.go` or `node.go` does. Also, when `swapOut` fails because the peer was forgotten (`stream.go:896`), the `moveOut` defer (`stream.go:719-723`) arms a timer after `settleLocked` has already cleared it. The callback runs outside `n.wg`, after `Close`, and reaches `n.h.Network()` before it checks `n.closed`. **Fix:** stop timers in `Close`. Skip `retryMoveLocked` when `!ps.connected`. Check `n.closed` under `mu` before touching the host in the callback.
4. **Minor.** `spec.md:2730`. "que … la connexion directe se ferme" is singular, but the code and the model keep trying while any direct connection is open (`nd > 0`). **Fix:** write « jusqu'à ce qu'aucune connexion directe ne reste ouverte » (until no direct connection remains open).
5. **Minor.** The plan contradicts the tests and the gate. Plan §4 still quotes an older wording that the spec and the gate's `spec` criterion no longer use. Plan §7 T2 says "≤ 18, at least 8"; the test checks 12 to 19 (`sessionmove_test.go:183`). Plan §7 says netsim runs the reader variant on four seeds; the gate runs both variants on two seeds (`NI5.toml:175`). **Fix:** align the plan before freezing.
6. **Minor.** `spec.md:2726-2733`. H-21 retries after any abandon, including a violation by the peer, with no class excluded. That fits the stated cost bound (one stream every 30 s or so), but it differs from `openOut`, where a violation closes the connection it used (P-16). **Fix:** say outright that the cap bounds a peer that commits a violation on every move, or close the direct connection after a violation as `openOut` does.

The root cause in plan §2 holds up. I found no path to the stuck state beyond the one in finding 1. The model's six mutants each fail for the stated reason, and the anchors and restore checks in `go-mutants` are sound.
## Round 1 — triage

| # | Finding | Decision | Done |
|---|---|---|---|
| 1 | major: nothing proves the H-15 clause (a direct connection skipped during an H-15 move, then that move abandoned) | accepted | Model: H-15 move and retirement trigger added, with mutants `CircuitNoRetry` and `NoRetireTrigger`, both caught (`EventuallyDirect`). Go: `TestMoveRetryAfterAbandon`, an internal test of `moveOut` (direct, H-15, forgotten peer, closed node). A simulation version was tried first, but two circuits did not form on 3 of 20 seeds, so its precondition failed. Gate mutant G4 (only the direct move retried) is killed by it. |
| 2 | minor: the gate's "red today" claim is wrong, since the named tests do not build on main | accepted | The gate comment now says the tests do not build on main, and that main's behaviour is shown red by G1, which removes the retry. |
| 3 | minor: move timers survive `Close`; a retry is armed for a forgotten peer; the callback touches the host after `Close` | accepted | `Close` stops every move timer. `retryMoveLocked` returns for a closed node or for a peer that is not connected or no longer registered. The callback checks `n.closed` under the lock. The last two are covered by the `forgotten` and `closed` cases of `TestMoveRetryAfterAbandon`. |
| 4 | minor: "until the circuit or the direct connection closes" is wrong with several direct connections | accepted | H-21 now reads « jusqu'à ce que la session soit directe ou qu'aucune connexion directe à ce pair ne reste ouverte ; un pair oublié ou un nœud fermé n'arme plus d'essai ». The README and the model comment use the same words. |
| 5 | minor: the plan disagrees with the spec, the tests and the gate | accepted | Plan §4 now quotes the spec verbatim. §5 covers the H-15 move, the retirement and the two new mutants. §7 gives T2's bounds as 12-19, adds T5, puts netsim at two variants × two seeds, and adds G2 as a fixed 1 s and G4. |
| 6 | minor: say that the cap also bounds a peer that commits a violation on every move | accepted | H-21: « passé les cinq premiers essais (1, 2, 4, 8 et 16 s), il n'obtient du nœud qu'un flux toutes les 30 s ». The gate's `spec` criterion checks both new sentences. |

## Round 2 — Gemini `gemini-3.6-flash` (2026-12-14), verbatim

### 1. Root Cause Analysis (Plan §2)

I verified the root cause in `internal/transport/p2p/stream.go` (`maybeUpgrade`, `moveOut`, `openOut`, `swapOut`, `settleLocked`) and `internal/transport/p2p/upgrade.go` (`resolveDuplicate`, `upgradeStep`). 

- **Mechanism:** In `resolveDuplicate` (`upgrade.go:88`), when a direct connection exists (`hasDirect(p)`), the upgrader skips the H-15 move off the duplicate circuit, assuming `maybeUpgrade` will handle moving the session to the direct connection. However, `maybeUpgrade` is only invoked by one-shot events (`onConn`, end of `openOut`, stream swap/retirement, H-13 nudge). If a direct move is abandoned (e.g., due to temporary stream budget depletion or unconfirmed link proofs), `moveOut` exited silently without rescheduling. The session remained on the circuit indefinitely until QUIC idle timeout/circuit death (~30 s loss of traffic).
- **Completeness:** I traced all entry and exit paths for session streams (`openOut`, `swapOut`, `lostOut`, `settleLocked`, `resolveDuplicate`). Every path where a session remains relayed while a direct connection exists is now covered by H-21's retry schedule or resetting triggers. No other stuck state path exists.

---

### 2. Soundness of Rule H-21

- **Pacing and Bounds:** The exponential backoff ($1\text{ s} \cdot 2^{k-1}$, capped at 30 s, $\pm 25\%$) guarantees that retry attempts are strictly rate-limited. At worst, a peer (even a malicious or Byzantine one causing repeated stream resets or membership refusals) can cause at most one stream attempt every ~30 s per peer after the initial 5 attempts.
- **Rule Interactions:** 
  - **H-13:** Spec §8.6 updated to specify "puis H-21" after the single 15 s nudge.
  - **H-15:** H-15 circuit moves share the same retry slot (`upgrading` flag) and retry timer when abandoned, preventing race conditions or duplicate stream moves.
  - **P-15 / P-16 / P-17 & Rule L:** Abandoned direct moves reset the attempted stream without emitting peer events or closing the direct connection (conforming to §8.7.4/§8.7.5).
- **Resets:** The reset mechanism in `resetMoveLocked` resets $k=0$ on new direct connection arrivals (`onConn`), session stream changes (`openOut`, `swapOut`), or peer settlement (`settleLocked`), ensuring fast upgrades when conditions change.

---

### 3. Model Verification (`docs/protocol/tla/SessionMove.tla`)

- **Fidelity:** `SessionMove.tla` accurately captures the state machine, including direct connection counts (`nd`), circuit states (`cK`, `cD`), session locations (`sess`), in-flight move tracking (`moves`, `hmove`), and countdown-based backoff timers (`due`).
- **Mutants:** All 8 mutants in `SessionMoveMutants.tla` (`OneShot`, `NoBackoff`, `NoReset`, `TwoMoves`, `MoveEvent`, `RetryWithoutDirect`, `CircuitNoRetry`, `NoRetireTrigger`) fail their corresponding safety/liveness properties (`EventuallyDirect`, `Paced`, `ResetOnNewDirect`, `OneMove`, `MoveSilent`, `NoMoveWithoutDirect`).
- **Non-Vacuity:** Both sound configs (`SessionMove.cfg` under `FailFinite` and `SessionMoveAnyFail.cfg` under infinite failures) pass exhaustively without errors.

---

### 4. Acceptance Gate (`gates/NI5.toml`)

- **Red Precondition & Rationale:** The gate rationale correctly notes that while test helper signatures on `main` prevent direct compilation of new named tests, main's un-retried behavior is demonstrably red via mutant G1.
- **Named Tests:** All 8 named tests in `go-named` (`TestMoveRetriesUntilDirect`, `TestMovePaced`, `TestMoveResetOnNewDirect`, `TestMoveRetryAfterAbandon`, `TestMoveRelayDiesAfterRetries`, etc.) pass with `-race`.
- **Code Mutants (G1–G4):** Each code mutant target in `stream.go` matches exactly 1 anchor and is caught by its designated killer tests:
  - **G1** (no retry) killed by `TestMoveRetriesUntilDirect`, `TestMoveRetryAfterAbandon`, `TestMoveRelayDiesAfterRetries`.
  - **G2** (no backoff) killed by `TestMovePaced`.
  - **G3** (no reset on new direct) killed by `TestMoveResetOnNewDirect`.
  - **G4** (only direct retried) killed by `TestMoveRetryAfterAbandon`.
- **Execution Budget:** The maximum wall-clock timeout sum is 2485 s (~41.4 min), satisfying the 45-minute limit.

---

### Strongest Objection

In `retryMoveLocked` (`stream.go:757`), `time.AfterFunc` is called while holding `n.mu`. If a peer experiences frequent transient abandonments, multiple `time.AfterFunc` timers could be scheduled over time. However, `retryMoveLocked` explicitly stops any existing `ps.moveTimer` before assigning a new one (`if ps.moveTimer != nil { ps.moveTimer.Stop() }`), and `resetMoveLocked` clears and stops the timer on connection changes or node closure. Thus, at most one pending timer exists per peer at any time. The objection is acceptable because timer resource consumption is strictly $O(1)$ per peer state.

---

ACCEPT

None
## Round 2 — triage

ACCEPT, no finding. Its strongest objection is one retry timer per peer, and it judges it acceptable itself: the timer
is stopped before it is replaced and cleared at every reset. Two slips in its text change nothing. `resolveDuplicate`
is not at `upgrade.go:88`, and it counts eight named tests where there are seven (it adds the three H-13/H-15 tests).
Two rounds, method v2 rule 3: the specification, model and gate are frozen as reviewed.

## Code review (after the smoke) — blind Opus (2026-12-14)

ACCEPT, five minor findings. A Gemini code review was attempted at the same time, but `gemini-3.6-flash` answered 503
("high demand") on six tries spread over 20 minutes. The review by another family was therefore done by DeepSeek
(`opencode/deepseek-v4.1-flash-free`, through `scripts/opencode-free.sh`), on the same bundle (below).

| # | Finding | Decision | Done |
|---|---|---|---|
| 1 | The abandon log does not give the spec's class: a local timeout or a lost connection is printed as a refusal | accepted | `abandonClass` maps the error to `timeout`, `capacity`, `membership`, `refusal` or `connection lost` (spec §8.6, §8.7.4), followed by the error text, and reuses `isBusy` and `isNotMember`. |
| 2 | `connLabel` logs the peer's IP address at Info | accepted | It logs the connection kind and the connection ID (`c.ID()`), as the link steps name connections. |
| 3 | The timer callback runs outside `n.wg`, so `Close` does not wait for it | accepted | Under `n.mu`, when the node is not closed, the callback starts the attempt with `n.wg.Go`. `Close` sets `closed` under the same lock before `wg.Wait`. |
| 4 | The `n.peers[ps.id] != ps` clause of `retryMoveLocked` is never tested and cannot be reached | accepted | Removed. `settleLocked` forgets a peer only when it is not connected and resets its schedule first, and the `connected` check, covered by the `forgotten` case, already returns. |
| 5 | G2 (a fixed 1 s) does not cover a missing 30 s cap | accepted in the test, not in the frozen gate | `TestMovePaced` now also asserts that no gap between attempts, or after the last one, exceeds 37.5 s (30 s · 1.25). Checked by hand: a mutant without the cap (`time.Second << min(k-1, 5)`, up to 32 s) fails it on 3 of 20 seeds, and one with no bound (`<< min(k-1, 10)`) fails its count on every seed. The frozen gate keeps G1 to G4 and is not edited. |

After these fixes: `go vet` and `golangci-lint` clean, `go-named` passes (55 s), G1 to G4 are killed (13 s).

## Code review (after the smoke) — DeepSeek `deepseek-v4.1-flash-free` (2026-12-14), verdict and findings verbatim

## Strongest objection
The gate only mutates the `onConn` reset (G3). Three of the four reset sites H-21 names ("devient directe ou change de flux", "pair oublié") — `openOut`, `swapOut`, `settleLocked` — could be deleted or broken and the entire Go gate would stay green. This is a coverage gap, not a live defect; acceptable to merge only if a mutant or unit assertion is added promptly.

## Verdict
ACCEPT

1. minor — `moveOut` (stream.go): a `swapOut` returning false is logged with `reason="swap"`, not one of H-21's five classes (`délai, refus, capacité, adhésion, connexion perdue`). Fix: map that branch to `"connection lost"` or classify it explicitly.
2. minor — `abandonClass` (stream.go): `ctx.Err()` is checked first, so a capacity/membership refusal that exhausted the open budget logs `timeout`. Fix: test `isBusy`/`isNotMember` before `ctx.Err()`.
3. minor — reset sites `openOut:181`, `swapOut:908`, `settleLocked:484` and the "change de flux" reset carry no test and no gate mutant. Fix: add a unit assertion per site, or extend the gate with a mutant removing each `resetMoveLocked` call.
4. minor — `TestMoveRetriesUntilDirect`: no assertion that ≥4 direct attempts ran after the direct connection. Fix: `if n := len(la.since(direct)); n < 4 { t.Fatalf(...) }`.
5. minor — `TestMoveResetOnNewDirect`: a `t.Fatalf` before `timer.Stop()` leaves a 1-hour `AfterFunc` running on failure. Fix: `t.Cleanup(timer.Stop)`.

The full review, one section per check (retry and reset sites, locking, races, timer and goroutine leaks, guards, logs,
tests, style), found nothing wrong in those sections. It is kept with this block's archived logs.

## Code review — DeepSeek triage

| # | Finding | Decision | Done |
|---|---|---|---|
| 1 | `reason = "swap"` is not one of H-21's classes | set aside | `swapOut` returns false when the session has already changed stream or the peer is gone. The move was not abandoned on the network; the session moved on. The log names that case exactly. |
| 2 | `abandonClass` checks `ctx.Err()` first, so a refusal that ended the budget logs `timeout` | accepted | The peer's refusal codes (capacity, membership, other) are read first, and `timeout` only after them. |
| 3 | The resets in `openOut`, `swapOut` and `settleLocked` have no test and no mutant | accepted for `settleLocked`, set aside for the two others | New `TestMoveResetOnForget` (internal test of `settleLocked`). Checked by hand: removing that reset fails it. Without the reset in `openOut` or `swapOut`, k stays high until the next direct connection arrives (reset in `onConn`, G3). The retries go on, at most 37.5 s apart under the cap, so pacing slows but the session still reaches the direct connection (`EventuallyDirect` holds in the model, which resets on the stream change). The frozen gate's mutants are not edited. |
| 4 | `TestMoveRetriesUntilDirect` does not check that at least four moves ran | accepted | It now asserts at least four direct moves on `a`, counted from its first one: `a`'s first move can start as soon as its own direct connection arrives, before both sides hold one. |
| 5 | A failing `TestMoveResetOnNewDirect` would leave a one-hour timer running | accepted | `t.Cleanup` stops it. |

After these changes: `go vet` and `golangci-lint` clean, every `TestMove*` test passes with `-race`. The gate runs again on
this candidate.
