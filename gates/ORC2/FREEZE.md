# ORC2 — freeze notes

Base: `d4dd9b44` (main, CG4 merged). Plan: `docs/plans/2026-12-21-orc2-worktree-lock.md`. Cause of the vanished CI5
lock, found with evidence: an opencode session left open (« resources high », run 89) ran `git worktree unlock
…/inkwell-CI5` at 05:14:14 UTC on 2026-12-12 (opencode.db), then committed with `--no-verify`. Design: every block
worktree is locked at creation (`git worktree add --lock --reason`); one removal path, `scripts/worktree.sh --remove`
(archive ignored files, fail closed, `remove --force --force`, branch deleted only if merged), refused to Orca workers;
a `worktree-guard.sh` tripwire for Claude and Codex and opencode denials. What the guard cannot catch is listed in the
plan's « Guard coverage » and filed as ORC3.

## Red on the base, for the right reason

Every criterion was run verbatim on the base and on a prototype outside the repository (replayed by the Opus reviewer
in its own copy):

| Criterion | Base | Prototype |
|---|---|---|
| `py` | 1, « missing ORC2-1 » | 0, 20 tests (ORC2-1…8), 26.7 s (heavy.sh queue) |
| `mutants` | 1, « missing ORC2-1 » | 0, 16 mutants A–Q but M all killed, 54.6 s |
| `guard-tests` | 0, 52 tests | 0, 52 tests |
| `structure` | 1, the missing lock / `--remove` / hook wiring … | 0 |
| `opencode` | 1, the seven denials not resolved (no `opencode.json`) | 0, « 7 denials resolved; mutant M killed », 1.0 s |
| `lint-env`, `lint-claude-md` | 0 | 0 |
| `inventory` | 1 on this run (the W-6 line above); **0** after the tag (rerun) | 1, no git remote in the copy (unchanged artefact) |
| `github`, `simplify-report` | 1, expected before the candidate run and the reviews | 1, same |

G-1 to G-4: no problem. Caps 1180 s of 1200 s.

## Drafting and reviews

Drafted by an Orca worker (Claude Opus); reviews in `REVIEW.md`.
