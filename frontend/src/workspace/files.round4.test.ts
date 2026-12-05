// @vitest-environment node
import { next as A } from "@automerge/automerge";
import type { AutomergeUrl } from "@automerge/automerge-repo";
import { afterEach, expect, it } from "vitest";
import { handlePort } from "../editor/csv/sheetDoc";
import { MAX_COUNTER, materialize, writeTextNode } from "../store/fileIndex";
import { type FileDoc, fileGenesis, type IndexDoc } from "../store/genesis";
import {
  type Device,
  openFile,
  PROJECT,
  project,
  publish,
  quiet,
  shutdownLive,
  until,
} from "./ed1kit";

afterEach(shutdownLive);

// Fourth review of ED1 (2026-12-03): each case is a finding, red on the state the review read.

/** The paths of `d`'s last tree, in order. */
const lastTree = (d: Device) =>
  (d.disk.log.findLast(([op]) => op === "tree")?.[1] ?? "").split(",").filter((p) => p !== "");

/** An index doc holding `nodes` (id → node fields, strings as Automerge immutable strings). */
function index(nodes: Record<string, Record<string, unknown>>): IndexDoc {
  const s = (v: unknown) => (typeof v === "string" ? new A.ImmutableString(v) : v);
  return {
    schema: 1,
    nodes: Object.fromEntries(
      Object.entries(nodes).map(([id, n]) => [
        id,
        Object.fromEntries(Object.entries(n).map(([k, v]) => [k, s(v)])),
      ]),
    ),
    packages: {},
  } as unknown as IndexDoc;
}

const hexId = (n: number) => n.toString(16).padStart(32, "0");

it("ED1 round 4 F1: a bound document whose node leaves the result loses its path: a new node there is the only one in the tree", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  const g = await publish(net, all, a, "a.md", "1\n");
  const x = await publish(net, all, a, "x.md", "2\n");
  await until(net, all, () => b.disk.files.get("x.md"), "!2\n");
  // A writer renames a.md's node to a name Go refuses, and x.md's node to « a.md », in one change.
  a.index.change((d) => {
    (d.nodes[g.nodeId] as { name: unknown }).name = new A.ImmutableString("CON.md");
    (d.nodes[x.nodeId] as { name: unknown }).name = new A.ImmutableString("a.md");
  });
  await until(net, all, () => b.docs.banners.some((x) => x.kind === "unnamed"), true);
  await quiet(net, all);
  const tree = lastTree(b);
  expect(new Set(tree).size).toBe(tree.length);
  expect(b.docs.handleAt("a.md")?.documentId).toBe(x.documentId);
});

it("ED1 round 4 F2: a path Go refuses by its own rules though the webview's accept them is « unnamed », never sent again", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  // Bob's Go reads Unicode otherwise (an older ICU in the webview): it refuses « odd.md ».
  b.disk.refuseAsName.add("odd.md");
  await publish(net, all, a, "odd.md", "1\n");
  await until(
    net,
    all,
    () => b.docs.banners.some((x) => x.kind === "unnamed" && x.path === "odd.md"),
    true,
  );
  const sends = () =>
    b.disk.log.filter(([op, paths]) => op === "tree" && paths.includes("odd")).length;
  const before = sends();
  await quiet(net, all);
  await quiet(net, all);
  expect(sends()).toBe(before);
  expect([...b.disk.files.keys()].filter((p) => p.startsWith("odd"))).toEqual([]);
});

it("ED1 round 4 F3: materialize's work is bounded: a chain of 10,000 folders and a pushed counter stay within a small budget", () => {
  const root = "automerge:4NMNnkMhL8jXrdJ9jamS58PAVdXu" as AutomergeUrl;
  const url = (n: number) => `automerge:2U7QjTVDu8VfxH5mHTDBvxg${n}`;
  const nodes: Record<string, Record<string, unknown>> = {};
  for (let i = 0; i < 10_000; i++)
    nodes[hexId(i + 1)] = { type: "dir", name: "d", parent: i === 0 ? null : hexId(i) };
  for (let i = 0; i < 1000; i++)
    nodes[`f${hexId(i).slice(1)}`] = {
      type: "text",
      name: `t${i}.md`,
      parent: hexId(10_000),
      url: url(i),
    };
  // A homonym whose every hex length and the first MAX_COUNTER counters are taken by chosen names.
  const victim = `e${"0".repeat(31)}`;
  const full = victim;
  nodes[`d${"0".repeat(31)}`] = { type: "text", name: "notes.md", parent: null, url: url(5000) };
  nodes[victim] = { type: "text", name: "notes.md", parent: null, url: url(5001) };
  let n = 0;
  const take = (name: string) => {
    nodes[`c${n.toString(16).padStart(31, "0")}`] = {
      type: "text",
      name,
      parent: null,
      url: url(1000 + n),
    };
    n++;
  };
  for (const len of [6, 8, 10, 12, 14, 16, 18, 20, 22, 24, 26, 28, 30, 32])
    take(`notes (${full.slice(0, len)}).md`);
  for (let k = 2; k <= MAX_COUNTER + 1; k++) take(`notes (${full} ${k}).md`);
  const doc = index(nodes);
  const start = performance.now();
  const placed = materialize(doc, root);
  const ms = performance.now() - start;
  expect(ms).toBeLessThan(1000);
  const deep = placed.filter((p) => p.node.name.startsWith("t"));
  expect(deep).toHaveLength(1000);
  expect(deep.every((p) => p.refused)).toBe(true);
  expect(placed.find((p) => p.url === url(5001))?.refused).toBe(true);
});

