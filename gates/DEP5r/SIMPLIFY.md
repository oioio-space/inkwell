Reviewer: Claude Opus 5.5 (worker)

/simplify review of DEP5's implementation diff (`git diff HEAD`: go.mod, go.sum, scripts/deadcode.sh, three
workflow/action files, gates/guard-overrides.json), from four angles: reuse, simplification, efficiency, altitude.

## Applied

Nothing: the diff is already minimal.

## Set aside

- Pin stated once (reuse): the x/tools version is stated in go.mod and checked in scripts/deadcode.sh. That duplication
  is deliberate (« never silently upgrade the analyzer »), so the check stays.
- mise-action SHA in four places (simplification): GitHub Actions cannot share a `uses:` ref, and the composite action
  is already the shared entry. All four lines have the same SHA `ea69a564…` and the comment `# v5.6.1`, which the
  `versions` criterion checks. Nothing to factor out.
- History comment (accuracy): scripts/deadcode.sh lists LP1, then DEP4 (v0.53.0, 2026-12-07), then DEP5 (v0.54.0,
  2026-12-21), which is accurate. The comment is kept, as the gate requires.
- Leftovers (altitude): `grep -rn` over yml, yaml, sh, toml and py files (integrator replay) finds `3277a0f2`,
  `v5.4.0` and `v0.53.0` only in the frozen gates of earlier blocks (`gates/DEP4.toml`, `gates/DEP4r.toml`) and in
  history comments; no live use remains.
- `gates/guard-overrides.json`: the DEP5 entry gives the reason and points to the decision; the integrator also
  restored ORC2's override, merged into the next object by the GE1 rebase (duplicate `id` and `reason` keys; same fix
  as CG5's), now checked with a duplicate-key JSON load.
- Efficiency: no runtime code changed. The plan records that no commit touches a benchmarked path.

## Verified

Every criterion except github and simplify-report, run verbatim from gates/DEP5.toml on the final tree:

| criterion | exit | seconds |
|-----------|------|---------|
| versions | 0 | 0 |
| build | 0 | 5 |
| deadcode | 0 | 4 |
| tests | 0 | 152 |
| websocket-contract | 0 | 2 |
| lint | 0 | 5 |
| lint-actions | 0 | 0 |
| scan-code | 0 | 6 |
| inventory | 0 | 4 |
