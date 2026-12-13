# FM1a — review of the specification and model before the gate freeze

Complete tier. Codex out (2027-01-06); OpenRouter free models refused by the account's data policy (not changed:
the user's setting); cross-family reviewer: Gemini 3.8 Flash by API key. Blind Opus reviews alongside.

| round | reviewer | verdict | blocking items |
|-------|----------|---------|----------------|
| 1 | Opus (blind) | reject | unpublished document leaks after opt-out; in-place save never re-triggers discovery; peer node materialized at an opted-out path; claimed genesis identity overwritten before SettleClaim (+5 minor) |
| 1 | Gemini | reject | case/separator matching; dirty document leak (same as Opus 1); Resynchroniser mechanics; removed node rediscovered (+1 minor) |
| 2 | Gemini | accept | none; every round-1 finding closed |
| 2 | Opus (blind) | reject | flushing a document to her file could erase her own save; a folder rule also covers the suffixed name (+1 minor: retire, not release) |
| closure | Opus (blind) | accept | none; round-2 items and two model-found holes (`Recover`, `SwapSettled`) closed; one minor turned into a plan § 6 test line |

Every finding was first reproduced as a failing mutant, then fixed; each decision has a row « FM1a » in
`docs/autonomous-decisions.md`. Final model: FileDocs 94 runs (11 FM1a configs, 28 mutants, 13 witnesses), `mise
run formal` 650 runs green in 736 s. Full review texts: `~/inkwell-archive/2026-12-12/FM1a-reviews/`.

## Gates (`gates/FM1a.toml`, `gates/FM1a-e2e.toml`), before the freeze

| round | reviewer | verdict | blocking items |
|-------|----------|---------|----------------|
| 1 | Opus (blind) | reject | fuzz steps green with no fuzz target (`go test -fuzz` exits 0 on no match); consumers and guard tests not run; no mutant for the privacy and crash rules; e2e absences not ordered; SHEET-MU not proven unchanged; crash and opted-out view off the real path (+5 minor) |
| 1 | Gemini | (cut at its output limit) | the same fuzz false green; nothing new |
| 2 | Opus (blind) | accept with minor fixes | helper wait ban false red; order steps resumed mid-statement; E2E-6 could miss the discovery pass; bench floor; SHEET-MU's imported helpers — all applied |
| final | Gemini | accept | none; every round-1 and round-2 finding verified closed |

Measured red run on bf282d8 (logs archived in `~/inkwell-archive/2026-12-12/FM1a-gate/`): each criterion red for the
right reason (named tests, catalogues, bench line, `fm1a.spec.ts` or `MaxWatchedDirs` absent; SHEET-MU-01 and -01b
red alone on Chromium, WebKit and the native walk); formal, go-suite, protocol and netsim scenario 8 green as
regression guards.

## `gates/FM1ar.toml` (supersedes FM1a; `code-mutants` copy links internal/, docs/, protocol/, gates/)

| reviewer | verdict | notes |
|----------|---------|-------|
| Opus (blind) | accept | only that criterion changed; fixes the control run's false red (tests import ../../../internal/... JSON); no false green (scoped suites write nothing through the links; the mutated src/ is still loaded); internal/ alone would suffice |
| Gemini | accept | no finding |

## `gates/FM1ar2.toml` (supersedes FM1ar; mutant maps gain giveback, sharedhandle, refusedhandle, recoverstart, wroteit and H1)

| reviewer | verdict | notes |
|----------|---------|-------|
| Opus (blind, implementation round 2) | accept (gate part) | differs from FM1ar only by the header, five TS map entries and H1; every name matches a test that kills its mutant in the full run |
| Gemini | accept | no finding |

## Implementation reviews

| round | reviewer | verdict | findings |
|-------|----------|---------|----------|
| 1 | Opus (blind) | reject | an opted-out path adopted into a peer's shared document (high); a claim whose node G removed kept its document and keystrokes; restart recovery only inside a discovery pass; a retirement without a hash lost at restart; the `listed` mutant timed out (tests failing only after 20 quiet rounds) |
| 2 | Opus (blind) | reject | the four fixes hold; a new `await` in `open()` let another `open()` close the first file (OP1 review 2, 2b red); the plain-claim `optedOut` guard unkillable (kept as defence in depth, docs/autonomous-decisions.md); keystrokes typed while the private document was written back could be lost |
| 3 | Opus (confirmation) | reject | `open()` fixed; `#privateDoc` still lossy (asynchronous reopen; four refused write-backs dropped the text): design decision, an opted-out path never gets an editable handle (docs/autonomous-decisions.md) |
