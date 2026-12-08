# NI2br: reviews before the freeze

## Cross-family review, round 1 (2026-12-08)

Reviewer: NVIDIA Nemotron 3 Ultra (free, through opencode; `scripts/review-or.py` refuses free endpoints that may log
prompts, and the repository is public, so nothing unpublished was sent). Bundle: plan, gate, `NoSilentLoss.tla`/`.cfg`,
the spec and CHANGES diff, `WailsNetworkAdapter.ts` 400-700, `admission.ts` 330-390. Full text:
`review-nemotron-round1.md`. Triage by the integrator (Opus), fixes by the formal-modeler (Opus):

| # | Finding | Verdict | Action |
|---|---|---|---|
| B1 | the sound run checked today's retry (`RetryRearm == "never"`), not the adopted re-arm | accepted | base model uses `"kept"`; mutant `RetryEarly` overrides back to `Never` and is caught; `NoSilentLossRearm` checks the re-arm on a clock that is not monotonic |
| B2 | `LoseCur` made the sender owe a restart on paths where the design drops it | accepted | split: `LoseCur` (supersede, connection lost while another lives, reset after the ACK) restarts the receiver only; `WriteFail` keeps rule L's sender restart; removing even that still passes (218,706 states), kept as a note |
| M3 | the gate pinned the `"never"` line | accepted | the tla criterion pins `RetryRearm == "kept"` |
| M4 | no NI2br-named test of the sender's restart on a failed write | rejected | rule L's restart predates the block and its code does not change; `regression` runs every test of `internal/transport/p2p` |
| M5 | `RDrop` restarts even when the peer has no other connection | accepted as a comment | the last-connection case is `Depart`, which the model already explores |
| m6 | the spec criterion matches Markdown bold | rejected | the criterion checks frozen text; a change of that text must change the gate anyway |
| m7 | two TS mutants name the same test title | rejected | each mutant runs on its own and must turn that test red; one test may catch two defects |
| m8 | `HoldOverflow` counts an own restart without `owed` | rejected | `owed` is a pending `Node.Resync`; the adapter repairs a hold overflow without it; the variable's comment now says so |
| m9 | the plan used one label for three loss paths | accepted | the plan's table follows the split of B2 |

After the fixes: 18 runs pinned by the gate pass (`NoSilentLoss` and `NoSilentLossRearm` 291,877 states each, depth 29);
the tla criterion's cap raised from 300 to 420 s (247 s measured under load). A second round was not run: every
accepted finding is a model or gate line now checked by TLC or by the gate itself.
