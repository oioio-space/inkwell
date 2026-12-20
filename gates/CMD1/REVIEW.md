# CMD1 review

## Specification

Reviewer: Claude Opus (blind subagent, medium effort), two rounds on docs/plans/2026-12-20-cmd1-claude-md-trim.md
and gates/CMD1.toml before the freeze.

Round 1 (REVISE), six findings:
- major: the base `git merge-base HEAD main` sat below CYC1b, so CYC1b's new lines could be dropped unseen. Now:
  the base is the parent of the freeze commit, and the gate refuses unless `main` is an ancestor of HEAD;
- major: a target only had to exist. Now: a verbatim anchor of four or more words at the target line (±2), and a
  per-row verdict from the cross-family reviewer;
- minor: substring matching could hide a short removed unit; units are now compared whole (CM-8);
- minor: section names cited by hooks and AGENTS.md now stay as headings or bold labels, and AGENTS.md names
  docs/pitfalls.md;
- minor: the cross-family check is now a case-insensitive allow-list;
- minor: a section word budget (about 3,050) is now in the plan.

Round 2: all six closed. Two minor points went into CM-6: lowercase-hex ids only, and an empty anchor for a
retired row.

Verdict: ACCEPT

## Code

Reviewer: Claude Opus (blind subagent, medium effort), two rounds on scripts/claude_md_moves.py, its tests and the
docs diff, after /simplify.

Round 1 (REVISE):
- important: targets could leave the repository or point at the table itself, so a self-referencing row always
  matched its anchor. Now refused.
- important: any line starting with `#` was taken as a heading and dropped, so deleting `#123 …` went unnoticed.
  Headings are now `^#{1,6}(\s|$)` at indent 0, outside an item.
- Nits applied:
  - a fence closes on a run as long as its opening;
  - nested fences and tables stay in their item;
  - malformed and duplicate rows are reported;
  - `retired:` needs a real date and a reason;
  - id collisions are reported;
  - the root comes from `git rev-parse`;
  - CM-6 asserts its message.

Round 2 (ACCEPT): every finding closed. Two nits applied: the date must be `YYYY-MM-DD`, because `fromisoformat`
also takes `20261220`; and an indented table row is reported. Set aside: requiring tracked targets. The gate runs
on the committed tree, where every target is tracked.

Verdict: ACCEPT

## Moves

Reviewer: Codex (gpt-6-luna, medium effort, `codex exec -s read-only`), against the base CLAUDE.md (`9cd9516f^`),
the trimmed one and every target, three rounds.

- Round 1: 89 rows ok. One row (3b6170ab, the Codex hooks item) was lost: « les mêmes gardes » no longer named the
  five guards. The five are now listed again.
- Round 2: Codex read the row against the Claude hooks item above it, so the Claude-only `route-guard.sh` and
  `long-task-monitor.sh` looked lost. Rereading it also found a real loss, « aussi pour un worktree », now restored.
- Round 3: the row against its own old unit came back ok.

Per-row verdicts:

- 0b4e2a4d: ok
- e82fed1a: ok
- 31d909c1: ok
- 3b6170ab: ok (round 1: lost; fixed, then ok in round 3, see below)
- 9f3b382d: ok
- d2b61f01: ok
- f88c1b2f: ok
- e15aeffb: ok
- e01ae45c: ok
- 7b77365e: ok
- 30c5b585: ok
- a2ef0d1c: ok
- 0b79f929: ok
- 6470a121: ok
- 4763f4bd: ok
- bb229770: ok
- 0bb1e129: ok
- 1c79d60a: ok
- cb3a0779: ok
- 072568db: ok
- a050c60a: ok
- cf2e9390: ok
- 7718ca57: ok
- ec7e4595: ok
- c5438221: ok
- 349ca2c7: ok
- 6b994a35: ok
- d778a9b7: ok
- 4ec05572: ok
- e87a50d6: ok
- 207e9615: ok
- b3981a01: ok
- 78411111: ok
- d3bba8d4: ok
- ed93bbea: ok
- 8cc7faff: ok
- 417d27a6: ok
- 8dd88285: ok
- 9f877d6b: ok
- 2d90949f: ok
- a32a9147: ok
- a455809f: ok
- 308594eb: ok
- b10c5a2c: ok
- dcf1b53f: ok
- 60bb673d: ok
- 0304d79f: ok
- cb8a4539: ok
- 659faccb: ok
- 234208c1: ok
- 4b16d772: ok
- 55ebb146: ok
- b5e12dca: ok
- 65b8f6cf: ok
- 2c6e805c: ok
- 12d8fb5e: ok
- a90cbd72: ok
- 04c58db0: ok
- 49e87f4f: ok
- 063cbb87: ok
- 81170c83: ok
- 2c8ecab0: ok
- 9913b153: ok
- becf4914: ok
- 571fb53e: ok
- d3173cd7: ok
- 301a3165: ok
- 03761d89: ok
- 3e26a54c: ok
- 9ac7a36b: ok
- 0723aa68: ok
- f7081c19: ok
- e0ee80b2: ok
- 16a08b8d: ok
- fbf45d89: ok
- 1fb32f87: ok
- d727d5e2: ok
- b652ea9a: ok
- 102f97b1: ok
- 07bb1308: ok
- a58a1152: ok
- 6d2ee2c9: ok
- 14138e98: ok
- 302d7e7b: ok
- a9733a42: ok
- 88db55a9: ok
- 16957aa9: ok
- 90e374dc: ok
- 49f9e6e8: ok
- 9e5b5b22: ok

Verdict: ACCEPT
