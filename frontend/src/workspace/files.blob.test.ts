import { next as A } from "@automerge/automerge";
import { generateAutomergeUrl } from "@automerge/automerge-repo";
import { blobClaimIdentity, blobContentString, blobNodeId, toHex } from "@inkwell/protocol";
import { afterEach, expect, it, vi } from "vitest";
import { materialize, nodesOf as nodesFrom, referencedOf, writeNodes } from "../store/fileIndex";
import {
  blobNodesOf,
  type Device,
  nodesOf,
  PROJECT,
  project,
  quiet,
  shutdownLive,
  until,
} from "./ed1kit";

afterEach(shutdownLive);

const isBlob = (p: string) => /\.(png|bin)$/.test(p);
const claim = { name: "A", peer: "a" };
const utf8 = new TextEncoder();

/** The bytes of a test file: `n` bytes of a pattern that depends on `seed`. */
const bytes = (seed: number, n = 8) =>
  Uint8Array.from({ length: n }, (_, i) => (seed * 31 + i) % 251);

/** The hash this suite's Go (the fake) gives bytes: SHA-256 stands for BLAKE3, only equality matters. */
async function hashOf(b: Uint8Array): Promise<string> {
  return toHex(new Uint8Array(await crypto.subtle.digest("SHA-256", new Uint8Array(b))));
}

/** The node id and `content` a pass writes for `b` at `path`. */
async function nodeFor(path: string, b: Uint8Array) {
  const hash = await hashOf(b);
  const nodeId = blobNodeId(PROJECT, hash, b.length, path);
  const content = blobContentString({ hash, size: b.length });
  return { hash, nodeId, content, identity: blobClaimIdentity(nodeId, content) };
}

const startAll = (all: Device[]) => {
  for (const d of all) d.docs.start(d.index);
};

/** A project of discovering devices that keep `.png` and `.bin` files as bytes. */
const blobProject = (ids: string[], opts: Parameters<typeof project>[1] = {}) =>
  project(ids, { discover: true, start: false, isBlob, ...opts });

/** The notShared banner of `d`, as `path: reason`, sorted. */
function notShared(d: Device): string[] {
  const b = d.docs.banners.find((x) => x.kind === "notShared");
  return b && b.kind === "notShared" ? b.files.map((f) => `${f.path}: ${f.reason}`).sort() : [];
}

/** Go's requests of `op` on `d`, as paths. */
const asked = (d: Device, op: string) => d.disk.log.filter(([o]) => o === op).map(([, p]) => p);

/** Every change of G, decoded. */
const changesOf = (d: Device) => A.getAllChanges(d.index.doc()).map((c) => A.decodeChange(c));

/** The blob nodes a change creates (`type` set to « blob »), and the keys its operations set. */
const blobsMadeBy = (c: A.DecodedChange) =>
  c.ops.filter((op) => op.action === "set" && op.key === "type" && op.value === "blob").length;

it("FM1b1-T1 BN-3 a blob file found in the folder: PutBlob, the mark, one change that creates type, name, parent and content (an ImmutableString), Referenced, then the settlement; Bob's G holds the node", async () => {
  const { net, all } = await blobProject(["a", "b"]);
  const [a, b] = all as [Device, Device];
  const file = bytes(1, 40);
  a.disk.blobs.set("img/logo.png", file);
  startAll(all);
  await until(net, all, () => blobNodesOf(b).length, 1);
  await quiet(net, all);
  const order = ["putBlob", "mark", "referenced", "settle:attested"];
  // The start tells Go first that G holds no blob (empty set, FM1b1-T12b); the pass then runs in order.
  const ops = a.disk.log.filter(([op]) => order.includes(op));
  expect(ops[0]).toEqual(["referenced", "0"]);
  expect(ops.slice(1).map(([op]) => op)).toEqual(order);
  const want = await nodeFor("img/logo.png", file);
  // One change creates the node's four keys: its map, type, name, parent and content, a scalar string.
  const made = changesOf(a).filter((c) => blobsMadeBy(c) > 0);
  expect(made).toHaveLength(1);
  const keys = (made[0] as A.DecodedChange).ops
    .filter((op) => op.action === "set")
    .map((op) => op.key);
  expect(keys).toEqual(expect.arrayContaining(["type", "name", "parent", "content"]));
  const node = a.index.doc().nodes[want.nodeId] as unknown as Record<string, unknown>;
  expect(node.content).toBeInstanceOf(A.ImmutableString);
  expect(String(node.content)).toBe(want.content);
  // Bob's G holds it, and his tree carries the blob (BN-6).
  const [theirs] = blobNodesOf(b);
  expect(theirs).toMatchObject({
    id: want.nodeId,
    name: "logo.png",
    blob: { hash: want.hash, size: 40 },
  });
  expect(b.disk.blobTree.get("img/logo.png")).toEqual({ hash: want.hash, size: 40 });
  expect(a.disk.claims.size).toBe(0);
});

