"""CI4a: scripts/ci_image.py (the CI image's pin and guard) and scripts/candidate.sh --image, against fixture trees,
a stub `gh`, `skopeo` and `npm` on PATH, and a temporary repository with a bare origin and a real pre-push hook."""

import datetime
import json
import os
import pathlib
import re
import shutil
import stat
import subprocess
import tempfile
import tomllib
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent
GUARD = ROOT / "scripts" / "ci_image.py"
CANDIDATE = ROOT / "scripts" / "candidate.sh"
REPO = "ghcr.io/oioio-space/inkwell-ci"
DIGEST = "a" * 64
PIN_REF = f"{REPO}@sha256:{DIGEST}"
NEW_REF = f"{REPO}@sha256:{'b' * 64}"

DOCKERFILE = """# fixture
FROM ubuntu:noble@sha256:{u} AS iproute2
RUN apt-get update
FROM mcr.microsoft.com/playwright:v{pw}-noble@sha256:{p}
ARG CI_INPUTS
LABEL io.inkwell.ci-inputs=$CI_INPUTS
USER pwuser
"""
FILES = {
    ".github/ci-image/packages.txt": "libgtk-4-dev\nsudo\n",
    ".github/ci-image/grype.yaml": "only-fixed: true\nfail-on-severity: high\n",
    "scripts/netsim/build-iproute2.sh": "#!/usr/bin/env bash\necho build\n",
    "scripts/fetch_pinned.py": "# fetch\n",
    "scripts/ci-image-smoke.sh": "#!/usr/bin/env bash\n",
    "frontend/package.json": '{"devDependencies": {"@playwright/test": "1.64.1"}}\n',
}
BROWSERS = {"browsers": [{"name": "chromium", "revision": "1217"}, {"name": "webkit", "revision": "2272"},
                         {"name": "firefox", "revision": "1500"}]}


def utc_today():
    return datetime.datetime.now(datetime.UTC).date()


def run(*args, cwd=None, env=None, **kw):
    return subprocess.run(args, cwd=cwd, env=env, capture_output=True, text=True, timeout=60, **kw)


def write_exe(path, body):
    path.write_text(body)
    path.chmod(path.stat().st_mode | stat.S_IEXEC)


