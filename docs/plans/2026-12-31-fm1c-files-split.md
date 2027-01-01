# FM1c — the project's files: design and split

Status: design, no code; revised on 2026-12-31 after three blind reviews, the last one accepting it (14 blocks
became 20). Base: `main` at `ba705a07`.
Requirements: U13, U7 (EXT-09), N5, W62, part of N19/W60. Roadmap: `PROGRESS.md`, FM1, « FM1c ». Each block below gets
its own gate, frozen before its code.

## 1. What a person gets

Alice creates, renames, moves and deletes files in the « Fichiers » panel, or in her own file browser, and Bob's
panel and folder follow, whether he was connected or not. A deletion never surprises anyone: it needs an
administrator's agreement, it can be undone, and no text or image is lost. A big image on its way says so.

One limit until PT4: a hostile writer with a modified program can still erase a file's entry from the shared index
(D2, « Erased node »). No file then leaves any disk, but the file stops being shared and a newcomer does not get it.

## 2. Findings that change the task

1. **Four inputs of FM1c are already closed.** They leave the list with their proof.

   | Input | Closed by |
   |---|---|
   | zeebo against lukechampine BLAKE3 | FM1b-4d: lukechampine as fast or faster at every size (its plan, § 1) |
   | Unicode version check at startup | Dropped on purpose (ED1; plan FM1b § 4): Go refuses a mismatch |
   | OP1 unpublished at first keystroke; view left at « claim » | FM1b-3 (R1, R2; OP1-E3a and E3b) |
   | UX-FM1b2d-4, toast that ignores pointer and focus | FM1b-6a (`frontend/src/ui/toastLife.ts`); re-check in FM1c-10 |