it("FM1b1-T2a BN-6 #tree() sends the blob entries, their hash and size, on the device that published and on the one that received", async () => {
  const { net, all } = await blobProject(["a", "b"]);
  const [a, b] = all as [Device, Device];
  const one = bytes(2, 3);
  const two = bytes(3, 100);
  a.disk.blobs.set("one.png", one);
  a.disk.blobs.set("dir/two.bin", two);
  startAll(all);
  await until(net, all, () => [blobNodesOf(a).length, blobNodesOf(b).length], [2, 2]);
  await quiet(net, all);
  const want = new Map([
    ["one.png", { hash: await hashOf(one), size: 3 }],
    ["dir/two.bin", { hash: await hashOf(two), size: 100 }],
  ]);
  expect(a.disk.blobTree).toEqual(want);
  expect(b.disk.blobTree).toEqual(want);
});

it("FM1b1-T2b BN-6 a text and a blob at one folded path: the smaller id keeps the name and the other is suffixed; a size-fault node keeps its path and is not sent", async () => {
  const { net, all } = await blobProject(["a"]);
  const [a] = all as [Device];
  const url = generateAutomergeUrl();
  const emptyHash = "af1349b9f5f9a1a6a0404dea36dcc9499bcb25c9adc112b7cc9a93cae41f3262";
  const good = await nodeFor("pic.png", bytes(4, 6));
  writeNodes(
    a.index,
    PROJECT,
    [{ path: "PIC.png", nodeId: "ff".repeat(16), url }],
    [
      { path: "pic.png", nodeId: good.nodeId, content: good.content },
      // The empty file's hash with a size of 5 can be no file's (BN-9): a fault of the node.
      { path: "fault.png", nodeId: "11".repeat(16), content: `blake3:${emptyHash}:5` },
    ],
    claim,
  );
  const placed = materialize(a.index.doc()).filter((p) => /^pic\.png$/i.test(p.plain));
  expect(placed).toHaveLength(2);
  const [keeps, other] = placed.sort((x, y) => (x.node.id < y.node.id ? -1 : 1)) as [
    (typeof placed)[0],
    (typeof placed)[0],
  ];
  expect(keeps.homonym).toBe(false);
  expect(other.homonym).toBe(true);
  expect(other.path).toBe(other.plain.replace(".png", ` (${other.node.id.slice(0, 6)}).png`));
  // The fault node keeps its path (a file of hers there is no discovery's), and nothing is asked for it.
  a.disk.blobs.set("fault.png", bytes(5));
  startAll(all);
  await quiet(net, all);
  expect(materialize(a.index.doc()).some((p) => p.path === "fault.png")).toBe(true);
  expect(a.disk.blobTree.has("fault.png")).toBe(false);
  expect(a.disk.blobTree.has(keeps.node.type === "blob" ? keeps.path : other.path)).toBe(true);
  expect(asked(a, "putBlob")).toEqual([]);
});

it("FM1b1-T3a BN-3 referencedOf(G) lists the hashes of the well-formed blob nodes, the trashed ones included, and none of a malformed node", async () => {
  const { all } = await blobProject(["a"]);
  const [a] = all as [Device];
  const live = await nodeFor("live.png", bytes(6));
  const trashed = await nodeFor("trashed.png", bytes(7));
  writeNodes(
    a.index,
    PROJECT,
    [],
    [
      { path: "live.png", nodeId: live.nodeId, content: live.content },
      { path: "trashed.png", nodeId: trashed.nodeId, content: trashed.content },
    ],
    claim,
  );
  a.index.change((d) => {
    (d.nodes[trashed.nodeId] as unknown as Record<string, unknown>).trashed = true;
  });
  // A malformed node of a third hash, whose text-typed content is valid grammar.
  a.index.change((d) => {
    (d.nodes as Record<string, unknown>)["22".repeat(16)] = {
      type: new A.ImmutableString("blob"),
      name: new A.ImmutableString("bad.png"),
      parent: null,
      content: `blake3:${"ab".repeat(32)}:3`,
    };
  });
  expect(referencedOf(a.index.doc()).map(toHex)).toEqual([live.hash, trashed.hash].sort());
  expect(referencedOf(undefined)).toEqual([]);
});

