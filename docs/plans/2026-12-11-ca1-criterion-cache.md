# CA1 — reuse a gate criterion on unchanged inputs, queue-proof caps, derived Go packages, worktree commits

Block CA1 (light, tooling; the owner's rule of 2026-12-04, W92; `PROGRESS.md` « CA1 »). Step 1: research and plan,
nothing implemented. Method v2 rule 12 applies: tooling is 168 of 510 commits since 2026-11-11 (33 %, cap 20 %), so
each part is adopted on a measured gain or a recorded failure, in the order of that evidence.

## Prior art (what keys a result, what declares inputs)

- **Bazel** keys a test on its declared inputs, which the sandbox makes complete [1][2]. With
  `--cache_test_results=auto` only passes are reused, failures never are, and the `external` tag disables caching
  [1][3]. A result marked non-cacheable (system error) is ignored [4].
- **Turborepo** keys a task on a global hash (config, lockfile, `globalEnv`, passthrough args) and a task hash
  (package files, or the declared `inputs`). It assumes tasks are deterministic [5].
- **Nx** keys a task on source files, env, runtime inputs (a command's output, e.g. `node --version`) and arguments.
  Test files are excluded from build inputs with `namedInputs` [6][7].
- **Pants** runs tests in a sandbox. Its maintainers avoid caching failures so a flaky one is never stuck [8].
- **Go's test cache** is the traced alternative. The test binary logs every `open`, `stat`, `getenv` and `chdir`
  through `internal/testlog` [9][10]. Opened files are matched on size and mtime, not on content, and a file newer
  than 2 s is not cached. Files outside the module root, and anything a subprocess reads, are not seen [11]. It is a
  good model, but its file key is too weak to stand for a gate's evidence.
- Tracing without root: `strace -f` attributes reads but slows fork-heavy work and clashes with ptrace-based
  sandboxes. eBPF needs root. `LD_PRELOAD` misses static Go binaries. Unprivileged fanotify (≥ 5.13) offers only inode
  marks, no more than inotify. **inotify** cannot attribute a read to a process, so it over-approximates; that fails
  closed. CI3l already uses it to prove its declared inputs complete (`gates/CI3lr.toml`, `reuse`).
- Reverse dependencies: `go list -deps -test -json` gives `Imports`, `TestImports` and `XTestImports`. Its reverse
  closure is Bazel's `rdeps` and Nx's « affected » [12].
- GitHub concurrency: a group that falls back to `github.run_id` is unique per run, so no other run cancels it [13].

## Decisions

**(a) Per-criterion reuse: traced inputs, opt-in at freeze, shadow first.** `gate.py` watches the checkout with
inotify while each criterion runs. It uses Python `ctypes`, so no unpinned host tool is needed. It excludes `.git/`
objects, `node_modules/` and the gate's own `gates/<lot>/`. The criterion's inputs are the repository files it opened
(content SHA-256) and the directories it listed (a hash of their listings). A file added to a read folder is therefore
a miss.

The key covers:
- those inputs;
- implicit inputs: `mise.toml`, `mise.lock`, `go.mod`, `go.sum`, `frontend/pnpm-lock.yaml`, `scripts/heavy.sh`;
- the criterion's frozen TOML entry, so its command text is in the key;
- the runner's hash and `tool_versions()`, plus `pnpm`, `java` and `python3`;
- the `INKWELL_*`, `GO*`, `CGO_*` and `NODE_*` environment;
- for a criterion that opened `.git/HEAD`, the index or refs: `HEAD` and the merge-base.

A gate opts in with a top-level `reuse = "traced"`, written at its freeze. Frozen gates keep today's whole-candidate
digest; changing their meaning after the fact would be retroactive. `--resume` then reuses a record from an earlier
candidate of the same lot when its key matches. The manifest names each reused criterion, with the run and key it
came from.

Set aside:
- declared globs per criterion: the burden falls on every gate, and a too-narrow glob is a silent weakening;
- Go's testlog: mtime-keyed, Go only, blind to subprocesses;
- the verdict caches of CI3b, CI3c and CI3l inside gates: a verdict from a developer run is not the gate's own
  evidence;
- strace, eBPF and fanotify: for the reasons above.

**(b) The cap starts when the slot is held.** `heavy.sh --timeout [-k K] N cmd…` applies `timeout` inside the slot,
after the exclusive load wait, around `capped`. Rule G-1's `CAP` pattern counts `--timeout N` like `timeout N`. Queue
time stays bounded by the gate's `max_minutes`, which gate.py enforces. The `new-gate` skill writes the new form. The
outer `timeout … heavy.sh` stays valid for frozen gates. Set aside: raising caps (it silences the symptom), and pausing
gate.py's clock (gate.py cannot see a nested queue).

**(c) Go packages derived from the diff.** `scripts/gate_pkgs.py [--base main]` prints the union of three sets:
- the packages of the changed `.go` files, and of `testdata/`, embed and `TestEmbedFiles` paths;
- the reverse closure over `Imports`, `TestImports` and `XTestImports`;
- the **guard packages**: those whose tests load other packages' source (they import `golang.org/x/tools/go/packages`,
  `go/parser`, `go/ast` or `go/build`). They are included whenever any `.go` file changes. Today there are six:
  `cmd/inkwell`, `internal/app`, `internal/sidecar`, `internal/transport`, `internal/transport/p2p` and `protocol`.

The nested `protocol` module is handled the same way. Tests in 24 packages read other folders through `"../…"` paths.
For these, a changed non-Go file selects the packages whose last per-package testlog opened it. That log is written
by `go test … -args -test.testlogfile=F`; it is in-process only, but it says which package read the file. Where a
package has no testlog, every package is selected (fail towards running). G-2 stays. A new rule G-3 in gate.py, a regex check like G-2,
refuses a new gate whose suite `go test` (one without `-run`) names packages by hand without `gate_pkgs.py` or
`./...`; a named-test criterion (`-run`) keeps its hand-named package, since the test it names lives there. Set aside:
a hand-kept guard list, which goes stale silently.

**(d1) Pre-push tree-hash pass: not built; measured instead.** The parts of `ci:core` that take time already reuse
content-keyed verdicts: formal (CI3b), the Go test cache (CI3c) and fe:check (CI3l). The 7 failed push attempts of
2026-12-08 → 12-11 were each followed by a changed tree. `qpush.sh` adds the pushed `git write-tree` to its push event.
The key is built only if a repeated green tree shows ≥ 2 h a week.

**(d2) Commit in the worktree.** `hooklib.sh` sets `HOOK_REPO_DIR` from the payload's `cwd` (line 17). The commit's
target is read from `git -C <dir>` or a leading `cd <dir> &&`. When the target cannot be parsed, the Claude hook
defers to `.githooks/pre-commit`. That hook is authoritative and already reads the marker from the right `$GIT_DIR`.
The block is committed on its branch in its worktree, rebased on `main`, then merged `--ff-only` from the main tree.
`port-worktree.sh` and its test are retired, along with the CLAUDE.md « Pièges connus » entry, following the coherence
rule. Set aside: keeping the port, whose 3-way patch lost W80 and W81 in 4e9f833.

**(d3) One candidate branch.** In `ci.yml`:

```yaml
group: ${{ github.workflow }}-${{ github.event_name == 'workflow_dispatch' && github.run_id || github.ref }}
```

Push and PR runs are unchanged. `candidate.sh` dispatches N runs on `candidate/<name>`, and its grep for the old group
is updated.

## Safety rules for reuse (a)

- Only a **pass** is reused. A record is reused only if no record with the same key failed: a flaky result, once seen,
  is never reused. The rule follows Bazel's `auto` and Pants.
- These are never reused: an `exclusive` criterion (native measurement, as today), a criterion that reads the network
  (`github`, `gh-verdict.py`), and any criterion of a gate without `reuse = "traced"`.
- An incomplete trace makes the record non-reusable: `IN_Q_OVERFLOW`, a watch that failed, the watcher dying, or a
  directory created during the run that was read before its watch was added.
- Records stay per lot in `gates/<lot>/resume/`, and are judged when reached, as today. A record expires after 7 days,
  like CI3b.

## Sub-blocks, in order of measured evidence

| Sub-block | Parts | Evidence today | Expected gain | Proof (small gate or tests) |
|---|---|---|---|---|
| **CA1a** | (b), (d3) | 2 false failures from queueing (NC1 netsim, PQ1d2c4c fuzz-reply); 59 heavy jobs waited > 60 s in 3 days | no criterion killed while it queues; no branch fan-out | Python test: slots held by sleepers, `heavy.sh --timeout 2 true` passes after the wait and `--timeout 1 sleep 3` exits 124, both shared and `--exclusive`; G-1 counts `--timeout`; two dispatched runs on one branch both `completed` (`gh run list`) |
| **CA1b** | (c) | the NC1 miss, caught only by the push CI (a failed push costs about 20 to 100 min) | no missed guard or consumer | replaying NC1's diff lists `./internal/transport`; replaying PU1d's lists `protocol/...`; fixture module: rdeps and guard detection; runs in < 2 s |
| **CA1c** | (d2) | W80/W81 lost; one port and its conflicts per block | the port step and its loss class removed | hook tests: payload `cwd` = main with `git -C <wt> commit`, marker present in the worktree's git dir → allowed; absent → denied; unparsable → git hook blocks; end to end in a temporary repository: commit on the branch, `merge --ff-only` |
| **CA1d** | (a) in shadow, then on; (d1) measurement | ≈ 13 min a week (below) | adopt at ≥ 2 h a week projected | fixture gate in a temporary copy: each input class mutated (content, a new file in a read folder, tool version, env, command text) → rerun; earlier fail, overflow, exclusive → rerun. Then one real gate: run, change one test file, `--resume` → only the criteria that read it rerun |

CA1d first ships **shadow mode**: every record carries its trace and key, and `--resume` prints « would reuse X
(N min) » into the manifest and the TM1 metrics, but reuses nothing. Reuse is switched on once the shadow data from
real block gates over 14 days shows ≥ 2 h a week, or the owner's rule is read as already granting it (see « Owner »).

## Measurements (2026-12-11, cheap, from existing records)

- **Resume reruns** (only final manifests are kept; each run overwrites `gates/<lot>.json`):
  - ED1t, 2026-12-04: 12 criteria rerun on « candidate digest changed » or exclusive, 30.1 min; 8 reused.
  - NI2bw, 2026-12-09: all 9 rerun, 22.0 min (tla 10.3 min, netsim 10.1 min).
  - E2E3g, 2026-12-03: 8 rerun, 11.3 min.
  - TM1, 2026-12-08: 0.4 min.
  - If the late fix touched Go only, traced reuse would have saved formal, alloy and vitest on ED1t (≈ 7 min) and
    tla and ts-named on NI2bw (≈ 10.7 min): about 13 min a week. The « 1 h 30 per late fix » of 2026-12-04 cannot be
    rebuilt from the kept files. This is why shadow mode comes first.
- **Queueing** (TM1 `heavy` events, 2026-12-08 → 12-11): 4,853 jobs, 59 of which waited > 60 s, 232 min of waiting in
  all; the longest exclusive wait was 40 s. While this plan was written, a `timeout 300 heavy.sh go test` probe queued
  for minutes behind another tree's `fe:check` and netsim. That is (b), live.
- **Pushes** (TM1 `push` events): 19 attempts in 3 days, 476 min in all, 7 of them failed, and no identical tree was
  pushed twice.
- **Reverse dependencies:** `go list -deps -test -json ./...` takes 0.32 s and 51 MB. The reverse closure of
  `internal/transport/p2p` is {p2p, app, cmd/inkwell, cmd/inkwell-relay}. It **misses `internal/transport`**, which
  only the guard rule adds. A testlog probe (`heavy.sh go test ./internal/i18n -args -test.testlogfile`, exit 0)
  logged 73 opens. They include `frontend/src/i18n/{en,fr}.json` and its testdata: a non-Go input that no import
  graph shows.
- **inotify:** 418 directories to watch outside the exclusions, `max_user_watches` = 276,476. A recursive watch was
  set and caught a `git status` (782 opens). CA1d measures its setup time.

## Owner

No closed-list decision. CA1d relaxes « acceptance on the exact tree » (2026-11-12) to « on byte-identical traced
inputs ». This is the owner's own rule of 2026-12-04, so CA1d only reports it for information when reuse is switched
on.

## Sources

[1] https://bazel.build/reference/test-encyclopedia ·
[2] https://bazel.virtuslab.com/book/1~2~1/ ·
[3] https://kchodorow.com/2015/09/17/debugging-flaky-tests-with-bazel/ ·
[4] https://github.com/bazelbuild/bazel/commit/f5cf8b076bc913dbe021104d5f6837fb4a6cd8b3 ·
[5] https://turborepo.dev/docs/crafting-your-repository/caching ·
[6] https://nx.dev/docs/guides/tasks--caching/configure-inputs ·
[7] https://nx.dev/docs/reference/inputs ·
[8] https://chat.pantsbuild.org/t/9824775/i-think-there-is-an-argument-for-not-caching-failed-integrat ·
[9] https://pkg.go.dev/cmd/go#hdr-Test_packages ·
[10] https://pkg.go.dev/internal/testlog ·
[11] https://go.googlesource.com/go/+/master/src/cmd/go/internal/test/test.go (`hashOpen`, `modTimeCutoff`) ·
[12] https://pkg.go.dev/cmd/go#hdr-List_packages_or_modules ·
[13] https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-workflow-concurrency
