# FM1b-5 — a binary file's earlier versions on screen, and the person whose version was replaced is told (2026-12-15)

Rigour: **complete, narrow** (PROGRESS says standard; raised here, to record in `docs/autonomous-decisions.md`). Going
back to an earlier version is a person's act, but it writes `content` in G, which is shared and which other writers
can change at the same time. That is "état entre pairs" (engineering-principles §0). The concrete failures are:
(1) a lost update, where a version newer than the one she saw is overwritten (the `UndoOverOther` of FM1b-2d);
(2) G names bytes that nobody holds, because the store dropped them between the list and the click; (3) her device
republishes a forged size it read from history, and the fault is then blamed on her (BN-9). The spec, the model and
the write rule are complete tier. The list, the toast and the activity line are standard tier. Origin:
`docs/ux/walkthrough-2026-12-15-fm1b2d.md` UX-FM1b2d-1 (major) and -2. Blocks R1.

## 1. Need and prior art

After the 10 s « Annuler », nothing on screen brings back an earlier `logo.png`. « Relire › Historique » only knows
text documents. A colleague's « Garder le mien » silently replaces Alice's published version. Her bytes are still in
her store, kept 30 days once unreferenced (`internal/blob/gc.go`, `UnreferencedTTL`; ADR 0023), and every earlier
`content` is still in G's history. The problem is the screen, not the data.

How others handle it:
- OneDrive: file › « Historique des versions », with date, author and size per version; « Restaurer » makes the version
  current and keeps the replaced one in the list.
- Dropbox: file › « Historique des versions », preview, « Restaurer », 30 days on the basic plans.
- Google Drive: « Gérer les versions »; a version may go after 30 days or 100 newer versions unless marked « Conserver
  définitivement ».
- Nextcloud: a « Versions » tab in the file's side panel, one-click restore, thinning over time (staggered).
- Syncthing: versions only the files a *remote* change replaced, locally in `.stversions`. That is our case 2.
- NN/g user control and freedom: an undo toast handles the small, frequent slips, and a history reached from a menu
  handles the rest.
- Inkwell's own rule (design spec §4.22): « restaurer **ajoute** une version ». TO-1 asks for a way back that lasts
  after the toast.

What we change from that prior art:
- Restore is a **guarded** write. It writes only if the version on screen is still the current one. Drive and Dropbox
  are last-writer-wins at the server; we have no server.
- Restore is offered only for bytes **this device holds and keeps alive before G names them**. That is BN-3's order:
  bytes first, then G.
- We do not drop a « (ma version) » copy beside the file, as the walkthrough's alternative proposed. It clutters the
  folder, and Syncthing hides its copies for that reason. The store already holds the bytes, and the list reaches them.

## 2. Rules (spec §4.10.2, after BN-11; BN-11's last sentence points to BN-13)

- **BN-12 A blob node's versions.** The versions are every well-formed `content` value (BN-4) written to the node in
  G's history: its creation, its replacements, and the losing concurrent values.
  - Order: newest first, by operation order (counter, then actor: the order Automerge uses to pick the winner). The
    change's `time` is never used for ordering. It is written by the author and is shown as a date only.
  - Author: the device of the op's actor, through `authorActor` and `DeviceClaim`; « quelqu'un » when unknown.
  - Bound: the last 256 per node. Malformed values are ignored.
  - Derivation: read incrementally, each change of G decoded once. This extends `workspace/urlHistory.ts`; it does not
    add a second decoder.
- **BN-13 Going back to a version.**
  - Who and when: only a device that can write (ED-11). Only for a version whose bytes its store holds. Never while
    the path is held under the ED-14 banner; that question comes first.
  - Sequence, in BN-3's order:
    1. `ReviveBlob(hash)`: Go confirms the blob is in the store, marks it referenced for 1 h (`recent`, as `PutBlob`
       does) and returns its stored size. A missing blob writes nothing, and the version is shown « Pas sur cet
       appareil ».
    2. One change of G rewrites `content` to `blake3:<hash>:<stored size>`, **only if the winning `content` is still
       the one the list showed** (the whole value, hash and size, not the hash alone). Otherwise nothing is written and the list refreshes.
       The size always comes from the store, never from the historical string.
    3. `SetReferenced` follows from G.
  - Afterwards: BN-10 writes the copy, so Inkwell's own copy is replaced and the replaced version stays in the list.
    A toast offers « Annuler » for 10 s. Annuler is the same rule, back to the version just replaced, guarded the same
    way.
  - Concurrency: a concurrent replacement is BN-5 / BN-5a, unchanged.
