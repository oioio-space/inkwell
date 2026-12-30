# R1 owner session, 2026-12-31 (to be confirmed by the owner)

The sessions with the owner (R14, sole tester) that have been waiting and block the R1 tag (`PROGRESS.md`, R1 block,
point 6), plus the two-person walk with the package (row 10 of the R1 table). Prepared on 2026-12-30 at main
`5cbdffbd`. The interface is in French: every quoted label is what the owner reads on screen.

**Constraint (owner, 2026-12-30 16:44): « je serai seul sur 1 pc ».** One person plays both people, on this PC only.
« Alice » is the window on the left (terminal A), « Bob » the window on the right (terminal B). In every table the
column « Where » says which window the owner is using: switching person means clicking the other window. Wave 6 adds a
virtual machine on the same PC; no second person and no second device are needed.

## Purpose, and what « accepted » means

The owner does each gesture; the integrator states the expected result beforehand and records what the owner says.
A **wave** is accepted when:

1. every step got « yes » (the expected text or state was there and made sense), or its « no » is filed with a
   severity (`.claude/skills/ux-walkthrough/SKILL.md`, table « Severity »);
2. no defect of severity 3 or 4 stays open;
3. the owner gave the wave's SEQ (1 = very difficult, 7 = very easy). A SEQ below 5.5 opens a defect
   (`docs/plans/2026-11-09-ux-research.md`, row SEQ);
4. the owner says the wave is accepted (form of `gates/SI1b/UX.md`, « User session »).

R1 is unblocked for this point when waves 1 to 6 are accepted.

**Read « Known before the session » first:** one defect found while preparing blocks a step of wave 2.

## Total time and order

About 75 minutes, plus 5 minutes of setup. One pair of instances, one project, never recreated.

| Wave | Content (blocks) | Why here | Minutes |
|---|---|---|---|
| 1 | Join on the local network (PQ1d2c4b) | it is how the two instances get paired | 12 |
| 2 | Files of the folder (FM1a) | needs only the pair | 10 |
| 3 | An image replaced, its versions (FM1b, FM1b-5) | needs the pair; adds `logo.png` | 12 |
| 4 | Both apart: heading level, two images (X04b, FM1b) | one stop-and-restart dance serves both | 10 |
| 5 | Table, note, outside edit, problem counter (ED1, E2E4d) | ends with an error left in the project | 15 |
| 6 | Two installs: this PC and an Ubuntu VM (row 10) | last, needs nothing from waves 2 to 5 | 10 |
| end | SUS and UEQ-S | once per release session | 5 |

## Recording

- Per step: yes / no, and a free remark. Per wave: SEQ 1 to 7, « accepted » or not.
- At the end: SUS (10 items, 1 to 5) and UEQ-S (8 items, 1 to 7), asked in French.
- Screenshots: the owner presses the Print Screen key when something looks wrong or unclear; the integrator copies
  the files from the GNOME screenshot folder to `$HOME/inkwell-archive/2026-12-31-r1-session/` and names them
  `w<wave>-s<step>.png`. Logs of both instances go to the same folder at the end.
- Verdicts are written as said, in a « User session » section of `docs/ux/2026-12-31-r1-owner-session.md`.

## Known before the session (found 2026-12-30, not fixed)

| Finding | Seen | Proposed severity | Proposed handling |
|---|---|---|---|
| A file kept private by its **folder's** « Ne pas synchroniser » cannot be shared again: « Resynchroniser » in the banner and in the file's row menu do nothing and say nothing, and the folder's row menu does not offer it while the folder holds a shared file (`FileBanners.svelte` calls `resync(path)` without the folder) | replayed twice on two instances; the other person never received the file | 3 (blocked task, silent) | fix before the session if possible; otherwise step 2.8 is recorded « no » and wave 2 stays open |
| After « Annuler » on « version précédente reprise », the earlier toast « Bob a remplacé votre version de logo.png » shows again | step 3.6 | 2 | owner judges at 3.6 |

