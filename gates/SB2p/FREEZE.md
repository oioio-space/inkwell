# SB2p freeze

Freeze set (staged on 2026-12-30): `PROGRESS.md`, `docs/adr/0044-sandbox-tiers.md`, `docs/autonomous-decisions.md`,
`docs/exigences.md`, `docs/objectif-en-cours.md`, `docs/plans/2026-11-14-sb2-sandbox-tiers.md`,
`docs/plans/2026-12-30-sb2p-apparmor-package.md`, `gates/SB2p.toml`, `gates/SB2p/EVIDENCE.md`,
`gates/SB2p/PROBE.md` and `gates/guard-overrides.json`, plus this file and `gates/SB2p/REVIEW.md`. The implementation
follows in a witness commit (the FR1 rule, § 4.4 of `docs/plans/2026-12-21-fr1-freeze-rehearsal.md`): the pass and red
criteria with caps of at most 600 s are green on the witness tree before the freeze.

## Caps (G-1)

Three runs of 2026-12-30, each command verbatim with `bash -c` from the toml (reviewed toml 8545078c), from the
worktree root, on the witness tree. Times are wall clock around the whole command, any wait for a heavy slot included.
`checker` and `ci-job` were measured again after the last change to the checker, its tests (24 then) and the probe
script; the table holds those final figures.

| Criterion | Expect | Cap (s) | Three runs on the witness, exit 0 |
| --- | --- | --- | --- |
| plan | pass | 20 | 0.0 / 0.0 / 0.0 s |
| ci-job | red | 20 | 0.0 / 0.0 / 0.0 s (earlier: the same) |
| docs | red | 20 | 0.0 / 0.0 / 0.0 s |
| package | red | 600 + 120 | 174.4 / 17.3 / 19.2 s |
| self-check | red | 420 | 25.2 / 25.0 / 24.8 s |
| checker | red | 300 | 4.4 / 4.4 / 4.5 s (earlier: 4.3 / 4.3 / 4.3 s) |
| stock-window | after-candidate | 120 + 30 | after-candidate |
| stock-engine | after-candidate | 120 + 30 | after-candidate |
| matrix | after-candidate | 120 + 30 | after-candidate |
| mutants | after-candidate | 120 + 30 | after-candidate |
| vm-desktop | after-candidate | 120 + 600 + 30 | after-candidate |
| ux | pass | 20 | 0.0 / 0.0 / 0.0 s |
| clock-lint | pass | 60 | 6.9 / 6.7 / 6.7 s |
| inventory | after-candidate | 60 | after-candidate |
| jobs | after-candidate | 60 | after-candidate |
| github | after-candidate | 180 | after-candidate |
| simplify-report | after-candidate | 20 | after-candidate |

Every measured cap is above 1.5 × the longest run (the closest is `package`: 262 s against 720 s; its first run was
the long one). Sum 3 250 s <= `max_minutes` 65 (3 900 s). `vm-desktop` is `exclusive` (its VM run is capped at 600 s)
and is never witnessed.

## Red criteria, reason for the red

From the first rehearsal (`rehearse-1.log`, in the integrator's scratch directory outside the repository), run before
the prototype existed, on base B 1a8cca93: main at cfe0fb47 plus the two probe commits 075fa398 and 1a8cca93.

- `ci-job`: no job `stock-window` in `ci.yml`.
- `docs`: `build/linux/inkwell.1` lacks `--check` and says « the user », not « the person ».
- `package`: `build/linux/apparmor/inkwell` is absent.
- `self-check`: exit 1, the seven named tests are absent.
- `checker`: `scripts/stock_window_check.py` is absent.

## Witness

The unstaged and untracked prototype files that make the red criteria green:

- Go: `cmd/inkwell/cli.go`, `cmd/inkwell/main.go`, `cmd/inkwell/startup.go`, `cmd/inkwell/check_test.go`,
  `cmd/inkwell/check_signal_test.go`, `internal/app/preview.go`, `internal/language/language.go`,
  `internal/language/cachedir_test.go`, `internal/selfcheck/completion.go`, `internal/selfcheck/selfcheck.go`,
  `internal/selfcheck/selfcheck_test.go`, `internal/typst/engine.go`, `internal/typst/mode.go`,
  `internal/typst/mode_test.go`.
- Python: `scripts/stock_window_check.py`, `scripts/stock_window_check_test.py`, `mise.toml` (`test:py`).
- Packaging and CI: `build/linux/apparmor/inkwell`, `build/linux/inkwell.1`,
  `build/linux/nfpm/scripts/postinstall.sh`, `build/linux/nfpm/scripts/postremove.sh`,
  `build/linux/nfpm/scripts/preremove.sh`, `.goreleaser.yaml`, `.github/workflows/ci.yml`,
  `.github/workflows/sandbox-probe.yml`, `scripts/stock-window-probe.sh`.
- VM: `scripts/vm-desktop.sh`, `scripts/vm_desktop_guest.py`, `scripts/vm_desktop_qmp.py`, `gates/SB2p/VM-BASE.md`.

`gates/SB2p/REHEARSAL.md` and `gates/SB2p/SIMPLIFY.md` are records of the block, not prototype files.
