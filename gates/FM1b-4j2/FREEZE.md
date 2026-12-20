# FM1b-4j2 — freeze

Gate `gates/FM1b-4j2.toml`, written on main 21a117e7 (FM1b-4j1 merged) in worktree `inkwell-FM1b-4j`; plan
`docs/plans/2026-12-20-fm1b4j-one-repo-decoder.md` §2, §4. To be frozen only after the cross-family review of this gate
(« ## Specification » of `REVIEW.md`).

## Criteria and caps (rule G-1: 2 150 s ≤ 2 400 s, max_minutes 40)

| Criterion | What it proves | Cap |
|-----------|----------------|-----|
| structure | admission.ts: no `presenceValue`, `admitEphemeral`, `HIDDEN_CHAR`, `validPresenceName`, `validFilePath`, `parseWire`, `decodeCBOR`, `encodeCBOR`, calls `parseRepoMessage`; none of them named in any other app source; the three senders import and call `presenceName`; `readPresent` exported by `@inkwell/protocol` and used by `present/channel.ts`; Biome `noRestrictedImports` of `decodeCBOR`/`encodeCBOR` for admission.ts; `readPresent` re-exported by `src/index.ts`; the 15 ids of `fm1b4j2.mutants.toml`; `code_mutants.py --check` and `netsim/mutants.py --check` (old anchors re-pointed or retired with a reason); the four e2e specs unchanged since the merge-base | 90 |
| vitest-net | `vitest related` on the 12 changed sources, all green at the single step; FM1b4j-A0, A2-A6 passed, A1 once per seed 1-6; ≥ 1 700 tests | 240 + 20 |
| types | Biome, svelte-check | 120 |
| code-mutants | the 15 mutants each killed by its named test (A0 `afile`; A1 `aundecided aignored aknown alocal`; A2 `arewrite`; A3 `aname aresolve`; A4 `asend aoptout amain`; A5 `apresent`; A6 `hnow` (held messages delivered at once), `hnever` (never released), `hrefused` (a non-admitted one released)), control run green first | 180 |
| e2e-presence | ED1-E2E-1..3 (the serial prefix), ED1-K1e, PR1a-E2E1..3, SHEET-MU-01/01b, PRS-31/06/33/37, first attempt, none skipped or flaky | 120 + 240 + 20 |
| netsim | scenario 5 (NI-1), seed 20771, strict, all clauses pass (the adapter is on its path) | 120 + 900 + 20 |
| inventory | `mise run inventory` | 60 |
| simplify-report | SIMPLIFY.md (names `parseRepoMessage`, `readPresent`) and REVIEW.md (Specification and Code, other family) | 20 |

## Choices the gate fixes (the plan left them open)

- **A5 and `readPresent`.** The plan says `parseWire` is replaced by the reference's typed `__present` reader, but the
  protocol package exports only a boolean `present()` check (repo.ts, private). The gate names the export `readPresent`,
  requires `present/channel.ts` to use it, and adds **FM1b4j-A5** (present vectors of `repo.json` accepted by the reference
  are delivered typed by `handleChannel`, refused ones dropped; D7) and mutant `apresent`.
- **A6 (review round 1, major).** The real hold queue (AH-1..AH-3, FM1b-4f4's path: `WailsNetworkAdapter` over an `AdmittedSet`, harness of `admission-hold.test.ts`): (a) a valid sync while the set is unknown is held (not delivered, not counted); (b) delivered exactly once when the set becomes known and admits it; (c) dropped, counted « not admitted », never delivered when the set becomes known without it. Lives in `admission.fm1b4j.test.ts`, since `code-mutants` runs that file.
- **A3/A4 content.** A3: PF-3/PF-4 (ZWJ name reaches the list, place resolved through G, unknown node = online without a
  place, H stripped by `presenceName`). A4: PF-1/PF-2 (entry = `mainNodeId(rootUrl)`, a file with a node = that id, a
  file without one announces no `file`).
- **Scope of `vitest-net`.** `vitest related` on the changed sources, not whole directories: a wide run
  (`src/net src/present src/workspace src/editor src/ui/sheet packages/protocol`) took 347 s, `related` 54-61 s.
- **e2e prefix.** ED1-K1e alone fails today (`[data-path="notes.md"]` absent: the file is serial and ED1-E2E-2 creates
  notes.md), so the criterion runs ED1-E2E-1..3 first.
- **netsim.** Scenario 5 only (convergence with the link metrics and the `SI1` header clause), one seed, as the plan asks
  for « the synchronization scenario ».

## Measured on main 21a117e7 (this machine, idle, `scripts/heavy.sh`)

| Criterion | Measured | Cap |
|-----------|----------|-----|
| structure | 0.2 s | 90 s |
| vitest-net (`related`: 374 files, 1 878 tests) | 54-61 s | 260 s |
| types | 7 s | 120 s |
| code-mutants (stand-in: 15 mutants of the existing net catalogues on `admission-hold.test.ts`, 6 controls, a tree copy each, same harness code) | 23 s | 180 s |
| e2e-presence (build 7 s + 14 tests) | 77 s (+ build) | 380 s |
| netsim (build 7 s + scenario 5, 11 clauses) | 331-345 s | 1 040 s |
| inventory | 4 s | 60 s |
| simplify-report | < 1 s | 20 s |

No measure is past half its cap. G-1, G-2, G-3 (`deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem`): None ×3.

## Replay on the base (red for the right reason)

- `structure` (27 problems): admission.ts holds every body to remove and calls no `parseRepoMessage`; App.svelte still
  uses `validFilePath`; channel.ts and wire.ts still name `parseWire`; none of the three senders uses `presenceName`;
  no `readPresent`; no Biome override; no catalogue. The old-catalogue checks and the e2e-unchanged check pass.
- `vitest-net`: green apart from the missing titles: 1 878 tests pass, no FM1b4j-A0..A5, no A1 seed.
- `code-mutants`: no catalogue (ids []).
- `vitest-net`: also no `FM1b4j-A6`.
- `simplify-report`: no SIMPLIFY.md, no REVIEW.md.
- `types`, `inventory`: green (regression checks).
- `e2e-presence`: green (77 s). `netsim`: green (scenario 5, seed 20771, 11 clauses pass).
