# FM1c-1 — UX walkthrough (2026-12-31)

A file on its way, seen by two or three real instances of `bin/inkwell-server` (witness tree `d861927a`), driven by
Playwright from `~/nc-scratch/fm1c1-ux/` under `scripts/scratch.sh --app`. Alice sends at 512 KiB/s
(`INKWELL_TEST_BULK_RATE`); quota 6 MiB (`INKWELL_TEST_PROJECT_QUOTA`) for scenarios 3 to 6. Scenarios were walked
before reading the spec; §4.16.1 (AR-1..AR-10) was read afterwards. No product code, test or spec was changed.
The screenshots named below (20 `.png`) are kept outside the repository, in the integrator's archive
`inkwell-archive/2026-12-31/FM1c-1-walk/shots/`, as the earlier walkthroughs did.

## Severity 3 (major) — fix before release

### UX-FM1c1-1 — a file on its way cannot be opened: click and Enter do nothing (AR-7) [done]
- **Repro:** Karim has `main.typ` (or a picture) open; Alice adds a file; while its row shows the bar (or
  « En attente… », « En pause »), click the row, or focus it and press Enter.
- **Seen:** the header and the view do not change (`main.typ` stays). No message. Enter moves the focus into the
  current editor. Reproduced in receiving (leger.png, rapport.pdf, arrive.png), waiting (plan-c.png) and paused
  (q2.png). The row has no « … » menu either, so the versions list of a never-received file cannot be reached.
- **Expected (AR-7):** the file opens and says « Réception… 42 % » or the waiting sentence.
- **Screenshot:** `ux1-click-arriving.png`.
- **Note:** the versions list of a file that already has an older copy is right (« Réception… 50 % »,
  `s1-versions.png`).
- **e2e to write** (`frontend/e2e/ux/UX-FM1c1-1.spec.ts`): Alice adds a 4 MiB PDF; on Bob click its row while the
  progressbar is there; assert the heading area names the file and the main view shows « Réception… » with a
  percentage; same with Enter.
- **Suspected fix:** `ui/shell/Sidebar.svelte` calls `onOpen(path)` for these rows too (l. 155), and `ImageView` and
  `FileCard` already render `ArrivalStanding`; so the open path most likely drops a path that has no file yet. To
  confirm.

### UX-FM1c1-2 — « Impossible d'écrire sur ce disque » never heals without a restart [done]
- **Repro:** `chmod 500` on Karim's project folder; Alice adds a picture; wait for the message; `chmod 700`.
- **Seen:** row and status bar say it clearly (good), but about 80 s after the folder is writable again, and after
  another tree change (a new `note.txt` arrived fine), the file is still not written and the message stays. The header
  stays « Pas encore à jour ». Quitting and restarting Karim's app wrote it at once.
- **Expected:** the write is retried (timer with backoff, or at the next tree change), or the line offers
  « Réessayer ». A person who frees disk space has no way to know that a restart is needed.
- **Screenshot:** `ux2-write-error.png`.
- **e2e to write:** same steps; after `chmod 700`, add another file and assert that the row's sentence disappears and
  the file exists on disk.
- **Suspected fix:** retry of failed copies on the Go side (not inspected).

## Severity 2 (minor) — fix in the wave

### UX-FM1c1-3 — forced colours: the progress bar disappears [done]
- **Seen:** track and fill are backgrounds only; in forced colours nothing is drawn, at 1100 px and at 200 %. The
  percentage text remains (`ux3-forced-colors.png`).
- **Expected:** a visible bar (WCAG 1.4.11).
- **e2e:** `emulateMedia({forcedColors:"active"})`, during an arrival assert the track has a border and the fill a
  colour different from `Canvas`.
- **Suspected fix:** `@media (forced-colors: active)` on `.track` (border `CanvasText`) and `.fill`
  (`forced-color-adjust: none; background: Highlight`) in `Sidebar.svelte`, as `theme/adwaita.css` l. 69 does for
  buttons.

### UX-FM1c1-4 — the open picture shows the old version with no word about the new one [done]
- **Repro:** Karim looks at `photo.png`; Alice replaces it.
- **Seen:** the old picture stays until the end; only the row, the status bar and the versions list say that a new one
  is coming (`ux4-old-picture.png`).
- **Expected (AR-7):** a line in the view, « Nouvelle version en réception… 25 % ».
- **e2e:** open the picture on Bob, Alice overwrites it, assert the main view holds a « Réception » status.
- **Suspected fix:** `ImageView.svelte` l. 33 shows `ArrivalStanding` only when there is no `src`.

