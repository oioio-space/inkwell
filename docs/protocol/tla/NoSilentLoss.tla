----------------------------- MODULE NoSilentLoss -----------------------------
(***************************************************************************)
(* Block NI2br (rule P-18 « Aucune perte silencieuse », rule L §5.5; it    *)
(* supersedes NI2b's RESTART design): no loss between two peers is silent, *)
(* whichever side sees it. Rule: whoever sees a loss restarts ITS OWN      *)
(* session with (R) (PeerDown and PeerUp in one step, the connection kept; *)
(* paced and coalesced: Node.Resync); the in-band handshake of the webview *)
(* adapter (frontend/src/net/WailsNetworkAdapter.ts) then restarts the     *)
(* other side: on PeerUp the restarted side sends `arrive`; the other side,*)
(* when the peer is announced, runs #gone (peer-disconnected: its repo     *)
(* drops its sync state, sentHashes included), answers `welcome` and       *)
(* announces it again (peer-candidate: beginSync); a `welcome` from an     *)
(* announced peer is ignored. No signal on any stream, no stream code.     *)
(*                                                                         *)
(* Two peers X and Y, two lanes (lane[p]: what p sent the other, in order, *)
(* not yet read). X's changes go to Y (the reverse direction is symmetric);*)
(* both lanes carry the handshake. The epoch of a peer (ep) is the life of *)
(* its sync state for the other: #gone ends it and clears X's sentHashes   *)
(* (sent), so X sends again, once announced, every change Y lacks (here:   *)
(* every change, a superset). The end-to-end property: at every quiescent  *)
(* state Y holds every change of X and both sides have each other          *)
(* announced (NoSilentLoss); every lost frame of X's epoch e is followed   *)
(* by X's epoch passing e (LossRestartsSender).                            *)
(*                                                                         *)
(* Loss paths (faults, MaxLoss over the run), each with the side(s) that   *)
(* see it, which then owe a restart (owed, coalesced as Node.Resync does): *)
(*   LoseCur  the current stream's unread frames: its connection lost while*)
(*            another lives, P-15 supersede, a reset by the peer after the *)
(*            ACK (stream.go:385 outLost): the receiver sees the stream end*)
(*            without its FIN (ReceiverSeesAbrupt); the sender does not    *)
(*            restart (decision 3 of the plan; its restart is redundant:   *)
(*            README « NoSilentLoss », equivalent mutants);                *)
(*   WriteFail the same frames lost by a failed write: the sender keeps    *)
(*            its rule-L restart (SenderSeesLost), the receiver sees the   *)
(*            reset (ReceiverSeesAbrupt);                                  *)
(*   LoseTail the unread tail of a stream the sender FINed after a move    *)
(*            (P-6), its connection lost: only the receiver sees it (the   *)
(*            sender detached the stream);                                 *)
(*   RDrop    a frame the receiver read and dropped (R-E3's                *)
(*            dropQueuedLocked, scope.go:327) while the peer stays         *)
(*            connected: only the receiver; when the closed connection was *)
(*            the last one, both sides see the departure: that case is     *)
(*            Depart (what is in flight lost, both PeerDowns);             *)
(*   Depart   every connection lost: PeerDown on both sides, the in-flight *)
(*            frames lost, frames read while down dropped (park, the       *)
(*            receiver's window inbound.go deliver !ps.up) until each      *)
(*            side's own PeerUp (Reconnect);                               *)
(*   HoldOverflow Y's hold queue overflows (AH-3): Y drops what it held,   *)
(*            runs #gone, waits a cooldown dropping all of X, then sends   *)
(*            `arrive` (scheduleReset).                                    *)
(* Webview drops that no transport sees, and which the handshake must      *)
(* cover: X's data read while Y has X unannounced (admission.ts:172);      *)
(* anything read during a cooldown; what a peer held when it accepts a     *)
(* handshake (admission reset). The `arrive` budget (admission.ts:355-371):*)
(* Budget tokens, refilled with time (Refill); a refused `arrive` is kept  *)
(* (pending) and retried once by a timer that fires after a refill         *)
(* (#schedulePending, 20 s); the timer slot is shared with scheduleReset's.*)
(*                                                                         *)
(* Rule operators (overridden by mutants/NoSilentLossMutants.tla):         *)
(*   GoneOnArrive       TRUE: an arrive from an announced peer runs #gone; *)
(*   SenderSeesLost     TRUE: the sender restarts on a failed write;       *)
(*   ReceiverSeesAbrupt TRUE: the receiver restarts on a stream that ended *)
(*                      without its FIN (LoseCur, LoseTail);               *)
(*   DropRestarts       TRUE: the receiver restarts on what it dropped;    *)
(*   StorePending       TRUE: a refused arrive is kept for the retry;      *)
(*   RetryEarly         FALSE: the retry fires only once a token is back   *)
(*                      (a monotonic clock);                               *)
(*   RetryRearm         "kept" (adopted): a retry that accepts nothing is  *)
(*                      re-armed while an arrive is kept; "never" (today's *)
(*                      code, mutant RetryEarly with a clock that is not   *)
(*                      monotonic); "always" (mutant): an interval, never  *)
(*                      cleared;                                           *)
(*   Answer             "welcome": what an accepted arrive is answered by; *)
(*   GapOnRestart       FALSE: an own restart has no window (R);           *)
(*   RestartVisible     FALSE: an own restart ends no stream abruptly (the *)
(*                      replaced stream is FINed: retireOut), so the other *)
(*                      side sees no loss in it;                           *)
(*   WelcomeRestarts    TRUE (model finding; today's code ignores a        *)
(*                      welcome from an announced peer, :658): such a      *)
(*                      welcome runs #gone too. A retried arrive is        *)
(*                      accepted out of its order with the peer's data: Y  *)
(*                      had welcomed an earlier arrive, X resumed sending, *)
(*                      Y held a frame; the late arrive makes Y drop it    *)
(*                      (admission reset) and its welcome, ignored by X,   *)
(*                      restarts nothing.                                  *)
(*                                                                         *)
(* Not modelled: time beyond the token refill and the 20 s timer (the      *)
(* pacing of Node.Resync, 2 s doubling to 60 s: Go tests); the Automerge   *)
(* exchange inside one epoch (assumed to converge on a loss-free epoch:    *)
(* automerge-repo's own tests); stream-level order (InboundLifecycle,      *)
(* the former NoSilentLoss): the lanes are FIFO, a loss removes a prefix   *)
(* or a suffix of what is in flight; a Byzantine peer (its arrives are     *)
(* rate-limited by the budget, what it forces is bounded in time).         *)
(***************************************************************************)
EXTENDS Naturals, Sequences, FiniteSets

CONSTANTS
  MaxChanges,  \* X's changes (1..MaxChanges), all made before the run
  MaxLoss,     \* faults over the run (LoseCur, LoseTail, RDrop, Depart, HoldOverflow)
  MaxSelf,     \* restarts asked without a loss (OB-5, an epoch change)
  Budget,      \* tokens of the arrive budget (scaled down from 3)
  Hold         \* TRUE: Y may hold X's data (AH), and its hold may overflow

P == {"X", "Y"}
Q(p) == IF p = "X" THEN "Y" ELSE "X"
Changes == 1..MaxChanges
\* Own restarts and #gone runs beyond the bounds are explored by one step, so that RestartsBounded can be violated.
OCap == 2 * MaxLoss + MaxSelf + 1
GCap == 3 * (2 * MaxLoss + MaxSelf) + 1
Data == [t : {"data"}, c : Changes, e : 0..GCap]
Hs == [t : {"arrive", "welcome"}]
Msg == Data \cup Hs

VARIABLES
  ann,     \* ann[p]: p's adapter has the other announced (its repo syncs with it)
  ep,      \* ep[p]: p's epoch (#gone runs)
  sent,    \* X's sentHashes in its current epoch
  have,    \* the changes Y holds
  held,    \* X's data Y holds back (AH), handed over later
  lane,    \* lane[p]: what p sent the other, not yet read (FIFO)
  pend,    \* pend[p]: p keeps a refused arrive of the other
  tmr,     \* tmr[p]: p's timer slot for the other: none, pending (#schedulePending), reset (#scheduleReset)
  tok,     \* tok[p]: p's arrive tokens for the other
  blk,     \* blk[p]: p's cooldown for the other (AH-3)
  down,    \* down[p]: p's transport has the other down (Depart, or an own restart's window)
  owed,    \* owed[p]: p saw a loss and owes an own restart (Node.Resync, coalesced)
  losses, selfR,
  own,     \* ghost: restarts a side starts itself (an owed Node.Resync, a departure's PeerDown; a hold overflow, which the
           \* adapter runs itself, without Node.Resync, hence without owed); each ends in at most one arrive
  gones,   \* ghost: #gone runs
  arr,     \* ghost: arrives sent
  lostEp,  \* ghost: X's epochs in which one of X's frames was lost
  tailData,\* ghost: a moved stream's tail carrying data was lost
  retried, \* ghost: a refused arrive was accepted by the retry
  window   \* ghost: an arrive passed while the reset timer held the slot (the shared slot)

vars == <<ann, ep, sent, have, held, lane, pend, tmr, tok, blk, down, owed, losses, selfR, own, gones, arr, lostEp,
          tailData, retried, window>>
gh == <<tailData, retried, window>>

\* ---- Rule operators (the mutants override them) ----
GoneOnArrive == TRUE
SenderSeesLost == TRUE
ReceiverSeesAbrupt == TRUE
DropRestarts == TRUE
StorePending == TRUE
RetryEarly == FALSE
Answer == "welcome"
GapOnRestart == FALSE
RestartVisible == FALSE
WelcomeRestarts == TRUE
RetryRearm == "kept"

TypeOK ==
  /\ ann \in [P -> BOOLEAN] /\ ep \in [P -> 0..GCap] /\ sent \subseteq Changes /\ have \subseteq Changes
  /\ held \subseteq Data /\ \A p \in P : \A i \in 1..Len(lane[p]) : lane[p][i] \in Msg
  /\ pend \in [P -> BOOLEAN] /\ tmr \in [P -> {"none", "pending", "reset"}] /\ tok \in [P -> 0..Budget]
  /\ blk \in [P -> BOOLEAN] /\ down \in [P -> BOOLEAN] /\ owed \in [P -> BOOLEAN]

\* The run starts synced: both announced, X's changes not sent yet.
Init ==
  /\ ann = [p \in P |-> TRUE] /\ ep = [p \in P |-> 0] /\ sent = {} /\ have = {} /\ held = {}
  /\ lane = [p \in P |-> <<>>] /\ pend = [p \in P |-> FALSE] /\ tmr = [p \in P |-> "none"]
  /\ tok = [p \in P |-> Budget] /\ blk = [p \in P |-> FALSE] /\ down = [p \in P |-> FALSE] /\ owed = [p \in P |-> FALSE]
  /\ losses = 0 /\ selfR = 0 /\ own = [p \in P |-> 0] /\ gones = [p \in P |-> 0] /\ arr = [p \in P |-> 0]
  /\ lostEp = {} /\ tailData = FALSE /\ retried = FALSE /\ window = FALSE

Range(s) == {s[i] : i \in 1..Len(s)}
EpsOf(S) == {m.e : m \in {x \in S : x.t = "data"}}
CanGone == gones["X"] + gones["Y"] < GCap
CanOwn == own["X"] + own["Y"] < OCap
Arrive == [t |-> "arrive"]

\* #gone at p: the epoch ends; X's sentHashes are cleared.
GoneAt(p) ==
  /\ CanGone
  /\ ep' = [ep EXCEPT ![p] = @ + 1] /\ gones' = [gones EXCEPT ![p] = @ + 1]
  /\ sent' = IF p = "X" THEN {} ELSE sent

\* What p's adapter forgets of the other's held data (admission reset), as lost frames.
HeldOut(p) == IF p = "Y" THEN held ELSE {}

-----------------------------------------------------------------------------
\* X's repo sends each change once per epoch, while it has Y announced.
XWrite(c) ==
  /\ ann["X"] /\ ~down["X"] /\ c \notin sent
  /\ lane' = [lane EXCEPT !["X"] = Append(@, [t |-> "data", c |-> c, e |-> ep["X"]])]
  /\ sent' = sent \cup {c}
  /\ UNCHANGED <<ann, ep, have, held, pend, tmr, tok, blk, down, owed, losses, selfR, own, gones, arr, lostEp>>
  /\ UNCHANGED gh

\* q accepts a handshake of kind k (#acceptHandshake); L: the lanes after the read. A welcome from an announced peer is
\* ignored today (WelcomeRestarts FALSE); otherwise q's held data of the other is dropped (admission reset); an arrive
\* from an announced peer runs #gone (GoneOnArrive), and so does a welcome from an announced peer (WelcomeRestarts: it
\* answers a late or duplicated arrive, on which the other side dropped what it held of q); an arrive is answered
\* (Answer), a welcome never; the peer is announced.
AcceptHs(q, k, L) ==
  IF k = "welcome" /\ ann[q] /\ ~WelcomeRestarts
  THEN /\ lane' = L /\ UNCHANGED <<ann, ep, sent, held, gones, arr, lostEp>>
  ELSE /\ held' = IF q = "Y" THEN {} ELSE held
       /\ lostEp' = lostEp \cup EpsOf(HeldOut(q))
       /\ IF ann[q] /\ (k = "welcome" \/ GoneOnArrive) THEN GoneAt(q) ELSE UNCHANGED <<ep, sent, gones>>
       /\ IF k = "arrive"
          THEN /\ lane' = [L EXCEPT ![q] = Append(@, [t |-> Answer])]
               /\ arr' = IF Answer = "arrive" THEN [arr EXCEPT ![q] = @ + 1] ELSE arr
          ELSE /\ lane' = L /\ UNCHANGED arr
       /\ ann' = [ann EXCEPT ![q] = TRUE]

\* q reads the head of lane[p].
Recv(p) ==
  LET q == Q(p)
      m == Head(lane[p])
      L == [lane EXCEPT ![p] = Tail(@)]
  IN
  /\ lane[p] # <<>>
  /\ \/ \* Dropped: q's transport has p down (park, the window), q's cooldown, or data from an unannounced peer.
        /\ down[q] \/ blk[q] \/ (m.t = "data" /\ ~ann[q])
        /\ lane' = L /\ lostEp' = lostEp \cup EpsOf({m})
        /\ UNCHANGED <<ann, ep, sent, have, held, pend, tmr, tok, blk, down, owed, losses, selfR, own, gones, arr>>
        /\ UNCHANGED gh
     \/ \* Data handed to Y's repo, or held (AH) while nothing else is.
        /\ ~down[q] /\ ~blk[q] /\ m.t = "data" /\ ann[q]
        /\ \/ have' = have \cup {m.c} /\ UNCHANGED held
           \/ Hold /\ held = {} /\ held' = {m} /\ UNCHANGED have
        /\ lane' = L
        /\ UNCHANGED <<ann, ep, sent, pend, tmr, tok, blk, down, owed, losses, selfR, own, gones, arr, lostEp>>
        /\ UNCHANGED gh
     \/ \* An arrive past the budget: kept for the retry (#schedulePending, unless the slot is taken).
        /\ ~down[q] /\ ~blk[q] /\ m.t = "arrive" /\ tok[q] = 0
        /\ pend' = [pend EXCEPT ![q] = StorePending]
        /\ tmr' = IF tmr[q] = "none" THEN [tmr EXCEPT ![q] = "pending"] ELSE tmr
        /\ lane' = L
        /\ UNCHANGED <<ann, ep, sent, have, held, tok, blk, down, owed, losses, selfR, own, gones, arr, lostEp>>
        /\ UNCHANGED gh
     \/ \* An arrive within the budget, or a welcome.
        /\ ~down[q] /\ ~blk[q] /\ m.t \in {"arrive", "welcome"} /\ (m.t = "arrive" => tok[q] >= 1)
        /\ IF m.t = "arrive"
           THEN tok' = [tok EXCEPT ![q] = @ - 1] /\ pend' = [pend EXCEPT ![q] = FALSE]
           ELSE UNCHANGED <<tok, pend>>
        /\ AcceptHs(q, m.t, L)
        /\ window' = (window \/ (m.t = "arrive" /\ tmr[q] = "reset"))
        /\ UNCHANGED <<have, tmr, blk, down, owed, losses, selfR, own, tailData, retried>>

\* The retry of a refused arrive (#schedulePending's timer): it fires once a token is back (20 s on a monotonic
\* clock; RetryEarly: maybe before), and accepts the kept arrive unless a cooldown runs or no token is back; otherwise
\* it is re-armed while the arrive is kept (RetryRearm "kept"), or the kept arrive is no longer retried ("never").
RetryFire(p) ==
  /\ tmr[p] = "pending" /\ (RetryEarly \/ ~pend[p] \/ tok[p] >= 1)
  /\ IF pend[p] /\ ~blk[p] /\ ~down[p] /\ tok[p] >= 1
     THEN /\ tmr' = IF RetryRearm = "always" THEN tmr ELSE [tmr EXCEPT ![p] = "none"]
          /\ tok' = [tok EXCEPT ![p] = @ - 1] /\ pend' = [pend EXCEPT ![p] = FALSE]
          /\ AcceptHs(p, "arrive", lane) /\ retried' = TRUE
     ELSE /\ tmr' = IF RetryRearm = "always" \/ (RetryRearm = "kept" /\ pend[p] /\ ~down[p])
                    THEN tmr ELSE [tmr EXCEPT ![p] = "none"]
          /\ UNCHANGED <<tok, pend, lane, ann, ep, sent, held, gones, arr, lostEp, retried>>
  /\ UNCHANGED <<have, blk, down, owed, losses, selfR, own, tailData, window>>

Refill(p) ==
  /\ tok[p] < Budget /\ tok' = [tok EXCEPT ![p] = @ + 1]
  /\ UNCHANGED <<ann, ep, sent, have, held, lane, pend, tmr, blk, down, owed, losses, selfR, own, gones, arr, lostEp>>
  /\ UNCHANGED gh

\* Y's repo takes what it held (the attestation came, the document is ready).
Release ==
  /\ \E m \in held : have' = have \cup {m.c} /\ held' = held \ {m}
  /\ UNCHANGED <<ann, ep, sent, lane, pend, tmr, tok, blk, down, owed, losses, selfR, own, gones, arr, lostEp>>
  /\ UNCHANGED gh

-----------------------------------------------------------------------------
\* Restarts.

\* An own restart (R): PeerDown (#disconnectPeer: #gone if announced, the kept arrive and the timer forgotten, the
\* held data dropped) and PeerUp (arrive) in one step. GapOnRestart (mutant): PeerUp comes later (Reconnect), frames
\* read in between are dropped. RestartVisible (mutant): the other side sees an abrupt end in it.
OwnRestart(p) ==
  /\ owed[p] /\ ~down[p] /\ CanOwn
  /\ owed' = [owed EXCEPT ![p] = FALSE, ![Q(p)] = @ \/ RestartVisible]
  /\ ann' = [ann EXCEPT ![p] = FALSE]
  /\ IF ann[p] THEN GoneAt(p) ELSE UNCHANGED <<ep, sent, gones>>
  /\ pend' = [pend EXCEPT ![p] = FALSE]
  /\ held' = IF p = "Y" THEN {} ELSE held
  /\ lostEp' = lostEp \cup EpsOf(HeldOut(p))
  /\ own' = [own EXCEPT ![p] = @ + 1]
  /\ IF GapOnRestart
     THEN /\ down' = [down EXCEPT ![p] = TRUE] /\ tmr' = [tmr EXCEPT ![p] = "none"] /\ UNCHANGED <<lane, arr>>
     ELSE /\ UNCHANGED down
          /\ IF blk[p]
             THEN tmr' = [tmr EXCEPT ![p] = "reset"] /\ UNCHANGED <<lane, arr>>
             ELSE /\ tmr' = [tmr EXCEPT ![p] = "none"]
                  /\ lane' = [lane EXCEPT ![p] = Append(@, Arrive)] /\ arr' = [arr EXCEPT ![p] = @ + 1]
  /\ UNCHANGED <<have, tok, blk, losses, selfR>> /\ UNCHANGED gh

\* p's PeerUp after a departure or a windowed restart (its PeerDown counted the own restart).
Reconnect(p) ==
  /\ down[p]
  /\ down' = [down EXCEPT ![p] = FALSE]
  /\ IF blk[p]
     THEN tmr' = [tmr EXCEPT ![p] = "reset"] /\ UNCHANGED <<lane, arr>>
     ELSE /\ lane' = [lane EXCEPT ![p] = Append(@, Arrive)] /\ arr' = [arr EXCEPT ![p] = @ + 1]
          /\ UNCHANGED tmr
  /\ UNCHANGED <<ann, ep, sent, have, held, pend, tok, blk, owed, losses, selfR, own, gones, lostEp>> /\ UNCHANGED gh

\* A restart asked without a loss (OB-5, an epoch change of the scope).
SelfRestart(p) ==
  /\ selfR < MaxSelf /\ ~down[p]
  /\ selfR' = selfR + 1 /\ owed' = [owed EXCEPT ![p] = TRUE]
  /\ UNCHANGED <<ann, ep, sent, have, held, lane, pend, tmr, tok, blk, down, losses, own, gones, arr, lostEp>>
  /\ UNCHANGED gh

Unblock(p) ==
  /\ blk[p] /\ blk' = [blk EXCEPT ![p] = FALSE]
  /\ UNCHANGED <<ann, ep, sent, have, held, lane, pend, tmr, tok, down, owed, losses, selfR, own, gones, arr, lostEp>>
  /\ UNCHANGED gh

\* #scheduleReset's timer: after the cooldown, arrive.
ResetFire(p) ==
  /\ tmr[p] = "reset" /\ ~blk[p] /\ ~down[p]
  /\ tmr' = [tmr EXCEPT ![p] = "none"]
  /\ lane' = [lane EXCEPT ![p] = Append(@, Arrive)] /\ arr' = [arr EXCEPT ![p] = @ + 1]
  /\ UNCHANGED <<ann, ep, sent, have, held, pend, tok, blk, down, owed, losses, selfR, own, gones, lostEp>>
  /\ UNCHANGED gh

-----------------------------------------------------------------------------
\* Faults.

\* The current stream's unread frames from position i on are lost; sender: whether the sender restarts.
CutCur(p, i, sender) ==
  /\ losses < MaxLoss /\ ~down[p] /\ ~down[Q(p)] /\ i \in 1..Len(lane[p])
  /\ losses' = losses + 1
  /\ lane' = [lane EXCEPT ![p] = SubSeq(@, 1, i - 1)]
  /\ lostEp' = lostEp \cup EpsOf(Range(SubSeq(lane[p], i, Len(lane[p]))))
  /\ owed' = [owed EXCEPT ![p] = @ \/ sender, ![Q(p)] = @ \/ ReceiverSeesAbrupt]
  /\ UNCHANGED <<ann, ep, sent, have, held, pend, tmr, tok, blk, down, selfR, own, gones, arr>> /\ UNCHANGED gh
\* outLost: a connection lost while another lives, P-15 supersede, a reset by the peer after the ACK.
LoseCur(p, i) == CutCur(p, i, FALSE)
\* A failed write (rule L): the sender resets the stream and restarts.
WriteFail(p, i) == CutCur(p, i, SenderSeesLost)

\* The unread tail (frames 1..j) of a stream the sender FINed after a move is lost with its connection; what follows
\* travels on the new stream. The sender detached it: only the receiver sees the end without the FIN.
LoseTail(p, j) ==
  /\ losses < MaxLoss /\ ~down[p] /\ ~down[Q(p)] /\ j \in 1..Len(lane[p])
  /\ losses' = losses + 1
  /\ lane' = [lane EXCEPT ![p] = SubSeq(@, j + 1, Len(@))]
  /\ lostEp' = lostEp \cup EpsOf(Range(SubSeq(lane[p], 1, j)))
  /\ tailData' = (tailData \/ EpsOf(Range(SubSeq(lane[p], 1, j))) # {})
  /\ owed' = [owed EXCEPT ![Q(p)] = @ \/ ReceiverSeesAbrupt]
  /\ UNCHANGED <<ann, ep, sent, have, held, pend, tmr, tok, blk, down, selfR, own, gones, arr, retried, window>>

\* The receiver reads a frame and drops it (R-E3's dropQueuedLocked).
RDrop(p) ==
  /\ losses < MaxLoss /\ ~down[Q(p)] /\ lane[p] # <<>>
  /\ losses' = losses + 1
  /\ lane' = [lane EXCEPT ![p] = Tail(@)] /\ lostEp' = lostEp \cup EpsOf({Head(lane[p])})
  /\ owed' = [owed EXCEPT ![Q(p)] = @ \/ DropRestarts]
  /\ UNCHANGED <<ann, ep, sent, have, held, pend, tmr, tok, blk, down, selfR, own, gones, arr>> /\ UNCHANGED gh

\* Every connection lost: PeerDown on both sides (#disconnectPeer), what is in flight lost; each side's PeerUp later.
Depart ==
  /\ losses < MaxLoss /\ ~down["X"] /\ ~down["Y"] /\ own["X"] + own["Y"] + 2 <= OCap
  /\ losses' = losses + 1 /\ own' = [p \in P |-> own[p] + 1]
  /\ lane' = [p \in P |-> <<>>]
  /\ lostEp' = lostEp \cup EpsOf(Range(lane["X"]) \cup held)
  /\ down' = [p \in P |-> TRUE] /\ owed' = [p \in P |-> FALSE]
  /\ ann' = [p \in P |-> FALSE] /\ pend' = [p \in P |-> FALSE] /\ tmr' = [p \in P |-> "none"] /\ held' = {}
  /\ LET g == {p \in P : ann[p]} IN
       /\ (g # {} => gones["X"] + gones["Y"] + Cardinality(g) <= GCap)
       /\ ep' = [p \in P |-> IF p \in g THEN ep[p] + 1 ELSE ep[p]]
       /\ gones' = [p \in P |-> IF p \in g THEN gones[p] + 1 ELSE gones[p]]
       /\ sent' = IF "X" \in g THEN {} ELSE sent
  /\ UNCHANGED <<have, tok, blk, selfR, arr>> /\ UNCHANGED gh

\* Y's hold queue overflows (AH-3, #hold): what it held is dropped, #gone, a cooldown, then arrive (#scheduleReset).
HoldOverflow ==
  /\ Hold /\ losses < MaxLoss /\ held # {} /\ ~down["Y"] /\ CanOwn
  /\ losses' = losses + 1
  /\ lostEp' = lostEp \cup EpsOf(held) /\ held' = {}
  /\ tmr' = [tmr EXCEPT !["Y"] = "reset"] /\ blk' = [blk EXCEPT !["Y"] = TRUE]
  /\ ann' = [ann EXCEPT !["Y"] = FALSE]
  /\ IF ann["Y"] THEN GoneAt("Y") ELSE UNCHANGED <<ep, sent, gones>>
  /\ own' = [own EXCEPT !["Y"] = @ + 1]
  /\ UNCHANGED <<have, lane, pend, tok, down, owed, selfR, arr>> /\ UNCHANGED gh

-----------------------------------------------------------------------------

Next ==
  \/ \E c \in Changes : XWrite(c)
  \/ \E p \in P : Recv(p) \/ RetryFire(p) \/ Refill(p) \/ OwnRestart(p) \/ Reconnect(p) \/ SelfRestart(p)
                  \/ Unblock(p) \/ ResetFire(p) \/ RDrop(p)
                  \/ \E i \in 1..Len(lane[p]) : LoseCur(p, i) \/ WriteFail(p, i) \/ LoseTail(p, i)
  \/ Release \/ Depart \/ HoldOverflow

\* The protocol's own steps (as opposed to the faults and the self restarts), weakly fair.
FairStep ==
  \/ \E c \in Changes : XWrite(c)
  \/ \E p \in P : Recv(p) \/ RetryFire(p) \/ Refill(p) \/ OwnRestart(p) \/ Reconnect(p) \/ Unblock(p) \/ ResetFire(p)
  \/ Release

Fairness ==
  /\ \A c \in Changes : WF_vars(XWrite(c))
  /\ \A p \in P : /\ WF_vars(Recv(p)) /\ WF_vars(RetryFire(p)) /\ WF_vars(Refill(p)) /\ WF_vars(OwnRestart(p))
                  /\ WF_vars(Reconnect(p)) /\ WF_vars(Unblock(p)) /\ WF_vars(ResetFire(p))
  /\ WF_vars(Release)

Spec == Init /\ [][Next]_vars /\ Fairness

-----------------------------------------------------------------------------
\* Properties.

Quiescent == ~ENABLED FairStep
\* P-18, rule L (end to end): at every quiescent state Y holds every change of X and each side has the other announced.
NoSilentLoss == Quiescent => (have = Changes /\ ann["X"] /\ ann["Y"])
\* P-18 (termination): the faults being bounded, the protocol's steps come to rest.
Quiesces == <>Quiescent
\* P-18: a frame of X lost in its epoch e is followed by X's epoch passing e (its sentHashes cleared).
LossRestartsSender == \A e \in 0..GCap : (e \in lostEp) ~> (ep["X"] > e)
\* P-18 (bounded restarts): each loss gives at most two own restarts (one per side that sees it), a departure two
\* PeerUps; each own restart at most three #gone runs (its own, the other side's on its arrive, its own again on a
\* welcome that finds it announced).
RestartsBounded == /\ own["X"] + own["Y"] <= 2 * losses + selfR
                   /\ gones["X"] + gones["Y"] <= 3 * (own["X"] + own["Y"])
\* P-18 (no ping-pong): every arrive comes from a PeerUp or the end of a cooldown, never from a handshake.
NoPingPong == arr["X"] + arr["Y"] <= own["X"] + own["Y"]

\* Witnesses (invariants the sound model must violate).
\* A moved stream's tail carrying data is lost, and the run comes to rest repaired.
NoTailRepaired == ~(Quiescent /\ tailData)
\* A refused arrive is accepted by the retry.
NoRetryAccepted == ~retried
\* An arrive passes the gate while #scheduleReset's timer holds the slot (#schedulePending would be a no-op).
NoSharedSlot == ~window
=============================================================================
