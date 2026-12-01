------------------------ MODULE BridgeOutboxMutants ------------------------
(* MUTANTS (README.md, BridgeOutbox, block E2E3e): broken outbox rules the  *)
(* model must reject. Each mutant config overrides names of BridgeOutbox    *)
(* with these (TLC definition override, "Name <- Mutant"); the sound module *)
(* is never edited. Witness configs use the sound definitions and name an  *)
(* invariant the sound model must violate (anti-vacuity).                  *)
EXTENDS BridgeOutbox

\* M-CountReset (today, router.go enqueue): a count bound (64 messages, here one waiting)
\* whatever the bytes, and on overflow Reset at once: the queue canceled, the peer closed
\* and announced down (node.go Reset).
CountFits(x, m) == Len(q[x]) < 1
ResetAtOnce(x, m) == /\ q' = [q EXCEPT ![x] = <<>>]
                     /\ idle' = [idle EXCEPT ![x] = 0]
                     /\ Down(x)
                     /\ rs' = Bump(rs, x)

\* M-RouterTimer: the router judges a peer from time: its head waited a tick (the stream
\* opening held, or a write slower than the router's own timer), and it resets the peer.
TimerCuts(x) == q[x] # <<>> /\ idle[x] >= 1

\* M-PresenceAsSync (review F8): no class (every frame is kind Message): presence is
\* charged to OB-4 and its overflow resyncs.
NoClass(m) == FALSE

\* M-Unbounded: OB-4 off, every sync message is queued.
AlwaysFits(x, m) == TRUE

\* M-PresenceUnbounded: OB-3's bound off.
AlwaysPresFits(x) == TRUE

\* M-EmptyOnOverflow (as today): the overflow cancels the admitted prefix too, then resyncs.
EmptyAndOwe(x, m) == /\ q' = [q EXCEPT ![x] = <<>>]
                     /\ idle' = [idle EXCEPT ![x] = 0]
                     /\ owed' = [owed EXCEPT ![x] = TRUE]
                     /\ UNCHANGED <<wsent, open, rs>>

\* M-DropSecondLarge (review F3): a second oversized message is dropped without marking
\* the peer owed (silent); a small one still takes OB-5's path.
DropLargeSilently(x, m) == IF Oversized(m)
                             THEN UNCHANGED <<q, idle, owed, wsent, open, rs>>
                             ELSE /\ owed' = [owed EXCEPT ![x] = TRUE]
                                  /\ UNCHANGED <<q, idle, wsent, open, rs>>

\* M-UnpacedResync (review F2): the hold removed and nothing in its place: a resync runs
\* as soon as it is asked.
Unpaced(x) == TRUE

\* M-RefuseWhileHeld (today, node.go admitted/isHeld): within the cadence after a resync
\* the peer is refused (its stream opening, an invitation included).
NotInCadence(x) == ~InCadence(x)

\* M-BlockWhenFull: the router waits for room in a full outbox instead of dropping: the
\* shared FIFO stops behind the peer that does not read.
RouteWhenRoom(m) == IsPresence(m) \/ owed[m.x] \/ SyncFits(m.x, m)
==============================================================================
