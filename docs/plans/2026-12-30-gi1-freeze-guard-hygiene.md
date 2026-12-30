# GI1 — freeze guard, rehearsal and hook hygiene

Tier: **light** (`docs/engineering-principles.md` § 0: small tooling, no shared state). Gate: `gates/GI1.toml`.
Measurements: `gates/GI1/PROBE.md` (2026-12-30, main 39b9c343). No product code, no protocol package, no hot path,
no interface.

**Requirement.** A freeze, a `done` and a candidate run fail early, on the first cheap check that can see the
failure; no hook reports a false alarm; the agents' hooks refuse `--no-verify`, forced pushes, a write of
`core.hooksPath` (`git config`, `-c`) and `--config-env=core.hooksPath`. That refusal is a tripwire on the command
text, not a proof that an agent cannot switch the git hooks off.

## Why (measured costs)

- SB2p lost two rehearsals on 2026-12-30: the guard ran after the criteria, and `yamlfmt -lint` ran nowhere
  before them. The finding line cut the first override id.
- TY1: five line-level override ids rewritten by hand after `/simplify` and the review fixes. GI1 does not remove that
  cost (GI1-6).
- QT1: override ids of two new scripts written twice.
- LOB2 M5: rule G-3 read a comment holding « go test » as a suite; the gate could not start.
- ORC4: the objective row added after the candidate push cost a second GitHub run.
- ORC4 spec review: a new staged gate is reported as « committed gate changed » at every command, and no hook
  refuses `--no-verify` or a forced push.

## The eight items as measured, and the decisions

| # | Measured on 39b9c343 | Decision |
|---|----------------------|----------|
| 1 | Reproduced: a staged new gate exits 2 | Now (GI1-1) |
| 2 | Reproduced: `commit --no-verify`, `push --force`, `push -f`, `+ref` pass every Claude hook | Now (GI1-2) |
| 3 | Half done: `done`'s preflight checks the row since 9a9f8549; `candidate.sh` does not | Now (GI1-3) |
| 4 | Reproduced, inside command text (a TOML comment is never seen); a comment can also exempt a suite | Now (GI1-4) |
| 5 | **Not reproduced as filed**: B + D and the real freeze commit give identical ids | Closed (below) |
| 6 | Reproduced for a line-level kind; whole-file kinds are re-identified today | Now (GI1-6): whole-file kinds only; a line-level finding stays with a human |
| 7 | 8 581 entries, TTL 7 days from `stored`, filled in a few large runs | Deferred: own block FC1 [FC1] |
| 8 | Reproduced: order, `[-300:]` cut, no `yamlfmt`; new dependencies are hand-written | Now (GI1-7..10) |

**Item 5.** An id is `sha256(finding + old + new)`. For a file the block creates, `old` is empty at B + D and at the
real freeze commit F (same delta D): measured, both ids equal. Against main (the base of `gate.py --base-guard`,
`done` and pregate) there is **no** finding, because the gate that names the file does not exist there. QT1's double
write is explained: its rehearsals (22:42 to 22:45) hold the ids `330eebff…` and `3fb00b3d…`, the checkpoint
`74ec003a` (22:46) hashes to exactly those, both files had changed by `a850eed7` (22:54), and the committed ids
`78fb5c46…` and `fa9b3aaf…` match `d0dbbe81` (hash replay of the blind review; presence of the four ids checked
again in `.git/inkwell-rehearse/QT1/` and `gates/guard-overrides.json`). The content changed after the freeze, not
the base. So neither filed candidate is applied: the gate does not need to « accept the rehearsal base », and nothing
needs two writes at once. `guard_reid.py --freeze` already takes the B + D commit the rehearsal prints.

**Item 7.** A change of the formal cache (stagger by key, or re-earn on the GitHub run) touches what a proof means
and `scripts/formal_cache.py` and `ci.yml`: not hook hygiene. Its own small block, **FC1**, filed in `PROGRESS.md` on
2026-12-30 [FC1].

## Rules

- **GI1-1** `gate-intact.sh` lists committed gates that no longer equal HEAD: modified, deleted or renamed. An added
  gate is silent (`git diff --name-only --no-renames --diff-filter=a HEAD`).