it("FM1b1-T3b BN-3 Referenced is sent after the node's change, on both devices", async () => {
  const { net, all } = await blobProject(["a", "b"]);
  const [a, b] = all as [Device, Device];
  const file = bytes(8, 9);
  a.disk.blobs.set("p.png", file);
  const seen: [string, number][] = [];
  for (const d of all) {
    const set = d.disk.setReferenced.bind(d.disk);
    vi.spyOn(d.disk, "setReferenced").mockImplementation(async (hashes) => {
      seen.push([d.id, blobNodesOf(d).length]);
      return set(hashes);
    });
  }
  startAll(all);
  await until(net, all, () => [a.disk.referenced.length, b.disk.referenced.length], [1, 1]);
  const hash = await hashOf(file);
  expect(a.disk.referenced).toEqual([hash]);
  expect(b.disk.referenced).toEqual([hash]);
  // Each device's node was in G when it sent the hash, and it was sent once; the only other message is the
  // start's empty set (FM1b1-T12b), sent before any node.
  expect(seen.filter(([, n]) => n > 0).sort()).toEqual([
    ["a", 1],
    ["b", 1],
  ]);
  expect(seen.filter(([, n]) => n === 0).sort()).toEqual([
    ["a", 0],
    ["b", 0],
  ]);
});

it("FM1b1-T4a FD-4 an opted-out blob file never reaches PutBlob and is listed", async () => {
  const { net, all } = await blobProject(["a"]);
  const [a] = all as [Device];
  a.disk.blobs.set("s.png", bytes(9));
  a.disk.rules.push({ path: "s.png", folder: false });
  startAll(all);
  await quiet(net, all);
  expect(asked(a, "putBlob")).toEqual([]);
  expect(a.disk.stored.size).toBe(0);
  expect(nodesOf(a)).toBe(0);
  expect(notShared(a)).toEqual(["s.png: optedOut"]);
});

it("FM1b1-T4b FD-4 a file Go owns is refused its claim: nothing is published, nothing is listed", async () => {
  const { net, all } = await blobProject(["a"]);
  const [a] = all as [Device];
  a.disk.blobs.set("o.png", bytes(10));
  // Go claims the path after the listing was read (an earlier claim of the same path).
  a.disk.onPut = (path) => a.disk.records.set(path, { recorded: "", point: undefined });
  startAll(all);
  await quiet(net, all);
  expect(asked(a, "putBlob")).toEqual(["o.png"]);
  expect(nodesOf(a)).toBe(0);
  expect(a.disk.claims.size).toBe(0);
  expect(notShared(a)).toEqual([]);
});

it("FM1b1-T4c FD-4 a retired path: the same bytes are refused and listed, other bytes are published as a new file", async () => {
  const { net, all } = await blobProject(["a", "b"]);
  const [a, b] = all as [Device, Device];
  const old = bytes(11);
  a.disk.blobs.set("r.png", old);
  a.disk.retired.set("r.png", `blob:${await hashOf(old)}`);
  startAll(all);
  await quiet(net, all);
  expect(nodesOf(a)).toBe(0);
  expect(notShared(a)).toEqual(["r.png: retired"]);
  const fresh = bytes(12);
  a.disk.blobs.set("r.png", fresh);
  a.disk.emitListed();
  await until(net, all, () => blobNodesOf(b).length, 1);
  expect(blobNodesOf(b)[0]?.blob?.hash).toBe(await hashOf(fresh));
  expect(notShared(a)).toEqual([]);
});

