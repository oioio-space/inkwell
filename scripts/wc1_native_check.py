#!/usr/bin/env python3
"""The verdict on WC1's native GTK walk (blocks TMP2 and CI5).

  wc1_native_check.py EVIDENCE_DIR      # reads EVIDENCE_DIR/native.jsonl, the `go test -json` of the walk

One judgement for the loop, the frozen gate of TMP2's lineage and the `desktop` job of .github/workflows/ci.yml:
every native case passes, SHEET-MU-01b included, and nothing else fails: not the sandbox's exit status 2 (bubblewrap,
TMP2 cause 1) and not the probe reading the document before it exists (TMP2 cause 2). Exit 0 and one summary line on
success; exit 1 and the problems on stderr otherwise. Standard library only."""
import json
import sys
from pathlib import Path

# The cases that must pass, by name; TestWC1NativeRecovery has subtests, at least one of which must have run.
CLOSE_CASES = ("SAV-03b", "PC1b-join", "Quit", "SIGTERM", "GNOMELogout", "SHEET-MU-01b")
PREVIEW_CASES = ("NoPluginScan", "HungScannerSIGTERM")
REQUIRED = ({f"TestWC1NativeClose/{case}" for case in CLOSE_CASES}
            | {f"TestWC1NativeFirstPreview/{case}" for case in PREVIEW_CASES}
            | {"TestWC1NativeRecovery", "TestWC1NativeZoomGesture"})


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
    # The required cases must pass; any other case that fails is refused too.
    failed = {test for test, action in result.items() if action == "fail"}
    bad = sorted({test for test in REQUIRED | recovery if result.get(test) != "pass"} | failed)
    if not recovery:
        bad.append("no TestWC1NativeRecovery subtest ran")
    log = "".join(text)
    if "exit status 2" in log:
        bad.append("an app still exits 2 (sandbox)")
    # A cause label for a failing walk (TMP2 cause 2), not a verdict of its own: a passing walk may log a retried read.
    if bad and "no file document is open" in log:
        bad.append("the probe still reads the document before it exists")
    passed = sum(action == "pass" for action in result.values())
    return bad, f"WC1 native: {passed} passed, none failed"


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