- **GI1-2** A new PreToolUse hook `.claude/hooks/git-guard.sh`, registered in `.claude/settings.json` and run by
  `codex-guard.sh`, reads the command as the shell's words: quotes removed (a quoted string is one word; `$'…'` and
  `$"…"` lose the `$` with them), the commands of a `$(…)` or backquote inside double quotes judged too, here-document
  bodies dropped, one level of `sh -c` / `eval` body read as a command (as `worktree-guard.sh`; the value of `-o`, `-O` or `+O` before
  `-c` is skipped), segments split at
  unquoted `;`, `&&`, `||`, `|`, `&`, newlines and, like `worktree-guard.sh`, `(`, `)` and backquote. In a segment that
  is a `git … commit`, a `git … push`, a `git … config` or a `scripts/qpush.sh`, the value of an option that takes one
  is skipped (`-m`, `-F`, `-C`, `-c`, `-t`, `--author`, push `-o`, their long forms `--message`, `--file`,
  `--reuse-message`, `--reedit-message`, `--template`, `--push-option`, the `=` forms, and a short bundle ending in one
  of those letters); every other word is judged. The skip applies to options after the verb: the values of git's global
  options (`-c`, `--config-env`) are judged. A bare `--` ends the options and is never read as an abbreviation: for a
  commit nothing after it is judged, for a push only a `+` refspec is. So `git push origin "+main"` and
  `git commit "--no-verify"` are refused, `git commit -m "--no-verify"` passes. Refused:
  - commit: `--no-verify` or any prefix of it (`--no-veri`), and `-n` in a short bundle before any letter that takes a
    value (`-n`, `-nm`, `-anm`; not `-uno`, not `-m n`);
  - push and `qpush.sh`: `--force`, `--force-with-lease[=…]`, `--force-if-includes`, `--mirror`, `--no-verify`, or any
    prefix of one (`--force-w`, `--mirr`, `--m`; a prefix git finds ambiguous is refused too, git would reject it
    anyway), `-f` in a short bundle, a refspec starting with `+` (`-n` on push is `--dry-run`, allowed);
  - a write of `core.hooksPath` (keys compared without case): `git -c core.hooksPath=…`,
    `--config-env core.hooksPath=…` or `--config-env=core.hooksPath=…`, `git config … core.hooksPath <value>`,
    `--unset`, `--add` and `--replace-all` of it; a read (`git config core.hooksPath`, `--get`) passes.
  The `--no-verify` bypass line of `pre-commit-simplify.sh` goes. The person's own terminal is not hooked: the
  documented emergency escape stays.
- **GI1-2b** `.githooks/pre-push` refuses the deletion of `refs/heads/main` **before** its « only remote refs deleted »
  exit (today line 24, which would accept it), and a non-fast-forward update of `refs/heads/main` after rule G-4's plan
  (its messages stay first). An all-zero remote sha is a creation, not a rewrite: left to G-4. A remote sha absent from
  the local object store (`merge-base` fails) is refused. A deletion of candidate branches still runs nothing
  (`pre_push_hook_test.test_deleting_refs_only_runs_nothing` stays green). It covers agents without hooks, not
  `push --no-verify`.
- **GI1-3** `candidate.sh` refuses, before any push, when a gate added between the merge-base with `origin/main`
  (else `main`) and the pushed commit has no mention of its block in that commit's `docs/objectif-en-cours.md`. The
  name given to `candidate.sh` is not used (ORC4b was block ORC4). « Mention » is one helper,
  `scripts/objective_row.py`: the block id not preceded or followed by a word character or `-`
  (`(?<![\w-])ID(?![\w-])`, as `gate.py:1226`), so `FM1b-…` rows do not count for `FM1b`.
- **GI1-3b** `done`'s preflight (and its step 8) uses the same helper, in place of today's substring test, and refuses
  a missing row before steps 3 to 7.
- **GI1-4** Rule G-3 reads command text only: a backslash-newline is joined first (unless a comment holds it); full-line
  and trailing `#` comments (outside quotes, or inside a `-c` or `eval` body) are dropped, and a quoted literal closed
  on its line is emptied to its two quotes (so `go -C "$d" test` is still a `go test`) unless `-c` or `eval` precedes
  it, or a `go test` inside it (`go -C d test` included) is followed by a word that holds `/` or `...` (an import path,
  `./a`, `../a`) or starts with `-`, `$` or `{`. Every pattern of the rule reads that text, so a comment can no longer
  exempt a suite. An unclosed quote keeps the text (the rule fires: fail closed). A quoted package argument (`go test
  "./..."`, `go test "$(scripts/gate_pkgs.py …)"`) is emptied, so that command is refused: fail closed, write it
  unquoted.
