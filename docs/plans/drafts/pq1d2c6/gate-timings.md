# PQ1d2c6 — gate timings and red run (step 1 draft, 2026-12-09)

Gate: `gates/PQ1d2c6.toml` (complete tier, `max_minutes = 45`), a draft until the cross-family review. Measured on the
step-1 tree (worktree from `d679d80` plus the step-1 files), one command at a time through `scripts/heavy.sh`, each
criterion command extracted from the TOML and run by hand with `bash` (never `mise run gate`).

**Machine load.** No other heavy job ran during the measurements (load average 1.2 to 2.6, no `heavy.sh` queueing).
Build and test caches were warm: the figures are warm-cache figures, and the caps keep at least a 2 times margin on
every measured row (1.9 times on the root regression, which `internal/app` dominates) for a cold cache.

## Measured (green or red, wall seconds)

| Criterion | Command | Wall | Cap | Note |
|---|---|---|---|---|
| `lint` | `mise run lint` | 4 s | 60 | no Go change yet |
| `pregate` | `mise run pregate` | 6 s | 90 | needs the override entry for `scripts/tla-check.sh` (below) |
| `spec` | python, spec.md normalised | < 1 s | 20 | green: the step-1 spec is written |
| `tla` | 18 runs (16 AskMutual + `IV1PQAsk` + `IV1PQFingerprintEdOnly`), no cache | 38-43 s (38 s after review round 1: `MaxTries` 4, MA10) | 90 + 10 | green: model and runs exist |
| `vectors-match-draft` | python | < 1 s | 30 | red: the corpus has no new case yet |
| `vectors-go` | generator + `cmp`, grep, `go test -json` by id | 0.2 s + 0.5 s | 20 + 90 | measured on today's corpus; the new cases add a few ms |
| `vectors-ts` | Vitest JSON report, `packages/protocol` | 1.6 s | 60 | |
| `fuzz-entry` | `go test -fuzz -fuzztime=10s` | 12.5 s (proxy: `FuzzReplyDecode`) | 60 | `FuzzParseEntry` does not exist yet |
| `go-named` | protocol `./fingerprint ./invite`, `internal/invite`, `internal/app`, p2p, `-race -count=2` | 7.5 + 8 + 6.6 + a few s | 180 | the 12 new tests are absent; the ancestors pass |
| `app-lan` | `internal/app` LAN tests, `-race -count=2` | 6.6 s | 120 | |
| `go-mutants` | catalogue G1-G13, runner copied from PQ1d2c4c | 37 s (rehearsal below) | 300 | 21 test runs over `internal/invite`, `internal/app`, `internal/transport/p2p`, protocol `./invite`, `./fingerprint`, `./conformance`; a cold `internal/app` build can add 60 s |
| `ts-named` | Vitest `src/ui` + `src/i18n` (385 tests) | 6 s | 60 | |
| `ts-mutants` | structure + Vitest | < 1 s + 6 s | 40 + 10 | |
| `i18n-strings` | python | < 1 s | 30 | |
| `e2e` | `mise run e2e:webkit`, ASK-1/2/4/5 | 44 s (35.7 s of tests) | 360 | the gate runs six (ASK-6 and ASK-7 added); a cold `e2e:build` can add 1-3 min |
| `regression` | protocol `./...` | 34 s | 90 | |
| `regression` | root `-race`: transport, invite, app, i18n, cmd/inkwell | 180 s (`internal/app` 178 s) | 360 | |
| `regression` | p2p `-race -run 'Lobby\|LinkProof\|Proven'` | 6 s | 60 | the whole p2p suite under `-race` did not finish (below) |

Caps sum (rule G-1, `scripts/gate.py` `criterion_caps` per criterion, then `deadline_problem`): 60 + 90 + 20 + 100 + 30
+ 110 + 60 + 60 + 180 + 120 + 300 + 60 + 50 + 30 + 360 + 510 = 2140 s = 35.7 min <= 45 (9.3 min margin);
`deadline_problem` and `spec_tests_problem` (G-2: the regression criterion runs `cd protocol && … go test ./...`) both
return `None`. `gate.py` has no dry or lint mode: both functions were imported and called on the parsed TOML. Expected
real wall of a passing gate: about 8-11 min.

