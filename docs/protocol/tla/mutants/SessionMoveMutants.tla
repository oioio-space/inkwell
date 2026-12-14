------------------------- MODULE SessionMoveMutants -------------------------
(* MUTANTS (README.md, SessionMove): broken versions of rule H-21 (spec      *)
(* §8.6) of plan docs/plans/2026-12-14-ni5-session-move-liveness.md §5 that  *)
(* the model must reject. Each mutant config overrides exactly one rule of   *)
(* SessionMove ("Rule <- Mutant") with the constants of SessionMove.cfg; the *)
(* sound module is never edited.                                             *)
EXTENDS SessionMove

\* OneShot (H-21 retry): no attempt after an abandoned move, the code before NI5.
NoRearm == FALSE
\* CircuitNoRetry (H-21, « ou vers le circuit gardé de H-15 »): an abandoned H-15 move arms no timer.
NoCircuitRearm == FALSE
\* NoRetireTrigger (H-21, « à la fin ... d'un retrait »): the end of a retirement triggers no direct move.
NoRetireKick == FALSE
\* NoBackoff (H-21 backoff): an abandoned move is retried at once.
AtOnce(n) == {0}
\* NoReset (H-21 reset): a new direct connection does not reset m.
KeepM(k) == k
\* TwoMoves (H-21 one move per peer): no in-flight guard.
AnyInFlight == TRUE
\* MoveEvent (§8.7.4, §8.7.5): an abandon emits PeerDown.
EmitDown == TRUE
\* RetryWithoutDirect (H-21 stop condition): the retry timer fires after the direct connection closed and still
\* opens.
NoRecheck == TRUE
=============================================================================
