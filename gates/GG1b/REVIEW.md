# GG1b — reviews

## Specification

Reviewer: Claude Opus (blind, separate Orca worker) and Codex gpt-6-luna (cross-family, Orca worker)

Round 1, both REVISE.
- Opus:
  - `cases` checked names only, so cases asserting nothing passed;
  - the shell-operator and backtick positives were missing;
  - the plan left the name location and the reference unit unclear.
- Codex:
  - `same-refs` compared aggregates, not each gate.

All fixed:
- a `discriminates` criterion runs each GG1b case alone, under the new pattern and under the old one;
- the positives were added;
- `same-refs` compares each gate's reference set and closure;
- the plan was reworded.

Confirmation:
- Opus: ACCEPT. Its residue (only the first failing case was proven) was fixed: each case now runs alone.
- Codex: ACCEPT, once a single-quoted positive was added (done).

Verdict: ACCEPT
