# FR1c — the rehearsal's base tree is prepared like a worktree (2026-12-22)

Block FR1c (standard, tooling). Gate: `gates/FR1c.toml`; measurements before the freeze: `gates/FR1c/FREEZE.md`.
Parent: FR1 (`docs/plans/2026-12-21-fr1-freeze-rehearsal.md`, § 4.5.2, the base half). Sibling: FR1b
(`docs/plans/2026-12-22-fr1b-rehearsal-test-clock.md`, the rehearsal tests on a virtual clock; committed on branch
FR1b, freeze 6d5fc30e, implementation 7a9ca760, to land on `main` first), § 7 says how the two combine.

Revision 1 (2026-12-22, after the blind reviews of Opus and Codex, both « REVISE, minor »): § 7 described FR1b before
it touched `scripts/gate.py` and claimed a conflict-free `PROGRESS.md`, now corrected and the criteria replayed on FR1b's
tip plus FR1c (`gates/FR1c/FREEZE.md`); FR1c-1 sees every step of the preparation script, with the exclusions declared
in the test (§ 3, § 4); MB1 fails in three packages, not two (§ 1); FR1-10 does not run the real pnpm step (§ 4); the
network behaviour of the sidecar step rests on the fetch package's own tests (§ 3).

## 1. Defect

`python3 scripts/gate.py --rehearse MB1` (worktree `inkwell-MB1`, 2026-12-22) reported « tests: expected pass, exit
123 on the base ». MB1's `tests` criterion is rule G-3's own form:

    python3 scripts/gate_pkgs.py --module . | xargs -r scripts/heavy.sh --timeout 900 go test -count=1 -short -timeout=8m

Its base log (`<git common dir>/inkwell-rehearse/MB1/b36fdddb….log`) fails in three packages and passes everywhere else:

- `internal/sidecar`: `TestEmbeddedSidecarsRun`, `TestCloneThreeFallback`, `TestSupervisedTinymistLSP`… —
  `embedded_test.go:33: typst is not embedded in this build (open typst.gz: file does not exist): run mise run
  sidecar:fetch`;
- `internal/app`: `TestPreviewCompilesTheProject`, `TestPreviewExport`, `TestExportPDFIsDurable` — `sidecar: binary
  not embedded: typst.gz is not in this build`;
- `internal/typst`: `TestDeckOfTouyingFixture`, `TestCompileFixtureOffline`, `TestCompileHostile`… — the same
  « typst.gz is not in this build ».

The witness half (the `inkwell-MB1` worktree) passes the same command. MB1 changes none of the three packages' code: the
difference is the tree.

Replayed on this block's base (gates/FR1c.toml, criterion `replay`, 2026-12-22): a base tree of `main` (508f2a32) built
by `gate.build_base_tree()` gives the same `go test` failure, and Vitest does not even start in it:
`Error: Event bindings module not found at import specifier './bindings/github.com/wailsapp/wails/v3/internal/eventcreate'`
(plugin `wails-typed-events` of `@wailsio/runtime`, at `buildStart`): with `frontend/bindings` absent, **every** Vitest
command fails in the base tree, whatever file it names.

## 2. Root cause

