#!/usr/bin/env python3
"""Block FR1c: the rehearsal's base tree is prepared like the worktree a gate runs in.

Plan: docs/plans/2026-12-22-fr1c-rehearsal-sidecars.md. Every gate runs in a worktree that scripts/worktree-prepare.sh
prepared (pinned sidecars, frontend packages, Wails bindings); the base half of `gate.py --rehearse` runs on a scratch
checkout of B + D, so `build_base_tree()` must make the same git-ignored inputs there, by the same tasks, or a criterion
in rule G-3's own form (`go test` over the diff's packages) fails on the base for want of typst.gz (MB1, 2026-12-22).
These tests build real base trees of this repository (outside it, under the user cache) and run the real tasks: the
sidecars come from the user download cache (`mise run sidecar:fetch`), verified against the base tree's own pins. The
runner is the working tree's scripts/gate.py (the mutants criterion runs these tests on mutated copies). Each test's
docstring starts with the id of the rule it proves.
"""
import gzip
import hashlib
import importlib.util
import json
import os
import pathlib
import re
import shutil
import subprocess
import tempfile
import unittest
from unittest import mock

SCRIPTS = pathlib.Path(__file__).resolve().parent
# The repository holding this file (a mutated copy sits under its .task/), whose HEAD the base trees check out.
ROOT = pathlib.Path(subprocess.run(["git", "-C", str(SCRIPTS), "rev-parse", "--show-toplevel"], check=True,
                                   capture_output=True, text=True).stdout.strip())
PNPM = "frontend/pnpm-lock.yaml"
# How the base tree answers each step of scripts/worktree-prepare.sh that it does not run by the same command (plan § 3).
# Steps of the build-input chain `(cd "$path" && a && b …)`: replaced by another command, or excluded with the reason.
REPLACED = {"mise run fe:install": "mise x -- pnpm install --frozen-lockfile --offline"}  # FR1 review 3, finding 3
EXCLUDED = {"mise install": "per-user tools, not a tree input; their versions are in the rehearsal's reuse key"}
# Tool invocations outside the chain (trust and the secrets link), each with what the base tree does instead.
OUTSIDE = {"mise trust": "MISE_TRUSTED_CONFIG_PATHS names the base tree (FR1 plan § 4.5.2)",
           "ln -s": "mise.local.toml is copied by REHEARSE_INPUTS, never linked (FR1 review 2, finding 1)"}
CHAIN = re.compile(r'^\(cd "\$path" && (.+)\)$', re.M)
# A program the preparation could run to make a tree input; a shell builtin, `echo` and `git -C` checks make none.
TOOL = re.compile(r"\b(mise|ln|cp|tar|rsync|install|node|pnpm|npm|npx|go|wails3|make|cargo|uv|pip3?|curl|wget|python3?|bash|sh)\s+[-\w]+"
                  r"|(?<![\w/])\.?/?scripts/[\w./-]+")
MANIFEST = "internal/sidecar/manifest.json"


def load_gate():
    spec = importlib.util.spec_from_file_location("gate_prepare_under_test", SCRIPTS / "gate.py")
    gate = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(gate)
    return gate


def git(*args, stdin=None):
    return subprocess.run(["git", "-C", str(ROOT), *args], check=True, capture_output=True, text=True,
                          input=stdin).stdout.strip()


def host_target():
    goos, goarch = subprocess.run(["go", "env", "GOOS", "GOARCH"], cwd=ROOT, check=True, capture_output=True,
                                  text=True).stdout.split()
    return f"{goos}_{goarch}"


def gunzipped(path):
    """(size, SHA-256) of the gunzipped file."""
    h, size = hashlib.sha256(), 0
    with gzip.open(path, "rb") as f:
        while chunk := f.read(1 << 20):
            h.update(chunk)
            size += len(chunk)
    return size, h.hexdigest()


def drift(script, commands):
    """How the set-up `commands` differ from the preparation `script` under the declared tables: [] when they agree."""
    lines = [line for line in script.splitlines() if not line.lstrip().startswith("#")]
    chains = CHAIN.findall("\n".join(lines))
    if len(chains) != 1:
        return [f"want one build-input chain (cd \"$path\" && …), found {len(chains)}"]
    steps = [step.strip() for step in chains[0].split("&&")]
    problems = [f"declared step {s!r} is not in the chain" for s in (*REPLACED, *EXCLUDED) if s not in steps]
    want = sorted(REPLACED.get(s, s) for s in steps if s not in EXCLUDED)
    if sorted(commands) != want:
        problems.append(f"set-up commands {sorted(commands)}, the chain asks for {want}")
    outside = "\n".join(line for line in lines if not CHAIN.match(line))
    found = {m.group(0) for m in TOOL.finditer(outside)}
    problems += [f"step {f!r} outside the chain is not declared" for f in sorted(found)
                 if not any(f.startswith(k) for k in OUTSIDE)]
    problems += [f"declared step {k!r} is not in the script" for k in OUTSIDE if not any(f.startswith(k) for f in found)]
    return problems