2. **WIRE1 A2 (N5, byte-equal files on join) is proven.** Its cause was that the webview never sent the tree
   (`docs/plans/2026-12-03-wire1-audit.md`, row N5). Now: `frontend/e2e/fm1b.spec.ts:27` (FM1b2-E2E-1: png, pdf and
   csv equal on both disks, SHA-256 and BLAKE3), `frontend/e2e/fm1a.spec.ts:73` (an untouched chapter reaches the
   joiner's disk), netsim scenario 8, manifests `gates/FM1b-2c2.json` and `gates/FM1b-2e.json`. A2 can be closed.
   What N5 still lacks is what the person sees meanwhile: FM1c-1.
3. **A file renamed outside Inkwell is duplicated today** (read in the code, not replayed). For a blob, the old path is
   read absent, so its copy is due again (spec BN-8, BN-10), and the new path is discovered as a new node (FD-1). For a
   text, the new path makes a new document, and the old path may be written again later. U7 EXT-09 is therefore a
   defect of the shipped behaviour, not only a missing convenience: FM1c-8a, right after FM1c-3.
4. **A trashed folder could hide a file without agreement.** ADR 0030 § 3 makes a node trashed when an *ancestor* is.
   Any writer could then move `chapitre1.typ` into an already trashed folder: it leaves every folder with no
   administrator involved. Decision D2 closes this and amends the ADR.
5. **A derived id collides once files can be renamed.** Folder, blob and text ids derive from the path of creation
   (`dirNodeId`, spec BN-2 and ED-1). After `chapitres` is renamed `parties`, a new file found in a new `chapitres`
   would land in `parties` (`parentOf`, `frontend/src/store/fileIndex.ts:489`). A new file with the first bytes and
   first path of a renamed one gets the id of a live node, and `writeNodes` silently leaves it unshared
   (`fileIndex.ts`, « a node already there is left as it is »). Decision D4.
6. **« Released » deletes a file with no decision.** A claim marked written whose node has left G is settled
   « released » when this device wrote the node (`files.svelte.ts:2222`, `:2257`); Go then deletes the unchanged file
   (`internal/project/claims.go`, `releaseLocked`, `dropFileLocked`). Any writer can erase a node of G until PT4
   (spec § 4.10.1, « Sécurité »). FM1a-T4k (`files.discover.test.ts:1131`) pins this today. Decision D2.
7. **Nobody fills `Seen`.** Op v3 encodes and decodes it (`protocol/trust/opv3.go:71`, `:150`); no production code sets
   it, and `AdminAt`, `EverAdmin`, `CutsOn` and `InPast` of ADR 0030 do not exist. Removing an administrator would
   then undo every decision they ever took. Decision D1.
8. **A file given the bytes and the old path of a renamed one is taken for it** (read in the code, not replayed).
   Opening it finds a published document with its genesis, adopts it in place and deletes the copy at the new name
   (`#make`, `#adopt`, `#adoptBound`, `files.svelte.ts:1256`, `:1599`, `:1709`; `AdoptInPlace`,
   `internal/project/adopt.go:50`). Harmless while no file can be renamed. Decision D4.
9. **The code does not cut a cycle of folders as the model does.** `Tree.als` attaches the smallest id of a cycle to the
   root. `materialize` (`fileIndex.ts`, `pathOf`) stops where the walk began: with A in B and B in A, a file of A shows
   under `B/A` and one of B under `A/B` (read in the code, not replayed). From FM1c-3 on, two honest moves at once can
   make such a cycle. FM1c-2a1 aligns the code.

## 3. State today

- **Create.** Nothing in the interface. A file made by another program is found and shared (FD-1 to FD-4). Row: U13,
  W62.
- **Delete.** Nothing on purpose. No reader or writer of `deletion` or `trashed`. `ApplyTree` never deletes
  (`internal/project/tree.go:259`). Two paths delete a file: « released » (finding 6), and the suffixed copy when her
  own file is adopted in place (`internal/project/adopt.go:50`). Row: U13, W62.
- **Rename, move.** No writer of `name` or `parent` after creation. Go follows a changed tree: `moveRenamed`
  (`tree.go:348`). Row: U13, U7.
- **Limits of that move.** Matched by content, so two equal images never move; a file its own author published stays
  (`p.claimed`, `tree.go:369`); folders stay behind. Row: U13.
- **Swap A↔B.** Sent whole, skipped by Go, taken back (`frontend/src/workspace/files.svelte.ts:2878`, « a cycle, which
  Go cannot move »). Row: ED1 residual. → FM1c-2b
- **Tabs.** None: one `workspace.current`. Lot G-0c. Row: N19, W60 (NAV1).
- **Arrival progress.** Go counts files and bytes and exposes them (`internal/app/files.go:660`,
  `internal/app/projects.go:34`); nothing in `frontend/src` calls it. Row: N5, UX-FM1b-3.
- **Over-quota question.** Go waits for `ConfirmBlobs`; nothing in `frontend/src` calls it, so such a project never
  finishes arriving. Row: N5, PRJ-11.
- **Trash.** None. Blobs unreferenced for 30 days are dropped by the store. Row: U13.
- **Unicode check at startup.** None, on purpose (§ 2). Row: closed.
- **Erased from the folder.** Open text: banner « Recréer · Fermer », not written back (EXT-08, `externalSync.ts`).
  Blob: written back, unsaid (BN-10). Any other text: stays in G, may be written back later, unsaid. Row: U7, U13.
- **File manager.** `ui/shell/Sidebar.svelte`: list, row menu (« Ne pas synchroniser », « Versions précédentes »). No
  tree keyboard, no virtual list. It lists the folder, not G (`workspace.svelte.ts:1454`). Row: U13.
- **Copy, paste, « Dupliquer ».** Nothing. Row: W62, design § 4.16.

## 4. Research

- **Kleppmann et al., *move for replicated trees* [1].** Bugs shown in Google Drive and Dropbox under concurrent
  moves; a move that never makes a cycle. *Taken:* The need. Our cycles are broken when the tree is read (ADR 0023,
  `Tree.als`), with no operation log to replay.
- ***Extending JSON CRDTs with Move* [2].** Delete-and-reinsert gives duplicates or cycles; integration into Automerge
  is « planned ». *Taken:* Never delete and reinsert: a move writes one key of a stable node.
- **Automerge merge rules [3].** Two writes of one key: one winner, the same everywhere; writes of two keys both stay.
  *Taken:* `name` and `parent` are two keys: a rename and a move at once both hold.
- **pushwork, Ink & Switch [4].** One Automerge document per file. Its default shape is one directory document « whose
  keys are posix file paths »; the other is a folder of folder documents. *Taken:* One document per text, as here. *Not
  taken:* Paths as keys, option I1 that ADR 0023 rejected: two concurrent renames duplicate the file.
- **Google shared drives [5].** A contributor creates, edits and restores from the trash, but cannot move to the trash;
  a content manager can; only a manager purges; 30 days. *Taken:* The closest precedent of « sur accord »: writer,
  administrator, purge kept apart. *Not taken:* Restoring by a contributor (D1, « Undo », says why).
- **Anytype [6].** Any editor deletes; a bin without a time limit; purge apart. *Taken:* Bin and purge as two acts.
- **Dropbox [7].** Anyone who can edit restores; recovery period by plan. *Taken:* Restoring must be as easy as
  deleting.
- **Logseq DB [8].** Page recycled for 30 days, « Restore ». *Taken:* 30 days, as ADR 0023.
- **Zed [9].** A guest in a shared project can only delete permanently, with no undo. *Taken:* The counter-example:
  sharing must not remove the undo.
- **Obsidian Sync [10].** Users report deleted or moved files coming back when an offline device returns. *Taken:*
  Deletion is a recorded state, never an inference from absence.
- **Syncthing [11].** Modified against deleted: when the deletion wins, the file is kept as a conflict copy. *Taken:*
  Same spirit as FD-4 « Retrait »: a changed file stays.
- **GNOME HIG [12][13].** Undo is « typically a better option than a confirmation dialog »; toasts for events, banners
  for ongoing states. *Taken:* Toast « Annuler » on trash; confirmation for the purge only; progress is a state, not a
  toast.
- **Git [14].** Renames are inferred from removed and added files, exact content first. *Taken:* Outside renames:
  exact content, unique match only.
- **`renameat2` [15].** `RENAME_EXCHANGE` is atomic, depends on the file system. *Taken:* Considered and set aside for
  the swap (D3).
- **ARIA tree view [16].** Arrows, Home, End, Enter, type-ahead. *Taken:* FM1c-9a.

Limits of this research: the Obsidian reports are a forum thread title found by search (the page no longer opens),
not a documented behaviour; no source was found for how Zed or Logseq draw the progress of a large file.

**Beyond the sources.** No page above describes both a tree without a server and a deletion that a hostile writer
cannot force. Drive's rule is enforced by its server. Here every device enforces it alone, from a signed decision.

## 5. Decisions

### D1. Deletion: a writer asks, an administrator decides, nothing is lost

- **Rule.** A writer writes a request in G, `deletion = {req, at}` on the node. An administrator's signed decision
  (`trashed` or `kept`) settles it. An administrator who deletes does both in one gesture. This is ADR 0030 § 1 to 3,
  accepted on 2026-10-31, and design spec § 5.6.
- **Undo.** The administrator gets the toast « « ch2.typ » mis à la corbeille · Annuler ». The writer may withdraw the
  request. The trash is a folded section of the panel that everyone sees, contents readable. Purge comes later
  (FM1c-14), so in R1 no deletion loses anything.
- **Who restores.** « Restaurer » is an administrator's signed decision, as easy as deleting *for the person who may
  delete*. Drive lets a contributor restore because its server arbitrates. Here a restoration cancels a signed
  decision: if a writer's word in G sufficed, a hostile writer would undo every deletion. A writer can duplicate the
  trashed file into the project (FM1c-9b), which overrules nobody.
- **Who asked.** ADR 0030's field `by` leaves the request: any writer could put another's name in it. The banner reads
  the actor of the op that wrote the request, as `creatorOf` does (`fileIndex.ts:306`), then that actor's claim in G's
  history; with no claim it says « une personne ». The claim itself is signed only with ADR 0031 M1.
- **Refusal wins** over a concurrent agreement (ADR 0030 D2, FM-08).
- **The journal comes now, not with PT4.** ADR 0030's journal is not on `main`, and no branch or archive holds it
  (searched). `PROGRESS.md` lists PT4 (step 8 of ADR 0034) after R1. FM1c builds the journal's core and carries it by
  the pattern of `protocol/trust` `Sync` (heads, ops, budget per peer), as ADR 0030 § 2 wrote. Step 8 later replaces
  the transport; the signed bytes and the fold stay.
- **A decision outlives its author's rights.** ADR 0030 D1(b) kills a decision concurrent with the removal or the
  suspension of its author, unless the removal's `Seen` covers it. So every member op issued once a decision exists
  carries the journal's frontier in `Seen`. `List` takes that frontier from one source given at its creation, not
  from each caller, so no call site can forget it (today two: `internal/app/wiring.go:312`, `:331`). Past 64 heads, the
  heads covering the subject's decisions come first, as `capPrev` does for `Prev`. A decision may still stop standing,
  when the removal had not seen it: the file comes back (FM1c-6b).
- **One gesture, one id, all or nothing.** A node op holds a verdict, a random 16-byte gesture id (which counts with
  its author's key), the number of nodes of the whole gesture, and a list of 16-byte node ids, each with the 16-byte
  request it settles if any. `kept` may instead name a gesture: it then acts on every node of that gesture.
  - « Restaurer » on a folder restores what *that* gesture trashed, never what was trashed before it.
  - While ops are still arriving, each named node goes as its op comes, the folder last; the trash shows one line for
    the gesture, « 120 sur 300 fichiers ». A restoration given meanwhile covers the ops still on their way.
- **Budget, said before signing.** The spec caps an author at 1,024 ops and the journal at 8,192, for good.

  | Form of an op of 8,192 bytes, signature 3,373 | One parent, one member head | 64 and 64 heads |
  |---|---|---|
  | § 4.4's text entries, 81 bytes each | 58 nodes | 8 |
  | Node ids, 16 bytes each | 293 nodes | 41 |
  | Node ids with their requests, 32 bytes each | 146 nodes | 20 |

  A folder of 10,000 nodes costs 173 ops in the first form: five gestures use up an author. In the second it costs 35,
  and its restoration one. No journal is in use yet (§ 3.5), so FM1c-4b takes the second form. Go counts the ops of a
  gesture first and signs none if they pass what is left: to the author, or in the journal if that is less.
  - **In figures.** Every deletion counts, a single file included. An administrator can delete until 992 of their ops
    are spent, for the life of the project; the last 32 only refuse or restore; then they can do neither. What is
    undecided stays a request, and every file stays where it is. Compacting the journal (spec § 16, S2-R2) lifts this
    and goes with the purge, FM1c-14.
  - **Too many for what is left:** « Trop de fichiers pour une seule suppression. »
  - **992 spent:** « Vous ne pouvez plus supprimer de fichier dans ce projet. Vous pouvez encore refuser une demande ou
    restaurer un fichier, 32 fois au plus. » The number is the one left.
  - **1,024 spent:** « Vous ne pouvez plus supprimer, refuser ni restaurer de fichier dans ce projet. »
  - The last two end with « Un autre administrateur le peut. » only if one stands with ops left. Otherwise, if the
    project has another person: « Une autre personne le pourra si vous lui donnez le rôle d'administrateur. » Someone
    alone in the project gets neither sentence.
  - **Journal sealed,** all 8,192 spent, whatever each author has left: « Personne ne peut plus supprimer, refuser ni
    restaurer de fichier dans ce projet. » It replaces the other three and has no ending: a new administrator could
    not either. Nine administrators can reach it before any of them has spent 1,024.

Set aside:

- **Wait for PT4.** U13 waits on an unrelated chain of protocol steps.
- **A `trashed` key in G, trusted by the author's role.** A role read at arrival makes devices diverge (ADR 0030,
  option O2), and the link from an actor to its device is a claim in the history, not a signature.
- **Signed decisions stored inside G.** A writer can delete them, and each arrival would need a judgement of G's
  history.
- **« Librement » as the only mode.** Removes « sur accord », a promised guarantee: not ours to drop.
- **A vote.** Stalls when people are offline; no peer tool found uses one.
- **An undo window before the deletion spreads.** Offline devices have no common clock.

### D2. Only a decision that names a file removes it

- **No inheritance.** A node is trashed only if a decision names *it*. Deleting a folder names each node in it at that
  moment, children first, folder last. A node that is not named and whose folder is trashed is attached to its nearest
  visible folder. This is a new rule: a *missing* parent goes to the root (`Tree.als`, `mparent`; `materialize`).
- **Its order.** Cycles are cut first, on the whole index, trashed folders included, and missing parents go to the root.
  Then a node hangs from its nearest ancestor that is not trashed, the root at worst. So the tree stays rooted and
  without a cycle, even when the cycle runs through a trashed folder, and restoring a folder moves nothing else.
  FM1c-6a proves it in `Tree.als`.
- **Effect.** Moving a file into a trashed folder hides nothing. A file Bob adds offline to a folder Alice deletes
  stays visible, without a special case. FM-11 becomes: restoring a file also restores the folders above it.
- **Amends** ADR 0030 § 3 (« ou d'un ancêtre »), in FM1c-4b.
- **Go checks the decision itself.** It holds the journal, so it removes a file only for a node its own fold says is
  trashed. Neither the webview, nor a path absent from the tree, nor a node absent from G can cause a deletion.
  FM1c-6a makes this true: it rewrites FD-4 « Retrait » (a node leaving G) and « Règlement sans nœud » (« released »).
- **One exception, which loses nothing.** When her own file is adopted in place, Go deletes the *copy* it had written at
  the suffixed name, after checking that it holds the text just merged (`AdoptInPlace`, FD-6, ED-15). The file stays,
  under its plain name. The test « nothing else removes » lists this call and no other.
- **« Released » keeps the file.** It ends as « retired » does: Go stops owning the path, records the bytes, deletes
  nothing. Its value 2 stays readable on the bridge. FM1a-T4k is replaced by its contrary, named in FM1c-6a's gate.
- **Erased node.** Until PT4 refuses it (ADR 0030 § 3, R-nodes), a writer can erase a node of G with no decision.
  - *On each disk* the file stays. The webview names the erased node to Go, which retires its path, after checking that
    its own fold does not call it trashed.
  - *In the panel* it stays listed where the folder holds it, since the panel lists the folder; the banner of FD-8 says
    « ch2.typ (retiré du projet) ». It leaves the shared tree, and a newcomer does not receive it.
  - *Discovery* never publishes it again by itself while its bytes are the recorded ones. Otherwise the eraser and
    every device would write and erase in turn. Once the person changes it, it is a new file and is shared. If it was
    open, its unsaved typing goes back to the file first (FD-4, « Retour au fichier »).
  - *Recovery.* G's history keeps the node, and the document and the blob stay. « Revenir » on it writes the node back
    under the same id (FM1c-11, FM-19); the retired file with the recorded bytes is taken back, with no copy. The
    retired record keeps the node id for this, which today's does not (`owned.go`, `decodeOwnedRec`): FM1c-2b, which
    already changes that format, adds it, and FM1c-6a uses it.
  - *A decision that comes after the erasure* still removes the file. Go finds the retired path by its node id and
    applies the rule below: unchanged, it goes; changed, it stays. So the folders end alike whether a device learned
    the decision or the erasure first. A path retired before FM1c-2b has no node id: no decision removes it.
- **Removing the file** when a decision says so: unchanged since Go's last write, it goes; changed by the person, it
  stays and is shared as a new file. Two conditions are added. A blob's copy goes only if the store holds its bytes at
  their size. The removal is a step of D3 with no destination: the file is moved without replacement into
  `.inkwell/swap/`, judged there, then dropped, so an edit landing between the check and the removal is kept. A crash
  in between puts the file back (D3's table), and the start replays the decision from the journal.
- **An open file that is trashed** stays open and keeps the typing (AD-50): banner « Paul a mis ce fichier à la
  corbeille · Restaurer ».

### D3. A rename or a move is one change of G; Go moves by node, chains and swaps included

- **In G.** Rename writes `name`, move writes `parent`, as scalars, compared inside the change as `writeContent` does.
  A folder is one node, so renaming it is one write. A swap of A and B is one change with two writes.
- **To Go.** `TreeEntry` and the ownership record gain the node id, and Go matches old and new paths by it. Equal
  images then move, and a file its own author published moves once its claim is settled and its bytes are the recorded
  ones. `TestMoveRenamedSparesClaimedFile` keeps guarding the squatter's case.
- **On the disk.** Go compares the two trees and makes one step for each *file* whose path changes. A folder is never a
  step: renaming `chapitres` makes one direct step for each file in it, none of which touches another, so 10,000 files
  are renamed and not one is parked.
  - A *direct* step has two paths that no other step touches: neither is, holds or is inside a path of another, compared
    as `CollisionKey` does. It is one rename.
  - The others are *linked*: chains, cycles, a file that takes a folder's name, a rename of case only. Each linked
    file is parked under a name of its own in `.inkwell/swap/`; once all are parked, all are placed. There is no chain
    to order and no cycle to look for, and equal bytes change nothing.
  - Linked steps that touch each other, directly or through others, form a *group*. A group runs whole or not at all.
  - The rounds of `#sendTree` in the webview then go: the logic lives once, where the files are.
- **A move plan, durable before the first rename.** § 14 point 8's mark cannot carry a parked file. It describes one
  path and the new bytes going there (`swapMark.valid` requires `Next`); a parked file has no new bytes and another
  destination, so the present « Reprise » would delete it as Inkwell's old file. Direct moves have the same hole today:
  the records are saved after all the renames (`tree.go`, `moveRenamed` then `syncOwned`). So Go first writes a second
  kind of record: for each step, the node, the origin, the destination (none for a removal) and the recorded hash. A
  step that parks also has its parked name and a mark, saved before the file goes there, that says where it goes next:
  « back » to its origin (the first value), « place » at its destination, or « keep » under a visible name.
  1. The marks of every path of the plan are settled, then the plan is saved and synced.
  2. Direct steps are renamed and linked files parked, never replacing anything; the folders are synced.
  3. One save, synced, turns to « place » the linked steps of every group that is wholly parked. Then each file is
     placed; the folders are synced.
  4. All the records are saved, then the plan is cleared, last.
- **Removals have a plan of their own**, run and cleared before the moves of the same tree, so that a file can take the
  name of one just trashed. Each is parked, judged, then dropped.
- **After a crash** the plan is settled before any path is read, any tree is applied, or the swap folder is swept:
  today's sweep removes every file there that no mark names (`settleAllLocked`). Settling starts no new step. It asks
  *which place is empty*, sends each parked file where its mark says, saves the records and clears the plan. The tree
  sent next starts again what did not run. Settling twice gives the same end.

  | Step, mark | Origin | Parked | Destination | So | Settlement |
  |---|---|---|---|---|---|
  | Direct | full | — | empty | not run | The record stays at the origin |
  | Direct | empty | — | full | run | The record moves, whatever the bytes are now |
  | Direct | empty | — | empty | erased since | The record moves; D5, « Erased » |
  | Direct | full | — | full | another program filled one | See below |
  | Linked, « back » | any | absent | any | not parked, or back | The record stays; origin empty: D5 |
  | Linked, « back » | empty | full | any | parked | Goes back to its origin |
  | Linked, « back » | full | full | any | origin taken since | « keep » |
  | Linked, « place » | any | full | empty | not placed | Goes to its destination |
  | Linked, « place » | any | full | full | destination taken | « keep » |
  | Linked, « place » | any | absent | any | placed | The record moves; destination empty: D5 |
  | Removal, « back » | full | absent | — | not started, or back | The record stays; the decision is replayed |
  | Removal, « back » | empty | full | — | parked, not dropped | Goes back; the decision is replayed |
  | Removal, « back » | full | full | — | origin taken since | « keep » |
  | Removal, « back » | empty | absent | — | dropped | The record goes |
  | Any, « keep » | any | full | any | not kept yet | Kept under a visible name, said |
  | Any, « keep » | any | absent | any | kept | The record goes; a node still in the tree is written anew |

  - *Why a mark.* In a cycle every place is full before the first rename and again after the last. Emptiness alone
    cannot tell these two apart, nor can the bytes when they are equal or edited since. In the same way, a file kept
    because its destination was taken would later look placed, and the person's file there would pass for the node's.
  - *Both places full, direct step.* The only line that reads bytes: the file is where the recorded bytes are, at the
    destination if both hold them. If neither does, both stay as the person's files, the node takes a suffixed name,
    and it is said. Nothing is deleted.
  - *Both hold them* when the person copied the file to its new place before the step ran, or put it back at the old
    one after. Go cannot tell which, and need not: the record goes to the destination, where G says the file is. The
    file at the origin is then hers, found and shared as a second file (D4's ranks). Nothing is lost.
  - A plan that cannot be read keeps every parked file, as `recordsSkipped` does.
- **A step the system refuses** (a file held open on Windows, a read-only folder), with or without a crash:
  - *Direct step:* the file stays at its origin. The other steps go on.
  - *Parking:* every step of its group stays or goes back to its origin, before any mark of the group becomes « place ».
    Going back for the direct neighbours only would not do. In A→B, B→C, C→D with C held open, B goes back; A, which
    touches B and not C, would then be sent to B, where B is. The other groups go on.
  - *A step held for another reason* (file changed outside, claim in flight, destination taken by a file that does not
    move) holds its whole group too. Go judges this before parking anything, and again before the save of point 3.
  - *Placing:* if the origin is empty, the mark returns to « back » and the file goes there; else « keep ». The refusals
    of one pass are gathered and saved once, before any of these files moves: each save rewrites the whole plan record,
    up to 22 MB (« Size »). A crash before that save leaves « place », which is tried again.
  - *Then* the plan is closed and Go reports the path with what it did. The row says so, and the next tree tries again.
  - If no name at all can be given, that step alone stays in the plan and only its paths wait; the project opens. The
    sweep never touches a name that an unfinished plan holds.
- **Records from before the node id.** Installed projects have some. The first tree after the update fills the id: first
  the record with the same path and `Ref`; then, for a node that this very tree renames, the only record left with
  its `Ref`, as `moveRenamed` does today. A text is never ambiguous, since its `Ref` names its document. Equal images
  left over are paired in path order, unchanged files only: their bytes are the same, so any pairing is right, and no
  file is doubled. A changed one stays at its path, as hers, and is said.
- **Size.** A folder of 10,000 files is one plan and 10,000 synced records under the project's lock. A step takes
  at most about 2.2 kB (two paths of `MaxPathLen`, 1,024 bytes), so the plan stays under 22 MB, below the store's 32 MiB
  (`internal/store/kv.go:46`), if its encoding does not lengthen `&`, which Go's JSON writes in six bytes. FM1c-2b
  measures how long the lock is held. Past 1 s, the records are saved in batches with the lock released in between,
  which the plan allows since it is cleared last; a record saved later by another write then wins over the plan.
- **Never a copy.** A file changed outside keeps its old path until its edit is merged, then moves (today's rule).
- **Folders.** Files move one by one; the old folder is removed only if empty. A person's unshared files stay in it.

Set aside:

- **Native exchange for a swap.** Covers two files only, depends on the file system, no such call used on Windows
  here: a second path beside parking.
- **A chain run from its free end, a cycle with one parked file.** Fewer renames, but after a crash the place of a file
  then depends on how far the others went, and one erased or added meanwhile makes it a guess.
- **Rename the folder as a whole.** Would also move files the person chose not to share.
- **Delete and recreate the node.** Loses history and open views; duplicates under concurrency [2].
- **Kleppmann's replayed move log.** Needs an undo and redo log beside Automerge; the read-time rule is already proved
  in `Tree.als`.

### D4. Identity: open by node, ids that survive a rename

- `open(nodeId)` replaces open by path inside the webview (MF-5). A view, its banners and its history follow a rename.
- **One rule for ids.** The node id of a text stays derived from its document (K4, `fileNodeId`, on which the variants
  rule rests), and the document id from its genesis. What changes is one optional key of the genesis, `salt`:

  | How the entry is made | Text: `salt` in the genesis | Folder, blob: node id |
  |---|---|---|
  | Found in the folder, derived id free | absent: today's bytes | today's form, `…/v1` |
  | Found, derived id used by a node now elsewhere | the rank, « 2 », « 3 »… | `…/v2`, the rank before the path |
  | Found, same path and bytes as a file in the trash | not shared, and said | blob: the same; folder: next rank |
  | The same, but added on purpose (FM1c-9b) | the next rank | blob: the next rank |
  | Created in the interface | 32 random hexadecimal digits | folder: as found; blob: never created, only added |

  - Two devices with the same G find the same file and derive the same id. Two people who create `notes.typ` at once get
    two documents and two names, as ADR 0023 says of homonyms: neither types in the other's file.
  - Create, rename, create again gives two documents. Create, trash, create again gives an empty file, not the old text.
  - `isFileGenesis` checks the header and the hash only (`genesis.ts:185`), so a receiver accepts a salted genesis, and
    the form keeps its version. FM1c-2a1 fixes the exact bytes (order of keys: `text`, `origin`, `salt`) with vectors,
    for a rank and for random digits alike, so the format is frozen once; FM1c-2a2 is the first to write random digits.
  - One helper gives the rank of a path and a text. Every caller that shares or opens a found file uses it: discovery,
    opening (`#make`), the bounds (`#boundOf`) and resumption.
  - *The page that closes with typing waiting* (`writeNow`) chooses no document: it cannot search, being synchronous.
    What she typed goes to a safety copy, a record of FD-4's outbox, which the next start returns to the file (corrected
    on 2026-12-31 by FM1c-2a1: a salted document written then was the first answer, « decisions the spec needed »).
  - *Adopted in place* only if the node's plain visible path is this path, never because the genesis is the same
    (finding 8). `#place` already does so (`:2736`: the winning node, at its plain path) and is the pattern to follow.
    The bytes compared are those of the document's own genesis, read from it (`genesisTextOf`), as a salted one cannot
    be computed again.
  - ADR 0023's « `id` est aléatoire » is amended accordingly.
- **The rank of an image is chosen by the webview, before the claim.** Today Go computes the claim's identity itself,
  always at rank 1 (`claimIdentity`, `internal/app/files.go:564`), and the webview learns the hash only from the answer,
  once the path is claimed (`#claimBlob`, `files.svelte.ts:1428`). Publishing a found blob takes two requests:
  1. *Store:* Go reads and stores the bytes and answers hash and size. It claims nothing. The bytes stay servable for
     an hour (`markRecent`), as after a put today.
  2. *Claim:* the webview judges condition 9, picks the rank from G, and sends the node id with the hash and the size.
     Go claims the path under that identity, or answers « changed » if the file no longer holds these bytes. It reads
     the file again only when the stat of the first reading is not trusted (`readStatTrusted`), as `ClaimBlob` does.
  - Correcting a rank 1 claim afterwards is set aside. A crash in between leaves a claim whose node id is in G, which
    `#resumeBlob` takes for its own published node and settles « attested » (`:2253`).
- **A claim cut by a crash** is resumed by its form. A claim is durable before its document is (`#publishFile`: claim,
  then genesis and flush, then mark), so « read the stored document » cannot serve both.
  - *Found, ranked:* the ranks are computed again from the path and the text, in order and within the bound, until one
    gives `claimedDoc`. Nothing needs to be stored.
  - *Blob:* by the node id its claim already names, never by one computed again. The claim request is sent once more
    with that id, hash and size. If the store no longer holds the bytes, the first request is sent before it. Today
    `#resumeBlob` compares with rank 1 and would retire the claim (`:2269`).
  - *Created, salted:* the document is stored and flushed **before** the claim, then read by `claimedDoc`. Its genesis
    must hold this path and the file's text.
  - Neither: the file changed since. The claim is retired as today, and the new bytes are a new file.
  - The start's recovery leaves alone a document that a pending claim names. Today `#recoverMarked`
    (`files.svelte.ts:836`) would remove it from the storage, since its file is owned.
- **Creating a file in the interface** runs in `FileDocs`'s queue, where the passes run one at a time. FM1c-2a2 builds
  it and FM1c-3 calls it. The name, ED-13's bounds and the path, free on the disk and in G, are checked first. In a
  folder « Ne pas synchroniser », only the file is written, and nothing is shared.

  | Step | Done | A crash just after |
  |---|---|---|
  | 1. Document | Salted genesis marked (`#mark`), stored, flushed | Nothing to see; the start drops it |
  | 2. File | Go writes it, replacing nothing | A found file: shared unsalted, one node; step 1's document is dropped |
  | 3. Claim | Same Go operation, same lock as 2 | Resumed from the stored document |
  | 4. Mark | « Node written », as FD-4 | FD-4 unchanged: retired and said; once typed in, it is a new file |
  | 5. Node | In G, then attested | Attested on resumption |

  *The start's clean-up.* It drops a marked salted document when all three hold: no claim names it, it holds only its
  genesis, and no node of G names it, now or in its history. `#recoverMarked` keeps it waiting today, since no file is
  listed. The third condition is judged once G is read, as the start's recovery already runs after `ready`.
  - Without it, a file created, shared and never typed in would lose its document at the next start: publishing leaves
    the mark (`#publishFile` never calls `#unmark`), and a random salt cannot be computed again. If nobody else is
    online, the node would name a document that nobody holds.
  - The history counts too: « Revenir » on an erased node needs its document (D2, « Recovery »).
  - The same third condition stands before `#retire` for a salted copy that holds typing. Today's guard asks whether G
    *admits* the document (`:2131`), which a node past the 256 texts is not, though G names it.

  *At a path retired before.* The path is free on the disk and in G, but Go may still hold its retired record, which
  stays when the file is erased by hand. The claim would then be refused (`ErrRetired`, `claimLocked`,
  `internal/project/tree.go:574`), always for an empty file, whose bytes never differ. So the operation of steps 2 and 3
  forgets that record, in the same save as the claim: the person asks for a new file. If the file is not written, the
  record stays.

  *What keeps discovery off the path.* Steps 2 and 3 are one Go operation under `p.mu`. Any other claim comes before it,
  with no file to claim, or after it, and is refused as « owned » (`claimLocked`), which raises no banner.
- **Folders** are looked up by their *visible path* first. A device that has not yet seen `chapitres` renamed `parties`
  still derives the old folder: its new file then appears in `parties` for everyone. Nothing is lost, and it is tested.
- **Bound on ranks.** A hostile writer can occupy ranks 1 to n of a predictable path, but each costs a node, and the
  tree holds 10,000 (`MAX_TREE_NODES`), 256 of them texts admitted. The search stops at rank 10,000; past it, the file
  is not shared and the FD-8 banner says so. Folder and blob ranks cost one hash each. A text rank builds a whole
  genesis, so that search stops earlier, at 257, one more than the texts admitted. Loading a genesis of 1 MiB alone
  takes 0.5 s (`genesis.ts:241`), so 257 may take minutes: the search yields between two ranks and stops after 10 s,
  with the same banner. The next pass goes on from the last rank tried, and a resumption out of time leaves the claim
  pending, never retired.
- **FD-1 condition 9** reads the trashed nodes of G (path and content), which closes the hole of plan FM1b § 7, risk
  (g), a node moved and then removed. The history of ids stays beside it for *erased* nodes only, until PT4: G no
  longer holds them and the journal never named them.
  - *A found file* with the path and bytes of a file in the trash is not shared, and the FD-8 banner says so: a backup
    or another program that puts it back must not undo a decision.
  - *A file added on purpose* (FM1c-9b) skips the trash half and takes the next rank: adding again an image that is in
    the trash must work. Discovery sees only a file in the folder, so the gesture leaves it a word. Go copies the file
    in and first saves, for that path, an `added` mark with the hash of the bytes, under the same lock.
    - `Project.List` tells the mark; the pass reads it instead of the trash half. For such a path, Go also ignores a
      retired record of the same bytes, which would refuse the claim (`ErrRetired`).
    - The mark goes in the save that records the claim: from there the claim carries the rank. After a crash before
      that, the next pass finds the mark and goes on.
    - A mark whose file is absent at the start, or holds other bytes, is dropped. In a folder « Ne pas synchroniser »
      none is written.

### D5. Erased or renamed by another program

- **Absence never deletes anything for the others.** A file erased from the folder stays in the project.
- **Never into what is private.** The new path must pass FD-1 and Go's one `excluded` predicate, under the same lock.
  A shared file moved into a folder « Ne pas synchroniser », given a hidden name or a name Inkwell refuses is not
  renamed for the others: that path is told to nobody. It counts as erased from its old path, put back there and said;
  the person's private copy stays where they put it, private.
- **Renamed.** In one pass, an owned file read absent and an unowned file with exactly its recorded bytes, each the
  only match, are one rename: the node takes the new name. When every file of a folder moved the same way, the folder
  node is renamed. EXT-09 only *proposed* to follow; now it follows, with a toast « Annuler », as the person has
  already acted (design rule « réversible »).
- **How Go follows.** Today `ApplyTree` would refuse the new path, which it does not own (`tree.go`, `apply`), and the
  node would take a suffixed name. So the pass that finds the match first saves the new path in the origin's record,
  as `renamed`, then tells the webview. While it stands, Go writes nothing at the origin and discovery leaves the new
  path alone. The webview writes the name in G, unless G already has it. The next tree then moves the record with no
  rename: D3's line « direct, origin empty, destination full », whatever the bytes have become.
  - *Crash before the write in G:* `renamed` is told again at the start. *After it:* the tree moves the record.
  - *The origin is full again at the start:* `renamed` is dropped, and the other file is a found file.
  - *G ends with another name,* since Bob renamed it too: the file moves there from where `renamed` says it is.
- **Erased, not open.** The file is written back and said, for text and blob alike: « « ch2.typ » a été effacé du
  dossier. Inkwell l'a remis. · Supprimer du projet ». The action is D1's: a request, or the trash.
- **Erased, open.** EXT-08's banner stays, and « Supprimer du projet » joins it. Writing waits for the answer.
- **Erased again** in the same session: held under the banner, not written back a third time, so Inkwell never fights
  another program.
- **The notice survives a reload.** Go numbers it and sends it until the page acknowledges it, as « déplacé » does
  today. It is the second notice of that kind, so the shared helper left to FM1c (decisions file, Choice 21) is made
  here, in FM1c-8a.
- **A reader** gets an erased file back and no action. A file a reader renamed is moved back to its old name by a plan
  step, without a copy, and it is said: nothing stays beside it. If its old name was taken since, it stays where it is,
  as the reader's own file, and the project's file takes a suffixed name.

Set aside: taking an erasure as a request to delete. A `git checkout`, a synced folder that offloads files or a slip
would then ask everyone a question, and G cannot tell them apart.

### D6. The file manager is the « Fichiers » panel

- No new screen. One `ContextMenu` for the pointer, Shift+F10 and the row button; the same commands in the palette.
- Rename in place (F2, name selected without its extension), errors under the field with the texts of design § 5.6.
- Row states share one cell (`docs/architecture/coherence.md`, FM1 owns it): receiving, deletion asked, not synced.
- **Copy, paste, « Dupliquer »** (W62, design § 4.16) put a file in the folder, and discovery shares it: no second way
  to publish. A text is copied from its document, so unsaved typing is in the copy. The copy is « notes (copie).md »,
  never written over anything; pasted into a private folder, it stays private. FM1c-9b.
- **A restored file whose name was taken** gets the suffix `materialize` gives every homonym, « notes (3fa9c1).md »,
  written as its new name in the same gesture so that the file now holding the name keeps it. FM-10's
  « notes (restauré).md » would be a second naming rule; ADR 0023 and the T11 table are corrected in FM1c-6b.
- **Tabs stay in NAV1.** They need the unloading of inactive documents (G-0c), which nothing here needs. The panel
  works with one open file. D4 is what tabs will build on.

### D7. Arrival progress reuses the row and the status bar

- Row: a thin bar and a percentage while a file arrives, nothing once it is here. Status bar: « Réception : 12 sur 40
  fichiers, 3,2 Mo ». No toast: it is an ongoing state [13].
- « Synchronisé » is said only when no file is awaited (UX-FM1b-3).
- `BlobStatus` gains the state of each path (awaited, bytes held, waiting for someone who has it). It is pushed on
  change at a bounded rate, not polled.
- Over the project's size, the existing question is shown: « Recevoir le reste · Plus tard » (`ConfirmBlobs`) → FM1c-1

### D8. The binary half of G-0b is a sibling, not a prerequisite

Delivered by ED1, FM1a and FM1b: MF-1 (one document per text), MF-2 (nodes with stable ids), MF-12 (every text
projected). The announcements of ADR 0031 and step 8 of ADR 0034 are not needed: §4.10.1's interim admission reads
G. What remains has a place:

| Item | Where |
|---|---|
| MF-5 `open(nodeId)`, FM-OPEN-4 (A, B, A), FM-OPEN-5 (rename A while it loads) | FM1c-2a1 |
| FM-OPEN-6 (change received for a closed file, written) | FM1c-2a1: named test; behaviour shipped by ED-7 |
| FM-OPEN-7 (unloaded while unsaved), PERF-MEM | DU1, unloading |
| FM-OPEN-8 (restart restores the open files) | NAV1, with tabs |

AD-77's order (G-0b before the file manager) is thus kept by content.

### D9. What is kept of `t11-b4b-files`

- **`project/ops.ts` planners and error codes; `ui/files/`: `ContextMenu`, `rows.ts`, inline rename, virtual list,
  `ReceptionProgress`, `fuzzy.ts`, `drop.ts`.** Port by reading, one block at a time, with new tests.
- **`internal/app/reveal.go` (« Montrer dans les fichiers »).** Port with a Go D-Bus client: `dbus-send` may be
  missing (N42).
- **`project/admit*.ts`, `migrate.ts`.** Drop (ADR 0030 deletes them).
- **`ProjectIndex`, `sync.ts`, `names.ts`, `filetypes/`.** Drop: replaced by `FileDocs`, `store/names.ts` and the
  extension registry.

Never merged as a branch: `main` has gained about 15 000 lines in the modules it touches.

## 6. The blocks

« Days » are elapsed days for one block at a time, specification, gate and reviews included, with room for one refused
review. They do not hold the tail: the defects found once a block has landed.

| Block, in order | Tier | R1 | Days | Exit criterion | Needs |
|---|---|---|---|---|---|
| **FM1c-1** Arrival on screen | standard | yes | 1 | 90 MiB throttled: progress within 1 s; a refused one said | — |
| **FM1c-2a1** Identity, `open(nodeId)` | complete | yes | 2 | A new file where a renamed one was: its own node | — |
| **FM1c-2a2** Creation | complete | yes | 1.5 | Two files made at one path: two documents | 2a1 |
| **FM1c-2b** Moves on the disk | complete | yes | 2 | Rename, move, swap; a crash at each step settled | 2a1 |
| **FM1c-3** Create, rename, move in the panel | standard | yes | 1.5 | Each gesture, mouse and keyboard | 2a2, 2b |
| **FM1c-8a** Renamed or erased outside | complete | yes | 2 | Renamed: one file. Erased: put back, said | 2b, 3 |
| **FM1c-4a** What the member list tells a decision | complete | yes | 1 | Four queries, `Seen`; mutation ≥ 95 % | — |
| **FM1c-4b** Signed decisions, core | complete | yes | 2 | Alice trashes, Bob removes Alice: still trashed | 4a |
| **FM1c-5** Decisions between devices | complete | yes | 1.5 | A device that was off learns it | 4b |
| **FM1c-6a** Removal | complete | yes | 2 | Gone everywhere, only by a decision; no edit lost | 2b, 5 |
| **FM1c-6b** Restoration | complete | yes | 1.5 | Back byte-equal, its folders too | 6a |
| **FM1c-7** Deletion on screen | standard | yes | 1 | FM-05 to 11, 13, 17; FM-18, deletion part | 3, 6b |
| **FM1c-8b** « Supprimer du projet » once erased | standard | yes | 0.5 | Writer asks, administrator trashes | 7, 8a |
| **FM1c-9a** The panel as a tree, and its keyboard | standard | yes | 1.5 | FM-20, FM-21 | 3, 7 |
| **FM1c-9b** Adding and copying | standard | yes | 1.5 | FM-02; copy, paste, « Dupliquer » (W62) | 9a |
| **FM1c-10** Notices that queue and tell the truth | standard | no | 1 | Each listed UX id has its test | 7 |
| **FM1c-11** Versions and activity, legible | standard | no | 1 | Same; FM-19 | 6b |
| **FM1c-12** Narrow window, contrast, palette | standard | no | 0.5 | Same, at 400 and 1100 px, both themes | — |
| **FM1c-13** Links follow a rename | standard | no | 1 | Links updated on one click | 3 |
| **FM1c-14** Purge, « librement », other main document | complete | after | 2 | FM-12, 15, 16, rest of FM-18 | 7 |

**R1 total: 22.5 days, and 22.5 to 34 with the tail**, for 15 blocks. The low end is the sum.

**The « Days » column is a judgement, not a measure.** Four past blocks, from the dates of the commits on `main`:

| Block | Tier | Specification, up to the freeze | Freeze to landing |
|---|---|---|---|
| FM1a | complete | 5 h 08, from its plan (12-12 17:20 to 22:28) | 9 h 25, three freezes |
| FM1b-2b | complete | 0 h 35 (12-15 01:03 to 01:37), its rules written in FM1b-0 in 1 h 30 | 2 h 56 |
| FM1b-6b | standard | 1 h 03 (12-16 13:12 to 14:15) | 0 h 36 |
| FM1a5 | standard | 4 h 07 (12-30 18:02 to 22:09), WC1i done meanwhile | 2 h 49 |

The start is the commit that opened the block, or landed the one before it. None took a day: the longest,
FM1a, took 14 h 33, or 0.6 day. At that pace the 15 blocks take 9 days. The column gives the larger blocks about three
times that pace, as a margin for blocks that open a new rule or a new format and may be refused in review. So measured
paces support a sum of 9 days, and the other 13.5 are judgement.

**The tail** makes the high end: 1.1 day for each of the nine complete blocks, and half a day for each of the four that
change the screen most, 3, 7, 9a and 9b.

| Work | From landing to the last fix it caused | Per block |
|---|---|---|
| FM1a, one complete block | 27 h, to FM1a3 (12-14 11:07) | 1.1 day |
| FM1b, five complete blocks (0, 1, 2a, 2b, 2c) | 5.7 days, 12-15 07:50 to 12-21 01:30 | 1.1 day |
| FM1b-5, on screen: its review gave FM1b-6a, 6b, 6c | 10 h, 12-16 05:12 to 14:53 | 0.4 day |

These tails hold work on other blocks done meanwhile, so 34 is a prudent figure, not a bound: three samples prove no
law. FM1b was planned as seven blocks and ended with more than twenty green manifests.

If a second worktree is free, FM1c-4a and 4b may run beside 2a1 to 8a. They share two files: `docs/protocol/spec.md`,
and `scripts/alloy_check.py`, which holds the mutants of both `Decisions.als` and `Tree.als`.

### FM1c-1 Arrival on screen
- **Specify:** §4.10.2, the display of BN-8's states and BN-9's fault (the text there already defers it to FM1c);
  decision table state × row × status bar.
- **Tests:** Go: per-path progress is monotonic and its push is rate-bounded. Vitest: the table. e2e: two instances, a
  throttled large file; the over-quota question; a file nobody present holds says so; a silent author does not hide it
  (plan FM1b-4c § 1).
- **Reuses:** `BlobStatus`, `Files.Status`, `ConfirmBlobs`, `status.svelte.ts`. **Closes:** UX-FM1b-3 and
  UX-FM1b6b-2 (UX-FM1b-4 → FM1c-10).

#### FM1c-1, decisions the spec needed

- **Rules:** AR-1 to AR-10, design spec §4.16.1 (the plan's « §4.10.2 » is the protocol spec; only its deferral sentence
  changes there, with a `CHANGES.md` entry; no wire change, no model). → FM1c-1
- **Exit criterion:** a file near the bound (90 MiB), throttled, shows its progress on its row and in the status bar
  within 1 s; a refused one says so. The 100 MiB bound (`blob.DefaultMaxFile`) stays: the walkthrough's 120 MB file
  was over it. The e2e proves the behaviour on 4 MiB files; the 90 MiB demonstration is made at step 3.
- **A refused file (AR-10):** said on the receiver's row and in the status bar. The sharer already says it (FD-8
  banner « (trop gros) », `#refusedEdits`); the receiver gets no node when the sharer refused, so it has nothing to say
  there. The Go test and the Vitest table carry it; no e2e: a node over the bound needs a peer that writes G without
  the publication's refusal, which the rig cannot do without a third knob.
- **AR-7** is tested in `BlobVersions.test.ts` (versions list) and `arrivalView.fm1c1.test.ts` (opening view).
- **UX-FM1b-4** (the dead-end wording of a binary) goes to FM1c-10; AR-7 stays here.
- **HOT_PATHS:** the progress push is in `internal/app`. The cost to watch is `Files.Status`, which stats every blob of
  the tree under `f.mu` and now runs up to 4 times a second. Step 2 writes `BenchmarkFilesStatus` in `internal/app`
  with trees of 1,000 and 10,000 files; step 3 compares it with benchstat (skill `go-benchmark`, `-count` 10,
  `-benchmem`) and puts the table in `gates/FM1c-1/SIMPLIFY.md`.
  The slot signal of AR-4 touches `internal/blob`, a hot path too: `BenchmarkFetch` (`internal/blob/bench_test.go`,
  it covers the changed path) gets its own table there.
- **Push bound:** 250 ms (AR-1).
- **Waiting bound (AR-4):** 30 s without a verified slice. The receiver sees nothing below a slice (one 1 MiB frame),
  and 30 s is the request's own timeout (`internal/blob`): with 4 transfers at once a request meets it from
  4 × 1 MiB / 30 s = 139,810 B/s (137 KiB/s). The clock starts at the version's first request, so `internal/blob`
  has to say when a version leaves the wait for a slot.
- **Surface of the code:** `BlobStatus.Awaited []ArrivalFile{Path, Hash, Size, Held, State}` (`Hash` in hex) with
  states `queued`, `receiving`, `waiting`, `failed`, `paused`; `BlobStatus.ReceivedBytes` (verified bytes of the
  tree's versions here, each once); `Files.SetOnProgress`; store status `StatusProgress` and
  `StoreServer.NotifyProgress`; webview `workspace/arrival.ts` (pure decision table) and `workspace.arrival`: Go's
  last answer, `undefined` only before the first, kept until the next one so that rows do not vanish at each tree
  (AR-2). « Answered » is a separate fact: `arrival.stale` is true while Go has not answered a `BlobProgress` asked
  after the last tree. `FileDocs` option `onTreeDue(due)`: true from a change of G until its tree is sent. Both feed
  the true state of DS-1 (AR-6). The rows of the panel, the status item and the views read `workspace.arrival`.
- **Step 2 adds** (tests that need the real code, written red first):
  - **real `FileDocs.onTreeDue`** (`ed1kit`): true from a change of G until `sendTree` is called, and false again after
    a reconciliation that ends early or fails, so that the header cannot stay stuck;
  - the current version says nothing while `arrival.stale` is true (AR-7);
  - no repeated announcement during a reception (AR-9) and the rank of the quota question (L-8), one assertion each.
- **« Plus tard »** calls nothing in Go: the pause already stops new fetches (`Files.pump`); it only closes the banner.
  Go lifts the pause when a tree makes the rest fit (today only `Confirm` or a new `Files` does). → FM1c-1
- **Local write failure (AR-5):** `ErrNoSpace` and the errors of writing the store or the visible copy give the state
  `failed`, retried as today.
- - **e2e knobs (accepted: precedent FM1b-3's instrumented-build discovery hold; server build only):**
  `INKWELL_TEST_BULK_RATE` (bytes per second sent on the bulk lane) and `INKWELL_TEST_PROJECT_QUOTA` (bytes, in place of
  `blob.DefaultMaxProject`), declared in `.env.reference` when step 2 adds them (the gate's structure criterion wants
  them there). Without them a loopback transfer is too fast to observe, and the quota would need over 2 GB of files.
- - **Measured before the freeze** (one run each, base tree, this machine): `go` 107 s (the packages did not build;
  `internal/app` alone takes 125 s with a working reference), `protocol` 39 s, `e2e` 91 s (build, then 13 tests; 10 of
  the existing files pass, FM1c1-E2E-1 fails), `e2e-webkit` 17 s and `fe-check` 9 s (both stop at the first failure, so
  a green run is longer), `vitest` 1 s. Caps in `gates/FM1c-1.toml` leave room for a CI runner 4 to 20 times slower
  where CI runs them; the gate itself runs here.

### FM1c-2a1 Identity, `open(nodeId)`
- **Specify:** new § 4.10.3, first rules FO-*: D4's table, the search of a rank and its bound, the lookup of folders by
  visible path, condition 9, adoption by path, the resumption of a ranked claim, text or blob (amends FD-4). ED-1 and
  BN-2 gain the `salt` key and the ranked forms, byte for byte. BN-3 gains the two requests, store then claim. The trash
  half of condition 9 is written here; it has nothing to read until FM1c-6a, and its exception is FM1c-9b's.
- **Vectors:** genesis with a rank and with random digits in `filegenesis.json`; ranked folder and blob ids; rank 1
  equals today's bytes; the two blob requests and the answer « changed », golden and fuzzed.
- **Model, the tree:** `Tree.als` gains ranks, salts and folder reuse. Its `sameVisible` still puts the member in the
  suffix, which ADR 0023 removed on 2026-12-03: it is aligned first, with the two mutants of `scripts/alloy_check.py`
  that quote that line. Mutants: `LookupByDerivedId`, `RankIgnored`.
- **Model, the claim:** `FileDocs.tla` and `BlobArrival.tla` gain ranked claims. Mutants: `RankedClaimRetired` (only
  rank 1 is computed again), `RankedBlobRetired` (the same for an image), `RankAfterClaim` (rank 1 is claimed, then
  corrected: a crash between the two attests another file's node), `TimedOutClaimRetired` (a search out of time retires
  the claim), `AdoptByGenesis` (finding 8; the pattern to follow is `#place`).
- **Tests, Vitest:** a ranked text cut between claim and flush, and a ranked image cut between claim and node: one node
  each, never « retiré du projet ». A search out of time leaves the claim pending, and the next pass ends it. A file
  with the bytes and old path of a renamed one is opened: both files stay. fast-check on two and three replicas, any
  order of rename, move and discover: same tree. A cycle of folders gives the tree of `Tree.als` (finding 9), with the
  code mutant `CycleCutAtStart`, which is today's `pathOf`. A device that missed a folder's rename.
- **Tests, the bound:** a writer occupies every rank, for an empty text and for one of 1 MiB: the search stops within
  10 s on an injected clock, and the measured time of one rank is written in the plan of the block.
  Since 2027-01-01 the large text is 256 KiB: two ranks of 1 MiB are 1 s of real work, 4.5 s with ten cores busy, and the
  test timed out at 5 s in a push that ran its other checks beside it. What it proves does not depend on the size.
- **Tests, Go:** an image is claimed under the id given; one changed between the two requests is refused; with a trusted
  stat, the second request reads nothing.
- **e2e:** FM-OPEN-4 to 6, driven through the workspace.

#### FM1c-2a1, decisions the spec needed

Rules FO-1 to FO-10 are in the protocol spec § 4.10.3; this list says what D4 left open and why it was settled so.

- **Bytes:** the genesis keeps its version and its key order `text`, `origin`, `salt`; `salt` is an `ImmutableString`
  like `origin`, and is absent at rank 1. A rank is decimal ASCII without a leading zero, a random salt is 32 lowercase
  hexadecimal digits, so their lengths tell them apart. The `…/v2` ids put the rank, a big-endian `u32`, before the
  path: every part before the path has a fixed length, so two inputs never give the same bytes. That is the purpose of
  the encoding of NIST's TupleHash [17], obtained here without length prefixes. Rank 1 keeps `…/v1`, byte for byte.
- **Bounds of a search:** 257 ranks for a text, one more than ED-13's text nodes, so that ordinary files never fill them
  (a folder, a blob or a malformed node may hold one too: a hostile writer reaches the bound sooner), 10,000 for a
  folder or a blob (the ceiling of G's nodes). One pass has 10 s for all its searches, one opening has its own 10 s.
  Rank 1 is free and always tried: a file whose derived id is free never waits. A rank judged taken stays taken, so the
  next pass starts from the first rank not judged. A resumption keeps its own memory, per claim: « not the claimed rank
  » does not mean « taken ». Set aside: a bound per file (1,000 hostile files would hold a pass for hours);
  a timer that starts a pass (FD-3 has none).
- **One rank, measured:** (2026-12-31, this machine; 257, 60 and 12 runs of a text; 9,999 of an id) genesis of an empty
  text 0.256 ms (median; p95 0.45), of 16 KiB 6.5 ms (p95 7.6), of 1 MiB 483 ms (largest 570); folder id 0.003 ms, blob
  id 0.007 ms. For 1 MiB, 257 ranks would take about 2 minutes: the time bound is needed, and one pass judges about 20.
- **« Here » is an exact comparison** (FO-2, FO-5): the nominal path equals the file's path byte for byte, while
  condition 9 keeps `CollisionKey`. Two names that differ by case are two files on Linux: condition 9 already stops the
  second one, and an adoption by collision key would take one file for the other.
- **A node here whose document is not loaded** (FO-4): the file's own rank decides without it. The first rank no node
  elsewhere has gives a `documentId`; if it is the node's, the file is that node, same path, text and genesis.
  Otherwise ED-14's banner comes at once and the file opens editable in a document of its own. Set aside: waiting (its
  only holder may never come back, and nothing said so), and opening read-only (today's homonym is editable).
- **That document arrives later** (FO-4): never adopted under an open view. The file stays the homonym it is until it is
  closed, then it is adopted if it was neither typed in nor shared. Set aside: swapping the document under the view,
  where a keystroke made between the judgement and the swap was lost. « Typed in » is read from what is stored (the
  marked copies of FD-4), so a keystroke that waits while Go refuses the file counts too, before and after a restart.
- **Closing never erases her copy** (FO-4): today, closing a file not shared that holds keystrokes unloads its document,
  and automerge-repo's delayed save then writes the empty document over the stored copy. Proved on the base: the stored
  text comes back as `x`, without her words. The document stays loaded and is flushed instead (Vitest O7).
- **An id taken between its choice and the node** (FO-10): judged again right before the node is written, with no wait
  in between, and at each resumption. A node of this very file, here or made by this device, is attested as today. « Of
  this file » means a text node that names the claimed document, or a well-formed blob node, whatever its content: a
  node at the same path is not enough (mutants `KeyHereEnough`, `KeyHereEnoughBlob`). Any other ends the claim
  « taken », a fourth outcome of `SettleClaim`: Go drops the path without a « retired » record, which would refuse the
  same bytes for good. Set aside: a `ClaimBlob` that replaces an unwritten claim (a second way to change a claim, and
  none for a text); attesting whatever node has the id (mutants `AnyNodeAtWrite`, `AnyNodeAtResume`).
- **A file open and not shared whose document becomes a node's elsewhere** (FO-9): the view follows the node and what
  she typed stays in that document, before the arrival, after it, or left there by a crash; the file at the old path is
  found again at the next rank. The page says where her text is, with both names, until she closes it. Set aside: moving
  her text to the next rank (the document is admitted: her change already left with it). When two nodes name the
  document, one pick serves the view, the copy on the disk and the banner: the node that keeps its name, then the
  smallest id, as FO-4. Today the copy goes to the last node and the view would follow the first (Vitest W6).
- **The page that goes while she types in a file whose document is not built** (FD-4, « Copie de sûreté »; OP1). Today
  it writes at rank 1, which may be the renamed node's document: her keystrokes went to the renamed file. Three rounds
  of this spec then made that page choose a document, in 100 ms, with a random salt when no rank was free, and each
  review found a new loss there. The cause was common: a page that can no longer wait was asked for a decision that
  needs G, the storage and the ranks. It now decides nothing. It copies path, text read and text typed into the outbox
  that already returns keystrokes to a file (`KEPT`), under a random name, in the same call.
  - The copy is not a document: no genesis to build, no salt, no mark, nothing in the repo, so nothing to publish or to
    adopt by mistake. Set aside: a document of her own under a random salt, as the block's brief first proposed. It
    needs a genesis, a mark, and a rule at each place that judges a document. Measured in one run: the copy takes 0.25
    ms at 16 KiB, 6.1 at 256 KiB and 28 at 1 MiB (largest 54); a genesis 10, 300 and 909 ms (480 at rest).
  - The page may only be hidden, and its keystrokes then land in a document. The copy first names that document and its
    heads, the document is stored, and the copy goes: whatever step a crash cuts, the next start finds either the heads
    in the stored document, or keystrokes to return, never both.
  - A reload cancels the requests in flight, as `store/journal.ts` already had to allow for. The copy is therefore in
    the tab's session too, until Go answers. A session with no room leaves the storage alone to hold it.
- **A return must know whose file it writes** (FD-4). Go records what a return writes as Inkwell's own, so a document
  shared at that path would write over it, without a merge. The return goes to that document when there is one; it ends
  or waits for a pending claim of that path. While this device may not write in that document (its rights not known yet
  at a start, a reader), the return waits in the outbox; a reader is not told of it before FM1b-4k. This is the cause of
  finding S2 of the third review, which was filed to FM1b-4k: that block keeps only the keystrokes typed while
  `#abandon` runs.
- **Orders are searched by a machine** (Vitest M1, `files.fm1c2a1.model.test.ts`): fast-check draws orders of the
  commands this block's rules govern, on the real `FileDocs`, the real repos and the fake Go, and asks one thing of each
  keystroke: once, in a file of hers, two starts later. Time is virtual, so a seed replays. The gate runs 60 seeds of 5
  orders: on a quarter of a core the slowest takes 1.2 s, for Vitest's 5 s per test. A start may learn its rights late
  (ED-11), and a peer may rename her shared file while a return waits for them. An outside edit crossed with a rename,
  and a write that fails once, are left out: they reach defects `main` has today, listed in the report of the block.
- **She types while the ranks are searched, and none is free** (FO-3): her keystrokes go back to the file (B5).
- **A claimed text changed since** (FO-7) is told by Go before any rank is computed: the claim's own sync point is read
  and set again as it is (operations 17 and 18), which Go refuses for a file whose hash is no longer the recorded one.
  With no sync point recorded, the ranks are tried. No new operation. Without it, 1 MiB changed after its claim cost 257
  ranks, about 13 passes that nothing starts.
- **Two requests** (FO-6): `StoreBlob` (op 32) and `ClaimBlob` (op 33, 56 bytes). « Absent » (status 1) when the store
  no longer holds the bytes, « changed » (status 7) when the file does not. The free form of `PutBlob` (no data) is
  withdrawn: left in place, it would claim rank 1 for whoever calls it. Set aside: Go choosing the rank (it cannot read
  G, ADR 0011), and claiming rank 1 then correcting it (mutant `RankAfterClaim`).
- **A file gone from the disk whose node has moved in G** (FO-9) is on its way to its new path: the view waits. If the
  node has not moved, today's message stays (`frontend/e2e/files.spec.ts` pins it).
- **Surface of the code:** the tests assume these names.
  - Webview, ids: `fileGenesis(projectId, path, text, salt?)`; `dirNodeId(project, path, rank = 1)` and
    `blobNodeId(project, hash, size, path, rank = 1)`, which throw on a rank that is not an integer from 1 to 2^32 − 1.
  - Webview, bridge: `Op.StoreBlob` = 32, `Op.ClaimBlob` = 33, `encodeClaimBlob(nodeId, hashHex, size)`; `FileDisk`
    gains `storeBlob(path)` and `claimBlob(path, nodeId, hash, size)`.
  - Webview, workspace: `FileDocs` option `now?: () => number`; reason and banner bound `"ranks"`;
    `workspace.openNode(nodeId)`, which reads the path through `pathOfNode`; an absent node shows `file.absent`.
    `workspace.followNode()`, called when `FileDocs` changed: the shown view takes the name of its node, found by
    `nodeOfDocument(url)` for a file not shared; `release()`, also called when main.typ is shown, judges a closed
    homonym again; `viewId` changes at an opening, never at a rename. Banner `{ kind: "elsewhere", path, at }`,
    `FileDocs.dismissElsewhere(path)` and `workspace.dismissElsewhere(path)`. Messages `file.absent`,
    `files.notShared.ranks`, `files.bound.ranks`, `files.elsewhere`, in both languages; the read-only reason of a file
    past its ranks is `boundRanks`.
  - Bridge: `Settle.taken` = 4 and Go's `project.SettleTaken` = 4.
  - Webview, view: the key of `App.svelte:856` follows the opening, no longer the path; otherwise a rename remounts it.
  - `docs/ux/elements/static.json` is written again (`node scripts/ux_elements.mjs --write`): only line numbers change.
  - `FileDocs` option `session?: JournalStorage`, the tab's session storage, which holds the safety copies until Go
    answers. `PendingText` loses `writeNow`: a page that goes builds nothing. The page's end writes the journal of the
    documents first, then the copies (`workspace.svelte.ts`, `#keepUnstored`): the copy takes the room left.
  - A record of the outbox gains `to`, the id of the shared document its return goes to, never a path (FD-4). Nothing
    but the tests of this block reads it from outside `FileDocs`.
  - For step 2: the heads of a copy are checked with `holdsHeads`, never `A.hasHeads` (gate `OP1r2`, criterion `unit`).
  - The constant of 10 s lives outside `files.svelte.ts`: FM1b6a-5 (`src/ui/toastLife.test.ts`) allows no duration
    there.
  - Go: `blob.NodeIDAt(project, content, path, rank)`; `bridge.OpStoreBlob`, `OpClaimBlob`, `DecodeClaimBlob`;
    `Files.StoreBlob(rel)` and `Files.ClaimStoredBlob(rel, node, content)`, both added to the `bridge.Tree` interface.
  - Both conformance runners of `blobnode.json` read the context `rank`. The code step copies
    `docs/plans/drafts/fm1c2a1/blobnode.json` over the vector file; until then the draft keeps `main` green.
  - Go tests carry the tag `fm1c2a1spec`, removed by the code step.
- **e2e hook:** `__inkwellRename(path, name)` writes a node's name in G, in instrumented builds only; no gesture renames
  a node before FM1c-3. The gate's structure criterion checks that it exists; it must stay out of a production build.
- **Existing tests the block changes:** proved by running them on a reference implementation outside the tree. They
  assert the single request or call `PutBlob` with no data; each keeps what it proves and changes its request.
  - Vitest: `src/workspace/files.blob.test.ts` FM1b1-T1, T4b, T4d, T4f to T4k, T9a and T13b;
    `src/store/fileIndex.blob.test.ts` FM1b1-T5 (the cycle cut, FO-8); `src/workspace/files.map.workspace.test.ts`
    ED1-K8a (the list of read-only reasons gains `boundRanks`). « OP1 review 1b » and « 2b » of
    `src/workspace/files.op1.test.ts` are already changed here: they looked for the keystrokes in the document the page
    built as it went; they now ask that the next start has them, once, which is what they protect.
  - Go, `internal/bridge`: `TestDecodeStoreRequestRejects` (op 32 is no longer unknown),
    `TestStoreServerPathOperations`, `TestStoreServerPutBlobRefusals`, `TestStoreServerPutBlobReplace`,
    `TestBR1StoreFaultLogsAreRateLimited`, the seed of `FuzzDecodePutBlob`, « put blob op » in
    `testdata/storestream.json`; `fm1a_wire_test.go`: the bound of `FuzzDecodeSettleClaim` and « settle with outcome 4 »
    of `TestFM1aDecodersRefuse`, now 5 (FO-10). `protocol/blob`: `TestNodeIDVectors` (`content_test.go`), the third
    reader of `blobnode.json`, reads `rank` and calls `NodeIDAt`. `internal/app`: `TestReferencedAfterDiscovery` (its
    frames), and tests that call `Files.PutBlob(rel)`, which can move to an
    `export_test.go` helper (store, then claim at rank 1).
  - e2e: none changes. Those that open, publish, adopt or place a file run in the gate: `files`, `ed1`, `problems`,
    `fm1a`, `fm1a5`, `fm1b`, `fm1b4j2-place`, `fm1b5`, `fm1c1`. No test of `src/ext` pins an opening by path.
- **Clock bounds:** no new row in `testdata/clock-bounds.json`. The Vitest bound tests move an injected clock; the e2e
  waits are `locator.waitFor()` or a folder event, under the runner's own limit; no new file has a `timeout` site.
- **Durations measured:** (one run each on this machine; caps in `gates/FM1c-2a1.toml`)
  - `plan`, `spec`, `structure` under 1 s; `vectors` 5 s; `vitest` 76 to 92 s; `code-mutants` 164 to 309 s on the
    reference (309 s with the whole Vitest suite beside it), 67 mutants for the webview and 11 for Go; `protocol` 37 s;
    `mutation` 6 s (97.6 %); `e2e-webkit` 46 s, red.
  - `go` 118 s, red; with the reference `internal/app` alone takes 172 s, hence the cap of 900 s.
  - `e2e` about 240 s on the reference (42 tests, all pass), after its build.
  - `formal` 260 s without any cache: the 25 TLA+ configurations about 200 s (`FileDocsRankedLateCrash` alone 127 s),
    every Alloy model 62 s. The Alloy cap goes from 300 to 200 s; `fe-check`, the closest to its cap, takes these 100 s.
  - `fe-check` 400 to 408 s on the reference: Biome, svelte-check and the elements check 8 s, then the Vitest suite. It
    was timed with the 13 existing Vitest tests named above still to change.
- **Open, with their block:**
  - A file found in `docs/` while G has `Docs/` is published, then its path is refused on every device (`unnamed`), as
    today: neither folder's files are lost, the file is told as not named. Whether it goes under `Docs/`, or is not
    shared and said so, is settled with the rules of names. → FM1c-2a2
- **Prior art:** Syncthing has no identity for a file: it pairs a deletion with a new file of the same hash, and the
  pairing fails when the two are scanned too far apart [18]. VS Code names the backup of an unsaved file by the hash of
  its path, so a path that changes, even in case only, loses it [19]. Both support an identity held by the node, never
  deduced again from the path.

### FM1c-2a2 Creation
- **Specify:** § 4.10.3 continued: the creation sequence and the crash after each step; the resumption of a salted claim
  (amends FD-4, « Seule une publication interrompue est reprise »); the start's clean-up and its three conditions; a
  retired path created again; a file found in a folder that differs from one of G by case only (`docs/` beside `Docs/`),
  which FO-5 leaves as today: published, then its path refused on every device.
- **Vectors:** the bridge message that creates and claims a file, golden and fuzzed. The salted genesis is already
  frozen by FM1c-2a1.
- **Model, the tree:** `Tree.als` gains creation. Mutants: `CreatedUnsalted` (create, rename, create: one document),
  `CreatedAfterTrash` (the trashed text comes back).
- **Model, the sequence:** `FileDocs.tla` gains `Create`, with a crash after each step. Mutants:
  `SaltedClaimBeforeStore` (the claim comes before the flush), `CreatedAlsoDiscovered` (file and claim under two locks:
  two nodes), `ClaimedDocSwept` (the start removes a document that a pending claim names), `PublishedEmptyDropped` (the
  clean-up does not ask G), `WriteNowUnmarked` (the typing stays in the storage, unseen).
- **Tests, Vitest:** the two creation scenarios by name. Cut between flush, file, claim and mark: one node or none,
  never « retiré du projet » before the mark. Created, shared, closed, restarted alone: the file still opens. Rank 1
  taken, typed, closed at once, restarted: the typing is in the file, whether or not the file still holds the genesis
  text. A salted copy with typing, past the 256 texts but named in G, stays stored at the start. fast-check of FM1c-2a1
  with creation added.
  `docs/b.md` found while G has `Docs/a.md`: what the rule settles, on two devices, and what each is told.
- **Tests, Go:** a creation against a free claim, in both orders, under the race detector. Create at a retired path, the
  empty file included: created and claimed; Go code mutant `CreateRefusedByRetired`. A file that cannot be written
  leaves the retired record.
- **Test, instrumented build:** the page closes right after a keystroke, and the store holds the mark and the document.
  If the mark does not land in that build, the block stops there and the rule is redesigned before the freeze.

### FM1c-2b Moves on the disk
- **Specify:** § 4.10.3, direct and linked steps, groups and what holds one; § 14 point 8 amended with D3's plan: its
  record, its order against marks and sweep, the settlement table, a refused step, a record with no node id; the node id
  in a retired record (FD-4), read by FM1c-6a. Names come from the existing validator (`names.json`, `collision.json`).
- **Model:** `FileDocs.tla` gains `Rename` and `Swap`; `ProjectionWrite.tla` gains the plan, with a crash between any
  two steps, equal bytes, an edit by another program and a rename that the system refuses. It checks that every file is
  at one place, that settling twice changes nothing, and that every plan ends. Mutants:
  - on the order: `ParkedJudgedAsSwap` (the parked file under the old rule), `RecordsAfterRenames` (no plan),
    `PlanAfterFirstRename`, `PlaceBeforeMark`, `KeptJudgedPlaced`, `SweepBeforePlan`, `ClearBeforeRecords`;
  - on the order of plans: `RemovalsAfterMoves` (a file cannot take the name of one just trashed);
  - on the settlement: `DoneByEqualBytes`, `RemovalRunAfterCrash`, `RefusedStepBlocksAll`, `SweepParkedOfPendingPlan`;
  - on groups: `NeighboursOnlyHeld` (only the files that touch the refused one go back);
  - on what may move: `MoveChanged`, `MoveByContent`, `MoveClaimInFlight`.
- **Vectors:** the tree entry, the plan record (longest paths, `&` in names), an owned and a retired record with a node
  id, and one of each written before it, which decode and encode back to the same bytes. All are fuzzed.
- **Tests:** Go: each line of the settlement table by name; permutations of n files, equal bytes included, killed at
  each step, all three systems; a file held open on Windows and a read-only folder: the others move, the project
  opens. A chain of three and a cycle of three, one file held each time (open, changed outside, claim in flight,
  destination taken): the whole group ends at its origins, no name is suffixed, another group moves. A folder of files
  is renamed: nothing is parked. One tree trashes a file and gives its name to another. The person copied the file to
  its destination first: one record, two files, nothing deleted. Several refused placings make one save of the plan.
  An old project whose first tree also renames a text, an image, and two equal images: no file doubled. The
  time the lock is held for a folder of 10,000 files. e2e: a swap between two instances.
- **Removes:** the rounds of `#sendTree`. **Watch:** `internal/app` is a hot path if the entry encoding changes there.
- **The removal step** is specified and modelled here, since the record is frozen here; FM1c-6a is its first caller.

### FM1c-3 Create, rename, move in the panel
- **Specify:** decision table gesture × role × state (open, claim in flight, not synced, main document, a move the
  system refused). Creating calls FM1c-2a2's sequence; no second way to publish.
- **Tests:** Vitest on planners and errors; e2e FM-01, FM-03, FM-04 and design § 5.6's error texts; walkthrough with
  `ux-tester`. « Annuler » after a move or a rename writes the former value back.
- **Main document:** its rename stays off, with the reason in the menu. `MAIN_PATH` and `MainFile` are fixed names:
  about 40 lines of the webview and 9 of Go use them; freeing them belongs to FM1c-14. This is a gap on U13 and on
  FM-18, which says the main document can be moved or renamed; both rows say so.

### FM1c-8a Renamed or erased outside
- **First:** the red test of the shipped duplication (finding 3): an image and a text renamed in the folder, two
  instances, one file on each side.
- **Specify:** § 4.10.3 (D5), an amendment of BN-10 (« said ») and of EXT-08/EXT-09 in the T11 plan's table.
- **Model:** outside rename and erasure in `FileDocs.tla`; mutants: `MatchByName`, `AmbiguousMatchTaken`,
  `RenameIntoPrivate` (the match without `excluded`), `RewrittenWithoutEnd`, `RenamedByTwo` (two devices at once),
  `RenameKeepsOldRecord` (the tree finds a path Go does not own: a suffixed copy), `RenameToldBeforeSaved` (a crash
  before the write in G forgets the match: a duplicate), `RenamedKeptOriginFull` (the origin is full again at the start
  and the node still follows the new path).
- **Tests:** Go watcher: save by delete-and-rename is neither; a renamed folder of 1 000 files is one node write;
  equal files are never guessed; a shared file moved into a private folder, or hidden, names that path in no message;
  killed before and after the write in G, one file, one node; renamed then edited before the tree comes back; renamed
  by Bob at the same time; the origin written again while Inkwell is closed: the node stays there, the other file is a
  found file. A reader's rename: one file, back at its name.
  Vitest: keystrokes kept for a file renamed or erased meanwhile, and not merged twice after a crash (left by plan
  FM1b-4b, « Bounds »). e2e on both kinds of file, reader included; the notice survives a reload.
- **Builds:** the shared acknowledged-notice helper, used by « déplacé » and by this notice.
- **Watch:** `ex0b2`, `ex0c1`, `ex0c2`, `ex0c3` and `files.spec.ts` erase their files from the shared instance's folder:
  they would now be put back and said. Their clean-up stops erasing here, and trashes in FM1c-7.

### FM1c-4a What the member list tells a decision
- **Specify:** when `Seen` is filled (§4.2) and what each query answers, ADR 0030's API made exact.
- **On `protocol/trust`:** `AdminAt(key, frontier)`, `EverAdmin(key, frontier)`, `CutsOn(key)` with their `Seen`,
  `InPast(hash, frontier)`, pure, and the frontier source of `Seen`, given to `List` at its creation. What is reused is
  op v3, its fold and its pending buffer; these queries are new. The member fold still ignores `Seen`.
- **Model:** `Decisions.als` gains an honest issuer who fills `seen`: a decision they held stands after their cut.
  Mutant: `SeenEmpty`.
- **Tests:** a stub gives the frontier, since no journal exists yet: each member op issued carries it; past 64 heads,
  the subject's come first; an empty frontier gives today's bytes. The queries against a naive reference, any order of
  arrival (rapid). Gremlins ≥ 95 % on `protocol/trust`. The application gives a source in FM1c-5 only.

### FM1c-4b Signed decisions, core
- **Specify:** §4.4 in D1's form with its hybrid signature (§3.5 leaves the form to the implementation), §16's rows,
  §20.5 with one form of value, ADR 0030 amended by D1 and D2.
- **Model:** `Decisions.als` gains the register (refusal wins, a later decision that saw the former replaces it) and the
  gesture. Mutants: `LastWriterWins`, `AntedatedAccepted`, `RestoreByFolder` (restores what an earlier gesture trashed).
- **Tests:** module `protocol/policy`, no I/O: vectors, fuzzed decoder, fold in any order (rapid), caps and sealing.
  Budget: a gesture past it signs nothing; the 993rd op cannot delete and can still refuse; no op is signed after the
  1,024th; the answer says whether another administrator has ops left, sole administrator included. Nine administrators
  seal the journal before one has spent 1,024: the answer says « sealed » and names no other administrator (mutant
  `SealedOffersOther`); a gesture larger than what the journal has left signs nothing. TypeScript reference
  per the conformance rules. Benchmark of the fold at 8,192 decisions with distinct member frontiers. Gremlins ≥ 95 %.
- **Closed by:** Alice trashes, Bob removes Alice, the file stays trashed; the same with a suspension.

### FM1c-5 Decisions between devices
- **Specify:** carriage and budgets (ten points of `docs/protocol/README.md`), `.inkwell/policy/`, bridge kinds `Decide`
  and `Policy` with golden vectors.
- **To settle there:** ADR 0030 puts the journal on the trust channel with a new kind byte, but today's decoder
  answers an unknown kind with `ErrMalformed` (`protocol/trust/sync.go:208`), for which a caller drops the peer. A
  channel of its own, announced like the attestation-want channel, avoids this. Recommended; check older peers.
- **Model:** the replication pattern is `trust.Sync`'s; TLA+ only for what differs (decision before its node or its
  member op, crash between store and relay), with mutants.
- **Tests:** Go: loss, reorder, restart, a hostile peer's flood; the application gives `List` the journal's frontier
  (removing Alice in the running app carries her decisions in `Seen`); netsim: Alice decides, leaves, Bob learns from
  Carol.

### FM1c-6a Removal
- **Specify:** § 4.10.3 continued; FD-4 « Retrait » and « Règlement sans nœud » rewritten by D2; the erased node, with
  its line in § 4.10.1 « Sécurité »; a decision that finds a retired path by its node id (recorded since FM1c-2b); where
  a node of a trashed folder appears; ADR 0050 « Removal » aligned.
- **Model, the tree:** `Tree.als` gains trashed nodes and D2's order. Rooted, acyclic, no node under a trashed folder,
  no needless move. Mutants: `TrashSkippedBeforeCycles` (a cycle through a trashed folder never reaches the root),
  `ChildOfTrashToRoot` (the root instead of the nearest visible folder).
- **Model:** `Remove` in `FileDocs.tla` and `BlobArrival` splits into request, decision and erasure, arriving in any
  order. Mutants: `ErasedReleases` (« released » deletes), `ErasedDuringClaim` (a node erased from G during a claim
  removes the file), `ErasedRepublished` (discovery shares the unchanged file again), `RetiredForgetsNode` (erasure
  then decision: the file stays), `RemoveUndecided`, `RemoveChanged`, `RemoveBlobNotStored`, `HiddenByMove`,
  `RemovedRepublished`.
- **Kept bytes:** a trashed image stays in `SetReferenced`, so the store's 30-day cleaning never takes it.
- **Tests:** Vitest convergence of `materialize(index, policy)`; FM-08, FM-14 (forged), FM-17 (offline rename and
  delete); keystrokes kept for a file trashed meanwhile. Go: an edit injected between check and removal; a crash with
  the file parked puts it back, then the decision is replayed; a raw writer erases a node at each stage of a claim, the
  file stays; decision and erasure in both orders, same folder; nothing else removes a file, D2's exception aside.
  Netsim: three devices, one offline.

### FM1c-6b Restoration
- **Specify:** § 4.10.3, last part: a file comes back by « kept », by its gesture, or because the decision stopped
  standing; its folders come back with it (FM-11); its name if taken (FM-10, D6).
- **Model:** `Restore` and `Unstand` in both models. Mutants: `RestoredOldBytes`, `RestoredWithoutFolder`,
  `UnstandIgnored`, `RestoreOverwrites`.
- **Tests:** Vitest: a folder gesture restored while its ops still arrive; what an earlier gesture trashed stays. Go:
  back byte-equal, encoding and line endings included; never over a file made there since. Two devices: an administrator
  removed by someone who had not seen their decision, and the file comes back.

### FM1c-7 Deletion on screen
- Writer: « Demander la suppression », struck row, « Retirer la demande ». Administrator: one grouped
  question banner, « Mettre à la corbeille · Garder », naming who asked by D1's rule. Trash section, one line per
  gesture, « Restaurer », banner on an open trashed file; the four budget messages of D1 and their endings.
- **Tests:** e2e between two windows, reader included; a request forged in another's name shows its real author (mutant
  `ByFieldTrusted`); each budget message, with another administrator, with a sole one, alone in the project, and sealed;
  FM-18 in its deletion part only; walkthrough; short session with the owner, with FM1c-3's.
- **Closes the general e2e file leak** (`PROGRESS.md`, FM1a4): the five specs named in FM1c-8a trash their files through
  the application, by one helper. FM1a4 § 3 chose this over isolating each of them.

### FM1c-8b « Supprimer du projet » once erased
- The action joins FM1c-8a's notice and EXT-08's banner: D1's request, or the trash. No new rule, model or format.
- **Tests:** e2e, writer and administrator, file open and not open; a reader has no action.

### FM1c-9a The panel as a tree, and its keyboard
- Tree view keyboard [16], F2 and Delete, virtual list, compact folders and filter (F1, F2, F5 of the 2026-11-14 plan),
  drag to move. « Montrer dans les fichiers ». Nothing here publishes a file.
- **Tests:** FM-20 (1 000 files, name search under 50 ms), FM-21 (axe, keyboard only); walkthrough.

### FM1c-9b Adding and copying
- « Ajouter des fichiers… » and dropping from outside copy into the folder: discovery shares them, so no second way to
  publish. Copy, paste and « Dupliquer » (D6), files and folders. First check whether the webview can read files copied
  in another program; if not, paste covers the panel's own copies and the plan of the block says so.
- **Specify:** § 4.10.3, the `added` mark (D4, condition 9): who writes it, before the file appears; what it lifts, the
  trash half and a retired record of the same bytes, and nothing else; when it goes. Its field in the record and in
  the listing of files, golden and fuzzed. The block stays standard: the mark is local to one device and has one writer,
  so its mutants are code mutants; the plan of the block is reviewed before the freeze (principles, § 0).
- **Tests:** FM-02 (mixed files and a folder, bad names said); a duplicate holds the unsaved typing and is another
  document; pasted into a private folder, it is announced to nobody and has no mark.
- **Tests, the trash:** an image and a text in the trash, added again through the panel: shared, as new nodes. The same
  files copied back with the file browser: not shared, and said. Killed between mark, file and claim: still added on
  purpose, one node. A marked file changed before the pass is an ordinary found file. Mutants: `TrashedFoundAgain` (a
  found file comes back from the trash), `AddedMarkAfterFile` (a crash between the two forgets the gesture),
  `AddedMarkKept` (the mark outlives the claim: a later file put back from outside is shared).

### FM1c-10 to FM1c-13

- - **FM1c-10.** UX-FM1b2d-3, 5, 6, 7, 8 (4 to re-check); UX-FM1b5-4; UX-FM1b-4 (from FM1c-1), 5, 7, 8, 9, 10. One queue
  for toasts, one visible question; « partagé » only once sent; a replacement notice names the file as it is called now
  (plan FM1b-6c § 4).
- **FM1c-11.** UX-FM1b5-5, 6, 7, 8, 9; UX-FM1b6b-1; FM-19 (« Revenir » on a rename, a move or a deletion, and on an
  erased node, D2); preview of a past version (plan FM1b-5 § 6).
- **FM1c-12.** UX-FM1b5-10 with UX-E2E4d-3 (same cause); UX-FM1b6a-3, 5.
- **FM1c-13.** The question of design § 5.6. First check whether the pinned tinymist answers `willRenameFiles`;
  otherwise a parser of literals (ADR 0023).

UX-FM1b6a-4 (nothing opens the project search) belongs to **SR1**, which wires the search. It leaves FM1c.
If the panel of FM1c-3 or 7 touches one of these banners, it fixes that id there.

## 7. Risks

- **The journal is the largest new trust surface.** Three blocks, member list first, an independent review of the
  specification before each freeze, `security-auditor` on FM1c-5.
- [PT4] **« Sur accord » does not hold against a raw writer until PT4.** They cannot remove a file from a disk once
  FM1c-6a
  has landed, but they can erase its entry from G (D2, « Erased node »). `PROGRESS.md` lists PT4 after R1, so R1 ships
  with this residual, said in § 4.10.1 « Sécurité ». Before FM1c-6a, today's narrow deletion by « released » remains.
- **Trashed texts still count** in the 256 texts of ED-13: admission is the same on every device and only grows.
  Emptying the trash (FM1c-14) or DU1 frees them; FM1c-6a says so in the spec.
- **A new arrival briefly sees a deleted file.** G may come before the journal: the file is written, then removed.
  Nothing is lost. FM1c-5 measures it before adding any wait.
- **A writer may rename or move anything.** This is a writer's right, visible in the history and reversible; it never
  removes a file from the folders (D2), except by an invalid name, which ADR 0030 § 3 lists as « endommagé ». FM1c-2b
  tests that Go leaves the file on the disk in that case.
- **Requests as noise.** One `deletion` key per node and one grouped banner bound them.
- **The journal fills up for good.** Sealing it takes eight keys that were administrators, each spending its 1,024 ops
  of the 8,192. ADR 0030 accepts that a single former administrator can do it; the cap per author of spec § 4.4,
  which it does not mention, makes that false, and FM1c-4b corrects the ADR. Compaction is in FM1c-14.
- **A deletion is agreed with nobody else present.** A sole administrator decides alone, as ADR 0030 says.

## 8. For the owner

Nothing here is irreversible, public or a lost guarantee, so nothing blocks. Three visible choices are logged for
her: an outside rename is followed instead of proposed (D5); a file erased outside is put back (D5); in R1 the trash
only grows and the main document keeps its name (FM1c-14).

### Options for the owner

**R1 without deletion.** Only she may choose it: « supprimer (sur accord) » is a promise of U13 and of design § 5.6.

| | Keep deletion in R1 (this plan) | Move it after R1 |
|---|---|---|
| Blocks | 4a, 4b, 5, 6a, 6b, 7, 8b stay in R1 | They move after R1, except the part of 6a below |
| R1 files work | 22.5 days, 22.5 to 34 with the tail | 13 to 19 days, plus about half a day for that part |
| A file shared by mistake | Leaves every folder, and can be restored | Stays in every folder; nobody can withdraw it |
| AD1 and OI3, which also block R1 | Start 9 to 15.5 days later | Start sooner |

- **What stays in any case:** « released » keeps the file, and an erased node is said (D2). They need no journal.
- **What 9a and 9b lose,** since they come after 7 here: the Delete key and the trash section in the tree, and adding
  again an image that is in the trash, which cannot happen without a trash. The rest does not need 7.
- **Why the plan keeps it.** Every file found in the folder is shared by default since FM1a, so a mistake reaches
  everyone at once, and without deletion the only remedy is outside Inkwell. A file erased by hand would be put back
  (FM1c-8a) with no way to say « supprimer du projet ».

## Sources

Read on 2026-12-31, by direct reading of the page except [2] (abstract), [10] (search result only) and [14] (search
extract of the source file).

- [1] https://martin.kleppmann.com/2021/10/07/crdt-tree-move-operation.html (abstract)
- [2] https://arxiv.org/abs/2311.14007
- [3] https://automerge.org/docs/reference/under-the-hood/merge-rules/
- [4] https://github.com/inkandswitch/pushwork (README, « Document shapes »)
- [5] https://support.google.com/a/users/answer/12380484 (table of access levels, read again for the restore row)
- [6] https://doc.anytype.io/anytype/organize/deletion and
  https://doc.anytype.io/anytype/collaborate/collaboration (roles)
- [7] https://help.dropbox.com/delete-restore/recover-deleted-files-folders
- [8] https://github.com/logseq/docs/blob/master/db-version.md
- [9] https://zed.dev/docs/project-panel (« Limitations »)
- [10] https://forum.obsidian.md/t/113242 (« Obsidian Sync silently resurrects
  deleted/moved files when offline device reconnects »)
- [11] https://docs.syncthing.net/users/syncing.html (« Conflicting Changes »)
- [12] https://developer.gnome.org/hig/patterns/feedback/dialogs.html
- [13] https://developer.gnome.org/hig/patterns/feedback/toasts.html
- [14] https://code.googlesource.com/git/+/HEAD/diffcore-rename.c
- [15] https://man7.org/linux/man-pages/man2/rename.2.html
- [16] https://www.w3.org/WAI/ARIA/apg/patterns/treeview/
- [17] https://nvlpubs.nist.gov/nistpubs/specialpublications/nist.sp.800-185.pdf (§ 5, TupleHash)
- [18] https://forum.syncthing.net/t/file-renames-moves/20463 (rename detection by hash)
- [19] https://github.com/microsoft/vscode/pull/102627 (discussion: backups are found by the hash of the path)

In the repository: ADR 0023, 0030, 0031, 0034, 0047, 0048, 0050; `docs/protocol/spec.md` § 4.4,
4.10.1, 4.10.2, 14, 20.5;
`docs/architecture/spec.md` § 6.6; `docs/design/spec.md` § 4.16, 5.6; `docs/plans/2026-10-25-t11-interface.md` (B5);
`docs/plans/2026-11-14-ux-diff-versions-files.md` (F1 to F7).