## Setup state (both windows)

Three terminals, all opened in the repository root. The first two stay open for the whole session: each holds one
profile, on disk, that is **deleted when its shell exits**. Do not type `exit` before the end.
Never start Inkwell from the GNOME overview during the session: that launch uses the real documents.

Terminal A (Alice, window on the left):

```bash
./scripts/scratch.sh --app r1-alice bash
export INKWELL_LAN=1 INK=inkwell IMG=/var/tmp/inkwell-r1-img
echo "$INKWELL_DOCS"
$INK >>"$INKWELL_SCRATCH/app.log" 2>&1 &
```

Terminal B (Bob, window on the right): the same four lines, with `r1-bob` in the first.

`INK=inkwell` is the installed package (see « Package walk »). Without the install, use
`export INK=/var/tmp/inkwell-r1-packages/inkwell`.

`INKWELL_LAN=1` turns on local network discovery, which is off by default: without it wave 1 finds nobody and the
two instances may not meet again after wave 4.

To quit an instance, close its window. To start it again, rerun the last line in the **same** terminal.

## Wave 1: join on the local network (PQ1d2c4b), 12 min

| # | Where | Gesture | Expected | Owner judges |
|---|---|---|---|---|
| 1.1 | Alice | « Partager », type « Alice » in « Votre nom », tick « Visible à proximité pendant 10 minutes » | « Écrire à plusieurs »; « Visible jusqu'à HH:MM »; « Vos quatre mots » and four words (English words) | is it clear what the other person needs? |
| 1.2 | Bob | « Partager », name « Bob », under « Personnes à proximité » « Chercher » (again if nothing shows) | a row « Sans titre — Alice » with « Demander à rejoindre » | do I know this is Alice's? |
| 1.3 | Bob | « Demander à rejoindre », read Alice's four words aloud, type them in « Ses quatre mots », « Envoyer la demande » | title « Vérifiez que c'est l'appareil de Alice » (known elision defect UX-ASK-11) | do I understand why I type her words? |
| 1.4 | Bob | wait | « Demande envoyée à … Lisez-lui ces quatre mots : », « Vos quatre mots », then « Sans réponse, la demande s'arrêtera vers HH:MM. » | do I know what to do now? |
| 1.5 | Alice | compare the words on the request (button « Comparer les mots » in the banner « Bob demande à rejoindre ce document. » if the dialog is closed) | « Demandez à Bob de lire les quatre mots de son écran. Acceptez seulement s'ils sont exactement ceux-ci : », « Refuser », « Lecture seule », « Accepter (écriture) » | is the comparison easy and safe? |
| 1.6 | Alice | « Accepter (écriture) » | Bob reads « Rejoindre « Sans titre » ? » and « Inkwell va redémarrer pour ouvrir ce document dans un nouveau dossier, « Sans titre (2) », à côté du vôtre. » | is it clear my own document is safe? |
| 1.7 | Bob | « Redémarrer et ouvrir » | the window closes and reopens; « Vous avez rejoint ce document. »; Alice reads « Bob a rejoint le document. »; both say « Synchronisé » | was the restart understandable? |

Second request, refused. Terminal C (Carol, closed after this step):

```bash
./scripts/scratch.sh --app r1-carol bash
export INKWELL_LAN=1 INK=inkwell
$INK >>"$INKWELL_SCRATCH/app.log" 2>&1 &
```

| # | Where | Gesture | Expected | Owner judges |
|---|---|---|---|---|
| 1.8 | Alice | « Partager »: check « Visible jusqu'à » is still shown, else tick again | four words | |
| 1.9 | Carol | as 1.2 to 1.3, name « Carol » | Alice gets Carol's request with four other words | is Carol's request told apart? |
| 1.10 | Alice | « Refuser » | « Demande de Carol refusée. » | |
| 1.11 | Carol | read | « Alice n'a pas accepté votre demande. Vérifiez avec Alice, puis demandez de nouveau dans quelques minutes. », « Nouvelle demande possible à HH:MM », button greyed | is the refusal clear and not rude? |
| 1.12 | Alice | « Voir les personnes » | « Bob » is listed, « Carol » is not | |

