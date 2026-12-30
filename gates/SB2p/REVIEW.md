# SB2p — blind reviews

Reviewers: dispatched Orca workers, Claude Opus, blind (briefs and reports in the integrator's scratch directory
outside the repository), 2026-12-30. Each review was read-only on the repository.

## Specification

Reviewed: the plan `docs/plans/2026-12-30-sb2p-apparmor-package.md` and the gate `gates/SB2p.toml`. Two rounds.
Current file: reviewed toml 8545078c (the round-2 fixes are applied in it; round 2 read the version before them).

- round 1 (REJECT: 6 must-fix, 11 should, 7 notes):
  - M1, a live `WebKitWebProcess` did not prove WebKit's sandbox (a disabling variable passed). Fix: W2 and VM-W
    require the label `inkwell (unconfined)`, another user namespace and a `bwrap` ancestor.
  - M2, no cell covered the machine after a restart. Fix: matrix row « installed, then restarted » and id VM-B.
  - M3, the freeze came after the implementation and its facts were not measured. Fix: order « measure, record,
    freeze, implement », PRE-1 to PRE-6 in `PROBE.md`, one assertion for Mu1.
  - M4, matrix rows M2 and M3 passed without testing the upgrade. Fix: every row starts purged and not loaded; M3
    upgrades from a previous package with another attachment.
  - M5, the gate trusted « ok » lines written by the script under test. Fix: raw facts, the checker
    `scripts/stock_window_check.py` with its tests, criterion `checker`, negative control W0.
  - M6, « no arm64 `.deb` is built » was false. Fix: plan and decision entry say releases ship one and CI has none.
  - S1, a failing parser was never tested. Fix: M8 is a container where loading is refused.
  - S2, `--check` named no single source for its tier. Fix: `typst.ModeOf`, test `TestModeOf`.
  - S3, what `--check` writes was incomplete. Fix: one private temporary folder, removed, and a test.
  - S4, `mise run done` would refuse code older than the gate. Fix: step 2 changes the probe script and retires the
    probe job; `ci-job` refuses a leftover job.
  - S5, the magenta document's opening was not specified. Fix: project fixture, file argument, window size.
  - S6, the VM was not yet « as installed ». Fix: HWE kernel, `VM-BASE.md`, VM-R asserts Wayland.
  - S7, ADR 0044 needed more than one corrected sentence. Fix: three dated notes, checked by `docs`; block SB2t filed.
  - S8, two plans stated the matrix. Fix: the 2026-11-14 lines are marked superseded.
  - S9, tracking documents were stale. Fix: W69 and `PROGRESS.md` updated.
  - S10, purge did not always clear the profile. Fix: `postremove` unloads by name; matrix row M9.
  - S11, `dh_apparmor` was quoted too generously. Fix: purge removes `disable/`, `force-complain/`, `local/`.
  - N1, the sources understated what is known. Fix: real-machine report, Epiphany and the Launchpad bug cited.
  - N2, M4's `reduced` on a copy proved nothing. Fix: no longer asked.
  - N3, M8 repeated `desktop-install`. Fix: replaced by S1's case.
  - N4, `vm-desktop` kept old results. Fix: it empties `gates/SB2p/vm` first.
  - N5, only 20 s between the caps and the limit. Fix: wider budget (today 3 250 s of 3 900 s).
  - N6, extra arguments to `--check` were unspecified, and « the user ». Fix: usage and exit 2 with a test; « person ».
  - N7, long lines. Fix: prose wrapped.
- round 2 (REJECT, short: 3 must-fix, 6 should, 3 notes; no third full round needed once applied):
  - M1, a hand-written fixture still passed the gate. Fix: the checker requires the outside-edit log line, refuses
    « not owned », the first dump waits for `typst: offline`; test `test_refuses_foreign_fixture`.
  - M2, a negative witness passed when nothing was launched or installed. Fix: positive evidence for W0 and each
    mutant, `kernel.log` fact, tests `test_refuses_mutant_not_run` and `test_refuses_negative_control_not_run`.
  - M3, `xwininfo` cannot see a Wayland window in the VM. Fix: AT-SPI listing in the VM, `GDK_BACKEND` refused.
  - S1, nothing checked that the CI job calls the checker. Fix: added to `ci-job`'s list (a substring check).
  - S2, « VM-B measured » was too strong. Fix: `PROBE.md` says preview and tier remain for step 2.
  - S3, the evidence would disappear. Fix: tracked `gates/SB2p/EVIDENCE.md`, home path removed.
  - S4, the memory-scope explanation was not specific. Fix: recorded as not explained, named on the SB2b line.
  - S5, stale tracking text. Fix: `PROGRESS.md`, `docs/exigences.md`, decision entry.
  - S6, the arm64 release note had no owner before R1. Fix: named on the R1 item.
  - N1, the 1x1 helper window could refuse W0. Fix: W1 and W0 match the exact title and a real size.
  - N2, the `self-check` cap was called not measurable. Fix: corrected.
  - N3, hashing the VM base was not counted. Fix: measured and counted in the 600 s.

