Reviewer: Claude Opus 5.6, medium, 2026-12-30

# SB2p: /simplify, part 1 (Go, checker, packaging, CI)

Scope: the uncommitted code against HEAD 1a8cca93, without `scripts/vm-desktop.sh`, `scripts/vm_desktop_*.py` and
`VM-BASE.md` (part 2). Four angles: reuse, simplification, efficiency, altitude. One reader took all four, without
sub-agents. Line numbers are those of the reviewed code, before the changes.

## Findings

1. `internal/language/language.go:38`, simplification: `Service.cacheDir` always equals `store.Dir`; two fields to
   keep in step.
2. `cmd/inkwell/cli.go:17`, altitude: `exitUsage` is declared away from the one table of exit statuses
   (`startup.go`).
3. `cmd/inkwell/check_test.go:22`, `check_signal_test.go:20`, simplification: each test builds two buffers, a counter
   and a result that it often does not use.
4. `scripts/stock-window-probe.sh:182`, reuse: `magenta` parses the PPM and repeats the colour thresholds of
   `stock_window_check.py`; the two could diverge.
5. `scripts/stock-window-probe.sh:177`, efficiency: one PNG conversion per polled screen (up to 30), only the last
   one kept.
6. `scripts/stock-window-probe.sh:502`, simplification: the script runs the checker on the 20 ids, then the job's next
   step runs it again on the same ids.
7. `scripts/stock-window-probe.sh:232`, simplification: `engine_rows` is a loop over four ids with two `case` on the
   id, so no row reads in order.
8. `scripts/stock-window-probe.sh:247,267,319,361`, simplification: « aa-status, then self-check » is written six
   times and « launch, wait, status, stop » three times.
9. `scripts/stock_window_check.py:111,122`, simplification: `commands` and `packages` parse `ops.txt` with two
   regular expressions; `m8` parses it twice.
10. `scripts/stock_window_check.py:232,246,288`, simplification: the same three preconditions in `installed`,
    `unloaded` and a decorator factory three functions deep (`mutant`).
11. `scripts/stock_window_check.py:104,241`, simplification: the sandbox line is checked in two copies.
12. `build/linux/nfpm/scripts/*.sh`, reuse: the « AppArmor enabled and parser present » test is in three scripts.
13. `internal/selfcheck/completion.go:20`, reuse: an in-process `bridge.Conn`, of which several packages' tests have
    their own.
14. `internal/selfcheck/selfcheck.go:30`, reuse: `mainFile` repeats the value of `project.MainFile`.
15. `scripts/stock-window-probe.sh:23,433`, reuse: `fresh_folders` is the `--app` part of `scripts/scratch.sh`;
    `only_deb` is close to `find_deb` of `scripts/pkgtest/run.sh`.
16. `scripts/stock-window-probe.sh:227`, efficiency: the facts of W1 are copied to W2 and W3, screens included.
17. `scripts/stock_window_check.py:338,376`, simplification: `app.env` is read twice for VM-W, VM-P, VM-B and VM-C.
18. `internal/selfcheck/selfcheck.go:90`, efficiency: the compilation and the completion run one after the other.

**Defect met on the way (not a cleanup).** `scripts/stock-window-probe.sh:129`: `wait_window` did `return 0` as soon as
the window opened or the application exited, so it wrote `window.txt` only after a 30 s timeout. The checker needs that
file: W1 and M7 (window open), W0 and Mu1 (application exited) would have been refused with « missing window.txt » on
the runner. It came with the correction of finding N1 of the packaging review. Cause: `return` leaves the function,
where the loop alone had to end.

## Applied

- 1: `cacheDir` removed; the engine takes `store.Dir`, whose empty default is the same folder.
- 2: `exitUsage` moved to the table in `startup.go`.
- 3: `runHeadless(t, check, args...)` returns the status and both outputs; a nil `check` must not be called.
- 4: the probe calls the checker's own `magenta`. It only decides when to stop waiting.
- 5: `screen` writes the PPM; `picture` makes each PNG once, after the loop.
- 6: the script no longer runs the checker; the job's step is the only verdict. Consequence: with false facts the
  recording step is now green and « Judge the raw facts » is red; the job is red either way.
