---------------------------- MODULE InvitationCode ----------------------------
(***************************************************************************)
(* Block PQ1e, spec §8.4 (the invitation by code, version 2), README         *)
(* "InvitationCode". The companion of Invitation.tla (spec §8.2): this       *)
(* model ends where the joiner holds a ticket's text; Invitation.tla starts  *)
(* there, with a Byzantine device that holds a copy of that text. So the     *)
(* lobby's properties hold whatever this channel leaks, and this model       *)
(* proves what it leaks (assume-guarantee; the two state spaces are never    *)
(* multiplied).                                                              *)
(*                                                                           *)
(* Per session s (one person's offer): a host, which offers its ticket s     *)
(* under a code (up to Offers offers in turn: the person asks again after a  *)
(* failure), and a joiner seat, which types the code of the current offer    *)
(* once. The seat holds an inkwell v2 device, a v1 client (a plain           *)
(* magic-wormhole client: announces another version, expects the ticket in   *)
(* the clear, never sends a Key) or a vx client (announces another version   *)
(* but sends a Key anyway).                                                  *)
(*                                                                           *)
(* Cryptography is symbolic (Dolev-Yao: perfect primitives). A pake message  *)
(* is a fresh symbol per run; K = [code, m_host, m_joiner] (SPAKE2: equal on *)
(* both sides iff same code and each read the other's message); an outer     *)
(* body opens iff its key is <<K, sender role, phase>> (magic-wormhole's     *)
(* Kp(side, phase)); a Sealed opens iff it was sealed to the reader's key,   *)
(* with the reader's T and, as psk, the reader's K (Binds). Sides are        *)
(* folded into the fresh pake symbols (both unique per exchange).            *)
(*                                                                           *)
(* The rendezvous server and the network are the attacker, within MaxAdv     *)
(* moves (Moves): its own pake (an online guess, always wrong), junk bodies, *)
(* copies of any message into any mailbox (replays and swaps across offers   *)
(* and sessions), withholding a message from a reader (drops). Level:        *)
(*   "later": the outer layer holds during the exchange and is broken after  *)
(*            (record now, decrypt later): the attacker reads every inner    *)
(*            plaintext, worst case, but writes none;                        *)
(*   "now":   SPAKE2 is broken during the exchange (the residual of §8.4.6): *)
(*            the attacker also writes inner messages under any K (Moves     *)
(*            "inner"), so it can stand in the middle.                       *)
(* Time is abstracted by order: with Eager a timer may fire in any waiting   *)
(* state (safety); without, only when nothing else can happen in the session *)
(* (delays shorter than the timers: liveness of an honest exchange).         *)
(*                                                                           *)
(* Rule operators (overridden by mutants/InvitationCodeMutants.tla): Code,   *)
(* Compatible, ClearOnVersion, HKeyStates, Binds, LateAbort, HAbortEnds,     *)
(* JAbortEnds, KeepEarly, JTimerOn.                                          *)
(***************************************************************************)
EXTENDS Naturals, FiniteSets

CONSTANTS
  NS,      \* sessions (offers of distinct tickets running at once)
  Offers,  \* offers per session, in turn (a new offer after a failed one)
  Seats,   \* the sessions with an honest joiner seat (in the others only the attacker joins)
  Kinds,   \* the joiner seat's possible clients: subset of {"v2", "v1", "vx"}
  Level,   \* "later" or "now"
  MaxAdv,  \* attacker moves
  Moves,   \* the attacker's kinds of move: subset of {"pake", "junk", "copy", "block", "inner"}
  Eager    \* timers may fire in any waiting state

Ses == 1..NS
Offs == 1..Offers
CodeSet == Ses \X Offs
HAct == {"wpake", "wver", "wkey", "wdone"}
JAct == {"wpake", "wver", "wsealed"}
Ord(ph) == CASE ph = "pake" -> 0 [] ph = "version" -> 1 [] ph = "0" -> 2 [] ph = "1" -> 3

NoK == [c |-> <<0, 0>>, mh |-> <<>>, mr |-> <<>>]
NoCode == <<0, 0>>
HSym(s, o) == <<"h", s, o>>
JSym(s) == <<"r", s>>
ASym == <<"a">>
JPk(s) == <<"j", s>>
APk == <<"A">>
AbortP == [tag |-> "abort"]
Junk == [t |-> "junk"]
Enc(K, f, ph, p) == [from |-> f, ph |-> ph, b |-> [t |-> "enc", k |-> <<K, f, ph>>, p |-> p]]
PakeMsg(f, sym) == [from |-> f, ph |-> "pake", b |-> [t |-> "pake", m |-> sym]]
\* §8.4.2: T = SHA-256(... nameplate, sides, m_host, m_joiner, pk); the sides are folded into the pake symbols.
Transcript(code, K, pk) == [np |-> code, mh |-> K.mh, mr |-> K.mr, pk |-> pk]

VARIABLES
  hs, ho, hK, hread, hsl, habort,              \* host: state, offer, K, bodies read, sealed, aborted
  js, jkind, jcode, jK, jread, jtk, jfrom, jabort,   \* joiner: ..., ticket held (0: none), Sealed opened ({} or one)
  mb, blk, adv,                                \* mailboxes by code, withheld <<role, s, msg>>, attacker moves
  keyed, emitted, sealedFor, lateTk, sent      \* ghosts

hv == <<hs, ho, hK, hread, hsl, habort>>
jv == <<js, jkind, jcode, jK, jread, jtk, jfrom, jabort>>
gv == <<keyed, emitted, sealedFor, lateTk>>
vars == <<hv, jv, mb, blk, adv, gv, sent>>

--------------------------------------------------------------------------------
(* Rule operators: each is a rule of spec §8.4; the mutants override them.    *)

\* §8.4.1, §8.4.3: a code serves once; every offer gets a fresh nameplate from the server.
Code(s, o) == <<s, o>>
\* §8.4.2 V: only "inkwell-invite": 2 is compatible.
Compatible(v) == v = 2
\* §8.4.2: the ticket leaves the host only inside Sealed (never in the clear under K, as v1 sent it).
ClearOnVersion == FALSE
\* §8.4.3: the host reads Key only in attente-clé, after accepting V_r, and once (§8.4.4: a second body is malformed).
HKeyStates == {"wkey"}
\* §8.4.2: the Sealed opens only under the joiner's key, with its T as info and its K as psk (audit c).
Binds(x, s) == x.pk = JPk(s) /\ x.T = Transcript(jcode[s], jK[s], JPk(s)) /\ x.psk = jK[s]
\* §8.4.3 (audit b): once its "0" carried Sealed, the host closes on an error without an Abort.
LateAbort == FALSE
\* §8.4.3: an Abort ends the exchange, on either side.
HAbortEnds == TRUE
JAbortEnds == TRUE
\* §8.4.3: a numbered phase that arrives before its turn is kept and read at its turn.
KeepEarly == TRUE
\* §8.4.3: the joiner gives up 30 s after typing the code.
JTimerOn == TRUE

--------------------------------------------------------------------------------
HCode(s) == Code(s, ho[s])
\* The joiner's mailbox: none before it typed a code.
JMb(s) == IF js[s] = "idle" THEN {} ELSE mb[jcode[s]]
\* Phases the host reads from the joiner in each state (a Key in HKeyStates too).
HTurns(st) == (CASE st = "wpake" -> {"pake"} [] st = "wver" -> {"version"} [] st = "wkey" -> {"0"}
                    [] st = "wdone" -> {"1"} [] OTHER -> {})
              \cup (IF st \in HKeyStates THEN {"0"} ELSE {})
HMax(s) == CASE "1" \in HTurns(hs[s]) -> 3 [] "0" \in HTurns(hs[s]) -> 2 [] "version" \in HTurns(hs[s]) -> 1
                [] OTHER -> 0
JTurn(s) == CASE js[s] = "wpake" -> 0 [] js[s] = "wver" -> 1 [] OTHER -> 2
JTurnPh(s) == CASE js[s] = "wpake" -> "pake" [] js[s] = "wver" -> "version" [] OTHER -> "0"

HOpens(s, m) == m.b.t = "enc" /\ m.b.k = <<hK[s], "r", m.ph>>
JOpens(s, m) == m.b.t = "enc" /\ m.b.k = <<jK[s], "h", m.ph>>

HCan(s, m) == /\ hs[s] \in HAct /\ m.from = "r" /\ m \notin hread[s] /\ <<"h", s, m>> \notin blk
              /\ (KeepEarly => Ord(m.ph) <= HMax(s))
JCan(s, m) == /\ js[s] \in JAct /\ m.from = "h" /\ m \notin jread[s] /\ <<"r", s, m>> \notin blk
              /\ Ord(m.ph) <= 2
              /\ (KeepEarly => Ord(m.ph) <= JTurn(s))
\* Nothing but a timer can move session s (time abstracted by order).
Stuck(s) == /\ ~\E m \in mb[HCode(s)] : HCan(s, m)
            /\ ~\E m \in JMb(s) : JCan(s, m)
            /\ ~(s \in Seats /\ js[s] = "idle" /\ hs[s] \in HAct)
TimerMay(s) == Eager \/ Stuck(s)

AllMsgs == UNION {mb[c] : c \in CodeSet}
EncP == {m.b.p : m \in {x \in AllMsgs : x.b.t = "enc"}}
SeenPks == {p.pk : p \in {q \in EncP : q.tag = "key"}}
SeenSealed == {p.x : p \in {q \in EncP : q.tag = "sealed"}}
\* The attacker learns every inner plaintext (both levels, worst case) and opens what is sealed to its own key.
AttKnows(t) == \E p \in EncP : \/ p.tag = "clear" /\ p.tk = t
                               \/ p.tag = "sealed" /\ p.x.pk = APk /\ p.x.tk = t
AttTk == {t \in Ses : AttKnows(t)}

SendTo(c, msgs) == /\ mb' = [mb EXCEPT ![c] = @ \cup msgs]
                   /\ sent' = sent \cup {<<c, x>> : x \in msgs}
NoSend == UNCHANGED <<mb, sent>>

--------------------------------------------------------------------------------
Init ==
  /\ hs = [s \in Ses |-> "wpake"]
  /\ ho = [s \in Ses |-> 1]
  /\ hK = [s \in Ses |-> NoK]
  /\ hread = [s \in Ses |-> {}]
  /\ hsl = [s \in Ses |-> FALSE]
  /\ habort = [s \in Ses |-> FALSE]
  /\ js = [s \in Ses |-> "idle"]
  /\ jkind \in [Ses -> Kinds]
  /\ jcode = [s \in Ses |-> NoCode]
  /\ jK = [s \in Ses |-> NoK]
  /\ jread = [s \in Ses |-> {}]
  /\ jtk = [s \in Ses |-> 0]
  /\ jfrom = [s \in Ses |-> {}]
  /\ jabort = [s \in Ses |-> FALSE]
  \* every offer allocates its code and sends its pake at once (the 8 s allocation is not modelled)
  /\ mb = [c \in CodeSet |-> {PakeMsg("h", HSym(s, 1)) : s \in {t \in Ses : Code(t, 1) = c}}]
  /\ sent = {<<Code(s, 1), PakeMsg("h", HSym(s, 1))>> : s \in Ses}
  /\ blk = {}
  /\ adv = 0
  /\ keyed = {}
  /\ emitted = {}
  /\ sealedFor = {}
  /\ lateTk = FALSE

--------------------------------------------------------------------------------
(* The host's effects (all but hread, set by HRead).                          *)

HEnd(s) == \* scary (version does not open) or errory before K: no Abort (§8.4.4)
  /\ hs' = [hs EXCEPT ![s] = "err"]
  /\ UNCHANGED <<ho, hK, hsl, habort, mb, sent, gv>>

HFail(s) == \* Abort at the host's phase "0" while it is free (§8.4.3); after Sealed, LateAbort
  /\ IF hK[s] # NoK /\ (~hsl[s] \/ LateAbort) THEN SendTo(HCode(s), {Enc(hK[s], "h", "0", AbortP)}) ELSE NoSend
  /\ habort' = [habort EXCEPT ![s] = TRUE]
  /\ hs' = IF HAbortEnds THEN [hs EXCEPT ![s] = "err"] ELSE hs
  /\ UNCHANGED <<ho, hK, hsl, gv>>

HKey(s, mr) ==
  LET K == [c |-> HCode(s), mh |-> HSym(s, ho[s]), mr |-> mr]
  IN /\ hK' = [hK EXCEPT ![s] = K]
     /\ hs' = [hs EXCEPT ![s] = "wver"]
     /\ SendTo(HCode(s), {Enc(K, "h", "version", [tag |-> "ver", v |-> 2])})
     /\ keyed' = keyed \cup {<<s, ho[s], HCode(s)>>}
     /\ UNCHANGED <<ho, hsl, habort, emitted, sealedFor, lateTk>>

HClear(s) == \* the ticket in the clear under K at phase "0" (v1's message; only the mutants send it)
  /\ SendTo(HCode(s), {Enc(hK[s], "h", "0", [tag |-> "clear", tk |-> s])})
  /\ emitted' = emitted \cup {<<HCode(s), "clear", <<>>>>}
  /\ lateTk' = (lateTk \/ habort[s])

HVersion(s, p) ==
  IF p.tag = "ver" /\ Compatible(p.v) /\ p.v = 1
  THEN \* a v1 fallback, as v1 served: the ticket in the clear (reached only if Compatible accepts 1)
       /\ HClear(s)
       /\ hs' = [hs EXCEPT ![s] = "err"]
       /\ UNCHANGED <<ho, hK, hsl, habort, keyed, sealedFor>>
  ELSE IF p.tag = "ver" /\ Compatible(p.v)
  THEN /\ hs' = [hs EXCEPT ![s] = IF hsl[s] THEN "wdone" ELSE "wkey"]
       /\ IF ClearOnVersion THEN HClear(s) ELSE UNCHANGED <<mb, sent, emitted, lateTk>>
       /\ UNCHANGED <<ho, hK, hsl, habort, keyed, sealedFor>>
  ELSE HFail(s) \* incompatible: Abort Update; not a version: Abort Invalid

HSeal(s, pk) ==
  LET x == [pk |-> pk, T |-> Transcript(HCode(s), hK[s], pk), psk |-> hK[s], tk |-> s, hs |-> s, code |-> HCode(s)]
  IN /\ SendTo(HCode(s), {Enc(hK[s], "h", "0", [tag |-> "sealed", x |-> x])})
     /\ hsl' = [hsl EXCEPT ![s] = TRUE]
     /\ hs' = IF hs[s] = "wkey" THEN [hs EXCEPT ![s] = "wdone"] ELSE hs
     /\ emitted' = emitted \cup {<<HCode(s), "sealed", pk>>}
     /\ sealedFor' = sealedFor \cup {<<s, pk>>}
     /\ lateTk' = (lateTk \/ habort[s])
     /\ UNCHANGED <<ho, hK, habort, keyed>>

HSet(s, st, ab) ==
  /\ hs' = [hs EXCEPT ![s] = st]
  /\ habort' = [habort EXCEPT ![s] = (@ \/ ab)]
  /\ UNCHANGED <<ho, hK, hsl, mb, sent, gv>>

\* The host reads the joiner's message m (spec §8.4.3, §8.4.4).
HRead(s, m) ==
  /\ m \in mb[HCode(s)]
  /\ HCan(s, m)
  /\ hread' = [hread EXCEPT ![s] = @ \cup {m}]
  /\ IF Ord(m.ph) > HMax(s)
     THEN UNCHANGED <<hs, ho, hK, hsl, habort, mb, sent, gv>>   \* an early phase dropped (only without KeepEarly)
     ELSE IF m.ph = "0" /\ hs[s] \in HKeyStates /\ HOpens(s, m) /\ m.b.p.tag = "key"
     THEN HSeal(s, m.b.p.pk)
     ELSE IF m.ph \notin HTurns(hs[s]) \/ \E m2 \in hread[s] : m2.ph = m.ph
     THEN IF hK[s] = NoK THEN HEnd(s) ELSE HFail(s)             \* a second body for a phase: malformed
     ELSE IF m.ph = "pake"
     THEN IF m.b.t = "pake" THEN HKey(s, m.b.m) ELSE HEnd(s)  \* a malformed pake: no K, no Abort
     ELSE IF ~HOpens(s, m)
     THEN IF m.ph = "version" THEN HEnd(s) ELSE HFail(s)       \* version: scary; a numbered phase: Invalid
     ELSE IF m.ph = "version" THEN HVersion(s, m.b.p)
     ELSE IF m.ph = "1" /\ m.b.p.tag = "done" THEN HSet(s, "recv", FALSE)
     ELSE IF m.ph = "1" /\ m.b.p.tag = "abort" THEN HSet(s, "err", TRUE)
     ELSE HFail(s)
  /\ UNCHANGED <<jv, blk, adv>>

\* The host's timers: 30 s after the peer's pake for version and Key (audit a), the offer's end (15 min, or the
\* person withdraws it). Both end the exchange as an error does.
HTimeout(s) ==
  /\ hs[s] \in HAct /\ TimerMay(s)
  /\ IF hK[s] = NoK THEN HEnd(s) ELSE HFail(s)
  /\ UNCHANGED <<hread, jv, blk, adv>>

\* The person offers the ticket again after a failed exchange: a new code (never fair).
HReoffer(s) ==
  /\ hs[s] = "err" /\ ho[s] < Offers
  /\ ho' = [ho EXCEPT ![s] = @ + 1]
  /\ hs' = [hs EXCEPT ![s] = "wpake"]
  /\ hK' = [hK EXCEPT ![s] = NoK]
  /\ hread' = [hread EXCEPT ![s] = {}]
  /\ hsl' = [hsl EXCEPT ![s] = FALSE]
  /\ habort' = [habort EXCEPT ![s] = FALSE]
  /\ SendTo(Code(s, ho[s] + 1), {PakeMsg("h", HSym(s, ho[s] + 1))})
  /\ UNCHANGED <<jv, blk, adv, gv>>

--------------------------------------------------------------------------------
(* The joiner seat.                                                           *)

JEnd(s) ==
  /\ js' = [js EXCEPT ![s] = "err"]
  /\ UNCHANGED <<jK, jtk, jfrom, jabort, mb, sent, lateTk>>

JFail(s) == \* Abort at the joiner's phase "1" (§8.4.3)
  /\ IF jK[s] # NoK THEN SendTo(jcode[s], {Enc(jK[s], "r", "1", AbortP)}) ELSE NoSend
  /\ jabort' = [jabort EXCEPT ![s] = TRUE]
  /\ js' = IF JAbortEnds THEN [js EXCEPT ![s] = "err"] ELSE js
  /\ UNCHANGED <<jK, jtk, jfrom, lateTk>>

JKey(s, mh) ==
  LET K == [c |-> jcode[s], mh |-> mh, mr |-> JSym(s)]
      ver == CASE jkind[s] = "v2" -> 2 [] jkind[s] = "v1" -> 1 [] OTHER -> 9
  IN /\ jK' = [jK EXCEPT ![s] = K]
     /\ js' = [js EXCEPT ![s] = "wver"]
     /\ SendTo(jcode[s], {Enc(K, "r", "version", [tag |-> "ver", v |-> ver])}
                         \cup (IF jkind[s] = "v1" THEN {} ELSE {Enc(K, "r", "0", [tag |-> "key", pk |-> JPk(s)])}))
     /\ UNCHANGED <<jtk, jfrom, jabort, lateTk>>

JGot(s, t, from) ==
  /\ jtk' = [jtk EXCEPT ![s] = t]
  /\ jfrom' = [jfrom EXCEPT ![s] = from]
  /\ js' = [js EXCEPT ![s] = "done"]
  /\ lateTk' = (lateTk \/ jabort[s])
  /\ IF jkind[s] = "v2" THEN SendTo(jcode[s], {Enc(jK[s], "r", "1", [tag |-> "done"])}) ELSE NoSend
  /\ UNCHANGED <<jK, jabort>>

JRead(s, m) ==
  /\ m \in JMb(s)
  /\ JCan(s, m)
  /\ jread' = [jread EXCEPT ![s] = @ \cup {m}]
  /\ IF Ord(m.ph) > JTurn(s)
     THEN UNCHANGED <<js, jK, jtk, jfrom, jabort, mb, sent, lateTk>>
     ELSE IF Ord(m.ph) < JTurn(s) \/ \E m2 \in jread[s] : m2.ph = m.ph
     THEN IF jK[s] = NoK THEN JEnd(s) ELSE JFail(s)
     ELSE IF m.ph = "pake"
     THEN IF m.b.t = "pake" THEN JKey(s, m.b.m) ELSE JEnd(s)
     ELSE IF ~JOpens(s, m)
     THEN IF m.ph = "version" THEN JEnd(s) ELSE JFail(s)
     ELSE IF m.ph = "version"
     THEN IF m.b.p.tag = "ver" /\ (jkind[s] # "v2" \/ Compatible(m.b.p.v))
          THEN /\ js' = [js EXCEPT ![s] = "wsealed"]
               /\ UNCHANGED <<jK, jtk, jfrom, jabort, mb, sent, lateTk>>
          ELSE JFail(s)
     ELSE IF m.b.p.tag = "sealed" /\ jkind[s] # "v1" /\ Binds(m.b.p.x, s)
     THEN JGot(s, m.b.p.x.tk, {m.b.p.x})
     ELSE IF m.b.p.tag = "clear" /\ jkind[s] = "v1"
     THEN JGot(s, m.b.p.tk, {})
     ELSE IF m.b.p.tag = "abort"
     THEN /\ js' = [js EXCEPT ![s] = "err"]
          /\ jabort' = [jabort EXCEPT ![s] = TRUE]
          /\ UNCHANGED <<jK, jtk, jfrom, mb, sent, lateTk>>
     ELSE JFail(s)                                              \* ErrSealedTicket, or malformed
  /\ UNCHANGED <<hv, jkind, jcode, blk, adv, keyed, emitted, sealedFor>>

\* The person types the code of the current offer, once; the joiner sends its pake.
JType(s) ==
  /\ s \in Seats /\ js[s] = "idle" /\ hs[s] \in HAct
  /\ js' = [js EXCEPT ![s] = "wpake"]
  /\ jcode' = [jcode EXCEPT ![s] = HCode(s)]
  /\ SendTo(HCode(s), {PakeMsg("r", JSym(s))})
  /\ UNCHANGED <<hv, jkind, jK, jread, jtk, jfrom, jabort, blk, adv, gv>>

JTimeout(s) ==
  /\ JTimerOn /\ js[s] \in JAct /\ TimerMay(s)
  /\ IF jK[s] = NoK THEN JEnd(s) ELSE JFail(s)
  /\ UNCHANGED <<hv, jkind, jcode, jread, blk, adv, keyed, emitted, sealedFor>>

--------------------------------------------------------------------------------
(* The attacker: the rendezvous server and the network. Never fair.           *)

Live == {c \in CodeSet : mb[c] # {}}
Add(c, msg) == /\ msg \notin mb[c]
               /\ mb' = [mb EXCEPT ![c] = @ \cup {msg}]
               /\ UNCHANGED blk
Readers == {<<"h", s>> : s \in Ses} \cup {<<"r", s>> : s \in Ses}
RMb(r) == IF r[1] = "h" THEN mb[HCode(r[2])] ELSE JMb(r[2])
RRead(r) == IF r[1] = "h" THEN hread[r[2]] ELSE jread[r[2]]
\* What the attacker writes under K (Level "now"): the messages that carry an attack. A forged Done or Abort only ends
\* an exchange, as the junk of Moves "junk" does (malformed, then Abort).
HTmpl(s, ph) == CASE ph = "version" -> {[tag |-> "ver", v |-> 2]}
                  [] ph = "0" -> {[tag |-> "key", pk |-> k] : k \in {APk} \cup SeenPks}
                  [] OTHER -> {}
AttSeals(s) == {[pk |-> JPk(s), T |-> Transcript(jcode[s], jK[s], JPk(s)), psk |-> jK[s], tk |-> t, hs |-> 0,
                 code |-> NoCode] : t \in AttTk}
JTmpl(s, ph) == CASE ph = "version" -> {[tag |-> "ver", v |-> 2]}
                  [] ph = "0" -> {[tag |-> "sealed", x |-> x] : x \in SeenSealed \cup AttSeals(s)}
                  [] OTHER -> {}

Attack ==
  /\ adv < MaxAdv
  /\ adv' = adv + 1
  /\ \/ "pake" \in Moves /\ \E c \in Live, f \in {"h", "r"} : Add(c, PakeMsg(f, ASym))
     \/ "junk" \in Moves /\ \E c \in Live, f \in {"h", "r"}, ph \in {"pake", "version", "0", "1"} :
                              Add(c, [from |-> f, ph |-> ph, b |-> Junk])
     \/ "copy" \in Moves /\ \E c1, c2 \in Live : c1 # c2 /\ \E m \in mb[c1] : Add(c2, m)
     \/ "block" \in Moves /\ \E r \in Readers : \E m \in RMb(r) :
                              /\ m \notin RRead(r) /\ <<r[1], r[2], m>> \notin blk
                              /\ blk' = blk \cup {<<r[1], r[2], m>>}
                              /\ UNCHANGED mb
     \/ Level = "now" /\ "inner" \in Moves /\ \E s \in Ses :
          \/ /\ hs[s] \in HAct /\ hK[s] # NoK
             /\ \E ph \in HTurns(hs[s]) \ {"pake"} : \E p \in HTmpl(s, ph) : Add(HCode(s), Enc(hK[s], "r", ph, p))
          \/ /\ js[s] \in JAct /\ jK[s] # NoK
             /\ \E p \in JTmpl(s, JTurnPh(s)) : Add(jcode[s], Enc(jK[s], "h", JTurnPh(s), p))
  /\ UNCHANGED <<hv, jv, sent, gv>>

--------------------------------------------------------------------------------
Next ==
  \/ \E s \in Ses : \/ \E m \in mb[HCode(s)] : HRead(s, m)
                    \/ \E m \in JMb(s) : JRead(s, m)
                    \/ HTimeout(s) \/ JTimeout(s) \/ JType(s) \/ HReoffer(s)
  \/ Attack

\* Fairness: both devices read what reaches them, the person types the code, time passes (timers). The attacker
\* and a new offer have none.
Fairness ==
  \A s \in Ses : /\ WF_vars(\E m \in mb[HCode(s)] : HRead(s, m))
                 /\ WF_vars(\E m \in JMb(s) : JRead(s, m))
                 /\ WF_vars(JType(s)) /\ WF_vars(HTimeout(s)) /\ WF_vars(JTimeout(s))

Spec == Init /\ [][Next]_vars /\ Fairness

--------------------------------------------------------------------------------
(* Properties.                                                                 *)

TypeOK ==
  /\ hs \in [Ses -> HAct \cup {"recv", "err"}]
  /\ js \in [Ses -> JAct \cup {"idle", "done", "err"}]
  /\ ho \in [Ses -> Offs]
  /\ jtk \in [Ses -> {0} \cup Ses]
  /\ adv \in 0..MaxAdv

\* C1 (§8.4.2 Sealed and T, §8.4.6 confidentiality): a ticket is held only by a joiner whose key the host sealed it
\* to; the attacker never learns one, even when it later reads every inner plaintext (record now, decrypt later).
TicketOnlyToKeyHolder ==
  /\ \A t \in Ses : ~AttKnows(t)
  /\ \A s \in Ses : jtk[s] # 0 => <<jtk[s], JPk(s)>> \in sealedFor
\* C2 (§8.4.3, §8.4.4): no ticket after an Abort: the host seals nothing once it aborted, the joiner yields none once
\* it sent or read an Abort.
NoTicketAfterAbort == ~lateTk
\* C3 (§8.4.2 V, §8.4.7): a client whose version is not 2 (v1, a plain magic-wormhole client, another version that
\* sends a Key) never gets the ticket.
NoTicketToOtherVersion == \A s \in Ses : jkind[s] # "v2" => jtk[s] = 0
\* C4 (§8.4.1): one ticket at most leaves the host per code, sealed or not.
OneTicketPerCode == \A c \in CodeSet : Cardinality({e \in emitted : e[1] = c}) <= 1
\* C5 (§8.4.1, §8.4.5): a code serves one exchange: one SPAKE2 run of a host per code, so one guess per code.
OneExchangePerCode == \A c \in CodeSet : Cardinality({k \in keyed : k[3] = c}) <= 1
\* C6 (§8.4.4, audit b): an honest device sends one body per phase (a second one is malformed at the reader).
OneBodyPerPhase == \A a, b \in sent : (a[1] = b[1] /\ a[2].from = b[2].from /\ a[2].ph = b[2].ph) => a = b
\* C7 (§8.4.2 T, audit c psk, §8.4.6 « Liaison »): a Sealed a host made is opened only in that host's exchange, even
\* by an attacker who writes under K: the joiner never holds another exchange's ticket without the attacker having
\* opened it itself.
OpenedOwnHost == \A s \in Ses : \A x \in jfrom[s] : x.hs # 0 => (x.hs = s /\ x.code = jcode[s])

\* L1 (§8.4.3 timers): every exchange ends, on both sides, whatever the attacker does.
ExchangeEnds == \A s \in Ses : <>[](hs[s] \notin HAct /\ js[s] \notin JAct)
\* L2 (§8.4.3): with no attacker, delivery in any order and fair, the joiner gets the ticket and the host « reçu ».
HonestSucceeds == <>(\A s \in Ses : hs[s] = "recv" /\ js[s] = "done" /\ jtk[s] = s)
================================================================================
