# CT1 — S-6 observed while the threads are held, never sampled (2026-12-22)

Block line (PROGRESS.md, landed with SF1):

> **CT1** (standard, test ; né le 2026-12-22 de l'exécution candidate 51133940587 de DC1, juste après SF1) :
> `TestCloneThreeFallback/tinymist` (contrat S-6, `docs/plans/2026-11-14-sb2-sandbox-tiers.md`) a vu `threads=1` ;
> diagnostic Codex (worktree `inkwell-CT1`, `.task/ct1-root-cause.md`) : défaut du test, pas du bac à sable —
> l'observateur échantillonne `/proc/<pid>` toutes les 1 ms sans point de synchronisation et la marche finit dès la
> réponse à `initialize` ; 20/20 vert au repos, 16/20 rouge sur un seul CPU (`threads=0`, aucun échantillon). Classe de
> TB1 : remplacer l'échantillonnage par une observation tenue (lecture synchrone pendant que le processus est vivant, ou
> une preuve de `clone` qui ne dépend pas de la taille du pool de tinymist), puis une porte rouge pour la bonne raison
> sur un CPU.

Tier: standard (a contract test of the sandbox; no product code changes). Gate: `gates/CT1.toml`. Frozen test D:
`internal/sidecar/clone_contract_linux_test.go`, with `internal/sidecar/ct1.mutants.toml` and the S-6 row of
`docs/plans/2026-11-14-sb2-sandbox-tiers.md`.

## 1. Defect

DC1's candidate run 51133940587 (a diff that does not touch the sandbox) failed
`TestCloneThreeFallback/tinymist` with `S-6 clone3: tinymist threads=1 results equal=true`; typst passed with
`threads=5`. The raw probe had answered `clone3: ENOSYS` and the sandboxed initialize answer equalled the unconfined
one: the contract held, its observation did not.

Measured here (Fedora 45, glibc 2.44, 20 CPUs), the pre-CT1 test, `-count=20`:

| Affinity | tinymist red | tinymist counts | typst |
|---|---|---|---|
| all CPUs (Codex, `.task/ct1-root-cause.md`) | 0 / 20 | 43–44 | green |
| `taskset -c 0`, series 1 | 19 / 20 | 0 (red), 6 (green) | 20 / 20 green, 2 |
| `taskset -c 0`, series 2 | 16 / 20 | 0, 6 | 20 / 20 green, 2 |
| `taskset -c 0`, series 3 | 13 / 20 | 0, 6 | 20 / 20 green, 2 |

`threads=0` means no sample passed the `/proc/<pid>/exe == binary` filter, not a process with no thread.

## 2. Root cause (proved by the code and the series above)

The observer is a goroutine started from the `afterReport` seam that ticks every millisecond and keeps the maximum of
`Threads:` among the samples it happens to take. Nothing makes it take one while tinymist's threads exist:
`cloneLSPInitialize` reads the initialize answer, writes `initialized`, `shutdown` and `exit` at once, waits for the
process to end and returns, and only then is the observer stopped. The window is the life of the process (≈ 90 ms
here), and on one CPU the test goroutine, tinymist and the sampler share that CPU: the sampler mostly runs before the
exec (no sample) or after the exit, and the CI's `threads=1` is a sample taken right after the exec, before tinymist
spawned anything. The assertion is a race between a wall-clock poll and a process lifetime: rule 3 of TB1 (« real time
is never a synchronization », `docs/plans/2026-12-22-tb1-clock-bounds.md`) and its ledger entry
`internal/sidecar/clone_contract_linux_test.go ticker time.Millisecond`, class `misuse`, slice TB1e.

The typst half has the same shape; it stayed green here only because a 3 000-paragraph compile lives long enough.

## 3. What S-6 must prove, and the options

S-6 (SB2 plan, D4): under F's filter `clone3` answers ENOSYS, so glibc falls back to `clone`, and a real sidecar still
creates threads and produces the unconfined result. Its mutant MS14 (ENOSYS → EPERM) must fail it.

Facts the design rests on:

- **glibc 2.34 and later** create every thread through `__clone_internal`, which calls `clone3` first and falls back to
  `clone` only when `clone3` fails with ENOSYS; any other error is final, so `pthread_create` fails (the reason Docker,
  Mozilla and systemd return ENOSYS, not EPERM; sources 1–4). Before 2.34, glibc never calls `clone3`, so the fallback
  is not exercised at all.
