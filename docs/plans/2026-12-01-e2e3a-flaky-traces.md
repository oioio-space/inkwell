# E2E3a — CI keeps the traces of first attempts that failed (light tier, tooling)

**Defect.** E2E3's triage (27 `ci-e2e*` jobs of 18 runs, 2026-12-01) counts 14 WebKit tests that fail their first
attempt and pass on Playwright's retry (`retries: 1` on CI). None of them left a trace: `ci.yml`'s step « Keep
Playwright traces on failure » uploads `frontend/test-results/` only when the job fails (`if: failure() && …`), and a
job whose tests all pass on retry succeeds. Their causes (a guest stuck in « Vérification… », an editor rebinding after a
join, timing assumptions) cannot be proven from the server log alone, and they do not reproduce locally (54 of 54 on
WebKit without retries).

**Fact measured (Playwright 1.64.1, `trace: "retain-on-failure"`, `retries: 1`).** A test that fails then passes
keeps its failed attempt's `trace.zip` and `error-context.md` in `test-results/`; only the passing retry's folder is
removed ([trace viewer][tv]: « remove it from successful test runs »; [retries][rt]). So the evidence exists on the
runner and is thrown away with it.

**Rule.** The step uploads, after every e2e shard (`if: always() && matrix.part == 'e2e'`: also after the 35-minute
cap, where a hang leaves its evidence; a run cancelled by a newer one costs only the upload), the failed attempts'
`frontend/test-results/**/trace.zip` and `**/error-context.md` only — passing tests write screenshots there too
(`collab.spec.ts`, `present.spec.ts`, `info.outputPath` in `l2`/`l3`/`files`/`problems`), which would otherwise be
uploaded on every green run; Playwright's `.last-run.json` is a hidden file, which upload-artifact skips by default —
as `playwright-traces-<shard>-<run attempt>` (a re-run of a job is a new attempt, and a second artifact of one name is
refused) for 7 days, nothing when every test passed first time (`if-no-files-found: ignore`). Nothing else changes:
same retries, same timeouts, same trace mode.

**Proof (gate `gates/E2E3a.toml`).** The workflow rule (the step's condition, name, paths, retention, no-files
policy); lints; a GitHub candidate run green whose e2e jobs ran the step, each with a `playwright-traces-*` artifact if
and only if its Playwright summary counts a flaky test; inventory.

[tv]: https://playwright.dev/docs/trace-viewer
[rt]: https://playwright.dev/docs/test-retries
