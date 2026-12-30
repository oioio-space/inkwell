Reviewer: Claude Opus 5.6, medium, 2026-12-30

# GI1: /simplify, and the last fix of the code re-review

Scope: the uncommitted diff against main 39b9c343 and the untracked files. Four angles: reuse, simplification,
efficiency, altitude. One reader took all four, without sub-agents. The gate `gates/GI1.toml` needs no change.

## Re-review fix (S1)

`scripts/gate.py`, `command_text`: a line is not joined to the next when a comment holds its backslash, and a comment
inside a quote opened on the same line now counts. `bash -c 'cd x # note \` followed by `go test ./a` is flagged
again, as on HEAD. Two rows (`bash -c`, `eval`) in `test_rule_g3_reads_command_text_only`, red before the fix.

The three N:

- N1, applied for the bundle: `bash -oeu pipefail -c` is read (each `o` or `O` of a bundle takes one word); one row in
  `test_forced_pushes_are_refused`, red before. Declined for `bash --rcfile f -c`: it needs a list of long options for
  a spelling nobody types by mistake; added to the plan's limits.
- N2, no code: the plan's limit now also names `go test` with no next word.
- N3, declined: inside `bash -c '…'` the inner shell does join the lines, so not joining in single quotes would miss
  `bash -c 'go \` + `test ./a'`. Added to the plan's limits.

## Findings

1. `scripts/gate.py`, `command_text`, simplification: whether a token is a comment, a closed or an open literal was
   derived again from its characters in four places. One of them was wrong: an open literal ending in an escaped quote
   (`echo "go test std \"`) was taken for closed and emptied, against the rule « an unclosed quote keeps the text ».
2. `scripts/gate.py`, simplification: the three logged checks were listed three times.
3. `scripts/guard_reid.py`, simplification: `cover_new` repeated the loop of `cover`, then `main` parsed the printed
   lines of both to remove from « uncovered » what `cover_new` had just covered.
4. `scripts/guard_reid.py`, altitude: the final report kept the last 2000 characters of the guard's lines, the same cut
   identifiers that GI1-9 removes from the rehearsal.
5. `scripts/block_done.py`, reuse: the objective-row test and its message were written twice.
6. `scripts/objective_row.py`, simplification: the gate files were filtered in Python after a wider `git diff`.
7. `.claude/hooks/git-guard.sh`, efficiency: Python started on every Bash call, to find most often that the command
   does not name git.
8. `.claude/hooks/git-guard.sh`, simplification: the body of `sh -c` was read in three nested levels of `judge`; the
   action of `git config` was filtered by a list whose « list » entry is never used; one set was a tuple converted at
   its use.
