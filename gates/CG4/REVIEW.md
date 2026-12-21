# CG4 — reviews

## Specification

Reviewer: Claude Opus (blind, separate Orca worker) and Codex gpt-6-luna (cross-family, Orca worker)

Round 1, both REVISE.
- F1 (blocking, Opus, agreed by Codex): `gates/L/**` was evidence once `gates/L.toml` existed, so a gate named
  `inventories` would have exempted `gates/inventories/*.toml`, read by CI-only jobs. Evidence narrowed to
  `gates/L.json` or one-level `gates/L/<name>.md`, the shape `.gitignore` tracks and `is_report` keeps; mutant C added.
- F2: the mutants loop had no outer cap; wrapped in `timeout -k 10 240`.
- F3: reuse `gate.py`'s `NAME` rather than a new lot-name grammar.
- Codex: enforce the lot-name grammar before exempting a `gates/<X>/` path.

Round 2: Opus REVISE, Codex REVISE.
- N1 (Opus): no mutant pinned the `NAME` check or `has_gate`; mutants D and E added, per-mutant cap 30 s.
- N3 (Opus, nit): CG4-2 restores its files in a `finally`.
- Set aside: the outer timeout counting `heavy.sh` queue time (Opus N2, Codex): `gate.py` runs criteria one at a time
  and the full gate has the machine alone, so no wait occurs. Codex's two other points did not concern the
  specification (the code follows the freeze; mutant C judged acceptable).

Round 3: both replayed or reread the revision; no defect left.

Verdict: ACCEPT

## Code

Reviewer: Codex gpt-6-luna (cross-family, Orca worker), after /simplify, before the candidate run; the integrator
(Claude Opus) read the diff and replayed the py, mutants, runner-tests, structure and inventory criteria verbatim.

No correctness defect: evidence is exempted only for a lot name matching `NAME` whose gate file exists in the compared
tree (the working tree for `candidate_problem`, the run's head for `tree_problems`); other gate files, nested or
non-report paths and evidence without a gate stay code.

Verdict: ACCEPT