it("FM1b1-T4d FD-4 a crash after PutBlob and before the mark: the next start resumes the claim by its node id and writes the node once", async () => {
  const { net, all } = await blobProject(["a", "b"]);
  const [a, b] = all as [Device, Device];
  const file = bytes(13);
  a.disk.blobs.set("c.png", file);
  a.disk.afterPut = () => {
    throw new Error("the page went away");
  };
  startAll(all);
  await quiet(net, all);
  const want = await nodeFor("c.png", file);
  expect(nodesOf(a)).toBe(0);
  expect([...a.disk.claims]).toEqual([["c.png", { doc: want.identity, written: false }]]);
  a.docs.stop();
  a.disk.afterPut = undefined;
  const again = a.remake();
  again.start(a.index);
  await until(net, all, () => blobNodesOf(b).length, 1);
  await quiet(net, all);
  expect(blobNodesOf(a).map((n) => n.id)).toEqual([want.nodeId]);
  expect(a.disk.claims.size).toBe(0);
  expect(a.disk.log.filter(([op]) => op === "mark")).toHaveLength(1);
  expect(a.disk.log.map(([op]) => op).filter((op) => op.startsWith("settle"))).toEqual([
    "settle:attested",
  ]);
  again.stop();
});

it("FM1b1-T4j FD-4 a transient refusal (quota, too big) at the resume leaves the claim pending, nothing is retired; the next start publishes the file", async () => {
  const { net, all } = await blobProject(["a", "b"]);
  const [a, b] = all as [Device, Device];
  const file = bytes(14);
  a.disk.blobs.set("t.png", file);
  a.disk.afterPut = () => {
    throw new Error("the page went away");
  };
  startAll(all);
  await quiet(net, all);
  const want = await nodeFor("t.png", file);
  expect([...a.disk.claims]).toEqual([["t.png", { doc: want.identity, written: false }]]);
  a.docs.stop();
  a.disk.afterPut = undefined;
  a.disk.stored.clear();
  a.disk.quota = 1; // Go refuses the resume for room
  const again = a.remake();
  again.start(a.index);
  await quiet(net, all);
  await again.settled();
  expect([...a.disk.claims]).toEqual([["t.png", { doc: want.identity, written: false }]]);
  expect(a.disk.log.map(([op]) => op).filter((op) => op.startsWith("settle"))).toEqual([]);
  expect(nodesOf(a)).toBe(0);
  again.stop();
  a.disk.quota = Number.POSITIVE_INFINITY;
  const third = a.remake();
  third.start(a.index);
  await until(net, all, () => blobNodesOf(b).length, 1);
  await quiet(net, all);
  expect(blobNodesOf(a).map((n) => n.id)).toEqual([want.nodeId]);
  expect(a.disk.claims.size).toBe(0);
  third.stop();
});

it("FM1b1-T4k FD-4 a resume refused as too big proves other bytes: the claim settles retired and the file is listed « tooBig »", async () => {
  const { net, all } = await blobProject(["a", "b"]);
  const [a, b] = all as [Device, Device];
  a.disk.blobs.set("k.png", bytes(24, 8));
  a.disk.afterPut = () => {
    throw new Error("the page went away");
  };
  startAll(all);
  await quiet(net, all);
  expect(a.disk.claims.size).toBe(1);
  a.docs.stop();
  a.disk.afterPut = undefined;
  a.disk.blobLimit = 10;
  a.disk.blobs.set("k.png", bytes(25, 20)); // her editor saved a larger file meanwhile
  const again = a.remake();
  again.start(a.index);
  await quiet(net, all);
  await again.settled();
  expect(a.disk.claims.size).toBe(0);
  expect(a.disk.log.map(([op]) => op).filter((op) => op.startsWith("settle"))).toEqual([
    "settle:retired",
  ]);
  again.stop();
  const third = a.remake(); // the next pass finds the file as a new one
  third.start(a.index);
  await quiet(net, all);
  await third.settled();
  const banner = third.banners.find((x) => x.kind === "notShared");
  expect(
    banner?.kind === "notShared" ? banner.files.map((f) => `${f.path}: ${f.reason}`) : [],
  ).toEqual(["k.png: tooBig"]);
  expect(blobNodesOf(b)).toHaveLength(0);
  third.stop();
});

