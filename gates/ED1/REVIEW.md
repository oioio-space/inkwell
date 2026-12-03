# ED1 pre-freeze review

Complete tier (multi-person writes to shared files; bytes from a peer). 2026-12-03.

- Root cause (architect, Opus): the read-only of every non-main file is deliberate (lot G-0a: only `main.typ` has an
  Automerge document); WIRE1 found the spreadsheet and the Markdown bar unreachable, hidden by the test hook
  `__inkwellTestTable`. ED1 takes over G-0b's text half: one document per file, not dropping `readOnly`.
- Formal model (formal-modeler, Opus): `docs/protocol/tla/FileDocs.tla`, 10 sound configurations (HomonymThree
  3 016 337 states), 19 mutants caught, 13 witnesses; Alloy `Tree.als` assertion with 3 mutants. The model proved
  ED-14 wrong twice (same bytes must be adopted in place; homonym suffix carries the id's hex) and found that her open
  view must close when her file is moved aside; the plan was corrected each time.
- Cross-family review (DeepSeek V4 Pro, 0.05 $, `~/inkwell-archive/2026-12-03/ed1-review/`): verdict changes;
  applied: model extensions for ED-17 and « Prendre la leur » before the freeze, ADR 0047, ED1-T6 mirrors the
  cached-handle case that needs `shareConfigChanged`, the model scoped within ED-13's limits with the limit behaviour
  specified, promotion never shares a kept file, the e2e proven to click the sidebar, PERF-MEM behind ED1_BENCH.
- Integrator decisions (`docs/autonomous-decisions.md`): publish on first change; per-device encoding; never destroy a
  person's bytes, « Prendre la leur » on a never-adopted file moves hers aside under a local unshared name; the
  124-minute deadline (complete tier, no method cap; precedent E2E3b 95 min).

Freeze run on main at rest: formal (336 s), alloy (35 s), lint, protocol, e2e-webkit (134 s), netsim (310 s),
fe-check, test-py green; vitest, code and Go mutants, go, e2e, perf-mem, hook-absent, simplify-report red because the
code, its tests and catalogues do not exist yet; spec green once the step-1 documents were written.
