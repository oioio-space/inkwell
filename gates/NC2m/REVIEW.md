# NC2m — reviews

NC2m was drafted and reviewed together with NC2 (same rounds, same reviewers); its own findings are Opus F5 and
Codex (round 3) and Opus B1 and B2 (confirmation).

## Specification

Reviewer: Claude Opus (blind, separate Orca worker) and Codex gpt-6-luna (cross-family, Orca worker); Antigravity's
quota ran out during the first round

Round 1 (design A, a kernel egress ledger), both REVISE: GSO batches counted as packets, NAT-rewritten flow matching,
cross-namespace read skew, a lazy harness passing, caps copied from NC1; Codex: the 48 host losses inferred, and the
replay fixture rebuilt from the answer. The design was flattened to C: per-packet end-to-end truth from quic-go's qlog,
a live injected loss with its own counter, the replay fixture labelled RECONSTRUCTED.

Round 2, both REVISE (Opus N1-N12, Codex 5): completeness read from `connection_closed` was unsound (the sender logs it
after its close packet, and C5 is judged before the apps stop), replaced by a settled horizon read while the apps run;
the connection chosen by span coverage; NC2m first. Codex's quantization diagnosis of the CI failure was refuted (the
honest figure is permille-rounded at `c5model.py:485` and RULE.ks is calibrated on it), and its packet-number finding
rebutted (RFC 9000 §12.3, RFC 9001 §6).

Round 3 (final pass), Opus F1-F7 and Codex one finding: the connection rule refused an honest starved sender (lifetime
plus judged-window coverage); R2q had no behavioural check (hidden-loss replay case); raw results missed the guard
overrides; only RULE.ks was pinned (every constant, `RUNS` and the Statistics thresholds pinned against main); NC2m
trusted printed derivations (recomputed from saved runs); the injection bound over the whole run (over W only); the CI
artefact's horizon and clock unchecked. Codex: honest refusals counted for R2 only (R2q counted per class too).

Confirmation. Codex: ACCEPT. Opus: REVISE, two one-line blockers (a partial `honest_r2q` passing as zero margins;
`MUTANTS`, `EXTRA_MUTANTS`, `ESTIMATORS` unpinned) and the idle-keepalive precondition; applied, then ACCEPT.

Verdict: ACCEPT
