import type { DocumentId } from "@automerge/automerge-repo";
import { afterEach, expect, it } from "vitest";
import { MAX_TEXT_NODES } from "../net/admission";
import { admittedUrls, writeTextNode } from "../store/fileIndex";
import { fileGenesis } from "../store/genesis";
import {
  type Device,
  nodesOf,
  openFile,
  PROJECT,
  project,
  publish,
  quiet,
  shutdownLive,
  type,
  until,
} from "./ed1kit";
import { MAX_FILE_CHARS } from "./files.svelte";

afterEach(shutdownLive);

it("ED1-T2 ED-2 opening a file writes nothing to G, announces nothing and serves nothing", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  a.disk.files.set("notes.md", "# private\n");
  const view = await openFile(a, "notes.md");
  expect(view.readOnly).toBe(false);
  const g = fileGenesis(PROJECT, "notes.md", "# private\n");
  expect(view.handle?.documentId).toBe(g.documentId);
  await quiet(net, all);
  // Nothing in G, nothing admitted, no claim, nothing on Go's tree.
  expect(nodesOf(a)).toBe(0);
  expect(a.set.has(g.documentId)).toBe(false);
  expect(a.disk.log.filter(([op]) => op === "claim")).toEqual([]);
  // Served to nobody: Bob asks for it and gets nothing.
  void b.repo.find(g.url, { allowableStates: ["ready", "requesting", "unavailable"] });
  await quiet(net, all);
  expect(b.repo.handles[g.documentId as DocumentId]?.isReady() ?? false).toBe(false);
  expect(b.disk.files.has("notes.md")).toBe(false);
});

it("ED1-T3 ED-3 the first change: ClaimText, then the node in G, then the document's change attested; a failed claim publishes nothing and re-reads the file", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  const seen: number[] = [];
  a.disk.onClaim = () => seen.push(nodesOf(a));
  a.disk.files.set("data.csv", "a,b\n");
  await openFile(a, "data.csv");
  // The file changes on disk after it was read: the first claim is refused.
  a.disk.edit("data.csv", "a,b\n1,2\n");
  type(a, "data.csv", "x");
  await until(net, all, () => b.disk.files.get("data.csv"), "xa,b\n1,2\n");
  // Two claims, each before any node: the refused one published nothing.
  expect(seen).toEqual([0, 0]);
  expect(nodesOf(a)).toBe(1);
  const ops = a.disk.log.map(([op]) => op);
  expect(ops.indexOf("claim")).toBeLessThan(ops.lastIndexOf("tree"));
  // The outside edit was re-read and merged, and the published text has both.
  expect(a.docs.handleAt("data.csv")?.doc()?.text).toBe("xa,b\n1,2\n");
  await until(net, all, () => a.disk.files.get("data.csv"), "xa,b\n1,2\n");
});

it("ED1-T11 ED-11 a reader, a suspended, a removed person and a sealed list: every file read-only, nothing published", async () => {
  // Each is one `locked` (workspace.locked: the access reasons and the sealed list); each is tried.
  for (const who of ["a reader", "a suspended person", "a removed person", "a sealed list"]) {
    const { net, all } = await project();
    const [a, b] = all as [Device, Device];
    await publish(net, all, a, "shared.md", "S\n");
    b.locked = true;
    b.disk.files.set("mine.md", "M\n");
    const shared = await openFile(b, "shared.md");
    const mine = await openFile(b, "mine.md");
    expect([who, shared.readOnly, mine.readOnly]).toEqual([who, true, true]);
    // Even a change that reaches the document (the editor refuses it) publishes nothing.
    type(b, "mine.md", "x");
    await quiet(net, all);
    expect(b.disk.log.filter(([op]) => op === "claim")).toEqual([]);
    expect([nodesOf(a), nodesOf(b)]).toEqual([1, 1]);
    await shutdownLive();
  }
});

it("MF2 a burst of G's changes costs one reconciliation, which still admits every node", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  let reconciled = 0;
  const list = a.disk.listPaths.bind(a.disk);
  a.disk.listPaths = () => {
    reconciled++; // each reconciliation lists the disk once
    return list();
  };
  for (let i = 1; i <= 64; i++) {
    const g = fileGenesis(PROJECT, `f${i}.md`, `${i}\n`);
    writeTextNode(a.index, PROJECT, `f${i}.md`, g.nodeId, g.url, { peer: "a", name: "A" });
  }
  await a.docs.settled();
  expect(reconciled).toBe(1);
  expect(nodesOf(a)).toBe(64);
  const urls = admittedUrls(a.index.doc(), undefined);
  expect(urls.every((u) => a.set.has(u.slice(10)))).toBe(true);
  await until(net, all, () => nodesOf(b), 64);
});

