# FM1b-5 — review before the freeze (gates FM1b-5a, FM1b-5a2, FM1b-5b)

Reviewer: Nemotron 3 Ultra (`nvidia/nemotron-3-ultra-550b-a55b:free`, OpenRouter via opencode), a family other than the
author's, read-only on the worktree, one round (method v2, rule 3). Scope: spec BN-12, BN-13, BN-14 and the BN-11
amendments (« Annuler » revives first, going back ends a pending « Annuler », a lost write judged again), CHANGES and
TO-1; the BlobArrival model change (configuration BlobArrivalRestore, properties OwnWriteHeld and OwnWriteTrueSize,
QuestionOnlyOnDivergence's ghost corrected, eight mutants); the three gate drafts. Brief and raw answer archived in
`~/inkwell-archive/2026-12-16/`.

## Round 1: ACCEPT, no major

Strongest objection: a Byzantine writer can flood the BN-14 activity list and toasts by replacing files quickly.

| # | Finding | Decision |
|---|---|---|
| 1 | minor: no per-peer rate limit on BN-14 notices | Set aside. A writer who can replace files at will can already disturb the project far more than by notices (every replacement is a real write, bounded by BN-6's quota and G's guard); BN-14 already coalesces to one toast per update. A throttle would hide real replacements from the person they concern. Writers are trusted to the role they were given; removing a hostile writer is the membership list's job. |
| 2 | minor: MaxRestores = 1 in the model, the UI allows several restores in a row | Set aside. Successive restores are independent instances of the same guarded step (each re-reads the winner); MaxRepl = 2 already reaches A→B→A, and TestRestoreABARewrites plus FM1b5-E2E-1 (two replacements, back to the first, then « Annuler ») exercise the sequence on the real code. A second restore multiplies the state space without a new interleaving class. |
| 3 | minor: QuestionOnlyOnDivergence relies on ConcLoss after the ghost correction | No change; the reviewer judged the change a correction, not a weakening, and it is explained in the model and the README. |
