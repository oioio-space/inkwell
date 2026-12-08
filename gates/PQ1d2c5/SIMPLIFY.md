# Diff: main..PQ1d2c5 (worktree inkwell-PQ1d2c5, uncommitted diff and untracked files)

Reviewer: Opus 5.5 (integrator), 2026-12-08. Gate: `gates/PQ1d2c5.toml` (frozen, unchanged). Implementation: Sonnet
(go-dev), reviewed by Opus. Out of scope: `docs/protocol/tla` (formal-modeler, verified separately by `mise run formal`).

## Review history before this pass

- **Code review round 1.** Two reviews: DeepSeek V4 Pro as an Orca worker, and the Opus security-auditor.
  - Blocking: the transport did not check membership. A non-member whose key matched got its sync and bulk streams
    ACK'd, and its queued frames were delivered after it was admitted.
  - Blocking: the probe was answered on relay-server connections.
  - Plus deadcode, M7 and M9 anchoring, a vacuous lobby test, and minor points.
  - All fixed: `Expect.Member`, `dropQueued`, the Relay-only outbound probe, a deadcode baseline with the ADR 0034
    reason, real anchors, and a real lobby request.
- **Design conflict found by the fix.** The membership gate made every cross-project join fail under P-16's
  refuse-and-close.
  - New rule: a refusal for membership is a reset with code `0x494B0001` that closes nothing; the opener parks and is
    re-armed only by events.
  - Designed by architect (Opus).
  - Cross-family review by DeepSeek, two rounds. Round 1 raised deadlocks and a missing timer; they were answered with
    the evidence of the process restart in `join.go`. Round 2: nothing blocking.
  - Recorded in `docs/plans/drafts/pq1d2c5/not-member.md` and `docs/autonomous-decisions.md`.
- **The TLA model found a lost wake-up** (CloseScope MP2). Fixed with `rearmGen`, in the code and the spec.
  - The re-arm generation advances only on events that can change the refuser's answer (an expectation change, an
    accepted stream). A new connection does not advance it, because it leaves the refuser's membership unchanged.
- **Code review round 2.** DeepSeek: fit to merge. Opus: no blocking finding. Three important points were fixed:
  - §8.8.10 published in `docs/protocol/spec.md`;
  - §8.7.3 step (2) aligned with the code, membership before places;
  - a lost wake-up on the local refusal.

  Five minor points were fixed too (one wake-up per event, the drop window in `Expect`, the opening counter,
  re-judgement counting, pruned figures), plus DeepSeek's N1 and N2. Each fix comes with a test that fails without it.

## /simplify (four parallel reviews: reuse, simplification, efficiency, altitude)

Applied:
- **One refusal path for membership** in `openOut`: the local and remote cases differ only by parking, so the
  lost-wake-up rule now lives in one place.
- **One R-E1/R-E3 core** (`judgeConnLocked`). `gateLocked` and `whileLive` are thin callers, and one helper,
  `rejudgeLocked`, sets the flag and counts. This replaces `countRejudgeLocked`, a helper that existed only to keep an
  anchor unique. Mutant anchors M3, M8, M9 and M10 were moved; all 17 are still killed.
- **Shared record operations** `Expect.IsZero`, `Equal` and `Removes` in `protocol/linkproof`, used by the node, the
  reference `Scope` and the app. Before, the rule « a change removes a right » existed in two copies that could drift.
- `scopeKind` is now an alias of `linkproof.ScopeKind`.
- **One lock section per stream** (`awaitGate`, `readLink`). `linkKey` now reads the key under the lock.
- Removed seams: `scopeRefused`, whose comment named a function that no longer exists; `logger()`; `first()` and the
  variadic `pushLocked`; the `afterStore` wrapper. `probeRuns` moved to `export_test.go`.
- `dropQueuedLocked` returns early when nothing was closed.
- `Node.Expect` treats an equal record as no change for openings. The app's `sent` shadow map is gone; a `told` set
  remains so the app can clear a leaving peer.
- Test helpers replace copies:
  - `strangerOpts`/`admitNone` for the five adapted stranger tests;
  - `expectConnected` instead of two inline sleep loops;
  - one `refusalNode` builder;
  - `sessionWithin`, `awaitSettled` and a folded `servedWithin`.

Dismissed, with reasons:
- **Efficiency items.** These are: a per-peer connection map instead of the sort in `connsLocked`, a cached verdict
  per connection on the frame path, an atomic fast path in `rearmAfterAck`, and batched `Links` locking.
  - None comes with a measured cost. `internal/transport/p2p` is not in `HOT_PATHS`, and `Expect` runs once per
    membership change.
  - A cached verdict would add a second copy of the gate's decision in security code that has just been reviewed.
  - To be reconsidered only with a benchstat measurement (« Performance mesurée »).
- **Replacing `rearmGen` with a bool.** The generation also makes « one wake-up per event » checkable in the tests;
  the gain would be cosmetic.
- **Embedding the scope fields of `transport.Link`.** That changes the bridge mapping and the envelope layout, which
  is outside this block's diff.
- **Removing `Options.ExpectMembers`.** Production sets it in one place (`internal/app/node.go`). About 20 transport
  test files use `Admit` as the membership source, so removing it means rewriting the transport tests, not cleaning
  this diff. It is a test-only seam, documented as such.
- **The two-connection CloseScope Park config** (over 5 min). The code offers on every kept connection
  (`offerOpenings` walks `connsLocked`), which the reviews confirmed. `TestOfferOpeningsOneWakeUpPerEvent` covers two
  connections.

## Notes

- **rapid failure file.** An untracked failure file, left by an earlier red run, made rapid report 201 checks. It was
  removed. No tracked file under `testdata/rapid` was touched (`git ls-files -d` is empty).
- **Guard overrides.** Three entries, each bound to exact content, all citing `docs/plans/2026-12-07-pq1d2c-switch.md`:
  - `lobby2_test.go`: the two new tests' contexts;
  - `scope_model_test.go`: rapid's precondition skip;
  - `scripts/tla-check.sh`: seven new runs, outside the frozen gate's pattern.
