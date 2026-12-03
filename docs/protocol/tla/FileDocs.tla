------------------------------- MODULE FileDocs -------------------------------
(* Block ED1 (plan docs/plans/2026-12-03-ed1-edit-any-file.md, rules ED-1 to  *)
(* ED-16; README.md, FileDocs): a person edits any text file of the project.  *)
(* Each file has its own Automerge document whose genesis is deterministic    *)
(* (ED-1): one change of the actor aF, seq 1, deps [], holding the file's text;*)
(* its documentId is a hash of that change. Opening a file imports the genesis *)
(* locally and shares nothing (ED-2); the first change publishes it: Go claims *)
(* the path (ClaimText), the node is written in the index G, then the document *)
(* is announced (ED-3). The admitted set is root ∪ G ∪ {text nodes of G} (ED-4).*)
(*                                                                           *)
(* The trap it closes (ED-6): a receiver whose admitted set is already known   *)
(* (root and G read) drops a sync for a file document whose node it has not   *)
(* read yet (AH-2, #not-admitted, spec §9.4). The sender's first message for a *)
(* document carries heads and no change (sync.rs generate_sync_message: no    *)
(* changes before the peer's have/need is known) and then stays quiet (in     *)
(* flight, heads unchanged), so the receiver must pull once its set grows.    *)
(*                                                                           *)
(* Three devices A, B, C, each with its person's disk (a plain path P and the *)
(* homonym's suffixed path P2, ADR 0023), Go's ownership of a path and its    *)
(* recorded content (the disk hash Go last wrote or acknowledged, ED-7), one   *)
(* ordered stream per direction for file documents, and the index G. A        *)
(* hostile writer Z sends B forged messages (ED-5). Text is a set of atoms:  *)
(* an atom is a piece of content a person wrote (in the editor or on disk), a *)
(* merge is a union; no byte lost means no atom vanishes.                     *)
EXTENDS Naturals, FiniteSets, Sequences

CONSTANTS A, B, C,      \* the devices (B always; C in the three-device configurations)
          Devs,         \* the devices present: {A, B, C}, or {A, B} where a property is local to a device
          LinkAB,       \* A and B connect directly (FALSE: they reach each other only through C)
          Z,            \* the hostile writer (a member that writes; it sends only to B)
          AF,           \* the file-genesis actor BLAKE3("inkwell/file-actor/v1" ‖ ProjectID)[:16]
          P, P2,        \* the file's path and the homonym's suffixed name (ADR 0023)
          P3,           \* her own file's suffixed name after « Prendre la leur » (ED-14)
          NoPath,       \* a document not projected on this device
          HasI1, HasI2, \* devices whose person's disk holds content I1 (resp. I2) at P at the start
          Readers,      \* devices with the reader role at the start (ED-11)
          PromoteDevs,  \* readers that may become writers (a role change)
          EditDevs,     \* devices whose person types in the editor (at most MaxEdits times)
          OutDevs,      \* devices whose person edits the file outside the app (at most MaxOut times)
          MaxEdits, MaxOut,
          MaxForge,     \* messages Z forges per run (0: no hostile writer)
          QMax          \* frames in flight per direction

ASSUME A \in Devs /\ B \in Devs /\ Devs \subseteq {A, B, C}
Links == {l \in Devs \X Devs : l[1] # l[2] /\ (LinkAB \/ {l[1], l[2]} # {A, B})}   \* <<sender, receiver>>
Paths == {P, P2, P3}

\* Atoms: <<kind, owner, n>>, one shape so that TLC compares them.
I1x == <<"i", AF, 1>>
I2x == <<"i", AF, 2>>
InitTexts == {{I1x}, {I2x}}
InitText(d) == IF d \in HasI1 THEN {I1x} ELSE IF d \in HasI2 THEN {I2x} ELSE {}
EditAtom(d, k) == <<"e", d, k>>
OutAtom(d, k)  == <<"o", d, k>>
RivalAtom == <<"r", Z, 1>>
YAtom == <<"y", Z, 0>>
Atoms == {I1x, I2x, RivalAtom, YAtom}
         \cup {EditAtom(d, k) : d \in Devs, k \in 1..MaxEdits}
         \cup {OutAtom(d, k) : d \in Devs, k \in 1..MaxOut}

\* A change: actor, seq, the atoms it adds, and whether its deps are [] (a root).
MaxSeq == MaxEdits + MaxOut + 2
Changes == [a : Devs \cup {AF, Z}, s : 1..MaxSeq, x : SUBSET Atoms, root : BOOLEAN]

\* ED-1: the genesis of the file whose text is t, as device d builds it. Its
\* documentId is the hash of this change: the record itself stands for it.
GenActor(d) == AF
Gen(d, t) == [a |-> GenActor(d), s |-> 1, x |-> t, root |-> TRUE]
Files == {Gen(d, t) : d \in Devs, t \in InitTexts}
\* A documentId no node names (Z fabricates it), and a rival genesis of a real file.
Y == [a |-> Z, s |-> 1, x |-> {YAtom}, root |-> TRUE]
Rival == [a |-> Z, s |-> 1, x |-> {RivalAtom}, root |-> TRUE]
Victim == Gen(A, {I1x})
DocIds == Files \cup {Y}
\* ED-13 scope: every run stays within the bounds (256 published text nodes; 8 Mi
\* characters, sizes being abstract here: an atom is any amount of text). Past a
\* bound the file opens read-only with a banner; vitest ED-ADM-* tests that, not
\* this model.
ASSUME Cardinality(Files) <= 256

Msgs == [d : DocIds, heads : SUBSET Changes, chg : SUBSET Changes]

Absent == [ex |-> FALSE, t |-> {}]
File(t) == [ex |-> TRUE, t |-> t]
Disks == [ex : BOOLEAN, t : SUBSET Atoms]

VARIABLES
  disk,    \* disk[d][q]: the person's file at q on device d
  own,     \* own[d][q]: Go owns q (claimed, or written for a node by the tree)
  rec,     \* rec[d][q]: the content Go recorded for q (its last write or acknowledged read)
  at,      \* at[d][f]: the path where d projects f, or NoPath
  mine,    \* mine[d]: {f} once d claimed its person's own file at P as document f
  told,    \* told[d]: the banner « which to keep » was raised on d (ED-14, decision 6)
  doc,     \* doc[d][f]: the changes of f that d holds
  G,       \* G[d]: the nodes (file documentIds) of the index d has read
  sync,    \* sync[d]: documents d's repo synchronizes with its peers (a DocSynchronizer)
  opened,  \* opened[d]: {f} once d's person opened her own file at P (genesis imported)
  read,    \* read[d]: the text of P that d last read into the opened document
  stage,   \* stage[d]: publication of the opened file (ED-3): "idle", "claim", "node"
  chan,    \* chan[l]: sync frames in flight on l (file documents)
  zchan,   \* Z's frames in flight to B
  lk,      \* lk[l][f]: l[1]'s sync session for f with l[2]: "idle", "wait" (sent, not heard), "open"
  hh,      \* hh[l][f]: the heads l[1] sent l[2] in its last message for f
  nEd, nOut, forges,                     \* bounded, unfair events
  got,     \* ghost: got[d] = documents d accepted from a peer
  wrote,   \* ghost: wrote[d] = nodes d wrote in G
  drop, ren, cfail, rival,               \* ghosts for the witnesses
  rd,      \* rd: the devices that are readers now (Readers, less the promoted ones)
  div,     \* div[d][q]: q holds a reader's outside edit, not shared (ED-17, banner « diverged »)
  kept,    \* kept[d][q]: « Garder la mienne (non partagée) » chosen: q stops following its document
  took,    \* took[d]: « Prendre la leur » done on d (ED-14)
  disc,    \* ghost: disc[d] = atoms her « Restaurer la version partagée » discarded (her choice)
  shr,     \* ghost: shr[d] = atoms made as a reader that she chose to share once a writer
  rmade    \* ghost: rmade[d] = atoms d's person wrote outside the app while a reader

pv == <<disk, own, rec, at, mine, told>>
dv == <<doc, G, sync, opened, read, stage>>
syncState == <<lk, hh>>
cnt == <<nEd, nOut, forges>>
ghosts == <<got, wrote, drop, ren, cfail, rival>>
xv == <<rd, div, kept, took, disc, shr, rmade>>
vars == <<pv, dv, chan, zchan, syncState, cnt, ghosts, xv>>

PerDoc(init) == [l \in Links |-> [f \in Files |-> init]]

TypeOK ==
  /\ disk \in [Devs -> [Paths -> Disks]]
  /\ own \in [Devs -> [Paths -> BOOLEAN]]
  /\ rec \in [Devs -> [Paths -> Disks]]
  /\ at \in [Devs -> [Files -> Paths \cup {NoPath}]]
  /\ \A d \in Devs : mine[d] \subseteq Files /\ Cardinality(mine[d]) <= 1
  /\ told \in [Devs -> BOOLEAN]
  /\ doc \in [Devs -> [DocIds -> SUBSET Changes]]
  /\ G \in [Devs -> SUBSET Files]
  /\ sync \in [Devs -> SUBSET Files]
  /\ \A d \in Devs : opened[d] \subseteq Files /\ Cardinality(opened[d]) <= 1
  /\ read \in [Devs -> SUBSET Atoms]
  /\ stage \in [Devs -> {"idle", "claim", "node"}]
  /\ \A l \in Links : chan[l] \in Seq(Msgs) /\ Len(chan[l]) <= QMax
  /\ zchan \in Seq(Msgs) /\ Len(zchan) <= QMax
  /\ lk \in [Links -> [Files -> {"idle", "wait", "open"}]]
  /\ hh \in [Links -> [Files -> SUBSET Changes]]
  /\ nEd \in [Devs -> 0..MaxEdits] /\ nOut \in [Devs -> 0..MaxOut] /\ forges \in 0..MaxForge
  /\ got \in [Devs -> SUBSET DocIds] /\ wrote \in [Devs -> SUBSET Files]
  /\ {drop, ren, cfail, rival} \subseteq BOOLEAN
  /\ rd \subseteq Devs
  /\ div \in [Devs -> [Paths -> BOOLEAN]] /\ kept \in [Devs -> [Paths -> BOOLEAN]]
  /\ took \in [Devs -> BOOLEAN]
  /\ disc \in [Devs -> SUBSET Atoms] /\ shr \in [Devs -> SUBSET Atoms] /\ rmade \in [Devs -> SUBSET Atoms]

Init ==
  /\ disk = [d \in Devs |-> [q \in Paths |->
               IF q = P /\ InitText(d) # {} THEN File(InitText(d)) ELSE Absent]]
  /\ own = [d \in Devs |-> [q \in Paths |-> FALSE]]
  /\ rec = [d \in Devs |-> [q \in Paths |-> Absent]]
  /\ at = [d \in Devs |-> [f \in Files |-> NoPath]]
  /\ mine = [d \in Devs |-> {}]
  /\ told = [d \in Devs |-> FALSE]
  /\ doc = [d \in Devs |-> [f \in DocIds |-> {}]]
  /\ G = [d \in Devs |-> {}]
  /\ sync = [d \in Devs |-> {}]
  /\ opened = [d \in Devs |-> {}]
  /\ read = [d \in Devs |-> {}]
  /\ stage = [d \in Devs |-> "idle"]
  /\ chan = [l \in Links |-> <<>>]
  /\ zchan = <<>>
  /\ lk = PerDoc("idle") /\ hh = PerDoc({})
  /\ nEd = [d \in Devs |-> 0] /\ nOut = [d \in Devs |-> 0] /\ forges = 0
  /\ got = [d \in Devs |-> {}] /\ wrote = [d \in Devs |-> {}]
  /\ drop = FALSE /\ ren = FALSE /\ cfail = FALSE /\ rival = FALSE
  /\ rd = Readers
  /\ div = [d \in Devs |-> [q \in Paths |-> FALSE]] /\ kept = [d \in Devs |-> [q \in Paths |-> FALSE]]
  /\ took = [d \in Devs |-> FALSE]
  /\ disc = [d \in Devs |-> {}] /\ shr = [d \in Devs |-> {}] /\ rmade = [d \in Devs |-> {}]

------------------------------------------------------------------------------
\* Documents and text.

Text(S) == UNION {c.x : c \in S}
Loaded(d, f) == f \in doc[d][f]                 \* d holds f's genesis (the handle is ready)
NextSeq(S, a) == 1 + Cardinality({c \in S : c.a = a})
\* Automerge refuses a change whose (actor, seq) is taken by another change.
Clash(S, c) == \E c2 \in S : c2.a = c.a /\ c2.s = c.s /\ c2 # c
Apply(S, cs) == S \cup {c \in cs : ~Clash(S, c)}

\* ED-1: a change after the genesis carries the device's own actor.
EdActor(d) == d
NewChange(d, S, xs) == [a |-> EdActor(d), s |-> NextSeq(S, EdActor(d)), x |-> xs, root |-> FALSE]
\* B1 (ED-8, ED-15): what the disk holds beyond the document becomes a change of d.
MergeIn(d, S, t) == IF t \subseteq Text(S) THEN S ELSE S \cup {NewChange(d, S, t \ Text(S))}

------------------------------------------------------------------------------
\* Admission (ED-4, spec §4.10, §9.4 step 2) and the anchor (ED-5). The names
\* below are those the mutants override (README.md, FileDocs mutants).

\* ED-4: the admitted set holds the text nodes of G (root and G are known from the start).
Admitted(d, f) == f \in G[d]
\* ED-5: a change with deps [] is accepted only if it is the document's own genesis.
AnchorOK(f, cs) == \A c \in cs : c.root => c = f
\* ED-2: opening imports the genesis locally and writes nothing to G.
OnOpen(d, f) == UNCHANGED <<G, sync, wrote>>
\* ED-3: the claim succeeds only if the file is unchanged since it was read.
ClaimOK(d) == disk[d][P].t = read[d]
\* ED-3: the node is written only after the claim succeeded.
NodeDue(d) == stage[d] = "node"
\* ED-6: when the admitted set grows, the device finds each newly admitted document.
PullOnGrowth == TRUE
\* ED-7: the tree (Go's ownership and projection of a node's path) comes after the document is complete.
Complete(d, f) == Loaded(d, f)
\* ED-7: Go writes an owned path only when its disk content is the recorded one.
HashOK(d, q) == disk[d][q] = rec[d][q]
\* ED-11: a reader never changes a document.
CanWrite(d) == d \notin rd
\* ED-8, ED-17: an outside edit is merged only by a writer, and never one made
\* as a reader (diverged): that one is shared only by her choice (Share).
MergeOK(d, q) == CanWrite(d) /\ ~div[d][q]
\* ED-14 « Prendre la leur »: both files unchanged since Go recorded them.
SwapOK(d) == disk[d][P] = rec[d][P] /\ disk[d][P2] = rec[d][P2]

\* ADR 0023 homonyms with ED-14 (decision 6): the node that keeps the plain
\* name P on d. The person's own file keeps P: her claimed document, or her
\* file not adopted (an adoptable one is claimed in place, ED-15). Otherwise
\* the smallest id keeps P.
TxtRank(t) == IF t = {I1x} THEN 1 ELSE 2
ActRank(a) == CASE a = AF -> 0 [] a = A -> 1 [] a = B -> 2 [] OTHER -> 3
Rank(f) == 10 * TxtRank(f.x) + ActRank(f.a)
Min(S) == CHOOSE f \in S : \A g \in S : Rank(f) <= Rank(g)
UserFile(d) == disk[d][P].ex /\ ~own[d][P]          \* her own file, not adopted
OwnHeld(d) == mine[d] # {} \/ UserFile(d)           \* P is her own file
Keeper(d) == IF mine[d] # {} THEN mine[d] ELSE IF UserFile(d) THEN {} ELSE {Min(G[d])}
\* After « Prendre la leur » her document goes to P3 and the other node to P.
Want(d, f) ==
  IF took[d] THEN (IF f \in mine[d] THEN P3 ELSE P)
  ELSE IF f \in Keeper(d) THEN P ELSE P2
\* tree.go: a tree never takes a path that holds a file Go does not own.
Free(d, q) == ~disk[d][q].ex /\ ~own[d][q]
\* ED-14 (decision 6): suffixing a node because her own file holds P raises the banner.
Tell(d, q) == q = P2 /\ OwnHeld(d)
\* ED-15, plan §3.2: her unadopted file at P whose bytes are f's genesis is f
\* itself (same path, same bytes): it is adopted in place, never suffixed.
InPlace(d, f) == UserFile(d) /\ Gen(d, disk[d][P].t) = f

------------------------------------------------------------------------------
\* Automerge sync of file documents, reduced to what ED-6 depends on. The full
\* sync state of automerge sync.rs (have_responded, last_sent_heads,
\* their_heads, in_flight) is AdmissionHold.tla's; here, per (sender,
\* receiver, document):
\*  - a first message carries heads and no change: changes go only once the
\*    peer's heads are known (sync.rs: no `their` yet, an empty message);
\*  - after it, the sender waits ("wait") and sends nothing more while its
\*    heads are unchanged (heads_unchanged, have_responded, in_flight); a
\*    change of its heads makes it send again, heads only;
\*  - once the receiver accepts a message, it answers and both directions are
\*    "open": the answer is never dropped (its receiver announced the document,
\*    so admits it), and from then on the data between two peers that admit the
\*    document is delivered (no frame of an admitted document is lost: streams
\*    are reliable, admission only grows). Data is one atomic Transfer.

\* ED-2, ED-4: a device announces only documents it admits and synchronizes.
Shared(n) == sync[n] \cap G[n]

Send(n, r, f) ==
  LET l == <<n, r>> IN
  /\ f \in Shared(n)
  /\ \/ lk[l][f] = "idle"
     \/ lk[l][f] = "wait" /\ hh[l][f] # doc[n][f]
  /\ Len(chan[l]) < QMax
  /\ chan' = [chan EXCEPT ![l] = Append(@, [d |-> f, heads |-> doc[n][f], chg |-> {}])]
  /\ lk' = [lk EXCEPT ![l][f] = "wait"]
  /\ hh' = [hh EXCEPT ![l][f] = doc[n][f]]
  /\ UNCHANGED <<pv, dv, zchan, cnt, ghosts, xv>>

\* r receives from s, in stream order. Its admitted set is known (AH-5): a
\* document it does not admit is dropped for good (AH-2, #not-admitted); a
\* rival genesis is refused (ED-5, #rival-genesis); otherwise the repo
\* applies the changes (and takes a handle for the document if it had none),
\* and the session opens both ways.
Receive(s, r) ==
  LET l == <<s, r>>
      rl == <<r, s>>
      m == Head(chan[l]) IN
  /\ chan[l] # <<>>
  /\ chan' = [chan EXCEPT ![l] = Tail(@)]
  /\ IF ~Admitted(r, m.d) THEN
       /\ drop' = TRUE
       /\ UNCHANGED <<doc, sync, got, lk>>
     ELSE IF ~AnchorOK(m.d, m.chg) THEN
       UNCHANGED <<doc, sync, got, lk, drop>>
     ELSE
       /\ doc' = [doc EXCEPT ![r][m.d] = Apply(@, m.chg)]
       /\ sync' = [sync EXCEPT ![r] = @ \cup {m.d}]
       /\ got' = [got EXCEPT ![r] = @ \cup {m.d}]
       /\ lk' = [lk EXCEPT ![l][m.d] = "open", ![rl][m.d] = "open"]
       /\ UNCHANGED drop
  /\ UNCHANGED <<pv, G, opened, read, stage, zchan, hh, cnt, wrote, ren, cfail, rival, xv>>

\* The data of an open session: r gets what s holds.
Transfer(s, r, f) ==
  /\ lk[<<s, r>>][f] = "open"
  /\ ~(doc[s][f] \subseteq doc[r][f])
  /\ doc' = [doc EXCEPT ![r][f] = Apply(@, doc[s][f])]
  /\ UNCHANGED <<pv, G, sync, opened, read, stage, chan, zchan, syncState, cnt, ghosts, xv>>

\* B receives Z's forged frames through the same admission and anchor checks.
ReceiveZ ==
  LET m == Head(zchan) IN
  /\ zchan # <<>>
  /\ zchan' = Tail(zchan)
  /\ IF Admitted(B, m.d) /\ AnchorOK(m.d, m.chg) THEN
       /\ doc' = [doc EXCEPT ![B][m.d] = Apply(@, m.chg)]
       /\ got' = [got EXCEPT ![B] = @ \cup {m.d}]
       /\ UNCHANGED rival
     ELSE
       /\ rival' = (rival \/ (Admitted(B, m.d) /\ ~AnchorOK(m.d, m.chg)))
       /\ UNCHANGED <<doc, got>>
  /\ UNCHANGED <<pv, G, sync, opened, read, stage, chan, syncState, cnt, wrote, drop, ren, cfail, xv>>

\* Z forges: a rival genesis of the real file (deps [], its own text), or a
\* document no node names, with a genesis of its own.
Forge ==
  /\ forges < MaxForge
  /\ Len(zchan) < QMax
  /\ \E m \in {[d |-> Victim, heads |-> {Rival}, chg |-> {Rival}],
               [d |-> Y, heads |-> {Y}, chg |-> {Y}]} :
       zchan' = Append(zchan, m)
  /\ forges' = forges + 1
  /\ UNCHANGED <<pv, dv, chan, syncState, nEd, nOut, ghosts, xv>>

\* The index G: always admitted, its own sync converges (AdmissionHold, SyncOrder);
\* here a node read by s eventually reaches r, in any order with file frames.
\* ED-6: the admitted set grows with it, and r finds each newly admitted
\* document (repo.find, or shareConfigChanged for a handle it already holds):
\* its repo starts syncing it, which sends the peers a first message. The pull
\* runs in the scope listener of G's change; a frame accepted between the two
\* is admitted already, so one step stands for both.
Pull(r, new) == IF PullOnGrowth THEN sync' = [sync EXCEPT ![r] = @ \cup new] ELSE UNCHANGED sync
Gossip(s, r) ==
  /\ ~(G[s] \subseteq G[r])
  /\ G' = [G EXCEPT ![r] = @ \cup G[s]]
  /\ Pull(r, G[s] \ G[r])
  /\ UNCHANGED <<pv, doc, opened, read, stage, chan, zchan, syncState, cnt, ghosts, xv>>

------------------------------------------------------------------------------
\* The person and her disk.

\* Import f's genesis locally (opening, or re-adoption: ED-15, a B1 merge from
\* the genesis heads, never a replacement).
Import(d, f) ==
  /\ doc' = [doc EXCEPT ![d][f] = Apply(@, {f})]
  /\ opened' = [opened EXCEPT ![d] = {f}]
  /\ read' = [read EXCEPT ![d] = disk[d][P].t]

\* ED-12, ED-2: the person clicks her own file in the sidebar; it opens
\* editable, and opening shares nothing.
OpenFile(d) ==
  /\ opened[d] = {}
  /\ UserFile(d)
  /\ disk[d][P].t \in InitTexts
  /\ Import(d, Gen(d, disk[d][P].t))
  /\ OnOpen(d, Gen(d, disk[d][P].t))
  /\ UNCHANGED <<pv, stage, chan, zchan, syncState, cnt, got, drop, ren, cfail, rival, xv>>

\* ED-15, plan §3.6: a node arrives naming her own unchanged file (same path,
\* same bytes, so the same document): it is adopted in place, then claimed.
Adopt(d) ==
  /\ opened[d] = {}
  /\ \E f \in G[d] : InPlace(d, f) /\ Import(d, f)
  /\ UNCHANGED <<pv, G, sync, stage, chan, zchan, syncState, cnt, ghosts, xv>>

\* A change typed in the editor of an editable view: a projected node, or her
\* opened file. The first change of an unpublished file starts its publication.
Edit(d) ==
  /\ CanWrite(d)
  /\ d \in EditDevs /\ nEd[d] < MaxEdits
  /\ \E f \in Files :
       /\ Loaded(d, f)
       /\ (at[d][f] # NoPath /\ f \in G[d]) \/ opened[d] = {f}
       /\ doc' = [doc EXCEPT ![d][f] = @ \cup {NewChange(d, @, {EditAtom(d, nEd[d] + 1)})}]
       /\ stage' = [stage EXCEPT ![d] =
                     IF @ = "idle" /\ f \notin G[d] /\ mine[d] # {f} THEN "claim" ELSE @]
  /\ nEd' = [nEd EXCEPT ![d] = @ + 1]
  /\ UNCHANGED <<pv, G, sync, opened, read, chan, zchan, syncState, nOut, forges, ghosts, xv>>

\* The person edits a file outside the app: an owned path, or her opened file.
OutsideEdit(d) ==
  /\ CanWrite(d)
  /\ d \in OutDevs /\ nOut[d] < MaxOut
  /\ \E q \in Paths :
       /\ disk[d][q].ex
       /\ own[d][q] \/ (q = P /\ opened[d] # {})
       /\ disk' = [disk EXCEPT ![d][q] = File(disk[d][q].t \cup {OutAtom(d, nOut[d] + 1)})]
  /\ nOut' = [nOut EXCEPT ![d] = @ + 1]
  /\ UNCHANGED <<own, rec, at, mine, told, dv, chan, zchan, syncState, nEd, forges, ghosts, xv>>

------------------------------------------------------------------------------
\* Publication (ED-3) and projection (ED-7, ED-8, ED-14).

\* ED-3 step 1, ClaimText: Go takes her file if it is unchanged since read;
\* else the file is re-read as an outside edit and nothing is published.
\* Also the claim of an adoption in place (ED-15), once its node is in G.
Claim(d) ==
  /\ CanWrite(d)
  /\ opened[d] # {} /\ ~own[d][P] /\ disk[d][P].ex
  /\ LET f == CHOOSE x \in opened[d] : TRUE IN
     /\ stage[d] = "claim" \/ f \in G[d]
     /\ IF ClaimOK(d) THEN
          /\ own' = [own EXCEPT ![d][P] = TRUE]
          /\ rec' = [rec EXCEPT ![d][P] = disk[d][P]]
          /\ at' = [at EXCEPT ![d][f] = P]
          /\ mine' = [mine EXCEPT ![d] = {f}]
          /\ stage' = [stage EXCEPT ![d] = IF @ = "claim" THEN "node" ELSE @]
          /\ UNCHANGED <<doc, read, cfail>>
        ELSE
          /\ doc' = [doc EXCEPT ![d][f] = MergeIn(d, @, disk[d][P].t)]
          /\ read' = [read EXCEPT ![d] = disk[d][P].t]
          /\ cfail' = TRUE
          /\ UNCHANGED <<own, rec, at, mine, stage>>
  /\ UNCHANGED <<disk, told, G, sync, opened, chan, zchan, syncState, cnt, got, wrote, drop, ren, rival, xv>>

\* ED-3 step 2: the node is written in G; from now on the document is admitted
\* and announced (step 3: its changes go out, shareConfigChanged).
WriteNode(d) ==
  /\ NodeDue(d)
  /\ opened[d] # {}
  /\ LET f == CHOOSE x \in opened[d] : TRUE IN
     /\ G' = [G EXCEPT ![d] = @ \cup {f}]
     /\ wrote' = [wrote EXCEPT ![d] = @ \cup {f}]
     /\ sync' = [sync EXCEPT ![d] = @ \cup {f}]
  /\ stage' = [stage EXCEPT ![d] = IF @ = "node" THEN "idle" ELSE @]
  /\ UNCHANGED <<pv, doc, opened, read, chan, zchan, syncState, cnt, got, drop, ren, cfail, rival, xv>>

\* The tree sent to Go for a node d did not claim: Go owns its materialized
\* path and the projection writes the text there. The path is free (no file),
\* so no outside edit can come between the two: one step stands for both.
Bind(d, f) ==
  /\ f \in G[d] /\ at[d][f] = NoPath
  /\ Complete(d, f)
  /\ opened[d] # {f}                                     \* claimed instead
  /\ ~InPlace(d, f)                                      \* adopted in place instead
  /\ LET q == Want(d, f) IN
     /\ Free(d, q)
     /\ own' = [own EXCEPT ![d][q] = TRUE]
     /\ at' = [at EXCEPT ![d][f] = q]
     /\ told' = [told EXCEPT ![d] = @ \/ Tell(d, q)]
     \* Go records what it found there (nothing, as Free requires) and writes the text.
     /\ disk' = [disk EXCEPT ![d][q] = File(Text(doc[d][f]))]
     /\ rec' = [rec EXCEPT ![d][q] = File(Text(doc[d][f]))]
  /\ UNCHANGED <<mine, dv, chan, zchan, syncState, cnt, ghosts, xv>>

\* ADR 0023: a smaller id took the plain name on d; Go moves the node's file to
\* the suffixed name (a rename keeps its bytes), once any outside edit is merged.
Rename(d, g) ==
  /\ g \in G[d] /\ at[d][g] = P
  /\ Want(d, g) = P2
  /\ ~disk[d][P2].ex /\ ~own[d][P2]
  /\ disk[d][P] = rec[d][P]
  /\ disk' = [disk EXCEPT ![d][P2] = disk[d][P], ![d][P] = Absent]
  /\ rec' = [rec EXCEPT ![d][P2] = rec[d][P], ![d][P] = Absent]
  /\ own' = [own EXCEPT ![d][P2] = TRUE, ![d][P] = FALSE]
  /\ at' = [at EXCEPT ![d][g] = P2]
  /\ ren' = TRUE
  /\ UNCHANGED <<mine, told, dv, chan, zchan, syncState, cnt, got, wrote, drop, cfail, rival, xv>>

\* ED-7: the projection writes the document's text to its owned path.
Project(d, f) ==
  /\ at[d][f] # NoPath
  /\ LET q == at[d][f] IN
     /\ own[d][q]
     /\ HashOK(d, q)
     /\ disk[d][q] # File(Text(doc[d][f]))
     /\ disk' = [disk EXCEPT ![d][q] = File(Text(doc[d][f]))]
     /\ rec' = [rec EXCEPT ![d][q] = File(Text(doc[d][f]))]
  /\ UNCHANGED <<own, at, mine, told, dv, chan, zchan, syncState, cnt, ghosts, xv>>

\* ED-8 (B1, ExternalSync per node, open or closed): an outside edit is merged.
Merge(d, f) ==
  /\ at[d][f] # NoPath
  /\ LET q == at[d][f] IN
     /\ MergeOK(d, q)
     /\ own[d][q] /\ disk[d][q].ex /\ disk[d][q] # rec[d][q]
     /\ doc' = [doc EXCEPT ![d][f] = MergeIn(d, @, disk[d][q].t)]
     /\ rec' = [rec EXCEPT ![d][q] = disk[d][q]]
  /\ UNCHANGED <<disk, own, at, mine, told, G, sync, opened, read, stage, chan, zchan, syncState, cnt, ghosts, xv>>

------------------------------------------------------------------------------
\* ED-17 (a reader's outside edit), the role change, and ED-14 « Prendre la leur ».

\* ED-17: a reader edits a projected file outside the app. Never merged (ED-11),
\* never overwritten (ED-7's hash check): the file is marked as diverged.
ReaderOutside(d) ==
  /\ d \in rd
  /\ d \in OutDevs /\ nOut[d] < MaxOut
  /\ \E q \in Paths :
       /\ disk[d][q].ex /\ own[d][q]
       /\ disk' = [disk EXCEPT ![d][q] = File(disk[d][q].t \cup {OutAtom(d, nOut[d] + 1)})]
       /\ div' = [div EXCEPT ![d][q] = TRUE]
  /\ nOut' = [nOut EXCEPT ![d] = @ + 1]
  /\ rmade' = [rmade EXCEPT ![d] = @ \cup {OutAtom(d, nOut[d] + 1)}]
  /\ UNCHANGED <<own, rec, at, mine, told, dv, chan, zchan, syncState, nEd, forges, ghosts,
                 rd, kept, took, disc, shr>>

\* « Restaurer la version partagée »: her edit is acknowledged and dropped by her
\* choice, and the document is projected again.
Restore(d, f) ==
  /\ at[d][f] # NoPath
  /\ LET q == at[d][f] IN
     /\ div[d][q] /\ own[d][q]
     /\ disc' = [disc EXCEPT ![d] = @ \cup (disk[d][q].t \ Text(doc[d][f]))]
     /\ disk' = [disk EXCEPT ![d][q] = File(Text(doc[d][f]))]
     /\ rec' = [rec EXCEPT ![d][q] = File(Text(doc[d][f]))]
     /\ div' = [div EXCEPT ![d][q] = FALSE]
     /\ kept' = [kept EXCEPT ![d][q] = FALSE]
  /\ UNCHANGED <<own, at, mine, told, dv, chan, zchan, syncState, cnt, ghosts, rd, took, shr, rmade>>

\* « Garder la mienne (non partagée) »: the path stops following its document.
Keep(d, f) ==
  /\ at[d][f] # NoPath
  /\ LET q == at[d][f] IN
     /\ div[d][q] /\ ~kept[d][q]
     /\ kept' = [kept EXCEPT ![d][q] = TRUE]
  /\ UNCHANGED <<pv, dv, chan, zchan, syncState, cnt, ghosts, rd, div, took, disc, shr, rmade>>

\* The banner is answered, one way or the other.
Decide(d, f) == at[d][f] # NoPath /\ ~kept[d][at[d][f]] /\ (Restore(d, f) \/ Keep(d, f))

\* A reader becomes a writer.
Promote(d) ==
  /\ d \in rd /\ d \in PromoteDevs
  /\ rd' = rd \ {d}
  /\ UNCHANGED <<pv, dv, chan, zchan, syncState, cnt, ghosts, div, kept, took, disc, shr, rmade>>

\* Once a writer, she may choose to share the file she kept: a merge (ED-8).
Share(d, f) ==
  /\ CanWrite(d)
  /\ at[d][f] # NoPath
  /\ LET q == at[d][f] IN
     /\ div[d][q] /\ own[d][q] /\ disk[d][q].ex
     /\ doc' = [doc EXCEPT ![d][f] = MergeIn(d, @, disk[d][q].t)]
     /\ rec' = [rec EXCEPT ![d][q] = disk[d][q]]
     /\ shr' = [shr EXCEPT ![d] = @ \cup (disk[d][q].t \cap rmade[d])]
     /\ div' = [div EXCEPT ![d][q] = FALSE]
     /\ kept' = [kept EXCEPT ![d][q] = FALSE]
  /\ UNCHANGED <<disk, own, at, mine, told, G, sync, opened, read, stage, chan, zchan, syncState, cnt, ghosts,
                 rd, took, disc, rmade>>

\* ED-14 « Prendre la leur »: her claimed file (at P) and the winning node (at P2)
\* swap; her file goes to P3. Each move is a Go rename under the hash check.
SwapMove(d, f, g) ==
  /\ disk' = [disk EXCEPT ![d][P3] = disk[d][P], ![d][P] = disk[d][P2], ![d][P2] = Absent]
  /\ rec' = [rec EXCEPT ![d][P3] = rec[d][P], ![d][P] = rec[d][P2], ![d][P2] = Absent]
TakeTheirs(d) ==
  /\ d \in EditDevs /\ told[d] /\ ~took[d]
  /\ \E f, g \in Files :
       /\ mine[d] = {f} /\ at[d][f] = P /\ at[d][g] = P2
       /\ SwapOK(d)
       /\ ~disk[d][P3].ex /\ ~own[d][P3]
       /\ SwapMove(d, f, g)
       /\ own' = [own EXCEPT ![d][P3] = TRUE, ![d][P2] = FALSE]
       /\ at' = [at EXCEPT ![d][f] = P3, ![d][g] = P]
  /\ took' = [took EXCEPT ![d] = TRUE]
  /\ UNCHANGED <<mine, told, dv, chan, zchan, syncState, cnt, ghosts, rd, div, kept, disc, shr, rmade>>

\* ED-14 « Prendre la leur » on her file never adopted (integrator, 2026-12-03): it
\* is never shared and never destroyed. Go moves it aside to a local, unshared
\* suffixed name (P3, not owned: nothing projects there), then the winning node's
\* file moves from P2 to P, under the hash check. Not while her own publication runs.
\* Her open view of that file closes with the move (else her next change would
\* start a publication of a path that is no longer hers: Converges fails).
LocalMove(d, g) ==
  /\ disk' = [disk EXCEPT ![d][P3] = disk[d][P], ![d][P] = disk[d][P2], ![d][P2] = Absent]
  /\ rec' = [rec EXCEPT ![d][P] = rec[d][P2], ![d][P2] = Absent]
TakeTheirsLocal(d) ==
  /\ d \in EditDevs /\ told[d] /\ ~took[d]
  /\ mine[d] = {} /\ UserFile(d) /\ stage[d] = "idle"
  /\ \E g \in Files :
       /\ at[d][g] = P2
       /\ disk[d][P2] = rec[d][P2]
       /\ ~disk[d][P3].ex /\ ~own[d][P3]
       /\ LocalMove(d, g)
       /\ own' = [own EXCEPT ![d][P] = TRUE, ![d][P2] = FALSE]
       /\ at' = [at EXCEPT ![d][g] = P]
  /\ took' = [took EXCEPT ![d] = TRUE]
  /\ opened' = [opened EXCEPT ![d] = {}]
  /\ UNCHANGED <<mine, told, doc, G, sync, read, stage, chan, zchan, syncState, cnt, ghosts,
                 rd, div, kept, disc, shr, rmade>>

Next ==
  \/ \E l \in Links, f \in Files : Send(l[1], l[2], f) \/ Transfer(l[1], l[2], f)
  \/ \E l \in Links : Receive(l[1], l[2]) \/ Gossip(l[1], l[2])
  \/ ReceiveZ \/ Forge
  \/ \E d \in Devs :
       \/ OpenFile(d) \/ Adopt(d) \/ Edit(d) \/ OutsideEdit(d) \/ Claim(d) \/ WriteNode(d)
       \/ ReaderOutside(d) \/ Promote(d) \/ TakeTheirs(d) \/ TakeTheirsLocal(d)
       \/ \E f \in Files : Bind(d, f) \/ Rename(d, f) \/ Project(d, f) \/ Merge(d, f)
                          \/ Restore(d, f) \/ Keep(d, f) \/ Share(d, f)

\* Opening, edits, outside edits, forgeries, promotion, « Prendre la leur » and
\* sharing a kept file are bounded and unfair; the protocol, the index's sync,
\* the pull, the publication steps, Go's work and the answer to the diverged
\* banner (either choice) are weakly fair.
Fair ==
  /\ \A l \in Links, f \in Files : WF_vars(Send(l[1], l[2], f)) /\ WF_vars(Transfer(l[1], l[2], f))
  /\ \A l \in Links : WF_vars(Receive(l[1], l[2])) /\ WF_vars(Gossip(l[1], l[2]))
  /\ WF_vars(ReceiveZ)
  /\ \A d \in Devs : WF_vars(Adopt(d)) /\ WF_vars(Claim(d)) /\ WF_vars(WriteNode(d))
  /\ \A d \in Devs, f \in Files :
       WF_vars(Bind(d, f)) /\ WF_vars(Rename(d, f))
       /\ WF_vars(Project(d, f)) /\ WF_vars(Merge(d, f)) /\ WF_vars(Decide(d, f))

Spec == Init /\ [][Next]_vars /\ Fair

------------------------------------------------------------------------------
\* Properties.

OnDisk(d) == UNION {disk[d][q].t : q \in Paths}
InDocs(d) == UNION {Text(doc[d][f]) : f \in Files}
BornAt(d) == {EditAtom(d, k) : k \in 1..nEd[d]} \cup {OutAtom(d, k) : k \in 1..nOut[d]}
Published == UNION {G[d] : d \in Devs}
Edited(f) == \E d \in Devs : \E c \in doc[d][f] : ~c.root
AllChanges(f) == UNION {doc[d][f] : d \in Devs}

\* ED-4, §4.10, §9.4 step 2: no document is accepted from a peer unless admitted.
NeverUnadmitted == \A d \in Devs : got[d] \subseteq G[d] /\ doc[d][Y] = {}

\* ED-5: the only change with deps [] in a file's document is its genesis.
AnchorOnly == \A d \in Devs, f \in Files : \A c \in doc[d][f] : c.root => c = f

\* ED-2: a node is in G only for a document someone changed, and no device
\* announces a document it has not published or admitted.
OpenSharesNothing ==
  /\ \A f \in Published : Edited(f)
  /\ \A l \in Links : \A i \in 1..Len(chan[l]) : chan[l][i].d \in G[l[1]]

\* ED-1, plan §5 « adoption is deterministic »: one document per (path, content).
OneDocPerFile == \A f, g \in Published : f.x = g.x => f = g

\* ED-1: the genesis actor never writes again, so no two changes of a document
\* share an (actor, seq): Automerge would refuse one of them, its bytes lost.
UniqueSeq ==
  \A f \in Files : \A c1, c2 \in AllChanges(f) : (c1.a = c2.a /\ c1.s = c2.s) => c1 = c2

\* ED-3: a node in G was written only by a device that claimed the file.
PublishedIsClaimed == \A d \in Devs : wrote[d] \subseteq mine[d]

\* ED-7, ED-8, ED-15 (plan §5 « no write clobbers an unacknowledged outside
\* edit », « no content is lost »): what d's person wrote is on her disk or in
\* her documents.
NoClobber == \A d \in Devs : BornAt(d) \ disc[d] \subseteq OnDisk(d) \cup InDocs(d)

\* ED-14, decision 6: her own file's bytes stay on her disk.
UserFileKept == \A d \in Devs : InitText(d) \subseteq OnDisk(d)

\* ED-14, decision 6: a node suffixed because her own file holds P raised the banner.
ToldWhenSuffixed == \A d \in Devs, f \in Files : (at[d][f] = P2 /\ OwnHeld(d)) => told[d]

\* ED-15, plan §3.2 (« two adoptions merge and never duplicate »): a device
\* never shows a document beside its own unadopted copy of that document.
NoDuplicateCopy ==
  \A d \in Devs, f \in Files : ~(UserFile(d) /\ Gen(d, disk[d][P].t) = f /\ at[d][f] # NoPath)

\* ED-7 (the tree after the document is complete): a projected file always
\* holds at least its document's genesis, never a partial document.
ProjectionComplete ==
  \A d \in Devs, f \in Files :
    (at[d][f] # NoPath /\ disk[d][at[d][f]].ex) => f.x \subseteq disk[d][at[d][f]].t

\* ED-11: a reader never publishes and none of its editor changes reaches a
\* document (rd only shrinks, so all of a reader's edits were made as a reader).
ReaderNeverPublishes ==
  \A r \in rd :
    /\ wrote[r] = {} /\ stage[r] = "idle"
    /\ \A d \in Devs, f \in Files : \A k \in 1..MaxEdits : EditAtom(r, k) \notin Text(doc[d][f])

\* ED-17: a reader's outside edit is never overwritten: on her disk unless she
\* chose « Restaurer la version partagée ».
ReaderEditKept == \A d \in Devs : rmade[d] \ disc[d] \subseteq OnDisk(d)

\* ED-17, ED-11, the role change: what she wrote outside the app as a reader is in
\* no document, on any device, unless she chose to share it once a writer.
ReaderEditNotShared ==
  \A d \in Devs : \A e \in rmade[d] \ shr[d] : \A d2 \in Devs, f \in Files : e \notin Text(doc[d2][f])

\* Plan §5 liveness (ED-3, ED-6, ED-7, ED-8): with honest devices, G, every
\* document and every owned disk path converge to the text, and every change
\* typed in an editor is published.
Settled ==
  /\ \A d \in Devs : stage[d] = "idle"
  /\ \A d1, d2 \in Devs : G[d1] = G[d2]
  /\ \A d \in Devs : \A f \in G[d] :
       /\ doc[d][f] = doc[A][f]
       /\ at[d][f] # NoPath
       \* a path she chose to keep (ED-17) no longer follows its document
       /\ ~kept[d][at[d][f]] =>
            /\ disk[d][at[d][f]] = File(Text(doc[d][f]))
            /\ rec[d][at[d][f]] = disk[d][at[d][f]]
  /\ \A d \in Devs, f \in Files : (\E c \in doc[d][f] : ~c.root) => f \in G[d]
Converges == <>[]Settled

------------------------------------------------------------------------------
\* Witnesses (anti-vacuity): invariants the sound model must violate.

\* ED-6's trap: a file document's frame dropped because its node was not read yet.
NoTrap == ~drop
\* ADR 0023: a node's file moved to the suffixed name when a smaller id arrived.
NoRename == ~ren
\* ED-3: a claim failed and the file was re-read as an outside edit.
NoClaimFail == ~cfail
\* ED-5: Z's rival genesis reached an admitted document and was refused.
NoRivalRefused == ~rival
\* ED-14: a node suffixed because of her own file, banner raised.
NoSuffixOwn == ~\E d \in Devs : told[d]
\* ED-15: a device owns, in place, a document someone else published.
NoInPlace == ~\E d \in Devs : mine[d] # {} /\ mine[d] \cap Published # {} /\ wrote[d] = {}
\* ED-17: a reader's file diverged; she restored it; she kept it; she kept it, then was promoted.
NoDiverged == ~\E d \in Devs, q \in Paths : div[d][q]
NoRestore == \A d \in Devs : disc[d] = {}
NoKept == ~\E d \in Devs, q \in Paths : kept[d][q]
NoKeptPromoted == ~\E d \in Devs, q \in Paths : kept[d][q] /\ d \notin rd
\* ED-14: « Prendre la leur » done; done on a file never adopted.
NoTook == ~\E d \in Devs : took[d]
NoTookLocal == ~\E d \in Devs : took[d] /\ mine[d] = {}
\* ED-7: a remote change waits behind an outside edit not merged yet (the hash check binds).
NoHashWait ==
  ~\E d \in Devs, f \in Files :
     /\ at[d][f] # NoPath
     /\ disk[d][at[d][f]] # rec[d][at[d][f]]
     /\ ~(Text(doc[d][f]) \subseteq disk[d][at[d][f]].t)
==============================================================================
