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
(* announces it again (peer-candidate: beginSync). A `welcome` ends no    *)
(* epoch (block NI2bw: one epoch per connection, simultaneous open         *)
(* included); a retried `arrive` whose acceptance dropped held data of the *)
(* peer is not answered: the dropper restarts its own session (P-18: it    *)
(* ends the epoch and sends its own `arrive`). No signal on any stream, no *)
(* stream code.                                                            *)
(*                                                                         *)
(* Two peers X and Y, two lanes (lane[p]: what p sent the other, in order, *)
(* not yet read); both lanes carry the handshake. The peers in Writers     *)
(* send changes, the peers in Holders may hold the other's data back (AH): *)
(* {"X"} and {"Y"} in the main run (X's changes go to Y, Y holds), both in *)
(* the symmetric run (NoSilentLossSym: late answers on alternate sides).   *)
(* The epoch of a peer (ep) is the life of its sync state for the other:   *)
(* #gone ends it and clears its sentHashes (sent), so it sends again, once *)
(* announced, every change the other lacks (here: every change, a          *)
(* superset). The end-to-end property: at every quiescent state each peer  *)
(* holds every change of the other and both sides have each other          *)
(* announced (NoSilentLoss); every lost frame of a writer's epoch e is     *)
(* followed by its epoch passing e (LossRestartsSender).                   *)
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
(*   HoldOverflow a holder's queue overflows (AH-3): it drops what it held,*)
(*            runs #gone, waits a cooldown dropping all of the other, then *)
(*            sends `arrive` (scheduleReset). The overflow is a fault      *)
(*            enabled whenever the hold is not empty: it stands for any    *)
(*            capacity (AH-3's 4 per document, 1028 per peer).             *)
(* Webview drops that no transport sees, and which the handshake must      *)
(* cover: data read from an unannounced peer (admission.ts:172);          *)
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
(*   WelcomeRestarts    FALSE (NI2bw): a welcome ends no epoch. TRUE is    *)
(*                      NI2br's rule (today's code, :672): a welcome from  *)
(*                      an announced peer runs #gone, which on a           *)
(*                      simultaneous open gives each side a second epoch;  *)
(*   LateAnswer         "restart" (NI2bw): a retried arrive (accepted by   *)
(*                      the timer, out of its order with the peer's data)  *)
(*                      whose acceptance dropped held data of the peer (its*)
(*                      hold queue for the peer not empty at acceptance,   *)
(*                      before the admission reset empties it) is          *)
(*                      not answered: the dropper restarts its own session *)
(*                      (#restart: #gone, the peer unannounced, an own     *)
(*                      arrive), whose arrive ends the peer's epoch        *)
(*                      (NI2br finding 1: Y had welcomed an earlier        *)
(*                      arrive, X resumed sending, Y held a frame; the     *)
(*                      late arrive makes Y drop it). "welcome": NI2br;    *)
(*   AwaitMode          "none" (NI2bw): any accepted handshake answers our *)
(*                      own arrive. The rejected candidates of the plan:   *)
(*                      "strict" (an arrive that crosses ours is answered  *)
(*                      but the peer is announced only on its welcome),    *)
(*                      "keep" (the peer is announced on the crossing      *)
(*                      arrive, the wait kept until a welcome); in both, a *)
(*                      welcome that answers our wait ends no epoch;       *)
(*   SupersedeKept      FALSE: an accepted welcome leaves a kept arrive    *)
(*                      (the "keep" candidate needs TRUE);                 *)
(*   AnnounceOnSend     FALSE: the peer is announced on a handshake        *)
(*                      accepted from it, never on our own arrive;         *)
(*   RearriveWhileAwaiting TRUE: an own restart sends a new arrive even    *)
(*                      while one is unanswered;                           *)
(*   ResetSkipsAnnounced TRUE (NI2bw): the end of a cooldown sends no      *)
(*                      arrive when the other is announced again (a        *)
(*                      handshake accepted after the cooldown): every      *)
(*                      arrive leaves a side whose epoch has ended.        *)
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
  MaxChanges,  \* each writer's changes (1..MaxChanges), all made before the run
  MaxLoss,     \* faults over the run (LoseCur, LoseTail, RDrop, Depart, HoldOverflow)
  MaxSelf,     \* restarts asked without a loss (OB-5, an epoch change)
  Budget,      \* tokens of the arrive budget (scaled down from 3; the refill is nondeterministic)
  Writers,     \* the peers that send changes
  Holders      \* the peers that may hold the other's data (AH), whose hold may overflow

P == {"X", "Y"}
Q(p) == IF p = "X" THEN "Y" ELSE "X"
Changes == 1..MaxChanges
\* What p's repo has to send the other.
Wrote(p) == IF p \in Writers THEN Changes ELSE {}
\* Own restarts and #gone runs beyond the bounds are explored by one step, so that RestartsBounded can be violated.
OCap == 2 * MaxLoss + MaxSelf + 1
GCap == 3 * (2 * MaxLoss + MaxSelf) + 3
Data == [t : {"data"}, c : Changes, e : 0..GCap]
Hs == [t : {"arrive", "welcome"}]
Msg == Data \cup Hs

VARIABLES
  ann,     \* ann[p]: p's adapter has the other announced (its repo syncs with it)
  ep,      \* ep[p]: p's epoch (#gone runs)
  sent,    \* sent[p]: p's sentHashes in its current epoch
  have,    \* have[p]: the other's changes p holds
  held,    \* held[p]: the other's data p holds back (AH), handed over later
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
  gc,      \* ghost: what each #gone is charged to: an own restart (own) or an arrive accepted (arr); a welcome's is neither
  arr,     \* ghost: arrives sent
  lostEp,  \* ghost: lostEp[p]: p's epochs in which one of p's frames was lost
  tailData,\* ghost: a moved stream's tail carrying data was lost
  retried, \* ghost: a refused arrive was accepted by the retry
  window,  \* ghost: an arrive passed while the reset timer held the slot (the shared slot)
  await,   \* await[p]: p sent an arrive that no accepted handshake of the other has answered yet
  fresh,   \* ghost: fresh[p]: p sent an arrive and has accepted no handshake of the other since (the wait of the adopted
           \* rule, whatever AwaitMode): an arrive accepted then crosses p's own
  starts,  \* ghost: starts[p]: epochs p started (the other announced, or ended and announced again) in the current
           \* handshake round: since p's own last restart, or since the last arrive of the other that did not cross
           \* p's own (a round the other opened)
  crossed, \* ghost: an arrive was accepted while the acceptor's own arrive was unanswered (a simultaneous open)
  lateR,   \* ghost: retried arrives whose acceptance dropped held data, answered by the dropper's own restart
  lateAt   \* ghost: the peers that made such a late restart

vars == <<ann, ep, sent, have, held, lane, pend, tmr, tok, blk, down, owed, losses, selfR, own, gones, gc, arr, lostEp,
          tailData, retried, window, await, fresh, starts, crossed, lateR, lateAt>>
nw == <<await, fresh, starts, crossed, lateR, lateAt>>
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
WelcomeRestarts == FALSE
RetryRearm == "kept"
LateAnswer == "restart"
AwaitMode == "none"
SupersedeKept == FALSE
AnnounceOnSend == FALSE
RearriveWhileAwaiting == TRUE
ResetSkipsAnnounced == TRUE

TypeOK ==
  /\ ann \in [P -> BOOLEAN] /\ ep \in [P -> 0..GCap] /\ sent \in [P -> SUBSET Changes] /\ have \in [P -> SUBSET Changes]
  /\ held \in [P -> SUBSET Data] /\ \A p \in P : \A i \in 1..Len(lane[p]) : lane[p][i] \in Msg
  /\ \A p \in P \ Writers : sent[p] = {} /\ have[Q(p)] = {}
  /\ \A p \in P \ Holders : held[p] = {}
  /\ pend \in [P -> BOOLEAN] /\ tmr \in [P -> {"none", "pending", "reset"}] /\ tok \in [P -> 0..Budget]
  /\ blk \in [P -> BOOLEAN] /\ down \in [P -> BOOLEAN] /\ owed \in [P -> BOOLEAN]
  /\ await \in [P -> BOOLEAN] /\ fresh \in [P -> BOOLEAN] /\ starts \in [P -> Nat] /\ crossed \in BOOLEAN /\ lateR \in Nat
  /\ gc \in [{"own", "arr"} -> Nat] /\ lateAt \subseteq P

\* The run starts synced: both announced, the writers' changes not sent yet.
Init ==
  /\ ann = [p \in P |-> TRUE] /\ ep = [p \in P |-> 0] /\ sent = [p \in P |-> {}] /\ have = [p \in P |-> {}]
  /\ held = [p \in P |-> {}]
  /\ lane = [p \in P |-> <<>>] /\ pend = [p \in P |-> FALSE] /\ tmr = [p \in P |-> "none"]
  /\ tok = [p \in P |-> Budget] /\ blk = [p \in P |-> FALSE] /\ down = [p \in P |-> FALSE] /\ owed = [p \in P |-> FALSE]
  /\ losses = 0 /\ selfR = 0 /\ own = [p \in P |-> 0] /\ gones = [p \in P |-> 0] /\ arr = [p \in P |-> 0]
  /\ lostEp = [p \in P |-> {}] /\ gc = [c \in {"own", "arr"} |-> 0] /\ lateAt = {} /\ tailData = FALSE /\ retried = FALSE /\ window = FALSE
  /\ await = [p \in P |-> FALSE] /\ fresh = [p \in P |-> FALSE] /\ starts = [p \in P |-> 1] /\ crossed = FALSE /\ lateR = 0

Range(s) == {s[i] : i \in 1..Len(s)}
EpsOf(S) == {m.e : m \in {x \in S : x.t = "data"}}
CanGone == gones["X"] + gones["Y"] < GCap
CanOwn == own["X"] + own["Y"] < OCap
Arrive == [t |-> "arrive"]

\* #gone at p: the epoch ends; p's sentHashes are cleared. cause: what it is charged to ("own": an own restart of p;
\* "arr": an arrive of the other accepted; "wel": a welcome, charged to nothing).
GoneAt(p, cause) ==
  /\ CanGone
  /\ ep' = [ep EXCEPT ![p] = @ + 1] /\ gones' = [gones EXCEPT ![p] = @ + 1]
  /\ gc' = IF cause \in DOMAIN gc THEN [gc EXCEPT ![cause] = @ + 1] ELSE gc
  /\ sent' = [sent EXCEPT ![p] = {}]

\* p's adapter forgets the other's data it held (admission reset, a restart): lost frames of the other's epochs.
LoseHeld(p) == lostEp' = [lostEp EXCEPT ![Q(p)] = @ \cup EpsOf(held[p])]

-----------------------------------------------------------------------------
\* A writer's repo sends each change once per epoch, while it has the other announced.
Write(p, c) ==
  /\ p \in Writers /\ ann[p] /\ ~down[p] /\ c \notin sent[p]
  /\ lane' = [lane EXCEPT ![p] = Append(@, [t |-> "data", c |-> c, e |-> ep[p]])]
  /\ sent' = [sent EXCEPT ![p] = @ \cup {c}]
  /\ UNCHANGED <<ann, ep, have, held, pend, tmr, tok, blk, down, owed, losses, selfR, own, gones, gc, arr, lostEp>>
  /\ UNCHANGED gh /\ UNCHANGED nw

\* Whether a welcome accepted by q ends q's epoch: never (NI2bw); NI2br's rule (WelcomeRestarts) when the peer is
\* announced, except, in the awaiting candidates, for the welcome that answers q's own arrive.
WelcomeEnds(q) == WelcomeRestarts /\ ~(AwaitMode # "none" /\ await[q])

\* q accepts a handshake of kind k (#acceptHandshake); L: the lanes after the read; late: the retry's timer accepts a
\* kept arrive. q's held data of the other is dropped (admission reset); an arrive from an announced peer runs #gone
\* (GoneOnArrive), a welcome only per WelcomeEnds; an arrive is answered (Answer) and the peer announced, except: a late
\* arrive whose acceptance dropped held data (LateAnswer "restart"): q restarts its own session instead (the epoch
\* ended, the peer unannounced, q's own arrive sent; P-18), and, in the "strict" candidate, an arrive that crosses q's
\* own is answered without announcing the peer.
AcceptHs(q, k, L, late) ==
  LET dropped == held[q] # {}
      restart == k = "arrive" /\ late /\ dropped /\ LateAnswer = "restart"
      ends == ann[q] /\ IF k = "arrive" THEN GoneOnArrive ELSE WelcomeEnds(q)
      wait == k = "arrive" /\ AwaitMode = "strict" /\ await[q]
      reply == IF restart THEN "arrive" ELSE Answer
  IN
  /\ held' = [held EXCEPT ![q] = {}] /\ LoseHeld(q)
  /\ IF ends THEN GoneAt(q, IF k = "arrive" THEN "arr" ELSE "wel") ELSE UNCHANGED <<ep, sent, gones, gc>>
  /\ IF k = "arrive"
     THEN /\ lane' = [L EXCEPT ![q] = Append(@, [t |-> reply])]
          /\ arr' = IF reply = "arrive" THEN [arr EXCEPT ![q] = @ + 1] ELSE arr
     ELSE /\ lane' = L /\ UNCHANGED arr
  /\ own' = IF restart THEN [own EXCEPT ![q] = @ + 1] ELSE own
  /\ lateR' = IF restart THEN lateR + 1 ELSE lateR
  /\ lateAt' = IF restart THEN lateAt \cup {q} ELSE lateAt
  /\ ann' = [ann EXCEPT ![q] = IF restart THEN FALSE ELSE IF wait THEN @ ELSE TRUE]
  /\ await' = [await EXCEPT ![q] = IF restart THEN TRUE
                                   ELSE IF k = "welcome" THEN FALSE
                                   ELSE AwaitMode # "none" /\ @]
  /\ fresh' = [fresh EXCEPT ![q] = restart]
  /\ starts' = [starts EXCEPT ![q] = IF restart THEN 0
                                     ELSE IF k = "arrive" /\ ~fresh[q] THEN 1
                                     ELSE @ + (IF ~wait /\ (ends \/ ~ann[q]) THEN 1 ELSE 0)]
  /\ crossed' = (crossed \/ (k = "arrive" /\ fresh[q] /\ ~restart))

\* q reads the head of lane[p].
Recv(p) ==
  LET q == Q(p)
      m == Head(lane[p])
      L == [lane EXCEPT ![p] = Tail(@)]
  IN
  /\ lane[p] # <<>>
  /\ \/ \* Dropped: q's transport has p down (park, the window), q's cooldown, or data from an unannounced peer.
        /\ down[q] \/ blk[q] \/ (m.t = "data" /\ ~ann[q])
        /\ lane' = L /\ lostEp' = [lostEp EXCEPT ![p] = @ \cup EpsOf({m})]
        /\ UNCHANGED <<ann, ep, sent, have, held, pend, tmr, tok, blk, down, owed, losses, selfR, own, gones, gc, arr>>
        /\ UNCHANGED gh /\ UNCHANGED nw
     \/ \* Data handed to q's repo, or held (AH) while nothing else is.
        /\ ~down[q] /\ ~blk[q] /\ m.t = "data" /\ ann[q]
        /\ \/ have' = [have EXCEPT ![q] = @ \cup {m.c}] /\ UNCHANGED held
           \/ q \in Holders /\ held[q] = {} /\ held' = [held EXCEPT ![q] = {m}] /\ UNCHANGED have
        /\ lane' = L
        /\ UNCHANGED <<ann, ep, sent, pend, tmr, tok, blk, down, owed, losses, selfR, own, gones, gc, arr, lostEp>>
        /\ UNCHANGED gh /\ UNCHANGED nw
     \/ \* An arrive past the budget: kept for the retry (#schedulePending, unless the slot is taken).
        /\ ~down[q] /\ ~blk[q] /\ m.t = "arrive" /\ tok[q] = 0
        /\ pend' = [pend EXCEPT ![q] = StorePending]
        /\ tmr' = IF tmr[q] = "none" THEN [tmr EXCEPT ![q] = "pending"] ELSE tmr
        /\ lane' = L
        /\ UNCHANGED <<ann, ep, sent, have, held, tok, blk, down, owed, losses, selfR, own, gones, gc, arr, lostEp>>
        /\ UNCHANGED gh /\ UNCHANGED nw
     \/ \* An arrive within the budget, or a welcome (SupersedeKept: which forgets a kept arrive).
        /\ ~down[q] /\ ~blk[q] /\ m.t \in {"arrive", "welcome"} /\ (m.t = "arrive" => tok[q] >= 1)
        /\ IF m.t = "arrive"
           THEN tok' = [tok EXCEPT ![q] = @ - 1] /\ pend' = [pend EXCEPT ![q] = FALSE]
           ELSE /\ UNCHANGED tok
                /\ pend' = IF SupersedeKept THEN [pend EXCEPT ![q] = FALSE] ELSE pend
        /\ AcceptHs(q, m.t, L, FALSE)
        /\ window' = (window \/ (m.t = "arrive" /\ tmr[q] = "reset"))
        /\ UNCHANGED <<have, tmr, blk, down, owed, losses, selfR, tailData, retried>>

\* The retry of a refused arrive (#schedulePending's timer): it fires once a token is back (20 s on a monotonic
\* clock; RetryEarly: maybe before), and accepts the kept arrive unless a cooldown runs or no token is back; otherwise
\* it is re-armed while the arrive is kept (RetryRearm "kept"), or the kept arrive is no longer retried ("never").
RetryFire(p) ==
  /\ tmr[p] = "pending" /\ (RetryEarly \/ ~pend[p] \/ tok[p] >= 1)
  /\ IF pend[p] /\ ~blk[p] /\ ~down[p] /\ tok[p] >= 1
     THEN /\ tmr' = IF RetryRearm = "always" THEN tmr ELSE [tmr EXCEPT ![p] = "none"]
          /\ tok' = [tok EXCEPT ![p] = @ - 1] /\ pend' = [pend EXCEPT ![p] = FALSE]
          /\ AcceptHs(p, "arrive", lane, TRUE) /\ retried' = TRUE
     ELSE /\ tmr' = IF RetryRearm = "always" \/ (RetryRearm = "kept" /\ pend[p] /\ ~down[p])
                    THEN tmr ELSE [tmr EXCEPT ![p] = "none"]
          /\ UNCHANGED <<tok, pend, lane, ann, ep, sent, held, gones, gc, arr, lostEp, retried, own>> /\ UNCHANGED nw
  /\ UNCHANGED <<have, blk, down, owed, losses, selfR, tailData, window>>

Refill(p) ==
  /\ tok[p] < Budget /\ tok' = [tok EXCEPT ![p] = @ + 1]
  /\ UNCHANGED <<ann, ep, sent, have, held, lane, pend, tmr, blk, down, owed, losses, selfR, own, gones, gc, arr, lostEp>>
  /\ UNCHANGED gh /\ UNCHANGED nw

\* q's repo takes what it held (the attestation came, the document is ready).
Release(q) ==
  /\ \E m \in held[q] : have' = [have EXCEPT ![q] = @ \cup {m.c}] /\ held' = [held EXCEPT ![q] = @ \ {m}]
  /\ UNCHANGED <<ann, ep, sent, lane, pend, tmr, tok, blk, down, owed, losses, selfR, own, gones, gc, arr, lostEp>>
  /\ UNCHANGED gh /\ UNCHANGED nw

-----------------------------------------------------------------------------
\* Restarts.

\* p sends its own arrive (a PeerUp, the end of a cooldown): it waits for the other's answer; a new handshake round
\* starts. AnnounceOnSend (mutant): the other is announced at once, which starts an epoch.
SendArrive(p) ==
  /\ lane' = [lane EXCEPT ![p] = Append(@, Arrive)] /\ arr' = [arr EXCEPT ![p] = @ + 1]
  /\ await' = [await EXCEPT ![p] = TRUE] /\ fresh' = [fresh EXCEPT ![p] = TRUE]
  /\ starts' = [starts EXCEPT ![p] = IF AnnounceOnSend THEN 1 ELSE 0]

\* An own restart (R): PeerDown (#disconnectPeer: #gone if announced, the kept arrive and the timer forgotten, the
\* held data dropped) and PeerUp (arrive) in one step. GapOnRestart (mutant): PeerUp comes later (Reconnect), frames
\* read in between are dropped. RestartVisible (mutant): the other side sees an abrupt end in it. RearriveWhileAwaiting
\* FALSE (mutant): no new arrive while one is unanswered.
OwnRestart(p) ==
  /\ owed[p] /\ ~down[p] /\ CanOwn
  /\ owed' = [owed EXCEPT ![p] = FALSE, ![Q(p)] = @ \/ RestartVisible]
  /\ IF ann[p] THEN GoneAt(p, "own") ELSE UNCHANGED <<ep, sent, gones, gc>>
  /\ pend' = [pend EXCEPT ![p] = FALSE]
  /\ held' = [held EXCEPT ![p] = {}] /\ LoseHeld(p)
  /\ own' = [own EXCEPT ![p] = @ + 1]
  /\ IF GapOnRestart
     THEN /\ down' = [down EXCEPT ![p] = TRUE] /\ tmr' = [tmr EXCEPT ![p] = "none"] /\ UNCHANGED <<lane, arr, await, fresh>>
          /\ starts' = [starts EXCEPT ![p] = 0] /\ ann' = [ann EXCEPT ![p] = FALSE]
     ELSE /\ UNCHANGED down
          /\ IF blk[p] \/ (await[p] /\ ~RearriveWhileAwaiting)
             THEN /\ tmr' = [tmr EXCEPT ![p] = IF blk[p] THEN "reset" ELSE "none"] /\ UNCHANGED <<lane, arr, await, fresh>>
                  /\ starts' = [starts EXCEPT ![p] = 0] /\ ann' = [ann EXCEPT ![p] = FALSE]
             ELSE /\ tmr' = [tmr EXCEPT ![p] = "none"] /\ SendArrive(p)
                  /\ ann' = [ann EXCEPT ![p] = AnnounceOnSend]
  /\ UNCHANGED <<have, tok, blk, losses, selfR, crossed, lateR, lateAt>> /\ UNCHANGED gh

\* p's PeerUp after a departure or a windowed restart (its PeerDown counted the own restart).
Reconnect(p) ==
  /\ down[p]
  /\ down' = [down EXCEPT ![p] = FALSE]
  /\ IF blk[p]
     THEN tmr' = [tmr EXCEPT ![p] = "reset"] /\ UNCHANGED <<lane, arr, ann, await, fresh, starts>>
     ELSE /\ SendArrive(p) /\ ann' = [ann EXCEPT ![p] = @ \/ AnnounceOnSend]
          /\ UNCHANGED tmr
  /\ UNCHANGED <<ep, sent, have, held, pend, tok, blk, owed, losses, selfR, own, gones, gc, lostEp, crossed, lateR, lateAt>>
  /\ UNCHANGED gh

\* A restart asked without a loss (OB-5, an epoch change of the scope).
SelfRestart(p) ==
  /\ selfR < MaxSelf /\ ~down[p]
  /\ selfR' = selfR + 1 /\ owed' = [owed EXCEPT ![p] = TRUE]
  /\ UNCHANGED <<ann, ep, sent, have, held, lane, pend, tmr, tok, blk, down, losses, own, gones, gc, arr, lostEp>>
  /\ UNCHANGED gh /\ UNCHANGED nw

Unblock(p) ==
  /\ blk[p] /\ blk' = [blk EXCEPT ![p] = FALSE]
  /\ UNCHANGED <<ann, ep, sent, have, held, lane, pend, tmr, tok, down, owed, losses, selfR, own, gones, gc, arr, lostEp>>
  /\ UNCHANGED gh /\ UNCHANGED nw

\* #scheduleReset's timer: after the cooldown, arrive, unless the other is announced again (ResetSkipsAnnounced, NI2bw):
\* a handshake of the other accepted since the cooldown ended began an epoch after everything p dropped, and an arrive
\* sent from that live epoch would make the other drop p's data without p ever ending its epoch (a welcome ends none).
ResetFire(p) ==
  /\ tmr[p] = "reset" /\ ~blk[p] /\ ~down[p]
  /\ tmr' = [tmr EXCEPT ![p] = "none"]
  /\ IF ann[p] /\ ResetSkipsAnnounced
     THEN UNCHANGED <<lane, arr, ann, await, fresh, starts>>
     ELSE SendArrive(p) /\ ann' = [ann EXCEPT ![p] = @ \/ AnnounceOnSend]
  /\ UNCHANGED <<ep, sent, have, held, pend, tok, blk, down, owed, losses, selfR, own, gones, gc, lostEp, crossed, lateR, lateAt>>
  /\ UNCHANGED gh

-----------------------------------------------------------------------------
\* Faults.

\* The current stream's unread frames from position i on are lost; sender: whether the sender restarts.
CutCur(p, i, sender) ==
  /\ losses < MaxLoss /\ ~down[p] /\ ~down[Q(p)] /\ i \in 1..Len(lane[p])
  /\ losses' = losses + 1
  /\ lane' = [lane EXCEPT ![p] = SubSeq(@, 1, i - 1)]
  /\ lostEp' = [lostEp EXCEPT ![p] = @ \cup EpsOf(Range(SubSeq(lane[p], i, Len(lane[p]))))]
  /\ owed' = [owed EXCEPT ![p] = @ \/ sender, ![Q(p)] = @ \/ ReceiverSeesAbrupt]
  /\ UNCHANGED <<ann, ep, sent, have, held, pend, tmr, tok, blk, down, selfR, own, gones, gc, arr>> /\ UNCHANGED gh
  /\ UNCHANGED nw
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
  /\ lostEp' = [lostEp EXCEPT ![p] = @ \cup EpsOf(Range(SubSeq(lane[p], 1, j)))]
  /\ tailData' = (tailData \/ EpsOf(Range(SubSeq(lane[p], 1, j))) # {})
  /\ owed' = [owed EXCEPT ![Q(p)] = @ \/ ReceiverSeesAbrupt]
  /\ UNCHANGED <<ann, ep, sent, have, held, pend, tmr, tok, blk, down, selfR, own, gones, gc, arr, retried, window>>
  /\ UNCHANGED nw

\* The receiver reads a frame and drops it (R-E3's dropQueuedLocked).
RDrop(p) ==
  /\ losses < MaxLoss /\ ~down[Q(p)] /\ lane[p] # <<>>
  /\ losses' = losses + 1
  /\ lane' = [lane EXCEPT ![p] = Tail(@)] /\ lostEp' = [lostEp EXCEPT ![p] = @ \cup EpsOf({Head(lane[p])})]
  /\ owed' = [owed EXCEPT ![Q(p)] = @ \/ DropRestarts]
  /\ UNCHANGED <<ann, ep, sent, have, held, pend, tmr, tok, blk, down, selfR, own, gones, gc, arr>> /\ UNCHANGED gh
  /\ UNCHANGED nw

\* Every connection lost: PeerDown on both sides (#disconnectPeer), what is in flight lost; each side's PeerUp later.
Depart ==
  /\ losses < MaxLoss /\ ~down["X"] /\ ~down["Y"] /\ own["X"] + own["Y"] + 2 <= OCap
  /\ losses' = losses + 1 /\ own' = [p \in P |-> own[p] + 1]
  /\ lane' = [p \in P |-> <<>>]
  /\ lostEp' = [r \in P |-> lostEp[r] \cup EpsOf(Range(lane[r]) \cup held[Q(r)])]
  /\ down' = [p \in P |-> TRUE] /\ owed' = [p \in P |-> FALSE]
  /\ ann' = [p \in P |-> FALSE] /\ pend' = [p \in P |-> FALSE] /\ tmr' = [p \in P |-> "none"] /\ held' = [p \in P |-> {}]
  /\ await' = [p \in P |-> FALSE] /\ fresh' = [p \in P |-> FALSE] /\ starts' = [p \in P |-> 0]
  /\ LET g == {p \in P : ann[p]} IN
       /\ (g # {} => gones["X"] + gones["Y"] + Cardinality(g) <= GCap)
       /\ ep' = [p \in P |-> IF p \in g THEN ep[p] + 1 ELSE ep[p]]
       /\ gones' = [p \in P |-> IF p \in g THEN gones[p] + 1 ELSE gones[p]]
       /\ gc' = [gc EXCEPT !["own"] = @ + Cardinality(g)]
       /\ sent' = [p \in P |-> IF p \in g THEN {} ELSE sent[p]]
  /\ UNCHANGED <<have, tok, blk, selfR, arr, crossed, lateR, lateAt>> /\ UNCHANGED gh

\* q's hold queue overflows (AH-3, #hold): what it held is dropped, #gone, a cooldown, then arrive (#scheduleReset).
HoldOverflow(q) ==
  /\ q \in Holders /\ losses < MaxLoss /\ held[q] # {} /\ ~down[q] /\ CanOwn
  /\ losses' = losses + 1
  /\ LoseHeld(q) /\ held' = [held EXCEPT ![q] = {}]
  /\ tmr' = [tmr EXCEPT ![q] = "reset"] /\ blk' = [blk EXCEPT ![q] = TRUE]
  /\ ann' = [ann EXCEPT ![q] = FALSE]
  /\ IF ann[q] THEN GoneAt(q, "own") ELSE UNCHANGED <<ep, sent, gones, gc>>
  /\ own' = [own EXCEPT ![q] = @ + 1]
  /\ starts' = [starts EXCEPT ![q] = 0]
  /\ UNCHANGED <<have, lane, pend, tok, down, owed, selfR, arr, await, fresh, crossed, lateR, lateAt>> /\ UNCHANGED gh

-----------------------------------------------------------------------------

Next ==
  \/ \E p \in Writers, c \in Changes : Write(p, c)
  \/ \E p \in P : Recv(p) \/ RetryFire(p) \/ Refill(p) \/ OwnRestart(p) \/ Reconnect(p) \/ SelfRestart(p)
                  \/ Unblock(p) \/ ResetFire(p) \/ RDrop(p) \/ Release(p) \/ HoldOverflow(p)
                  \/ \E i \in 1..Len(lane[p]) : LoseCur(p, i) \/ WriteFail(p, i) \/ LoseTail(p, i)
  \/ Depart

\* The protocol's own steps (as opposed to the faults and the self restarts), weakly fair.
FairStep ==
  \/ \E p \in Writers, c \in Changes : Write(p, c)
  \/ \E p \in P : Recv(p) \/ RetryFire(p) \/ Refill(p) \/ OwnRestart(p) \/ Reconnect(p) \/ Unblock(p) \/ ResetFire(p)
                  \/ Release(p)

Fairness ==
  /\ \A p \in Writers, c \in Changes : WF_vars(Write(p, c))
  /\ \A p \in P : /\ WF_vars(Recv(p)) /\ WF_vars(RetryFire(p)) /\ WF_vars(Refill(p)) /\ WF_vars(OwnRestart(p))
                  /\ WF_vars(Reconnect(p)) /\ WF_vars(Unblock(p)) /\ WF_vars(ResetFire(p)) /\ WF_vars(Release(p))

Spec == Init /\ [][Next]_vars /\ Fairness

-----------------------------------------------------------------------------
\* Properties.

Quiescent == ~ENABLED FairStep
\* P-18, rule L (end to end): at every quiescent state each peer holds every change of the other and each side has the
\* other announced.
NoSilentLoss == Quiescent => (\A p \in P : have[p] = Wrote(Q(p))) /\ ann["X"] /\ ann["Y"]
\* P-18 (termination): the faults being bounded, the protocol's steps come to rest.
Quiesces == <>Quiescent
\* P-18: a frame of a writer lost in its epoch e is followed by its epoch passing e (its sentHashes cleared).
LossRestartsSender == \A p \in Writers : \A e \in 0..GCap : (e \in lostEp[p]) ~> (ep[p] > e)
\* P-18, §8.7.3 (bounded restarts): each loss gives at most two own restarts (one per side that sees it), a departure
\* two PeerUps, plus one per late acceptance that dropped held data (each answers an arrive of another own restart);
\* each own restart at most two #gone runs, per restart, not only in sum: every #gone is charged to an own restart (at
\* most one each) or to an accepted arrive (at most one each, and NoPingPong: at most one arrive per own restart), none
\* to a welcome (NI2br allowed a third, its own again on a welcome that found it announced).
RestartsBounded == /\ own["X"] + own["Y"] - lateR <= 2 * losses + selfR
                   /\ 2 * lateR <= own["X"] + own["Y"]
                   /\ gones["X"] + gones["Y"] <= 2 * (own["X"] + own["Y"])
                   /\ gones["X"] + gones["Y"] = gc["own"] + gc["arr"]
                   /\ gc["own"] <= own["X"] + own["Y"] /\ gc["arr"] <= arr["X"] + arr["Y"]
\* P-18 (no ping-pong): every arrive comes from an own restart (a PeerUp, the end of a cooldown, or a late acceptance
\* that dropped held data), never as the answer to a handshake.
NoPingPong == arr["X"] + arr["Y"] <= own["X"] + own["Y"]
\* §9.3, NI2bw (one epoch per connection): in a handshake round, simultaneous open included, each side starts at most one
\* epoch with the other; a new round is an own restart of either side (an arrive that does not cross one's own).
OneEpochPerOpen == \A p \in P : starts[p] <= 1
\* §9.3, NI2bw: every own arrive is answered: an accepted handshake of the other ends the wait.
Answered == \A p \in P : await[p] ~> ~await[p]

\* Witnesses (invariants the sound model must violate).
\* A moved stream's tail carrying data is lost, and the run comes to rest repaired.
NoTailRepaired == ~(Quiescent /\ tailData)
\* A refused arrive is accepted by the retry.
NoRetryAccepted == ~retried
\* An arrive passes the gate while #scheduleReset's timer holds the slot (#schedulePending would be a no-op).
NoSharedSlot == ~window
\* Two arrives cross (a simultaneous open), at either side.
NoCross == ~crossed
\* A late acceptance that dropped held data restarts the dropper's own session.
NoLateArrive == lateR = 0
\* Both sides make a late restart in one run (the symmetric hold: late answers on alternate sides).
NoLateBoth == lateAt # P
=============================================================================
