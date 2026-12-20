# CYC1 — review

## Specification

Reviewer: Claude Opus 5.5 (blind subagent, light tier), two rounds.
Round 1: REJECT. Four majors:
- untracked files escaped G-4;
- exempt paths included files CI reads (`docs/protocol/spec.md`, `gates/inventories/`);
- nothing checks at merge time;
- the legacy list could be edited to escape the rule.

Three minors:
- a criterion met by a mention;
- skipped jobs accepted;
- the exempt evidence directory.

Fixed in the plan and the gate:
- `changed_files` lists untracked files (G4-7);
- EXEMPT is narrowed to the lot's own gate files and `*.md` outside `docs/protocol/`;
- the check at push time is residual block CYC1b;
- the legacy test is a `gate.py` constant, `CANDIDATE_RULE_BASE`;
- the criterion must match the exact command;
- every attempt-1 job must succeed.

Round 2 minors, recorded for the code:
- the existing gate tests' fixtures must satisfy G-4 without weakening it;
- `ci.yml` notes that a conditional job needs G-4 updated with it;
- `structure` compares with the local `main`, which is the shared ref of the main checkout.

Verdict: ACCEPT

## Code

Reviewer: Claude Opus 5.5 (blind subagent, light tier), two rounds.

Round 1: REJECT.
- Major: an untracked file equal to the run's head was refused, because `git diff <sha>` reads a file absent from
  the index as deleted. Fixed by comparing through a temporary index (`GIT_INDEX_FILE`, `git add -A`,
  `git diff --cached -z <sha>`).
- Major: no test covered that case or a deletion after the run. A second CR-4 test now does, and the two mutants of
  the comparison are killed.
- Minors: the test counts in SIMPLIFY.md, and the exempt paths as the new-gate skill names them.

Round 2: all fixed; the 16 tests of the two new files pass, the worktree's index untouched.

After the merge-ready commit, the owner asked for a `/code-review` of all generated code, tooling included. On
`main...CYC1` it found one important defect and three minor ones:
- important: `gates/deferred.jsonl`, the ledger the gate runner writes, was not exempt (`gate.candidate_digest` already
  leaves it out), so a nested gate or a closed obligation after the run made the `github` criterion refuse an
  unchanged tree. It is now exempt; CR-2 and G4-1 write it.
- `changed_files` read git output without `-z`, so a non-ASCII path came quoted and missed the `.md` exemption. It now
  reads `-z` bytes decoded with `os.fsdecode`, as `candidate_digest` does; G4-1 adds a tracked and an untracked
  non-ASCII `.md`.
- `CLAUDE.md`'s HOT_PATHS line is read only by the local perf checks, which CI does not run; the `exempt` docstring
  says so.
- The `CLAUDE.md` bullet keeps the reason it lost: one branch per run, because `ci.yml` cancels runs of one branch.
Each fix put back alone fails the tests (three hand mutants killed). A blind Opus subagent reviewed the fix diff:
ACCEPT, with one nit (non-UTF-8 names would raise outside the `except`), applied by reading bytes.
Verdict: ACCEPT

First gate run (after the green candidate run 50626080795): `structure` failed. Its frozen regex
`problem = \([^)]*candidate_problem\(lot, config, root\)` cannot cross the `)` of the calls before G-4, so it
matched only a call to G-4 placed first; the freeze proved it red on base, never able to pass. `run()` now calls G-4
first. The rules are independent, so only which message shows first changes when several refuse, and the check's
intent (G-4 called with the other rules) holds. All 681 Python tests and the frozen `structure` command pass; a new
candidate run follows, as G-4 requires.
