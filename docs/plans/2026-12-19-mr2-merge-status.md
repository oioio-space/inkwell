# MR2 — main's CI after FM1b-4f3: a variant merge that says nothing, and a retry that meets the first run's variant

Tier: standard (a fix of `main`, « Cap à long terme » point 1). Gate: `gates/MR2.toml`. Run: GitHub CI 50104514768 on
`main` 4fe43264 (FM1b-4f3), job `ci-e2e-3` red, WebKit; the same test was green on 24ea260d. Residual → MR2b.

## 1. Failure and evidence

`frontend/e2e/history.spec.ts:149`, « B2 variants: branch, edit apart, merge (HIS-10, HIS-11, HIS-16) »:

- **Attempt 1**: after « Fusionner », Alice's text never holds « Dans la variante » (line 186, `expect.poll`).
- **Retry**: strict-mode violation, two rows « Variante « procédure courte » » (line 170, then 174).

What the CI trace shows (artefact `playwright-traces-3-1`, extracted to `~/inkwell-archive/scratch/mr2/b2trace1/`):

- the variant's text was typed and saved: four storage saves of the variant document, the last 5 ms before the click
  on « Revenir au texte principal »;
- the click on « Fusionner » landed inside the button's box (Playwright's action done at 233730; the frame at 233751
  shows the same layout);
- from then until the failure: no storage save and no sync message of the main document's merge, no storage load, no
  notice in the DOM, no page or console error. `mergeVariant` (`frontend/src/history/versions.ts:234`) never wrote:
  its first write, the « Avant fusion » version, would have been saved.

Ruled out for the observed path (each from the trace and the code at 4fe43264):

- `history.#handle` undefined at the click: `detach()` (`frontend/src/ui/history/history.svelte.ts:291-303`) clears
  `#handle` and `doc` together, and `rows` (`history.svelte.ts:496-499`) is empty without `doc`; the variant row and
  its « Fusionner » button were on screen after the click.
- `readOnly`: the button is `disabled={history.readOnly}` (`frontend/src/ui/history/HistoryPanel.svelte:149`) and was
  enabled in the frame after the click.
- ES1's `integrate`/`writeAt`: `mergeVariant` takes that branch only when `opts.skip` is set
  (`frontend/src/history/versions.ts:266`); its only source is `history.skip` through `#guarded()`
  (`history.svelte.ts:683`), declared at `history.svelte.ts:170` and assigned nowhere in production, so `main.merge`
  runs instead.
- FM1b-4f3: `repo.removeFromCache` is called by `FileDocs` only at `frontend/src/workspace/files.svelte.ts:1286`
  (`release()`, ids pushed at line 1272: an opened file's genesis id) and `:1537` (`#dropDoc`, called with a file's
  genesis id at lines 1388, 1559, 2060, 2320); a variant's document is created by `fork` and is never a genesis id.

Two hypotheses remain open; **neither was observed**, and this trace cannot tell them apart:

- **(a)** the click never reached `history.merge` (an event lost between the input and the handler);
- **(b)** `#variantHandle` (`history.svelte.ts:702-717`) waited in `repo.find` on a cached variant handle that was not
  READY. automerge-repo 2.5.6's `Repo.find` returns at once only for a READY handle and waits otherwise; the 15 s
  bound (`AbortSignal.timeout(15_000)`) is a property of the code, not an observed wait. If (b) happened, the test's
  5 s poll ended before the abort.