**The plan's first sum (2660 s = 44.3 min) left no margin**, so the regression criterion was narrowed to the touched
packages and their consumers. **`internal/transport/p2p` under `-race`**: `go test -race -count=1 -timeout=590s
./internal/transport/p2p` ended with `panic: test timed out after 9m50s`, no `FAIL` line before it. Whether a test
hangs or the suite is only slow under `-race` was not concluded (open, outside this block's change). The gate runs the
p2p tests that touch the change (lobby streams, link proof, proven key: 6 s) plus the named `TestLobbyCallProvenKey` and
`TestLobbyV2ProvenKeyToHandler`; the whole p2p suite still runs in `mise run ci`.

## Red run (each criterion run by hand on the step-1 tree; regression measured above, not re-run)

| Criterion | Result | Why |
|---|---|---|
| `lint` | green | no Go change yet |
| `pregate` | green | after the override entry below; before it, `gate.py --base-guard` failed on `scripts/tla-check.sh: gate dependency changed` |
| `spec` | green | spec, CHANGES and README are step-1 deliverables |
| `tla` | green | 18 verdict lines exactly, as listed |
| `vectors-match-draft` | **red** | `fingerprint.json` has 11 cases (want 29), `lobby2.json` 85 (want 98); the 18 `fingerprint_entry` ids absent |
| `vectors-go` | **red** | `protocol/cmd/vectors/lobby2_test.go` has no `lobby_ask_check` decoder (the independent runner) |
| `vectors-ts` | **red** | `packages/protocol/fingerprint.test.ts` is not yet the independent noble runner of `fingerprint_entry` |
| `fuzz-entry` | **red** | `FuzzParseEntry absent`. The first version was vacuously green (`-fuzz` with no matching target exits 0, `ok … 0.002s`); the criterion now checks that the target exists first |
| `go-named` | **red** | 12 tests absent: `TestParseEntryVectors`, `TestParseEntryReadsIndices`, `TestWelcomeStep8Vectors`, `TestAskCheckOrder`, `TestAskComparesBeforeWrite`, `TestAskWordsDifferNoRetry`, `TestAskRetryRechecks`, `TestAskWordsOfTheAskConnection`, `TestAskStep8HostBound`, `TestAskHonestJoins`, `TestAskIllegibleConnectsNothing`, `TestLobbyCallProvenKey`; every ancestor named passes |
| `app-lan` | **red** | `TestLanAskWithHostWords` absent; `TestLanAskAndAnswer` and `TestNearbyShowsChosenName` pass |
| `go-mutants` | **red** | `internal/invite/pq1d2c6.mutants.toml` absent |
| `ts-named` | **red** | J6v, J7v, J8v, S9w absent |
| `ts-mutants` | **red** | no `withMutant` tagged U1-U4 with `.rejects.toThrow(` in J6v, J7v, J8v, S9w |
| `i18n-strings` | **red** | the 12 keys (`join.verify.*`, `error.ask-words-*`, `share.visible.words*`) absent in both catalogues |
| `e2e` | **red** | the source check: ASK-6 and ASK-7 are not tests of `ask.spec.ts` (and their three assertions absent) |
| `regression` | green (measured) | the ancestors pass today |

## Things the code step must know

- `scripts/tla-check.sh` is a gate dependency: the step-1 edit (15 `AskMutual*` runs, shard 2/3) has an entry in
  `gates/guard-overrides.json` (id `632e9c6d…`, decision = the plan). Any further edit of that file changes the hash.
- The vectors are not in `protocol/vectors` at the freeze (they would turn `ci` red); the code step generates them and
  the criteria pin them to `vectors.md` (memory rule « freeze keeps main green »).
- The `go-mutants` runner is the PQ1d2c4c one, copied with the G1-G13 want-map. Rehearsal (2026-12-09, after review
  round 1, load average 0.6): the criterion's Python, unchanged except its want-map (today's tests of the same packages
  in the same shape: G1 an `internal/invite` test plus `internal/app` `TestLanAskAndAnswer`, G6-G11 a package test plus
  a `TestCorpus/<file>/<id>` subtest, G12 `internal/app` `TestAskOutcomeCodes`) and a throwaway catalogue of 12
  comment-only mutants in the files the real ones will touch (`internal/invite/flow.go` ×5, `protocol/invite/lobby2.go`,
  `protocol/invite/welcome2.go` ×2, `protocol/fingerprint/fingerprint.go` ×3, `internal/app/invites.go`). A comment
  changes the file's hash, so each forces the same recompiles and relinks as a real mutant. Repository copy, 20
  `go test -json` runs, every test seen running, each mutant correctly reported as surviving: 12.4 s wall (31 s user),
  exit 1 as expected. After review round 2 added G13 (`internal/transport/p2p`, `TestLobbyCallProvenKey`), the same
  rehearsal with a 13th comment-only mutant in `internal/transport/p2p/lobby2.go` running a p2p lobby test: 21 runs,
  37.2 s wall (the p2p rebuild adds about 25 s), exit 1 as expected. Cap 300 s (480 before): an 8-fold margin over
  the warm figure, still above a cold `internal/app` build.
- The e2e ancestors ASK-1, ASK-2, ASK-4 and ASK-5 must now type the host's words on the joiner before asking.