- 7: four rows written in order, with `start_engine_row`.
- 8: `record_engine` and `try_window`; `self_check` defaults to `/usr/bin/inkwell`.
- 9: one parser, `commands`; `packages` returns what it read and `m8` uses it.
- 10: `package_row`, called by `installed`, `unloaded` and the four mutants; the decorator is gone.
- 11: `sandbox_line(facts, tier, name)`.
- The defect: `return 0` is now `break`.

## Set aside

- 12: dpkg and rpm run each maintainer script alone; a shared file would have to be installed, and would be gone when
  `postrm` runs.
- 13: the other copies are test helpers; sharing one would add an exported type and change packages outside the scope.
- 14: the check's document is not a project of the person; the import would tie `selfcheck` to the project store for
  one word.
- 15: the job checks out two files only, and both existing scripts run a whole command or read their own globals:
  nothing to call without changing them.
- 16: the plan gives each id its own folder, judged alone.
- 17: the first reading refuses a `GDK_BACKEND` for any VM id, the second one requires the file: dropping either
  weakens a refusal.
- 18: the order is the contract (`check: failed:` names the first step that failed).

## Verified

On the changed code, 2026-12-30, this machine:

| Command | Exit |
|---|---|
| gate criterion `self-check`, as written | 0 |
| gate criterion `docs`, as written | 0 |
| gate criterion `checker`, as written (22 tests) | 0 |
| gate criterion `ci-job`, as written | 0 |
| gate criterion `package`, as written | 0 |
| `heavy.sh timeout 1500 go test -race -count=1` on `cmd/inkwell`, `internal/{selfcheck,language,typst,app}` | 0 |
| `go vet` on the same packages | 0 |
| `gofmt -l cmd internal` (nothing listed) | 0 |
| `shellcheck` on `stock-window-probe.sh` and the three maintainer scripts | 0 |
| `heavy.sh timeout 600 mise run lint:clock` | 0 |
| `wait_window` with a stubbed `xwininfo`: `window.txt` written, window open and application exited | 0 |
| `magenta` on a generated 1280x800 PPM: 123456 counted, 123456 painted; an absent file is refused | 0 |

Not run: the `stock-window` job itself. It needs a stock Ubuntu 24.04 host, so the reworked rows are first proved by
the candidate run.

## Part 2 (vm-desktop.sh)

Scope: `scripts/vm-desktop.sh`, `scripts/vm_desktop_guest.py`, `scripts/vm_desktop_qmp.py`, and what they share with
`scripts/stock-window-probe.sh` and `scripts/stock_window_check.py`. Same four angles, one reader, without sub-agents.
Line numbers are those of the reviewed code, before the changes.

### Findings

19. `scripts/vm_desktop_qmp.py:42` and `scripts/stock-window-probe.sh:195`, reuse: two ways to load the checker's
    `magenta` as a module, only to stop waiting; the probe also repeats its threshold (100000) as a literal.
20. `scripts/vm-desktop.sh:141,166,284`, simplification: three copies of « retry until a deadline while QEMU lives ».
21. `scripts/vm-desktop.sh:78,96,102`, simplification: the SSH options are printed, then read back with `mapfile`, in
    two functions that differ only by the tool and by `-p` or `-P`.
22. `scripts/vm-desktop.sh:408-463`, simplification: « before, state » and « after, fetch, note » are written out for
    each id; `fetch` loops over ids and always gets one.
23. `scripts/vm-desktop.sh:360-372`, simplification: `preview_shot` repeats the two dumps of `shot`.
24. `scripts/vm-desktop.sh:432`, simplification: a loop with an existence test for five files that always exist at that
    point; an absent one would have been skipped in silence.
25. `scripts/vm-desktop.sh:322`, simplification: `key=$KEY` after the last use of `key`.
26. `scripts/vm_desktop_guest.py:110,115`, simplification: `before` and `after` are one command with two names.
27. `scripts/vm_desktop_guest.py:195,214,293`, simplification: the `--fixture` test is written twice, the status path
    four times in `stop`.
28. N8 of the VM review, `scripts/vm_desktop_guest.py:237-271` and `scripts/stock-window-probe.sh:142-176`, reuse: the
    `webprocess.txt` line, the ancestors, the `ops.txt` line and the five profile folders exist in Python and in bash.