Whichever holds, the code lets the person click « Fusionner » and see nothing for up to 15 s (b), or ever (a). That
is a product defect on its own: Nielsen's first heuristic, visibility of system status
(<https://www.nngroup.com/articles/ten-usability-heuristics/>), and the response-time limits — 0.1 s for a reaction to
feel immediate, 1 s for the flow of thought to stay unbroken, beyond which the system must show it is working
(<https://www.nngroup.com/articles/response-times-3-important-limits/>). `merge` today shows nothing until `find`
settles, and nothing at all on five of its exits: its three early returns (`!handle`, `!repo`, `readOnly`;
`history.svelte.ts:732-735`), `mergeVariant`'s guards (entry missing or already merged, a document not loaded), and an
unexpected error, which `#try` rethrows into a promise nobody handles.

Not reproduced: 207 instrumented runs under the CI's pinned WebKit (`mise run e2e:webkit`): at 2 CPUs, 200 of 200
passed; at 1 CPU, 6 passed and the 7th failed earlier, at pairing (« Seul »; kept as
`~/inkwell-archive/scratch/mr2/out2/cpu1-run7-pairfail.out`; CPU starvation not shown to be the cause); 19 earlier runs
passed.

The retry's failure is reproduced and its cause proven: `mise run e2e:webkit -- e2e/history.spec.ts -g 'B2 variants'
--repeat-each 2 --retries=0 --workers=1` on `main` → 1 passed, 1 failed with the strict-mode violation (log
`~/inkwell-archive/2026-12-19/mr2-repeat2-main.log`). Alice and Bob are instances shared by every spec; `clear()`
(`frontend/e2e/helpers.ts:255`) empties the text only, so the first run's variant stays in `meta.variants` and the
second run's row locator matches two rows.

## 2. Fixes

1. **`history.merge(variant)` shows its progress at once and every way it ends.**
   - Synchronously, before any `await`: `merging = variant.url` (a new `$state`) and
     `notice = t("history.merging")` — fr « Fusion de la variante… », en « Merging the variant… ». The notice is the
     panel's existing `role="status"` line (`HistoryPanel.svelte`, `data-testid="history-notice"`), so screen readers
     hear it too; no new component (UI coherence rule: the panel's own notice).
   - While `merging === v.url`, that variant's « Fusionner » and « Abandonner » are disabled: abandoning a variant
     being merged, or merging it twice, has no meaning.
   - A second `merge` while one is pending does not start a second `find` (the `merging` state is the guard).
   - The early returns say why, instead of nothing:
     - `readOnly` (the role was lowered between the render and the click): `history.readonly`, the words the disabled
       buttons already carry as their title (« Vous pouvez lire et comparer, pas modifier… »): the same reason, in the
       same words;
     - no open document or no repo (`!handle`, `!repo`): a **new key `history.merge.unavailable`** — fr « La fusion
       n'est pas possible pour l'instant. », en « Merging is not possible right now. ». « Introuvable » would blame the
       variant, which is not the cause.
   - Each exit after the start clears `merging` (in a `finally`) and leaves a precise notice:
     - merged: the notice is cleared, or `history.held` as today (`#try`);
     - a refused size: `history.refused` (`#try`, as today);
     - `find` rejected or aborted (15 s), or an invalid address: `history.variant.missing` (as today);
     - `mergeVariant` wrote nothing (`merged: false`): if the variant's entry says « merged » (a peer merged it
       meanwhile, or a second click after a first merge), a **new key `history.merge.already`** — fr « Cette variante
       est déjà fusionnée. », en « This variant is already merged. »; otherwise (entry gone, a document not loaded)
       `history.variant.missing`. Decision: one new key rather than reusing « introuvable » for the merged case,
       because telling a person a variant cannot be found when it was merged is a wrong message (Nielsen's ninth
       heuristic: error messages say precisely what happened); the other guards are exactly « cannot be found right
       now »;
     - an unexpected error (anything but `TooBig`, which `#try` rethrows today): the « Fusion… » notice is cleared,
       `error` is set to its message — the panel's existing `role="alert"` line (`HistoryPanel.svelte:102`), as
       `refresh()` reports a failed analysis — and the error is **rethrown after that cleanup**: `merge` returns its
       promise, which rejects, so the defect still reaches the page's unhandled-rejection reporting as it does today,
       instead of being swallowed.
       A new `merge` clears `error` and `notice` when it starts (as `#try` clears `notice` today), so an alert left by
       a failed merge never outlives the next one; MR2-8 checks it.
   - **A file switched while a merge is pending** (`detach()`, also run by `attach()`): `detach()` clears `merging`,
     so the next document's view starts with no merge in progress. The merge itself continues into the main document
     captured at the click: the variant belongs to that document, the person asked for that merge, and the write is a
     plain CRDT change saved and synced like any other, whether or not the document is on screen. Its end writes
     neither `merging`, `notice` nor `error` once the view shows another document (the end checks that the attached
     handle is still the captured one); an unexpected error is still rethrown. Set aside: cancelling the merge on
     detach — the person would lose an action they asked for, silently, because they switched files.
   - `refresh()` (analysis after every change, including the merge's own) does not touch `notice` today
     (`history.svelte.ts:440-465` writes `error` and `busy` only); a test keeps it so, or the « Fusion… » status
     would vanish at the first change while the merge is still pending.
   - Keys go into `frontend/src/i18n/fr.json` (the source catalog) and `en.json` (`i18n.test.ts`: the same keys in
     every language), and `frontend/src/i18n/messages.d.ts` is regenerated with `node scripts/i18n-types.mjs`
     (`i18n1a.test.ts` checks it equals the generated file). No desktop key, so `scripts/i18n_gen.py` is untouched.
   - What this buys for the residual (→ MR2b): every exit of `merge` is now visible in the DOM, so the
     `error-context.md` of a future failure names the case: no status at all → (a); « Fusion de la variante… » still
     shown → (b); « introuvable » → the abort of (b) or a missing entry; an alert → an unexpected error.
   - Alternatives set aside: a longer poll in the test (silences the symptom, rule « jamais un délai relevé »); a
     shorter `find` abort (does not tell the person anything sooner, and would fail a slow but working peer); a
     spinner component (the panel already has a status line; Adwaita uses the status text, not a new widget, for
     an in-panel action).
2. **The e2e test names its variant uniquely per run**: `procédure courte <suffix>`, the suffix from
   `test.info().repeatEachIndex` and `test.info().retry` (deterministic, readable in a trace), and every row locator
   (open and « fusionnée ») matches that exact name, its regular expression escaped: the test asserts that the
   « fusionnée » row is this run's variant. A retry or a repeat never meets an
   earlier run's variant. No timeout raised, no assertion removed. Emptying `meta.variants` in `clear()` is set aside:
   it would need a test-only write path into the document, and the shared instances are the suite's design (fast
   pairing once).
3. **Residual → MR2b (standard)**: when the CI shows the failure again, read the status in `error-context.md`,
   name (a) or (b), then fix that cause at the root (for (b), how a variant handle cached by `fork` or `editVariant`
   can be other than READY in automerge-repo 2.5.6). Also in MR2b: the 1-CPU pairing failure, seen only under CPU
   starvation, to be explained if it appears under the CI's conditions.

## 3. Proof (gate `gates/MR2.toml`)

- `vitest`: the new `frontend/src/ui/history/history.mr2.test.ts`, tests MR2-1 to MR2-10, plus every suite that
  imports a changed source (`vitest related`), the i18n suites among them:
  - MR2-1: notice and `merging` set before `repo.find` settles (`find` held unsettled through `vi.spyOn`);
  - MR2-2: `find` resolves → merged, the variant's text in the main document, notice and `merging` cleared;
  - MR2-3: `find` rejects → `history.variant.missing`, `merging` cleared;
  - MR2-4: a second `merge` while pending → `find` called once;
  - MR2-5: the drawer rendered with `PanelSide` as in `history.test.ts` → while pending, « Fusionner » and
    « Abandonner » disabled and a `role=status` shows « Fusion de la variante… »;
  - MR2-6: merging a variant already merged → `history.merge.already`, `merging` cleared;
  - MR2-7: the early exits → `readOnly`: `history.readonly` and no `find`; detached (no handle): `history.merge.unavailable`;
  - MR2-8: an unexpected error after `find` (the variant handle's `doc()` throws) → `merging` and the « Fusion… »
    notice cleared, `error` holds the message, and the promise `merge` returned rejects with that error; a following
    successful merge clears `error`;
  - MR2-9: `detach()` (then `attach()` of another document) while pending → `merging` cleared at once; when `find`
    then resolves, the captured main document holds the variant's text and marks it merged, and the new view's
    `notice` and `error` are unchanged;
  - MR2-10: `refresh()` while pending → the « Fusion de la variante… » notice and `merging` stay.
- `code-mutants`: catalogue `frontend/src/ui/history/mr2.mutants.toml`, written with the code (its anchors exist only
  then), holding exactly the ids the gate names, each applied to a copy and failing its named test: `syncnotice`
  (MR2-1), `clearonfail` (MR2-3), `once` (MR2-4), `disable` (MR2-5), `guardnotice` (MR2-6), `earlyexit` (MR2-7),
  `rejectclean` (MR2-8), `detachclear` (MR2-9), `refreshkeeps` (MR2-10).
- `i18n`: the three keys in `fr.json` and `en.json` with the words above, and in `messages.d.ts`.
- `e2e-variants`: under the CI's WebKit, B2 twenty times without retry (red on `main`: the second repeat fails), then
  the whole `history.spec.ts` once, each run's exit status checked; JSON reports under `gates/MR2/`.
- `structure`: the B2 test fills no fixed variant name, builds it from `test.info()`, and matches the « fusionnée »
  row by that name.
- `types` (Biome, svelte-check), `inventory` (the red run filed under MR2 in « Travaux en cours », removed once `main`
  is green), `simplify-report`.
