# MB2 — blind reviews

## Specification

Two rounds on the bundle (revised §8.2.1 passage, CHANGES entry, the model diff of Invitation.tla with S13 and MI22,
gates/MB2.toml, FREEZE.md); full reports in the reviewer's file (round 1 and « Round 2 » section).

- Round 1, REJECT, three MUST-FIX, all verified and applied: (1) G-1, the caps summed to 2820 s past max_minutes
  (tla capped 1200 after measurement, sum 2520); (2) G-2, spec.md changed with no protocol-module tests (criterion
  `protocol` added); (3) the revised sentence read as a closed list and left out a stranger's Ask a person accepted,
  which Host.lock also supersedes — the sentence now states the criterion (the admission lock, its three waiters,
  the stranger's Ask excluded before the accept). SHOULDs applied: IV-3's opening and §8.2.5's machine name a
  member's Ask; the tla criterion pins the five sound exhaustive lines and the 101-run count; the structure criterion
  pins MI22's constants equal to InvitationAsk.cfg with the one override; README rows refreshed, TestMB1_1 named in
  the « Not covered » sentence; ghost comments say « decided » only.
- Round 2, REJECT on one word, verified with the reviewer's Go probe and the code (addAsk is reached only when the
  requester's role is 0): « Un Ask d'un pair … reçoit 3 Busy » overclaimed — a device whose Ask waits can redeem a
  ticket and its next Ask gets the Welcome (IV-2). « pair » put back to « inconnu » in spec.md and in the gate's spec
  literal; the MI22 constants check also hardened (comments and spaced values); README's run counts 53/29. The
  reviewer: « With the one-word fix applied exactly, I have no objection left to the freeze and need no third round. »

Verdict: ACCEPT
Reviewer: blind Orca worker (Claude Opus 5.6, effort high), rounds 1-2, 2026-12-23

## Code

One round on the witness diff (model, configs, mutant, registration, guard override, SIMPLIFY.md) against the frozen
specification and gate; six IV1 models rerun by the reviewer without the cache (all as expected), the guard-override
id recomputed (it matches). No MUST-FIX, no defect in the model, configs or mutant. Three documentation SHOULDs, all
verified and applied: the Invitation-family run count recounted (48: 6 sound, 26 mutants, 16 witnesses — the `^IV1`
filter also selects `IV1Code*`, `IV1PQLink*` and `IV1PQMember*`, 101 in all), the `IV1Redeem` and `IV1Reinvite` rows
set to the logged counts with S13, SIMPLIFY.md's claim made exact.

Verdict: ACCEPT
Reviewer: blind Orca worker (Claude Opus 5.6, effort medium), 2026-12-23
