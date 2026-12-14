------------------------ MODULE ProjectionWriteMutants ------------------------
(* MUTANTS (README.md, ProjectionWrite): broken versions of spec §14 point  *)
(* 8 (plan docs/plans/2026-12-14-fm1b-blobs-on-join.md §8.2) that the model *)
(* must reject. Each mutant config overrides exactly one rule of            *)
(* ProjectionWrite ("Rule <- Mutant"); the sound module is never edited.    *)
(* The witness configs override nothing.                                     *)
EXTENDS ProjectionWrite

\* NoRecheck (step 2): no comparison after the temporary is written.
NoRecheckRule(f, w) == TRUE
\* PlainRename (step 3): the publication replaces rel and keeps nothing of it.
Discard == FALSE
\* RemoveUnjudged (step 4): the displaced file is removed without being judged.
Unjudged(f, w) == TRUE
\* ReplacingFallback (step 3): the fallback's second rename replaces rel.
Replacing == FALSE
\* JudgeOnExistOnly (step 3): only ErrExist on the fallback's second rename recovers the old file.
ExistOnly(e) == e = "exist"
\* NoMark (step 1): the mark is saved after the exchange.
MarkAfter == FALSE
\* ExchangeBeforeMarkDurable (step 1): the mark is written but fsynced only after the exchange.
MarkVolatile == FALSE
\* SettleRemovesHers (settlement): every swap file is taken for Inkwell's and removed.
RemoveHers == FALSE
\* BlindRollForward (settlement): the record takes whatever bytes rel holds.
Blind(f) == IF f # None THEN f ELSE rec
\* NoSettle (open): the marks are not settled at open.
NoSettleRule == FALSE
\* Win1177NothingMoved (Windows): 1177 read as « nothing moved »: the temporary removed, the mark cleared.
NothingMoved == FALSE
\* ClearMarkBeforeKept (step 5): the mark is cleared while a displaced file is still in the swap folder.
AlwaysClear(t, a) == TRUE
=============================================================================
