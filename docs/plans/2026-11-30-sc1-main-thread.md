# SC1 — the sidecar tests keep the main thread out of reach (light tier, test harness)

**Defect.** The pre-push CI of `candidate/ci3f` (2026-11-30, `test:ci`) failed
`TestSupervisorRunOnceKeepsCreatingThread` with `death_linux_test.go:83: no goroutine reached the main thread`; the
test alone passed 300 runs out of 300. **Root cause (proven).** `holdMainThread` (`internal/sidecar/death_linux_test.go`)
keeps the test's thread burst off the main thread m0, which Go never destroys, by probing: each probe goroutine locks
its thread, compares `gettid` with `getpid`, and exits locked when it is elsewhere, destroying that thread, on the
premise that the idle pool shrinks until a probe gets m0. The premise fails when m0 is the thread parked in the
scheduler's blocking netpoll (`epoll_pwait`, entered after it released its P, `runtime/proc.go` `findRunnable`): no new
goroutine is handed to it, and each destroyed thread is replaced by a new one (`startm` → `newm`), so the pool never
shrinks to m0. Whether m0 sits there depends on the earlier tests' timing. Evidence: an instrumented package run (`-overlay`,
no tracked file touched) saw m0 in `epoll_pwait` at entry in 2 of 5 runs (254 and 330 probes against 13–14 threads);
a standalone copy of `holdMainThread` with one goroutine blocked on a pipe failed exactly so in 1 of 40 trials.
**Latent twin:** in-process tests of `launcher_policy_linux_test.go` end goroutines still locked to a confined thread
(no-new-privs, capabilities dropped); on m0 the runtime parks the thread for good instead of destroying it, so m0 would
stay confined for every later test, and the comment « never confine the test runner » would be false for m0.

**Rule.** The test binary's main goroutine owns m0 for the whole process: `func init() { runtime.LockOSThread() }` in
a test file of `internal/sidecar`. The Go documentation states that a `LockOSThread` call from an init keeps `main` on
the main thread ([runtime.LockOSThread][lock]); `testing`'s generated main runs `TestMain` and `m.Run` on that
goroutine, so no test goroutine can run on m0, destroy it, park it or confine it. `holdMainThread` and its probing go:
nothing is left to wait for. A helper child (the re-executed binary in `TestMain`'s helper modes) runs on m0 too,
which changes nothing for it (it already ran on the main goroutine).

**Proof (gate `gates/SC1.toml`).** A named test probes like the old helper (10000 goroutines that lock their thread,
compare `gettid` with `getpid` and exit locked): none reaches m0. It can fail: built with the init's lock removed
(`go test -overlay`), it fails in each of 5 fresh processes (measured 10 of 10; one process per run, since a probe
that reaches m0 parks it for good). `TestSupervisorRunOnceKeepsCreatingThread` fails if its `runOnce` ever runs on m0,
so it can never pass without testing anything. `holdMainThread` is gone; the whole package passes with `test:ci`'s
flags, three times over with the named test; the corrected comment; lint. Never a higher probe count, a retry or a
skip.

**Alternatives set aside.** More probes or a timer to wake netpoll only move the odds. Running each thread-killing
test in its own child process (the helper modes) would isolate them too, at the price of a process per test and a
second harness; the init lock is the documented mechanism and costs nothing.

[lock]: https://pkg.go.dev/runtime#LockOSThread
