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
\* the shared version is written at the path without moving hers aside.
DestroyMove(d, g) ==
  /\ disk' = [disk EXCEPT ![d][P] = File(Text(doc[d][g])), ![d][P2] = Absent]
  /\ rec' = [rec EXCEPT ![d][P] = File(Text(doc[d][g])), ![d][P2] = Absent]
==============================================================================
