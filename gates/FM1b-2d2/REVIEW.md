# FM1b-2d2 and FM1b-2d3 — review before the freeze

Reviewer: Nemotron 3 Ultra (`nvidia/nemotron-3-ultra-550b-a55b:free`, OpenRouter via opencode), a family other than the
author's, read-only on the worktree, one round (method v2, rule 3). Scope: spec BN-5a (§4.10.2) and its CHANGES row,
the BlobArrival model change (property ConcurrentLoserAsked, mutants SettledIsOwned and AskOnSequential, witnesses
ConcurrentLoss and SequentialOverwrite), both gate drafts against the frozen gates/FM1b-2d.toml. Brief and raw answer
archived in `~/inkwell-archive/2026-12-15/`.

## Round 1: ACCEPT, no major

Checked by the reviewer: actor derivation and several actors per device, history compaction, the Byzantine writer,
« none of my values left → overwrite » (only over her unchanged published file), the settle's base rule against a
version arriving in between (atomic in the model), every overwrite path; both mutants are real implementation
mistakes and both witnesses reachable; FM1b-2d2 ∪ FM1b-2d3 carries every FM1b-2d criterion byte for byte except tla
(41 → 45 verdicts); new criteria red for their stated reasons; caps 2340 s and 1560 s.

1. Minor, applied. A Byzantine peer forging a value under one of this device's actors: BN-5a now says such a value can
   only make the question appear; nothing is overwritten or published without her act (the held branch never writes).
2. Minor, set aside. No liveness property that Settle eventually fires: Settle is weakly fair in the model and the base
   rule is a safety rule; a starved settle leaves the claim pending, which BN-5a already holds and asks about.
3. Minor, set aside. Both gates check gates/FM1b-2d/SIMPLIFY.md: the block is one worktree and one diff, the /simplify
   review covers the whole diff including BN-5a, and keeping FM1b-2d's criterion byte for byte is what makes the pair
   strictly stronger.
4. Minor, set aside. A concurrent winner by a device without a DeviceClaim: not a writer under BN-7, and only this
   device's own losing values are sent, so nothing is missed for the person whose file is at stake.

Also checked before the freeze: gate.py's G-1, G-2 and G-3 functions return no problem for either gate; the base guard
passes with the two new entries of gates/guard-overrides.json (scripts/tla-check.sh, the root/Windows skip of
TestBaseSetAtSettle/save-fails, same reason as internal/project/security_test.go).
