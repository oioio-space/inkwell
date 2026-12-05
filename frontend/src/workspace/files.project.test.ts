import { afterEach, expect, it } from "vitest";
import {
  type Device,
  openFile,
  project,
  publish,
  quiet,
  shutdownLive,
  type,
  until,
} from "./ed1kit";

afterEach(shutdownLive);

it("ED1-T7 ED-7 FM-OPEN-6 a closed file changed by a peer is written to its path; a changed disk is never overwritten", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  await publish(net, all, a, "data.csv", "1\n");
  // Bob never opened it: its projection follows Alice's edits.
  expect(b.docs.current).toBeUndefined();
  type(a, "data.csv", "2");
  await until(net, all, () => b.disk.files.get("data.csv"), "2!1\n");
  // Bob edits his copy outside the app (not yet noticed): Alice's next edit never overwrites it.
  b.disk.edit("data.csv", "mine\n");
  type(a, "data.csv", "3");
  await until(net, all, () => b.docs.handleAt("data.csv")?.doc()?.text, "32!1\n");
  expect(b.disk.files.get("data.csv")).toBe("mine\n");
});

it("ED1-T8 ED-7 FM-OPEN-4 open A, B, A: each file keeps its own projection and outside-edit merge", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  await publish(net, all, a, "a.md", "A\n");
  await publish(net, all, a, "b.md", "B\n");
  await openFile(a, "a.md");
  type(a, "a.md", "1");
  await openFile(a, "b.md");
  type(a, "b.md", "2");
  await openFile(a, "a.md");
  type(a, "a.md", "3");
  await until(net, all, () => [a.disk.files.get("a.md"), a.disk.files.get("b.md")], [
    "31!A\n",
    "2!B\n",
  ]);
  // An outside edit of b.md, while a.md is open, merges into b.md only.
  a.disk.edit("b.md", "2!B\nout\n");
  a.docs.notify("b.md");
  await until(net, all, () => b.disk.files.get("b.md"), "2!B\nout\n");
  expect(b.disk.files.get("a.md")).toBe("31!A\n");
});

it("ED1-T9 ED-8 an outside edit of a closed adopted file merges from its sync point", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  await publish(net, all, a, "data.csv", "1\n2\n");
  await until(net, all, () => b.disk.files.get("data.csv"), "!1\n2\n");
  // Bob, file closed, edits the end of it outside; Alice meanwhile types at the start.
  b.disk.edit("data.csv", "!1\n2\n3\n");
  type(a, "data.csv", "x");
  b.docs.notify("data.csv");
  await until(
    net,
    all,
    () => [a.docs.handleAt("data.csv")?.doc()?.text, b.docs.handleAt("data.csv")?.doc()?.text],
    ["x!1\n2\n3\n", "x!1\n2\n3\n"],
  );
  expect(b.notices.some((n) => n.path === "data.csv" && n.notice?.kind === "merged")).toBe(true);
});

it("ED1-T10 ED-10 manual mode: Ctrl+S writes every changed file; unsaved is per file", async () => {
  const { net, all } = await project();
  const [a] = all as [Device, Device];
  await publish(net, all, a, "a.md", "A\n");
  await publish(net, all, a, "b.md", "B\n");
  await publish(net, all, a, "c.md", "C\n");
  a.manual = true;
  a.docs.reschedule();
  type(a, "a.md", "1");
  type(a, "b.md", "2");
  await quiet(net, all);
  const unsaved = (path: string) => a.followers.dirty(path);
  expect([unsaved("a.md"), unsaved("b.md"), unsaved("c.md")]).toEqual([true, true, false]);
  expect(a.disk.files.get("a.md")).toBe("!A\n");
  await a.followers.writeAll();
  expect([a.disk.files.get("a.md"), a.disk.files.get("b.md")]).toEqual(["1!A\n", "2!B\n"]);
  expect([unsaved("a.md"), unsaved("b.md"), ["a.md", "b.md", "c.md"].some(unsaved)]).toEqual([
    false,
    false,
    false,
  ]);
});
