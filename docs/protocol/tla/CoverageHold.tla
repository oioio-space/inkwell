---------------------------- MODULE CoverageHold ----------------------------
(* Block NI2a (README.md, CoverageHold; plan docs/plans/2026-12-08-ni2a-     *)
(* attest-repair.md): a change that no attestation covers yet waits in the  *)
(* hold, the receiver pulls the missing attestations with ATTEST_WANT, and  *)
(* the wait ends in a refusal at 30 s (spec §9.4 step 3, §6.2              *)
(* « Réconciliation », rule H of §5.5; inventaire N-14).                    *)
(*                                                                         *)
(* Defect it closes (netsim NI-2, main run 47957365779): the receiver B     *)
(* strips for good every change no attestation covers (coverage.ts filter); *)
(* attestations are pushed once with no delivery feedback, and the Go side  *)
(* can lose one silently (inbound deliver while the session restarts, held  *)
(* attestations cleared on PeerDown, onAttest while the peer is not up,     *)
(* Verify before the list holds the signer). Automerge's sync state never   *)
(* resends a change it has sent (sync.rs: changes are filtered by           *)
(* sent_hashes, cleared only by a reset), so the stripped change is lost.   *)
(*                                                                         *)
(* Sibling of AdmissionHold.tla, not an extension: that model's runs, state *)
(* counts and cached verdicts stay unchanged; the scope loading, the       *)
(* readiness and the indicator are its subject, not this one's.             *)
(*                                                                         *)
(* Actors: A, an honest writer that sends B its own changes and relays one  *)
(* change of a second writer W with W's attestation (spec §6.2 « Avant les  *)
(* données »); Z, a Byzantine member that sends phantom changes (heads no   *)
(* writer ever attests) and floods B with ATTEST_WANT; B, the receiver.     *)
(* Coverage (§9.4.3): a change is covered when a non-revoked signer         *)
(* attested it or a descendant; each signer's changes form a chain, and the *)
(* chains of A and W are concurrent (the worst case: an attestation of A    *)
(* never covers W's change). Time is abstract (Lamport, « Real Time is      *)
(* Really Simple », lower- and upper-bound timers): TickB is one 15 s       *)
(* period of B (a held message ages one step, wants are due again, B's caps *)
(* refill; age 2 = 30 s = expiry), TickA one period of A (its serving cap   *)
(* refills); equal periods, arbitrary offset, so the two ticks alternate.   *)
(* An honest round trip fits in a period: TickB waits until the honest      *)
(* streams are empty and every sendable want is sent (frames are lost by    *)
(* Lose, never late). Rule H (NI2a): an expiry makes one history-request due *)
(* to the peer that delivered the message, at most one per (peer, document)  *)
(* per 60 s; it resets that peer's sync state to B's heads, so the change    *)
(* and its attestations are sent again (§9.6).                              *)
EXTENDS Naturals, FiniteSets, Sequences

CONSTANTS A, B, Z, W,    \* honest sender, receiver, Byzantine peer, a second writer A relays
          Docs,          \* document ids
          MaxEdits,      \* A's own changes per document
          MaxRelay,      \* W's changes A relays (one per document, with W's attestation)
          MaxLoss,       \* attestation or want frames lost on the Go side per run
          MaxPhantom,    \* phantom changes Z sends per run
          MaxByzWant,    \* ATTEST_WANT frames Z floods B with per run
          MaxRevoke,     \* revocations per run
          QMax,          \* frames in flight per stream
          HoldPerDoc,    \* held messages per (peer, document): §9.4, AH-3, 4
          WantCap,       \* wants B sends per peer per period: §6.2, 64 per 15 s
          ServeCap       \* wants a node serves per peer per period: §6.2

Peers   == {A, Z}                     \* the peers that deliver to B
Authors == {A, W, Z}                  \* the possible signers of a change (Z never attests)
KMax    == MaxEdits + 1
Expiry  == 2                          \* 30 s, in 15 s periods
Kinds   == {"att", "sync", "want", "hreq", "page"}
HreqPeriods == 4                      \* rule H: one history-request per (peer, document) per 60 s
\* One record for every frame: an attestation set a (pairs <<signer, head>>), a sync's changes chg and sequence s.
Msgs    == [t : Kinds, d : Docs, chg : SUBSET (Authors \X (1..KMax)), s : 0..20,
            a : SUBSET (Authors \X (0..KMax))]
AttMsg(d, a) == [t |-> "att", d |-> d, chg |-> {}, s |-> 0, a |-> a]
WantMsg(d)   == [t |-> "want", d |-> d, chg |-> {}, s |-> 0, a |-> {}]
SyncMsg(d, c, s) == [t |-> "sync", d |-> d, chg |-> c, s |-> s, a |-> {}]
\* §9.6: history-request {documentId, have}; have (B's heads) is carried in chg.
HreqMsg(d, have) == [t |-> "hreq", d |-> d, chg |-> have, s |-> 0, a |-> {}]
Max2(x, y) == IF x >= y THEN x ELSE y
Remove(q, i) == SubSeq(q, 1, i - 1) \o SubSeq(q, i + 1, Len(q))

VARIABLES docA,     \* docA[d] : changes A holds
          sentA,    \* sentA[d] : changes A's sync state already sent B (sent_hashes)
          attSent,  \* attSent[d][s] : head of signer s whose attestation A already pushed to B
          nseq,     \* nseq[d] : sync messages A sent B for d (ghost: message order)
          servedA,  \* wants A served from B in A's period
          AB, BA, ZB,   \* streams A->B, B->A, Z->B (ordered)
          docB,     \* docB[d] : changes delivered to B's Repo
          cov,      \* cov[d][s] : highest head of s attested at B (B's coverage store)
          revoked,  \* signers revoked at B
          held,     \* held[p][d] : B's hold for (p, d), oldest first: [chg, s, age, w]
          wantDue,  \* wantDue[p][d] : a want to p for d is due
          wantN,    \* wantN[p] : wants B sent p in B's period
          servedB,  \* wants B served from Z in B's period
          lastDel,  \* lastDel[p][d] : highest sequence of p's messages for d delivered (ghost, AH-4)
          tickNext, \* whose period ends next: "A" or "B"
          hreqDue,  \* hreqDue[p][d] : rule H's noted refusal for (p, d), after an expiry; cleared by p's answer
          hreqWait, \* hreqWait[p][d] : B periods before the next history-request to p for d may go
          hreqRecent, \* hreqRecent[p][d] : history-requests sent in the current 60 s window (ghost)
          hreqSent, \* ghost: a history-request was sent (witness)
          ignoredA, \* ghost: A ignored a want of B, an honest requester within its cap
          honestExp, \* ghost: a message of A expired in B's hold
          losses, relays, phantoms, byzWants, revokes,   \* bounded, unfair events
          expired, repaired, revRefused, ovf             \* ghosts (witnesses)

aVars    == <<docA, sentA, attSent, nseq, servedA>>
hVars    == <<hreqDue, hreqWait, hreqRecent, hreqSent, ignoredA, honestExp>>   \* rule H and timeliness ghosts
chans    == <<AB, BA, ZB>>
counters == <<losses, relays, phantoms, byzWants, revokes>>
vars == <<docA, sentA, attSent, nseq, servedA, AB, BA, ZB, docB, cov, revoked, held, wantDue,
          wantN, servedB, lastDel, tickNext, hreqDue, hreqWait, hreqRecent, hreqSent, ignoredA,
          honestExp, losses, relays, phantoms, byzWants, revokes,
          expired, repaired, revRefused, ovf>>

Entry == [chg : SUBSET (Authors \X (1..KMax)), s : 0..20, age : 0..Expiry, w : 0..3]

TypeOK ==
  /\ docA \in [Docs -> SUBSET (Authors \X (1..KMax))]
  /\ sentA \in [Docs -> SUBSET (Authors \X (1..KMax))]
  /\ attSent \in [Docs -> [Authors -> 0..KMax]]
  /\ nseq \in [Docs -> 0..20]
  /\ servedA \in Nat /\ servedB \in Nat
  /\ \A q \in {AB, BA, ZB} : q \in Seq(Msgs) /\ Len(q) <= QMax
  /\ docB \in [Docs -> SUBSET (Authors \X (1..KMax))]
  /\ cov \in [Docs -> [Authors -> 0..KMax]]
  /\ revoked \subseteq Authors
  /\ held \in [Peers -> [Docs -> Seq(Entry)]]
  /\ wantDue \in [Peers -> [Docs -> BOOLEAN]]
  /\ wantN \in [Peers -> Nat]
  /\ lastDel \in [Peers -> [Docs -> 0..20]]
  /\ tickNext \in {"A", "B"}
  /\ hreqDue \in [Peers -> [Docs -> BOOLEAN]]
  /\ hreqWait \in [Peers -> [Docs -> 0..HreqPeriods]]
  /\ hreqRecent \in [Peers -> [Docs -> 0..2]]
  /\ hreqSent \in BOOLEAN /\ ignoredA \in BOOLEAN /\ honestExp \in BOOLEAN
  /\ losses \in 0..MaxLoss /\ relays \in 0..MaxRelay /\ phantoms \in 0..MaxPhantom
  /\ byzWants \in 0..MaxByzWant /\ revokes \in 0..MaxRevoke
  /\ {expired, repaired, revRefused, ovf} \subseteq BOOLEAN

Init ==
  /\ docA = [d \in Docs |-> {}]
  /\ sentA = [d \in Docs |-> {}]
  /\ attSent = [d \in Docs |-> [s \in Authors |-> 0]]
  /\ nseq = [d \in Docs |-> 0]
  /\ servedA = 0 /\ servedB = 0
  /\ AB = <<>> /\ BA = <<>> /\ ZB = <<>>
  /\ docB = [d \in Docs |-> {}]
  /\ cov = [d \in Docs |-> [s \in Authors |-> 0]]
  /\ revoked = {}
  /\ held = [p \in Peers |-> [d \in Docs |-> <<>>]]
  /\ wantDue = [p \in Peers |-> [d \in Docs |-> FALSE]]
  /\ wantN = [p \in Peers |-> 0]
  /\ lastDel = [p \in Peers |-> [d \in Docs |-> 0]]
  /\ tickNext \in {"A", "B"}
  /\ hreqDue = [p \in Peers |-> [d \in Docs |-> FALSE]]
  /\ hreqWait = [p \in Peers |-> [d \in Docs |-> 0]]
  /\ hreqRecent = [p \in Peers |-> [d \in Docs |-> 0]]
  /\ hreqSent = FALSE /\ ignoredA = FALSE /\ honestExp = FALSE
  /\ losses = 0 /\ relays = 0 /\ phantoms = 0 /\ byzWants = 0 /\ revokes = 0
  /\ expired = FALSE /\ repaired = FALSE /\ revRefused = FALSE /\ ovf = FALSE

------------------------------------------------------------------------------
\* Rule names the mutants override (README.md, CoverageHold mutants).

\* §9.4.3: an uncovered change waits (today's code strips it at once).
Holds == TRUE
\* §6.2: the receiver pulls what it waits for with ATTEST_WANT.
WantOn == TRUE
\* §6.2: sending capped per peer and period; serving capped per peer and period.
WantOK(n)  == n < WantCap
ServeOK(n) == n < ServeCap
\* §9.4.3: a held message is released only once every change it brings is covered.
AllCovered(chg, cv, rv) == \A c \in chg : c[1] \notin rv /\ cv[c[1]] >= c[2]
Releasable(e, cv, rv) == AllCovered(e.chg, cv, rv)
\* §9.4.3: 30 s, then refusal (rule H).
Expired(e) == e.age >= Expiry
\* AH-4: a frame for a pair that still has a held message queues behind it.
QueueBehind(p, d) == held[p][d] # <<>>
\* AH-3: at most HoldPerDoc held messages per (peer, document).
Fits(p, d) == Len(held[p][d]) < HoldPerDoc
\* §6.2 (« Réconciliation »): each attestation received re-judges the document's hold at once.
RejudgeOnAttest == TRUE
\* Plan, cross-family review point 1: a revocation refuses at once what only that signer covered.
RevokeRefuses == TRUE
\* Rule H (NI2a): an expiry for « uncovered » makes a history-request due to the peer that delivered it.
HistoryOnExpiry == TRUE
\* Rule H, §16.1: at most one history-request per (peer, document) per 60 s.
HreqOK(p, d) == hreqWait[p][d] = 0
\* §9.4 « Droit rendu » (FM1b-4m1): a revoked writer may get its right back; only CoverageHoldRegain turns it on, so
\* the other configurations keep their state space. Until then B drops the attestations of a revoked signer.
Regains == FALSE
RegainsOn == TRUE
\* §9.4 « Droit rendu »: B restarts its session, so A sends again what B refused, and its attestations.
RestartsOnRegain == TRUE

CovPart(chg, cv, rv) == {c \in chg : c[1] \notin rv /\ cv[c[1]] >= c[2]}

------------------------------------------------------------------------------
\* The judgement of the hold: in each (peer, document) queue, release the
\* longest prefix of releasable messages, in order (AH-4), with coverage cv and
\* revoked set rv; h is the hold before release, due the wants still due.
RECURSIVE Lead(_, _, _)
Lead(q, cv, rv) == IF q = <<>> THEN 0
                   ELSE IF Releasable(Head(q), cv, rv) THEN 1 + Lead(Tail(q), cv, rv) ELSE 0

Settle(h, cv, rv, due) ==
  LET n    == [p \in Peers |-> [d \in Docs |-> Lead(h[p][d], cv[d], rv)]]
      rest == [p \in Peers |-> [d \in Docs |-> SubSeq(h[p][d], n[p][d] + 1, Len(h[p][d]))]]
  IN /\ held' = rest
     /\ docB' = [d \in Docs |-> docB[d] \cup
                   UNION {UNION {h[p][d][i].chg : i \in 1..n[p][d]} : p \in Peers}]
     /\ lastDel' = [p \in Peers |-> [d \in Docs |->
                     IF n[p][d] > 0 THEN Max2(lastDel[p][d], h[p][d][n[p][d]].s) ELSE lastDel[p][d]]]
     /\ wantDue' = [p \in Peers |-> [d \in Docs |-> due[p][d] /\ rest[p][d] # <<>>]]
     /\ repaired' = (repaired \/ \E p \in Peers, d \in Docs : \E i \in 1..n[p][d] : h[p][d][i].w > 0)

------------------------------------------------------------------------------
\* A, the honest writer.

Own(d) == {c \in docA[d] : c[1] = A}
\* The head of signer s in A's copy of d that A can attest or relay (0: none).
MyAtt(s, d) == CASE s = A -> Cardinality(Own(d))
                 [] s = W -> IF <<W, 1>> \in docA[d] THEN 1 ELSE 0
                 [] OTHER -> 0

EditA(d) ==
  /\ Cardinality(Own(d)) < MaxEdits
  /\ docA' = [docA EXCEPT ![d] = @ \cup {<<A, Cardinality(Own(d)) + 1>>}]
  /\ UNCHANGED <<hVars, sentA, attSent, nseq, servedA, chans, docB, cov, revoked, held, wantDue, wantN,
                 servedB, lastDel, tickNext, counters, expired, repaired, revRefused, ovf>>

\* A receives W's change (and W's attestation of it) from elsewhere, to relay.
Learn(d) ==
  /\ relays < MaxRelay /\ <<W, 1>> \notin docA[d]
  /\ docA' = [docA EXCEPT ![d] = @ \cup {<<W, 1>>}]
  /\ relays' = relays + 1
  /\ UNCHANGED <<hVars, sentA, attSent, nseq, servedA, chans, docB, cov, revoked, held, wantDue, wantN,
                 servedB, lastDel, tickNext, losses, phantoms, byzWants, revokes,
                 expired, repaired, revRefused, ovf>>

\* §6.2 « Avant les données »: the attestations of the heads A sends, and of the
\* heads it relays, not yet pushed to B, precede the sync message on the stream.
\* The sync carries every change not in sent_hashes; it never carries one again.
SendA(d) ==
  LET new  == docA[d] \ sentA[d]
      atts == {<<s, MyAtt(s, d)>> : s \in {x \in {A, W} : MyAtt(x, d) > attSent[d][x]}}
  IN
  /\ new # {}
  /\ Len(AB) + 2 <= QMax
  /\ AB' = IF atts = {} THEN Append(AB, SyncMsg(d, new, nseq[d] + 1))
           ELSE Append(Append(AB, AttMsg(d, atts)), SyncMsg(d, new, nseq[d] + 1))
  /\ sentA' = [sentA EXCEPT ![d] = docA[d]]
  /\ attSent' = [attSent EXCEPT ![d] = [s \in Authors |-> Max2(attSent[d][s], MyAtt(s, d))]]
  /\ nseq' = [nseq EXCEPT ![d] = @ + 1]
  /\ UNCHANGED <<hVars, docA, servedA, BA, ZB, docB, cov, revoked, held, wantDue, wantN, servedB,
                 lastDel, tickNext, counters, expired, repaired, revRefused, ovf>>

\* §6.2: A answers B's ATTEST_WANT(d) with every attestation it keeps for d, within
\* its serving cap; beyond it, the want is ignored. §9.6 and rule H (NI2a): A answers a
\* history-request at once with what B lacks (every change outside B's heads), preceded
\* by the attestations that cover it; the answer comes even when it carries no change
\* (the terminal page). Its sync state for d starts again from B's heads.
ReceiveA ==
  LET m    == Head(BA)
      atts == {<<s, MyAtt(s, m.d)>> : s \in {x \in {A, W} : MyAtt(x, m.d) > 0}}
  IN
  /\ BA # <<>>
  /\ Len(AB) < QMax
  /\ BA' = Tail(BA)
  /\ IF m.t = "hreq"
       THEN /\ Len(AB) + 2 <= QMax
            /\ AB' = LET pg == [t |-> "page", d |-> m.d, chg |-> docA[m.d] \ m.chg, s |-> nseq[m.d] + 1, a |-> {}]
                    IN IF atts = {} THEN Append(AB, pg) ELSE Append(Append(AB, AttMsg(m.d, atts)), pg)
            /\ sentA' = [sentA EXCEPT ![m.d] = docA[m.d]]
            /\ attSent' = [attSent EXCEPT ![m.d] = [s \in Authors |-> MyAtt(s, m.d)]]
            /\ nseq' = [nseq EXCEPT ![m.d] = @ + 1]
            /\ UNCHANGED <<servedA, ignoredA>>
       ELSE /\ UNCHANGED <<sentA, attSent, nseq>>
            /\ IF ServeOK(servedA)
                 THEN /\ servedA' = servedA + 1
                      /\ AB' = IF atts = {} THEN AB ELSE Append(AB, AttMsg(m.d, atts))
                      /\ UNCHANGED ignoredA
                 ELSE /\ ignoredA' = TRUE
                      /\ UNCHANGED <<servedA, AB>>
  /\ UNCHANGED <<hreqDue, hreqWait, hreqRecent, hreqSent, honestExp, docA, ZB, docB, cov, revoked, held,
                 wantDue, wantN, servedB, lastDel, tickNext, counters, expired, repaired, revRefused, ovf>>

------------------------------------------------------------------------------
\* Z, the Byzantine member: phantom heads (changes no writer attests) and a want flood.

Phantom(d) ==
  /\ phantoms < MaxPhantom /\ Len(ZB) < QMax
  /\ ZB' = Append(ZB, SyncMsg(d, {<<Z, phantoms + 1>>}, phantoms + 1))
  /\ phantoms' = phantoms + 1
  /\ UNCHANGED <<hVars, aVars, AB, BA, docB, cov, revoked, held, wantDue, wantN, servedB, lastDel,
                 tickNext, losses, relays, byzWants, revokes, expired, repaired, revRefused, ovf>>

ByzWant(d) ==
  /\ byzWants < MaxByzWant /\ Len(ZB) < QMax
  /\ ZB' = Append(ZB, WantMsg(d))
  /\ byzWants' = byzWants + 1
  /\ UNCHANGED <<hVars, aVars, AB, BA, docB, cov, revoked, held, wantDue, wantN, servedB, lastDel,
                 tickNext, losses, relays, phantoms, revokes, expired, repaired, revRefused, ovf>>

------------------------------------------------------------------------------
\* B, the receiver.

\* AH-3 overflow: the pair's queues are emptied and the peer reset (the doubling
\* cooldown abstracted to an immediate re-arrival): A's sync state starts over and
\* resends every change; the Go side does not push the attestations again.
Overflow(p) ==
  /\ held' = [held EXCEPT ![p] = [d \in Docs |-> <<>>]]
  /\ wantDue' = [wantDue EXCEPT ![p] = [d \in Docs |-> FALSE]]
  /\ sentA' = IF p = A THEN [d \in Docs |-> {}] ELSE sentA
  /\ ovf' = TRUE
  /\ UNCHANGED <<docB, lastDel, repaired>>

\* §9.4.3: an uncovered message waits; a want is due when the pair starts waiting.
Hold(p, d, c, s) ==
  IF Fits(p, d)
    THEN /\ held' = [held EXCEPT ![p][d] = Append(@, [chg |-> c, s |-> s, age |-> 0, w |-> 0])]
         /\ wantDue' = [wantDue EXCEPT ![p][d] = IF held[p][d] = <<>> THEN TRUE ELSE @]
         /\ UNCHANGED <<sentA, ovf, docB, lastDel, repaired>>
    ELSE Overflow(p)

\* A sync message from p for d. The changes of a revoked signer are refused at once
\* (they can never be covered); then AH-4, coverage, the hold.
Admit(p, m) ==
  LET c == {x \in m.chg : x[1] \notin revoked} IN
  IF c = {} THEN UNCHANGED <<sentA, held, wantDue, ovf, docB, lastDel, repaired>>
  ELSE IF QueueBehind(p, m.d) THEN Hold(p, m.d, c, m.s)
  ELSE IF AllCovered(c, cov[m.d], revoked) THEN
    /\ docB' = [docB EXCEPT ![m.d] = @ \cup c]
    /\ lastDel' = [lastDel EXCEPT ![p][m.d] = Max2(@, m.s)]
    /\ UNCHANGED <<sentA, held, wantDue, ovf, repaired>>
  ELSE IF Holds THEN Hold(p, m.d, c, m.s)
  ELSE \* today's strip path (coverage.ts filter): covered changes delivered, the rest refused for good.
    /\ docB' = [docB EXCEPT ![m.d] = @ \cup CovPart(c, cov[m.d], revoked)]
    /\ lastDel' = [lastDel EXCEPT ![p][m.d] = Max2(@, m.s)]
    /\ UNCHANGED <<sentA, held, wantDue, ovf, repaired>>

AttK(a, s) == LET ks == {x[2] : x \in {y \in a : y[1] = s}} IN
              IF ks = {} THEN 0 ELSE CHOOSE k \in ks : \A j \in ks : j <= k

ReceiveB(p) ==
  LET q == IF p = A THEN AB ELSE ZB
      m == Head(q)
  IN
  /\ q # <<>>
  /\ AB' = IF p = A THEN Tail(AB) ELSE AB
  /\ ZB' = IF p = Z THEN Tail(ZB) ELSE ZB
  /\ CASE m.t = "att" ->
            \* §6.2 « Garde »: kept, then the document's hold is re-judged in the same step.
            LET cv == [cov EXCEPT ![m.d] = [s \in Authors |->
                         IF Regains /\ s \in revoked THEN cov[m.d][s] ELSE Max2(cov[m.d][s], AttK(m.a, s))]] IN
            /\ cov' = cv
            /\ IF RejudgeOnAttest THEN Settle(held, cv, revoked, wantDue)
               ELSE UNCHANGED <<held, docB, lastDel, wantDue, repaired>>
            /\ UNCHANGED <<sentA, servedB, ovf>>
       [] m.t = "want" ->
            \* §6.2: B serves Z's want within the cap (the answer goes to Z, outside the model).
            /\ servedB' = IF ServeOK(servedB) THEN servedB + 1 ELSE servedB
            /\ UNCHANGED <<sentA, cov, held, docB, lastDel, wantDue, repaired, ovf>>
       [] OTHER ->
            \* a sync message, or a history page (§9.6: the same chain §9.4), which answers rule H.
            /\ Admit(p, m)
            /\ UNCHANGED <<cov, servedB>>
  /\ hreqDue' = IF m.t = "page" THEN [hreqDue EXCEPT ![p][m.d] = FALSE] ELSE hreqDue
  /\ UNCHANGED <<hreqWait, hreqRecent, hreqSent, ignoredA, honestExp, docA, attSent, nseq, servedA, BA, revoked,
                 wantN, tickNext, counters, expired, revRefused>>

\* §6.2: ATTEST_WANT(d) to the peer that delivered the held message, within B's cap.
CanWant(p, d) ==
  /\ WantOn
  /\ wantDue[p][d] /\ held[p][d] # <<>>
  /\ WantOK(wantN[p])
  /\ p = A => Len(BA) < QMax

SendWant(p, d) ==
  LET q == held[p][d] IN
  /\ CanWant(p, d)
  /\ wantN' = [wantN EXCEPT ![p] = @ + 1]
  /\ wantDue' = [wantDue EXCEPT ![p][d] = FALSE]
  /\ held' = [held EXCEPT ![p][d] = [i \in 1..Len(q) |->
                [q[i] EXCEPT !.w = IF q[i].w < 3 THEN q[i].w + 1 ELSE 3]]]
  /\ BA' = IF p = A THEN Append(BA, WantMsg(d)) ELSE BA   \* Z never answers: its want leaves the model
  /\ UNCHANGED <<hVars, aVars, AB, ZB, docB, cov, revoked, servedB, lastDel, tickNext, counters,
                 expired, repaired, revRefused, ovf>>

\* Rule H (NI2a): after an expiry for « uncovered », the refusal is noted and a
\* history-request with B's heads goes to the peer that delivered the message, at
\* most one per (peer, document) per 60 s (§16.1, « refus notés »), again every 60 s
\* until that peer answers (a request can be lost too).
CanHreq(p, d) ==
  /\ hreqDue[p][d]
  /\ HreqOK(p, d)
  /\ p = A => Len(BA) < QMax

SendHreq(p, d) ==
  /\ CanHreq(p, d)
  /\ BA' = IF p = A THEN Append(BA, HreqMsg(d, docB[d])) ELSE BA   \* Z never answers
  /\ hreqWait' = [hreqWait EXCEPT ![p][d] = HreqPeriods]
  /\ hreqRecent' = [hreqRecent EXCEPT ![p][d] = IF hreqWait[p][d] = 0 THEN 1 ELSE 2]
  /\ hreqSent' = TRUE
  /\ UNCHANGED <<hreqDue, ignoredA, honestExp, aVars, AB, ZB, docB, cov, revoked, held, wantDue, wantN, servedB,
                 lastDel, tickNext, counters, expired, repaired, revRefused, ovf>>

\* The end of B's 15 s period: each held message ages; at 30 s it is refused
\* (rule H), its covered changes delivered and the rest stripped (today's path);
\* the hold is re-judged; a want is due again for every pair still waiting; B's
\* caps refill. Upper bound on an honest round trip: the honest streams are empty
\* and every sendable want has gone.
TickB ==
  /\ tickNext = "B"
  /\ AB = <<>> /\ BA = <<>>
  /\ \A d \in Docs : ~CanWant(A, d) /\ ~CanHreq(A, d)
  /\ LET aged == [p \in Peers |-> [d \in Docs |-> [i \in 1..Len(held[p][d]) |->
                    [held[p][d][i] EXCEPT !.age = IF @ < Expiry THEN @ + 1 ELSE Expiry]]]]
         kept == [p \in Peers |-> [d \in Docs |-> SelectSeq(aged[p][d], LAMBDA e : ~Expired(e))]]
         gone == [p \in Peers |-> [d \in Docs |-> SelectSeq(aged[p][d], Expired)]]
         strip == [d \in Docs |-> UNION {UNION {CovPart(gone[p][d][i].chg, cov[d], revoked) :
                                                i \in 1..Len(gone[p][d])} : p \in Peers}]
         n    == [p \in Peers |-> [d \in Docs |-> Lead(kept[p][d], cov[d], revoked)]]
         rest == [p \in Peers |-> [d \in Docs |-> SubSeq(kept[p][d], n[p][d] + 1, Len(kept[p][d]))]]
     IN
     /\ expired' = (expired \/ \E p \in Peers, d \in Docs : gone[p][d] # <<>>)
     /\ honestExp' = (honestExp \/ \E d \in Docs : gone[A][d] # <<>>)
     /\ hreqDue' = [p \in Peers |-> [d \in Docs |->
                     hreqDue[p][d] \/ (HistoryOnExpiry /\ gone[p][d] # <<>>)]]
     /\ held' = rest
     /\ docB' = [d \in Docs |-> docB[d] \cup strip[d] \cup
                   UNION {UNION {kept[p][d][i].chg : i \in 1..n[p][d]} : p \in Peers}]
     /\ lastDel' = [p \in Peers |-> [d \in Docs |->
                     IF n[p][d] > 0 THEN Max2(lastDel[p][d], kept[p][d][n[p][d]].s) ELSE lastDel[p][d]]]
     /\ wantDue' = [p \in Peers |-> [d \in Docs |-> rest[p][d] # <<>>]]
     /\ repaired' = (repaired \/ \E p \in Peers, d \in Docs : \E i \in 1..n[p][d] : kept[p][d][i].w > 0)
  /\ hreqWait' = [p \in Peers |-> [d \in Docs |-> IF hreqWait[p][d] > 0 THEN hreqWait[p][d] - 1 ELSE 0]]
  /\ wantN' = [p \in Peers |-> 0]
  /\ servedB' = 0
  /\ tickNext' = "A"
  /\ UNCHANGED <<hreqRecent, hreqSent, ignoredA, aVars, chans, cov, revoked, counters, revRefused, ovf>>

\* The end of A's 15 s period: its serving cap refills.
TickA ==
  /\ tickNext = "A"
  /\ servedA' = 0
  /\ tickNext' = "B"
  /\ UNCHANGED <<hVars, docA, sentA, attSent, nseq, chans, docB, cov, revoked, held, wantDue, wantN,
                 servedB, lastDel, counters, expired, repaired, revRefused, ovf>>

\* §6.2 (« Une révocation … rend caduques les attestations du signataire ») and the
\* plan's review point 1: B forgets s's attestations; in the same step every held
\* change only s could cover is refused, and the hold is re-judged.
Revoke(s) ==
  /\ revokes < MaxRevoke /\ s \notin revoked
  /\ revoked' = revoked \cup {s}
  /\ revokes' = revokes + 1
  /\ IF RevokeRefuses
       THEN LET h == [p \in Peers |-> [d \in Docs |->
                        SelectSeq([i \in 1..Len(held[p][d]) |->
                                     [held[p][d][i] EXCEPT !.chg = {c \in @ : c[1] # s}]],
                                  LAMBDA e : e.chg # {})]]
            IN /\ revRefused' = (revRefused \/ \E p \in Peers, d \in Docs :
                                   \E i \in 1..Len(held[p][d]) : \E c \in held[p][d][i].chg : c[1] = s)
               /\ Settle(h, cov, revoked \cup {s}, wantDue)
       ELSE UNCHANGED <<held, docB, lastDel, wantDue, repaired, revRefused>>
  /\ UNCHANGED <<hVars, aVars, chans, cov, wantN, servedB, tickNext, losses, relays, phantoms, byzWants,
                 expired, ovf>>

\* §9.4 « Droit rendu » (FM1b-4m1): s may write again. What B refused meanwhile is in A's sent_hashes: only a new
\* session sends it again. The code restarts only with a peer a message of whom it cut; here always (test FM1b4m1-N3).
Regain(s) ==
  /\ Regains /\ s \in revoked
  /\ revoked' = revoked \ {s}
  /\ IF RestartsOnRegain
       THEN /\ sentA' = [d \in Docs |-> {}]
            /\ attSent' = [d \in Docs |-> [x \in Authors |-> 0]]
       ELSE UNCHANGED <<sentA, attSent>>
  /\ UNCHANGED <<hVars, docA, nseq, servedA, chans, docB, cov, held, wantDue, wantN, servedB, lastDel, tickNext,
                 counters, expired, repaired, revRefused, ovf>>

\* The Go side loses an attestation or a want silently (the NI-2 paths), bounded.
Lose ==
  /\ losses < MaxLoss
  /\ losses' = losses + 1
  /\ \/ \E i \in 1..Len(AB) : AB[i].t = "att" /\ AB' = Remove(AB, i) /\ UNCHANGED BA
     \/ \E i \in 1..Len(BA) : BA' = Remove(BA, i) /\ UNCHANGED AB
  /\ UNCHANGED <<hVars, aVars, ZB, docB, cov, revoked, held, wantDue, wantN, servedB, lastDel, tickNext,
                 relays, phantoms, byzWants, revokes, expired, repaired, revRefused, ovf>>

Next ==
  \/ \E d \in Docs : EditA(d) \/ Learn(d) \/ SendA(d) \/ Phantom(d) \/ ByzWant(d)
  \/ \E p \in Peers, d \in Docs : SendWant(p, d) \/ SendHreq(p, d)
  \/ ReceiveA \/ \E p \in Peers : ReceiveB(p)
  \/ TickA \/ TickB
  \/ \E s \in Authors : Revoke(s) \/ Regain(s)
  \/ Lose

\* Edits, relays, losses, Z's frames and revocations are bounded and unfair: the
\* losses eventually stop. Sending, receiving, wanting, the history-request and time
\* are weakly fair; weak fairness is enough (and the honest assumption) because each
\* of these steps, once enabled, stays enabled until it is taken: only a loss could
\* disable a delivery, and finitely many losses disable it finitely often. Strong
\* fairness would be needed only for a fair-lossy link with unbounded losses.
Fair ==
  /\ \A d \in Docs : WF_vars(SendA(d))
  /\ \A p \in Peers, d \in Docs : WF_vars(SendWant(p, d)) /\ WF_vars(SendHreq(p, d))
  /\ WF_vars(ReceiveA) /\ \A p \in Peers : WF_vars(ReceiveB(p))
  /\ WF_vars(TickA) /\ WF_vars(TickB)

Spec == Init /\ [][Next]_vars /\ Fair

------------------------------------------------------------------------------
\* Properties.

\* §9.4.3: no change reaches B's Repo before an attestation covers it.
NoUncovered == \A d \in Docs : \A c \in docB[d] : cov[d][c[1]] >= c[2]

\* §9.4.3, AH-3: at most HoldPerDoc held messages per (peer, document) (the 8 MiB byte bound: AdmissionHold).
HoldBounded == \A p \in Peers, d \in Docs : Len(held[p][d]) <= HoldPerDoc

\* §6.2: B sends at most WantCap wants per peer per period.
WantCapped == \A p \in Peers : wantN[p] <= WantCap

\* §6.2: a node serves at most ServeCap wants per peer per period.
ServeCapped == servedA <= ServeCap /\ servedB <= ServeCap

\* §6.2, §9.4.3, rule H: a held message is wanted at the hold and once 15 s later,
\* never more (no endless want loop, whatever the peer answers).
NoWantLoop == \A p \in Peers, d \in Docs : \A i \in 1..Len(held[p][d]) : held[p][d][i].w <= 2

\* Plan, review point 1 (§6.2, revocation): no held change waits on a revoked signer.
RevokedNotHeld == \A p \in Peers, d \in Docs : \A i \in 1..Len(held[p][d]) :
                    \A c \in held[p][d][i].chg : c[1] \notin revoked

\* Rule H, §16.1: at most one history-request per (peer, document) per 60 s, so a
\* phantom head costs a bounded number of requests.
HistoryCapped == \A p \in Peers, d \in Docs : hreqRecent[p][d] <= 1

\* §6.2 (« une attestation perdue revient en au plus 15 s + un aller-retour »): a
\* want of an honest requester, within its own cap, is never ignored by the server.
HonestServed == ~ignoredA

\* §6.2 (« une attestation perdue revient en au plus 15 s + un aller-retour »): a
\* message of A reaches the expiry only after three losses (the pushed attestation and
\* the answers to both wants); fewer are repaired by the wants within the wait. Holds
\* while A's documents held at once stay within two periods of wants (2 × WantCap).
RepairedInTime == honestExp => losses >= 3

\* AH-4: no newer message of a (peer, document) pair is delivered while an older one is held.
PairOrder == \A p \in Peers, d \in Docs : \A i \in 1..Len(held[p][d]) : held[p][d][i].s > lastDel[p][d]

\* §6.2 « Réconciliation » (re-judged at each attestation): the oldest held message of
\* a pair is never one that could already be released.
JudgedAtOnce == \A p \in Peers, d \in Docs :
                  held[p][d] # <<>> => ~AllCovered(Head(held[p][d]).chg, cov[d], revoked)

\* §9.4.3, §6.2, rule H, N-14: with A honest and answering, not revoked, and finitely
\* many losses, B ends up holding every change A holds (a want repairs a loss within
\* the wait; past it, the history-request of rule H resends the change and its
\* attestations).
Converges == <>[]((revoked \cap {A, W}) # {} \/ \A d \in Docs : docA[d] \subseteq docB[d])

\* §9.4.3, rule H: every wait ends (a phantom head in a refusal at 30 s).
HoldEnds == \A p \in Peers, d \in Docs : [](held[p][d] # <<>> => <>(held[p][d] = <<>>))

------------------------------------------------------------------------------
\* Witnesses (anti-vacuity): invariants the sound model must violate.

\* An honest change waits in the hold.
NoHeld == \A d \in Docs : held[A][d] = <<>>
\* A want is sent.
NoWantSent == \A p \in Peers : wantN[p] = 0
\* A held message is released after its want was answered (the repair).
NoRepair == ~repaired
\* A held message expires (refusal at 30 s).
NoExpired == ~expired
\* A revocation refuses a held change at once.
NoRevokeRefused == ~revRefused
\* A due want waits for the cap.
NoCapDefer == ~\E p \in Peers, d \in Docs : wantDue[p][d] /\ held[p][d] # <<>> /\ wantN[p] >= WantCap
\* The hold bound is reached and the overflow path taken.
NoOverflow == ~ovf
\* An expiry sends a history-request (rule H).
NoHistoryRequest == ~hreqSent
==============================================================================
