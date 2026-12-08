------------------------ MODULE NoSilentLossMutants ------------------------
(* Block NI2b, README "NoSilentLoss": definition overrides of NoSilentLoss's rule operators, one per known silent *)
(* path or over-signal (plan docs/plans/2026-12-08-ni2b-inbound-pause.md, « Model »).                           *)
EXTENDS NoSilentLoss

\* LostNoResync (stream.go:385, P-15 supersede): a session stream lost with its connection while another lives is
\* reopened without ending the epoch (resync=false).
NoResyncOnLoss == FALSE
\* RemoteResetNoResync (stream.go:385): a reset by the peer after the ACK only reopens (resync=false).
NoResyncOnRemoteReset == FALSE
\* Equivalent mutants (no run; replay with the override in a copy of NoSilentLoss.cfg): with X's watcher of its
\* retired streams (WatchRetired), X sees every loss on its own streams of the current epoch, so Y's tail signal only
\* adds a redundant restart within RestartsBounded; NoTailSignal, SignalOnlyWithoutSuccessor and OrderGiveUpSignals
\* explore the whole state space without a violation, SignalOnEndedStream without one of NoSilentLoss (it is run
\* against SignalOnOpen, which it breaks) (2026-12-08).
\* SignalOnEndedStream (the FIN hole of design 2): Y signals on the stream that ended, which X may have closed.
SignalOnEnded(s, l) == {s}
\* NoTailSignal: Y never signals the loss of a stream that has a successor (a moved stream's lost tail).
NoTail(s, code) == FALSE
\* SignalOnlyWithoutSuccessor: Y signals only when the stream that ended has no successor.
OnlyWithoutSucc(s, code) == code # "restart" /\ ~HasSucc(s)
\* GapRestart (inbound.go:215, design 1, design 2's give-up): Y's restart opens a window in which it reads and drops.
Gap == TRUE
\* ParkDrops: a frame Y cannot deliver (park, R-E3, UpWait) is dropped without a signal.
NoDropSignal == FALSE
\* OwnResetUnmarked: the resets X makes in its own restarts carry a plain code: Y reads them as losses (ping-pong).
Plain == "plain"
\* OrderGiveUpSignals: giving up the order after ReorderWait signals (over-signalling).
ExpireSig == TRUE
\* SignalLatestOnly (the plan's first text, found by the model): Y signals only on its latest accepted open stream;
\* a stale opening that reached Y after a newer one takes the signal, which X ignores.
LatestOnly(s, l) == IF l = <<>> THEN {} ELSE {l[Len(l)]}
\* RetiredUnwatched (the plan's first text, found by the model): a RESTART on a stream X retired after a move is not
\* read: Y signalled its latest accepted stream while X's move stream was opening; X swapped and FINed it first.
Unwatched == FALSE
\* SigSpins: X's watcher keeps a RESTART it ignores (on a stream of an older epoch) and handles it again for ever.
Spins == FALSE
=============================================================================
