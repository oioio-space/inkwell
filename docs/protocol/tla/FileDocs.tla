------------------------------- MODULE FileDocs -------------------------------
(* Block ED1 (plan docs/plans/2026-12-03-ed1-edit-any-file.md, rules ED-1 to  *)
(* ED-16; README.md, FileDocs): a person edits any text file of the project.  *)
(* Each file has its own Automerge document whose genesis is deterministic    *)
(* (ED-1): one change of the actor aF, seq 1, deps [], holding the file's text;*)
(* its documentId is a hash of that change. Opening a file imports the genesis *)
(* locally and shares nothing (ED-2); the first change publishes it: Go claims *)
(* the path (ClaimText), the node is written in the index G, then the document *)
(* is attested and announced (ED-3). The admitted set is root ∪ G ∪ {text      *)
(* nodes of G} (ED-4).                                                        *)
(*                                                                           *)
(* Block FM1a (plan docs/plans/2026-12-12-fm1a-discovered-files.md, spec      *)
(* §4.10.1 rules FD-1 to FD-12, ADR 0050): a file found in the folder is       *)
(* published by any writer (Discover) through the same sequence with a free    *)
(* claim (FD-4), except where this device opted it out (FD-6); a set-aside     *)
(* file is opted out (FD-7); a webview crash between the steps is resumed from *)
(* Go's « pending » claim record, which Go marks « node written » before the    *)
(* node is written (write-ahead): a marked claim is never written again (FD-4); *)
(* a removed node is never published again, by any trigger (FD-1 condition 9). *)
(*                                                                           *)
(* Block FM1c-2a1 (plan docs/plans/2026-12-31-fm1c-files-split.md D4, spec     *)
(* §4.10.3 rules FO-1 to FO-10): ids survive a rename. A genesis carries a     *)
(* rank k; a file found with the bytes and the first path of a node now        *)
(* elsewhere takes the next rank (RankOf), its own node; it is adopted in      *)
(* place only when the node is at its path; a ranked claim cut by a crash is   *)
(* resumed by computing the ranks again (RanksTried), and a search out of      *)
(* time leaves it pending. A node may be renamed before the run (MovedAtStart) *)
(* or during it (MoveNode): then a file opened or claimed as that node is no    *)
(* longer it, the view follows the node with what she typed, and the file is    *)
(* found again at the next rank (FO-9, FO-10). Only the FileDocsRanked          *)
(* configurations have either: the others keep their state spaces.             *)
(*                                                                           *)
(* The trap it closes (ED-6): a receiver whose admitted set is already known   *)
(* (root and G read) drops a sync for a file document whose node it has not   *)
(* read yet (AH-2, #not-admitted, spec §9.4). The sender's first message for a *)
(* document carries heads and no change (sync.rs generate_sync_message: no    *)
(* changes before the peer's have/need is known) and then stays quiet (in     *)
(* flight, heads unchanged), so the receiver must pull once its set grows.    *)
(*                                                                           *)
(* Three devices A, B, C, each with its person's disk (a plain path P, the    *)
(* homonym's suffixed path P2, ADR 0023, and the aside name P3), Go's          *)
(* ownership of a path and its recorded content (the disk hash Go last wrote   *)
(* or acknowledged, ED-7), one ordered stream per direction for file           *)
(* documents, and the index G. A hostile writer Z sends B forged messages      *)
(* (ED-5). Text is a set of atoms: an atom is a piece of content a person      *)
(* wrote (in the editor or on disk), a merge is a union; no byte lost means no *)
(* atom vanishes.                                                             *)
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
          QMax,         \* frames in flight per direction
          DiscDevs,     \* FM1a: devices that discover the files of their folder ({}: ED1 only)
          OptOutDevs,   \* FM1a: devices whose person may choose « Ne pas synchroniser » (FD-6)
          ResyncDevs,   \* FM1a: devices whose person may choose « Resynchroniser » (FD-6; residual config only)
          CrashDevs,    \* FM1a: devices whose webview may crash (FD-4), at most MaxCrash times in all
          MaxCrash,
          RemoveDevs,   \* FM1a: devices that may remove a node from G (FM1c's removal, FD-4)
          FolderDevs    \* FM1a: devices whose rule on P is a folder rule that also covers P2 (FD-6, review round 2)

ASSUME A \in Devs /\ B \in Devs /\ Devs \subseteq {A, B, C}
ASSUME DiscDevs \cup OptOutDevs \cup ResyncDevs \cup CrashDevs \cup RemoveDevs \cup FolderDevs \subseteq Devs
Links == {l \in Devs \X Devs : l[1] # l[2] /\ (LinkAB \/ {l[1], l[2]} # {A, B})}   \* <<sender, receiver>>
\* FM1c-2a1. Definitions, not constants, so that the configurations written before stay as they are:
\* FileDocsRanked.cfg sets them (OneRename, AtMoved, RanksTwo). MaxRank: the ranks the model has; MovedPaths:
\* the path a node was renamed to; Moved: whether the node of I1 was renamed there, every device knowing it.
MaxRank == 1
MovedPaths == {}
Moved == FALSE
RanksTwo == 2
AtMoved == {"q"}
OneRename == TRUE
\* A rename during the run: who may rename the node at P (once), and the path it goes to.
RenameDevs == {}
LatePaths == {}
OnlyB == {B}
Paths == {P, P2, P3} \cup MovedPaths \cup LatePaths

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

\* FM1a: the texts the model can name a genesis for. Besides the initial texts, a
\* discovering device that edits its file outside the app once makes one more
\* (README, FileDocs, « Abstracted »: a file whose bytes are none of these is out
\* of the model's reach, and Settled does not ask for its discovery).
GenTexts == InitTexts \cup {InitText(d) \cup {OutAtom(d, 1)} : d \in OutDevs \cap DiscDevs \cap (HasI1 \cup HasI2)}

\* A change: actor, seq, the atoms it adds, and whether its deps are [] (a root).
MaxSeq == MaxEdits + MaxOut + 2
\* k is the genesis's rank (FO-1: the key `salt`, absent for 1); 0 on every other change.
Changes == [a : Devs \cup {AF, Z}, s : 1..MaxSeq, x : SUBSET Atoms, root : BOOLEAN, k : 0..MaxRank]

\* ED-1: the genesis of the file whose text is t, as device d builds it. Its
\* documentId is the hash of this change: the record itself stands for it.
\* The genesis's `origin` (its adoption path) is not modelled: in every
\* configuration a text lives at one path only, so it would never tell two
\* documents apart (README, FileDocs, « Abstracted »).
GenActor(d) == AF
GenAt(d, t, r) == [a |-> GenActor(d), s |-> 1, x |-> t, root |-> TRUE, k |-> r]
Files == {GenAt(d, t, r) : d \in Devs, t \in GenTexts, r \in 1..MaxRank}
\* FM1c-2a1: the nodes renamed before the run, first found at P with the text I1.
MovedAtStart == IF Moved THEN {GenAt(A, {I1x}, 1)} ELSE {}
MovedText == UNION {f.x : f \in MovedAtStart}
MovedAt == CHOOSE q \in MovedPaths : TRUE
LateAt == CHOOSE q \in LatePaths : TRUE
\* A documentId no node names (Z fabricates it), and a rival genesis of a real file.
Y == [a |-> Z, s |-> 1, x |-> {YAtom}, root |-> TRUE, k |-> 1]
Rival == [a |-> Z, s |-> 1, x |-> {RivalAtom}, root |-> TRUE, k |-> 1]
Victim == GenAt(A, {I1x}, 1)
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

\* FD-4: Go's claim record of a path: none; « pending » from the claim; marked
\* « written » just before the node is written (write-ahead, integrator's
\* decision 5); settled once the webview reports the attestation (SettleClaim);
\* « retired » when it settled with no node (a removal, or a crash between the mark
\* and the write): Go no longer owns the path and keeps the bytes it recorded.
ClaimStates == {"none", "pending", "written", "settled", "retired"}
InFlight == {"pending", "written"}
\* Ghost events, for the invariants and witnesses below.
Events == {"atnode", "refowned", "refopt", "resurrect", "resumed", "rmsettle", "resynced", "resyncaside",
           "readopted", "optrace", "released", "rmnew", "lostclaim", "rankresumed",
           "takenfor", "taken", "followed"}

VARIABLES
  disk,    \* disk[d][q]: the person's file at q on device d
  own,     \* own[d][q]: Go owns q (claimed, or written for a node by the tree)
  rec,     \* rec[d][q]: the content Go recorded for q (its last write or acknowledged read)
  at,      \* at[d][f]: the path where d projects f, or NoPath
  mine,    \* mine[d]: {f} once d claimed its person's own file as document f
  told,    \* told[d]: the banner « which to keep » was raised on d (ED-14, decision 6)
  doc,     \* doc[d][f]: the changes of f that d holds
  G,       \* G[d]: the nodes (file documentIds) of the index d has read
  sync,    \* sync[d]: documents d's repo synchronizes with its peers (a DocSynchronizer)
  opened,  \* opened[d]: {f} once d's webview holds her own file as document f (opened, or being published)
  read,    \* read[d]: the text of pq[d] that d last read into that document
  stage,   \* stage[d]: publication (ED-3, FD-4): "idle", "claim", "fclaim" (free claim), "node", "write" (marked),
           \* "attest", "return" (FD-4, FM1b-4k: no node, what she typed goes back to her file)
  chan,    \* chan[l]: sync frames in flight on l (file documents)
  zchan,   \* Z's frames in flight to B
  lk,      \* lk[l][f]: l[1]'s sync session for f with l[2]: "idle", "wait" (sent, not heard), "open"
  hh,      \* hh[l][f]: the heads l[1] sent l[2] in its last message for f
  nEd, nOut, forges,                     \* bounded, unfair events
  late,    \* late[d]: what she typed in the view since it left the document of a first edit (FM1b-4k)
  mv,      \* mv[d]: the nodes d's G shows renamed during the run (FM1c-2a1)
  got,     \* ghost: got[d] = documents d accepted from a peer
  wrote,   \* ghost: wrote[d] = nodes d wrote in G
  drop, ren, cfail, rival,               \* ghosts for the witnesses
  rd,      \* rd: the devices that are readers now (Readers, less the promoted ones)
  div,     \* div[d][q]: q holds a reader's outside edit, not shared (ED-17, banner « diverged »)
  kept,    \* kept[d][q]: « Garder la mienne (non partagée) » chosen: q stops following its document
  took,    \* took[d]: « Prendre la leur » done on d (ED-14)
  disc,    \* ghost: disc[d] = atoms her « Restaurer la version partagée » discarded (her choice)
  shr,     \* ghost: shr[d] = atoms made as a reader that she chose to share once a writer
  rmade,   \* ghost: rmade[d] = atoms d's person wrote outside the app while a reader
  optout,  \* optout[d]: paths d's opt-out store covers (FD-6), never sent
  cl,      \* cl[d][q]: Go's claim record of q (FD-4), durable
  pq,      \* pq[d]: the path of the document in opened[d] (volatile, the webview's)
  due,     \* due[d]: paths a pass is to examine (FD-3: the start, Listed, unlock, Resynchroniser, a removal)
  rmk,     \* rmk[d]: removed nodes d's G knows of (a crash may lose those of nodes d wrote: saves are debounced)
  rel,     \* ghost: rel[d] = paths a removal released on d
  gone,    \* the nodes removed from G (FM1c's removal, reached every device)
  hg,      \* ghost: hg[d] = removed nodes d's G held when they were removed (review round 2, item 3)
  found,   \* ghost: found[d] = documents d published by discovery
  priv,    \* ghost: priv[d] = atoms only d's opted-out or set-aside files held when they became private
  nCr,     \* crashes so far
  stale,   \* stale[d]: paths Go just projected that the listing may still show as not owned
  ev,      \* ghost: events seen (Events)
  exc      \* ghost: exc[d] = nodes d bound suffixed beside her opted-out file of their bytes (FD-6's exception)

pv == <<disk, own, rec, at, mine, told>>
dv == <<doc, G, sync, opened, read, stage>>
syncState == <<lk, hh>>
cnt == <<nEd, nOut, forges, mv>>
ghosts == <<got, wrote, drop, ren, cfail, rival>>
xv == <<rd, div, kept, took, disc, shr, rmade, late>>
oo == <<optout, priv>>
fx == <<cl, gone, hg, found, nCr, ev, exc>>
ps == <<due, rmk, rel>>
fv == <<oo, fx, ps, pq, stale>>
vars == <<pv, dv, chan, zchan, syncState, cnt, ghosts, xv, fv>>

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
  /\ stage \in [Devs -> {"idle", "claim", "fclaim", "node", "write", "attest", "return"}]
  /\ late \in [Devs -> SUBSET Atoms]
  /\ \A l \in Links : chan[l] \in Seq(Msgs) /\ Len(chan[l]) <= QMax
  /\ zchan \in Seq(Msgs) /\ Len(zchan) <= QMax
  /\ lk \in [Links -> [Files -> {"idle", "wait", "open"}]]
  /\ hh \in [Links -> [Files -> SUBSET Changes]]
  /\ nEd \in [Devs -> 0..MaxEdits] /\ nOut \in [Devs -> 0..MaxOut] /\ forges \in 0..MaxForge
  /\ mv \in [Devs -> SUBSET Files]
  /\ got \in [Devs -> SUBSET DocIds] /\ wrote \in [Devs -> SUBSET Files]
  /\ {drop, ren, cfail, rival} \subseteq BOOLEAN
  /\ rd \subseteq Devs
  /\ div \in [Devs -> [Paths -> BOOLEAN]] /\ kept \in [Devs -> [Paths -> BOOLEAN]]
  /\ took \in [Devs -> BOOLEAN]
  /\ disc \in [Devs -> SUBSET Atoms] /\ shr \in [Devs -> SUBSET Atoms] /\ rmade \in [Devs -> SUBSET Atoms]
  /\ optout \in [Devs -> SUBSET Paths] /\ cl \in [Devs -> [Paths -> ClaimStates]]
  /\ pq \in [Devs -> Paths] /\ gone \subseteq Files /\ hg \in [Devs -> SUBSET Files]
  /\ due \in [Devs -> SUBSET Paths] /\ rmk \in [Devs -> SUBSET Files] /\ rel \in [Devs -> SUBSET Paths]
  /\ found \in [Devs -> SUBSET Files] /\ priv \in [Devs -> SUBSET Atoms]
  /\ nCr \in 0..MaxCrash /\ stale \in [Devs -> SUBSET Paths] /\ ev \subseteq Events
  /\ exc \in [Devs -> SUBSET Files]

Init ==
  /\ disk = [d \in Devs |-> [q \in Paths |->
               IF q = P /\ InitText(d) # {} THEN File(InitText(d))
               ELSE IF q \in MovedPaths THEN File(MovedText) ELSE Absent]]
  /\ own = [d \in Devs |-> [q \in Paths |-> q \in MovedPaths]]
  /\ rec = [d \in Devs |-> [q \in Paths |-> IF q \in MovedPaths THEN File(MovedText) ELSE Absent]]
  /\ at = [d \in Devs |-> [f \in Files |-> IF f \in MovedAtStart THEN MovedAt ELSE NoPath]]
  /\ mine = [d \in Devs |-> {}]
  /\ told = [d \in Devs |-> FALSE]
  /\ doc = [d \in Devs |-> [f \in DocIds |-> IF f \in MovedAtStart THEN {f} ELSE {}]]
  /\ G = [d \in Devs |-> MovedAtStart]
  /\ sync = [d \in Devs |-> MovedAtStart]
  /\ opened = [d \in Devs |-> {}]
  /\ read = [d \in Devs |-> {}]
  /\ stage = [d \in Devs |-> "idle"]
  /\ chan = [l \in Links |-> <<>>]
  /\ zchan = <<>>
  /\ lk = PerDoc("idle") /\ hh = PerDoc({})
  /\ nEd = [d \in Devs |-> 0] /\ nOut = [d \in Devs |-> 0] /\ forges = 0
  /\ mv = [d \in Devs |-> {}]
  /\ got = [d \in Devs |-> {}] /\ wrote = [d \in Devs |-> {}]
  /\ drop = FALSE /\ ren = FALSE /\ cfail = FALSE /\ rival = FALSE
  /\ rd = Readers
  /\ div = [d \in Devs |-> [q \in Paths |-> FALSE]] /\ kept = [d \in Devs |-> [q \in Paths |-> FALSE]]
  /\ took = [d \in Devs |-> FALSE]
  /\ disc = [d \in Devs |-> {}] /\ shr = [d \in Devs |-> {}] /\ rmade = [d \in Devs |-> {}]
  /\ optout = [d \in Devs |-> {}] /\ cl = [d \in Devs |-> [q \in Paths |-> "none"]]
  /\ pq = [d \in Devs |-> P] /\ gone = {} /\ hg = [d \in Devs |-> {}]
  /\ due = [d \in Devs |-> IF d \in DiscDevs THEN Paths ELSE {}]   \* the first pass, once G is read
  /\ rmk = [d \in Devs |-> {}] /\ rel = [d \in Devs |-> {}]
  /\ found = [d \in Devs |-> {}] /\ priv = [d \in Devs |-> {}]
  /\ late = [d \in Devs |-> {}]
  /\ nCr = 0 /\ stale = [d \in Devs |-> {}] /\ ev = {} /\ exc = [d \in Devs |-> {}]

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
NewChange(d, S, xs) == [a |-> EdActor(d), s |-> NextSeq(S, EdActor(d)), x |-> xs, root |-> FALSE, k |-> 0]
\* B1 (ED-8, ED-15): what the disk holds beyond the document becomes a change of d.
MergeIn(d, S, t) == IF t \subseteq Text(S) THEN S ELSE S \cup {NewChange(d, S, t \ Text(S))}

\* FO-2 (FM1c-2a1): the rank of the file found at P holding t, the one helper of discovery, opening, the
\* bounds and resumption: the smallest whose genesis no node of d's G now elsewhere has.
Away(d) == MovedAtStart \cup mv[d]
Elsewhere(d, t, r) == GenAt(d, t, r) \in G[d] \cap Away(d)
RankOf(d, t) == IF \E r \in 1..MaxRank : ~Elsewhere(d, t, r)
                THEN CHOOSE r \in 1..MaxRank : /\ ~Elsewhere(d, t, r)
                                               /\ \A j \in 1..(r - 1) : Elsewhere(d, t, j)
                ELSE MaxRank
Gen(d, t) == GenAt(d, t, RankOf(d, t))
\* FO-4: what opening takes a file at P holding t for, and what is adopted in place: the node at this path
\* (rank by rank, one now elsewhere is another file), never one whose genesis merely has the same bytes.
AdoptGen(d, t) == Gen(d, t)
\* FO-7: the ranks a resumption computes again, in order, until one gives the claimed document.
RanksTried == 1..MaxRank
\* FO-2 (FM1b-4k): the document of an open file goes past the node G shows removed too (with one rank, as before).
OpenGen(d, t) ==
  LET free == {r \in 1..MaxRank : ~Elsewhere(d, t, r) /\ GenAt(d, t, r) \notin hg[d] \ G[d]} IN
  IF free = {} THEN AdoptGen(d, t) ELSE GenAt(d, t, CHOOSE r \in free : \A q \in free : r <= q)
\* FO-10: right before the node is written, and at each resumption, the claimed document is judged again: G has its
\* node elsewhere, and this device did not write it: another file's.
TakenAway(d, f) == f \in G[d] \cap mv[d] /\ f \notin wrote[d]
JudgedAgain(d, f) == TakenAway(d, f)
\* FO-4, FO-9: an open file whose document became the node of another path is never claimed for it.
ClaimsHere(d, f) == f \notin mv[d]
\* FO-9: what she typed stays in that document, which her view follows; it never goes back to the file.
FollowKeeps == TRUE
\* FO-3, FO-7: a resumption out of time leaves the claim pending, for the next pass; it never ends it.
TimeoutEnds == FALSE

\* What other devices hold: their disks and every document anywhere.
AllDocText == UNION {Text(doc[x][f]) : x \in Devs, f \in Files}
Others(d) == UNION {UNION {disk[x][q].t : q \in Paths} : x \in Devs \ {d}} \cup AllDocText
\* The same, less d's documents fs (those an opt-out is about to remove).
SharedElse(d, fs) ==
  UNION {UNION {disk[x][q].t : q \in Paths} : x \in Devs \ {d}}
  \cup UNION {Text(doc[x][f]) : x \in Devs \ {d}, f \in Files}
  \cup UNION {Text(doc[d][f]) : f \in Files \ fs}
NonRoot(S) == UNION {c.x : c \in {c2 \in S : ~c2.root}}

\* FD-6 (decision 1): d's unpublished documents: held in its repo, in no node of
\* its G (nor removed), and bound to no path (no claim in flight). In the model
\* each is of her file at P: OpenFile opens P only, and a discovered file is
\* imported only once claimed (README, FileDocs, « Abstracted »).
Unpub(d) == {f \in Files : f \notin G[d] \cup gone /\ at[d][f] = NoPath /\ doc[d][f] # {}}
Behind(d, q) == IF q = P THEN Unpub(d) ELSE {}
\* Review round 2, item 1: what goes to her file q. A document that holds only
\* its genesis holds nothing she typed: it is dropped, nothing written. Each
\* other one first takes in the disk's current bytes (ED-8, B1: MergeIn), and Go
\* writes the merged text under ED-7's hash check against those bytes; if her
\* editor saved in between, Go reads again and the merge is redone, so the loop
\* ends with the last bytes merged: one step stands for it (README, « Abstracted »).
Typed(d, fs) == {f \in fs : NonRoot(doc[d][f]) # {}}
Flushed(d, q, fs) ==
  LET ks == Typed(d, fs)
      t == UNION {Text(MergeIn(d, doc[d][f], disk[d][q].t)) : f \in ks} IN
  IF ks = {} \/ t = disk[d][q].t THEN disk[d][q] ELSE File(t)
Dropped(d, fs) == [doc EXCEPT ![d] = [g \in DocIds |-> IF g \in fs THEN {} ELSE doc[d][g]]]


\* FM1b-4k (FD-4, « Retour au fichier »): with LateKeys, a return to the file is two steps, its reading of the document
\* and its end, and she may type between them (TypeLate). Every configuration written before has it FALSE: one step.
LateKeys == FALSE
LateTyping == TRUE
\* FD-4: the view left the document in the step that read it, so what she types then is the view's own, and stays so.
LateKept == TRUE
\* FD-1, FD-4: the first change of a document no node of G names starts a publication, or its return to the file: G
\* as it is, never what it once held.
Starts(d, f) == f \notin G[d]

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
ClaimOK(d) == disk[d][pq[d]].t = read[d]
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

\* FM1a. FD-2: only a writer discovers.
CanDiscover(d) == d \in DiscDevs /\ CanWrite(d)
\* FD-1 condition 4: the pass reads the opt-out store as the listing shows it
\* (read without p.mu: a rule just set may not show yet, stale).
OptOutSeen(d, q) == q \notin optout[d] \/ q \in stale[d]
\* FD-4, FD-6: under p.mu, Go refuses to claim a path its opt-out store covers.
OptOutOK(d, q) == q \notin optout[d]
\* FD-4: under p.mu, the free claim refuses a path Go already owns.
FreeOK(d, q) == ~own[d][q]
\* FD-6: under p.mu, Go refuses to opt out a path it owns (published, IG-5).
OptOutAllowed(d, q) == ~own[d][q]
\* Plan §3.2, integrator's G2: the opt-out is a job of FileDocs' queue; it waits
\* for a publication of that file in flight (claim requested, not yet settled or
\* refused), and never aborts it.
OptOutWaitsFor(d, q) == ~(stage[d] \in {"claim", "fclaim", "return"} /\ pq[d] = q)
\* FD-6 (integrator's decision 1): an opt-out, and any abandoned or refused
\* publication, first writes the text of every unpublished document of that file
\* to her disk file, then removes that document from the repo.
DropsDocs == TRUE
\* FD-6 (decision 3): under p.mu, the tree never materializes a node at a path the
\* opt-out store covers; it goes to the suffixed name.
TreeAvoids(d, q) == q \notin optout[d]
\* FD-6 (review round 2, item 2): the paths a rule set on q covers. A folder rule
\* on P (FolderDevs) also covers the suffixed name P2: the node then has no name
\* on d (Want is NoPath); it stays in G, unwritten, listed in FD-8's banner.
Rule(d, q) == IF d \in FolderDevs /\ q \in {P, P2} THEN {P, P2} ELSE {q}
\* FD-12 (decision 2): Listed also fires on a size or date change of a listed file
\* Go does not own (metadata only, WR-4 holds).
MetaListed == TRUE
\* FD-1 condition 9, FD-4 (integrator's G4): the pass never publishes the genesis
\* of a node its G removed, nor a path Go retired with its bytes unchanged...
\* Go's durable record (G's history may be lost in a crash): under p.mu, Go
\* refuses a first-change or free claim of a path it retired whose bytes are
\* still those it recorded (the listing shows it, so the pass skips it too).
RetiredOK(d, q) == ~(cl[d][q] = "retired" /\ disk[d][q] = rec[d][q])
NotRemoved(d, q) == Gen(d, disk[d][q].t) \notin rmk[d] /\ RetiredOK(d, q)
\* ... and the node write checks it again against its G (a removal may arrive
\* after the pass).
WriteOK(d, f) == f \notin rmk[d]
\* FD-1 condition 9: every node's nominal path is P (genesis origin, abstracted).
NodeAt(d, q) == q = P /\ G[d] \ Away(d) # {}
NoNodeAt(d, q) == ~NodeAt(d, q)
\* FD-1 condition 2 as the listing shows it: not owned, or projected so recently
\* that the listing (read without p.mu) may not show the record yet.
ListedFree(d, q) == ~own[d][q] \/ q \in stale[d]
\* FD-6, decision 2: her opened file at an opted-out path is read-only.
EditOK(d, f) == opened[d] = {f} => pq[d] \notin optout[d]
\* FD-7, IG-5 (« un renommage applique la règle au nouveau chemin »): setting her
\* file aside opts out the aside name, in the same Go operation.
AsideRule(d) == (optout[d] \ {P}) \cup {P3}
\* FD-4: only a claim in flight (pending, or marked written) is resumed.
ResumeOK(d, q) == cl[d][q] \in InFlight
\* FD-4 (integrator's decision 5, write-ahead): a resumed claim writes its node
\* only if Go never marked it written; G's history is not read (G's saves are
\* debounced, so a crash may lose a node written and then removed).
NodeWritable(d, q) == cl[d][q] = "pending"
\* FD-4, « one sequence » (spec §4.10.1, Publication): the claim of a first edit
\* is pending until attested, as a free claim is (integrator's resolution 2).
EdClaim == "pending"
\* FD-6 (integrator's resolution 4): an opted-out file is never bound to a
\* document; its view reads the disk (no state here), so it never opens as one.
ViewDoc(d) == P \notin optout[d]
\* FD-6 (resolution 3): after « Resynchroniser », the ordinary ED-15 adoption in
\* place applies, also to a node already bound under its suffixed name.
AdoptOK(d, f) == TRUE

\* ADR 0023 homonyms with ED-14 (decision 6): the node that keeps the plain
\* name P on d. The person's own file keeps P: her claimed document, or her
\* file not adopted (an adoptable one is claimed in place, ED-15). Otherwise
\* the smallest id keeps P.
TxtRank(t) == IF t = {I1x} THEN 1 ELSE IF t = {I2x} THEN 2 ELSE 3
ActRank(a) == CASE a = AF -> 0 [] a = A -> 1 [] a = B -> 2 [] OTHER -> 3
Rank(f) == 100 * f.k + 10 * TxtRank(f.x) + ActRank(f.a)
Min(S) == CHOOSE f \in S : \A g \in S : Rank(f) <= Rank(g)
UserFile(d) == disk[d][P].ex /\ ~own[d][P]          \* her own file, not adopted
OwnHeld(d) == mine[d] \ mv[d] # {} \/ UserFile(d)           \* P is her own file
Keeper(d) == IF mine[d] \ mv[d] # {} THEN mine[d] \ mv[d] ELSE IF UserFile(d) THEN {} ELSE {Min(G[d] \ Away(d))}
\* After « Prendre la leur » her document goes to P3 and the other node to P.
\* FD-6 (decision 3): never at a path this device's opt-out store covers (her
\* opted-out file may be gone a moment, or kept elsewhere): the suffixed name.
Want(d, f) ==
  IF f \in MovedAtStart THEN MovedAt
  ELSE IF f \in mv[d] THEN LateAt
  ELSE IF took[d] THEN (IF f \in mine[d] THEN P3 ELSE P)
  ELSE IF f \in Keeper(d) /\ TreeAvoids(d, P) THEN P
  ELSE IF TreeAvoids(d, P2) THEN P2
  ELSE NoPath
\* tree.go: a tree never takes a path that holds a file Go does not own.
Free(d, q) == ~disk[d][q].ex /\ ~own[d][q]
\* ED-14 (decision 6): suffixing a node because her own file holds P raises the banner.
Tell(d, q) == q = P2 /\ OwnHeld(d)
\* ED-15, plan §3.2: her unadopted file at P whose bytes are f's genesis is f
\* itself (same path, same bytes): it is adopted in place, never suffixed.
\* FD-6 (ADR 0050, the one exception): never when this device opted P out.
InPlace(d, f) == UserFile(d) /\ P \notin optout[d] /\ AdoptGen(d, disk[d][P].t) = f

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
  /\ UNCHANGED <<pv, dv, zchan, cnt, ghosts, xv, fv>>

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
  /\ UNCHANGED <<pv, G, opened, read, stage, zchan, hh, cnt, wrote, ren, cfail, rival, xv, fv>>

\* The data of an open session: r gets what s holds.
Transfer(s, r, f) ==
  /\ lk[<<s, r>>][f] = "open"
  /\ ~(doc[s][f] \subseteq doc[r][f])
  /\ doc' = [doc EXCEPT ![r][f] = Apply(@, doc[s][f])]
  /\ UNCHANGED <<pv, G, sync, opened, read, stage, chan, zchan, syncState, cnt, ghosts, xv, fv>>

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
  /\ UNCHANGED <<pv, G, sync, opened, read, stage, chan, syncState, cnt, wrote, drop, ren, cfail, xv, fv>>

\* Z forges: a rival genesis of the real file (deps [], its own text), or a
\* document no node names, with a genesis of its own.
Forge ==
  /\ forges < MaxForge
  /\ Len(zchan) < QMax
  /\ \E m \in {[d |-> Victim, heads |-> {Rival}, chg |-> {Rival}],
               [d |-> Y, heads |-> {Y}, chg |-> {Y}]} :
       zchan' = Append(zchan, m)
  /\ forges' = forges + 1
  /\ UNCHANGED <<pv, dv, chan, syncState, nEd, nOut, mv, ghosts, xv, fv>>

\* The index G: always admitted, its own sync converges (AdmissionHold, SyncOrder);
\* here a node read by s eventually reaches r, in any order with file frames.
\* ED-6: the admitted set grows with it, and r finds each newly admitted
\* document (repo.find, or shareConfigChanged for a handle it already holds):
\* its repo starts syncing it, which sends the peers a first message. The pull
\* runs in the scope listener of G's change; a frame accepted between the two
\* is admitted already, so one step stands for both.
Pull(r, new) == IF PullOnGrowth THEN sync' = [sync EXCEPT ![r] = @ \cup new] ELSE UNCHANGED sync
Gossip(s, r) ==
  /\ ~(G[s] \subseteq G[r] /\ mv[s] \subseteq mv[r])
  /\ G' = [G EXCEPT ![r] = @ \cup G[s]]
  /\ mv' = [mv EXCEPT ![r] = @ \cup mv[s]]
  /\ Pull(r, G[s] \ G[r])
  /\ UNCHANGED <<pv, doc, opened, read, stage, chan, zchan, syncState, nEd, nOut, forges, ghosts, xv, oo, fx, ps, pq,
                 stale>>

------------------------------------------------------------------------------
\* The person and her disk.

\* Import f's genesis locally (opening, or re-adoption: ED-15, a B1 merge from
\* the genesis heads, never a replacement).
Import(d, f) ==
  /\ doc' = [doc EXCEPT ![d][f] = Apply(@, {f})]
  /\ opened' = [opened EXCEPT ![d] = {f}]
  /\ read' = [read EXCEPT ![d] = disk[d][P].t]
  /\ pq' = [pq EXCEPT ![d] = P]

\* ED-12, ED-2: the person clicks her own file in the sidebar; it opens
\* editable (read-only when opted out, FD-6), and opening shares nothing.
OpenFile(d) ==
  /\ opened[d] = {}
  /\ UserFile(d) /\ ViewDoc(d)
  /\ disk[d][P].t \in InitTexts
  /\ Import(d, OpenGen(d, disk[d][P].t))
  /\ OnOpen(d, OpenGen(d, disk[d][P].t))
  /\ UNCHANGED <<pv, stage, chan, zchan, syncState, cnt, got, drop, ren, cfail, rival, xv, oo, fx, ps, stale>>

\* ED-15, plan §3.6: a node arrives naming her own unchanged file (same path,
\* same bytes, so the same document): it is adopted in place, then claimed.
Adopt(d) ==
  /\ opened[d] = {}
  /\ \E f \in G[d] : InPlace(d, f) /\ AdoptOK(d, f) /\ Import(d, f)
  /\ UNCHANGED <<pv, G, sync, stage, chan, zchan, syncState, cnt, ghosts, xv, oo, fx, ps, stale>>

\* A change typed in the editor of an editable view: a projected node, or her
\* opened file. The first change of an unpublished file starts its publication.
Edit(d) ==
  /\ CanWrite(d)
  /\ d \in EditDevs /\ nEd[d] < MaxEdits
  /\ \E f \in Files :
       /\ Loaded(d, f) /\ ~(stage[d] = "return" /\ opened[d] = {f})   \* the view left it: TypeLate
       /\ (at[d][f] # NoPath /\ f \in G[d]) \/ opened[d] = {f}
       /\ EditOK(d, f)
       /\ doc' = [doc EXCEPT ![d][f] = @ \cup {NewChange(d, @, {EditAtom(d, nEd[d] + 1)})}]
       /\ stage' = [stage EXCEPT ![d] =
                     IF @ = "idle" /\ Starts(d, f) /\ mine[d] # {f} THEN "claim" ELSE @]
       \* what she types in the view of an opted-out file is hers alone (FD-6, FD-11)
       /\ priv' = IF opened[d] = {f} /\ pq[d] \in optout[d]
                  THEN [priv EXCEPT ![d] = @ \cup {EditAtom(d, nEd[d] + 1)}] ELSE priv
  /\ nEd' = [nEd EXCEPT ![d] = @ + 1]
  /\ UNCHANGED <<pv, G, sync, opened, read, chan, zchan, syncState, nOut, forges, mv, ghosts, xv,
                 optout, fx, ps, pq, stale>>

\* The person edits a file outside the app: an owned path, her opened file, or (a
\* discovering device, FM1a) any file of hers. A size or date change of a listed
\* file Go does not own fires Listed (FD-12, decision 2), so a pass examines it;
\* what she writes in an opted-out file is hers alone (FD-6, FD-11).
OutsideEdit(d) ==
  /\ CanWrite(d)
  /\ d \in OutDevs /\ nOut[d] < MaxOut
  /\ \E q \in Paths :
       /\ disk[d][q].ex
       /\ own[d][q] \/ (q = pq[d] /\ opened[d] # {}) \/ d \in DiscDevs
       /\ disk' = [disk EXCEPT ![d][q] = File(disk[d][q].t \cup {OutAtom(d, nOut[d] + 1)})]
       /\ due' = IF d \in DiscDevs /\ ~own[d][q] /\ MetaListed THEN [due EXCEPT ![d] = @ \cup {q}] ELSE due
       /\ priv' = IF q \in optout[d] THEN [priv EXCEPT ![d] = @ \cup {OutAtom(d, nOut[d] + 1)}] ELSE priv
  /\ nOut' = [nOut EXCEPT ![d] = @ + 1]
  /\ UNCHANGED <<own, rec, at, mine, told, dv, chan, zchan, syncState, nEd, forges, mv, ghosts, xv,
                 optout, fx, rmk, rel, pq, stale>>

------------------------------------------------------------------------------
\* Publication (ED-3, FD-4) and projection (ED-7, ED-8, ED-14).

\* A publication stopped before its node: the view closes. FD-6 (decision 1):
\* the text of her unpublished document of that file is written to her file
\* first (a write Go sees as a change of a listed file it does not own: Listed,
\* FD-12), then the document leaves the repo: no orphan copy (FD-4).
Abandon(d) ==
  LET q == pq[d]
      fs == Behind(d, q)
      nd == Flushed(d, q, fs) IN
  IF LateKeys THEN
    /\ stage' = [stage EXCEPT ![d] = "return"]
    /\ UNCHANGED <<opened, read, pq, disk, doc, due>>
  ELSE
  /\ opened' = [opened EXCEPT ![d] = {}]
  /\ stage' = [stage EXCEPT ![d] = "idle"]
  /\ read' = [read EXCEPT ![d] = {}]
  /\ pq' = [pq EXCEPT ![d] = P]
  /\ IF DropsDocs /\ fs # {} THEN
       /\ disk' = [disk EXCEPT ![d][q] = nd]
       /\ doc' = Dropped(d, fs)
       /\ due' = IF d \in DiscDevs /\ nd # disk[d][q] THEN [due EXCEPT ![d] = @ \cup {q}] ELSE due
     ELSE UNCHANGED <<disk, doc, due>>

\* FM1b-4k: she types on while what she had typed goes back to her file.
TypeLate(d) ==
  /\ stage[d] = "return" /\ CanWrite(d)
  /\ d \in EditDevs /\ nEd[d] < MaxEdits
  /\ late' = [late EXCEPT ![d] = @ \cup {EditAtom(d, nEd[d] + 1)}]
  /\ nEd' = [nEd EXCEPT ![d] = @ + 1]
  /\ UNCHANGED <<pv, dv, chan, zchan, syncState, nOut, forges, mv, ghosts, rd, div, kept, took, disc, shr, rmade, fv>>

\* FM1b-4k: the return ends: the text read is in her file, the document leaves (but one G names by now: it
\* stays).
ReturnEnd(d) ==
  LET q == pq[d]
      fs == (Behind(d, q) \cup opened[d]) \ G[d]
      nd == Flushed(d, q, fs \cup opened[d]) IN
  /\ stage[d] = "return"
  /\ disk' = [disk EXCEPT ![d][q] = nd]
  /\ rec' = [rec EXCEPT ![d][q] = IF cl[d][q] = "retired" /\ opened[d] \cap rmk[d] # {} /\ disk[d][q] = rec[d][q]
                                THEN nd ELSE @]
  /\ doc' = Dropped(d, fs)
  /\ due' = IF d \in DiscDevs /\ nd # disk[d][q] THEN [due EXCEPT ![d] = @ \cup {q}] ELSE due
  /\ late' = IF LateKept THEN late ELSE [late EXCEPT ![d] = {}]
  /\ opened' = [opened EXCEPT ![d] = {}]
  /\ stage' = [stage EXCEPT ![d] = "idle"]
  /\ read' = [read EXCEPT ![d] = {}]
  /\ pq' = [pq EXCEPT ![d] = P]
  /\ UNCHANGED <<own, at, mine, told, G, sync, chan, zchan, syncState, cnt, ghosts, rd, div, kept, took, disc, shr,
                 rmade, oo, fx, rmk, rel, stale>>

\* FM1b-4k: what she typed since is the next first edit of her file, or a change of the document that file is by now.
\* One step stands for that publication or its own return, which the rules above govern (README, « Abstracted »).
LandLate(d) ==
  /\ late[d] # {} /\ stage[d] = "idle"
  /\ late' = [late EXCEPT ![d] = {}]
  /\ \/ /\ \E f \in G[d] : /\ at[d][f] = P /\ own[d][P]
                            /\ doc' = [doc EXCEPT ![d][f] = @ \cup {NewChange(d, @, late[d])}]
        /\ UNCHANGED <<disk, due, priv>>
     \/ /\ ~own[d][P]
        /\ disk' = [disk EXCEPT ![d][P] = File(@.t \cup late[d])]
        /\ due' = IF d \in DiscDevs THEN [due EXCEPT ![d] = @ \cup {P}] ELSE due
        /\ priv' = IF P \in optout[d] THEN [priv EXCEPT ![d] = @ \cup late[d]] ELSE priv
        /\ UNCHANGED doc
  /\ UNCHANGED <<own, rec, at, mine, told, G, sync, opened, read, stage, chan, zchan, syncState, cnt, ghosts, rd, div,
                 kept, took, disc, shr, rmade, optout, fx, rmk, rel, pq, stale>>

\* ED-3 step 1, ClaimText: Go takes her file if it is unchanged since read;
\* else the file is re-read as an outside edit and nothing is published.
\* Also the claim of an adoption in place (ED-15), once its node is in G.
\* FD-6: never a path this device opted out. A file gone from the disk is
\* refused too (decision 1: her text goes back to her file).
Claim(d) ==
  /\ CanWrite(d)
  /\ opened[d] # {} /\ stage[d] \notin {"fclaim", "write", "attest", "return"}
  /\ ~own[d][pq[d]]
  /\ LET f == CHOOSE x \in opened[d] : TRUE
         q == pq[d]
         o == at[d][f]     \* where f is bound already: suffixed while P was opted out (FD-6), or nowhere
         moved == o \in Paths /\ o # q IN
     \* a first change, or an adoption in place (never of an opted-out file, FD-6)
     /\ stage[d] = "claim" \/ (f \in G[d] /\ OptOutSeen(d, q) /\ ClaimsHere(d, f))
     \* the suffixed copy goes only under ED-7's hash check (an outside edit is merged first)
     /\ moved => disk[d][o] = rec[d][o]
     /\ IF ~OptOutOK(d, q) \/ ~disk[d][q].ex \/ (stage[d] = "claim" /\ ~RetiredOK(d, q)) THEN
          /\ Abandon(d)
          /\ ev' = ev \cup (IF ~OptOutOK(d, q) THEN {"refopt"} ELSE {})
          /\ UNCHANGED <<own, rec, at, mine, cfail, cl, exc>>
        ELSE IF ClaimOK(d) THEN
          /\ own' = IF moved THEN [own EXCEPT ![d][q] = TRUE, ![d][o] = FALSE] ELSE [own EXCEPT ![d][q] = TRUE]
          /\ rec' = IF moved THEN [rec EXCEPT ![d][q] = disk[d][q], ![d][o] = Absent]
                  ELSE [rec EXCEPT ![d][q] = disk[d][q]]
          /\ disk' = IF moved THEN [disk EXCEPT ![d][o] = Absent] ELSE disk
          /\ ev' = ev \cup (IF moved THEN {"readopted"} ELSE {})
                      \cup (IF stage[d] # "claim" /\ TakenAway(d, f) THEN {"takenfor"} ELSE {})
          /\ at' = [at EXCEPT ![d][f] = q]
          /\ mine' = [mine EXCEPT ![d] = {f}]
          /\ stage' = [stage EXCEPT ![d] = IF @ = "claim" THEN "node" ELSE @]
          /\ cl' = [cl EXCEPT ![d][q] = IF stage[d] = "claim" THEN EdClaim ELSE "settled"]
          \* the exception of FD-6 ends with the suffixed copy (item 9 of the review)
          /\ exc' = [exc EXCEPT ![d] = @ \ {f}]
          /\ UNCHANGED <<doc, read, cfail, opened, pq, due>>
        ELSE
          /\ doc' = [doc EXCEPT ![d][f] = MergeIn(d, @, disk[d][q].t)]
          /\ read' = [read EXCEPT ![d] = disk[d][q].t]
          /\ cfail' = TRUE
          /\ UNCHANGED <<disk, own, rec, at, mine, stage, cl, opened, pq, ev, exc, due>>
  /\ UNCHANGED <<told, G, sync, chan, zchan, syncState, cnt, got, wrote, drop, ren, rival, xv,
                 oo, gone, hg, found, nCr, rmk, rel, stale>>

\* FD-1: q is discoverable on d as the pass sees it (the listing, read without
\* p.mu, may be stale: ListedFree, OptOutSeen).
DiscCond(d, q) ==
  /\ disk[d][q].ex /\ disk[d][q].t \in GenTexts
  /\ ListedFree(d, q) /\ OptOutSeen(d, q) /\ NoNodeAt(d, q) /\ NotRemoved(d, q)

\* FD-1 to FD-3: a writer's pass (FileDocs' queue: never while a publication
\* runs) finds a discoverable path it is due to: it builds the genesis (ED-1)
\* and starts the free claim; an open, unpublished view of that file becomes the
\* published document (FD-5). The path is then examined again only after an
\* event that makes it due (FD-3, FD-12): so a claim refused for a change, with
\* no event after it, leaves the file unshared (Settled). A path the pass has
\* not started on stays due (README, « Abstracted »: a pass that skips a path,
\* then needs an event once it becomes discoverable, is not modelled).
\* FD-5 with an outside change since the view read the file: the view reloads;
\* its stale document holds her genesis only and is dropped. One holding
\* keystrokes (a crash left it) is first taken up by Recover (review round 2).
Discover(d, q) ==
  /\ CanDiscover(d)
  /\ stage[d] = "idle" /\ q \in due[d]
  /\ DiscCond(d, q)
  /\ opened[d] = {} \/ pq[d] = q
  /\ LET f == Gen(d, disk[d][q].t)
         sv == Behind(d, q) \ {f} IN
     /\ Typed(d, sv) = {}
     /\ opened' = [opened EXCEPT ![d] = {f}]
     /\ doc' = Dropped(d, sv)
  /\ read' = [read EXCEPT ![d] = disk[d][q].t]
  /\ pq' = [pq EXCEPT ![d] = q]
  /\ stage' = [stage EXCEPT ![d] = "fclaim"]
  /\ stale' = [stale EXCEPT ![d] = @ \ {q}]
  /\ due' = [due EXCEPT ![d] = @ \ {q}]
  /\ ev' = ev \cup (IF NodeAt(d, q) THEN {"atnode"} ELSE {}) \cup (IF q \in rel[d] THEN {"rmnew"} ELSE {})
  /\ UNCHANGED <<pv, G, sync, chan, zchan, syncState, cnt, ghosts, xv, oo, cl, gone, hg, found, nCr, exc, rmk, rel>>

\* FD-4 step 1, the free claim (ClaimText, free): under p.mu Go refuses a path
\* it owns or that its opt-out store covers, and a file changed since read;
\* then nothing is published or imported (Abandon), and the next pass starts
\* from the disk's bytes. On success the genesis is imported and the claim is pending.
ClaimFree(d) ==
  /\ CanWrite(d)
  /\ stage[d] = "fclaim" /\ opened[d] # {}
  /\ LET f == CHOOSE x \in opened[d] : TRUE
         q == pq[d] IN
     IF ~FreeOK(d, q) \/ ~OptOutOK(d, q) \/ ~RetiredOK(d, q) \/ ~disk[d][q].ex \/ ~ClaimOK(d) THEN
       /\ Abandon(d)
       /\ ev' = ev \cup (IF ~FreeOK(d, q) THEN {"refowned"} ELSE {})
                   \cup (IF ~OptOutOK(d, q) THEN {"refopt"} ELSE {})
       /\ UNCHANGED <<own, rec, at, mine, cl, found>>
     ELSE
       /\ own' = [own EXCEPT ![d][q] = TRUE]
       /\ rec' = [rec EXCEPT ![d][q] = disk[d][q]]
       /\ at' = [at EXCEPT ![d][f] = q]
       /\ mine' = [mine EXCEPT ![d] = {f}]
       /\ doc' = [doc EXCEPT ![d][f] = Apply(@, {f})]
       /\ cl' = [cl EXCEPT ![d][q] = "pending"]
       /\ found' = [found EXCEPT ![d] = @ \cup {f}]
       /\ stage' = [stage EXCEPT ![d] = "node"]
       /\ UNCHANGED <<opened, read, pq, ev, disk, due>>
  /\ UNCHANGED <<told, G, sync, chan, zchan, syncState, cnt, got, wrote, drop, ren, cfail, rival, xv,
                 oo, gone, hg, nCr, rmk, rel, stale, exc>>

\* FD-4, SettleClaim: the claim of the document f at its path is settled.
Settle(d, f) ==
  IF at[d][f] # NoPath /\ cl[d][at[d][f]] \in InFlight THEN [cl EXCEPT ![d][at[d][f]] = "settled"] ELSE cl

\* FD-4: a claim in flight ends with no node in G. If d wrote the node and its G
\* knows the node was removed, Go releases the path as a removal does (Remove,
\* below). Otherwise (the write refused for a removal, a crash after the mark,
\* or a removal its G lost in the crash), Go retires it: it no longer owns the
\* path and keeps the bytes it recorded, and the pass leaves the file while those
\* bytes stay (FD-1 condition 9); the abandoned document goes to her file first
\* (decision 1, round 2 item 1). Nothing is deleted.
\* Review round 2, item 3: Go releases the path only when this device wrote the
\* node (w: the webview wrote it, then saw it removed). A claim whose node it
\* never wrote (refused at the write: a removal it learnt during the claim), or
\* may not have (a crash after the mark), is retired: her file stays.
ReleaseOK(w) == w
\* FO-10, SettleClaim's outcome « pris »: Go stops owning the path and keeps no record of it (nothing « retired »),
\* touches no file, and the pass looks at the path again (Listed). What she typed stays in the document, the
\* other node's now, which her view follows.
EndTaken(d, q, f) ==
  /\ own' = [own EXCEPT ![d][q] = FALSE]
  /\ rec' = [rec EXCEPT ![d][q] = Absent]
  /\ cl' = [cl EXCEPT ![d][q] = "none"]
  /\ at' = [at EXCEPT ![d][f] = NoPath]
  /\ mine' = [mine EXCEPT ![d] = @ \ {f}]
  /\ opened' = [opened EXCEPT ![d] = {}]
  /\ stage' = [stage EXCEPT ![d] = "idle"]
  /\ read' = [read EXCEPT ![d] = {}]
  /\ pq' = [pq EXCEPT ![d] = P]
  /\ due' = IF d \in DiscDevs THEN [due EXCEPT ![d] = @ \cup {q}] ELSE due
  /\ ev' = ev \cup {"taken"}
  /\ UNCHANGED <<disk, doc, rel>>
EndClaim(d, q, f, w) ==
  /\ own' = [own EXCEPT ![d][q] = FALSE]
  /\ at' = [at EXCEPT ![d][f] = NoPath]
  /\ mine' = [mine EXCEPT ![d] = @ \ {f}]
  /\ IF LateKeys /\ DropsDocs /\ ~(f \in rmk[d] /\ ReleaseOK(w)) /\ opened[d] = {f} THEN
       /\ stage' = [stage EXCEPT ![d] = "return"]
       /\ UNCHANGED <<opened, read, pq>>
     ELSE
       /\ opened' = [opened EXCEPT ![d] = {}]
       /\ stage' = [stage EXCEPT ![d] = "idle"]
       /\ read' = [read EXCEPT ![d] = {}]
       /\ pq' = [pq EXCEPT ![d] = P]
  /\ due' = IF d \in DiscDevs THEN [due EXCEPT ![d] = @ \cup {q}] ELSE due
  /\ rel' = [rel EXCEPT ![d] = @ \cup {q}]
  /\ IF f \in rmk[d] /\ ReleaseOK(w) THEN
       /\ cl' = [cl EXCEPT ![d][q] = "none"]
       /\ rec' = [rec EXCEPT ![d][q] = Absent]
       /\ disk' = IF disk[d][q] = rec[d][q] THEN [disk EXCEPT ![d][q] = Absent] ELSE disk
       /\ ev' = ev \cup {"released"}
       /\ UNCHANGED doc
     ELSE
       /\ cl' = [cl EXCEPT ![d][q] = "retired"]
       \* FO-7: a claim whose node was never written nor removed is her unshared file: ending it hides it
       /\ ev' = ev \cup {"rmsettle"} \cup (IF cl[d][q] = "pending" /\ f \notin rmk[d] THEN {"lostclaim"} ELSE {})
       /\ IF DropsDocs /\ ~(LateKeys /\ opened[d] = {f}) THEN
            LET nd == Flushed(d, q, {f}) IN
            /\ disk' = [disk EXCEPT ![d][q] = nd]
            /\ rec' = [rec EXCEPT ![d][q] = IF disk[d][q] = rec[d][q] THEN nd ELSE @]
            /\ doc' = Dropped(d, {f})
          ELSE UNCHANGED <<disk, rec, doc>>


\* The step after the node left G, when Go no longer binds the document: a
\* removal released a path whose claim it held settled (Remove), so the webview's
\* report finds nothing to end (Go's SettleClaim of an unbound path does
\* nothing) and the publication stops. Unreachable when every claim stays in
\* flight until attested (FD-4); M-PendingFreeOnly reaches it.
EndStep(d, f, w) ==
  IF at[d][f] = NoPath
  THEN /\ opened' = [opened EXCEPT ![d] = {}]
       /\ stage' = [stage EXCEPT ![d] = "idle"]
       /\ read' = [read EXCEPT ![d] = {}]
       /\ pq' = [pq EXCEPT ![d] = P]
       /\ UNCHANGED <<own, at, mine, due, rel, cl, rec, disk, ev, doc>>
  ELSE EndClaim(d, at[d][f], f, w)

\* Reduction (README, FileDocs, « Abstracted »; Lipton's reduction in TLA, Cohen
\* and Lamport 1998): without a crash, Go's mark, the node write and the
\* attestation of one publication are one step. The mark and the attestation
\* write only stage[d] and the record cl[d][q] of a claim in flight, which only
\* Resume reads, and Resume needs stage "idle" and no open view, so it is never
\* enabled while the publication runs. Every other action that reads stage[d]
\* (Discover, Claim, ClaimFree, Edit, OptOut, Unbind, TakeTheirsLocal) is
\* disabled in "node", "write" and "attest" and enabled in "idle", or does not
\* tell them apart (Edit of a published document, OptOut of another path): doing
\* the later steps at once never disables another step. A removal between the
\* steps skips the claim in flight, and EndClaim then releases the path as the
\* removal would have after them. So the later steps are left movers; the
\* safety properties name no intermediate stage, and Converges is insensitive to
\* the shorter run. Crash resets the stage between the steps and does not
\* commute: with a crash possible they are three.
AttestNow == CrashDevs = {}

\* FD-4 (decision 5, write-ahead): Go marks the pending claim « node written »
\* before the webview writes the node.
Mark(d) ==
  /\ ~AttestNow
  /\ stage[d] = "node" /\ opened[d] # {}
  /\ LET f == CHOOSE x \in opened[d] : TRUE IN
     /\ at[d][f] # NoPath
     /\ cl' = [cl EXCEPT ![d][at[d][f]] = IF @ = "pending" THEN "written" ELSE @]
  /\ stage' = [stage EXCEPT ![d] = "write"]
  /\ UNCHANGED <<pv, doc, G, sync, opened, read, chan, zchan, syncState, cnt, ghosts, xv,
                 oo, gone, hg, found, nCr, ev, exc, ps, pq, stale>>

\* ED-3 step 2: the node is written in G; from now on the document is admitted
\* and announced. Never a node its G shows removed (G4): the claim ends.
WriteNode(d) ==
  /\ IF AttestNow THEN NodeDue(d) ELSE stage[d] = "write"
  /\ opened[d] # {}
  /\ LET f == CHOOSE x \in opened[d] : TRUE IN
     IF at[d][f] # NoPath /\ JudgedAgain(d, f) THEN
       /\ EndTaken(d, at[d][f], f)
       /\ UNCHANGED <<told, G, sync, wrote>>
     ELSE IF WriteOK(d, f) THEN
       /\ G' = [G EXCEPT ![d] = @ \cup {f}]
       /\ wrote' = [wrote EXCEPT ![d] = @ \cup {f}]
       /\ sync' = [sync EXCEPT ![d] = @ \cup {f}]
       /\ ev' = ev \cup (IF f \in gone THEN {"resurrect"} ELSE {}) \cup (IF TakenAway(d, f) THEN {"takenfor"} ELSE {})
       /\ cl' = IF AttestNow /\ stage[d] = "node" THEN Settle(d, f) ELSE cl
       /\ stage' = [stage EXCEPT ![d] = IF AttestNow THEN (IF @ = "node" THEN "idle" ELSE @) ELSE "attest"]
       /\ UNCHANGED <<pv, doc, opened, read, due, rel, pq>>
     ELSE
       /\ EndStep(d, f, FALSE)
       /\ UNCHANGED <<told, G, sync, wrote>>
  /\ UNCHANGED <<chan, zchan, syncState, cnt, got, drop, ren, cfail, rival, xv,
                 oo, gone, hg, found, nCr, rmk, stale, exc>>

\* ED-3 step 3, FD-4: the document is attested (coverage, §9.4) and the
\* webview reports it to Go (SettleClaim): the claim is settled; if its node left
\* G meanwhile (a removal), the claim ends.
Attest(d) ==
  /\ stage[d] = "attest" /\ opened[d] # {}
  /\ LET f == CHOOSE x \in opened[d] : TRUE IN
     IF f \in G[d] THEN
       /\ cl' = Settle(d, f)
       /\ stage' = [stage EXCEPT ![d] = "idle"]
       /\ UNCHANGED <<pv, doc, opened, read, due, rel, pq, ev>>
     ELSE
       /\ EndStep(d, f, TRUE)
       /\ UNCHANGED told
  /\ UNCHANGED <<G, sync, chan, zchan, syncState, cnt, ghosts, xv, oo, gone, hg, found, nCr, rmk, stale, exc>>

\* FD-4: after a crash, the pass resumes a claim in flight, by the claimed
\* document (Go's durable record, decision 4): its node in G, it attests; never
\* marked written, it writes the node, then attests; marked and absent, the
\* claim ends (never written again).
Resume(d) ==
  /\ CanWrite(d)
  /\ stage[d] = "idle" /\ opened[d] = {}
  /\ \E q \in Paths, f \in Files :
       /\ ResumeOK(d, q) /\ own[d][q] /\ at[d][f] = q
       /\ IF JudgedAgain(d, f) THEN
            /\ EndTaken(d, q, f)
            /\ UNCHANGED told
          ELSE IF f \in G[d] \/ (NodeWritable(d, q) /\ f.k \in RanksTried) THEN
            /\ opened' = [opened EXCEPT ![d] = {f}]
            /\ read' = [read EXCEPT ![d] = rec[d][q].t]
            /\ pq' = [pq EXCEPT ![d] = q]
            /\ stage' = [stage EXCEPT ![d] = IF f \in G[d] THEN "attest" ELSE "node"]
            /\ ev' = ev \cup {"resumed"} \cup (IF f.k > 1 /\ f \notin G[d] THEN {"rankresumed"} ELSE {})
                       \cup (IF TakenAway(d, f) THEN {"takenfor"} ELSE {})
            /\ UNCHANGED <<pv, doc, cl, due, rel>>
          ELSE
            /\ EndClaim(d, q, f, FALSE)
            /\ UNCHANGED told
  /\ UNCHANGED <<G, sync, chan, zchan, syncState, cnt, ghosts, xv, oo, gone, hg, found, nCr, rmk, stale, exc>>

\* FO-3, FO-7 (FM1c-2a1): the ranks of a claimed text are computed again within the pass's time; out of it, the
\* claim stays as it is (nothing changes) and the next pass goes on. Resume, weakly fair, stands for that pass.
ResumeTimeout(d) ==
  /\ CanWrite(d)
  /\ stage[d] = "idle" /\ opened[d] = {}
  /\ \E q \in Paths, f \in Files :
       /\ f.k > 1 /\ f \notin G[d]
       /\ ResumeOK(d, q) /\ own[d][q] /\ at[d][f] = q /\ NodeWritable(d, q)
       /\ IF TimeoutEnds THEN /\ EndClaim(d, q, f, FALSE)
                               /\ UNCHANGED <<told, G, sync, chan, zchan, syncState, cnt, ghosts, xv, oo, gone, hg,
                                              found, nCr, rmk, stale, exc>>
          ELSE UNCHANGED vars

\* FD-4 (review round 2): after a crash, the webview takes up each unpublished
\* document of her file that holds keystrokes (no claim of it reached Go, so
\* Resume has no record), its view open again or not. If the file is hers, not
\* owned and not opted out, its publication starts again as a first change
\* (ED-3: the claim merges an outside change and retries). Otherwise her
\* keystrokes go to her file by the rule of Flushed and the document leaves.
RecoverOK == TRUE
Recover(d) ==
  /\ CanWrite(d) /\ RecoverOK
  /\ stage[d] = "idle"
  /\ \E f \in Typed(d, Behind(d, P)) :
       /\ opened[d] \subseteq {f}
       /\ IF UserFile(d) /\ P \notin optout[d] THEN
            /\ opened' = [opened EXCEPT ![d] = {f}]
            /\ read' = [read EXCEPT ![d] = IF opened[d] = {f} THEN @ ELSE f.x]
            /\ pq' = [pq EXCEPT ![d] = P]
            /\ stage' = [stage EXCEPT ![d] = "claim"]
            /\ UNCHANGED <<disk, doc>>
          ELSE
            /\ disk' = [disk EXCEPT ![d][P] = Flushed(d, P, {f})]
            /\ doc' = Dropped(d, {f})
            /\ opened' = [opened EXCEPT ![d] = {}]
            /\ read' = [read EXCEPT ![d] = {}]
            /\ UNCHANGED <<pq, stage>>
  /\ UNCHANGED <<own, rec, at, mine, told, G, sync, chan, zchan, syncState, cnt, ghosts, xv, oo, fx, ps, stale>>

\* The webview crashes and restarts (FD-4): its publication state is lost; Go's
\* records, the disk and the repo's documents are durable. G's saves are
\* debounced (Opus review, item 5): the crash may lose what G knew of the
\* removal of a node d wrote. The restart runs the start pass again.
Crash(d) ==
  /\ d \in CrashDevs /\ nCr < MaxCrash
  /\ opened' = [opened EXCEPT ![d] = {}]
  /\ read' = [read EXCEPT ![d] = {}]
  /\ stage' = [stage EXCEPT ![d] = "idle"]
  /\ pq' = [pq EXCEPT ![d] = P]
  /\ nCr' = nCr + 1
  /\ rmk' = [rmk EXCEPT ![d] = @ \ wrote[d]]
  /\ due' = [due EXCEPT ![d] = IF d \in DiscDevs THEN Paths ELSE @]
  /\ UNCHANGED <<pv, doc, G, sync, chan, zchan, syncState, cnt, ghosts, xv, oo, cl, gone, hg, found, ev, rel, stale, exc>>

\* FM1c's removal for everyone, abstracted: the node leaves every device's G at
\* once, and every G knows it. Each device's Go releases the node's path, except
\* a claim in flight (its publication or its resumption ends it, EndClaim): an
\* unchanged file is deleted, a file she changed since Go wrote it stays (the
\* model's reading of FM1c, README). The freed nominal path and the released one
\* are due for a pass (FD-3: Listed).
Releases(x, f) == at[x][f] # NoPath /\ cl[x][at[x][f]] \notin InFlight
Remove(r, f) ==
  /\ r \in RemoveDevs /\ CanWrite(r)
  /\ f \in G[r] /\ f \notin gone
  /\ G' = [x \in Devs |-> G[x] \ {f}]
  /\ gone' = gone \cup {f}
  /\ hg' = [x \in Devs |-> IF f \in G[x] THEN hg[x] \cup {f} ELSE hg[x]]
  /\ rmk' = [x \in Devs |-> rmk[x] \cup {f}]
  /\ own' = [x \in Devs |-> [q \in Paths |-> IF Releases(x, f) /\ q = at[x][f] THEN FALSE ELSE own[x][q]]]
  /\ rec' = [x \in Devs |-> [q \in Paths |-> IF Releases(x, f) /\ q = at[x][f] THEN Absent ELSE rec[x][q]]]
  /\ disk' = [x \in Devs |-> [q \in Paths |->
               IF Releases(x, f) /\ q = at[x][f] /\ disk[x][q] = rec[x][q] THEN Absent ELSE disk[x][q]]]
  /\ cl' = [x \in Devs |-> [q \in Paths |-> IF Releases(x, f) /\ q = at[x][f] THEN "none" ELSE cl[x][q]]]
  /\ at' = [x \in Devs |-> [g \in Files |-> IF Releases(x, f) /\ g = f THEN NoPath ELSE at[x][g]]]
  /\ mine' = [x \in Devs |-> IF Releases(x, f) THEN mine[x] \ {f} ELSE mine[x]]
  \* a view left open on its file closes with it
  /\ opened' = [x \in Devs |-> IF opened[x] = {f} /\ stage[x] = "idle" THEN {} ELSE opened[x]]
  /\ rel' = [x \in Devs |-> IF Releases(x, f) THEN rel[x] \cup {at[x][f]} ELSE rel[x]]
  /\ due' = [x \in Devs |-> IF x \in DiscDevs
                             THEN due[x] \cup {P} \cup (IF Releases(x, f) THEN {at[x][f]} ELSE {})
                             ELSE due[x]]
  /\ ev' = IF \E x \in Devs : Releases(x, f) THEN ev \cup {"released"} ELSE ev
  /\ UNCHANGED <<told, doc, sync, read, stage, chan, zchan, syncState, cnt, ghosts, xv,
                 oo, found, nCr, pq, stale, exc>>

\* FD-6: « Ne pas synchroniser » on her file, recorded by Go under p.mu; refused
\* for a path Go owns (published, IG-5). It waits for a publication of that file
\* in flight (G2). In the same job, before the rule, her unpublished documents
\* of that file go to her file, then leave the repo, and a view open on one of
\* them closes (decision 1: a sync between the two would carry her keystrokes to
\* a peer whose node has the same bytes). What only her file and those documents
\* held becomes private.
OptOut(d, q) ==
  LET fs == Behind(d, q) IN
  /\ d \in OptOutDevs /\ q \notin optout[d]
  /\ disk[d][q].ex
  /\ OptOutWaitsFor(d, q)
  /\ \A c \in Rule(d, q) : OptOutAllowed(d, c)
  /\ optout' = [optout EXCEPT ![d] = @ \cup Rule(d, q)]
  /\ priv' = [priv EXCEPT ![d] =
               @ \cup ((disk[d][q].t \cup UNION {NonRoot(doc[d][f]) : f \in fs}) \ SharedElse(d, fs))]
  /\ IF DropsDocs THEN
       /\ disk' = [disk EXCEPT ![d][q] = Flushed(d, q, fs)]
       /\ doc' = Dropped(d, fs)
       /\ opened' = [opened EXCEPT ![d] = IF @ \cap fs # {} THEN {} ELSE @]
       /\ read' = [read EXCEPT ![d] = IF opened[d] \cap fs # {} THEN {} ELSE @]
     ELSE UNCHANGED <<disk, doc, opened, read>>
  /\ ev' = IF stage[d] \in {"claim", "fclaim"} /\ pq[d] = q THEN ev \cup {"optrace"} ELSE ev
  \* the listing, read without p.mu, may not show the rule yet
  /\ stale' = IF d \in DiscDevs THEN [stale EXCEPT ![d] = @ \cup Rule(d, q)] ELSE stale
  /\ UNCHANGED <<own, rec, at, mine, told, G, sync, stage, chan, zchan, syncState, cnt, ghosts, xv,
                 cl, gone, hg, found, nCr, exc, ps, pq>>

\* Her opted-out file goes away a moment (an editor's unlink and rename, a move;
\* integrator's decision 3): her choice, so its bytes count as discarded.
DeleteOwn(d, q) ==
  /\ d \in OptOutDevs /\ q \in optout[d]
  /\ disk[d][q].ex /\ ~own[d][q]
  /\ disk' = [disk EXCEPT ![d][q] = Absent]
  /\ disc' = [disc EXCEPT ![d] = @ \cup disk[d][q].t]
  /\ UNCHANGED <<own, rec, at, mine, told, dv, chan, zchan, syncState, cnt, ghosts,
                 rd, div, kept, took, shr, rmade, late, fv>>

\* FD-6 (integrator's resolution 3, G3): « Resynchroniser » only lifts the rule;
\* the ordinary rules then apply (adoption in place, which also takes a node
\* already bound under its suffixed name; ED-14 homonym; or discovery, by the
\* pass it starts, FD-3). Once per run: an opt-out and a resync alternating
\* forever would starve them.
Resync(d, q) ==
  /\ d \in ResyncDevs /\ q \in optout[d] /\ {"resynced", "resyncaside"} \cap ev = {}
  /\ optout' = [optout EXCEPT ![d] = @ \ Rule(d, q)]
  /\ priv' = [priv EXCEPT ![d] = @ \ UNION {disk[d][c].t : c \in Rule(d, q)}]
  /\ ev' = ev \cup {IF q = P3 THEN "resyncaside" ELSE "resynced"}
  /\ due' = IF d \in DiscDevs THEN [due EXCEPT ![d] = @ \cup Rule(d, q)] ELSE due
  /\ UNCHANGED <<pv, dv, chan, zchan, syncState, cnt, ghosts, xv, cl, gone, hg, found, nCr, exc, rmk, rel, pq, stale>>

\* FD-6 (integrator's resolution 4): a view still open on a file being opted out
\* (its document published meanwhile under a suffixed name) leaves that document
\* and reads the disk.
Unbind(d) ==
  /\ opened[d] # {} /\ pq[d] \in optout[d] /\ stage[d] = "idle"
  /\ opened' = [opened EXCEPT ![d] = {}]
  /\ read' = [read EXCEPT ![d] = {}]
  /\ UNCHANGED <<pv, doc, G, sync, stage, chan, zchan, syncState, cnt, ghosts, xv, fv>>

\* The listing catches up with Go's records (a List after the debounce): what it
\* showed stale (a new projection, a new rule) it now shows as it is.
ListRefresh(d) ==
  /\ stale[d] # {}
  /\ stale' = [stale EXCEPT ![d] = {}]
  /\ UNCHANGED <<pv, dv, chan, zchan, syncState, cnt, ghosts, xv, oo, fx, ps, pq>>

\* The tree sent to Go for a node d did not claim: Go owns its materialized
\* path and the projection writes the text there, both under p.mu. The path is
\* free (no file), so no outside edit can come between the two: one step stands
\* for both. Never at a path the opt-out store covers (Want, decision 3). The
\* listing, read without p.mu, may show the new file before its record (stale):
\* only at a suffixed name, as condition 9 of FD-1 covers P; the new name fires
\* Listed (due).
Bind(d, f) ==
  /\ f \in G[d] /\ at[d][f] = NoPath
  /\ Complete(d, f)
  /\ ~(opened[d] = {f} /\ pq[d] \notin optout[d])           \* claimed instead (an opted-out view is read-only)
  /\ ~InPlace(d, f)                                      \* adopted in place instead
  /\ LET q == Want(d, f) IN
     /\ q # NoPath
     /\ Free(d, q)
     /\ own' = [own EXCEPT ![d][q] = TRUE]
     /\ at' = [at EXCEPT ![d][f] = q]
     /\ told' = [told EXCEPT ![d] = @ \/ Tell(d, q)]
     \* Go records what it found there (nothing, as Free requires) and writes the text.
     /\ disk' = [disk EXCEPT ![d][q] = File(Text(doc[d][f]))]
     /\ rec' = [rec EXCEPT ![d][q] = File(Text(doc[d][f]))]
     /\ stale' = IF d \in DiscDevs /\ q # P THEN [stale EXCEPT ![d] = @ \cup {q}] ELSE stale
     /\ due' = IF d \in DiscDevs /\ q # P THEN [due EXCEPT ![d] = @ \cup {q}] ELSE due
     \* FD-6's exception: bound suffixed beside her opted-out file of its bytes
     /\ exc' = IF UserFile(d) /\ P \in optout[d] /\ Gen(d, disk[d][P].t) = f
               THEN [exc EXCEPT ![d] = @ \cup {f}] ELSE exc
  /\ UNCHANGED <<mine, dv, chan, zchan, syncState, cnt, ghosts, xv, oo, cl, gone, hg, found, nCr, ev, rmk, rel, pq>>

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
  /\ stale' = IF d \in DiscDevs THEN [stale EXCEPT ![d] = @ \cup {P2}] ELSE stale
  /\ due' = IF d \in DiscDevs THEN [due EXCEPT ![d] = @ \cup {P2}] ELSE due
  /\ UNCHANGED <<mine, told, dv, chan, zchan, syncState, cnt, got, wrote, drop, cfail, rival, xv, oo, fx, rmk, rel, pq>>

\* FM1c-2a1: a rename during the run (FM1c-3's gesture), once: the node at P goes to LateAt, in d's G first; the
\* other devices learn it with G (Gossip), together with the node or after it.
MoveNode(d, f) ==
  /\ d \in RenameDevs /\ mv[d] = {}
  /\ f \in G[d] /\ at[d][f] = P /\ cl[d][P] \notin InFlight
  /\ mv' = [mv EXCEPT ![d] = {f}]
  /\ UNCHANGED <<pv, dv, chan, zchan, syncState, nEd, nOut, forges, ghosts, xv, fv>>
\* ... and Go moves the node's file there, with its record, on each device where it holds P. The freed path and the
\* new one are looked at by a pass (FD-3).
MoveCopy(d, f) ==
  /\ f \in mv[d] /\ at[d][f] = P /\ cl[d][P] \notin InFlight
  /\ stage[d] = "idle" \/ opened[d] # {f}
  /\ ~disk[d][LateAt].ex /\ ~own[d][LateAt]
  /\ disk[d][P] = rec[d][P]
  /\ disk' = [disk EXCEPT ![d][LateAt] = disk[d][P], ![d][P] = Absent]
  /\ rec' = [rec EXCEPT ![d][LateAt] = rec[d][P], ![d][P] = Absent]
  /\ own' = [own EXCEPT ![d][LateAt] = TRUE, ![d][P] = FALSE]
  /\ cl' = [cl EXCEPT ![d][LateAt] = cl[d][P], ![d][P] = "none"]
  /\ at' = [at EXCEPT ![d][f] = LateAt]
  /\ mine' = [mine EXCEPT ![d] = @ \ {f}]
  /\ opened' = [opened EXCEPT ![d] = IF @ = {f} THEN {} ELSE @]
  /\ stale' = IF d \in DiscDevs THEN [stale EXCEPT ![d] = @ \cup {LateAt}] ELSE stale
  /\ due' = IF d \in DiscDevs THEN [due EXCEPT ![d] = @ \cup {P, LateAt}] ELSE due
  /\ UNCHANGED <<told, doc, G, sync, read, stage, chan, zchan, syncState, cnt, ghosts, xv, oo, gone, hg, found, nCr,
                 ev, exc, rmk, rel, pq>>
\* FO-9: her view of a file not shared yet, or about to be, whose document became the node of another path: it follows
\* that node (whose own file is Bind's), what she typed with it; the file at P is hers, unopened, for the next pass.
Follow(d) ==
  /\ stage[d] \in {"idle", "claim", "fclaim"}
  /\ \E f \in opened[d] :
       /\ f \in G[d] \cap mv[d] /\ at[d][f] = NoPath
       /\ IF FollowKeeps THEN UNCHANGED <<disk, doc>>
          ELSE /\ disk' = [disk EXCEPT ![d][pq[d]] = Flushed(d, pq[d], {f})]
               /\ doc' = [doc EXCEPT ![d][f] = {c \in @ : c.a # d}]
  /\ opened' = [opened EXCEPT ![d] = {}]
  /\ stage' = [stage EXCEPT ![d] = "idle"]
  /\ read' = [read EXCEPT ![d] = {}]
  /\ pq' = [pq EXCEPT ![d] = P]
  /\ due' = IF d \in DiscDevs THEN [due EXCEPT ![d] = @ \cup {pq[d]}] ELSE due
  /\ ev' = ev \cup {"followed"}
  /\ UNCHANGED <<own, rec, at, mine, told, G, sync, chan, zchan, syncState, cnt, ghosts, xv, oo, cl, gone, hg, found,
                 nCr, exc, rmk, rel, stale>>

\* ED-7: the projection writes the document's text to its owned path.
Project(d, f) ==
  /\ at[d][f] # NoPath
  /\ LET q == at[d][f] IN
     /\ own[d][q]
     /\ HashOK(d, q)
     /\ disk[d][q] # File(Text(doc[d][f]))
     /\ disk' = [disk EXCEPT ![d][q] = File(Text(doc[d][f]))]
     /\ rec' = [rec EXCEPT ![d][q] = File(Text(doc[d][f]))]
  /\ UNCHANGED <<own, at, mine, told, dv, chan, zchan, syncState, cnt, ghosts, xv, fv>>

\* ED-8 (B1, ExternalSync per node, open or closed): an outside edit is merged.
Merge(d, f) ==
  /\ at[d][f] # NoPath
  /\ LET q == at[d][f] IN
     /\ MergeOK(d, q)
     /\ own[d][q] /\ disk[d][q].ex /\ disk[d][q] # rec[d][q]
     /\ doc' = [doc EXCEPT ![d][f] = MergeIn(d, @, disk[d][q].t)]
     /\ rec' = [rec EXCEPT ![d][q] = disk[d][q]]
  /\ UNCHANGED <<disk, own, at, mine, told, G, sync, opened, read, stage, chan, zchan, syncState, cnt, ghosts, xv, fv>>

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
  /\ UNCHANGED <<own, rec, at, mine, told, dv, chan, zchan, syncState, nEd, forges, mv, ghosts,
                 rd, kept, took, disc, shr, late, fv>>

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
  /\ UNCHANGED <<own, at, mine, told, dv, chan, zchan, syncState, cnt, ghosts, rd, took, shr, rmade, late, fv>>

\* « Garder la mienne (non partagée) »: the path stops following its document.
Keep(d, f) ==
  /\ at[d][f] # NoPath
  /\ LET q == at[d][f] IN
     /\ div[d][q] /\ ~kept[d][q]
     /\ kept' = [kept EXCEPT ![d][q] = TRUE]
  /\ UNCHANGED <<pv, dv, chan, zchan, syncState, cnt, ghosts, rd, div, took, disc, shr, rmade, late, fv>>

\* The banner is answered, one way or the other.
Decide(d, f) == at[d][f] # NoPath /\ ~kept[d][at[d][f]] /\ (Restore(d, f) \/ Keep(d, f))

\* A reader becomes a writer.
Promote(d) ==
  /\ d \in rd /\ d \in PromoteDevs
  /\ rd' = rd \ {d}
  /\ UNCHANGED <<pv, dv, chan, zchan, syncState, cnt, ghosts, div, kept, took, disc, shr, rmade, late, fv>>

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
                 rd, took, disc, rmade, late, fv>>

\* ED-14 « Prendre la leur »: her claimed file (at P) and the winning node (at P2)
\* swap; her file goes to P3. Each move is a Go rename under the hash check; its
\* claim record moves with it. Go refuses the swap while the claim of her file is in
\* flight (review round 2: a crash may leave it so; its end would retire the aside
\* file, owned by nothing and not opted out, against FD-7): it waits for the
\* resumption to settle it.
SwapSettled(d) == cl[d][P] \notin InFlight
SwapMove(d, f, g) ==
  /\ disk' = [disk EXCEPT ![d][P3] = disk[d][P], ![d][P] = disk[d][P2], ![d][P2] = Absent]
  /\ rec' = [rec EXCEPT ![d][P3] = rec[d][P], ![d][P] = rec[d][P2], ![d][P2] = Absent]
TakeTheirs(d) ==
  /\ d \in EditDevs /\ told[d] /\ ~took[d]
  /\ \E f, g \in Files :
       /\ mine[d] = {f} /\ at[d][f] = P /\ at[d][g] = P2
       /\ SwapOK(d) /\ SwapSettled(d)
       /\ ~disk[d][P3].ex /\ ~own[d][P3]
       /\ SwapMove(d, f, g)
       /\ own' = [own EXCEPT ![d][P3] = TRUE, ![d][P2] = FALSE]
       /\ at' = [at EXCEPT ![d][f] = P3, ![d][g] = P]
  /\ took' = [took EXCEPT ![d] = TRUE]
  /\ cl' = [cl EXCEPT ![d][P3] = cl[d][P], ![d][P] = "none"]
  /\ UNCHANGED <<mine, told, dv, chan, zchan, syncState, cnt, ghosts, rd, div, kept, disc, shr, rmade, late,
                 oo, gone, hg, found, nCr, ev, ps, pq, stale, exc>>

\* ED-14 « Prendre la leur » on her file never adopted (integrator, 2026-12-03): it
\* is never shared and never destroyed. Go moves it aside to a local, unshared
\* suffixed name (P3, not owned: nothing projects there), then the winning node's
\* file moves from P2 to P, under the hash check. Not while her own publication runs.
\* Her open view of that file closes with the move (else her next change would
\* start a publication of a path that is no longer hers: Converges fails).
\* FD-7: the same Go operation opts the aside name out (AsideRule); what only
\* her file holds is private from then on. As every opt-out (FD-6, decision 1,
\* review round 2): her unpublished documents of that file (a crash may leave
\* one) go to her file first by the rule of Flushed, then leave the repo.
LocalMove(d, g, nd) ==
  /\ disk' = [disk EXCEPT ![d][P3] = nd, ![d][P] = disk[d][P2], ![d][P2] = Absent]
  /\ rec' = [rec EXCEPT ![d][P] = rec[d][P2], ![d][P2] = Absent]
TakeTheirsLocal(d) ==
  LET fs == IF DropsDocs THEN Behind(d, P) ELSE {} IN
  /\ d \in EditDevs /\ told[d] /\ ~took[d]
  /\ mine[d] = {} /\ UserFile(d) /\ stage[d] = "idle"
  /\ \E g \in Files :
       /\ at[d][g] = P2
       /\ disk[d][P2] = rec[d][P2]
       /\ ~disk[d][P3].ex /\ ~own[d][P3]
       /\ LocalMove(d, g, Flushed(d, P, fs))
       /\ own' = [own EXCEPT ![d][P] = TRUE, ![d][P2] = FALSE]
       /\ at' = [at EXCEPT ![d][g] = P]
  /\ took' = [took EXCEPT ![d] = TRUE]
  /\ opened' = [opened EXCEPT ![d] = {}]
  /\ optout' = [optout EXCEPT ![d] = AsideRule(d)]
  /\ priv' = [priv EXCEPT ![d] =
               @ \cup ((disk[d][P].t \cup UNION {NonRoot(doc[d][f]) : f \in fs}) \ SharedElse(d, fs))]
  /\ doc' = Dropped(d, fs)
  /\ UNCHANGED <<mine, told, G, sync, read, stage, chan, zchan, syncState, cnt, ghosts,
                 rd, div, kept, disc, shr, rmade, late, fx, ps, pq, stale>>

Next ==
  \/ \E l \in Links, f \in Files : Send(l[1], l[2], f) \/ Transfer(l[1], l[2], f)
  \/ \E l \in Links : Receive(l[1], l[2]) \/ Gossip(l[1], l[2])
  \/ ReceiveZ \/ Forge
  \/ \E d \in Devs :
       \/ OpenFile(d) \/ Adopt(d) \/ Edit(d) \/ OutsideEdit(d) \/ Claim(d) \/ WriteNode(d)
       \/ ReaderOutside(d) \/ Promote(d) \/ TakeTheirs(d) \/ TakeTheirsLocal(d)
       \/ ClaimFree(d) \/ Mark(d) \/ Attest(d) \/ Resume(d) \/ ResumeTimeout(d)
       \/ Recover(d) \/ TypeLate(d) \/ ReturnEnd(d) \/ LandLate(d) \/ Crash(d) \/ Unbind(d)
       \/ ListRefresh(d) \/ Follow(d)
       \/ \E q \in Paths : Discover(d, q) \/ OptOut(d, q) \/ DeleteOwn(d, q) \/ Resync(d, q)
       \/ \E f \in Files : Bind(d, f) \/ Rename(d, f) \/ Project(d, f) \/ Merge(d, f)
                          \/ Restore(d, f) \/ Keep(d, f) \/ Share(d, f) \/ Remove(d, f)
                          \/ MoveNode(d, f) \/ MoveCopy(d, f)

\* Opening, edits, outside edits, forgeries, promotion, « Prendre la leur »,
\* sharing a kept file, opting out, deleting an opted-out file, resyncing,
\* crashes and removals are bounded and unfair; the protocol, the index's sync,
\* the pull, the publication steps (the pass, Go's mark and resumption
\* included), Go's work and the answer to the diverged banner (either choice)
\* are weakly fair. A pass runs only for a path it is due to (FD-3), so a missing
\* trigger after a refused claim shows as a file left discoverable (Settled).
Fair ==
  /\ \A l \in Links, f \in Files : WF_vars(Send(l[1], l[2], f)) /\ WF_vars(Transfer(l[1], l[2], f))
  /\ \A l \in Links : WF_vars(Receive(l[1], l[2])) /\ WF_vars(Gossip(l[1], l[2]))
  /\ WF_vars(ReceiveZ)
  /\ \A d \in Devs : WF_vars(Adopt(d)) /\ WF_vars(Claim(d)) /\ WF_vars(WriteNode(d))
                     /\ WF_vars(ClaimFree(d)) /\ WF_vars(Mark(d)) /\ WF_vars(Attest(d)) /\ WF_vars(Resume(d))
                     /\ WF_vars(Recover(d)) /\ WF_vars(ReturnEnd(d)) /\ WF_vars(LandLate(d))
                     /\ WF_vars(Unbind(d)) /\ WF_vars(ListRefresh(d)) /\ WF_vars(Follow(d))
  /\ \A d \in Devs, q \in Paths : WF_vars(Discover(d, q))
  /\ \A d \in Devs, f \in Files :
       WF_vars(Bind(d, f)) /\ WF_vars(Rename(d, f)) /\ WF_vars(MoveCopy(d, f))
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
\* FD-1 as the sound model reads it, for the liveness below (no stale listing).
Findable(d, q) ==
  /\ disk[d][q].ex /\ ~own[d][q] /\ q \notin optout[d] /\ ~NodeAt(d, q) /\ disk[d][q].t \in GenTexts
  /\ Gen(d, disk[d][q].t) \notin rmk[d] /\ ~(cl[d][q] = "retired" /\ disk[d][q] = rec[d][q])

\* ED-4, §4.10, §9.4 step 2: no document is accepted from a peer unless admitted
\* (a node removed since, FM1c, was admitted when accepted).
NeverUnadmitted == \A d \in Devs : got[d] \subseteq G[d] \cup gone /\ doc[d][Y] = {}

\* ED-5: the only change with deps [] in a file's document is its genesis.
AnchorOnly == \A d \in Devs, f \in Files : \A c \in doc[d][f] : c.root => c = f

\* ED-2, FD-11 (« ouvrir n'ajoute rien »): a node is in G only for a document
\* someone changed or a writer discovered, and no device announces a document
\* it has not published or admitted (or that was removed after it sent the frame).
OpenSharesNothing ==
  /\ \A f \in Published \ MovedAtStart : Edited(f) \/ f \in UNION {found[d] : d \in Devs}
  /\ \A l \in Links : \A i \in 1..Len(chan[l]) : chan[l][i].d \in G[l[1]] \cup gone

\* ED-1, plan §5 « adoption is deterministic »: one document per (path, content, rank); the rank is above 1
\* only for a file found where a renamed one was (FO-2), which every device that knows the rename ranks alike.
OneDocPerFile ==
  /\ \A f, g \in Published : (f.x = g.x /\ f.k = g.k) => f = g
  /\ \A f, g \in Published \ (MovedAtStart \cup UNION {mv[d] : d \in Devs}) : f.x = g.x => f = g

\* FO-2, FO-4 (FM1c-2a1, the exit criterion): a file found with the bytes and the first path of a renamed node
\* never becomes that node, and the renamed node's own file stays where it is.
MovedStays ==
  \A d \in Devs, f \in MovedAtStart \ gone :
    /\ f \notin mine[d] /\ at[d][f] = MovedAt
    /\ disk[d][MovedAt].ex

\* FO-7 (FM1c-2a1): a claim whose node was never written, and that no removal ended, is never retired: her
\* unchanged file would stay unshared for good, said « retiré du projet ».
PendingNeverRetired == "lostclaim" \notin ev

\* FO-4, FO-10 (FM1c-2a1): a file of hers is never claimed, attested nor resumed for the node of another path that
\* another device wrote.
NeverTakenFor == "takenfor" \notin ev
\* FO-9 (FM1c-2a1): what she types stays in a document, unless a claim ended with no node (« rmsettle », FD-4: it then
\* goes back to her file, NoClobber). For configurations without an opt-out.
TypedStays == "rmsettle" \in ev \/ \A d \in Devs : \A k \in 1..nEd[d] : EditAtom(d, k) \in InDocs(d)
\* FM1b-4k (FD-4): what she typed in the open view of a document G does not name is on its way: to a node, or back to
\* her file. A crash ends the page that carried it; Recover takes it up.
TypedOnItsWay == nCr = 0 => \A d \in Devs : \A f \in opened[d] :
  (f \notin G[d] /\ Typed(d, {f}) # {}) => stage[d] # "idle"
\* FO-9, FO-10: at rest, a renamed node is at its new path on every device, and no file is left at P unshared
\* (as in Settled, one whose bytes are out of the model's reach, GenTexts, or that FD-4 retired is not asked for).
RenamedApart ==
  <>[](\A d \in Devs : \A f \in mv[d] :
         /\ at[d][f] = LateAt /\ f \notin mine[d]
         /\ (disk[d][P].t \in GenTexts /\ cl[d][P] # "retired") => \E g \in G[d] \ mv[d] : at[d][g] = P)

\* ED-1: the genesis actor never writes again, so no two changes of a document
\* share an (actor, seq): Automerge would refuse one of them, its bytes lost.
UniqueSeq ==
  \A f \in Files : \A c1, c2 \in AllChanges(f) : (c1.a = c2.a /\ c1.s = c2.s) => c1 = c2

\* ED-3: a node in G was written only by a device that claimed the file (a
\* removal ends that claim).
PublishedIsClaimed == \A d \in Devs : wrote[d] \subseteq mine[d] \cup mv[d] \cup gone

\* ED-7, ED-8, ED-15 (plan §5 « no write clobbers an unacknowledged outside
\* edit », « no content is lost »): what d's person wrote is on her disk or in
\* her documents.
NoClobber == \A d \in Devs : BornAt(d) \ disc[d] \subseteq OnDisk(d) \cup InDocs(d) \cup late[d]

\* ED-14, decision 6: her own file's bytes stay on her disk (unless she deleted
\* it herself, or the trash removed for everyone a node this device's G held,
\* FM1c; review round 2, item 3: never a node it had not yet).
UserFileKept == \A d \in Devs : InitText(d) \ (disc[d] \cup UNION {g.x : g \in hg[d]}) \subseteq OnDisk(d)

\* ED-14, decision 6: a node suffixed because her own file holds P raised the banner.
ToldWhenSuffixed == \A d \in Devs, f \in Files : (at[d][f] = P2 /\ OwnHeld(d)) => told[d]

\* ED-15, plan §3.2 (« two adoptions merge and never duplicate »): a device
\* never shows a document beside its own unadopted copy of that document,
\* except a copy this device opted out (FD-6, ADR 0050: privacy wins, the
\* node is shown suffixed; the one exception to in-place adoption) and, once
\* « Resynchroniser » lifts the rule, until the adoption in place removes that
\* suffixed copy (resolution 3; Converges requires it to go).
Duplicate(d, f) ==
  UserFile(d) /\ P \notin optout[d] /\ Gen(d, disk[d][P].t) = f /\ at[d][f] # NoPath
NoDuplicateCopy == \A d \in Devs, f \in Files : Duplicate(d, f) => f \in exc[d]

\* ED-7 (the tree after the document is complete): a projected file always
\* holds at least its document's genesis, never a partial document.
ProjectionComplete ==
  \A d \in Devs, f \in Files :
    (at[d][f] # NoPath /\ disk[d][at[d][f]].ex) => f.x \subseteq disk[d][at[d][f]].t

\* ED-11, FD-2: a reader never publishes (neither by a first change nor by
\* discovery) and none of its editor changes reaches a document (rd only
\* shrinks, so all of a reader's edits were made as a reader).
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

\* FD-6 (and FD-4's atomic check, and the tree's, decision 3): a path opted out
\* on d is never claimed by d (so never published by it) and never owned by its
\* Go (a retired record, owning nothing, may stay).
OptOutNotShared == \A d \in Devs : \A q \in optout[d] : cl[d][q] \in {"none", "retired"} /\ ~own[d][q]

\* Plan §3.2, G2: an opt-out never lands on a publication of that file in flight
\* (it waits in FileDocs' queue). A conformance property: the p.mu check of
\* FD-4 already keeps the file private if it does (README, « What the model showed »).
OptOutWaits == "optrace" \notin ev

\* FD-11, FD-6, FD-7: what only an opted-out or set-aside file of d held is in
\* no document of any other device (a hidden file is never listed: an opt-out
\* set before the start).
PrivateStays ==
  \A d \in Devs : \A x \in Devs \ {d} : \A f \in Files : priv[d] \cap Text(doc[x][f]) = {}

\* FD-7: a file set aside by « Prendre la leur » (never adopted, not owned) is opted
\* out, until she lifts that rule herself (« Resynchroniser », FD-6).
AsideOptedOut ==
  \A d \in Devs : (took[d] /\ disk[d][P3].ex /\ ~own[d][P3]) => (P3 \in optout[d] \/ "resyncaside" \in ev)

\* FD-1 to FD-4: every document a writer published by discovery is the genesis
\* of her own file's bytes, never a file Go projected there.
DiscoveredWasHers == \A d \in Devs : \A f \in found[d] : f.x \subseteq InitText(d) \cup BornAt(d)

\* FD-9 (FD-1 condition 9): a pass never starts publishing a path that is the
\* nominal path of a node of its G.
NoAutoHomonym == "atnode" \notin ev

\* FD-4: a node removed from G is never written again (a settled claim with no
\* node is a removal; a pending one whose node G held was removed too).
RemovalStays == "resurrect" \notin ev

\* Plan §5 liveness (ED-3, ED-6, ED-7, ED-8, FD-3, FD-4): with honest devices, G,
\* every document and every owned disk path converge to the text, every change
\* typed in an editor is published (unless its node was removed), every claim
\* settles with its node in G (unless removed), and no writer that discovers
\* is left with a discoverable file.
Settled ==
  /\ \A d \in Devs : stage[d] = "idle" /\ late[d] = {}
  /\ \A d1, d2 \in Devs : G[d1] = G[d2]
  /\ \A d \in Devs : \A f \in G[d] :
       /\ doc[d][f] = doc[A][f]
       \* projected, unless her rule covers every name it could take (FD-6, FD-8)
       /\ at[d][f] # NoPath \/ Want(d, f) = NoPath
       \* a path she chose to keep (ED-17) no longer follows its document
       /\ (at[d][f] # NoPath /\ ~kept[d][at[d][f]]) =>
            /\ disk[d][at[d][f]] = File(Text(doc[d][f]))
            /\ rec[d][at[d][f]] = disk[d][at[d][f]]
  /\ \A d \in Devs, f \in Files : (\E c \in doc[d][f] : ~c.root) => f \in G[d] \cup gone
  /\ \A d \in Devs, q \in Paths : cl[d][q] \notin InFlight
  /\ \A d \in Devs : \A f \in mine[d] : f \in G[d] \cup gone
  /\ \A d \in DiscDevs : CanWrite(d) => \A q \in Paths : ~Findable(d, q)
  /\ \A d \in Devs, f \in Files : ~Duplicate(d, f)
  /\ \A d \in Devs : opened[d] # {} => pq[d] \notin optout[d]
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
\* FM1a. FD-1 to FD-4: another device projects a file a writer discovered.
NoDiscovered == ~\E d, x \in Devs : x # d /\ \E f \in found[d] : at[x][f] # NoPath
\* ED-1, FD-2: two devices discovered and published the same document.
NoDiscoverBoth == ~\E d, x \in Devs : x # d /\ found[d] \cap found[x] # {}
\* FD-6: an opted-out file of the node's bytes, the node shown suffixed beside it.
NoOptOutHomonym ==
  ~\E d \in Devs, f \in Files :
     P \in optout[d] /\ UserFile(d) /\ Gen(d, disk[d][P].t) = f /\ at[d][f] = P2
\* FD-4: an opt-out landed between the pass and the claim; the claim was refused.
NoOptOutRefused == "refopt" \notin ev
\* FD-4: the listing showed a projected file as not owned; the free claim refused it.
NoOwnedRefused == "refowned" \notin ev
\* FD-4: a crash between the steps, and the pending claim resumed.
NoResumed == "resumed" \notin ev
\* FO-2 (FM1c-2a1): a file found where a renamed one was, published at rank 2; its claim cut before the node, resumed.
NoRankedPublished == ~\E d \in Devs : \E f \in G[d] : f.k > 1
NoRankedResumed == "rankresumed" \notin ev
\* FO-9, FO-10: her view followed a node renamed during the run, with what she had typed; a claim ended « pris ».
NoFollowedTyped == ~("followed" \in ev /\ \E d \in EditDevs : nEd[d] > 0)
NoTakenEnd == "taken" \notin ev
\* FM1b-4k: she typed during a return.
NoLateKey == \A d \in Devs : late[d] = {}
\* FM1b-4k: she typed in a file with the bytes of a removed one.
NoRemovedTyped == ~\E d \in Devs : stage[d] = "claim" /\ hg[d] # {} /\ \E f \in opened[d] : f.k = 2
\* FD-6, FD-8 (round 2, item 2): a node her folder rule leaves with no name on d.
NoHidden == ~\E d \in Devs, f \in Files : f \in G[d] /\ at[d][f] = NoPath /\ Want(d, f) = NoPath
\* FD-4, G4: a removal released a path Go owned.
NoRemovedClaim == "released" \notin ev
\* FD-4: a claim in flight whose node is not in G (removed, its G forgot it in
\* the crash), ended as retired: never written again.
NoRemovedPending == "rmsettle" \notin ev
\* G4: a file a removal left on disk, changed since, discovered as a new file.
NoRediscoveredNew == "rmnew" \notin ev
\* FD-7: a file set aside, opted out.
NoAsideOptOut == ~\E d \in Devs : P3 \in optout[d]
\* FD-6, resolution 3: after « Resynchroniser », a node bound suffixed is adopted in place.
NoReadopted == "readopted" \notin ev
\* FD-2, FD-3: a promoted reader discovers its file (the pass « per unlock »).
NoPromotedDiscovers == ~\E d \in PromoteDevs : d \notin rd /\ found[d] # {}
==============================================================================
