# WC1i freeze

Base: 61b10985. **Draft:** nothing is frozen, rehearsed or committed. The integrator stages the freeze set, runs
`scripts/gate.py --rehearse WC1i` and freezes.

## Freeze set (the specification)

- `docs/plans/2026-12-30-wc1i-first-preview-gstreamer-scan.md`, `gates/WC1i.toml`, this file.
- `cmd/inkwell/wc1i_firstpreview_test.go`: the two native cases (tag `wc1native`; needs no new product name).
- `cmd/inkwell/wc1i_env_linux_test.go`: behind the freeze guard `wc1ispec`, because it calls `skipPluginScan`. The
  witness drops that line and its blank line.
- `cmd/inkwell/testdata/hungscanner/main.go`: the scanner that never answers.
- `frontend/src/workspace/nativeCloseProbe.ts`: the test page's event `preview-shown` and command `media`. The probe is
  the walk's own instrument, loaded with `?wc1Native=` in an observed build only; nothing the person runs changes.
- `scripts/wc1-webkit.sh`, `scripts/wc1-ci-image.sh`: `WC1_NATIVE_RUN` selects the cases of one run, and the walk's
  list gains `TestWC1NativeFirstPreview`. The criteria need both, so they are part of the specification.
- `docs/objectif-en-cours.md` (the row of WC1i), `PROGRESS.md`.

From this freeze on, the whole walk is red until the fix: the freeze goes to `main` with its block, never alone.

## Witness set (step 2)

- `cmd/inkwell/webprocess_env_gtk.go` (`linux && !server && !gtk3`) and `webprocess_env_other.go`
  (`!linux || server || gtk3`): `skipPluginScan() error`.
- `cmd/inkwell/main.go`, `runWindow`: the call, before `application.New`.
- `scripts/wc1_native_check.py`: the two new cases are required. `scripts/wc1_native_check_test.py`: its `walk()` lists
  them, both loops (« never ran », « failed ») cover every required case, and one test names the two new ones.

## Measured before the freeze (2026-12-30)

« Verbatim » means the criterion's command run from the toml on this tree. The prototype lives outside the repository;
its native cases ran in the same image, by the same script, without the frontend build. Every native run below had the
machine to itself (`heavy.sh --exclusive`), one at a time.

| Criterion | This tree, verbatim | Prototype |
|---|---|---|
| `plan`, `contracts` | pass, under 1 s | `plan` passes |
| `structure` | red, « no skipPluginScan », under 1 s | passes |
| `verdict` | red, « accepts a walk without … NoPluginScan », under 1 s | passes |
| `opener` | red, « undefined: skipPluginScan » | passes, 1.8 s |
| `native` | red, 26.5 s; both cases fail in both counts | 5 of 5 each, 1.4 s and 3.2 s at most |
| `modes` | pass, 22.8 s | each mode passes |

`clock-lint`: its script, run directly, finds 0 problems; the `mise` task is the integrator's to run.

The two native cases on each engine:

| Case | 2.52.6 image, base | 2.52.6 image, prototype | 2.54.5 host, base | 2.54.5 host, prototype |
|---|---|---|---|---|
| `NoPluginScan` | red 2 of 2 | passes 5 of 5 | red 2 of 2, media question only | passes 2 of 2 |
| `HungScannerSIGTERM` | red 2 of 2, `expire` | passes 5 of 5 | passes: that engine has no such scan | passes 2 of 2 |

Under load, prototype in the image, two sessions at once in a shared heavy slot: each case passes 12 of 12, slowest
5.1 s (`NoPluginScan`) and 13.5 s (`HungScannerSIGTERM`).

Mutants of the prototype:

- `skipPluginScan` through `os.Setenv` as well: `TestOpenedProgramsKeepTheirPlugins` fails on Go's environment, on the
  opened program and on the restarted image.
- `GST_PLUGIN_SYSTEM_PATH_1_0` empty instead of the variable: `NoPluginScan` fails, `HungScannerSIGTERM` passes.
- The verdict script's list loses `HungScannerSIGTERM`: its own test and criterion `verdict` fail.

## Caps (G-1)

20 + 20 + 60 + (300 + 20) + 180 + (300 + 20) + 20 + 60 + 60 + 180 + 20 = 1 260 s, under `max_minutes = 25` (1 500 s).
`native` and `modes` take 23 to 27 s for a cap of 300 s, frontend build included; the wait for the slots and for a
quiet machine is not counted. The three verbatim green runs of `native` that the 1.5 × rule asks for can only be made
on the witness.
