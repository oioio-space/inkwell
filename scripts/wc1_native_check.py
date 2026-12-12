#!/usr/bin/env python3
"""The verdict on WC1's native GTK walk (blocks TMP2 and CI5).

  wc1_native_check.py EVIDENCE_DIR      # reads EVIDENCE_DIR/native.jsonl, the `go test -json` of the walk

One judgement for the loop, the frozen gate of TMP2's lineage and the `desktop` job of .github/workflows/ci.yml:
every native case passes except TestWC1NativeClose/SHEET-MU-01b, which stays red for FM1's reason (a joiner does not
receive sheet.csv) and for no other: not the sandbox's exit status 2 (bubblewrap, TMP2 cause 1) and not the probe
reading the document before it exists (TMP2 cause 2). Exit 0 and one summary line on success; exit 1 and the problems
on stderr otherwise. When FM1 lands, SHEET-MU-01b passes and this check accepts that too. Standard library only."""
import json
import sys
from pathlib import Path

FM1 = "TestWC1NativeClose/SHEET-MU-01b"
# The cases that must pass, by name; TestWC1NativeRecovery has subtests, at least one of which must have run.
REQUIRED = {f"TestWC1NativeClose/{case}" for case in ("SAV-03b", "PC1b-join", "Quit", "SIGTERM", "GNOMELogout")}
REQUIRED.add("TestWC1NativeRecovery")


def judge(lines):
    """(problems, summary) for the lines of a `go test -json` run of the native walk."""
    result, text = {}, []
    for line in lines:
        if not line.strip():
            continue
        event = json.loads(line)
        if event.get("Test") and event.get("Action") in ("pass", "fail"):
            result[event["Test"]] = event["Action"]
        if event.get("Action") == "output":
            text.append(event["Output"])
    recovery = {test for test in result if test.startswith("TestWC1NativeRecovery/")}
    # The required cases must pass; any other case that fails is refused too, but FM1's and the parent it turns red.
    excused = {FM1, FM1.rpartition("/")[0]} if result.get(FM1) == "fail" else set()
    failed = {test for test, action in result.items() if action == "fail"} - excused
    bad = sorted({test for test in REQUIRED | recovery if result.get(test) != "pass"} | failed)
    if not recovery:
        bad.append("no TestWC1NativeRecovery subtest ran")
    log = "".join(text)
    if "exit status 2" in log:
        bad.append("an app still exits 2 (sandbox)")
    if result.get(FM1) == "fail" and "no file document is open" in log:
        bad.append("the probe still reads the document before it exists")
    passed = sum(action == "pass" for action in result.values())
    return bad, f"WC1 native: {passed} passed; {FM1}: {result.get(FM1)} (FM1)"


def main(argv):
    if len(argv) != 2:
        print("usage: wc1_native_check.py EVIDENCE_DIR", file=sys.stderr)
        return 2
    path = Path(argv[1]) / "native.jsonl"
    if not path.is_file():
        print(f"WC1 native: {path} does not exist: the walk never ran its tests", file=sys.stderr)
        return 1
    bad, summary = judge(path.read_text().splitlines())
    if bad:
        print(f"WC1 native: {bad}", file=sys.stderr)
        return 1
    print(summary)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