class BaseTreePreparation(unittest.TestCase):
    def setUp(self):
        self.gate = load_gate()

    def build(self, commit):
        """build_base_tree() on `commit`, in a scratch directory on disk outside every repository (FR1 plan § 4.5.2),
        without FR1's pnpm step (it needs the pnpm store, not an input here; FR1-10 covers only the set-up loop, not that
        real install)."""
        cache = pathlib.Path(os.environ.get("XDG_CACHE_HOME") or pathlib.Path.home() / ".cache")
        scratch = cache / "inkwell" / "rehearse-tests"
        scratch.mkdir(parents=True, exist_ok=True)
        work = pathlib.Path(tempfile.mkdtemp(prefix="fr1c-", dir=scratch))
        self.addCleanup(shutil.rmtree, work, True)
        dest, log = work / "base", work / "setup.log"
        steps = tuple(s for s in self.gate.REHEARSE_SETUP if s[0] != PNPM)
        with mock.patch.object(self.gate, "REHEARSE_SETUP", steps), log.open("wb") as stream:
            problems = self.gate.build_base_tree(ROOT, dest, {}, commit, stream)
        return dest, problems, log.read_text(errors="replace")

    def test_setup_mirrors_worktree_prepare(self):
        """FR1c-1 every step of scripts/worktree-prepare.sh is a set-up step of the base tree by the same command, or
        declared (replaced, excluded, or a trust/link step answered otherwise), and nothing else is a set-up step; every
        step's trigger is in HEAD's tree. A step the tables do not name, in the chain or outside it, is a drift."""
        script = (ROOT / "scripts/worktree-prepare.sh").read_text()
        commands = [command for _, _, command in self.gate.REHEARSE_SETUP]
        self.assertEqual(drift(script, commands), [])
        self.assertIn("mise run sidecar:fetch", commands)
        for trigger, where, command in self.gate.REHEARSE_SETUP:
            self.assertEqual(subprocess.run(["git", "-C", str(ROOT), "cat-file", "-e", f"HEAD:{trigger}"]).returncode, 0,
                             f"{command}: no trigger {trigger} in HEAD's tree")
            self.assertTrue((ROOT / where).is_dir(), f"{command}: no directory {where}")
        # The comparison sees every kind of drift (synthetic scripts).
        chain = '(cd "$path" && mise run sidecar:fetch && mise install && mise run fe:install && mise run fe:bindings)'
        cases = {"a new chain step": chain.replace("fe:bindings", "fe:bindings && go generate ./..."),
                 "a new step outside the chain": "pnpm --dir frontend build\n" + chain,
                 "a declared step gone": chain.replace(" && mise install", ""),
                 "no chain": chain.replace('(cd "$path" && ', "(cd x && "),
                 "two chains": chain + "\n" + chain}
        for name, text in cases.items():
            self.assertNotEqual(drift("mise trust --quiet x\nln -s a b\n" + text, commands), [], name)
        self.assertEqual(drift("mise trust --quiet x\nln -s a b\n" + chain, commands), [])

    def test_base_tree_has_the_pinned_sidecars(self):
        """FR1c-2 the base tree holds exactly the sidecars its own manifest pins for this platform (each <name>.gz
        gunzips to the pinned size and SHA-256, and nothing else is there) and the generated bindings."""
        dest, problems, log = self.build(git("rev-parse", "HEAD"))
        self.assertEqual(problems, [], log[-3000:])
        target = host_target()
        pins = {name: sidecar["targets"][target]
                for name, sidecar in json.loads((dest / MANIFEST).read_text())["sidecars"].items()}
        folder = dest / "internal/sidecar/bin" / target
        self.assertEqual(sorted(p.name for p in folder.iterdir()), sorted([".gitkeep", *(f"{n}.gz" for n in pins)]))
        for name, pin in pins.items():
            self.assertEqual(gunzipped(folder / f"{name}.gz"), (pin["size"], pin["sha256"]), name)
        self.assertTrue(any((dest / "frontend/bindings").rglob("*.ts")), "no generated bindings in the base tree")

    def test_mismatching_sidecar_refused(self):
        """FR1c-3 a freeze delta whose pin the cached release does not match gives a set-up problem of the base half
        and no archive for that sidecar: the base tree is checked against its own pins, never filled with other bytes."""
        head = git("rev-parse", "HEAD")
        manifest = json.loads(git("show", f"HEAD:{MANIFEST}"))
        pin = manifest["sidecars"]["typst"]["targets"][host_target()]
        pin["sha256"] = pin["sha256"][:-1] + ("0" if pin["sha256"][-1] != "0" else "1")
        blob = git("hash-object", "-w", "--stdin", stdin=json.dumps(manifest, indent=2) + "\n")
        dest, problems, log = self.build(self.gate.staged_commit(ROOT, head, {MANIFEST: f"100644 {blob}"}))
        self.assertIn("base tree set-up failed: mise run sidecar:fetch (in .)", problems)
        self.assertRegex(log, r"does not match its pinned SHA-256")
        self.assertFalse((dest / "internal/sidecar/bin" / host_target() / "typst.gz").exists())


if __name__ == "__main__":
    unittest.main()
