----------------------------- MODULE NoSilentLoss -----------------------------
(***************************************************************************)
(* Block NI2b (plan docs/plans/2026-12-08-ni2b-inbound-pause.md, rule P-18 *)
(* « Aucune perte silencieuse », rule L §5.5, spec §8.7.3-§8.7.5): no loss *)
(* between two peers is silent, whichever side sees it. One direction of   *)
(* the sync lane, both ends: the sender X writes frames on its session     *)
(* stream; the receiver Y reads each X stream in order (P-6) and hands the *)
(* frames to its application.                                              *)
(*                                                                         *)
(* The epoch of X (ex) is the life of X's sync state for Y: leaving it     *)
(* clears Automerge's sentHashes (automerge-repo 2.5.6 beginSync), so what *)
(* X sent in an older epoch is sent again if Y lacks it. The end-to-end    *)
(* property is therefore: every frame written in epoch e reaches Y's       *)
(* application in order, or X's epoch passes e (NoSilentLoss).             *)
(*                                                                         *)
(* (R) A restart is without a gap: PeerDown and PeerUp in one step, the    *)
(* peer stays announced, so Y's own restart never drops what it reads.     *)
(* X's restart (Reopen) ends its epoch, detaches its current stream by a   *)
(* graceful close (FIN; a reset after a failed write) and resets its       *)
(* opening one; every reset X makes itself carries RESTART (OwnCode).      *)
(* (S) X restarts when a session stream of its own (current or opening)    *)
(* is lost with its connection while another lives, is reset by Y after    *)
(* the ACK (any code), or gets RESTART before the ACK; with no connection  *)
(* left the peer departs (PeerDown), which also ends the epoch. Y, when an *)
(* X stream that has a successor ends by a reset other than RESTART or by  *)
(* the loss of its connection, or when it cannot deliver a frame (R-E3,    *)
(* park, UpWait: YDrop), sends RESTART (STOP_SENDING, it stops reading) on *)
(* every accepted X stream still open at Y (model finding: « the latest »  *)
(* is not knowable, openings of different streams are reordered and ids of *)
(* different connections are not ordered); with none, nothing. A           *)
(* RESTART on a stream X has closed or detached is invisible to X (the FIN *)
(* hole: RFC 9000 §3.5, quic-go v0.64.1 Close cancels the Context first).  *)
(*                                                                         *)
(* Channels: each stream has its own (ch: frames written, not yet read by  *)
(* Y; fin; X's reset xrst; Y's RESTART in sig; the ACK in ackFl), so       *)
(* resets and data of different streams are reordered at will; a reset    *)
(* wins over the unread data of its stream; a stream's opening may reach Y *)
(* after a newer one. Faults, each bounded by MaxLoss (one each): a        *)
(* connection lost (Die), a move whose old stream's tail is stuck until    *)
(* its connection is lost (Stuck, then StuckDie, fair: P-15 or QUIC's idle *)
(* timeout), with ReorderWait able to expire behind it (Expire); a write   *)
(* failure (WriteFail); a frame Y cannot deliver (YDrop: R-E3, park,       *)
(* UpWait). Besides: X restarts asked by itself (XSelf, OB-5, MaxSelf), Y's*)
(* own restarts (YRestart, MaxYRestarts), X's moves (XMove, P-6).          *)
(*                                                                         *)
(* Rule operators, overridden by the mutants (mutants/NoSilentLossMutants):*)
(*   ResyncOnLoss        TRUE: a session stream lost with its connection   *)
(*                       restarts X (today resync=false, stream.go:385);   *)
(*   ResyncOnRemoteReset TRUE: a reset by Y after the ACK restarts X       *)
(*                       (today resync=false, stream.go:385);              *)
(*   SigTarget(s, l)     Y signals on every accepted open stream of X;     *)
(*   SignalCond(s, code) a successor and a code other than RESTART;        *)
(*   GapOnRestart        FALSE: Y's restart has no gap (R);                *)
(*   DropSignals         TRUE: a frame Y cannot deliver is signalled;      *)
(*   OwnCode             "restart": X's own resets carry RESTART;          *)
(*   ExpireSignals       FALSE: giving up the order drops nothing, signals *)
(*                       nothing;                                          *)
(*   WatchRetired        TRUE (model finding, not in the plan's first      *)
(*                       text): Y's RESTART is also a reset of Y's own     *)
(*                       direction of the stream (RESET_STREAM; yamux RST),*)
(*                       which X's watcher (watchOut) still reads on a     *)
(*                       stream it retired after a move (its FIN closes    *)
(*                       only X's direction), so X restarts on it while    *)
(*                       the stream belongs to its current epoch; and the  *)
(*                       watcher sees that stream's connection lost before *)
(*                       Y closed it (Y read its FIN: XDone), which also   *)
(*                       restarts X (a move completed before X learned the *)
(*                       old connection dead: its tail lost, Y with no     *)
(*                       successor yet to signal on). FALSE,               *)
(*                       the plan as first written, loses frames: Y        *)
(*                       signals on its latest accepted stream while X's   *)
(*                       move stream is still opening, X then swaps and    *)
(*                       FINs the target before the RESTART arrives;       *)
(*   ConsumeIgnored      TRUE: a RESTART X ignores is consumed.            *)
(*                                                                         *)
(* Not modelled: time (pacing of forced restarts, OB-6: Go test            *)
(* TestNSLForcedRestartsPaced); a Byzantine X (its lies only touch its own *)
(* frames; the bound on what it forces is time-based); the reverse         *)
(* direction (symmetric); the bulk lane (repaired by its requester, §8.1). *)
(***************************************************************************)
EXTENDS Naturals, Sequences, FiniteSets

CONSTANTS
  Conns,         \* connections between X and Y, e.g. {1, 2}
  MaxStreams,    \* streams X opens over the run (ids 1..MaxStreams, in opening order)
  MaxFrames,     \* frames X writes over the run (numbered 1..MaxFrames, in writing order)
  MaxLoss,       \* faults over the run (Die, Stuck, WriteFail, YDrop)
  MaxSelf,       \* restarts X asks for itself (OB-5)
  MaxMoves,      \* X's moves (relay to direct, P-6)
  MaxYRestarts,  \* Y's own restarts (R)
  Stall          \* TRUE: ReorderWait may expire behind a stuck stream

S == 1..MaxStreams
Frames == 1..MaxFrames
\* Restarts beyond the bound are explored by one step, so that RestartsBounded can be violated, never more.
RCap == 2 * MaxLoss + MaxSelf + 1

VARIABLES
  xs,       \* X's view of each stream: idle, pending (opened, no ACK), current, retired (FIN after a move), gone
  conn,     \* the connection each stream runs on (0: not opened)
  ep,       \* the epoch of X each stream belongs to (its frames are written in it)
  ch,       \* frames written on the stream and not yet read by Y (in flight or buffered)
  fin,      \* X closed the stream for writing
  xrst,     \* X's reset of the stream: "none", "restart", "plain"
  ys,       \* Y's view: none, accepted (placed in order), ended
  ylist,    \* Y's order of X's accepted streams not ended (P-6)
  expd,     \* streams allowed to read out of turn (ReorderWait expired)
  ackFl,    \* streams whose ACK is in flight to X
  sig,      \* streams on which Y's RESTART is in flight to X
  dead,     \* connections lost
  xSeen,    \* connections X knows lost
  ySeen,    \* connections Y knows lost
  stuck,    \* connections whose bytes no longer move (until lost)
  ex,       \* X's epoch
  nf,       \* the next frame X writes
  fs,       \* fs[f]: the stream frame f was written on (0: not written)
  dlv,      \* frames handed to Y's application, in order
  yRead,    \* frames Y took from a stream
  dropped,  \* frames Y could not deliver and signalled (YDrop)
  losses, restarts, selfR, moves, yR,
  yGap,     \* the mutants' gap during Y's restart
  yLoss,    \* ghost: streams whose frames were lost at Y (unread at an abrupt end, or dropped)
  sigFor,   \* ghost: streams whose loss Y signalled
  xSaw,     \* ghost: streams whose abrupt end X saw (lost, reset by Y, failed write, departure)
  badSig,   \* ghost: Y signalled on a stream already ended at Y
  noOpen,   \* ghost: streams that ended at Y with a loss while Y had no open stream of X left
  wTail     \* ghost: a moved stream's stuck tail was lost and signalled

vars == <<xs, conn, ep, ch, fin, xrst, ys, ylist, expd, ackFl, sig, dead, xSeen, ySeen, stuck, ex, nf, fs, dlv, yRead,
          dropped, losses, restarts, selfR, moves, yR, yGap, yLoss, sigFor, xSaw, badSig, noOpen, wTail>>
gh == <<yLoss, sigFor, xSaw, badSig, noOpen, wTail>>

\* ---- Rule operators (the mutants override them) ----
ResyncOnLoss == TRUE
ResyncOnRemoteReset == TRUE
SigTarget(s, l) == {l[i] : i \in 1..Len(l)}
HasSucc(s) == \E i, j \in 1..Len(ylist) : i < j /\ ylist[i] = s
SignalCond(s, code) == code # "restart" /\ HasSucc(s)
GapOnRestart == FALSE
DropSignals == TRUE
OwnCode == "restart"
ExpireSignals == FALSE
WatchRetired == TRUE
ConsumeIgnored == TRUE

Remove(l, s) == SelectSeq(l, LAMBDA t : t # s)
Live(c) == c \notin dead /\ c \notin stuck
Range(q) == {q[i] : i \in 1..Len(q)}
XLive == Conns \ xSeen
Session == {"current", "pending"}

TypeOK ==
  /\ xs \in [S -> {"idle", "pending", "current", "retired", "gone"}]
  /\ conn \in [S -> Conns \cup {0}] /\ ep \in [S -> Nat]
  /\ xrst \in [S -> {"none", "restart", "plain"}]
  /\ ys \in [S -> {"none", "accepted", "ended"}]
  /\ fs \in [Frames -> S \cup {0}]
  /\ restarts <= RCap

Init ==
  /\ xs = [s \in S |-> "idle"] /\ conn = [s \in S |-> 0] /\ ep = [s \in S |-> 0]
  /\ ch = [s \in S |-> <<>>] /\ fin = [s \in S |-> FALSE] /\ xrst = [s \in S |-> "none"]
  /\ ys = [s \in S |-> "none"] /\ ylist = <<>> /\ expd = {} /\ ackFl = {} /\ sig = {}
  /\ dead = {} /\ xSeen = {} /\ ySeen = {} /\ stuck = {}
  /\ ex = 1 /\ nf = 1 /\ fs = [f \in Frames |-> 0] /\ dlv = <<>> /\ yRead = {} /\ dropped = {}
  /\ losses = 0 /\ restarts = 0 /\ selfR = 0 /\ moves = 0 /\ yR = 0 /\ yGap = FALSE
  /\ yLoss = {} /\ sigFor = {} /\ xSaw = {} /\ badSig = FALSE /\ noOpen = {} /\ wTail = FALSE

Ychan == <<ys, ylist, expd, ackFl, ySeen, dlv, yRead, dropped, yGap, yR>>

-----------------------------------------------------------------------------
\* Sender X.

\* X leaves its session streams (current and opening): Q, the ones already ended (lost, or stopped by Y: nothing to
\* send on them); R, the ones X resets itself (a failed write); an opening one not in Q is reset; a current one not
\* in R or Q is closed gracefully (FIN). bump: the epoch ends (a restart, R); without it, a silent reopen (the mutants'
\* resync=false).
Reopen(R, Q, bump) ==
  /\ bump => restarts < RCap
  /\ xs' = [t \in S |-> IF xs[t] \in Session THEN "gone" ELSE xs[t]]
  /\ xrst' = [t \in S |-> IF t \in R \/ (xs[t] = "pending" /\ t \notin Q) THEN OwnCode ELSE xrst[t]]
  /\ fin' = [t \in S |-> IF xs[t] = "current" /\ t \notin R \cup Q THEN TRUE ELSE fin[t]]
  /\ IF bump THEN ex' = ex + 1 /\ restarts' = restarts + 1 ELSE UNCHANGED <<ex, restarts>>
  /\ xSaw' = xSaw \cup R \cup Q

XOpen ==
  /\ ~\E t \in S : xs[t] \in Session
  /\ \E c \in XLive, s \in S :
       /\ xs[s] = "idle" /\ \A t \in S : t < s => xs[t] # "idle"
       /\ xs' = [xs EXCEPT ![s] = "pending"] /\ conn' = [conn EXCEPT ![s] = c] /\ ep' = [ep EXCEPT ![s] = ex]
  /\ UNCHANGED <<ch, fin, xrst, sig, dead, xSeen, stuck, ex, nf, fs, losses, restarts, selfR, moves>>
  /\ UNCHANGED Ychan /\ UNCHANGED gh

\* P-6: while current, a new stream on another connection, in the same epoch; the swap comes with its ACK.
XMove ==
  /\ moves < MaxMoves /\ ~\E t \in S : xs[t] = "pending"
  /\ \E cur \in S, c \in XLive, s \in S :
       /\ xs[cur] = "current" /\ c # conn[cur]
       /\ xs[s] = "idle" /\ \A t \in S : t < s => xs[t] # "idle"
       /\ xs' = [xs EXCEPT ![s] = "pending"] /\ conn' = [conn EXCEPT ![s] = c] /\ ep' = [ep EXCEPT ![s] = ex]
  /\ moves' = moves + 1
  /\ UNCHANGED <<ch, fin, xrst, sig, dead, xSeen, stuck, ex, nf, fs, losses, restarts, selfR>>
  /\ UNCHANGED Ychan /\ UNCHANGED gh

\* The ACK: the opening stream becomes the session's; after a move, the old one is closed (FIN) and retired.
XAck(s) ==
  /\ s \in ackFl /\ conn[s] \notin dead
  /\ IF xs[s] = "pending"
     THEN /\ xs' = [t \in S |-> IF t = s THEN "current" ELSE IF xs[t] = "current" THEN "retired" ELSE xs[t]]
          /\ fin' = [t \in S |-> IF xs[t] = "current" THEN TRUE ELSE fin[t]]
     ELSE UNCHANGED <<xs, fin>>
  /\ ackFl' = ackFl \ {s}
  /\ UNCHANGED <<conn, ep, ch, xrst, sig, dead, xSeen, stuck, ex, nf, fs, losses, restarts, selfR, moves>>
  /\ UNCHANGED <<ys, ylist, expd, ySeen, dlv, yRead, dropped, yGap, yR>> /\ UNCHANGED gh

\* A Send waits for the ACK of the stream: X writes on its current stream only.
XWrite ==
  /\ nf <= MaxFrames
  /\ \E s \in S :
       /\ xs[s] = "current" /\ conn[s] \notin xSeen /\ xrst[s] = "none"
       /\ ch' = [ch EXCEPT ![s] = Append(@, nf)] /\ fs' = [fs EXCEPT ![nf] = s]
  /\ nf' = nf + 1
  /\ UNCHANGED <<xs, conn, ep, fin, xrst, sig, dead, xSeen, stuck, ex, losses, restarts, selfR, moves>>
  /\ UNCHANGED Ychan /\ UNCHANGED gh

\* X learns that a connection is lost: a session stream of its own on it (current, opening, or retired after a move in
\* the current epoch and not yet closed by Y: WatchRetired) restarts X (S), or, with no connection left, the peer
\* departs (PeerDown: the epoch ends too). An older retired stream on it is simply gone.
XSeeDead(c) ==
  /\ c \in dead /\ c \notin xSeen
  /\ xSeen' = xSeen \cup {c}
  /\ LET Q == {t \in S : conn[t] = c /\ (xs[t] \in Session \/ (WatchRetired /\ xs[t] = "retired" /\ ep[t] = ex))} IN
     IF XLive' = {}
     THEN /\ restarts < RCap
          /\ xs' = [t \in S |-> IF xs[t] \in Session \/ (xs[t] = "retired" /\ conn[t] = c) THEN "gone" ELSE xs[t]]
          /\ ex' = ex + 1 /\ restarts' = restarts + 1
          /\ xSaw' = xSaw \cup {t \in S : xs[t] \in Session}
          /\ UNCHANGED <<xrst, fin>>
     ELSE IF Q = {}
     THEN /\ xs' = [t \in S |-> IF xs[t] = "retired" /\ conn[t] = c THEN "gone" ELSE xs[t]]
          /\ UNCHANGED <<xrst, fin, ex, restarts, xSaw>>
     ELSE /\ Reopen({}, Q, ResyncOnLoss)
  /\ UNCHANGED <<conn, ep, ch, sig, dead, stuck, nf, fs, losses, selfR, moves>>
  /\ UNCHANGED Ychan /\ UNCHANGED <<yLoss, sigFor, badSig, noOpen, wTail>>

\* Y's RESTART reaches X: on its current stream (after the ACK) or its opening one (before), X restarts (S); on a
\* stream it retired after a move in its current epoch, its watcher still reads Y's reset (WatchRetired); on a stream
\* X detached in an older epoch, it changes nothing.
XSig(t) ==
  /\ t \in sig /\ conn[t] \notin dead
  /\ IF xs[t] = "current" THEN Reopen({}, {t}, ResyncOnRemoteReset) /\ sig' = sig \ {t}
     ELSE IF xs[t] = "pending" \/ (WatchRetired /\ xs[t] = "retired" /\ ep[t] = ex)
          THEN Reopen({}, {t}, TRUE) /\ sig' = sig \ {t}
     ELSE /\ sig' = IF ConsumeIgnored THEN sig \ {t} ELSE sig
          /\ UNCHANGED <<xs, xrst, fin, ex, restarts, xSaw>>
  /\ UNCHANGED <<conn, ep, ch, dead, xSeen, stuck, nf, fs, losses, selfR, moves>>
  /\ UNCHANGED Ychan /\ UNCHANGED <<yLoss, sigFor, badSig, noOpen, wTail>>

\* X's watcher of a retired stream reads Y's close of it: Y read it to its FIN, nothing of it can be lost any more.
XDone(t) ==
  /\ xs[t] = "retired" /\ ys[t] = "ended" /\ t \notin sig /\ conn[t] \notin dead
  /\ xs' = [xs EXCEPT ![t] = "gone"]
  /\ UNCHANGED <<conn, ep, ch, fin, xrst, sig, dead, xSeen, stuck, ex, nf, fs, losses, restarts, selfR, moves>>
  /\ UNCHANGED Ychan /\ UNCHANGED gh

\* A failed write (rule L): X resets the stream itself and restarts.
WriteFail ==
  /\ losses < MaxLoss
  /\ \E s \in S : xs[s] = "current" /\ Reopen({s}, {}, TRUE)
  /\ losses' = losses + 1
  /\ UNCHANGED <<conn, ep, ch, sig, dead, xSeen, stuck, nf, fs, selfR, moves>>
  /\ UNCHANGED Ychan /\ UNCHANGED <<yLoss, sigFor, badSig, noOpen, wTail>>

\* A restart X asks for itself (OB-5, an owed resync).
XSelf ==
  /\ selfR < MaxSelf
  /\ \E s \in S : xs[s] = "current"
  /\ Reopen({}, {}, TRUE)
  /\ selfR' = selfR + 1
  /\ UNCHANGED <<conn, ep, ch, sig, dead, xSeen, stuck, nf, fs, losses, moves>>
  /\ UNCHANGED Ychan /\ UNCHANGED <<yLoss, sigFor, badSig, noOpen, wTail>>

-----------------------------------------------------------------------------
\* Receiver Y.

\* The position from which Y reads s: the head of its order, or a stream whose wait expired.
CanRead(s) == Live(conn[s]) /\ \E i \in 1..Len(ylist) : ylist[i] = s /\ (i = 1 \/ s \in expd)

\* Y stops reading the streams T and sends RESTART on each (STOP_SENDING, and a reset of its own direction): their
\* unread frames are lost to Y; the streams end (the one whose end caused it among them) leave Y's order.
Signal(T, end, base) ==
  /\ ys' = [u \in S |-> IF u \in T \cup end THEN "ended" ELSE ys[u]]
  /\ ylist' = SelectSeq(ylist, LAMBDA u : u \notin T \cup end)
  /\ ch' = [u \in S |-> IF u \in T \cup end THEN <<>> ELSE base[u]]
  /\ sig' = sig \cup T
  /\ badSig' = (badSig \/ \E u \in T : ys[u] = "ended" \/ u \in end)

YAccept(s) ==
  /\ xs[s] # "idle" /\ ys[s] = "none" /\ Live(conn[s])
  /\ ys' = [ys EXCEPT ![s] = "accepted"] /\ ylist' = Append(ylist, s) /\ ackFl' = ackFl \cup {s}
  /\ UNCHANGED <<xs, conn, ep, ch, fin, xrst, expd, sig, dead, xSeen, ySeen, stuck, ex, nf, fs, dlv, yRead, dropped>>
  /\ UNCHANGED <<losses, restarts, selfR, moves, yR, yGap>> /\ UNCHANGED gh

\* Y reads the next frame of s and hands it to its application; (R) there is no window in which it cannot.
YRead(s) ==
  /\ ys[s] = "accepted" /\ CanRead(s) /\ ch[s] # <<>>
  /\ ch' = [ch EXCEPT ![s] = Tail(@)] /\ yRead' = yRead \cup {Head(ch[s])}
  /\ dlv' = IF yGap THEN dlv ELSE Append(dlv, Head(ch[s]))
  /\ UNCHANGED <<xs, conn, ep, fin, xrst, ys, ylist, expd, ackFl, sig, dead, xSeen, ySeen, stuck, ex, nf, fs, dropped>>
  /\ UNCHANGED <<losses, restarts, selfR, moves, yR, yGap>> /\ UNCHANGED gh

\* A graceful end: everything read, then the FIN.
YFin(s) ==
  /\ ys[s] = "accepted" /\ CanRead(s) /\ ch[s] = <<>> /\ fin[s] /\ xrst[s] = "none"
  /\ ys' = [ys EXCEPT ![s] = "ended"] /\ ylist' = Remove(ylist, s)
  /\ UNCHANGED <<xs, conn, ep, ch, fin, xrst, expd, ackFl, sig, dead, xSeen, ySeen, stuck, ex, nf, fs, dlv, yRead>>
  /\ UNCHANGED <<dropped, losses, restarts, selfR, moves, yR, yGap>> /\ UNCHANGED gh

\* An abrupt end, wherever s stands in the order: X's reset (it wins over unread frames) or the loss of its
\* connection. If s has a successor and the code is not RESTART, Y signals on every accepted open stream of X (S).
YEndAbrupt(s) ==
  /\ ys[s] = "accepted" /\ (xrst[s] # "none" \/ conn[s] \in ySeen)
  /\ LET code == IF conn[s] \in ySeen THEN "loss" ELSE xrst[s]
         rest == Remove(ylist, s)
         T == IF SignalCond(s, code) THEN SigTarget(s, rest) ELSE {}
         lost == {u \in {s} \cup T : ch[u] # <<>>}
     IN /\ IF T # {}
           THEN /\ Signal(T, {s}, ch)
                /\ sigFor' = sigFor \cup {s} \cup T
                /\ wTail' = (wTail \/ (xs[s] = "retired" /\ conn[s] \in stuck /\ ch[s] # <<>>))
           ELSE /\ ys' = [ys EXCEPT ![s] = "ended"] /\ ylist' = rest /\ ch' = [ch EXCEPT ![s] = <<>>]
                /\ UNCHANGED <<sig, sigFor, badSig, wTail>>
        /\ yLoss' = yLoss \cup lost
        /\ noOpen' = IF rest = <<>> /\ ch[s] # <<>> THEN noOpen \cup {s} ELSE noOpen
  /\ UNCHANGED <<xs, conn, ep, fin, xrst, expd, ackFl, dead, xSeen, ySeen, stuck, ex, nf, fs, dlv, yRead, dropped>>
  /\ UNCHANGED <<losses, restarts, selfR, moves, yR, yGap, xSaw>>

YSeeDead(c) ==
  /\ c \in dead /\ c \notin ySeen
  /\ ySeen' = ySeen \cup {c}
  /\ UNCHANGED <<xs, conn, ep, ch, fin, xrst, ys, ylist, expd, ackFl, sig, dead, xSeen, stuck, ex, nf, fs, dlv, yRead>>
  /\ UNCHANGED <<dropped, losses, restarts, selfR, moves, yR, yGap>> /\ UNCHANGED gh

\* ReorderWait: behind a stuck stream, the next one may read out of turn (it drops nothing).
Expire(s) ==
  /\ Stall /\ Len(ylist) >= 2 /\ ylist[2] = s /\ conn[ylist[1]] \in stuck /\ s \notin expd
  /\ expd' = expd \cup {s}
  /\ IF ExpireSignals
     THEN /\ Signal(Range(ylist), {}, ch) /\ sigFor' = sigFor \cup Range(ylist)
          /\ yLoss' = yLoss \cup {u \in Range(ylist) : ch[u] # <<>>}
     ELSE UNCHANGED <<ys, ylist, ch, sig, badSig, sigFor, yLoss>>
  /\ UNCHANGED <<xs, conn, ep, fin, xrst, ackFl, dead, xSeen, ySeen, stuck, ex, nf, fs, dlv, yRead, dropped>>
  /\ UNCHANGED <<losses, restarts, selfR, moves, yR, yGap, xSaw, noOpen, wTail>>

\* A frame Y read and cannot deliver (R-E3's dropQueuedLocked, a park, a waiting stream given up at UpWait): Y
\* sends RESTART on every accepted open stream of X (the drop at inbound.go:215 becomes a reset with RESTART).
YDrop(s) ==
  /\ losses < MaxLoss /\ ys[s] = "accepted" /\ CanRead(s) /\ ch[s] # <<>>
  /\ losses' = losses + 1
  /\ yRead' = yRead \cup {Head(ch[s])} /\ dropped' = dropped \cup {Head(ch[s])}
  /\ IF DropSignals
     THEN /\ Signal(SigTarget(s, ylist), {}, [ch EXCEPT ![s] = Tail(@)]) /\ sigFor' = sigFor \cup SigTarget(s, ylist)
     ELSE /\ ch' = [ch EXCEPT ![s] = Tail(@)] /\ UNCHANGED <<ys, ylist, sig, badSig, sigFor>>
  /\ yLoss' = yLoss \cup {s}
  /\ UNCHANGED <<xs, conn, ep, fin, xrst, expd, ackFl, dead, xSeen, ySeen, stuck, ex, nf, fs, dlv>>
  /\ UNCHANGED <<restarts, selfR, moves, yR, yGap, xSaw, noOpen, wTail>>

\* Y restarts its own session toward X (R): PeerDown and PeerUp in one step, nothing of X's streams changes. The
\* mutants' gap: a window in which Y reads X's frames and cannot deliver them (inbound.go:215).
YRestart ==
  /\ yR < MaxYRestarts
  /\ yR' = yR + 1 /\ yGap' = GapOnRestart
  /\ UNCHANGED <<xs, conn, ep, ch, fin, xrst, ys, ylist, expd, ackFl, sig, dead, xSeen, ySeen, stuck, ex, nf, fs, dlv>>
  /\ UNCHANGED <<yRead, dropped, losses, restarts, selfR, moves>> /\ UNCHANGED gh
YRestartEnd ==
  /\ yGap /\ yGap' = FALSE
  /\ UNCHANGED <<xs, conn, ep, ch, fin, xrst, ys, ylist, expd, ackFl, sig, dead, xSeen, ySeen, stuck, ex, nf, fs, dlv>>
  /\ UNCHANGED <<yRead, dropped, losses, restarts, selfR, moves, yR>> /\ UNCHANGED gh

-----------------------------------------------------------------------------
\* Connections.

Die(c) ==
  /\ losses < MaxLoss /\ c \notin dead
  /\ dead' = dead \cup {c} /\ losses' = losses + 1
  /\ UNCHANGED <<xs, conn, ep, ch, fin, xrst, sig, xSeen, stuck, ex, nf, fs, restarts, selfR, moves>>
  /\ UNCHANGED Ychan /\ UNCHANGED gh

\* A move whose old stream's tail is stuck (its bytes no longer move) until its connection is lost.
Stuck(c) ==
  /\ losses < MaxLoss /\ Live(c)
  /\ \E s \in S : xs[s] = "retired" /\ conn[s] = c /\ ys[s] = "accepted" /\ ch[s] # <<>>
  /\ stuck' = stuck \cup {c} /\ losses' = losses + 1
  /\ UNCHANGED <<xs, conn, ep, ch, fin, xrst, sig, dead, xSeen, ex, nf, fs, restarts, selfR, moves>>
  /\ UNCHANGED Ychan /\ UNCHANGED gh
\* P-15 or QUIC's idle timeout ends a stuck connection.
StuckDie(c) ==
  /\ c \in stuck /\ c \notin dead
  /\ dead' = dead \cup {c}
  /\ UNCHANGED <<xs, conn, ep, ch, fin, xrst, sig, xSeen, stuck, ex, nf, fs, losses, restarts, selfR, moves>>
  /\ UNCHANGED Ychan /\ UNCHANGED gh

-----------------------------------------------------------------------------

Next ==
  \/ XOpen \/ XMove \/ XWrite \/ WriteFail \/ XSelf \/ YRestart \/ YRestartEnd
  \/ \E s \in S : XAck(s) \/ XSig(s) \/ XDone(s) \/ YAccept(s) \/ YRead(s) \/ YFin(s) \/ YEndAbrupt(s) \/ YDrop(s) \/ Expire(s)
  \/ \E c \in Conns : XSeeDead(c) \/ YSeeDead(c) \/ Die(c) \/ Stuck(c) \/ StuckDie(c)

Fairness ==
  /\ WF_vars(XOpen) /\ WF_vars(XWrite) /\ WF_vars(YRestartEnd)
  /\ \A s \in S : WF_vars(XAck(s)) /\ WF_vars(XSig(s)) /\ WF_vars(XDone(s)) /\ WF_vars(YAccept(s)) /\ WF_vars(YRead(s)) /\ WF_vars(YFin(s))
                  /\ WF_vars(YEndAbrupt(s)) /\ WF_vars(Expire(s))
  /\ \A c \in Conns : WF_vars(XSeeDead(c)) /\ WF_vars(YSeeDead(c)) /\ WF_vars(StuckDie(c))

Spec == Init /\ [][Next]_vars /\ Fairness

-----------------------------------------------------------------------------
\* Properties.

\* Every frame written is delivered, or X's epoch passed the epoch it was written in; and the frames of the current
\* epoch reach Y's application in the order written.
Repaired == \A f \in Frames : fs[f] # 0 => (f \in Range(dlv) \/ ex > ep[fs[f]])
CurOrder == LET d == SelectSeq(dlv, LAMBDA f : ep[fs[f]] = ex) IN \A i, j \in 1..Len(d) : i < j => d[i] < d[j]
\* The fair steps (the protocol's own, as opposed to the faults); quiescent: none is enabled.
FairStep ==
  \/ XOpen \/ XWrite \/ YRestartEnd
  \/ \E s \in S : XAck(s) \/ XSig(s) \/ XDone(s) \/ YAccept(s) \/ YRead(s) \/ YFin(s) \/ YEndAbrupt(s) \/ Expire(s)
  \/ \E c \in Conns : XSeeDead(c) \/ YSeeDead(c) \/ StuckDie(c)
Quiescent == ~ENABLED FairStep
\* P-18, rule L (end to end): no loss is silent; an invariant at quiescent states, with Quiesces.
NoSilentLoss == Quiescent => Repaired /\ CurOrder
Quiesces == <>Quiescent
\* P-18 (S), termination: at most two restarts per loss (X sees it, Y signals it), plus the ones X asked for.
RestartsBounded == restarts <= 2 * losses + selfR
\* P-18 (R): no frame is read by Y without being handed to its application, except a signalled drop.
NoGapRestart == yRead \subseteq Range(dlv) \cup dropped
\* P-18 (S): Y sends RESTART only on a stream still open at Y (never on the one that ended: it may be FINed).
SignalOnOpen == ~badSig
\* P-18 (S): a loss at Y is signalled, or X sees the stream's end, or X's epoch already passed the stream's.
SignalOrSenderSees == \A s \in S : (s \in yLoss) ~> (s \in sigFor \/ s \in xSaw \/ ex > ep[s])

\* Witnesses (invariants the sound model must violate).
\* A moved stream's stuck tail is lost and signalled on the successor.
NoTailRepaired == ~wTail
\* One loss gives two restarts (X sees it and Y signals it), under cross-stream reordering.
NoRedundantRestart == restarts - selfR <= losses
\* Y lost frames with no open stream of X left, and X saw the end itself.
NoOpenLeftSeen == \A s \in S : ~(s \in noOpen /\ s \in xSaw)
=============================================================================