class Tree(unittest.TestCase):
    """A fixture tree that conforms: every FROM pinned, the version equal, a pin file of one image and the right inputs."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="inkwell-ci-image-")
        self.addCleanup(tmp.cleanup)
        self.tmp = pathlib.Path(tmp.name)
        self.tree = self.tmp / "tree"
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        self.log = self.tmp / "calls.log"
        self.log.touch()
        self.env = dict(os.environ, PATH=f"{self.bin}:{os.environ['PATH']}", FAKE_LOG=str(self.log),
                        GIT_AUTHOR_NAME="t", GIT_AUTHOR_EMAIL="t@example.invalid", GIT_COMMITTER_NAME="t",
                        GIT_COMMITTER_EMAIL="t@example.invalid", GIT_CONFIG_GLOBAL="/dev/null")
        self.write_tree(self.tree)

    def write_tree(self, tree, pw="1.64.1", pin_age=1):
        for name, body in {**FILES, ".github/ci-image/Dockerfile": DOCKERFILE.format(u="1" * 64, p="2" * 64, pw=pw)}.items():
            f = tree / name
            f.parent.mkdir(parents=True, exist_ok=True)
            f.write_text(body)
        (tree / "scripts").mkdir(exist_ok=True)
        shutil.copy(GUARD, tree / "scripts/ci_image.py")
        self.write_pin(tree, PIN_REF, self.inputs(tree), pin_age)

    def write_pin(self, tree, ref, inputs, age_days=1):
        day = (utc_today() - datetime.timedelta(days=age_days)).isoformat()
        (tree / ".github/ci-image-pin.env").write_text(f"CI_IMAGE={ref}\nCI_IMAGE_INPUTS={inputs}\nCI_IMAGE_PINNED={day}\n")

    def guard(self, *args, tree=None):
        tree = tree or self.tree
        return run("python3", "-I", str(GUARD), "--root", str(tree), *args, env=self.env)

    def inputs(self, tree=None):
        out = self.guard("inputs-hash", tree=tree or self.tree)
        self.assertEqual(out.returncode, 0, out.stderr)
        return out.stdout.strip()

    def edit(self, rel, old, new, tree=None):
        f = (tree or self.tree) / rel
        text = f.read_text()
        self.assertIn(old, text)
        f.write_text(text.replace(old, new, 1))

    def stub(self, name, body):
        write_exe(self.bin / name, "#!/usr/bin/env bash\n" + body)

    def calls(self):
        return self.log.read_text().splitlines()

    def stub_registry(self, ref=NEW_REF, verify_rc=0, label=None):
        label = label if label is not None else self.inputs()
        self.stub("gh", f'''echo "gh $*" >> "$FAKE_LOG"
if [[ $1 == run && $2 == download ]]; then
  dir=; while [[ $# -gt 0 ]]; do [[ $1 == --dir ]] && dir=$2; shift; done
  echo '{ref}' > "$dir/image-ref.txt"; exit 0
fi
if [[ $1 == attestation && $2 == verify ]]; then exit {verify_rc}; fi
echo "unexpected gh $*" >&2; exit 9''')
        self.stub("skopeo", f'''echo "skopeo $*" >> "$FAKE_LOG"
[[ -z ${{STUB_SKOPEO_RC:-}} ]] || exit "$STUB_SKOPEO_RC"
echo '{{"config": {{"Labels": {{"io.inkwell.ci-inputs": "{label}"}}}}}}\'''')


class Guard(Tree):
    def test_ci4a_check_accepts_a_conforming_tree(self):
        """rule: a tree that follows the plan passes the static check."""
        out = self.guard("check")
        self.assertEqual(out.returncode, 0, out.stderr)

    def test_ci4a_check_is_static(self):
        """rule: check never compares the pin with the inputs (verify-pin does), so an input edit still pushes."""
        self.edit(".github/ci-image/packages.txt", "sudo", "sudo\njq")
        self.assertEqual(self.guard("check").returncode, 0)
        self.assertNotEqual(self.guard("verify-pin").returncode, 0)

    def test_ci4a_playwright_version_must_match(self):
        """rule: the image's Playwright is the one frontend/package.json pins."""
        self.edit("frontend/package.json", "1.64.1", "1.65.0")
        out = self.guard("check")
        self.assertNotEqual(out.returncode, 0)
        self.assertIn("1.64.1", out.stderr)
        self.assertIn("1.65.0", out.stderr)

    def test_ci4a_every_from_pinned_by_digest(self):
        """rule: a tag-only FROM, in any stage, is refused."""
        for i, (old, new) in enumerate(((f"ubuntu:noble@sha256:{'1' * 64}", "ubuntu:noble"),
                                        (f"noble@sha256:{'2' * 64}", "noble"))):
            with self.subTest(new=new):
                tree = self.tmp / f"t{i}"
                self.write_tree(tree)
                self.edit(".github/ci-image/Dockerfile", old, new, tree)
                out = self.guard("check", tree=tree)
                self.assertNotEqual(out.returncode, 0)
                self.assertIn("digest", out.stderr)

    def test_ci4a_pin_file_is_one_digest_of_the_repository(self):
        """rule: the pin is exactly three lines naming one digest of ghcr.io/oioio-space/inkwell-ci."""
        good_inputs = self.inputs()
        day = utc_today().isoformat()
        bad = {
            "a tag": f"CI_IMAGE={REPO}:latest\nCI_IMAGE_INPUTS={good_inputs}\nCI_IMAGE_PINNED={day}\n",
            "two images": f"CI_IMAGE={PIN_REF}\nCI_IMAGE={NEW_REF}\nCI_IMAGE_INPUTS={good_inputs}\nCI_IMAGE_PINNED={day}\n",
            "another registry": f"CI_IMAGE=ghcr.io/someone/else@sha256:{DIGEST}\nCI_IMAGE_INPUTS={good_inputs}\nCI_IMAGE_PINNED={day}\n",
            "a missing line": f"CI_IMAGE={PIN_REF}\nCI_IMAGE_INPUTS={good_inputs}\n",
        }
        for why, text in bad.items():
            with self.subTest(why):
                (self.tree / ".github/ci-image-pin.env").write_text(text)
                out = self.guard("check")
                self.assertNotEqual(out.returncode, 0, why)
                self.assertIn("ci_image.py check: .github/ci-image-pin.env", out.stderr)
                self.assertNotIn("Traceback", out.stderr)

    def test_ci4a_verify_pin_matches_inputs(self):
        """rule: verify-pin fails when CI_IMAGE_INPUTS differs from the tree's inputs-hash, passes when equal."""
        self.assertEqual(self.guard("verify-pin").returncode, 0)
        self.edit(".github/ci-image/Dockerfile", "RUN apt-get update", "RUN apt-get update && true")
        out = self.guard("verify-pin")
        self.assertNotEqual(out.returncode, 0)
        self.assertIn(self.inputs(), out.stderr)

    def test_ci4a_inputs_hash_follows_each_input_only(self):
        """rule: the four inputs change the hash; the pin file, grype.yaml and any other file do not."""
        base = self.inputs()
        for rel in (".github/ci-image/Dockerfile", ".github/ci-image/packages.txt", "scripts/netsim/build-iproute2.sh",
                    "scripts/fetch_pinned.py"):
            with self.subTest(rel):
                f = self.tree / rel
                before = f.read_text()
                f.write_text(before + "\n# edit\n")
                self.assertNotEqual(self.inputs(), base)
                f.write_text(before)
        self.assertEqual(self.inputs(), base)
        for rel in (".github/ci-image-pin.env", ".github/ci-image/grype.yaml", "scripts/ci-image-smoke.sh"):
            with self.subTest(rel):
                f = self.tree / rel
                f.write_text(f.read_text() + "\n# edit\n")
                self.assertEqual(self.inputs(), base)

    def test_ci4a_browsers_reads_the_pinned_revisions(self):
        """rule: browsers reads node_modules at the pinned version; another version asks npm pack for the pinned one."""
        core = self.tree / "frontend/node_modules/playwright-core"
        core.mkdir(parents=True)
        (core / "package.json").write_text('{"version": "1.64.1"}')
        (core / "browsers.json").write_text(json.dumps(BROWSERS))
        out = self.guard("browsers")
        self.assertEqual(out.returncode, 0, out.stderr)
        self.assertEqual(out.stdout.split(), ["webkit", "2272", "chromium", "1217"])
        self.assertEqual(self.calls(), [])
        (core / "package.json").write_text('{"version": "1.60.0"}')
        packed = {"browsers": [{"name": "chromium", "revision": "9001"}, {"name": "webkit", "revision": "9002"}]}
        self.stub("npm", f'''echo "npm $*" >> "$FAKE_LOG"
dest=; while [[ $# -gt 0 ]]; do [[ $1 == --pack-destination ]] && dest=$2; shift; done
mkdir -p "$dest/package" && echo '{json.dumps(packed)}' > "$dest/package/browsers.json"
tar -czf "$dest/playwright-core-1.64.1.tgz" -C "$dest" package; echo playwright-core-1.64.1.tgz''')
        out = self.guard("browsers")
        self.assertEqual(out.returncode, 0, out.stderr)
        self.assertEqual(out.stdout.split(), ["webkit", "9002", "chromium", "9001"])
        self.assertIn("playwright-core@1.64.1", self.calls()[0])

    # -- pin <run-id> ---------------------------------------------------------------------------------------------

    def test_ci4a_pin_verifies_before_rewriting(self):
        """rule: the attestation is verified before the pin file is touched; ok writes the three lines, dated today."""
        pin = self.tree / ".github/ci-image-pin.env"
        before = pin.read_bytes()
        self.stub_registry(verify_rc=1)
        out = self.guard("pin", "77")
        self.assertNotEqual(out.returncode, 0)
        self.assertEqual(pin.read_bytes(), before)
        self.stub_registry()
        out = self.guard("pin", "77")
        self.assertEqual(out.returncode, 0, out.stderr)
        self.assertEqual(pin.read_text().splitlines(),
                         [f"CI_IMAGE={NEW_REF}", f"CI_IMAGE_INPUTS={self.inputs()}",
                          f"CI_IMAGE_PINNED={utc_today().isoformat()}"])
        self.assertEqual(self.guard("pinned").stdout.strip(), NEW_REF)
        self.assertIn(f"gh attestation verify oci://{NEW_REF} --repo oioio-space/inkwell "
                      "--signer-workflow oioio-space/inkwell/.github/workflows/ci-image.yml", self.calls())

    def test_ci4a_pin_refuses_another_repository(self):
        """rule: an image-ref outside ghcr.io/oioio-space/inkwell-ci is refused before the attestation check runs."""
        pin = self.tree / ".github/ci-image-pin.env"
        before = pin.read_bytes()
        self.stub_registry(ref=f"ghcr.io/someone/else@sha256:{'c' * 64}")
        out = self.guard("pin", "77")
        self.assertNotEqual(out.returncode, 0)
        self.assertEqual(pin.read_bytes(), before)
        self.assertFalse(any(c.startswith("gh attestation") or c.startswith("skopeo") for c in self.calls()), self.calls())

    def test_ci4a_pin_refuses_a_label_other_than_the_inputs(self):
        """rule: the image's io.inkwell.ci-inputs label must equal the tree's inputs-hash; else the pin stays."""
        pin = self.tree / ".github/ci-image-pin.env"
        before = pin.read_bytes()
        self.stub_registry(label="0" * 16)
        out = self.guard("pin", "77")
        self.assertNotEqual(out.returncode, 0)
        self.assertIn("io.inkwell.ci-inputs", out.stderr)
        self.assertEqual(pin.read_bytes(), before)

    def test_ci4a_stale_pin_fails_after_28_days(self):
        """rule: in a shallow clone, a pin of 29 days fails naming the age; 28 and 27 days pass; a future date fails."""
        for age, ok in ((29, False), (28, True), (27, True), (-1, False)):
            with self.subTest(age=age):
                src = self.tmp / f"src{age}"
                self.write_tree(src, pin_age=age)
                git = ["git", "-C", str(src), "-c", "user.name=t", "-c", "user.email=t@example.invalid"]
                run("git", "init", "-q", "-b", "main", str(src))
                run(*git, "add", "-A")
                run(*git, "commit", "-q", "-m", "c")
                clone = self.tmp / f"clone{age}"
                out = run("git", "clone", "-q", "--depth", "1", f"file://{src}", str(clone))
                self.assertEqual(out.returncode, 0, out.stderr)
                out = self.guard("stale", tree=clone)
                self.assertEqual(out.returncode == 0, ok, out.stderr)
                if not ok:
                    self.assertIn("in the future" if age < 0 else f"{age} days", out.stderr)

    def write_workflow(self, body):
        f = self.tree / ".github/workflows/ci.yml"
        f.parent.mkdir(parents=True, exist_ok=True)
        f.write_text(body)

    def test_ci4b_no_apt_in_ci_workflow_code(self):
        """rule: ci.yml installs nothing with apt (the image carries the packages); a comment may name apt."""
        self.write_workflow("jobs:\n  a:\n    steps:\n      # apt-get install is what the image replaced\n      - run: echo ok\n")
        self.assertEqual(self.guard("check").returncode, 0)
        for line in ("sudo apt-get install -y x", "sudo apt install x", "npx playwright install-deps webkit",
                     "npx playwright install --with-deps webkit"):
            with self.subTest(line=line):
                self.write_workflow(f"jobs:\n  a:\n    steps:\n      - run: {line}\n")
                out = self.guard("check")
                self.assertNotEqual(out.returncode, 0)
                self.assertIn("system packages", out.stderr)

    def test_ci4b_no_image_reference_in_ci_workflow(self):
        """rule: the pin file is the one home of the image: ci.yml code names no digest and no inkwell-ci@ reference."""
        self.write_workflow("jobs:\n  a:\n    steps:\n      # the image is ghcr.io/x/inkwell-ci@sha256:abc, pinned elsewhere\n      - run: echo ok\n")
        self.assertEqual(self.guard("check").returncode, 0)
        for line in (f"image: {PIN_REF}", "image: ghcr.io/oioio-space/inkwell-ci@latest", f"image: x@sha256:{'c' * 64}"):
            with self.subTest(line=line):
                self.write_workflow(f"jobs:\n  a:\n    container:\n      {line}\n")
                out = self.guard("check")
                self.assertNotEqual(out.returncode, 0)
                self.assertIn("image", out.stderr)


