# FM1a4 — shard 4 after SI2: a kill point that raced, and PRS-37 (standard)

Candidate run 49114949294 (FM1a2 on SI2), WebKit shard 4: FM1a-E2E-6 failed twice, PRS-37 timed out twice, N29
flaky; every other job green. Rigour: standard (an end-to-end test whose observation was wrong, and a slow page;
the protocol, its models and the spec are unchanged).

## 1. FM1a-E2E-6: the kill point was a race, and its promise was wider than FD-4

Evidence: the failure is `expect(bob bulk rows).toBeLessThan(250)`, received 250, both attempts
(`fm1a.spec.ts:166`). The test waited for Bob's first row and then required fewer than 250: Bob's rows are the
nodes of G, which one pass writes in a single change (`#publishFile` → `#writeNodes`), and with SI2 Bob applies
them in one go. Bob's partial count was never a property of Alice's pass, only of Bob's speed.

Reading the spec while fixing it showed a second defect. FD-4 (« Seule une publication interrompue est reprise »,
« Règlement sans nœud », `docs/protocol/spec.md` §4.10.1) says that a crash after the write-ahead mark and before G
is saved retires the path: the file stays on her disk, is listed in the FD-8 banner, and is not shared until its
bytes change. FM1a's plan §6 said « the kill lands somewhere in the pass, and every place must end the same way »
(every file at Bob): that is false for the window between the first mark and G's save. The old test passed only
because its kill landed after G reached Bob.

## 2. Fix (test only)

The kill is placed by what Alice's disk says, not by a race, and in the window FD-4 resumes by publishing:

- the test reads Go's record of each `bulk/` path (`.inkwell/owned/repo/f/<hex SHA-256 of the path>~`, JSON behind
  the store header; `internal/project/owned.go`, `internal/store/kv.go`): `claimedDoc` set means a pending claim,
  `nodeWritten` the mark. No `__inkwell` hook: the store is the state the restart reads;
- it kills once one claim is pending, and asserts at that read that none is marked and Bob has fewer rows than
  files. Claims are one Go call each, in order, and the marks come after the whole claim phase and the flush, so
  the first pending claim leaves about 249 claims between it and the first mark;
- after the restart, it waits until no claim is pending on her disk, and asserts that none is retired. FD-4 lets
  only a claim marked « node written » end with no node, so a retirement here is a defect of the resumption. The
  mutant `FM1a4-ResumeRetires` (an unmarked claim retired at the restart) fails here, with that message, well
  under the playwright mutant budget.
- the rest is unchanged: « Synchronisé » on both, one row per file, Bob's disk equal to hers.

