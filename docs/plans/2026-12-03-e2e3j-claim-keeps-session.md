# E2E3j — another person's claim does not split a session (standard tier, a product defect in the history)

**Defect (proven).** Found 2026-12-03 by E2E3c's gate: EX0b1-E1 failed 2 of 5 on WebKit. In the kept trace (now the
fixture `frontend/src/history/testdata/e2e3j-trace.json`) Bob (`d8e1e2fc`) writes seq 1-4, Alice's claim (`d6183073`
seq 41, written `CLAIM_PAUSE_MS` = 2 s after her last keystroke, CL1 C-3) arrives, then Bob's seq 5-6 and his own claim
(seq 7). `sessionsOf` (`frontend/src/history/log.ts`) joins a step only to a session of the same person, so Alice's
claim opens a hidden `claimOnly` session (`history.svelte.ts` `entries`, `filtered`) and Bob's next edit opens a third:
his typing is shown as two sessions around an entry that is not shown.

**Cause.** The grouping treats another person's claim as that person's work. A claim changes no text (it writes
`meta.claimedAt` and a message); the design spec (`docs/design/spec.md` « La frise »: « une option par séance de
travail (une personne, sans pause de plus de 10 min) ») defines a session by its person and pauses only.

**Rules CS-1..CS-6 (one place: the doc comment of `sessionsOf`).** A session is *plain* when it is not an action; a
hidden `claimOnly` session is plain (it may carry a claim and stays hidden).
- **CS-1** A claim-only step of a person other than the current plain session's person neither closes nor opens a
  session: that session *carries* it. `to` and `after` extend over it (every step in exactly one session, contiguous,
  `after[i] === before[i+1]`, which `Tracker` relies on); its index joins the new field `carried`. `count`, `end`,
  `last`, `skewed`, `claimOnly`, `actor` and `id` are unchanged.
- **CS-2** Never into an action (revert, undo, merge stay an entry of their own) and never when there is no current
  session: then the claim opens its own hidden `claimOnly` session, as today.