Every gate runs in a worktree that `scripts/worktree-prepare.sh` prepared (block ORC1; shared by `scripts/worktree.sh`
and Orca's `scripts.setup` in `orca.yaml`, « so a worktree made by either has the same state »). Its last line makes
the git-ignored build inputs of the tree:

    (cd "$path" && mise run sidecar:fetch && mise install && mise run fe:install && mise run fe:bindings)

The base half of the rehearsal runs on a scratch checkout of B + D built by `build_base_tree()` (`git clone --shared`,
`read-tree`, `git archive`): `git archive` writes only tracked files ([git-archive](https://git-scm.com/docs/git-archive)),
so every git-ignored input is missing unless the tool makes it. FR1 makes it from a **hand-kept subset** of that line:
`REHEARSE_INPUTS = ("mise.local.toml",)` (copied) and `REHEARSE_SETUP` (the offline pnpm install, FR1's form of
`fe:install`). `sidecar:fetch` and `fe:bindings` are not in it. FR1's plan (§ 4.5.2) states the assumption that let
them out:

> the sidecars: the criteria's own `sidecar:fetch` rebuilds them from the user download cache; generated outputs
> (`frontend/bindings`, `frontend/dist`, `bin/`) are rebuilt by the criteria that need them, as on a clean candidate; a
> criterion that reads an output it does not build is a gate defect the base half reports.

The assumption is false for this project, on three counts, each checked in the tree:

1. A gate never runs on a clean candidate: `mise run gate -- <lot>` runs in the block worktree; the clean candidate is
   GitHub's run (G-4), where every test task depends on `sidecar:fetch` (`mise.toml`: `test`, `test:ci`, `fe:bindings`,
   `fe:check` …) and the sidecars are restored by `actions/cache` keyed on `hashFiles('internal/sidecar/manifest.json')`
   (`.github/workflows/ci.yml`, both container jobs).
2. Rule G-3 (block CA1b, `scripts/gate.py` and the skill `new-gate`) **prescribes** the raw form `gate_pkgs.py … |
   xargs -r scripts/heavy.sh … go test`, which runs no mise task; 8 gates use it. The Go tests that need the sidecars
   say they rely on the prepared tree: « They need `mise run sidecar:fetch` (the mise test tasks run it first) »
   (`internal/sidecar/embedded_test.go`). `//go:embed all:bin/linux_amd64` still compiles with only `.gitkeep` there (a
   pattern must match a file or a non-empty directory, [embed](https://pkg.go.dev/embed)), so the absence shows at test
   time, not at build time.
3. 115 gates run `pnpm … exec vitest` directly, which cannot start without `frontend/bindings` (§ 1).

So the base half judged a G-3-compliant criterion on a tree no gate ever runs in. The fault is the tool's (FR1), not
MB1's: the base tree's preparation is a second, drifted copy of `worktree-prepare.sh`. This is the hermeticity rule
applied to the rehearsal: a test's result must rest on declared inputs only, the same in every place it runs
([Bazel test encyclopedia](https://bazel.build/reference/test-encyclopedia),
[hermeticity](https://bazel.build/basics/hermeticity)); here the declared environment of a gate is « a prepared
worktree », and the base tree did not provide it.

## 3. Decision

`REHEARSE_SETUP` runs, in the base tree, **every task `scripts/worktree-prepare.sh` runs**, by the same command:

| worktree-prepare.sh | base tree (REHEARSE_SETUP) | why |
|---|---|---|
| `mise run sidecar:fetch` | `mise run sidecar:fetch` (trigger `internal/sidecar/manifest.json`) | new: the pinned `<name>.gz` for this platform, built from the user download cache and verified against **the base tree's own** manifest by `cmd/sidecar-fetch` |
| `mise run fe:install` | `mise x -- pnpm install --frozen-lockfile --offline` (unchanged) | FR1 review 3, finding 3: never a download past fe:install's age gate |
| `mise run fe:bindings` | `mise run fe:bindings` (trigger `cmd/inkwell/main.go`) | new: `frontend/bindings`, generated from the base tree's Go code |
| `mise install` | — | per-user tools, not a tree input (the witness already has them; the tool versions are in the reuse key) |
| `mise trust`, `mise.local.toml` link | `MISE_TRUSTED_CONFIG_PATHS`, `REHEARSE_INPUTS` copy (unchanged) | FR1 review 2, finding 1: nothing linked |

A test (FR1c-1) reads `worktree-prepare.sh` and sees every step: each command of its build-input chain
(`(cd "$path" && … )`) and each tool it calls outside the chain (`mise`, `ln`, `pnpm`, `go`, `wails3`, `npm`, `make`,
`curl`… ; shell builtins, `echo` and the `git -C` checks make no tree input). The set-up commands must **equal** the
chain's commands, each taken as is unless the test's tables declare it replaced (`mise run fe:install` by the offline
install) or excluded with its reason (`mise install`); a tool call outside the chain must be declared with what the base
tree does instead (`mise trust`, `ln -s`, the two last rows above); a declared step that left the script is a finding
too. So the two lists can no longer drift silently, whatever the new step is (the test proves it on synthetic scripts). Nothing new is copied from the
worktree; the sidecar bytes are made in the base tree by the project's one verifier (`internal/sidecar/fetch`: archive
SHA-256 and size, then member SHA-256 and size, nothing published on a mismatch; ADR 0024), from the same download
cache every worktree and CI use. What happens on a cache miss (a pinned download over https from allow-listed
hosts, redirects re-checked) and with damaged or hostile bytes is proven by the fetch package's own tests
(`internal/sidecar/fetch/fetch_test.go`: SIDE-12 to SIDE-15, « a damaged download cache entry is fetched again »,
`TestFetchRejectsHostileDownloads`); FR1c's tests prove the cache path and the pin check in a base tree, not a
download. Cost per base tree, measured on 2026-12-22 in a fresh clone: `sidecar:fetch` 13.6 s
(gzip -9 of the 133 MB of binaries from the cache, after the first compile of `cmd/sidecar-fetch`), `fe:bindings` 2.3 s
and 2.9 s; FR1 measured the tree at 1.0 s and the install at 0.5 s.

### Rejected

- **Copy the worktree's `internal/sidecar/bin/<os>_<arch>/*.gz` into the base tree, verified in Python against the
  manifest** (the brief's first example). A second implementation of the pin check beside `internal/sidecar/fetch`; the
  worktree's archives are those of the witness's manifest, so a block whose B or D pins differ from its worktree (a
  pin bump) would get a set-up failure instead of the right archives; it reads git-ignored bytes from the worktree into
  the base half, which FR1 limited to `mise.local.toml`; and it leaves `frontend/bindings` out, the same defect.
- **Link them** (FR1's third draft): refused by FR1 review 2, finding 1 (the base half would rewrite the worktree).
- **Call `scripts/worktree-prepare.sh` on the base tree**: it links `mise.local.toml` (FR1: nothing linked), installs
  the frontend online (FR1 review 3: offline only) and runs `mise install` (installs tools during a rehearsal). The
  equality test keeps the single source without inheriting those three.
- **Make each gate criterion call `sidecar:fetch` and `fe:bindings`** (the « gate defect » reading of FR1 § 4.5.2):
  contradicts rule G-3's prescribed form and the existing gates of § 2 (8 in G-3's form, 115 with a raw Vitest
  command), and models a tree no gate runs in.
- **Forbid any download in the sidecar step** (as `--offline` does for pnpm): the sidecars have no age gate to
  bypass, every byte is pinned by SHA-256 in a reviewed manifest, and a cache miss (B's pins never fetched on this
  machine) is the same pinned download a new worktree or CI makes; it is logged in `base-tree.log`
  (« downloaded and verified »). Kept as written.

## 4. Specification (executable)

`scripts/gate_rehearse_prepare_test.py` (run by `test:py`), each test's docstring starting with its id:

- **FR1c-1** every step of `scripts/worktree-prepare.sh` (each command of its one build-input chain, each tool call
  outside it) is a `REHEARSE_SETUP` command by the same text, or is declared in the test (replaced, excluded, or
  answered otherwise, each with its reason); nothing else is a set-up step; every declared step is still in the
  script; every step's trigger is in HEAD's tree (`git cat-file -e HEAD:<trigger>`) and its directory exists; and the
  comparison reports a new chain step, a new tool call outside the chain, a declared step gone, no chain and two
  chains (synthetic scripts).
- **FR1c-2** a base tree of HEAD built by `build_base_tree()` has no set-up problem, holds in
  `internal/sidecar/bin/<host>/` exactly `.gitkeep` and one `<name>.gz` per sidecar of its own manifest, each gunzipping
  to the pinned size and SHA-256, and generated `frontend/bindings/**/*.ts`.
- **FR1c-3** a freeze delta that changes the host's typst `sha256` pin (the cached release no longer matches it) gives
  the set-up problem « base tree set-up failed: mise run sidecar:fetch (in .) », the fetch log « does not match its
  pinned SHA-256 », and no `typst.gz`: the base tree gets the bytes its own pins name, or nothing.

The tests build real base trees under `${XDG_CACHE_HOME:-~/.cache}/inkwell/rehearse-tests` (on disk, outside every
repository, removed after) and leave FR1's pnpm step out (it needs the pnpm store, not an input of these rules; FR1-10 covers the set-up
loop with a stand-in command, and the real offline install runs in this gate's `replay` criterion). FR1c-3 writes one
blob and the B + D commit into the repository's object store, as `--rehearse` itself does (`staged_commit`); nothing
references them.

Mutants (`scripts/gate_rehearse_prepare.mutants.toml`, criterion `mutants`): `sidecar-step-dropped`,
`bindings-step-dropped`, `sidecar-trigger-absent` (FR1c-1), `setup-skipped` (FR1c-2), `setup-failure-ignored`
(FR1c-3), each killed by a FAIL of its named test after a green control run.

Criterion `replay`: the defect end to end, a base tree of HEAD with every set-up step (FR1's pnpm install included),
then in it `go test -run '^TestEmbeddedSidecarsRun$' ./internal/sidecar/` (MB1's signature) and Vitest on
`src/ui/askJoin.test.ts` (imports the bindings).

## 5. Code

`scripts/gate.py`: two entries of `REHEARSE_SETUP` and its comment; `mise.toml`: `test:py` runs the new test file.
`docs/plans/2026-12-21-fr1-freeze-rehearsal.md` § 4.5.2: the sidecars and bindings bullets name FR1c's rule (done with
this spec). No change to `build_base_tree()`'s logic, the record, the keys or G-5: the set-up output is in
`base-tree.log`, a set-up failure is a preflight problem as before. A change of `REHEARSE_SETUP` is not in the reuse
key (FR1 § 4.5.4 keys on the runner's SHA-256 through `resume_context()`, and `scripts/gate.py` is the runner), so every
earlier base result is rerun once.

## 6. Gate

`gates/FR1c.toml`: `py`, `mutants`, `replay` red on the base for the reasons above, `runner-tests` green (FR1's
rehearsal tests and the runner's other rules), `github` (rule G-4) and `simplify-report` after the candidate. Caps:
`gates/FR1c/FREEZE.md`.

## 7. FR1b

FR1b is committed on branch FR1b (freeze 6d5fc30e, implementation 7a9ca760) and lands on `main` first; FR1c then
rebases on it. Files both change (three-way `git merge-file`, base `main` 508f2a32, FR1c's witness against FR1b's tip,
2026-12-22):

| file | FR1b | FR1c | merge |
|---|---|---|---|
| `scripts/gate.py` | the clock seams (`wall = time.time`, `clock()` in `run_until`, `read_wait`, `write_result`) | the `REHEARSE_SETUP` block (lines 786-798) | clean, disjoint hunks; no anchor of FR1's or FR1b's mutant catalogues covers `REHEARSE_SETUP` |
| `PROGRESS.md` | the FR1b line after FR1, TB2 after TB1 | the FR1c line after FR1 | **one conflict**: two insertions at the same place; resolved by keeping both, FR1b's line then FR1c's (« après FR1b ») |
| `docs/architecture/coherence.md` | TB2 before KR1 | FR1c before OBS1 | clean |
| `docs/plans/2026-12-21-fr1-freeze-rehearsal.md`, `mise.toml` | unchanged | § 4.5.2; one line of `test:py` | clean |

FR1b rewrites `scripts/gate_rehearse_test.py`; FR1c's tests are in their own file, so they never share a hunk. The
combined tree (FR1b's tip, plus FR1c's freeze set and witness implementation, `PROGRESS.md` resolved as above) passes
every FR1c criterion, `runner-tests` running FR1b's `gate_rehearse_test.py` on the merged `gate.py`, and the base of that
combination (FR1b's tip plus FR1c's freeze set) is red for the stated reasons: `gates/FR1c/FREEZE.md`, « Combined with
FR1b ». After both land, MB1 rehearses again unchanged.

## 8. Out of scope

`frontend/dist` and `bin/` stay built by the criteria that need them: `worktree-prepare.sh` does not make them either,
so the base tree and the worktree agree. Sidecars of other platforms (`-target all`) are not made in a worktree
either.
