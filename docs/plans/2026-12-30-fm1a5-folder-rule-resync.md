# FM1a5 — a file kept private by its folder's rule can be shared again

Standard rigour. Closes the FM1a5 line of `PROGRESS.md` (requirement W107). Found on 2026-12-30
(`docs/ux/2026-12-31-r1-owner-session-plan.md`, « Known before the session »). A node with no file on this device
under a folder rule is not covered here: FM1a6 (`PROGRESS.md`).

## 1. Cause

- A folder opt-out stores one rule, `/prive/` (`internal/project/optout.go`, `ruleLine`).
- The banner (`frontend/src/ui/FileBanners.svelte`, `workspace.resync(shown.path)`) and the file's row menu
  (`frontend/src/ui/shell/Sidebar.svelte`, `onResync?.(path, folder)` with `folder` false) lift the *file's* rule:
  `FileDocs.resync` (`frontend/src/workspace/files.svelte.ts`) → `setOptOut(path, false, false)` → `LiftOptOut` →
  `removeRuleLocked("/prive/secret.md")`. No such line is stored, so it returns nil. The file stays `optOut`. Nothing
  is said by the banner; by code reading, the row menu even shows `files.resync.done`
  (`frontend/src/ext/app/native/panels/Files.svelte`, unconditional after `resync`).
- A subfolder of a ruled folder has the same fault: with `/prive/` set and every file of `prive/sub` private, its menu
  calls `resync("prive/sub", true)`, no line `/prive/sub/` is stored, and the toast says it is synced again.
- The folder row offers « Resynchroniser » only when every file under it is `optOut` (`folderOff`). A file Go owns is
  never `optOut`, so one shared file hides the only control that could lift the rule. The listing says *whether* a
  file is excluded, never *by which rule*.
- Same family: a file excluded by IG-4's built-ins (`Thumbs.db`) is offered « Resynchroniser », which cannot act, and
  its tooltip calls the exclusion a personal rule.

## 2. What the design says

FD-6 (spec §4.10.1), plan FM1a §4, ADR 0050 and design §4.42: « Resynchroniser » removes *the rule*, then runs a pass;
a folder rule covers the folder's files not yet shared and those created later. None says what the file's button does
when the rule that keeps it private is a folder's. `docs/ux-principles.md`: a reversible action is preferred to a
confirmation, and an irreversible one is confirmed. Sharing is irreversible (IG-5: copies received are never
withdrawn).

## 3. Decision

« Resynchroniser » acts on every rule of this device that covers the path, and says so before it shares.

- **FM1A5-1.** On a file or a folder, it lifts every rule of this device that covers it: its own and each folder's
  above (case folded). Rules that do not cover it stay, those below a lifted folder included.
- **FM1A5-2.** A folder under a rule offers « Resynchroniser » in its menu, and no « Ne pas synchroniser », whether or
  not it holds shared files (also right after the opt-out, before any private file exists). A folder is under a rule
  when a ruled folder is itself or above it; a folder above a ruled one is not. A folder no rule covers offers no
  « Resynchroniser », even when all its files are private by their own rules: it could lift nothing.
- **FM1A5-3.** When a folder rule is to be lifted and at least one file would then be shared, a dialog names the
  outermost ruled folder and the count; « Annuler » changes nothing. The banner and row-menu controls then read
  « Resynchroniser le dossier « prive »… ». The folder is named by its path in the project (« haut/bas », not
  « bas »): two folders may share a last name, and the dialog must say which one is shared. With nothing to share, and
  for a reader, there is no dialog. The « de nouveau synchronisé » toast appears only after the rule is lifted and only
  when a file is shared; otherwise the toast claims no sharing.
- **FM1A5-4.** A file excluded only by IG-4's built-ins is offered no « Resynchroniser », in the banner or its row,
  and its tooltip names no personal rule. The same holds for a built-in under a folder rule. A file whose menu would
  be empty gets no « ⋯ » button and no context menu; its row stays.
- **FM1A5-5.** Her own replacement of file F or going back to a version of F ends the « X a remplacé votre version de
  F » toast; « Annuler » does not bring it back. A toast about another file stays. The toast about several files
  (`replacedMany`) stays too: it holds a count, not the files.
- **FM1A5-6.** A preview or a lift that fails stops there: « {name} n'a pas pu être resynchronisé et reste sur votre
  ordinateur. Réessayez. » is shown, no toast says it is synced, and the rules not removed still apply.

### Decision table

« Lifted » is what FM1A5-1 removes; the count is the files the dialog announces (see « The seam and the wire »).

