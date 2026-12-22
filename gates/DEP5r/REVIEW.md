# DEP5r reviews

DEP5r carries DEP5's criteria unchanged (commands, caps, max_minutes); only `expect`/`red_because` and the lot paths
are new. The specification reviews below are DEP5's; the code review follows the implementation.


## Specification

Blind reviews of the plan `docs/plans/2026-12-21-dep5-go-minor-patch.md`, `gates/DEP5r.toml`, `gates/DEP5r/FREEZE.md`,
the diff and `internal/invite/dep5_test.go`, against Dependabot PRs #17 and #15 and the cited release notes.

Reviewer: Codex gpt-6-luna (medium)
Round 1: REVISE, one major: the coder/websocket 1.8.16 behaviour changes on our rendezvous client were argued, not
evidenced; named tests DEP5-1..5 and the gate criterion `websocket-contract` were added, the assessment narrowed to the
caller. Round 2: criterion replayed verbatim, tests meaningful, assessment evidence-backed.
Verdict: ACCEPT

Reviewer: Claude Opus 5.5 (medium, then low)
Round 1: REVISE, one major: `scripts/deadcode.sh` changes a gate dependency without a guard override (added by the
integrator, decision docs/objectif-en-cours.md); minors: DEP5 and the stale-baseline item unfiled (DEP5, DC1, and the
redirect-following rendezvous dial as RDV1 filed in PROGRESS.md), DEP5-5 described as a read-loop regression guard,
DEP5-1's library-text assertion commented, `websocket-contract` keeps its evidence under `gates/DEP5r/`, the 2 s vs 3 s
margin noted. Round 2: base guard, inventory and `websocket-contract` replayed, every finding fixed.
Verdict: ACCEPT

## Code

Blind review of the implementation diff (go.mod, go.sum, the deadcode pin, the four mise-action uses, the guard
override, SIMPLIFY.md) against the frozen gate; `versions` and `deadcode` replayed verbatim (exit 0); go.mod and go.sum
byte-identical to PR #17's head.

Reviewer: Codex gpt-6-luna (low)
Round 1: REVISE: `gates/guard-overrides.json` held a duplicate-key object (ORC2's override merged into the next by the
GE1 rebase), split back by the integrator; SIMPLIFY.md's leftover claim corrected (old pins remain only in earlier
frozen gates and history comments). Round 2: duplicate-key check, base guard and the grep replayed; « APPROVE ».
Verdict: ACCEPT
