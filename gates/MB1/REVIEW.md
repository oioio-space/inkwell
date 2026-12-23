# MB1 — reviews

## Specification

Reviewer: Claude Opus 5.5 (high), blind, as an Orca worker

Round 1 REVISE: the cause (IV-3 supersede before `Budget.Reserve`) is right and not exploitable, F1-F5 die for the
stated reasons, but the cited repro was confounded (Carol's Add grows Bob's Welcome, so it served 1 even under F1), the
1-in-300 rate sentence was wrong, §8.2.1 was not quoted for member Asks, `TestNewerRequestSupersedes`'s wall-clock poll
had no block, and TestMB1_2 could run in synctest. Re-check: the discriminating repro (Carol's signature fails: main
serves 1, F1 serves 2, 10/10 each) replayed, F1-F5 with -v, race x20 of the four tests (80/80), witness criteria and
G-1..G-4; MB2 confirmed against Invitation.tla (Supersedes only in the Redeem branch) and filed, MB3 filed.

Verdict: ACCEPT

Reviewer: Codex gpt-6-luna (high), blind, as an Orca worker

Round 1 REVISE: F4 was read as keeping the decision-time reservation, so not modelling the defect. Re-check: the F4
replacement deletes `b.missing += want`, and the mutant log shows the intended assertion failure; the corrected repro,
schedule explanation and F1-F5 evidence resolve the findings.

Verdict: ACCEPT
