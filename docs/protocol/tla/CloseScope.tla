----------------------------- MODULE CloseScope -----------------------------
(***************************************************************************)
(* Block PU1d (plan docs/plans/2026-11-24-pu1d-close-scope.md, spec        *)
(* §8.7.4, rules P-16 and P-17): the scope of what a failed sync opening   *)
(* closes, which connection an opening names, and who starts an opening.   *)
(*                                                                         *)
(* PeerUpAck (block PU1, frozen by gates/PU1b.toml and gates/PU1c.toml)    *)
(* already closes only the connection a failed opening ran on (CloseC in   *)
(* RecvReset and Timeout; its comments still say « ClosePeer », written    *)
(* before PU1d) and already lets any usable connection start an opening    *)
(* (StartOpen), on a connection it picks (StartOpen's \E c). This module   *)
(* extends it without editing it, as Supersede does: every action runs     *)
(* unchanged (Keep), except the two session-stream failure branches,       *)
(* restated with CloseNamed, and StartOpen, guarded by OpenGuard. Block   *)
(* NI2b: PeerUpAck's Restart (P-18 (R), the peer stays up) runs unchanged. *)
(*                                                                         *)
(* Rule operators, overridden by the mutants (mutants/CloseScopeMutants):  *)
(*   FailClose(n, c)  P-16: a refusal or the deadline of n's session       *)
(*                    opening closes c, the connection the stream ran on,  *)
(*                    and nothing else (PeerUpAck's CloseC);               *)
(*   Names(st)        P-16: the connection the node names for its opening  *)
(*                    st, from its start: st.c (it opens on a connection   *)
(*                    it chose, network.Conn.NewStream). The mutant names  *)
(*                    it only when NewStream returns (host.NewStream: the  *)
(*                    swarm chooses, and a failure before the return names *)
(*                    no connection); with no name, the node cannot close  *)
(*                    a connection and closes them all (CloseAll, the code *)
(*                    before PU1d);                                        *)
(*   OpenGuard(n)     P-17: TRUE, any usable connection starts the opening *)
(*                    of a peer with no session stream and none opening,   *)
(*                    whether or not a connectedness event was emitted;    *)
(*   Rearm            block PQ1d2c5 (R-E1, §8.7.4 « refus pour adhésion »): *)
(*                    TRUE, a parked opening is re-armed by (a) a change   *)
(*                    of the node's own expectation (Drop, Readmit), (b) a *)
(*                    project stream of the peer it accepts (its ACK), (c) *)
(*                    a new connection (Register);                         *)
(*   RearmInFlight    PQ1d2c5: TRUE, a re-arm event that comes while n's   *)
(*                    opening is in flight is remembered (woke) and the    *)
(*                    refusal that ends that opening does not park it.     *)
(*                    FALSE is the rule as first drafted: the event finds  *)
(*                    nothing parked and is lost, then the refusal parks   *)
(*                    the opening for good (lost wake-up; TLC trace of     *)
(*                    2026-12-08: b's refused opening is in flight, a      *)
(*                    re-admits b and opens, b ACKs it, then reads the     *)
(*                    reset and parks on the connection both keep).        *)
(*                                                                         *)
(* Refusal for membership (block PQ1d2c5): PeerUpAck's responder resets    *)
(* only when it does not admit the peer (Decide), so every reset here is   *)
(* a refusal for membership and carries the code 0x494B0001 (a key        *)
(* refusal closes the connection at the responder: LinkEligibility). The   *)
(* opener that reads the code parks (RecvResetMember): it closes nothing   *)
(* and opens no stream until re-armed or until the parked connection is   *)
(* known closed. The code's delivery is best effort: an opener that does   *)
(* not read it applies P-16 (RecvResetSession), so both stay enabled.      *)
(*                                                                         *)
(* evt[n] is libp2p's connectedness event, abstracted: set when n goes     *)
(* from no usable connection to one, cleared when it has none or when an   *)
(* opening consumes it. It is kept until consumed, which is kinder to the  *)
(* mutant than libp2p (an event that finds an opening in progress is lost  *)
(* in inkwell's onConnected): a mutant caught here is caught a fortiori.   *)
(*                                                                         *)
(* Not modelled (review finding 2):                                        *)
(*   - the responder's reset on a connection it is closing (§8.7.3 step    *)
(*     3): PeerUpAck's Decide sends nothing once the connection is not     *)
(*     usable for the responder, so a reset that reaches the opener before *)
(*     it learns the close never occurs here. Under P-16 such a reset,     *)
(*     read as a refusal, closes the same connection the close takes, so   *)
(*     S6 is unaffected; the Go test TestResetBeforeConnCloseKeepsOther    *)
(*     (step 2) covers that interleaving on controlled time;               *)
(*   - violations (a wrong byte, a byte after the ACK): same rule, carried *)
(*     by the vectors;                                                     *)
(*   - the PeerDown of a parked opening whose peer has no acknowledged     *)
(*     session left (PeerUpAck's Down needs no usable connection): Go test *)
(*     TestParkedPeerAnnouncedDown, on controlled time;                    *)
(*   - with no name (mutant only), the node's view that the connection is  *)
(*     closed (out[n].c \in seen[n]) is kept as PeerUpAck's: openingLost   *)
(*     reads it from the connections present at the start.                 *)
(***************************************************************************)
EXTENDS PeerUpAck

CONSTANTS
  Moves,         \* TRUE: PeerUpAck's move (relay to direct) is explored; its failures close nothing either way
  CrashBy        \* the nodes whose side of a connection may close at will (PeerUpAck's Close: a crash, a dead link)

VARIABLES
  evt,  \* [Nodes -> BOOLEAN]: a connectedness event pending, not yet consumed by an opening
  gh,   \* ghost flags of the properties and witnesses
  park, \* [Nodes -> Conns \cup {NoConn}]: the connection a refusal for membership parked n's opening on (PQ1d2c5)
  woke  \* [Nodes -> BOOLEAN]: a re-arm event came while n's opening was in flight (PQ1d2c5)

scv == <<evt, gh, park, woke>>
allv == <<vars, scv>>

HasConn(n) == \E c \in Conns : Usable(n, c)
\* The peer's acknowledged session stream runs on x (the peer read n's ACK of it).
PeerSessionOn(n, x) == out[Other(n)].st = "open" /\ out[Other(n)].c = x

\* ---- Rule operators (the mutants override them) ----
FailClose(n, c) == CloseC(n, c)
Names(st) == st.c
OpenGuard(n) == TRUE
Rearm == TRUE
RearmInFlight == TRUE

\* The connection n names for its session opening.
Named(n) == Names(out[n])
\* What a node that names no connection can do: close every connection to the peer (ClosePeer), c included.
CloseAll(n, c) ==
  /\ closedBy' = [x \in Conns |-> IF x = c \/ Usable(n, x) THEN closedBy[x] \cup {n} ELSE closedBy[x]]
  /\ seen' = [seen EXCEPT ![n] = @ \cup {c} \cup {x \in Conns : Usable(n, x)}]
\* The close of a failed session opening: the named connection (P-16), or, unnamed, all of them.
CloseNamed(n) == IF Named(n) = NoConn THEN CloseAll(n, out[n].c) ELSE FailClose(n, Named(n))

\* n's opening is parked: a refusal for membership parked it on a connection n does not know closed (a parked opening
\* ends when its connection closes or when it is re-armed, R-E1).
Parked(n) == park[n] # NoConn /\ park[n] \notin seen[n]

TypeS ==
  /\ evt \in [Nodes -> BOOLEAN]
  /\ gh \in [collat: BOOLEAN, beside: BOOLEAN, quiet: BOOLEAN, neg: BOOLEAN]
  /\ park \in [Nodes -> Conns \cup {NoConn}]
  /\ woke \in [Nodes -> BOOLEAN]

InitS ==
  /\ Init
  /\ evt = [n \in Nodes |-> FALSE]
  /\ gh = [collat |-> FALSE, beside |-> FALSE, quiet |-> FALSE, neg |-> FALSE]
  /\ park = [n \in Nodes |-> NoConn]
  /\ woke = [n \in Nodes |-> FALSE]

\* The connectedness event after a step: raised on the edge from no usable connection to one, dropped with the last.
EvtNext == [m \in Nodes |-> IF ~HasConn(m) /\ HasConn(m)' THEN TRUE ELSE IF ~HasConn(m)' THEN FALSE ELSE evt[m]]

\* A refusal of n's opening may still reach n: one is in flight, or the peer does not admit n, or still may stop.
MayRefuse(m) == ~admit[Other(m)] \/ flips < MaxFlips \/ \E x \in msgs : x.t = "reset" /\ x.to = m
\* park and woke after a step, from w and p: woke is read only by the refusal of an opening in flight, and a park on a
\* connection known closed is over, so both are reset where they can no longer matter (one state, not two, for the
\* same behaviour: the runs without refusals keep PU1d's state counts).
Settle(w, p) ==
  /\ woke' = [k \in Nodes |-> w[k] /\ out'[k].st \in Opening /\ (MayRefuse(k))']
  /\ park' = [k \in Nodes |-> IF p[k] \in seen'[k] THEN NoConn ELSE p[k]]

Keep(A) == A /\ evt' = EvtNext /\ UNCHANGED gh /\ Settle(woke, park)
\* A step of PeerUpAck that re-arms n's parked opening when re (a re-arm event of n) holds; with n's opening in flight,
\* the event is remembered for the refusal that may end it.
Rearming(A, n, re) ==
  /\ A
  /\ evt' = EvtNext
  /\ Settle(IF re /\ RearmInFlight /\ out[n].st \in Opening THEN [woke EXCEPT ![n] = TRUE] ELSE woke,
            IF re /\ Rearm THEN [park EXCEPT ![n] = NoConn] ELSE park)
  /\ UNCHANGED gh
\* (c) a new connection n holds; (b) n acknowledged a stream of its peer; (a) n's own expectation changed.
RegisterS(n, c) == Rearming(Register(n, c), n, reg'[n][c] = "yes")
DecideS(n) == Rearming(Decide(n), n, acc'[n] # acc[n])
DropS(n) == Rearming(Drop(n), n, TRUE)
ReadmitS(n) == Rearming(Readmit(n), n, TRUE)

\* After a failure of n's session opening on f: collat, it closed another connection carrying the peer's acknowledged
\* session; beside, the peer's acknowledged session ran on another connection n held (the case S6 speaks of); neg, the
\* failure came before NewStream returned (the case S7 speaks of).
AfterFail(n, f) ==
  /\ evt' = EvtNext
  /\ gh' = [gh EXCEPT
              !.collat = @ \/ \E x \in Conns \ {f} : x \notin seen[n] /\ x \in seen'[n] /\ PeerSessionOn(n, x),
              !.beside = @ \/ \E x \in Conns \ {f} : Usable(n, x) /\ PeerSessionOn(n, x),
              !.neg = @ \/ out[n].st = "neg"]

\* PeerUpAck's RecvReset, session branch (a refusal), with CloseNamed for CloseC.
RecvResetSession(n) ==
  \E m \in msgs :
    /\ m.t = "reset" /\ m.to = n /\ Deliverable(m) /\ EchoGone(m)
    /\ out[n].st \in Opening /\ out[n].s = m.s
    /\ msgs' = msgs \ {m}
    /\ out' = [out EXCEPT ![n] = NoStream]
    /\ CloseNamed(n)
    /\ UNCHANGED <<live, reg, admit, cached, nxt, pending, up, upOn, acc, opens, closes, flips, moves, lateFire>>
    /\ Settle(woke, park)
    /\ AfterFail(n, m.c)
\* PQ1d2c5 (R-E1, §8.7.3 step 2, §8.7.4): the same reset read with the membership code: n parks the opening on m.c,
\* closes nothing and starts no timer; if a re-arm event came while the opening was in flight, it does not park.
RecvResetMember(n) ==
  \E m \in msgs :
    /\ m.t = "reset" /\ m.to = n /\ Deliverable(m) /\ EchoGone(m)
    /\ out[n].st \in Opening /\ out[n].s = m.s
    /\ msgs' = msgs \ {m}
    /\ out' = [out EXCEPT ![n] = NoStream]
    /\ UNCHANGED <<live, closedBy, seen, reg, admit, cached, nxt, pending, up, upOn, acc, opens, closes, flips, moves,
                   lateFire, evt, gh>>
    /\ Settle(woke, IF woke[n] THEN park ELSE [park EXCEPT ![n] = m.c])
\* Its other branches (a move's reset, a stale reset) are exactly the steps of RecvReset that leave out unchanged.
RecvResetS(n) == RecvResetSession(n) \/ RecvResetMember(n) \/ Keep(RecvReset(n) /\ out' = out)

\* PeerUpAck's Timeout, session branch, with CloseNamed for CloseC.
TimeoutSession(n) ==
  /\ out[n].st \in Opening /\ TimeoutReady(n, out[n])
  /\ out' = [out EXCEPT ![n] = NoStream]
  /\ lateFire' = (lateFire \/ ~Silenced(n, out[n]))
  /\ IF out[n].c \in seen[n] THEN UNCHANGED <<closedBy, seen>> ELSE CloseNamed(n)
  /\ UNCHANGED <<live, reg, admit, cached, nxt, msgs, pending, up, upOn, acc, opens, closes, flips, moves>>
  /\ Settle(woke, park)
  /\ AfterFail(n, out[n].c)
\* The move's deadline is exactly the step of Timeout that leaves out unchanged.
TimeoutS(n) == TimeoutSession(n) \/ Keep(Timeout(n) /\ out' = out)

\* An opening starts (P-17), unless parked (PQ1d2c5); quiet: it started with no connectedness event pending.
StartOpenS(n) ==
  /\ OpenGuard(n)
  /\ ~Parked(n)
  /\ StartOpen(n)
  /\ evt' = [evt EXCEPT ![n] = FALSE]
  /\ gh' = [gh EXCEPT !.quiet = @ \/ ~evt[n]]
  /\ Settle([woke EXCEPT ![n] = FALSE], park)

NextS ==
  \/ \E c \in Conns : Keep(Dial(c))
  \/ \E n \in Nodes, c \in Conns :
       RegisterS(n, c) \/ Keep(LearnClose(n, c)) \/ (n \in CrashBy /\ Keep(Close(n, c)))
  \/ \E n \in Nodes :
       \/ DropS(n) \/ ReadmitS(n) \/ StartOpenS(n) \/ Keep(Restart(n)) \/ (Moves /\ Keep(Move(n)))
       \/ Keep(RecvProto(n)) \/ Keep(RecvAck(n)) \/ RecvResetS(n) \/ Keep(Tick(n)) \/ TimeoutS(n)
       \/ Keep(StreamLost(n)) \/ Keep(Down(n))
       \/ Keep(Accept(n)) \/ Keep(Swallow(n)) \/ DecideS(n)
  \/ Keep(DropStale)

FairS ==
  /\ \A c \in Conns : WF_allv(Keep(Dial(c)))
  /\ \A n \in Nodes, c \in Conns : WF_allv(RegisterS(n, c)) /\ WF_allv(Keep(LearnClose(n, c)))
  /\ \A n \in Nodes :
       /\ WF_allv(StartOpenS(n)) /\ WF_allv(Keep(RecvProto(n))) /\ WF_allv(Keep(RecvAck(n))) /\ WF_allv(RecvResetS(n))
       /\ WF_allv(TimeoutS(n)) /\ WF_allv(Keep(StreamLost(n))) /\ WF_allv(Keep(Down(n)))
       /\ WF_allv(Keep(Accept(n))) /\ WF_allv(DecideS(n))
       /\ IF TickFair THEN WF_allv(Keep(Tick(n))) ELSE TRUE
  /\ WF_allv(Keep(DropStale))

SpecS == InitS /\ [][NextS]_allv /\ FairS

\* ---- Properties ----
\* S6 (P-16, §8.7.5 « deux ouvertures croisées sont indépendantes »): a failed session opening of n never closes another
\* connection that carries the peer's acknowledged session.
CrossedIndependent == ~gh.collat
\* S7 (P-16, review finding 1): an opening in flight, NewStream not returned included, always has a named connection,
\* the one it runs on.
OpeningNamed == \A n \in Nodes : out[n].st \in Opening => Named(n) = out[n].c
\* L3 (P-17): a node that admits its peer, holds a usable connection to it and has no session stream and none opening
\* does not stay so (otherwise every send to the peer waits for ever).
Stranded(n) == out[n].st = "none" /\ nxt[n].st = "none" /\ admit[n] /\ opens[n] < MaxOpens /\ HasConn(n)
NeverStranded == \A n \in Nodes : [](Stranded(n) => <>~Stranded(n))
\* L4 (PQ1d2c5, R-E1 « a parked opening ends when its connection closes or when it is re-armed »): once the peer admits
\* n for good, an opening parked by a refusal for membership on c ends with a session stream the peer acknowledged, or
\* with c known closed. Fairness: FairS's, which already covers the re-arm actions that are n's own (RegisterS, DecideS)
\* and none on Close. The peer's expectation change is the environment, so it is the antecedent, not a fairness: a
\* peer that never admits n keeps n parked for as long as the connection lives, by design (no timer, no retry; the
\* witness IV1PQMemberWitnessRefuserStrands shows L3 NeverStranded failing then, and why).
ParkEnds ==
  \A n \in Nodes, c \in Conns :
    <>[]admit[Other(n)] => ((park[n] = c /\ c \notin seen[n]) ~> (out[n].st = "open" \/ c \in seen[n]))
=============================================================================
