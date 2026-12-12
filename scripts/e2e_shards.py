#!/usr/bin/env python3
"""E2E4a: balance the end-to-end shards by measured duration (docs/plans/2026-12-12-e2e4-shard-margin.md, R2).

  e2e_shards.py plan  --list LIST --durations D.json --total N          # JSON: the files of each shard, its seconds
  e2e_shards.py write --list LIST --durations D.json --shard K/N --out F  # F, for `playwright test --test-list F`
  e2e_shards.py --record REPORT.json --durations D.json                  # refresh D.json from a Playwright JSON report

LIST is the output of `playwright test --list --reporter=list` (lines `  [webkit] › ux/w58a.spec.ts:12:1 › title`, a
header « Listing tests: » and a footer « Total: N tests in M files »). Playwright's own sharding gives whole files to
shards by count; here whole files go to shards by measured WebKit duration, longest first onto the least-loaded shard
(LPT, Graham 1969: within 4/3 of optimal). Files are the units, so the order inside a file is Playwright's. A file
missing from the durations gets the median of the known ones and is reported under "unknown". A list whose test count
differs from its footer, or without any test, stops the run (fail closed), as does a malformed shard.

Durations hold the last SAMPLES measures of each file (seconds, oldest first; a bare number is one sample), and a file
weighs the median of its samples: one GitHub host is up to 1.5 times slower than another on CPU-bound files, and a
failing SHEET-MU retry adds minutes, so one run's figure is not a file's cost (E2E4a2, runs 48971222106, 48975597054,
48980789020: ux/elements.spec.ts 442, 647, 675 s; sheet.spec.ts 402, 236 s). Timing-based splitters weigh history
the same way (CircleCI `tests split --split-by=timings`, Knapsack Pro, pytest-split's stored durations).

--test-list format chosen (https://playwright.dev/docs/test-cli, read in playwright/lib/runner `loadTestList`): one line
per test, copied verbatim from LIST (project prefix, file:line:col, title path, separated by « › »). Playwright
ignores line and column numbers, matches each line by project, file relative to testDir and title path, so the
selection is exactly the listed tests; it is a filter, so the run order stays the config's. The lines come out in LIST
order, files grouped, for a deterministic file. Samples are seconds per spec file, rounded to 0.1, sorted keys.
Standard library only."""
import argparse
import json
import re
import statistics
import sys
from pathlib import Path

TEST_LINE = re.compile(r"^\[[^\]]+\] › ([^›]+?):\d+:\d+ › .+$")
SHARD = re.compile(r"([1-9][0-9]*)/([1-9][0-9]*)", re.ASCII)
SAMPLES = 5
TOTAL = re.compile(r"^Total: (\d+) tests? in \d+ files?$")


def die(message):
    sys.exit(f"e2e_shards: {message}")


def parse_shard(spec):
    m = SHARD.fullmatch(spec)
    if not m or int(m.group(1)) > int(m.group(2)):
        die(f"--shard must be K/N with 1 <= K <= N, not « {spec} »")
    return int(m.group(1)), int(m.group(2))


def parse_list(text):
    """The tests of a `--list` output, by spec file (first appearance order): {file: [line, ...]}."""
    files, count, footer = {}, 0, None
    for raw in text.splitlines():
        line = raw.strip()
        m = TEST_LINE.match(line)
        if m:
            files.setdefault(m.group(1), []).append(line)
            count += 1
        elif TOTAL.match(line):
            footer = int(TOTAL.match(line).group(1))
    if not count:
        die("the list holds no test")
    if footer is not None and footer != count:
        die(f"the list's footer says {footer} tests, {count} lines parsed")
    return files


def samples(value):
    return list(value) if isinstance(value, list) else [value]


def plan(files, durations, total):
    durations = {f: statistics.median(samples(v)) for f, v in durations.items()}
    known = [durations[f] for f in files if f in durations]
    fallback = statistics.median(known) if known else 1.0
    unknown = sorted(f for f in files if f not in durations)
    weight = {f: durations.get(f, fallback) for f in files}
    loads = [0.0] * total
    assigned = [[] for _ in range(total)]
    for f in sorted(files, key=lambda f: (-weight[f], f)):
        k = loads.index(min(loads))
        assigned[k].append(f)
        loads[k] += weight[f]
    return {"shards": [{"files": a, "seconds": round(s, 1)} for a, s in zip(assigned, loads)], "unknown": unknown}


def shard_lines(text, durations, k, total):
    files = parse_list(text)
    mine = set(plan(files, durations, total)["shards"][k - 1]["files"])
    return [line for f, lines in files.items() if f in mine for line in lines]


def spec_seconds(suite):
    """The summed duration of every result of every test under a report suite, in seconds."""
    ms = sum(r.get("duration", 0) for spec in suite.get("specs", []) for t in spec.get("tests", [])
             for r in t.get("results", []))
    return ms / 1000 + sum(spec_seconds(s) for s in suite.get("suites", []))


def record(report, durations):
    out = {f: samples(v) for f, v in durations.items()}
    for suite in report.get("suites", []):
        out[suite["file"]] = (out.get(suite["file"], []) + [round(spec_seconds(suite), 1)])[-SAMPLES:]
    return dict(sorted(out.items()))


def dump(durations):
    """durations.json as Biome formats it (one file per line, its samples inline), so a refresh commits as is."""
    rows = [f"  {json.dumps(f)}: {json.dumps(v)}" for f, v in durations.items()]
    return "{\n" + ",\n".join(rows) + "\n}\n" if rows else "{}\n"


def load_durations(path):
    try:
        data = json.loads(Path(path).read_text())
    except (OSError, ValueError) as e:
        die(f"cannot read durations {path}: {e}")
    def seconds(v):
        return isinstance(v, (int, float)) and not isinstance(v, bool)
    if not isinstance(data, dict) or not all(seconds(v) or (isinstance(v, list) and v and all(map(seconds, v)))
                                             for v in data.values()):
        die(f"{path} is not an object of seconds or non-empty lists of seconds")
    return data


def main(argv):
    if "--record" in argv:
        p = argparse.ArgumentParser(prog="e2e_shards.py")
        p.add_argument("--record", required=True)
        p.add_argument("--durations", required=True)
        a = p.parse_args(argv)
        path = Path(a.durations)
        old = load_durations(path) if path.exists() else {}
        try:
            report = json.loads(Path(a.record).read_text())
        except (OSError, ValueError) as e:
            die(f"cannot read report {a.record}: {e}")
        path.write_text(dump(record(report, old)))
        return 0
    p = argparse.ArgumentParser(prog="e2e_shards.py")
    sub = p.add_subparsers(dest="cmd", required=True)
    for name in ("plan", "write"):
        s = sub.add_parser(name)
        s.add_argument("--list", required=True)
        s.add_argument("--durations", required=True)
    sub.choices["plan"].add_argument("--total", type=int, required=True)
    sub.choices["write"].add_argument("--shard", required=True)
    sub.choices["write"].add_argument("--out", required=True)
    a = p.parse_args(argv)
    try:
        text = Path(a.list).read_text()
    except OSError as e:
        die(f"cannot read list {a.list}: {e}")
    durations = load_durations(a.durations)
    if a.cmd == "plan":
        if a.total < 1:
            die("--total must be at least 1")
        print(json.dumps(plan(parse_list(text), durations, a.total), indent=2))
    else:
        k, n = parse_shard(a.shard)
        Path(a.out).write_text("\n".join(shard_lines(text, durations, k, n)) + "\n")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
