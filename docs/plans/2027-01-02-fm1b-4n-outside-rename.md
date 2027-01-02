# FM1b-4n: a file changed outside Inkwell never sends words where they were not meant to go

Two lots. This note is **FM1b-4n1**, the view (`gates/FM1b-4n1.toml`), which lands alone; rigour complete (what she
types never lands in another file). Rules: `docs/protocol/spec.md` §4.10.1, FD-4 « Fichier parti », and FO-9;
`docs/design/spec.md` §5.7, GF-4. Step seen: `docs/ux/walkthrough-2027-01-01-fm1b4m1.md`, 1.

The second lot will make the rule « Ne pas synchroniser » follow a file renamed outside Inkwell. Until it lands, a
private file renamed outside is still shared under its new name, as before (→ FM1b-4n2).

## Root causes

1. **The open file leaves the disk, and what she types goes to `main.typ`.** `workspace.svelte.ts`, `#checkOpened`: a
   404 ends in `openFile(entryPath())`, which takes the keyboard. This is the only path by which the view goes to
   *another* document without her gesture.
2. **A text that waits in the outbox is addressed by a path.** It makes the file again under the name she gave up, or
   goes into another file of that name.
3. **Any error is said as « gone ».** `internal/app/image.go` answers 404 for a refused permission, a silent network
   folder or a second hard link.

## Invariants

- No file takes the place of the one she writes in unless she asks for it, and no text of hers goes into another file.
- « Gone » has one meaning, two looks a second apart (`workspace/gone.ts`), which the view and the outbox both ask. No
  answer is no look.
- A file is back when it holds the text the view last read from the disk, or the very text the view shows (the view of a
  shared file knows only what it shows); any other content is another file, which only her own gesture opens, as
  « Recréer » does, and which the view does not follow when it is renamed. A published file is not read again at her
  saves.
- A text that waits is told as long as it waits, and ends only by going back to its file, by « Recréer », or by her.

## Options

| Question | Chosen | Set aside |
|---|---|---|
| Where does the view go? | **nowhere**: read-only if the file was not shared; a shared one keeps its document and its « Recréer » | `main.typ` read-only; follow the file to its new name: FM1c-8a |
| Where does her waiting text go? | **to the file, or the document, that holds what she typed on**; else it waits and it is said | any file of that name; one this device shares there |
| When is a file gone? | **absent at two looks in a row**, judged at each look | one look: an editor that saves takes its file away for an instant |
| The same file is back, changed by another editor | **the text waits, and she ends it**: « Oublier ce texte », asked first | merge it: another file under the name cannot be told from this one |
| A text she no longer wants | **§4.9's confirmation**, in the one dialog « Resynchroniser » uses | « Annuler » in a toast: the words would have to be kept after she had them erased |
| What is « gone » to Go? | **404 for a file that is not there (a link or a folder under its name is not it), 503 for the rest** | 404 for all: the view would say something false |

## What the person sees

- The open file is gone: it stays, and the read-only line says so. A toast says once « lettre.md n'est plus dans le
  projet », which is true too when another person removed it.
- Another file takes the name: the view stays, read-only, and says « Un autre fichier porte maintenant ce nom. Pour
  l'ouvrir, choisissez-le dans la liste des fichiers. »; the keyboard stays in the text if it was there, and the caret where
  it was, when the file comes back too. The banner of her waiting words says « un autre fichier porte maintenant ce nom » too.
- Her words that wait: « Ce que vous avez tapé dans lettre.md est gardé sur cet appareil : ce fichier n'est plus à sa
  place sur le disque. » **[Recréer] [Copier le texte] [Oublier ce texte]**, without « Recréer » when the name is taken.
  The copy says « Copié », or that it failed; « Recréer » says why when it wrote nothing,
  and « Oublier ce texte » says it when it could not erase.

## Surface of the code

- Webview: `workspace/gone.ts` (new), `workspace/workspace.svelte.ts` (`#checkOpened`, `#knowAgain`, `#holdGone`,
  `recreateGone`), `workspace/files.svelte.ts` (`fileGone`, `recreateGone`, `forgetGone`, the replay of the outbox),
  `outbox.ts` (one optional field), `readOnly.ts`, `ui/FileBanners.svelte`, `ui/focusContent.ts` (`holdPlace`: the
  keyboard, the selection and the scroll), `editor/splice.ts` (taken out of `csv/model.ts`), `App.svelte` (a text read from the disk keeps its view while only its reason changes), `ui/ConfirmDialog.svelte`
  (taken out of `ResyncDialog.svelte`, which uses it), eleven texts.
- Go: `internal/app/image.go`, one answer. No message between peers and no stored format of Go changes.

## Why the first tests did not see another file take her words

Their rig held every publication back (`held: () => true`), to keep the file unshared: so the other file never got a
document of this device, and the clause « founded by this device », which lets a text back into its own file once
shared, was never asked about a gone one. G4 publishes the other file and reads both devices; the mutant
`FoundedFromAnother` puts the clause back. Seven more wrong implementations survived for want of a case (two texts, a
name taken meanwhile, the same file back, no answer, a shared file back, the toast of a shared one): each has its test
and its mutant now.

## Measured

2027-01-02, this machine, two other agents working on it; the caps are in the gate. The counts of tests red without the
code are those of the first prototype, before the tests added by the reviews.

| Run | Result | Time |
|---|---|---|
| Vitest tests of the block | 55 green | 18 s |
| Go test of the block, seven classes | green | 7 s |
| mutants: webview, Go | 73 of 73, 4 of 4, each by its test | 142 s, 14 s |
| browser files of the gate, Chromium | 27 passed | 2.8 min, waits for the exclusive slot aside |
| `mise run fe:check` | 3252 passed, 5 skipped, 1 todo | 13.4 min, waits included |
| `internal/app`, whole | green | 157 s |

## Not covered

- Another file put under the name before two looks have found it absent, the time Inkwell is closed included, is taken
  for a save of hers.
- A text stays unsaid while Go cannot answer (until the next start, if she has left the view), or while the name holds a
  file that is not text.
- « Recréer » after an outside rename makes a second file, beside the renamed one (→ FM1c-8a).
- Keys typed in the second before the view sees that a *peer* removed the file (→ FM1c-8b).
