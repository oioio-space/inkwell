---------------------------- MODULE BlobArrival ----------------------------
(* Block FM1b-0 (docs/plans/2026-12-14-fm1b-blobs-on-join.md §3), spec       *)
(* §4.10.2 (rules BN-1 to BN-10): how one device R brings in the bytes of    *)
(* one blob node of the project graph G and writes its visible copy.         *)
(*                                                                            *)
(* R reads the node as G gives it: a path, a content (the blob's BLAKE3      *)
(* hash) and a declared size, true or forged (BN-1: "content" is one scalar, *)
(* "blake3:<hex>:<size>", so a hash and a size never come from two writers;  *)
(* "forged" stands for any size other than the blob's length), and the       *)
(* writer of that content (BN-7: the device whose change wrote it). Peers    *)
(* (Holders) connect and leave, replace the content (a concurrent            *)
(* replacement is Automerge's last-writer-wins, so R sees one replacement or *)
(* the other), and move the node. A Byzantine holder sends forged slices,    *)
(* lies about the size in a slice's header, says it has nothing, or stays    *)
(* silent. Any writer, honest holder or not, may write a forged size (full  *)
(* Byzantine writers, spec §4.10.1 « Sécurité »): Byz names the holders that *)
(* misbehave on the bulk lane, not the writers. The person edits files       *)
(* outside Inkwell (another process: at any step, during a publication too)  *)
(* and answers the ED-14 banner: « Garder le mien » republishes her own      *)
(* replacement that lost, « Prendre la leur » sets her file aside (her       *)
(* replacement, or a file she changed outside Inkwell).                      *)
(*                                                                            *)
(* A blob is NG groups (16 KiB each in bulk/2.0.0, §8.1). The partial store  *)
(* keeps a state per group: "absent", "good" (verified against the hash by   *)
(* Bao), or "bad" (only a mutant keeps unverified bytes). Verified groups    *)
(* only go from absent to present (iroh-blobs DESIGN.md), so a download      *)
(* resumes from any holder. The size is authenticated only by the slice      *)
(* that reaches the end of the blob (Bao, §8.1, ADR 0023): R settles a       *)
(* disagreement by asking for that last group, which an honest holder        *)
(* proves (the node lied: a fault of the node, BN-9) and a liar cannot       *)
(* (a fault of the holder). This exchange is one step here.                  *)
(*                                                                            *)
(* Arrival states of the current node version (BN-8): "idle" (seen, or       *)
(* waiting for a holder), "fetching", "stored" (verified and in the store),  *)
(* "sizeFault", "gaveUp" (only a mutant reaches it). The visible copy is the *)
(* file at the node's path (disk), against what Inkwell last wrote there     *)
(* (rec) and whether the file is the person's own (claimed: her             *)
(* replacement, brought in through PutBlob). The copy is published in three *)
(* steps (WriteStart, Recheck, Publish), with the person's edits allowed     *)
(* between them; Publish is an exchange that keeps the replaced file.        *)
(*                                                                            *)
(* Not covered (the README's BlobArrival section points here): several blob *)
(* nodes (each node's arrival is independent but for the 4 transfers and the *)
(* order by size, which bound time, not safety); ApplyTree's rename of a     *)
(* moved file (Move leaves the old copy; the new path is written or          *)
(* adopted); the project quota and its confirmation; "trop gros" (a size     *)
(* over the local file bound: a pure function of the node, never fetched,    *)
(* BN-4); the cap of 64 peers asked per round (two holders here); a deletion *)
(* outside Inkwell (FM1c); timing (30 s, 10 min ban): a silent Byzantine     *)
(* holder's request times out at some point, a holder at MaxFaults is never  *)
(* asked again in the run. That no projection clobbers the person's file is *)
(* FileDocs' NoClobber and UserFileKept (text, ED-7, ED-14), checked at one  *)
(* step; NeverOverOutsideEdit and OutsideEditNeverLost add only the window   *)
(* between the recheck and the publication (spec §14 point 8), and a blob    *)
(* that cannot merge, so it is held.                                         *)
(*                                                                            *)
(* Ghost variables, read by no rule: viol, the safety observations that     *)
(* failed on some step (empty in the sound model); seenAt, whether the      *)
(* person's file held the path at the recheck (NeverOverOutsideEdit); kept,  *)
(* the groups ever verified since the last discard (ResumesFromOtherHolder). *)
(* AuthorRule reads tried, a real variable: the writer is asked first in     *)
(* each round.                                                               *)
(*                                                                            *)
(* Each rule is a named operator, so that a mutant overrides exactly one     *)
(* (mutants/BlobArrivalMutants.tla); the sound module is never edited.       *)
EXTENDS Naturals, FiniteSets

CONSTANTS
  Holders,     \* the other devices of the project
  Byz,         \* the Byzantine ones, a subset of Holders
  Contents,    \* blob contents, named by their hash
  Paths,       \* where the node may be
  NG,          \* groups of a blob
  InitWriter,  \* writer of the node's content at the start, in Holders
  InitHash,    \* the node's content at the start
  InitPath,    \* the node's path at the start
  InitForged,  \* whether the declared size is forged at the start: a subset of BOOLEAN
  ReplForged,  \* whether a replacement's declared size may be forged: a subset of BOOLEAN
  OwnRepl,     \* R's own replacement lost at the start: a subset of BOOLEAN
  MaxFaults,   \* faults before a holder is never asked again
  MaxRepl,     \* replacements of the content by peers
  MaxMoves,    \* moves of the node
  MaxFlaps,    \* connections and disconnections of holders
  MaxOutside   \* edits outside Inkwell

Self == "self"           \* R, as the writer of its own republished bytes
None == "none"
Outside == "outside"     \* bytes the person wrote outside Inkwell
Groups == 1..NG

ASSUME /\ Byz \subseteq Holders /\ InitWriter \in Holders /\ InitHash \in Contents /\ InitPath \in Paths
       /\ InitForged \subseteq BOOLEAN /\ ReplForged \subseteq BOOLEAN /\ OwnRepl \subseteq BOOLEAN
       /\ NG >= 1 /\ MaxFaults >= 1 /\ Cardinality(Contents) >= 2

VARIABLES
  seen,      \* R has read the node in G
  path,      \* the node's path
  hash,      \* the node's content (its hash)
  forged,    \* the node's declared size is not the blob's length
  writer,    \* the device that wrote the current content (BN-7), Self after « Garder le mien »
  conn,      \* [Holders -> BOOLEAN]: connected to R
  has,       \* [Holders -> SUBSET Contents]: what each holder stores
  st,        \* [Contents -> [Groups -> {"absent", "good", "bad"}]]: R's partial and complete store
  phase,     \* arrival state of the current node version
  from,      \* the holder asked now, or None
  tried,     \* holders asked in this round of the current fetch
  missing,   \* holders that said they have nothing, for the current fetch
  faults,    \* [Holders -> 0..MaxFaults]
  disk,      \* [Paths -> Contents \cup {None, Outside}]: the file at each path
  rec,       \* [Paths -> Contents \cup {None}]: what Inkwell last wrote or recorded there
  claimed,   \* [Paths -> BOOLEAN]: the person's own file (PutBlob), not the tree's
  done,      \* paths whose visible copy is settled for the current node version
  wr,        \* the visible copy being published: None, "streaming" (bytes go to a temporary file), "checked"
  seenAt,    \* ghost: the person's file held the path when the publication was rechecked
  repls, moves, flaps, outs,  \* environment budgets
  kept,      \* ghost: [Contents -> SUBSET Groups], groups verified since the last discard
  viol       \* ghost: safety observations that failed

vars == <<seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
          disk, rec, claimed, done, wr, seenAt, repls, moves, flaps, outs, kept, viol>>

Absent == [k \in Groups |-> "absent"]
Full == [k \in Groups |-> "good"]
Stored(c) == \A k \in Groups : st[c][k] = "good"
Complete(c) == \A k \in Groups : st[c][k] # "absent"
\* Holders R may ask: connected, under MaxFaults (BN-7: members only, which every holder here is).
Up == {h \in Holders : conn[h] /\ faults[h] < MaxFaults}
Askable == Up \ missing
\* Ground truth for the ghosts (never a rule, so no mutant changes it): the file at p is the person's,
\* changed outside Inkwell since its last write, created there by her, or her own replacement.
Edited(p) == disk[p] = Outside \/ claimed[p] \/ (disk[p] # None /\ disk[p] # rec[p])
\* The group a request asks for: the first absent one (partial.go next()).
NextGroup(c) == CHOOSE k \in Groups : st[c][k] = "absent" /\ \A j \in 1..(k - 1) : st[c][j] # "absent"

-----------------------------------------------------------------------------
(* Rules (BN-7 to BN-10). Each is overridden by exactly one mutant.          *)

\* BN-7: the first holder asked in a round is the writer of the content, when it can be asked.
AuthorRule(h) == IF tried = {} /\ writer \in Askable THEN h = writer ELSE TRUE
\* BN-8: a slice is kept only if it verifies against the hash (Bao, §8.1).
BadSliceKept == FALSE
\* BN-9: a slice's verified header states the blob's length; R compares it with the declared size.
SizeChecked == TRUE
\* BN-9: a declared size disagreeing with the length of a blob already in the store is the same fault.
StoredSizeChecked == TRUE
\* BN-9: a proven size mismatch is the node's fault, never the holder's.
SizeBlame(h) == faults[h]
\* BN-9: a holder's unproven size claim (a liar's) is its own fault, never proof against the node.
ClaimProves == FALSE
\* BN-8: a holder that leaves mid-transfer frees the fetch, which keeps its verified groups.
LeaveFrees == TRUE
OnLeave(c) == st[c]
\* BN-8: a fetch that found no holder waits for one and starts again.
RetryNoPeer == TRUE
\* BN-10: the visible copy is written only from a stored (verified, whole) blob.
WriteReady == phase = "stored"
\* BN-10: a path is written once for a node version, never over the bytes it already holds.
Fresh(p) == p \notin done /\ disk[p] # hash
\* BN-10: never over a file changed outside Inkwell since its last write (or created there by the person).
Unchanged(p) == disk[p] = None \/ disk[p] = rec[p]
\* BN-10, BN-5: never over the person's own file (her replacement that lost, ED-14).
NotHers(p) == ~claimed[p]
\* The path is Inkwell's to write: unchanged since its last write, and not the person's own file.
Free(p) == Unchanged(p) /\ NotHers(p)
\* BN-10: after the bytes are streamed, the file is compared again just before the publication.
DoRecheck == TRUE
\* BN-10: the publication exchanges the files and keeps the one it replaced when it was not Inkwell's.
KeepReplaced == TRUE
\* BN-8, BN-10: a copy held by the person's file is not settled for good: once she takes theirs, the
\* copy at that path is due again (files.go today keeps done[h] across ErrExternalEdit and SetAside).
DueAgain(p) == done \ {p}

-----------------------------------------------------------------------------
Init ==
  /\ seen = FALSE
  /\ path = InitPath
  /\ hash = InitHash
  /\ forged \in InitForged
  /\ writer = InitWriter
  /\ conn \in [Holders -> BOOLEAN]
  \* The writer holds its content; any other holder may hold anything.
  /\ has \in {f \in [Holders -> SUBSET Contents] : InitHash \in f[InitWriter]}
  /\ faults = [h \in Holders |-> 0]
  /\ phase = "idle"
  /\ from = None
  /\ tried = {}
  /\ missing = {}
  /\ done = {}
  /\ wr = None /\ seenAt = FALSE
  /\ repls = 0 /\ moves = 0 /\ flaps = 0 /\ outs = 0
  /\ viol = {}
  \* R's own replacement that lost: her bytes (another content) at the path, hers, in her store.
  /\ \E own \in OwnRepl :
       LET mine == CHOOSE c \in Contents : c # InitHash IN
       /\ st = [c \in Contents |-> IF own /\ c = mine THEN Full ELSE Absent]
       /\ kept = [c \in Contents |-> IF own /\ c = mine THEN Groups ELSE {}]
       /\ disk = [p \in Paths |-> IF own /\ p = InitPath THEN mine ELSE None]
       /\ rec = disk
       /\ claimed = [p \in Paths |-> own /\ p = InitPath]

\* A new node version: the fetch starts over (its store stays).
Reset == /\ phase' = "idle" /\ from' = None /\ tried' = {} /\ missing' = {} /\ done' = {}

-----------------------------------------------------------------------------
(* Environment.                                                               *)

\* G reaches R with the node.
Seen == /\ ~seen /\ seen' = TRUE
        /\ UNCHANGED <<wr, seenAt, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                       disk, rec, claimed, done, repls, moves, flaps, outs, kept, viol>>

Join(h) == /\ ~conn[h] /\ flaps < MaxFlaps
           /\ conn' = [conn EXCEPT ![h] = TRUE] /\ flaps' = flaps + 1
           /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, has, st, phase, from, tried, missing, faults,
                          disk, rec, claimed, done, repls, moves, outs, kept, viol>>

Leave(h) == /\ conn[h] /\ flaps < MaxFlaps
            /\ conn' = [conn EXCEPT ![h] = FALSE] /\ flaps' = flaps + 1
            /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, has, st, phase, from, tried, missing, faults,
                           disk, rec, claimed, done, repls, moves, outs, kept, viol>>

\* A peer replaces the content (the winner of concurrent replacements, BN-5): it holds its bytes.
Replace(h, c, f) ==
  /\ seen /\ wr = None /\ repls < MaxRepl /\ <<c, f>> # <<hash, forged>> /\ f \in ReplForged
  /\ hash' = c /\ forged' = f /\ writer' = h /\ repls' = repls + 1
  /\ has' = [has EXCEPT ![h] = @ \cup {c}]
  /\ Reset
  /\ UNCHANGED <<wr, seenAt, seen, path, conn, st, faults, disk, rec, claimed, moves, flaps, outs, kept, viol>>

\* A peer moves the node; the copy at the old path stays (ApplyTree's rename is not modelled).
Move(p) ==
  /\ seen /\ wr = None /\ moves < MaxMoves /\ p # path
  /\ path' = p /\ moves' = moves + 1 /\ done' = {}
  /\ UNCHANGED <<wr, seenAt, seen, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                 disk, rec, claimed, repls, flaps, outs, kept, viol>>

\* The person writes the file at p outside Inkwell.
EditOutside(p) ==
  /\ outs < MaxOutside /\ disk[p] # Outside
  /\ disk' = [disk EXCEPT ![p] = Outside] /\ outs' = outs + 1
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                 rec, claimed, done, repls, moves, flaps, kept, viol>>

\* ED-14 banner on her replacement that lost: « Garder le mien » republishes her bytes, a new
\* change after the winner's, so it wins everywhere (BN-5).
KeepMine ==
  /\ seen /\ wr = None /\ claimed[path] /\ disk[path] \in Contents /\ disk[path] # hash
  /\ hash' = disk[path] /\ forged' = FALSE /\ writer' = Self
  /\ Reset
  /\ UNCHANGED <<wr, seenAt, seen, path, conn, has, st, faults, disk, rec, claimed, repls, moves, flaps, outs, kept, viol>>

\* « Prendre la leur » (her replacement that lost, or a file changed outside Inkwell): Go moves her file
\* aside under a local, unshared name (SetAside, FD-7).
TakeTheirs ==
  /\ seen /\ wr = None /\ (claimed[path] \/ disk[path] = Outside) /\ disk[path] # hash
  /\ disk' = [disk EXCEPT ![path] = None] /\ rec' = [rec EXCEPT ![path] = None]
  /\ claimed' = [claimed EXCEPT ![path] = FALSE] /\ done' = DueAgain(path)
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                 repls, moves, flaps, outs, kept, viol>>

-----------------------------------------------------------------------------
(* R: the arrival (BN-8).                                                     *)

\* The blob is already in the store: the declared size is checked against its length, no network.
HaveIt ==
  /\ seen /\ phase = "idle" /\ Stored(hash)
  /\ phase' = IF ~forged \/ ~StoredSizeChecked THEN "stored" ELSE "sizeFault"
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, from, tried, missing, faults,
                 disk, rec, claimed, done, repls, moves, flaps, outs, kept, viol>>

\* Wanted: a fetch starts when some holder can be asked.
Want ==
  /\ seen /\ phase = "idle" /\ ~Stored(hash) /\ Up # {}
  /\ phase' = "fetching" /\ from' = None /\ tried' = {} /\ missing' = {}
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, faults, disk, rec, claimed, done,
                 repls, moves, flaps, outs, kept, viol>>

\* Ask h: the writer first, then each other holder once per round (BN-7).
Ask(h) ==
  /\ phase = "fetching" /\ from = None /\ ~Complete(hash) /\ h \in Askable \ tried /\ AuthorRule(h)
  /\ from' = h /\ tried' = tried \cup {h}
  /\ viol' = IF tried = {} /\ writer \in Askable /\ h # writer THEN viol \cup {"AuthorFirst"} ELSE viol
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, missing, faults, disk, rec,
                 claimed, done, repls, moves, flaps, outs, kept>>

\* Every askable holder was asked in this round: a new round.
NewRound ==
  /\ phase = "fetching" /\ from = None /\ ~Complete(hash) /\ Askable # {} /\ Askable \subseteq tried
  /\ tried' = {}
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, missing, faults, disk, rec,
                 claimed, done, repls, moves, flaps, outs, kept, viol>>

\* Nobody left to ask: wait for a holder (Want again). A complete download needs nobody (Finish).
NoPeer ==
  /\ phase = "fetching" /\ from = None /\ ~Complete(hash) /\ Askable = {}
  /\ phase' = IF RetryNoPeer THEN "idle" ELSE "gaveUp"
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, from, tried, missing, faults, disk, rec,
                 claimed, done, repls, moves, flaps, outs, kept, viol>>

\* The holder asked sends a slice of its copy: verified against the hash, its header states the length.
Slice(h) ==
  /\ phase = "fetching" /\ from = h /\ conn[h] /\ hash \in has[h] /\ ~Complete(hash)
  /\ LET k == NextGroup(hash) IN
     IF forged /\ SizeChecked
     THEN \* the last group proves the length: the node lied (BN-9); its progress is worth nothing
          /\ phase' = "sizeFault" /\ from' = None
          /\ st' = [st EXCEPT ![hash] = Absent] /\ kept' = [kept EXCEPT ![hash] = {}]
          /\ faults' = [faults EXCEPT ![h] = SizeBlame(h)]
          /\ UNCHANGED <<wr, seenAt, tried, missing>>
     ELSE /\ st' = [st EXCEPT ![hash][k] = "good"] /\ kept' = [kept EXCEPT ![hash] = @ \cup {k}]
          /\ UNCHANGED <<wr, seenAt, phase, from, tried, missing, faults>>
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, disk, rec, claimed, done, repls, moves, flaps,
                 outs, viol>>

\* An honest holder without the blob says so; a Byzantine one may say so anyway.
Missing(h) ==
  /\ phase = "fetching" /\ from = h /\ conn[h] /\ (hash \notin has[h] \/ h \in Byz)
  /\ missing' = missing \cup {h} /\ from' = None
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, tried, faults, disk, rec, claimed,
                 done, repls, moves, flaps, outs, kept, viol>>

\* A Byzantine holder sends a slice that does not verify: its fault (3 in 10 min: not asked again).
BadSlice(h) ==
  /\ h \in Byz /\ phase = "fetching" /\ from = h /\ conn[h] /\ ~Complete(hash)
  /\ IF BadSliceKept
     THEN /\ st' = [st EXCEPT ![hash][NextGroup(hash)] = "bad"]
          /\ UNCHANGED <<wr, seenAt, from, faults>>
     ELSE /\ faults' = [faults EXCEPT ![h] = IF @ < MaxFaults THEN @ + 1 ELSE @] /\ from' = None
          /\ UNCHANGED st
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, phase, tried, missing, disk, rec, claimed, done,
                 repls, moves, flaps, outs, kept, viol>>

\* A Byzantine holder states a false length in a slice's header; asked for the last group of that
\* length, it cannot prove it (refuted: its fault), unless a mutant takes the claim as proof.
LieSize(h) ==
  /\ h \in Byz /\ phase = "fetching" /\ from = h /\ conn[h] /\ ~Complete(hash)
  /\ from' = None
  /\ IF ClaimProves
     THEN /\ phase' = "sizeFault" /\ st' = [st EXCEPT ![hash] = Absent] /\ kept' = [kept EXCEPT ![hash] = {}]
          /\ UNCHANGED faults
     ELSE /\ faults' = [faults EXCEPT ![h] = IF @ < MaxFaults THEN @ + 1 ELSE @]
          /\ UNCHANGED <<wr, seenAt, phase, st, kept>>
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, tried, missing, disk, rec, claimed, done,
                 repls, moves, flaps, outs, viol>>

\* A Byzantine holder stays silent: no byte for 30 s ends the request (§8.1), R asks another.
Timeout ==
  /\ phase = "fetching" /\ from \in Byz /\ conn[from]
  /\ from' = None
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, tried, missing, faults, disk, rec,
                 claimed, done, repls, moves, flaps, outs, kept, viol>>

\* The holder asked has left: the fetch goes on with another, from the verified groups (BN-8).
Lost ==
  /\ phase = "fetching" /\ from # None /\ ~conn[from] /\ LeaveFrees
  /\ from' = None /\ st' = [st EXCEPT ![hash] = OnLeave(hash)]
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, phase, tried, missing, faults, disk, rec,
                 claimed, done, repls, moves, flaps, outs, kept, viol>>

\* Every group is present: the whole blob is checked against the hash (finish), then stored.
Finish ==
  /\ phase = "fetching" /\ Complete(hash)
  /\ from' = None
  /\ IF Stored(hash)
     THEN phase' = "stored" /\ UNCHANGED <<wr, seenAt, st, kept>>
     ELSE phase' = phase /\ st' = [st EXCEPT ![hash] = Absent] /\ kept' = [kept EXCEPT ![hash] = {}]
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, tried, missing, faults, disk, rec, claimed,
                 done, repls, moves, flaps, outs, viol>>

\* The visible copy of the node is written at its path, from the store (BN-10), in three steps: the
\* bytes stream from the store into a temporary file (WriteStart), the file at the path is compared
\* again with what Inkwell last wrote (Recheck), then the temporary file is published by an exchange
\* that keeps the file it replaced (Publish). The person's editor is another process: an edit may land
\* between any two steps, the last window included (no file system compares content at a rename).
WriteStart ==
  LET p == path IN
  /\ seen /\ wr = None /\ WriteReady /\ Fresh(p) /\ Free(p)
  /\ wr' = "streaming"
  /\ viol' = viol
             \cup (IF ~Stored(hash) \/ forged THEN {"VisibleOnlyVerified"} ELSE {})
             \cup (IF p \in done \/ disk[p] = hash THEN {"WrittenOncePerPath"} ELSE {})
  /\ UNCHANGED <<seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing,
                 faults, disk, rec, claimed, done, repls, moves, flaps, outs, kept>>

\* The streamed bytes are checked (WriteAtomicFrom); the file at the path is compared again: changed
\* meanwhile, the publication is dropped and nothing is written.
Recheck ==
  LET p == path IN
  /\ wr = "streaming"
  /\ IF DoRecheck /\ ~Free(p)
     THEN wr' = None /\ UNCHANGED seenAt
     ELSE wr' = "checked" /\ seenAt' = Edited(p)
  /\ UNCHANGED <<seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing,
                 faults, disk, rec, claimed, done, repls, moves, flaps, outs, kept, viol>>

\* The temporary file takes the path by an exchange; the replaced file is examined: if it is not what
\* Inkwell last wrote (an edit in the last window), it is kept under a local name, never destroyed.
Publish ==
  LET p == path IN
  /\ wr = "checked"
  /\ wr' = None
  /\ disk' = [disk EXCEPT ![p] = hash] /\ rec' = [rec EXCEPT ![p] = hash]
  /\ claimed' = [claimed EXCEPT ![p] = FALSE] /\ done' = done \cup {p}
  /\ viol' = viol
             \cup (IF seenAt THEN {"NeverOverOutsideEdit"} ELSE {})
             \cup (IF Edited(p) /\ ~KeepReplaced THEN {"OutsideEditNeverLost"} ELSE {})
  /\ UNCHANGED <<seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing,
                 faults, repls, moves, flaps, outs, kept>>

\* The file at the path holds these bytes already: recorded, never rewritten; from here on it follows
\* the tree (WriteBlob: "the file is that version already").
Adopt ==
  LET p == path IN
  /\ seen /\ wr = None /\ phase = "stored" /\ p \notin done /\ disk[p] = hash
  /\ rec' = [rec EXCEPT ![p] = hash] /\ claimed' = [claimed EXCEPT ![p] = FALSE] /\ done' = done \cup {p}
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                 disk, repls, moves, flaps, outs, kept, viol>>

-----------------------------------------------------------------------------
Env == \/ Seen
       \/ \E h \in Holders : Join(h) \/ Leave(h)
       \/ \E h \in Holders, c \in Contents, f \in BOOLEAN : Replace(h, c, f)
       \/ \E p \in Paths : Move(p) \/ EditOutside(p)
       \/ KeepMine \/ TakeTheirs

Byzantine == \E h \in Byz : Missing(h) \/ BadSlice(h) \/ LieSize(h) \/ Slice(h)

R == HaveIt \/ Want \/ (\E h \in Holders : Ask(h)) \/ NewRound \/ NoPeer \/ Timeout \/ Lost \/ Finish
     \/ WriteStart \/ Recheck \/ Publish \/ Adopt

Honest == \E h \in Holders \ Byz : Slice(h) \/ Missing(h)

Next == Env \/ Byzantine \/ R \/ Honest

\* G reaches R; R's own steps and the honest holders' answers are weakly fair. The person's answers,
\* the Byzantine holders and the rest of the environment are not.
Fairness ==
  /\ WF_vars(Seen)
  /\ WF_vars(HaveIt) /\ WF_vars(Want) /\ WF_vars(\E h \in Holders : Ask(h)) /\ WF_vars(NewRound)
  /\ WF_vars(NoPeer) /\ WF_vars(Timeout) /\ WF_vars(Lost) /\ WF_vars(Finish)
  /\ WF_vars(WriteStart) /\ WF_vars(Recheck) /\ WF_vars(Publish) /\ WF_vars(Adopt)
  /\ \A h \in Holders \ Byz : WF_vars(Slice(h)) /\ WF_vars(Missing(h))

Spec == Init /\ [][Next]_vars /\ Fairness

-----------------------------------------------------------------------------
(* Properties.                                                                *)

TypeOK ==
  /\ seen \in BOOLEAN /\ path \in Paths /\ hash \in Contents /\ forged \in BOOLEAN
  /\ writer \in Holders \cup {Self}
  /\ conn \in [Holders -> BOOLEAN] /\ has \in [Holders -> SUBSET Contents]
  /\ st \in [Contents -> [Groups -> {"absent", "good", "bad"}]]
  /\ phase \in {"idle", "fetching", "stored", "sizeFault", "gaveUp"}
  /\ from \in Holders \cup {None} /\ tried \subseteq Holders /\ missing \subseteq Holders
  /\ faults \in [Holders -> 0..MaxFaults]
  /\ disk \in [Paths -> Contents \cup {None, Outside}] /\ rec \in [Paths -> Contents \cup {None}]
  /\ claimed \in [Paths -> BOOLEAN] /\ done \subseteq Paths
  /\ wr \in {None, "streaming", "checked"} /\ seenAt \in BOOLEAN

\* BN-10: every visible copy Inkwell wrote holds a verified, whole blob of a node with a true size.
VisibleOnlyVerified ==
  /\ "VisibleOnlyVerified" \notin viol
  /\ \A p \in Paths : disk[p] \in Contents => Stored(disk[p])

\* BN-8: the store keeps only verified groups (a resumed download trusts them).
OnlyVerifiedKept == \A c \in Contents, k \in Groups : st[c][k] # "bad"

\* BN-10: a copy is never published over the person's file (changed outside Inkwell, created by her at
\* a path only G reserved, or her own replacement that lost, ED-14) present when it is rechecked.
NeverOverOutsideEdit == "NeverOverOutsideEdit" \notin viol

\* BN-10: bytes the person wrote are never destroyed, even by an edit in the last window before the
\* publication: the exchange keeps the file it replaced.
OutsideEditNeverLost == "OutsideEditNeverLost" \notin viol

\* BN-10: a path is written once per node version, never over the bytes it holds.
WrittenOncePerPath == "WrittenOncePerPath" \notin viol

\* BN-9: a node with a forged size is never stored as arrived nor made visible, and no honest holder
\* is blamed for it: the fault is the node's.
ForgedSizeIsFault ==
  /\ (seen /\ forged) => (phase # "stored" /\ done = {})
  /\ \A h \in Holders \ Byz : faults[h] = 0

\* BN-9: only a proven mismatch makes a size fault; a lying holder cannot fault an honest node.
NoFalseSizeFault == phase = "sizeFault" => forged

\* BN-8: a verified group stays verified, whoever left: the fetch resumes, never restarts.
ResumesFromOtherHolder == \A c \in Contents : \A k \in kept[c] : st[c][k] = "good"

\* BN-7: each round of a fetch asks the writer of the content first when it can.
AuthorFirst == "AuthorFirst" \notin viol

\* BN-8 liveness: once G is read, the size is true and some honest holder of the bytes stays connected
\* (or R holds them), the visible copy is eventually at the node's path, unless the person's own file or
\* an edit outside Inkwell holds the path (then the banner asks her, ED-14).
Supplied == /\ seen /\ ~forged
            /\ (Stored(hash) \/ \E h \in Holders \ Byz : conn[h] /\ hash \in has[h])
Visible == path \in done /\ disk[path] = hash
Held == disk[path] = Outside \/ claimed[path]
HolderYields == <>[]Supplied => <>[](Visible \/ Held)

-----------------------------------------------------------------------------
(* Witnesses (reachability, each must be violated): the configurations reach *)
(* the cases the properties are about.                                       *)
NoVisible == ~Visible
NoSizeFault == phase # "sizeFault"
NoResume == ~(phase = "fetching" /\ from = None /\ \E c \in Contents : kept[c] # {} /\ \E h \in Holders : ~conn[h])
NoHeld == ~(seen /\ Held /\ phase = "stored")
NoWindowKept == ~(wr = "checked" /\ Edited(path))
=============================================================================
