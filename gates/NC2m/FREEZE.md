# NC2m — freeze notes

Base: `a40360d2` (main, CMD1 merged). Plan: `docs/plans/2026-12-21-nc2-c5-host-drops.md` (section « Model »). Companion
of `gates/NC2.toml`, modelled on `gates/NC1m.toml`; runs before NC2.

## Red on the base, for the right reason

| Criterion | Exit | Time | Reason |
| --- | --- | --- | --- |
| model | 1 | 0 s | the four named tests are missing; every pin against main's module silent |
| scale | 1 | 18 s | the 120-run probe has no `derived_ks_r2q` (probe output removed after) |
| candidate | 1 | 0 s | no `run:` line (rule G-4) |

The saved-run checks of `scale` were exercised on 120 runs of seed 29 from main's `scale` with a synthetic
`honest_r2q`: recomputation equal to the printed `derived_ks`; degenerate tail k = 1; a missing, empty, extra-class or
NaN `honest_r2q` refused as malformed; honest refusals counted per class for R2 and R2q.

G-rules (G-1 to G-4): none reported. Caps sum 1950 s within 2700 s. The full `model` (≈ 11-12 min) and `scale`
(3000 runs, ≈ 7.5 min extrapolated) are timed at the freeze-precondition measurements; over its cap, a criterion is
split, never its cap raised.