class CandidateImage(Tree):
    """scripts/candidate.sh --image, in a temporary repository with a bare origin and a real pre-push hook."""

    def setUp(self):
        super().setUp()
        origin = self.tmp / "origin.git"
        self.repo = self.tree
        run("git", "init", "-q", "--bare", str(origin))
        run("git", "init", "-q", "-b", "main", str(self.repo))
        (self.repo / ".github/workflows").mkdir(parents=True, exist_ok=True)
        (self.repo / ".github/workflows/ci.yml").write_text(
            "concurrency:\n  group: ${{ github.workflow }}-${{ github.ref }}\n  cancel-in-progress: true\n")
        shutil.copy(CANDIDATE, self.repo / "scripts/candidate.sh")
        shutil.copy(CANDIDATE.with_name("objective_row.py"), self.repo / "scripts/objective_row.py")
        # The pin names an old image whose inputs differ from the tree's: an image is due.
        self.write_pin(self.repo, PIN_REF, "0" * 16)
        self.git("add", "-A")
        self.git("commit", "-q", "-m", "c")
        self.git("remote", "add", "origin", str(origin))
        hook = self.repo / ".git/hooks/pre-push"
        write_exe(hook, '#!/usr/bin/env bash\necho "hook ran" >> "$FAKE_LOG"\n')
        self.stub("push", 'echo "push $*" >> "$FAKE_LOG"\nexec git push -q "$@"')
        self.stub_registry()
        # Like gh 2.103 and GitHub on 2026-12-02: `workflow run` answers the created run's URL; `run list --workflow
        # ci-image.yml` answers 404 (the workflow is not on the default branch yet) and --branch or --event lists lag
        # (empty); the unfiltered list has another head's run 1, then the pushed head's ci-image push run 4242. gh
        # applies --jq: the stub knows the one filter that selects 4242 alone.
        self.stub("gh", rf'''echo "gh $*" >> "$FAKE_LOG"
if [[ $1 == run && $2 == list ]]; then
  [[ " $* " != *" --workflow ci-image.yml "* ]] || {{ echo "HTTP 404: workflow ci-image.yml not found on the default branch" >&2; exit 1; }}
  [[ " $* " != *" --branch "* && " $* " != *" --event "* ]] || exit 0
  head=$(sed -n 's/^push origin \([0-9a-f]*\):.*/\1/p' "$FAKE_LOG" | head -n 1)
  [[ -z ${{STUB_NO_RUN:-}} && -n $head ]] || exit 0
  if [[ $* == *".headSha == \"$head\" and .event == \"push\" and .workflowName == \"ci-image\""* ]]; then
    echo 4242
  else
    printf '1\n4242\n'
  fi
  exit 0
fi
if [[ $1 == run && $2 == watch ]]; then [[ " $* " != *" --exit-status "* ]] || exit "${{STUB_WATCH_RC:-0}}"; exit 0; fi
if [[ $1 == workflow && $2 == run ]]; then echo "https://github.com/o/r/actions/runs/5151"; exit 0; fi
if [[ $1 == run && $2 == download ]]; then
  dir=; while [[ $# -gt 0 ]]; do [[ $1 == --dir ]] && dir=$2; shift; done
  echo '{NEW_REF}' > "$dir/image-ref.txt"; exit 0
fi
if [[ $1 == attestation && $2 == verify ]]; then exit 0; fi
echo "unexpected gh $*" >&2; exit 9''')
        self.env.update(CANDIDATE_PUSH=str(self.bin / "push"), CI_IMAGE_WAIT_S="3")

    def git(self, *args):
        out = run("git", "-C", str(self.repo), "-c", "user.name=t", "-c", "user.email=t@example.invalid", *args, env=self.env)
        self.assertEqual(out.returncode, 0, out.stderr)
        return out.stdout.strip()

    def candidate(self, *args, extra=None):
        return run("bash", "scripts/candidate.sh", "--image", *args, cwd=self.repo, env={**self.env, **(extra or {})})

    def test_ci4a_candidate_image_pins_then_dispatches(self):
        """rule: push, wait for the head's image run, pin, pin commit, push, then dispatch ci.yml, in that order."""
        head = self.git("rev-parse", "HEAD")
        out = self.candidate("x")
        self.assertEqual(out.returncode, 0, out.stderr)
        kinds = []
        for c in self.calls():
            for key, kind in (("push ", "push"), ("hook ran", "hook"), ("gh run list", "wait"),
                              ("gh run watch", "watch"), ("gh run download", "download"),
                              ("gh attestation verify", "verify"), ("gh workflow run ci.yml", "dispatch")):
                if c.startswith(key) and (not kinds or kinds[-1] != kind):
                    kinds.append(kind)
        self.assertEqual(kinds, ["push", "hook", "wait", "watch", "download", "verify", "push", "hook", "dispatch"], self.calls())
        pushes = [c for c in self.calls() if c.startswith("push ")]
        self.assertIn(f"{head}:refs/heads/candidate/x", pushes[0])
        pin_commit = pushes[1].split()[-1].split(":")[0]
        self.assertEqual(self.git("rev-parse", f"{pin_commit}^"), head)
        self.assertEqual(self.git("show", f"{pin_commit}:.github/ci-image-pin.env").splitlines()[0], f"CI_IMAGE={NEW_REF}")
        self.assertIn(f"CI_IMAGE={NEW_REF}", (self.repo / ".github/ci-image-pin.env").read_text())
        self.assertEqual(self.git("ls-remote", "origin", "refs/heads/candidate/x").split()[0], pin_commit)
        self.assertEqual(out.stdout.splitlines(), ["image: 4242", "run: 5151"])

    def test_ci4a_candidate_image_refuses_an_unchanged_image(self):
        """rule: inputs-hash equal to the pinned CI_IMAGE_INPUTS: refused before any push, naming plain candidate.sh."""
        self.write_pin(self.repo, PIN_REF, self.inputs(self.repo))
        self.git("commit", "-q", "-am", "pin")
        out = self.candidate("x")
        self.assertNotEqual(out.returncode, 0)
        self.assertIn("scripts/candidate.sh", out.stderr)
        self.assertEqual(self.calls(), [])

    def test_ci4a_candidate_image_fails_when_no_run_appears(self):
        """rule: no ci-image.yml run for the head within CI_IMAGE_WAIT_S: a failure naming the head, no dispatch."""
        head = self.git("rev-parse", "HEAD")
        out = self.candidate("x", extra={"STUB_NO_RUN": "1", "CI_IMAGE_WAIT_S": "2"})
        self.assertNotEqual(out.returncode, 0)
        self.assertIn(f"no ci-image.yml run for the head {head[:12]}", out.stderr)
        self.assertFalse(any(c.startswith(("gh run watch", "gh run download", "gh workflow run")) for c in self.calls()),
                         self.calls())

    def test_ci4a_candidate_image_first_push_runs_the_pre_push_hook(self):
        """rule: the first push goes through the real pre-push hook; no call uses --no-verify."""
        out = self.candidate("x")
        self.assertEqual(out.returncode, 0, out.stderr)
        calls = self.calls()
        self.assertEqual(calls[:2][1], "hook ran", calls)
        self.assertTrue(calls[0].startswith("push "))
        self.assertFalse(any("--no-verify" in c for c in calls))
        self.assertNotIn("--no-verify", CANDIDATE.read_text())

    def test_ci4a_candidate_image_stops_when_the_image_run_fails(self):
        """rule: a failed image run stops the round trip: no pin, no pin commit, no dispatch."""
        pin = (self.repo / ".github/ci-image-pin.env").read_bytes()
        out = self.candidate("x", extra={"STUB_WATCH_RC": "1"})
        self.assertNotEqual(out.returncode, 0)
        self.assertIn("the image run 4242 failed", out.stderr)
        self.assertEqual((self.repo / ".github/ci-image-pin.env").read_bytes(), pin)
        self.assertEqual(sum(c.startswith("push ") for c in self.calls()), 1, self.calls())
        self.assertFalse(any(c.startswith(("gh run download", "gh workflow run")) for c in self.calls()), self.calls())

    def test_ci4a_candidate_image_refuses_a_tree_other_than_the_commit(self):
        """rule: the pin is written in the worktree, so its image inputs must be the commit's: else refused, no push."""
        self.edit(".github/ci-image/packages.txt", "sudo", "sudo\njq", tree=self.repo)
        out = self.candidate("x")
        self.assertNotEqual(out.returncode, 0)
        self.assertIn("worktree's image inputs differ", out.stderr)
        self.assertEqual(self.calls(), [])

    def test_ci4a_candidate_image_resumes_after_a_failed_pin(self):
        """rule: rerun after a failed pin (the first image's package still private), it resumes without pushing the
        commit again; once the pin commit is on the branch, a rerun is refused before any push."""
        pin = (self.repo / ".github/ci-image-pin.env").read_bytes()
        out = self.candidate("x", extra={"STUB_SKOPEO_RC": "1"})
        self.assertNotEqual(out.returncode, 0)
        self.assertIn("run the same command again", out.stderr)
        self.assertEqual((self.repo / ".github/ci-image-pin.env").read_bytes(), pin)
        self.assertEqual(sum(c.startswith("push ") for c in self.calls()), 1, self.calls())
        out = self.candidate("x")
        self.assertEqual(out.returncode, 0, out.stderr)
        self.assertIn("resuming", out.stderr)
        self.assertEqual(out.stdout.splitlines(), ["image: 4242", "run: 5151"])
        pushes = [c for c in self.calls() if c.startswith("push ")]
        self.assertEqual(len(pushes), 2, self.calls())
        self.assertEqual(self.git("rev-parse", f"{pushes[1].split()[-1].split(':')[0]}^"), self.git("rev-parse", "HEAD"))
        out = self.candidate("x")
        self.assertNotEqual(out.returncode, 0)
        self.assertIn("already exists", out.stderr)
        self.assertEqual(sum(c.startswith("push ") for c in self.calls()), 2, self.calls())


