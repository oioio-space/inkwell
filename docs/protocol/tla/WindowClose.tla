----------------------------- MODULE WindowClose -----------------------------
EXTENDS Naturals, FiniteSets

CONSTANTS Windows, Attempts, Environment, Fault
VARIABLES win, phase, attempt, targets, expired, permits, view, cause

vars == <<win, phase, attempt, targets, expired, permits, view, cause>>
NoCause == [kind |-> "none", from |-> 0, stale |-> FALSE]
Init ==
    /\ phase = "idle"
    /\ attempt = 0
    /\ targets = {}
    /\ expired = FALSE
    /\ permits = {}
    /\ view = FALSE
    /\ cause = NoCause
    /\ win = [w \in Windows |-> [
           typed |-> 0, disk |-> 0, live |-> Environment # "crashed",
           held |-> FALSE, cut |-> 0, saved |-> 0, ack |-> 0, goodbye |-> FALSE, pending |-> 0, hung |-> FALSE,
           stale |-> 0, staleState |-> "none",
           launchPending |-> TRUE, result |-> "open", closedAttempt |-> 0, consentAttempt |-> 0
       ]]

Active(w) == phase = "drain" /\ w \in targets
OpenWindows == {w \in Windows : win[w].result = "open"}
Ready(w) ==
    LET s == win[w] IN
    s.held /\ s.live /\ s.ack = attempt /\ ~s.launchPending

Type(w) ==
    LET s == win[w] IN
    /\ w \in OpenWindows /\ s.live /\ s.typed < 2
    /\ (~s.held \/ (Fault = "typeWhileHeld" /\ Active(w)))
    /\ win' = [win EXCEPT ![w].typed = @ + 1]
    /\ UNCHANGED <<phase, attempt, targets, expired, permits, view, cause>>

\* A transaction targets one native window or all open editors on quit.
\* A retry uses the same scope and a new attempt. The save/close ACKs keep
\* their original attempt number so a stale-ACK fault can be observed.
\* While a failed attempt is current, the coordinator vetoes every other close request
\* (requestWindow, requestAll): the notice is left only through its own dialog, so a retry
\* needs the notice presented (W-6, WC1h).
Request(group) ==
    /\ (phase = "idle" \/ (phase = "notice" /\ group = targets /\ (view \/ Fault = "retryWithoutNotice")))
    /\ group # {} /\ (Cardinality(group) = 1 \/ group = OpenWindows)
    /\ (Environment = "mixed" \/ group = Windows)
    /\ group \subseteq OpenWindows /\ attempt < Attempts
    /\ phase' = "drain" /\ attempt' = attempt + 1 /\ targets' = group
    /\ expired' = FALSE
    /\ win' = [w \in Windows |-> IF w \in group
               THEN [win[w] EXCEPT !.held = FALSE, !.goodbye = FALSE] ELSE win[w]]
    /\ cause' = NoCause /\ view' = FALSE
    /\ UNCHANGED permits

\* The hold starts the write of its cut (`pending`, the attempt of its own write, 0 once stored or
\* with nothing to write; `hung` once the environment stalls it for good) and still awaits every
\* write in flight: an earlier attempt's write that no abort cancelled becomes `stale` (one is
\* kept: Attempts = 2 allows no more), its state `staleState` ("hung" if it was stalled).
\* WC1h, H2: a stale save's failure is excused only once a later save of the same document, which
\* the hold's own save is, has succeeded (see StaleDecided).
Prepare(w) ==
    LET s == win[w] IN
    /\ Active(w) /\ s.live /\ ~s.held
    /\ win' = [win EXCEPT ![w].held = TRUE, ![w].cut = s.typed,
                ![w].stale = IF s.pending # 0 THEN s.pending ELSE s.stale,
                ![w].staleState = IF s.pending # 0
                                  THEN IF s.hung THEN "hung" ELSE "flight"
                                  ELSE s.staleState,
                ![w].pending = IF s.typed > s.disk THEN attempt ELSE 0, ![w].hung = FALSE]
    /\ UNCHANGED <<phase, attempt, targets, expired, permits, view, cause>>