it("FM1b1-T4e FD-4 a crash after the mark: the node is never written again, the claim settles retired and the file is kept", async () => {
  const { net, all } = await blobProject(["a", "b"]);
  const [a, b] = all as [Device, Device];
  const file = bytes(14);
  a.disk.blobs.set("m.png", file);
  a.disk.afterMark = () => {
    throw new Error("the page went away after the mark");
  };
  startAll(all);
  await quiet(net, all);
  expect(a.disk.claims.get("m.png")?.written).toBe(true);
  a.docs.stop();
  a.disk.afterMark = undefined;
  const again = a.remake();
  again.start(a.index);
  await quiet(net, all);
  await again.settled();
  expect(a.disk.claims.size).toBe(0);
  expect(nodesOf(a)).toBe(0);
  expect(nodesOf(b)).toBe(0);
  expect(a.disk.blobs.get("m.png")).toEqual(file); // never deleted
  expect(a.disk.retired.get("m.png")).toBe(`blob:${await hashOf(file)}`);
  again.stop();
});

/** Alice publishes `path`, but her page goes away before the claim is settled: the node is in G, the claim pending. */
async function crashedAfterNode(path: string, file: Uint8Array) {
  const set = await blobProject(["a", "b"]);
  const [a] = set.all as [Device, Device];
  a.disk.blobs.set(path, file);
  const settle = a.disk.settleClaim.bind(a.disk);
  let crash = true;
  vi.spyOn(a.disk, "settleClaim").mockImplementation(async (p, doc, outcome) => {
    if (crash) throw new Error("the page went away before the settlement");
    return settle(p, doc, outcome);
  });
  startAll(set.all);
  await quiet(set.net, set.all);
  crash = false;
  return set;
}

it("FM1b1-T4f FD-4 a node in G with its claim pending is only attested: no second PutBlob, no second node", async () => {
  const file = bytes(15);
  const { net, all } = await crashedAfterNode("n.png", file);
  const [a] = all as [Device, Device];
  expect(a.disk.claims.size).toBe(1);
  expect(nodesOf(a)).toBe(1);
  a.docs.stop();
  const again = a.remake();
  again.start(a.index);
  await quiet(net, all);
  await again.settled();
  expect(a.disk.claims.size).toBe(0);
  expect(nodesOf(a)).toBe(1);
  expect(asked(a, "putBlob")).toEqual(["n.png"]);
  expect(a.disk.log.map(([op]) => op).filter((op) => op.startsWith("settle"))).toEqual([
    "settle:attested",
  ]);
  again.stop();
});

it("FM1b1-T4g FD-4 a node a peer replaced and moved is still the claim's: attested, found by its id, no second node", async () => {
  const file = bytes(16);
  const { net, all } = await crashedAfterNode("old/n.png", file);
  const [a] = all as [Device, Device];
  const want = await nodeFor("old/n.png", file);
  // The peer's version: other bytes (a replacement keeps the node and changes `content`) under another name.
  const theirs = await nodeFor("elsewhere.png", bytes(17, 20));
  a.index.change((d) => {
    const n = d.nodes[want.nodeId] as unknown as Record<string, unknown>;
    n.content = new A.ImmutableString(theirs.content);
    n.name = new A.ImmutableString("elsewhere.png");
    n.parent = null;
  });
  expect(nodesFrom(a.index.doc()).find((n) => n.id === want.nodeId)?.blob?.size).toBe(20);
  a.docs.stop();
  const again = a.remake();
  again.start(a.index);
  await quiet(net, all);
  await again.settled();
  expect(a.disk.claims.size).toBe(0);
  expect(nodesOf(a)).toBe(1);
  expect(asked(a, "putBlob")).toEqual(["old/n.png"]);
  expect(a.disk.log.map(([op]) => op).filter((op) => op.startsWith("settle"))).toEqual([
    "settle:attested",
  ]);
  again.stop();
});

it("FM1b1-T4h FD-4 other bytes on the disk at the resume: the old claim is retired, then the file is published as a new one", async () => {
  const { net, all } = await blobProject(["a", "b"]);
  const [a, b] = all as [Device, Device];
  a.disk.blobs.set("h.png", bytes(18));
  a.disk.afterPut = () => {
    throw new Error("the page went away");
  };
  startAll(all);
  await quiet(net, all);
  expect(a.disk.claims.size).toBe(1);
  a.docs.stop();
  a.disk.afterPut = undefined;
  const fresh = bytes(19, 12);
  a.disk.blobs.set("h.png", fresh); // her editor saved other bytes meanwhile
  const again = a.remake();
  again.start(a.index);
  await until(net, all, () => blobNodesOf(b).length, 1);
  await quiet(net, all);
  expect(blobNodesOf(b)[0]?.blob).toEqual({ hash: await hashOf(fresh), size: 12 });
  expect(a.disk.claims.size).toBe(0);
  expect(a.disk.log.map(([op]) => op).filter((op) => op.startsWith("settle"))).toEqual([
    "settle:retired",
    "settle:attested",
  ]);
  expect(a.disk.blobs.get("h.png")).toEqual(fresh);
  again.stop();
});