# SF1-5. What reaches the sidecar fetch: the fetcher itself, a mise task (through `depends` or a nested `mise run`), a
# repository script named by path (followed through every script it names), or a tool that runs the hooks of its config
# file (goreleaser runs .goreleaser.yaml's `before.hooks`: desktop-pkg's `mise run pkg:build` reaches
# scripts/pkg/prebuild.sh, which runs `mise run sidecar:fetch`). A comment runs nothing, and neither does a
# name quoted in backticks, the repository's form for a mention in a message or a docstring (scripts/pkgtest/run.sh:
# « run `mise run pkg:build` … first »).
FETCHER = re.compile(r"(?<!`)go run (?:-\S+ )*(?:\./)?cmd/sidecar-fetch\b")
MISE_RUN = re.compile(r"""(?<![`\\])mise run (?:-[\w-]+ )*([\w:.-]+)|["']mise["'],\s*["']run["'],\s*(?:["']-[\w-]+["'],\s*)*["']([\w:.-]+)["']""")
SCRIPT = re.compile(r"(?<![\w.`-])(?:\./)?(scripts/[\w./-]+\.(?:sh|py|mjs))")
TOOL_CONFIG = {"goreleaser": ".goreleaser.yaml"}
SIDECAR_CACHE_PATH = "internal/sidecar/bin/**/*.gz"


