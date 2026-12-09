## Adversarial review of PQ1d2c6 (spec, model, draft gate), round 2

Reviewer: NVIDIA Nemotron 3 Ultra (free model, OpenRouter through opencode, read-only on the step-1 worktree after the
round-1 fixes), 2026-12-09. Raw findings as returned (tool-call log omitted).

## Findings Summary

After reviewing the spec, model, gate, plan, and current code against the Round 1 triage, here are the **new or still-open defects**:

### 1. Minor Model Defect: `Receive` action uses `jc.key` instead of `ckey` for step-8 check
**File:** `docs/protocol/tla/AskMutual.tla:158`
The `Receive` action checks `IF Step8On /\ b # jc.key` but the spec (§8.9.3 step 8) says to check against "la clé prouvée sur cette connexion, celle dont la personne a vérifié les mots (AV-1)". The ghost variable `ckey` (line 89) holds exactly this compared key. While equivalent in the sound model due to `WriteConn(c) == {c}` and `RecheckOnRetry == TRUE`, using `jc.key` is a minor inconsistency with the spec. The invariants (`KeptBindsCompared`) catch any divergence, so no soundness hole.

### 2. Minor Gate Defect: Go mutant G3 may not cover MA10 (write on another connection under same identity)
**File:** `gates/PQ1d2c6.toml:399` (want-map), `docs/plans/drafts/pq1d2c6/tests-and-mutants.md:63`
Mutant G3 is mapped to both MA3 (Hello connection words) and MA10 (write on another connection under same identity), but test T9 `TestAskWordsOfTheAskConnection` ("Hello served on link A (key KA), Ask on link B (key KB), entry = words(KA): stop") likely only exercises MA3. MA10 requires same peer identity with different proven keys on different connections (model's `CH` vs `CQ` both have `id="IH"`). The model catches MA10 via `KeptBindsCompared` and `AskOnlyToHost`, but the Go mutation testing may not exercise this code path. The gate's `tla` criterion checks MA10, but `go-mutants` G3 may not properly kill an MA10 implementation bug.

### 3. Very Minor Spec Defect: `rj-digit` vector expects `not-ascii` for digit-in-word
**File:** `docs/plans/drafts/pq1d2c6/vectors.md:39`, `docs/protocol/spec.md:3283`
The spec says "un mot qui garde un chiffre... rend la saisie illisible" but the vector expects `why: "not-ascii"`. Digits are not ASCII letters, so `not-ascii` technically applies after the ASCII-lowercase step, but a more specific `digit` code would be clearer. The gate pins the exact `why`, so no security impact.

---

**All Round 1 accepted fixes are correctly applied:**
- TOCTOU spec explanation added (TLS 1.3 no renegotiation, key fixed once)
- Model restated with ghost `ckey`, MA10 mutant, `KeptBindsCompared` using `ckey`
- `MaxTries=4`, `MaxLoss=3` in configs
- `go-mutants` cap rehearsed and lowered to 300s
- Grind bound corrected with memory-bandwidth math
- Independent runner check strengthened (`argon2.IDKey` + domain string)

**All Round 1 rejections hold:**
- Entry illegible path: gate makes it red (pre-change code)
- Short-word exact-match: BIP-39 unique 4-letter prefixes, fail-closed, UX shows reading
- Regression p2p `-race` exclusion: known gap RACE1, documented
- 44-bit grind estimate: reviewer's figure requires impossible bandwidth

**Verdict: freeze** (no major defects; 2 minor + 1 very minor don't block freezing per method v2)
