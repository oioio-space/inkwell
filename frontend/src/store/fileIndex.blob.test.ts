import { next as A } from "@automerge/automerge";
import { generateAutomergeUrl } from "@automerge/automerge-repo";
import { blobNodeId } from "@inkwell/protocol";
import { afterEach, expect, it } from "vitest";
import {
  blobNodesOf,
  nodesOf as countOf,
  type Device,
  PROJECT,
  project,
  quiet,
  shutdownLive,
  until,
} from "../workspace/ed1kit";
import { UrlHistory } from "../workspace/urlHistory";
import {
  admittedUrls,
  BLOBS_PER_CHANGE,
  blobKey,
  derivedFileIds,
  documentIdsOf,
  materialize,
  nodesOf,
  OPS_PER_CHANGE,
  referencedOf,
  writeNodes,
} from "./fileIndex";

afterEach(shutdownLive);

const isBlob = (p: string) => p.endsWith(".png");
const claim = { name: "A", peer: "a" };
const hash = (n: number) => n.toString(16).padStart(64, "0");
const content = (n: number, size = 8) => `blake3:${hash(n)}:${size}`;
const id32 = (n: number) => n.toString(16).padStart(32, "0");

/** A node of G written the way a stranger could write it, whatever BN-1 says. */
function raw(d: Device, id: string, name: string, extra: Record<string, unknown>): void {
  d.index.change((doc) => {
    (doc.nodes as Record<string, unknown>)[id] = {
      type: new A.ImmutableString("blob"),
      name: new A.ImmutableString(name),
      parent: null,
      ...extra,
    };
  });
}

it("FM1b1-T5 BN-4 a malformed blob node (text, number, null, absent, upper-case hex) has no path, no entry, no reference, and her file at that path is discovered", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false, isBlob });
  const [a, b] = all as [Device, Device];
  // Valid grammar in every case but the value's kind: only the kind (or the hex case) is wrong.
  const bad: [string, Record<string, unknown>][] = [
    ["text.png", { content: content(1) }], // a plain JS string: Automerge 3 text, not a scalar
    ["number.png", { content: 5 }],
    ["null.png", { content: null }],
    ["absent.png", {}],
    ["upper.png", { content: new A.ImmutableString(`blake3:${hash(0xabc).toUpperCase()}:8`) }],
  ];
  for (const [i, [name, extra]] of bad.entries()) raw(a, id32(i + 1), name, extra);
  const g = a.index.doc();
  expect(nodesOf(g).filter((n) => n.type === "blob")).toEqual([]);
  expect(materialize(g).filter((p) => p.node.type === "blob")).toEqual([]);
  expect(referencedOf(g)).toEqual([]);
  // Her files at those very paths are no node's: each is discovered and published.
  for (const [name] of bad) a.disk.blobs.set(name, new TextEncoder().encode(`file ${name}`));
  for (const d of all) d.docs.start(d.index);
  await until(net, all, () => blobNodesOf(b).length, bad.length);
  expect(
    a.disk.log
      .filter(([op]) => op === "putBlob")
      .map(([, p]) => p)
      .sort(),
  ).toEqual(bad.map(([name]) => name).sort());
  expect(a.disk.blobTree.size).toBe(bad.length);
});

it("FM1b1-T10 ED-4 `blob:` keys never reach URL code: admittedUrls, documentIdsOf, derivedFileIds, find and bind skip blob nodes, and the history keeps blob node ids apart from document ids", async () => {
  const { net, all, root } = await project(["a", "b"], { discover: true, start: false, isBlob });
  const [a, b] = all as [Device, Device];
  const url = generateAutomergeUrl();
  const nodeId = blobNodeId(PROJECT, hash(7), 8, "dir/pic.png");
  writeNodes(
    a.index,
    PROJECT,
    [{ path: "note.md", nodeId: id32(9), url }],
    [{ path: "dir/pic.png", nodeId, content: content(7) }],
    claim,
  );
  const g = a.index.doc();
  // The blob node is placed in the text nodes' namespace, under a key that is no url.
  const placed = materialize(g).find((p) => p.node.type === "blob");
  expect(placed?.url).toBe(blobKey(nodeId));
  expect(blobKey(nodeId).startsWith("automerge:")).toBe(false);
  expect(admittedUrls(g, root)).toEqual([url]);
  expect([...documentIdsOf(g)]).toHaveLength(2); // the root's and the note's
  expect(derivedFileIds(g).size).toBe(0);
  // The devices follow it: no document is found or bound for the blob node, on either.
  for (const d of all) d.docs.start(d.index);
  await quiet(net, all);
  for (const d of all) {
    expect(Object.keys(d.repo.handles).some((id) => id.includes("blob"))).toBe(false);
    expect(
      d.docs
        .inspect()
        .bound.flat()
        .some((x) => x.startsWith("blob:")),
    ).toBe(false);
    expect(
      d.docs
        .inspect()
        .placed.flat()
        .some((x) => x.startsWith("blob:")),
    ).toBe(false);
  }
  expect(countOf(b)).toBe(2);
  // The history: a removed blob node is a blob node, never a document.
  a.index.change((d) => {
    delete d.nodes[nodeId];
  });
  const history = new UrlHistory();
  history.update(a.index.doc() as A.Doc<never>);
  expect(history.removed(documentIdsOf(a.index.doc()))).toEqual(new Map());
  expect([...history.removedBlobs(new Set(Object.keys(a.index.doc().nodes))).keys()]).toEqual([
    nodeId,
  ]);
});

it("FM1b1-T6b BN-6 a change of G is bounded in operations, folders included: 300 blob files, each under its own 15-folder chain, are fewer than 1024 nodes yet past one change's operation budget, so they are split by operations, every change under the budget (itself under the G1 guard), and G holds every node", async () => {
  const { all } = await project(["a"], { discover: false, start: false, isBlob });
  const [a] = all as [Device];
  const blobs = Array.from({ length: 300 }, (_, i) => ({
    path: `${Array.from({ length: 15 }, (_, k) => `d${i}x${k}`).join("/")}/f.bin`,
    nodeId: id32(i + 1),
    content: content(i + 1),
  }));
  const text = { path: "a/b/note.md", nodeId: id32(0xfffff), url: generateAutomergeUrl() };
  const before = A.getAllChanges(a.index.doc()).length;
  writeNodes(a.index, PROJECT, [text], blobs, claim);
  const changes = A.getAllChanges(a.index.doc())
    .slice(before)
    .map((c) => A.decodeChange(c));
  const opsOf = changes.map((c) => c.ops.length);
  // Under the node cap, so only the operation count can split them; the budget stays under the guard.
  expect(blobs.length).toBeLessThan(BLOBS_PER_CHANGE);
  expect(OPS_PER_CHANGE).toBeLessThan(65_536);
  expect(opsOf.reduce((x, y) => x + y, 0)).toBeGreaterThan(OPS_PER_CHANGE);
  expect(Math.max(...opsOf)).toBeLessThanOrEqual(OPS_PER_CHANGE);
  expect(changes.length).toBeGreaterThan(1);
  // The text node is in the first change, and every blob node is there once.
  expect(changes[0]?.ops.some((op) => op.action === "set" && op.value === "text")).toBe(true);
  expect(blobNodesOf(a)).toHaveLength(300);
});
