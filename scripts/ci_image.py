#!/usr/bin/env python3
"""The CI image's pin and guard (block CI4a, docs/plans/2026-12-02-ci4a-ci-image.md). Stdlib only; run with `python3 -I`.

  inputs-hash   16 hex characters over the image's inputs (the Dockerfile, packages.txt, build-iproute2.sh, fetch_pinned.py);
                --rev COMMIT reads them from that commit instead of the tree
  browsers      the WebKit and Chromium revisions of the Playwright version frontend/package.json pins
  pin RUN-ID    pin the image a ci-image.yml run built: the pin file is rewritten only after the image is checked
  pinned        the pinned image reference
  check         static: the pin file, the Playwright version of the final FROM, every FROM by digest, and in ci.yml no image
                reference and no apt install (run by lint:actions)
  verify-pin    the pin's inputs equal the tree's inputs-hash (the gate and CI4b's job; never a pre-push check, because
                the commit that changes an input necessarily precedes its image)
  stale         fail when the pin is older than --days (28)

`--root DIR` (before the subcommand) names the tree; the default is the checkout this script lives in.
"""

import argparse
import datetime
import hashlib
import json
import pathlib
import re
import subprocess
import sys
import tarfile
import tempfile

REPO = "ghcr.io/oioio-space/inkwell-ci"
SOURCE_REPO = "oioio-space/inkwell"
LABEL = "io.inkwell.ci-inputs"
PIN = ".github/ci-image-pin.env"
INPUTS = (".github/ci-image/Dockerfile", ".github/ci-image/packages.txt", "scripts/netsim/build-iproute2.sh",
          "scripts/fetch_pinned.py")
REF = re.compile(re.escape(REPO) + r"@sha256:[0-9a-f]{64}")
FROM = re.compile(r"(?mi)^FROM\s+(\S+)")
WORKFLOW = ".github/workflows/ci.yml"
IMAGE_REF = re.compile(r"inkwell-ci@|sha256:[0-9a-f]{64}")
APT = re.compile(r"apt-get|apt install|install-deps|--with-deps")


def utc_today():
    """Today in UTC, the calendar GitHub dates its runs in (the gate compares CI_IMAGE_PINNED with a run's date)."""
    return datetime.datetime.now(datetime.UTC).date()


class Refused(Exception):
    """A check that failed: the message says what and where."""


def read_input(root, rel, rev=None):
    if rev:
        out = subprocess.run(["git", "-C", str(root), "show", f"{rev}:{rel}"], capture_output=True, timeout=30)
        if out.returncode:
            raise Refused(f"{rel} is not in {rev}: {out.stderr.decode().strip()}")
        return out.stdout
    try:
        return (root / rel).read_bytes()
    except OSError as e:
        raise Refused(f"cannot read {rel}: {e.strerror}") from e


def inputs_hash(root, rev=None):
    h = hashlib.sha256()
    for rel in INPUTS:
        body = read_input(root, rel, rev)
        h.update(f"{rel}\0{len(body)}\0".encode() + body)
    return h.hexdigest()[:16]


def read_pin(root, rev=None):
    """The pin file's three values, or a Refused naming what is wrong with it."""
    lines = [l for l in read_input(root, PIN, rev).decode().splitlines() if l.strip() and not l.startswith("#")]
    pin = {}
    for line in lines:
        key, sep, value = line.partition("=")
        if not sep or key in pin or key not in ("CI_IMAGE", "CI_IMAGE_INPUTS", "CI_IMAGE_PINNED"):
            raise Refused(f"{PIN}: unexpected or repeated line {line!r}; it holds CI_IMAGE, CI_IMAGE_INPUTS and CI_IMAGE_PINNED once each")
        pin[key] = value
    if len(pin) != 3:
        raise Refused(f"{PIN}: has {sorted(pin)}; it needs CI_IMAGE, CI_IMAGE_INPUTS and CI_IMAGE_PINNED")
    if not REF.fullmatch(pin["CI_IMAGE"]):
        raise Refused(f"{PIN}: CI_IMAGE is not one digest of {REPO}: {pin['CI_IMAGE']}")
    if not re.fullmatch(r"[0-9a-f]{16}", pin["CI_IMAGE_INPUTS"]):
        raise Refused(f"{PIN}: CI_IMAGE_INPUTS is not 16 hex characters: {pin['CI_IMAGE_INPUTS']}")
    try:
        datetime.date.fromisoformat(pin["CI_IMAGE_PINNED"])
    except ValueError as e:
        raise Refused(f"{PIN}: CI_IMAGE_PINNED is not a date: {pin['CI_IMAGE_PINNED']}") from e
    return pin


