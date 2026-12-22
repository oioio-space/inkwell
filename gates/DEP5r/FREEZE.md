# DEP5r freeze

DEP5r is DEP5's gate (first frozen on its branch before FR1, never on main) with identical criteria plus the `expect` and `red_because` fields of rule G-5
(block FR1): DEP5 was frozen on its branch before FR1 landed. Expected results on the base (main plus the DEP5 freeze,
without the dependency change): `versions` red (old pins); `tests`, `websocket-contract` and `lint` red because the frozen
`internal/invite/dep5_test.go` uses `websocket.ErrBadStatus`, new in coder/websocket 1.8.16, so `internal/invite`
does not build on the base (found by the rehearsal; DEP5's freeze note named only `versions`); every other judged
criterion green; `inventory`, `github` and `simplify-report` run after
the candidate. The rehearsal (`gates/DEP5r/REHEARSAL.md`) replays them; the measurements below are DEP5's.


Tree: branch DEP5 at a748b7a2 plus the block's working-tree changes (PR #17's go.mod/go.sum, the four mise-action
pins on v5.6.1, the x/tools v0.54.0 pin of scripts/deadcode.sh). Each criterion's command run verbatim with `bash -c`
(scratch runner reading gates/DEP5r.toml), sequentially, 2026-12-21 around 16:33 CET, development machine, one heavy job; rerun in full around 16:57 CET after
Codex's review (finding 3: `internal/invite/dep5_test.go`, criterion `websocket-contract`, `max_minutes` 45 → 47), the
table below is that rerun. `websocket-contract` rerun alone around 17:10 CET after the Opus review (minors 2,
4, 5, 6: DEP5-5 renamed `TestDEP5_5ServerCloseEndsReadLoop` without its unfailable UTF-8 assertion, the -json stream
kept in `gates/DEP5r/websocket-contract.json`, the passed names printed): exit 0 in 2 s, the 8 names printed.

| Criterion | Cap (s) | Exit | Seconds | Note |
| --- | --- | --- | --- | --- |
| versions | 30 | 0 | 0 | On main's go.mod, .github and deadcode.sh: exit 1, every pin named (red for the right reason). |
| build | 300 | 0 | 5 | `go mod verify`, `go mod tidy -diff`, both modules build (warm cache). |
| deadcode | 180 | 0 | 5 | No new unreachable exported function; v0.53.0 and v0.54.0 outputs identical (64 functions). |
| tests | 900 | 0 | 190 | 32 root packages selected by gate_pkgs.py (go.mod changed), heavy.sh queue wait included; earlier runs 140 s and 182 s. |
| websocket-contract | 120 | 0 | 2 | 8 named tests and subtests passed (DEP5-1 to DEP5-5, -race); an earlier run 12 s; 50 repeats under -race all green. On 1.8.15 (`-modfile`, `-overlay` without DEP5-1's ErrBadStatus line): DEP5-2 and the three DEP5-3 subtests red (dial 3.0 s each), the rest green. Mutants of mailbox.go: `%w` on the dial error killed by DEP5-1, `StatusGoingAway` killed by DEP5-4. |
| lint | 600 | 0 | 7 | Warm golangci-lint cache; a cold run is longer, cap kept at 600 s. |
| lint-actions | 60 | 0 | 0 | actionlint, zizmor (no findings), ci_image.py check. |
| scan-code | 300 | 0 | 6 | gosec and govulncheck: no vulnerabilities found. |
| inventory | 60 | 0 | 5 | 0 unfiled items. |
| github | 180 | 1 | 0 | Expected before the candidate run: gates/DEP5r/GITHUB.md has no `run:` line yet. |
| simplify-report | 30 | 1 | 0 | Expected before step 3: gates/DEP5r/SIMPLIFY.md not yet written. |

G-rules (`deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem`, `candidate_problem`): all None (rerun after Codex's review, and again after the Opus review's minors). Caps sum to
2 760 s <= 2 820 s.