| Case | Item offered | Label | Lifted | Dialog | Count |
|---|---|---|---|---|---|
| file, its own rule | yes | « Resynchroniser » | its own | no | 1 |
| file under a folder rule | yes | « … le dossier « prive »… » | the folders above | if count ≥ 1 | freed files |
| file, own rule and folder rule | yes | « … le dossier « prive »… » | both | if count ≥ 1 | freed files |
| ruled folder or subfolder | yes, no opt-out | « … le dossier « prive »… » | it and above | if count ≥ 1 | freed |
| rule below the lifted folder | — | — | stays | — | not counted |
| folder no rule covers | no | — | — | — | — |
| built-in file | no (no menu) | — | — | — | — |
| built-in under a folder rule | no (file); the folder yes | — | the folder's | if count ≥ 1 | not counted |
| file Go owns, under a folder rule | no (file); the folder yes | — | the folder's | if count ≥ 1 | not counted |
| reader | yes | as above | as above | no | 0 |

### The dialog

- Title: « Resynchroniser le dossier « prive » ? » (`files.resync.confirm.title`).
- Body (`files.resync.confirm`, plural on the count): « 1 fichier de ce dossier sera partagé avec les autres personnes
  du projet, comme ceux que vous y ajouterez ensuite. Cela ne peut pas être annulé : les copies reçues ne peuvent pas
  être retirées. »
- Buttons: « Annuler » / « Resynchroniser ».
- The control (`files.resync.folder`): « Resynchroniser le dossier « {$name} »… ». In it, in the title and in the toast
  of a folder, `name` is the ruled folder's path in the project.

### The other texts

- `files.resync.done` (kept), a file shared with no folder rule:
  « {$name} est de nouveau synchronisé : il est importé comme un nouveau fichier »
- `files.resync.done.folder`, a file shared and a folder rule lifted:
  « Les fichiers du dossier « {$name} » sont de nouveau synchronisés : ils sont importés comme de nouveaux fichiers »
- `files.resync.lifted`, nothing shared (`name` is the folder, else the path):
  « La règle « Ne pas synchroniser » de {$name} est retirée »
- `files.resync.failed`, an alert (FM1A5-6):
  « {$name} n'a pas pu être resynchronisé et reste sur votre ordinateur. Réessayez. »
- `files.notSynced.builtin`, a built-in's tooltip: « Ce fichier reste sur votre ordinateur »

### The seam and the wire

Go answers the lift in two steps; rules and matching stay in Go (FD-6 « un seul prédicat »).

- `Project.LiftPreview(rel, folder) (LiftPlan, error)`: a dry run. `LiftPlan{Folder, Freed}` is the outermost ruled
  folder, spelled as `rel` spells it (empty: none), and the listed files that would stop being excluded. It changes
  nothing.
- `Project.LiftOptOut(rel, folder)`: the lift, one operation under `p.mu`. It removes the path's own rule first, then
  the folders from inner to outer, and stops at the first error. The outermost rule goes last, so a failure under a
  folder rule shares nothing.
- The count is `Freed` filtered by the webview's `discoverable`; 0 for a reader. It may be higher than what is then
  published: `discoverable` does not judge a file that is not text, an empty file held one more pass or ED-13's bounds,
  which the pass judges when it reads. Too high is the safe side of an irreversible question. Files may also appear
  between the two calls; the dialog already says that later files are shared too.
- `FileDocs.resync(path, folder, confirm)` asks `confirm({ folder, count })` when a folder is named and the count is
  at least 1. It resolves to `{ shared, folder }`: `shared` counts the files of `Freed` that the pass it ran did
  publish (never the previewed count), `folder` is the lifted ruled folder (empty: none). It resolves to `undefined`
  when she cancels (no `confirm`: nothing is lifted).
- The preview and the question come before the queue job, the lift inside it: an open dialog must not hold the
  reconciliations and publications of the queue (FM1A5-T15).
- A preview or a lift that fails leaves the queue as a rejection of `resync`, which is not the `undefined` of a cancel.
  The queue logs and swallows a job's error, so `resync` keeps it and throws it after the job. `workspace.resync` lets
  it through and refreshes the listing in any case (a lift may have removed some rules). The banner and the row menu
  share one handler, which shows the outcome: nothing on cancel, one of the texts above otherwise.
- `workspace.resync` supplies the dialog, so the banner and the row menu share one flow.
- File list: `fileListVersion` 2 → **3**. An entry is `flags u8 | size u64 | len u16 | path | rule u16`. Flag bit 4
  (16), `Liftable` (`project.File`, `ProjectFile.liftable`): her rules alone keep the file private, no built-in does.
  `rule` is the length in UTF-8 bytes of the prefix of `path` that is the outermost ruled folder (`File.RuleFolder`,
  `ProjectFile.ruleFolder`), 0 for none; set for owned files too. The webview's strings are UTF-16: its decoder takes
  the first `rule` bytes of the path's UTF-8, requires the next byte to be `/`, then decodes them; its encoder writes
  the UTF-8 length of `ruleFolder`. Refused: a length that is not a folder of the path, a flag above 31, and flag 16
  without flag 4 (`bad file entry`).
