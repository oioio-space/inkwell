---
name: new-gate
description: Use when starting a block (lot, protocol step, tooling lot) — scaffolds the frozen gate gates/<bloc>.toml and the /simplify report gates/<bloc>/SIMPLIFY.md in the shape `mise run done` expects, before any code. User-invoked.
disable-model-invocation: true
---

# New gate for a block

Step 1 of the definition of « fini » (CLAUDE.md): the gate is written and **committed before the code**,
then frozen (`.claude/hooks/gate-freeze.sh` refuses any later edit). Argument: the block name, e.g. `P4`.

1. Read the block's plan in `docs/plans/` and the requirements it closes (`docs/exigences.md`).
   Every criterion is a machine-checkable command; no criterion is "looks fine".
2. Write `gates/<bloc>.toml`, following an existing gate (`gates/P3.toml`):

```toml
# Frozen acceptance for <block> (<one line>), written before implementation.
# Plan: docs/plans/<date>-<block>-<topic>.md. Closes <requirement ids>.
raw_results = ["docs/plans/<plan>.md", "docs/objectif-en-cours.md", "gates/<bloc>/*"]

[[criteria]]
# <id>: what it proves, which spec rule, why this command proves it.
id = "<id>"
command = "<command; tests go through ../scripts/heavy.sh or a mise task>"

[[criteria]]
id = "<previous-block>-regression"
command = "mise run gate -- <previous block>"
```

   - Spec first: vectors (`protocol/vectors`), TLA+/Alloy models with mutants (agent `formal-modeler`),
     model-based tests — the gate runs them.
   - Every test command is memory-capped (`heavy.sh` or a mise task), or `heavy-guard.sh` refuses it. Write the cap
     as `scripts/heavy.sh --timeout N …` (`-k K` allowed; with `--exclusive` too): it starts when the slot is held, so
     queueing does not kill the criterion (CA1a). Rule G-1 counts it like `timeout N`; the outer `timeout N
     scripts/heavy.sh …` form stays valid for frozen gates.
   - Keep the regression criterion on the previous block.
   - A Go mutant criterion calls `scripts/go_mutants.py` (catalogue plus want map: mutant id to package, tests, cap)
     through Go's `-overlay`, never a copy of the repository (`docs/plans/2026-12-11-mut2-go-mutants-overlay.md`).
   - A suite `go test` criterion (no `-run`) takes its packages from the diff, never from a hand-kept list:
     `scripts/gate_pkgs.py --module . | xargs -r scripts/heavy.sh --timeout N go test` (and, for the nested module,
     `cd protocol && ../scripts/gate_pkgs.py --module protocol | xargs -r ../scripts/heavy.sh --timeout N go test`),
     or `./...`. It adds the reverse importers, the guard packages (tests that parse other packages' source) and, with
     testlogs recorded (`--record-testlogs`), the readers of a changed non-Go file. A named-test criterion (`-run`)
     keeps its package. `scripts/gate.py` refuses a new gate otherwise (rule G-3, block CA1b).
   - Before the review, check two things on every new input: each runner the gate names actually loads it (a new
     vector file is read by every test that claims it, and is required at the step, `enforce`), and every new test fits
     its per-test timeout on CI, which is slower than the development machine (measure it; a linear, spec-bound cost
     gets an explicit budget with the measurement in a comment, an O(n²) one gets fixed). FM1b-4j4 (2026-12-20) lost
     one review round to each.
   - A block that changes `docs/protocol/spec.md` runs the protocol module's tests (`cd protocol &&
     ../scripts/heavy.sh timeout … go test ./...`): `scripts/gate.py` refuses its gate otherwise (rule G-2).
   - A block that changes any path outside the closed list of `classify()` in `scripts/gate.py` (its gate file and evidence, the
     deferred-obligation ledger, `PROGRESS.md`, `docs/exigences.md`, `docs/autonomous-decisions.md`; prose is code,
     since tests read some of it) has the criterion `timeout -k 10 180 python3 -I scripts/candidate_run.py <bloc>`,
     exactly: the gate's run checks the first-try green candidate run that `scripts/candidate.sh` recorded in
     `gates/<bloc>/GITHUB.md`, on this tree. Launch the gate only once that run is done. A run a later fix superseded
     stays as `superseded: <id> (<reason>)`, never as `run:`. Any gate-specific check of the run (a shard report, a
     named test) goes in its own criterion.
     Otherwise `scripts/gate.py` refuses the gate (rule G-4, blocks CYC1 and CYC1r). The pre-push hook checks it
     again at the push to `main` (CYC1b; since MQ2 `scripts/prepush_plan.py`, through `candidate_run.push_verdict`):
     the pushed tip must be the run's head outside exempt paths, so a commit after the run, or a rebase onto a `main`
     that took code, needs a new run.
     A freeze commit that carries a plan or a script is pushed with its block, not to `main` alone.
     Since CG4 `classify` also exempts every gate's own evidence (`gates/L.json`, `gates/L/<name>.md`, for a lot `L` whose
     `gates/L.toml` exists), so a companion gate or a stacked block shares one run; never another gate's
     `gates/L.toml`. Since CG5 the pre-push check applies the same rule (`gates/L.toml` read in the run's head).
     Since CG6 one classifier (`gate.classify`) serves every caller: a lot owns only its gate file and its evidence
     grammar, another lot's gate file is code at the push too, and a companion frozen after a shared run names that
     run in its own `GITHUB.md`.
3. Create `gates/<bloc>/SIMPLIFY.md` with this skeleton (filled at step 3, after implementation;
   `mise run done` requires it newer than every code change, and a `mutation <package>` section for
   any `protocol/*` package below 95 %):

```markdown
# /simplify — <bloc>

Diff : <base>..HEAD (<n> fichiers). Relecteurs : <who, model/effort>.

## Appliqué
## Écarté (avec la raison)
## mutation <package> (si < 95 % : survivants équivalents, un par ligne, avec la preuve)
## Vérifié
```

4. Rehearse the gate before freezing it (block FR1, rule G-5): stage the freeze set (`git add`), run the fast
   whole-tree lints the rehearsal does not (`mise run lint:clock` — a frozen test with an undeclared clock site is
   found by `done` only, after the freeze; block RDV2r, 2026-12-23), then run
   `python3 scripts/gate.py --rehearse <bloc>`. It runs every criterion verbatim on the base plus the freeze delta,
   outside the worktree (each `red` criterion red for its `red_because`, each `pass` green), then on the witness (the
   worktree), and writes `gates/<bloc>/REHEARSAL.md` with its logs under the git common directory. Fix every finding,
   rehearse again (unchanged results are reused), then stage `gates/<bloc>/REHEARSAL.md` with the gate. Never write
   or edit REHEARSAL.md or the logs by hand: the pre-commit hook (`gate.py --check-freeze`), `pregate`
   (`gate.py --preflight`) and the gate's start recompute its verdict. A block frozen on a branch before FR1 landed
   rehearses with `--rehearse <bloc> --at <its freeze commit>`. Caps: at least 1.5 x the longest of three measured
   green runs (`docs/plans/2026-11-08-spec-executable.md`, block FR1).
   A spec test that needs code not written yet is frozen behind `//go:build <lot in lower case, no hyphen><suffix>`
   (first line, then a blank line), run by the gate's criteria with `-tags x`, `-tags=x` or `"-tags=x"` (unquoted); the witness and the implementation drop exactly that
   line and its blank line, the one change G-5 admits in a frozen file (block FR1d, `docs/plans/2026-12-23-fr1d-freeze-guard.md`).
5. Show the gate to the user, then commit it alone (`test(gates): freeze <bloc> acceptance`) before
   any implementation commit — `mise run done` step 1 checks that order.