- **BN-14 Replacement notice.** On an update of G after the first read (the first read is the stored G at start-up),
  for each blob node whose winner changed to a version another device wrote:
  - The « Activité » list always gets a line, « Bob a remplacé logo.png ».
  - She also gets a toast if the replaced winner was written by **this** device and the path is not held. Text: « Bob a
    remplacé votre version de logo.png », with the action « Versions précédentes ».
  - At most one toast per update; for several files: « 3 de vos fichiers ont été remplacés », with the action « Voir
    l'activité ».
  - When the path is held, the banner already tells her, so there is no toast.
- **Design spec TO-1**: a new row, « fichier binaire remplacé (dans ou hors d'Inkwell) | Relire › Historique du
  fichier › « Revenir à cette version » ».

## 3. Model (`docs/protocol/tla/BlobArrival.tla`; new config `BlobArrivalRestore.cfg`, `MaxRestores = 1`)

New actions:
- `RestorePick(c)`: the person sees the current version (`shown' = hash`) and picks a stored `c ≠ hash`.
- `RestoreWrite`: when `canWrite`, `hash = shown` and `Stored(c)`, it sets `hash' = c`, `forged' = FALSE`,
  `writer' = Self`, `ownVal' = c`, `ownLive' = TRUE` and `done' = DueAgain(path)`. The disk is untouched; BN-10 writes
  the copy.
- `Collect(c)` (environment): the store drops a version that is not current and not revived.

New properties:
- `OwnWriteHeld`: every value R writes is `Stored` at its write.
- `OwnWriteTrueSize`: R never writes a forged size.

Existing properties that must still hold: `PublishOnlyUnmoved`, `ReaderNeverPublishes`, `NeverOverOutsideEdit`,
`ConcurrentLoserAsked`.

Mutants, each to be killed:

| Mutant | What it removes or adds |
|---|---|
| `RestoreOverOther` | removes the guard |
| `RestoreUnrevived` | `Collect` can still take `c` between pick and write |
| `RestoreByReader` | lets a reader restore |
| `RestoreHistoricSize` | copies the historical forged flag |
| `RestoreWritesDisk` | writes the disk directly |

Each has a twin in TS or Go, on the line where the rule lives.

## 4. UI (existing places only; wording in French)

- **Row menu.** « Actions de logo.png » gets « Versions précédentes » (binary files only). It opens the file, as an
  image opens today, and opens « Relire › Historique ».
- **Historique panel.** When the current file is binary, the panel shows `BlobVersions.svelte` in place of the text
  frise. It is the same listbox pattern, keyboard and `ROW_HEIGHT`.
  - Each row reads « Bob · 14 déc., 10:42 · 6 ko » (the kilooctet symbol GNOME Files uses in French, from Intl). The current version is marked « Actuelle », her own « Vous ».
  - A version not held here reads « Pas sur cet appareil » and has no action.
  - The action reuses the text history's verb, « Revenir à cette version » (`history.revert`). For a reader it is
    disabled with `history.readonly`. There is no confirmation dialog: the act is undone by the toast and by the list.
- **After going back.** Toast « logo.png : version précédente reprise », with « Annuler ». It says nothing about
  « pour tout le monde », whose truth by state is UX-FM1b2d-3 (FM1c).
- **For the replaced person.** The BN-14 toast and « Activité » line. The toast's action opens the same view.
- **Speed (W111).** The list is pure derivation plus one `BlobsHeld(≤ 256 hashes)` call.
  - Budgets, measured in e2e: list ≤ 200 ms after the click, restore toast ≤ 300 ms, the other disk ≤ 1 s on loopback.

## 5. Gates (three, as for FM1b-2d2 / 2d3 / 2e; G-1 ≤ 45 min each, caps measured before the freeze)

FM1b-5a below did not fit G-1 whole (about 3600 s of caps): its webview half (vitest, code mutants, types) is
`gates/FM1b-5a2.toml`, as FM1b-2d3 was for FM1b-2d2.

**FM1b-5a: spec, model, code and mutants.**

| Criterion | Content |
|---|---|
| pregate | — |
| spec | BN-12–14, CHANGES, TO-1 row |
| tla | existing 45 verdicts + Restore config + 5 mutants; cap 1000 s (the 45 runs take 438–480 s) |
| go-named | see below |
| go-mutants | `internal/app`, `internal/bridge` |
| vitest | see below |
| code-mutants | the TS twins |
| old-mutants guards | FM1b-2b/2d catalogues |
| types, old-anchors, simplify-report | — |

Go named tests:
- `TestReviveBlobHeldMarksRecent`
- `TestReviveBlobMissing`
- `TestReviveSurvivesGCPass`
- `TestBlobsHeldBounded`
- `TestRestoreABARewrites`: versions A→B→A; the copy is written again
- wire vectors « revive blob » and « blobs held »

Vitest ids FM1b5-1…:
- version order and bound, malformed values ignored, losing value listed, author mapping;
- the guarded write refused over a newer version;
- size taken from the store;
- reader: list without the action;
- the notice: toast only on a live update, only for her replaced winner, not when held; one toast per batch; activity
  line.

**FM1b-5b: end to end.** It uses the `frontend/e2e/fm1b.spec.ts` rig.

| Test | Scenario |
|---|---|
| FM1b5-E2E-1 | Alice replaces twice and the toast ends. She opens « Versions précédentes » from the row menu and sees 3 rows. She goes back to the first: Bob's disk matches byte for byte. Then « Annuler ». |
| FM1b5-E2E-2 | Concurrent case: whichever device lost (last writer wins, either can) chooses « Garder le mien ». The other gets « … a remplacé votre version… », follows the action and goes back to its own bytes; both disks end equal to them. |
| FM1b5-E2E-3 | Bob as reader: the list is shown with no action. |

Also in this gate:
- netsim scenario 8 `blobs`, impaired (PC1b);
- the GitHub candidate run;
- simplify-report.

After it: the `ux-tester` walkthrough, and the owner session on the R1 line.

## 6. Out of scope

| Item | Goes to |
|---|---|
| Preview of a past version (needs reading store bytes into the viewer) | FM1c, with the file manager |
| UX-FM1b2d-3…8 | FM1c |
| Fetching a past version from a colleague | new block FM1d (to register) |
| Retention that thins versions over time, like Syncthing and Nextcloud, beyond the flat 30 days | FM1d |
| Text files | unchanged; they already have the text history |

Fetching a past version from a colleague changes §8.1 « Service ». Today only referenced blobs are served, so serving
G's recent past versions is a protocol and confidentiality change and needs its own complete block.

Sources:
- [OneDrive: restore a previous version](https://support.microsoft.com/en-us/office/restore-a-previous-version-of-a-file-stored-in-onedrive-159cad6d-d76e-4981-88ef-de6e96c93893)
- [Dropbox: recover older versions](https://help.dropbox.com/delete-restore/recover-older-versions)
- [Google Drive: check activity and file versions](https://support.google.com/drive/answer/2409045)
- [Nextcloud: version control](https://docs.nextcloud.com/server/stable/user_manual/en/files/version_control.html)
- [Nextcloud: file versioning and aging (admin)](https://docs.nextcloud.com/server/stable/admin_manual/configuration_files/file_versioning.html)
- [Syncthing: file versioning](https://docs.syncthing.net/users/versioning)
- [NN/g: user control and freedom](https://www.nngroup.com/articles/user-control-and-freedom/)
- [LogRocket: reversible actions (undo vs. history)](https://blog.logrocket.com/ux-design/ux-reversible-actions-framework/)
- [GNOME Déjà Dup: restore](https://help.gnome.org/deja-dup/restore-full.html)
- Automerge 3.5.0 `implementation.js:418`: the change time defaults to `Date.now()/1000`.
