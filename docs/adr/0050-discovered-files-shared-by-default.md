---
status: accepted
date: 2026-12-12
decision-makers: [Mathieu]
---

# Files found in the project folder are shared by default, with a per-device opt-out

## Context and problem

ED1 (ADR 0047, spec §4.10.1) publishes a text file only on its first local change (ED-2, ED-3). A file that nobody
edits is never in the index `G`, so no peer admits, lists, projects or compiles it. The defect is measured: SHEET-MU-01
and 01b fail when run alone (Bob never receives the untouched `sheet.csv`), and an included chapter that nobody
modified is « introuvable » at the other person (UX-1-1, UX-4-1). Plan: `docs/plans/2026-12-12-fm1a-discovered-files.md`
(§1 cause, §3 design, §4 rules FD-1 to FD-12, §10 decisions).

The person expects a shared project folder to behave like a synced folder (user's decision, 2026-12-12,
`docs/design/decisions-utilisatrice.md`): inviting someone to the project is the explicit gesture that covers the whole
folder (principle 10 of `docs/ux-principles.md`). ADR 0047's consequences and §4.10.1's privacy statement (« un fichier
seulement ouvert ne quitte jamais l'appareil ») were written for the opt-in trigger and must be amended.

## Decision drivers

- A file in the folder reaches every peer even if nobody opens or edits it, including a peer that joins later.
- No duplicate and no election: two devices that find the same file converge on one document (ADR 0047, ED-1).
- What a person keeps private stays on her device, and she can see what is not shared and why; nothing is dropped
  silently.
- One rule per thing: the opt-out is the personal layer of the existing « non synchronisé » rule (architecture spec
  §6.9, IG-1 to IG-6; design spec §4.42), not a second mechanism.
- No change to any message between peers, and no new attack class under fully Byzantine writers.

## Considered options

1. **Opt-in on first edit** (ED1 today). Git's model: nothing is shared until `git add`. It is what failed the person
   (UX-1-1) and the acceptance test.
2. **Announce, then share**: a gesture per found file before it leaves the device. Rejected by the user: a gesture per
   file for what the invitation already says.
3. **Review the folder at invitation**: a list of files to confirm when inviting. Rejected by the user with option 2
   (`docs/design/decisions-utilisatrice.md`, 2026-12-12).
4. **Shared at discovery, opt-out per device** (chosen). Syncthing and Dropbox sync every file of the folder except an
   ignore set that is never sent to other devices (`.stignore` « will never be synced to other devices »; Dropbox's
   `com.dropbox.ignored` attribute is set on the local file). ADR 0047's deterministic genesis makes it cheap: the same
   path and bytes give the same document and node on every device, so concurrent discovery is idempotent; different
   bytes at one path become ED-14 homonyms, losslessly.

Dropbox deletes an already-synced file from the server and the other devices when it becomes ignored. Inkwell does not
follow it there: IG-1 and IG-5 never withdraw an admitted document (« cela ne retire pas les copies déjà reçues »), so
opting out a shared file is refused.

## Decision

Option 4, as rules FD-1 to FD-12 of spec §4.10.1 (« Fichiers trouvés »):

- **Discovery.** A writer (`!locked()`, ED-11) publishes every discoverable file of its folder (FD-1) by the same
  sequence as a first edit (ED-3: claim, node, attestation), on events only, with no periodic timer (FD-3). The claim
  is made with `free`: under the lock that records projections (`p.mu`), Go refuses a path it already owns and a path
  its opt-out store covers, so the opt-out check and the claim are one atomic operation (FD-4).
- **A refused or abandoned publication leaves nothing** (FD-4, FD-6). Go also refuses a missing file and a retired
  path whose bytes are unchanged. A refused discovery is not retried by a merge (the next pass starts from the disk);
  a first edit refused for a change keeps ED1's merge and retry. Every unpublished document an abandoned or refused
  publication, an opt-out or a set-aside leaves behind a file goes back to it: one holding only its genesis is dropped
  with nothing written; otherwise the disk's current bytes are merged in first (ED-8) and Go writes the result under
  ED-7's hash check against those bytes, again if the file changed meanwhile; then the document leaves the repo (review
  round 2). After a crash, an unpublished document holding keystrokes (no claim of it reached Go) starts its
  publication again as a first edit if the file is hers, not owned and not opted out, and otherwise goes back to it.
