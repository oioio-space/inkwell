# WC1h review

## Specification

Blind reviews of the plan `docs/plans/2026-12-21-wc1h-retry-after-resume.md`, `gates/WC1h.toml`, the WindowClose
model with its mutants, and the spec tests (Go under `wc1hspec`, Vitest under `WC1H_SPEC`). Five rounds.

Reviewer: Codex gpt-6-luna (high)
- **Round 1: REVISE.**
  - NoticePresented was vacuous: Request or ChooseForce could leave an unpresented notice.
  - The diagnostic logged document names.
- **Round 2: REVISE.** « native-state unanswered » was not a proven GTK stall; it is now named a symptom, with its
  causes.
- **Round 3: REVISE (major).** The first H2 fix, a global writeMark and detachWrites, would have detached another
  document's writes. It was replaced by the superseded-save rule.
- **Round 4: REVISE.** The model excused a stale failure before the later save had succeeded; it now states the
  code's rule.
- **Round 5:**
  - the last-abort state cut is exact (no Request follows the last attempt, the force path reads neither field);
  - the in-flight Vitest pair is red on main for the right reason;
  - 13 FakeGoStore suites green;
  - the residual is safe;
  - G-1 to G-4 None.

Verdict: ACCEPT

Reviewer: Claude Opus 5.5 (high in round 1, then a fresh blind Opus at medium for rounds 2 to 5)
- **Round 1: REVISE.**
  - The evidence did not name why the notice was missing.
  - FailureFromCurrentHold was a tautology.
  - ChooseForce was unguarded.
  - Plus deadlineMs, DisallowUnknownFields and a wall-clock race in the walk-exit test.
- **Round 2: REVISE.** With `from = pending`, the sound model reached H2. **H2 is a design flaw, now proved in the
  model and in the code:** a retry's hold awaited writes started by an aborted attempt, and their rejection failed the
  retry. Also: the native-state-asked witness, and per-worktree TLC logs.
- **Round 3: REVISE.**
  - The H3 per-probe sequence was untested.
  - The EPIPE order was reversed.
  - Detaching was too wide.
- **Round 4: REVISE.** A case was missing: a later save still in flight when the stale write rejects.
- **Round 5:**
  - sound replayed in 98 s and mutants 17/17;
  - a copy without the cut also checks green (2 957 056 states), so no property holds only because of the cut;
  - the Vitest pairs are red on main for the right reasons;
  - the residual is rightly accepted.

  Two nits were applied by the integrator: the TLA comment now names the cut's scope, and the residual points to WC1h2
  as a watch item.

Verdict: ACCEPT
