# R1 owner session, 2026-12-31, 13:10 to 14:30: record

Plan: [2026-12-31-r1-owner-session-plan.md](2026-12-31-r1-owner-session-plan.md). `main` 56affec2, the installed `.rpm` on
Fedora 45 (Alice, Bob, Carol, one PC), the `.deb` in the Ubuntu 24.04.5 VM. The integrator ran every shell gesture; the
owner only used the windows. The owner dictated most answers; quotes are corrected for dictation only.

## User session

**Verdict (owner, 14:29):** « J'accepte globalement tout ; il faudra juste, dans l'ensemble, améliorer la prédiction
d'écriture et l'aide à l'écriture. Il faudra aussi améliorer globalement l'UX/UI design. » Accepted on substance; a second
session follows UX1.

| Wave | Result | SEQ |
|---|---|---|
| 1 Join nearby | 1.3 « no » at first (a typing slip read as another word), then all walked; Carol refused | 6 |
| 2 Files of the folder | walked; 2.8 works (fixed by FM1a5, 44e6459c), against the plan's « known before » | not given |
| 3 Image and versions | walked, except 3.6 (undo of a version) and 3.7, not confirmed; the undo toast was missed twice, seen when announced | not given |
| 4 Both apart | walked; 4.6 stale preview (defect); 4.7 « no » (« Relire » not found) | not given |
| 5 Table, note, outside edit, problems | walked; which button the owner expected at 5.5 was not said | not given |
| 6 Two installs | joined by invitation, words both ways | 6 |

Not done: SUS and UEQ-S, screenshots (none taken), a SEQ for waves 2 to 5. Two physical devices: not walked (plan).

## Findings

| # | Finding | Evidence | Goes to |
|---|---|---|---|
| 1 | « Garder celui reçu » replaces `logo.png` on disk, the preview keeps the old image until the next keystroke (severity 3) | both files blue at 13:48:30, preview yellow at 13:49, blue after a space | SES1 |
| 2 | Completion leaves an extra quote after `"logo`, and adds « () » after `include`; the cursor should land between useful parentheses | owner; `extension.ts` uses `textEdit.newText` without its range (read, not replayed) | SES1, then WH1 |
| 3 | « startegy » is read as « start » (four-letter prefix); the message accuses the device (severity 3) | accessibility tree at 13:14 | SES1 |
| 4 | A double click or a gesture enlarged the whole interface | owner; cause not proven | SES1 |
| 5 | « Ne pas synchroniser » on a shared file stops nothing | owner; IG-5, ADR 0050 | FM1c-15 (W121) |
| 6 | Two heading levels chosen apart: the one kept is not explained | owner | X04c (W122) |
| 7 | Two people linked through a third do not see each other; counts disagree (3 and 2); « Personne 12D3 » | `tcpdump` in the VM: 254 packets in 40 s, all with Alice | PEO2 (W123) |
| 8 | An error from a charter must point at the calling line first; one gesture back to the last good version | owner, from VS Code | ERR2 (W125) |
| 9 | A kept version should sit under its file in the list | owner | FM1c-9a (W126) |
| 10 | Delete entries of the version history | owner | FM1c-14, after R1 (W127) |
| 11 | No preview for Markdown files | owner | EF1 (W128) |
| 12 | Share dialog and the four words, half-screen layout, undo toast at the bottom, « Relire », errors beside the history, name tag over the text, bottom of the table view, no menu on `main.typ` | owner | UX1, FM1c-12, FM1c-3 (W129) |
| 13 | Copy and paste with Excel or another spreadsheet | asked, not tried | SH1 (W130) |
| 14 | `data.csv` has CRLF at Alice's and LF at Bob's, same cells | files at 13:57 | SH1, to check against the spec |
