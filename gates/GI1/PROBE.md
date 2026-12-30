# GI1 probe — the items reproduced (2026-12-30, main 39b9c343, git 2.98.0)

Every fixture is a throwaway repository under `~/nc-scratch/gi1/` holding copies of the scripts and hooks under test.
Nothing ran `--rehearse` on the worktree. `$W` is the GI1 worktree. Outputs are shortened only where marked `…`.

## Item 1 — a new staged gate reads as a changed committed gate

Fixture: commit `gates/OLD.toml`, then add and stage `gates/NEW.toml`.

```
$ echo '{"cwd":"'$PWD'"}' | bash .claude/hooks/gate-intact.sh; echo "exit $?"
gate-intact: committed gate changed: gates/NEW.toml (CLAUDE.md, « Définition de fini », step 1).
Restore it with git checkout HEAD -- <file>; a gate changes only when the user asks.
exit 2
$ git diff --name-only --no-renames --diff-filter=a HEAD -- 'gates/*.toml'
(empty)
```

Same filter, `gates/OLD.toml` edited: lists `gates/OLD.toml`. `git mv OLD.toml MOVED.toml`: with `--no-renames` it
lists `gates/OLD.toml` (the file to restore); with git's default rename detection, `gates/MOVED.toml`.

## Item 2 — no hook refuses a bypass or a forced push

Each command went as a Bash payload to `pre-commit-simplify.sh`, `heavy-guard.sh`, `gate-freeze.sh` and
`worktree-guard.sh` of `$W`, in a fixture with nothing staged.

| Command | Refused by |
|---------|------------|
| `git commit --no-verify -m x` | nothing (`pre-commit-simplify.sh` exits on the literal flag) |
| `git commit -nm x` | only the missing `/simplify` marker |
| `git -c core.hooksPath=/dev/null commit -m x` | only the missing marker |
| `git push --force o main`, `-f`, `o +main`, `--no-verify` | nothing |

Git's own hooks, each replaced by an `echo`:

```
$ git commit --no-verify -qm b
ran:prepare-commit-msg
ran:post-commit
$ git push -q o main                       # pre-push tests `git merge-base --is-ancestor <remote> <local>`
pre-push:ff refs/heads/main
$ git commit --amend -qm b2; git push --force o main
pre-push:NOT-ff refs/heads/main
$ git push --force --no-verify o main      # pre-push lines counted
0
```

Abbreviations and config keys (git 2.98.0, throwaway repository, `push --dry-run`):

| Word | git's answer |
|------|--------------|
| push `--no-veri`, `--force-w`, `--force-i`, `--mirr`, `--mir`, `--m` | accepted (not « ambiguous ») |
| push `--no-ver`, `--forc` | « ambiguous option », exit 129 |
| commit `--no-veri` | accepted: committed |
| commit `--no-ver`, `--no-v` | « ambiguous option », exit 129 |

With a failing `pre-commit`: `git -c CORE.HOOKSPATH=/dev/null commit`, `NOHOOKS=/dev/null git
--config-env=core.hooksPath=NOHOOKS commit` and `git config core.hooksPath /dev/null` then `git commit` all commit.

## Item 3 — the objective row

`done`'s preflight already refuses a missing row (`scripts/block_done.py`, since `9a9f8549`, 2026-11-10).
`candidate.sh` does not: branch with a committed `gates/NEW.toml`, no row, fake `gh` and push.

```
$ bash scripts/candidate.sh NEW
candidate: pushing candidate/NEW at 33623c336c38 (one pre-push hook: ci:publish)
PUSHED origin 33623c336c382e15b3151476e0a581dd25855b50:refs/heads/candidate/NEW
run: 42
exit 0
```

## Item 4 — rule G-3 (`gate.hand_named_suite`)

