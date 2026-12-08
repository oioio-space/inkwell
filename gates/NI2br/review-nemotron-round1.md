# Adversarial Review: NI2br Design and Gate

## Blocking Defects

### 1. TLA+ Base Model Verifies Broken Behavior — `RetryRearm == "never"` instead of `"kept"`
**File:** `docs/protocol/tla/NoSilentLoss.tla:144`  
**Finding:** The base model defines `RetryRearm == "never"` with comment "`never` (today): a retry that accepts nothing is not re-armed; `\"kept\"`: re-armed while an arrive is kept (the repair for a clock that is not monotonic)". The plan explicitly states the repair is `RetryRearm == "kept"` (plan § "Webview repairs found by the model", finding 2). The sound run `NoSilentLoss` in the gate uses this base model, so it verifies **today's broken behavior**, not the repaired design. The separate `NoSilentLossRearm` run overrides this, but the primary sound run is invalid.

**Failing scenario:** A wall clock step-back causes the token bucket to go negative; the 20 s retry timer fires, finds 0.99999 token (due to `performance.now` coarsening), accepts nothing, and clears the timer. The kept `arrive` is forgotten permanently. The peer never resends. The base model passes because it models this exact broken behavior as correct.

### 2. TLA+ `LoseCur` Action Conflates Three Distinct Loss Paths with Different NI2br Behaviors
**File:** `docs/protocol/tla/NoSilentLoss.tla:319-325`  
**Finding:** The single `LoseCur(p, i)` action models "current stream's unread frames lost" and sets `owed` for **both** sender (`SenderSeesLost`) and receiver (`ReceiverSeesAbrupt`). But the plan's loss path table (rows 1–3) distinguishes three cases with different NI2br behaviors:
- Row 1 (connection lost while another lives, P-15 supersede): **receiver restarts; sender unchanged** (Decision 3)
- Row 2 (accepted stream reset after ACK, by either end): **receiver restarts** (sender sees it but doesn't restart)
- Row 3 (failed write): **sender restarts** (rule L); receiver's restart is the bounded second

The model makes the sender owe a restart in all three cases (`SenderSeesLost == TRUE`), contradicting Decision 3 for rows 1–2.

**Failing scenario:** Connection lost while another lives (P-15 supersede). Sender sees it via `watchOut` at `stream.go:385`. Per Decision 3, sender must NOT restart (`resync=false`). Model makes sender owe a restart, potentially causing double restarts and violating `RestartsBounded`.

---

## Major Defects

### 3. Gate's TLA Criterion Validates the Wrong `RetryRearm` Value
**File:** `gates/NI2br.toml:129`  
**Finding:** The gate checks `NoSilentLoss.tla` contains `RetryRearm == "never"`:
```python
for line in ("GoneOnArrive == TRUE", ..., "RetryRearm == \"never\""):
    if not re.search("^" + re.escape(line) + "$", nsl, re.M):
        bad.append(f"NoSilentLoss.tla lost the rule line « {line} »")
```
This cement the Blocking Defect #1 into the gate. A model with the correct repaired value `"kept"` would **fail the gate**.

### 4. No Go Test for Sender Restart on Failed Write (Rule L)
**File:** `gates/NI2br.toml:141-185` (go-named criterion)  
**Finding:** The plan states failed write restart "predates NI2b (rule L, OB tests), and the sender is the only side sure the frame never left" (plan § "Decision 3"). But the go-named tests only verify **receiver-driven** restarts. The sender's rule-L restart is not explicitly tested in NI2br's gate. The regression criterion runs broader tests, but a NI2br-specific gate should verify the rule-L restart still works under the new design (especially since the receiver now also restarts on the resulting reset, creating a "bounded second" restart per the plan).

**Failing scenario:** Sender's write fails (e.g., QUIC stream reset by peer after ACK). Sender must restart (rule L). If this is broken, the frame is lost silently unless the receiver's restart catches it — but the receiver's restart is paced (OB-6), adding unbounded delay.

### 5. Model Omits "If It Stays Connected" Condition for RDrop Restart
**File:** `docs/protocol/tla/NoSilentLoss.tla:339-344`  
**Finding:** The `RDrop` action unconditionally sets `owed[Q(p)] = @ \/ DropRestarts`. The plan's table row 5 states: "receiver restarts **the peer if it stays connected**". The Go test `TestNI2brRuleCloseDropRestarts` correctly includes this condition ("the peer keeps another: restart"). The model should track connection count or at least gate `DropRestarts` on `~down[Q(p)]` (peer not fully down).

**Failing scenario:** Peer has only one connection. R-E3 drops queued frames. Receiver owes restart but has no connection to send `arrive` on. Model assumes restart happens; code correctly doesn't. Divergence between model and implementation.

---

## Minor Defects

### 6. Spec Criterion Uses Fragile Markdown-Bold String Match
**File:** `gates/NI2br.toml:65`  
**Finding:** Checks for `"renvoyer l'émetteur **dans ce protocole**"` (with `**` markdown bold). If spec formatting changes (e.g., italics, different emphasis), the gate fails spuriously. Should match the semantic content without markup.

### 7. Two TS Mutants Map to Identical Test Title
**File:** `gates/NI2br.toml:336-338` (ts-mutants criterion)  
**Finding:** 
```python
T = {"NR4": REARM, "NR5": CLOCK, "NR6": REARM}  # NR4 and NR6 both -> REARM
```
Mutants NR4 ("retry not re-armed") and NR6 ("refused arrive not kept") are distinct defects but both expect the same test `"a kept arrive is retried until accepted..."` to fail. If the test catches NR4 but not NR6 (or vice versa), the gate cannot distinguish. Each mutant should name a distinct test title or the mutant runner must verify each independently.

### 8. Model's `HoldOverflow` Increments `own` Without Setting `owed`
**File:** `docs/protocol/tla/NoSilentLoss.tla:362-370`  
**Finding:** `HoldOverflow` does `own' = [own EXCEPT !["Y"] = @ + 1]` but leaves `owed` unchanged. `OwnRestart` requires `owed[p]`. The hold overflow recovery proceeds via `blk["Y"] = TRUE` + `tmr["Y"] = "reset"` → `ResetFire`, not via `OwnRestart`. This is a modeling inconsistency (the plan lists HoldOverflow as a fault where the side "owes a restart"), though not a safety issue.

### 9. Plan's Loss Path Table Uses Same Label "LoseCur" for Three Different Behaviors
**File:** `docs/plans/2026-12-08-ni2b-inbound-pause.md:34-37`  
**Finding:** Rows 1–3 all labeled "LoseCur" but have different "Who sees it" and different NI2br outcomes. This ambiguity caused Modeling Defect #2. Should use distinct action names (e.g., `LoseCurSupersede`, `LoseCurResetAfterAck`, `LoseCurFailedWrite`).

---

## What I Checked and Found Sound

| Area | Verdict |
|------|---------|
| Overall design shift (RESTART wire code → receiver restart + handshake) | Sound. Well-justified by end-to-end argument and automerge-repo semantics. |
| Handshake logic: `arrive`/`welcome` → `#gone` clears `sentHashes` → resend | Sound. Matches Automerge `encodeSyncState` behavior (shared heads only). |
| Welcome-restarts repair (model finding 1) | Sound. Necessary: late `welcome` is only signal when retried `arrive` drops held data. |
| Retry re-arm repair (model finding 2) | Sound. Necessary: `performance.now` coarsening + token bucket boundary loses kept `arrive`. |
| Monotonic clock (`performance.now`) for budget/cooldowns | Sound. `Date.now` steps back stall tokens for Δ; HR-Time never decreases. |
| Go test coverage for receiver restarts | Comprehensive. 8 named tests + 5 subtests cover all 5 receiver loss paths + pacing + ACK under load + wiring. |
| TS test coverage for webview handshake | Comprehensive. 6 titles cover P-18 resend, witness (arrive lost), late welcome, no ping-pong, retry re-arm, monotonic clock. |
| Go mutant catalog (R1–R10) | Complete. Covers all receiver loss paths, own-restart FIN, window, pacing, wiring. |
| TS mutant catalog (NR1–NR6) | Complete. Covers #gone on arrive, welcome restart, no ping-pong, retry re-arm, monotonic clock, arrive kept. |
| Regression scope | Appropriate. Transport, bridge, app, protocol module, frontend Biome + net-layer vitest. |
| Spec cleanup: no `RESTART`, `0x494B0002`, `sync/3.0.0` | Verified. Spec criterion checks absence; protocol ID stays `2.0.0`. |
| Netsim gate `NI2bn` as environment check only | Correct. Proves harness/hook, not P-18 (receiver restart already repairs on today's code). |
| No vectors needed | Correct. Rule lives in transport reaction + webview adapter; no wire bytes of its own. |

---

## Summary Ranking

| Rank | Count | Defects |
|------|-------|---------|
| **Blocking** | 2 | TLA base model verifies broken `RetryRearm`; `LoseCur` conflates distinct loss paths |
| **Major** | 3 | Gate validates wrong `RetryRearm`; missing sender rule-L test; model omits RDrop connection condition |
| **Minor** | 4 | Fragile spec string match; duplicate mutant→test mapping; HoldOverflow modeling inconsistency; ambiguous loss path labels |

**Recommendation:** Do not freeze. Fix Blocking #1 (model `RetryRearm == "kept"`) and Blocking #2 (split `LoseCur` into three actions) first. Then fix Major #3 (gate check) and Major #4 (add sender rule-L test).
