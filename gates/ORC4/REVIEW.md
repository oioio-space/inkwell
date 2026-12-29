# ORC4 — blind reviews

## Specification

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=high`), blind (briefs and reports in the integrator's
scratchpad, `orc4/spec-review-brief.md`, `-brief2.md`, `-brief3.md`, `spec-review-report.md`, `spec-review-2-report.md`,
`spec-review-3-report.md`); the plan, the gate and the freeze record before the freeze, read against the live Orca CLI
(1.4.326, read-only commands) and the repository, not against the integrator's conclusions.

- round 1 (REJECT: 6 must-fix, 9 should, 5 notes): the `automation` criterion could not be red on the base and green
  on the witness, since it reads live Orca state (switched on since, the base log reused); gap 4 was false, round 2
  being a `send` follow-up (`followUpOf`, same terminal); gaps 2 and 3 were dropped on a false premise (visibility is
  a repo setting, `show` not tried); the Bilan figures were wrong (deferred obligations 4 runs, not 10; main CI red ran
  5 times; 408 was one Run, not the period) and the verdict unmeasured; the release script missed the workers it was
  for (Run scope, `retained` selected); `${ORCA_CLI_COMMAND:-orca}` could start the GNOME screen reader. Should: the
  automation check covered two properties of four, the unattended agent was bounded only by its prompt, gap 6 needed no
  script, the mutants left promised behaviour unpinned, the mutant runs bypassed `heavy.sh`, the new test file was not
  in `test:py`, the Run binding was unspecified, `docs` did not pin what is dropped, the residuals contradicted
  `docs/executors.md`. Notes: caps sum, `lint-env` scope, the Run's dates, the fake-only CLI shape, `gate-intact.sh`
  on staged gates. Done: the plan, the gate, `PROGRESS.md` and `docs/autonomous-decisions.md` corrected for gaps 2 to 4
  and the figures; the release script dropped (two commands in the retrospective); the default changed to
  `$ORCA_CLI_COMMAND` else `orca-ide`, with a foreign-`orca` test; `heavy.sh` on the mutant runs; the automation check
  widened; the new test file added to `test:py`; the notes and the residuals filed as `[ORC3]` or `[ORC4]`.
- round 2 (REJECT: 1 must-fix, 4 should, 4 notes): M4 still open (the manifest counts 96 and 110 were wrong: 89 and 117
  with explicit bounds, since `--since=2026-12-07` without a time starts at the current hour; the « not measurable »
  token claim was false, `scripts/metrics.py` stores tokens per model). Should: S2 (the hooks' limits unstated, a
  residual needed), S7 in part (`scripts/orca/run.sh` and ORC4-3 called `run-use` without `--environment local`), and
  the new S10 (the gate pinned bare `orca search`, which the document must not tell the reader to type). Notes: N6 (a
  candidate pushed from the main tree marked `main` in-review), N7 (no proof of the `timeout -k 5 60` bound), N8 (mutant
  H covered `scripts/worktree.sh` only), N9 (`visibility` had no green log). N4 declined and accepted: a changed Orca
  shape gives a warning line and leaves the worktree usable. Done: M4 re-measured with explicit bounds and the token
  figures from the stored records; S2 and S10 applied; S7 applied and pinned by the test; N6 to N8 applied with
  ORC4-6, ORC4-7 and mutants I and J; N9 run by the integrator.
- round 3 (ACCEPT, no must-fix; notes N10 to N12): binds the plan blob `a675c748` and the gate blob `0eeaa5c4`
  (SHA-256 `b0ee3277…`), and the rehearsal of 2026-12-29 16:48:36 UTC (0 findings). M4 reproduced exactly: 89 and 117
  manifests, 75 « green manifest » merges (0 before), `gates/L0.json` on 2026-11-02, 54 951 then 44 287 Claude calls,
  and totals equal to `mise run metrics -- --report --json --since 2026-12-07`. N9 (`visibility`) run verbatim from the
  block tree by the integrator, exit 0. Dispositions: N10 (the « Orca settings and automations » entry lacked the
  hooks' limits) and N11 (three ORC4 reasons in `gates/guard-overrides.json` cited the removed ORC4-4) corrected in the
  witness commit; N12 (a gate header comment still writes bare `orca search`) accepted as is, since a comment change
  would unbind the accepted blobs for no proof.

Frozen: `gates/ORC4.toml` (criteria `py`, `mutants`, `automation`, `visibility`, `docs`, `lint-env`, `lint-claude-md`,
`inventory`, `github`, `simplify-report`) and `gates/ORC4/REHEARSAL.md` (eighth rehearsal, 0 findings).

Verdict: ACCEPT

## Code

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=medium`), blind, reading only (brief and report in the
integrator's scratchpad, `orc4/code-review-brief.md`, `code-review-report.md`), on `git diff HEAD` over the freeze commit
82ebcda2 plus `scripts/orca/run.sh`, `scripts/orca_tools_test.py` and `gates/ORC4/SIMPLIFY.md`, with the tools under test
read alongside (`scripts/worktree.sh`, `scripts/candidate.sh`, the Orca CLI's own help output).

- round 1 (ACCEPT: 0 must-fix, 4 should, 8 notes). S1 (should): `run.sh` derived the block's path from the caller's
  position, so it failed from an Orca workspace; now the main tree's parent, as `worktree.sh` does, with a test from a
  linked worktree outside the sibling folder. S2 (should): the error told the reader to run `worktree.sh` on a tree that
  already exists (refused); the recovery now names `run-create` and writing its `runId` to the `orca-run` file. S3 (should):
  a later `run-create` makes the newest Run the default for commands without `--run`; `docs/executors.md` says to pass
  `--run <id>` or run `scripts/orca/run.sh <bloc>` again. S4 (should): `CLAUDE.md` named `orca.yaml` as the tree maker;
  now `scripts/worktree.sh`. Applied: S1, S2 and N1 in the scripts and tests (34 tests, mutants A-J rerun, a dated note
  in `gates/ORC4/SIMPLIFY.md`); S3, S4, N4 and N5 in the documents; N3 in the override reasons. Accepted with the
  reviewer's reasons: N2 (an orphan Run after a timed-out `run-create` is an accepted cost of the bound), N6 (the figures
  copied into the plan and the ORC1 document agree; the plan is frozen evidence), N7 (the foreign-`orca` tests fail safe
  if a system package installs `orca-ide`), N8 (ORC4-7 is textual and covers every present call). Not verified live:
  that `run-use` from a new chat lifts `consumer_fenced` for a worker an earlier chat started; deferred to the first real
  resume.

Verdict: ACCEPT