29. N9 of the VM review: no test ties the lines the guest writes to the patterns of the checker.
30. `scripts/vm-desktop.sh:71`, reuse: `lock_cache` and the work folder resemble `scripts/scratch.sh`.
31. `scripts/vm-desktop.sh:356`, efficiency: each picture is a second dump, where a conversion of the first would do.
32. `scripts/vm-desktop.sh:340`, efficiency: each run hashes the image and the 6.9 GB base.
33. `scripts/vm_desktop_qmp.py:51`, altitude: `port` is not QMP.

### Applied

- 19: `stock_window_check.py --magenta FILE` prints the count and exits 0 from the threshold on; both scripts call it.
  The module loading of both is gone, and the threshold is in the checker only. The verdicts and formats are unchanged.
  Added after the review: two tests, `test_magenta_mode_exits_0_from_the_threshold_on` and
  `test_magenta_mode_refuses_absent_and_non_ppm_file`; three mutants of the mode are each refused by one of them.
- 20: `wait_until SECONDS FAILURE COMMAND...`. The wait for cloud-init now looks every 2 s instead of 5 s.
- 21: `remote SECONDS ssh|scp ARGS...`, with `-o Port`, which both tools take.
- 22: `begin`, `begin_install` and `finish`. VM-R's install now has VM-C's limit, 400 s instead of 600 s: the guest
  itself ends `apt-get` after 300 s.
- 23: `preview_shot` calls `shot`, so the picture is dumped right after each judged dump.
- 24: one `cp`; an absent file is now a harness failure.
- 25: removed.
- 26: `sysctl ID before|after`.
- 27: one local for each.

### Set aside

- 28 (N8): the shared form is one Python recorder, called by the guest and by the probe. It needs a third file in the
  `sparse-checkout` of `ci.yml`, outside these files, and would rewrite rows that only the candidate run can prove. A
  divergence cannot give a false « ok » by a missing or misspelt field: the checker refuses it.
- 29 (N9): new test coverage, not a cleanup, and in a test file outside the scope. The gate's own `vm-desktop` criterion
  passes the guest's real lines through the checker's patterns; a drift there is red.
- 30: the overlay and the new base must stay on the cache's disk, beside the base; the lock also keeps a `prepare` from
  replacing the base under a run. `scratch.sh` covers neither.
- 31: a conversion needs a tool the host may lack; the picture is for people, the checker reads the PPM only.
- 32: 4 s of a 157 s run, and it is what ties the run to `VM-BASE.md`.
- 33: a file for one line would cost more than the name.

### Verified

On the changed code, 2026-12-30, this machine:

| Command | Exit |
|---|---|
| `heavy.sh --exclusive --timeout -k 10 600 scripts/vm-desktop.sh run <pkg> gates/SB2p/vm`: 157 s (159 s before) | 0 |
| `stock_window_check.py gates/SB2p/vm` on the six VM ids: six « ok » | 0 |
| gate criterion `checker`, as written (24 tests, the two of 19 included) | 0 |
| gate criterion `ci-job`, as written | 0 |
| `--magenta` on the previous run's screens: 0 before the edit, 235575 after it | 1, 0 |
| `--magenta` on an absent file and on a PNG: refused | 1 |
| the probe's polling block with a stubbed screen (blank, absent, magenta): 3 polls; never magenta: 30 polls | 0 |
| `wait_until` with stubs: the cloud-init pattern, a new boot id; an unchanged boot id is refused | 0, 1 |
| `shellcheck` on `vm-desktop.sh` and `stock-window-probe.sh` | 0 |
| `python3 -I -m py_compile` on the three Python files | 0 |
| `heavy.sh timeout 600 mise run lint:clock` | 0 |

The package of the run is the local `0.0.0~dev.sb2p-1` with the profile, built before part 1 changed Go files: this run
proves the script, not the final binary. Not run: `prepare` (it would replace the recorded base; its wait was replayed
with a stub only) and the `stock-window` job, first proved by the candidate run.

## Part 3 (re-review fixes)

Scope: `internal/language/language.go`, `internal/selfcheck/server_death_linux_test.go`, `cmd/inkwell/cli.go`,
`cmd/inkwell/check_signal_test.go`, `scripts/vm_desktop_guest.py`, `scripts/stock_window_check_test.py`, as left by the
fixes of M1, S1, N2, N5 and N9. Same four angles, one reader, without sub-agents. Line numbers are those of the
reviewed code, before the changes.

### Findings