Write(w) ==
    LET s == win[w] IN
    /\ Active(w) /\ s.held /\ s.live /\ s.disk < s.cut /\ ~s.hung /\ Fault # "noWrite"
    /\ win' = [win EXCEPT ![w].disk = s.cut, ![w].pending = 0]
    /\ UNCHANGED <<phase, attempt, targets, expired, permits, view, cause>>

\* The environment stalls the later save for good (a reply that never comes) while a stale save
\* waits on it: the hold then waits until the coordinator's deadline expires, an expiry and never
\* a hang (CloseResolves; mutant HungNoExpire). Only this stall is modelled: any other write the
\* hold awaits stalls the same way, SaveAck waits on it and Expire ends the hold, and a stall
\* wherever a write is in flight took the state space past 3 M distinct states (FREEZE.md).
WriteHangs(w) ==
    /\ Environment = "mixed" /\ Active(w) /\ win[w].held /\ win[w].pending # 0 /\ ~win[w].hung
    /\ win[w].staleState # "none"
    /\ win' = [win EXCEPT ![w].hung = TRUE]
    /\ UNCHANGED <<phase, attempt, targets, expired, permits, view, cause>>

SaveAck(w) ==
    LET s == win[w] IN
    /\ Active(w) /\ s.held /\ s.live /\ s.saved # attempt
    /\ (s.disk = s.cut \/ Fault = "ackBeforeWrite") /\ s.staleState = "none"
    /\ win' = [win EXCEPT ![w].saved = attempt]
    /\ UNCHANGED <<phase, attempt, targets, expired, permits, view, cause>>

LaunchHandled(w) ==
    LET s == win[w] IN
    /\ Active(w) /\ s.held /\ s.live /\ s.launchPending
    /\ win' = [win EXCEPT ![w].launchPending = FALSE]
    /\ UNCHANGED <<phase, attempt, targets, expired, permits, view, cause>>

\* Existing two-second OI allowance. This cannot stand in for a save ACK.
LaunchDeadline(w) ==
    /\ Environment = "mixed" /\ Active(w) /\ win[w].launchPending
    /\ win' = [win EXCEPT ![w].launchPending = FALSE]
    /\ UNCHANGED <<phase, attempt, targets, expired, permits, view, cause>>

Goodbye(w) ==
    LET s == win[w] IN
    /\ Active(w) /\ s.live /\ s.saved = attempt /\ ~s.goodbye
    /\ Fault # "noGoodbye"
    /\ win' = [win EXCEPT ![w].goodbye = TRUE]
    /\ UNCHANGED <<phase, attempt, targets, expired, permits, view, cause>>

Ack(w) ==
    LET s == win[w] IN
    /\ Active(w) /\ s.live /\ s.saved = attempt /\ s.ack # attempt
    /\ (s.goodbye \/ Fault = "noGoodbye")
    /\ win' = [win EXCEPT ![w].ack = attempt]
    /\ UNCHANGED <<phase, attempt, targets, expired, permits, view, cause>>

Authorize ==
    /\ phase = "drain" /\ ~expired
    /\ LET ready == {w \in targets : Ready(w)}
           partial == Fault = "partialQuit" /\ Cardinality(targets) > 1 /\ ready # {}
       IN /\ ready = targets \/ partial
             \/ (Fault = "skipWait" /\ \A w \in targets : win[w].held)
             \/ (Fault = "staleAck" /\ \A w \in targets :
                     win[w].held /\ win[w].ack > 0 /\ ~win[w].launchPending)
          /\ permits' = IF partial THEN ready ELSE targets
    /\ phase' = "approved"
    /\ UNCHANGED <<win, attempt, targets, expired, view, cause>>

