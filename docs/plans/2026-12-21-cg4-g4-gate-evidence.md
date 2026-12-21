# CG4 — rule G-4 exempts every gate's evidence (2026-12-21)

Tier: light (tooling). Gate: `gates/CG4.toml`. Born from the NC2b report (« Findings for the coordinator » 1) and the
NC2 plan (`docs/plans/2026-12-21-nc2-c5-host-drops.md` in branch NC2, « Order »).

## Need

Rule G-4 (`scripts/gate.py`, `candidate_problem`; `scripts/candidate_run.py <lot>`, `tree_problems`) compares the gated
tree with the head of the lot's candidate run, and exempts a closed list: the lot's own gate files (`gates/<lot>.toml`,
`gates/<lot>.json`, `gates/<lot>/**`), the gate runner's ledger (`LEDGER`) and BOOKKEEPING. Another gate's evidence is
code for it. Two cases pay for this today:

- a companion gate (NC2 with NC2m, rule G-1: the proof does not fit one gate's deadline): NC2m's manifest
  `gates/NC2m.json` and reports `gates/NC2m/*.md`, written after the shared run, make NC2's tree differ from the run;
- two stacked blocks sharing one candidate run (NC2 and NC2b): each gate's evidence breaks the other's check.

Each costs one more candidate run per gate (about 30 min of CI, and roughly 8 % netsim risk per run, NC2b report).

The `--pre-push` mode does not have the problem: it already exempts every lot of the pushed range (`range_lots`,
CYC1b).

## What reads gate evidence (grep of 2026-12-21, `main` c53d3cd4)

Tracked evidence is small by construction: `.gitignore` keeps `gates/*/*` ignored except `gates/*/*.md` and
`gates/inventories/*.toml`. So a gate's tracked evidence is `gates/L.json` and `gates/L/*.md`. Outputs that CI or tests
write under `gates/` are ignored and are not in the comparison, which reads the tree as `git add -A` records it:
- `gates/L1/ci-seccomp-traces/`: `sidecar:trace`, uploaded as an artefact;
- `gates/L3/PERF-TYPE.json`;
- `gates/W58a/ux`;
- `gates/L3-setup/ux`.

Readers searched for:
- `.github/workflows/*.yml`, the `mise.toml` tasks of `ci` (closed over `depends`);
- every `scripts/**` file;
- Go and TypeScript sources and tests (`internal`, `cmd`, `protocol`, `frontend/src`, `frontend/packages`,
  `frontend/e2e`).

| Reader | What it reads | In CI | Verdict |
|---|---|---|---|
| `ci.yml` jobs `sidecars-arm64`, `sandbox-stock` (`gojson_check.py`; `gh-verdict.py` reads it from a gate) | `gates/inventories/SB2a1.toml` | yes | not evidence: no `gates/inventories.toml`, stays code |
| `lint:mutants` → `scripts/netsim/mutants.py --check` (`gate_problems`) | every `gates/*.toml`, and whether `gates/L.json` exists (a gate with a result is checked even before its block has catalogue entries) | yes (`ci:checks:image`) | gate files stay code; `gates/L.json` existence is a read (below) |
| `scripts/codex_guard_test.py` (in `test:py`) | the real `gates/*.toml` | yes | gate files stay code |
| `scan:secrets` (gitleaks, every commit), `scan:sbom` (syft `dir:.`, grype) | every tracked file | yes | a read of every path (below); `gates/` holds no package manifest today |
| `lint:claude-md` (`check_claude_md.py`) | paths `CLAUDE.md` cites | yes | cites only placeholders and the ledger |
| `scripts/inventory.py` | `gates/*/SIMPLIFY.md`, `gates/*/WITNESSES.md` | no (pregate) | as BOOKKEEPING under CYC1r |
| `scripts/gate-guard.py`, `gate.py` | `gates/*.toml`, `gates/guard-overrides.json` | no (gate, pregate `--base-guard`) | gate files and overrides stay code |
| `scripts/metrics.py` | `gates/*.json` | no (detached after a push) | — |
| `scripts/netsim/affected.py` | treats `gates/` as inert (pre-push netsim selection) | pre-push only | agrees |
| Go, TypeScript, e2e | no read of a tracked `gates/` path (comments, and writes to ignored paths) | — | — |

So the strict claim « no CI job reads gate evidence » is false: three CI jobs read it.
- `lint:mutants` tests whether `gates/L.json` exists.
- gitleaks reads all of it.
- syft reads all of it.

Each of these three:
- is deterministic and depends on the tree only, not on the CI host (no network, no timing, no hardware);
- runs again on the exact tree pushed to `main`, before the push: `pregate` (run by `scripts/qpush.sh`) has
  `lint:mutants`, and the pre-push hook's `ci:core` has all three;
- already reads the lot's own `gates/<lot>.json` and `gates/<lot>/`, which CYC1r exempts.

A candidate run exists for what only the CI environment shows (CYC1: 4 of the 6 reds since 2026-12-16). A check that
is a pure function of the tree, rerun locally on the pushed tree, is not in that class. This is the standard CYC1r set
for BOOKKEEPING (« read by no test CI runs; only `inventory`, rerun by pregate before every push »).

Gate files (`gates/L.toml`) are not inert: `lint:mutants` and `codex_guard_test.py` read their content in CI. They stay
code for every lot but the gated one, as the task required.

## Rule (one definition, closed list)

`exempt(path, lot, has_gate)` in `scripts/gate.py`, the one definition that `candidate_run.py` imports. A path is exempt
for lot `lot` when it is one of the following:
1. the CYC1r closed list, unchanged: `gates/<lot>.toml`, `gates/<lot>.json`, `gates/<lot>/**`, the ledger `LEDGER`,
   BOOKKEEPING;
2. new: a gate's evidence, exactly what `.gitignore` (`/gates/*/*`, `!/gates/*/*.md`) tracks and `is_report` keeps:
   `gates/L.json` or a report `gates/L/<name>.md`, one level, `.md` only. `L` must match `NAME`, `gate.py`'s lot-name
   grammar, checked before anything else, and `has_gate(L)` must hold:
   - `candidate_run.py <lot>`: `gates/L.toml` exists in the candidate run's head, so the gate was frozen before the
     run, as `range_lots` reads the pushed tip;
   - G-4 at the gate's start (`candidate_problem`): `gates/L.toml` exists in the working tree.

The list stays closed and explicit: a fixed set of categories. What is evidence is decided by a gate file and by the
shape of the path, never by a deny list of non-evidence files that could go stale.
- `gates/guard-overrides.json` stays code: no gate file bears its name.
- `gates/inventories/*.toml` stays code by its shape, not only because no `gates/inventories.toml` exists. It is
  read by the CI-only jobs `sidecars-arm64` and `sandbox-stock` (`ci.yml:575`, `:628`), which no local check reruns.
  Revision 1 (Opus F1, agreed by Codex): `gates/L/**` would have exempted it as soon as a gate named `inventories`
  existed, and any code file force-added under `gates/X/`.
- A non-`.md` or nested path under `gates/L/`, and any future non-evidence file under `gates/`, is code by default.

Lot-name grammar (Opus F3): `exempt` reuses `NAME` (`[A-Za-z0-9_-]+`, `gate.py:81`), not `candidate_run.py`'s `LOT`.
- G-4 at the gate's start runs `gate.py` alone, without `candidate_run.py` beside it (G4-8), so the rule cannot import
  `LOT`.
- `NAME` is already the grammar `gate.py` applies to lot names it turns into `gates/<name>` paths (targets, nested
  parents).
- It is the narrower of the two: no `.`, so it never admits a path segment that `LOT` would reject except a leading
  `-` or `_`, which still needs a `gates/<name>.toml` to exist.

`--pre-push` is unchanged (`exempt_for` with no predicate keeps today's behaviour).

The text of `gate.py` from `CANDIDATE_CHECK` to `candidate_problem` (comments and docstrings of the rule) names CG4 and
the three CI readers. It also names the two non-evidence paths. No second lot-name grammar (`LOT… = re.compile`) is
added to `gate.py`. The `structure` criterion checks this, so the declaration lives where the rule does.

Sketch, proven on a copy before the freeze (« Able to pass » below):

```python
def evidence_of(path):
    """The lot L when path is gates/L.json or gates/L/<name>.md with L a NAME, else None."""
    parts = path.split("/")
    if len(parts) == 2 and parts[0] == "gates" and parts[1].endswith(".json"):
        name = parts[1].removesuffix(".json")
    elif len(parts) == 3 and parts[0] == "gates" and is_report(parts[2]):
        name = parts[1]
    else:
        return None
    return name if NAME.fullmatch(name) else None

def exempt(path, lot, has_gate=None):
    if path in (f"gates/{lot}.toml", f"gates/{lot}.json", LEDGER, *BOOKKEEPING) or path.startswith(f"gates/{lot}/"):
        return True
    other = evidence_of(path)
    return bool(other and has_gate and has_gate(other))
```

`has_gate` is `exempt`'s third parameter, positional or by name; mutant C relies on that.

`candidate_problem` passes `lambda l: (root / "gates" / f"{l}.toml").is_file()`. `tree_problems` (worktree mode) passes
`lambda l: git(root, "cat-file", "-e", f"{sha}:gates/{l}.toml").returncode == 0`.

G-4 at the gate's start runs from the merge-base's `gate.py` (`gate.sh`), so CG4's own gate still judges with CYC1r's
list. That changes nothing for CG4, whose diff is code anyway.

## Named tests

- `scripts/candidate_run_test.py`
  - **CG4-1** `test_cg4_1_…`: `gates/M.toml` is committed in the run's head. The tree then differs only in `gates/M.json`
    and `gates/M/REPORT.md`, and the check exits 0.
  - **CG4-2** `test_cg4_2_…`: the head also holds `gates/inventories.toml` and `gates/x.y.toml`. Each of these, changed
    alone after the run, is refused, naming the path:
    - `gates/M.toml`, another gate's file;
    - `gates/guard-overrides.json`, no gate file of that name;
    - `gates/inventories/S.toml` and `gates/M/x.py`: not reports, although `gates/inventories.toml` and `gates/M.toml`
      are in the head;
    - `gates/M/sub/R.md`, nested;
    - `gates/N.json` and `gates/N/REPORT.md`, no `gates/N.toml` in the head;
    - `gates/x.y/R.md`: `x.y` is not a `NAME`, although `gates/x.y.toml` is in the head.
- `scripts/gate_candidate_rule_test.py`
  - **CG4-3** `test_cg4_3_…`: a block that changes only `gates/OLD/REPORT.md`, while `gates/OLD.toml` exists, gets no
    G-4 problem; adding `gates/N/REPORT.md`, with no `gates/N.toml`, gets one.

Kept as they are, no assertion weakened:
- CR-2 and CR-3 (another lot's `gates/M.toml` and `gates/inventories/S.toml` are still refused);
- G4-1 and G4-2;
- PP-1 … PP-12.

Test methods are named `test_cg4_<n>_…` so that the `mutants` criterion selects them with `-k test_cg4`.

## Mutants (criterion `mutants`)

Each mutant is a redefinition of `exempt`, appended to a copy of `scripts/gate.py` beside a copy of `scripts/`. The CG4
tests must fail on it with a test failure, not an error, and not « no tests ran ».
- A, « exempt everything under `gates/` »: killed by CG4-2.
- B, « exempt nothing new », which is CYC1r's list verbatim: killed by CG4-1 and CG4-3. B also forces the design: an
  exemption added outside `exempt` would survive B.
- C, « any path under `gates/L/` » (`gates/L/**` with `has_gate(L)`, revision 1): killed by CG4-2, through
  `gates/inventories/S.toml`, `gates/M/x.py` and `gates/M/sub/R.md`.

- D, « no lot-name grammar » (the evidence shape with `has_gate`, without `NAME`; revision 2, Opus N1): killed by CG4-2,
  through `gates/x.y/R.md`.
- E, « `has_gate` ignored » (the evidence shape with `NAME`, without `has_gate`; revision 2, Opus N1): killed by CG4-2,
  through `gates/N/REPORT.md`.

Each kill must name its test: CG4-1 for B, CG4-2 for the others. For C, D and E it must also name the subtest path
(`path='…'` in unittest's `FAIL:` line). So the frozen gate pins both rule elements that mutants A to C left free: the
grammar check and `has_gate`.

The loop runs under one outer cap, `timeout -k 10 240`, and each mutant's tests under 30 s (5 × 30 = 150 s). G-1 sums
every cap written in a command, so it counts 240 + 30 (Opus F2). The deadline is 970 s of 1 200 s.

The outer cap also counts time spent waiting for a `heavy.sh` slot (Opus N2, set aside). `gate.py` runs criteria one at
a time, and the full gate has the machine to itself (CLAUDE.md, « Mémoire »), so no such wait occurs during the gate.

CG4-2 restores each changed file in a `finally` (Opus N3), so one failing case does not leave its path changed for the
next subtests.

## Guard override

The change touches gate machinery and what gate criteria call:
- `scripts/gate.py`, `scripts/candidate_run.py`, `scripts/candidate_run_test.py` and `scripts/gate_candidate_rule_test.py`
  are named by the CYC1r and CYC1b criteria;
- `.claude/skills/new-gate/SKILL.md` and `docs/pitfalls.md` are prose, not guarded.

`scripts/gate-guard.py` binds each override to the exact old and new contents. So the integrator adds the entries to
`gates/guard-overrides.json` once the code is final, as CYC1r did:
- one per finding;
- the reason starts « CG4 — exempt(path, lot, has_gate) adds every gate's evidence… »;
- the decision is this plan.

## Documentation

- `.claude/skills/new-gate/SKILL.md` (step 2, rule G-4) and `docs/pitfalls.md` (merge section) say that the evidence of
  any gate whose gate file is in the compared tree is exempt too (CG4).
- `PROGRESS.md` gets the block entry.
- The integrator logs the choices below in `docs/autonomous-decisions.md`.

## Choices and alternatives set aside

- **Evidence decided by the gate file at the run's head and by the shape `.gitignore` tracks** (`gates/L.json`,
  `gates/L/<name>.md`), not by a deny list. A deny list
  (`guard-overrides`, `inventories`) goes stale silently, which is CYC1r's own objection.
- **Gate files stay code** for other lots: `lint:mutants` and `codex_guard_test.py` read them in CI.
- **Change `mutants.py` so that it no longer tests `gates/L.json`'s existence**: set aside. The read is deterministic
  and rerun before every push, and it already applies to the lot's own manifest, which CYC1r exempts. Changing it
  would move the « step 1 freezes before step 2 writes entries » signal for no proven gain.
- **One candidate run per gate**: today's workaround, about 30 min and a netsim risk each.
- **Exempt all of `gates/`**: the CI reads `gates/inventories/` and gate files. Mutant A pins this refusal.
- **Exempt all of `gates/L/`** (draft 0): exempts code once a gate bears a code directory's name. Mutant C pins this
  refusal.

## Sources

- `docs/autonomous-decisions.md`, « CYC1r: a closed exempt list for rule G-4 »: a closed list, every file an input
  unless declared otherwise.
- Bazel, hermeticity: https://bazel.build/basics/hermeticity (declared inputs).
- `gates/CYC1r.toml`, `gates/CYC1b.toml`, `scripts/candidate_run.py` (`range_lots`), `.gitignore` (`/gates/*/*`).

## Able to pass (prototype before the freeze)

The prototype lives on a copy outside the repository (`/home/mathieu/nc-scratch/cg4-proto`): the sketch above plus the
three named tests.
- `py` exits 0: 22 tests.
- `mutants` exits 0: mutants A to E killed, each failure naming its test and subtest path (revision 2).
- `structure` exits 0, with a one-line CG4 note added to the copy's skill and `docs/pitfalls.md`.
- `runner-tests`, on a full copy of the tree, fails only in the tests that need a `.git` (`pre_push_hook_test`), an
  artefact of the copy. The same criterion exits 0 on the worktree, 108 tests.
