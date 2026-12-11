# PQ1d2c4d gate: measured timings and red run (2026-12-10)

Measured on the step-1 tree of `/home/mathieu/GolandProjects/inkwell-PQ1d2c4d` (HEAD abf933a plus the step-1 files),
each command through `scripts/heavy.sh` as the gate runs it. The machine was not idle: load 4 to 8, a netsim job from
the main tree ran at the same time, so the times are upper-side estimates. Each cap is at least about twice the
measured time, and more where the code step adds tests (named Go tests, Vitest files, two Playwright tests).

| Criterion | What was measured | Measured | Cap (s) |
|---|---|---|---|
| lint | `mise run lint` | 25 s | 60 |
| pregate | `mise run pregate` | 21 s | 90 |
| spec | the python check | < 1 s | 20 |
| tla | `tla-check.sh`, AskName only, no cache (9 runs), plus the check | 6 to 8 s | 60 + 10 |
| go-named | invite named tests (race, count 2) 4 s; app named tests 39 s | 43 s | 180 |
| app-lan | the two-runtime tests (race, count 2) | 3 s | 90 |
| go-mutants | 6 mutants x one cached-build `go test` each (invite ≈ 4 s, app ≈ 40 s) plus the repository copy | ≈ 150 s (estimate from the parts) | 300 |
| ts-named | Vitest `src/ui src/i18n` 16 s, `packages/protocol` 2 s | 18 s | 60 |
| ts-mutants | Vitest `src/ui` with the mutant cases (about 10 more Svelte compilations) | ≈ 20 s (estimate) | 40 + 10 |
| i18n-strings | the python check | < 1 s | 30 |
| e2e | `e2e:webkit` (build, image, instances): 2 tests 41 s, 6 tests 70 s; 9 tests estimated | ≈ 110 s | 360 |
| regression | `protocol ./...` 42 s; race on invite, app, i18n, cmd/inkwell 184 s | 226 s | 90 + 360 |

**Rehearsals (2026-12-11, before the freeze).** `go-mutants`: the criterion's own Python, with `want` pointed at
existing tests of the same packages (invite `TestHelloOnlyWhileVisible`, `TestHelloCarriesNameGivenAtOpening`; app
`TestNearbyShowsChosenName`, `TestLanAskAndAnswer`, `TestRequestsRefusedOnceJoinHeld`) and six comment-only mutants
at the real anchors' files (`internal/invite/flow.go` `SetVisible`, `internal/app/change.go` `errLeaving`): the
repository copy plus 7 `go test -json -count=1` runs took 7.05 s wall (warm build cache). The cap stays 300 s: a cold
build of `internal/app`'s tests, and the new named tests, fit well inside it. `ts-mutants`: `vitest run src/ui` took
4.3 s wall (42 files, 16.7 s of environment set-up spread over the workers); the seven new withMutant cases add
about seven Svelte compilations; cap 40 s kept.

Sum of the caps: 60 + 90 + 20 + 70 + 180 + 90 + 300 + 60 + 50 + 30 + 360 + 450 = 1760 s = 29.3 min, under the 45 min
deadline with 15.7 min of margin (rule G-1).

## Red run (2026-12-10, before any code)

| Criterion | Verdict | Why |
|---|---|---|
| spec | pass | §8.9.1, §8.9.6, §8.9.7, §8.9.9, §8.2.2 and CHANGES written at step 1 |
| tla | pass (6 s) | the 9 AskName verdicts, exactly |
| pregate | pass (21 s) | with the guard-overrides entry for `scripts/tla-check.sh` |
| i18n-strings | fail | the seven new or changed texts absent; « l'appareil joint » still in both catalogues; `CodeRestartPending` absent (the ten carried PQ1d2c6 keys pass) |
| go-named | fail | T1, T2, T3, T5 absent (the six ancestors pass) |
| app-lan | fail | T4 `TestNearbyFollowsRename` absent |
| go-mutants | fail | no `internal/invite/pq1d2c4d.mutants.toml` |
| ts-named | fail | J10v, J12r, J13w, R1e, S10n and the `ASK_TIMEOUT_MS` test absent, the constant not exported |
| ts-mutants | fail | no withMutant D1 to D7 (U1 found in J6v) |
| e2e | fail (source check) | ASK-8 absent; ASK-2 and ASK-7 do not assert the new texts; UX-VER-1 fixme; UX-VER-3 absent |
| lint, regression | not run red | unchanged code; measured above |
