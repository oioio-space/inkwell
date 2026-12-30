#!/usr/bin/env bash
# PostToolUse(Bash|Write|Edit|MultiEdit), and Codex's Bash|apply_patch through .codex/hooks/codex-guard.sh: a committed
# gate gates/<bloc>.toml must still equal HEAD after the call. A new gate is silent; a removed or renamed one is listed
# under its committed path (block GI1). gate-freeze.sh refuses the writes it can recognise in a
# command (sed -i, >, tee, mv, rm, cp); this checks the outcome, so a write by any other path (python3 -c, perl -i,
# git checkout, an editor) is reported at once too (ORC1 cross-family review, 2026-12-07).
set -euo pipefail
input="$(cat)"
cwd="$(jq -r '.cwd // empty' <<<"$input")"
root="$(git -C "${cwd:-${CLAUDE_PROJECT_DIR:-.}}" rev-parse --show-toplevel 2>/dev/null)" || exit 0
changed="$(git -C "$root" diff --name-only --no-renames --diff-filter=a HEAD -- 'gates/*.toml' 2>/dev/null)" || exit 0
[[ -z $changed ]] && exit 0
printf 'gate-intact: committed gate changed: %s (CLAUDE.md, « Définition de fini », step 1).\n' "$changed" >&2
printf 'Restore it with git checkout HEAD -- <file>; a gate changes only when the user asks.\n' >&2
exit 2
