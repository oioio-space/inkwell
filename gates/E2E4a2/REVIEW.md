# E2E4a2 — review of the gate before the freeze (2026-12-12)

Standard tier. Gemini (`agy`) quota exhausted (resets in 19 h), so one blind Opus review with a checklist (red for the
right reason, pipefail traps, every bound checked on three jobs, no bound weaker than E2E4a's, G-1, header facts).

| # | Finding | Outcome |
|---|---|---|
| 1 | Nothing required the frontend exclude to grow: a matrix `[1, 2, 3]` with only `{part: frontend, shard: 2}` excluded gives two `ci-frontend` jobs, and `github` keyed jobs by name, so a red one could hide behind a green one | fixed: `ci-yml` requires both excludes; `github` fails when two jobs share a name |
| 2 | Header: « E2E4a2 balances » named the wrong block | fixed: « E2E4a balances » |
| 3 | G-1 arithmetic counted `partition` as 60 s; it runs four listings of 60 s | fixed: 1480 s <= 1800 s |
| 4 | Header said only `ci-yml` is red; `github` is too (no GITHUB.md) | fixed |
| 5 | « each pays one more build »: only the extra shard does | fixed |
| 6 | A failed job whose only failing tests are SHEET-MU is accepted even if another step also failed (upload) | kept: same as E2E4a, and every other job must be green; the upload failure would leave no JSON report, which the next `--record` notices |
| 7 | On a host 1.45 times slower for the whole suite a shard is about 19.7 min, close to the 20-minute bound | noted: the measured whole-shard factor is 1.24 (shard 1, run 48975597054), about 16.9 min; the bound is not raised |

Checked OK: partition's three-way disjointness and union under `set -euo pipefail`; the ci-yml regexes against
`ci.yml`; all three jobs, 25 / 20 / 5 min, test total, SHEET-MU-only tolerance, attempt 1, head equal to the tree.
