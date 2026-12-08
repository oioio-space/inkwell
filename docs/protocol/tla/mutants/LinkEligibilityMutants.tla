----------------------- MODULE LinkEligibilityMutants -----------------------
(* Block PQ1d2c5, README "LinkEligibility": definition overrides of LinkEligibility's rule operators (the five     *)
(* mutants of the plan, M1-M5, two liveness mutants, M6-M7, the held stream M8, the split re-judgement M9, the      *)
(* relay server M15, one link of two re-judged M17, a membership refusal that closes M18), and the witnesses       *)
(* (invariants the sound model must violate: the states the properties speak of are reached).                       *)
EXTENDS LinkEligibility

\* M1 (plan: « retain a pre-admission link »): a connection's verdict is the one of its proof, kept whatever the
\* expectation becomes: the gate does not compare the key again, and an expectation change re-judges nothing. Today's
\* code (stream.go: connected and admitted; linkproof.go: Expect read once per connection).
GateRetained(s, kd) == cs[s] = "proven" /\ (kd = "project" => bound # None)
KeepAll(s, R) == TRUE

\* M2 (plan: « reuse relay proof under another key »): the key compared is the peer's, taken from its best proven
\* connection (a direct one first), not the one proven on the connection that carries the stream: a circuit ended by
\* A rides on H's direct proof.
PeerKey(s) ==
  IF \E d \in Slots : cs[d] = "proven" /\ ~Relayed(d)
    THEN ck[CHOOSE d \in Slots : cs[d] = "proven" /\ ~Relayed(d)]
    ELSE ck[s]

\* M3 (plan: « allow project stream before comparison »): an inbound stream, or one held behind the proof, is served
\* as soon as the proof ends, before the key is compared with the current expectation (a proof that read a stale one).
InGateNoCompare(s, kd) == cs[s] = "proven" /\ (kd = "project" => bound # None)

\* M8 (review 2026-12-07, minor 3): only a stream held behind the proof (§8.8.2) is served without the comparison
\* once the proof ends; an inbound stream on a proven connection is still judged.
HeldNoCompare(s, kd) == cs[s] = "proven" /\ (kd = "project" => bound # None)

\* M9 (review 2026-12-07, major 1): the expectation change and the re-judgement are two steps (Node.Expect updates the
\* expectation, the close runs after the lock is released); every gate reads the new expectation, yet a stream opened
\* before the change still delivers in between.
SplitOn == TRUE

\* M4 (plan: « skip proof on reconnect »): a new connection of an identity already proven once takes that proof.
SkipSeen(s) == seen # None

\* M5 (plan: « check only PeerID »): any proven key will do for an admitted PeerID: no key is ever compared.
PeerIdOnly(k, R) == k \in Keys

\* M6 (liveness, R-E4 off): an expectation change re-judges the connections but owes no opening: a peer admitted while
\* connected, whose connectedness event was spent before its admission, never gets its session (today's onConnected).
NoRetrigger == FALSE

\* M7 (liveness; the plan's literal « must reconnect » without the close): a connection whose proof predates the
\* current expectation is refused and its streams reset, but the connection stays: nothing makes the peer redial.
KeepSnap(s) == sp[s]
SnapCurrent(s) == sp[s] = Req
KeepsFresh(s, R) == sp[s] = R /\ MatchIn(ck[s], R)
NoShutConn == FALSE

\* M15 (review 2026-12-08, B3; Go M15): « needs no proof » reads as « proven », as today's linkProven does: the gate
\* lets a connection that needed no proof (a relay server's) through at once, membership only, no key compared. The rest
\* of the gate is the sound one. (Overriding only the « proven » test is masked in the model: such a connection has no
\* key, and Bound needs one; Go test TestNilProvenKeyNeverBound and mutant M16 keep that second guard.)
GateNoProofAdmits(s, kd) ==
  IF cs[s] = "noproof"
    THEN kd = "project" => bound # None
    ELSE /\ cs[s] = "proven"
         /\ Fresh(s)
         /\ KeyOK(KeyOn(s), Req)
         /\ (kd = "project" => bound # None)

\* M17 (review 2026-12-08, B2; Go M17): an expectation change re-judges only the connection libp2p would pick for P
\* (bestConnToPeer: a direct one first), not every connection of P; the others are kept whatever their key.
BestConn == CHOOSE d \in Slots : cs[d] = "proven" /\ (~Relayed(d) \/ \A e \in Slots : cs[e] = "proven" => Relayed(e))
KeepsBestOnly(s, R) == s # BestConn \/ KeyOK(KeyOn(s), R)

\* M18 (block PQ1d2c5, review of the member refusal 2026-12-08; published P-16 before it): the far end that reads a
\* refusal for membership closes the connection, as for any refusal. A host that admitted the guest opens sync at once;
\* the guest, holding only the ticket, refuses; the host closes the connection, redials, and opens again: the joiner's
\* lobby stream never stays (MaxLoss bounds H's losses only, which hid this unbounded refuse-and-close loop).
FarCloses == TRUE

\* Witnesses.
NoStale == ~gh.stale
NoKept == ~gh.kept
NoShut == ~gh.shut
\* S3's pre-state (review 2026-12-08, B1): a stream is open on a proven connection that an enabled expectation change
\* would refuse. DeliveredBound holds in the sound model because the change closes it in the same step, not because the
\* state is unreachable.
NoRefusable == ~\E s \in Slots : st[s] # {} /\ cs[s] = "proven" /\ rj = "none" /\ chg < MaxChanges /\
                  \E b \in Bounds, p \in Pins : <<b, p>> # <<bound, pin>> /\ ~MatchIn(ck[s], ReqOf(b, p))
\* B2: two connections of H to P (a circuit and a direct one) both proven, both carrying a project stream.
NoTwoLinks == ~\E s, t \in HSlots : s # t /\ \A u \in {s, t} : cs[u] = "proven" /\ "project" \in st[u]
\* M18's pre-state: H may open a project stream on a proven connection whose key passed while P is not a member here
\* (FarOpen is enabled: the sound stutter is not vacuous).
NoFarRefusal == ~\E s \in HSlots : FarOpenable(s)
=============================================================================
