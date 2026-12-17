# FM1b-4f4 — freeze

Gate `gates/FM1b-4f4.toml`, written on main 4fe43264 (worktree `inkwell-FM1b-4f4`, branch FM1b-4f4); plan
`docs/plans/2026-12-17-fm1b4f4-admission-bounds.md`. To be frozen only after the cross-family review of the plan and
this gate (« ## Specification » of `REVIEW.md`). The executable model (no TLA+ or Alloy, point 9) is recorded in
ADR 0051 (`docs/adr/0051-document-url-parser-differential.md`, proposed; the review accepts it before the freeze).
DU-1 bounds, derived exhaustively over all 16-byte ids (plan §2): encoded id 21 to 28 characters, URL 31 to 38;
`docurl-min` is the true shortest (15 zero bytes then 0x01, 31 characters), `docurl-zero` the all-zero id (32).

## Caps measured on the base (this machine, idle, `scripts/heavy.sh`)

| Criterion | Measured on 4fe43264 | Cap |
|-----------|----------------------|-----|
| structure (Python DU reference over every vector, greps) | 0.1 s | 60 s |
| vectors-regen (`vectors:repo` regenerates `repo.json` byte for byte; `vectors:docurl` is new and small) | 63.6–64.0 s | 240 s |
| go-protocol (`cd protocol && go test -count=1 -json ./...`) | 33.6–34.8 s | 300 + 20 s |
| go-fuzz (`-list` 0.2 s; a 20 s `FuzzRepoMessage` run took 21.5 s, so 60 s + 30 s of fuzzing ≈ 93 s) | ≈ 93 s expected | 60 + 120 + 90 s |
| go-app (`go test -count=1 ./internal/app`, the one owner expected) | 123.8 s | 60 + 420 + 20 s |
| vitest (`vitest related` on the nine sources: 161 files, 1 617 tests) | 44.2–44.9 s (59.5 s on five of them) | 400 + 20 s |
| code-mutants (9 mutants, ≤ 6 control runs, 2 Biome runs, each filtered Vitest run 1–5 s in a copy; ES1's 11 took ≈ 60 s) | ≈ 3 min expected | 600 s |
| go-mutants (7 overlay runs (5 protocol, 2 app); a named `internal/app` test under an overlay of `protocol/` took 1.2–1.7 s) | ≈ 2 min expected | 480 s |
| types (Biome, svelte-check) | 6.5–6.9 s | 120 s |
| inventory | 4.3–5.5 s | 60 s |
| simplify-report | < 1 s | 20 s |

Sum of caps 3 090 s ≤ 3 300 s (max_minutes 55, G-1). G-1, G-2 and G-3 checked with `scripts/gate.py`
(`deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem`): None ×3; `go-protocol` is the criterion G-2 finds
once the block changes `spec.md`, and no criterion names Go packages by hand (G-3).

## Replay on the base

- `structure` fails for the right reasons (52 problems, rerun after the round-1 fixes): no `docurl.json` (27 cases) nor the five `project-url-*`
  handshakes; no owner (`protocol/url.go`, `packages/protocol/src/url.ts`, no `bs58check` pin); the old `{1,70}` rule in
  the Go and TS references, the generator and the CDDL; `MaxProjectURLBytes` without the DU constants;
  `validRootURL` with its own rule; the six webview readers import `isValidAutomergeUrl`/`parseAutomergeUrl`
  (`admission.ts`, `scope.ts`, `history.svelte.ts`, `observe.ts`, `workspace.svelte.ts`) and two keep
  `MAX_PROJECT_URL_LENGTH`; no Biome guard; `setRoot(url: AutomergeUrl)`; no §9.2.4, DU rules, §16.2 row,
  CHANGES section, ADR 0051 not accepted. The existing `arrive` vector passes the check (the CBOR reading of `projectUrl` works).
- `vectors-regen`: `repo.json` regenerates identically (64 s), then « Missing script: vectors:docurl ».
- `go-protocol`: every protocol test passes; `TestDocumentURLVectors` ran 0 times.
- `go-fuzz`: no `FuzzDocumentURL` in package `protocol`.
- `go-app`: no owner (no Go change yet), so `internal/app` is not run.
- `vitest`: 1 617 tests pass; every `FM1b4f4-*` title is missing.
- `code-mutants`, `go-mutants`: no catalogue.
- `types`: green (regression check).
- `inventory`: red on the base for a reason outside the block: main's CI run 50104514768 (commit 4fe43264) has
  `ci-e2e-3` failed, reported by the `ci` check (« fix main first »); green on the same tree earlier in the session, before
  that run finished. It must be green again before the gate runs.
- `simplify-report`: no report, no review.

The defects themselves were reproduced on the base outside the gate (plan §1.2): a 76-character `#heads` projectUrl and
68/69-character ids accepted by `admission.ts`, `…2akvofn6…` accepted by `validRootURL` with a bad checksum, and
0.58 s / 9.3 s for one `isValidAutomergeUrl` of a url with a 16 000 / 64 000-character `#` part.
