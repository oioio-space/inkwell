# FM1b-2d — a binary file replaced outside Inkwell is published unless it diverged (2026-12-15)

Rigour: **complete** (bytes written on several devices automatically; CLAUDE.md, rule 4). Origin: the UX walkthrough
of 2026-12-15 (`docs/ux/walkthrough-2026-12-15-fm1b-blobs.md`), majors UX-FM1b-1, UX-FM1b-2, UX-FM1b-6; decision:
`docs/autonomous-decisions.md`, choice 22. Blocks the merge of FM1b.

## 1. Need

Alice replaces `logo.png` with another image in her file manager. Nobody else touched it. Today Inkwell asks « Votre
fichier logo.png n'est pas la version du projet. Lequel garder ? » and shares nothing until she clicks. The text files
of the same folder are merged silently (W111). Bob gets the same question when he edits his copy before any other
version exists, which is untrue: there is nothing to choose between.

Cause, in the spec and in the code alike: ED-14 (spec §4.10.1, « Bandeau d'ED-14 ») lists « un fichier modifié hors
d'Inkwell que la projection ne peut pas fusionner » among the files that hold the path, and `judgeBlobLocked`
(`internal/project/blobstate.go:79`) says held as soon as the bytes on disk differ from the node **and** from the
record of the last write (`m.Files[rel]`, SHA-256). Two different cases end there:

| Bytes on disk | Node's `content` against the version this device last wrote or adopted at the path (its *base*) | Today | After |
|---|---|---|---|
| differ from the base | equal: G has not moved since | held, question | **published** as a replacement (BN-3), toast « logo.png mis à jour pour tout le monde » with « Annuler » |
| differ from the base | different: another version came | held, question | held, question (BN-5, unchanged) |
| equal to the base | different | written (BN-10) | unchanged |

This is the three-way rule of every file synchroniser: a conflict needs a change on both sides since the common base
(Syncthing renames a copy « only when a file has been modified on two devices simultaneously and the content actually
differs », judged by version vectors). One side alone is an edit, not a conflict. Asking anyway is a warning where an
undo is meant (Raskin) and trains people to click through (NN/g on confirmation dialogs).

## 2. Rules to amend (spec §4.10.1 and §4.10.2)

- **BN-11 (new) Replacement found on disk.** On a device that can write (ED-11), a file at the path of a well-formed
  blob node whose bytes differ from the node, while the node's `content` is still the *base* of the path, is published
  by the BN-3 replacement sequence (`PutBlob`, revendication libre, `content` rewritten, `SetReferenced`, settle), in
  the FD-3 pass, with its rules (one pass at a time, exclusion of FD-6, bound and quota of BN-6: a refused `PutBlob`
  leaves the file held, with the FD-8 banner). The *base* is the `content` this device last wrote at the path (BN-10)
  or published from it (BN-3, BN-6); it is recorded with the SHA-256 of the record, in the same write.
- **ED-14 amended.** « un fichier modifié hors d'Inkwell » holds the path only when its node's `content` is no longer
  its base (another version arrived), or on a device that cannot write.
- **Undo (« Annuler », 10 s toast).** Republishes the base as a new replacement (its bytes are in the store: they
  were the projection) and sets her edited file aside like « Prendre la leur » (local, excluded, `… (ma version)`):
  no byte is lost. After the toast, the history (ADR 0023: 30 days) is the way back.
- **Reader.** A reader never publishes (ED-11). Her edited copy stays held, and the banner has one action, « Reprendre
  la version du projet » (the TakeTheirs branch), with the sentence « Vous ne pouvez que lire ce projet : votre
  modification de logo.png n'est pas partagée. » The two-choice question is never shown to a reader.
- **Banner wording (UX-FM1b-2).** The question of a real divergence says what each button does:
  « Garder le mien (le partager avec tout le monde) » and « Garder celui reçu (le mien est mis de côté) »; the primary
  style goes to neither (Adwaita: no default on a destructive choice).

Two devices that both edit outside before either sees the other do two concurrent replacements: BN-5, unchanged (the
loser gets the question, which is now true).

## 3. Model (step 1)

Extend `BlobArrival.tla` (agent `formal-modeler`): a variable `base[d]`; the outside edit splits into the published
branch and the held branch by the rule above; undo as an action. Properties: `NeverOverOutsideEdit` (kept),
`QuestionOnlyOnDivergence` (a held outside edit implies `content ≠ base` or a reader), `EditReachesAll` (liveness: a
writer's edit on an unmoved node becomes the node's `content`), `UndoLosesNothing`. Mutants at least: publish on
divergence, hold without divergence, base not updated on a write, base updated before the write lands, undo
dropping her bytes, reader publishing.

## 4. Gate `gates/FM1b-2d.toml` (frozen before the code)

Named Go tests in `internal/project` (judge with base, base recorded with the write, reader) and `internal/app`
(the FD-3 pass publishes, refused `PutBlob` stays held, undo); Vitest for the banner kinds and the toast; e2e
`fm1b.spec.ts` FM1b2-E2E-4 (Alice replaces her own logo: Bob gets it with no banner on either side) and FM1b2-E2E-5
(undo), Chromium; `mise run formal` with the new mutants; netsim scenario 8 `blobs` unchanged (regression);
`simplify-report`. Candidate GitHub run as in FM1b-2c.

FM1b-2c's FM1b2-E2E-2 and E2E-3 click « Garder ma version » after Alice replaces her own file: they prove the behaviour
this block removes. FM1b-2c's gate (superseded by gates/FM1b-2c2.toml, the owner's decision of 2026-12-15) runs first, on its own tree (its manifest records that tree); FM1b-2d then rewrites
E2E-2 (no banner on either side, Bob gets the bytes) and E2E-3 (a real divergence: Bob edits while offline from the
node's new version, so the question is true), and its gate names them. FM1b-2c's gate is not run again after that.

## 5. Sources

- Syncthing, « Understanding Synchronization », conflicting changes: https://docs.syncthing.net/users/syncing
- Syncthing forum, version vectors and conflicts: https://forum.syncthing.net/t/version-vector/14594
- A. Raskin, « Never Use a Warning When you Mean Undo », A List Apart:
  https://alistapart.com/article/neveruseawarning
- NN/g, « Confirmation Dialogs Can Prevent User Errors (If Not Overused) »:
  https://www.nngroup.com/articles/confirmation-dialog/