Then close Carol's window and type `exit` in terminal C.

## Wave 2: files of the folder (FM1a), 10 min

In Terminal A: `cd "$INKWELL_DOCS/Sans titre"` (keep this shell there). In Terminal B: `cd "$INKWELL_DOCS/Sans titre (2)"`.

| # | Where | Gesture | Expected | Owner judges |
|---|---|---|---|---|
| 2.1 | A shell | `printf '= Chapitre\n' > chapitre.typ` | the row appears at Alice's and at Bob's, nobody opened it | did it arrive without any action? |
| 2.2 | Bob | click `chapitre.typ` | the text « Chapitre », editable | |
| 2.3 | Alice | row menu (« … » on hover, or right click) of `chapitre.typ`, « Ne pas synchroniser » | « Ce fichier est déjà partagé ; ses nouvelles modifications continueront de se synchroniser » | do I accept that a shared file cannot be withdrawn? |
| 2.4 | A shell | `mkdir prive && echo graine > prive/graine.md` | folder `prive` at both | |
| 2.5 | Alice | right click on the folder `prive` (the menu says « 1 fichier concerné »), « Ne pas synchroniser » | « prive reste sur votre ordinateur. Les autres personnes ne le reçoivent pas. Cela ne retire pas les copies déjà reçues. » and « 1 fichier déjà partagé continue de se synchroniser » | do I know what stays private? |
| 2.6 | A shell | `echo secret > prive/secret.md` | Alice: « 1 fichier du dossier n'est pas partagé : prive/secret.md (non synchronisé) »; Bob never gets `secret.md` | is the banner clear about which file and why? |
| 2.7 | Alice | click `prive/secret.md` | read-only, « Ce fichier n'est pas synchronisé : il reste sur votre ordinateur, en lecture seule ici », button « Resynchroniser » | is read-only here expected? |
| 2.8 | Alice | « Resynchroniser » | by design: `secret.md` is shared again and Bob gets it. **Today: nothing happens** (« Known before the session ») | what would I try next? |

## Wave 3: an image replaced, then its versions (FM1b, FM1b-5), 12 min

Setup in Terminal A: `cp "$IMG/rouge.png" logo.png`. In the editor, Alice adds a line at the end of `main.typ`:
`#image("logo.png", width: 6cm)`. Both previews show a red rectangle.
The four images have different sizes so that their versions can be told apart.

| # | Where | Gesture | Expected | Owner judges |
|---|---|---|---|---|
| 3.1 | A shell | `cp "$IMG/bleu.png" logo.png` | toast « logo.png mis à jour pour tout le monde » with « Annuler » (10 s); Bob's preview turns blue; no question asked | is publishing without a question right? |
| 3.2 | Alice | « Annuler » on the toast | both previews red; banner « 2 fichiers du dossier ne sont pas partagés : … » with « +1 autre », behind it « Votre version de logo.png est gardée sous logo (ma version).png, sans être partagée » | do I know where my blue image went? |
| 3.3 | B shell | `cp "$IMG/vert.png" logo.png` | Alice: « Bob a remplacé votre version de logo.png » with « Versions précédentes »; previews green | does Alice notice, and in time? |
| 3.4 | Alice | row menu of `logo.png`, « Versions précédentes » | in the panel « Historique »: « Bob · aujourd'hui HH:MM · 322 ko » marked « Actuelle », then « Vous · … » lines | can I tell the versions apart? |
| 3.5 | Alice | pick an older row, « Revenir à cette version » | toast « logo.png : version précédente reprise » with « Annuler »; both previews change | |
| 3.6 | Alice | « Annuler » | both previews green again; the toast « Bob a remplacé votre version… » comes back | did I know it worked? is that toast confusing? |
| 3.7 | Alice | row menu of `logo (ma version).png`, « Resynchroniser » | Bob receives `logo (ma version).png` | did I see that it is shared now? |

