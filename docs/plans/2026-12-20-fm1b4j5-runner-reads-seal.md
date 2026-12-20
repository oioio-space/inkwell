# FM1b-4j5 — Go reference runner reads `hybrid_seal.json` and review fixes

Tier: standard (plan <= 2 pages, gate <= 45 min, named tests and mutants; vector runner, generator notes and
test-side reference only, no production byte reaches the app). Origin: the owner-requested `/code-review` of
FM1b-4j4 (`PROGRESS.md`, line `- **FM1b-4j5**`). Coherence map (`docs/architecture/coherence.md` §7): **Rôles et
droits** / **Liaison de clé post-quantique**. `protocol/trust` stays the single production source of truth for the
member list; `protocol/cmd/vectors/hybrid_test.go` (Go) and `frontend/packages/protocol/reference.ts` (TypeScript)
are independent, spec-derived oracles over `protocol/vectors/` enforcing the same rules (§4.1, §4.9, §4.11.3,
§4.11.8, §6.1).

## Need

`TestHybridVectors` reads only `hybrid.json`, never `hybrid_seal.json`, and `refList` neither caps the list at 1024
ops (§4.1, §6.1) nor ignores an already-held op before the seal (§6.1 « Verdicts »): `list-sealed` is checked by
`protocol/trust`, `protocol/conformance` and TypeScript, not by the Go reference runner. Five minor review items
ride along: (1) wrong `"SetRole de A"` notes on the 31 additions D2..D32 of `hybrid_seal.json`; (2) unstated meaning
of `stored` for a held copy; (3) `buildList` (`reference.ts`) turning a `"sealed"` context refusal into a verdict;
(4) `gen:` label homonymous with `gen` in `hybridSealVectors`; (5) rule (a) of `refList.stands` counting role ops
that do not stand.

## Sources

