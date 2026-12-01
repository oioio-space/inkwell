------------------------ MODULE AdmissionHoldMutants ------------------------
(* MUTANTS (README.md, AdmissionHold): broken admission and indicator rules *)
(* the model must reject. Each mutant config overrides one name of          *)
(* AdmissionHold with one of these (TLC definition override,                *)
(* "Name <- Mutant"); the sound module is never edited. Witness configs use *)
(* the sound definitions and name an invariant the sound model must violate.*)
EXTENDS AdmissionHold

\* M-DropUndecided: today's rule (admission.ts parsePeerMessage): a document not in
\* the current set is dropped as « invalid peer message », even while the set loads.
NeverUndecided(m) == FALSE

\* M-JudgeEarly: the held queue is judged when the root is loaded (the loader's
\* drain on repo.find(root)), before the root's variants are read into the set.
JudgeAtRootLoad == phase # "loading"

\* M-NeverJudge: the held queue waits for a judgement that never comes.
NoJudge == FALSE

\* M-DirectDeliver (review finding 2): the receive path checks only `ready`, not the
\* pair's queue: once V's handle is ready, a newer frame for V is delivered before
\* the held older one the drain has not reached yet.
NeverBehind(m) == FALSE

\* M-HoldUnbounded: everything undecided is held, with no bound.
AlwaysFits(m) == TRUE

\* M-NoCountBound (review finding 1): no per-peer count; only per document and bytes.
AlwaysRoom == TRUE

\* M-NoByteFloor (review finding 1): a message is charged its payload only, so
\* zero-byte messages (doc-unavailable, an empty sync) cost nothing.
PayloadOnly(m) == m.sz

\* M-FailNeverSettles (review finding 5): a root load that fails leaves the set loading.
StillLoading == "loading"

\* M-EpochNoRestart (review finding 6): an epoch change clears the queues but keeps
\* the sync session, whose state already has equal heads.
NoRestart == FALSE

\* M-JudgeAdmitsAll: a held message is delivered whatever its document.
AdmitsAll(m) == TRUE

\* M-SkipUnheard: the symptom silenced, not the cause: a document « nothing heard »
\* no longer keeps « checking » once some other document was heard.
SkipUnheardState(n) ==
  LET l == Out(n)
      K == {d \in Tracked(n) : heard[l][d]} IN
  CASE ~up \/ (n = G /\ ~gAnn) -> "offline"
    [] K = {} \/ \E d \in K : doc[n][d] = {} -> "checking"
    [] \E d \in K : ~(their[l][d] \subseteq doc[n][d]) -> "behind"
    [] \E d \in K : doc[n][d] # their[l][d] -> "sending"
    [] OTHER -> "synced"
==============================================================================
