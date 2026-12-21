# ORC2 — reviews

## Specification

Reviewer: Codex gpt-6-luna (cross-family, Orca worker) and Claude Opus (blind, separate Orca worker)

Codex round 1, REVISE: (1) `opencode.json` would use a retired V1 permission schema: rebutted with evidence, the
installed opencode 1.19.5 is V1 and refuses a V2 file as invalid; the `opencode` criterion now turns red if an upgrade
drops the denials. (2) `bash -c` bypasses the guard: one level of `sh`/`bash`/`zsh`/`dash -c` and `eval` checked; the
guard is a tripwire against a mistaken agent, the lock being the protection, and its coverage is stated. (3) Bounded
wording; `git worktree repair` keeps the lock.

Codex round 2: findings resolved or soundly rebutted; one point left, the lock-file denial not verified by `opencode`:
added, with mutant M killed.

Opus blind review, REVISE (cause confirmed in opencode.db, criteria replayed): `--remove` could delete unarchived files
after a failed `git status` (now fail closed, ORC2-7, mutant N); `add -f -f` drops a lock (refused, O); tests inherited
`GIT_DIR` (stripped, ORC2-8, P); any top-level Orca worker could `--remove` (refused through the measured
`ORCA_TERMINAL_HANDLE=structworker_*` marker, Q, undocumented, filed as ORC3); every listed bypass form now caught;
`prune` allowed.

Opus round 2, replayed in its own copy (20 tests, mutants A-Q killed, base red, G-rules None): all findings resolved.
Two nits for step 2 without a gate change: bundled options (`add -fq -f`, `-qff`) and a leftover `<archive>.list` after
a failed `--remove`.

Verdict: ACCEPT

## Code

Reviewer: Codex gpt-6-luna (cross-family, Orca worker), after the Opus /simplify pass (gates/ORC2/SIMPLIFY.md, criteria replayed)

No correctness, security or gate-fidelity finding. The two specification-step nits are handled: bundled options
(`add -fq -f`, `-qff`) are refused and tested, and a failed listing leaves the tree registered and locked while the
EXIT trap removes the `<archive>.list` sidecar. `--remove` reaches `worktree remove` only after the listing and the
archive copy succeed under `set -e`.

Verdict: ACCEPT
