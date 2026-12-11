# COH1a3 — gate review before the freeze (2026-12-11)

Cross-family review on a free model (Codex quota out until 2027-01-06, Gemini quota out, no OpenRouter recharge):
two rounds, `review-nemotron-round1.md` and `review-nemotron-round2.md`, then the integrator's (Opus) check of each
finding against the code and the gate's own run on the unchanged tree.

## Applied (round 1)

- 1, 2: `map` refused correct code (grouped struct fields; unnamed or `_` parameters): both regexes widened, checked on
  a synthetic correct `internal/store` and on the unchanged tree (still red for the right reason).
- 4: NoReplace emulated by a stat then a rename races; `map` now requires `.Link(` in internal/store.
- 5: nothing proved Check runs before publishing: named test `TestWriteCheckFailurePublishesNothing` and mutant W5.
- 7: a `NoSync:` set from a variable escaped the literal check: any `NoSync:` key outside snapshot.go is refused.

## Rejected, with the reason

- 3 (W1 and W2 share a killing test): each mutant runs alone; a test asserting the exact sync sequence kills both.
- 6 (temp file left on panic): Go runs deferred calls on panic.
- 8 (test syncer unspecified): mutants W1, W2 and W4 are the proof that it observes each sync.
- 9: code coupling outside the gate, not a gate defect.
- 10 (`.Sync()` false positives): the map's run on the unchanged tree lists only the five planned copies.
- 11, 12, 15: by design (WriteAtomic[From] are direct wrappers; a superset of derived packages is harmless; a new
  rebuildable store is a new gate).
- 13: protocol's root package takes 16 s; internal/transport/p2p is in the root module.
- 14: PRV-108's exclusion is justified in the header (E2E3 class A) and the export path is proven by PRV-102, PRV-103
  and TestExportPDFIsDurable.
- Round 2 note (`NoSync:` in a comment would fail `map`): accepted as a known strictness; the implementation writes
  no such comment.

## Changes from the 2026-12-04 draft (integrator, before the review)

- Go packages derived by `scripts/gate_pkgs.py` (rule G-3): the draft's nine hand-named packages missed ten
  consumers; `-race` over the owners (`--owners`), plain over the closure.
- go-mutants through `scripts/go_mutants.py` (MUT2 overlay) instead of a repository copy.
- Caps in heavy.sh's `--timeout` form (CA1a); every measure redone on 2026-12-11.
