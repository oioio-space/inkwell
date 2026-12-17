/**
 * FM1b-3 (plan docs/plans/2026-12-17-fm1b3-text-residuals.md): a discovery leaves a held path to its first edit,
 * a failed first-edit publication leaves the view free, and the e2e hooks are inert in a shipped build.
 */
import { afterEach, expect, it, vi } from "vitest";
import { fileGenesis } from "../store/genesis";
import {
  type Device,
  nodesOf,
  openFile,
  PROJECT,
  project,
  quiet,
  shutdownLive,
  type,
  until,
} from "./ed1kit";
import { heldForTest, observePublished } from "./observe";

afterEach(async () => {
  vi.restoreAllMocks();
  vi.unstubAllEnvs();
  delete (globalThis as { __inkwellHoldDiscovery?: unknown }).__inkwellHoldDiscovery;
  delete (globalThis as { __inkwellPublished?: unknown }).__inkwellPublished;
  await shutdownLive();
});

it("FM1b3-1u a held path is left to its first edit: discovery publishes the others, the first keystroke publishes it", async () => {
  const published: string[] = [];
  const { net, all } = await project(["a", "b"], {
    discover: true,
    start: false,
    held: (p) => p === "held.md",
    onPublished: (d, p, first) => void published.push(`${d} ${p} ${first}`),
  });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("held.md", "# held\n");
  a.disk.files.set("free.md", "# free\n");
  for (const d of all) d.docs.start(d.index);
  await until(net, all, () => b.disk.files.get("free.md"), "# free\n");
  await quiet(net, all);
  // The discovery published the free file only.
  expect(nodesOf(a)).toBe(1);
  expect(b.disk.files.get("held.md")).toBeUndefined();
  expect(published).toEqual(["a free.md false"]);
  // Her first keystroke publishes the held file, by the first-edit path (ED-3).
  await openFile(a, "held.md");
  type(a, "held.md", "!");
  await until(net, all, () => b.disk.files.get("held.md"), "!# held\n");
  expect(published).toEqual(["a free.md false", "a held.md true"]);
  expect(nodesOf(b)).toBe(2);
});

it("FM1b3-2u a first-edit publication that fails leaves the view free: the next keystroke publishes both, one node", async () => {
  // Discovery off: a pass would publish the pending claim itself (#resume) and hide the defect.
  const { net, all } = await project(["a", "b"]);
  const [a, b] = all as [Device, Device];
  const text = "# notes\n";
  const doc = fileGenesis(PROJECT, "notes.md", text).documentId;
  a.disk.files.set("notes.md", text);
  await openFile(a, "notes.md");
  const real = a.repo.flush.bind(a.repo);
  let failed = 0;
  vi.spyOn(console, "warn").mockImplementation(() => {});
  vi.spyOn(a.repo, "flush").mockImplementation(async (ids) => {
    if (failed === 0 && ids?.includes(doc)) {
      failed++;
      throw new Error("storage unavailable");
    }
    return real(ids);
  });
  type(a, "notes.md", "!");
  await quiet(net, all);
  expect(failed).toBe(1);
  expect(nodesOf(a)).toBe(0);
  expect(b.disk.files.get("notes.md")).toBeUndefined();
  // The next keystroke publishes again, with both keystrokes.
  type(a, "notes.md", "?");
  await until(net, all, () => b.disk.files.get("notes.md"), `?!${text}`);
  expect(nodesOf(a)).toBe(1);
  expect(nodesOf(b)).toBe(1);
});

it("FM1b3-3u the e2e hooks are inert when the build is not instrumented, live when it is", () => {
  const g = globalThis as { __inkwellHoldDiscovery?: unknown; __inkwellPublished?: () => unknown };
  g.__inkwellHoldDiscovery = ["held.md"];
  vi.stubEnv("MODE", "production");
  vi.stubEnv("VITE_E2E_OBSERVE", "0");
  expect(heldForTest("held.md")).toBe(false);
  observePublished()("held.md", true);
  expect(g.__inkwellPublished).toBeUndefined();
  vi.stubEnv("VITE_E2E_OBSERVE", "1");
  expect(heldForTest("held.md")).toBe(true);
  expect(heldForTest("other.md")).toBe(false);
  const record = observePublished();
  record("held.md", true);
  record("free.md", false);
  expect(g.__inkwellPublished?.()).toEqual([
    ["held.md", true],
    ["free.md", false],
  ]);
});