Why this shape (sources): crash-consistency testing places each crash at a persistence point the test can name,
and checks recovery from that point. CrashMonkey's B3 method replays the recorded writes up to a chosen fsync and
then checks recovery (Mohan et al., OSDI 2018, TOS 2019:
https://www.usenix.org/conference/osdi18/presentation/mohan,
https://www.microsoft.com/en-us/research/publication/crashmonkey-and-ace-systematically-testing-file-system-crash-consistency/).
Here the persistence points are Go's atomic record writes (`ClaimText`, `MarkNodeWritten`), and the test names the
one it crashes after. Two alternatives were rejected:
- a test hook in the page, which FM1a's plan rules out and which would observe the page, not what survives the
  kill;
- a slowed-down pass, which would change the product for a test.

Playwright's guidance agrees: wait on an observable state with `expect.poll`, never on timing
(https://playwright.dev/docs/test-assertions#expectpoll).

The window after a mark is FD-4's retirement, already proved by the model (`FileDocs`, mutants `ResumeByPresence`,
`ReleaseUnwritten`) and by FM1a's Vitest; it is not this test's.

## 3. PRS-37: slower since FM1a

Evidence: PRS-37 passed in 23.8 s on the last green `main` (run 49005769404, `ff79f7e`) and needs 31.4 s and 31.7 s
in run 49114949294, past the 30 s test timeout (`playwright.config.ts:58`). The trace (both attempts): pairing until
19 s, « away » 6.9 s (PILOT_TTL_MS = 6 s, by design), the reopened page's editor 2.5 to 3 s. Locally under
Chromium it passes in 14.4 s.

Measure (local, WebKit in the CI image):

| run | PRS-37 | pairing's « Synchronisé » (`helpers.ts:154`) |
|-----|--------|-----------------------------------------------|
| alone | 14.7 to 17.9 s, three runs | 2.9 s |
| after `ex0.spec.ts` (EX0-E1, EX0-E2, OP1-E1, OP1-E2, OP1-E3), as in shard 4 | 32.2 s, timed out | 8.1 s |

Every other step is slower too: the page opens, the first click, the reopened editor.

Cause, read on the disk after the `ex0.spec.ts` tests: the shared Alice instance owns `table-1mib.csv`,
`published-1mib.csv`, `notes-1mib.md` and the three small `ex0-*` files. Each has a record with its document in G
(`ref` `text:automerge:…`), although every test deletes its file in `finally`; `notes-1mib.md` is even absent from
the disk.

- Since FM1a, a file found in the folder is published, so the viewer-only tests EX0-E2 and OP1-E2 publish their
  megabyte.
- A file deleted from the folder by another program stays in G: its removal is FM1c's, not specified yet.
- So 3 MiB of documents stay in the project, and every later pairing on the shared instances carries them.

Before FM1a, only OP1-E1's table was published.

Fix (test only): the four tests of `ex0.spec.ts` that wrote into the shared instance run on an instance of their own
(`CAROL_PORT`, own folder, stopped and removed after the file), as OP1-E3 already does. What they measure (opening a
file of their own instance) is unchanged.

The leak is general, not ex0's alone. Other specs write small files into the shared instance and delete them
afterwards; since FM1a those files also stay in G:
- `ex0b2.spec.ts`;
- `ex0c1.spec.ts`;
- `ex0c2.spec.ts`;
- `ex0c3.spec.ts`;
- `files.spec.ts`.

They leave a few bytes each, not megabytes, so they slow no pairing measurably. FM1c's removal closes the leak for
all of them at once, and isolating each one would only patch instances. `ex0.spec.ts` alone is isolated here,
because its megabytes are what PRS-37 paid for.

The product gap is filed under FM1c (`PROGRESS.md`): deleting a file from the folder while the project is shared.
No test or budget of PRS-37 changes.

## 4. N29: out of this block

N29 (Typst completion) failed once and passed on retry; it does not make `main` red. The trace shows the readiness
poll true at once and no tooltip within 5 s; it cannot show the language-service messages. Hypothesis, not proven:
`LanguageClient.change` cancels the pending completion whenever the document's heads change, even with the same
text (`frontend/src/language/client.ts`, `#cancelPending`), and CodeMirror does not ask again. Filed as its own block
(N29f) with this evidence; not fixed here without a reproduction.

## 5. Gate sketch (`gates/FM1a4.toml`)

- `repro`: WebKit, as CI runs it (no exclusive slot, so budgets are reported, not judged: OP1r's): shard 4 of `main` 5e19099, listed by `scripts/e2e_shards.py` (pinned list), one
  worker, CI's retries: FM1a-E2E-6 and PRS-37 pass at their first attempt, and nothing ends failed but N29 (N29f's).
- `kill-point`: the test's text keeps, in order:
  1. the read of the claims;
  2. none marked;
  3. Bob with no row;
  4. the kill;
  5. none pending and none retired after the restart;
  6. one row per file.

  Then `fm1a.spec.ts` three times in WebKit, each passing.
- `isolation`: after `ex0.spec.ts`, the shared instances own no file but `main.typ` (their `docs-*` folder removed
  first).
- `mutant`: `FM1a4-ResumeRetires` caught.
- `fe-check`, `inventory`, `simplify` as in FM1a2.

Review before the freeze (Gemini, round 1): reject, three findings, all addressed:
- the promised mutant was missing from the gate;
- the `docs-*` count was fragile. Playwright's config already removes the earlier folders at start, and the
  criterion now removes them itself;
- Bob's count at the kill was too weak: it is now none, written `toBeLessThan(1)` so that FM1a-e2e's frozen
  order check still reads it.