def playwright_version(root):
    return json.loads((root / "frontend/package.json").read_text())["devDependencies"]["@playwright/test"]


def check(root):
    problems = []
    try:
        read_pin(root)
    except Refused as e:
        problems.append(str(e))
    froms = FROM.findall("\n".join(l for l in read_input(root, INPUTS[0]).decode().splitlines() if not l.lstrip().startswith("#")))
    for f in froms:
        if not re.fullmatch(r"[\w./:-]+@sha256:[0-9a-f]{64}", f):
            problems.append(f"FROM not pinned by digest: {f}")
    pinned = playwright_version(root)
    final = re.fullmatch(r"mcr\.microsoft\.com/playwright:v(.+)-noble@sha256:[0-9a-f]{64}", froms[-1]) if froms else None
    if not final:
        problems.append(f"the final FROM is not mcr.microsoft.com/playwright:v<version>-noble by digest: {froms[-1:]}")
    elif final.group(1) != pinned:
        problems.append(f"the final FROM has Playwright {final.group(1)} but frontend/package.json pins {pinned}")
    problems += workflow_problems(root)
    if problems:
        raise Refused("\n".join(problems))


def workflow_problems(root):
    """ci.yml's code (comments aside): the pin file is the one home of the image, and the image carries the packages."""
    try:
        text = (root / WORKFLOW).read_text()
    except OSError:
        return []
    code = "\n".join(re.sub(r"(^|\s)#.*$", "", line) for line in text.splitlines())
    problems = []
    if IMAGE_REF.search(code):
        problems.append(f"{WORKFLOW} names an image digest or reference; the pin lives in {PIN}")
    if m := APT.search(code):
        problems.append(f"{WORKFLOW} installs system packages ({m.group(0)!r}): they are in the image (.github/ci-image/packages.txt)")
    return problems


def verify_pin(root):
    want, got = inputs_hash(root), read_pin(root)["CI_IMAGE_INPUTS"]
    if want != got:
        raise Refused(f"{PIN} holds CI_IMAGE_INPUTS={got} but the tree's inputs-hash is {want}: the image inputs changed "
                      f"since the pin; build a new image (scripts/candidate.sh --image) and pin it")


def stale(root, days):
    pin = read_pin(root)
    age = (utc_today() - datetime.date.fromisoformat(pin["CI_IMAGE_PINNED"])).days
    if age < 0:
        raise Refused(f"CI_IMAGE_PINNED={pin['CI_IMAGE_PINNED']} is in the future: only `ci_image.py pin` writes it")
    if age > days:
        raise Refused(f"the CI image pin is {age} days old (limit {days}): pin a fresher scheduled image "
                      f"(docs/plans/2026-12-02-ci4a-ci-image.md, « Weekly images »)")


def browsers(root):
    """(webkit, chromium) revisions from browsers.json of playwright-core at the pinned version."""
    pin = playwright_version(root)
    nm = root / "frontend/node_modules"
    candidates = [(nm / "@playwright/test").resolve().parent.parent / "playwright-core", nm / "playwright-core"]
    for core in candidates:
        try:
            if json.loads((core / "package.json").read_text())["version"] == pin:
                return revisions((core / "browsers.json").read_text())
        except (OSError, KeyError, ValueError):
            continue
    with tempfile.TemporaryDirectory(prefix="ci-image-pack-") as tmp:
        out = subprocess.run(["npm", "pack", f"playwright-core@{pin}", "--pack-destination", tmp, "--silent"],
                             capture_output=True, text=True, timeout=300)
        if out.returncode:
            raise Refused(f"npm pack playwright-core@{pin} failed: {out.stderr.strip()}")
        tgz = pathlib.Path(tmp) / out.stdout.strip().splitlines()[-1]
        with tarfile.open(tgz) as t:
            member = t.extractfile("package/browsers.json")
            return revisions(member.read().decode())


