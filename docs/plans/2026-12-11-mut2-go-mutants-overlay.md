# MUT2 — one Go mutant runner for every gate, by build overlay (plan, 2026-12-11)

**Rigour:** light (tooling). **Block:** MUT2 (`PROGRESS.md`, found 2026-12-07 in PQ1d2b2b).

## Problem

Twenty-nine gates carry their own copy of a `go-mutants` criterion. Each is about 60 lines of Python. It copies the
repository to a temporary directory, writes the mutant into the copy, and runs the named tests there. Two defects come
from the copy:
- **Wrong ignores.** Eight gates (ED1, ED1r, ED1s, ED1t, PQ1d1, PQ1d2b2a, PQ1e, PQ1f2) ignore `bin` at every depth.
  That drops `internal/sidecar/bin`, so a mutant in a package that embeds it (internal/app and its importers) cannot
  build. It is then counted as a survivor, or as « did not run ».
- **Cost.** Each run copies about 1 GB of tree, minus what it ignores, and every new gate pastes the runner again.

## Decision

The Go toolchain's build overlay (`go help build`, `-overlay file`, since Go 1.16) replaces a source file during the
build, with no copy and no write to the tree. One script, `scripts/go_mutants.py`, takes a mutant catalogue
(`[[mutant]]` id, file, anchor, replacement) and a map from mutant id to `[(package, tests, cap)]`. For each mutant it:
1. checks that the file is an existing non-test `.go` file and that the anchor occurs exactly once;
2. writes the mutated file and an overlay JSON in a temporary directory under `.task/`;
3. runs `scripts/heavy.sh go test -json -count=1 -overlay <json> -run '^(tests)$' <pkg>` under `timeout <cap>`;
4. counts the mutant killed only if **every** named test has a `fail` event. A test with no `run` event is
   « did not run », which is a failure. A test with a `pass` event means the mutant survived, which is also a failure.

The script exits non-zero on any failure, and prints one line per mutant as it goes (« Tâches longues »).

Proven on 2026-12-11: mutant G3 of PQ1d2c4d, applied through the overlay, made `TestRenameOpensNothing` fail. The same
test passes without the overlay, and the tree is unchanged (`git status` clean).

Also considered:
- **A copy with root-only ignores** (the PQ1d2c4d pattern). It fixes the ignore defect but keeps the copy and the
  duplication.
- **A `git worktree` per run.** It has no ignored files at all, so no sidecars and no bindings.
- **gremlins or go-mutesting.** They generate their own mutants. They are kept for `protocol/*` (step 5 of « fini »),
  but cannot run a reviewed catalogue tied to named tests.

Limits of the overlay:
- File reads at run time (`os.ReadFile`, embed of non-Go files) see the real tree. Mutants here change only `.go`
  sources, so this does not matter.
- The overlay covers build inputs only, not `go:embed` data, which no catalogue mutates.

## Scope

- `scripts/go_mutants.py` and its tests `scripts/go_mutants_test.py` (run by `test:py`):
  - pure checks: catalogue validation, overlay content, event parsing;
  - one integration test on a tiny temporary module: one mutant killed, one survivor, one « did not run ».
- `.claude/skills/new-gate/SKILL.md`: a new gate's `go-mutants` criterion calls the script and pins the catalogue ids.
- Frozen gates keep their own runner, since a frozen gate changes only on the owner's word. The eight affected gates
  passed when they ran: their named tests built in the copy, or the sidecars were present. A future rerun that reports
  « did not run » on a package embedding `internal/sidecar` would come from this defect. Re-run that mutant with
  `scripts/go_mutants.py` before concluding.

## Proof

`test:py` green, including the new tests. The script also rerun on the PQ1d2c4d catalogue, where G1-G6 are all killed,
with timing compared to the copying criterion (39 s).

Sources: `go help build` (« -overlay file: read a JSON config file that provides an overlay for build operations »);
Go 1.16 release notes (cmd/go: « The -overlay flag specifies a JSON configuration file »).
