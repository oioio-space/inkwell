# PQ1d2c4c — gate timings and red run (step 1 draft, 2026-12-08)

Gate: `gates/PQ1d2c4c.toml` (complete tier, `max_minutes = 45`). Measured on the step-1 tree (branch of `b945097` plus the
step-1 files), one command at a time through `scripts/heavy.sh`, each criterion command extracted from the TOML and run
by hand with `bash` (never `mise run gate`).

**Machine load.** Other worktrees ran heavy jobs during the whole session: a full Vitest run (NI2br), then `fe:check`
and `scripts/netsim/run.sh`. `heavy.sh` allows two heavy jobs: the first `fuzz-reply` attempt waited for a slot and hit
its 60 s cap (exit 124, a queueing failure, not a test failure); the figure below is the re-run after a slot was free
(11 s). Every other figure ran without queueing. The real gate runs alone on the machine ("Tâches longues"), so the
figures are upper bounds for CPU-bound rows and the caps below keep a 2 to 3 times margin on them.

## Measured (green or red, wall seconds)

| Criterion | Command | Wall | Cap | Note |
|---|---|---|---|---|
| `lint` | `mise run lint` | 7-19 s | 60 | 19 s cold, 7 s warm |
| `pregate` | `mise run pregate` | 11 s warm, 40 s cold | 90 | needs the override entry for `scripts/tla-check.sh` (below) |
| `spec` | python, spec.md normalised | < 1 s | 20 | green: the step-1 spec is already written |
| `tla` | 25 runs (20 AskReason + 5 IV1), no cache, 4 workers | 77 s (26 s AskReason + 49 s IV1 when run apart) | 180 + 10 | green: model and runs exist |
| `vectors-match-draft` | python | < 1 s | 30 | also run on a synthetic corpus built from the draft: passes; a changed byte and a changed reason are reported |
| `vectors-go` | python + `go test -json` on conformance, invite, cmd/vectors | 1 s warm (est. ≤ 20 s cold) | 120 | the grep half fails first (no `lobby_reply_v2` decoder) |
| `fuzz-reply` | `go test -fuzz FuzzReplyDecode -fuzztime=10s` | 11 s | 60 | 128 s when queued behind two other heavy jobs |
| `go-named` | 4 packages, `-race -count=2` | 46 s | 240 | 11 tests absent; the new tests add a few seconds (the slow ancestor is `TestNotVisibleIsInvisible`, 16 s per run) |
| `ask-reason-model` | `TestAskReasonModel`, rapid 200 checks | 0 s (absent) | 150 | estimate ≤ 60 s: `TestAskAnswerModel`, the same kind of model, takes 1.5 s at 100 checks under `-race` |
| `i18n-strings` | python | < 1 s | 30 | |
| `ts-named` | Vitest, `askJoin.test.ts` + `src/i18n` (36 tests) | 3 s | 90 | |
| `go-mutants` | catalogue G1-G18 | rehearsal 5 s for 3 mutants and 4 test runs; `PQ1d2c4a`'s 9-mutant criterion took 52 s | 600 | estimate 2-4 min for about 28 test runs (cold build of `internal/app` for G16 can add 60 s) |
| `ts-mutants` | Vitest `askJoin.test.ts` + structure | 1 s | 60 + 20 | |
| `e2e` | `mise run e2e:webkit`, three tests | 34 s for ASK-1..3 (27.9 s of tests) | 420 | a cold `e2e:build` can add 1-3 min |
| `regression` | protocol `./...` | 42 s | 150 | |
| `regression` | root: identity, invite, app, i18n, cmd/inkwell, `-race` | 182 s (`internal/app` 172 s) | 360 | measured with another heavy job running |

Caps sum (rule G-1, `scripts/gate.py` `deadline_problem`): 60 + 90 + 20 + 190 + 30 + 120 + 60 + 240 + 150 + 30 + 90 +
600 + 80 + 420 + 510 = 2690 s = 44.8 min <= 45; `deadline_problem` and `spec_tests_problem` (G-2, the regression
criterion runs `cd protocol && … go test ./...`) both return `None`. Expected real wall of a passing gate: about 12-15 min.