def revisions(text):
    by_name = {b["name"]: b["revision"] for b in json.loads(text)["browsers"]}
    return by_name["webkit"], by_name["chromium"]


def gh(*args):
    return subprocess.run(["gh", *args], capture_output=True, text=True, timeout=300)


def pin(root, run_id):
    """Pin the image of ci-image.yml run RUN-ID. Every check precedes the write."""
    if not re.fullmatch(r"[0-9]+", run_id):
        raise Refused(f"run id is not a number: {run_id!r}")
    with tempfile.TemporaryDirectory(prefix="ci-image-ref-") as tmp:
        out = gh("run", "download", run_id, "--repo", SOURCE_REPO, "--name", "image-ref", "--dir", tmp)
        if out.returncode:
            raise Refused(f"gh run download {run_id} (artifact image-ref) failed: {out.stderr.strip()}")
        files = [f for f in pathlib.Path(tmp).iterdir() if f.is_file()]
        if len(files) != 1:
            raise Refused(f"the image-ref artifact of run {run_id} holds {len(files)} files, expected one")
        ref = files[0].read_text().strip()
    if not REF.fullmatch(ref):
        raise Refused(f"the image of run {run_id} is not one digest of {REPO}: {ref!r}")
    out = gh("attestation", "verify", f"oci://{ref}", "--repo", SOURCE_REPO,
             "--signer-workflow", f"{SOURCE_REPO}/.github/workflows/ci-image.yml")
    if out.returncode:
        raise Refused(f"gh attestation verify {ref} failed: {out.stderr.strip()}")
    out = subprocess.run(["skopeo", "inspect", "--config", f"docker://{ref}"], capture_output=True, text=True, timeout=300)
    if out.returncode:
        raise Refused(f"skopeo inspect {ref} failed: {out.stderr.strip()}; after the first image, the package is "
                      f"private until it is made public once (Package settings, Change visibility, Public)")
    label = (json.loads(out.stdout).get("config", {}).get("Labels") or {}).get(LABEL)
    want = inputs_hash(root)
    if label != want:
        raise Refused(f"{ref} carries {LABEL}={label}, this tree's inputs-hash is {want}: the image is not built from this tree")
    (root / PIN).write_text(f"CI_IMAGE={ref}\nCI_IMAGE_INPUTS={want}\nCI_IMAGE_PINNED={utc_today().isoformat()}\n")


def main(argv):
    ap = argparse.ArgumentParser(prog="ci_image.py", description=__doc__.split("\n\n")[0])
    ap.add_argument("--root", type=pathlib.Path, default=pathlib.Path(__file__).resolve().parent.parent)
    sub = ap.add_subparsers(dest="cmd", required=True)
    sub.add_parser("inputs-hash").add_argument("--rev")
    for name in ("browsers", "pinned", "check", "verify-pin"):
        sub.add_parser(name)
    sub.add_parser("pin").add_argument("run_id")
    sub.add_parser("stale").add_argument("--days", type=int, default=28)
    a = ap.parse_args(argv)
    root = a.root.resolve()
    try:
        if a.cmd == "inputs-hash":
            print(inputs_hash(root, a.rev))
        elif a.cmd == "browsers":
            webkit, chromium = browsers(root)
            print(f"webkit {webkit}\nchromium {chromium}")
        elif a.cmd == "pinned":
            print(read_pin(root)["CI_IMAGE"])
        elif a.cmd == "pin":
            pin(root, a.run_id)
        elif a.cmd == "check":
            check(root)
        elif a.cmd == "verify-pin":
            verify_pin(root)
        else:
            stale(root, a.days)
    except Refused as e:
        print(f"ci_image.py {a.cmd}: {e}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
