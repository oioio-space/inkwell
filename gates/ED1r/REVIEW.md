# ED1r — cross-family review of the superseding delta (2026-12-03)

Reviewer: deepseek/deepseek-v4-pro via scripts/review-or.py (0.014 USD). Bundle: the ED1 → ED1r diff, the updated ADR 0023, the whole gate.

**Verdict: accept**

1. **Delta exact and justified.** The only change is the title of criterion ED1‑T13: `"the winning node is suffixed with the member's name and the id's hex"` → `"the winning node is suffixed with the id's hex only"`. The superseding comment and the updated ADR 0023 explain that the member list is each device’s local view, so a name‑based suffix would cause different materialised trees; using only the node‑id hex makes the suffix deterministic and the tree identical everywhere.  
   *Severity: informational.*

2. **Deterministic testability.** The corrected title requires the suffix to contain only the hex prefix of the node’s stable id. Since the id is a deterministic part of the Automerge document state, a test can compute the expected suffix from the tree projection and verify it without relying on any local actor name.  
   *Severity: none (confirmation).*

3. **No other criterion contradicts.** A full scan of `gates/ED1r.toml` (including the vitest test list, the code‑mutants catalogue, the spec‑check command, the formal‑model configurations, and the ADR 0023 snippet shown) finds no remaining reference to a member‑name suffix. Every other criterion is byte‑identical to the frozen gate and respects the hex‑only rule.  
   *Severity: none.*

4. **Nothing blocks freeze.** The change repairs the only defect identified by the second code review. The gate is internally consistent, all tests can be verified deterministically, and no new problems are introduced.  
   *Severity: none.*