it("FM1b1-T4i FD-4 a pending claim, not marked, whose node is absent and whose file is gone: PutBlob answers absent, the claim settles retired, nothing is deleted and no node is written", async () => {
  const { net, all } = await blobProject(["a", "b"]);
  const [a] = all as [Device, Device];
  a.disk.blobs.set("g.png", bytes(20));
  a.disk.afterPut = () => {
    throw new Error("the page went away");
  };
  startAll(all);
  await quiet(net, all);
  expect(a.disk.claims.size).toBe(1);
  a.docs.stop();
  a.disk.afterPut = undefined;
  a.disk.blobs.delete("g.png"); // the file went away with the crash
  const again = a.remake();
  again.start(a.index);
  await quiet(net, all);
  await again.settled();
  expect(asked(a, "putBlob")).toEqual(["g.png", "g.png"]);
  expect(a.disk.claims.size).toBe(0);
  expect(a.disk.log.map(([op]) => op).filter((op) => op.startsWith("settle"))).toEqual([
    "settle:retired",
  ]);
  expect(nodesOf(a)).toBe(0);
  expect(a.disk.log.filter(([op]) => op === "mark")).toEqual([]);
  again.stop();
});

it("FM1b1-T6 BN-6 a pass with 1025 blob files writes two changes of G, 1024 blob nodes and 1, the text nodes in the first", {
  timeout: 90_000,
}, async () => {
  const { net, all } = await blobProject(["a", "b"]);
  const [a, b] = all as [Device, Device];
  for (let i = 0; i < 1025; i++)
    a.disk.blobs.set(`blobs/f${String(i).padStart(4, "0")}.bin`, bytes(i, 4 + (i % 3)));
  a.disk.files.set("note.md", "# note\n");
  startAll(all);
  await until(net, all, () => blobNodesOf(b).length, 1025, { maxRounds: 60 });
  const changes = changesOf(a);
  const made = changes.filter((c) => blobsMadeBy(c) > 0);
  expect(made.map(blobsMadeBy)).toEqual([1024, 1]);
  const makesText = (c: A.DecodedChange) =>
    c.ops.some((op) => op.action === "set" && op.key === "type" && op.value === "text");
  expect(made.map(makesText)).toEqual([true, false]);
  expect(blobNodesOf(a)).toHaveLength(1025);
});

it("FM1b1-T7 FD-8 a blob file over the file limit is listed « tooBig » and one the project's quota refuses « quota »: nothing of them is published", async () => {
  const { net, all } = await blobProject(["a", "b"]);
  const [a, b] = all as [Device, Device];
  a.disk.blobLimit = 10;
  a.disk.quota = 15;
  a.disk.blobs.set("a1.png", bytes(21, 8));
  a.disk.blobs.set("big.png", bytes(22, 20));
  a.disk.blobs.set("q.png", bytes(23, 9)); // 8 + 9 bytes stored: past the quota of 15
  startAll(all);
  await until(net, all, () => blobNodesOf(b).length, 1);
  await quiet(net, all);
  expect(notShared(a)).toEqual(["big.png: tooBig", "q.png: quota"]);
  expect(blobNodesOf(a).map((n) => n.name)).toEqual(["a1.png"]);
  expect(a.disk.claims.size).toBe(0);
});

