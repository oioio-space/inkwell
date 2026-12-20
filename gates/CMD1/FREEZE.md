# CMD1 freeze

Gate gates/CMD1.toml frozen on 2026-12-20, after the two-round specification review (gates/CMD1/REVIEW.md).

Red for the right reason:
- py: scripts/claude_md_moves_test.py does not exist;
- moves: no freeze commit yet; then scripts/claude_md_moves.py is missing;
- structure: CLAUDE.md is 5,377 words, docs/pitfalls.md is missing, AGENTS.md and test:py lack their pointers;
- simplify-report: no reports;
- github: no record yet.

Passable: the ten cited section names match the current labels (replayed). The word budget reaches about 3,050 of
3,200. G-1 to G-4: no problem. Deadline 700 s. The gate runs only after CYC1b is merged and CMD1 is rebased onto
main.
