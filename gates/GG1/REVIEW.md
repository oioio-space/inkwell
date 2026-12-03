# GG1 pre-freeze review

Light tier: blind Opus review with the method's checklist (plan `docs/plans/2026-12-03-gg1-guard-prose.md` and the gate
draft only), 2026-12-03. Verdict: freeze after two small edits; no blocking problem in the rule.

- Audit confirmed: nothing reads a time bound from Markdown (`docs/protocol/spec.md` §16 has no row matching TIMEOUT;
  its bounds stay guarded in `protocol/limits.go` and `protocol/testdata/limits.json`); `deps.files` never holds a `.md`
  (`SCRIPT_REF` matches scripts only, `CONFIGS` lists none); the fallback (a `.md` that ever holds a bound joins
  `CONFIGS`) is enough.
- Applied: every GG-3 case and every replay raise asserts a finding starting with "timeout" (a gate `.toml` is
  otherwise flagged by `gate_toml` alone); GG1's own diff needs one override per base-guard finding; agent-read prose
  (CLAUDE.md, skills) stays outside the guard's threat model, stated; the `cases` criterion matches the call by a
  multiline regex, not a substring.
- Abuse: renaming a test or config to `.md` still raises « test file deleted » or « timeout removed » on the old name.

Freeze run on main, 2026-12-03: `cases` red (call and five case names absent), `replay` red on the 12 PROGRESS.md
commits with « timeout expression removed or rewritten », code raises still flagged; self-test, test-py, inventory
green; simplify-report red (no report yet). Caps 530 s within 540 s (G-1).