- **musl never calls `clone3`**: `__clone` loads syscall 56 (`clone`) on x86_64 (source 5). typst is static musl (SB2
  plan, Q12), so its threads say nothing about the fallback. Measured: under MS14 the typst subtest still passes
  (§ 6, mutants).
- **tinymist 0.15.10** (`internal/sidecar/manifest.json`), `tinymist lsp` → `lsp_main` → `with_stdio_transport` →
  `io_transport`, which spawns a writer thread and a reader thread with `std::thread::spawn` (glibc `pthread_create`)
  before serving (source 6). The writer runs until every sender of its channel is dropped (end of the server loop); the
  reader until stdin ends, an I/O error, or the `exit` notification. Once the initialize answer has reached the test, the
  writer has written it and the reader has read the request; while the test writes nothing more and keeps stdin open,
  both are alive: `Threads:` ≥ 3 (main, reader, writer), whatever the Tokio and Rayon pool sizes.
- `/proc/<pid>/status` `Threads:` is the number of tasks in the thread group at the time of the read (source 7).

Options weighed:

| Option | Proves | Depends on | Verdict |
|---|---|---|---|
| (a) hold tinymist at its initialize answer, read `/proc/<pid>` synchronously before writing anything else | a real glibc sidecar creates threads under F | tinymist's stdio transport running on its own threads (read in its pinned source; not on pool sizes, not on scheduling) | **kept** for the real-sidecar claim |
| (b) a C fixture making N threads with glibc `pthread_create` under tinymist's exact filter, holding them on a barrier while it counts them | glibc's fallback works under the filter, exactly N + 1 tasks | glibc ≥ 2.34 (asserted) and nothing else | **kept** as the fallback proof |
| (c) audit the `clone`/`clone3` calls (ptrace, `SECCOMP_RET_TRACE`, `SECCOMP_RET_USER_NOTIF`) | that `clone3` was tried, then `clone` | a tracer in the launch path, which changes the filter under test (a second filter or a trace action); `strace` is absent here and ptrace is governed by Yama | rejected: it tests a different filter, and (b) with MS14 already shows the attempt (EPERM makes `pthread_create` fail) |
| keep sampling, longer window or slower tick | nothing new | scheduling | rejected (TB1 rule 3) |

(a) alone would still rest on one tinymist property; (b) alone would prove the mechanism without the real sidecar. Both
are deterministic, so S-6 keeps both: the mechanism by (b), the real sidecar by (a), and MS14 must fail each.

## 4. The revised S-6 (frozen test D)

`TestCloneThreeFallback` has four subtests; every count is read while the counted threads are held:

- **CT1-1 `raw`** — unchanged: a raw `clone3` from a confined helper answers ENOSYS.
- **CT1-2 `glibc`** — the host's glibc is 2.34 or later (otherwise the fallback is not exercised: the test fails, it does
  not skip); the probe fixture `threads`, launched with tinymist's descriptor in tier F (`run` with
  `launchPlan{prog: tinymist, tier: tierF}`, the path `runProbe` uses), creates `cloneThreads` (4) threads with
  `pthread_create`, waits on a barrier of N + 1 until all run, reads `/proc/self/status`, prints `threads=<count>`,
  releases them on the same barrier and joins them. The subtest requires exit 0 and stdout exactly `threads=5\n`. On a
  `pthread_create` error the fixture prints `pthread_create: <strerror>` and exits 3.
- **CT1-3 `tinymist`** — `cloneLSPInitialize` takes a `hold` function, called once the initialize answer is validated and
  before `initialized`, `shutdown` and `exit` are written. For the sandboxed run it receives the PID published by the
  `afterReport` seam through a channel (no shared variable) and reads `/proc/<pid>/exe`, `Threads:` and the mapped
  `libc.so` once. The subtest requires the exe to be the pinned binary, more than one thread, a mapped libc and the
  unconfined initialize result.