- **Only an interrupted publication is resumed** (FD-4). Go keeps every claim of the sequence (first edit or
  discovery) « pending » in the path's ownership record until the webview reports the ED-3 attestation; Go keeps
  nothing of the attestation per path today. The record holds the claimed genesis's `documentId` in a durable field,
  `claimedDoc`, which only settling clears (the sync point is rewritten by every projection). Before the webview writes
  the node, Go marks the claim « node written » (write-ahead), and the node write never writes a node `G` shows
  removed. A pending claim is resumed by `claimedDoc`, never by the path, and without reading `G`'s history (its saves
  are debounced, so a crash may lose a node written then removed): node in `G`, it attests; claim not marked, it
  writes the node, then attests; marked and absent, it never writes it again and the claim settles with no node. Then
  Go releases the path as a removal does only if this device wrote the node and then sees it removed, and otherwise
  retires it: no longer owned, its recorded bytes kept, never published again while the file keeps them. A file whose
  node this device never wrote is never deleted by a removal, whichever order the race takes (review round 2).
- **Removal** (FM1c, as the model reads it): Go releases the node's path except a claim in flight; an unchanged file is
  deleted, a file she changed since stays, unowned, and is published as a new file. A file with the bytes of a removed
  node's genesis is never discovered again (FD-1, condition 9).