- **CS-3** The claimant who also edits: a carried claim never seeds the claimant's later session; Alice's next edit
  opens her session at that edit (`id`, `start`, `before` are the edit's; `count` excludes the carried claim). `#owedFrom`
  (`history.svelte.ts`) stays correct: it reads `claims[actor]` (from `claimsOf`, over steps) and the sessions' actors.
- **CS-4** The last visit is a causal down-set (`pastOf`), not a prefix. The boundary is checked between a step and the
  session's last *own* step (`last`), never against a carried claim; a carried claim may lie on either side of the visit,
  and `sessionsBefore` ignores `carried` indices. A session never spans the visit by its own steps.
- **CS-5** Time: a carried claim's own time is not believed. It never adds skew to the carrying session, and its entry
  in the dependency-time map is the latest time of its own dependencies, so a fast-clock claim cannot make the carrier's
  next step look out of order.
- **CS-6** Unchanged: a step of another person that is not a claim closes the session; the 10-minute gap is measured
  from the session's `end`; the person's own claim joins and counts; `claimsOf` (the newest claim of an actor wins) and
  naming read steps, not sessions. The graph row of a session sits at `last` (`graph.ts` used `s.to`), not at a carried
  claim's index.

Set aside: *skipping the claim* (in no session) breaks contiguity and the chain at a session's tail; *a side session
interleaved* breaks the chain and makes `Tracker` refollow everything each time the carrier grows.

**The « dependency already an ancestor » note: explained, harmless.** In the trace each extra dependency is the
committing actor's own previous change (Alice's claim lists Alice seq 40, Bob's seq 5 lists Bob seq 4). Automerge adds
it whenever it is not among the heads (automerge-rs `rust/automerge/src/automerge.rs`, `transaction_args`: `if seq > 1
{ … if !deps.contains(&last_hash) { deps.push(last_hash) } }`, read on GitHub 2026-12-03); test D1 pins it on the
pinned `@automerge/automerge` 3.5.0. The extra dep is older than the step (no false skew), `pastOf` reaches it anyway,
and causal order is kept. Its PROGRESS note is closed here.

**Proof (gate `gates/E2E3j.toml`, frozen before the code).** Vitest, pure and deterministic (synthetic `Step`s; the
`Device` testkit for D1), in `frontend/src/history/log.test.ts` (G1 in `versions.test.ts`):

| Test | Asserts |
|------|---------|
| R1 | the fixture's trace: Bob's edits are one visible session |
| T1 | Bob A,B,B with Alice's claim at each of 4 positions: one visible session (Bob, 3 changes); total sessions 2, 1, 1, 1 |
| T2 | Alice's real edit between Bob's edits still splits |
| T3 | a claim carried 9 min after Bob's edit, Bob's next 11 min after his own: split |
| T4 | a not-past claim between two past Bob steps is carried; one session; `sessionsBefore` as without it |
| T4b | Bob's own steps on both sides of the visit still split, a carried claim between them or not |
| T5 | Bob's own claim between his edits joins and counts (4 changes) |
| T6 | a claim after an action is not carried |
| T7 | with carried claims, the newest claim of each actor names it |
| T8 | Alice edits, Bob edits, Alice's claim carried, Alice edits: Alice's later session starts at her edit (id, start, before), count 1 |
| T9 | Alice's claim 5 min ahead, carried: Bob's session not skewed, nor his next step |
| G1 | a session carrying a claim at its tail: its graph row at `last` |
| D1 | Automerge 3.5.0 lists the committing actor's previous change when it is an ancestor of the heads |
| P1 | fast-check: random causal graphs (Bob, Carol edit; Alice never edits, claims anywhere), actions, gaps, fast clocks, `past = pastOf(steps, random heads)`: visible sessions (id, actor, count, start, end, skewed, claimOnly, action) equal those of the steps without Alice's claims (each removed claim replaced in deps by its own deps); contiguous cover, chained heads; same visible count before `sessionsBefore` |
| P2 | fast-check, claimants who edit: visible sessions equal an explicit reference grouping written in the test (drop each claim of a person other than the last kept step's when that step is not an action, then group by person, gap, action and visit side) |

**Code mutants** (catalogue `frontend/src/history/claim-session.mutants.toml`, format of
`frontend/src/net/admission-hold.mutants.toml`), each killed by its rule's test: M1 carrying disabled → T1/R1/P1; M2
a carried claim counted → T1/P1; M3 any step of another person carried → T2/P2; M4 the visit compared with the last
step, not the last own step → T4; M5 a carried claim moves `end` → T3; M6 carried into an action → T6; M7 left out of
`to` → P1; M8 a carried claim's time believed (taints skew) → T9; M9 the graph row at `to` → G1; M10 `sessionsBefore`
counts carried indices → T4.

**E2E.** New **E2E3j-E1** in `frontend/e2e/history.spec.ts`: Alice writes her text (one edit) and waits for her first
claim and for the text to reach Bob; her name field is then open in front of her and Bob's cursor is at the start of
the document (where nothing Alice wrote at the end can land at his cursor and split his text). Bob types one character
every 200 ms for about 8 s (40 characters); after his fourth character Alice changes her name, which writes her claim
again at once (CL1: the name changed, the document says it), so the claim lands at a moment the test chooses (her first
claim lands when the pairing and a cold page decide, which made the first repeat vacuous in three runs, measured
2026-12-03). The test reads `startedAt` after Bob's first keystroke and asserts (Bob's `__inkwellClaims`) that a claim of
another person arrived in `[startedAt, endedAt - 400]`, so at least two Bob keystrokes follow it, else it fails as
vacuous; Alice's history then shows exactly `earlier + 1` options matching `^Bob` (`earlier` = the Bob entries of
earlier runs, counted first; polled: with the defect both of Bob's sessions take his name, one more option), and its
diff shows Bob's hunks. WebKit, `--repeat-each=5 --retries=0`; the other `history.spec.ts` and `ex0b1.spec.ts` specs once, as non-regression.
EX0b1-E1 stays E2E3c's proof (its own spec race): E2E3c's frozen gate runs it on WebKit ×5 once E2E3j is on `main`.

**Files.** `frontend/src/history/log.ts` (`sessionsOf`, `Session.last`, `Session.carried`, `sessionsBefore`),
`frontend/src/history/graph.ts` (row at `last`), `frontend/src/history/log.test.ts`,
`frontend/src/history/versions.test.ts`, `frontend/src/history/testdata/e2e3j-trace.json`,
`frontend/src/history/claim-session.mutants.toml`, `frontend/e2e/history.spec.ts`; `PROGRESS.md` (E2E3j done, the
note closed). Out of scope: E2E3d (a keystroke rebased under a new actor).

**Review** (blind Opus, 2026-12-03, 8 findings).
1. Skew from a carried claim: applied (CS-5, T9, M8, P1 compares `skewed` and `claimOnly`).
2. The visit is a down-set: applied (CS-4, `last`, `carried` skipped by `sessionsBefore`, T4, T4b, P1 on `pastOf`).
3. The claimant who edits: applied (CS-3, T8, P2 with a reference oracle, `#owedFrom` checked).
4. An e2e of the defect: applied (E2E3j-E1, WebKit ×5).
5. « Plain » undefined, T1's name and totals: applied (definition, T1 asserts totals per position).
6. The graph row: applied (CS-6, G1, M9).
7. Trace and probe as evidence: applied (committed fixture, D1, both named in the gate).
8. Mutant temp directory: applied (under `.task/e2e3j`).
