#!/usr/bin/env bash
# PreToolUse(Write|Edit|MultiEdit|Bash): a gate gates/<bloc>.toml is frozen once committed — it is
# written before the code (definition of « fini », step 1) and never weakened to let code pass.
# Refuses an edit of a committed gate, and a shell command that writes one (sed -i, >, tee, mv, rm).
# A gate changes only when the user asks for it: they edit it themselves, or say so explicitly.
# Also refuses hand writes of a rehearsal record (gates/<bloc>/REHEARSAL.md) and of its logs (inkwell-rehearse/ in
# the git common directory), committed or not: only `scripts/gate.py --rehearse` writes them (block FR1). It catches
# slips through the editing tools and plain shell writes; rule G-5, which recomputes the record from the logs, is what
# makes a hand-typed record, an edited log or a copied record fail (a write from a here-document or `python3 -c`
# passes this hook; a forgery written on purpose is out of scope: docs/plans/2026-12-21-fr1-freeze-rehearsal.md § 4.9).
set -euo pipefail
input="$(cat)"
root="$(git -C "${CLAUDE_PROJECT_DIR:-.}" rev-parse --show-toplevel 2>/dev/null)" || exit 0
tool="$(jq -r '.tool_name // empty' <<<"$input")"

frozen() { # $1: path, absolute or relative to the root
  local rel="${1#"$root"/}"
  [[ $rel =~ ^gates/[^/]+\.toml$ ]] && git -C "$root" cat-file -e "HEAD:$rel" 2>/dev/null
}

rehearsal() { # $1: path; a rehearsal record or log
  [[ $1 =~ (^|/)gates/[^/]+/REHEARSAL\.md$ || $1 =~ (^|/)inkwell-rehearse(/|$) ]]
}

refuse_rehearsal() {
  printf 'gate-freeze: %s is written by scripts/gate.py --rehearse only (rule G-5, block FR1).\n' "$1" >&2
  exit 2
}

refuse() {
  printf 'gate-freeze: %s is a committed gate, frozen (CLAUDE.md, « Définition de fini », step 1).\n' "$1" >&2
  printf 'Never weaken a gate to make code pass. If the gate itself is wrong, stop and ask the user.\n' >&2
  exit 2
}

if [[ $tool == Bash ]]; then
  cmd="$(jq -r '.tool_input.command // empty' <<<"$input")"
  # Quoted text (messages, patterns) is not a write target: strip it before matching.
  # Here-document bodies (<<EOF … EOF) are data, not commands: drop them before matching.
  strip_heredocs() { awk '{ if (t != "") { if ($0 == t) t = ""; next } print; if (match($0, /<<-?[[:space:]]*["'"'"']?[A-Za-z_][A-Za-z0-9_]*["'"'"']?/)) { t = substr($0, RSTART, RLENGTH); sub(/^<<-?[[:space:]]*/, "", t); gsub(/["'"'"']/, "", t) } }'; }
  cmd="$(strip_heredocs <<<"$cmd" | sed -E "s/'[^']*'//g; s/\"[^\"]*\"//g")"
  while read -r path; do
    [[ -n $path ]] && frozen "$path" && refuse "$path"
  done < <(grep -oE '(sed -i[^;&|]*|>>?|tee( -a)?|mv|rm( -f)?|cp)[[:space:]]+[^;&|]*gates/[^[:space:];&|]+\.toml' <<<"$cmd" |
    grep -oE 'gates/[^[:space:];&|]+\.toml' || true)
  target="$(grep -oE '(sed -i[^;&|]*|>>?|tee( -a)?|mv|rm( -[rf]+)?|cp)[[:space:]]+[^;&|]*(gates/[^/[:space:];&|]+/REHEARSAL\.md|inkwell-rehearse/?[^[:space:];&|]*)' <<<"$cmd" | head -1 || true)"
  [[ -n $target ]] && refuse_rehearsal "$target"
  exit 0
fi

path="$(jq -r '.tool_input.file_path // empty' <<<"$input")"
[[ -n $path ]] && rehearsal "$path" && refuse_rehearsal "$path"
[[ -n $path ]] && frozen "$path" && refuse "$path"
exit 0