it("FM1b1-T9a FD-1 her file with the bytes of a blob node G removed is never published again: PutBlob gives its node id, G's history shows it removed, so no node is written and the claim settles retired", async () => {
  const { net, all } = await blobProject(["a", "b"]);
  const [a, b] = all as [Device, Device];
  const file = bytes(24);
  a.disk.blobs.set("x.png", file);
  a.docs.start(a.index);
  await until(net, all, () => blobNodesOf(b).length, 1);
  const want = await nodeFor("x.png", file);
  // The node is removed from G (its history keeps that it was made).
  a.index.change((d) => {
    delete d.nodes[want.nodeId];
  });
  await until(net, all, () => blobNodesOf(b).length, 0);
  b.disk.blobs.set("x.png", file); // the same bytes at the same path on Bob's disk
  b.docs.start(b.index);
  await quiet(net, all);
  await b.docs.discover();
  expect(nodesOf(b)).toBe(0);
  expect(nodesOf(a)).toBe(0);
  expect(notShared(b)).toEqual(["x.png: retired"]);
  expect(b.disk.claims.size).toBe(0);
  expect(b.disk.log.map(([op]) => op).filter((op) => op.startsWith("settle"))).toEqual([
    "settle:retired",
  ]);
  expect(b.disk.blobs.get("x.png")).toEqual(file);
  // Go keeps the path retired: the next pass is refused the same bytes, and other bytes are a new file.
  const putsBefore = b.disk.log.filter(([op, p]) => op === "putBlob" && p === "x.png").length;
  b.disk.emitListed();
  await quiet(net, all);
  expect(nodesOf(b)).toBe(0);
  expect(notShared(b)).toEqual(["x.png: retired"]);
  // Go remembers the bytes it refused: this pass did not even ask it to read the file again.
  expect(b.disk.log.filter(([op, p]) => op === "putBlob" && p === "x.png")).toHaveLength(
    putsBefore,
  );
  b.disk.blobs.set("x.png", bytes(25));
  b.disk.emitListed();
  await until(net, all, () => blobNodesOf(b).length, 1);
});

it("FM1b1-T9b FD-1 a removal that arrives between PutBlob and the node's write settles the claim retired: no node is written", async () => {
  const { net, all } = await blobProject(["a", "b"]);
  const [a, b] = all as [Device, Device];
  const file = bytes(26);
  a.disk.blobs.set("y.png", file);
  const want = await nodeFor("y.png", file);
  a.disk.afterMark = () => {
    // A node of that id is made and removed in G while the pass runs.
    writeNodes(
      a.index,
      PROJECT,
      [],
      [{ path: "y.png", nodeId: want.nodeId, content: want.content }],
      claim,
    );
    a.index.change((d) => {
      delete d.nodes[want.nodeId];
    });
  };
  startAll(all);
  await quiet(net, all);
  expect(nodesOf(a)).toBe(0);
  expect(nodesOf(b)).toBe(0);
  expect(a.disk.claims.size).toBe(0);
  expect(a.disk.log.map(([op]) => op).filter((op) => op.startsWith("settle"))).toEqual([
    "settle:retired",
  ]);
  expect(notShared(a)).toEqual(["y.png: retired"]);
  expect(a.disk.blobs.get("y.png")).toEqual(file);
});

it("FM1b1-T11 ED-13 a project at 255 text nodes still publishes its blob files, and blob nodes never count against the 256", {
  timeout: 90_000,
}, async () => {
  const { net, all } = await blobProject(["a"]);
  const [a] = all as [Device];
  writeNodes(
    a.index,
    PROJECT,
    Array.from({ length: 255 }, (_, i) => ({
      path: `t${i}.md`,
      nodeId: i.toString(16).padStart(32, "0"),
      url: generateAutomergeUrl(),
    })),
    [],
    claim,
  );
  for (let i = 0; i < 4; i++) a.disk.blobs.set(`img${i}.png`, bytes(30 + i));
  a.disk.files.set("one.md", "1\n");
  a.disk.files.set("two.md", "2\n");
  startAll(all);
  await until(net, all, () => blobNodesOf(a).length, 4, { maxRounds: 60 });
  await quiet(net, all);
  // The 256th text node goes, the 257th is past the bound; four blob nodes were no part of the count.
  expect(notShared(a)).toEqual(["two.md: nodes"]);
  expect(nodesFrom(a.index.doc()).filter((n) => n.type === "text")).toHaveLength(256 + 1); // + the root's
});

it("FM1b1-T11b ED-13 blob nodes already in G are no part of the 256 either", {
  timeout: 90_000,
}, async () => {
  const { net, all } = await blobProject(["a"]);
  const [a] = all as [Device];
  const nodes = await Promise.all([0, 1, 2, 3].map((i) => nodeFor(`img${i}.png`, bytes(50 + i))));
  writeNodes(
    a.index,
    PROJECT,
    Array.from({ length: 255 }, (_, i) => ({
      path: `t${i}.md`,
      nodeId: i.toString(16).padStart(32, "0"),
      url: generateAutomergeUrl(),
    })),
    nodes.map((n, i) => ({ path: `img${i}.png`, nodeId: n.nodeId, content: n.content })),
    claim,
  );
  for (let i = 0; i < 4; i++) a.disk.blobs.set(`img${i}.png`, bytes(50 + i));
  a.disk.files.set("one.md", "1\n");
  a.disk.files.set("two.md", "2\n");
  startAll(all);
  await quiet(net, all);
  expect(notShared(a)).toEqual(["two.md: nodes"]);
});