- Names the tests hold: `encodeLiftPlan` and `decodeLiftPlan` in `frontend/src/store/files.ts`,
  `encodeLiftPreview` in `frontend/src/store/protocol.ts`, and the disk's method `liftPreview`.
- New store operation `OpLiftPreview` (31), a path operation. Data: one byte, 0 file or 2 folder. Answer:
  `version u8 (1) | len u16 | folder | count u32 | count × (len u16 | path)`
  (`EncodeLiftPlan`, `DecodeLiftPreview`; webview `decodeLiftPlan`). `OpSetOptOut` is unchanged.
- Vectors: `internal/bridge/testdata/fm1a5_wire.json`, read by Go and by the webview; the `lift` cases of
  `internal/project/testdata/optout.json`, read by Go and by the fake disk.
- The implementation also moves what still says version 2: the file list vector of
  `internal/bridge/testdata/storestream.json`; `internal/bridge/ex0_test.go` (`TestEX0FileListV2`);
  `internal/bridge/codec_limits_test.go` (entry layout, exact limit); `internal/bridge/export_test.go`
  (`DecodeFileList`); `frontend/src/store/files.test.ts` and `protocol.test.ts` (« file payload decoders »);
  `internal/bridge/storestream_test.go` (« unknown op 31 », now a known operation); the `fakeStorage` of
  `internal/bridge/claimtext_test.go`, which needs `LiftPreview` to compile; the mutant
  `MX13` of `scripts/netsim/mutants.toml`, whose `before` is `fileListVersion = 2` and would no longer apply. The two
  EX0 test names stay: `gates/EX0.toml`, MX12 and MX13 want them.

### Texts the decision contradicts, to amend with the code

- `docs/protocol/spec.md` FD-6: « retire la règle, et rien d'autre ». It gains « « Resynchroniser » sur un fichier ou
  un dossier retire toutes les règles de cet appareil qui le couvrent, la sienne et celles des dossiers au-dessus. »,
  with a `docs/protocol/CHANGES.md` entry (title, plan and gate, a table « Constat | Changement | Où », why no model:
  `FileDocs.tla` `Resync` already lifts the whole `Rule(d, q)`; no message between peers changes).
- `docs/adr/0050-discovered-files-shared-by-default.md`: « only lifts the rule ».
- `docs/design/spec.md` §4.42: « « **Resynchroniser** » retire la règle. »
- `internal/project/optout.go`, comment of `LiftOptOut`: « it lifts nothing else ».
- `frontend/src/workspace/files.svelte.ts`, comment of `resync`: « lifts the rule and nothing else ».

### Alternatives set aside