\* An abort that opens the notice records why (WC1h): the step that caused it and the attempt
\* whose work failed (`from`), so a failure can be traced to its hold. The cause is what the notice
\* reports; it goes with the steps that leave the notice. An abort cancels no write in flight.
\* `stale` marks a failure that a stale write caused, so that StaleFailsOnlyUnsuperseded can tell it
\* from the hold's own. The last attempt's abort also forgets the writes still in flight: no
\* Prepare can follow it, and only a Prepare or a draining hold reads them (a state-space cut, exact
\* for any Attempts, since no Request follows the last attempt; checked without the cut at Attempts = 2).
AbortBy(kind, from, stale) ==
    /\ phase' = IF phase \in {"approved", "forced"} THEN "idle" ELSE "notice"
    /\ permits' = {}
    /\ cause' = IF phase' = "notice" THEN [kind |-> kind, from |-> from, stale |-> stale] ELSE NoCause
    /\ win' = [w \in Windows |-> IF w \in targets \cap OpenWindows
                THEN IF attempt < Attempts
                     THEN [win[w] EXCEPT !.held = FALSE, !.saved = 0, !.goodbye = FALSE]
                     ELSE [win[w] EXCEPT !.held = FALSE, !.saved = 0, !.goodbye = FALSE,
                           !.pending = 0, !.hung = FALSE, !.stale = 0, !.staleState = "none"]
                ELSE win[w]]
    /\ UNCHANGED <<attempt, targets, expired, view>>

Abort(kind, from) == AbortBy(kind, from, FALSE)

\* Revocation clears any remaining permits before input can resume,
\* for example when a replacement page becomes editable.
RevokeApproval ==
    /\ Environment = "mixed" /\ phase \in {"approved", "forced"}
    /\ Abort("revoke", attempt)

\* ClockElapsed is the environment crossing the one shared deadline.
\* Healthy runs assume the prerequisites finish within the time budget.
ClockElapsed ==
    /\ Environment = "mixed" /\ phase = "drain" /\ ~expired
    /\ expired' = TRUE
    /\ UNCHANGED <<win, phase, attempt, targets, permits, view, cause>>

Expire ==
    /\ phase = "drain" /\ expired
    /\ ~(Fault = "hungNoExpire" /\ \E w \in targets : win[w].hung)
    /\ IF Fault = "timeoutCloses"
          THEN /\ phase' = "approved" /\ permits' = targets
               /\ UNCHANGED <<win, attempt, targets, expired, view, cause>>
          ELSE Abort("expire", attempt)

\* The hold's own write fails, or any write it awaits that is not a superseded save (another
\* document, a blob, a claim, a sync point): the hold fails. The failure is blamed on the attempt
\* of the failing write (`from`), the model does not assume the design it checks (WC1h, H2).
SaveFailed ==
    /\ Environment = "mixed" /\ phase = "drain"
    /\ \E w \in targets :
        /\ win[w].held /\ win[w].disk < win[w].cut
        /\ Abort("page", IF win[w].pending # 0 THEN win[w].pending ELSE attempt)

\* The stale write is observed while a draining hold of its window awaits it.
Observed(w) == phase = "drain" /\ w \in targets /\ win[w].held

\* The stale write settles at any time, unless stalled for good ("hung": the hold then waits until
\* its deadline expires). A success ends it. A failure is decided by StaleDecided while a hold
\* observes it, and logged under its own attempt (StaleLogged) otherwise. Under the staleHoldFails
\* fault a failure a hold observes fails it at once, blamed on the stale write's attempt, as
\* saveForClose's shared waits did before WC1h (storage.pendingWrites() failed on any rejection):
\* TLC proved that design lets attempt 1's write fail attempt 2 (FailureFromCurrentHold, plan § 4).
StaleSucceeds(w) ==
    /\ win[w].staleState = "flight"
    /\ win' = [win EXCEPT ![w].stale = 0, ![w].staleState = "none"]
    /\ UNCHANGED <<phase, attempt, targets, expired, permits, view, cause>>

StaleFails(w) ==
    LET s == win[w] IN
    /\ s.staleState = "flight"
    /\ IF Fault = "staleHoldFails" /\ Environment = "mixed" /\ Observed(w)
          THEN AbortBy("page", s.stale, TRUE)
          ELSE /\ win' = [win EXCEPT ![w].staleState = "failed"]
               /\ UNCHANGED <<phase, attempt, targets, expired, permits, view, cause>>

\* The code's rule (GoStorageAdapter.pendingWrites, plan § 5): a failed stale save of the window's
\* document is superseded only once a later save of it, started after it, has succeeded. The hold's
\* own save is that later save: a stale save leaves its cut unstored, so the hold always starts one
\* (one document per window; the writes with no later save, another document's, a blob, a sync
\* state, are Vitest's bounds of the rule). It has succeeded once `pending` = 0 (Write). While it is
\* in flight or stalled, the failure is neither excused nor reported: the hold keeps waiting, and
\* the later save's outcome decides (its failure is SaveFailed, under this attempt; a stall ends at
\* the deadline). The excuseInFlight and failAtOnce faults decide while the later save is still in
\* flight, the two ways to get the rule wrong.
StaleDecided(w) ==
    LET s == win[w] IN
    /\ s.staleState = "failed" /\ Observed(w)
    /\ \/ /\ (s.pending = 0 \/ Fault = "excuseInFlight")
          /\ win' = [win EXCEPT ![w].stale = 0, ![w].staleState = "none"]
          /\ UNCHANGED <<phase, attempt, targets, expired, permits, view, cause>>
       \/ /\ s.pending # 0 /\ Fault = "failAtOnce" /\ Environment = "mixed"
          /\ AbortBy("page", attempt, TRUE)

\* A failure no hold observes is logged under its own attempt and dropped.
StaleLogged(w) ==
    /\ win[w].staleState = "failed" /\ ~Observed(w)
    /\ win' = [win EXCEPT ![w].stale = 0, ![w].staleState = "none"]
    /\ UNCHANGED <<phase, attempt, targets, expired, permits, view, cause>>

Crash(w) ==
    /\ Environment = "mixed" /\ w \in OpenWindows /\ win[w].live
    /\ win' = [win EXCEPT ![w].live = FALSE]
    /\ UNCHANGED <<phase, attempt, targets, expired, permits, view, cause>>

RendererLost ==
    /\ phase = "drain" /\ \E w \in targets : ~win[w].live
    /\ Abort("renderer", attempt)

\* The person can leave a notice open, retry, or explicitly accept loss, on the presented dialog.
ChooseForce ==
    /\ phase = "notice" /\ (view \/ Fault = "forceWithoutNotice")
    /\ phase' = "consented" /\ view' = FALSE /\ cause' = NoCause
    /\ win' = [w \in Windows |-> IF w \in targets
                THEN [win[w] EXCEPT !.consentAttempt = attempt] ELSE win[w]]
    /\ UNCHANGED <<attempt, targets, expired, permits>>