def uncommented(text):
    """text without its comments (shell, YAML, TOML, Python): whole lines, and from a ` #` to the end of a line."""
    return re.sub(r"(?m)[ \t]+#.*$", "", re.sub(r"(?m)^\s*#.*\n?", "", text))


class FetchReach:
    """Whether a piece of a workflow, a mise task or a repository file reaches the sidecar fetch (SF1-5)."""

    def __init__(self, root, mise):
        self.root = pathlib.Path(root)
        self.tasks = mise.get("tasks", {})
        self.memo = {}

    def calls(self, text):
        """(position, node) of each thing text runs: ("task", name) or ("file", repository path), plus ("fetch", "")
        for the fetcher itself."""
        text = uncommented(text)
        found = [(m.start(), ("fetch", "")) for m in FETCHER.finditer(text)]
        found += [(m.start(), ("task", m[1] or m[2])) for m in MISE_RUN.finditer(text)]
        found += [(m.start(), ("file", m[1])) for m in SCRIPT.finditer(text)]
        found += [(m.start(), ("file", conf)) for tool, conf in TOOL_CONFIG.items()
                  for m in re.finditer(rf"(?<![\w.-]){tool}\b(?![.-])", text)]
        return sorted(found)

    def node_text(self, node):
        kind, name = node
        if kind == "task":
            task = self.tasks.get(name, {})
            runs = task.get("run", [])
            runs = [runs] if isinstance(runs, str) else runs
            deps = " ".join(f"mise run {d.split()[0]}" for d in task.get("depends", []))
            return "\n".join([deps, *runs])
        path = self.root / name
        return path.read_text(errors="replace") if path.is_file() else ""

    def reaches(self, node):
        if node[0] == "fetch":
            return True
        if node not in self.memo:
            self.memo[node] = False  # a cycle reaches nothing new
            self.memo[node] = any(self.reaches(n) for _, n in self.calls(self.node_text(node)))
        return self.memo[node]

    def first_fetch(self, text):
        """Position in text of the first call that reaches the fetch, or None."""
        return next((pos for pos, node in self.calls(text) if self.reaches(node)), None)


