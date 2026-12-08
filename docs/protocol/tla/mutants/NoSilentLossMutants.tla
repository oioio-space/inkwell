------------------------ MODULE NoSilentLossMutants ------------------------
(* Block NI2br, README "NoSilentLoss": definition overrides of NoSilentLoss's rule operators, one per silent path, *)
(* forgotten retry or restart loop of the rule « whoever sees a loss restarts its own session ».                *)
EXTENDS NoSilentLoss

\* NoGoneOnArrive: an arrive from an announced peer is answered without #gone (the other side keeps its sentHashes).
NoGone == FALSE
\* TailNoRestart: the receiver does not restart on a stream that ended without its FIN (a moved stream's lost tail).
NoAbrupt == FALSE
\* DropNoRestart: the receiver does not restart on a frame it dropped (R-E3's dropQueuedLocked, scope.go:327).
NoDropRestart == FALSE
\* RetryForgotten: an arrive past the budget is dropped, not kept for the retry.
NoStore == FALSE
\* RetryEarly (today's code): the retry's timer may fire before a token is back (admission.ts keys its bucket on
\* Date.now, a wall clock that may step back while setTimeout's 20 s run), pending() fails and, the timer not re-armed
\* (Never), the kept arrive is never retried. Early alone is the sound run NoSilentLossRearm.
Early == TRUE
Never == "never"
\* RetrySpins: the retry runs as an interval never cleared (setInterval for setTimeout), with nothing kept.
Spin == "always"
\* ArriveAnswersArrive: an accepted arrive is answered by an arrive (ping-pong).
AnswerArrive == "arrive"
\* RestartVisible: an own restart ends its replaced stream abruptly (a reset), which the other side sees as a loss.
Visible == TRUE
\* WelcomeIgnored (today's code, WailsNetworkAdapter.ts:658): a welcome from an announced peer is ignored.
Ignored == FALSE
\* Equivalent mutants (no run; replay with the override in a copy of NoSilentLoss.cfg), whole state space without a
\* violation (2026-12-08): SenderNoResync (SenderSeesLost <- NoSender: the receiver sees the reset of a failed write
\* too; the same held for every LoseCur path before the sender's restart there was dropped) and
\* GapRestart (GapOnRestart <- Gap: what the window drops is the other side's older epoch, which the restart's arrive
\* ends, or a handshake the arrive replaces).
NoSender == FALSE
Gap == TRUE
=============================================================================