## Wave 4: both apart, heading level and two images (X04b, FM1b), 10 min

Setup: **click `main.typ` in both windows** (the image view is still open), then Alice types a first line `= Titre` at
the top; wait for « Synchronisé » on both.

| # | Where | Gesture | Expected | Owner judges |
|---|---|---|---|---|
| 4.1 | Bob | close the window | Alice says « Seul » | |
| 4.2 | Alice | type `=` before `= Titre` (now `== Titre`), wait 5 s; in A shell `cp "$IMG/jaune.png" logo.png`, wait for the toast; close the window | | |
| 4.3 | B shell | `$INK >>"$INKWELL_SCRATCH/app.log" 2>&1 &` then Bob types `==` before `= Titre` (now `=== Titre`), wait 5 s; `cp "$IMG/bleu.png" logo.png` in Bob's folder, wait for the toast | | |
| 4.4 | A shell | start Alice again | both show the same heading level, `==` or `===` (either is right) | is the result understandable? |
| 4.5 | whoever is asked (Alice or Bob, either is right) | read the question (other banners wait behind « +1 autre ») | « Votre fichier logo.png n'est pas la version du projet. Lequel garder sous logo.png ? » with « Garder le mien (le partager avec tout le monde) » and « Garder celui reçu (le mien est mis de côté) »; the other person is not asked | do I know what each button does? |
| 4.6 | same | « Garder celui reçu (le mien est mis de côté) » | same image on both; own file kept as « logo (ma version …).png » | |
| 4.7 | both | « Relire » in the header, tab « Historique » | exactly one entry « Niveau de titre : le vôtre gardé » for one person and « Niveau de titre : celui de … gardé » for the other, name not cut | does it say what happened to my title? |

Close the history drawer afterwards (button « Relire »).

## Wave 5: table, note, outside edit, problem counter (ED1, E2E4d), 15 min

Setup in the A shell (in `Sans titre`): `printf 'nom,qte\r\nA,1\r\nB,2\r\n' > data.csv; printf '# Notes\n' > notes.md`

| # | Where | Gesture | Expected | Owner judges |
|---|---|---|---|---|
| 5.1 | both | click `data.csv` in the sidebar | a table opens at both | |
| 5.2 | both | each changes a different cell | the other's change and name tag show in the table | is it clear who is where? |
| 5.3 | both | click `notes.md`; Alice changes the title, Bob adds a word to it | both changes kept; formatting bar above the text | |
| 5.4 | Alice | « Menu principal » › « Préférences » › « Quand un fichier change sur le disque » › « Me demander », Escape | | is the setting findable? |
| 5.5 | A shell | with `notes.md` open: `echo 'ligne du dehors' >> notes.md` | « notes.md a été modifié en dehors d'Inkwell », « Garder ma version », « Garder la version du projet », « Non enregistré » | is it clear which version is « ma version »? |
| 5.6 | Alice | « Garder ma version » | the line « ligne du dehors » is in both texts (« ma version » is the file on disk); toast « Modifié hors d'Inkwell : 1 ligne reprise », « Voir », « Annuler » | is that what I expected? |
| 5.7 | Alice | set the preference back to « L'intégrer » | | |
| 5.8 | A shell, then Alice | `printf '= Chapitre\nUn texte.\n#nimporte-quoi\n' > chapitre.typ`; add `#include "chapitre.typ"` at the end of `main.typ` | « 1 erreur » in red at the left of the status bar; banner « Le document contient des erreurs : l'aperçu montre la dernière version qui fonctionnait. » | do I see it without looking for it? |
| 5.9 | Alice | type and press Ctrl+S while watching the counter | the counter does not move when a compilation ends or a save happens | |
| 5.10 | Alice | click the counter | `chapitre.typ` opens at the faulty line | |
| 5.11 | Alice | Shift+click the counter | the panel « Problèmes » opens: « Erreur : Ce nom n'est pas défini. », « chapitre.typ, ligne 3 », « Vérifiez le nom ou importez sa définition. » | is the sentence understandable? |