- **Exception for that file only** (`!` line). gitignore, the rule format of IG-3: « It is not possible to re-include a
  file if a parent directory of that file is excluded » (<https://git-scm.com/docs/gitignore>). It would need another
  shape for folder rules and negation in Go's matcher, which reads none. Syncthing does allow `!` with first match
  wins (<https://docs.syncthing.net/users/ignoring.html>), which is not our format.
- **Lift the folder rule silently.** It would share every private file of the folder from one file's button,
  irreversibly.
- **Disable the file's button and point to the folder menu.** Two steps for one intent, and the folder menu needs the
  same confirmation anyway.
- **Count in the webview from the listing.** The listing does not say which other rules cover a file; the webview
  would copy Go's matcher.
- Dropbox's ignored folders are undone on the folder itself; its help page says nothing about one child
  (<https://help.dropbox.com/sync/ignored-files>).

## 4. Second finding (severity 2): the stale toast

Belongs here (it is in the FM1a5 line). Two slots hold toasts: the « Annuler » offer (`#undo`) and the blob notice
(`#toast`). `#offerUndo` ends the previous offer only, and `ReplacedToast.svelte` shows the offer over the notice: once
« Annuler » consumes the offer, the older notice shows again if still alive. Fix: an offer for F ends the notice about
F (FM1A5-5).

## 5. Executable spec

| Test | Rules | On 8eb13326 |
|---|---|---|
| `TestFM1A5LiftVectors`, `FM1A5-V1` (`lift` cases, Go and fake) | 1 | red |
| `TestFM1A5LiftPreview`, `TestFM1A5ListingRules` | 2, 3, 4 | red (no such symbol) |
| `TestFM1A5LiftStoreFailure` | 6 | red |
| `FM1A5-T12`, `T13`, `FM1A5-C8`, `C9` (the failure in the webview) | 6 | red |
| `FM1A5-T15` (`files.discover.test.ts`: the question holds no queue) | 3 | red |
| `TestFM1A5*Wire`, `LiftPreviewData`, `FuzzDecodeLiftPreview`, `FM1A5-W1..W4` | wire | red |
| `FM1A5-T1`…`T4`, `T9`…`T11`, `T14` (`files.discover.test.ts`) | 1, 3 | red |
| `FM1A5-T5`, `T6` (`files.restore.test.ts`) | 5 | red |
| `FM1A5-T7`, `T8` | 5 | green (guards: other file, `replacedMany`) |
| `FM1A5-C1`, `C2` (`Sidebar.test.ts`) | 2, 4 | red |
| `FM1A5-C3`…`C5`, `C7` (`Files.fm1a5.test.ts`) | 3 | C3 green (guard); C4, C5, C7 red |
| `FM1A5-C6` (the dialog's text and plural) | 3 | red |
| `FM1a-E2E-7` (banner, cancel, confirm) | 1, 3 | red |
| `FM1a-E2E-8` (row menu) | 1, 3 | red |
| `FM1a-E2E-9` (folder menu) | 2 | red |
| `FM1a-E2E-10` (built-in) | 4 | red |

E2E-7 to E2E-10 are in `frontend/e2e/fm1a5.spec.ts`, with two instances of their own (the shared rig
`frontend/e2e/fm1aRig.ts`): a project admits 256 text files (`MAX_TEXT_NODES`) and FM1a-E2E-1..6 use all of them.
Each builds its own folder, and Bob stays a writer. The file and its hooks set no timeout (the clock-bounds ledger
only shrinks, TB1): a wait that crosses the disk or the network is a `locator.waitFor()`, bounded by the runner's
30 s per test; the 5 s default stays for the local interface. For TB1d: the clock
census misses an `expect.poll` wrapped as `expect⏎.poll(` (`scripts/clock_bounds.py` matches one line), and it
lists a bare `toPass()` but not a bare `locator.waitFor()`, though both are bounded only by the test's time.

The Go tests of symbols that do not exist yet were run against symbol-only stubs (`go test -overlay`, outside the
tree): each fails on its own assertions. Against a throwaway prototype they all pass, and two wrong prototypes fail
(outermost rule removed first; ruled folder cut at the rule's length).

## 6. Gate and durations

`gates/FM1a5.toml` (not frozen). `clock-lint` is not a criterion: `pregate` and CI run it. Measured on 2026-12-30,
this machine shared, each criterion's command as written:

| Criterion | Measured | Cap |
|---|---|---|
| `vitest` (seven files) | 46 s | 120 s |
| `e2e` (Chromium, build and both files, stops at E2E-7) | 70 s | 240 s build, 600 s |
| `e2e-webkit` (same) | 103 s | 900 s |
| `go` (every package: the diff holds no test log) | 133 s | 600 s |
| `protocol` | 40 s | 300 s |
| `fe-check` | 440 s | 900 s |

`fm1a.spec.ts` alone, green on the base with the shared rig: 6 passed, 47 s (Chromium). E2E-7 to 10 each alone, red:
16 to 20 s. Green, on a throwaway prototype, both files (10 passed): 83 s Chromium, 2.0 min WebKit with the container.
There E2E-7 to 10 take 7.6 to 13.5 s each in WebKit (7 to 10 s in Chromium), under the runner's 30 s per test.

The 30 s default on the CI runner (review of 2026-12-30): the 4-20x slowdown measured for `test:py` in the shared
`ci` job does not apply to the e2e jobs. The Playwright reports of ten CI runs of 2026-12-30 for the same rig give,
worst CI run over fastest local run, 1.0 to 1.8 (E2E-1 1.4, E2E-2 1.0, E2E-3 1.3, E2E-4 1.0, E2E-5 1.8, E2E-6 1.6,
the `beforeAll` join 1.4); 190 e2e tests already run on CI under the default, the slowest green one at 23.6 s. The
slowest new test here, E2E-7 at 13.5 s, gives an estimate of about 25 s at worst on the runner. This is an estimate:
the new tests have never run on CI. After the candidate run, read E2E-7 to 10 and the hook in the `e2e-report-*`
artifact; CI has `retries: 1`, so a first timeout can hide behind a green run. If one takes more than about 20 s or
needs a retry, before the merge move E2E-7 to 10 back into `fm1a.spec.ts` as a second `describe` with its own rig and
hooks (the first rig stopped before the second starts, same ports): the file's existing `600_000` covers both, no new
clock site, E2E-6 keeps its 256 files.

CI reaches `fm1a5.spec.ts` without a list to edit: the e2e jobs list the whole suite (`playwright test --list`,
`.github/workflows/ci.yml`) and `scripts/e2e_shards.py` gives a file absent from `frontend/e2e/durations.json` the
median of the known ones until the next `--record`.