34. `internal/language/language.go:116-136`, altitude: the pipes are made before three steps that can fail, so `in` has
    two owners (a `defer` of `Serve` and the goroutine that runs the child), and `writeIn` and `out` are closed by a
    `defer` as well as by the last one.
35. `internal/selfcheck/server_death_linux_test.go:33-49`, reuse: the test repeats how `complete` builds the `conn`,
    starts the service and ends it, and the `initialize` exchange of `askCompletion`.
36. `internal/selfcheck/server_death_linux_test.go:72-113`, reuse: `descendant` parses every `/proc/<pid>/stat` to
    rebuild the tree, where `sidecar.Children` and the kernel's `children` lists give it from the top.
37. `scripts/vm_desktop_guest.py:235`, altitude: `launch` stops listing on a looser condition than the checker's, which
    also wants a size above 1x1. As that listing is now the recorded fact, a window seen before its first layout would
    give a false « no window ». Never a false « ok ».
38. `scripts/stock_window_check_test.py:16-21`, reuse: a module loader for two scripts of the same folder, where the
    other tests of `scripts/` use `sys.path.insert` and `import`.
39. `cmd/inkwell/check_signal_test.go:54`, reuse: the `#nosec G204` note of the other runs of the test binary is absent.
40. `internal/selfcheck/server_death_linux_test.go:26`, efficiency: `runReal` runs a whole check only to know whether to
    skip. The test takes 18 s with `-race`, 1.2 s without: the race detector's cost, not a wait.
41. `scripts/vm_desktop_guest.py:239,293`, simplification: `launch` writes `window.txt` and `app` copies it.
42. `cmd/inkwell/cli.go:44-45`, simplification: `defer stop()` and `context.AfterFunc(ctx, stop)`.
43. `scripts/vm_desktop_guest.py:71-91`, simplification: five formatting functions, one of a single field.

### Applied

- 34: the pipes and their `AfterFunc` are made just before the child is started, after the last step that can return
  early. `in` has one owner, the goroutine; the three outer `defer` are gone. The errors, their order apart (the pipe's
  comes last), and the closing on disconnection are unchanged.
- 35: `dial` and `(*conn).initialize` in `completion.go`, called by `complete` and by the test.
- 36: a walk from `sidecar.Children` through `/proc/<pid>/task/*/children`. No process found is still a failure.
- 37: one pattern asks for the title, two digits or more in each dimension, and `showing=True`. The last listing is
  still recorded when the wait fails, and the checker alone judges it.
- 38: two imports; `load` is gone.
- 39: added.

### Set aside

- 40: a cheaper probe would be a second copy of the skip rule of `runReal`, for about 9 s, with `-race` only.
- 41: `launch` has no fact id, and the first launch serves VM-W and VM-P: the run folder is where the log, the
  environment and the status already wait for `app`. Listing again in `app` is the defect S1 fixed.
- 42: both are needed. `AfterFunc` gives the second signal its default effect during the check; `defer` releases the
  handler of a check that no signal interrupted.
- 43: they are what `GuestFormatTest` ties to the checker. A line left inline would be outside that test.

### Verified

On the changed code, 2026-12-30, this machine:

| Command | Exit |
|---|---|
| `heavy.sh timeout 600 go test -race -count=1 ./internal/language/ ./internal/selfcheck/ ./cmd/inkwell/` | 0 |
| `heavy.sh timeout 300 go test -race -count=10 -run ServerDies ./internal/selfcheck/`: 174 s | 0 |
| the same test on an overlay with `io.Pipe` for stdin, `-timeout 40s`: hangs in `(*conn).reply`, as M1 did | 1 |
| the same test with `-race`, before and after this part: 18.6 s and 18.3 s; after, without `-race`: 1.2 s | 0 |
| gate criterion `self-check`, as written | 0 |
| gate criterion `checker`, as written (25 tests) | 0 |
| gate criterion `clock-lint`, as written | 0 |
| the pattern of 37: 1214x768 showing accepted; 1x1, 0x0 and 1214x768 not showing refused | 0 |
| `go vet` on the three packages; on `selfcheck` and `language` for Windows and macOS | 0 |
| `gofumpt -l` on the changed Go files: nothing listed | 0 |

Not run: the VM. The changed condition of `launch` was replayed on formatted lines only; the gate's `vm-desktop`
criterion proves it on the desktop.
