# GE1 — /simplify review of the implementation

Reviewer: Claude Opus 5.5 (Orca worker, effort medium), 2026-12-21

Scope: `git diff HEAD` in (scratch) (heavy.sh GE1 block, heavy-guard.sh, refbuild.py
git_env, pkg/selftest.sh, gotest-caged.sh retired, goroutine-leak-check skill, CLAUDE.md, docs/pitfalls.md, mise.toml
test:py). Lenses: reuse, simplification, efficiency, altitude. Frozen gate gates/GE1.toml untouched; no anchored line
changed (heavy.sh GE1 block, the guard's `opts=`/`prefix=`/BASH_REMATCH lines, refbuild's `base = dict(git_env() …)`).

## Applied

1. **heavy-guard.sh: split the command without a fork (efficiency).** The prototype split the stripped command into
   segments with `done < <(sed -E 's/\$\(|[;&|()`]/\n/g' <<<"$bare")`: one more process substitution and `sed` on
   every Bash call of every agent. Replaced by two parameter expansions (`${bare//\$\(/$'\n'}`, then
   `${segs//[;&|()\`]/$'\n'}`) feeding `done <<<"$segs"`; same segments (checked on `;&|()`, backticks and `$(`).
   Latency, 300 runs after 20 warm-ups, median (p90), ordinary call `git status --porcelain && ls -la scripts | head`:
   HEAD 5.43–5.67 ms (5.8–6.6), prototype 7.38–10.25 ms (7.8–12.9), final 6.31–6.63 ms (6.6–9.4); runner call
   (`cd scripts/perf && ../heavy.sh timeout 300 python3 -m unittest refbuild_test`): HEAD 5.6 ms, prototype 7.5 ms,
   final 6.3 ms. The prototype cost ≈ +2 ms per Bash call; the final ≈ +0.8 ms (the per-segment loop itself).
   First version quoted `'$('`, which shellcheck flags (SC2016, `lint:sh` exit 1); written `\$\(` instead.
2. **refbuild.py: ask git for its local variables once per process (efficiency).** `git_env()` ran
   `git rev-parse --local-env-vars` on every call, i.e. one extra git process for every git call of the module and of
   refbuild_test.py. The list is a property of the installed git: moved into `git_local_vars()`, `@functools.cache`,
   returning a frozenset; `git_env()` still filters the live `os.environ` each call (tests that patch the environment
   keep working). Defined after `git_env()`, so the structure criterion's regex (`def git_env()` … `"rev-parse",
   "--local-env-vars"`) still matches, and mutant F (a redefinition of `git_env` appended) still bypasses it.

## Set aside

- **A cheap keyword pre-filter in heavy-guard.sh before splitting** (the old single `[[ $bare =~ $runner ]]` exit):
  a second list of runner names to keep in step with `runner`; with the fork gone the remaining cost is ≈ 0.8 ms.
- **Folding the quote-stripping `sed` into the here-document `awk`** (one fork less): pre-existing, outside GE1.
- **heavy.sh: `unset $(git rev-parse --local-env-vars)` instead of the `compgen -e` loop**: the gate wants deny by
  default (mutant B), a superset of git's list; the loop is a builtin, no fork. Kept.
- **heavy.sh: a shared helper for git_env between refbuild.py and pkg/selftest.sh**: different languages, one line
  each, the githooks(5) idiom; a shared helper would add a dependency for no gain.
- **Retiring memcap.sh too**: still used as `go test -exec` (per-test address-space cap) under heavy.sh; the guard
  now refuses it only as an outer wrapper. Not GE1's scope.
- **Docs (CLAUDE.md, pitfalls, skill)**: one home each, no duplicate rule; the skill's
  `INKWELL_HEAVY_MEM=2G GOMEMLIMIT=1800MiB` reproduces gotest-caged.sh's cap with the variable heavy.sh reads
  (scripts/heavy.sh:157). Nothing to change.

## Verified

Every criterion of gates/GE1.toml but `github` and `simplify-report`, run verbatim from the worktree root (commands read
from the TOML, `bash -c`), logs (scratch) and ge1-simplify-rerun.log:

First run (prototype + applied 1–2, guard split first written `'$('`):
- py: exit 0 (741 s, mostly waiting for a heavy.sh slot; 5 + 19 tests OK)
- mutants: exit 0 (20 s; A–L all killed by the expected test and subtest)
- suite (`mise run test:py`): exit 0 (85 s)
- structure: exit 0
- inventory: exit 0 (4 s)
- `mise run lint:sh`: exit 1, SC2016 on the new guard line 23 (mine) → fixed to `\$\(`; rerun exit 0
- `mise run lint:claude-md`: exit 0

Rerun on the final tree (the guard-dependent criteria):
- py: exit 0 (62 s; 5 + 19 tests OK)
- mutants: exit 0 (161 s; A–L all killed)
- structure: exit 0
- `mise run lint:sh`: exit 0

suite and inventory were not rerun after the one-line SC2016 fix: it changes only how `$(` is written in a bash
pattern (same segments, checked by hand on `x $(go test) a;b\`c\``), and GE1-5 plus mutants I–L, which exercise the
guard, passed on the final tree. Not run (task scope): github, simplify-report.

## Rebase on main 155e8075 (CV1, ORC2)

Conflicts in mise.toml (test:py line: ORC2 added worktree_guard_test.py, GE1 heavy_git_env_test.py; both kept),
docs/objectif-en-cours.md and gates/guard-overrides.json (both sides kept; the two mise.toml override ids follow the
merged line). No other file changed in the rebase.
