# Freeze of gates/FM1b-4f3b.toml — measures and red-for-the-right-reason

Tree: worktree `inkwell-FM1b-4f3b` on main 1859d047, with step 1 done (spec BN-8/BN-10, CHANGES, `BlobArrival.tla`,
`BlobArrivalRemove.cfg`, mutants `ReleaseKeepsDone`, `RewriteUnreleased`, `AbsentExchanged`, README, `tla-check.sh`)
and no code. 2026-12-20, machine otherwise idle, each criterion run alone with `INKWELL_FORMAL_NO_CACHE=1
INKWELL_TEST_NO_CACHE=1`.

## Rules G-1, G-2, G-3

`deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem`: `None` each. Caps sum to 2 630 s <= 2 700 s
(max_minutes 45).

## Measures (each at most half its cap)

| Criterion | Cap (s) | Measured | Verdict now |
|---|---|---|---|
| pregate | 90 | 25.9 s cold (arch 24.7 s), 6.3 s warm | green, once `gates/guard-overrides.json` has the entry for `scripts/tla-check.sh` (id bee694e4…, the final script, added with the freeze; before it the base guard failed « scripts/tla-check.sh: gate dependency changed », as FM1b-5a's freeze) |
| spec | 20 | 0.1 s | green on the final spec: BN-8's three rows, the unsafe-folder and ErrBlobMoved sentences, BN-10's scope, « 6 configurations, 41 mutants, 13 témoins » with HeldReleasedOnRead, the CHANGES D1 row, five README mutant rows; expected text in the NEED, GONE, CHANGES and MUTANTS lists at the top of its script |
| structure | 20 | 0.0 s | **red**: `Files` has `written`, `held`, `unsafe`, `outdated` (four `map[string]blob.Ref`), `type placed` declared, no `pathMark`/`pathState`, no `dueAt` (today `pump` reaches `dueLocked` and `materialize` filters with `waitingLocked` only: two predicates, the D1/D4 defect; the check requires the one `dueAt…` called inside both `pump` and `materialize`, directly or through one helper), no `internal/app/fm1b4f3b_test.go` (TestOnePathStateMachine must read `BlobState` after its `rt.Repeat`), no `internal/app/fm1b4f3b.mutants.toml` |
| protocol | 100 + 10 | 36.7 s | green (2 866 tests) |
| tla | 600 + 10 | about 265 s (598 s for the 60 BlobArrival runs at 4 workers, less `BlobArrivalByzHolder`'s 333 s; spec/model agent's measure on the final model) | green; checked here: the 54 mutant and witness pairs equal `scripts/tla-check.sh`'s registry, its six sound runs are these five plus tla-byzholder, and the new lines print exactly `✓ BlobArrivalRemove: no error (exhaustive, liveness checked)`, `✓ BlobArrivalHeldGoneKeepsHeld: violation detected (HeldReleasedOnRead)`, `✓ BlobArrivalHeldVisibleKeepsHeld: violation detected (HeldReleasedOnRead)` (and the three earlier new mutants); 5 + 41 + 13 = 59 lines expected |
| tla-byzholder | 700 + 10 | 333 s (same measure) | green |
| go-named | 120 + 180 + 10 | 8.6 s (the 13 earlier guard tests with `-race`); the rapid run not measurable before the test exists | **red**: the five FM1b4f3b tests (and -1's subtests gone, visible) absent (the rapid run: « flag provided but not defined: -rapid.checks », internal/app does not import rapid yet); every guard passes |
| go-suite | 30 + 30 + 60 + 300 | 118 s for the closure of `./internal/app` (5 packages, owners simulated as `./internal/app`) | red now only because no Go file changed yet (« ./internal/app not derived »); green on this tree once files.go changes |
| go-mutants | 150 | not measurable (no catalogue); estimate from old-mutants: about 2 s per mutant, 8 mutants (heldvisiblekept added, the Go twin of HeldVisibleKeepsHeld, killed by FM1b4f3b-1/visible) | **red**: `internal/app/fm1b4f3b.mutants.toml absent` |
| old-mutants | 150 | 59.2 s | green: the 34 earlier mutants on files.go killed by their named tests |
| old-anchors | 20 | 1.4 s | green: 602 anchors in 60 catalogues found once, none moved |
| simplify-report | 20 | 0.0 s | **red**: SIMPLIFY.md and REVIEW.md absent |

No time above half its cap. `old-mutants` (59 s of 150) and `tla` (271 s of 600) are the closest; a run past half re-splits,
a cap is never raised.

## Notes for the implementer

- The rapid machine runs with `-args -rapid.checks=300` under `-race`, cap 180 s. Stand-in measured through
  `heavy.sh` with `-race`: `TestAskAnswerModel` (internal/invite, an `rt.Repeat` machine that builds a project with
  signed lists per check) 3.9 s wall at 100 checks, 4.8 s at 300 (test time 2.2 s and 4.4 s). The cap leaves room for a
  Files machine about 18 times heavier per check (a temporary project and disk writes) within half the cap. The
  implementer reports the real time of `TestOnePathStateMachine` at 300 checks with `-race` at the first green run; above
  90 s (half the cap) the block re-splits, nothing is lowered or raised.
- `outdatedlate` and `markstale` are killed by `TestOnePathStateMachine` at rapid's default 100 checks (go_mutants
  passes no flags): the machine must reach both reliably. A kill writes a fail file under `internal/app/testdata/rapid`;
  go-mutants removes only the files its own run created.
- A mutant the one-map design makes equivalent may leave its catalogue only with a line `Retired <catalogue> <id>:
  <reason>` in SIMPLIFY.md (old-mutants, old-anchors).

## Superseded by gates/FM1b-4f3b2.toml (2026-12-20)

At implementation, `old-anchors` failed on fm1b2d-undo UB4 alone. The gate took UB4 for a mutant killed by
Playwright, but it is killed by Go (`TestReaderOutsideEditHeld`), and the design rewrites the `SetAside` line it
anchored. The copy adds UB4 to `old-mutants` and to `old-anchors` (REPLAYED); nothing else changes. On the
implemented tree both criteria pass: 35 earlier mutants killed, 602 anchors found once, 11 moved and replayed.
Decision: `docs/autonomous-decisions.md`, 2026-12-20.
