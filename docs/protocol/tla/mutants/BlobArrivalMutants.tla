------------------------- MODULE BlobArrivalMutants -------------------------
(* MUTANTS (README.md, BlobArrival): broken versions of rules BN-5 and BN-7  *)
(* to BN-10 (spec §4.10.2) of plan docs/plans/2026-12-14-fm1b-blobs-on-      *)
(* join.md that the model must reject. Each mutant config overrides exactly  *)
(* one rule of BlobArrival ("Rule <- Mutant") with the constants of its      *)
(* sound config; the sound module is never edited. The witness configs       *)
(* override nothing.                                                          *)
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
=============================================================================