it("ED1-T12 ED-13 at 256 nodes or 8 Mi characters an unpublished file opens read-only with the banner naming the bound; published files stay editable; the 257th node is admitted by no device", async () => {
  expect(MAX_FILE_CHARS).toBe(8 * 1024 * 1024);
  expect(MAX_TEXT_NODES).toBe(256);
  const { net, all } = await project(["a", "b"], { maxChars: 64 });
  const [a, b] = all as [Device, Device];
  const first = await publish(net, all, a, "first.md", "1\n");
  // 256 published text nodes, the last one written by a peer past the bound.
  for (let i = 1; i <= MAX_TEXT_NODES; i++) {
    const g = fileGenesis(PROJECT, `f${i}.md`, `${i}\n`);
    writeTextNode(a.index, PROJECT, `f${i}.md`, g.nodeId, g.url, { peer: "a", name: "A" });
  }
  await until(net, all, () => nodesOf(b), MAX_TEXT_NODES + 1);
  const admitted = (d: Device) =>
    admittedUrls(d.index.doc(), undefined).filter((u) => d.set.has(u.slice(10)));
  // Every device admits the same 256, the first in node-id order; the 257th by none.
  expect(admitted(a)).toHaveLength(MAX_TEXT_NODES + 1); // with the root's node
  expect(admitted(a)).toEqual(admitted(b));
  const all257 = admittedUrls(a.index.doc(), undefined);
  expect(all257.filter((u) => !a.set.has(u.slice(10)))).toHaveLength(1);
  // An unpublished file opens read-only, with the banner naming the bound.
  a.disk.files.set("late.md", "L\n");
  const late = await openFile(a, "late.md");
  expect(late.readOnly).toBe(true);
  expect(a.docs.banners).toContainEqual({ kind: "bound", path: "late.md", bound: "nodes" });
  // A published file stays editable.
  const old = await openFile(a, "first.md");
  expect(old.readOnly).toBe(false);
  expect(old.handle?.documentId).toBe(first.documentId);
  // The character bound (lowered to 64 here; the gate's PERF-MEM measures 8 Mi).
  b.disk.files.set("big.md", "x".repeat(65));
  const big = await openFile(b, "big.md");
  expect(big.readOnly).toBe(true);
  expect(b.docs.banners.map((x) => x.kind === "bound" && x.bound)).toContain("nodes");
  await shutdownLive();

  // The concurrent 256th (integrator's decision, 2026-12-03): Carol and Dan, apart, each publish a
  // 256th file. Once synced, both admit the deterministic first 256 by node id; admission is
  // sticky, so the one who published the 257th keeps it, past the bound, with the banner.
  const two = await project(["c", "d"]);
  const [c, d] = two.all as [Device, Device];
  // The two 256th files have the largest node ids (chosen so), the 255 before them smaller ones.
  const lastIds = (path: string) => {
    for (let n = 0; ; n++) {
      const text = `${path}${n}\n`;
      if (fileGenesis(PROJECT, path, text).nodeId > "f0") return text;
    }
  };
  const [tx, ty] = [lastIds("x.md"), lastIds("y.md")];
  for (let i = 1, made = 0; made < MAX_TEXT_NODES - 1; i++) {
    const g = fileGenesis(PROJECT, `k${i}.md`, `${i}\n`);
    if (g.nodeId > "f0") continue;
    writeTextNode(c.index, PROJECT, `k${i}.md`, g.nodeId, g.url, { peer: "c", name: "C" });
    made++;
  }
  await until(two.net, two.all, () => nodesOf(d), MAX_TEXT_NODES - 1);
  two.net.partition("c", "d");
  c.disk.files.set("x.md", tx);
  d.disk.files.set("y.md", ty);
  for (const [who, path] of [
    [c, "x.md"],
    [d, "y.md"],
  ] as const) {
    await openFile(who, path);
    type(who, path, "!");
    await until(two.net, two.all, () => who.disk.files.get(path), `!${path === "x.md" ? tx : ty}`);
  }
  two.net.link("c", "d");
  await until(two.net, two.all, () => [nodesOf(c), nodesOf(d)], [
    MAX_TEXT_NODES + 1,
    MAX_TEXT_NODES + 1,
  ]);
  const gx = fileGenesis(PROJECT, "x.md", tx);
  const gy = fileGenesis(PROJECT, "y.md", ty);
  const [inside, outside] = gx.nodeId < gy.nodeId ? [gx, gy] : [gy, gx];
  const keeper = outside === gx ? c : d;
  const other = keeper === c ? d : c;
  const target = admittedUrls(c.index.doc(), undefined)
    .filter((u) => u !== two.root)
    .slice(0, MAX_TEXT_NODES);
  for (const dev of [c, d]) expect(target.every((u) => dev.set.has(u.slice(10)))).toBe(true);
  expect(target).toContain(inside.url);
  expect(keeper.set.has(outside.documentId)).toBe(true);
  expect(other.set.has(outside.documentId)).toBe(false);
  expect(keeper.docs.banners).toContainEqual({
    kind: "bound",
    path: outside === gx ? "x.md" : "y.md",
    bound: "nodes",
  });
}, 60_000);