\* The native coordinator freezes input and authorizes force without a page reply.
Force ==
    /\ (phase = "consented" \/ (Fault = "forceWithoutConsent" /\ phase = "notice"))
    /\ (Fault # "forceNeedsLive" \/ \A w \in targets : win[w].live)
    /\ phase' = "forced" /\ permits' = targets /\ view' = FALSE /\ cause' = NoCause
    /\ win' = [w \in Windows |-> IF w \in targets
                THEN [win[w] EXCEPT !.held = TRUE, !.cut = win[w].typed] ELSE win[w]]
    /\ UNCHANGED <<attempt, targets, expired>>

\* The first close event for an approved window consumes its permit,
\* whether it comes from the OS or the coordinator's Close() call.
\* Without a permit, the hook vetoes: Request can start a drain and
\* a duplicate request while draining leaves the state unchanged.
CloseEvent(w) ==
    /\ w \in permits /\ phase \in {"approved", "forced"}
    /\ permits' = permits \ {w}
    /\ phase' = IF permits' = {} THEN "idle" ELSE phase
    /\ win' = [win EXCEPT ![w].result = phase, ![w].closedAttempt = attempt]
    /\ UNCHANGED <<attempt, targets, expired, view, cause>>

\* The native view (W-6, WC1h): `view` says the current attempt's failure notice is presented. It
\* is shown by a render after the abort, which can lag (DW1), and it goes with the step that leaves
\* the notice (Request, ChooseForce, Force), each of which needs it. The saving banner is left out:
\* no property reads it, and a render step for it would triple the state space. The
\* abortWithoutNotice fault (no render for a retry) is a non-vacuity check of NoticePresented.
Render ==
    /\ phase = "notice" /\ ~view
    /\ ~(Fault = "abortWithoutNotice" /\ attempt > 1)
    /\ view' = TRUE
    /\ UNCHANGED <<win, phase, attempt, targets, expired, permits, cause>>