- **Opt-out, per device** (FD-6, IG-2's personal layer). « Ne pas synchroniser » is stored by Go on this device as
  anchored gitignore lines (IG-3), never sent; peers learn nothing. A file not yet shared is then never imported and
  never overwritten (IG-5), and it is never bound to an Automerge document: its view reads the disk, read-only, with
  « Resynchroniser » (privacy is structural: at the same bytes its genesis's document is a peer's node's). The opt-out
  waits for a publication of that file in flight, never aborts it, and then, before the rule, writes the text of the
  file's unpublished documents to her file and removes them from the repo. Rules match after separators become `/`
  and both sides are case-folded (`CollisionKey`); one Go predicate, `excluded`, holds the store and IG-4's built-ins
  for `List`, the free claim and `ApplyTree`, and the tree never materializes a node at a covered path (the suffixed
  name instead; with no free name under a folder rule, the node stays in `G` with no file on this device, listed in
  FD-8's banner « dans un dossier non synchronisé », with « Resynchroniser »). A rule holds while the file keeps its
  path: an outside rename leaves it behind, which the toast says. « Resynchroniser » lifts every rule of this device
  that covers the file or folder (its own and each folder's above; a rule that does not cover it stays), asking first
  when a folder rule would share files, then runs a pass; the ordinary rules then apply (same bytes as a node at its
  nominal path: adopted in place, Go unbinding the suffixed path and deleting the suffixed copy under ED-7's hash check;
  different bytes: an ED-14 homonym; no node: discovered). A shared file cannot be opted out (IG-5's text); the trash is
  the only removal. A file the compilation uses cannot be opted out (IG-4's text). A folder rule covers the folder's
  files not yet shared and those created later; its shared files keep syncing, IG-5's text says so with their count, and
  the « N fichiers concernés » preview (design §4.42) comes before the rule is set.
  Built-in exclusions are IG-4's defaults, declared output folders included. Opted-out and built-in-excluded files
  carry the `cloud-off` mark. Dot-files stay unlisted and unshared, as today.
- **Privacy over adoption** (FD-6). An opted-out file is never adopted in place, even when its bytes are a peer's
  node's genesis: the node is projected under its suffixed name.
- **Set aside means opted out** (FD-7). ED-14's `SetAside`, on her file never adopted (not owned), opts out the aside
  name in the same Go operation; the rule moves with the file (IG-5's rename semantics) and no longer covers the
  original path; the aside file's unpublished documents go back to it first. A claimed file the swap moves stays
  shared, and Go refuses that swap while the file's claim is in flight.
- **Bounds stay ED-13's** (FD-8). No reserve: listing order chooses what this device publishes, until 256 text nodes
  or 8 Mi loaded characters; admission across devices stays ED-4's, by node id. One banner lists every file this device
  does not share, with its reason; a file left out for a bound, its size, its type or its name carries no row mark. A
  claim whose node lands past ED-13 because `G` grew meanwhile settles; the node follows ED-13, and the banner lists
  the file under « past a bound ».
- **Never over a node** (FD-9): a path that a text node of `G` already holds is never discovered.
- **Watcher** (FD-12): Go reports listing changes, never content (a size or date change of a file it does not own
  included), and an overflow or a folder past `MaxWatchedDirs`
  causes one full pass instead of stopping the watcher. `MaxWatchedDirs` is a local resource bound in
  `internal/project`, not a protocol bound (no spec §16 row); its value is measured at the gate step.

### Amendments

- **ADR 0047, Consequences.** Add as « Bad »: every non-hidden, non-excluded text file of the folder is published
  without a gesture; a stray private file is shared at once unless it is hidden or covered by an opt-out set in
  advance. Add as « Good »: an untouched file reaches every peer, joiners included. The genesis, anchor, admission and
  G12 exception are unchanged.
- **ED-14 (plan ED1, spec §4.10.1).** An opted-out file is the only exception to « her file at that path whose bytes
  are the node's genesis is that document: it is re-adopted in place » (`NoDuplicateCopy`): privacy wins, and the
  peer's node is shown suffixed. The `FileDocs` model carries the exception (`InPlace` gains « not opted out »).
- **Spec §4.10.1.**
  - « Publication (ED-2, ED-3) » now has two triggers, the first local change and discovery, through one sequence.
  - The privacy bullet becomes FD-11: « un fichier caché, exclu (« Ne pas synchroniser ») ou mis de côté ne quitte
    jamais l'appareil tant qu'il garde son chemin ; ouvrir n'ajoute rien ».
  - ED-2 keeps its meaning: opening alone still publishes nothing.

### Consequences

- Good: a file in the folder reaches every peer and every joiner, with no gesture; SHEET-MU-01 and UX-1-1 are fixed at
  the cause.
- Good: no message changes; a device without FM1a reads discovered nodes as any other node (ED-4).
- Good: one opt-out rule for the whole product (IG layer), already reviewed; its stored format is the final one (no
  migration when AD-90 brings pattern editing).
- Bad: a non-hidden private file put in the folder is shared at once; mitigations are dot-files, folder rules set in
  advance and the « not shared » banner (plan §9, risk 1).
- Bad: a stale `G` after offline work turns different bytes at one path into homonyms with a banner (ED-14), more
  often than with the opt-in trigger.
- Bad: up to 256 genesis builds and claims in one startup pass (bounded by ED-13; measured by FM1a-B1).
- Neutral: an opted-out file is read-only, and no document stands behind it, because project files are written only
  through the CRDT (ED1 §1) and its genesis's document may be a peer's node's.
- Bad: a crash between Go's « node written » mark and the node write retires the file: it stays unshared until its
  bytes change, and the banner lists it. Writing it again could undo a removal its `G` forgot.
- Bad: under a folder rule that covers a name and all its suffixes, a peer's node has no file on this device; only the
  banner shows it (review round 2).
- Neutral: « Prendre la leur » on her claimed file waits until the claim settles (after a crash, until its
  resumption).

### Confirmation

- Spec §4.10.1, rules FD-1 to FD-12, and the CHANGES.md entry « Bloc FM1a ».
- TLA+ `FileDocs` extended (README « FileDocs, block FM1a »): `Discover`, `ClaimFree`, `Mark`, `Resume`, `Recover`,
  `OptOut`, `DeleteOwn`, `Remove`, folder rules (`FolderDevs`); invariants `OptOutNotShared`, `OptOutWaits`, `PrivateStays`, `AsideOptedOut`,
  `DiscoveredWasHers`, `NoAutoHomonym`, `RemovalStays`; its configurations, mutants and witnesses are listed there.
- Vitest FM1a-T1 to T12 and the property FM1a-P1; Go tests of the `free` claim, the opt-out store and the watcher; e2e
  FM1a-E2E-1 to 5 and SHEET-MU-01 run alone.
- Gate `gates/FM1a.toml`, whose `spec` criterion requires this ADR and FD-11's sentence in §4.10.1.

## More information

- Amends ADR 0047 (Consequences), ED-14's in-place adoption (one exception) and spec §4.10.1 (publication, privacy).
  Builds on architecture spec §6.9 (IG-1 to IG-6) and design spec §4.42; the rules screen, « Pour tout le projet » and pattern editing stay with AD-90 and PD-1.
- Sources:
  - Syncthing, « Understanding Synchronization »: https://docs.syncthing.net/users/syncing.html
  - Syncthing, « Ignoring Files » (`.stignore` is never synced): https://docs.syncthing.net/users/ignoring.html
  - Syncthing forum, « Ignore patterns are not shared between devices »:
    https://forum.syncthing.net/t/ignore-patterns-are-not-shared-between-devices/20000
  - Dropbox, ignored files (a local file attribute; un-ignoring merges or keeps a conflicted copy):
    https://help.dropbox.com/sync/ignored-files
- Re-examine when PD-1 brings the project layer of the rules (IG-2), or if the « not shared » banner shows that people
  share private files by mistake.
