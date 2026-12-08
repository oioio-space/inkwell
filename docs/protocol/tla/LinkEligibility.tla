--------------------------- MODULE LinkEligibility ---------------------------
(***************************************************************************)
(* Block PQ1d2c5 (plan docs/plans/2026-12-07-pq1d2c-switch.md, drafts     *)
(* docs/plans/drafts/pq1d2c5/spec.md; spec §8.8.3 rule 3, §8.9.2, and the *)
(* proposed §8.8.10): a connection carries a scoped stream only while the  *)
(* key proven on that very connection is the key now expected for the     *)
(* peer's identity.                                                        *)
(*                                                                         *)
(* One local node, one peer identity P, connection slots to P. Each slot   *)
(* is ended for real by the honest device H (key KH) or by the quantum     *)
(* adversary A (key KA), which forges P's Ed25519 identity on the          *)
(* connections it ends but signs ML-DSA only under KA (alloy/LinkProof.als *)
(* NoImpersonation: a proof a node accepts on a connection was made by     *)
(* that connection's real end, so its key is the real end's). Slot rs is a *)
(* connection to a configured relay server whose PeerID is P's: it needs   *)
(* no proof (§8.8.2), so nothing authenticates its end beyond P's Ed25519  *)
(* identity, which A forges: A ends it (the worst case, R-E6).            *)
(*                                                                         *)
(* The expectation for P is Req: the key the member list binds to P        *)
(* (`bound`, host side) and the key a ticket pins for P (`pin`, joiner     *)
(* side), both when both apply (§8.8.3 rule 3). It changes while           *)
(* connections live: an admission, a removal, a re-admission under         *)
(* another key, a pin set or dropped. A proof starts at connection time    *)
(* and reads the expectation then (`sp`, as Options.ExpectKey is read at   *)
(* the start of runProof); it may end after the expectation changed.       *)
(*                                                                         *)
(* Streams: "lobby" (a request to, or from, a stranger or a pinned host)   *)
(* and "project" (sync, bulk, fill: only to a member). The rule (R-E1 to   *)
(* R-E5 of the drafts' spec):                                              *)
(*   Gate      a stream opens, or an inbound one is served, only on a      *)
(*             proven connection whose own proven key matches the current  *)
(*             expectation; a project stream also needs P to be a member;  *)
(*   Reeval    an expectation change re-judges every proven connection at  *)
(*             once: kept if its key matches, else closed with its         *)
(*             streams; a removal closes them all (Node.Drop);             *)
(*   Retrigger every kept connection is owed an opening again (a peer      *)
(*             admitted while connected gets its session);                 *)
(*   Connect   every connection proves itself, whatever an earlier one of  *)
(*             the same identity proved;                                   *)
(*   NoProof   a connection that needs no proof (rs) is never proven, so   *)
(*             it carries no scoped stream (R-E6).                         *)
(*   Member    a project stream the far end opens while P is not a member  *)
(*             here is refused for membership on a connection whose key    *)
(*             passed (R-E1, last sentence; §8.7.3 step 2, §8.7.4): the    *)
(*             far end parks its opening and closes nothing (FarOpen; the  *)
(*             far end's reaction is FarRefusalCloses, FALSE).             *)
(*                                                                         *)
(* Requirement the safety properties rest on (R-E3): an expectation       *)
(* change and the re-judgement of P's connections are ONE step (one lock:  *)
(* Node.Expect, the proven keys, the gates). Mutant M9 splits them and     *)
(* fails DeliveredBound and StreamBound, though every gate reads the       *)
(* expectation of the moment.                                              *)
(*                                                                         *)
(* Rule operators, overridden by the mutants (mutants/LinkEligibility-     *)
(* Mutants): Gate, InGate, HeldGate, KeyOn, KeyOK, Keeps, ShutConn,        *)
(* Retrigger, SkipProof, AfterProof, Fresh, SplitRejudge, FarRefusalCloses.*)
(***************************************************************************)
EXTENDS Naturals, FiniteSets

CONSTANTS
  None, KH, KA,   \* model values: no key; H's ML-DSA-65 key; A's
  hd, hr, ar, rs, \* model values: H direct, H through a relay circuit, A through a relay circuit, a relay server's
  Slots,          \* the slots explored (a subset of {hd, hr, ar, rs})
  Bounds,         \* the values `bound` may take (None: P is not a member)
  Pins,           \* the values `pin` may take (None: no ticket pins P)
  MaxChanges,     \* bound on expectation changes (the expectation settles, for liveness)
  MaxLoss         \* bound on losses of H's connections (A's connections come and go at will)

ASSUME Slots \subseteq {hd, hr, ar, rs} /\ Bounds \subseteq {None, KH, KA} /\ Pins \subseteq {None, KH, KA}
ASSUME None \in Bounds /\ None \in Pins /\ MaxChanges \in Nat /\ MaxLoss \in Nat

Keys == {KH, KA}
Kinds == {"lobby", "project"}
Holder(s) == IF s \in {ar, rs} THEN "A" ELSE "H"
Relayed(s) == s \in {hr, ar}
RealKey(s) == IF Holder(s) = "H" THEN KH ELSE KA
HSlots == {s \in Slots : Holder(s) = "H"}
\* R-E6, §8.8.2: a connection to a configured relay server needs no proof.
NoProof(s) == s = rs

VARIABLES
  cs,     \* [Slots -> {"down", "proving", "proven", "noproof"}] ("noproof": up, no proof needed, R-E6)
  sp,     \* [Slots -> SUBSET Keys]: the expectation the proof in flight checks against (read at its start)
  ck,     \* [Slots -> Keys \cup {None}]: the key proven on this connection (§8.8.3, last paragraph)
  st,     \* [Slots -> SUBSET Kinds]: the scoped streams open on this connection
  held,   \* [Slots -> SUBSET Kinds]: inbound streams that arrived during the proof, unread until served (§8.8.2)
  due,    \* [Slots -> BOOLEAN]: an opening of the project session is owed on this connection
  bound,  \* the key the member list binds to P, or None
  pin,    \* the key whose SHA-256 a ticket pins for P, or None
  rj,     \* "none" | "judge" | "drop": a re-judgement still to run after a change (only with SplitRejudge, M9)
  seen,   \* the key of the last proof that verified for P, any connection (a PeerID-keyed cache: read by M4 only)
  chg,    \* expectation changes so far
  lost,   \* losses of H's connections so far
  gh      \* ghost flags: bad (a byte delivered on a stream the expectation of the moment refuses), witnesses

vars == <<cs, sp, ck, st, held, due, bound, pin, rj, seen, chg, lost, gh>>

ReqOf(b, p) == {k \in {b, p} : k # None}
Req == ReqOf(bound, pin)
\* k satisfies every expectation of R; with none (a stranger), any proven key does (§8.8.3 rule 3, last case).
MatchIn(k, R) == k \in Keys /\ \A r \in R : r = k
\* What a stream of kind kd on s may carry now.
Bound(s, kd) == MatchIn(ck[s], Req) /\ (kd = "project" => bound # None)

(* ---- Rule operators (the mutants override them) ---- *)
\* The key a node compares for connection s: the one proven on s itself.
KeyOn(s) == ck[s]
\* The comparison of a key with an expectation (proof end, stream gate, re-evaluation).
KeyOK(k, R) == MatchIn(k, R)
\* The proof of s was checked against the current expectation (the plan's literal « reprove »; TRUE: the key decides).
Fresh(s) == TRUE
\* R-E1, R-E6: the gate of every scoped stream, read under the expectation of the moment: a proven connection (never
\* one that needed no proof) whose own key matches it.
Gate(s, kd) ==
  /\ cs[s] = "proven"
  /\ Fresh(s)
  /\ KeyOK(KeyOn(s), Req)
  /\ (kd = "project" => bound # None)
\* R-E2: the gate of an inbound stream on a proven connection: the same.
InGate(s, kd) == Gate(s, kd)
\* R-E2: the gate of a stream held behind the proof, when it is served: the same.
HeldGate(s, kd) == InGate(s, kd)
\* R-E3: a proven connection survives an expectation change to R only if its key matches R.
Keeps(s, R) == KeyOK(KeyOn(s), R)
\* R-E3: a connection that is not kept is closed (TRUE), not merely refused.
ShutConn == TRUE
\* R-E3: the change and the re-judgement are one step (FALSE); TRUE splits them (M9).
SplitRejudge == FALSE
\* R-E4: an expectation change owes every kept connection an opening.
Retrigger == TRUE
\* R-E5: a new connection proves itself (FALSE), never inherits an earlier proof of P.
SkipProof(s) == FALSE
\* What a finished proof keeps of its expectation: nothing, the key decides from then on.
AfterProof(s) == {}
\* R-E1 (last sentence), §8.7.4 « refus pour adhésion »: the far end that reads a membership refusal closes nothing
\* (FALSE: it parks, a stutter here); TRUE is published P-16 before PQ1d2c5 (any refusal closes the connection, M18).
FarRefusalCloses == FALSE

(* ---- Actions ---- *)
Down(s) ==
  /\ cs' = [cs EXCEPT ![s] = "down"]
  /\ sp' = [sp EXCEPT ![s] = {}]
  /\ ck' = [ck EXCEPT ![s] = None]
  /\ st' = [st EXCEPT ![s] = {}]
  /\ held' = [held EXCEPT ![s] = {}]
  /\ due' = [due EXCEPT ![s] = FALSE]

\* A connection to P comes up (H's or A's): its proof starts, under the expectation of now; a relay server's needs none.
Connect(s) ==
  /\ cs[s] = "down"
  /\ CASE NoProof(s) ->
            /\ cs' = [cs EXCEPT ![s] = "noproof"]
            /\ UNCHANGED <<sp, ck, due>>
       [] ~NoProof(s) /\ SkipProof(s) ->
            /\ cs' = [cs EXCEPT ![s] = "proven"]
            /\ ck' = [ck EXCEPT ![s] = seen]
            /\ due' = [due EXCEPT ![s] = TRUE]
            /\ UNCHANGED sp
       [] ~NoProof(s) /\ ~SkipProof(s) ->
            /\ cs' = [cs EXCEPT ![s] = "proving"]
            /\ sp' = [sp EXCEPT ![s] = Req]
            /\ UNCHANGED <<ck, due>>
  /\ UNCHANGED <<st, held, bound, pin, rj, seen, chg, lost, gh>>

\* The proof ends (§8.8.2, §8.8.3): the real end's key, checked against the expectation read at the start. A failure
\* closes the connection and resets its held streams.
ProofEnd(s) ==
  /\ cs[s] = "proving"
  /\ IF KeyOK(RealKey(s), sp[s])
       THEN /\ cs' = [cs EXCEPT ![s] = "proven"]
            /\ ck' = [ck EXCEPT ![s] = RealKey(s)]
            /\ sp' = [sp EXCEPT ![s] = AfterProof(s)]
            /\ due' = [due EXCEPT ![s] = TRUE]
            /\ seen' = RealKey(s)
            /\ gh' = [gh EXCEPT !.stale = @ \/ (Req # {} /\ ~MatchIn(RealKey(s), Req))]
            /\ UNCHANGED <<st, held>>
       ELSE /\ Down(s)
            /\ UNCHANGED <<seen, gh>>
  /\ UNCHANGED <<bound, pin, rj, chg, lost>>

\* The connection is lost (any slot; H's a bounded number of times). The proof's D_proof timeout is one such loss.
Lose(s) ==
  /\ cs[s] # "down"
  /\ (Holder(s) = "H" => lost < MaxLoss)
  /\ Down(s)
  /\ lost' = IF Holder(s) = "H" THEN lost + 1 ELSE lost
  /\ UNCHANGED <<bound, pin, rj, seen, chg, gh>>

\* The local node's project session opening on s (startOpenLocked/openOut): it consumes what is owed.
Attempt(s) ==
  /\ cs[s] = "proven"
  /\ due[s]
  /\ due' = [due EXCEPT ![s] = FALSE]
  /\ st' = IF Gate(s, "project") THEN [st EXCEPT ![s] = @ \cup {"project"}] ELSE st
  /\ UNCHANGED <<cs, sp, ck, held, bound, pin, rj, seen, chg, lost, gh>>

\* The local node opens a lobby stream on s (the joiner's request to the host it pins).
OpenLobby(s) ==
  /\ "lobby" \notin st[s]
  /\ Gate(s, "lobby")
  /\ st' = [st EXCEPT ![s] = @ \cup {"lobby"}]
  /\ UNCHANGED <<cs, sp, ck, held, due, bound, pin, rj, seen, chg, lost, gh>>

\* The far end opens a stream of kind kd on s once s is up and not proving (proven, or needing no proof): refused
\* (reset) unless the gate lets it through.
Inbound(s, kd) ==
  /\ cs[s] \in {"proven", "noproof"}
  /\ kd \notin st[s]
  /\ InGate(s, kd)
  /\ st' = [st EXCEPT ![s] = @ \cup {kd}]
  /\ UNCHANGED <<cs, sp, ck, held, due, bound, pin, rj, seen, chg, lost, gh>>

\* The far end opens a stream of kind kd while s still proves: it is held, unread (§8.8.2).
Arrive(s, kd) ==
  /\ cs[s] = "proving"
  /\ kd \notin held[s]
  /\ held' = [held EXCEPT ![s] = @ \cup {kd}]
  /\ UNCHANGED <<cs, sp, ck, st, due, bound, pin, rj, seen, chg, lost, gh>>

\* A held stream is served once s is proven, judged then, under the expectation of that moment; refused, it is reset.
Serve(s, kd) ==
  /\ cs[s] = "proven"
  /\ kd \in held[s]
  /\ held' = [held EXCEPT ![s] = @ \ {kd}]
  /\ st' = IF HeldGate(s, kd) THEN [st EXCEPT ![s] = @ \cup {kd}] ELSE st
  /\ UNCHANGED <<cs, sp, ck, due, bound, pin, rj, seen, chg, lost, gh>>

\* A byte read on an open stream is delivered: bad if the expectation of the moment refuses that stream.
Deliver(s, kd) ==
  /\ kd \in st[s]
  /\ ~gh.bad
  /\ ~Bound(s, kd)
  /\ gh' = [gh EXCEPT !.bad = TRUE]
  /\ UNCHANGED <<cs, sp, ck, st, held, due, bound, pin, rj, seen, chg, lost>>

\* The far end may open a project stream on s and be refused for membership: s is proven, its key passed (a key
\* refusal closes s, R-E1), and P is not a member here (the cross-project join: the guest holds the host's ticket, not
\* yet its member record, N-11).
FarOpenable(s) == cs[s] = "proven" /\ bound = None /\ KeyOK(KeyOn(s), Req)

\* H opens a project stream on s (sync, bulk) while P is not a member here: the local node resets it with the
\* membership code (§8.7.3 step 2) and keeps s. H's reaction: it parks the opening and closes nothing (sound: a
\* stutter, every variable unchanged); FarRefusalCloses (M18) closes s, a loss that MaxLoss does not count, since H
\* itself chose it.
FarOpen(s) ==
  /\ FarOpenable(s)
  /\ IF FarRefusalCloses
       THEN /\ Down(s)
            /\ UNCHANGED <<bound, pin, rj, seen, chg, lost, gh>>
       ELSE UNCHANGED vars

\* R-E3, R-E4: P's proven connections re-judged under R, the expectation now in force; a removal (drop) closes every
\* connection to P (Node.Drop).
Rejudge(R, drop) ==
  LET live(s) == cs[s] = "proven"
      shut(s) == drop \/ (live(s) /\ ~Keeps(s, R))
      close(s) == drop \/ (shut(s) /\ ShutConn)
  IN /\ cs' = [s \in Slots |-> IF close(s) THEN "down" ELSE cs[s]]
     /\ sp' = [s \in Slots |-> IF close(s) THEN {} ELSE sp[s]]
     /\ ck' = [s \in Slots |-> IF close(s) THEN None ELSE ck[s]]
     /\ st' = [s \in Slots |-> IF shut(s) THEN {} ELSE st[s]]
     /\ held' = [s \in Slots |-> IF close(s) THEN {} ELSE held[s]]
     /\ due' = [s \in Slots |-> IF close(s) THEN FALSE
                                ELSE IF live(s) /\ ~shut(s) /\ Retrigger THEN TRUE ELSE due[s]]

\* The expectation changes to (b, p). Sound: the re-judgement runs in the same step. M9 (SplitRejudge): only the
\* expectation changes here; the re-judgement runs later (RunRejudge), every gate reading the new expectation meanwhile.
Change(b, p) ==
  /\ chg < MaxChanges
  /\ rj = "none"
  /\ <<b, p>> # <<bound, pin>>
  /\ LET R == ReqOf(b, p)
         drop == bound # None /\ b = None
         kept == Req = {} /\ R # {} /\ \E s \in HSlots : cs[s] = "proven" /\ Keeps(s, R)
         shut == ~drop /\ \E s \in Slots : cs[s] = "proven" /\ ~Keeps(s, R)
     IN IF SplitRejudge
          THEN /\ rj' = IF drop THEN "drop" ELSE "judge"
               /\ gh' = [gh EXCEPT !.kept = @ \/ kept]
               /\ UNCHANGED <<cs, sp, ck, st, held, due>>
          ELSE /\ Rejudge(R, drop)
               /\ gh' = [gh EXCEPT !.shut = @ \/ shut, !.kept = @ \/ kept]
               /\ UNCHANGED rj
  /\ bound' = b
  /\ pin' = p
  /\ chg' = chg + 1
  /\ UNCHANGED <<seen, lost>>

\* M9 only: the re-judgement that a split change left to run.
RunRejudge ==
  /\ rj # "none"
  /\ Rejudge(Req, rj = "drop")
  /\ rj' = "none"
  /\ gh' = [gh EXCEPT !.shut = @ \/ (rj = "judge" /\ \E s \in Slots : cs[s] = "proven" /\ ~Keeps(s, Req))]
  /\ UNCHANGED <<bound, pin, seen, chg, lost>>

Init ==
  /\ cs = [s \in Slots |-> "down"]
  /\ sp = [s \in Slots |-> {}]
  /\ ck = [s \in Slots |-> None]
  /\ st = [s \in Slots |-> {}]
  /\ held = [s \in Slots |-> {}]
  /\ due = [s \in Slots |-> FALSE]
  /\ bound = None
  /\ pin = None
  /\ rj = "none"
  /\ seen = None
  /\ chg = 0
  /\ lost = 0
  /\ gh = [bad |-> FALSE, stale |-> FALSE, kept |-> FALSE, shut |-> FALSE]

Next ==
  \/ \E s \in Slots : Connect(s) \/ ProofEnd(s) \/ Lose(s) \/ Attempt(s) \/ OpenLobby(s)
  \/ \E s \in HSlots : FarOpen(s)
  \/ \E s \in Slots, kd \in Kinds : Inbound(s, kd) \/ Arrive(s, kd) \/ Serve(s, kd) \/ Deliver(s, kd)
  \/ \E b \in Bounds, p \in Pins : Change(b, p)
  \/ RunRejudge

\* Fairness on H's side and on the local node's steps for H's connections only: H redials a lost link (§8.6, IV-5),
\* proofs end (D_proof), the node runs what it owes and the joiner sends its request. None on A, on losses, on
\* changes, nor on the far end's openings, FarOpen included (the local rule must not lean on them). M9's late
\* re-judgement is fair.
Fair ==
  /\ \A s \in HSlots :
       /\ WF_vars(Connect(s))
       /\ WF_vars(ProofEnd(s))
       /\ WF_vars(Attempt(s))
       /\ WF_vars(OpenLobby(s))
  /\ WF_vars(RunRejudge)

Spec == Init /\ [][Next]_vars /\ Fair

(* ---- Properties ---- *)
TypeOK ==
  /\ cs \in [Slots -> {"down", "proving", "proven", "noproof"}]
  /\ sp \in [Slots -> SUBSET Keys]
  /\ ck \in [Slots -> Keys \cup {None}]
  /\ st \in [Slots -> SUBSET Kinds]
  /\ held \in [Slots -> SUBSET Kinds]
  /\ due \in [Slots -> BOOLEAN]
  /\ bound \in Bounds /\ pin \in Pins /\ rj \in {"none", "judge", "drop"} /\ seen \in Keys \cup {None}
  /\ chg \in 0..MaxChanges /\ lost \in 0..MaxLoss

\* S1 (R-E1, R-E3, R-E6; the plan's exit proof): in every state, every scoped stream runs on a proven connection (never
\* one that needed no proof) whose own proven key is the key now expected for P, and a project stream only to a member.
\* Bound requires a key (None is not in Keys): a connection without one is never bound, whatever the expectation.
StreamBound ==
  \A s \in Slots : \A kd \in st[s] : cs[s] = "proven" /\ Bound(s, kd)

\* S2 (the security goal, R-E5): the real far end of every scoped stream holds the key now expected for P.
HolderExpected ==
  \A s \in Slots : \A kd \in st[s] :
    /\ \A r \in Req : r = RealKey(s)
    /\ (kd = "project" => Req # {})

\* S3 (R-E3, « same step »): no byte is ever delivered from a stream that the expectation in force at that moment
\* refuses (a held stream is never read: it is not in st).
DeliveredBound == ~gh.bad

\* L1 (R-E4): once P is a member under H's key and stays so, H ends up with a project session for good.
HonestServed ==
  <>[](bound = KH /\ pin \in {None, KH}) => <>[](\E s \in HSlots : "project" \in st[s])

\* L2 (R-E3, the pre-pin case): once the ticket pins H's key and stays so, the joiner ends up with its lobby stream
\* to H for good, whatever connection it had before the pin.
JoinerServed ==
  <>[](pin = KH /\ bound \in {None, KH}) => <>[](\E s \in HSlots : "lobby" \in st[s])
=============================================================================