- **CT1-4 `typst`** — the compile under F gives the byte-identical PDF of the unconfined run. Its thread count is no
  longer asserted: no point of `typst compile` holds its threads without depending on Typst's internal scheduling, and
  musl's threads never reach `clone3`, so the count proved nothing about S-6. The subtest still carries the proof that
  a musl sidecar creates its threads under F (a raw `clone` with `CLONE_THREAD` and none of the forbidden flags): not
  through a count but through MC1, which refuses that `clone` and must fail it (§ 5).

The S-6 row of the SB2 plan is revised accordingly, with the second mutant (§ 5).

## 5. Mutants (`internal/sidecar/ct1.mutants.toml`)

- **MS14** (the SB2 plan's own): `clone3` answers EPERM. glibc does not fall back: the fixture prints
  `pthread_create: Operation not permitted`; tinymist cannot start its threads and never answers (30 s liveness bound);
  the raw helper dies too (the test binary is cgo-linked, so its own runtime threads go through `pthread_create`).
  typst passes: musl never calls `clone3`. The gate requires raw, glibc and tinymist to fail; raw is the direct witness
  of the errno itself.
- **MC1**: the fallback itself refused (F denies `clone` with `CLONE_THREAD`, `clone3` still ENOSYS): glibc, tinymist,
  typst and raw all fail, and the gate requires all four. It shows that CT1-2 and CT1-3 depend on the fallback
  succeeding, not only on `clone3`'s errno, and it is typst's proof of threads under F since its count is withdrawn.

`scripts/go_mutants.py` builds its `-run` pattern from top-level names (`^(A|B)$`), and Go only splits a `-run` pattern
into levels at a `/` outside parentheses, so it cannot name subtests; the gate's criterion reuses its `check` and
`parse_events` and reads the subtests' own events.

## 6. Gate (`gates/CT1.toml`) and its red results

Every command was run verbatim from the toml (tomllib, `bash -c`) three times on 2026-12-22, on main 81df2ab5 plus this
freeze; results and durations in « Freeze runs » below. Caps are at least 1.5 × the longest of the three.
`one-cpu` and `defect` pin the test to one CPU with `taskset -c 0`; CLAUDE.md's « pas de `taskset` sur les cœurs P et E »
governs measurements, and none applies here: the affinity reproduces the CI's scarce-CPU scheduling, the condition
under which the defect appeared, and no criterion times anything (each asserts outcomes only).

| Criterion | Expect | On the base (main + freeze) |
|---|---|---|
| `one-cpu` | red | `unknown probe fixture "threads"` (CT1-2); CT1-1, CT1-3 and CT1-4 green 20 / 20 |
| `all-cpus` | red | same reason |
| `defect` | pass | the pre-CT1 file through an overlay reproduces `threads=[01] results equal=true`; the criterion prints its hit count out of 20, so a near miss shows |
| `clock-lint` | pass | guard: the ticker site and its ledger entry left together |
| `mutants` | red | the control run fails (CT1-2) |
| `pkg-tests` | red | `internal/sidecar` fails on CT1-2 |
| `inventory`, `github`, `simplify-report` | after the candidate | — |

Passability was shown before freezing: with the implementation sketched in a build overlay (the `threads` fixture of
§ 4 in `probe_fixtures_test.go`), `one-cpu` passed 20 / 20 for every subtest, MS14 was killed by `raw`, `glibc` and
`tinymist` (typst passes it), and MC1 by all four subtests (§ 5).

### Freeze runs

Runs on 2026-12-22, main 81df2ab5 plus this freeze, Fedora 45, 20 CPUs, with another worker's heavy jobs sharing the
machine (so the durations are upper bounds). Red results are on the base; green durations come from the sketch
overlay of § 7 (the same commands with the `threads` fixture added through `go test -overlay`).

| Criterion | Base result (3 runs, then once more after the last edit) | Base durations (s) | Green durations (s) | Cap (s) |
|---|---|---|---|---|
| `one-cpu` | red, `unknown probe fixture "threads"` matched 4 / 4; tinymist 20 / 20 held (`threads=6`) | 6.0, 5.9, 5.9, 6.1 | 6.9, 7.0, 7.0 | 120 |
| `all-cpus` | red, same reason 4 / 4 | 5.6, 5.5, 5.7, 5.7 | 6.8, 9.2, 6.9 | 120 |
| `defect` | pass 4 / 4 (`tinymist threads=0 results equal=true`) | 6.0, 5.9, 6.0, 6.2 | (same command) | 120 |
| `clock-lint` | pass 4 / 4, `0 problem(s)` | 6.2, 6.0, 6.3, 5.8 | (same command) | 60 |
| `mutants` | red 4 / 4, `CT1 mutants: control run {… 'glibc': 'fail' …}` | 0.7–11.0 | 62.1, 61.9, 61.9 (MS14 killed by raw, glibc, tinymist; MC1 by all four; typst passes MS14) | 150 |
| `pkg-tests` | red 4 / 4 (exit 123): only `internal/sidecar` fails, on CT1-2; the 9 other derived packages pass | 168.1, 140.5, 128.2, 123.3 | not measured green: the same packages, plus one fixture build | 300 |

Sum of caps 1 140 s = `max_minutes` 19 (G-1). `gate.py` G-1 to G-4 on this tree: `deadline_problem None`,
`spec_tests_problem None`, `gate_pkgs_problem None`, `candidate_problem None`. `scripts/gate_pkgs.py --module .` (after
`--record-testlogs`) derives `.`, `./cmd/inkwell`, `./cmd/sidecar-fetch`, `./internal/app`, `./internal/language`,
`./internal/sidecar`, `./internal/sidecar/fetch`, `./internal/transport`, `./internal/transport/p2p`,
`./internal/typst`.

## 7. Implementation (step 2)

1. `internal/sidecar/probe_fixtures_test.go`: the `threads` fixture (C, `cc -pthread`), and its name in
   `buildProbeFixtures` so L1's prebuilt fixture directory has it (otherwise CT1-2 fails under L1 with a missing file).
2. Nothing else: the frozen D already holds the observation, and the ledger entry left with the ticker.

## 8. Residual and open questions

- CT1-3 rests on one property of tinymist read in its pinned source (the stdio transport's two threads). A tinymist
  bump re-reads `crates/sync-lsp/src/transport.rs`; if the transport ever became single-threaded, CT1-3 would fail
  loudly (`threads=1`), not flake, and CT1-2 would still prove the mechanism. [CT1]
- CT1-2 fails, instead of skipping, on a host with glibc older than 2.34 or a non-glibc host (`getconf
  GNU_LIBC_VERSION` fails on musl): a skip would let the proof vanish silently; the packages target glibc (deb, rpm)
  and every supported CI image has glibc 2.39 or later. [CT1]
- The typst thread assertion is withdrawn (§ 4). It is a test-contract change, not a product guarantee: typst's
  threads under F are proved by MC1 failing it (§ 5); only a clone3 proof for typst is out of scope, because musl
  never calls clone3. [CT1]

## Sources

1. glibc, « linux: Add clone3 support » discussion and fallback rule (2.34): libc-alpha, « RFC: Disable clone3 for glibc
   2.34 », https://inbox.sourceware.org/libc-alpha/20210729113829.GD14854@arm.com/T
2. glibc BZ 28287, « fix create thread failed in unprivileged process » (any errno other than ENOSYS is fatal),
   https://sourceware.org/pipermail/libc-alpha/2021-August/130590.html
3. moby/moby PR 42836 (seccomp: return ENOSYS for clone3), https://github.com/moby/moby/pull/42836
4. Mozilla bug 1715254 (sandbox policy returns ENOSYS for clone3 so glibc uses clone),
   https://bugzilla.mozilla.org/show_bug.cgi?id=1715254
5. musl, `src/thread/x86_64/clone.s` (syscall 56), https://git.musl-libc.org/cgit/musl/tree/src/thread/x86_64/clone.s
6. tinymist v0.15.10, `crates/sync-lsp/src/transport.rs` (`io_transport`) and `crates/tinymist-cli/src/cmd/lsp.rs`,
   https://github.com/Myriad-Dreamin/tinymist/blob/v0.15.10/crates/sync-lsp/src/transport.rs
7. proc_pid_status(5), `Threads:`, https://man7.org/linux/man-pages/man5/proc_pid_status.5.html
8. POSIX `pthread_barrier_wait`, https://pubs.opengroup.org/onlinepubs/9799919799/functions/pthread_barrier_wait.html
9. Go `testing` flags, `-run` split into levels at unbracketed slashes, https://pkg.go.dev/cmd/go#hdr-Testing_flags
