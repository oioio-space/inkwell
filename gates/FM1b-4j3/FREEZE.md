# FM1b-4j3 — freeze

Gate `gates/FM1b-4j3.toml`, written on 56cb7f54 (FM1b-4j2 done) in worktree `inkwell-FM1b-4j`; plan
`docs/plans/2026-12-20-fm1b4j-one-repo-decoder.md` (« Split », §4). To be frozen only after the blind Opus review of this
gate (« ## Specification » of `REVIEW.md`; standard tier). Tier: standard, test code only.

## Criteria and caps (rule G-1: 730 s ≤ 900 s, max_minutes 15)

| Criterion | What it proves | Cap |
|-----------|----------------|-----|
| structure | `PENDING_TS` exported and empty; `attestation_v2+verify`, `trust_op_v3+verify`, `trust_list` in `REFERENCE`; one copy of `op()` and of its constants in the package; `hybrid.fm1b4j3.test.ts` exists, nothing skipped; nothing changed since the freeze commit outside the test files, the catalogue, PROGRESS, exigences; `**FM1b-4j3**` row; corpus 17 + 16 + 6; one copy of `op()`, its constants, `class Reader` and the two domain literals; catalogue: the 9 fixed mutants equal to the frozen id, killer, file, anchor and replacement, anchors found once, extras carry an allowed killer, ≥ 1 killed by the list tests, ≤ 16 in all; `code_mutants.py --check` | 60 |
| vitest-protocol | the whole `packages/protocol` suite green (≥ 318 tests, none skipped); FM1b4j-C1 at the step; FM1b4j-R1 and FM1b4j3-X1 once; **the 39 per-vector tests with the frozen titles** (below), tamper tests, list controls; no off-table title | 150 + 20 |
| code-mutants | a warm-up run, then each mutant killed by the tests its `killer` names, control green first | 300 |
| types | Biome, svelte-check | 120 |
| inventory | `mise run inventory` | 60 |
| simplify-report | SIMPLIFY.md and REVIEW.md (Specification, Code: `Verdict: ACCEPT`, a `Reviewer:` line; any family: standard tier) | 20 |

## Choices the gate fixes (the plan left them open)

- **Named tests** in one new file `frontend/packages/protocol/hybrid.fm1b4j3.test.ts` (titles start with the id and a
  space): `FM1b4j3-X1` the table runs the 39 through `runConformance` at the step, none missing, none failed, empty
  ledger; `-A1`, `-O1` one test per vector of `attestation_v2+verify`, `trust_op_v3+verify`, title
  `FM1b4j3-<A1|O1> <id> <verdict>[ <reason>]`; `-L1` one per `trust_list` vector, title `FM1b4j3-L1 <id> stored <k>/<n>`
  (k of n ops expected stored, read from `expect.ops`); `-A2`, `-O2` tamper: for the two accepted vectors of each, a bit
  flipped in the first and in the last byte of the signature, title `FM1b4j3-<A2|O2> <id> <first|last> signature byte
  flipped signature`, refused as `signature`; `-O3` expectation controls on the op check, `a flipped expected hash is refused` (opv3-add's `hash_hex`) and `a flipped
  expected project id is refused` (opv3-genesis's `project_id_hex`); `-L2` expectation controls on the list check, `two
  swapped stored flags are refused` (the count of stored ops is kept) and `a none bound-key hash turned into a hash is
  refused` (a vector whose expectation holds a `none`): each runs the check on a copy of a vector whose expectation was
  changed and expects a throw. The gate
  holds the table; a test cannot rename itself out of it, and the frozen verdict of each id is cross-checked with the
  vector's own.
- **Reasons** — the reference is written from the spec text; the reasons are the gate's reading of it, each tied to a rule
  the spec names for that vector (§4.11.1 cites `#opv3-genesis-without-key`, `#opv3-add-without-key`, `#opv3-add-key-length`,
  `#opv3-key-on-setrole`, `#opv3-root-url-on-add`, `#opv3-kind-7`, `#opv3-sigalg-*`, `#opv3-nkey-huge`, `#opv3-trailing`,
  `#op-v1-refused`). The check throws an `Error` whose message starts with the reason, then optionally `: detail`). Vocabulary
  from the spec text, one reason per single-fault vector: `malformed/<rule>` with rule `version` (op or attestation of
  version 1; §4.3, §4.11.5, §1.4.2), `sigalg` (0 or 1; §3.5, §4.11.1), `heads` (not strictly increasing, or > 64; §4.12),
  `trailing` (§1.3), `truncated`, `size` (> 8192 before any other field; §4.12, §16.1), `key` (`nkey` ≠ 1952 for Genesis
  and Add, ≠ 0 otherwise; §4.11.1), `root` (`root_url` on a non-genesis op), `kind` (outside 1..6), `length` (a length
  past the bytes left, `opv3-nkey-huge`); `ignored` (unassigned sigalg: an op or attestation ignored without sanction,
  never `malformed`; §3.5, §4.11.1, §4.12); then `project` (§4.3), `key` (no bound key: `liée(liste, signer)` absent, as
  after a standing Remove; §4.11.3), `signature` (composite under the bound key; also a wrong domain, a wrong author key,
  an Ed25519 half over v1 bytes), `role` (reader; §4.3), `suspended` (§4.3). Order of the attestation: shape, project, bound
  key, signature, role, suspended (Go's `Verify`; the spec does not order them, each vector has a single fault).
  Frozen per vector: attv2 reader `role`, suspended `suspended`, removed-signer `key|role`, wrong-key and domain-trust-op
  `signature`, other-project `project`, v1 `malformed/version`, sigalg-0/-1 `malformed/sigalg`, heads-unsorted/-65
  `malformed/heads`, trailing, truncated, oversize `malformed/trailing|truncated|size`, sigalg-unknown `ignored`; opv3
  genesis-without-key, add-without-key, key-on-setrole, add-key-length `malformed/key`, root-url-on-add
  `malformed/root`, kind-7 `malformed/kind`, sigalg-0/-1 `malformed/sigalg`, trailing `malformed/trailing`, nkey-huge
  `malformed/length`, op-v1-refused `malformed/version`, wrong-author-key and ed25519-half-v1 `signature`, sigalg-unknown
  `ignored`. Two vectors carry two faults: `attv2-removed-signer` (a standing Remove erases the bound key *and* the signer is no
  member with a writer role; the spec fixes no order of the checks) is frozen as the set `key|role` and its test asserts
  the reason is in it; `opv3-nkey-huge` (the length also breaks the `nkey` rule) keeps `length`, because §4.11.1 cites this
  vector for the rule that each announced length is bounded by the bytes left before any allocation.
- **One copy.** `op()`, `maxOpV3`, `compositeBytes`, `boundKeyBytes`, `mldsaPublicBytes`, `class Reader` (of the two
  reference files; `src/cbor.ts` has its own, another role), the literals `"inkwell/trust-op/v2"` and `"inkwell/attest/v2"`
  stay defined once (the attestation literal is red today: 0 definitions), in `reference.ts`: the new checks reuse the v3 reader and `verifyComposite`; the list and attestation checks may live in
  `reference.ts` or a new `hybrid.reference.ts` (the only other new source allowed). `op()`'s `assert`s gain their
  reasons; `trust_sync` and `trust_fold` share it and stay green.
- **R1 stays meaningful** with an empty ledger by `tstale` (an implemented decoder pending), `tgone` (a pending decoder
  gone from the corpus), `tmissing` (a required decoder with neither entry nor ledger row), each killed by `FM1b4j-R1`;
  `repo.fm1b4j.test.ts` and `conformance.test.ts` are unchanged. `PENDING_TS` stays exported, typed, empty, for the next
  decoder that lands before its TS check.
- **Catalogue.** Nine fixed mutants (`tstale tgone tmissing tkind tcarried tdomain tprefix treasonA treasonO`), their id,
  killer, file, anchor and replacement frozen in the gate and compared exactly by `structure` and `code-mutants`; anchors on
  code that exists today and that the implementation keeps (`PENDING_TS`, the table, the `kind` bound and the carried-key
  rule of `op()` whatever reason they gain, `verifyOp`'s domain, `compositeMessage`'s prefix, the shared `assert`).
  `treasonA` and `treasonO` make the shared `assert` throw « invalid encoding » for every reason: the A1 and O1 tests must
  fail, so reasons are asserted (not only titled) and the new checks reuse `assert`. The implementation adds ≥ 1 mutant on
  the list check (killer `FM1b4j3-L1` or `-L2`); at most 16 in all.
- **Base.** « Test code only » is checked against the freeze commit of the gate (the last commit touching
  `gates/FM1b-4j3.toml`; working tree and untracked files), so a rebase onto a newer `main` keeps it right.
- **Why not `vitest related`.** All consumers of `reference.ts` are inside `packages/protocol`, so the package run is the
  whole set and is cheaper than FM1b-4j1's.

- **Reasons go through `assert`.** Every refusal reason of the new checks is thrown by the shared
  `assert(ok, why)` of `reference.ts`, never by a direct `throw new Error(...)`: `treasonA` and `treasonO` mutate that
  one helper, so a reason thrown elsewhere would escape them.
- **Literal contexts.** The signature contexts are written as the literals `"inkwell/trust-op/v2"` and
  `"inkwell/attest/v2"` (spec §4.11.1, §4.12), once each in the package's non-test sources; a context built by a
  template (`` `inkwell/${d}/v2` ``) fails `structure`.

## Measured on 56cb7f54 (this machine, `scripts/heavy.sh`; two other sessions held both slots during the mutant stand-in)

| Criterion | Measured | Cap |
|-----------|----------|-----|
| structure | 0.2 s | 60 s |
| vitest-protocol (`packages/protocol`: 318 tests) | 52 s cold, 2 s warm | 150 + 20 s |
| code-mutants (the criterion itself, list-mutant check lifted: warm-up, 3 R1 mutants killed, 6 controls red as expected) | 8.9 s; ≈ 14 runs × 3 s ≈ 45 s expected when green | 300 s |
| types | 6.7 s | 120 s |
| inventory | 4.6 s | 60 s |
| simplify-report | < 0.1 s | 20 s |

G-1, G-2, G-3 (`deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem`): None ×3 (730 s; no spec change; no `go test`).

## Replay on the base (each criterion run once)

- `structure` **red** (8 problems): `PENDING_TS` not empty; no `REFERENCE` entry for the three decoders; `"inkwell/attest/v2"`
  defined 0 times; `hybrid.fm1b4j3.test.ts` absent; no mutant killed by the list tests; the freeze commit does not exist yet
  (the gate is untracked, so the scope check cannot run). The nine fixed mutants match the catalogue; `op()`, its constants,
  `class Reader` and `"inkwell/trust-op/v2"` each occur once today.
- `vitest-protocol` **red** (vitest exit 0, 318 passed): 52 frozen titles absent (17 + 16 + 6 per-vector, 8 tamper, 2 `-O3`,
  2 `-L2`, X1).
- `code-mutants` **red**: stops on the missing list mutant. With that check lifted: the three R1 mutants are killed, the six
  A1/O1 mutants stop on a red control (no such test yet): the right reason.
- `types` and `inventory` **green** (regression guards); `simplify-report` **red** (no `SIMPLIFY.md`, no `REVIEW.md`).

## Blind review (round 1), resolved (round 2: ACCEPT, see REVIEW.md)

1. Fragile anchors → `tkind` and `tcarried` re-anchored on `kind >= 1 && kind <= 6` and `kind === 1 || kind === 2 ?
   boundKeyBytes : 0` (once each); all nine frozen whole and compared exactly.
2. Reasons only in titles → `treasonA`, `treasonO`.
3. Two-fault vectors → `key|role`; `length` justified by §4.11.1; « from the spec text » wording corrected.
4. Op expectations not exercised → `-O3`. 5. `-L2` strengthened (swap keeps the count; `none` → hash).
6. One-copy check extended (`class Reader`, the two domain literals). 7. ≤ 16 mutants, warm-up run, code-mutants cap 300 s,
   sum 730 s. 8. Replay redone, G-checks None ×3.

## Open questions

1. `FM1b-4j1.toml`'s `structure` pins the ledger to the three hybrid decoders; it goes red once this block lands. It is past
   evidence (its manifest is the proof), not re-run: say so in PROGRESS when the row is closed.
2. If the implementation must move an anchor of the nine, the catalogue and the gate's table change together, with the reason
   in SIMPLIFY.md, before the freeze is lifted.
3. The `ignored` vs `malformed` split for sigalg is invisible to Go's runner (« not accepted »); the gate is stricter than Go
   on purpose. No Go change here.
