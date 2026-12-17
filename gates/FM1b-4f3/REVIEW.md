# FM1b-4f3 — review of plan and gate before the freeze

Reviewer: OpenAI Codex (gpt-6-luna, effort high, read-only), two rounds.

## Round 1 — REJECT (2 major, 4 minor)

| # | Finding | Taken as |
|---|---------|----------|
| 1 | K not record-first: `#returnToFile` calls `#backToFile` before saving | the base code, i.e. the defect K fixes (K1 red on the base); the plan's K design is record-first on every path |
| 2 | K3's « file holds the text » boundary unspecified | plan: exact text equality is the boundary; a file equal to the record's text already holds what the person wrote |
| 3 | L's structural check could pass with an always-true guard | named test L1 (reconciliations after a repeated known refusal) and mutant `reconcileknown` → L1 |
| 4 | Implementation, tests and FREEZE.md absent | expected: the gate is frozen before the code; FREEZE.md written at freeze |
| 5 | Admission guard diagnosis, tier standard, R9 split to FM1b-4f3b | confirmed by the reviewer, no change |

## Round 2 — ACCEPT

No major, no minor finding.

# Code review (after implementation and /simplify)

Reviewer: OpenAI Codex (gpt-6-luna, effort high, read-only), two rounds.

## Round 1 — REJECT (1 major, 3 minor)

| # | Finding | Taken as |
|---|---------|----------|
| 1 | Keystrokes replayed twice after a crash between Go's write and the record's removal, then an outside edit | the residual the plan states (accepted at spec round 2): no webview-only fix can tell « written then edited » from « not written then edited »; → ES3 (Go's compare-and-set acknowledgement) |
| 2 | Admission during `#retire`'s awaits | fixed: the guard is re-checked before `#removeStored`, the record written by this call removed; test FM1b4f3-D6, red first |
| 3 | K1 does not cover a crash at each await | judged against the stated residual in round 2 |
| 4 | `abandondrop` equivalence does not cover the post-write race | same residual (→ ES3) |

## Round 2 — ACCEPT

No major, no minor finding; no loss or double application beyond the stated ES3 residual.