## Red run (each criterion run by hand on the step-1 tree)

| Criterion | Result | Why |
|---|---|---|
| `lint` | green | no Go change yet |
| `pregate` | green | after the override entry below; before it, `gate.py --base-guard` failed on `scripts/tla-check.sh: gate dependency changed` |
| `spec` | green | spec, CHANGES and README are the step-1 deliverables |
| `tla` | green | 25 verdict lines exactly, as listed |
| `vectors-match-draft` | **red** | `lobby2.json` has 61 cases (want 85), `invite.json` 116 (want 122), the 24 `lobby_reply_v2` ids absent |
| `vectors-go` | **red** | `protocol/cmd/vectors/lobby2_test.go` has no `lobby_reply_v2` decoder; the Go half reports 54 cases not passed |
| `fuzz-reply` | green | `FuzzReplyDecode` exists (it must keep passing on the three-string Hello) |
| `go-named` | **red** | 11 named tests absent: `TestDecideReasonPerCause`, `TestDecideRememberedReason`, `TestCleanNameRule`, `TestAskEndReasonOnTheWire`, `TestNoAnswerIsRemembered`, `TestWindowEndIsNotRemembered`, `TestDeclineMemoryForgetsOldest`, `TestDeclineMemoryOnlyInWindow`, `TestHelloCarriesNameGivenAtOpening`, `TestJoinerShowsNameOrMachine`, `TestNearbyShowsChosenName` |
| `ask-reason-model` | **red** | `TestAskReasonModel` absent |
| `i18n-strings` | **red** | `join.ask.no-answer` and `error.ask-no-answer` absent in both catalogues, `CodeAskNoAnswer` and the generated types absent |
| `ts-named` | **red** | J2n, J3n, J5d absent |
| `go-mutants` | **red** | `internal/invite/pq1d2c4c.mutants.toml` absent (catalogue ids `[]`, want G1-G18) |
| `ts-mutants` | **red** | no `withMutant` tagged U1-U3, J2n and J5d absent |
| `e2e` | **red** | the source check: ASK-4 and ASK-5 are not tests of `ask.spec.ts`, ASK-2 does not assert « n'a pas répondu » is absent |
| `regression` | green (measured above, not re-run as a whole) | the ancestors pass today |

The mutants runner was rehearsed on three throwaway mutants of today's code (catalogue created and deleted): two were
killed by their named tests (one by a plain test, one by a plain test plus a `TestCorpus/<file>/<id>` subtest pattern) and
the equivalent one was reported as surviving, so the runner can pass and can fail.

## Things the code step must know

- `scripts/tla-check.sh` is a gate dependency: the step-1 edit (20 `AskReason*` runs, shard 2/3) needs, and has, an entry in
  `gates/guard-overrides.json` (id `884caa3a…`, decision = the plan). Any further edit of that file changes the hash.
- The vectors are not in `protocol/vectors` at the freeze (they would turn `ci` red); the code step generates them with
  `go run ./protocol/cmd/vectors` and the criteria pin them to `vectors.md`. Pins the draft left open and the gate fixes:
  `context.input_hex` for `lobby_reply_v2`, `remembered` in every `lobby_decide` case, Go-only independent runner
  (`lobby2_test.go`; no TypeScript runner reads `lobby2.json`).
- Mutants killed by vectors in the draft (G5, G8 `lobby-ask-remembered-*`; G14 `rp-hello-name`) live in `internal/invite`
  (`addAsk`, the joiner), which the pure vectors cannot see: the gate names their Go tests instead.
- UI mutants U1-U3 are required structurally (a `withMutant` tagged U1-U3 in J2n and J5d, `.rejects.toThrow`), since the
  draft titles carry no mutant ids.