# A job whose text reaches the fetch only under a condition it does not meet, each with the condition the test checks.
NO_FETCH = {
    # scripts/pkgtest/run.sh rebuilds the packages (scripts/pkg/build.sh) only with PKG_SIGN=1, and the job checks out
    # scripts/pkgtest alone: no mise.toml, no cmd/sidecar-fetch.
    "desktop-install": lambda job: "PKG_SIGN" not in job and "sparse-checkout: scripts/pkgtest\n" in job,
}

CACHE_STEP = re.compile(r"\n\s+- name: Cache the sidecar binaries\n\s+uses: actions/cache@[^\n]*\n\s+with:\n\s+path: \|\n"
                        r"((?:\s+[^\s:][^\n]*\n)+?)\s+key: (sidecars-[^\n]*hashFiles\('internal/sidecar/manifest\.json'\)[^\n]*)")


def workflow_jobs(workflow):
    """(name, text) of each job of a workflow."""
    jobs = re.split(r"\n(?=  [\w-]+:\n)", workflow.split("\njobs:\n", 1)[1])
    return [(job.split(":", 1)[0].strip(), job) for job in jobs]


def jobs_missing_sidecar_cache(workflow, reach):
    """Jobs that reach the sidecar fetch without restoring the sidecar cache before it, in the one form that restores
    in host and container jobs alike: the workspace path internal/sidecar/bin/**/*.gz alone (a `~` path is stored
    relative to the workspace, so a container job, whose workspace and HOME differ, cannot restore it: main run
    51129591782, job `ci`)."""
    missing = []
    for name, job in workflow_jobs(workflow):
        job = uncommented(job)  # positions of the calls and of the cache step in the same text
        first = reach.first_fetch(job)
        if first is None or name in NO_FETCH and NO_FETCH[name](job):
            continue
        cache = CACHE_STEP.search(job)
        paths = cache and [line.strip() for line in cache[1].splitlines() if line.strip()]
        if not cache or cache.start() > first or paths != [SIDECAR_CACHE_PATH]:
            missing.append(name)
    return missing


