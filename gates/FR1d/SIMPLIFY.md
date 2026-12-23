# FR1d — /simplify and code review

Reviewer: Claude Opus 5.5 (medium), blind, as an Orca worker (Codex quota out until 2027-01-16 and Gemini until
2026-12-27: method v2 « When Codex is absent », light tier keeps the blind Opus review); the integrator (Opus) read the
diff for reuse, simplification, efficiency and altitude.

Verdict of the code review: ACCEPT, no blocking finding. The reviewer replayed the 22 tests of the two files and the 7
catalogue mutants (all killed by their named test), probed the admission directly (CRLF in either side, a BOM, chmod,
deletion, a compound or negated guard, two guards at once: all refused) and ran the new check on RDV2's real freeze
set and witness, read-only: guards `{rdv2spec, rdv2unit}`, 4 freeze-delta problems without them, 0 with them;
`gates/RDV1.toml`, `P2PT3.toml` and `WC1h.toml` also give their guards.

## Applied

- F1: « mode unchanged » had no test (a mutant dropping the mode comparison survived): FR1d-2 gains « mode changed »
  (the guard dropped and the file made 0755). Checked: that mutant now fails FR1d-2. [done]
- F2: the third `-tags` form (a Python list item) was never generated: FR1d-1 gains a three-guard case. [done]
- F3: `guard_dropped`'s `value == "deleted" or now in (…)` is implied by the mode comparison (called only when
  `now != value`; « deleted », « present » and « missing » never equal a mode): removed; the `any-file` anchor
  follows. [done]
- F6: a hyphenated lot (42 of 265 gates) could have no guard, a Go tag having no hyphen: `freeze_guard_tags` drops the
  hyphens of the id (`fm1b4j5spec`), tested in FR1d-1; the new-gate skill names the forms read. [done]
- F7 (before FR1d, same function): a frozen regular file replaced by a symlink to identical content was accepted, and
  so would be one to the content without its guard: `witness_delta_problems` counts a symlink as missing; FR1d-2 gains
  « a symlink ». Checked: without that clause FR1d-2 fails. [done]
- F4, F5 (limits, no change of the rule): « the lot's own » is a prefix test (lot RDV reads `rdv2spec`), and a mention
  of `-tags` in a command counts as passing it; both are usable only through the lot's own frozen gate and delta,
  which the freeze review reads. Written in `freeze_guard_tags`'s docstring (the plan is frozen). [done]

## Set aside

- Efficiency: the check reads one blob per differing frozen test file, only in a rehearsal; nothing to save.
- Quoted tag values and the two-item list form (`"-tags", "x"`): no gate uses them; they fail closed (a finding).

## Verified

After the fixes: `py` (1.3 s), `mutants` (7 of 7 killed, 7.1 s) and `runner-tests` (19.7 s) exit 0, run verbatim;
`scripts/gate-guard.py --base main` and `--base HEAD` pass with the recomputed override ids.
