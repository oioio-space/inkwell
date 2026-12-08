------------------------------ MODULE AskReason ------------------------------
(***************************************************************************)
(* Block PQ1d2c4c, spec §8.2.2 (IV-4, decline memory), §20.7, §8.9.1,      *)
(* §18; plan docs/plans/2026-12-08-pq1d2c4c-lobby-name-and-reason.md.      *)
(*                                                                         *)
(* How an Ask ends, and what the device that asked reads. A host serves   *)
(* the lobby's Ask and Hello to strangers while its window « visible » is  *)
(* open. A waiting Ask ends by the first of IV-4's causes: a person's      *)
(* accept (Welcome), a person's refusal (Refused 2 Declined), T_ask        *)
(* (Refused 6 NoAnswer), the end of the window (Refused 6 NoAnswer), or    *)
(* the end of its stream (withdrawn, no reply). The host remembers, for    *)
(* T_ask and for at most Cap devices (64 in the spec, the oldest forgotten *)
(* first), the reason it answered a device refused by a person or by       *)
(* T_ask, and answers that same reason at once to that device's next Ask   *)
(* while the window is open: a lost answer never asks the people again.   *)
(* The end of the window is never remembered.                              *)
(*                                                                         *)
(* The honest joiner j asks, retries a request lost in transport (IV-5,    *)
(* within MaxTries) and reads one reply. The other device x is a stranger  *)
(* that asks or says Hello up to MaxXReq times and drops its stream at     *)
(* will (never fair); its judgements fill the memory (eviction at Cap).    *)
(*                                                                         *)
(* Time is abstracted by order: T_ask (AskTimer), the window's end         *)
(* (WindowEnd) and the memory's expiry (MemExpire) happen at any moment.   *)
(* The window may open again MaxOpens times. j's stream may be lost        *)
(* MaxLoss times, with the reply in flight (the lost-answer case).         *)
(*                                                                         *)
(* Ghosts carry the host's ground truth: the cause each reply comes from   *)
(* (rep[d].c), the last judgement of each device (judged: a person's       *)
(* refusal or T_ask, never the window or the stream), whether a reply is a *)
(* replay of the memory (rep[d].r), the cause of the reply j read (jread). *)
(*                                                                         *)
(* Rule operators (overridden by mutants/AskReasonMutants.tla): ReasonOf,  *)
(* Kept, Replayed, Put, ReplayNeedsWindow, HelloNeedsWindow, AskTimerOn,   *)
(* WindowAnswers, GiveUpOK.                                                *)
(***************************************************************************)
EXTENDS Naturals, Sequences

CONSTANTS
  Dev,       \* the devices that ask: {"j"} or {"j", "x"}
  Cap,       \* the decline memory's bound (64 in the spec)
  MaxLoss,   \* losses of j's stream (a reply in flight is lost with it)
  MaxTries,  \* j's attempts (IV-5: 4 in the spec)
  MaxOpens,  \* times the window opens again after it ended
  MaxXReq    \* requests of x

ASSUME "j" \in Dev /\ Dev \subseteq {"j", "x"} /\ Cap \in Nat /\ Cap > 0

\* IV-4's causes that answer; a stream's end answers nothing.
Ends == {"refuse", "timeout", "window"}
\* The causes a host judges a device by, and remembers (§8.2.2): never the window, never the stream.
Judgements == {"refuse", "timeout"}
Kinds == {"none", "hello", "welcome", "declined", "noanswer"}
Causes == {"none", "accept", "member", "stream"} \cup Ends
NoRep == [k |-> "none", c |-> "none", r |-> FALSE]

\* The spec's table (§8.2.2, §20.7), fixed: the properties read it, no mutant overrides it.
Expected(c) == CASE c = "refuse" -> "declined"
                 [] c \in {"timeout", "window"} -> "noanswer"
                 [] OTHER -> "none"

VARIABLES
  visible,   \* the host's window « visible » is open
  opens,     \* times the window opened again
  asks,      \* the host's Ask of each device: "none", "waiting", "closing" (the window ended, its reply not written)
  req,       \* the request in flight from each device: "none", "ask", "hello"
  rep,       \* the reply in flight to each device: [k : Kinds, c : Causes, r : replay]
  live,      \* each device's stream is open
  mem,       \* the decline memory: a sequence of <<device, reason>>, oldest first
  members,   \* devices admitted (IV-2: a member's Ask is answered with the Welcome)
  jw,        \* j awaits a reply on its stream
  jout,      \* j's outcome: "pending", "joined", "declined", "noanswer", "closed"
  jtries,    \* j's attempts
  losses,    \* losses of j's stream
  xreq,      \* requests of x
  \* Ghosts.
  judged,    \* each device's last judgement: "none", "refuse", "timeout"
  fresh,     \* devices judged and not yet forgotten (expired or evicted) by the host
  jread,     \* the reply j read
  jasked,    \* the host registered an Ask of j (it waited for a person)
  janswered, \* a person answered an Ask of j
  lastEnd,   \* how each device's last Ask ended: "none", "accept", "stream" or a cause of Ends
  leak,      \* a stranger was answered while the window was closed
  reask,     \* an Ask of a device the host had judged and not forgotten waited for the people again
  evict      \* the memory forgot a device to make room

vars == <<visible, opens, asks, req, rep, live, mem, members, jw, jout, jtries, losses, xreq,
          judged, fresh, jread, jasked, janswered, lastEnd, leak, reask, evict>>

--------------------------------------------------------------------------------
(* Rule operators: each is a rule of the spec; the mutants override them.    *)

\* §8.2.2 IV-4, §20.7: a person's refusal answers Declined; T_ask and the window's end answer NoAnswer.
ReasonOf(c) == IF c = "refuse" THEN "declined" ELSE "noanswer"
\* §8.2.2: the memory keeps a device refused by a person or by T_ask; never the window's end, never the stream's.
Kept(c) == c \in {"refuse", "timeout"}
\* §8.2.2: the memory answers the reason it keeps.
Replayed(k) == k
\* §8.2: an Ask of a stranger is served only while the window is open, the memory's answer included.
ReplayNeedsWindow == TRUE
\* §8.2, §8.9.1, §18: Hello (machine, title, name) is served only while the window is open.
HelloNeedsWindow == TRUE
\* IV-4: a waiting Ask ends at T_ask.
AskTimerOn == TRUE
\* IV-4: the window's end ends every waiting Ask.
WindowAnswers == TRUE
\* IV-5: a joiner with no attempt left stops, « connexion perdue ».
GiveUpOK == TRUE

--------------------------------------------------------------------------------
(* The decline memory.                                                        *)

InMem(d) == \E i \in 1..Len(mem) : mem[i][1] = d
MemKind(d) == mem[CHOOSE i \in 1..Len(mem) : mem[i][1] = d][2]
Without(m, d) == SelectSeq(m, LAMBDA e : e[1] # d)
\* §8.2.2 (rule): the entry of d replaced by <<d, k>>, newest last; at Cap entries the oldest is forgotten first.
Put(m, d, k) == LET w == Without(m, d)
                IN IF Len(w) >= Cap THEN Append(Tail(w), <<d, k>>) ELSE Append(w, <<d, k>>)
\* The spec's eviction order, fixed (a ghost, as Expected: no mutant overrides it): the device the spec forgets to make
\* room for d's judgement, the oldest entry other than d's.
Evicted(m, d) == LET w == Without(m, d) IN IF Len(w) >= Cap THEN {w[1][1]} ELSE {}

\* The host remembers, or not (Kept), that d's Ask ended by c with the reason k; the ghosts note the judgement.
Remember(d, c, k) ==
  LET ev == IF Kept(c) THEN Evicted(mem, d) ELSE {}
  IN /\ mem' = IF Kept(c) THEN Put(mem, d, k) ELSE mem
     /\ fresh' = IF c \in Judgements THEN (fresh \ ev) \cup {d} ELSE fresh \ ev
     /\ judged' = IF c \in Judgements THEN [judged EXCEPT ![d] = c] ELSE judged
     /\ evict' = (evict \/ ev # {})

--------------------------------------------------------------------------------
Init ==
  /\ visible = TRUE
  /\ opens = 0
  /\ asks = [d \in Dev |-> "none"]
  /\ req = [d \in Dev |-> "none"]
  /\ rep = [d \in Dev |-> NoRep]
  /\ live = [d \in Dev |-> FALSE]
  /\ mem = <<>>
  /\ members = {}
  /\ jw = FALSE
  /\ jout = "pending"
  /\ jtries = 0
  /\ losses = 0
  /\ xreq = 0
  /\ judged = [d \in Dev |-> "none"]
  /\ fresh = {}
  /\ jread = NoRep
  /\ jasked = FALSE
  /\ janswered = FALSE
  /\ lastEnd = [d \in Dev |-> "none"]
  /\ leak = FALSE
  /\ reask = FALSE
  /\ evict = FALSE

--------------------------------------------------------------------------------
(* The joiner j.                                                              *)

JSend ==
  /\ jout = "pending" /\ ~jw /\ jtries < MaxTries
  /\ jw' = TRUE /\ jtries' = jtries + 1
  /\ req' = [req EXCEPT !["j"] = "ask"]
  /\ live' = [live EXCEPT !["j"] = TRUE]
  /\ UNCHANGED <<visible, opens, asks, rep, mem, members, jout, losses, xreq,
                 judged, fresh, jread, jasked, janswered, lastEnd, leak, reask, evict>>

\* j reads the reply: the Welcome joins it, a Refused ends the request without retry (IV-5).
JRecv ==
  /\ jw /\ live["j"] /\ rep["j"].k # "none"
  /\ jout' = IF rep["j"].k = "welcome" THEN "joined" ELSE rep["j"].k
  /\ jread' = rep["j"]
  /\ rep' = [rep EXCEPT !["j"] = NoRep]
  /\ live' = [live EXCEPT !["j"] = FALSE]
  /\ jw' = FALSE
  /\ UNCHANGED <<visible, opens, asks, req, mem, members, jtries, losses, xreq,
                 judged, fresh, jasked, janswered, lastEnd, leak, reask, evict>>

\* j's stream failed without a reply (reset, lost): IV-5 sends the same request again (JSend) while it may.
JLost ==
  /\ jw /\ ~live["j"]
  /\ jw' = FALSE
  /\ UNCHANGED <<visible, opens, asks, req, rep, live, mem, members, jout, jtries, losses, xreq,
                 judged, fresh, jread, jasked, janswered, lastEnd, leak, reask, evict>>

JGiveUp ==
  /\ jout = "pending" /\ ~jw /\ jtries = MaxTries /\ GiveUpOK
  /\ jout' = "closed"
  /\ UNCHANGED <<visible, opens, asks, req, rep, live, mem, members, jw, jtries, losses, xreq,
                 judged, fresh, jread, jasked, janswered, lastEnd, leak, reask, evict>>

--------------------------------------------------------------------------------
(* The stranger x: any request, its stream dropped at will.                   *)

XSend ==
  /\ "x" \in Dev /\ xreq < MaxXReq /\ ~live["x"] /\ rep["x"].k = "none"
  /\ xreq' = xreq + 1
  /\ \E k \in {"ask", "hello"} : req' = [req EXCEPT !["x"] = k]
  /\ live' = [live EXCEPT !["x"] = TRUE]
  /\ UNCHANGED <<visible, opens, asks, rep, mem, members, jw, jout, jtries, losses,
                 judged, fresh, jread, jasked, janswered, lastEnd, leak, reask, evict>>

XRead ==
  /\ "x" \in Dev /\ live["x"] /\ rep["x"].k # "none"
  /\ rep' = [rep EXCEPT !["x"] = NoRep]
  /\ live' = [live EXCEPT !["x"] = FALSE]
  /\ UNCHANGED <<visible, opens, asks, req, mem, members, jw, jout, jtries, losses, xreq,
                 judged, fresh, jread, jasked, janswered, lastEnd, leak, reask, evict>>

--------------------------------------------------------------------------------
(* The stream's end (IV-4): a waiting Ask is withdrawn, with no reply.        *)

\* d's stream ends: x drops it, or j's is lost (MaxLoss). A reply in flight is lost with it. The withdrawn Ask is
\* remembered only if the rule keeps a stream's end (Kept("stream"), never in the spec).
Drop(d) ==
  /\ live[d]
  /\ IF d = "j" THEN losses < MaxLoss ELSE TRUE
  /\ losses' = IF d = "j" THEN losses + 1 ELSE losses
  /\ live' = [live EXCEPT ![d] = FALSE]
  /\ req' = [req EXCEPT ![d] = "none"]
  /\ rep' = [rep EXCEPT ![d] = NoRep]
  /\ IF asks[d] # "none"
     THEN /\ asks' = [asks EXCEPT ![d] = "none"]
          /\ lastEnd' = [lastEnd EXCEPT ![d] = "stream"]
          /\ Remember(d, "stream", ReasonOf("stream"))
     ELSE UNCHANGED <<asks, lastEnd, mem, fresh, judged, evict>>
  /\ UNCHANGED <<visible, opens, members, jw, jout, jtries, xreq, jread, jasked, janswered, leak, reask>>

--------------------------------------------------------------------------------
(* The host.                                                                   *)

\* The host reads a request. Hello: who it is, while visible. Ask: a member's gets the Welcome (IV-2); a stranger's,
\* while visible, the remembered reason at once if the memory holds the device, else it waits for a person.
\* Outside the window a stranger's stream is reset, with no reply (it learns nothing).
HostRecv(d) ==
  /\ req[d] # "none" /\ live[d]
  /\ req' = [req EXCEPT ![d] = "none"]
  /\ IF req[d] = "hello"
     THEN IF visible \/ ~HelloNeedsWindow
          THEN /\ rep' = [rep EXCEPT ![d] = [k |-> "hello", c |-> "none", r |-> FALSE]]
               /\ leak' = (leak \/ ~visible)
               /\ UNCHANGED <<asks, live, reask, jasked>>
          ELSE /\ live' = [live EXCEPT ![d] = FALSE]
               /\ UNCHANGED <<asks, rep, leak, reask, jasked>>
     ELSE IF d \in members
     THEN /\ rep' = [rep EXCEPT ![d] = [k |-> "welcome", c |-> "member", r |-> FALSE]]
          /\ UNCHANGED <<asks, live, leak, reask, jasked>>
     ELSE IF InMem(d) /\ (visible \/ ~ReplayNeedsWindow)
     THEN /\ rep' = [rep EXCEPT ![d] = [k |-> Replayed(MemKind(d)), c |-> judged[d], r |-> TRUE]]
          /\ leak' = (leak \/ ~visible)
          /\ UNCHANGED <<asks, live, reask, jasked>>
     ELSE IF ~visible
     THEN /\ live' = [live EXCEPT ![d] = FALSE]
          /\ UNCHANGED <<asks, rep, leak, reask, jasked>>
     ELSE /\ asks' = [asks EXCEPT ![d] = "waiting"]
          /\ reask' = (reask \/ d \in fresh)
          /\ jasked' = (jasked \/ d = "j")
          /\ UNCHANGED <<rep, live, leak>>
  /\ UNCHANGED <<visible, opens, mem, members, jw, jout, jtries, losses, xreq,
                 judged, fresh, jread, janswered, lastEnd, evict>>

\* A waiting Ask of d ends by the cause c of Ends: the reply is written and the memory updated, in one step.
EndAsk(d, c) ==
  /\ rep' = [rep EXCEPT ![d] = [k |-> ReasonOf(c), c |-> c, r |-> FALSE]]
  /\ asks' = [asks EXCEPT ![d] = "none"]
  /\ lastEnd' = [lastEnd EXCEPT ![d] = c]
  /\ Remember(d, c, ReasonOf(c))

\* A person answers a waiting Ask: accepts j only (the fingerprints were compared aloud), refuses anyone. Never fair.
HostAnswer(d) ==
  /\ asks[d] = "waiting"
  /\ janswered' = (janswered \/ d = "j")
  /\ \/ /\ d = "j"
        /\ members' = members \cup {d}
        /\ rep' = [rep EXCEPT ![d] = [k |-> "welcome", c |-> "accept", r |-> FALSE]]
        /\ asks' = [asks EXCEPT ![d] = "none"]
        /\ lastEnd' = [lastEnd EXCEPT ![d] = "accept"]
        /\ UNCHANGED <<mem, fresh, judged, evict>>
     \/ /\ EndAsk(d, "refuse")
        /\ UNCHANGED members
  /\ UNCHANGED <<visible, opens, req, live, jw, jout, jtries, losses, xreq, jread, jasked, leak, reask>>

\* T_ask (IV-4): a waiting Ask nobody answered ends.
AskTimer(d) ==
  /\ AskTimerOn /\ asks[d] = "waiting"
  /\ EndAsk(d, "timeout")
  /\ UNCHANGED <<visible, opens, req, live, members, jw, jout, jtries, losses, xreq, jread, jasked, janswered, leak,
                 reask>>

\* The window ends (time passes, or a person closes it): every waiting Ask ends; each handler replies (WindowReply).
WindowEnd ==
  /\ visible
  /\ visible' = FALSE
  /\ asks' = [d \in Dev |-> IF asks[d] = "waiting" /\ WindowAnswers THEN "closing" ELSE asks[d]]
  /\ UNCHANGED <<opens, req, rep, live, mem, members, jw, jout, jtries, losses, xreq,
                 judged, fresh, jread, jasked, janswered, lastEnd, leak, reask, evict>>

WindowReply(d) ==
  /\ asks[d] = "closing"
  /\ EndAsk(d, "window")
  /\ UNCHANGED <<visible, opens, req, live, members, jw, jout, jtries, losses, xreq, jread, jasked, janswered, leak,
                 reask>>

\* A person opens the window again. Never fair.
WindowOpen ==
  /\ ~visible /\ opens < MaxOpens
  /\ visible' = TRUE /\ opens' = opens + 1
  /\ UNCHANGED <<asks, req, rep, live, mem, members, jw, jout, jtries, losses, xreq,
                 judged, fresh, jread, jasked, janswered, lastEnd, leak, reask, evict>>

\* T_ask after its judgement, the memory forgets a device. Never fair.
MemExpire(d) ==
  /\ InMem(d) \/ d \in fresh
  /\ mem' = Without(mem, d)
  /\ fresh' = fresh \ {d}
  /\ UNCHANGED <<visible, opens, asks, req, rep, live, members, jw, jout, jtries, losses, xreq,
                 judged, jread, jasked, janswered, lastEnd, leak, reask, evict>>

--------------------------------------------------------------------------------
Next ==
  \/ JSend \/ JRecv \/ JLost \/ JGiveUp \/ XSend \/ XRead \/ WindowEnd \/ WindowOpen
  \/ \E d \in Dev : Drop(d) \/ HostRecv(d) \/ HostAnswer(d) \/ AskTimer(d) \/ WindowReply(d) \/ MemExpire(d)

\* Fairness: the joiner, the host's handlers and time (T_ask, the window's end) progress; a person's answer, x, the
\* losses, a new window and the memory's expiry have none.
Fairness ==
  /\ WF_vars(JSend) /\ WF_vars(JRecv) /\ WF_vars(JLost) /\ WF_vars(JGiveUp) /\ WF_vars(WindowEnd)
  /\ \A d \in Dev : WF_vars(HostRecv(d)) /\ WF_vars(AskTimer(d)) /\ WF_vars(WindowReply(d))

Spec == Init /\ [][Next]_vars /\ Fairness

--------------------------------------------------------------------------------
(* Properties.                                                                 *)

TypeOK ==
  /\ visible \in BOOLEAN /\ opens \in 0..MaxOpens
  /\ asks \in [Dev -> {"none", "waiting", "closing"}]
  /\ req \in [Dev -> {"none", "ask", "hello"}]
  /\ rep \in [Dev -> [k : Kinds, c : Causes, r : BOOLEAN]]
  /\ live \in [Dev -> BOOLEAN]
  /\ Len(mem) <= Cap
  /\ \A i \in 1..Len(mem) : mem[i][1] \in Dev /\ mem[i][2] \in {"declined", "noanswer"}
  /\ \A i, k \in 1..Len(mem) : i # k => mem[i][1] # mem[k][1]
  /\ members \subseteq Dev
  /\ jout \in {"pending", "joined", "declined", "noanswer", "closed"}
  /\ jtries \in 0..MaxTries /\ losses \in 0..MaxLoss
  /\ judged \in [Dev -> {"none"} \cup Judgements] /\ fresh \subseteq Dev

\* R1 (§8.2.2 IV-4, §20.7): the reason a Refused carries is the one of the host's cause: a person's refusal is
\* Declined, T_ask and the window's end are NoAnswer; and the reason j reads is that of the cause it came from.
ReasonIsCause ==
  /\ \A d \in Dev : rep[d].k \in {"declined", "noanswer"} => rep[d].k = Expected(rep[d].c)
  /\ jout \in {"declined", "noanswer"} => jout = Expected(jread.c)
\* R2 (§8.2.2, decline memory): an answer given from the memory replays a judgement of that device (a person's
\* refusal or T_ask), never the window's end, a stream's end or nothing.
ReplayIsJudgement ==
  /\ \A d \in Dev : rep[d].r => rep[d].c \in Judgements
  /\ jread.r => jread.c \in Judgements
\* R3 (§8.2.2, decline memory): the memory holds, for each device it keeps, the reason of that device's last
\* judgement.
MemoryIsLastJudgement == \A i \in 1..Len(mem) : judged[mem[i][1]] \in Judgements
                                                /\ mem[i][2] = Expected(judged[mem[i][1]])
\* R4 (§8.2.2, IV-4, the person's view): with no loss, an Ask the host registered and no person answered ends, for j,
\* with NoAnswer: never read as a refusal, never « connexion perdue ».
UnansweredReadsNoAnswer == (losses = 0 /\ jasked /\ ~janswered /\ jout # "pending") => jout = "noanswer"
\* R5 (§8.2.2, decline memory): a device judged less than T_ask ago is not put to the people again, unless the
\* memory forgot it to make room (Cap).
NoReask == ~reask
\* R7 (§8.2.2, decline memory: « les plus anciens oubliés d'abord »): the memory holds exactly the devices judged and
\* not forgotten, where a device is forgotten by its expiry or, to make room, the oldest first (Evicted, never
\* overridden): a full memory never keeps an older judgement in place of a newer one.
OldestForgottenFirst == \A d \in Dev : InMem(d) <=> d \in fresh
\* R6 (§8.2, §8.9.1, §18): a stranger gets nothing, Hello (with the name) or a remembered answer, while the window is
\* closed.
NothingOutsideWindow == ~leak

\* L1 (IV-4): every Ask ends.
AskEnds == \A d \in Dev : (asks[d] # "none") ~> (asks[d] = "none")
\* L2 (IV-5): j's request ends.
JoinEnds == <>(jout # "pending")
================================================================================