9. `scripts/candidate_test.py`, reuse: the fixture's git command with its identity was built twice.
10. `git-guard.sh` and `worktree-guard.sh`, reuse: two readings of a shell command.
11. `scripts/objective_row.py` and `scripts/gate.py` (the review's mention of a criterion), reuse: the same
    « stands alone » pattern.
12. New test files, reuse: each builds its own small repository and hook payload.
13. `.githooks/pre-push`, simplification: four readings of the same ref lines.
14. `scripts/gate.py`, altitude: the `yaml-lint` result is stored apart from `results`.
15. `scripts/commit_target_test.py`, simplification: `test_no_verify_and_non_commit_pass` now asserts that
    `--no-verify` does not pass.
16. `.claude/hooks/git-guard.sh`, altitude: 200 lines of Python inside a shell file.

## Applied

- 1: `SHELL_TOKEN` names its groups; `shell_tokens` gives each token's kind and `uncommented` drops comments. The
  escaped-quote case is one more refused row, red before; it is stricter only.
- 2: `LOGGED_CHECKS`.
- 3: `cover(…, new=None)`, one loop; `cover_new` and the parsing are gone. A new file that already has a human's
  reason under the same decision keeps that reason, as before.
- 4: the lines are printed whole.
- 5: `require_objective_row(block, where)`. The preflight's message loses « (step 8 would fail) ».
- 6: `:(glob)gates/*.toml`.
- 7: a test in bash on the raw payload, before Python: 2.3 ms instead of about 38 ms per call that names neither git
  nor qpush. It lets through nothing that the former test in Python did not.
- 8: `shell_body`; the filter and the conversion are gone.
- 9: `Candidate.git`.

## Set aside

- 10: a declared reason for two, now in the header of `git-guard.sh`. `worktree-guard.sh` drops quoted text, where
  this rule must judge it (`git push origin "+main"`, `git commit "--no-verify"`). Moving it to the word scanner would
  change what ORC2's tests and plan pin, outside this block. If a third hook needs words, the scanner should become a
  shared file, and both hooks move to it.
- 11: `gate.sh` copies the merge-base's `gate.py` with `perf/archive.py` only; `gate.py` cannot import a new module.
- 12: `scripts/` has no shared test module, and the fixtures differ (a stub plan and a bare PATH, one committed gate, a
  fake guard). A common one would touch frozen test files for about five lines each.
- 13: each reading has its place in the order that the plan sets (deletion of main, deletions only, G-4, rewrite).
- 14: decided by the plan (GI1-10): the merge-base's runner must still accept the record.
- 15: the plan cites that name; the test's docstring says what it proves.
- 16: a second file would have to be found from the hook in every worktree and by Codex; the hook stays one file.

## Verified

On the final code, 2026-12-30, this machine:

| Command | Exit | Seconds |
|---|---|---|
| gate criterion `tests`, as written, three times | 0, 0, 0 | 4.2, 4.1, 4.1 |
| gate criterion `self-test`, as written | 0 | 7.1 |
| gate criterion `clock-lint`, as written | 0 | 6.8 |
| gate criterion `plan`, as written | 0 | 0.0 |
| gate criterion `inventory`, as written | 0 | 8.0 |
| `test:py`, perf suite as written: 126 tests | 0 | 4.5 |
| `test:py`, the 887 other tests, in four parts through `heavy.sh`, two capped slots | 0 | 106.5 |
| `yamlfmt -lint .golangci.yml .github/workflows` | 0 | 0.0 |
| `shellcheck -x -P SCRIPTDIR` on the six touched shell files | 0 | |

`mise run test:py` was not run as one command: its test modules, read from `mise.toml`, were run in parallel parts, and
its last two entries are the `self-test` criterion. Without `-P SCRIPTDIR`, `shellcheck -x` exits 1 on one information
note (SC1091, the `source` of `pre-commit-simplify.sh`, a line this block does not change).

Census of the 282 committed gates, HEAD's `gate.py` against this one: 26 criteria no longer flagged, 0 newly flagged,
the legacy list exact both ways, rule G-5 identical on 26 records.

The re-review's hook replay: its 11 rows of round 1 are refused, its 16 ordinary commands pass, and of its 10 variants
only `bash --rcfile f -c` still passes. Its mutant that edits the former `-o` line no longer applies to this code, so
its mutants after that one were not replayed.

Not run, as instructed: lint, pregate, done, gate, rehearse.

## After the merge of main 5cbdffbd (SB2b), 2026-12-30 15:20

The worktree moved from main 39b9c343 to 5cbdffbd before the freeze. Files touched by that merge and by the
conflict resolution (`mise.toml` test:py list, `PROGRESS.md`, `docs/objectif-en-cours.md`, `CLAUDE.md`, the SB2b
documents and gate) carry a newer mtime than this report, but the GI1 diff itself is unchanged: the review above
still covers every GI1 line (`git diff 5cbdffbd` holds the same hunks as the reviewed `git diff 39b9c343` minus
SB2b's own lines). No new finding; nothing applied.

## Wait-file test fix after candidate gi1-1 (run 52771898102), 2026-12-30 16:55

`test:py` failed on `heavy_cap_test.test_wait_file_closes_every_wait`: one of two jobs wrote no `queued` line. Root
cause (Sonnet diagnosis, replayed by a blind Opus review): `hold_slot(…, "--exclusive")` returned once `slot-0.lock`
was held while the exclusive holder takes the slots one by one (`heavy.sh:233-239`), so the first job could take the
still-free `slot-1` at its first poll and never queue. Forced window (a scratch heavy.sh sleeping after each slot
taken): old test red 20/20 and 3/3 with the CI signature, new test red 0/20; natural runs 0/30 idle, 0/20 under load.
Change (`scripts/heavy_cap_test.py` only): the probe is on the last slot the holder takes; step two holds on a FIFO
(`testwait.open_fifo`) until both `queued` lines exist instead of a one-second clock hold; `await_queued` replaces the
inline poll and fails explicitly. Step three keeps its frozen TB2b form (`hold_slot(10, "--exclusive")`, required by
`gates/TB2b.toml` `structure`, which exits 0 on this tree); a FIFO there too was tried and reverted for that reason.
Review verdict ACCEPT, no must-fix; S1 (two guard overrides, in `gates/guard-overrides.json`) done; N1 (`release=`
without `end=` would name a file `None`, pre-existing, no caller) left. `lint:clock` 0 problems, ledger counts
unchanged. The diagnosis the brief suggested (the one-second hold too short for two start-ups) was measured and
refuted: start-up to first poll 14 ms idle, 99 ms loaded at most.