## Go prototype

Reviewed: `--check`, `typst.ModeOf`, `language.WithCacheDir` (REJECT: 2 must-fix, 3 should, 6 notes). Fixes applied
by their author; no second review round.

- M1, a completion server ending early hung `--check` to its 60 s deadline with the wrong cause. Fix: an `ended`
  channel watched by both sides, the cause logged, two tests.
- M2, the linter failed (gofumpt on `check_test.go`). Fix: line wrapped, 0 issues.
- S1, an interrupted check left its temporary folder. Fix: `signal.NotifyContext`, tests.
- S2, no failure path of the completion exchange was tested. Fix: tests of `hasItems` and `reply`.
- S3, the deadline does not cover the sandbox step. Fix: comments corrected; the plan's wording left to the
  integrator.
- N1, a 138-character comment. Fix: rewrapped.
- N2, the comment on what is written was inexact. Fix: names the probe's own folder.
- N3, a failed removal was silent. Fix: logged (no test).
- N4, a `noexec` temporary folder gives `pending`. Fix: man page says to set `TMPDIR`.
- N5, the cache test never observed the probe. Fix: it is now the first real run.
- N6, « user namespaces » is technical wording. Not applied: it explains what the command prints.

## Packaging and CI

Reviewed: the package, the maintainer scripts, `--assert`, the CI job (ACCEPT: 0 must-fix, 2 should, 5 notes).

- S1, M8 did not prove that the parser's error is printed. Fix: the parser is also run directly into `parser.txt`,
  whose lines must appear in the install's output; test added.
- S2, M6 passed on an empty listing. Fix: `files.before` must hold the profile, the planted entries and a cache file.
- N1, W1 was looser than the plan's 30 s. Fix: `window.txt` is written when the 30 s wait ends.
- N2, the probe mode was dead code. Fix: removed.
- N3, two transient errors stopped the whole run. Fix: tolerated.
- N4, a refused unload was unattributed. Fix: an `inkwell:` line in `preremove` and `postremove`.
- N5, the `gate-intact.sh` hook reports the new, staged `gates/SB2p.toml`. Nothing to change in the block.

## VM script

Reviewed: `scripts/vm-desktop.sh`, its two Python files and `VM-BASE.md` (REJECT: 1 must-fix, 5 should, 9 notes).
Fixes applied by their author, who then ran `prepare` and `run`; no second review round.

- M1, the launch did not wait for `main.typ`, so the outside edit could do nothing. Fix: it waits for that file.
- S1, Ubuntu's own upgrades stayed enabled in the base. Fix: timers and service masked, snap refreshes held.
- S2, SSH read the person's configuration and offered their keys. Fix: `-F /dev/null`, identity options.
- S3, `prepare --force` destroyed the key before the new base existed. Fix: the key moves with the base.
- S4, `run` downloaded package lists. Fix: no `apt-get update`.
- S5, a TERM waited for the current command. Fix: SSH runs in the background, a lock and a cleanup of leftovers.
- N1, 30 tries instead of 30 s. Fix: a deadline.
- N2, `shot.before.png` was missing. Fix: written.
- N3, `sysctl.before` was read after the install. Fix: read before.
- N4, an unknown argument of `prepare` was ignored. Fix: refused.
- N5, `fstrim` had no effect. Fix: `discard=unmap`.
- N6, some failures ended the script silently. Fix: an ERR trap.
- N7, the final power-off could fail a run. Fix: removed.
- N8, duplication with the probe script. Not applied: that script was outside the fix's files.
- N9, no test ties the guest's lines to the checker's patterns. Not applied: same reason.

