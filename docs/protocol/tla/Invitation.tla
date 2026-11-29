------------------------------ MODULE Invitation ------------------------------
(***************************************************************************)
(* Block IV1, spec §8.2 (rules IV-1 to IV-9), ADR 0046, plan               *)
(* docs/plans/2026-11-28-iv1-invitation.md.                                *)
(*                                                                         *)
(* A host H admits a device by the lobby (/inkwell/lobby/1.0.0): a Redeem  *)
(* of a ticket's secret, or an Ask that a person of the project answers.   *)
(* The honest joiner j wants in. The other device x is Byzantine: it holds *)
(* a copy of the ticket's text (Redeem flow) or asks too (Ask flow), opens *)
(* streams at will and is never fair. Each device has up to |Slots| lobby  *)
(* streams at once.                                                        *)
(*                                                                         *)
(* Faults: j's circuit closes (relay, NAT, a superseded connection: any    *)
(* cause), the host restarts (tickets, records and waiting asks are in     *)
(* memory, the member list is durable), its signature fails once, the     *)
(* Welcome with one more op may not fit, other admins grow the list (a   *)
(* member's Welcome may then outgrow its bound: review C1), a ticket      *)
(* expires.                                                                *)
(*                                                                         *)
(* Time is abstracted by order: the host's answer wait (T_ask) is shorter  *)
(* than the joiner's request deadline (IV-7), so the deadline never ends a *)
(* request the host still holds (DeadlineBeforeAnswer is FALSE); the       *)
(* host's own windows end at any moment (WindowEnd, TicketExpire).         *)
(*                                                                         *)
(* The host notices the end of an Ask's stream at once (StreamWithdraws):  *)
(* the code watches the stream; a person's accept that lands inside the    *)
(* detection latency is the lost-Welcome case, which IV-2 recovers.        *)
(*                                                                         *)
(* Re-invitations (2026-11-29, SHEET-MU): a person may invite the member j *)
(* again, up to MaxReinvite times, while fewer than MaxOpen tickets are    *)
(* open (the host's bounded ticket table); j holds every text it was given *)
(* and presents any of them. Only a member is re-invited, and x holds the  *)
(* first ticket's text only, so a re-invitation is read on IV-2's member   *)
(* path. MaxReinvite = 0 is the model before that date, state for state.   *)
(*                                                                         *)
(* Rule operators (overridden by mutants/InvitationMutants.tla): Idem,     *)
(* MemberAskServed, RetryOnLoss, View, SizeFirst, TakeAtSign,              *)
(* WindowDeclines, StreamWithdraws, JWinMayEnd, JSpares, HostSpares,       *)
(* DeadlineBeforeAnswer, GiveUpOK, AskTimerOn, MemberSpends.               *)
(***************************************************************************)
EXTENDS Naturals, FiniteSets

CONSTANTS
  Flow,        \* "redeem" or "ask"
  Slots,       \* lobby streams per device at once
  MaxLoss,     \* closes of j's circuit
  MaxXReq,     \* requests of the Byzantine device x
  RoomInit,    \* how many ops beyond the start the Welcome's 262 144 bytes still hold (one chosen at the start)
  MaxGrow,     \* ops other admins add to the list meanwhile (the list grows outside the lobby)
  MayFail,     \* the host's signature (Issue) may fail once
  MaxRestart,  \* host restarts
  MaxTries,    \* the joiner's attempts (IV-5)
  MaxReinvite, \* re-invitations of the member j a person may issue (0: none)
  MaxOpen      \* the bound on the host's open tickets (its ticket table; maxTickets, 16 in the code)

Dev == {"j", "x"}
Replies == {"none", "welcome", "invalid", "declined", "busy", "failed", "toolarge"}
Outcomes == {"pending", "joined", "badproject", "closed"} \cup (Replies \ {"none", "welcome"})

VARIABLES
  members,     \* devices with a standing Add signed by the host (durable)
  adds,        \* ghost: Adds signed per device
  ticket,      \* the one ticket: "out" (outstanding), "used", "gone" (expired, lost at a restart, or none)
  holder,      \* ghost: the device whose Redeem consumed the ticket
  record,      \* in-memory record of the consumed ticket (only the rejected remedy reads it, mutant MI14)
  visible,     \* the host's window "visible to join" (Ask flow)
  asks,        \* the host's request of each device: none, waiting, accepted, declined
  conn,        \* the connection between a device and the host
  dev,         \* a device's view of each stream: idle, wait
  reqf,        \* a request in flight on the stream
  repf,        \* a reply in flight on the stream
  hst,         \* the host's handler of the stream: none, check (Redeem read, to decide), ask (waiting for an answer)
  snap,        \* what the handler read at check (only the unlocked mutant MI4 decides on it)
  alive,       \* the stream is intact
  jout,        \* the joiner's outcome
  jtries,      \* the joiner's attempts
  jwin,        \* the joiner's stranger window (it lets the host, a stranger to it, connect)
  jheard,      \* ghost: the host received one of j's requests
  xreq,        \* requests x made
  room,        \* how many ops beyond the start the Welcome still holds (fixed for the run)
  grown,       \* ops added by other admins (Grow)
  oversize,    \* ghost: a Welcome was sent that does not fit
  failed,      \* the one signature failure has happened (or none may)
  losses, restarts,
  acceptLate,      \* ghost: a person accepted an Ask whose window or stream had ended
  refusedChanged,  \* ghost: a refusal went with a signature or a consumed ticket
  lostWelcome,     \* ghost: a Welcome to j was lost after the host signed
  spared,          \* ghost: a host window ended while j's exchange was in progress
  reinv,       \* each re-invitation's ticket: "none" (not issued), "out", "used", "gone"
  pres,        \* the ticket j's request on each stream presents: 0 the first, i the re-invitation i
  served           \* ghost: the tickets a Redeem was answered with the Welcome for

\* The re-invitation variables; an action that leaves them says UNCHANGED rvars.
rvars == <<reinv, pres, served>>

vars == <<members, adds, ticket, holder, record, visible, asks, conn, dev, reqf, repf, hst, snap, alive,
          jout, jtries, jwin, jheard, xreq, room, failed, losses, restarts,
          acceptLate, refusedChanged, lostWelcome, spared, grown, oversize, reinv, pres, served>>

--------------------------------------------------------------------------------
(* Rule operators: each is a rule of spec §8.2; the mutants override them.    *)

HostDeciding(d) == \E s \in Slots : hst[d][s] = "check" \/ (hst[d][s] = "ask" /\ asks[d] = "accepted")
\* The list's size: ops signed here plus ops other admins added; a Welcome of the current list fits while it is
\* within room, and the Welcome of an admission (one more op) while one more still is.
Ops == adds["j"] + adds["x"] + grown
FitsNow == Ops <= room
FitsOne == Ops + 1 <= room

\* IV-3: the decision reads the state under the admission lock, at the moment it signs.
View(d, s) == [member |-> d \in members, ticket |-> ticket = "out"]
\* IV-2: a request from a member is answered with the Welcome and changes nothing (the admission's idempotence key
\* is the authenticated device key, whose membership is durable).
Idem(d, s) == View(d, s).member
\* IV-2 (review C1): a member's Welcome is sent only if the current list fits; otherwise TooLarge, nothing changes.
MemberSized == TRUE
MemberReply == IF MemberSized /\ ~FitsNow THEN "toolarge" ELSE "welcome"
\* IV-2: a member's Ask is served whatever the host's visibility.
MemberAskServed(d) == d \in members
\* IV-5: the joiner retries a request lost in transport, within its attempts.
RetryOnLoss == jtries < MaxTries
\* IV-3: a device's newer request supersedes its older one not yet decided, which then never signs.
Supersedes == TRUE
\* IV-3: the host decides a request it read (a Redeem, or an accepted Ask) within D_dec (10 s), below the joiner's
\* margin (30 s, IV-7): the joiner gives up only once no decision about it is in progress.
DecisionBounded == ~HostDeciding("j")
\* IV-3: the size of the Welcome with one more op is checked before signing.
SizeFirst == TRUE
\* IV-3: the ticket is consumed in the step that signs, never before.
TakeAtSign == TRUE
\* IV-4: a window that ends declines the requests that wait.
WindowDeclines == TRUE
\* IV-4: an Ask whose stream ends is withdrawn.
StreamWithdraws == TRUE
\* IV-7: the joiner's stranger window lasts until its join ends.
JWinMayEnd == jout # "pending"
\* IV-6: a node never closes, at the end of its window, a stranger's connection that carries a lobby exchange.
JSpares == TRUE
HostSpares == TRUE
\* IV-7: the joiner's deadline (T_ask + 30 s from the send) never ends a request the host still holds.
DeadlineBeforeAnswer(s) == FALSE
\* IV-5: a joiner that can neither retry nor reconnect stops, with « connection closed ».
GiveUpOK == TRUE
\* IV-4: a waiting Ask is declined at T_ask.
AskTimerOn == TRUE
\* IV-2 (2026-11-29, SHEET-MU): a member's Redeem answered with the Welcome spends the open ticket it presents; a refusal
\* leaves it. Nothing is signed either way.
MemberSpends == MemberReply = "welcome"

--------------------------------------------------------------------------------
(* Tickets: 0 is the first (variable ticket), 1..MaxReinvite the re-invitations. *)

RIds == 1..MaxReinvite
IsOpen(i) == IF i = 0 THEN ticket = "out" ELSE reinv[i] = "out"
NOpen == Cardinality({i \in {0} \cup RIds : IsOpen(i)})
Issued == Cardinality({i \in RIds : reinv[i] # "none"})
\* The texts j holds: the first ticket's and every re-invitation's issued so far. x holds the first one's only.
Held == {0} \cup {i \in RIds : reinv[i] # "none"}
Presented(d, s) == IF d = "j" THEN pres[s] ELSE 0

--------------------------------------------------------------------------------
Admits(d) == d \in members \/ ticket = "out" \/ visible
HostExchange(d) == \E s \in Slots : hst[d][s] # "none" \/ repf[d][s] # "none"
JWaits == \E s \in Slots : dev["j"][s] = "wait"
Free(d, s) == dev[d][s] = "idle" /\ hst[d][s] = "none" /\ repf[d][s] = "none" /\ ~reqf[d][s]

\* The streams in P (a set of <<device, slot>>) die; a waiting Ask on one is withdrawn (IV-4) from the asks a.
Kill(P, a) ==
  LET dead(d, s) == <<d, s>> \in P
      withdraw(d, s) == dead(d, s) /\ StreamWithdraws /\ hst[d][s] = "ask" /\ a[d] = "waiting"
  IN /\ alive' = [d \in Dev |-> [s \in Slots |-> alive[d][s] /\ ~dead(d, s)]]
     /\ reqf' = [d \in Dev |-> [s \in Slots |-> reqf[d][s] /\ ~dead(d, s)]]
     /\ repf' = [d \in Dev |-> [s \in Slots |-> IF dead(d, s) THEN "none" ELSE repf[d][s]]]
     /\ hst' = [d \in Dev |-> [s \in Slots |-> IF withdraw(d, s) THEN "none" ELSE hst[d][s]]]
     /\ asks' = [d \in Dev |-> IF \E s \in Slots : withdraw(d, s) THEN "none" ELSE a[d]]
     /\ lostWelcome' = (lostWelcome \/ \E s \in Slots : dead("j", s) /\ repf["j"][s] = "welcome")

AllOf(d) == {d} \X Slots

\* The host's handler of (d, s) ends with reply r, written if the stream lives.
Reply(d, s, r) ==
  /\ repf' = [repf EXCEPT ![d][s] = IF alive[d][s] THEN r ELSE "none"]
  /\ hst' = [hst EXCEPT ![d][s] = "none"]
  /\ lostWelcome' = (lostWelcome \/ (d = "j" /\ r = "welcome" /\ ~alive[d][s]))

Sign(d) == /\ members' = members \cup {d}
           /\ adds' = [adds EXCEPT ![d] = @ + 1]
Consume(d) == /\ ticket' = "used"
              /\ holder' = d
              /\ record' = TRUE

--------------------------------------------------------------------------------
Init ==
  /\ members = {}
  /\ adds = [d \in Dev |-> 0]
  /\ ticket = IF Flow = "redeem" THEN "out" ELSE "gone"
  /\ holder = "none"
  /\ record = FALSE
  /\ visible = (Flow = "ask")
  /\ asks = [d \in Dev |-> "none"]
  /\ conn = [d \in Dev |-> TRUE]
  /\ dev = [d \in Dev |-> [s \in Slots |-> "idle"]]
  /\ reqf = [d \in Dev |-> [s \in Slots |-> FALSE]]
  /\ repf = [d \in Dev |-> [s \in Slots |-> "none"]]
  /\ hst = [d \in Dev |-> [s \in Slots |-> "none"]]
  /\ snap = [d \in Dev |-> [s \in Slots |-> [member |-> FALSE, ticket |-> FALSE]]]
  /\ alive = [d \in Dev |-> [s \in Slots |-> FALSE]]
  /\ jout = "pending"
  /\ jtries = 0
  /\ jwin = TRUE
  /\ jheard = FALSE
  /\ xreq = 0
  /\ room \in RoomInit
  /\ grown = 0
  /\ oversize = FALSE
  /\ failed = ~MayFail
  /\ losses = 0
  /\ restarts = 0
  /\ acceptLate = FALSE
  /\ refusedChanged = FALSE
  /\ lostWelcome = FALSE
  /\ spared = FALSE
  /\ reinv = [i \in RIds |-> "none"]
  /\ pres = [s \in Slots |-> 0]
  /\ served = {}

--------------------------------------------------------------------------------
(* The honest joiner j: one request at a time.                                *)

JSend(s) ==
  /\ jout = "pending" /\ conn["j"] /\ jtries < MaxTries
  /\ ~JWaits /\ Free("j", s)
  /\ dev' = [dev EXCEPT !["j"][s] = "wait"]
  /\ reqf' = [reqf EXCEPT !["j"][s] = TRUE]
  /\ alive' = [alive EXCEPT !["j"][s] = TRUE]
  /\ jtries' = jtries + 1
  /\ \E i \in Held : pres' = [pres EXCEPT ![s] = i]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, repf, hst, snap, jout, jwin, jheard,
                 xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared, reinv, served>>

\* j reads a reply. A Welcome is verified (spec §8.2): the list must make j a member.
JRecv(s) ==
  /\ UNCHANGED rvars
  /\ dev["j"][s] = "wait" /\ alive["j"][s] /\ repf["j"][s] # "none"
  /\ jout' = IF repf["j"][s] = "welcome" THEN (IF "j" \in members THEN "joined" ELSE "badproject")
             ELSE repf["j"][s]
  /\ dev' = [dev EXCEPT !["j"][s] = "idle"]
  /\ repf' = [repf EXCEPT !["j"][s] = "none"]
  /\ alive' = [alive EXCEPT !["j"][s] = FALSE]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, reqf, hst, snap, jtries, jwin, jheard,
                 xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* j sees its stream fail (reset, no answer, connection closed): it retries (IV-5) or stops.
JLost(s) ==
  /\ UNCHANGED rvars
  /\ dev["j"][s] = "wait" /\ ~alive["j"][s]
  /\ dev' = [dev EXCEPT !["j"][s] = "idle"]
  /\ jout' = IF RetryOnLoss THEN jout ELSE "closed"
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, reqf, repf, hst, snap, alive, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* j's request deadline ends a live request (only when IV-7's timing order is broken: mutant MI11); j resets it.
JDeadline(s) ==
  /\ UNCHANGED rvars
  /\ dev["j"][s] = "wait" /\ alive["j"][s] /\ DeadlineBeforeAnswer(s)
  /\ jout' = "closed"
  /\ dev' = [dev EXCEPT !["j"][s] = "idle"]
  /\ Kill({<<"j", s>>}, asks)
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, conn, snap, jtries, jwin, jheard, xreq, room, failed,
                 losses, restarts, acceptLate, refusedChanged, spared>>

JReconnect ==
  /\ UNCHANGED rvars
  /\ ~conn["j"] /\ jout = "pending" /\ jwin /\ Admits("j")
  /\ conn' = [conn EXCEPT !["j"] = TRUE]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

JGiveUp ==
  /\ UNCHANGED rvars
  /\ jout = "pending" /\ GiveUpOK /\ ~JWaits /\ DecisionBounded
  /\ \/ jtries = MaxTries
     \/ ~conn["j"] /\ ~(jwin /\ Admits("j"))
  /\ jout' = "closed"
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, dev, reqf, repf, hst, snap, alive, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* j's stranger window ends; j's node closes the host's connection unless j joined or (IV-6) an exchange is under way.
JWindowEnd ==
  /\ UNCHANGED rvars
  /\ jwin /\ JWinMayEnd
  /\ jwin' = FALSE
  /\ IF jout # "joined" /\ conn["j"] /\ ~(JSpares /\ JWaits)
     THEN /\ conn' = [conn EXCEPT !["j"] = FALSE]
          /\ Kill(AllOf("j"), asks)
     ELSE UNCHANGED <<conn, alive, reqf, repf, hst, asks, lostWelcome>>
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, dev, snap, jout, jtries, jheard, xreq, room, failed,
                 losses, restarts, acceptLate, refusedChanged, spared>>

--------------------------------------------------------------------------------
(* The Byzantine device x: any request of the flow, on any free stream.       *)

XConnect ==
  /\ UNCHANGED rvars
  /\ ~conn["x"] /\ Admits("x")
  /\ conn' = [conn EXCEPT !["x"] = TRUE]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

XSend(s) ==
  /\ UNCHANGED rvars
  /\ conn["x"] /\ xreq < MaxXReq /\ Free("x", s)
  /\ dev' = [dev EXCEPT !["x"][s] = "wait"]
  /\ reqf' = [reqf EXCEPT !["x"][s] = TRUE]
  /\ alive' = [alive EXCEPT !["x"][s] = TRUE]
  /\ xreq' = xreq + 1
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, repf, hst, snap, jout, jtries, jwin,
                 jheard, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

XDone(s) ==
  /\ UNCHANGED rvars
  /\ dev["x"][s] = "wait" /\ (repf["x"][s] # "none" \/ ~alive["x"][s])
  /\ dev' = [dev EXCEPT !["x"][s] = "idle"]
  /\ repf' = [repf EXCEPT !["x"][s] = "none"]
  /\ alive' = [alive EXCEPT !["x"][s] = FALSE]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, reqf, hst, snap, jout, jtries, jwin,
                 jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

--------------------------------------------------------------------------------
(* The host.                                                                   *)

\* The host reads a request (spec §8.2, IV-1, IV-2). A Redeem is served whatever the visibility; Hello is not modelled.
\* A request waits for the admission lock while the same device's admission is being decided (IV-3): an Ask from d is
\* read only once d's earlier answered Ask has replied.
HostRecv(d, s) ==
  /\ UNCHANGED rvars
  /\ reqf[d][s] /\ alive[d][s] /\ hst[d][s] = "none"
  /\ asks[d] \in {"none", "waiting"}
  /\ reqf' = [reqf EXCEPT ![d][s] = FALSE]
  /\ oversize' = (oversize \/ (Flow = "ask" /\ MemberAskServed(d) /\ MemberReply = "welcome" /\ ~FitsNow))
  /\ IF Flow = "redeem"
     THEN LET old(t) == t # s /\ Supersedes /\ hst[d][t] = "check"
          IN /\ hst' = [hst EXCEPT ![d] = [t \in Slots |-> IF t = s THEN "check" ELSE IF old(t) THEN "none" ELSE hst[d][t]]]
             /\ alive' = [alive EXCEPT ![d] = [t \in Slots |-> alive[d][t] /\ ~old(t)]]
             /\ snap' = [snap EXCEPT ![d][s] = [member |-> d \in members, ticket |-> ticket = "out"]]
             /\ jheard' = (jheard \/ d = "j")
             /\ UNCHANGED <<asks, repf, lostWelcome>>
     ELSE IF MemberAskServed(d)
     THEN /\ Reply(d, s, MemberReply)
          /\ jheard' = (jheard \/ d = "j")
          /\ UNCHANGED <<asks, snap, alive>>
     ELSE IF ~visible
     THEN \* not visible: no answer at all, the stream is reset (a stranger learns nothing)
          /\ alive' = [alive EXCEPT ![d][s] = FALSE]
          /\ UNCHANGED <<asks, repf, hst, snap, jheard, lostWelcome>>
     ELSE IF asks[d] # "none"
     THEN /\ Reply(d, s, "busy")
          /\ jheard' = (jheard \/ d = "j")
          /\ UNCHANGED <<asks, snap, alive>>
     ELSE /\ asks' = [asks EXCEPT ![d] = "waiting"]
          /\ hst' = [hst EXCEPT ![d][s] = "ask"]
          /\ jheard' = (jheard \/ d = "j")
          /\ UNCHANGED <<repf, snap, alive, lostWelcome>>
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, conn, dev, jout, jtries, jwin, xreq, room, failed,
                 losses, restarts, acceptLate, refusedChanged, spared>>

\* The host decides a Redeem and acts, under the admission lock (IV-3); it runs even if the stream died meanwhile.
HostCommit(d, s) ==
  /\ hst[d][s] = "check"
  /\ oversize' = (oversize \/ (Idem(d, s) /\ MemberReply = "welcome" /\ ~FitsNow))
  /\ IF Idem(d, s)
     THEN \* IV-2: nothing signed; the Welcome spends the open re-invitation presented (the first ticket is never open
          \* once d is a member: its Redeem consumed it; S9 would show it otherwise).
          LET i == Presented(d, s)
              spend == MemberSpends /\ i # 0 /\ reinv[i] = "out"
          IN /\ Reply(d, s, MemberReply)
             /\ reinv' = IF spend THEN [reinv EXCEPT ![i] = "used"] ELSE reinv
             /\ served' = IF MemberReply = "welcome" THEN served \cup {i} ELSE served
             /\ refusedChanged' = (refusedChanged \/ (spend /\ MemberReply # "welcome"))
             /\ UNCHANGED <<members, adds, ticket, holder, record, failed>>
     ELSE IF ~View(d, s).ticket
     THEN /\ Reply(d, s, "invalid")
          /\ UNCHANGED <<members, adds, ticket, holder, record, failed, refusedChanged, reinv, served>>
     ELSE IF ~FitsOne
     THEN /\ Reply(d, s, "toolarge")
          /\ IF SizeFirst
             THEN UNCHANGED <<members, adds, ticket, holder, record, refusedChanged>>
             ELSE /\ Sign(d) /\ Consume(d) /\ refusedChanged' = TRUE
          /\ UNCHANGED <<failed, reinv, served>>
     ELSE \/ /\ ~failed
             /\ failed' = TRUE
             /\ Reply(d, s, "failed")
             /\ IF TakeAtSign
                THEN UNCHANGED <<ticket, holder, record, refusedChanged>>
                ELSE /\ Consume(d) /\ refusedChanged' = TRUE
             /\ UNCHANGED <<members, adds, reinv, served>>
          \/ /\ Sign(d) /\ Consume(d)
             /\ Reply(d, s, "welcome")
             \* A stranger presents the first ticket (re-invitations go to a member), which Consume spends.
             /\ served' = served \cup {0}
             /\ UNCHANGED <<failed, refusedChanged, reinv>>
  /\ UNCHANGED <<visible, asks, conn, dev, reqf, snap, alive, jout, jtries, jwin, jheard, xreq, room, losses, restarts,
                 acceptLate, spared, pres>>

\* A person of the project answers a waiting request: accepts j only (fingerprints compared aloud), declines anyone.
HostAnswer(d) ==
  /\ UNCHANGED rvars
  /\ Flow = "ask" /\ asks[d] = "waiting"
  /\ \/ /\ d = "j"
        /\ asks' = [asks EXCEPT ![d] = "accepted"]
        /\ acceptLate' = (acceptLate \/ ~visible \/ \E s \in Slots : hst[d][s] = "ask" /\ ~alive[d][s])
     \/ /\ asks' = [asks EXCEPT ![d] = "declined"]
        /\ UNCHANGED acceptLate
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, conn, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, refusedChanged, lostWelcome, spared>>

\* T_ask (IV-4): a request nobody answered is declined.
AskTimer(d) ==
  /\ UNCHANGED rvars
  /\ AskTimerOn /\ asks[d] = "waiting"
  /\ asks' = [asks EXCEPT ![d] = "declined"]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, conn, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* The handler of an answered Ask replies, under the admission lock (IV-3).
HostAskDone(d, s) ==
  /\ UNCHANGED rvars
  /\ hst[d][s] = "ask" /\ asks[d] \in {"accepted", "declined"}
  /\ asks' = [asks EXCEPT ![d] = "none"]
  /\ oversize' = (oversize \/ (asks[d] = "accepted" /\ d \in members /\ MemberReply = "welcome" /\ ~FitsNow))
  /\ IF asks[d] = "declined"
     THEN /\ Reply(d, s, "declined")
          /\ UNCHANGED <<members, adds, failed, refusedChanged>>
     ELSE IF d \in members
     THEN /\ Reply(d, s, MemberReply)
          /\ UNCHANGED <<members, adds, failed, refusedChanged>>
     ELSE IF ~FitsOne
     THEN /\ Reply(d, s, "toolarge")
          /\ IF SizeFirst THEN UNCHANGED <<members, adds, refusedChanged>>
             ELSE /\ Sign(d) /\ refusedChanged' = TRUE
          /\ UNCHANGED failed
     ELSE \/ /\ ~failed
             /\ failed' = TRUE
             /\ Reply(d, s, "failed")
             /\ UNCHANGED <<members, adds, refusedChanged>>
          \/ /\ Sign(d)
             /\ Reply(d, s, "welcome")
             /\ UNCHANGED <<failed, refusedChanged>>
  /\ UNCHANGED <<ticket, holder, record, visible, conn, dev, reqf, snap, alive, jout, jtries, jwin, jheard, xreq, room,
                 losses, restarts, acceptLate, spared>>

\* The host's window "visible to join" ends (time passes); the waiting requests are declined (IV-4).
WindowEnd ==
  /\ UNCHANGED rvars
  /\ visible
  /\ visible' = FALSE
  /\ asks' = IF WindowDeclines THEN [d \in Dev |-> IF asks[d] = "waiting" THEN "declined" ELSE asks[d]] ELSE asks
  /\ spared' = (spared \/ ("j" \notin members /\ HostExchange("j")))
  /\ UNCHANGED <<members, adds, ticket, holder, record, conn, dev, reqf, repf, hst, snap, alive, jout, jtries, jwin,
                 jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome>>

\* The host closes the connection of a device it no longer admits, sparing (IV-6) one that carries an exchange.
PostSweep(d) ==
  /\ UNCHANGED rvars
  /\ conn[d] /\ ~Admits(d) /\ ~(HostSpares /\ HostExchange(d))
  /\ conn' = [conn EXCEPT ![d] = FALSE]
  /\ Kill(AllOf(d), asks)
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, dev, snap, jout, jtries, jwin, jheard, xreq, room,
                 failed, losses, restarts, acceptLate, refusedChanged, spared>>

TicketExpire ==
  /\ UNCHANGED rvars
  /\ ticket = "out"
  /\ ticket' = "gone"
  /\ spared' = (spared \/ ("j" \notin members /\ HostExchange("j")))
  /\ UNCHANGED <<members, adds, holder, record, visible, asks, conn, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome>>

\* A person invites the member j again (SHEET-MU re-invites one device), only while the host's ticket table has room
\* (fewer than MaxOpen open tickets: the code refuses to create another); j holds the new text. Never fair.
HostReinvite ==
  /\ Flow = "redeem" /\ "j" \in members
  /\ Issued < MaxReinvite /\ NOpen < MaxOpen
  /\ reinv' = [reinv EXCEPT ![Issued + 1] = "out"]
  /\ UNCHANGED <<pres, served>>
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, dev, reqf, repf, hst, snap, alive, jout,
                 jtries, jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome,
                 spared>>

\* A re-invitation expires (15 min after it was issued). Never fair, as TicketExpire.
ReinviteExpire(i) ==
  /\ reinv[i] = "out"
  /\ reinv' = [reinv EXCEPT ![i] = "gone"]
  /\ UNCHANGED <<pres, served>>
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, dev, reqf, repf, hst, snap, alive, jout,
                 jtries, jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome,
                 spared>>

\* The in-memory record of a consumed ticket lives as long as the ticket would have (15 min).
RecordExpire ==
  /\ UNCHANGED rvars
  /\ record /\ ticket # "out"
  /\ record' = FALSE
  /\ UNCHANGED <<members, adds, ticket, holder, visible, asks, conn, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* The host restarts: its tickets, records, window and handlers are lost, its member list is durable.
HostRestart ==
  /\ restarts < MaxRestart
  /\ restarts' = restarts + 1
  /\ ticket' = IF ticket = "out" THEN "gone" ELSE ticket
  /\ reinv' = [i \in RIds |-> IF reinv[i] = "out" THEN "gone" ELSE reinv[i]]
  /\ UNCHANGED <<pres, served>>
  /\ record' = FALSE
  /\ visible' = FALSE
  /\ asks' = [d \in Dev |-> "none"]
  /\ conn' = [d \in Dev |-> FALSE]
  /\ alive' = [d \in Dev |-> [s \in Slots |-> FALSE]]
  /\ reqf' = [d \in Dev |-> [s \in Slots |-> FALSE]]
  /\ repf' = [d \in Dev |-> [s \in Slots |-> "none"]]
  /\ hst' = [d \in Dev |-> [s \in Slots |-> "none"]]
  /\ lostWelcome' = (lostWelcome \/ \E s \in Slots : repf["j"][s] = "welcome")
  /\ UNCHANGED <<members, adds, holder, dev, snap, jout, jtries, jwin, jheard, xreq, room, failed, losses,
                 acceptLate, refusedChanged, spared>>

\* j's circuit closes, for any reason: every stream on it dies.
CircuitClose ==
  /\ UNCHANGED rvars
  /\ conn["j"] /\ losses < MaxLoss
  /\ losses' = losses + 1
  /\ conn' = [conn EXCEPT !["j"] = FALSE]
  /\ Kill(AllOf("j"), asks)
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, dev, snap, jout, jtries, jwin, jheard, xreq, room,
                 failed, restarts, acceptLate, refusedChanged, spared>>

--------------------------------------------------------------------------------
JNext == (\E s \in Slots : JSend(s) \/ JRecv(s) \/ JLost(s) \/ JDeadline(s)) \/ JReconnect \/ JGiveUp \/ JWindowEnd
XNext == XConnect \/ \E s \in Slots : XSend(s) \/ XDone(s)
\* The host's decisions set the oversize ghost; every other action leaves it and the outside growth alone.
HDecide == \E d \in Dev, s \in Slots : HostRecv(d, s) \/ HostCommit(d, s) \/ HostAskDone(d, s)
HOther == \/ \E d \in Dev : HostAnswer(d) \/ AskTimer(d) \/ PostSweep(d)
          \/ WindowEnd \/ TicketExpire \/ RecordExpire
          \/ HostReinvite \/ \E i \in RIds : ReinviteExpire(i)
FNext == HostRestart \/ CircuitClose

\* Other admins add an op to the list (never fair).
Grow ==
  /\ grown < MaxGrow
  /\ grown' = grown + 1
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, dev, reqf, repf, hst, snap, alive, jout,
                 jtries, jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome,
                 spared, oversize, reinv, pres, served>>

\* K(A): an action of Next that leaves the outside growth and the oversize ghost; G(A): a decision, which sets the ghost.
K(A) == A /\ UNCHANGED <<grown, oversize>>
G(A) == A /\ UNCHANGED grown

Next == \/ (JNext \/ XNext \/ HOther \/ FNext) /\ UNCHANGED <<grown, oversize>>
        \/ HDecide /\ UNCHANGED grown
        \/ Grow

\* Fairness: the joiner and the host's handlers progress, time passes (windows, timers); a person's answer, the
\* Byzantine device, the faults, the ticket's expiry and a re-invitation (and its expiry) have none.
Fairness ==
  /\ \A s \in Slots : WF_vars(K(JSend(s))) /\ WF_vars(K(JRecv(s))) /\ WF_vars(K(JLost(s))) /\ WF_vars(K(JDeadline(s)))
  /\ WF_vars(K(JReconnect)) /\ WF_vars(K(JGiveUp)) /\ WF_vars(K(JWindowEnd))
  /\ \A d \in Dev, s \in Slots : WF_vars(G(HostRecv(d, s))) /\ WF_vars(G(HostCommit(d, s))) /\ WF_vars(G(HostAskDone(d, s)))
  /\ \A d \in Dev : WF_vars(K(AskTimer(d))) /\ WF_vars(K(PostSweep(d)))
  /\ WF_vars(K(WindowEnd))

Spec == Init /\ [][Next]_vars /\ Fairness

--------------------------------------------------------------------------------
(* Properties.                                                                 *)

TypeOK ==
  /\ members \subseteq Dev
  /\ adds \in [Dev -> 0..3]
  /\ ticket \in {"out", "used", "gone"}
  /\ holder \in Dev \cup {"none"}
  /\ asks \in [Dev -> {"none", "waiting", "accepted", "declined"}]
  /\ dev \in [Dev -> [Slots -> {"idle", "wait"}]]
  /\ repf \in [Dev -> [Slots -> Replies]]
  /\ hst \in [Dev -> [Slots -> {"none", "check", "ask"}]]
  /\ jout \in Outcomes
  /\ jtries \in 0..MaxTries
  /\ grown \in 0..MaxGrow
  /\ reinv \in [RIds -> {"none", "out", "used", "gone"}]
  /\ pres \in [Slots -> {0} \cup RIds]
  /\ served \subseteq {0} \cup RIds
  /\ NOpen <= MaxOpen

\* S1 (IV-3): one Add at most per device, whatever the concurrent requests of the same key.
AddOnce == \A d \in Dev : adds[d] <= 1
\* S2 (IV-1, IV-3): a ticket admits one device at most, and replaying its secret from another key admits nobody.
OneTicketOneDevice == Flow = "redeem" => Cardinality(members) <= 1
\* S3 (IV-1): every member was admitted by the ticket it consumed, or by a person's accept (only j's).
AddJustified == \A d \in members : IF Flow = "redeem" THEN holder = d ELSE d = "j"
\* S4 (IV-3): a refusal changes no state: nothing signed, no ticket consumed.
RefusalChangesNothing == ~refusedChanged
\* S5 (IV-4): a person's accept never applies to an Ask whose window or stream had ended.
NoLateAccept == ~acceptLate
\* S6 (IV-6, IV-7): with no fault, a request the host received ends with its reply, never « connection closed »:
\* neither window's end nor the joiner's deadline cuts it.
HeardNotClosed == (losses = 0 /\ restarts = 0 /\ jheard /\ jout # "pending") => jout # "closed"

\* S7 (IV-3, IV-5): the joiner never ends without the project once the host signed it in (no ghost member).
NoGhost == jout \notin {"pending", "joined", "toolarge"} => "j" \notin members
\* S8 (IV-2, IV-3, review C1): no Welcome larger than 262 144 bytes is ever sent, a member's included.
WelcomeFits == ~oversize
\* S9 (IV-2, 2026-11-29, SHEET-MU): a ticket a Redeem was answered with the Welcome for is spent, a member's included, so
\* an invitation serves once and a ticket that served never holds a place of the host's bounded table (MaxOpen).
ServedSpent == \A i \in served : ~IsOpen(i)

\* L1 (IV-2, IV-5): once the host signed j's admission, j ends with the project, whatever was lost.
\* (TooLarge: the list outgrew the Welcome after the admission; the residual of spec §8.2.6.)
CommittedJoins == ("j" \in members) ~> (jout \in {"joined", "toolarge"})
\* L2 (IV-5): every join ends.
JoinEnds == <>(jout # "pending")
\* L3 (IV-4): every Ask ends: answered, declined at T_ask or at the window's end, or withdrawn.
AskEnds == \A d \in Dev : (asks[d] = "waiting") ~> (asks[d] # "waiting")
================================================================================