### UX-FM1c1-5 — « Réception : n sur m fichiers » counts the whole project (spec choice, AR-5) → FM1c-10
- **Seen:** with `photo.png` already received, adding one file says « 1 sur 2 fichiers, 4 Mo »; adding three later
  says « 3 sur 6 fichiers, 12 Mo » (`ux5-counter.png`). The megabytes include everything received long ago.
- **Why it matters:** a person reads it as « 3 of 6 new files », and after an hour of work the numbers no longer say
  how much is left. The code follows AR-5 exactly; this is a question for the spec.
- **Proposed:** count only what is expected since the last idle state (« Réception : 1 sur 3 fichiers »).
- **e2e:** after a first file is received, add one more and assert « 0 sur 1 fichier ».

### UX-FM1c1-6 — « En attente d'une personne qui l'a » while that person is there (conforms to AR-4) → FM1c-10
- **Repro:** Alice closes during three arrivals, then comes back.
- **Seen:** about 30 s to reconnect; then, while `plan-a` is received from Alice, `plan-b` and `plan-c` still say they
  wait for a person who has them (31 s to 36 s and later), with « 2 personnes » in the status bar.
- **Expected:** once a holder is connected again, a queued path goes back to « en file » (0 % or its frozen bar with
  no sentence). AR-4 keeps the waiting state until the next verified chunk: change the rule or the words.
- **e2e:** same steps; once one row shows a percentage again, no row may say « En attente d'une personne ».

### UX-FM1c1-7 — the focus is lost after « Plus tard » and « Recevoir le reste » [done]
- **Seen:** the banner goes and `document.activeElement` becomes `body`; a keyboard or screen-reader user starts over.
- **Expected:** focus moves to the status item « En pause : … » (after « Plus tard ») or back to the editor.
- **e2e:** press Enter on each button and assert the focused element is not `body`.
- **Suspected fix:** move the focus in the banner's two handlers.

## Severity 1 (cosmetic, or to be aware of)

- **UX-FM1c1-8** — a cut link: the percentage stays frozen at 25 % for about 28 s with « Réception » and
  « 2 personnes », then « En attente » (AR-4, 30 s). It resumes from where it was (25 → 50 %), good.
- **UX-FM1c1-9** — after a restart of Karim, the quota question comes back although « Recevoir le reste » had been
  answered; the unfinished file says « En pause » until then. AR-8 only says that the pause is not remembered.
- **UX-FM1c1-10** — in the waiting state the frozen bar shrinks to about 16 px beside the long sentence and reads as
  a glitch (`s2-nobody-has-it.png`). [done]

## Scenarios and verdicts

| # | Scenario | Verdict |
|---|----------|---------|
| 1 | 4 MiB picture, slow link | Row, bar and percentage 0.26–0.29 s after the file lands on Alice's disk (< 1 s); status « Réception : 0 sur 1 fichier, 0 octet »; percentage every 2 s (1 MiB steps); « Pas encore à jour » until about 1 s after the end, then « Synchronisé » (AR-6 holds). Open view: defects 1, 4; counter: 5. Versions list: good. |
| 2 | three files, Alice closes | Rows and « En attente : 3 fichiers » within 0.3 s of the stop, clear and honest; no « Synchronisé ». Resumes when Alice returns. Defects 1, 6, 10. |
| 3 | quota 6 MiB, two 4 MiB files | Banner clear, two buttons; « Plus tard » leaves « En pause » on the row and a status button that brings the banner back (good); « Recevoir le reste » answers in 56 ms. Defect 7. |
| 4 | Léa: 200 %, forced colours, keyboard, accessibility tree | `progressbar` named by the file with `aria-valuenow`, outside the row's button; percentages are in no live region (no repeated announcement); the banner is an `alert`; Tab order reaches the banner buttons and the status button. Defects 3, 7. |
| 5 | cut link (Alice frozen with SIGSTOP), and Karim killed mid-arrival | See 8 and 9. After SIGCONT the arrival resumes within 3 s. |
| 6 | dark theme | Bar, percentage and banner readable (`s6-dark.png`). |
| + | write error, too big | Write error: defect 2. A 101 MiB file never reaches Karim: Alice gets « 1 fichier du dossier n'est pas partagé : gros.pdf (trop gros) » (`s-toobig-sender.png`, good). The receiver sentences of AR-10 cannot be reached between two honest instances and were not seen on screen. |

