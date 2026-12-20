# CYC1b simplify

Reviewer: Claude Opus (integrating session), with four parallel cleanup reviewers (reuse, simplification and
efficiency on Sonnet; altitude on Opus), on the whole block diff (runner, hook, gate.py, tests, docs).

## Applied

- `tree_problems` compares two commits through `changed()`, so one helper reads `git diff -z --no-renames`, and
  non-UTF-8 paths decode the same way in both modes (reuse, altitude, simplification).
- `exempt_for(path, lots)` is the one place that says « exempt for any lot of the push, the lot-free paths
  included ». The comparison and the push both use it, so the `""` pseudo-lot is written once and documented.
- `ZERO` and `is_null` replace two `re.fullmatch(r"0+", …)`.
- `range_lots` replaces a dense comprehension: one `git cat-file` per distinct lot, not one per changed gate file.
- `job_keys` is read only when the push changes ci.yml, which saves two `git show` calls per push to main.
- `if not lots` replaces `if not tried`. They are equivalent, since a failed `check` always reports a problem.
- Tests:
  - `candidate_run_test.write_run` is the one run fixture of both suites;
  - `candidate_push_test` imports the module, not its names. Before, the imported `CandidateRun` class would run a
    second time under the new file.

## Set aside

- Skip python in the hook for pushes not to main (efficiency): about 0.1 s per push before a 30 min CI. Keeping the
  whole rule in one Python checker is simpler to test (PP-5 covers the non-main case).
- Cache `gh api` per run (efficiency): it only helps a refused push that names the same run from several lots, which
  is rare.
- Pass the comparison as a callable to `run_problems` (altitude): two optional arguments threaded through three
  functions are still clear, and the frozen gate wants one shared `run_problems`.
- `exempt(path, *lots)` in gate.py (altitude): it would change a signature that CYC1r's frozen structure check
  matches literally (`^def exempt\(path, lot\):`). `exempt_for` keeps the one definition in gate.py.
- An empty-tree constant instead of `git hash-object -t tree /dev/null`: the constant is SHA-1-only. The call runs
  only for a brand-new `main`.
- A test that fails when anything reads a BOOKKEEPING path (altitude): today's readers are a code comment and the
  commands of old gates, so a grep-based test would need an allow-list of its own. The grep is recorded in gate.py
  and in the plan.
- Comparing ci.yml job names with the run's job list instead of job keys (altitude): job names expand matrix entries
  (`build (ubuntu-24.04)`), so they cannot be mapped back to keys without a YAML parser. The plan fixes the key rule.
- Share pre-push stdin parsing with `scripts/netsim/affected.py` (reuse): it cannot be imported under `python3 -I`
  without a path edit, and its rename semantics differ. Only the `ZERO` idiom was aligned.

- Pass the hook's remote name (`$1`) through instead of `origin` (code review nit): the project has one remote,
  `origin`, which `scripts/candidate.sh` and `scripts/qpush.sh` also assume.

## Verified

- Suites: candidate_push_test (PP-1 … PP-12), candidate_run_test, gate_candidate_rule_test and pre_push_hook_test,
  35 tests OK after the changes.
- Manual mutants on the push path: 11 of 11 killed (the eleventh, after the code review: the old `^\S` end of the
  `jobs:` block). Each one either flips the ref filter, drops the lot's toml
  condition, narrows the exemption to one lot, inverts the job-key difference, ignores a missing remote, always
  accepts, drops the merge-base, checks deletions, drops the lot-free paths, or skips the job check.
- The hook test's `python3` now links to the running interpreter (`sys.executable`). `which python3` can be mise's
  shim, which fails without mise. Before this block, that failure was hidden by the netsim selector's « fail towards
  running ».
