-------------------------- MODULE ProjectionWrite --------------------------
(* Block FM1b-2a (docs/plans/2026-12-14-fm1b-blobs-on-join.md §8.2,        *)
(* « Order of operations », « Settlement of a mark », « Model »), spec §14  *)
(* point 8 (draft in plan §8.6), BN-10, ED-7: one primitive writes every    *)
(* projection (a text, a blob's visible copy) into the person's folder,     *)
(* while her editor, another process, may write the same path at any        *)
(* instant and the application may crash at any step.                       *)
(*                                                                            *)
(* One path, rel. Every file is a version: Inkwell's bytes of its k-th      *)
(* write ("i0" is what it wrote before the model starts) or her bytes       *)
(* ("h1", "h2", ...; each edit makes new bytes). Two names in Inkwell's     *)
(* swap folder (.inkwell/swap/): T (the temporary, then the displaced file  *)
(* after an exchange) and A (the displaced file of the fallback and of      *)
(* ReplaceFileW's backup). K: the versions kept at visible names beside     *)
(* rel (reported through OnDisplaced). rec: the hash in rel's owned record; *)
(* mark: the swap mark of that record (the new bytes' hash; the two swap    *)
(* names are T and A), saved and fsynced before any publication.            *)
(*                                                                            *)
(* The write (pc): check (rel equals the record, else ErrExternalEdit; the  *)
(* temporary is written to T); mark (only if rel exists); recheck (same     *)
(* test; a mismatch removes T and clears the mark); publish: rel absent: a  *)
(* rename without replacement; rel present: the exchange (Linux, macOS), or *)
(* ReplaceFileW's documented outcomes (Windows), or the fallback (rel to A  *)
(* without replacement, then T to rel without replacement; any failure of   *)
(* the second puts A back, or judges it if the path was taken), or, with no *)
(* no-replace rename at all, ErrNoSafeReplace, nothing moved; judge (the    *)
(* displaced file is Inkwell's only if it holds the record's bytes; else it *)
(* is kept); record (the record takes the new hash and the mark is cleared  *)
(* only once no swap file is left).                                         *)
(*                                                                            *)
(* Keeping never stops for want of a name (coordinator's rule after review  *)
(* round 2, 2026-12-14): the suffixed names SuffixedName(rel, keptTag, n),  *)
(* else a short fallback name in rel's folder that always fits, retried on  *)
(* collision; so a keep is one step here, which only a transient I/O error  *)
(* can fail, and then the file stays in the swap folder under its mark,     *)
(* never under no mark: the mark is cleared only once her file sits at a    *)
(* visible name (mutant ClearMarkBeforeKept).                               *)
(*                                                                            *)
(* Settlement (at open, and step 0 before the next write of a marked path): *)
(* each swap file is classified (the mark's bytes: removed; the record's    *)
(* bytes: put back if rel is absent, else removed; anything else, hers:     *)
(* put back if rel is absent, else kept), then the record rolls forward     *)
(* only if rel holds the mark's bytes, and the mark is cleared, last. At    *)
(* open, a swap file no mark names is a temporary written before its mark:  *)
(* removed.                                                                  *)
(*                                                                            *)
(* Her editor (unfair, bounded by MaxEdits): writes rel (new bytes, or a    *)
(* file created at an absent rel), deletes rel, or writes in place through  *)
(* a descriptor she still holds into a displaced file now in the swap       *)
(* folder (a file that was at rel). The application (bounded by MaxCrashes) *)
(* crashes at any step, the swap folder and the record surviving, and is    *)
(* opened again. A rename may fail with an I/O error (bounded by MaxFails); *)
(* ErrExist comes from her editor having taken the path.                    *)
(*                                                                            *)
(* Abstractions. A no-replace rename is one step, native or link then       *)
(* unlink: the link's intermediate state (two names of one inode) destroys  *)
(* nothing, and a crash there leaves a two-name file the judge never takes  *)
(* for Inkwell's. The judge reads without following links: here every file  *)
(* is a version, and her link, fifo or two-name file is a version of hers,  *)
(* never equal to the record's bytes; reading through a link is a code      *)
(* defect (Stat for Lstat) that the Go mutant P16 covers. A file system     *)
(* with the exchange also has the no-replace rename (rename(2): both flags  *)
(* go through renameat2, which a file system supports or not as a whole).  *)
(* Not covered: ED-7's merge after ErrExternalEdit and BN-10's held path    *)
(* (FileDocs, BlobArrival); a write whose expectation is her bytes (the     *)
(* merge's write); her write through a descriptor into a file the judge     *)
(* already removed (accepted, ADR 0020, as any atomic save); the folder     *)
(* fsyncs (each step here is durable; the one ordering the proof needs, the *)
(* mark durable before the exchange, is modelled: ExchangeBeforeMarkDurable *)
(* ).                                                                        *)
(*                                                                            *)
(* Ghost variables, read by no rule: alive, her versions not overwritten or *)
(* deleted by her own editor (what OutsideEditNeverLost protects); stuck,   *)
(* a rename of this open's settlement failed (SettledAfterOpen); events     *)
(* (witnesses).                                                              *)
(*                                                                            *)
(* Each rule is a named operator, so a mutant overrides exactly one         *)
(* (mutants/ProjectionWriteMutants.tla); the sound module is never edited.  *)
EXTENDS Naturals, FiniteSets, Sequences

CONSTANTS
  Win,           \* TRUE: Windows, the publication is ReplaceFileW
  HasExchange,   \* subset of BOOLEAN: the volume answers RENAME_EXCHANGE / RENAME_SWAP (Linux, macOS)
  HasNoReplace,  \* subset of BOOLEAN: a no-replace rename exists (native, or a link then an unlink)
  InitPresent,   \* subset of BOOLEAN: rel holds Inkwell's recorded bytes at the start (else absent, no record)
  MaxWrites,     \* projection writes of rel
  MaxCrashes,    \* crashes of the application
  MaxEdits,      \* edits by her editor
  MaxFails       \* renames that fail with an I/O error

None == "none"
InkSeq == <<"i1", "i2", "i3">>
HerSeq == <<"h1", "h2", "h3">>
Ink == {"i0"} \cup {InkSeq[k] : k \in 1..MaxWrites}
Her == {HerSeq[n] : n \in 1..MaxEdits}
NoFl == [next |-> None, want |-> None, jx |-> None, jn |-> None, ret |-> None]

ASSUME /\ Win \in BOOLEAN /\ HasExchange \subseteq BOOLEAN /\ HasNoReplace \subseteq BOOLEAN
       /\ InitPresent \subseteq BOOLEAN /\ MaxWrites \in 1..3 /\ MaxEdits \in 0..3
       /\ MaxCrashes \in Nat /\ MaxFails \in Nat

VARIABLES
  pc,        \* the application: "idle", "down", "open", "settle", or a step of the write
  fl,        \* the write in flight: next (its bytes), want (rel's expected bytes), jx (the swap name judged),
             \* jn (after the judge: "record" or "fail"), ret (after a settlement: "open" or "write")
  rel,       \* the file at the path
  T, A,      \* the two swap names
  K,         \* versions kept at visible names beside rel
  rec,       \* the record's hash
  mark,      \* the record's swap mark (the new bytes' hash), or None
  mdur,      \* the mark is durable (fsynced); FALSE only under ExchangeBeforeMarkDurable
  ex, nr,    \* the volume's exchange and no-replace rename, fixed at Init
  writes, crashes, edits, fails,  \* budgets
  alive,     \* ghost: her versions not overwritten or deleted by her
  stuck,     \* ghost: a rename of this open's settlement failed
  events     \* ghost: what the witnesses look for

vars == <<pc, fl, rel, T, A, K, rec, mark, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>

(* ----------------------------- rules (overridable) ----------------------------- *)
\* Step 2: the recheck compares rel with the expectation again.
RecheckOK(f, w) == f = w
\* Step 3: the exchange keeps the displaced file (a plain rename would unlink it).
KeepReplaced == TRUE
\* Step 4: the displaced file is Inkwell's only if it holds the expected bytes (read without following links).
IsInkwells(f, w) == f = w
\* Step 3, fallback: its second rename does not replace.
FallbackNoReplace == TRUE
\* Step 3, fallback: any failure of the second rename ("exist" or "io") puts the old file back or judges it.
RecoverOn(e) == TRUE
\* Step 1: the mark is saved before the publication.
MarkFirst == TRUE
\* Step 1: the mark is fsynced when it is saved, so before the exchange.
MarkDurable == TRUE
\* Settlement: a swap file of hers is put back or kept.
SettleKeepsHers == TRUE
\* Settlement: the record takes the mark's hash only if rel holds those bytes.
RollForward(f) == IF f = mark THEN f ELSE rec
\* Open settles every mark.
SettleAtOpen == TRUE
\* Windows, code 1177: her file is at the backup name, rel is empty: put it back (or judge it).
Recover1177 == TRUE
\* Step 5 (and the failed write's end): the mark is cleared only when no swap file is left.
MarkClearable(t, a) == t = None /\ a = None

(* ----------------------------------- helpers ----------------------------------- *)
Located == {rel} \cup K \cup (IF mark # None THEN {T, A} ELSE {})
Settled == mark = None /\ T = None /\ A = None
Swap(X) == IF X = "T" THEN T ELSE A
Idle == pc' = "idle" /\ fl' = NoFl

\* Nothing published: the temporary removed, the mark cleared (no swap file of hers exists here).
Abort ==
  /\ Idle /\ T' = None /\ mark' = None
  /\ UNCHANGED <<rel, A, K, rec, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>

Init ==
  /\ ex \in HasExchange /\ nr \in HasNoReplace /\ (ex => nr)
  /\ \E p \in InitPresent : rel = IF p THEN "i0" ELSE None
  /\ rec = rel
  /\ pc = "idle" /\ fl = NoFl /\ T = None /\ A = None /\ K = {} /\ mark = None /\ mdur = TRUE
  /\ writes = 0 /\ crashes = 0 /\ edits = 0 /\ fails = 0
  /\ alive = {} /\ stuck = FALSE /\ events = {}

(* ---------------------------------- the write ---------------------------------- *)
\* A write of rel is asked (environment, no fairness); a marked record is settled first (step 0).
StartWrite ==
  /\ pc = "idle" /\ writes < MaxWrites
  /\ writes' = writes + 1
  /\ fl' = [NoFl EXCEPT !.next = InkSeq[writes + 1], !.ret = "write"]
  /\ pc' = IF mark # None THEN "settle" ELSE "check"
  /\ UNCHANGED <<rel, T, A, K, rec, mark, mdur, ex, nr, crashes, edits, fails, alive, stuck, events>>

\* Step 1: rel must hold the record's bytes (or both absent); the temporary is written to swap/T.
Check ==
  /\ pc = "check"
  /\ IF rel = rec /\ T = None /\ A = None
     THEN /\ T' = fl.next /\ fl' = [fl EXCEPT !.want = rec]
          /\ pc' = IF rel # None THEN "mark" ELSE "recheck"
     ELSE /\ Idle /\ UNCHANGED T  \* ErrExternalEdit
  /\ UNCHANGED <<rel, A, K, rec, mark, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>

\* Step 1: the mark, saved in rel's record (atomic, fsync) before any publication.
Mark ==
  /\ pc = "mark"
  /\ mark' = IF MarkFirst THEN fl.next ELSE mark
  /\ mdur' = MarkDurable
  /\ pc' = "recheck"
  /\ UNCHANGED <<fl, rel, T, A, K, rec, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>

\* Step 2: the same test again, just before the publication.
Recheck ==
  /\ pc = "recheck"
  /\ IF RecheckOK(rel, fl.want)
     THEN /\ pc' = IF rel = None THEN "pubAbsent" ELSE "pubPresent"
          /\ UNCHANGED <<fl, T, mark>>
          /\ UNCHANGED <<rel, A, K, rec, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>
     ELSE Abort  \* ErrExternalEdit: the writer's rule applies

\* Step 3, rel absent: renameNoReplace(T, rel); ErrExist (she created it) or no such rename: nothing published.
PubAbsent ==
  /\ pc = "pubAbsent"
  /\ IF nr /\ rel = None
     THEN /\ rel' = T /\ T' = None /\ pc' = "record"
          /\ UNCHANGED <<fl, A, K, rec, mark, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>
     ELSE Abort

\* Step 3, Linux and macOS: exchange swap/T and rel; the displaced file is now swap/T.
Exchange ==
  /\ rel' = T
  /\ T' = IF KeepReplaced THEN rel ELSE None
  /\ fl' = [fl EXCEPT !.jx = "T", !.jn = "record"]
  /\ pc' = IF MarkFirst THEN "judge" ELSE "lateMark"
  /\ UNCHANGED <<A, K, rec, mark, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>

\* Step 3, fallback, first rename: renameNoReplace(rel, swap/A) (A is a fresh name: it never fails on ErrExist).
Fallback1 ==
  /\ A' = rel /\ rel' = None /\ pc' = "fb2"
  /\ UNCHANGED <<fl, T, K, rec, mark, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>

\* Windows: ReplaceFileW(rel, swap/T, swap/A) and recoverReplace(replaceRecovery(code)), rel present.
WinReplace ==
  \/ \* success: the replaced file is at the backup name
     /\ rel' = T /\ A' = rel /\ T' = None /\ fl' = [fl EXCEPT !.jx = "A", !.jn = "record"] /\ pc' = "judge"
     /\ UNCHANGED <<K, rec, mark, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>
  \/ \* 1175, 1176, 32, 5, any other code, 2 and 3 with rel present: nothing moved
     Abort
  \/ \* 1177: the replaced file is at the backup name, the replacement still at swap/T, rel empty
     /\ A' = rel /\ rel' = None
     /\ IF Recover1177
        THEN /\ pc' = "putBack" /\ UNCHANGED <<fl, T, mark>>
        ELSE /\ Idle /\ T' = None /\ mark' = None
     /\ UNCHANGED <<K, rec, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>
  \/ \* 1 (ERROR_INVALID_FUNCTION), 50 (ERROR_NOT_SUPPORTED): the fallback
     Fallback1

\* Step 3, rel present at the recheck.
PubPresent ==
  /\ pc = "pubPresent"
  /\ IF rel = None
     THEN \* deleted since the recheck (ENOENT; Windows 2 and 3): published without replacement
          /\ pc' = "pubAbsent"
          /\ UNCHANGED <<fl, rel, T, A, K, rec, mark, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>
     ELSE IF Win THEN WinReplace
     ELSE IF ex THEN Exchange
     ELSE IF nr THEN Fallback1
     ELSE Abort  \* ErrNoSafeReplace: nothing moved, her file in place

\* NoMark only: the mark saved after the exchange.
LateMark ==
  /\ pc = "lateMark" /\ mark' = fl.next /\ pc' = "judge"
  /\ UNCHANGED <<fl, rel, T, A, K, rec, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>

\* A failure of the fallback's second rename.
Recover(e) ==
  IF RecoverOn(e)
  THEN /\ pc' = "putBack" /\ UNCHANGED <<fl, T, mark>>
  ELSE /\ Idle /\ T' = None /\ mark' = None  \* swap/A left behind, its mark gone

\* Step 3, fallback, second rename: renameNoReplace(swap/T, rel).
Fb2 ==
  /\ pc = "fb2"
  /\ \/ /\ rel = None /\ rel' = T /\ T' = None
        /\ fl' = [fl EXCEPT !.jx = "A", !.jn = "record"] /\ pc' = "judge"
        /\ UNCHANGED <<mark, fails>>
     \/ /\ rel = None /\ fails < MaxFails /\ fails' = fails + 1  \* EACCES, EIO
        /\ Recover("io") /\ UNCHANGED rel
     \/ /\ rel # None  \* she created rel since the first rename
        /\ IF FallbackNoReplace
           THEN Recover("exist") /\ UNCHANGED rel
           ELSE /\ rel' = T /\ T' = None  \* a replacing rename: her new file is unlinked
                /\ fl' = [fl EXCEPT !.jx = "A", !.jn = "record"] /\ pc' = "judge" /\ UNCHANGED mark
        /\ UNCHANGED fails
  /\ UNCHANGED <<A, K, rec, mdur, ex, nr, writes, crashes, edits, alive, stuck, events>>

\* renameNoReplace(swap/A, rel): the old file back; ErrExist: judged; a failure: it stays under the mark.
PutBack ==
  /\ pc = "putBack"
  /\ \/ /\ rel = None /\ rel' = A /\ A' = None /\ T' = None /\ mark' = None /\ Idle
        /\ events' = events \cup {"putBack"}
        /\ UNCHANGED fails
     \/ /\ rel = None /\ fails < MaxFails /\ fails' = fails + 1
        /\ T' = None /\ Idle /\ UNCHANGED <<rel, A, mark, events>>
     \/ /\ rel # None
        /\ fl' = [fl EXCEPT !.jx = "A", !.jn = "fail"] /\ pc' = "judge"
        /\ UNCHANGED <<rel, T, A, mark, fails, events>>
  /\ UNCHANGED <<K, rec, mdur, ex, nr, writes, crashes, edits, alive, stuck>>

\* Step 4: judge the displaced file; hers is kept at a visible name (a suffixed one, else the fallback name).
Judge ==
  /\ pc = "judge"
  /\ LET f == Swap(fl.jx)
         gone == IF fl.jx = "T" THEN T' = None /\ A' = A ELSE A' = None /\ T' = T
         cont == pc' = IF fl.jn = "record" THEN "record" ELSE "failEnd"
     IN \/ /\ f = None \/ IsInkwells(f, fl.want)
           /\ gone /\ cont /\ UNCHANGED <<K, fails, events>>
        \/ /\ f # None /\ ~IsInkwells(f, fl.want)
           /\ gone /\ cont /\ K' = K \cup {f} /\ events' = events \cup {"keptByJudge"}
           /\ UNCHANGED fails
        \/ /\ f # None /\ ~IsInkwells(f, fl.want) /\ fails < MaxFails
           /\ fails' = fails + 1  \* an I/O error: the file stays in the swap folder, under the mark
           /\ cont /\ UNCHANGED <<T, A, K, events>>
  /\ mdur' = TRUE  \* the record's fsync, at the latest here (only ExchangeBeforeMarkDurable waits for it)
  /\ UNCHANGED <<fl, rel, rec, mark, ex, nr, writes, crashes, edits, alive, stuck>>

\* Step 5: the record takes the new hash; the mark is cleared only once no swap file is left.
Record ==
  /\ pc = "record"
  /\ rec' = fl.next
  /\ mark' = IF MarkClearable(T, A) THEN None ELSE mark
  /\ Idle
  /\ UNCHANGED <<rel, T, A, K, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>

\* The end of a failed write whose old file was judged: the temporary removed, the mark as Record clears it.
FailEnd ==
  /\ pc = "failEnd"
  /\ T' = None
  /\ mark' = IF MarkClearable(None, A) THEN None ELSE mark
  /\ Idle
  /\ UNCHANGED <<rel, A, K, rec, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>

(* --------------------------- crash, open, settlement --------------------------- *)
\* A crash at any step: the disk (rel, the swap folder, the kept files, the durable record) survives.
\* Bytes at rel that neither the record nor a mark names are, from now on, indistinguishable from hers (a publish
\* to an absent path, which has no mark, before its record write): they are hers for OutsideEditNeverLost.
Crash ==
  /\ pc # "down" /\ crashes < MaxCrashes
  /\ crashes' = crashes + 1
  /\ pc' = "down" /\ fl' = NoFl
  /\ mark' = IF mdur THEN mark ELSE None
  /\ mdur' = TRUE
  /\ alive' = IF rel \notin {None, rec, mark'} THEN alive \cup {rel} ELSE alive
  /\ events' = events
               \cup (IF pc = "judge" /\ fl.jx = "T" /\ T # None THEN {"crashAfterExchange"} ELSE {})
               \cup (IF pc = "record" /\ mark = None /\ rel = fl.next /\ rec # fl.next
                     THEN {"crashAfterAbsentPublish"} ELSE {})
  /\ UNCHANGED <<rel, T, A, K, rec, ex, nr, writes, edits, fails, stuck>>

\* The project is opened again.
Restart ==
  /\ pc = "down" /\ pc' = "open" /\ stuck' = FALSE
  /\ UNCHANGED <<fl, rel, T, A, K, rec, mark, mdur, ex, nr, writes, crashes, edits, fails, alive, events>>

\* NoSettle skips the marks only; a swap folder without a mark is still cleared (its orphans).
OpenStep ==
  /\ pc = "open"
  /\ IF SettleAtOpen \/ mark = None
     THEN pc' = "settle" /\ fl' = [NoFl EXCEPT !.ret = "open"]
     ELSE Idle
  /\ UNCHANGED <<rel, T, A, K, rec, mark, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>

AfterSettle ==
  IF fl.ret = "open" THEN Idle ELSE pc' = "check" /\ fl' = fl

\* At open, no mark: a swap file is a temporary written before its mark, Inkwell's bytes.
SettleOrphans ==
  /\ pc = "settle" /\ mark = None
  /\ T' = None /\ A' = None /\ AfterSettle
  /\ UNCHANGED <<rel, K, rec, mark, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>

\* A settlement rename failed (an I/O error): the file stays under the mark, the next settlement tries again.
SettleFail ==
  /\ fails < MaxFails /\ fails' = fails + 1
  /\ stuck' = (stuck \/ fl.ret = "open")
  /\ Idle  \* at open: the project opens; before a write: the write fails
  /\ UNCHANGED <<rel, T, A, K, events>>

\* One swap file of the mark, T first.
SettleSwap(X) ==
  /\ pc = "settle" /\ mark # None /\ Swap(X) # None /\ (X = "A" => T = None)
  /\ LET f == Swap(X)
         gone == IF X = "T" THEN T' = None /\ A' = A ELSE A' = None /\ T' = T
         remove == gone /\ UNCHANGED <<rel, K, fails, stuck, events, pc, fl>>
         putBack == \/ /\ nr /\ gone /\ rel' = f /\ events' = events \cup {"putBack"}
                       /\ UNCHANGED <<K, fails, stuck, pc, fl>>
                    \/ SettleFail
         keep == \/ /\ nr /\ gone /\ K' = K \cup {f} /\ events' = events \cup {"keptBySettle"}
                    /\ UNCHANGED <<rel, fails, stuck, pc, fl>>
                 \/ SettleFail
     IN CASE f = mark -> remove                                    \* Inkwell's new bytes
          [] f = rec  -> IF rel = None THEN putBack ELSE remove    \* Inkwell's previous bytes
          [] OTHER    -> IF ~SettleKeepsHers THEN remove
                         ELSE IF rel = None THEN putBack ELSE keep \* hers
  /\ UNCHANGED <<rec, mark, mdur, ex, nr, writes, crashes, edits, alive>>

\* The swap folder is empty: roll forward only to the mark's bytes, then clear the mark, last.
SettleEnd ==
  /\ pc = "settle" /\ mark # None /\ T = None /\ A = None
  /\ rec' = RollForward(rel) /\ mark' = None /\ AfterSettle
  /\ UNCHANGED <<rel, T, A, K, mdur, ex, nr, writes, crashes, edits, fails, alive, stuck, events>>

(* --------------------------------- her editor --------------------------------- *)
EditRel ==
  /\ edits < MaxEdits /\ edits' = edits + 1
  /\ LET h == HerSeq[edits + 1] IN rel' = h /\ alive' = (alive \ {rel}) \cup {h}
  /\ UNCHANGED <<pc, fl, T, A, K, rec, mark, mdur, ex, nr, writes, crashes, fails, stuck, events>>

DeleteRel ==
  /\ edits < MaxEdits /\ edits' = edits + 1 /\ rel # None
  /\ rel' = None /\ alive' = alive \ {rel}
  /\ UNCHANGED <<pc, fl, T, A, K, rec, mark, mdur, ex, nr, writes, crashes, fails, stuck, events>>

\* In place, through a descriptor she still holds, into a file that was at rel and is now in the swap folder.
EditSwapT ==
  /\ edits < MaxEdits /\ edits' = edits + 1 /\ mark # None /\ T \notin {None, mark}
  /\ LET h == HerSeq[edits + 1] IN T' = h /\ alive' = (alive \ {T}) \cup {h}
  /\ UNCHANGED <<pc, fl, rel, A, K, rec, mark, mdur, ex, nr, writes, crashes, fails, stuck, events>>

EditSwapA ==
  /\ edits < MaxEdits /\ edits' = edits + 1 /\ mark # None /\ A \notin {None, mark}
  /\ LET h == HerSeq[edits + 1] IN A' = h /\ alive' = (alive \ {A}) \cup {h}
  /\ UNCHANGED <<pc, fl, rel, T, K, rec, mark, mdur, ex, nr, writes, crashes, fails, stuck, events>>

(* ------------------------------------ spec ------------------------------------ *)
\* The application's own steps: at most one is enabled (pc is one control point), each total over its branches.
AppStep ==
  \/ Restart \/ OpenStep \/ SettleOrphans \/ SettleSwap("T") \/ SettleSwap("A") \/ SettleEnd
  \/ Check \/ Mark \/ Recheck \/ PubAbsent \/ PubPresent \/ LateMark \/ Fb2 \/ PutBack \/ Judge
  \/ Record \/ FailEnd

Env == StartWrite \/ Crash \/ EditRel \/ DeleteRel \/ EditSwapT \/ EditSwapA

Next == AppStep \/ Env

\* Weak fairness (Lamport, Specifying Systems ch. 8) on the application's steps, the reopening after a crash
\* included: each stays enabled until taken once the bounded environment has stopped. None on a write being asked,
\* on her editor, on crashes.
Spec == Init /\ [][Next]_vars /\ WF_vars(AppStep)

(* --------------------------------- properties --------------------------------- *)
TypeOK ==
  /\ pc \in {"idle", "down", "open", "settle", "check", "mark", "recheck", "pubAbsent", "pubPresent",
             "lateMark", "fb2", "putBack", "judge", "record", "failEnd"}
  /\ rel \in Ink \cup Her \cup {None} /\ T \in Ink \cup Her \cup {None} /\ A \in Ink \cup Her \cup {None}
  /\ K \subseteq Ink \cup Her /\ rec \in Ink \cup Her \cup {None} /\ mark \in Ink \cup {None}
  /\ mdur \in BOOLEAN /\ alive \subseteq Ink \cup Her /\ stuck \in BOOLEAN

\* §14 point 8, « Aucun octet de la personne n'est ainsi détruit » (BN-10, ED-7): every version of hers her own
\* editor did not overwrite is at rel, at a visible kept name, or in the swap folder under a mark (reachable from
\* the records alone after a crash).
OutsideEditNeverLost == alive \subseteq Located

\* §14 point 8, « Reprise après une panne » (« aucun autre »): the record only ever holds Inkwell's bytes.
RecordIsInkwells == rec \in Ink \cup {None}

\* §14 point 8, « Reprise après une panne »: every open ends with no mark and an empty swap folder, unless a rename
\* of that very settlement failed. Why the exception is not vacuous: stuck is set only by SettleFail, the failure
\* branch of a put-back or a keep the settlement actually attempts, and it consumes the bounded budget MaxFails; it
\* is reset at every open. A settlement that attempts nothing (NoSettle) never sets it, so its idle state with a
\* mark left violates the property; and since failures are bounded and every application step is weakly fair, after
\* the budget is spent each open must settle outright. « A rename keeps failing » is the spec's unbounded version
\* of that budget: in the model it is an environment that fails, never a choice of the application.
SettledAfterOpen == (pc = "open") ~> (pc = "idle" /\ (Settled \/ stuck))

(* Witnesses (reachability, each must be violated by the sound model). *)
NoCrashAfterExchange == "crashAfterExchange" \notin events
NoKeptByJudge == "keptByJudge" \notin events
NoKeptBySettle == "keptBySettle" \notin events
NoPutBack == "putBack" \notin events
NoCrashAfterAbsentPublish == "crashAfterAbsentPublish" \notin events
=============================================================================
