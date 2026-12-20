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