| Command text | Flagged today | Should be |
|--------------|---------------|-----------|
| TOML comment naming the suite, `command = "true"` | no (tomllib drops it) | no |
| `# `go test` serves a cached pass` + `true` | **yes** | no |
| `sys.exit(f"go test exited {rc}")` | **yes** | no |
| `echo "run go test by hand"` | **yes** | no |
| `cd x && go test ./cmd/y` | yes | yes |
| `bash -c 'go test ./cmd/y'` | yes | yes |
| `go test ./cmd/y # not ./...` | **no** (the comment exempts it) | yes |
| `subprocess.run("go test ./cmd/y", shell=True)` | yes | yes |
| `ssh h 'go test ./a'`, `echo 'go test ./a' \| sh` | yes | yes |
| `ssh h 'go -C protocol test ./admit'` | yes | yes |
| `ssh h 'go test github.com/x/y'`, `su --command 'go test ./a'` | yes | yes |
| `bash -c \` continued by `'go test cmd'` on the next line | yes | yes |
| `go test "./..."`, `go test "$(scripts/gate_pkgs.py --module .)"` | no | yes (fail closed, N5) |
| `go test ./...` | no | no |

A prototype of GI1-4 as revised (in memory, not in the tree) over every criterion of every `gates/*.toml` gives the
« should be » column above, and still flags a multi-line `bash -c`, `bash -lc "…"`, `eval '…'`, a suite after a comment
with an apostrophe and a suite after a quoted `#`. 26 criteria stop being flagged, all of gates in
`gates/legacy-no-gate-pkgs.txt`; 0 newly flagged; 13 of the 42 listed lots have no flagged criterion left (NI2a, NI2b,
NI2br, PQ1d1, PQ1d2a, PQ1d2b1, PQ1d2c4a, PQ1d2c4c, PQ1d2c4d, PQ1d2c5, PQ1d2c6, PQ1f1, PQ1f1b).

## Item 5 — the two guard bases

Fixture: base commit on `main`; branch; stage `gates/NEW.toml` naming `scripts/new_tool.py` and
`scripts/new_tool_test.py`; both scripts untracked. `B+D` is `gate.staged_commit(root, "HEAD", freeze_delta)`.
A third finding about a `__pycache__` file, an artefact of the fixture (no ignore rule), is left out.

```
guard, base main (gate.py --base-guard):      no finding for the two scripts
guard, base B+D (rehearsal):                  87fc88f6…5a98: scripts/new_tool.py: gate dependency changed
                                              a5f16653…ce67: scripts/new_tool_test.py: gate dependency changed
guard, base F (git commit of the same index): 87fc88f6…5a98: scripts/new_tool.py: gate dependency changed
                                              a5f16653…ce67: scripts/new_tool_test.py: gate dependency changed
```

`guard_reid.py docs/x.md --freeze <B+D>` runs on that base, and answers « no override of docs/x.md for … » for a
new dependency: the first override is written by hand today.

## Item 6 — a line-level override goes stale

Fixture: `src/a.ts` holds `setTimeout(run, 100);`; the branch rewrites it; an override with reason
`src/a.ts: timeout removed: setTimeout(run, #): …` passes the guard. One more edit of the file:

```
$ python3 -I scripts/guard_reid.py docs/x.md
main: no override of docs/x.md for src/a.ts: timeout removed: setTimeout(run, #);
guard, base main: FAIL
1ac0bd3d…: src/a.ts: timeout removed: setTimeout(run, #);
```

The finding ends in `;`, the hand-written reason does not: the match ignores a trailing `;`.

Decided rule (integrator, 2026-12-30): re-identify only the whole-file kinds and `gate dependency changed`; every
line-level finding stays with a human. The finding text hides the numbers (the review replayed `timeoutFor(5 * 2)`
then `5 * 100000`, and one then three `it.skip`: same finding text, two ids). A search for the covered version was
measured and set aside: 16 169 blobs, 706 MB (`git cat-file --batch-all-objects --batch` reads them in 0.78 s), and of
the 65 `timeout removed/rewritten` overrides of `gates/guard-overrides.json` only 15 reasons quote the finding's line
(7 of the last 30), which the match would need.

## Item 7 — the formal verdict cache

`~/.cache/inkwell/formal-verdicts`: 8 581 entries; by file date 2026-11-24 to 2026-12-30, in bursts (1 290 on
12-08, 721 today). TTL 7 days from `stored` (`scripts/formal_cache.py`). Not reproduced further: deferred.

## Item 8 — the rehearsal

`--rehearse NEW` in the item 5 fixture, one `pass` criterion `sleep 5`, its own `XDG_CACHE_HOME`:

```
base a exit 0
base b exit 2
witness a exit 0
witness b exit 0
finding: preflight: cannot apply rule G-4: …            (fixture only)
finding: witness: gate-guard failed (87fc88f6…
finding: b: red on the base, but its log does not match red_because 'nope'
rehearsal of NEW: 3 finding(s)        wall 10.25s
```

The guard's verdict arrives after both halves (`rehearse()`: `rehearse_phase("base", …)` comes before
`guard_check`). The cut id: `rehearsal_findings` keeps `bodies[…].strip()[-300:]`; with three failing lines that
tail starts inside the first one, past its id:

```
 scripts/new_tool.py: gate dependency changed
a5f16653…ce67: scripts/new_tool_test.py: gate dependency changed
34d7302a…: scripts/perf/__pycache__/archive.cpython-315.pyc: gate machinery changed
```

`grep -c "yamlfmt\|lint:yaml" scripts/gate.py .githooks/pre-commit` → 0 and 0.

## Gate commands, verbatim with `bash -c`, from the worktree root (draft, on the base)

| Criterion | Runs | Exit | Times | Cap (s) |
|-----------|------|------|-------|---------|
| plan | 3 | 0 | 0.0 s | 20 |
| tests | 3 | 1, « GI1 tests: absent [ … » | 0.3 s | 120 |
| self-test | 3 | 0 | 7.0 / 7.0 / 7.1 s | 60 + 60 |
| clock-lint | 3 | 0 | 7.1 / 7.6 / 6.9 s | 60 |
| inventory | 3 | 0 | 7.1 / 7.2 / 7.3 s | 60 |
| github | 1 | 1, « GITHUB.md names no run » | 0.0 s | 180 |
| simplify-report | 3 | 1, report absent | 0.0 s | 20 |

`gate.preflight_problems` (G-1..G-4) on the draft: none. Caps sum 580 s. `red_because` matches the `tests` log.

Two defects of the first draft, found by these runs and fixed: `self-test` was red because `tests` named the two
future test files whole (gate-guard's self-test resolves every script a gate names); `inventory` was red on one
untagged « Deferred » line of the plan.

Scale for the `tests` cap (existing tests, through `heavy.sh`): `candidate_test` 0.6 s, `worktree_guard_test` 0.9 s,
two rehearsal tests of `gate_rehearse_test` 0.7 s.

## Review round 1 — replays (2026-12-30, throwaway copy of the tree under `~/nc-scratch/gi1fix/`)

- Existing tests with the prototype of GI1-1, GI1-4 and the removed `--no-verify` bypass: exactly
  `gate_pkgs_rule_test.test_legacy_list_is_closed_and_each_name_needs_it` and
  `commit_target_test.test_no_verify_and_non_commit_pass` fail; `codex_guard_test` and `candidate_test` pass.
- GI1-2b prototype: `pre_push_hook_test` 4/4, `candidate_push_test` 17/17, `prepush_plan_test` 7/7; a deletion of
  `refs/heads/main` alone is refused, a deletion of a candidate branch still says « nothing to check ».
- Guard (base = the copy's commit) after a line appended to each: `gate dependency changed` for
  `scripts/block_done.py`, `scripts/candidate_test.py`, `scripts/commit_target_test.py`,
  `scripts/gate_pkgs_rule_test.py` (plus `gate machinery changed` for the last); nothing for
  `gates/legacy-no-gate-pkgs.txt`.
- `docs/objectif-en-cours.md`: `FM1b` has 6 `\b` matches, no `| FM1b |` row, and 0 matches of
  `(?<![\w-])FM1b(?![\w-])`.
- QT1: `330eebff…` and `3fb00b3d…` are in `.git/inkwell-rehearse/QT1/`, `78fb5c46…` and `fa9b3aaf…` in the committed
  overrides.
