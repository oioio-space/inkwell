---------------------------- MODULE BlobArrival ----------------------------
(* Block FM1b-0 (docs/plans/2026-12-14-fm1b-blobs-on-join.md §3), spec       *)
(* §4.10.2 (rules BN-1 to BN-10): how one device R brings in the bytes of    *)
(* one blob node of the project graph G and writes its visible copy. Block   *)
(* FM1b-2d (docs/plans/2026-12-15-fm1b2d-outside-replace.md §2, §3; BN-11,   *)
(* ED-14 amended): a file R's person replaced outside Inkwell is published   *)
(* as a replacement (BN-3) when the node's content is still R's base for the *)
(* path, held under the banner otherwise or on a reader, and can be undone.  *)
(*                                                                            *)
(* R reads the node as G gives it: a path, a content (the blob's BLAKE3      *)
(* hash) and a declared size, true or forged (BN-1: "content" is one scalar, *)
(* "blake3:<hex>:<size>", so a hash and a size never come from two writers;  *)
(* "forged" stands for any size other than the blob's length), and the       *)
(* writer of that content (BN-7: the device whose change wrote it). Peers    *)
(* (Holders) connect and leave, replace the content (after R's own write or *)
(* concurrently with it: BN-5 amended, below), and move the node. A         *)
(* Byzantine holder sends forged slices, lies about the size in a slice's    *)
(* header, says it has nothing, or stays silent. Any writer, honest holder or not, may write a forged size (full  *)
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
(* Not covered (the README's BlobArrival section points here): several blob   *)
(* nodes (each node's arrival is independent but for the 4 transfers and the  *)
(* order by size, which bound time, not safety); what ApplyTree does with a   *)
(* moved file that is hers or onto a taken path (Move leaves it; the new path *)
(* is written or adopted: Inkwell's unchanged copy is renamed, with its       *)
(* record and base, since FM1b-2d); the project quota and its confirmation;   *)
(* "trop gros" (a size over the local file bound: a pure function of the      *)
(* node, never fetched, BN-4); the cap of 64 peers asked per round (two       *)
(* holders here); a deletion replicated to peers (FM1c); timing (30 s, 10 min *)
(* ban): a silent Byzantine holder's request times out at some point, a       *)
(* holder at MaxFaults is never asked again in the run. That no projection    *)
(* clobbers the person's file is FileDocs' NoClobber and UserFileKept (text,  *)
(* ED-7, ED-14), checked at one step; NeverOverOutsideEdit and                *)
(* OutsideEditNeverLost add only the window between the recheck and the       *)
(* publication (spec §14 point 8), and a blob that cannot merge, so it is     *)
(* held.                                                                      *)
(*                                                                            *)
(* BN-11 (FM1b-2d). R may write or only read (canWrite, ED-11). The base of *)
(* a path is the content R last wrote or adopted there, recorded with rec in *)
(* the same step (Publish, Adopt); a publication from the path becomes the   *)
(* base when its bytes are adopted (the claim's settle, which records the    *)
(* SHA-256 too); a file set aside clears both. Her outside bytes, put in the *)
(* store, are the content EditHash, which no peer writes. The FD-3 pass      *)
(* (Found) judges a file changed outside Inkwell at the node's path: a       *)
(* writer whose node content is still the base puts the bytes in the store   *)
(* (PutBlob, a free claim) and the webview then writes the node (WriteNode)  *)
(* only if the content is still the base at that instant (the check and the  *)
(* write of G are one step of the webview); otherwise the file is held and   *)
(* the banner asks (asked). Undo (the toast's « Annuler ») republishes the   *)
(* base while her version is still the node's content and sets her file      *)
(* aside. One edit outside Inkwell is one content, so configurations that    *)
(* publish use MaxOutside = 1.                                                *)
(*                                                                            *)
(* BN-5 amended (FM1b-2d): concurrency is causal, never inferred from local  *)
(* state. G's "content" key holds, as Automerge does, every value written    *)
(* concurrently until a later write that saw them supersedes them (the       *)
(* losing ones are getConflicts' other entries, keyed by "counter@actor"),   *)
(* and its winner is the same everywhere. ownVal is the value of R's last    *)
(* write of "content" (WriteNode, KeepMine, Undo); ownLive, whether that     *)
(* write is still one of the key's values. A peer's replacement either saw   *)
(* R's write (sequential: it supersedes it, ownLive goes) or did not         *)
(* (concurrent with R's write, then the current winner: it wins here, and R's *)
(* value stays a losing conflict). A concurrent replacement that loses to R's *)
(* changes nothing R projects (the peer's own BN-5) and is not modelled. The  *)
(* claim of a published version settles (Settle: rec and base become her     *)
(* version, the file Inkwell's) whatever version came since, as SettleClaim  *)
(* does; her file is then judged by OwnLoss, not by the claim.               *)
(*                                                                            *)
(* BN-13 (FM1b-5, docs/plans/2026-12-15-fm1b5-blob-versions.md §2, §3):      *)
(* going back to an earlier version. The person picks a version c her store  *)
(* holds (RestorePick: ReviveBlob confirms it is stored and marks it recent, *)
(* so the store's collection spares it; shown is the winner the list         *)
(* showed). The webview then writes content = c (RestoreWrite) only if the   *)
(* winner is still shown, with the size the store returned (never the        *)
(* historical string's, which any writer may have forged: pickF), and never  *)
(* the disk (BN-10 writes the copy). Collect is the store dropping a version *)
(* that is not the current one and not revived (UnreferencedTTL); it runs    *)
(* only in configurations that restore (MaxRestores > 0, overridden in the   *)
(* config), so the others keep their state spaces. The list is G's history   *)
(* (hist: the contents written to the node, BN-12), of which only the stored *)
(* ones offer the action. « Annuler » (BN-11) follows the same rule since    *)
(* FM1b-5: Go revives the base first (UndoHeld). Abstractions: a version     *)
(* whose copy is on disk, or the base « Annuler » republishes while its      *)
(* toast lives (10 s against 30 days), is not collected; the revive lasts    *)
(* until the write (1 h against milliseconds).                               *)
(*                                                                            *)
(* FM1b-4f3b (docs/plans/2026-12-20-fm1b4f3b-blob-path-state.md §1, §2;     *)
(* BN-8, BN-10): one state per path and version. The person deletes a file   *)
(* outside Inkwell (RemoveOutside, budget MaxRemoves): Inkwell's copy, or    *)
(* her edit held under the banner, or puts the node's bytes back over that  *)
(* edit (GiveBack). R reads the path's state (BlobState): a done copy read   *)
(* absent is due again at once, without a restart or a new version          *)
(* (Release); a held path read gone or holding the node's bytes is held no   *)
(* more (ReleaseHeld), then written again or adopted. A rewrite after the release is not a  *)
(* second write of the path (WrittenOncePerPath counts done paths). Her      *)
(* claimed file, an edit not yet judged and a file « Annuler » can act on    *)
(* are not deleted here: removing them withdraws her own publication         *)
(* (BN-11), not a copy. MaxRemoves is a definition (0), set by               *)
(* BlobArrivalRemove.cfg, so the other configurations never delete. A path   *)
(* absent at the recheck is published by a rename without replacement       *)
(* (wr = "absent", NoReplace), as Project.publishAbsentLocked does: once a   *)
(* copy can be deleted, the exchange used for every path before moved away a *)
(* file she created in the last window from the deleted copy's version.      *)
(*                                                                            *)
(* FM1c-2a1 (docs/plans/2026-12-31-fm1c-files-split.md D4; spec §4.10.3 FO-2, *)
(* FO-6, FO-7): the node was moved away and the person puts a file with the   *)
(* node's first bytes at its first path. That file is another file: its node  *)
(* takes the next rank, since rank 1 is the moved node's id. nw holds its     *)
(* publication, in two requests: Store (Go reads and stores, claims nothing), *)
(* then Claim, which names the node id the webview picked from G; then the    *)
(* mark, the node and the settlement, with one crash of the webview at any    *)
(* step and the file changed at any step before the mark. A hostile writer    *)
(* may hold rank 2 (occ), elsewhere or at the file's own path with a node     *)
(* that is no blob (oh). The file is nw's alone: disk, rec and claimed stay   *)
(* the moved node's, so the two never meet at a path (one move). NewFile is a *)
(* definition (FALSE), set by BlobArrivalRanked.cfg.                          *)
(*                                                                            *)
(* Ghost variables, read by no rule: viol, the safety observations that     *)
(* failed on some step (empty in the sound model); seenAt, whether the      *)
(* person's file held the path at the recheck (NeverOverOutsideEdit); kept,  *)
(* the groups ever verified since the last discard (ResumesFromOtherHolder); *)
(* orig, the version her file at each path stems from: the file her outside *)
(* edit replaced (None: she created it), or the content she published from   *)
(* there; the ground truth of a divergence, independent of base; undone,     *)
(* she pressed « Annuler ».                                                   *)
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
  MaxOutside,  \* edits outside Inkwell
  EditHash,    \* the content of her outside bytes once in the store (BN-11); no peer writes it
  CanWrite     \* whether R can write (ED-11): a subset of BOOLEAN

Self == "self"           \* R, as the writer of its own republished bytes
None == "none"
Outside == "outside"     \* bytes the person wrote outside Inkwell
Groups == 1..NG
\* What peers write: never her outside bytes (one edit, one content).
PeerContents == Contents \ {EditHash}
\* Versions the person goes back to (BN-13). A definition, not a constant, so that the configurations
\* written before FM1b-5 stay as they are: BlobArrivalRestore.cfg sets it ("MaxRestores = 1").
MaxRestores == 0
\* Files deleted, or given back (the node's bytes), outside Inkwell (BN-8, BN-10; FM1b-4f3b). A definition for the same reason: BlobArrivalRemove.cfg sets it.
MaxRemoves == 0
\* A file put where the moved node was first found (FO-6; FM1c-2a1). A definition for the same
\* reason: BlobArrivalRanked.cfg sets it.
NewFile == FALSE

ASSUME /\ Byz \subseteq Holders /\ InitWriter \in Holders /\ InitHash \in Contents /\ InitPath \in Paths
       /\ InitForged \subseteq BOOLEAN /\ ReplForged \subseteq BOOLEAN /\ OwnRepl \subseteq BOOLEAN
       /\ NG >= 1 /\ MaxFaults >= 1 /\ Cardinality(Contents) >= 3
       /\ EditHash \in Contents /\ InitHash # EditHash /\ CanWrite \subseteq BOOLEAN /\ CanWrite # {}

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
             \* (the path held a file at the recheck: an exchange), "absent" (it held none: a rename without replacement)
  seenAt,    \* ghost: the person's file held the path when the publication was rechecked
  repls, moves, flaps, outs,  \* environment budgets
  kept,      \* ghost: [Contents -> SUBSET Groups], groups verified since the last discard
  viol,      \* ghost: safety observations that failed
  canWrite,  \* R can write (ED-11), fixed at the start
  base,      \* [Paths -> Contents \cup {None}]: the content R last wrote or adopted at the path (BN-11)
  asked,     \* paths whose file changed outside Inkwell is held under the ED-14 banner
  pending,   \* the path whose bytes were put in the store by the FD-3 pass, the node write due; or None
  undoAt,    \* the path of her last published outside edit while « Annuler » can act, or None
  undoTo,    \* the base that « Annuler » republishes, or None
  aside,     \* bytes set aside under a local, excluded name (« Prendre la leur », « Annuler »)
  orig,      \* ghost: [Paths -> Contents \cup {None}], the version her file at the path stems from
  undone,    \* ghost: she pressed « Annuler »
  ownVal,    \* the value of R's last write of the node's content in G, or None (BN-5)
  ownLive,   \* R's last write is still a value of content: the winner or a losing conflict (BN-5)
  pick,      \* the version the person is going back to, revived, its write due; or None (BN-13)
  shown,     \* the winning content the version list showed when she picked, or None (BN-13)
  pickF,     \* whether the picked version's historical size string is forged (BN-13)
  restores,  \* environment budget: versions picked
  hist,      \* the contents written to the node in G's history (BN-12), kept only where it is read (Wrote)
  lost,      \* the path of her bytes the FD-3 pass put whose node write lost to another version, or None (BN-11)
  removes,   \* environment budget: files deleted or given back (the node's bytes) outside Inkwell (FM1b-4f3b)
  nw         \* the publication of the file put where the moved node was first found (FO-6, FM1c-2a1): NewStates

\* R's own write of content in G, as Automerge's conflicts of the key show it (BN-5).
ownW == <<ownVal, ownLive>>
\* The FM1b-5 variables (BN-13).
rp == <<pick, shown, pickF, restores>>
rs == <<rp, hist>>
\* The FM1b-2d, FM1b-5 and FM1b-4f3b variables, unchanged by the steps that do not name them.
bo == <<canWrite, base, asked, pending, undoAt, undoTo, aside, orig, undone, ownW, rs, lost, removes>>
bn == <<bo, nw>>
\* G's history gains x (BN-12). Kept only in configurations that restore, the one place it is read, so that
\* the others keep their state spaces.
Wrote(x) == IF MaxRestores > 0 THEN hist \cup {x} ELSE hist

\* Every variable but nw.
arrival == <<seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
             disk, rec, claimed, done, wr, seenAt, repls, moves, flaps, outs, kept, viol, bo>>
vars == <<arrival, nw>>

\* The new file (FO-6): st, how far its publication is (stored: request 1 answered, claimed: request 2 took the
\* path, pending; marked; node: written in G; settled; retired: the claim ended before any mark; ended: marked,
\* its node absent after a crash; other: other bytes, another file); rank, the rank its claim names (0: none);
\* up, the webview's publication runs (lost by a crash); chg, the file changed since it was found; occ, the
\* ranks above 1 other nodes hold; oh, whether such a node is at the file's path and no blob node; g, the ranks of its
\* own nodes in G; cr, whether a crash came; bad, a ghost: a claim took bytes the store does not hold.
NewStates == [st : {"none", "file", "stored", "claimed", "marked", "node", "settled", "retired", "ended", "other"},
              rank : 0..3, up : BOOLEAN, chg : BOOLEAN, occ : {{}, {2}}, oh : BOOLEAN, g : SUBSET {2, 3},
              cr : BOOLEAN, bad : BOOLEAN]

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
\* Ground truth of BN-5, from G's causal state, never a rule: the file at p holds R's own write of content,
\* which lost to a concurrent one and is still among the key's values.
ConcLoss(p) == ownLive /\ ownVal # hash /\ disk[p] = ownVal
\* Her file at p is her own published version (orig, ghost), superseded by a version that saw it:
\* sequential, not a divergence (Inkwell's copy of a peer's equal value is not her file).
Superseded(p) == ownVal # None /\ ~ownLive /\ disk[p] = ownVal /\ orig[p] = ownVal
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
\* BN-5: her settled file at p holds R's own write of content, which lost to a concurrent one: it is still
\* in the key's conflicts (ownLive) and is not the winner. A version that saw hers superseded it instead.
OwnLoss(p) == ~claimed[p] /\ ownLive /\ ownVal # hash /\ disk[p] = ownVal /\ rec[p] = ownVal
\* The path is Inkwell's to write: unchanged since its last write, and not the person's own file.
Free(p) == Unchanged(p) /\ NotHers(p) /\ ~OwnLoss(p)
\* BN-10: after the bytes are streamed, the file is compared again just before the publication.
DoRecheck == TRUE
\* BN-10: the publication exchanges the files and keeps the one it replaced when it was not Inkwell's.
KeepReplaced == TRUE
\* BN-10, §14 point 8 (FM1b-4f3b): a path absent at the recheck is published by a rename without replacement
\* (Project.publishAbsentLocked): a file that appears in the last window stays, and nothing is published.
AbsentNoReplace == TRUE
\* BN-8, BN-10: a copy held by the person's file is not settled for good: once she takes theirs (TakeTheirs,
\* « Prendre la leur »: Files.SetAside moves her file aside and releases the path), the copy at that path is
\* due again (mutant HeldLatches keeps it done).
DueAgain(p) == done \ {p}
\* BN-8, BN-10 (FM1b-4f3b): a copy whose file R reads absent (deleted outside Inkwell) is no longer done:
\* it is due again at once, not after a restart or a new version.
Released(p) == done \ {p}
\* BN-8 (FM1b-4f3b): a held path whose file R reads gone is held no more: the banner's question goes and the
\* copy is due (written again).
HeldGoneReleased(p) == asked \ {p}
\* BN-8 (FM1b-4f3b): a held path whose file R reads holding the node's bytes is held no more: the question goes
\* and Adopt records the file as the copy (nothing written).
HeldVisibleReleased(p) == asked \ {p}
\* BN-11: the base is recorded with rec, in the same step as the bytes land (Publish, Adopt).
BaseOnWrite(p) == [base EXCEPT ![p] = hash]
\* BN-11: nothing is recorded when the bytes start streaming (they have not landed).
BaseAtStream(p) == base
\* BN-11: the node's content is still the base of the path: no other version came since.
StillBase(p) == hash = base[p]
\* ED-11, BN-3: only a device that can write publishes.
CanPublish == canWrite
\* BN-11: the FD-3 pass publishes a file changed outside Inkwell on a writer whose node is unmoved.
PublishFound(p) == CanPublish /\ StillBase(p)
\* Her bytes the FD-3 pass put in the store (claimed) whose node write never happened: another version came
\* between PutBlob and the write (WriteNode found the content no longer the base).
Unwritten(p) == lost = p /\ claimed[p] /\ disk[p] = EditHash /\ pending # p
\* BN-11 (« un fichier tenu est jugé de nouveau à chaque nouvelle version »), her unwritten bytes too: on
\* each new version they are judged as a found file is, so published when the content came back to her
\* base, never kept asked.
RejudgeUnwritten(p) == PublishFound(p)
\* BN-3: after PutBlob, the webview writes the node.
WritesNode == TRUE
\* BN-11: a held file is judged again on each new version: the question goes, and the FD-3 pass judges
\* it anew (published if the content came back to her base).
Rejudge == {}
\* BN-11: the base moves with the record when ApplyTree renames the copy of a moved node.
BaseOnRename(o, p) == [base EXCEPT ![p] = base[o], ![o] = None]
\* BN-11: « Annuler » acts while her published version is still the node's content.
UndoReady == hash = EditHash
\* BN-11 « Annuler » as BN-13 (FM1b-5): Go revives the base first (ReviveBlob) and nothing is written when the
\* store no longer holds it (G came back to a base whose bytes were collected: the toast's action fails).
UndoHeld == Stored(undoTo)
\* BN-11: « Annuler » sets her edited file aside (local, excluded), like « Prendre la leur ».
UndoAside(p) == aside \cup ({disk[p]} \ {None})
\* BN-13, ED-11: only a device that can write goes back to a version.
CanRestore == canWrite
\* BN-13 step 1: ReviveBlob marks the picked version recent, so the store's collection spares it.
Revived(c) == c = pick
\* BN-13 step 2: content is rewritten only if the winner is still the one the list showed (onlyIfHash).
RestoreGuard == hash = shown
\* BN-13 step 2: the size comes from the store (the blob's length), never from the historical string.
RestoreForged == FALSE
\* BN-13: the restore writes G only; the visible copy is BN-10's (WriteStart, Recheck, Publish).
RestoreDisk(p) == disk
\* FO-2: the rank of the file found at the moved node's first path, with its first bytes: the smallest that no
\* node now elsewhere holds (rank 1 is the moved node's).
RightRank == CHOOSE k \in 2..3 : k \notin nw.occ /\ \A j \in 2..(k - 1) : j \in nw.occ
\* FO-6: the claim names the right rank at once: the webview judges it from G before request 2.
ClaimRank == RightRank
\* FO-6: Go takes the claim only if the file still holds the bytes request 1 stored (else « changed »).
ClaimChecks == TRUE
\* FO-7: a pending claim is resumed by the node id it names, whatever its rank.
ResumesRank(k) == TRUE
\* FO-10: the claimed id is judged again right before the node is written, and at each resumption: held by a node
\* that is not this image's (elsewhere, or here and no blob node: nw.oh), it is taken.
TakenAtWrite == nw.rank \in nw.occ
TakenAtResume == nw.rank \in nw.occ
\* FO-10: such a claim ends without a « retired » record: the file is found again, at the next rank.
TakenEnds == "file"
\* BN-13, BN-11: the restore's toast replaces the previous one, so a pending « Annuler » no longer acts.
RestoreEndsUndo == TRUE

-----------------------------------------------------------------------------
Init ==
  /\ seen = FALSE
  /\ path = InitPath
  /\ hash = InitHash
  /\ forged \in InitForged
  /\ writer = InitWriter
  /\ conn \in [Holders -> BOOLEAN]
  \* The writer holds its content; any other holder may hold anything.
  /\ has \in {f \in [Holders -> SUBSET PeerContents] : InitHash \in f[InitWriter]}
  /\ faults = [h \in Holders |-> 0]
  /\ phase = "idle"
  /\ from = None
  /\ tried = {}
  /\ missing = {}
  /\ done = {}
  /\ wr = None /\ seenAt = FALSE
  /\ repls = 0 /\ moves = 0 /\ flaps = 0 /\ outs = 0
  /\ viol = {}
  /\ canWrite \in CanWrite
  /\ asked = {} /\ pending = None /\ undoAt = None /\ undoTo = None /\ aside = {}
  /\ orig = [p \in Paths |-> None] /\ undone = FALSE
  /\ pick = None /\ shown = None /\ pickF = FALSE /\ restores = 0 /\ lost = None /\ removes = 0
  /\ \E o \in (IF NewFile THEN {{}, {2}} ELSE {{}}) :
       nw = [st |-> "none", rank |-> 0, up |-> FALSE, chg |-> FALSE, occ |-> o, oh |-> FALSE, g |-> {}, cr |-> FALSE,
             bad |-> FALSE]
  \* R's own replacement that lost (only a writer publishes): her bytes (another content) at the path,
  \* hers, in her store, its base (she published it from there).
  /\ \E own \in OwnRepl :
       LET mine == CHOOSE c \in Contents : c \notin {InitHash, EditHash} IN
       /\ own => canWrite
       /\ st = [c \in Contents |-> IF own /\ c = mine THEN Full ELSE Absent]
       /\ kept = [c \in Contents |-> IF own /\ c = mine THEN Groups ELSE {}]
       /\ disk = [p \in Paths |-> IF own /\ p = InitPath THEN mine ELSE None]
       /\ rec = disk
       /\ base = disk
       /\ claimed = [p \in Paths |-> own /\ p = InitPath]
       \* her replacement is a losing conflict of the content at the start
       /\ ownVal = (IF own THEN mine ELSE None)
       /\ ownLive = own
       /\ hist = IF MaxRestores > 0 THEN {InitHash} \cup (IF own THEN {mine} ELSE {}) ELSE {}

\* A new node version: the fetch starts over (its store stays).
Reset == /\ phase' = "idle" /\ from' = None /\ tried' = {} /\ missing' = {} /\ done' = {}

-----------------------------------------------------------------------------
(* Environment.                                                               *)

\* G reaches R with the node.
Seen == /\ ~seen /\ seen' = TRUE
        /\ UNCHANGED <<wr, seenAt, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                       disk, rec, claimed, done, repls, moves, flaps, outs, kept, viol>>
        /\ UNCHANGED bn

Join(h) == /\ ~conn[h] /\ flaps < MaxFlaps
           /\ conn' = [conn EXCEPT ![h] = TRUE] /\ flaps' = flaps + 1
           /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, has, st, phase, from, tried, missing, faults,
                          disk, rec, claimed, done, repls, moves, outs, kept, viol>>
           /\ UNCHANGED bn

Leave(h) == /\ conn[h] /\ flaps < MaxFlaps
            /\ conn' = [conn EXCEPT ![h] = FALSE] /\ flaps' = flaps + 1
            /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, has, st, phase, from, tried, missing, faults,
                           disk, rec, claimed, done, repls, moves, outs, kept, viol>>
            /\ UNCHANGED bn

\* A peer replaces the content: it holds its bytes. A held file is judged again against the new version
\* (BN-11: the FD-3 pass judges each version). Sequential (conc FALSE): the peer saw the current values,
\* R's write included, and supersedes them all. Concurrent (conc TRUE): the peer did not see R's last write,
\* the winner now, and its value wins (BN-5); R's stays a losing conflict of the key.
Replace(h, c, f, conc) ==
  /\ seen /\ wr = None /\ repls < MaxRepl /\ <<c, f>> # <<hash, forged>> /\ f \in ReplForged
  /\ conc => (ownLive /\ hash = ownVal)
  /\ hash' = c /\ forged' = f /\ writer' = h /\ repls' = repls + 1
  /\ has' = [has EXCEPT ![h] = @ \cup {c}]
  /\ ownLive' = (conc /\ ownLive)
  /\ Reset /\ asked' = Rejudge
  /\ UNCHANGED <<wr, seenAt, seen, path, conn, st, faults, disk, rec, claimed, moves, flaps, outs, kept, viol>>
  /\ hist' = Wrote(c)
  /\ UNCHANGED <<canWrite, base, pending, undoAt, undoTo, aside, orig, undone, ownVal, rp, lost, removes, nw>>

\* ApplyTree renames the copy of a moved node when it is Inkwell's (unchanged since its last write, not
\* her claimed file) and the new path is free; otherwise the file at the old path stays.
MovesCopy(o, p) == disk[o] \in Contents /\ disk[o] = rec[o] /\ ~claimed[o] /\ disk[p] = None

\* A peer moves the node. R applies it (ApplyTree): the copy follows with its record and its base, and
\* « Annuler » with it; the ghost orig follows the file.
Move(p) ==
  LET o == path IN
  /\ seen /\ wr = None /\ moves < MaxMoves /\ p # o
  /\ path' = p /\ moves' = moves + 1 /\ done' = {}
  /\ IF MovesCopy(o, p)
     THEN /\ disk' = [disk EXCEPT ![p] = disk[o], ![o] = None]
          /\ rec' = [rec EXCEPT ![p] = rec[o], ![o] = None]
          /\ base' = BaseOnRename(o, p)
          /\ orig' = [orig EXCEPT ![p] = orig[o], ![o] = None]
          /\ undoAt' = IF undoAt = o THEN p ELSE undoAt
     ELSE UNCHANGED <<disk, rec, base, orig, undoAt>>
  /\ UNCHANGED <<wr, seenAt, seen, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                 claimed, repls, flaps, outs, kept, viol>>
  /\ UNCHANGED <<canWrite, asked, pending, undoTo, aside, undone, ownW, rs, lost, removes, nw>>

\* The person writes the file at p outside Inkwell. Ghost: a file she writes where she deleted Inkwell's copy
\* (the record survives the deletion: FM1b-4f3b) stems from that copy, which she had.
EditOutside(p) ==
  /\ outs < MaxOutside /\ disk[p] # Outside
  /\ disk' = [disk EXCEPT ![p] = Outside] /\ outs' = outs + 1
  /\ orig' = [orig EXCEPT ![p] = IF disk[p] = None /\ rec[p] # None THEN rec[p] ELSE disk[p]]
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                 rec, claimed, done, repls, moves, flaps, kept, viol>>
  /\ UNCHANGED <<canWrite, base, asked, pending, undoAt, undoTo, aside, undone, ownW, rs, lost, removes, nw>>

\* The person deletes the file at p outside Inkwell (FM1b-4f3b): Inkwell's copy, or her edit held under the
\* banner (written and held for one version: the reported defect). At any step, during a publication too.
\* The deletion is not replicated (FM1c). Not while « Annuler » can act on the file (undoAt): the toast sets
\* it aside, and UndoLosesNothing reads her bytes in a file or set aside, which a file she deleted is neither
\* (her own choice, not a loss).
RemoveOutside(p) ==
  /\ removes < MaxRemoves /\ ~claimed[p] /\ undoAt # p
  /\ \/ disk[p] \in Contents /\ disk[p] = rec[p]
     \/ disk[p] = Outside /\ p \in asked
  /\ disk' = [disk EXCEPT ![p] = None] /\ removes' = removes + 1
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                 rec, claimed, done, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED <<canWrite, base, asked, pending, undoAt, undoTo, aside, orig, undone, ownW, rs, lost, nw>>

\* The person puts the node's bytes back at p outside Inkwell (FM1b-4f3b): her edit held under the banner is
\* replaced by the version the node names (a copy she kept, the project's file saved again). Same budget as
\* RemoveOutside: the file operations whose reading releases a held path. Only the copy Inkwell wrote there
\* (rec): the model names her edits Outside and judges no other version on disk, so bytes she gets elsewhere,
\* which a later version would leave neither hers nor Inkwell's, are not modelled (her held edit undone).
GiveBack(p) ==
  /\ removes < MaxRemoves /\ p \in asked /\ disk[p] = Outside /\ ~claimed[p] /\ undoAt # p /\ rec[p] = hash
  /\ disk' = [disk EXCEPT ![p] = hash] /\ removes' = removes + 1
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                 rec, claimed, done, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED <<canWrite, base, asked, pending, undoAt, undoTo, aside, orig, undone, ownW, rs, lost, nw>>

\* The ED-14 banner is up at p: a file changed outside Inkwell held there (asked); her own claimed file
\* whose content is not the node's and no node write is due, unless it is R's write that a later version
\* superseded (BN-5: her replacement that lost, or bytes whose node write never happened); or her settled
\* file whose version lost to a concurrent one (OwnLoss, BN-5). Her claimed file changed outside Inkwell
\* again is a found file: the FD-3 pass judges it (Found). Her unwritten bytes are judged again on each
\* version (JudgeAgain): no banner once the content is back to her base.
Question(p) == \/ p \in asked
               \/ /\ claimed[p] /\ disk[p] \in Contents /\ pending # p /\ disk[p] # hash
                  /\ (disk[p] # ownVal \/ ownLive)
                  /\ ~(Unwritten(p) /\ RejudgeUnwritten(p))
               \/ OwnLoss(p)

\* ED-14 banner, « Garder le mien » (a writer's banner only): her bytes (her replacement that lost, or a
\* file changed outside Inkwell, put in the store first) are republished, a new change after the
\* winner's, so they win everywhere (BN-5).
KeepMine ==
  /\ seen /\ wr = None /\ pending = None /\ Question(path) /\ disk[path] # None /\ disk[path] # hash
  /\ CanPublish
  /\ LET mine == IF disk[path] = Outside THEN EditHash ELSE disk[path] IN
     /\ hash' = mine /\ forged' = FALSE /\ writer' = Self
     /\ disk' = [disk EXCEPT ![path] = mine] /\ claimed' = [claimed EXCEPT ![path] = TRUE]
     /\ st' = [st EXCEPT ![mine] = Full] /\ kept' = [kept EXCEPT ![mine] = Groups]
     /\ orig' = [orig EXCEPT ![path] = mine]
     \* a write that saw both values: it supersedes the conflict (BN-5)
     /\ ownVal' = mine /\ ownLive' = TRUE
     /\ hist' = Wrote(mine)
  /\ asked' = asked \ {path}
  /\ viol' = IF ~canWrite THEN viol \cup {"ReaderNeverPublishes"} ELSE viol
  /\ Reset
  /\ UNCHANGED <<wr, seenAt, seen, path, conn, has, faults, rec, repls, moves, flaps, outs>>
  /\ lost' = IF lost = path THEN None ELSE lost
  /\ UNCHANGED <<canWrite, base, pending, undoAt, undoTo, aside, undone, rp, removes, nw>>

\* « Prendre la leur » (the writer's banner), « Reprendre la version du projet » (the reader's, its one
\* action): Go moves her file aside under a local, unshared name (SetAside, FD-7); the record of the
\* path, and the base with it, are cleared.
TakeTheirs ==
  /\ seen /\ wr = None /\ Question(path) /\ disk[path] # hash
  /\ disk' = [disk EXCEPT ![path] = None] /\ rec' = [rec EXCEPT ![path] = None]
  /\ claimed' = [claimed EXCEPT ![path] = FALSE] /\ done' = DueAgain(path)
  /\ base' = [base EXCEPT ![path] = None] /\ asked' = asked \ {path}
  /\ aside' = aside \cup ({disk[path]} \ {None})
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                 repls, moves, flaps, outs, kept, viol>>
  /\ lost' = IF lost = path THEN None ELSE lost
  /\ UNCHANGED <<canWrite, pending, undoAt, undoTo, orig, undone, ownW, rs, removes, nw>>

\* « Annuler » (the toast after her outside edit was published, BN-11): the base is republished as a new
\* replacement (its bytes are in the store: they were the projection) and her file is set aside.
Undo ==
  /\ undoAt # None /\ wr = None /\ pending = None /\ UndoReady /\ UndoHeld
  /\ LET p == undoAt IN
     /\ hash' = undoTo /\ forged' = FALSE /\ writer' = Self
     /\ aside' = UndoAside(p)
     /\ disk' = [disk EXCEPT ![p] = None] /\ rec' = [rec EXCEPT ![p] = None]
     /\ base' = [base EXCEPT ![p] = None] /\ claimed' = [claimed EXCEPT ![p] = FALSE]
  /\ undoAt' = None /\ undoTo' = None /\ undone' = TRUE
  /\ ownVal' = undoTo /\ ownLive' = TRUE
  \* Over a version that came after hers (not hers, not the base she undoes to): a lost update.
  /\ viol' = viol \cup (IF hash \notin {EditHash, undoTo} THEN {"PublishOnlyUnmoved"} ELSE {})
                  \cup (IF ~canWrite THEN {"ReaderNeverPublishes"} ELSE {})
                  \cup (IF ~Stored(undoTo) THEN {"OwnWriteHeld"} ELSE {})
  /\ Reset
  /\ UNCHANGED <<wr, seenAt, seen, path, conn, has, st, faults, repls, moves, flaps, outs, kept>>
  /\ UNCHANGED <<canWrite, asked, pending, orig, rs, lost, removes, nw>>

-----------------------------------------------------------------------------
(* R: the arrival (BN-8).                                                     *)

\* The blob is already in the store: the declared size is checked against its length, no network.
HaveIt ==
  /\ seen /\ phase = "idle" /\ Stored(hash)
  /\ phase' = IF ~forged \/ ~StoredSizeChecked THEN "stored" ELSE "sizeFault"
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, from, tried, missing, faults,
                 disk, rec, claimed, done, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED bn

\* Wanted: a fetch starts when some holder can be asked.
Want ==
  /\ seen /\ phase = "idle" /\ ~Stored(hash) /\ Up # {}
  /\ phase' = "fetching" /\ from' = None /\ tried' = {} /\ missing' = {}
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, faults, disk, rec, claimed, done,
                 repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED bn

\* Ask h: the writer first, then each other holder once per round (BN-7).
Ask(h) ==
  /\ phase = "fetching" /\ from = None /\ ~Complete(hash) /\ h \in Askable \ tried /\ AuthorRule(h)
  /\ from' = h /\ tried' = tried \cup {h}
  /\ viol' = IF tried = {} /\ writer \in Askable /\ h # writer THEN viol \cup {"AuthorFirst"} ELSE viol
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, missing, faults, disk, rec,
                 claimed, done, repls, moves, flaps, outs, kept>>
  /\ UNCHANGED bn

\* Every askable holder was asked in this round: a new round.
NewRound ==
  /\ phase = "fetching" /\ from = None /\ ~Complete(hash) /\ Askable # {} /\ Askable \subseteq tried
  /\ tried' = {}
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, missing, faults, disk, rec,
                 claimed, done, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED bn

\* Nobody left to ask: wait for a holder (Want again). A complete download needs nobody (Finish).
NoPeer ==
  /\ phase = "fetching" /\ from = None /\ ~Complete(hash) /\ Askable = {}
  /\ phase' = IF RetryNoPeer THEN "idle" ELSE "gaveUp"
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, from, tried, missing, faults, disk, rec,
                 claimed, done, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED bn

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
  /\ UNCHANGED bn

\* An honest holder without the blob says so; a Byzantine one may say so anyway.
Missing(h) ==
  /\ phase = "fetching" /\ from = h /\ conn[h] /\ (hash \notin has[h] \/ h \in Byz)
  /\ missing' = missing \cup {h} /\ from' = None
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, tried, faults, disk, rec, claimed,
                 done, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED bn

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
  /\ UNCHANGED bn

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
  /\ UNCHANGED bn

\* A Byzantine holder stays silent: no byte for 30 s ends the request (§8.1), R asks another.
Timeout ==
  /\ phase = "fetching" /\ from \in Byz /\ conn[from]
  /\ from' = None
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, tried, missing, faults, disk, rec,
                 claimed, done, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED bn

\* The holder asked has left: the fetch goes on with another, from the verified groups (BN-8).
Lost ==
  /\ phase = "fetching" /\ from # None /\ ~conn[from] /\ LeaveFrees
  /\ from' = None /\ st' = [st EXCEPT ![hash] = OnLeave(hash)]
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, phase, tried, missing, faults, disk, rec,
                 claimed, done, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED bn

\* Every group is present: the whole blob is checked against the hash (finish), then stored.
Finish ==
  /\ phase = "fetching" /\ Complete(hash)
  /\ from' = None
  /\ IF Stored(hash)
     THEN phase' = "stored" /\ UNCHANGED <<wr, seenAt, st, kept>>
     ELSE phase' = phase /\ st' = [st EXCEPT ![hash] = Absent] /\ kept' = [kept EXCEPT ![hash] = {}]
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, tried, missing, faults, disk, rec, claimed,
                 done, repls, moves, flaps, outs, viol>>
  /\ UNCHANGED bn

\* The visible copy of the node is written at its path, from the store (BN-10), in three steps: the
\* bytes stream from the store into a temporary file (WriteStart), the file at the path is compared
\* again with what Inkwell last wrote (Recheck), then the temporary file is published by an exchange
\* that keeps the file it replaced (Publish). The person's editor is another process: an edit may land
\* between any two steps, the last window included (no file system compares content at a rename).
WriteStart ==
  LET p == path IN
  /\ seen /\ wr = None /\ WriteReady /\ Fresh(p) /\ Free(p)
  /\ wr' = "streaming" /\ base' = BaseAtStream(p)
  /\ viol' = viol
             \cup (IF ~Stored(hash) \/ forged THEN {"VisibleOnlyVerified"} ELSE {})
             \cup (IF p \in done \/ disk[p] = hash THEN {"WrittenOncePerPath"} ELSE {})
  /\ UNCHANGED <<seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing,
                 faults, disk, rec, claimed, done, repls, moves, flaps, outs, kept>>
  /\ UNCHANGED <<canWrite, asked, pending, undoAt, undoTo, aside, orig, undone, ownW, rs, lost, removes, nw>>

\* The streamed bytes are checked (WriteAtomicFrom); the file at the path is compared again: changed
\* meanwhile, the publication is dropped and nothing is written.
Recheck ==
  LET p == path IN
  /\ wr = "streaming"
  /\ IF DoRecheck /\ ~Free(p)
     THEN wr' = None /\ UNCHANGED seenAt
     ELSE wr' = (IF disk[p] = None THEN "absent" ELSE "checked") /\ seenAt' = Edited(p)
  /\ UNCHANGED <<seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing,
                 faults, disk, rec, claimed, done, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED bn

\* The temporary file takes the path by an exchange; the replaced file is examined: if it is not what
\* Inkwell last wrote (an edit in the last window), it is kept under a local name, never destroyed. A path
\* absent at the recheck takes it by a rename without replacement: a file she created since stays, and
\* nothing is written (NoReplace).
NoReplace ==
  /\ wr = "absent" /\ disk[path] # None /\ AbsentNoReplace
  /\ wr' = None
  /\ UNCHANGED <<seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing,
                 faults, disk, rec, claimed, done, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED bn

Publish ==
  LET p == path IN
  /\ \/ wr = "checked"
     \/ wr = "absent" /\ (disk[p] = None \/ ~AbsentNoReplace)
  /\ wr' = None
  /\ disk' = [disk EXCEPT ![p] = hash] /\ rec' = [rec EXCEPT ![p] = hash] /\ base' = BaseOnWrite(p)
  /\ claimed' = [claimed EXCEPT ![p] = FALSE] /\ done' = done \cup {p}
  /\ viol' = viol
             \cup (IF seenAt THEN {"NeverOverOutsideEdit"} ELSE {})
             \cup (IF Edited(p) /\ ~KeepReplaced THEN {"OutsideEditNeverLost"} ELSE {})
             \cup (IF ConcLoss(p) THEN {"ConcurrentLoserAsked"} ELSE {})
  \* ghost: the copy of R's own live write (« Annuler », a restore) is a content she published from there,
  \* unless the banner still asks about the file it replaced (kept by the exchange)
  /\ orig' = IF ownLive /\ ownVal = hash /\ p \notin asked THEN [orig EXCEPT ![p] = hash] ELSE orig
  /\ UNCHANGED <<seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing,
                 faults, repls, moves, flaps, outs, kept>>
  /\ UNCHANGED <<canWrite, asked, pending, undoAt, undoTo, aside, undone, ownW, rs, lost, removes, nw>>

\* The file at the path holds these bytes already: recorded, never rewritten; from here on it follows
\* the tree (WriteBlob: "the file is that version already").
Adopt ==
  LET p == path IN
  /\ seen /\ wr = None /\ phase = "stored" /\ p \notin done /\ disk[p] = hash
  /\ rec' = [rec EXCEPT ![p] = hash] /\ base' = BaseOnWrite(p)
  /\ claimed' = [claimed EXCEPT ![p] = FALSE] /\ done' = done \cup {p}
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                 disk, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED <<canWrite, asked, pending, undoAt, undoTo, aside, orig, undone, ownW, rs, lost, removes, nw>>

\* The claim of her published version settles (SettleClaim, after SetReferenced): Go records her version
\* as the path's record and base, and the file follows the tree from here on, whatever version came
\* since (BN-3). Only a version R wrote in G settles; bytes whose node write never happened stay claimed.
Settle ==
  \E p \in Paths :
    /\ claimed[p] /\ ownVal # None /\ disk[p] = ownVal /\ pending # p
    /\ rec' = [rec EXCEPT ![p] = disk[p]] /\ base' = [base EXCEPT ![p] = disk[p]]
    /\ claimed' = [claimed EXCEPT ![p] = FALSE]
    /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                   disk, done, repls, moves, flaps, outs, kept, viol>>
    /\ UNCHANGED <<canWrite, asked, pending, undoAt, undoTo, aside, orig, undone, ownW, rs, lost, removes, nw>>

\* R reads the path of a done copy absent (BN-8, BN-10, FM1b-4f3b): the watcher reports a deleted file that
\* has a record (project.decide; a file Inkwell set aside or moved has none), BlobState reads it, and the copy
\* is due again.
Release(p) ==
  /\ p \in done /\ disk[p] = None /\ rec[p] # None
  /\ done' = Released(p)
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                 disk, rec, claimed, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED bn

\* R reads the state of a held path (BlobState, after a store notice; BN-8, FM1b-4f3b): her file is gone, or
\* holds the node's bytes. The path is held no more; gone (HeldGoneReleased), its copy is due again
\* (Released); holding the node's bytes (HeldVisibleReleased), Adopt records it as the copy (nothing written). No record is required: the
\* banner's question is not « Prendre la leur »'s, which clears it itself (TakeTheirs).
ReleaseHeld(p) ==
  /\ p \in asked /\ wr = None /\ disk[p] \in {None, hash}
  /\ asked' = IF disk[p] = None THEN HeldGoneReleased(p) ELSE HeldVisibleReleased(p)
  /\ done' = IF disk[p] = None THEN Released(p) ELSE done
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                 disk, rec, claimed, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED <<canWrite, base, pending, undoAt, undoTo, aside, orig, undone, ownW, rs, lost, removes, nw>>

\* The FD-3 pass finds the file at the node's path changed outside Inkwell (its bytes differ from the
\* node and from the record, BN-11). A writer whose node content is still the base puts the bytes in
\* the store (PutBlob: a free claim, servable at once); otherwise the file is held under the banner.
Found ==
  LET p == path IN
  /\ seen /\ pending = None /\ disk[p] = Outside /\ p \notin asked
  /\ IF PublishFound(p)
     THEN /\ disk' = [disk EXCEPT ![p] = EditHash] /\ claimed' = [claimed EXCEPT ![p] = TRUE]
          /\ st' = [st EXCEPT ![EditHash] = Full] /\ kept' = [kept EXCEPT ![EditHash] = Groups]
          /\ pending' = p
          /\ UNCHANGED asked
     ELSE /\ asked' = asked \cup {p}
          /\ UNCHANGED <<disk, claimed, st, kept, pending>>
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, phase, from, tried, missing, faults,
                 rec, done, repls, moves, flaps, outs, viol>>
  /\ UNCHANGED <<canWrite, base, undoAt, undoTo, aside, orig, undone, ownW, rs, lost, removes, nw>>

\* The FD-3 pass judges her unwritten bytes again (BN-11): the content is back to her base, so the node
\* write is due again (they are in the store already: PutBlob kept them, a claim).
JudgeAgain ==
  LET p == path IN
  /\ seen /\ pending = None /\ Unwritten(p) /\ RejudgeUnwritten(p)
  /\ pending' = p /\ lost' = None
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                 disk, rec, claimed, done, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED <<canWrite, base, asked, undoAt, undoTo, aside, orig, undone, ownW, rs, removes, nw>>

\* The webview writes the node (BN-3 replacement: content only), in one step with the check that the
\* content is still the base: a version that arrived since PutBlob leaves her claimed file at the path,
\* its replacement lost (BN-5: the banner asks). « Annuler » can act from here.
WriteNode ==
  LET p == pending IN
  /\ p # None /\ wr = None /\ WritesNode
  /\ pending' = None
  /\ IF StillBase(p)
     THEN /\ hash' = EditHash /\ forged' = FALSE /\ writer' = Self
          /\ Reset
          /\ undoAt' = p /\ undoTo' = hash /\ orig' = [orig EXCEPT ![p] = EditHash]
          /\ ownVal' = EditHash /\ ownLive' = TRUE /\ hist' = Wrote(EditHash) /\ UNCHANGED lost
          /\ viol' = viol \cup (IF orig[p] # hash THEN {"PublishOnlyUnmoved"} ELSE {})
                          \cup (IF ~canWrite THEN {"ReaderNeverPublishes"} ELSE {})
                          \cup (IF ~Stored(EditHash) THEN {"OwnWriteHeld"} ELSE {})
     ELSE /\ lost' = p
          /\ UNCHANGED <<hash, forged, writer, phase, from, tried, missing, done, undoAt, undoTo, orig, viol, ownW, hist>>
  /\ UNCHANGED <<wr, seenAt, seen, path, conn, has, st, faults, disk, rec, claimed, repls, moves, flaps, outs, kept>>
  /\ UNCHANGED <<canWrite, base, asked, aside, undone, rp, removes, nw>>

-----------------------------------------------------------------------------
(* BN-13: going back to an earlier version (FM1b-5).                          *)

\* « Revenir à cette version »: the list showed the winner (shown) and a version c this device holds; the
\* click calls ReviveBlob, which confirms c is stored and marks it recent (a missing blob writes nothing:
\* not modelled, the version is shown « plus sur cet appareil » and offers no action). Only a device
\* that can write, never while the path is held under the ED-14 banner. The historical value's size
\* string may be forged by its writer (any writer, §4.10.1): pickF.
RestorePick(c, f) ==
  /\ seen /\ pick = None /\ restores < MaxRestores /\ CanRestore /\ ~Question(path)
  /\ c \in hist /\ c # hash /\ Stored(c)
  /\ pick' = c /\ shown' = hash /\ pickF' = f /\ restores' = restores + 1 /\ UNCHANGED hist
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, st, phase, from, tried, missing, faults,
                 disk, rec, claimed, done, repls, moves, flaps, outs, kept, viol>>
  /\ UNCHANGED <<canWrite, base, asked, pending, undoAt, undoTo, aside, orig, undone, ownW, lost, removes, nw>>

\* The webview's change of G (writeContent(…, onlyIfHash)): content = blake3:<c>:<stored size> if the
\* winner is still the one shown, a new version (R's write, BN-5; a held file is judged again, BN-11);
\* otherwise nothing is written and the list refreshes. Ghosts, from the ground truth: the value written
\* is in the store (OwnWriteHeld), it overwrites no version she has not seen (PublishOnlyUnmoved), a
\* reader writes nothing (ReaderNeverPublishes), the person's file is never overwritten (NeverOverOutsideEdit).
RestoreWrite ==
  LET c == pick
      d == RestoreDisk(path) IN
  /\ c # None /\ wr = None
  /\ pick' = None /\ shown' = None /\ pickF' = FALSE
  /\ IF RestoreGuard
     THEN /\ hash' = c /\ forged' = (IF RestoreForged THEN pickF ELSE FALSE) /\ writer' = Self
          /\ ownVal' = c /\ ownLive' = TRUE
          /\ disk' = d
          /\ Reset /\ asked' = Rejudge
          /\ undoAt' = IF RestoreEndsUndo THEN None ELSE undoAt
          /\ undoTo' = IF RestoreEndsUndo THEN None ELSE undoTo
          /\ viol' = viol \cup (IF ~Stored(c) THEN {"OwnWriteHeld"} ELSE {})
                          \cup (IF hash # shown THEN {"PublishOnlyUnmoved"} ELSE {})
                          \cup (IF ~canWrite THEN {"ReaderNeverPublishes"} ELSE {})
                          \cup (IF d[path] # disk[path] /\ Edited(path) THEN {"NeverOverOutsideEdit"} ELSE {})
     ELSE UNCHANGED <<hash, forged, writer, ownW, disk, phase, from, tried, missing, done, asked, viol, undoAt, undoTo>>
  /\ UNCHANGED <<wr, seenAt, seen, path, conn, has, st, faults, rec, claimed, repls, moves, flaps, outs, kept>>
  /\ UNCHANGED <<canWrite, base, pending, aside, orig, undone, restores, hist, lost, removes, nw>>

\* The store drops a version nothing references any more (GC, UnreferencedTTL): not the current one, not
\* a revived one. Abstractions (header): not a version whose copy is on disk, not the base « Annuler »
\* republishes while its toast lives.
Collect(c) ==
  /\ MaxRestores > 0
  /\ Stored(c) /\ c # hash /\ ~Revived(c) /\ c # undoTo /\ \A p \in Paths : disk[p] # c
  /\ st' = [st EXCEPT ![c] = Absent] /\ kept' = [kept EXCEPT ![c] = {}]
  /\ UNCHANGED <<wr, seenAt, seen, path, hash, forged, writer, conn, has, phase, from, tried, missing, faults,
                 disk, rec, claimed, done, repls, moves, flaps, outs, viol>>
  /\ UNCHANGED bn

-----------------------------------------------------------------------------
(* FO-2, FO-6, FO-7 (FM1c-2a1): a file put where the moved node was first found.*)

NewStep(d) == nw' = [f \in DOMAIN nw |-> IF f \in DOMAIN d THEN d[f] ELSE nw[f]] /\ UNCHANGED arrival

\* The person (or another program) puts the node's first bytes at its first path, free since the move.
NewFound == /\ NewFile /\ canWrite /\ seen /\ path # InitPath /\ disk[InitPath] = None /\ nw.st = "none"
            /\ NewStep([st |-> "file"])
\* The file changes before its node is due: other bytes are another file, whose rank 1 is free.
ChangeNew == /\ ~nw.chg /\ nw.st \in {"file", "stored", "claimed"} /\ NewStep([chg |-> TRUE])
\* Request 1, Store: Go reads the file, stores its bytes and answers their hash and size; it claims nothing.
\* Condition (9): a path a node of G holds is not shared.
StoreNew == /\ nw.st = "file" /\ ~nw.oh
            /\ IF nw.chg THEN NewStep([st |-> "other"]) ELSE NewStep([st |-> "stored", up |-> TRUE])
\* Request 2, Claim: under the node id of the rank picked from G, or « changed », which claims nothing.
ClaimNew == /\ nw.st = "stored" /\ nw.up
            /\ IF nw.chg /\ ClaimChecks THEN NewStep([st |-> "file", up |-> FALSE])
               ELSE NewStep([st |-> "claimed", rank |-> ClaimRank, bad |-> nw.chg])
\* Only a mutant claims another rank first; it then corrects the claim, in a second request.
CorrectRank == /\ ClaimRank # RightRank /\ nw.st = "claimed" /\ nw.up /\ nw.rank # RightRank
               /\ NewStep([rank |-> RightRank])
MarkNew == /\ nw.st = "claimed" /\ nw.up /\ (ClaimRank = RightRank \/ nw.rank = RightRank)
           /\ NewStep([st |-> "marked"])
Taken == NewStep([st |-> TakenEnds, rank |-> 0, up |-> FALSE])
\* The node is written unless G has one with that id: another writer's stays as it is.
WriteNew == /\ nw.st = "marked" /\ nw.up
            /\ IF TakenAtWrite THEN Taken
               ELSE NewStep([st |-> "node", g |-> IF nw.rank \in nw.occ THEN nw.g ELSE nw.g \cup {nw.rank}])
SettleNew == nw.st = "node" /\ nw.up /\ NewStep([st |-> "settled", up |-> FALSE])
\* The webview crashes and restarts, once: what request 1 answered is lost; Go's claim is durable.
CrashNew == /\ nw.up /\ ~nw.cr
            /\ NewStep([up |-> FALSE, cr |-> TRUE, st |-> IF nw.st = "stored" THEN "file" ELSE nw.st])
\* Another writer makes a node with the id of rank 2 at any step before the file's own node is there: elsewhere, or
\* at the file's path and no blob node (oh). Held from the start, it is elsewhere: at its path, no file is found.
OccupyNew == /\ NewFile /\ nw.occ = {} /\ 2 \notin nw.g /\ nw.st # "none"
             /\ \E h \in BOOLEAN : NewStep([occ |-> {2}, oh |-> h])
\* The next pass resumes the claim by the node id it names (BN-3, FD-4): taken by a node of another writer,
\* elsewhere or no blob node, it ends (FO-10); its node in G (rank 1: the moved node, which this device may have made), it is attested;
\* marked and absent, never written again; else request 2 is sent again, which takes the same bytes only.
InG(k) == k = 1 \/ k \in nw.occ \cup nw.g
ResumeNew == /\ ~nw.up /\ nw.st \in {"claimed", "marked", "node"}
             /\ IF TakenAtResume THEN Taken
                ELSE IF InG(nw.rank) THEN NewStep([st |-> "settled"])
                ELSE IF nw.st = "marked" THEN NewStep([st |-> "ended"])
                ELSE IF nw.chg \/ ~ResumesRank(nw.rank) THEN NewStep([st |-> "retired"])
                ELSE NewStep([up |-> TRUE])
NewRun == StoreNew \/ ClaimNew \/ CorrectRank \/ MarkNew \/ WriteNew \/ SettleNew \/ ResumeNew

-----------------------------------------------------------------------------
Env == \/ Seen
       \/ NewFound \/ ChangeNew \/ CrashNew \/ OccupyNew
       \/ \E h \in Holders : Join(h) \/ Leave(h)
       \/ \E h \in Holders, c \in PeerContents, f, k \in BOOLEAN : Replace(h, c, f, k)
       \/ \E p \in Paths : Move(p) \/ EditOutside(p) \/ RemoveOutside(p) \/ GiveBack(p)
       \/ KeepMine \/ TakeTheirs \/ Undo
       \/ \E c \in Contents, f \in BOOLEAN : RestorePick(c, f)
       \/ \E c \in Contents : Collect(c)

Byzantine == \E h \in Byz : Missing(h) \/ BadSlice(h) \/ LieSize(h) \/ Slice(h)

R == HaveIt \/ Want \/ (\E h \in Holders : Ask(h)) \/ NewRound \/ NoPeer \/ Timeout \/ Lost \/ Finish
     \/ WriteStart \/ Recheck \/ Publish \/ NoReplace \/ Adopt \/ Found \/ JudgeAgain \/ WriteNode \/ Settle \/ RestoreWrite
     \/ \E p \in Paths : Release(p) \/ ReleaseHeld(p)
     \/ NewRun

Honest == \E h \in Holders \ Byz : Slice(h) \/ Missing(h)

Next == Env \/ Byzantine \/ R \/ Honest

\* G reaches R; R's own steps and the honest holders' answers are weakly fair. The person's answers,
\* the Byzantine holders and the rest of the environment are not.
Fairness ==
  /\ WF_vars(Seen)
  /\ WF_vars(HaveIt) /\ WF_vars(Want) /\ WF_vars(\E h \in Holders : Ask(h)) /\ WF_vars(NewRound)
  /\ WF_vars(NoPeer) /\ WF_vars(Timeout) /\ WF_vars(Lost) /\ WF_vars(Finish)
  /\ WF_vars(WriteStart) /\ WF_vars(Recheck) /\ WF_vars(Publish) /\ WF_vars(NoReplace) /\ WF_vars(Adopt)
  /\ WF_vars(Found) /\ WF_vars(JudgeAgain) /\ WF_vars(WriteNode) /\ WF_vars(Settle) /\ WF_vars(RestoreWrite)
  /\ WF_vars(\E p \in Paths : Release(p)) /\ WF_vars(\E p \in Paths : ReleaseHeld(p))
  /\ \A h \in Holders \ Byz : WF_vars(Slice(h)) /\ WF_vars(Missing(h))
  /\ WF_vars(NewRun)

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
  /\ wr \in {None, "streaming", "checked", "absent"} /\ seenAt \in BOOLEAN
  /\ canWrite \in BOOLEAN /\ base \in [Paths -> Contents \cup {None}] /\ asked \subseteq Paths
  /\ pending \in Paths \cup {None} /\ undoAt \in Paths \cup {None} /\ undoTo \in Contents \cup {None}
  /\ aside \subseteq Contents \cup {Outside} /\ orig \in [Paths -> Contents \cup {None}] /\ undone \in BOOLEAN
  /\ ownVal \in Contents \cup {None} /\ ownLive \in BOOLEAN /\ lost \in Paths \cup {None}
  /\ pick \in Contents \cup {None} /\ shown \in Contents \cup {None} /\ pickF \in BOOLEAN
  /\ restores \in 0..MaxRestores /\ hist \subseteq Contents /\ removes \in 0..MaxRemoves
  /\ nw \in NewStates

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

\* BN-10: a path is written once per node version until it is released (« Prendre la leur », its file read
\* absent: FM1b-4f3b), never over the bytes it holds.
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
Held == disk[path] = Outside \/ claimed[path] \/ ConcLoss(path)
HolderYields == <>[]Supplied => <>[](Visible \/ Held)

\* BN-8 liveness (FM1b-4f3b): a held path read gone or holding the node's bytes is held no more: the banner
\* never keeps asking about a file that left or that is the node's version.
HeldReleasedOnRead == <>[](\A p \in Paths : p \in asked => disk[p] \notin {None, hash})

\* BN-11, ED-14 amended: the banner asks a writer only on a divergence: the node's content is not the
\* version her file replaced (orig, ground truth: another version came, or she created the file where
\* no copy was). Her claimed file whose replacement lost (BN-5) is a divergence by construction; her own
\* published version that a later version superseded (it saw hers: sequential, BN-5) is not one. The banner
\* is the node's path's (KeepMine and TakeTheirs act there): her file left at a path the node moved away
\* from is ApplyTree's (not covered, header), so it is not judged here. Her own write that lost to a
\* concurrent one and that her file holds (ConcLoss, ground truth from G) is a divergence by construction
\* too, whatever orig says (orig follows her edits, not the copies of R's own writes: « Annuler », a restore).
QuestionOnlyOnDivergence ==
  Question(path) /\ canWrite => (orig[path] # hash \/ ConcLoss(path)) /\ ~Superseded(path)

\* BN-5 (ED-14): when R's own published version lost to a concurrent replacement, her file holding it is
\* never overwritten and, at the node's path, the banner asks; « Garder le mien » supersedes the conflict,
\* « Prendre la leur » sets her file aside and the winner's copy lands (HolderYields).
ConcurrentLoserAsked == /\ "ConcurrentLoserAsked" \notin viol
                        /\ ConcLoss(path) => Question(path)

\* BN-11: a file changed outside Inkwell is published (and « Annuler » republishes the base) only while
\* the node's content is still the version it replaced: never over a version she has not had.
PublishOnlyUnmoved == "PublishOnlyUnmoved" \notin viol

\* ED-11, BN-3, BN-11: a reader never publishes.
ReaderNeverPublishes == "ReaderNeverPublishes" \notin viol

\* BN-11 « Annuler »: her edited bytes are never lost: set aside, or still in a file.
UndoLosesNothing == undone => (EditHash \in aside \/ \E p \in Paths : disk[p] = EditHash)

\* BN-13, BN-3: every value R writes in G (going back to a version, « Annuler », the node write of a found
\* file) is in its store at that write, so G never names bytes nobody holds (« Garder le mien » puts them in
\* the same step).
OwnWriteHeld == "OwnWriteHeld" \notin viol

\* BN-13, BN-9: R never writes a forged size: a content R wrote carries the blob's length (the store's),
\* so no size fault is ever counted against R's own write.
OwnWriteTrueSize == writer = Self => ~forged

\* BN-11 liveness: a writer's edit outside Inkwell on an unmoved node (the node's content is the version
\* her file replaced) becomes the node's content in G, the one every device projects, unless another
\* version comes first (a divergence: the banner) or the node moves away from her file.
EditOnUnmoved(p) == canWrite /\ path = p /\ disk[p] = Outside /\ orig[p] = hash
EditReachesAll == \A p \in Paths : EditOnUnmoved(p) ~> (hash = EditHash \/ path # p \/ orig[p] # hash)

\* FO-2, FO-6, FO-10 (FM1c-2a1, the exit criterion for an image): the file ends with its own node, never settled as
\* the moved node or as another writer's.
NewFileOwnNode == nw.st = "settled" => nw.rank \in nw.g
\* FO-7: a claim cut before its mark is retired only when the file changed: her image is never « retiré du
\* projet » for having a rank.
RankedClaimKept == nw.st = "retired" => nw.chg
\* FO-6: a claim takes only the bytes the store holds.
ClaimedIsStored == ~nw.bad
\* FO-6 liveness: a file found there is published, or is another file, or its claim ends as FD-4 says, or it is a
\* homonym, said as such: a node that is not its own holds its path (oh; ED-14).
NewFileShared == nw.st = "file" ~> (nw.oh \/ nw.st \in {"settled", "other", "retired", "ended"})

-----------------------------------------------------------------------------
(* Witnesses (reachability, each must be violated): the configurations reach *)
(* the cases the properties are about.                                       *)
NoVisible == ~Visible
\* FO-6: the file is published at rank 3 (rank 2 held by another writer); its claim, cut, is resumed to its node.
NoRankedNode == 3 \notin nw.g
NoRankedResume == ~(nw.cr /\ nw.st = "settled" /\ nw.rank \in nw.g /\ nw.up = FALSE /\ ~nw.chg /\ nw.rank = 2)
NoSizeFault == phase # "sizeFault"
NoResume == ~(phase = "fetching" /\ from = None /\ \E c \in Contents : kept[c] # {} /\ \E h \in Holders : ~conn[h])
NoHeld == ~(seen /\ Held /\ phase = "stored")
NoWindowKept == ~(wr = "checked" /\ Edited(path))
NoFoundPublished == undoAt = None
\* ApplyTree renamed the copy of the moved node (a copy at the new path, not yet settled there).
NoRename == ~(moves > 0 /\ disk[path] \in Contents /\ ~claimed[path] /\ path \notin done /\ wr = None)
NoUndo == ~undone
NoWriterQuestion == ~(canWrite /\ asked # {})
NoReaderHeld == ~(~canWrite /\ asked # {})
\* The node write found another version (her bytes stored and claimed, never published: orig is not hers).
\* Her published outside edit lost to a concurrent replacement after its claim settled: held, asked.
NoConcurrentLoss == ~(ownVal = EditHash /\ ~claimed[path] /\ ConcLoss(path) /\ Question(path))
\* Her published outside edit superseded by a version that saw it: overwritten by its copy, nothing asked.
NoSequentialOverwrite == ~(ownVal = EditHash /\ ~ownLive /\ hash # EditHash /\ moves = 0 /\ aside = {} /\ Visible
                           /\ ~Question(path))
NoLostRace == ~(pending = None /\ \E p \in Paths : claimed[p] /\ disk[p] = EditHash /\ hash # EditHash
                                                  /\ orig[p] # EditHash)
=============================================================================
