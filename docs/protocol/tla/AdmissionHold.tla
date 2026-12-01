---------------------------- MODULE AdmissionHold ----------------------------
(* Block E2E3b (README.md, AdmissionHold): a sync message for a document     *)
(* whose admission cannot be decided yet is held, bounded, and judged once   *)
(* the receiver's admitted set is known (spec §9.4 step 2, §4.10).           *)
(*                                                                         *)
(* Defect it closes (PROGRESS.md, E2E3, « Class A proven »): at a join the   *)
(* guest G's admitted set holds the root R at once but adds the root's      *)
(* variants only after R is loaded and read (workspace.svelte.ts, open():   *)
(* setRoot, repo.find, then refresh). The host H's first sync for a variant *)
(* V that both already hold with equal heads arrives in that window; today  *)
(* parsePeerMessage rejects it (« invalid peer message ») for good. G's own *)
(* sync for V then marks V « nothing heard »; H, whose Automerge sync state *)
(* already has equal heads, never answers (generateSyncMessage returns no   *)
(* message: heads unchanged, have_responded, their_heads equal, nothing to  *)
(* send), so G shows « Vérification… » forever while H shows « Synchronisé ».*)
(*                                                                         *)
(* Two devices, one ordered stream per direction, four document ids: R (the *)
(* root), V (a variant R lists), X (a document no root of G lists: an old   *)
(* project's document H still syncs), Y (an id a Byzantine H fabricates:    *)
(* no document behind it, empty or full-size messages). A document is a set *)
(* of changes; heads are abstracted as the whole, causally closed set. The  *)
(* Automerge sync state per (sender, receiver, document) follows            *)
(* automerge/rust/automerge/src/sync.rs: a first message carries heads and  *)
(* no change (the have/need round), changes go once the peer's heads are    *)
(* known, minus those already sent (sentHashes), and no message is          *)
(* generated when the heads are unchanged since the last one sent, a reply  *)
(* was already given, and either the peer's heads equal mine with nothing   *)
(* to send or a message is still in flight (« send only on difference »).   *)
(*                                                                         *)
(* After the review of round 1 (gates/E2E3b/REVIEW.md) the model also has:  *)
(* the readiness of an admitted variant (BootstrapLoader, asynchronous), the*)
(* asymmetric overflow (G drops H and discards H's frames for a cooldown,   *)
(* H keeps sending; G re-arrives after it), a root load that fails, an      *)
(* epoch change (a new root), and the hold's count and byte bounds.         *)
EXTENDS Naturals, FiniteSets, Sequences

CONSTANTS H, G,        \* host (inviter, scope known) and guest (joining, scope loading)
          R, V, X, Y,  \* the root, a variant R lists, a document no root of G lists, a fabricated id
          MaxEdits,    \* edits of V per device in a run
          MaxDown,     \* connection losses (Down) per run
          QMax,        \* frames in flight per direction
          HoldPerDoc,  \* held messages per (peer, document): spec §9.4, 4
          HoldCount,   \* held messages per peer: AH-3, 4 × 257 = 1028
          HoldBytes,   \* held bytes per peer: spec §9.4, 8 MiB (in units of Floor)
          Floor,       \* bytes every held message is charged at least: AH-3, 1 KiB
          MaxForge,    \* fabricated messages a Byzantine H sends per run (0: an honest H)
          MaxFail,     \* root loads that fail per run (repo.find rejects, root unreadable)
          MaxEpoch     \* epoch changes (G opens a new root) per run

Nodes   == {H, G}
Docs    == {R, V, X, Y}
Other(n) == IF n = H THEN G ELSE H
Links   == {<<H, G>>, <<G, H>>}            \* <<sender, receiver>>
HG == <<H, G>>
GH == <<G, H>>
Base    == <<H, 0>>                        \* the change every copy starts from
Changes == {Base} \cup (Nodes \X (1..MaxEdits))
\* t: "sync" (sync, request, doc-unavailable: the held types), or the adapter's handshake.
Msgs    == [t : {"sync", "arrive", "welcome"}, d : Docs, heads : SUBSET Changes,
            chg : SUBSET Changes, sz : Nat]
Phases  == {"loading", "loaded", "known"}

SyncMsg(d, hd, c) == [t |-> "sync", d |-> d, heads |-> hd, chg |-> c, sz |-> Cardinality(c)]
Handshake(t) == [t |-> t, d |-> R, heads |-> {}, chg |-> {}, sz |-> 0]

VARIABLES doc,    \* doc[n][d] : changes of d applied by n
          up,     \* the transport link H-G is up
          chan,   \* chan[l] : frames in flight on l
          resp,   \* resp[l][d] : l[1] sent l[2] a message for d since the reset (have_responded)
          last,   \* last[l][d] : heads l[1] last sent l[2] for d (last_sent_heads)
          heard,  \* heard[l][d] : l[1] received a message for d from l[2] since the reset
          their,  \* their[l][d] : heads of that last message (their_heads; the adapter's #heard)
          sent,   \* sent[l][d] : changes l[1] already sent l[2] (sent_hashes)
          infl,   \* infl[l][d] : l[1] has a message for d in flight to l[2] (in_flight)
          phase,  \* G's admitted set: "loading" {R}; "loaded" R read, variants not yet; "known"
          failed, \* G's root load failed: the set is known with the root only (AH-5)
          rdy,    \* G's handle of V is ready (BootstrapLoader.ensure resolved its find)
          held,   \* G's hold queue for H (undecided, or admitted and not ready)
          gAnn,   \* G has H announced (peer-candidate in G's repo); H's side is `up`
          cool,   \* G's reset cooldown for H: every frame from H is discarded
          downs, forges, fails, epochs,   \* counters of the bounded, unfair events
          ovf     \* ghost: a hold overflow happened (witness only)

vars == <<doc, up, chan, resp, last, heard, their, sent, infl, phase, failed, rdy, held,
          gAnn, cool, downs, forges, fails, epochs, ovf>>
syncState == <<resp, last, heard, their, sent, infl>>
loadState == <<phase, failed, rdy>>
ghosts    == <<downs, forges, fails, epochs, ovf>>

PerDoc(init) == [l \in Links |-> [d \in Docs |-> init]]

TypeOK ==
  /\ doc \in [Nodes -> [Docs -> SUBSET Changes]]
  /\ up \in BOOLEAN
  /\ \A l \in Links : chan[l] \in Seq(Msgs) /\ Len(chan[l]) <= QMax
  /\ resp \in [Links -> [Docs -> BOOLEAN]]
  /\ last \in [Links -> [Docs -> SUBSET Changes]]
  /\ heard \in [Links -> [Docs -> BOOLEAN]]
  /\ their \in [Links -> [Docs -> SUBSET Changes]]
  /\ sent \in [Links -> [Docs -> SUBSET Changes]]
  /\ infl \in [Links -> [Docs -> BOOLEAN]]
  /\ phase \in Phases /\ failed \in BOOLEAN /\ rdy \in BOOLEAN
  /\ held \in Seq(Msgs)
  /\ gAnn \in BOOLEAN /\ cool \in BOOLEAN
  /\ gAnn => up /\ ~cool
  /\ downs \in 0..MaxDown /\ forges \in 0..MaxForge /\ fails \in 0..MaxFail /\ epochs \in 0..MaxEpoch
  /\ ovf \in BOOLEAN

\* H holds every real document (not Y); G may or may not hold R and V already (a
\* rejoin keeps them, a first join has neither). The defect needs G holding V with H's heads.
Init ==
  /\ \E gr \in {{}, {Base}}, gv \in {{}, {Base}} :
       doc = [n \in Nodes |-> IF n = H THEN [d \in Docs |-> IF d = Y THEN {} ELSE {Base}]
                              ELSE [d \in Docs |-> CASE d = R -> gr [] d = V -> gv [] OTHER -> {}]]
  /\ up = TRUE
  /\ chan = [l \in Links |-> <<>>]
  /\ resp = PerDoc(FALSE)
  /\ last = PerDoc({})
  /\ heard = PerDoc(FALSE)
  /\ their = PerDoc({})
  /\ sent = PerDoc({})
  /\ infl = PerDoc(FALSE)
  /\ phase = "loading" /\ failed = FALSE /\ rdy = FALSE
  /\ held = <<>>
  /\ gAnn = TRUE /\ cool = FALSE
  /\ downs = 0 /\ forges = 0 /\ fails = 0 /\ epochs = 0
  /\ ovf = FALSE

------------------------------------------------------------------------------
\* Admitted sets (spec §4.10). H's is known; G's grows in two phases
\* (AdmittedSet.setRoot, then refresh once the root is loaded), or settles with
\* the root only when the root cannot be loaded (AH-5).
Scope(n) == IF n = H \/ (phase = "known" /\ ~failed) THEN {R, V} ELSE {R}
\* G's repo holds a handle it can deliver to (the adapter's `ready`): the root's
\* find starts at setRoot; V's once BootstrapLoader.ensure(V) has run (Ready).
Ready(d) == d # V \/ rdy
\* Documents n's repo syncs with the other: G shares what it admits and has a
\* handle for (shareAdmitted); H also syncs X, which no root of G lists.
Shared(n) == IF n = H THEN {R, V, X} ELSE {d \in Scope(G) : Ready(d)}

------------------------------------------------------------------------------
\* Automerge sync (sync.rs generate_sync_message / receive_sync_message).

ToSend(l, d) == IF heard[l][d] THEN (doc[l[1]][d] \ their[l][d]) \ sent[l][d] ELSE {}

\* No message when: heads unchanged since the last sent, have_responded, and
\* (their heads equal mine and nothing to send) or a message is in flight.
Quiet(l, d) ==
  /\ last[l][d] = doc[l[1]][d]
  /\ resp[l][d]
  /\ \/ heard[l][d] /\ their[l][d] = doc[l[1]][d] /\ ToSend(l, d) = {}
     \/ infl[l][d]

Send(n, d) ==
  LET l == <<n, Other(n)>> IN
  /\ up
  /\ n = G => gAnn
  /\ d \in Shared(n)
  /\ ~Quiet(l, d)
  /\ Len(chan[l]) < QMax
  /\ chan' = [chan EXCEPT ![l] = Append(@, SyncMsg(d, doc[n][d], ToSend(l, d)))]
  /\ sent' = [sent EXCEPT ![l][d] = @ \cup ToSend(l, d)]
  /\ resp' = [resp EXCEPT ![l][d] = TRUE]
  /\ last' = [last EXCEPT ![l][d] = doc[n][d]]
  /\ infl' = [infl EXCEPT ![l][d] = TRUE]
  /\ UNCHANGED <<doc, up, heard, their, loadState, held, gAnn, cool, ghosts>>

\* Delivery of m from s to r: the repo applies its changes, records the
\* sender's heads (their_heads, and the adapter's #hear), clears in_flight.
Deliver(r, s, m) ==
  /\ doc' = [doc EXCEPT ![r][m.d] = @ \cup m.chg]
  /\ heard' = [heard EXCEPT ![<<r, s>>][m.d] = TRUE]
  /\ their' = [their EXCEPT ![<<r, s>>][m.d] = m.heads]
  /\ infl' = [infl EXCEPT ![<<r, s>>][m.d] = FALSE]

\* l[1]'s repo drops l[2] and takes it again (peer-disconnected, peer-candidate):
\* the sync state l[1] keeps about l[2] starts over.
ResetSide(l) ==
  /\ resp' = [resp EXCEPT ![l] = [d \in Docs |-> FALSE]]
  /\ last' = [last EXCEPT ![l] = [d \in Docs |-> {}]]
  /\ heard' = [heard EXCEPT ![l] = [d \in Docs |-> FALSE]]
  /\ their' = [their EXCEPT ![l] = [d \in Docs |-> {}]]
  /\ sent' = [sent EXCEPT ![l] = [d \in Docs |-> {}]]
  /\ infl' = [infl EXCEPT ![l] = [d \in Docs |-> FALSE]]

\* H receives from G. A sync message: G only sends what it admits, all in H's
\* scope. G's re-arrival (`arrive`): H's adapter accepts it (#acceptHandshake):
\* its repo drops G and takes it again, and H welcomes G on the same stream.
ReceiveH ==
  LET m == Head(chan[GH]) IN
  /\ chan[GH] # <<>>
  /\ IF m.t = "arrive" THEN
       /\ Len(chan[HG]) < QMax
       /\ ResetSide(HG)
       /\ chan' = [chan EXCEPT ![GH] = Tail(@), ![HG] = Append(@, Handshake("welcome"))]
       /\ UNCHANGED doc
     ELSE
       /\ Deliver(H, G, m)
       /\ chan' = [chan EXCEPT ![GH] = Tail(@)]
       /\ UNCHANGED <<resp, last, sent>>
  /\ UNCHANGED <<up, loadState, held, gAnn, cool, ghosts>>

------------------------------------------------------------------------------
\* G's admission (spec §9.4 step 2) with the E2E3b hold. The names below are
\* the ones the mutants override (README.md, AdmissionHold mutants).

\* AH-1: admission cannot be decided while the admitted set is still loading.
Undecided(m) == phase # "known"
\* AH-2: held messages of a document never admitted are judged only once the set is known.
CanJudge == phase = "known"
\* AH-2: admitted -> delivered, never admitted -> dropped (#not-admitted).
Admits(m) == m.d \in Scope(G)
\* A held message can be judged now: admitted and ready (delivered), or refused.
Decidable(m) == IF m.d \in Scope(G) THEN Ready(m.d) ELSE CanJudge

\* AH-3: the bounds. Every held message costs at least Floor bytes (a zero-byte
\* doc-unavailable or empty sync still occupies a queue slot); Cost is the
\* spec's measure, Charge the adapter's accounting of it.
Cost(m) == IF m.sz < Floor THEN Floor ELSE m.sz
Charge(m) == Cost(m)
RECURSIVE CostOf(_), ChargeOf(_)
CostOf(s) == IF s = <<>> THEN 0 ELSE Cost(Head(s)) + CostOf(Tail(s))
ChargeOf(s) == IF s = <<>> THEN 0 ELSE Charge(Head(s)) + ChargeOf(Tail(s))
CountHeld(d) == Cardinality({i \in 1..Len(held) : held[i].d = d})
RoomFor == Len(held) < HoldCount
\* Per document, per peer (count), per peer (bytes; a lone message may exceed the
\* byte bound, as admission.hold lets one frame up to the frame limit in).
Fits(m) ==
  /\ CountHeld(m.d) < HoldPerDoc
  /\ RoomFor
  /\ held = <<>> \/ ChargeOf(held) + Charge(m) <= HoldBytes

\* AH-4: while (H, d) has a held message, a frame for d is never delivered
\* directly: the receive path first drains the pair's due messages (same task),
\* and a frame for a pair still held queues behind it.
Behind(m) == \E i \in 1..Len(held) : held[i].d = m.d
DueFor(d) == \E i \in 1..Len(held) : held[i].d = d /\ Decidable(held[i])

\* AH-3: overflow (admission.hold returns false) is asymmetric: G empties the
\* queue, its repo drops H (#gone), and G enters a cooldown (#scheduleReset)
\* during which it discards every frame from H; H keeps its state and sends on.
Overflow ==
  /\ held' = <<>>
  /\ ResetSide(GH)
  /\ gAnn' = FALSE
  /\ cool' = TRUE
  /\ ovf' = TRUE
  /\ UNCHANGED doc

Hold(m) ==
  IF Fits(m) THEN /\ held' = Append(held, m)
                  /\ UNCHANGED <<doc, syncState, gAnn, cool, ovf>>
  ELSE Overflow

\* A sync frame from an announced H, outside a cooldown.
Admit(m) ==
  /\ ~(Behind(m) /\ DueFor(m.d))
  /\ IF Behind(m) THEN Hold(m)
     ELSE IF m.d \in Scope(G) /\ Ready(m.d) THEN
       /\ Deliver(G, H, m)
       /\ UNCHANGED <<resp, last, sent, held, gAnn, cool, ovf>>
     ELSE IF m.d \in Scope(G) \/ Undecided(m) THEN Hold(m)   \* not ready (load), or undecided (AH-1)
     ELSE UNCHANGED <<doc, syncState, held, gAnn, cool, ovf>> \* known, not admitted: #not-admitted

\* G receives from H, in stream order.
ReceiveG ==
  LET m == Head(chan[HG]) IN
  /\ chan[HG] # <<>>
  /\ CASE cool \/ (m.t = "sync" /\ ~gAnn) ->
            \* « reset cooldown », or a sync from a peer G has not announced: dropped.
            UNCHANGED <<doc, syncState, held, gAnn, cool, ovf>>
       [] m.t = "welcome" ->
            \* G announces H again; its side was reset when it re-arrived.
            /\ gAnn' = TRUE
            /\ UNCHANGED <<doc, syncState, held, cool, ovf>>
       [] OTHER -> Admit(m)
  /\ chan' = [chan EXCEPT ![HG] = Tail(@)]
  /\ UNCHANGED <<up, loadState, downs, forges, fails, epochs>>

\* The drain (Admission.drain from the scope listener, the loader's ready, or the
\* receive path): the oldest held message of a document, once decidable.
Judge ==
  \E i \in 1..Len(held) :
    LET m == held[i] IN
    /\ \A j \in 1..(i - 1) : held[j].d # m.d
    /\ Decidable(m)
    /\ held' = SubSeq(held, 1, i - 1) \o SubSeq(held, i + 1, Len(held))
    /\ IF Admits(m) THEN Deliver(G, H, m)
       ELSE UNCHANGED <<doc, heard, their, infl>>
    /\ UNCHANGED <<up, chan, resp, last, sent, loadState, gAnn, cool, ghosts>>

------------------------------------------------------------------------------
\* The environment.

\* repo.find(root) resolves once G holds R (from its store or from H).
RootLoad ==
  /\ phase = "loading" /\ ~failed
  /\ doc[G][R] # {}
  /\ phase' = "loaded"
  /\ UNCHANGED <<doc, up, chan, syncState, failed, rdy, held, gAnn, cool, ghosts>>

\* AH-5: repo.find(root) rejects (root unreadable): the set settles, known with
\* the root only, so every held message is judged (refused), never held forever.
FailPhase == "known"
RootFail ==
  /\ phase = "loading" /\ ~failed
  /\ fails < MaxFail
  /\ failed' = TRUE
  /\ phase' = FailPhase
  /\ fails' = fails + 1
  /\ UNCHANGED <<doc, up, chan, syncState, rdy, held, gAnn, cool, downs, forges, epochs, ovf>>

\* open() reads the root's variants into the set (AdmittedSet.refresh).
Refresh ==
  /\ phase = "loaded"
  /\ phase' = "known"
  /\ UNCHANGED <<doc, up, chan, syncState, failed, rdy, held, gAnn, cool, ghosts>>

\* BootstrapLoader.ensure(V) after the refresh: V's handle becomes ready later,
\* in another task (the overtaking window of review finding 2).
LoadVariant ==
  /\ phase = "known" /\ ~failed /\ ~rdy
  /\ rdy' = TRUE
  /\ UNCHANGED <<doc, up, chan, syncState, phase, failed, held, gAnn, cool, ghosts>>

\* A device edits V (G once V is admitted and its handle ready).
Own(n) == {c \in doc[n][V] : c[1] = n /\ c[2] > 0}
Edit(n) ==
  /\ doc[n][V] # {}
  /\ V \in Scope(n) /\ (n = G => rdy)
  /\ Cardinality(Own(n)) < MaxEdits
  /\ doc' = [doc EXCEPT ![n][V] = @ \cup {<<n, Cardinality(Own(n)) + 1>>}]
  /\ UNCHANGED <<up, chan, syncState, loadState, held, gAnn, cool, ghosts>>

\* A Byzantine H sends a message for a fabricated id: zero bytes (an empty sync,
\* a doc-unavailable) or as large as the per-peer byte bound.
Forge ==
  /\ up /\ forges < MaxForge
  /\ Len(chan[HG]) < QMax
  /\ \E s \in {0, HoldBytes} :
       chan' = [chan EXCEPT ![HG] = Append(@, [t |-> "sync", d |-> Y, heads |-> {}, chg |-> {}, sz |-> s])]
  /\ forges' = forges + 1
  /\ UNCHANGED <<doc, up, syncState, loadState, held, gAnn, cool, downs, fails, epochs, ovf>>

\* G re-arrives: its repo drops H (fresh sync state), and it sends `arrive`;
\* H's frames until H's `welcome` belong to the old session and are dropped.
ReArrive ==
  /\ Len(chan[GH]) < QMax
  /\ ResetSide(GH)
  /\ gAnn' = FALSE
  /\ chan' = [chan EXCEPT ![GH] = Append(@, Handshake("arrive"))]

\* The cooldown ends (#scheduleReset's timer): G re-arrives (both sync states
\* start over), or, with the link down, the next connection announces afresh.
CooldownEnd ==
  /\ cool
  /\ cool' = FALSE
  /\ IF up THEN ReArrive ELSE UNCHANGED <<chan, syncState, gAnn>>
  /\ UNCHANGED <<doc, up, loadState, held, ghosts>>

\* AH-6: an epoch change (setRoot to a new root, scopeChanged) clears the queues
\* and restarts the sync session with the announced peer, as a re-arrival. The
\* new root lists the same documents (abstraction: the worst case, both hold
\* them already with equal heads). V's handle may be ready already (the old
\* root listed it too) or not (the new root brings V unloaded: review round 2,
\* finding 6), in which case its sync waits for LoadVariant after the refresh.
RestartOnEpoch == TRUE
EpochChange ==
  /\ epochs < MaxEpoch
  /\ epochs' = epochs + 1
  /\ phase' = "loading" /\ failed' = FALSE
  /\ rdy' \in {FALSE, rdy}
  /\ held' = <<>>
  /\ IF RestartOnEpoch /\ gAnn THEN ReArrive
     ELSE UNCHANGED <<chan, syncState, gAnn>>
  /\ UNCHANGED <<doc, up, cool, downs, forges, fails, ovf>>

\* The transport drops: both repos drop each other, the hold with it.
Down ==
  /\ up /\ downs < MaxDown
  /\ up' = FALSE
  /\ chan' = [l \in Links |-> <<>>]
  /\ resp' = PerDoc(FALSE)
  /\ last' = PerDoc({})
  /\ heard' = PerDoc(FALSE)
  /\ their' = PerDoc({})
  /\ sent' = PerDoc({})
  /\ infl' = PerDoc(FALSE)
  /\ held' = <<>>
  /\ gAnn' = FALSE
  /\ downs' = downs + 1
  /\ UNCHANGED <<doc, loadState, cool, forges, fails, epochs, ovf>>

\* The transport returns and both announce (a cooldown still running first ends).
Up ==
  /\ ~up /\ ~cool
  /\ up' = TRUE
  /\ gAnn' = TRUE
  /\ UNCHANGED <<doc, chan, syncState, loadState, held, cool, ghosts>>

Next ==
  \/ \E n \in Nodes, d \in Docs : Send(n, d)
  \/ ReceiveH \/ ReceiveG \/ Judge
  \/ RootLoad \/ RootFail \/ Refresh \/ LoadVariant
  \/ \E n \in Nodes : Edit(n)
  \/ Forge \/ CooldownEnd \/ EpochChange
  \/ Down \/ Up

\* Edits, outages, forgeries, root failures and epoch changes are bounded and
\* unfair; the protocol, the scope loading, readiness, the judgement, the
\* cooldown's end and reconnection are weakly fair.
Fair ==
  /\ \A n \in Nodes, d \in Docs : WF_vars(Send(n, d))
  /\ WF_vars(ReceiveH) /\ WF_vars(ReceiveG) /\ WF_vars(Judge)
  /\ WF_vars(RootLoad) /\ WF_vars(Refresh) /\ WF_vars(LoadVariant)
  /\ WF_vars(CooldownEnd) /\ WF_vars(Up)

Spec == Init /\ [][Next]_vars /\ Fair

------------------------------------------------------------------------------
\* The indicator of device n about the other (syncIndicator.ts peerSyncState):
\* the documents in the adapter's #heard map are those a message was delivered
\* for (#hear) and those n sent for within its scope (#shared, « nothing heard »).
Out(n) == <<n, Other(n)>>
Tracked(n) == {d \in Docs : heard[Out(n)][d] \/ (resp[Out(n)][d] /\ d \in Scope(n))}

SoundPeerState(n) ==
  LET l == Out(n) IN
  CASE ~up \/ (n = G /\ ~gAnn) -> "offline"
    [] Tracked(n) = {} \/ \E d \in Tracked(n) : ~heard[l][d] \/ doc[n][d] = {} -> "checking"
    [] \E d \in Tracked(n) : ~(their[l][d] \subseteq doc[n][d]) -> "behind"
    [] \E d \in Tracked(n) : doc[n][d] # their[l][d] -> "sending"
    [] OTHER -> "synced"

PeerState(n) == SoundPeerState(n)

------------------------------------------------------------------------------
\* Properties.

\* Lemma: heads heard from a device are heads that device has.
TheirSound == \A l \in Links, d \in Docs : heard[l][d] => their[l][d] \subseteq doc[l[2]][d]

\* W33 + E2E3b: « Synchronisé » only with the link up, something tracked, and for
\* every tracked document heads heard, equal to mine, and mine held by the other.
SyncedHonest ==
  \A n \in Nodes : PeerState(n) = "synced" =>
    /\ up
    /\ Tracked(n) # {}
    /\ \A d \in Tracked(n) :
         /\ heard[Out(n)][d]
         /\ their[Out(n)][d] = doc[n][d]
         /\ doc[n][d] \subseteq doc[Other(n)][d]

\* §4.10, §9.4 step 2: a document G never admits, real or fabricated, never reaches G's repo.
NeverForeign == \A d \in {X, Y} : ~heard[GH][d] /\ doc[G][d] = {}

\* §9.4, AH-3: the hold is bounded per document, in count per peer, and in bytes
\* per peer as the spec measures them (each message at least Floor).
HoldBounded ==
  /\ \A d \in Docs : CountHeld(d) <= HoldPerDoc
  /\ Len(held) <= HoldCount
  /\ Len(held) <= 1 \/ CostOf(held) <= HoldBytes

\* AH-4: no message of a (peer, document) overtakes a held one: a held message is
\* never older than what G already took from H for that document.
PairOrder == \A i \in 1..Len(held) : heard[GH][held[i].d] => their[GH][held[i].d] \subseteq held[i].heads

\* W33 liveness, §5.5 (a held message is not a silent loss): with finitely many
\* edits, outages, forgeries and epoch changes, both indicators end at
\* « Synchronisé » and stay there, unless G's root could not be loaded.
EventuallySynced == <>[](failed \/ (PeerState(H) = "synced" /\ PeerState(G) = "synced"))

\* AH-2, AH-5: every held message is eventually judged.
HeldJudged == [](held # <<>> => <>(held = <<>>))

------------------------------------------------------------------------------
\* Witnesses (anti-vacuity): invariants the sound model must violate.

\* The defect's scenario is reached: H's sync for V, with G's own heads, waits in the hold.
NoEqualHeld == ~\E i \in 1..Len(held) : held[i].d = V /\ held[i].heads = doc[G][V] /\ doc[G][V] # {}
\* Finding 2's window: V is admitted, its handle not ready yet, and a message for it waits.
NoReadyWait == ~(phase = "known" /\ ~failed /\ ~rdy /\ \E i \in 1..Len(held) : held[i].d = V)
\* The same window after an epoch change (round 2, finding 6): the new root's V not loaded yet.
NoEpochReadyWait == ~(epochs > 0 /\ phase = "known" /\ ~failed /\ ~rdy /\ \E i \in 1..Len(held) : held[i].d = V)
\* The bound is reached and the overflow path taken.
NoOverflow == ~ovf
\* The cooldown discards: G in cooldown while H's sync frames are still on the way.
NoCooldownDrop == ~(cool /\ \E i \in 1..Len(chan[HG]) : chan[HG][i].t = "sync")
\* A root load fails while a message is held: the judgement on settling is exercised.
NoFailHeld == ~(failed /\ held # <<>>)
\* A fabricated id reaches the hold.
NoForgedHeld == ~\E i \in 1..Len(held) : held[i].d = Y
==============================================================================
