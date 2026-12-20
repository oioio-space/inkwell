# FM1b-4j1 — freeze

Gate `gates/FM1b-4j1.toml`, written on main 3e35b240 plus the drafted spec (§9.4 AH-1, §9.5), CDDL, CHANGES section and
ADR 0052 (proposed) in worktree `inkwell-FM1b-4j`; plan `docs/plans/2026-12-20-fm1b4j-one-repo-decoder.md`, vectors
`docs/plans/drafts/fm1b4j1/vectors.md`. To be frozen only after the cross-family review of the plan, the spec, ADR 0052
and this gate (« ## Specification » of `REVIEW.md`); the review accepts ADR 0052, which `structure` then requires.

## Choices the gate fixes (the plan or the draft left them open)

- **Named tests.** TS, `frontend/packages/protocol`: `FM1b4j-C1` (the one corpus runner; its title carries
  `step <N>` from `step.json`), `-S1`, `-R1`, `-N1`, `-N2` (every code point 0..0x10FFFF against `presence-h.json`),
  `-P1` (seeds 1-6), `-D1` (the differential's writer). Go: `TestPresenceFile`, `TestPresenceNameSet`,
  `TestPresenceNameSetAll` (every code point but surrogates), `TestUndecided` (`protocol/repo`), `TestCurrentStepIsStepFile`
  (`protocol/conformance`); `FuzzRepoMessage` stays the fuzz target, seeded with every vector and its own context.
- **Differential (ADR 0052).** D1 writes JSON lines `{source: "vector" | "seed-N", id, type, input_hex, context,
  verdict: admitted | undecided | refused | ignored, reason}` to `$INKWELL_FM1B4J_DIFF_OUT` (declared in
  `.env.reference`); `protocol/cmd/repo-verdict` reads the same lines on stdin and writes `{id, verdict, reason}`.
  Generated corpus: ≥ 1 000 messages per seed, every type admitted and refused at least once, some undecided, some
  ignored.
- **Reasons (revised after review round 1).** Every presence refusal carries its PF-5 reason (`presence.type`, `.key`,
  `.channel`, `.state`, `.name`, `.name.len`, `.name.h`, `.file`, `.anchor`, `.head`; first in the table's order, values
  in the order name, file, anchor, head); `vectors-match-draft` recomputes each from §9.5 and requires every one reached
  by a vector; `differential` requires TS = Go reason on every line and every PF-5 reason on some line. Undecided
  refusals: `document not in the admitted set`; `presence-snapshot-critical`: `unknown must-understand key (inner
  payload)`. The four presence maps are closed (CDDL): an extra key is refused with `presence.key`.
- **H.** `protocol/testdata/presence-h.json` (SHA-256 `820c491d…dce4d8`, 20 ranges, 4 235 code points) is the single
  normative list: `presence-h` reruns `protocol/cmd/presence-h/main.py` on the two Unicode 16.0.0 files fetched once from unicode.org into the ignored `.task/ucd-16.0.0` (the script
  checks both files' pinned SHA-256) and compares byte for byte; `structure` checks the spec prints the same 20 ranges,
  that a Go source under `protocol/`, a TS source of the package and the generator read (or are generated from) the
  file, and that no source hand-lists a range (marker endpoints `1BCA0`, `E0FFF`, `17B4`, `115F`, `FFF8`, outside a
  « Code generated » file naming `presence-h.json`). The 72 H edge vectors (33 refused, 39 accepted) are generated
  by the gate from the file, ids `presence-name-h-<hex>` / `presence-name-ok-<hex>`, compared case-insensitively. The
  vector count (129) is read from the draft's § 6 while the draft exists, 129 otherwise. `presence-h` needs the
  archive's UCD files: it runs on this machine only (as the gate does).
- **Base vectors.** The 50 `repo_message` (and other) vectors of 3e35b240 keep decoder, verdict, bytes, context and
  `expect`; `known` appears only in the `undecided-*` contexts.
- **Ledger.** `PENDING_TS` (a non-test `.ts` of the package, entries `{ decoder: "…", block: "…" }`) holds the three
  hybrid decoders on FM1b-4j3; any other pending decoder needs a `**<block>**` row in PROGRESS.md; no decoder TS
  implements (repo, URL, blob, the four fingerprint ones) may sit there.
- **Mutants** (24): TS `tfile tfive treason tclosed tutf8 thpage teph tfilter` → C1 (so C1 compares `expect.reason`),
  `tedge` (the H range comparison off by one) → N2, `tstep` → S1, `tregistry` → R1, `tstrip` → N1; Go `gfile gfive` →
  TestPresenceFile + TestRepoVectors, `greason gclosed gfilter` → TestRepoVectors, `gedge` → TestPresenceNameSetAll +
  TestRepoVectors, `gutf8` → TestPresenceNameSet + TestRepoVectors, `gstrip` → TestPresenceNameSet, `ghpage geph
  gknown` → TestUndecided + TestRepoVectors, `gstep` → TestCurrentStepIsStepFile. `treason`/`greason`: two PF-5 reasons
  swapped; `tclosed`/`gclosed`: a closed presence map (heartbeat, goodbye, update) accepts an extra key. The earlier
  « ZWJ refused » mutant is gone: ZWJ's membership now comes from the file, and N2/All cover every code point.
  Files: any source under the package / `protocol/`.
- `vectors-match-draft` (named in the draft §0) is a criterion of its own: its CBOR reader and PF/H predicate are
  written from §9.5, a fourth reader; its CBOR reader was checked on the base corpus, and its PF-5 function gives each
  of the ten reasons on a sample case and accepts the full snapshot, `❤︎` and the empty snapshot.

## Caps measured on the base (this machine, idle after the push CI ended, `scripts/heavy.sh`)

| Criterion | Measured on 3e35b240 | Cap |
|-----------|----------------------|-----|
| structure | 0.2 s | 60 s |
| presence-h (`main.py` on the archived UCD, `cmp`, `sha256sum`) | 0.06 s | 30 s |
| vectors-regen (`vectors:repo`; 129 more small vectors to come) | 64.8 s | 180 s |
| vectors-match-draft | < 0.1 s | 60 s |
| go-protocol (`go test -count=1 -json ./...` in `protocol`) | 33.6–36.1 s | 300 + 20 s |
| go-fuzz (seed run < 2 s; a 20 s fuzz took 21.6 s, so 60 s ≈ 62 s) | ≈ 65 s expected | 90 + 120 s |
| vitest (`vitest related` on four sources: 164 files, 1 735 tests; N2 adds one 1.1 M-code-point loop) | 55.5–66.4 s | 300 + 20 s |
| differential (a filtered package run 1.0 s; `go run` compile ≈ 10–20 s) | ≈ 40 s expected | 150 + 120 + 20 s |
| code-mutants (12 mutants + ≤ 5 controls; copy 0.07 s, filtered package run 1.0 s under heavy.sh) | ≈ 1 min expected | 420 s |
| go-mutants (12 overlay runs of one package's named tests, a few s each) | ≈ 1–2 min expected | 420 s |
| types (Biome, svelte-check) | 6.6 s | 120 s |
| inventory | 4.9 s | 60 s |
| simplify-report | < 1 s | 20 s |

Sum of caps 2 510 s ≤ 2 700 s (190 s margin) (max_minutes 45, G-1). G-1, G-2, G-3 checked with `scripts/gate.py`
(`deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem`): None ×3; G-2 finds `go-protocol`.

## Replay on the base (red for the right reason)

- `structure` (23 problems): ADR 0052 not accepted; no `step.json`, no `TestPresenceNameSetAll`, no `TestCurrentStepIsStepFile`; no TS source reads
  the step from `step.json`, `conformance.test.ts` and `url.test.ts` read it, `blobnode.test.ts` pins 3,
  `conformance.test.ts` defaults to 1; no `parseRepoMessage`, `presenceName`; Go `Context` without `Known`, `Message`
  without `Undecided`, no `PresenceName`; FuzzRepoMessage without `Known`/`Undecided`; no `cmd/repo-verdict`;
  `step.json` not in `notGenerated`; `INKWELL_FM1B4J_DIFF_OUT` undeclared; no Go, TS or generator source reads
  `presence-h.json`; no `PENDING_TS`; no catalogues. The drafted spec (PF-5 table, the 20 ranges), CDDL (closed maps),
  `presence-h.json` digest and CHANGES checks pass.
- `presence-h`: green (the drafted file is the script's output on the pinned UCD files).
- `vectors-regen`: green (64.8 s; regression check until the generator changes).
- `vectors-match-draft`: the 129 draft cases are all missing (the gate's table counts 129: 57 typed, 72 H edges).
- `go-protocol`: every test passes; `TestPresenceFile`, `TestPresenceNameSet`, `TestUndecided`,
  `TestCurrentStepIsStepFile` ran 0 times.
- `go-fuzz`: 50 seeds, 179 required.
- `vitest`: 1 735 tests (the three known todo/skipped titles only); no `FM1b4j-*` title, no C1 at a step.
- `differential`: no D1 (the filtered run finds nothing), so no `ts-verdicts.jsonl` and no `cmd/repo-verdict`.
- `code-mutants`, `go-mutants`: no catalogue.
- `types`, `inventory`: green (regression checks).
- `simplify-report`: no report, no review.
