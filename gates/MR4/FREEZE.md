# MR4 — freeze notes (draft)

Measured on main 057b3e04 (worktree `inkwell-MR4`), 20 cores, machine otherwise idle unless stated. The candidate
test was measured without touching the tree, through a Go build overlay (`go test -overlay`) that replaces
`internal/app/preview_test.go` with a scratch copy (integrator's archive, `scratch/mr4/exp/`: `cand_test.go`,
`cand_diag_test.go`, logs).

## The failure (CI)

Run 50522354876, job `sandbox-stock`: PRV-11 « result after the burst has 1 pages, want 3 » in 0.46 s. Never seen in
the 14 earlier failed runs checked.

## Reproductions on main

| Condition | PRV-11 runs | Failed |
|---|---|---|
| at rest, `-race` | 200 | 0 |
| 10 % CPU quota, `-race` | 100 | 0 |
| `-race` beside 40 busy loops (load average 41 on 20 cores) | 60 | 0 |
| writer held 400 ms between truncation and write (scratch test `TestDiagStalledWrite`) | 5 | 5: `pages=1 seq=3`, then `pages=3 seq=6` |
| the gate's `stalled`: each write split into truncation, logged 2 s stall, write | 3 | 3: « result after the burst has 1 pages, want 3 »; MR4-STALL 1 to 5 in each run |
| first draft of `stalled` (2 s stall at the top of each iteration, no truncation) | 3 | 3: `seq = 2 after 5 changes, want 6`, then a second result |

No natural red: a uniform load slows Typst and the test alike. The CI's failure needs the test goroutine alone held
past the 80 ms debounce inside the truncation window, which the gate's stalls reproduce deterministically.

## Candidate (overlay), `-race`

| Condition | Runs | Failed | Time per run |
|---|---|---|---|
| at rest, with fake and real clocks logged (`cand_diag_test.go`, `-count=5`) | 5 | 0 | 2.19–2.21 s; 18 s with the build |
| the gate's `stalled` (five logged 2 s stalls before each atomic write, `-count=3`) | 3 | 0 | 12.19–12.22 s; 43 s with the build |

Fake time inside the bubble (all five runs identical):

| Interval | Fake time | Real time |
|---|---|---|
| attach → first result (first compilation) | 0 s | 1.09–1.10 s |
| start of the burst → its result (debounce, then compilation) | 120 ms | 1.09–1.11 s |
| start of the burst → after `quiet` | 720 ms | 1.09–1.11 s |

120 ms is exactly the fifth change (40 ms) plus the 80 ms debounce: fake time does not advance while Typst runs
(the compilation's goroutines wait on a subprocess, which is not durable blocking), and the 600 ms of `quiet` take
no real time. The bubble ends every run (no hang): each run returns in 2.2 s at rest and 12.2 s with the stalls,
against the criterion's 300 s cap.

## Criteria on main (red for the right reason)

- `structure` (guard): red, « PRV-11 does not run in synctest.Test », « PRV-11 calls os.WriteFile », « main.typ is
  written by nothing » (no atomic helper). Green on the candidate copy. Under 1 s.
- `stalled`: red, 0 of 3 passed, « result after the burst has 1 pages, want 3 », MR4-STALL 1 to 5 in each run;
  40 s. Candidate copy: green, 3 of 3, 43 s. Cap 300 s for the `go test`: 7×.
- `go-test`: red on main as intended: the diff changes no Go file yet, so `gate_pkgs.py --owners` derives no package
  and the criterion refuses the empty list. On the candidate diff (a clone with the candidate `preview_test.go`),
  `gate_pkgs.py --owners --module .` prints exactly `./internal/app`. `go test -race -count=1 ./internal/app` on
  main: green, 175 s (cap 900 s: 5.1×). `gate_pkgs.py`: 0.4 s (cap 60 s).
- `inventory`: green, 4 s. Cap 60 s.
- `simplify-report`: absent.

## Caps (rule G-1), every timeout of every command

| Criterion | Timeouts | Sum |
|---|---|---|
| structure | python 20 | 20 |
| stalled | python (overlay) 20 + `heavy.sh --timeout` go test 300 + python (verdict) 20 | 340 |
| go-test | go vet 120 + gate_pkgs.py 60 + `heavy.sh --timeout` go test 900 | 1 080 |
| inventory | mise run inventory 60 | 60 |
| simplify-report | python 20 | 20 |
| total | | 1 520 s ≤ 2 700 s (`max_minutes` 45) |

`gate.criterion_caps` gives the same per-criterion sums. `deadline_problem`, `spec_tests_problem`,
`gate_pkgs_problem`: None.
