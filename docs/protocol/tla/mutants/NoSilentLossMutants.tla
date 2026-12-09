------------------------ MODULE NoSilentLossMutants ------------------------
(* Blocks NI2br and NI2bw, README "NoSilentLoss": definition overrides of NoSilentLoss's rule operators, one per   *)
(* silent path, forgotten retry or restart loop of the rule « whoever sees a loss restarts its own session », and *)
(* one per second epoch, unanswered arrive or rejected candidate of « one epoch per connection » (§9.3).          *)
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
\* WelcomeIgnored (NI2br finding 1, kept for NI2bw): a retried arrive whose acceptance dropped held data is answered by
\* a welcome (no own restart of the dropper), which ends no epoch: the peer never sends the dropped change again.
WelcomeAnswer == "welcome"
\* WelcomeResets (today's code, NI2br's rule, WailsNetworkAdapter.ts:672): a welcome from an announced peer ends its
\* epoch, and a late retried arrive is answered by a welcome. On a simultaneous open each side lives a second epoch
\* (OneEpochPerOpen); WelcomeResetsBound: that #gone is charged to no restart, a third one (RestartsBounded, §8.7.3).
Restarts == TRUE
\* AnnounceOnSend: the peer is announced as soon as our own arrive is sent, before any answer. Safe for NoSilentLoss (the
\* crossing arrive then ends that epoch), caught by OneEpochPerOpen: two epochs in one round.
Eager == TRUE
\* LostWelcomeNoRetry: an own restart sends no new arrive while one is unanswered (« the welcome will come »).
NoRearrive == FALSE
\* ResetBare (today's code, #scheduleReset): the end of a cooldown sends an arrive even when the other is announced again,
\* from a live epoch; the other drops the data it held of us, answers welcome, which ends nothing, and we never send
\* again. Reached only when the side that cools down also writes: run on the symmetric constants (NoSilentLossSym).
Bare == FALSE
\* AwaitNoCross (the candidate of the NI2bw brief, rejected): an arrive that crosses our own is answered but the peer
\* is announced only on its welcome, which ends no epoch; every other rule as adopted (the wait alone deadlocks).
Strict == "strict"
\* AwaitKeep, AwaitKeepSupersede (scratch runs of the plan, rejected candidate): the peer announced on the crossing
\* arrive, the wait kept until a welcome, which then ends no epoch; with or without the kept arrive superseded by an
\* accepted welcome.
Keep == "keep"
Supersede == TRUE
\* Equivalent mutants (no run; replay with the override in a copy of NoSilentLoss.cfg), whole state space without a
\* violation (2026-12-08): SenderNoResync (SenderSeesLost <- NoSender: the receiver sees the reset of a failed write
\* too; the same held for every LoseCur path before the sender's restart there was dropped) and
\* GapRestart (GapOnRestart <- Gap: what the window drops is the other side's older epoch, which the restart's arrive
\* ends, or a handshake the arrive replaces).
NoSender == FALSE
Gap == TRUE
=============================================================================
