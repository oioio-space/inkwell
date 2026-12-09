------------------------------ MODULE AskMutual ------------------------------
(***************************************************************************)
(* Block PQ1d2c6, spec §8.9.6 « Ask, dans les deux sens » (AV-1 to AV-4)  *)
(* and §8.9.3 step 8; plan docs/plans/2026-12-09-pq1d2c6-mutual-words.md. *)
(*                                                                         *)
(* The joiner of an Ask verifies the host before it sends anything: the   *)
(* person enters the four words the host's screen shows (AV-4), and the    *)
(* joiner writes its Ask (its name, its key) on a connection only if the   *)
(* words of that connection's identity and proven key (§8.8.3) are those   *)
(* entered (AV-1); a mismatch ends the Ask with nothing written; every     *)
(* attempt (IV-5) compares on its own connection; the kept list binds the  *)
(* host's identity to the key compared (§8.9.3 step 8). The host's person  *)
(* admits only a request whose words are those the joiner shows (§8.9.6).  *)
(*                                                                         *)
(* Devices: the host H (identity IH, key KH), the joiner J (IJ, KJ), a     *)
(* look-alike F on the LAN (its own IF, KF; it answers Hello with H's      *)
(* title and name), a quantum adversary Q that forges any Ed25519 identity *)
(* (it presents IH, or IJ to the host) but holds only its own ML-DSA key   *)
(* KQ. A connection is what the joiner sees (id, key) and, as ground truth *)
(* no device sees, its end (ep). Words are injective: a 44-bit collision   *)
(* is §8.9.6's residual, outside the model.                                *)
(*                                                                         *)
(* No gap between the comparison and the write (AV-1): a connection is a   *)
(* constant record, because neither part of it changes while it lives.     *)
(* Its identity is the Ed25519 key its TLS 1.3 handshake authenticated     *)
(* (TLS 1.3 has no renegotiation, RFC 8446 §4.1.2), and its proven key is  *)
(* set once, when its link proof ends (§8.8.3). The Ask is written on a    *)
(* stream of the connection compared. The only way the key written to can  *)
(* differ from the key compared is a write on another connection under the *)
(* same identity: WriteConn rules it out (mutant MA10), and the ghost ckey  *)
(* records the key compared on the current attempt.                        *)
(*                                                                         *)
(* Rule operators (overridden by mutants/AskMutualMutants.tla): Words,     *)
(* CheckOn, StopOnMismatch, RecheckOnRetry, WriteFirst, Step8On,           *)
(* HostCompares, WordsConn, KeyUsed, WriteConn.                            *)
(***************************************************************************)
EXTENDS Naturals

CONSTANTS
  Adv,      \* the adversaries present: a subset of {"F", "Q"}
  HByz,     \* TRUE: the host whose words matched may serve a list binding its identity to another key
  Typos,    \* TRUE: the person may mistype the host's words
  MaxTries, \* the joiner's attempts (IV-5)
  MaxLoss   \* losses of the joiner's connection after it sent its Ask

ASSUME Adv \subseteq {"F", "Q"} /\ HByz \in BOOLEAN /\ Typos \in BOOLEAN
ASSUME MaxTries \in Nat /\ MaxTries > 0 /\ MaxLoss \in Nat /\ MaxLoss < MaxTries

Keys == {"KH", "KF", "KQ", "KJ"}
CH == [id |-> "IH", key |-> "KH", ep |-> "H"]   \* the host
CF == [id |-> "IF", key |-> "KF", ep |-> "F"]   \* a look-alike: its own identity and key, the host's title
CQ == [id |-> "IH", key |-> "KQ", ep |-> "Q"]   \* the host's identity forged, under the adversary's own key
Avail == {CH} \cup (IF "F" \in Adv THEN {CF} ELSE {}) \cup (IF "Q" \in Adv THEN {CQ} ELSE {})
NoConn == [id |-> "none", key |-> "none", ep |-> "none"]
NoKept == [ep |-> "none", bound |-> "none"]
JReq == [id |-> "IJ", key |-> "KJ"]             \* the joiner's request as the host reads it (§8.9.2)
\* What an adversary may make the host read: its own identity and key, or J's identity forged under its key.
AdvReqs == (IF "F" \in Adv THEN {[id |-> "IF", key |-> "KF"]} ELSE {})
             \cup (IF "Q" \in Adv THEN {[id |-> "IJ", key |-> "KQ"]} ELSE {})

\* §8.9.6 « Mise en mots »: the four words of an identity and a key (injective here).
Words(id, key) == <<id, key>>
HostWords == Words("IH", "KH")     \* what the host's screen shows (AV-4)
Typo == <<"typo", "typo">>         \* four words that are not the host's: a slip of the person
NoWords == <<"none", "none">>      \* nothing entered yet
JoinerWords == Words("IJ", "KJ")   \* what the joiner's screen shows once it asked (§8.9.6)

\* Rule operators.
CheckOn == TRUE          \* AV-1: the joiner compares before writing its Ask
StopOnMismatch == TRUE   \* AV-1: a mismatch ends the Ask
RecheckOnRetry == TRUE   \* AV-1: each attempt compares on its own connection
WriteFirst == FALSE      \* AV-1: nothing is written before the comparison
Step8On == TRUE          \* §8.9.3 step 8
HostCompares == TRUE     \* §8.9.6: the host's person compares the joiner's words
WordsConn(c, h) == c     \* AV-1: the Ask's own connection, never the Hello's
Claimed(c) == "KH"       \* any key a message claims (an adversary claims the host's)
KeyUsed(c) == c.key      \* AV-1: the key proven on the connection, never a claimed one
WriteConn(c) == {c}      \* AV-1: the Ask is written on the connection compared, never another under its identity
WordsOf(c) == Words(c.id, KeyUsed(c))

VARIABLES
  entered,  \* the words the person entered, read from the host's screen (NoWords before)
  hc,       \* the connection the chosen row's Hello came over
  jst,      \* the joiner: idle, chosen, connected, sent, retry, stopped, kept
  jc,       \* the connection of the current attempt
  tries,    \* attempts made
  losses,   \* connections lost after the Ask
  asked,    \* ghost: the connections on which the joiner wrote its Ask
  ckey,     \* ghost: the key whose words the current attempt compared ("none": no comparison)
  hreq,     \* the requests the host read, under the key proven on their link (§8.9.2)
  hadmit,   \* the requests the host's Add admitted
  kept      \* the list the joiner kept: who served it, and the key it binds to the host's identity

vars == <<entered, hc, jst, jc, tries, losses, asked, ckey, hreq, hadmit, kept>>
Conns == {CH, CF, CQ}
Reqs == {JReq, [id |-> "IF", key |-> "KF"], [id |-> "IJ", key |-> "KQ"]}

TypeOK ==
  /\ entered \in {NoWords, Typo, HostWords}
  /\ hc \in Conns \cup {NoConn} /\ jc \in Conns \cup {NoConn}
  /\ jst \in {"idle", "chosen", "connected", "sent", "retry", "stopped", "kept"}
  /\ tries \in 0..MaxTries /\ losses \in 0..MaxLoss
  /\ asked \subseteq Conns /\ ckey \in Keys \cup {"none"} /\ hreq \subseteq Reqs /\ hadmit \subseteq Reqs
  /\ kept \in {NoKept} \cup [ep : {"H", "F", "Q"}, bound : Keys]

Init ==
  /\ entered = NoWords /\ hc = NoConn /\ jst = "idle" /\ jc = NoConn
  /\ tries = 0 /\ losses = 0 /\ asked = {} /\ ckey = "none" /\ hreq = {} /\ hadmit = {} /\ kept = NoKept

\* The person chooses a row: any device present may answer Hello with the host's title and name. She enters the
\* words the host's screen shows, or mistypes them.
Choose ==
  /\ jst = "idle"
  /\ \E h \in Avail, w \in (IF Typos THEN {HostWords, Typo} ELSE {HostWords}) :
       /\ hc' = h /\ entered' = w
  /\ jst' = "chosen"
  /\ UNCHANGED <<jc, tries, losses, asked, ckey, hreq, hadmit, kept>>

\* An attempt connects to the row's identity; whoever holds a connection under it may answer (Q, the host's).
Connect ==
  /\ jst \in {"chosen", "retry"} /\ tries < MaxTries
  /\ \E c \in Avail : c.id = hc.id /\ jc' = c
  /\ tries' = tries + 1 /\ jst' = "connected"
  /\ UNCHANGED <<entered, hc, losses, asked, ckey, hreq, hadmit, kept>>

\* AV-1: compare, on this connection, the words of its identity and proven key with those entered; write the Ask
\* only if they are the same, on that connection (WriteConn); a mismatch ends the Ask.
Check ==
  /\ jst = "connected"
  /\ LET compared == CheckOn /\ (RecheckOnRetry \/ tries = 1)
         match == ~compared \/ WordsOf(WordsConn(jc, hc)) = entered
         go == match \/ ~StopOnMismatch
         written == go \/ WriteFirst
     IN \E w \in WriteConn(jc) :
          /\ jc' = w
          /\ ckey' = IF compared THEN KeyUsed(WordsConn(jc, hc)) ELSE "none"
          /\ asked' = IF written THEN asked \cup {w} ELSE asked
          /\ hreq' = IF written /\ w.ep = "H" THEN hreq \cup {JReq} ELSE hreq
          /\ jst' = IF go THEN "sent" ELSE "stopped"
  /\ UNCHANGED <<entered, hc, tries, losses, hadmit, kept>>

\* An adversary makes the host read a request of its own, or J's identity forged under its key, at any time.
AdvAsk ==
  /\ \E r \in AdvReqs : r \notin hreq /\ hreq' = hreq \cup {r}
  /\ UNCHANGED <<entered, hc, jst, jc, tries, losses, asked, ckey, hadmit, kept>>

\* The host's person admits a request only on the words the joiner's screen shows (§8.9.6).
HostAdmit ==
  /\ \E r \in hreq :
       /\ r \notin hadmit
       /\ ~HostCompares \/ Words(r.id, r.key) = JoinerWords
       /\ hadmit' = hadmit \cup {r}
  /\ UNCHANGED <<entered, hc, jst, jc, tries, losses, asked, ckey, hreq, kept>>

\* The joiner reads a Welcome on its connection and keeps it if §8.9.3 passes; step 8, as the spec words it: the list
\* binds the host's identity to the key whose words the person verified (ckey; the key proven on this connection,
\* with WriteConn).
Receive(e, b) ==
  IF Step8On /\ b # ckey
    THEN jst' = "stopped" /\ kept' = kept
    ELSE jst' = "kept" /\ kept' = [ep |-> e, bound |-> b]

Welcome ==
  /\ jst = "sent"
  /\ \/ /\ jc.ep = "H" /\ JReq \in hadmit
        /\ \E b \in (IF HByz THEN Keys ELSE {"KH"}) : Receive("H", b)
     \/ /\ jc.ep \in {"F", "Q"}
        /\ \E b \in Keys : Receive(jc.ep, b)
  /\ UNCHANGED <<entered, hc, jc, tries, losses, asked, ckey, hreq, hadmit>>

\* A connection lost after the Ask: IV-5 tries again on a new connection.
Lose ==
  /\ jst = "sent" /\ losses < MaxLoss
  /\ losses' = losses + 1 /\ jst' = "retry"
  /\ UNCHANGED <<entered, hc, jc, tries, asked, ckey, hreq, hadmit, kept>>

\* An adversary that withholds its answer is cut by the delays (§8.9.5, IV-5); the Ask ends.
Cut ==
  /\ jst = "sent" /\ jc.ep # "H"
  /\ jst' = "stopped"
  /\ UNCHANGED <<entered, hc, jc, tries, losses, asked, ckey, hreq, hadmit, kept>>

GiveUp ==
  /\ jst = "retry" /\ tries = MaxTries
  /\ jst' = "stopped"
  /\ UNCHANGED <<entered, hc, jc, tries, losses, asked, ckey, hreq, hadmit, kept>>

Next == Choose \/ Connect \/ Check \/ AdvAsk \/ HostAdmit \/ Welcome \/ Lose \/ Cut \/ GiveUp

Spec ==
  /\ Init /\ [][Next]_vars
  /\ WF_vars(Choose) /\ WF_vars(Connect) /\ WF_vars(Check) /\ WF_vars(HostAdmit) /\ WF_vars(Welcome)
  /\ WF_vars(Cut) /\ WF_vars(GiveUp)

-----------------------------------------------------------------------------
\* Properties.

\* AV-1: the joiner's Ask (its name and key) is written only to the host whose words the person entered.
AskOnlyToHost == \A c \in asked : c.ep = "H"
\* AV-1: words that differ write nothing.
MismatchWritesNothing == entered # HostWords => asked = {}
\* The joiner keeps only the list of the host whose words it compared, entered right.
KeptFromHost == kept # NoKept => kept.ep = "H" /\ entered = HostWords
\* §8.9.3 step 8, as the spec states it: the kept list binds the host's identity to the key whose words the person
\* verified, i.e. the key compared on the attempt that admitted the joiner (ckey), whatever connection served it.
KeptBindsCompared == kept # NoKept => kept.bound = ckey
\* §8.9.6, the host's side: the host admits only the joiner, under its own key.
HostAdmitsJoinerOnly == hadmit \subseteq {JReq}
\* Both ways: a kept list means the host admitted the joiner on its words, and the joiner verified the host.
MutualAdmission == kept # NoKept => JReq \in hadmit /\ kept.ep = "H"

\* Every Ask ends: kept or stopped.
JoinEnds == <>(jst \in {"kept", "stopped"})
\* With no adversary, no typo and an honest host, the joiner joins.
HonestJoins == <>(jst = "kept")

=============================================================================
