# GG1b — a script reference ends with its extension (light tier, tooling)

**Name.** The block was filed as « GG1 » by NC2's drafts (`gates/NC2.toml` comments, NC2 plan, NC2 worktree's
PROGRESS.md), but GG1 is a finished block (2026-12-03, `gates/GG1.toml` frozen, `gates/GG1.json` green). This one is
its gate-guard follow-up, **GG1b**; the NC2 comments that say « GG1 » point here. → GG1b

**Defect.** `scripts/gate-guard.py:68`
`SCRIPT_REF = (?<![\w/])(?:\.{1,2}/)*(scripts/[\w./-]+\.(?:sh|py|cjs|mjs|js))` has a start boundary and none at the
end. In `scripts/netsim/testdata/x.json` it matches `scripts/netsim/testdata/x.js`: the guard then takes a data file
for a script. Through `unresolved` (line 366) a gate criterion that names a `.json` under `scripts/` is reported as
naming a missing script (`script scripts/…/x.js`), and the self-test, which asserts no unresolved reference over all
committed gates, fails; NC2's drafts had to avoid writing such a path. Same for `x.js.map`, `x.sh-old`, `x.py.orig`,
`x.pyc`, `x.py/`. Through `dependencies` (line 167) a mention in a gate command adds the truncated, non-existent path
to the dependency set (no effect beyond `unresolved`, since a missing file has no text to follow).

**Cause.** The pattern stops at the extension without asserting that the path stops there.

**Fix (rule GG1b-1).** Append the negative lookahead `(?!\.?[\w/-])` to `SCRIPT_REF`: the extension is followed
neither by a path character (`\w`, `/`, `-`) nor by a dot that starts a further extension or name part. A single
trailing dot (end of a sentence, `scripts/x.py.`) still ends the path, as do `"`, `'`, `)`, `:`, `;`, `,`, space and end
of text. Lookahead, not `\b`: `\b` accepts `x.js.map` and `x.sh-old` (a word boundary sits before `.` and `-`).
Source: Python `re`, « (?!...) negative lookahead assertion » (https://docs.python.org/3/library/re.html).

**Other users of the pattern** (lines 167, 324, 337, 366) all take the script path from it; the one fix covers them.
`quoted_literal_only` (324) also checks the character after the match: with the boundary, a quoted `"scripts/x.json"`
no longer yields a `scripts/x.js` mention at all, which is the intended reading.

**Similar regexes checked (not the same defect, listed, not changed).**
- `scripts/gate-guard.py:343` `gates/\S+\.toml\b` (supersedes line): `\b` boundary, accepts `gates/X.toml.bak`; it reads
  only a gate's first comment line, written by hand; no case seen.
- `scripts/gate.py:410` `DERIVED_PACKAGES` `\bgate_pkgs\.py\b`: same `\b` form; a false positive needs a command naming
  `gate_pkgs.py.<x>`; none exists.
- `scripts/gate-guard.py:70` and `scripts/inventory.py:69` `TEST_FILE` end with `$`; `scripts/candidate_run.py:179`
  `GATE_PATH` is used with `fullmatch`: bounded.
Both `\b` cases go to COH1a (consistency residue) if a case ever appears; no block is opened for them now.

**Today's effect.** On `main` (c53d3cd4), over the committed `gates/*.toml`, the per-gate reference sets (631 distinct
(gate, script) pairs with this block's gate; 629 before it), each gate's dependency closure, the 162-file union closure
and every script text under `scripts/` contain no match the boundary would change (measured 2026-12-21 with both
patterns): the fix is preventive and changes no current result. Unit: a distinct (gate file, script path) pair; the
1 977 of the first draft counted every occurrence per criterion, repeats included.

**Self-test.** Two named cases, each a function of the guard that `self_test()` calls:
`gg1b_boundary_test()` (data paths `x.json`, `x.js.map`, `x.sh-old`, `x.py.orig`, `x.pyc`, `x.py/` yield no reference;
`x.py.`, `"x.py"`, `'x.py'`, `x.py:12`, `(x.sh)`, `x.sh>log`, a backtick-ended `x.sh` yield exactly the script) and
`gg1b_unresolved_test()` (a gate command naming a missing `scripts/netsim/testdata/x.json` is not « script
scripts/netsim/testdata/x.js »). Each asserts with its name as a double-quoted string in the message (`"GG1b boundary"`,
`"GG1b unresolved"`), so `cases` finds it in the function's body and the error names it. Paths are built at run time
(`"scripts" + "/"`): written whole they would be references the self-test resolves. Each case fails on its own before
the fix: run alone with c53d3cd4's pattern patched in, each raises an AssertionError naming itself (checked on a scratch
tree carrying the fix and draft cases).

**Override.** The diff changes `scripts/gate-guard.py`: the merge-base guard reports « gate machinery changed »; it takes
one justified override in `gates/guard-overrides.json` (this plan).

**Proof (gate `gates/GG1b.toml`).** `cases` (the two case functions exist, assert with their names, and `self_test()` calls
them), `discriminates` (each case run alone passes with this tree's SCRIPT_REF and fails, naming itself, with
c53d3cd4's: each asserts something),
`self-test`, `boundary` (data paths give no reference; a reference followed by `.`, quotes, `:`, `)`, `;`, `,`, `>`, `|`,
`&&`, single quotes, a backtick, a newline or nothing gives exactly the script, so a whitelist lookahead would fail; `unresolved` on a
`.json` path), `same-refs` (c53d3cd4's guard and this tree's give, gate by gate, the same reference set and dependency
closure, and the same union closure, designed absences and unresolved list), `inventory`, `github` (rule G-4),
`simplify-report`.