Cognitive walkthrough, in short: the person knows something is coming and sees it (questions 1, 2, 4: yes for row,
status bar and banner); the failures are on « will they associate the row with opening the file » (defect 1) and « will
they see what to do » (defects 2 and 6). Wording is plain French with « personne », never « pair »; verbs are
consistent (Recevoir / Réception). What the other person sees: Alice's header says « Synchronisé » a few seconds after
adding a file, while Karim is still receiving it (AR-6 is about the receiver; see below).

## Seen outside this block (not FM1c-1 defects, for the integrator)

- Alice can quit while Karim still receives: her header says « Synchronisé » and nothing says she is sending.
- « Aucune image dans le projet : ajoutez-en une d'abord » offers no way to add one (server build; native file drop
  not tested).
- Dropping an image file on the editor inserts its bytes as text (seen with a synthetic drop in the server build).
- At 200 %, the files panel covers the start of the quota banner until it is closed.

Not covered: the netsim/relay partition (SIGSTOP of the sender used instead), a real screen reader, the native window.

## Re-walk (2026-12-31, tree d861927a + working tree)

Rebuilt with `mise run e2e:build`, then Alice, Karim and Léa driven by Playwright under `scripts/scratch.sh --app`
(Alice sends at 512 KiB/s; Léa's quota is 6 MiB). Forced colours and 200 % are Chromium emulation.

### Verdicts on the fixed defects

| Defect | Verdict | Seen |
|--------|---------|------|
| UX-FM1c1-1 | **closed** | Click and Enter on an arriving row open it: header names it, view says « Réception… 0 % » (click feedback 53 ms). Its « … » menu offers « Versions précédentes »; the list shows « Actuelle · Réception… 0 % ». A waiting row opens on « En attente d'une personne qui l'a ». `r2-01-click-arriving.png`. |
| UX-FM1c1-2 | **closed** | Message 1.8 s after the file lands, header « Pas encore à jour ». After 75 s of `chmod 500`: written by itself 17 s after `chmod 700`; in a second run, 0.8 s after another file arrived. Bytes identical, message gone, « Synchronisé ». `r2-13-write-error-scan3.pdf.png`. |
| UX-FM1c1-3 | **closed** | Forced colours: 6 px bar, 1 px outline and visible fill, at 1100 px and at 200 %. `r2-20-lea-forced-arriving.png`. |
| UX-FM1c1-4 | **closed** | The old picture stays with « Réception… 25 % » above it, light and dark, then the new one replaces it. `r2-06-newversion-mid.png`. |
| UX-FM1c1-7 | **closed** | One Shift+Tab from the editor reaches « Plus tard »; Enter puts the focus on « En pause : 3 fichiers, 12 Mo »; Enter brings the question back; « Recevoir le reste » returns the focus to the editor, where she was. |
| UX-FM1c1-10 | **closed** | Waiting bar 64 px (was about 16 px), the sentence wraps beside it. `r2-30-waiting.png`. |

Row and bar appear 0.35 s after the file lands on Alice's disk. No new defect of this block.

Regressions looked for, none seen: opening and editing `main.typ` (Alice sees the text); a normal row's « … » menu
(« Ne pas synchroniser », « Versions précédentes »), Escape from it by keyboard returns to its button; versions list of a
received picture (3 entries); the accessibility tree adds no live region for percentages.

Still there, as deferred to FM1c-10: 5 (« 1 sur 3 fichiers » counts the whole project) and 6 (after Alice comes back,
`plan-a` and `plan-c` still say « En attente » while `plan-b` is received from her).

Not re-walked: cut link and Karim killed (8, 9), too-big file.

Rig note: restarting Alice's server process while keeping her old page open left three files waiting for over 3 min;
they arrived 42 s after her page was reloaded. A relaunch of the desktop app always loads a fresh page, so this is not
counted as a defect.

### Seen outside this block (for the integrator)

- A **text** file (shared as a document, no arrival row) that Karim's folder refuses (`chmod 500`): Karim sees nothing
  (status « Aucun problème »); only his log says `store stream: request failed … permission denied`, every 5 s. The file
  was on his disk after `chmod 700`. To file as its own item (severity 3 proposed).
- Clicking a picture's row while the editor is shown leaves the focus on the page (`body`). The focus code is unchanged
  by this block (moved into `focusContent`); not re-measured on an older build.

### Overall verdict

**Merge** from the interface side: the six fixed defects are closed, no regression seen; 5 and 6 stay in FM1c-10.
