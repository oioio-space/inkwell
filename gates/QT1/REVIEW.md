# QT1 — blind reviews

## Specification

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=high`), blind (briefs and reports in the integrator's
scratch directory outside the repository); the plan `docs/plans/2026-12-29-qt1-live-quotas.md`, the gate
`gates/QT1.toml` (11 criteria, `max_minutes` 20) read against the tree and the repository, not against the integrator's
conclusions. Review date: 2026-12-29.

- round 1 (REJECT: 5 must-fix, 6 should, 8 notes): M1, no criterion ran the program without `--replay` (a fixture-only
  path passed), so a new red criterion `live` runs it offline (closed proxy, fake `agy` and `grok`, fake keys); M2, the
  real Codex log shape (a null rate-limit record after the usable one in the same file) was missing from the scenario;
  M3, OpenRouter reported `ok` with a negative balance although the cited page gives 402 even for free models; M4,
  `no-key` missed the `http_request` error path, the key prefixes and the files outside `.cache`; M5, a reused Gemini
  verdict could outlive its own return time (the stale date the block exists to remove). S1, a forced failing reader;
  S2, rules without a case; S3, one Antigravity line per model group; S4, sources corrected; S5, references not listed;
  S6, `readers` accepted empty tests. Notes N1, N2, N4, N5 applied; all accepted by the integrator.
- round 2 (REJECT on two new must-fix: M6, M7): M6, a program that sends no headers or body, or loses the headers and
  body of a real 200 or 429, passed the gate, so `no-key`'s local server now answers POST 200 and 429 with a mixed-case
  header and an echo body, and the whole `(status, lower-case headers, body)` triple is compared; M7, the gate froze
  « add credit » for a spent key cap while the cited page says to raise the cap or wait for its reset, so the wording is
  now separate. S7, `live` depended on the machine's time zone (Europe/Paris now forced); S8, a null key cap (no limit)
  was untested; N9, fake keys also end with the marker; N10, full scenario URLs. Three deviations of the spec worker were
  verified right: the daily Gemini exhaustion is kept until midnight Pacific, one Antigravity line per group, and the
  live run's stderr and files are checked by `live`. All accepted by the integrator.
- round 3 (confirmation): ACCEPT. Every item applied as written; every variant (X1-X15, X1b, X4b, W1-W12, Y1-Y7) fails a
  named criterion; G-1 (1 180 s ≤ 1 200 s), G-3, G-4, the three guard findings and the absence of keys hold.

Verdict: ACCEPT (round 3)
