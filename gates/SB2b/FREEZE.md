# SB2b freeze

Base: 39b9c343. The implementation follows the freeze in a witness commit (the FR1 rule, § 4.4 of
`docs/plans/2026-12-21-fr1-freeze-rehearsal.md`): the pass and red criteria with caps of at most 600 s are green on the
witness tree before the freeze.

## Freeze set (the specification)

- `docs/plans/2026-12-30-sb2b-sandbox-rest.md`, `gates/SB2b.toml`, `gates/SB2b/PROBE.md`, this file,
  `gates/SB2b/REVIEW.md`.
- `docs/objectif-en-cours.md`, `docs/autonomous-decisions.md`, `CLAUDE.md`.
- `gates/guard-overrides.json`: to be written by the integrator (unchanged in the tree today).

## Witness set (from `git status --short`)

- Read by `docs`: `PROGRESS.md`, `docs/adr/0042-sandbox-memory-scope-and-no-core-helper.md`,
  `docs/adr/0044-sandbox-tiers.md`, `internal/sidecar/seccomp-policy.md`,
  `docs/plans/2026-11-11-sandbox-crash-reports.md`, `docs/plans/2026-11-14-sb2-sandbox-tiers.md`,
  `docs/plans/2026-11-24-sb2b-1g-dirty-pages.md`, `docs/plans/2026-12-30-sb2p-apparmor-package.md`,
  `gates/SB2a1/SIMPLIFY.md`.
- Go, in `internal/sidecar/`: `corelimit_linux_amd64.go` and `corelimit_linux_arm64.go` (deleted), `run.go`,
  `sysarch_linux.go`, `sysarch_linux_amd64_test.go`, `sysarch_linux_arm64_test.go`, `escape_contract_linux_test.go`,
  `launch_contract_linux_test.go`, `handshake_linux_test.go` (new), `watch_linux_test.go` (new).
- Scripts, in `scripts/`: `sidecar-allowlist.py`, `sidecar_allowlist_test.py` (new), `stock-window-probe.sh`,
  `stock_window_check.py`, `stock_window_check_test.py`, `vm-desktop.sh`, `vm_desktop_guest.py`, `vm_desktop_qmp.py`,
  `vm_desktop_qmp_test.py` (new), `netsim/mutants.toml`.
- `mise.toml`.

`gates/SB2b/SIMPLIFY.md` is a record of the block, not a prototype file.

Why the documents are witness files (measured on an export of HEAD with the files copied in): with them in the freeze
set, `docs` exits 0, so it would not be red on base plus freeze set. As split above, `docs` is red on base plus freeze
set for its reason (0042) and green on the witness.

## Caps (G-1)

Three runs of 2026-12-30, each command verbatim with `bash -c` from the toml (SHA-256 57750196…), from the worktree
root, on the witness tree (load average 0.3 to 2.2 on 20 CPUs). Times are wall clock around the whole command, any wait for
a heavy slot included; no run was visibly inflated by one.

| Criterion | Expect | Cap (s) | Three runs on the witness |
| --- | --- | --- | --- |
| plan | pass | 20 | exit 0: 0.0 / 0.0 / 0.0 s |
| docs | red | 20 | exit 0: 0.0 / 0.0 / 0.0 s |
| constants | red | 20 | exit 0: 0.0 / 0.0 / 0.0 s |
| tests | red | 420 | exit 0: 9.6 / 9.7 / 9.6 s |
| boundary | pass | 300 | exit 0: 37.5 / 37.4 / 37.5 s |
| allowlist | red | 300 + 60 | exit 0: 0.6 / 0.6 / 0.6 s |
| checker | red | 300 | exit 0: 24.2 / 22.9 / 23.0 s |
| probe-bound | red | 60 | exit 0: 20.1 / 17.9 / 20.1 s |
| mutants | red | 20 + 600 | exit 0: 83.9 / 84.1 / 83.9 s |
| vm-overview | after-candidate | 120 + 300 + 30 | after-candidate |
| ux | pass | 20 | exit 0: 0.0 / 0.0 / 0.0 s |
| clock-lint | pass | 60 | exit 0: 6.4 / 6.3 / 6.3 s |
| inventory | after-candidate | 60 | exit 0: 7.3 / 7.1 / 7.6 s |
| jobs | after-candidate | 60 | after-candidate (today exit 1: `gates/SB2b/GITHUB.md` is absent) |
| github | after-candidate | 180 | after-candidate |
| simplify-report | after-candidate | 20 | after-candidate |

Every measured cap is above 1.5 times its longest run (the closest is `probe-bound`: 30 s against 60 s). Sum 2970 s
<= `max_minutes` 55 (3 300 s). `vm-overview` is `exclusive` and is never witnessed.

## Final VM run

`/simplify` changed verbs of `scripts/vm_desktop_guest.py`, so both verbs of the VM script ran again on 2026-12-30,
one after the other, each under `heavy.sh --exclusive --timeout -k 10 600`. Package: the local
`inkwell_0.0.0-dev.sb2p_amd64.deb`, not a build of this tree.

| Command | Exit | Wall (s) | `stock_window_check.py` |
| --- | --- | --- | --- |
| `vm-desktop.sh run` | 0 | 155.9 | exit 0: `ok VM-R`, `ok VM-N`, `ok VM-W`, `ok VM-P`, `ok VM-B`, `ok VM-C` |
| `vm-desktop.sh overview` | 0 | 60.1 | exit 0: `ok VM-G` |

Facts in `.task/sb2b/vm-final-run` and `.task/sb2b/vm-final-overview` (not tracked).

## Preflight (G-1 to G-4)

`gate.preflight_problems("SB2b", <parsed gates/SB2b.toml>, <tree root>)`, imported from `scripts/gate.py`: `[]`.

Not run here: `gate.py --rehearse`, `--check-freeze`, the gate guard, any GitHub job.
