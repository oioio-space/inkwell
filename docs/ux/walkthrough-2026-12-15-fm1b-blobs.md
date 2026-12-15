# UX walkthrough, block FM1b (binary files on arrival), 2026-12-15

Scope: the FM1b-2 banners and the arrival of binary files (png, pdf, csv), on the worktree
`/home/mathieu/GolandProjects/inkwell-FM1b` at 05fe3f6. Method: two real instances (Alice, Bob) joined by invitation,
profiles from `scripts/scratch.sh --app`, run under `scripts/heavy.sh`, driven by Playwright/Chromium at 1100 px, every
screenshot looked at (agent `ux-tester`, Sonnet, read by the Opus session). Not done: dark theme, slow network,
keyboard-only pass, timings. Captures: `gates/FM1b-2c/ux/`.

## Decision

Three major defects (UX-FM1b-1, UX-FM1b-2, UX-FM1b-6) share one cause in the specification: ED-14/BN-5/BN-8 treat any
outside replacement of a binary file as « held », even when no other version exists, so the person who alone wrote the
file is asked a question that has nothing to choose between. They block the merge of FM1b (severity 3) and are taken
up by **FM1b-2d** (complete tier: spec amendment, model with mutants, gate, review, code) before the merge. The minor
defects go to **FM1c** (file manager and its banners).

## Report of the walkthrough

**S1, Bob joins (`arrive-montage.png`, `04-bob-joined-done.png`)**
- **Works:** the three rows and their icons appear. The header goes "Vérification…" then "Synchronisé". The toast "Vous avez rejoint ce document." shows. All three files are on Bob's disk.
- **UX-FM1b-3 (minor):** "Synchronisé" shows at about 2 s while only `main.typ` is listed. The rows appear 1 to 1.5 s later, with no per-file progress. Proposal: keep "Pas encore à jour" until the file rows are there, or show "N fichiers en arrivée".
- **UX-FM1b-4 (minor):** clicking a file opens a dead-end page with two different wordings. `logo.png` says "Ce fichier ne peut pas être ouvert." (`05-bob-click-logo.png`, it reads like an error) and `report.pdf` says "Aucun aperçu pour ce type de fichier." Proposal: use one neutral sentence with an "Ouvrir avec…" action.

**S2, Alice replaces her own logo (`07-alice-s2-banner.png`, `09-alice-s2-after-click.png`)**
- **Works:** after the click the header shows "Envoi en cours (1)" and then "Synchronisé". Bob's file updates. Her `notes.typ` edited outside was merged silently with no banner, as W111 wants.
- **UX-FM1b-1 (major): the extra click is superfluous.** Alice alone wrote the file, nobody else changed it, and there is nothing to choose between. The text file got no question, so the two file types behave differently. The "Garder la version du projet" button shown to her is the old logo she just replaced and cannot see.
- **UX-FM1b-2 (major): the wording is wrong in this case.** "Votre fichier logo.png n'est pas la version du projet. Lequel garder sous logo.png ?" gives no hint that a click shares her file with everyone. The word "projet" is opaque, and the button order and styling invite a click on the destructive choice.
- **Proposal:** when the file on disk differs from the last project version and no other version has arrived since, publish it directly. Show a toast such as "logo.png mis à jour pour tout le monde" with an "Annuler" action. Keep the two-choice banner only for a real conflict (S3). This means amending ED-14/BN-5, because a replacement by the person who alone wrote the file would no longer count as held.
- **UX-FM1b-5 (minor):** the two buttons wrap onto two lines at 1100 px, and the amber banner reads heavier than the other banners.

**S3, Bob edits outside, then Alice's version arrives (`13-bob-s3-bob-edited-outside.png`, `17-bob-s3-after-take.png`, `19-bob-s3b-bob-banner.png`)**
- **Works:** "Garder la version du projet" keeps his bytes under `logo (ma version).png`. That row is greyed with a crossed-cloud icon, and the blue info banner says where his copy went in plain words.
- **UX-FM1b-6 (major):** Bob gets the same "n'est pas la version du projet" question as soon as he edits outside, before any other version exists (`13-…`). The sentence is then untrue, for the same reason as S2.
- **UX-FM1b-7 (minor):** the "moved" banner has no close button and stays on screen for more than 15 s. It keeps stacking with a new question as "+1 autre" and "+2 autres" (`19-…`, `21-…`). "+N autres" does not say what the others are.
- **UX-FM1b-8 (minor):** the result of Bob's "Garder ma version" is not confirmed on screen (`21-…`). The old "moved" banner shows instead of "your version is shared".
- **UX-FM1b-9 (minor):** in `13-…` two sidebar rows (`notes.typ` and `report.pdf`) are highlighted at once.

**S4, "unsafe" banner:** I could not reproduce it cheaply. A `chmod 500` on Bob's folder showed no banner (`23-bob-s4-bob.png`). The key `files.unsafe` ("…ne permet pas d'y écrire sans risquer une de vos modifications. Le fichier n'a pas changé") is vague and offers no action. **UX-FM1b-10 (minor):** name the folder, say what to do ("Vérifiez les droits du dossier"), and drop "Le fichier n'a pas changé", which is ambiguous.

**Coherence:** the banners reuse the Adwaita bar pattern (amber for a question, blue for information, primary and secondary buttons). The two-choice banner for a file replaced from outside reads identically to the "homonym" question and uses the same vocabulary. The banner text is mostly plain French.

**Scenario 2 verdict:** change it. Publish without asking when the replacement is a plain edit by the only author, with an undo toast, and keep the question for real divergence only.
