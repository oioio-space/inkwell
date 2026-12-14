# FM1b-0 — /simplify

Reviewer: Claude Opus 5.5 (integrating session). Two Sonnet review agents read the block's diff: one for reuse and
simplification, one for efficiency and altitude. Opus triaged their findings, and the model's author (formal-modeler,
Opus) applied them (2026-12-14).

## Applied

- **Altitude, one rule for the publish race.** The check-then-rename window exists for every projection write, text
  or blob, not only for blobs. The rule now lives once in spec §14 (point 8): recheck the file, then publish by an
  exchange that keeps the replaced file when it is not Inkwell's own. BN-10 points to it and adds only that a blob
  cannot merge, so an outside edit is held. The plan's FM1b-2 row asks for one primitive for `WriteProjectionAt`,
  `WriteBack` and `WriteBlob`.
- **Altitude, one banner rule.** Spec §4.10.1 states it once: a node whose projection would overwrite a file Inkwell
  does not own goes through the ED-14 banner, whatever the node kind. « Garder le mien » and « Prendre la leur » are
  defined there. BN-5 and BN-8 point to it.
- **No code notes in the protocol spec.** The « Aujourd'hui… » notes, with file:line references to present bugs, are
  now a list of code gaps G1 to G6 in plan §3.1. They cite function names, and each is assigned to FM1b-1 or FM1b-2.
- **Repetitions.** The empty-hash size check lives only in BN-9. BN-3 points to FD-4. Mutant names appear only in the
  README table. « Not covered » lives only in the model header, which names FileDocs' `NoClobber` and `UserFileKept`.
- **Model efficiency.**
  - The unread `aside` counter is dropped.
  - `first` is replaced by `tried = {}`, and the header's ghost list is corrected.
  - ByzHolder uses true sizes only: forged sizes are BlobArrivalByz's case.
  - The mutants run on trimmed constants.
  - Two comments that had been swapped are back in place.
  - Result: ByzHolder went from 1 316 424 to 608 500 distinct states, and the 24 runs from 81 s to 43 s, each mutant
    still caught by its property.

## Set aside

- **Run ByzHolder for safety only:** it would lose the liveness check with an unfair holder.
- **Encode `seenAt` in the publication phase:** optional, no state saving measured.
- **Share the ED-14 actions with FileDocs.tla by `EXTENDS`:** it would pull in the whole model (75 KB). The model
  header names its FileDocs counterparts instead.
- **Constants repeated across the configurations:** TLC configuration files have no include. This is the repository's
  convention.

## Verified

After the fixes: the 24 BlobArrival verdicts (3 sound, 16 mutants, 5 witnesses), the full `mise run formal` (684
verdicts, 77 s), the gate's `spec` and `vectors` criteria, and `mise run inventory`.