- **C2SP Wycheproof** ([github.com/C2SP/wycheproof](https://github.com/C2SP/wycheproof)): runner-independent JSON
  vectors (`testvectors_v1/`, `schemas/`) apart from language runners, explicit `flags` + `notes` so each case's
  reason and result (`valid` / `invalid` / `acceptable`) are unambiguous.
- **Go Wycheproof runner** ([pkg.go.dev/golang.org/x/crypto/internal/wycheproof](https://pkg.go.dev/golang.org/x/crypto/internal/wycheproof)):
  every vector group becomes explicit verdict assertions; setup errors never pass as expected failures.
- **C2SP CCTV ML-DSA / ML-KEM** ([github.com/C2SP/CCTV/tree/main/ML-DSA](https://github.com/C2SP/CCTV/tree/main/ML-DSA),
  [c2sp.org/CCTV/ML-KEM](https://c2sp.org/CCTV/ML-KEM)): full-size boundary and negative vectors in dedicated files
  (here `hybrid_seal.json`), so every independent runner exercises the exact boundaries.

## Design by item (retained and set aside)

1. **Seal and held rules (`hybrid_test.go`, §4.1, §6.1).** *Retained:* `TestHybridVectors` loads `hybrid.json` and
   `hybrid_seal.json` (as `protocol/trust/v3_vectors_test.go`), so `TestHybridVectors/list-sealed` runs. `refList`
   gains `const refMaxListOps = 1024` and `apply(raw []byte) (refOp, string)` -> `"held"`, `"stored"`, `"sealed"` or
   `"refused"` (as `applyOp` in `reference.ts`); `store` delegates (`"stored"` or `"held"`, for `attestv2_test.go`
   and `lobby2_test.go`). In `apply`: `refDecodeV3`, then two adjacent blocks written exactly (gofmt) as
   `if prev, ok := l.stored[o.hash]; ok {` / `return prev, "held"` / `}` and `if len(l.stored) >= refMaxListOps {` /
   `return o, "sealed"` / `}`, then the other checks and insert. `checkList` reads `"held"` and `"stored"` as
   `stored == true`. `TestRefListSealRules/S2-held-on-sealed` (held ops re-applied to a 1024-op list are `"held"`)
   and `/S3-one-fewer-stores-1024` (one leaf `SetRole` fewer lets the 1025th op store) mirror `FM1b4j4-S2`/`-S3`.
   *Set aside:* scanning every `*.json` of `vectors.FS` (an explicit two-file list cannot skip one silently).
   `protocol/trust` and `protocol/conformance` are unchanged.
2. **Item 1 — notes (`hybrid.go`).** *Retained:* `"A ajoute D" + strconv.Itoa(i) + " sur la genèse"` for D1..D32,
   `"SetRole de A"` only on the `SetRole` steps; regenerate `hybrid_seal.json` with identical bytes, hashes, `stored`,
   `keys`, `context`, `enforce`, `verdict` (SHA-256 pinned in `structure`). *Set aside:* a generic `"Add de A"` (numbering keeps D1's text and names each
   device).
3. **Item 2 — `stored` for a copy (`spec.md` §4.11.8, `hybrid.go`).** *Retained:* §4.11.8 (`trust_list`) and
   `list-sealed` (`description` or `ops[100].note`) say `expect.ops[i].stored` means « détenue dans la liste après
   cette entrée » (`true` for a new op and for a held copy, even sealed). *Set aside:* a separate `held` field
   (`trust.List.Apply` is idempotent and both Go runners check `l.Has(...) == Stored`; `"held"` vs `"sealed"` is
   proven by `FM1b4j4-S2` and `S2-held-on-sealed`).
4. **Item 3 — `buildList` (`reference.ts`).** *Retained:* wrap decode and apply errors as
   `protocol/conformance/reference.go:439-446` does. The loop becomes `for (const [i, x] of inputs.entries())`, body
   exactly, one statement per line: `try {`, `const o = op(hex(x));`, `admit(stored, o, project);`,
   `stored.push(o);`, `} catch (e) {`, `` throw new Error(`context list op ${i}: ${(e as Error).message}`); ``, `}`.
   The prefix is outside `IGNORED`, `malformed/` and `REASONS`, so `outcome()` rethrows it as a corpus fault.
   `FM1b4j5-C2`: an `attestation_v2+verify` vector whose header `project` is `list-sealed`'s `project_hex` (it reaches
   `buildList`; the signature is checked after), `context.list_hex` = `list-sealed`'s 1026 inputs without the copy at index 100
   (its 1025 distinct ops; the last, at index 1024, is sealed),
   `verdict: "reject"`; both `hybridOutcome` and `reference` throw `context list op 1024: sealed`. *Set aside:*
   dropping `"sealed"` from `REASONS` (needed by `applyOp`/`admit`); moving `buildList` out of `outcome()` unwrapped
   (unsafe for any later caller inside `outcome`).
5. **Item 4 — label (`hybrid.go`).** *Retained:* `gen:` / `break gen` -> `fill:` / `break fill`.
6. **Item 5 — `stands` rule (a) (`hybrid_test.go`, `spec.md` §4.11.8).** *Retained:* rule (a) keeps the role ops `r`
   on the author that stand **in the folded set `hs`** (§4.9 3(a) « que o voit et qui survivent »; `fold.go:316,342`
   `adminAt(i, surv, self)`) and survive rule 4 in `hs` (integrator, 2026-12-20). Filter line, exactly: `if r :=
   l.stored[h]; r.kind <= 4 && bytes.Equal(r.subject, o.author) && l.stands(r, hs) && l.survives(r, hs) && (!seen ||
   after(r, last)) {`. `survives(r, hs)` returns `false` iff one `q` in `hs` matches the single filter line `if q :=
   l.stored[h]; q.kind <= 4 && bytes.Equal(q.subject, r.subject) && !bytes.Equal(r.author, r.subject) &&
   !bytes.Equal(q.author, q.subject) && refLevel(q) < refLevel(r) && l.concurrent(q, r) && l.stands(q, hs) {`
   (`refLevel`: Remove 0, else the role byte: reader 1 < writer 2 < admin 3). Each point against spec and production:
   - a lower level discards, strictly, between role ops on the same subject by other keys, concurrent and standing
     (§4.9:483-485; `fold.go:145-157` `survivors`, `fold.go:50-56` `level`, `op.go:78`), judged in `hs`
     (`fold.go:197-203`: `cand` spans the swept set);
   - a key's ops on itself survive and discard nothing (§4.9:485): production never puts them in `survivors`' input
     (`fold.go:197-202`) and adds them unfiltered (`fold.go:336`, `437-438`). Alone, « survives » is never decisive
     under §4.9: a standing, concurrent, lower op on y by another key is a cut, and 3(b) already denies y's op
     (`fold.go:278,308`); `refList`'s 3(b) reads Removes only, so a test of that half alone would enshrine a
     departure from §4.9. Both halves share one line, so `rsurviveself` removes both and « discards nothing » kills it;
   - rule 2's exception cuts « n'écartent rien » and fall to a surviving grant (§4.9:486-487; out of `cand`,
     `fold.go:165`; out of `survivors` in `members`, `fold.go:439-451`): `refList` has no rank, and in §4.11.8's
     scope every role op on another key is by a senior key, so the clause is vacuous there.
   Recursion terminates in that scope: `stands` of an op by y reads role ops on y by y (strict ancestors) or by
   senior keys, descending the seniority order. §4.11.8 then reads: rule 3(a) (standing role ops on the author that
   survive rule 4) and rule 3(b) (removals; only the creator removes; « aucune coupe d'une autre clé autre qu'un
   retrait n'est concurrente à une op de son sujet », which makes `refList`'s Removes-only 3(b) exact and which
   `structure` requires); role ops on another key come from a senior key, so rule 2's exception does not arise.
   `TestRefListStandsFiltersNonStanding` subtests (A is the creator; each fits that scope):
   - `demoted-admin`: A adds B admin, then C (B senior to its target C, so rule 2 admits B's op on C and only rule
     (a) decides); A demotes B to writer; B's later role op on C does not stand;
   - `hs-not-past`: A adds C admin, then B admin (C senior: rule 2 admits C's op on B, only 3(b) decides); C sets B
     reader (`r`); A removes C concurrently to `r`; B's `o` sees `r`, not the Remove: in `hs` = all, `r` does not
     stand, so `o` stands;
   - `rule4-demotion-beats-grant`: A adds C and D admins, then y admin; C grants y admin concurrently to D's standing
     demotion of y to writer, both seen by y's `o`; the test asserts the grant is ≺-after the demotion: the grant is
     discarded, `o` does not stand;
   - `rule4-same-level-keeps-both`: A adds C and D admins, then y writer; C and D grant y admin concurrently, both
     seen by y's `o`: neither discards the other (same level), `o` stands;
   - `rule4-self-discards-nothing`: A adds C admin, then y admin; y demotes itself to writer (`q`; A stays admin)
     concurrently to C's grant of y admin, both seen by y's `o`; the test asserts the grant is ≺-after `q`: `q`
     discards nothing, the grant is the last surviving op, `o` stands (production too: `q` joins `self`, the grant
     `surv`, and `adminAt` takes the later grant, `fold.go:316,342-359`).
   *Set aside:* (a) `l.stands(r, l.past[o.hash])` (diverges from 3(a) and `adminAt` on `hs-not-past`); (b) dropping
   rule 4 (reversed by the integrator); (c) ranks in `refList` to recognise rule 2's exception cuts (a second fold in
   the oracle, outside §4.11.8's scope); (d) failing on any role op by a non-creator (`list-hybrid` and
   `list-demoted-admin` have `Add`/`SetRole` ops by `B`); (e) an early `return true` for self `r` (a second line,
   whose mutant alone is equivalent, see above).

## Mutants and gate (`gates/FM1b-4j5.toml`)

- **Go (`protocol/cmd/vectors/fm1b4j5.mutants.toml`)**: the gate derives each replacement from its anchor, which must
  be the exact line(s) named above; nothing else is accepted. `rsealoff` (frozen text `const refMaxListOps = 1024` ->
  `1023`; `TestRefListSealRules/S3-one-fewer-stores-1024`); `rseal` (seal condition -> `false`;
  `TestHybridVectors/list-sealed`); `rdup` (`; ok {` -> `; ok && false {`, compiles and passes `go test`'s vet;
  `.../S2-held-on-sealed`); `rsealfirst` (the two 3-line blocks swapped; `.../S2-held-on-sealed`). Rule-(a) line:
  `rstands` (`l.stands(r, hs) && ` removed; `TestRefListStandsFiltersNonStanding/demoted-admin`), `rstandspast`
  (`hs` -> `l.past[o.hash]`; `.../hs-not-past`), `rsurvive` (`l.survives(r, hs) && ` removed;
  `.../rule4-demotion-beats-grant`). `survives` line: `rsurviveeq` (`<` -> `<=`; `.../rule4-same-level-keeps-both`),
  `rsurviveself` (`!bytes.Equal(r.author, r.subject) && !bytes.Equal(q.author, q.subject) && ` removed;
  `.../rule4-self-discards-nothing`). Codex's final-pass finding (a distinct mutant removing the whole survival
  check, killed by `rule4-demotion-beats-grant` alone, the two others as boundary mutants) is already met: `rsurvive`
  is that mutant, its verdict read for that killer only (rebuttal at the end of the scratch `report.md`).
  `scripts/go_mutants.py` rejects `_test.go` and is guard-protected
  (`scripts/gate-guard.py`, `method-v2` rule 12), so `ref-mutants` reuses its `go_command`, `parse_events` and
  `verdict` with `go test -overlay`; one control run per top-level test (3) gives each killer's control verdict.
- **TypeScript (`frontend/packages/protocol/fm1b4j5.mutants.toml`)**: `tcontextseal`, anchor = the 7-line `try`/`catch`
  body of item 4, replacement = its three inner statements (the `a40360d2` body, `reference.ts:720-722`, modulo
  indentation); `FM1b4j5-C2`.
- **Baseline and red-on-base record (`a40360d2`)**:
  - one `go_mutants.go_command` run, wall time with `heavy.sh` (`-run '^TestHybridVectors$'`): control 0.25 s (build
    cached), overlay forcing a recompile 1.18 s, both `survived`. `ref-mutants` makes 12 runs (3 controls + 9 mutants)
    under its 300 s cap (60 s per run); `list-sealed` and the new tests are timed at the smoke, before any full gate;
  - `structure`: exit 1 (0.08 s): `gen:` label; `ops[2].note = 'SetRole de A'`; no `stored` definition in
    `list-sealed` or §4.11.8; §4.11.8 still 3(b)-only, without rule 4 nor the Removes-only scope clause; no freeze commit (the oldest-freeze-parent
    query was checked read-only on FM1b-4j4's freeze `0b58d7e7^`: a file the freeze commit edits is seen); the
    `hybrid.json` (`3a15406a...`) and `hybrid_seal.json` (`bbc53bd5...`) pins already match;
  - `go-protocol`: exit 1 (34.5 s wall, `go test` exit 0, no failed test), only the named tests absent on base (`TestHybridVectors/list-sealed`,
    `TestRefListSealRules` + 2 subtests, `TestRefListStandsFiltersNonStanding` + 5 subtests) passed 0 times;
  - `ref-mutants`: exit 1 (0.05 s), catalogue missing; derivations checked offline: the plan's mutants accepted,
    degenerate ones (`rseal` -> `return o, "refused"`, `rdup` -> `if true {`, `rstands` -> `return false`, a
    reordered `rsealfirst`, `rsurvive` -> `true`, `rsurviveeq` -> `>=`, `rsurviveself` removing one half) refused;
  - `vitest-protocol`: exit 1 (8.67 s), 375 tests pass, `FM1b4j5-C2` absent; `code-mutants`: exit 1 (0.05 s),
    catalogue missing; `types` exit 0 (7.32 s); `inventory` exit 0 (5.77 s); `github` exit 1 (0.05 s, no `run:`);
    `simplify-report` exit 1 (0.04 s, no `SIMPLIFY.md`/`REVIEW.md`).

## Exit criterion

All 9 criteria of `gates/FM1b-4j5.toml` pass (`go-protocol`, `ref-mutants` 9/9 killed, `vitest-protocol` >= 376
tests, `code-mutants` 1/1, `structure` (corpus pins, full-tree freeze guard), `types`, `inventory`, `github` green candidate run, `simplify-report`) within
`max_minutes = 30` (caps 1440 s <= 1800 s), with pre-freeze and post-smoke reviews `Verdict: ACCEPT`.