class SidecarCache(unittest.TestCase):
    """SF1-5: every job of ci.yml that fetches the pinned sidecars restores them from the cache first, so a run needs
    the network for them only when internal/sidecar/manifest.json changes (main run 51129591782: netsim alone had no
    cache and failed on a reset download). Scope: ci.yml only; release.yml restores no cache by design (a release
    builds from nothing, and relies on the fetch's retry), sandbox-probe.yml is run by hand."""

    def reach(self, root=ROOT, mise=None):
        return FetchReach(root, mise if mise is not None else tomllib.loads((root / "mise.toml").read_text()))

    def ci(self):
        return (ROOT / ".github" / "workflows" / "ci.yml").read_text()

    def test_sf1_every_fetching_job_restores_the_sidecar_cache(self):
        reach = self.reach()
        self.assertTrue(reach.reaches(("task", "e2e:netsim")))
        self.assertEqual(jobs_missing_sidecar_cache(self.ci(), reach), [])

    def test_sf1_the_fetching_jobs_are_the_cached_jobs(self):
        reach, jobs = self.reach(), workflow_jobs(self.ci())
        fetching = sorted(name for name, job in jobs if reach.first_fetch(job) is not None)
        cached = sorted(name for name, job in jobs if CACHE_STEP.search(job))
        self.assertEqual(sorted(set(fetching) - set(NO_FETCH)), cached)
        for name, holds in NO_FETCH.items():
            with self.subTest(exempt=name):
                self.assertIn(name, fetching, "an exemption for a job that no longer reaches the fetch")
                self.assertTrue(holds(dict(jobs)[name]), "the condition that exempts the job no longer holds")
        self.assertTrue({"desktop-pkg", "desktop-walk", "netsim"} <= set(fetching), fetching)

    def test_sf1_removing_any_cache_step_is_seen(self):
        """Opus review, finding 7: each of the cache steps, deleted in memory, leaves its job flagged."""
        workflow = self.ci()
        steps = list(CACHE_STEP.finditer(workflow))
        self.assertGreaterEqual(len(steps), 8)
        for step in steps:
            job = workflow_jobs(workflow[:step.start()])[-1][0]
            cut = workflow[:step.start()] + workflow[step.end():]
            with self.subTest(job=job):
                self.assertIn(job, jobs_missing_sidecar_cache(cut, self.reach()))

    def test_sf1_a_cache_with_a_home_path_is_refused(self):
        """Opus review, finding 8: a `~` path half-restores in a container job; only the workspace path is allowed."""
        workflow = self.ci().replace("            internal/sidecar/bin/**/*.gz\n",
                                     "            internal/sidecar/bin/**/*.gz\n            ~/.cache/inkwell/sidecar-dl\n", 1)
        self.assertEqual(len(jobs_missing_sidecar_cache(workflow, self.reach())), 1)

    def fixture(self, files, tasks, steps):
        tmp = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, tmp)
        for name, text in files.items():
            (tmp / name).parent.mkdir(parents=True, exist_ok=True)
            (tmp / name).write_text(text)
        workflow = "on: push\njobs:\n  j:\n    steps:\n" + "".join(f"      - run: {s}\n" for s in steps)
        return jobs_missing_sidecar_cache(workflow, FetchReach(tmp, {"tasks": tasks}))

    def test_sf1_the_check_follows_tasks_and_scripts(self):
        fetch = {"sidecar:fetch": {"run": "go run ./cmd/sidecar-fetch"}}
        cases = {
            "a task's dependency": ({}, {**fetch, "e2e": {"depends": ["sidecar:fetch"]}}, ["mise run e2e"]),
            "the fetcher run directly": ({}, {}, ["go run ./cmd/sidecar-fetch"]),
            "a script named by a step": ({"scripts/a.sh": "mise run sidecar:fetch\n"}, fetch, ["bash scripts/a.sh"]),
            "a script named by a task": ({"scripts/b.sh": "go run ./cmd/sidecar-fetch\n"}, {"t": {"run": "./scripts/b.sh"}},
                                         ["mise run t"]),
            "a Python script's subprocess": ({"scripts/c.py": 'subprocess.run(["mise", "run", "sidecar:fetch"])\n'}, fetch,
                                             ["python3 -I scripts/c.py"]),
            "goreleaser's hook (desktop-pkg)": ({"scripts/pkg/build.sh": "exec goreleaser release\n",
                                                 ".goreleaser.yaml": "before:\n  hooks:\n    - ./scripts/pkg/pre.sh\n",
                                                 "scripts/pkg/pre.sh": "mise run sidecar:fetch\n"},
                                                {**fetch, "pkg:build": {"run": "./scripts/pkg/build.sh"}}, ["mise run pkg:build"]),
            "a nested mise run in a script (desktop-walk)": ({"scripts/w.sh": "x=1 mise run e2e:build\n"},
                                                             {**fetch, "e2e:build": {"depends": ["sidecar:fetch"]}},
                                                             ["bash scripts/w.sh --native-only"]),
        }
        for name, (files, tasks, steps) in cases.items():
            with self.subTest(name):
                self.assertEqual(self.fixture(files, tasks, steps), ["j"])

    def test_sf1_what_runs_nothing_is_not_a_fetch(self):
        cases = {
            "a commented step": ({}, {"sidecar:fetch": {}}, ["echo  # mise run sidecar:fetch"]),
            "a commented line in a script": ({"scripts/a.sh": "# mise run sidecar:fetch\necho\n"}, {}, ["bash scripts/a.sh"]),
            "a task that does not fetch": ({}, {"lint": {"run": "golangci-lint run"}}, ["mise run lint"]),
            "a script that names no fetch": ({"scripts/d.sh": "echo scripts/e.sh\n"}, {}, ["bash scripts/d.sh"]),
            "a script calling itself": ({"scripts/f.sh": "bash scripts/f.sh\n"}, {}, ["bash scripts/f.sh"]),
            "a missing script": ({}, {}, ["bash scripts/missing.sh"]),
            "goreleaser named as a word of a path": ({".goreleaser.yaml": "x: ./cmd/sidecar-fetch\n"}, {},
                                                     ["cat .goreleaser.yaml"]),
            "a script named in backticks (a docstring's mention, formal_cache.py of gate.py)": (
                {"scripts/m.py": '"""`scripts/g.py` sets it."""\n',
                 "scripts/g.py": 'subprocess.run(["mise", "run", "sidecar:fetch"])\n'},
                {"sidecar:fetch": {"run": "go run ./cmd/sidecar-fetch"}}, ["python3 scripts/m.py"]),
        }
        for name, (files, tasks, steps) in cases.items():
            with self.subTest(name):
                self.assertEqual(self.fixture(files, tasks, steps), [])

    def test_sf1_the_cache_must_come_first_in_its_one_form(self):
        cache = ("      - name: Cache the sidecar binaries\n        uses: actions/cache@abc # v6\n        with:\n"
                 "          path: |\n{paths}          key: sidecars-x-${{{{ hashFiles('internal/sidecar/manifest.json') }}}}\n")
        run = "      - run: mise run sidecar:fetch\n"
        reach = FetchReach(ROOT, {"tasks": {"sidecar:fetch": {"run": "go run ./cmd/sidecar-fetch"}}})
        good = cache.format(paths="            internal/sidecar/bin/**/*.gz\n")
        home = cache.format(paths="            internal/sidecar/bin/**/*.gz\n            ~/.cache/inkwell/sidecar-dl\n")
        for name, steps, want in [("before", good + run, []), ("after", run + good, ["j"]), ("home path", home + run, ["j"]),
                                  ("absent", run, ["j"])]:
            with self.subTest(name):
                workflow = "on: push\njobs:\n  j:\n    steps:\n" + steps
                self.assertEqual(jobs_missing_sidecar_cache(workflow, reach), want)


if __name__ == "__main__":
    unittest.main()