## Package walk (row 10 of the R1 table), wave 6, 10 min

Waves 1 to 5 run on the **installed `.rpm`**. Wave 6 adds the second install: the `.deb` in the project's prepared
Ubuntu 24.04 desktop VM, on the same PC. `docs/releasing.md` gives the build and the install and decides nothing more;
the VM image is the one of `scripts/vm-desktop.sh`, whose own commands run it without a display, so the session starts
QEMU with a window instead.

Install on the host (the owner types it): `sudo dnf install /var/tmp/inkwell-r1-packages/inkwell-*.x86_64.rpm`;
afterwards `sudo dnf remove inkwell`. Without a terminal at hand (owner's rule, 2026-12-31), use `pkexec` instead of
`sudo`: `pkexec dnf install /var/tmp/inkwell-r1-packages/inkwell-*.x86_64.rpm`, then `pkexec dnf remove inkwell`;
it asks the password in a GNOME dialog and needs no terminal. The host is Fedora 45; `pkg:test` covers Fedora 44, Debian 13 and Ubuntu 24.04.

Terminal D (start the VM, a window opens, Ubuntu logs in by itself):

```bash
C=$HOME/.cache/inkwell/vm
qemu-img create -f qcow2 -b "$C/prepared.qcow2" -F qcow2 /var/tmp/inkwell-r1-vm.qcow2
qemu-system-x86_64 -enable-kvm -cpu host -smp 4 -m 6G -nodefaults -display gtk \
  -device virtio-vga,xres=1280,yres=800 -device virtio-keyboard-pci -device virtio-tablet-pci \
  -drive file=/var/tmp/inkwell-r1-vm.qcow2,if=virtio,format=qcow2 \
  -netdev user,id=n0,hostfwd=tcp:127.0.0.1:2222-:22 -device virtio-net-pci,netdev=n0 -device virtio-rng-pci
```

Terminal E (install the `.deb` in the VM):

```bash
C=$HOME/.cache/inkwell/vm
O=(-i "$C/id_ed25519" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR)
scp "${O[@]}" -P 2222 /var/tmp/inkwell-r1-packages/inkwell_*_amd64.deb ubuntu@127.0.0.1:
ssh "${O[@]}" -p 2222 ubuntu@127.0.0.1 'sudo apt-get install -y ./inkwell_*_amd64.deb && inkwell --version'
```

| # | Where | Gesture | Expected | Owner judges |
|---|---|---|---|---|
| 6.1 | VM | open Inkwell from the VM's overview (the VM's own documents, not the owner's) | the window opens on « Sans titre » | did it install and start like any application? |
| 6.2 | Alice | « Partager », « Inviter », « Copier l'invitation » | the field « Invitation » is filled | |
| 6.3 | terminal E | `wl-paste > /var/tmp/inv.txt && scp "${O[@]}" -P 2222 /var/tmp/inv.txt ubuntu@127.0.0.1:` | | (no shared clipboard with the VM) |
| 6.4 | VM | open `inv.txt` from Files, select all, copy; « Partager », paste in « Collez l'invitation ici », « Rejoindre », « Redémarrer et ouvrir » | « Synchronisé » | is joining clear? |
| 6.5 | Alice, then VM | type a word in each | each reads the other's word | |
| 6.6 | VM | power off; then `rm /var/tmp/inkwell-r1-vm.qcow2` | | |

The VM keyboard is probably US: use the mouse and Ctrl+A / Ctrl+C / Ctrl+V there.

## What one PC cannot show

| Item | Why | How it is handled |
|---|---|---|
| Discovery between two physical devices (real Wi-Fi, firewall) | both instances of wave 1 share one host; the VM's user-mode network carries no mDNS | recorded « not walked ». The same-host discovery of wave 1 is the smallest honest substitute |
| The text « Un changement de document attend le redémarrage d'Inkwell… » (PQ1d2c4d, UX-VER-4) | it only answers a request made while a restart is held; the desktop restart is too short for a person (an estimate, not measured) | not a step; proven only by the Go test `TestHeldChangeRefusalIsCoded` until the integrator decides otherwise |

## Day-of checklist (2026-12-31, in this order)

1. `git log -1 --oneline && git status --short`: the main of the day, clean tree.
2. `./scripts/heavy.sh timeout 900 mise run pkg:build` (about 1 min after a warm cache).
3. Replace the kept packages:

   ```bash
   mkdir -p /var/tmp/inkwell-r1-packages && rm -f /var/tmp/inkwell-r1-packages/inkwell*
   cp dist/*.rpm dist/*.deb dist/*.tar.gz dist/inkwell-amd64_linux_amd64_v1/inkwell /var/tmp/inkwell-r1-packages/
   rm -f /var/tmp/inkwell-r1-packages/*.spdx.json
   ```

4. Test images:

   ```bash
   mkdir -p /var/tmp/inkwell-r1-img && cd /var/tmp/inkwell-r1-img
   for f in rouge:200x125:c01c28 bleu:260x162:1c71d8 vert:320x200:26a269 jaune:380x237:e5a50a; do
     IFS=: read -r name size color <<<"$f"
     magick -size "$size" "xc:#$color" -attenuate 0.15 +noise Gaussian "$name.png"
   done
   cd -
   ```

5. `mkdir -p "$HOME/inkwell-archive/2026-12-31-r1-session"`.
6. Make sure no gate, mutation run or other heavy job holds the machine: `rtk proxy pgrep -af heavy.sh`.
7. The owner installs the package (« Package walk »), then terminals A and B (« Setup state »). Never type a `mise`
   command inside those shells: their scratch profile does not carry the repository's `mise` trust.
8. After the session: copy `"$INKWELL_SCRATCH/app.log"` of both shells to the archive **before** typing `exit`.

## Preconditions checked on 2026-12-30 (main `5cbdffbd`)

| Check | Result |
|---|---|
| `mise run app:build`, `mise run pkg:build` (each under `scripts/heavy.sh`) | exit 0; `app:build` also rewrites `build/windows/icon.ico` (restored), `pkg:build` leaves the tree clean, so the checklist uses only `pkg:build` |
| `mise run pkg:test` | exit 0 on Debian 13, Ubuntu 24.04, Fedora 44 (unsigned packages) |
| e2e specs of the waves (`ask`, `fm1a`, `fm1b`, `fm1b5`, `ed1`, `problems`, `UX-X04b`), Chromium, server build | 40 passed |
| Replay of this plan's waves 1 to 5 on two server-build instances (throw-away driver) | texts quoted above observed, except 1.8 to 1.11 (covered by the `ask` specs only), 5.9 (not observed) and the « de nouveau synchronisé » message of 3.7 (not observed) |
| Two instances of the packaged desktop binary, scratch profiles, headless Mutter | both stayed up, presented a window, created « Sans titre/main.typ »; closed by pid, exit 0. No gesture was driven in the desktop windows |
| `./scripts/scratch.sh --app r1-alice bash` through a pseudo-terminal | profile present in the shell, removed at exit |
| VM with `-display gtk` (under headless Mutter) | boots, SSH in 12 s, `.deb` installs on Ubuntu 24.04.5, `inkwell --version` answers |
| VM to host join by invitation | « Synchronisé », with the **server** build on both sides; the desktop gestures of 6.1 to 6.5 (window, clipboard, file) are **not** verified |

Not reached: the Print Screen folder, the `sudo`/`pkexec` install of the `.rpm`, and the appearance of the desktop windows on
the owner's own GNOME session.
