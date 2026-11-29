#!/usr/bin/env python3
"""I18N1-a migration codemod (docs/plans/2026-11-29-i18n1a-core.md §1, main plan §6): the flat catalogs become
MessageFormat 2 strings and the tn() calls become t() calls with a `count` argument.

    python3 -I scripts/codemods/i18n1a_mf2.py apply   # rewrite frontend/src in place, from the merge-base text

What it writes, and nothing else:
- in `frontend/src/i18n/{fr,en}.json`: `{name}` -> `{$name}`, literal `\\`, `{`, `}` escaped, a text that starts with
  whitespace or `.` quoted (`{{…}}`); each `.one`/`.other` pair (never a lone `.other`: `kind.other` and
  `present.pilot.other` stay plain) merged into one `.input {$count :number}` `.match` message with `one` and `*`; the
  `count.<unit>` nouns that `ui/shell/count.ts` pluralised by hand become the same kind of message;
- in every non-test `.ts`/`.svelte` of `frontend/src`: `tn(base, n[, { vars }])` -> `t(base, { count: n[, vars] })`,
  and `tn` dropped from its import.
The rest of the migration (the run time, `count.ts`, SheetStatus's hand-made plural, the types) is hand-written; the
gate's `migration` criterion proves the whole against the merge-base. Running it twice is refused (a catalog already
in MF2 has a `.match`).
"""
import json
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
SRC = ROOT / "frontend/src"
PH = re.compile(r"\{(\w+)\}")
TN = re.compile(r"(?<![\w$.])tn\(")


def pattern(text: str) -> str:
    """An old template as an MF2 pattern: placeholders become variables, every other `\\`, `{`, `}` is escaped."""
    out, last = [], 0
    for m in PH.finditer(text):
        out.append(re.sub(r"([\\{}])", r"\\\1", text[last:m.start()]))
        out.append("{$" + m.group(1) + "}")
        last = m.end()
    out.append(re.sub(r"([\\{}])", r"\\\1", text[last:]))
    return "".join(out)


def simple(text: str) -> str:
    p = pattern(text)
    return "{{" + p + "}}" if p[:1] in (".", " ", "\t", "\n") else p


def plural(one: str, other: str) -> str:
    return f".input {{$count :number}}\n.match $count\none {{{{{pattern(one)}}}}}\n* {{{{{pattern(other)}}}}}"


def catalog(old: dict) -> dict:
    pairs = {k[:-4] for k in old if k.endswith(".one") and k[:-4] + ".other" in old}
    new = {}
    for k, v in old.items():
        base = k.rsplit(".", 1)[0]
        if base in pairs:
            if k.endswith(".one"):
                new[base] = plural(old[base + ".one"], old[base + ".other"])
            continue
        new[k] = plural("{count} " + v, "{count} " + v + "s") if k.startswith("count.") else simple(v)
    return new


def call_args(s: str, start: int):
    """The top-level arguments of the call whose `(` is at start, and the index after its `)`."""
    depth, i, args, cur, quote = 0, start, [], start + 1, None
    while i < len(s):
        c = s[i]
        if quote:
            if c == "\\":
                i += 2
                continue
            if c == quote:
                quote = None
        elif c in "\"'`":
            quote = c
        elif c in "([{":
            depth += 1
        elif c in ")]}":
            depth -= 1
            if depth == 0:
                args.append(s[cur:i].strip())
                return args, i + 1
        elif c == "," and depth == 1:
            args.append(s[cur:i].strip())
            cur = i + 1
        i += 1
    raise ValueError("unbalanced call")


def calls(s: str) -> tuple[str, int]:
    out, last, n = [], 0, 0
    for m in TN.finditer(s):
        args, end = call_args(s, m.end() - 1)
        base, count, *rest = args
        inner = rest[0].strip()[1:-1].strip().rstrip(",") if rest else ""
        # Always `count: n`, never the shorthand: the gate's `migration` reads each site by its `count:`.
        out.append(s[last:m.start()] + f"t({base}, {{ count: {count}{', ' + inner if inner else ''} }})")
        last, n = end, n + 1
    s = "".join(out) + s[last:]
    drop = lambda m: "import { " + ", ".join(x.strip() for x in m.group(1).split(",") if x.strip() not in ("tn", "")) + " }"
    return re.sub(r"import \{([^}]*\btn\b[^}]*)\}", drop, s), n


def main() -> int:
    if sys.argv[1:] != ["apply"]:
        sys.exit(__doc__)
    for loc in ("fr", "en"):
        path = SRC / f"i18n/{loc}.json"
        old = json.loads(path.read_text())
        if any(v.startswith(".input") for v in old.values()):
            sys.exit(f"{path} is already MessageFormat 2")
        path.write_text(json.dumps(catalog(old), ensure_ascii=False, indent=2) + "\n")
    total = 0
    for f in sorted([*SRC.rglob("*.ts"), *SRC.rglob("*.svelte")]):
        if ".test." in f.name or f == SRC / "i18n/index.ts":
            continue
        text = f.read_text()
        if TN.search(text) or re.search(r"import \{[^}]*\btn\b", text):
            new, n = calls(text)
            f.write_text(new)
            total += n
    print(f"catalogs rewritten, {total} tn() calls")
    return 0


if __name__ == "__main__":
    sys.exit(main())