## Replays

What the reviewers say they ran themselves:

- Specification, round 1: `ci-job`, `docs`, `package`, `self-check` red each for its `red_because`; `plan`, `ux`,
  `lint:clock` green; G-1 to G-4 clean; the profile accepted by `apparmor_parser -Q -K -T` 4.1.0; image checksum.
- Specification, round 2: five criteria red for their `red_because`, `plan`, `ux`, `clock-lint` green, the
  after-candidate ones red on absent files; G-1 to G-4 clean; one screen of each magenta kind viewed.
- Go: the real binary in tiers `namespace` and `reduced`, with no display and no D-Bus, interrupted runs, a full
  temporary folder; targeted tests with `-race`, `go vet`, `lint:clock`.
- Packaging: the built `.deb` opened in `ubuntu:24.04`, the maintainer scripts through real `dpkg` with a recording
  parser, the whole `--assert` mode in a container with simulated AppArmor, `ci-job`, `shellcheck`, `actionlint`.
- VM: the checker replayed on the facts of a complete run (six ids `ok`), stubs for the TERM handling and the SSH
  options, the base's hash. No QEMU run started by the reviewer.
- Not proved by any review: the real profile loads, WebKit's sandbox under them and M8 with `podman` on the runner;
  only the candidate run proves them.

Verdict at the freeze (7a85fe83): the packaging review is ACCEPT; the specification (round 2), Go and VM reviews
were REJECT, their fixes are applied and reported by the authors, and none of those three was re-reviewed (round 2
of the specification said no third full round was needed; the integrator checked its fixes section by section).

## Re-review of the Go and VM fixes (after the freeze, before the witness commit)

Reviewer: dispatched Orca worker, Claude Opus, blind, read-only, 2026-12-30, with trial code through `-overlay`.
REJECT: 1 must-fix, 1 should, 6 notes; every other finding of the Go and VM reviews found really fixed, the
`/simplify` part 2 rework without defect, the guest's fact lines matching the checker's patterns.

- M1, Go M1 was half fixed: `--check` still hung to its 60 s deadline when tinymist failed to launch or died during
  a request (measured 60.09 / 60.05 / 60.10 s). Root cause, with a goroutine dump: the server's stdin was an
  `io.Pipe`, which `exec.Cmd` copies in a goroutine that `Wait` awaits without bound after the child's death. Fix:
  a kernel pipe (`os.Pipe`), the `AfterFunc` closing the write end only; test `server_death_linux_test.go` (real
  tinymist killed with a request pending; red on the old code as a hang, green in 4.6 ms); the real binary now
  exits 1 in 0.9 to 1.0 s in both kill cases with the cause logged. The pipe predates the block: the editor also
  learned of a dead server only at its next message. Windows (PL1) unverified: `os.Pipe` is synchronous there.
- S1, VM-W accepted a window opened after the plan's 30 s (`app` listed the windows again later). Fix: `launch`
  writes `window.txt` when its wait ends and `app` copies it; a fake window at 45 s now gives `FAIL VM-W`.
- N1, the plan called the tier decision « immediate ». Fix: plan (c) corrected by the integrator.
- N2, a guest comment said the product bounds the whole run at 60 s. Fix: corrected.
- N3, `sleep`, QMP calls and hashes in `vm-desktop.sh` are not interruptible (at most about 30 s). Accepted: the
  next run removes a leftover.
- N4, VM review N9 still open. Fix: five pure formatting functions in the guest, `GuestFormatTest` feeds them to
  the checker (25 tests).
- N5, a second Ctrl-C was swallowed by `--check`. Fix: `context.AfterFunc(ctx, stop)`, subprocess test (20 runs).
- N6, this file called Go M1 fixed. Fix: this section.

Replays by the reviewer: `go test -race` of `internal/language`, `internal/selfcheck`, `cmd/inkwell` (green before
the fix, so the tests missed M1), the real binary with a SIGKILL on the launcher and on `tinymist`, the guest's
`launch`/`state`/`app` with a fake clock and AT-SPI. Not run: QEMU, the linter, the CI job.

Verdict: ACCEPT after the fixes (checked by the integrator on the diff and the fix report; `/simplify` part 3
covers that diff in `SIMPLIFY.md`).
