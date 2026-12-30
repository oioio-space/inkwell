Reviewer: Claude Opus 5.6, medium, 2026-12-30

# SB2b: /simplify

Scope: the whole uncommitted diff against 39b9c343 and the untracked files (Go, scripts, mutants, `mise.toml`, docs, plan,
gate). Four angles: reuse, simplification, efficiency, altitude. One reader took all four, without sub-agents.

## Findings

1. `scripts/vm_desktop_guest.py`, reuse: `launch` and `has_app_window` hold the same window pattern, and `launch` and
   `control` the same « typst: offline » test of a log.
2. `scripts/vm_desktop_guest.py`, `overview_app`, simplification: `wait_for(...) or []` twice, where `wait_for` already
   returns the empty list.
3. `scripts/stock_window_check.py`, `vm_g`, simplification: the sandbox pattern rebuilds the user's `app.slice` from the
   uid, though the application's verified cgroup already holds it.
4. `internal/sidecar/handshake_linux_test.go`, `runToEnd`, simplification: a `ctx` parameter that every caller fills with
   `t.Context()`, beside `t`.
5. `scripts/stock_window_check_test.py`, simplification: five identical stubs, and their names again in the assertion.
6. `scripts/vm_desktop_guest.py`, reuse: `overview` and `stop` each have a deadline loop beside `wait_for`; `end` is close
   to `stop`, and to the end of `control`.
7. `scripts/vm-desktop.sh`, reuse: what `run` and `overview` share.
8. `internal/sidecar/watch_linux_test.go`, `openWatch`, reuse: the product also walks inotify events
   (`memory_linux.go`).
9. `internal/sidecar/handshake_linux_test.go`, simplification: three subtests of one shape; `silentLauncher` is a line
   that `TestHandshakeFailsClosed` also writes.
10. `scripts/sidecar-allowlist.py`, simplification: `check_rows` has three refusals, each with a message of its own.
11. `scripts/stock-window-probe.sh`, simplification: `mark_kernel` and `record_kernel` share a temporary log; three
    `SC2094` directives.
12. `scripts/stock_window_check_test.py`, `run_probe`, simplification: `self.seen` is a result returned aside.
13. `internal/sidecar/run.go`, altitude: the mode condition is at the call of `watchDir`, not inside it.

## Applied

Accepted review fixes, each with its red seen:

- S1: `test_refuses_tables_behind_the_list`. A generator that returns the committed tables: red on this test only.
- S2: `server.shutdown(socket.SHUT_RDWR)` before `thread.join()`. With the verb `keys` renamed: three failures at once,
  no hang.
- N1 (Python review): `--verify` compares bytes; `test_refuses_other_line_ends` was red before (exit 0 on a CRLF table).
- N2 (Python review): the window must be that of the PID of `pids.txt`; a new assertion in
  `test_refuses_app_outside_its_gnome_scope` was red before. The real facts of the VM run (PID 2704 in both files) stay
  `ok VM-G`. The plan's fact table says so.
- N4 (Go review): the line `runToEnd` waits for ends with the test's name, so HS1, HS2 and HS3 expect
  `did not report run ended: TestHandshakeDeadline/` plus `parent`, `launcher` or `mount`. Plan (d) and « Mutants » follow.

Simplifications:

- 1: `has_app_window` and `engine_ready`, called by `launch`, `overview_app` and `control`.
- 2: both `or []` removed.
- 3: the pattern starts from the application's own slice; the session pattern is written where it is used.
- 4: `runToEnd(t, s)`.
- 5: `FACT_TOOLS` makes the stubs and is what the assertion walks.

## Set aside

- 6: `overview` keeps its last answer as a fact, which a `wait_for` on a condition would drop. `stop` waits for the status
  file its shell writes and belongs to SB2p's `run`, which the plan leaves untouched. `control` ends its own child: `end`
  waits for `/proc/PID` to go, which a child not waited for never does.
- 7: already shared by `start_session`, `begin_install` and `finish`; the rest of each verb is its scenario.
- 8: the product reads the header through `unsafe` and does not keep names; the test needs the name's length and stays
  without `unsafe`.
- 9: the seam and the verdict differ in each subtest, so a table would carry functions. The older test picks its fault at
  run time.