it("ED1 round 4 F4: a person's file Go found in the way holds the path only while it is there", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  // Bob's own file appears at the path between his listing and his tree: Go refuses the entry.
  const send = b.disk.sendTree.bind(b.disk);
  let raced = false;
  b.disk.sendTree = async (entries) => {
    if (!raced && entries.some((e) => e.path === "data.csv")) {
      raced = true;
      b.disk.files.set("data.csv", "bob's\n");
    }
    return send(entries);
  };
  await publish(net, all, a, "data.csv", "1\n");
  await until(net, all, () => b.docs.banners.some((x) => x.kind === "homonym"), true);
  expect(b.disk.refused).toBe(1);
  // He removes his file; the next change of G places the shared file at its own path again.
  b.disk.files.delete("data.csv");
  await publish(net, all, a, "other.md", "2\n");
  await until(net, all, () => b.disk.files.get("data.csv"), "!1\n");
  expect(b.docs.banners.some((x) => x.kind === "homonym")).toBe(false);
});

// « ED1 round 4 F5 » is superseded by ED1-K7b (files.map.test.ts): « taken » now means no free name in 99.

it("ED1 round 4 F6: a document that is no longer text opens read-only, and the table takes no edit into it", async () => {
  const { net, all } = await project(["a"]);
  const [a] = all as [Device];
  await publish(net, all, a, "data.csv", "1,2\n");
  const handle = a.docs.handleAt("data.csv");
  handle?.change((d) => {
    delete (d as Partial<FileDoc>).text;
  });
  await quiet(net, all);
  expect((await openFile(a, "data.csv")).readOnly).toBe(true);
  const port = handlePort(handle as never);
  expect(() => port.change([{ pos: 0, del: 0, ins: "x" }])).not.toThrow();
  expect(Object.hasOwn(handle?.doc() ?? {}, "text")).toBe(false);
});

it("ED1 P2 root cause: a node that takes the plain path a bound document leaves is placed there on a device that projects both, in the trees Go accepts", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  const x = await publish(net, all, a, "f.md", "1\n");
  await until(net, all, () => b.disk.files.get("f.md"), "!1\n");
  // Bob writes into G another document at f.md, held here already, whose node id is smaller than
  // x's: by materialize it takes f.md and x its suffixed name, on the device where Go projects x at
  // f.md (one reconciliation places both: a swap of f.md).
  let n = 0;
  let y = fileGenesis(PROJECT, "f.md", `y${n}\n`);
  while (y.nodeId >= x.nodeId) y = fileGenesis(PROJECT, "f.md", `y${++n}\n`);
  b.repo.import<FileDoc>(y.change, { docId: y.documentId });
  writeTextNode(b.index, PROJECT, "f.md", y.nodeId, y.url, { peer: b.id, name: "B" });
  await quiet(net, all);
  await quiet(net, all);
  const want = new Map(
    materialize(b.index.doc(), undefined).map((p): [string, string] => [p.url, p.path]),
  );
  const theirs = want.get(x.url) as string;
  expect([want.get(y.url), theirs.startsWith("f (")]).toEqual(["f.md", true]);
  // Bob binds each document at materialize's path, and his disk holds each one's text there.
  expect(b.docs.inspect().bound).toEqual(
    (
      [
        [x.url, theirs],
        [y.url, "f.md"],
      ] as [string, string][]
    ).sort((p, q) => (p[0] < q[0] ? -1 : 1)),
  );
  expect([b.disk.files.get("f.md"), b.disk.files.get(theirs)]).toEqual([`y${n}\n`, "!1\n"]);
});

it("ED1 P2 root cause: of two of her own documents homonyms, the one Go has at the plain path keeps it: binding the other changes nothing", async () => {
  const { net, all } = await project();
  const [a] = all as [Device, Device];
  const x = await publish(net, all, a, "f.md", "1\n");
  // She writes into G another document of hers at f.md, with a smaller node id than x's.
  let n = 0;
  let y = fileGenesis(PROJECT, "f.md", `y${n}\n`);
  while (y.nodeId >= x.nodeId) y = fileGenesis(PROJECT, "f.md", `y${++n}\n`);
  a.repo.import<FileDoc>(y.change, { docId: y.documentId });
  writeTextNode(a.index, PROJECT, "f.md", y.nodeId, y.url, { peer: a.id, name: "A" });
  await quiet(net, all);
  const before = a.docs.inspect();
  expect(before.bound.find(([url]) => url === x.url)?.[1]).toBe("f.md");
  await a.docs.refresh();
  await a.docs.refresh();
  expect(a.docs.inspect()).toEqual(before);
  expect(a.disk.files.get("f.md")).toBe("!1\n");
});
