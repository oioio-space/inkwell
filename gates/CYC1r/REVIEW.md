# CYC1r — reviews

## Specification

Reviewer: Claude Opus 5.5 (blind subagent, light tier), one round, on the plan's « Revision (CYC1r) » and
gates/CYC1r.toml before the freeze. Inputs before this round:
- the CYC1 rounds (gates/CYC1/REVIEW.md);
- the owner's `/code-review` of `main...CYC1`, which found the three defects that led to this block.

The reviewer checked:
- the closed exempt list against everything CI runs: `ci.yml`, `ci:checks:image`, test:py, the Go, TS and e2e tests;
- each named test;
- the `structure` check, by running it;
- the deadline;
- that no check of CYC1 is weakened.

Nine minor findings:
- Applied before the freeze:
  - the plan now says the base guard, not the location of `exempt`, stops a branch from widening the tree
    comparison;
  - CR-2 also changes `gates/L.toml`;
  - G4-7 proves that G-2 sees an untracked `docs/protocol/spec.md`;
  - `structure` checks `_gate().exempt` and the module-level `BOOKKEEPING`;
  - `py` requires each docstring to start with its id;
  - the test module's docstring was updated;
  - the plan says that what is written after the candidate run is either exempt or written before the push;
  - `gates/CYC1/GITHUB.md` keeps CYC1's runs as `superseded:`, and the red `gates/CYC1.json` is archived outside the
    repository, not committed.
- Filed: a branch that deletes a CI job still gets a green run of its own `ci.yml`. CYC1b (the pre-push check)
  compares the job names with the merge-base's `ci.yml`.
- Set aside: the local `git add -A` and `git diff` of the tree comparison stay outside the 150 s budget. They read
  the disk only, and the plan says so.

Verdict: ACCEPT

## Code

Reviewer: Claude Opus 5.5 (blind subagent, light tier), one round, on the uncommitted code after the freeze 9b7bd556.
It ran `structure`, `py`, `gate-tests`, `claude-md` and `inventory` (all exit 0). It checked:
- G-4 under `gate.sh`: nothing beside `gate.py` is needed;
- importing `gate.py` from the checker: no side effect;
- the deadline: every overrun is a reported problem, with no hang;
- each named test: it fails without its rule; CR-7 leaves no orphan `sleep`.

No major finding. Six minor ones:
- Applied:
  - the `git fetch` comment was wrong and the call hid git's stderr: stderr is now captured and reported;
  - the two overrun paths are now one `RuntimeError`;
  - the comment on whose `exempt` the checker uses is now exact;
  - PEP 8 blank lines.
- Set aside, with the reasons in SIMPLIFY.md:
  - inlining `_gate()`: the frozen `structure` criterion checks `_gate().exempt`;
  - a deadline on the local git calls.

Verdict: ACCEPT