- 10: each message names another mistake of the reviewer of the table, and the tests read them.
- 11: the probe stays as the final check accepted it: not one byte changed here (SHA-256 c90ca1a9…).
- 12: one test reads it; returning it would change the ten other calls.
- 13: `watchDir` has no knowledge of the mount, and the mutants WD1 and WD2 are written on that line.
- N1 to N3 of the Go review: N1 is already in the code (at most 2 opens). N2 and N3 change no verdict, by the review's own
  account, and were not in the accepted list.

## For the integrator

- No gate change is needed.
- `scripts/vm_desktop_guest.py` changed in `launch`, `overview_app` and `control`, and no VM ran here. The two shared
  functions were run on the facts of the recorded VM run only. The criterion `vm-overview` proves the overview; `launch`
  is used by SB2p's `run` only, which no criterion of SB2b runs.
- N4 of the Python review stands: the plan (« Not confirmed ») and `gates/SB2b/PROBE.md` (P-13) still say that the final
  probe did not run in the CI image. The review ran it there; the text is yours to correct.

## Verified

On the changed code, 2026-12-30, this machine; each criterion run verbatim with `bash -c` from the tree root. Two jobs at
most ran at the same time (one Go, one Python), so the seconds are not those of an idle machine.

| Command | Exit | Seconds |
|---|---|---|
| criterion `tests` | 0 | 11.4 |
| criterion `constants` | 0 | 0.0 |
| criterion `boundary` | 0 | 37.4 |
| criterion `allowlist` | 0 | 0.7 |
| criterion `checker` | 0 | 23.5 |
| criterion `probe-bound` | 0 | 19.1 |
| criterion `mutants` (7 caught, HS1 to HS3 each by its own subtest) | 0 | 84.2 |
| criterion `clock-lint` | 0 | 7.1 |
| criterion `docs` | 0 | 0.0 |
| criterion `plan` | 0 | 0.0 |
| criterion `ux` | 0 | 0.0 |
| criterion `inventory` | 0 | 7.1 |
| `./scripts/heavy.sh timeout 900 go test -race -count=1 ./internal/sidecar/` | 0 | 395.7 |
| `./scripts/heavy.sh timeout 900 mise run test:py` | 0 | 164.3 |
| `python3 -I scripts/netsim/mutants.py --check` (456 entries, 0 problems) | 0 | |
| `shellcheck scripts/stock-window-probe.sh scripts/vm-desktop.sh` | 0 | 0.4 |
| `gofmt -l internal/sidecar` (nothing listed) | 0 | 0.0 |
| `go vet ./internal/sidecar`, linux/amd64 and linux/arm64 | 0 | |
| the checker on the recorded facts of the VM run | `ok VM-G` | |

The three generated syscall files have no diff. Host home paths in the changed files: none; the search for the home
prefix finds four lines of `scripts/vm-desktop.sh`, the `ubuntu` account inside the VM, all four already in 39b9c343:
l. 224 to 226 (cloud-init, the `.config` folder) and l. 352 (the package path of `begin_install`). None is new.

Not run: any VM, any GitHub job, the arm64 tests (vetted only).

## Stalled-check test fix (after the candidate run)

Scope: `cmd/inkwell/check_signal_test.go` and the new `cmd/inkwell/check_signal_linux_test.go`, against dc834ae0. Same
reviewer, same four angles.

- Applied, simplification: the comment on the signal loop, five lines to three; it keeps the count bound, the choice of
  the thread and the failure of `kill(2)`.
- Set aside, reuse: `internal/sidecar` tests also call `unix.Tgkill(unix.Getpid(), unix.Gettid(), …)`; a shared helper
  across packages for one line costs more than it saves.
- Set aside, simplification: `syscall` stays beside `unix`, since `ExitError.Sys()` returns a `syscall.WaitStatus`.
- Altitude: the fix is in the test, where the storm is; `cli.go` is unchanged.

Verified: the helper under load, 40 at a time, dies of SIGTERM 500/500 (coverage build) and 1000/1000 (plain build); with
`kill(2)` put back, 158/1000 die of SIGSEGV. Without `context.AfterFunc(ctx, stop)` the test fails 3/3.
