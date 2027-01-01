------------------------- MODULE BlobArrivalMutants -------------------------
(* MUTANTS (README.md, BlobArrival): broken versions of rules BN-5 and BN-7  *)
(* to BN-10 (spec §4.10.2) of plan docs/plans/2026-12-14-fm1b-blobs-on-      *)
(* join.md, and of BN-11 and ED-14 amended (plan 2026-12-15-fm1b2d-outside-  *)
(* replace.md, block FM1b-2d), and of BN-13 (plan 2026-12-15-fm1b5-blob-     *)
(* versions.md, block FM1b-5), and of BN-8 and BN-10, one state per path   *)
(* (plan 2026-12-20-fm1b4f3b-blob-path-state.md, block FM1b-4f3b), that the  *)
(* model must reject. Each mutant config overrides exactly one rule of       *)
(* BlobArrival ("Rule <- Mutant") with                                       *)
(* the constants its counterexample needs; the sound module is never edited. *)
(* The witness configs override nothing.                                     *)
EXTENDS BlobArrival

\* AnyFirst (BN-7): any holder is asked first.
AnyFirst(h) == TRUE
\* KeepBad (BN-8): a slice that fails its Bao check is kept.
KeepBad == TRUE
\* SizeUnchecked, StoredSizeUnchecked (BN-9): the declared size is not compared with the blob's length.
NoSizeCheck == FALSE
\* BlameHolder (BN-9): the holder that proves a size mismatch is blamed for it.
Blame(h) == IF faults[h] < MaxFaults THEN faults[h] + 1 ELSE faults[h]
\* TrustClaim (BN-9): an unproven length claim settles the size against the node.
Proves == TRUE
\* RestartOnLeave (BN-8): the verified groups are discarded when the holder leaves.
DropAll(c) == Absent
\* WaitForHolder (BN-8): the fetch waits for the holder that left.
NoFree == FALSE
\* NoRetry (BN-8): no fetch after a fetch that found no holder.
NoRetry == FALSE
\* WriteEarly (BN-10): the copy is written as soon as some group is verified.
Early == phase = "fetching" /\ \E k \in Groups : st[hash][k] = "good"
\* RewriteSame (BN-10): no "written once" guard.
AnyFresh(p) == TRUE
\* OverwriteOutside (BN-10): no check of the file against what Inkwell last wrote.
AnyDisk(p) == TRUE
\* ReplaceHers (BN-5, ED-14): her own file is not protected.
AnyOwner(p) == TRUE
\* PlainRename (BN-10): the publication replaces the file and keeps nothing of it.
Discard == FALSE
\* NoRecheck (BN-10): no comparison after the bytes are streamed.
NoRecheckRule == FALSE
\* HeldLatches (BN-8, BN-10): the path stays settled after « Prendre la leur » (files.go: done[h] kept).
KeepDone(p) == done
\* PublishOnDivergence (BN-11): a found replacement is published whatever version came since the base.
AnyBase(p) == TRUE
\* HoldWithoutDivergence (BN-11; today's judgeBlobLocked): every file changed outside Inkwell is held.
NeverPublish(p) == FALSE
\* BaseNotUpdated (BN-11): the base is not recorded when a copy is written or adopted.
BaseKept(p) == base
\* BaseEarly (BN-11): the base is recorded when the bytes start streaming, before they land.
BaseStreamed(p) == [base EXCEPT ![p] = hash]
\* UndoDrop (BN-11): « Annuler » removes her edited file without setting it aside.
DropAside(p) == aside
\* ReaderPublishes (ED-11, BN-3): a reader's found file is published.
AnyRole == TRUE
\* PutOnly (BN-3, BN-11): the pass puts her bytes in the store and never writes the node.
NoNodeWrite == FALSE
\* UndoOverOther (BN-11): « Annuler » republishes the base over a version that came after hers.
UndoAnyTime == TRUE
\* KeepHeld (BN-11): a held file stays under the banner whatever version comes.
KeepHeld == asked
\* BaseLeftBehind (BN-11): ApplyTree renames the copy and its record, not its base.
BaseLeft(o, p) == base
\* SettledIsOwned (BN-5; today's judgeBlobLocked): once her claim settles, her file is Inkwell's copy, so a
\* concurrent winner that arrives later overwrites it.
NoOwnLoss(p) == FALSE
\* AskOnSequential (BN-5): every version R published is hers, so the banner asks even when a later version
\* saw hers and superseded it (the « always ask » fix).
AnyOwnLoss(p) == ~claimed[p] /\ ownVal \notin {None, hash} /\ disk[p] = ownVal /\ rec[p] = ownVal
\* RestoreOverOther (BN-13): the write does not check that the winner is still the one the list showed.
AnyWinner == TRUE
\* RestoreUnrevived (BN-13): the pick does not revive the version, so the store may collect it before the write.
NoRevive(c) == FALSE
\* RestoreByReader (BN-13, ED-11): a reader goes back to a version (CanRestore <- AnyRole).
\* RestoreHistoricSize (BN-13, BN-9): the size is copied from the historical content string.
HistoricSize == TRUE
\* RestoreWritesDisk (BN-13, BN-10): the restore writes the visible copy itself, without BN-10's checks.
DiskDirect(p) == [disk EXCEPT ![p] = pick]
\* UndoUnheld (BN-11 as BN-13): « Annuler » republishes the base without reviving it.
AnyHeld == TRUE
\* RestoreKeepsUndo (BN-13, BN-11): a pending « Annuler » still acts after a restore.
KeepUndo == FALSE
\* KeepUnwrittenAsked (BN-11): her bytes whose node write lost stay under the banner whatever version comes.
NoRejudge(p) == FALSE
\* ReleaseKeepsDone (BN-8, BN-10; FM1b-4f3b, KeepDone above): a copy read absent stays done (Files today: only a
\* tree change revokes written), so the deleted copy is never written again.
\* RewriteUnreleased (BN-10; FM1b-4f3b): a done path whose file is absent is written again without its release
\* (Files today: materialize retries a written path of a version another path makes due).
FreshUnreleased(p) == (p \notin done \/ disk[p] = None) /\ disk[p] # hash
\* AbsentExchanged (BN-10, §14 point 8; FM1b-4f3b): a path absent at the recheck is published by an exchange, so a
\* file she creates in the last window is moved away, even one that stems from the node's version (she deleted its copy).
AbsentExchanged == FALSE
\* HeldGoneKeepsHeld, HeldVisibleKeepsHeld (BN-8; FM1b-4f3b): a held path read gone, or holding the node's bytes,
\* stays held (the banner keeps asking about a file that left, or about the node's own version).
KeepAsked(p) == asked
\* RankAfterClaim (FO-6; FM1c-2a1): Go claims rank 1 itself, as it did, and the webview corrects the claim
\* afterwards: a crash between the two leaves a claim that names the moved node.
RankOneFirst == 1
\* RankedBlobRetired (FO-7; FM1c-2a1): the resumption compares the claim with the id of rank 1 alone.
RankOneOnly(k) == k = 1
\* ChangedClaimed (FO-6; FM1c-2a1): the second request claims a file that changed since the first.
NoClaimCheck == FALSE
\* NewNotResumed (FO-7; FM1c-2a1): a claim cut by a crash is left pending for good.
RunWithoutResume == StoreNew \/ ClaimNew \/ CorrectRank \/ MarkNew \/ WriteNew \/ SettleNew
\* AnyNodeAtResume (FO-10; FM1c-2a1): a resumption attests whatever node has the claimed id, as FD-4 did.
\* AnyNodeAtWrite (FO-10): the id is not judged again before the node is written: another writer's node is attested.
NeverTaken == FALSE
\* KeyHereEnough (FO-10): a node at the file's path is taken for the image's, whatever its type.
TakenElsewhere == nw.rank \in nw.occ /\ ~nw.oh
\* TakenRetired (FO-10): a taken claim is retired: Go then refuses the same bytes for good.
EndsRetired == "retired"
=============================================================================
