# DC1 — the deadcode baseline is exactly the set of unreachable exported functions

Block DC1 (light, tooling, coherence), found on 2026-12-21 by DEP5. Gate: `gates/DC1.toml`; freeze measurements:
`gates/DC1/FREEZE.md`.

## Need

`mise run deadcode` (`scripts/deadcode.sh`, in `ci` and `pregate`) is the audit's guard against exported functions no
production command reaches (audit lot 1, `docs/plans/2026-10-31-architecture-audit.md`, decision D4: « `deadcode` avec
base figée »). Its baseline, `scripts/deadcode-baseline.txt`, lists the known ones, each with the reason it stays.
The check reports only names missing from the baseline. A baseline line whose function became reachable is never
reported, so the baseline drifts from the truth and hides a future regression: if such a function becomes unreachable
again, nothing fails, since it is still « known ».

## Root cause, with evidence

`scripts/deadcode.sh` on main (`508f2a32`) computes one direction of the set difference:

```jq
| unique - $known | .[]
```

Measured on 2026-12-22 (main, x/tools v0.54.0): the analyzer reports 37 exported unreachable names; the baseline lists
43. The 6 baseline lines the analyzer no longer reports:

```
github.com/oioio-space/inkwell/protocol/invite.OpenSealed
github.com/oioio-space/inkwell/protocol/invite.OpenSealedTicket
github.com/oioio-space/inkwell/protocol/sig.VerifyComposite
github.com/oioio-space/inkwell/protocol/sig.VerifyCompositeContext
github.com/oioio-space/inkwell/protocol/trust.GenesisV3
github.com/oioio-space/inkwell/protocol/trust.NewV3
```

and `mise run deadcode` exits 0 all the same. Their comments forecast the event: « → PQ1d2c, which removes it here ».
The app switched to v3 in PQ1d2c2a and PQ1d2c2b (`3adb2524`, `02ca3d1f`, 2026-12-07), which made them reachable
(`deadcode -whylive`: `invite.OpenSealed` « is reachable only through reflection », the Wails binding;
`sig.VerifyComposite` through `trust.VerifyAll`), and nothing asked for the lines to go. The forecast removal relied on
memory; the one-way difference is the cause, not the forgotten edit.

## Design

One rule, both directions: the baseline is exactly the set of exported functions the analyzer reports unreachable from
`./cmd/...`.

- `found - baseline` non-empty: each name printed `✗ new unreachable exported function: NAME` (unchanged wording);
- `baseline - found` non-empty: each line printed `✗ stale baseline line, now reachable or gone: NAME`, plus one hint
  on stderr: `deadcode -whylive=NAME ./cmd/...` explains why a name is reachable;
- either non-empty: exit 1; both empty: exit 0, `✓ deadcode: the baseline is exactly the unreachable exported
  functions`.

The jq program computes both differences in one pass over the same normalised sets (comments, blank lines and
surrounding spaces dropped, then `unique`), emitting `new\tNAME` and `stale\tNAME` lines the shell prints. Which names
count is unchanged: exported last segment (`Scope.Lose` counts, `queue.pending` does not), as before.

A seam for the fixture test, no environment variable (nothing to declare in `.env.reference`):
`scripts/deadcode.sh [--report FILE] [--baseline FILE]`. `--report` compares a saved `deadcode -json` output instead of
running the analyzer (the x/tools pin check runs only with the analyzer); `--baseline` compares another baseline.
Paths are resolved before the script moves to the repository root.

Then the six lines leave the baseline with the comments that explain them (the comment above
`protocol/trust.VerifyV3`, still unreachable, stays).

## Tests

`scripts/deadcode_test.py` (unittest, run by `test:py`), on saved analyzer outputs:

- DC1-1 a stale baseline line: exit 1, that line named, nothing else;
- DC1-2 a new name: exit 1, that name named, nothing else;
- DC1-3 an exact baseline (comments, blank lines, spaces, unexported names aside): exit 0;
- DC1-4 a stale line and a new name together: exit 1, each named once with its kind.

Hand mutants of the prototype (FREEZE.md): the stale branch removed (killed by DC1-1, DC1-4), the new branch removed
(DC1-2, DC1-4), `exit 1` turned into `exit 0` (DC1-1, DC1-2, DC1-4). The gate's `replay` criterion runs the real
analyzer against main's baseline at `508f2a32`: exit 1, the six named as stale, none as new.

## Alternatives

- **Keep the one-way check, remove the six lines by hand.** Fixes the instance, not the cause; the next forecast
  removal is forgotten the same way. Rejected (golden rule: root cause).
- **Warn on stale lines without failing.** A warning in `ci` output is read by nobody; DC1's six lines are the proof.
  Rejected.
- **Move the comparison to Python.** The audit chose jq for this script (D4: « pas de Python dans les scripts, `jq`
  épinglé »); a two-way set difference is one jq expression. Rejected.
- **`deadcode -filter` or `-f` templates instead of a baseline.** `-filter` selects packages, not functions; a
  template formats the output and cannot compare it with a list. The analyzer has no allowlist mode, so the
  comparison stays ours. Rejected.
- **Fail on duplicate baseline lines too.** They do not change the set the rule compares; out of scope.
- **Same rule elsewhere.** Prior art in this repo already fails on stale entries: `scripts/code_mutants.py` (« stale »
  anchors), `scripts/claude_md_moves.py` (a stale row fails), `scripts/ci_image.py stale`. No other allowlist of
  analyzer results was found in `scripts/` (grep « baseline », 2026-12-22: the other hits are the immutable perf
  measurement archive `docs/perf/baseline/`, not an allowlist); DC1 brings deadcode in line.

## Analyzer pin

Unchanged: x/tools v0.54.0 (DEP5), checked before running the analyzer, never silently upgraded (DEP4's deliberate
pin, `docs/plans/2026-12-21-dep5-go-minor-patch.md` « deadcode baseline »). A future bump that changes the analyzer's
set now fails on both sides, which is what the pin is for.

## Sources

- `golang.org/x/tools/cmd/deadcode` documentation (`go doc golang.org/x/tools/cmd/deadcode`, v0.54.0;
  https://pkg.go.dev/golang.org/x/tools/cmd/deadcode): Rapid Type Analysis from the main functions, `-json` prints an
  array of Package objects (`Path`, `Funcs[].Name`), `-whylive` explains why a function is reachable, `-filter`
  restricts packages.
- Alan Donovan, « Finding unreachable functions with deadcode », The Go Blog, 2023-12-12,
  https://go.dev/blog/deadcode: the result depends on the analyzed entry points and moves with the program. Our
  inference: a fixed allowlist of its results is a snapshot that must be compared both ways, or it rots.
- jq 1.8 manual, array subtraction `a - b` (https://jqlang.org/manual/): removes every occurrence of b's elements from
  a, so both directions are one expression each.