it("FM1b1-T12 BN-3 a restart derives Referenced from G at the first reconciliation, before any pass", async () => {
  const { net, all } = await blobProject(["a"], { discover: false });
  const [a] = all as [Device];
  const one = await nodeFor("one.png", bytes(40));
  const two = await nodeFor("two.png", bytes(41));
  writeNodes(
    a.index,
    PROJECT,
    [],
    [
      { path: "one.png", nodeId: one.nodeId, content: one.content },
      { path: "two.png", nodeId: two.nodeId, content: two.content },
    ],
    claim,
  );
  expect(a.disk.referenced).toEqual([]);
  startAll(all);
  await quiet(net, all);
  expect(a.disk.referenced).toEqual([one.hash, two.hash].sort());
  expect(asked(a, "putBlob")).toEqual([]);
  // A restart: a new page over the same G tells Go again, Go having forgotten.
  a.docs.stop();
  a.disk.referenced = [];
  const again = a.remake();
  again.start(a.index);
  await quiet(net, all);
  expect(a.disk.referenced).toEqual([one.hash, two.hash].sort());
  again.stop();
});

it("FM1b1-T12b BN-3 a start whose G holds no blob node still tells Go once that the set is empty, so Go's GC is enabled", async () => {
  const { net, all } = await blobProject(["a"], { discover: false });
  const [a] = all as [Device];
  startAll(all);
  await quiet(net, all);
  expect(a.disk.log.filter(([op]) => op === "referenced")).toEqual([["referenced", "0"]]);
  // A restart: Go forgot, so the empty set is sent again.
  a.docs.stop();
  const again = a.remake();
  again.start(a.index);
  await quiet(net, all);
  expect(a.disk.log.filter(([op]) => op === "referenced")).toEqual([
    ["referenced", "0"],
    ["referenced", "0"],
  ]);
  again.stop();
});

/** `n` blob nodes in G of `d`, flat, with distinct hashes (BN-6). */
function fillBlobs(d: Device, n: number): void {
  const nodes = Array.from({ length: n }, (_, i) => ({
    path: `b${String(i).padStart(5, "0")}.png`,
    nodeId: (i + 1).toString(16).padStart(32, "0"),
    content: `blake3:${(i + 1).toString(16).padStart(64, "0")}:8`,
  }));
  writeNodes(d.index, PROJECT, [], nodes, claim);
}

it("FM1b1-T13a BN-6 a tree of more than 10 000 entries (ADR 0023) is never sent whole: the text entries first, then the blob entries in path order up to the bound; the others are listed « nodes », never sent", {
  timeout: 90_000,
}, async () => {
  const { net, all } = await blobProject(["a"], { discover: false });
  const [a] = all as [Device];
  fillBlobs(a, 10_001);
  startAll(all);
  await quiet(net, all);
  // main.typ is one entry: 9 999 blob entries fit, the two last paths do not.
  expect(a.disk.blobTree.size).toBe(9_999);
  expect(a.disk.blobTree.has("b09998.png")).toBe(true);
  expect(a.disk.blobTree.has("b09999.png")).toBe(false);
  expect(notShared(a)).toEqual(["b09999.png: nodes", "b10000.png: nodes"]);
});

it("FM1b1-T13b BN-6 discovery stops publishing blob nodes once G's node count would pass 10 000: the other files are listed « nodes »", {
  timeout: 90_000,
}, async () => {
  const { net, all } = await blobProject(["a"]);
  const [a] = all as [Device];
  fillBlobs(a, 9_997);
  for (const n of ["z1.png", "z2.png", "z3.png"]) a.disk.blobs.set(n, bytes(n.charCodeAt(1), 5));
  startAll(all);
  await quiet(net, all);
  expect(asked(a, "putBlob").sort()).toEqual(["z1.png", "z2.png"]);
  expect(notShared(a)).toEqual(["z3.png: nodes"]);
  expect(a.disk.blobTree.size).toBe(9_999);
});
