# I18N1b - blind pre-freeze review

Review of the step plan `docs/plans/2026-11-29-i18n1b-language.md` and the draft `gates/I18N1b.toml`, 2026-11-29,
verdict « freeze after fixes ». Each finding, then what changed; the changed criteria were rerun once (witnesses,
round 3).

## Majors

1. **The server path is build-tagged, the gate never ran it.** `TestI18N1bL1ServerReadsAcceptLanguage` lives behind
   `-tags server`, which the untagged `go test` of `go` does not compile, so the test would read « absent » forever,
   or pass on an untagged stub. → `go` adds `go test -tags server -count=1 -json -run
   '^TestI18N1bL1ServerReadsAcceptLanguage$' ./internal/app` (its own report, `go-server.json`, cap 90 s) and looks the
   test up in that run only; a new untagged `TestI18N1bL1DesktopIgnoresAcceptLanguage` proves the desktop build never
   reads the header; mutant LB15 « the desktop build reads Accept-Language » is caught by it (`mutants` maps LB15 to
   `internal/app`, L-1). Plan L-1 and §4.
2. **SAV-02 dropped instead of fixed.** Its failure on the unchanged tree has a cause: I18N1a-E1/E2 type into the shared
   Alice, and SAV-02 then reads that document. → Named edit of `e2e/i18n1a.spec.ts`: its tests start their own
   instance (`startInstance` on the spare port, a fresh profile, stopped in `afterAll`) and go to `SPARE_URL`;
   nothing else changes, and `e2e` checks the file against the merge-base's text with exactly the two replacements.
   SAV-02 is back in the replays. Prototype of the edit (Biome clean): the eight replays, SAV-02 included, passed at
   their first attempt (witnesses). Plan §3.4 and §3.7.

## Minors

3. **The glibc departures are not declared.** → Plan §6 and the decision row: glibc ignores `LANGUAGE` only when the
   effective locale is exactly `C` (`C.UTF-8` does not disable it) and uses `LANGUAGE`'s list with no fallback to
   `LANG`; here `C.<charset>` disables it too and the locale follows the entries, each with its reason. L-1 now says an
   empty locale is `C`, with the vector « `LANGUAGE=fr`, no `LANG`: list empty → en ».
4. **Two `Set` calls can interleave their writes.** → L-5: `Set` and the write of `language.json` under one mutex; two
   windows choosing at once leave the file with one of the two and the answer equal to the file (in
   `TestI18N1bL5ChoiceIsKeptPerDevice`).
5. **The live switch reached only template texts.** → L-7 lists the imperative sites found at step 1, rebuilt on
   `i18n:language`: `editor/changeGutter.ts:198` (tick titles), `present/PublicWindow.svelte:24` (`document.title` in
   `onMount`), the CodeMirror extensions (`editor/setup.ts`, a compartment), `preview/actions.ts`; toasts and banners
   keep key and arguments, not text. A catalog load is applied only if its event is still the latest: new Vitest title
   `I18N1b L-7 a switch to A then B ends in B, whichever catalog loads first` (in `frontend`'s list) and mutant LB18
   (a stale load applied).
6. **Two rules without a mutant.** → LB16 « a non-coded error sent as its text » (L-9) and LB17 « the choice written in
   place or 0644 » (L-5), both `internal/i18n`, in `mutants`' table and run list.
7. **`pkg:lint`'s 60 s cap not measured.** → Run alone: exit 0 in 1 s (witnesses).
8. **The darwin cgo path is never built before the merge.** → Plan §5, step 6: a green GitHub run of the candidate
   branch (`scripts/candidate.sh I18N1b`) before the merge; the local gate vets Windows and cannot build darwin.

Also, at the reviewer's request: the `docs` pointers (the main plan's I18N1-b line, PROGRESS's I18N1 line, W88) and the
five `→ I18N1-b` rows of `docs/autonomous-decisions.md` are written, so `docs` is green at the freeze. Found while doing
it: PROGRESS records the owner's agreement (2026-11-28) to I18N1-e's spending, so the plan's reason for moving the
§10 pilot is now the scope (the pilot fixes translators only I18N1-e uses), not a pending agreement.
