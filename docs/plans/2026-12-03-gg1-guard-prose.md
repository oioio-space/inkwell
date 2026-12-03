# GG1 — the gate guard judges timeouts where they can be set, not in prose (light tier, tooling)

**Defect.** `scripts/gate-guard.py` `inspect` runs the timeout check (`timeout_values`, every line matching `TIMEOUT`,
keyed by the whole line with digits masked) on every changed file. In narrative Markdown a long line that quotes a
timeout (PROGRESS.md's E2E3 line: « 30 s test timeout », « never a higher timeout ») is one key: any other edit of that
line is « timeout expression removed or rewritten ». **Evidence:** 12 commits touching PROGRESS.md since 2026-11-20
are flagged by today's `inspect` (1d0c56d, a8f0d42, 8844792, 1fcd2f1, 8f1194b, 16de539, e611a26, 5221522, 1646d2c,
6373b34, 58f660a, f0dbfe4); `gates/guard-overrides.json` holds 10 overrides for PROGRESS.md prose written in three
days, and 23 for Markdown prose in all (docs/protocol/tla/README.md, ADR 0044, five plans). None changed a bound
that any test, script, gate or CI job runs.

**Cause.** The check has no notion of where a timeout can take effect. A Markdown file sets no timeout: no process
reads a time bound from Markdown (audit below).

**Audit (what reads a `.md` file).** `protocol/limits_test.go` reads `docs/protocol/spec.md` §16 (table of bounds):
its rows are pinned verbatim to `protocol/testdata/limits.json` and to the constants of `protocol/limits.go`, and
gate.py rule G-2 makes a gate that changes spec.md run that test; 0 of the 75 §16 rows match `TIMEOUT`, so the guard
never protected them; the bounds that run are in limits.go (35 lines match) and limits.json (17), still checked.
`frontend/src/extensions/commands.test.ts` reads `docs/design/spec.md` §8.2 (shortcuts, no time bound);
`scripts/perf/regression.py` and `reference.py` read CLAUDE.md's `HOT_PATHS:` line (package list); inventory,
block_done, check_claude_md and gate.py read PROGRESS.md, CLAUDE.md, SIMPLIFY.md and objectif-en-cours.md for names,
never a bound. No gate criterion and no workflow step reads a time bound from Markdown. Note: `deps.files` holds
scripts and `CONFIGS` only, never a `.md`; if a bound is ever read from Markdown, that file joins `CONFIGS`.

**Rules.**
- **GG-1** The timeout check skips files whose name ends in `.md` (case-insensitive). Prose may quote a timeout.
- **GG-2** Every other rule still applies to Markdown: a `.md` in the dependencies is « gate dependency changed »,
  `docs/perf/baseline/**` stays immutable (its README.md included), machinery is unchanged.
- **GG-3** Every other file keeps the timeout check unchanged. A denylist of one suffix, not an allowlist of « files
  that can set a timeout »: an allowlist would silently miss `.tla`, `.cfg`, `.json`, workflows, extensionless
  scripts, a new config format. Fail closed stays the default.
- **GG-4** Skip counts and thresholds need nothing: `skip_count` is 0 outside Go and JS/TS, thresholds are read only
  from `gates/*.toml` and `docs/perf/**/thresholds.json`.

**Self-test** (`prose_timeout_test()`, called from `self_test()`; each assert carries its name):
`GG-1 prose` — a PROGRESS.md line quoting « 30 s test timeout » rewritten passes, a `.MD` too, and so does a
removed one; `GG-2 dependency` — the same `.md` edit with the file in `deps.files` gives exactly
`["gate dependency changed"]`; `GG-2 baseline` — `docs/perf/baseline/x/README.md` raising a timeout is flagged;
`GG-3 code` — a timeout raise still yields a finding that starts with « timeout » (a non-empty list is not enough:
a gate `.toml` command change is flagged by `gate_toml` alone) in `.ts` (`timeout: 100` → `200`), `.go` (`WithTimeout`), a gate
`.toml` command (`timeout -k 10 60` → `120`), a workflow `.yml` (`timeout-minutes: 30` → `60`), `protocol/limits.go`,
and a `.txt` (not Markdown: still judged); `GG-3 near-miss` — `x.md.ts` and `README.mdx` keep the check (same « timeout » finding asserted).

**Old overrides stay.** Each ID binds the exact old and new file contents, so they can never match again and grant
nothing; removing them is churn and loses history. GG1's own diff is judged by the merge-base guard, so it takes one override
per finding that guard raises on it (at least « gate machinery changed » on `scripts/gate-guard.py`, and the
timeout finding on its PROGRESS.md edit), decision this plan.

**Threat model unchanged.** Prose that agents read as instructions (CLAUDE.md, skills, agent files) was never
judged as a gate bound and stays outside the guard's threat model, as before: the guard catches weakening by
convenience or mistake in what gates run, not instructions in prose.

**Proof (gate `gates/GG1.toml`).** The self-test; the named cases present in the source; a replay of the 12 commits
above through the new `inspect` with no finding, and fabricated code timeout raises still flagged; test:py;
inventory; the /simplify report.
