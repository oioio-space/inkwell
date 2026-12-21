# GE1 — reviews

## Specification

Reviewer: Codex gpt-6-luna (cross-family, Orca worker) and Claude Opus (blind, separate Orca workers)

Codex round 1, REVISE: (1) isolate at one boundary, `scripts/heavy.sh`, rather than in each of 27 test modules;
(2) state the split of responsibility (heavy.sh for every test and nested job; independent entrypoints that run git on
another repository, `refbuild.py` and `pkg/selftest.sh`, clear git's local variables themselves); (3) bounded wording.
All applied (Revision 1).

Opus round 1, REVISE: heavy-guard.sh admitted memcap.sh and systemd-run as caps and did not see a runner behind
`systemd-run`; `.githooks/pre-push` is a third earlier instance fix (kept, checked); G-1 comment sum; clearing moved to
the outer entry only (a nested call keeps what its job set); `--timeout`/`--exclusive` paths tested, conditional mutants
G and H killed. Applied (Revision 2).

Opus round 2, REVISE (N1-N5): `gotest-caged.sh` retired and the goroutine-leak-check skill moved to heavy.sh; the guard
reads each command, sees runners behind `*.sh` wrappers and `systemd-run` options, admits only when heavy.sh wraps that
runner (13 GE1-5 subtests, mutants I-L); CLAUDE.md bullet reflowed; plan text. Applied (Revision 3).

Confirmation of Revision 3. Opus: every criterion replayed verbatim on base, freeze state and prototype; every earlier
finding resolved; a 5 544-command differential shows no command the old guard refused is admitted now; one text nit
(the plan's « Able to pass » numbers), fixed before the freeze. Verdict ACCEPT. Codex: the five named tests pass on the
prototype and no defect found; it marked REVISE only for what it did not replay itself (mutants, replayed by Opus) and
seven `llm_test.FallThrough` failures that the integrator reproduced in Codex's scratch copy without the GE1 patch and
saw pass in the real tree (copy environment, not GE1).

Verdict: ACCEPT

## Code

Reviewer: Codex gpt-6-luna (cross-family, Orca worker), after the Opus /simplify pass (gates/GE1/SIMPLIFY.md)

One concern raised, then withdrawn: `echo ok | go test ./...` is refused. That is intended (the second segment runs
`go test` outside heavy.sh; the HEAD guard refuses it too). Integrator evidence: the base guard and the final guard on
5 544 generated commands admit 0 more; the final guard and the prototype the specification reviews accepted give the
same verdict on all 5 544. Replayed verbatim after the CV1 and ORC2 gates: `py` (5 + 19 tests), `mutants` (A-L killed by
the expected named test and subtest) and `structure`, all exit 0.

Verdict: ACCEPT
