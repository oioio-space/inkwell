#!/usr/bin/env bash
# PreToolUse(Bash), and Codex's Bash through .codex/hooks/codex-guard.sh (block GI1, rule GI1-2,
# docs/plans/2026-12-30-gi1-freeze-guard-hygiene.md): an agent's commit or push does not skip git's hooks, a push does
# not rewrite a remote ref, and core.hooksPath is not written. The command is read as the shell's words: quotes removed
# (a quoted string is one word), here-document bodies and comments dropped, one level of `sh -c` / `eval` read as a
# command, segments split at unquoted ; && || | & newline ( ) and backquote. Option values are not judged. A textual
# tripwire for a mistaken agent, not a shell parser: an alias, a variable, a script that calls git, GIT_CONFIG_* or an
# edit of .git/config is not seen. The person's own terminal is not hooked.
# worktree-guard.sh keeps its own reading: it drops quoted text, which this one must judge (`push "+main"`).
set -euo pipefail
input=$(cat)
# Fast path for nearly every Bash call: each refused form names git or qpush.sh.
[[ $input == *git* || $input == *qpush* ]] || exit 0
read -r -d '' code <<'PY' || true
import json
import re
import sys

SHELLS = {"sh", "bash", "zsh", "dash"}
GLOBAL_WITH_VALUE = {"-C", "-c", "--config-env", "--git-dir", "--work-tree", "--namespace", "--super-prefix",
                     "--attr-source"}
# Per verb: short letters and long options whose value is skipped; -u and -S take an attached value only.
SHORT_VALUE = {"commit": "mFCct", "push": "o"}
LONG_VALUE = {"commit": {"--message", "--file", "--reuse-message", "--reedit-message", "--template", "--author"},
              "push": {"--push-option"}}
FORCING = ("--force", "--force-with-lease", "--force-if-includes", "--mirror", "--no-verify")
CONFIG_WRITES = {"--unset", "--unset-all", "--add", "--replace-all"}
CONFIG_READS = {"--get", "--get-all", "--get-regexp", "--get-urlmatch"}
CONFIG_WITH_VALUE = {"-f", "--file", "--blob", "--type", "--default", "--value", "--comment"}
ANSI_STRING = re.compile(r"(?:\\.|[^'\\])*")  # the inside of $'...', where a backslash escapes the quote


def heredoc_end(text, i, delimiter, dash):
    """The index after the here-document body that starts at i."""
    while i < len(text):
        j = text.find("\n", i)
        j = len(text) if j < 0 else j
        line = text[i:j]
        i = j + 1
        if (line.lstrip("\t") if dash else line) == delimiter:
            break
    return i


def scan(text, i=0, closer=None):
    """(segments, index): the word lists of text from i, up to the unmatched `closer`."""
    segments, words, word = [], [], None
    pending, redirect, depth = [], False, 0

    def end_word():
        nonlocal word, redirect
        if word is not None:
            if redirect == "heredoc":
                pending[-1][0] = word
            elif not redirect:
                words.append(word)
            word, redirect = None, False

    def end_segment():
        end_word()
        if words:
            segments.append(list(words))
            words.clear()

    n = len(text)
    while i < n:
        c = text[i]
        if c == "\\":
            if text[i + 1:i + 2] != "\n":
                word = (word or "") + text[i + 1:i + 2]
            i += 2
        elif text.startswith("$'", i):
            j = ANSI_STRING.match(text, i + 2).end()
            word = (word or "") + text[i + 2:j]
            i = j + 1
        elif text.startswith('$"', i):
            i += 1
        elif c == "'":
            j = text.find("'", i + 1)
            j = n if j < 0 else j
            word = (word or "") + text[i + 1:j]
            i = j + 1
        elif c == '"':
            word = word or ""
            i += 1
            while i < n and text[i] != '"':
                if text[i] == "\\" and text[i + 1:i + 2] in ('"', "\\", "$", "`", "\n"):
                    word += text[i + 1].strip("\n")
                    i += 2
                elif text[i] == "`" or text.startswith("$(", i):
                    # A substitution runs: its segments are judged; its quotes and here-documents do not end the string.
                    inner, j = scan(text, i + 1, "`") if text[i] == "`" else scan(text, i + 2, ")")
                    segments.extend(inner)
                    word += text[i:j]
                    i = j
                else:
                    word += text[i]
                    i += 1
            i += 1
        elif c == "#" and word is None:
            j = text.find("\n", i)
            i = n if j < 0 else j
        elif c in " \t":
            end_word()
            i += 1
        elif text.startswith("<<", i) and not text.startswith("<<<", i):
            end_word()
            dash = text.startswith("<<-", i)
            pending.append(["", dash])
            redirect = "heredoc"
            i += 3 if dash else 2
        elif c in "<>" or text.startswith("&>", i):
            if word is not None and word.isdigit():
                word = None
            end_word()
            redirect = True
            i += 1
            while i < n and text[i] in "<>&|":
                i += 1
        elif c == "\n":
            end_segment()
            i += 1
            for delimiter, dash in pending:
                i = heredoc_end(text, i, delimiter, dash)
            pending.clear()
        elif c in ";&|()`":
            if c == closer and depth == 0:
                end_segment()
                return segments, i + 1
            depth += {"(": 1, ")": -1}.get(c, 0)
            end_segment()
            i += 1
        else:
            word = (word or "") + c
            i += 1
    end_segment()
    return segments, n


