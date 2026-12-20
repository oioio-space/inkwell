#!/usr/bin/env python3
# SPDX-License-Identifier: MPL-2.0
"""Derive the set H of spec §9.5 (PF-4) from the pinned Unicode 16.0.0 data files.

H = Cc (UnicodeData) ∪ Default_Ignorable_Code_Point (DerivedCoreProperties)
    ∪ BIDI, minus KEEP (U+200C ZWNJ, U+200D ZWJ, U+FE0E and U+FE0F, the text and emoji
    presentation selectors that ordinary emoji such as « ❤️ » need).

Usage:
  main.py UCD_DIR            > protocol/testdata/presence-h.json
  main.py UCD_DIR --markdown   (the range list spec §9.5 prints)

UCD_DIR holds UnicodeData-16.0.0.txt and DerivedCoreProperties-16.0.0.txt, from
https://www.unicode.org/Public/16.0.0/ucd/ ; their SHA-256 must match PINNED.
"""

import hashlib
import json
import sys
from pathlib import Path

UNICODE = "16.0.0"
PINNED = {
    "UnicodeData-16.0.0.txt": "ff58e5823bd095166564a006e47d111130813dcf8bf234ef79fa51a870edb48f",
    "DerivedCoreProperties-16.0.0.txt": "39d35161f2954497f69e08bdb9e701493f476a3d30222de20028feda36c1dabd",
}
# The bidirectional controls (Trojan Source, CVE-2021-42574), listed even though all are
# default-ignorable in 16.0: listed so that they stay in H even if a later file dropped one.
BIDI = [(0x061C, 0x061C), (0x200E, 0x200F), (0x202A, 0x202E), (0x2066, 0x2069)]
KEEP = {0x200C, 0x200D, 0xFE0E, 0xFE0F}


def read(ucd: Path, name: str) -> str:
    data = (ucd / name).read_bytes()
    digest = hashlib.sha256(data).hexdigest()
    if digest != PINNED[name]:
        sys.exit(f"{name}: sha256 {digest}, pinned {PINNED[name]}")
    return data.decode("utf-8")


def cc(text: str) -> set[int]:
    out = set()
    for line in text.splitlines():
        fields = line.split(";")
        if fields[2] == "Cc":
            out.add(int(fields[0], 16))
    return out


def default_ignorable(text: str) -> set[int]:
    out = set()
    for line in text.splitlines():
        body = line.split("#", 1)[0].strip()
        if not body:
            continue
        cps, prop = (f.strip() for f in body.split(";")[:2])
        if prop != "Default_Ignorable_Code_Point":
            continue
        lo, _, hi = cps.partition("..")
        out.update(range(int(lo, 16), int(hi or lo, 16) + 1))
    return out


def ranges(points: set[int]) -> list[tuple[int, int]]:
    out: list[tuple[int, int]] = []
    for cp in sorted(points):
        if out and out[-1][1] == cp - 1:
            out[-1] = (out[-1][0], cp)
        else:
            out.append((cp, cp))
    return out


def main() -> None:
    ucd = Path(sys.argv[1])
    bidi = {cp for lo, hi in BIDI for cp in range(lo, hi + 1)}
    h = (cc(read(ucd, "UnicodeData-16.0.0.txt")) | default_ignorable(read(ucd, "DerivedCoreProperties-16.0.0.txt")) | bidi) - KEEP
    rs = ranges(h)
    if "--markdown" in sys.argv:
        print(", ".join(f"U+{lo:04X}" if lo == hi else f"U+{lo:04X}–U+{hi:04X}" for lo, hi in rs))
        return
    json.dump(
        {
            "description": "Set H of spec §9.5 (PF-4): code points a presence name never holds. Normative.",
            "definition": "Cc ∪ Default_Ignorable_Code_Point ∪ {U+061C, U+200E-200F, U+202A-202E, U+2066-2069} − {U+200C, U+200D, U+FE0E, U+FE0F}",
            "unicode": UNICODE,
            "sources": [{"file": n, "url": f"https://www.unicode.org/Public/{UNICODE}/ucd/{n.replace('-' + UNICODE, '')}", "sha256": d} for n, d in PINNED.items()],
            "generator": "protocol/cmd/presence-h/main.py",
            "code_points": len(h),
            "ranges": [[f"{lo:04X}", f"{hi:04X}"] for lo, hi in rs],
        },
        sys.stdout,
        indent=2,
        ensure_ascii=False,
    )
    sys.stdout.write("\n")


if __name__ == "__main__":
    main()