Next ==
    \/ \E group \in SUBSET Windows : Request(group)
    \/ Authorize \/ ClockElapsed \/ Expire \/ SaveFailed \/ RendererLost \/ RevokeApproval
    \/ ChooseForce \/ Force \/ Render
    \/ \E w \in Windows :
         Type(w) \/ Prepare(w) \/ Write(w) \/ LaunchHandled(w) \/ LaunchDeadline(w)
         \/ SaveAck(w) \/ Goodbye(w) \/ Ack(w) \/ Crash(w) \/ CloseEvent(w) \/ WriteHangs(w)
         \/ StaleSucceeds(w) \/ StaleFails(w) \/ StaleDecided(w) \/ StaleLogged(w)
    \/ UNCHANGED vars

Spec ==
    /\ Init /\ [][Next]_vars
    /\ WF_vars(Authorize) /\ WF_vars(ClockElapsed) /\ WF_vars(Expire)
    /\ WF_vars(RendererLost) /\ WF_vars(Force) /\ WF_vars(Render)
    /\ \A w \in Windows :
        /\ WF_vars(Prepare(w)) /\ WF_vars(Write(w)) /\ WF_vars(LaunchHandled(w))
        /\ WF_vars(SaveAck(w)) /\ WF_vars(Goodbye(w)) /\ WF_vars(Ack(w))
        /\ WF_vars(CloseEvent(w)) /\ WF_vars(StaleSucceeds(w) \/ StaleFails(w))
        /\ WF_vars(StaleDecided(w)) /\ WF_vars(StaleLogged(w))
    /\ IF Environment = "mixed" THEN TRUE ELSE WF_vars(Request(Windows))
    /\ IF Environment = "crashed" THEN WF_vars(ChooseForce) ELSE TRUE

InputFrozen ==
    \A w \in OpenWindows : win[w].held => win[w].typed = win[w].cut

AckIsDurable ==
    \A w \in targets :
        win[w].held /\ win[w].saved = attempt => win[w].disk = win[w].cut

NoAcknowledgedKeystrokeLost ==
    \A w \in Windows : win[w].result = "approved" => win[w].disk = win[w].typed

CloseWaitedForAck ==
    \A w \in Windows : win[w].result = "approved" =>
        win[w].ack = win[w].closedAttempt /\ ~win[w].launchPending

GoodbyeBeforeClose ==
    \A w \in Windows : win[w].result = "approved" => win[w].goodbye

GroupWaitedForAll ==
    phase = "approved" /\ Cardinality(targets) > 1 =>
        \A w \in targets : win[w].ack = attempt /\ ~win[w].launchPending

OnlyWithConsent ==
    /\ (phase = "forced" => \A w \in permits : win[w].consentAttempt = attempt)
    /\ \A w \in Windows : win[w].result = "forced" =>
        win[w].consentAttempt = win[w].closedAttempt

\* A save failure that aborts an attempt comes from a write this attempt started, never from an
\* earlier attempt's (WC1h, H2).
FailureFromCurrentHold == cause.kind = "page" => cause.from = attempt

\* Every failed attempt's notice is presented (W-6, WC1h).
NoticePresented == (phase = "notice") ~> view

\* A notice is left only once it was presented: the obligation outlives the notice (W-6, WC1h).
NoticeSeenBeforeLeft == [][phase = "notice" /\ phase' # "notice" => view]_vars

\* A failed stale save is excused only once the later save of its document has succeeded (WC1h, H2):
\* the hold goes on observing it, and it is gone.
ExcusedOnlyWhenSuperseded ==
    [][\A w \in Windows :
        (win[w].staleState = "failed" /\ Observed(w) /\ win'[w].staleState = "none" /\ Observed(w)')
            => win[w].pending = 0]_vars

\* A failed stale save never fails the hold while the later save of its document is in flight or
\* stalled, when it can still supersede it: the later save's outcome decides (WC1h, H2).
StaleFailsOnlyUnsuperseded ==
    [][(cause' # cause /\ cause'.stale) =>
        \A w \in targets : win[w].staleState = "failed" => win[w].pending = 0]_vars

\* A drain ends: every wait, a stalled write's included, is bounded by the one deadline (W-4).
CloseResolves == (phase = "drain") ~> (phase # "drain")
HealthyCloseSucceeds == <>(\A w \in Windows : win[w].result = "approved")
ForceClosesCrashedWindow == <>(\A w \in Windows : win[w].result = "forced")
=============================================================================
