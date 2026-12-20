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
