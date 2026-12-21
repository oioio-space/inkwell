# NC2 — reviews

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

## Code

Reviewer: Claude Opus (blind, separate Orca worker) and Codex gpt-6-luna (cross-family, Orca worker), after /simplify,
before the candidate run

Round 1. Opus: REVISE, two required findings, both refusing an honest run: quic-go v0.64.1 creates each qlog file
empty behind a 4 KB buffer, so a young connection's trace read as « corrupt »; the C5 clause archived the traces while
the apps wrote them (GNU tar exit 1), and the tar error replaced C5's measured text. Six smaller points (upload
overwrite, reducer timeouts, a spike test's noise term, tmpfs unmount, swallowed injection errors, `cmd_profiles`'
meaning). Codex (its first worker stalled; rerun on the judge and reducer alone): REVISE with five findings, checked
against the code by the integrator: four rebutted (the receiver's horizon covers a packet sent just before the span's
end; the cumulative series cancel packets sent before zero; a gap of exactly WINDOW is refused by the frozen plan's
« < WINDOW » rule; R2q's disjoint-range test is the plan's conservative one-sided form, whose power the hidden-loss
replay case proves), one applied (a last record that ends with its newline and does not parse is corruption; only an
unterminated last record is a write in progress). All fixed (SIMPLIFY.md, « Code review »).

Confirmation. Opus: every finding resolved, no new blocker.

Verdict: ACCEPT