def base(word):
    return word.rsplit("/", 1)[-1]


def hooks_path(setting):
    return setting.split("=", 1)[0].lower() == "core.hookspath"


def judge_commit_or_push(verb, args):
    push = verb == "push"
    ended = skip = False
    for arg in args:
        if skip:
            skip = False
        elif ended:
            if push and arg.startswith("+"):
                return f"a forced refspec ({arg})"
        elif arg == "--":
            ended = True
        elif arg.startswith("--"):
            name = arg.split("=", 1)[0]
            refused = FORCING if push else ("--no-verify",)
            if len(name) > 2 and any(option.startswith(name) for option in refused):
                return f"`{verb} {name}`"
            skip = arg in LONG_VALUE[verb]
        elif arg.startswith("-") and len(arg) > 1:
            for at, letter in enumerate(arg[1:], 1):
                if letter == ("f" if push else "n"):
                    return f"`{verb} -{letter}`"
                if letter in SHORT_VALUE[verb]:
                    skip = at == len(arg) - 1
                    break
                if not push and letter in "uS":
                    break
        elif push and arg.startswith("+"):
            return f"a forced refspec ({arg})"
    return None


def judge_config(args):
    positional, flags, skip = [], set(), False
    for arg in args:
        if skip:
            skip = False
        elif arg.startswith("-") and len(arg) > 1:
            flags.add(arg)
            skip = arg in CONFIG_WITH_VALUE
        else:
            positional.append(arg)
    action = positional[0] if positional else None
    keys = [at for at, arg in enumerate(positional) if arg.lower() == "core.hookspath"]
    if not keys or action == "get" or flags & CONFIG_READS:
        return None
    if action in ("set", "unset") or flags & CONFIG_WRITES or keys[0] < len(positional) - 1:
        return "a write of core.hooksPath"
    return None


def judge_git(args):
    """(verb, refusal) of the words that follow `git`."""
    i = 0
    while i < len(args) and args[i].startswith("-"):
        name, equals, value = args[i].partition("=")
        if name in GLOBAL_WITH_VALUE and not equals:
            value = args[i + 1] if i + 1 < len(args) else ""
            i += 1
        if name in ("-c", "--config-env") and hooks_path(value):
            return None, "a write of core.hooksPath"
        i += 1
    verb = args[i] if i < len(args) else None
    if verb in ("commit", "push"):
        return verb, judge_commit_or_push(verb, args[i + 1:])
    if verb == "config":
        return verb, judge_config(args[i + 1:])
    return None, None


def shell_body(args):
    """The command string of `sh -c` among the words that follow the shell, or None."""
    evaluates = False
    while args and args[0].startswith(("-", "+")):
        flag, *args = args
        if not flag.startswith("--"):
            evaluates |= flag.startswith("-") and "c" in flag
            args = args[flag.count("o") + flag.count("O"):]  # each takes an option's name
    return args[0] if evaluates and args else None


def judge(words, depth=0):
    """Why the segment is refused, or None."""
    for at, word in enumerate(words):
        if base(word) == "git":
            verb, refusal = judge_git(words[at + 1:])
            if verb or refusal:
                return refusal
        elif base(word) == "qpush.sh":
            return judge_commit_or_push("push", words[at + 1:])
        elif depth == 0 and (word == "eval" or base(word) in SHELLS):
            body = " ".join(words[at + 1:]) if word == "eval" else shell_body(words[at + 1:])
            if body is not None:
                return next(filter(None, (judge(s, 1) for s in scan(body)[0])), None)
    return None


command = json.load(sys.stdin).get("tool_input", {}).get("command") or ""
for segment in scan(command)[0]:
    if refusal := judge(segment):
        print(f"git-guard: {refusal} is refused: an agent does not skip git's hooks, rewrite a remote ref or write "
              "core.hooksPath (GI1-2). Fix what the hook reports, or ask the user to run it.", file=sys.stderr)
        sys.exit(2)
PY
exec python3 -I -c "$code" <<<"$input"
