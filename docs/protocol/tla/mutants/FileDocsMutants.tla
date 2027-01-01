-------------------------- MODULE FileDocsMutants --------------------------
(* MUTANTS (README.md, FileDocs, block ED1): broken rules of the plan        *)
(* docs/plans/2026-12-03-ed1-edit-any-file.md the model must reject. Each    *)
(* mutant config overrides names of FileDocs with these (TLC definition      *)
(* override, "Name <- Mutant"); the sound module is never edited. Witness    *)
(* configs use the sound definitions and name an invariant the sound model   *)
(* must violate (anti-vacuity).                                              *)
EXTENDS FileDocs

\* M-AdmitBeforeNode (ED-4): a file document is admitted before its node is in G
\* (as if a frame's documentId were enough).
AdmitsAny(d, f) == TRUE

\* M-PublishOnOpen (ED-2): opening writes the node and announces the document.
PublishAtOpen(d, f) ==
  /\ G' = [G EXCEPT ![d] = @ \cup {f}]
  /\ sync' = [sync EXCEPT ![d] = @ \cup {f}]
  /\ wrote' = [wrote EXCEPT ![d] = @ \cup {f}]

\* M-RandomGenesisActor (ED-1): each device builds the genesis with its own actor.
DeviceGenActor(d) == d

\* M-NoHashCheck (ED-7): Go writes an owned path whatever its disk content.
AnyHash(d, q) == TRUE

\* M-NoPull (ED-6): nothing is found when the admitted set grows; a document is
\* synced only once published by the device or once a peer's frame was accepted.
NoPullOnGrowth == FALSE

\* M-NoAnchor (ED-5): a change with deps [] is accepted whatever it is.
AnyAnchor(f, cs) == TRUE

\* M-GenesisActorReused (ED-1): the changes after the genesis keep the actor aF.
GenesisEdActor(d) == AF

\* M-TreeBeforeDoc (ED-7, ED-3): the tree reaches Go (it owns and projects the node's
\* path) as soon as the node is read, before the document is loaded.
AlwaysComplete(d, f) == TRUE

\* M-NodeBeforeClaim (ED-3): the node is written before ClaimText succeeded.
NodeAnyTime(d) == stage[d] \in {"claim", "node"}

\* M-ClaimNoCheck (ED-3, ED-15): ClaimText takes the file even if it changed since read.
AlwaysClaims(d) == TRUE

\* M-OverwriteOwn (ED-14, decision 6): the smallest id keeps the plain name even over
\* her own file, and the tree takes a path that holds a file Go does not own.
PureKeeper(d) == {Min(G[d])}
OwnedFree(d, q) == ~own[d][q]

\* M-SilentSuffix (ED-14, decision 6): the node goes to the suffixed name, no banner.
NeverTell(d, q) == FALSE

\* M-SuffixSameBytes (ED-14 read alone, without ED-15): her own file keeps the plain
\* name even when its bytes are the arriving node's genesis; the node goes to the
\* suffixed name, a second copy of one document.
NeverInPlace(d, f) == FALSE

\* M-ReaderWrites (ED-11): a reader's view is editable.
AnyWrite(d) == TRUE

\* M-ReaderOverwritten (ED-17): the hash check skipped for a reader's file.
ReaderSkipsHash(d, q) == d \in rd \/ disk[d][q] = rec[d][q]

\* M-ReaderShares (ED-17): the outside-edit merge runs for a reader.
MergeAny(d, q) == TRUE

\* M-PromoteShares (role change): once promoted, the merge takes the file she
\* kept as a reader, without her choice.
MergeIgnoresDiverged(d, q) == CanWrite(d)

\* M-TakeTheirsNoCheck (ED-14): the swap writes both documents' text over the two
\* paths, without the hash check: an outside edit not merged yet is lost.
AnySwap(d) == TRUE
SwapRewrite(d, f, g) ==
  /\ disk' = [disk EXCEPT ![d][P3] = File(Text(doc[d][f])), ![d][P] = File(Text(doc[d][g])), ![d][P2] = Absent]
  /\ rec' = [rec EXCEPT ![d][P3] = File(Text(doc[d][f])), ![d][P] = File(Text(doc[d][g])), ![d][P2] = Absent]

\* M-TakeTheirsDestroys (ED-14, integrator 2026-12-03): on her file never adopted,
\* the shared version is written at the path without moving hers aside (nd, her
\* file with her unpublished documents' text, is never written).
DestroyMove(d, g, nd) ==
  /\ disk' = [disk EXCEPT ![d][P] = File(Text(doc[d][g])), ![d][P2] = Absent]
  /\ rec' = [rec EXCEPT ![d][P] = File(Text(doc[d][g])), ![d][P2] = Absent]

\* ---------------------------------------------------------------------------
\* Block FM1a (plan docs/plans/2026-12-12-fm1a-discovered-files.md §5, spec
\* §4.10.1 FD-1 to FD-12, ADR 0050): each a plausible wrong implementation.

\* M-NoDiscover (FD-1 to FD-3): ED1 today, a file nobody edits is never published.
NeverDiscover(d) == FALSE

\* M-DiscoverByReader (FD-2): the pass runs on a locked device.
AnyDiscover(d) == d \in DiscDevs

\* M-DiscoverIgnoresOptOut (FD-1 condition 4, FD-6): neither the pass nor Go
\* reads the opt-out store. M-ClaimIgnoresOptOut (FD-4): only the pass reads it,
\* Go's claim does not: the check and the claim are not atomic.
AnyOptOut(d, q) == TRUE

\* M-OptOutPublished (FD-6, IG-5): Go records an opt-out without re-checking,
\* under p.mu, that the path is not owned (the screen's check alone).
AnyOptOutAllowed(d, q) == TRUE

\* M-AdoptOptedOut (FD-6, ADR 0050): ED-15's adoption in place ignores the opt-out.
InPlaceIgnoresOptOut(d, f) == UserFile(d) /\ Gen(d, disk[d][P].t) = f

\* M-DiscoverOwned (FD-4): the claim is not free: it takes a path Go owns (a
\* projected file the listing showed before its record).
AnyFree(d, q) == TRUE

\* M-DiscoverAtNode (FD-1 condition 9, FD-9): the pass publishes over a node of its G.
AnyNode(d, q) == TRUE

\* M-AsideNoOptOut (FD-7): « Prendre la leur » moves her file aside without opting it out.
AsideNoRule(d) == optout[d]

\* M-EditsOptOut (FD-6, decision 2): an opted-out file's view is editable.
AnyEdit(d, f) == TRUE

\* M-ResumeByPresence (FD-4 before the write-ahead, review round 1 item 5): the
\* resumption decides by G alone, ignoring Go's « node written » mark: a node G
\* held, then lost to a removal its crashed G forgot, is written again.
AnyWritable(d, q) == TRUE

\* M-NoResume (FD-4): a pending claim is never resumed after a crash.
NeverResume(d, q) == FALSE

\* M-PendingFreeOnly (FD-4 as written: only the free claim is « pending »): the
\* claim of a first change is settled at once, so a crash between it and the
\* node leaves the file owned, unpublished and undiscoverable.
EdClaimSettled == "settled"
\* M-ResyncKeepsCopy (FD-6 « Resynchroniser » as first written, before the
\* integrator's resolution 3): a node already bound suffixed is never adopted in
\* place, so the device shows one document twice.
AdoptUnbound(d, f) == at[d][f] = NoPath

\* ---------------------------------------------------------------------------
\* Review round 1 of FM1a (blind Opus, Gemini): each a trace the reviewers found,
\* or a rule they asked to see load-bearing.

\* M-OptOutNoWait (plan §3.2, G2): the opt-out does not wait for a publication
\* of that file in flight (the guard covered only a first change, not « fclaim »).
NoWait(d, q) == TRUE

\* M-OptOutKeepsDoc (FD-6, decision 1): an opt-out, an abandoned publication and
\* a closed view leave her unpublished document in the repo; a peer's node of
\* the same bytes later admits it and syncs her keystrokes.
KeepDocs == FALSE

\* M-TreeIgnoresOptOut (FD-6, decision 3): the tree materializes a peer's node at
\* a path the opt-out store covers when her file is away a moment.
AnyTree(d, q) == TRUE

\* M-NoMetaListed (FD-12, decision 2): Listed fires only when a name appears, goes
\* or is renamed; a file saved in place after the pass read it stays unshared.
NoMeta == FALSE

\* M-ClaimIgnoresRetired (FD-4, G4, decision 5): Go keeps no durable « retired »
\* record (the pass and the claim trust G's history, which a crash may lose).
AnyRetired(d, q) == TRUE

\* M-RediscoverRemoved (FD-1 condition 9, G4): nothing checks a removed node's
\* genesis (pass, claim and node write alike).
AnyRemoved(d, q) == TRUE
AnyWriteOK(d, f) == TRUE

\* M-WriteIgnoresRemoval (FD-4, G4): the node write does not check G again: a
\* removal that arrives after the pass is undone.
\* (AnyWriteOK above.)

\* M-ViewDocAny (FD-6, resolution 4): an opted-out file opens as a document.
AnyView(d) == TRUE

\* M-NoUnbind (FD-6, resolution 4): a view open on a file being opted out keeps
\* its document.
NeverUnbind(d) == FALSE
\* ---------------------------------------------------------------------------
\* Review round 2 of FM1a (blind Opus).

\* M-FlushOverwrites (FD-4, FD-6 as written in round 1: « le texte … est d'abord
\* écrit dans le fichier »): the text of every unpublished document behind the
\* file is written over it, genesis-only ones included, with no merge of the
\* disk's current bytes: a save she made since the document was read is lost.
FlushOverwrites(d, q, fs) ==
  IF fs = {} THEN disk[d][q] ELSE File(UNION {Text(doc[d][f]) : f \in fs})

\* M-FolderSuffixed (FD-6 « Projection » as written in round 1: « le nœud prend son
\* nom suffixé »): the tree takes the suffixed name even where her folder rule
\* covers it.
PlainOnly(d, q) == q = P2 \/ q \notin optout[d]

\* M-ReleaseUnwritten (FD-4 « Règlement sans nœud » as written in round 1): a
\* claim whose node this device never wrote is released when G knows the
\* removal: her unchanged file is deleted, though she never shared it.
AnyRelease(w) == TRUE

\* M-SwapInFlight (ED-14 « Prendre la leur », found in round 2 with an outside
\* edit and a crash): Go swaps her file aside while its claim is in flight; the
\* claim's end then retires the aside file, owned by nothing and not opted out.
SwapInFlight(d) == TRUE

\* M-NoRecover (FD-4, review round 2): after a crash, an unpublished document
\* holding her keystrokes (no claim of it reached Go) is left in the repo.
NoRecover == FALSE
\* ---------------------------------------------------------------------------
\* Block FM1c-2a1 (spec §4.10.3; plan 2026-12-31-fm1c-files-split.md D4).

\* M-RankedClaimRetired (FO-7): a resumption computes rank 1 alone, as FD-4 did.
FirstRankOnly == {1}

\* M-TimedOutClaimRetired (FO-3, FO-7): a resumption out of time ends the claim.
EndsOnTimeout == TRUE

\* M-AdoptByGenesis (FO-4, finding 8): a file with the bytes and the first path of a renamed node is taken for
\* it: opened as its document, adopted in place, the copy at the new name deleted.
ByGenesis(d, t) == GenAt(d, t, 1)

\* M-AttestsMoved (FO-10): neither the node write nor a resumption judges the claimed document again: G has its node
\* at another path, written by another device, and her file is attested for it.
NotJudged(d, f) == FALSE

\* M-ClaimsMoved (FO-4, FO-9): the file open as a document whose node is now elsewhere is claimed for that node.
ClaimsAnywhere(d, f) == TRUE

\* M-TypingLeaves (FO-9): what she typed leaves the document her view follows, back to the file at the old path.
TypingLeaves == FALSE
\* ---------------------------------------------------------------------------
\* Block FM1b-4k (spec §4.10 FD-4; plan 2027-01-01-fm1b-4k-late-keystrokes.md).

\* M-LateInLeftDoc (FD-4, today's `#abandon`): the view stays on the document while its text goes back to the file, and
\* closes afterwards: what she types meanwhile is in a document that leaves, and in no file.
LateInLeftDoc == FALSE

\* M-OpensRemoved (FO-2, before the block): a file with a removed one's bytes opens on that one's document.
RemovedToo(d, t) == AdoptGen(d, t)
==============================================================================
