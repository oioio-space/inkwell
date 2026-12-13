# PC1f — TestRestartBarrier waits for events, not for a wall clock

Standard tier: a test harness change only. No product code changes. Block filed on 2026-12-13 (candidate run
49132733332 of FM1a4).

## 1. Symptom

`TestRestartBarrier` (`cmd/inkwell/restart_linux_test.go`) failed once in CI's `ci` job, attempt 1, while the
whole Go suite ran. The child printed:
- 16:36:47 « bundled fonts extracted »;
- 16:37:14 « typst: offline », 27 s later;
- « language service did not answer », census `[0 4 22]`, with no tinymist child.

The parent killed the child at 90 s. The job passed on rerun, and the test passes locally in 0.4 s.

## 2. Proof of the cause (2026-12-14)

**What runs.** `language.Service.Serve` first builds a Typst engine (`typst.New`). That runs:
- the cache checks;
- `sidecar.NetworkIsolation`, which hashes the typst binary (SHA-256) and launches `typst --version` through the
  sandbox to learn the confinement tier;
- then the tinymist hash and its launch.

None of these steps waits on a timer when it succeeds. All are CPU and I/O work, cached per process, and the child
is a fresh process each time. The test's 30 s `time.After` starts before `Serve` does any of this
(`barrierChild`). The parent's 90 s deadline covers the whole run.

**Reproduction.** The test binary was run under a cgroup CPU quota (`systemd-run --user --scope -p
CPUQuota=…`), with an empty `XDG_CACHE_HOME`, as on a fresh CI runner:

| CPU quota | probe (fonts → « offline ») | result |
|---|---|---|
| none, warm cache | < 1 s | pass, 0.5 s |
| 100 %, cold cache | < 1 s | pass, 1.1 s |
| 25 %, cold cache | 2 s | pass, 3.4 s |
| 5 %, cold cache | 7 s | pass, 17.5 s |
| 2 %, cold cache | 20 s | **fail**: « language service did not answer », census `[0 4 21]`, CI's signature |

**Cause.** The 30 s and 90 s bounds are wall-clock limits placed around CPU-bound start-up work. On a starved
machine the work outlasts them, although the service would answer. At 5 % it always did. The application does not
hang: no step waits on anything but CPU. This is a real-time test failing under load (rule 16 of the method v2). It
must not be fixed by raising either bound.

## 3. Fix

The test keeps every assertion about rule N-14 and stops timing start-up:
- **Child.** It waits for the service's first answer with no clock of its own. If the service never answers, the
  child stays blocked until the parent's deadline ends it. The parent then fails on the census and prints the
  output, as now.
- **Parent.** It bounds the child by the test binary's own deadline (`t.Deadline()`, set by `go test -timeout`,
  8 min in `test:ci`) minus a 10 s margin to report, instead of a fixed 90 s. Without a deadline, it uses
  `t.Context()`. `TestFirstLaunchJoinRestarts`, in the same file, bounds a full launch with the same fixed 90 s and
  shares the class of defect. It uses the same helper, `childContext`.

The only remaining limit guards against a hang; it no longer measures speed. Start-up speed is measured where it
belongs, in the native perf gates and their budgets.

**Prior art.** Go's `testing` package exposes `T.Deadline` for exactly this: deriving a child process's timeout
from the test binary's `-timeout` (https://pkg.go.dev/testing#T.Deadline). The Go project's own
`internal/testenv.CommandContext` does the same, setting the command's deadline from `t.Deadline()` with a grace
period (https://cs.opensource.google/go/go/+/master:src/internal/testenv/exec.go). That function is retained as the
model.

**Set aside:**
- raising 30 s or 90 s: forbidden, and it would only move the threshold;
- warming the caches before the window: start-up would still be timed, and a slower runner fails again;
- a fake clock: the work is CPU, not timers, so there is nothing to fake.

**Product observation (not this block).** The probe's per-launch bound (`probeTimeout`, 5 s) turns a very slow
probe into « inconclusive », and Typst then refuses to start. It was not reached at 2 %: the probe was slow but
each launch stayed under its bound. It is not changed here.

## 4. Acceptance (`gates/PC1f.toml`, frozen before the code)

- **starved:** the test binary, cold cache, `CPUQuota=2%`, passes `TestRestartBarrier` twice. It is red today, as
  in §2.
- **Stability:** with the fix, 4 runs out of 4 passed at 2 % (49, 50, 51 and 53 s). The probe never ended
  inconclusive. A starved failure names an inconclusive probe if one occurs.
- **Closed stream:** the child stops waiting when the service closes its stream without answering. It does not
  wait for the deadline (Gemini, round 1).
- **normal:** three ordinary runs pass, and the N-14 assertions are unchanged.
- **mutant:** the child's fixed 30 s wait is put back; the starved run must fail with « did not answer ».
- lint, pregate, inventory, simplify report.
