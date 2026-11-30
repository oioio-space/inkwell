// @vitest-environment node
// CI3e: `node scripts/ux_elements.mjs --check` resolves the base of its shrink-only list (scripts/guard-bases.sh,
// docs/plans/2026-11-30-ci3e-merge-base.md) in a checkout with no local main, as GitHub's checkout of a candidate
// branch is (run 46364255643), and fails closed when neither main nor origin/main exists. Here, not in test:py,
// because the script loads the Svelte compiler from frontend/node_modules, which only the frontend job installs.
import { execFileSync, spawnSync } from "node:child_process";
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, symlinkSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { afterAll, beforeAll, describe, expect, it } from "vitest";

const ROOT = resolve(fileURLToPath(import.meta.url), "../../../..");
const git = (cwd: string, ...args: string[]) =>
  execFileSync("git", args, { cwd, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] }).trim();
/** This checkout's base, written out here as the test's oracle: the merge-base with main, else with origin/main. */
const rootBase = () => {
  const hasLocalMain =
    spawnSync("git", ["rev-parse", "--verify", "-q", "refs/heads/main"], { cwd: ROOT }).status ===
    0;
  return git(ROOT, "merge-base", "HEAD", hasLocalMain ? "main" : "origin/main");
};

let tmp: string;
let clone: string;

beforeAll(() => {
  tmp = mkdtempSync(join(tmpdir(), "ci3e-"));
  clone = join(tmp, "clone");
  // A clone sharing this checkout's objects, its refs reshaped as a CI checkout of a candidate branch: HEAD
  // detached at this checkout's HEAD, no local branch, origin/main at this checkout's base.
  git(tmp, "clone", "-q", "--shared", "--no-checkout", ROOT, clone);
  git(clone, "update-ref", "--no-deref", "HEAD", git(ROOT, "rev-parse", "HEAD"));
  for (const ref of git(
    clone,
    "for-each-ref",
    "--format=%(refname)",
    "refs/heads",
    "refs/remotes",
  ).split("\n"))
    if (ref) git(clone, "update-ref", "-d", ref);
  git(clone, "update-ref", "refs/remotes/origin/main", rootBase());
  // The script and its helper copied (the script finds its root from its own path); what it reads, as in this
  // working tree, linked.
  mkdirSync(join(clone, "scripts"));
  for (const f of ["scripts/ux_elements.mjs", "scripts/guard-bases.sh"])
    copyFileSync(join(ROOT, f), join(clone, f));
  mkdirSync(join(clone, "frontend"));
  mkdirSync(join(clone, "docs"));
  for (const p of ["frontend/src", "frontend/node_modules", "docs/ux"])
    symlinkSync(join(ROOT, p), join(clone, p));
}, 60_000);

afterAll(() => rmSync(tmp, { recursive: true, force: true }));

const check = () =>
  spawnSync(process.execPath, [join(clone, "scripts/ux_elements.mjs"), "--check"], {
    cwd: clone,
    encoding: "utf8",
  });

describe("CI3e the base of the shrink-only lists", () => {
  it("CI3e ux_elements --check resolves its base from origin/main when there is no local main", () => {
    expect(git(clone, "for-each-ref", "refs/heads")).toBe("");
    const r = check();
    expect(r.stderr).toBe("");
    expect(r.status).toBe(0);
    expect(r.stdout).toMatch(/^ux_elements: \d+ sites, \d+ pending files, ok$/m);
  }, 60_000);

  it("CI3e ux_elements --check fails closed, with the reason, when neither main nor origin/main exists", () => {
    git(clone, "update-ref", "-d", "refs/remotes/origin/main");
    const r = check();
    expect(r.status).toBe(1);
    expect(r.stderr).toContain("neither main nor origin/main");
    expect(r.stderr).not.toMatch(/^\s+at /m);
  }, 60_000);
});