- **GI1-6** `guard_reid.py` copies an id (today's behaviour) only for the whole-file kinds, `gate dependency changed`
  and `gate machinery changed`, and adds one (GI1-7) only for `gate dependency changed`. Every line-level kind
  (`timeout increased`, `timeout removed`, `timeout expression removed or rewritten`, `added test skip`, `added build
  constraint to a test file`, thresholds, criteria) stays with a human, who reads the new content; no id is written.
  No object-database search: only 15 of 65 `timeout removed/rewritten` reasons quote the line a match would need, and
  the covered version would have to be found among 706 MB of blobs, so the mechanism costs more than it reaches. The
  root cause of the double writes is a content change after the freeze (item 6); GI1-8 makes the re-rehearsal it
  forces cheap.
- **GI1-7** `guard_reid.py <decision> --freeze C --new` adds an override for each `gate dependency changed` finding of
  a file that does not exist at C, reason `{file}: gate dependency changed: new file of the block, named by its frozen
  gate`. A file that exists at C is never covered by `--new`, and no other kind is: `gate machinery changed` (a new
  `scripts/gate*.py` or `scripts/perf/*`, named by no gate) stays with a human. Two passes: a first `--rehearse`
  fails on the guard and prints B + D; `--new --freeze <B + D>` adds the overrides; `gates/guard-overrides.json` is in
  D, so D changes and a second `--rehearse` follows, cheap because GI1-8 stops before any criterion.
- **GI1-8** `--rehearse` runs its logged checks (freeze delta, B + D guard, `yaml-lint` of GI1-10) before any
  criterion; if one fails it stops there, with those findings only, and G-5 still refuses the record. The « not
  rehearsed » and « required on the witness, not run » lines are suppressed only when a logged check failed.
- **GI1-9** A failed guard check prints each failing line whole, with its 64-character id.
- **GI1-10** `--rehearse` runs `yamlfmt -lint` on those of `.golangci.yml` and `.github/workflows` that exist, before
  any criterion; a failure, or a missing `yamlfmt`, is a finding. Its verdict is logged as `yaml-lint`, like
  `freeze-delta` and `gate-guard`, but stored apart from them (`record["yaml_lint"]`), so that G-5 recomputes it:
  `gate.sh` judges with the merge-base's runner, which must still accept the record. A record **without** that log is not a finding: a block
  frozen before GI1 (SB2b first) must not be refused by G-5 at gate start (`gate.py:678`). The two older checks stay
  mandatory. The path list is that of `mise.toml` task `lint:yaml`; a test compares them. It is inside the tool every
  freeze must run, so it cannot be skipped; « pregate first » as prose could.

## Rule to cases

The `tests` criterion checks names (the custom of tooling gates); a stub would pass it. The review of the diff checks
this table: each test holds the inputs and fails the wrong implementation.

| Named test (rule) | Inputs it must hold | Wrong implementation it must fail |
|---|---|---|
| `test_an_added_gate_is_silent` (1) | a new staged gate; a new staged gate beside an untouched committed one: exit 0 | today's `diff HEAD` without `--diff-filter=a` |
| `test_a_changed_removed_or_renamed_committed_gate_is_reported` (1) | edit, `git rm`, `git mv`: exit 2 and the **old** path | filter `M` only (misses removal); rename detection left on (reports the new name) |
| `test_commit_bypasses_are_refused` (2) | `--no-verify`, `"--no-verify"`, `--no-veri`, `-n`, `-nm x`, `-anm x`; `-c core.hooksPath=…`, `-c CORE.HOOKSPATH=…`, both `--config-env` forms; `git config [--global] core.hooksPath x`, `--unset`; `bash -c 'git commit --no-verify'`; `$'--no-verify'`, `$"--no-verify"`, `-m $'it\'s' --no-verify`; `bash -euo pipefail -c` | stripping quoted text; matching the whole word `--no-verify` only; `-c` form only |
| `test_forced_pushes_are_refused` (2) | `--force`, `"--force"`, `-f`, `-uf`, `--force-w`, `--force-with-lease=x`, `--force-i`, `--mirr`, `--no-veri`; `"+main"`, `"+$sha:refs/heads/main"`; `scripts/qpush.sh -f`; `x=$(git push -f)`; `$'-f'`, `$"-f"`, `$'+main'`; `bash -o pipefail -c`, `bash -euo pipefail -c`, `bash -oeu pipefail -c`, `-O`/`+O extglob -c`; `x="$(git push -f 2>&1)"`, `echo "$(git push -f)"`, the backquote form | stripping quoted text (`"+main"` passes); exact option names only |
| `test_ordinary_commands_and_quoted_text_pass` (2) | `git commit -m "--no-verify"`, `-m n`, `-am "--force"`, `-uno`; `git push -n`, `--follow-tags`; `echo "git push --force"`; a here-document naming them; `git push o b; rm -f x`; `git config --get core.hooksPath`; `git commit -m x -- a.txt`, `git push origin -- main` | a regex over the whole command; judging option values; no segment split |
| `test_claude_and_codex_run_the_guard` (2) | `.claude/settings.json` registers it for Bash; `codex-guard.sh` runs it and refuses `git push -f` | hook written but not registered |
| `test_main_is_never_rewritten_or_deleted` (2b) | the real hook on a fixture: deletion of `main` alone and beside a candidate deletion, non-fast-forward, unknown remote sha: refused; fast-forward and creation of `main` (all-zero remote sha) pass the check; deletion of candidates runs nothing | check placed after the « only deletions » exit; unknown sha accepted |
| `test_a_block_without_its_objective_row_is_refused_before_the_push` (3) | gate `FM1b` added, document holding only `FM1b-2a` rows: refused, fake push never called; row added: pushed; a candidate name other than the block | substring or `\b` test; check after the push; using the candidate name |
| `test_the_objective_row_is_checked_before_the_long_steps` (3b) | `preflight("FM1b")` with only `FM1b-…` rows exits; with the row it passes | today's substring test |
| `test_rule_g3_reads_command_text_only` (4) | accepted: the TOML comment, `# go test …` + `true`, `sys.exit(f"go test exited {rc}")`, `echo "run go test by hand"`; refused: `cd x && go test ./cmd/y`, `bash -c '…'`, `go test ./cmd/y # not ./...`, `subprocess.run("go test ./cmd/y", shell=True)`, `ssh h 'go test ./a'`, `echo 'go test ./a' \| sh`, `go test "./..."`, `subprocess.run(f"go test {pkgs}", shell=True)`, `go -C "$d" test ./a`, `go -C 'protocol' test ./a`, `bash -c 'go test ./x # ./...'` (also unclosed on its line), `eval 'go test ./x # -run X'`, `bash -c \` continued on the next line (by `'go test cmd'`, by `'go test ./cmd/y # not ./...'`), `go \` continued by `test ./a`, a comment ending in `\` before `go test ./a` (also inside a `-c` or `eval` body opened on that line), `ssh h 'go test github.com/x/y'` (and `inkwell/internal/x`, `../a`, `a...`, `-count=1 a`, `$PKG`, `{pkgs}`, `\"$PKG\"`), `su --command 'go test ./a'` | not joining continued lines, or joining a comment's; keeping a literal only before `-`, `./`, `../`, `$`, `{`; dropping every quoted literal unless `-c`/`eval`; keeping every literal; comments left in |
| `test_a_raised_timeout_is_left_to_a_human` (6) | an override of the decision covers `timeoutFor(5 * 2)`, the file then holds `timeoutFor(5 * 100000)`; `timeout increased`; a `timeout removed` whose reason quotes the line: left to a human, no id written, the old override kept | copying any line-level kind; matching the finding text |
| `test_a_second_skip_is_left_to_a_human` (6) | one `it.skip` covered, then three; an `added build constraint` finding beside a covered one: left to a human, no id written | keying on (file, kind) without the whole-file list |
| `test_new_covers_the_files_the_block_creates_and_nothing_else` (7) | a new script named by the gate: added; an existing one, a new `scripts/gate_new.py` machinery finding, a timeout finding: not added | covering every uncovered finding; covering machinery |
| `test_a_failed_guard_stops_before_the_criteria` (8) | guard failure, then delta failure: the criterion's sentinel file is never written, no « not rehearsed » line, `freeze_problem` still refuses; a passing guard: the criterion runs and its missing result is still a finding | running the criteria first; suppressing « not rehearsed » always |
| `test_guard_findings_are_printed_whole` (9) | three failing lines of long paths: every 64-character id and line printed | the `[-300:]` tail |
| `test_a_yaml_lint_failure_stops_before_the_criteria` (10) | a badly formatted workflow and a missing `yamlfmt`: finding, no criterion run; no YAML file: passes; a record without the `yaml-lint` log: G-5 accepts it; the path list equals `lint:yaml`'s | verdict not logged; log mandatory for old records; a second path list |

## Research

- `git help githooks` (git 2.98.0, local): `--no-verify` skips `pre-commit`, `pre-merge-commit`, `commit-msg` and
  `pre-push`; `prepare-commit-msg` « is not suppressed by the --no-verify option ». Measured: it and `post-commit`
  run. <https://git-scm.com/docs/githooks>
- A `prepare-commit-msg` check of the `/simplify` marker was considered and set aside: the same page says it also
  runs for merges, squashes and amends, and « should not be used as a replacement for the pre-commit hook »; where
  `pre-commit` does not run, no marker is expected. It would also remove the person's emergency escape.
- `git help push`: `--force`, `--force-with-lease`, `--mirror` and a `+` refspec each allow a non-fast-forward.
  <https://git-scm.com/docs/git-push>
- Claude Code permissions documentation: « Bash permission patterns that try to constrain command arguments are
  fragile »; it advises a PreToolUse hook, which reads the whole command. So a hook, not a `deny` rule.
  <https://code.claude.com/docs/en/permissions>
- Server side (GitHub branch protection « block force pushes » on main) is the only unbypassable guard. It is a
  repository setting, outside this block; proposed to the integrator.

## Scope

In: the rules above, their tests, `mise.toml` `test:py`, the hook list of `CLAUDE.md`, the header of
`pre-commit-simplify.sh`, `docs/executors.md` if it names the hooks a worker gets, one fixture line of
`scripts/ci_image_test.py` (its copy of `candidate.sh` needs `objective_row.py` beside it), and three existing tests
that change with the rules (all three make a check stricter):

- `scripts/commit_target_test.py` `test_no_verify_and_non_commit_pass` asserts that `pre-commit-simplify.sh` lets
  `commit --no-verify` through (line 118). GI1-2 removes that bypass, so the test now pins the refusal.
- `scripts/gate_pkgs_rule_test.py` and `gates/legacy-no-gate-pkgs.txt`: under GI1-4, 13 listed lots have no flagged
  criterion left, and the closed-list test requires each listed lot to have one. NI2a, NI2b, NI2br, PQ1d1, PQ1d2a,
  PQ1d2b1, PQ1d2c4a, PQ1d2c4c, PQ1d2c4d, PQ1d2c5, PQ1d2c6, PQ1f1 and PQ1f1b leave the list and `LEGACY` (42 to 29).
- In the same file, `test_listed_gate_runs_with_hand_named_packages` writes its `go test` in a comment: under GI1-4
  it would pass without the listing. Its new form proves GI1-4 on one listed and unlisted gate: a real hand-named
  `go test` in a command (run through the fixture's `heavy.sh`) is still refused when unlisted and runs when listed;
  the same words in a comment are accepted without the listing.

Out: item 7 (FC1); item 5 (no defect); `lint:clock` inside `--rehearse` (same class of loss as GI1-10, not asked
here); server-side protection; hooks for opencode and Grok.

## Gate

| Criterion | Expect | Cap (s) | Measured on the base (three runs) |
|-----------|--------|---------|-----------------------------------|
| plan | pass | 20 | see `gates/GI1/PROBE.md` |
| tests | red (`absent`) | 120 | idem |
| self-test | pass | 60 + 60 | idem |
| clock-lint | pass | 60 | idem |
| inventory | after-candidate | 60 | idem |
| github | after-candidate | 180 | not measurable before a candidate |
| simplify-report | after-candidate | 20 | idem |

Sum 580 s <= 600 s (`max_minutes` 10).

## FR1 order and the step-2 files

The prototype is written before the freeze; the red criterion `tests` must be green on the witness.

| Named tests | Files of step 2 |
|-------------|-----------------|
| `intact_hook_test` | `.claude/hooks/gate-intact.sh`, `scripts/intact_hook_test.py` (new) |
| `git_guard_test` | `.claude/hooks/git-guard.sh` (new), `.claude/settings.json`, `.codex/hooks/codex-guard.sh`, |
| | `.claude/hooks/pre-commit-simplify.sh`, `.githooks/pre-push`, `scripts/git_guard_test.py` (new), |
| | `scripts/commit_target_test.py` |
| `candidate_test`, `block_done_test` | `scripts/objective_row.py` (new), `scripts/candidate.sh`, `scripts/block_done.py`, |
| | both test files (`block_done_test`: in the existing `PreflightTest`), `scripts/ci_image_test.py` |
| `gate_pkgs_rule_test` | `scripts/gate.py`, `scripts/gate_pkgs_rule_test.py`, `gates/legacy-no-gate-pkgs.txt` |
| `guard_reid_test` | `scripts/guard_reid.py`, `scripts/guard_reid_test.py` |
| `gate_rehearse_test` | `scripts/gate.py`, `scripts/gate_rehearse_test.py` |
| wiring | `mise.toml` (`test:py`) |

The two new test files declare no `timeout=` (TB1c1): their subprocesses are bounded by the `heavy.sh` cap.

Freeze set: this plan, `gates/GI1.toml`, `gates/GI1/{PROBE,FREEZE,REVIEW,REHEARSAL}.md`, the GI1 row of
`docs/objectif-en-cours.md`, `PROGRESS.md`, and `gates/guard-overrides.json`.

## Guard

Expected findings against the freeze commit, to be listed by the guard itself on the prototype, never guessed:
`scripts/gate.py` and `scripts/gate_*_test.py` (machinery and dependency), `mise.toml` task `test:py` (dependency and
rewritten timeout line), and any of the other changed scripts an existing gate names. Among them the three existing
tests of « Scope », in two files, each file with an override and its reason: `scripts/commit_target_test.py`
(dependency; the test pins the refusal, stricter) and `scripts/gate_pkgs_rule_test.py` (dependency and machinery; the
closed list shrinks, and `test_listed_gate_runs_with_hand_named_packages` now runs a real hand-named `go test`,
stricter). Both, `scripts/block_done.py` and `scripts/candidate_test.py` were reported by the guard on a throwaway copy
with a line appended to each; `gates/legacy-no-gate-pkgs.txt` was not. GI1's own `--new` covers the new files.

The guard run on the step-2 tree against its base also reports `scripts/ci_image_test.py: gate dependency changed`
(override; reason: one fixture line, no assertion changed) and, line-level, `timeout expression removed or rewritten`
on `scripts/gate_pkgs_rule_test.py` (the fixture command of the listed-gate test).

## Not confirmed

- The green time of `tests` on the witness: no prototype of the whole block yet. Scale measured: two existing
  rehearsal tests 0.7 s, `candidate_test` 0.6 s.
- That `yamlfmt` is on `PATH` wherever `gate_rehearse_test` runs (it is a `mise` tool; the fixtures without YAML
  files skip the check).
- GI1-2b was replayed as a prototype: `pre_push_hook_test`, `candidate_push_test` and `prepush_plan_test` stay green
  (4, 17 and 7 tests); none of them was checked to feed the hook a non-fast-forward `main` update that G-4 accepts.
- GI1-6 leaves every stale line-level override to a human, so TY1's hand rewrites stay a cost.
- Limit, unchanged by GI1: `guard_reid.py` keys on (file, kind), so a `mise.toml` reason for one task's `gate
  dependency changed` is copied to another task's finding; tolerable because the reason names the file and the finding,
  and the human re-reads it at the freeze.
- GI1-2 is a textual tripwire: an alias, a variable or a script that calls git, an environment variable
  (`GIT_CONFIG_*`) or an edit of `.git/config` is not seen.
- Also past the tripwire's edge, none a common mistake: `git config --remove-section core` and `git config -e`;
  `git -c remote.origin.mirror=true push`; `git -c include.path=…`; `git send-pack --force`; `git push --delete`, a
  `:ref` refspec and `--prune` (the deletion of `main` is refused by GI1-2b); brace expansion (`git push {-f,o}`); code
  in quotes run by `ssh`, `su -c` or `python3 -c`; a second level of `sh -c`; a long shell option with a
  separate value before `-c` (`bash --rcfile f -c`); `bash <<E`; a `<<` in arithmetic followed by a newline
  (`x=$((1<<2))`, then `git push -f` on the next line, read as a here-document).
- GI1-4 reads lines, not the shell: a quoted `go test` whose next word is a bare name (no `/`, `...`, `-`, `$` or `{`,
  such as `ssh h 'go test std'`), or that has no next word (`ssh h 'cd p; go test'`), is read as prose and not
  flagged. A backslash that ends a line inside single quotes is joined like any other (`echo 'x\`, then
  `go test ./a'`, reads `xgo test ./a`).
