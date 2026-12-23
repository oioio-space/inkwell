# FR1d — a witness may drop a frozen spec test's freeze guard, and nothing else (2026-12-23)

Block FR1d (tooling, light; born of RDV2's freeze rehearsal on 2026-12-23). Gate: `gates/FR1d.toml`; measurements
before the freeze: `gates/FR1d/FREEZE.md`; tests `scripts/gate_rehearse_guard_test.py`; mutant catalogue
`scripts/gate_rehearse_guard.mutants.toml`.

## 1. Defect

`python3 scripts/gate.py --rehearse RDV2` (2026-12-23, RDV2's worktree, the freeze set staged, the witness applied)
reported two findings; one is the lint of RDV2's own tests (fixed in RDV2), the other:

    witness: freeze-delta failed (internal/invite/rdv2_test.go: 100644 63b0a002… in the witness, 100644 e5f51cc6… in
    the freeze delta …)

RDV2 freezes its four spec test files behind `//go:build rdv2spec` (or `rdv2unit`): they call `rendezvousFault` and
`invite.CheckNameplate`, which only the implementation adds, so without the guard the freeze commit would break
`go build`, `go vet` and `go test` of `internal/invite` on main (the freeze keeps main green). The gate's criteria pass
`-tags rdv2spec`; the implementation drops the guard line. The same pattern froze RDV1 (`rdv1spec`), P2PT3 and WC1h,
all frozen before FR1 landed (2026-12-22 06:08; RDV1's manifest 03:09).

## 2. Root cause

FR1's rule G-5 (`scripts/gate.py`, `witness_delta_problems`) compares each path of the freeze delta D that
`classify` calls code with the witness's working tree, byte for byte: « a D path changed in the witness (a spec test
stubbed) » is a finding (FR1-17). That is right for a stub, and it also refuses the one change the freeze-guard pattern
needs. FR1's plan did not consider the pattern; nothing else in the repository replaces it (a test file that does not
compile cannot be frozen on main, and leaving the tests out of the freeze would let the implementation write the tests
it is judged by).

## 3. Contract

A frozen path is admitted by the witness check when all hold:

1. it is a Go test file (`*_test.go`), present in D and in the witness, mode unchanged;
2. its frozen content is exactly `//go:build <guard>`, a newline, a blank line, then the witness's content, byte for
   byte (Go: a `//go:build` line precedes the package clause and is followed by a blank line;
   `go help buildconstraint`);
3. `<guard>` is a freeze guard of the lot (`freeze_guard_tags`): a tag that one of the gate's own criteria passes with
   `-tags` (`-tags x`, `-tags=x`, a Python list item `"-tags=x"`, comma lists read), and that is the lot's own, its id
   in lower case followed by a suffix (`rdv2spec` for RDV2; not `rdv2`, not `rdv1spec`).

Any other difference stays a finding: a body changed besides the guard, a guard no criterion passes, another lot's tag
or the bare lot id, a non-test file, the guard line dropped without its blank line, a guard that is not the first line.
The rule removes no proof: the rest of the file is byte-identical to what was frozen and reviewed, the gate runs those
tests with the guard's tag, and with the guard dropped they run in every `go test` of the package after it.

## 4. Implementation

`scripts/gate.py`: `GUARD_TAGS`, `freeze_guard_tags(lot, config)`, `guard_dropped(root, path, value, now, guards)`;
`witness_delta_problems(root, delta, guards)` skips a path `guard_dropped` admits; the rehearsal passes
`freeze_guard_tags(lot, config)`. FR1's catalogue `scripts/gate_rehearse.mutants.toml` keeps its mutant
`witness-delta-unchecked` (« problems = [] ») on the new call line. `.claude/skills/new-gate/SKILL.md`, step 4, says
how a spec test that needs code not written yet is frozen.

## 5. Tests and mutants

`scripts/gate_rehearse_guard_test.py` runs the real rehearsal on FR1's fixture repository (the class `Rehearsal` of
`scripts/gate_rehearse_test.py`, its tests not rerun): FR1d-1 the admitted change, for each `-tags` form, two guards
and a comma list; FR1d-2 every refused change of § 3. Mutants (7): the guards not passed, a comma list read as one
tag, any `//go:build` line admitted, any file, other lots' tags, the bare lot id, the blank line optional; each must
fail its named test. Checked before the freeze: FR1d-1 fails with main's `gate.py` (3 failures, 1 error), FR1d-2
passes there (it is the regression guard of FR1-17's refusal).

## 6. Alternatives set aside

- Leave the spec tests out of the freeze, written with the code: the implementation would write the tests it is
  judged by, against « spécifier d'abord ».
- Freeze compiling stubs (an `export_test.go` with panicking functions): the implementation would still change a
  frozen file, and the stub would be code written before its spec.
- Keep the guard after the implementation and run the package's tests with the tag everywhere: every `go test` of the
  project would need the lot's tag forever.
- A list of admitted edits in the gate file: a second place for a rule that the freeze-guard line already states.

## 7. Residuals

None. RDV2 is rehearsed again once FR1d lands, with the guard rule [RDV2].

## Sources

- Go build constraints: `go help buildconstraint` (Go 1.27.5): « Constraints may appear in any kind of source file
  (not just Go), but they must appear near the top of the file, preceded only by blank lines and other comments. These
  rules mean that in Go files a build constraint must appear before the package clause. To distinguish build
  constraints from package documentation, a build constraint should be followed by a blank line. »
  https://pkg.go.dev/cmd/go#hdr-Build_constraints
- Project: FR1 plan `docs/plans/2026-12-21-fr1-freeze-rehearsal.md` (rule G-5, FR1-17); RDV2 plan
  `docs/plans/2026-12-22-rdv2-handshake-error-text.md` (« Freeze »); `gates/RDV1.toml` (the `rdv1spec` guard).
