---------------------------- MODULE BridgeOutbox ----------------------------
(* Block E2E3e (README.md, BridgeOutbox; plan                               *)
(* docs/plans/2026-12-01-e2e3e-no-count-reset.md, rules OB-1..OB-6): the     *)
(* bridge's per-peer outbox never resets a peer for a queue length.         *)
(*                                                                          *)
(* Defect it closes: Router.enqueue drops the message and calls Reset once   *)
(* 64 messages wait for a peer, whatever its progress; a typing burst to a  *)
(* peer whose stream opening is held fills 64 in about 120 ms, and Reset    *)
(* closes the honest peer and refuses it for 2 s doubling to 60 s.          *)
(*                                                                          *)
(* The webview (one FIFO to Go, `fifo`) sends sync messages and presence to *)
(* two peers P and Q. The router takes the FIFO head and puts it in that    *)
(* peer's outbox `q[x]` without ever waiting (OB-1): presence is lossy      *)
(* (OB-3), sync is bounded in bytes (OB-4), and a sync message that does    *)
(* not fit is dropped and the peer is owed a resync, run by its sender once *)
(* the admitted prefix is drained (OB-5), paced by a per-peer cadence and   *)
(* never a refusal (OB-6). Only the transport judges « not reading »: a     *)
(* write without progress for Tp ticks is cut (OB-1, sync/1                 *)
(* frame.WriteProgress), rule L.                                            *)
(*                                                                          *)
(* Content: each sync message carries one unit (a change) the peer lacks,   *)
(* sent in a fixed order (Automerge's causal order); a unit's size is 1 or  *)
(* Large (> W, an oversized message). A resync (PeerDown then PeerUp) makes *)
(* the webview forget what it sent and send again what the peer still      *)
(* lacks (`wsent := got`: Automerge's sync state is reset, the peer's heads *)
(* say what it holds).                                                      *)
(*                                                                          *)
(* Time is a variable advanced by Tick (Lamport, « Real Time is Really      *)
(* Simple », 2005): an honest peer whose stream is open never lets Tp ticks *)
(* pass without progress (Tick is disabled at its deadline); its stream     *)
(* opening may be held for any finite time (H1, the opening after a join). *)
(* A peer in `Stoppable` is any peer: it may stop reading for good, and no  *)
(* fairness is assumed for anything that concerns it, the transport's cut  *)
(* of it included.                                                          *)
EXTENDS Naturals, FiniteSets, Sequences

CONSTANTS P, Q,       \* the two peers
          NP, NQ,     \* units (changes) the peer lacks at the start: 1..NP for P, 1..NQ for Q
          Big,        \* units whose sync message is oversized (Large > W)
          W,          \* OB-4: sync bytes that may wait per peer, one oversized message excluded (16 MiB)
          PresBound,  \* OB-3: presence messages that may wait per peer (128)
          MaxPres,    \* presence messages the webview sends P in a run (a burst)
          Tp,         \* OB-1: ticks without progress after which the transport cuts a write (90 s)
          FifoMax,    \* frames in flight from the webview to Go
          Stoppable   \* peers about which nothing is assumed (Any)

Peers == {P, Q}
Large == 3                                   \* the oversized size: sizes are {1, Large}
CadFirst == 1                                \* OB-6, spec §7.3 rules I and R: first cadence (2 s)
CadMax == 2                                  \* doubled, capped (60 s)
MaxUnit == IF NP > NQ THEN NP ELSE NQ
Units == 1..MaxUnit
Need(x) == IF x = P THEN 1..NP ELSE 1..NQ
Frames == [x : Peers, k : {"sync", "pres"}, u : 0..MaxUnit]

ASSUME /\ Large > W /\ W >= 1 /\ PresBound >= 1 /\ Tp >= 2 /\ FifoMax >= 1
       /\ Big \subseteq Units /\ Stoppable \subseteq Peers

VARIABLES fifo,    \* frames from the webview not yet taken by the router (one ordered stream)
          q,       \* q[x] : x's outbox, head first (its head is the message being written)
          open,    \* open[x] : x's outbound stream is open (a replaced stream opens again)
          idle,    \* idle[x] : ticks since x's head last progressed, or its stream opened (saturated at Tp)
          owed,    \* owed[x] : OB-5, x's sync overflowed; its sender resyncs it once the queue is drained
          wsent,   \* wsent[x] : units the webview sent x in this session (Automerge sent_hashes)
          got,     \* got[x] : units x received
          lvl,     \* lvl[x] : OB-6 cadence level, 0 none yet, then CadFirst, then CadMax
          since,   \* since[x] : ticks since x's last resync (saturated at CadMax)
          stopped, \* stopped[x] : a Stoppable peer stopped reading, for good
          pres,    \* presence messages the webview sent P so far
          rs,      \* ghost: resyncs and resets of x asked by the bridge (saturated at 2)
          cut,     \* ghost: the transport cut a write to x
          early    \* ghost: a resync of x ran before its cadence's end

vars == <<fifo, q, open, idle, owed, wsent, got, lvl, since, stopped, pres, rs, cut, early>>

Min(a, b) == IF a < b THEN a ELSE b
MinOf(S) == CHOOSE u \in S : \A v \in S : u <= v
Bump(f, x) == [f EXCEPT ![x] = Min(@ + 1, 2)]

\* ---- Classes and sizes (OB-2, OB-4) ----
\* m.k is what the frame is; the router's class is what it can tell (kind 13 Presence).
IsPresence(m) == m.k = "pres"
Sz(m) == IF m.k = "pres" THEN 1 ELSE IF m.u \in Big THEN Large ELSE 1
Oversized(m) == ~IsPresence(m) /\ Sz(m) > W
Count(s, F(_)) == LET C[i \in 0..Len(s)] == IF i = 0 THEN 0 ELSE C[i - 1] + (IF F(s[i]) THEN 1 ELSE 0)
                  IN C[Len(s)]
SmallSync(m) == ~IsPresence(m) /\ ~Oversized(m)
SmallCost(s) == LET C[i \in 0..Len(s)] == IF i = 0 THEN 0
                                          ELSE C[i - 1] + (IF SmallSync(s[i]) THEN Sz(s[i]) ELSE 0)
                IN C[Len(s)]
BigIn(s) == Count(s, Oversized)
PresIn(s) == Count(s, IsPresence)

\* ---- The rules (each name below is what a mutant overrides) ----
\* OB-1: the router takes the FIFO head whatever the peer's state.
CanRoute(m) == TRUE
\* OB-3: presence fits under its own bound, never OB-4's.
PresFits(x) == PresIn(q[x]) < PresBound
\* OB-4: bytes plus one oversized message alone (the LARGE lane, A.1: one object at a time).
SyncFits(x, m) == IF Oversized(m) THEN BigIn(q[x]) = 0 ELSE SmallCost(q[x]) + Sz(m) <= W
\* OB-1: the router never judges a peer from its queue: no count, no timer.
RouterCuts(x) == FALSE
\* OB-6: a resync waits for the cadence's end.
CadenceMet(x) == lvl[x] = 0 \/ since[x] >= (IF lvl[x] <= 1 THEN CadFirst ELSE CadMax)
Paced(x) == CadenceMet(x)
\* OB-6: admission never reads the cadence.
Admitted(x) == TRUE
\* Within the cadence after a resync (the old `hold`).
InCadence(x) == ~CadenceMet(x) /\ lvl[x] > 0

\* Rule L (PeerDown then PeerUp): the stream is replaced, the webview starts a new sync
\* session and sends again what the peer lacks; `owed` clears at that PeerDown (OB-5).
Down(x) == /\ owed' = [owed EXCEPT ![x] = FALSE]
           /\ wsent' = [wsent EXCEPT ![x] = got[x]]
           /\ open' = [open EXCEPT ![x] = FALSE]

\* OB-5: a sync message that does not fit is dropped and the peer marked owed; nothing
\* admitted is canceled.
OnSyncFull(x, m) == /\ owed' = [owed EXCEPT ![x] = TRUE]
                    /\ UNCHANGED <<q, idle, wsent, open, rs>>

Enq(x, m) == /\ q' = [q EXCEPT ![x] = Append(@, m)]
             /\ idle' = IF q[x] = <<>> THEN [idle EXCEPT ![x] = 0] ELSE idle
             /\ UNCHANGED <<owed, wsent, open, rs>>
Drop == UNCHANGED <<q, idle, owed, wsent, open, rs>>

Init == /\ fifo = <<>>
        /\ q = [x \in Peers |-> <<>>]
        /\ open = [x \in Peers |-> FALSE]
        /\ idle = [x \in Peers |-> 0]
        /\ owed = [x \in Peers |-> FALSE]
        /\ wsent = [x \in Peers |-> {}]
        /\ got = [x \in Peers |-> {}]
        /\ lvl = [x \in Peers |-> 0]
        /\ since = [x \in Peers |-> CadMax]
        /\ stopped = [x \in Peers |-> FALSE]
        /\ pres = 0
        /\ rs = [x \in Peers |-> 0]
        /\ cut = [x \in Peers |-> FALSE]
        /\ early = [x \in Peers |-> FALSE]

\* ---- The webview ----
\* The next unit x lacks, in causal order, unless already sent in this session.
EmitSync(x) == /\ Len(fifo) < FifoMax
               /\ Need(x) \ wsent[x] # {}
               /\ LET u == MinOf(Need(x) \ wsent[x]) IN
                    /\ fifo' = Append(fifo, [x |-> x, k |-> "sync", u |-> u])
                    /\ wsent' = [wsent EXCEPT ![x] = @ \cup {u}]
               /\ UNCHANGED <<q, open, idle, owed, got, lvl, since, stopped, pres, rs, cut, early>>

\* Presence to P (cursor, unthrottled): a burst of MaxPres; no fairness (it may not come).
EmitPres == /\ Len(fifo) < FifoMax /\ pres < MaxPres
            /\ fifo' = Append(fifo, [x |-> P, k |-> "pres", u |-> 0])
            /\ pres' = pres + 1
            /\ UNCHANGED <<q, open, idle, owed, wsent, got, lvl, since, stopped, rs, cut, early>>

\* ---- The router (Router.enqueue) ----
Route == /\ fifo # <<>>
         /\ LET m == Head(fifo)
                x == m.x IN
              /\ CanRoute(m)
              /\ fifo' = Tail(fifo)
              /\ IF IsPresence(m)
                   THEN IF PresFits(x) THEN Enq(x, m) ELSE Drop        \* OB-3: dropped and counted
                 ELSE IF owed[x] THEN Drop                            \* OB-5: the ending epoch's frames
                 ELSE IF SyncFits(x, m) THEN Enq(x, m)
                 ELSE OnSyncFull(x, m)
         /\ UNCHANGED <<got, lvl, since, stopped, pres, cut, early>>

\* A router that judges the peer itself (only mutants enable it): today's Reset, the
\* sender stopped with its queue, the peer closed and announced down.
RouterReset(x) == /\ RouterCuts(x)
                  /\ q' = [q EXCEPT ![x] = <<>>]
                  /\ idle' = [idle EXCEPT ![x] = 0]
                  /\ Down(x)
                  /\ rs' = Bump(rs, x)
                  /\ UNCHANGED <<fifo, got, lvl, since, stopped, pres, cut, early>>

\* ---- The peer's sender and the transport ----
Open(x) == /\ ~open[x] /\ Admitted(x)
           /\ open' = [open EXCEPT ![x] = TRUE]
           /\ idle' = [idle EXCEPT ![x] = 0]
           /\ UNCHANGED <<fifo, q, owed, wsent, got, lvl, since, stopped, pres, rs, cut, early>>

\* The peer reads the head: it is written whole and delivered (one step per message).
Read(x) == /\ open[x] /\ q[x] # <<>> /\ ~stopped[x]
           /\ LET m == Head(q[x]) IN
                got' = IF m.k = "sync" THEN [got EXCEPT ![x] = @ \cup {m.u}] ELSE got
           /\ q' = [q EXCEPT ![x] = Tail(@)]
           /\ idle' = [idle EXCEPT ![x] = 0]
           /\ UNCHANGED <<fifo, open, owed, wsent, lvl, since, stopped, pres, rs, cut, early>>

\* OB-1: Tp ticks without progress on a write: the transport cuts it, its frame is lost,
\* rule L (stream.go sendFailed, outLost(…, resync=true)); the sender goes on with the rest.
Cut(x) == /\ open[x] /\ q[x] # <<>> /\ idle[x] >= Tp
          /\ q' = [q EXCEPT ![x] = Tail(@)]
          /\ idle' = [idle EXCEPT ![x] = 0]
          /\ Down(x)
          /\ cut' = [cut EXCEPT ![x] = TRUE]
          /\ UNCHANGED <<fifo, got, lvl, since, stopped, pres, rs, early>>

\* OB-5 and OB-6: the sender finds its queue empty with `owed` and calls Resync, which
\* runs at the cadence's end; the cadence doubles.
Resync(x) == /\ owed[x] /\ q[x] = <<>> /\ Paced(x)
             /\ Down(x)
             /\ lvl' = [lvl EXCEPT ![x] = IF @ = 0 THEN 1 ELSE 2]
             /\ since' = [since EXCEPT ![x] = 0]
             /\ rs' = Bump(rs, x)
             /\ early' = [early EXCEPT ![x] = @ \/ ~CadenceMet(x)]
             /\ UNCHANGED <<fifo, q, idle, got, stopped, pres, cut>>

Stop(x) == /\ x \in Stoppable /\ ~stopped[x]
           /\ stopped' = [stopped EXCEPT ![x] = TRUE]
           /\ UNCHANGED <<fifo, q, open, idle, owed, wsent, got, lvl, since, pres, rs, cut, early>>

\* Time passes, but not beyond an honest writing peer's progress deadline.
Writing(x) == open[x] /\ q[x] # <<>>
Tick == /\ \A x \in Peers \ Stoppable : Writing(x) => idle[x] + 1 < Tp
        /\ idle' = [x \in Peers |-> IF q[x] # <<>> THEN Min(idle[x] + 1, Tp) ELSE idle[x]]
        /\ since' = [x \in Peers |-> Min(since[x] + 1, CadMax)]
        /\ UNCHANGED <<fifo, q, open, owed, wsent, got, lvl, stopped, pres, rs, cut, early>>

Next == \/ Route \/ Tick \/ EmitPres
        \/ \E x \in Peers : \/ EmitSync(x) \/ Open(x) \/ Read(x) \/ Cut(x) \/ Resync(x)
                            \/ Stop(x) \/ RouterReset(x)

\* Weak fairness on the router and on time; for every peer about which something is
\* assumed, strong fairness on the webview's sends (the FIFO it shares may be full when
\* the send is due) and weak fairness on its stream opening, its reading, the cut and the
\* resync. Nothing is assumed of a Stoppable peer. Presence and RouterReset: no fairness.
Fairness == /\ WF_vars(Route) /\ WF_vars(Tick)
            /\ \A x \in Peers \ Stoppable :
                 /\ SF_vars(EmitSync(x)) /\ WF_vars(Open(x)) /\ WF_vars(Read(x))
                 /\ WF_vars(Cut(x)) /\ WF_vars(Resync(x))
Spec == Init /\ [][Next]_vars /\ Fairness

TypeOK ==
  /\ fifo \in Seq(Frames) /\ Len(fifo) <= FifoMax
  /\ \A x \in Peers : q[x] \in Seq(Frames)
  /\ open \in [Peers -> BOOLEAN] /\ idle \in [Peers -> 0..Tp] /\ owed \in [Peers -> BOOLEAN]
  /\ wsent \in [Peers -> SUBSET Units] /\ got \in [Peers -> SUBSET Units]
  /\ lvl \in [Peers -> 0..2] /\ since \in [Peers -> 0..CadMax] /\ stopped \in [Peers -> BOOLEAN]
  /\ pres \in 0..MaxPres /\ rs \in [Peers -> 0..2] /\ cut \in [Peers -> BOOLEAN]
  /\ early \in [Peers -> BOOLEAN]
  /\ \A x \in Peers \ Stoppable : ~stopped[x]

\* ---- Properties (README "BridgeOutbox") ----
\* OB-3, OB-4: what waits for a peer is bounded: sync bytes by W plus one oversized
\* message, presence by its own bound.
Bounded == \A x \in Peers : /\ SmallCost(q[x]) <= W /\ BigIn(q[x]) <= 1
                            /\ PresIn(q[x]) <= PresBound
\* OB-1: the router never waits on a peer: the FIFO head can always be taken.
NeverWaits == fifo # <<>> => CanRoute(Head(fifo))
\* OB-5, rule L: a sync unit the webview sent in this session is delivered, still on its
\* way (FIFO or outbox), or the peer is owed a resync: never lost silently.
OnTheWay(x) == {fifo[i].u : i \in {j \in DOMAIN fifo : fifo[j].x = x /\ fifo[j].k = "sync"}}
               \cup {q[x][i].u : i \in {j \in DOMAIN q[x] : q[x][j].k = "sync"}}
NoSilentLoss == \A x \in Peers : wsent[x] \ (got[x] \cup OnTheWay(x)) # {} => owed[x]
\* OB-1..OB-4: a peer about which the honest assumptions hold, whose sync fits OB-4, is
\* never resynced, reset or cut (Honest, PresenceBurst; Q in Any).
HonestNoResync == \A x \in Peers \ Stoppable : rs[x] = 0 /\ ~cut[x]
\* OB-6: a peer is never refused while its resync waits.
NeverRefused == \A x \in Peers : Admitted(x)
\* OB-6: two resyncs of a peer are at least its cadence apart.
ResyncPaced == \A x \in Peers : ~early[x]

\* OB-1..OB-5: every unit reaches the honest peer (Honest, PresenceBurst).
DeliveredHonest == \A x \in Peers : <>(Need(x) \subseteq got[x])
\* OB-5: a join beyond W converges: all delivered and no resync left owed (JoinBurst).
Converges == <>[](\A x \in Peers : Need(x) \subseteq got[x] /\ ~owed[x])
\* OB-1: whatever a Stoppable peer does, or whenever it is cut, every other peer gets
\* everything (Any).
OtherPeerLive == \A x \in Peers \ Stoppable : <>(Need(x) \subseteq got[x])

\* ---- Witnesses (anti-vacuity: the sound model must violate each) ----
NoOverflow == \A x \in Peers : ~owed[x]
NoPresenceDrop == ~(fifo # <<>> /\ IsPresence(Head(fifo)) /\ ~PresFits(Head(fifo).x))
NoSecondLarge == ~(fifo # <<>> /\ LET m == Head(fifo) IN
                                     Oversized(m) /\ ~owed[m.x] /\ BigIn(q[m.x]) >= 1)
NoPacedWait == \A x \in Peers : ~(owed[x] /\ q[x] = <<>> /\ ~CadenceMet(x))
NoHeldOpen == \A x \in Peers : ~(q[x] # <<>> /\ ~open[x] /\ idle[x] >= 1)
NoCut == \A x \in Peers : ~cut[x]
NoFullStopped == \A x \in Stoppable : ~(stopped[x] /\ owed[x] /\ q[x] # <<>>)
=============================================================================
