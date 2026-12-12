# E2E4a3 — gate review before the freeze

Blind Opus review (standard tier; Gemini quota out), two rounds on `gates/E2E4a3.toml`.

Round 1:
1. Major — the spread margin rested on one run's host spread (0.35); the samples show up to 1.53 (`ux/elements`
   442 → 675 s), so four shards can still spread about 6.0 min on host luck alone. Applied: the header states the
   worst case; `github` judges the spread over three independent runs (median ≤ 5 min) and checks every cap in all
   of them. The suggested build-time host gauge was measured and rejected (run 48993016495: shards 1 and 2 both built
   in 96 s, ran 1.01 and 1.27 times their plan). Shrinking `ux/elements.spec.ts` → E2E4c.
2. Minor — the CPU line could be missing and pass. Applied: a missing « e2e host cpu: » fails.
3. Minor — the `ci-yml` regex needs the command on its own line. Kept: ci.yml writes it in a `run: |` block, and
   (2) catches a step placed outside the e2e jobs.
4. Minor — `scripts/heavy.sh` was missing from the head-tree match. Applied.

Round 2:
1. Major — three runs could be picked among many. Applied: they must be the first three completed, not cancelled,
   ci.yml runs on `candidate/e2e4a3*` branches, by creation.
2. Minor — median alone lets one run spread without limit. Applied: no run may spread more than 6 min.
3. No false green or red found in the rewritten criterion; G-1: 1720 s ≤ 1800 s.
