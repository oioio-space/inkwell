// @vitest-environment node
import { next as A } from "@automerge/automerge";
import { blobClaimIdentity, blobNodeId, dirNodeId, toHex } from "@inkwell/protocol";
import fc from "fast-check";
import { afterEach, beforeAll, describe, expect, it } from "vitest";
import type { SimNet } from "../net/simnet";
import { materialize } from "../store/fileIndex";
import { ExternalEditError, RefusedError } from "../store/GoStorageAdapter";
import { type FileDoc, fileGenesis } from "../store/genesis";
import { encodeSyncPoint } from "../store/syncPoint";
import {
  alone,
  at,
  blobBytes,
  blobContentOf,
  blobNodesOf,
  crashed,
  type Device,
  line,
  mineInG,
  nodesOf,
  openFile,
  PROJECT,
  project,
  quiet,
  shutdownLive,
  startAgain,
  startAll,
  type,
  until,
} from "./ed1kit";
import { KEPT } from "./files.svelte";
import { MemoryStorage } from "./memoryStorage";

// FM1c-2a1 (docs/protocol/spec.md §4.10.3, FO-2 to FO-10): the rank of a found file, its bound, adoption by path,
// folders looked up by path, a blob published in two requests, the resumption of a ranked claim, and an id taken
// between its choice and the node (the claim, what she typed, what the page says).

afterEach(shutdownLive);

const isBlob = (p: string) => p.endsWith(".png");
const ranked = (path: string, text: string, rank: number) =>
  fileGenesis(PROJECT, path, text, rank === 1 ? undefined : String(rank));
const dirId = (path: string, rank: number) => toHex(dirNodeId(PROJECT, path, rank));

/** `d` renames node `id` to `name`, under `parent` when given: one change of G, hers (FM1c-3 brings the gesture). */
function move(d: Device, id: string, name: string, parent?: string | null): void {
  d.index.change((g) => {
    const n = g.nodes[id] as { name: A.ImmutableString; parent: A.ImmutableString | null };
    n.name = new A.ImmutableString(name);
    if (parent !== undefined) n.parent = parent === null ? null : new A.ImmutableString(parent);
  });
  mineInG(d);
}

/** The visible tree of `d`: node id → plain path, for the files. */
const treeOf = (d: Device) =>
  Object.fromEntries(
    materialize(d.index.doc())
      .filter((p) => p.plain !== "main.typ" && !p.url.startsWith("root"))
      .map((p) => [p.node.id, p.plain]),
  );
const pathOf = (d: Device, id: string) => treeOf(d)[id];
const settles = (d: Device) =>
  d.disk.log.filter(([op]) => op.startsWith("settle")).map(([op]) => op);
const reasons = (d: Device) => {
  const b = d.docs.banners.find((x) => x.kind === "notShared");
  return b?.kind === "notShared" ? b.files.map((f) => `${f.path}: ${f.reason}`) : [];
};
/** Go cannot take her file for now. */
const REFUSES = () => {
  throw new Error("not now");
};
/** What the page says of a text that is now in the file of another name (FO-9). */
const elsewhere = (d: Device) => d.docs.banners.filter((x) => x.kind === "elsewhere");
/** The page of `d` goes and comes back: a new FileDocs over the same disk, storage and G. */
function restart(d: Device): void {
  d.docs.stop();
  d.docs = d.remake();
  d.docs.start(d.index);
}

/** Devices whose discovery runs, `files` on the first one's disk, published and settled everywhere. */
async function shared(files: Record<string, string>, ids = ["a", "b"], opts = {}) {
  const p = await project(ids, { discover: true, start: false, isBlob, ...opts });
  const a = p.all[0] as Device;
  for (const [path, text] of Object.entries(files)) a.disk.files.set(path, text);
  startAll(p.all);
  await until(
    p.net,
    p.all,
    () => p.all.map(nodesOf),
    ids.map(() => Object.keys(files).length),
  );
  await quiet(p.net, p.all);
  return { ...p, a, b: p.all[1] as Device };
}

/** `a` finds `text` at `path`, put there by another program. */
async function put(net: SimNet, all: Device[], a: Device, path: string, text: string) {
  a.disk.files.set(path, text);
  a.disk.emitListed();
  await quiet(net, all);
}

it("FM1c2a1-D1 FO-2 a file put back at the first path of a renamed one, same bytes: it is shared as rank 2, then as rank 3, and the renamed ones keep their names", async () => {
  const { net, all, a, b } = await shared({ "notes.md": "x\n" });
  const one = ranked("notes.md", "x\n", 1).nodeId;
  move(a, one, "old.md");
  await until(net, all, () => [at(a, "old.md"), at(b, "old.md")], ["x\n", "x\n"]);
  await put(net, all, a, "notes.md", "x\n");
  const two = ranked("notes.md", "x\n", 2).nodeId;
  await until(net, all, () => treeOf(b), { [one]: "old.md", [two]: "notes.md" });
  move(a, two, "older.md");
  await until(net, all, () => at(b, "older.md"), "x\n");
  await put(net, all, a, "notes.md", "x\n");
  const three = ranked("notes.md", "x\n", 3).nodeId;
  for (const d of all) {
    await until(net, all, () => treeOf(d), {
      [one]: "old.md",
      [two]: "older.md",
      [three]: "notes.md",
    });
    expect([at(d, "old.md"), at(d, "older.md"), at(d, "notes.md")]).toEqual(["x\n", "x\n", "x\n"]);
  }
  expect(a.disk.claims.size).toBe(0);
  expect(settles(a)).not.toContain("settle:retired");
});

it("FM1c2a1-D2 FO-2 two devices that find the same file at the old path derive the same rank: one node, no homonym", async () => {
  const { net, all, a, b } = await shared({ "notes.md": "x\n" });
  move(a, ranked("notes.md", "x\n", 1).nodeId, "old.md");
  await until(net, all, () => at(b, "old.md"), "x\n");
  for (const d of all) d.disk.files.set("notes.md", "x\n");
  for (const d of all) d.disk.emitListed();
  await until(net, all, () => all.map(nodesOf), [2, 2]);
  await quiet(net, all);
  expect(pathOf(b, ranked("notes.md", "x\n", 2).nodeId)).toBe("notes.md");
  expect(all.flatMap((d) => d.docs.banners)).toEqual([]);
});

it("FM1c2a1-D3 FO-2 a file whose rank 2 G shows removed is not shared again, and it is said", async () => {
  const { net, all, a, b } = await shared({ "notes.md": "x\n" });
  move(a, ranked("notes.md", "x\n", 1).nodeId, "old.md");
  await until(net, all, () => at(a, "old.md"), "x\n");
  await put(net, all, a, "notes.md", "x\n");
  const two = ranked("notes.md", "x\n", 2).nodeId;
  await until(net, all, () => pathOf(b, two), "notes.md");
  b.index.change((g) => {
    delete g.nodes[two];
  });
  await until(net, all, () => nodesOf(a), 1);
  await quiet(net, all);
  // Go's ApplyTree removes the unchanged copy of a node that left; the fake disk removes no file, so it is done here.
  a.disk.files.delete("notes.md");
  a.disk.records.delete("notes.md");
  a.disk.retired.delete("notes.md"); // as on a device that never had it: G alone tells
  a.disk.log.length = 0;
  await put(net, all, a, "notes.md", "x\n");
  expect(nodesOf(a)).toBe(1);
  expect(reasons(a)).toEqual(["notes.md: retired"]);
  expect(
    a.disk.log.filter(([op]) => op.startsWith("claim")),
    "nothing was claimed",
  ).toEqual([]);
});

it("FM1c2a1-O1 FO-4 opening a file with the bytes and the first path of a renamed one never takes it for that one: both files stay, and typing shares it as a file of its own", async () => {
  const { net, all, a, b } = await shared({ "notes.md": "x\n" });
  const one = ranked("notes.md", "x\n", 1);
  move(a, one.nodeId, "old.md");
  await until(net, all, () => at(b, "old.md"), "x\n");
  a.disk.files.set("notes.md", "x\n");
  await openFile(a, "notes.md"); // before any pass has seen it
  await quiet(net, all);
  expect(at(a, "old.md"), "the renamed file stays").toBe("x\n");
  expect(a.disk.log.filter(([op]) => op === "adopt")).toEqual([]);
  expect(a.docs.handleAt("notes.md")?.documentId).toBe(ranked("notes.md", "x\n", 2).documentId);
  type(a, "notes.md", "new ");
  await until(net, all, () => [at(b, "notes.md"), at(b, "old.md")], ["new x\n", "x\n"]);
});

it("FM1c2a1-O2 FO-4 a file with the bytes of a node that is at its path is that node, adopted in place whatever its salt", async () => {
  const { net, all, a, b } = await shared({ "notes.md": "x\n" });
  move(a, ranked("notes.md", "x\n", 1).nodeId, "old.md");
  await until(net, all, () => at(b, "old.md"), "x\n");
  // Bob has his own copy at the old path; no pass of his has seen it when Alice's node arrives.
  b.disk.files.set("notes.md", "x\n");
  await put(net, all, a, "notes.md", "x\n");
  await until(net, all, () => pathOf(b, ranked("notes.md", "x\n", 2).nodeId), "notes.md");
  b.disk.emitListed();
  await quiet(net, all);
  expect(all.map(nodesOf)).toEqual([2, 2]);
  expect([...b.disk.files.keys()].sort()).toEqual(["notes.md", "old.md"]);
  expect(b.docs.banners).toEqual([]);
});

/** `a` holds a claim of `notes.md` at rank `rank`, its page gone right after Go took it: pending, unmarked. */
async function cutAfterClaim(rank: number, opts: object = {}) {
  const storage = new MemoryStorage();
  const p = await shared({ "notes.md": "x\n" }, ["a", "b"], { storage: alone(storage), ...opts });
  for (let r = 1; r < rank; r++) {
    move(p.a, ranked("notes.md", "x\n", r).nodeId, `old${r}.md`);
    await until(p.net, p.all, () => at(p.b, `old${r}.md`), "x\n");
    if (r + 1 < rank) {
      await put(p.net, p.all, p.a, "notes.md", "x\n");
      await until(p.net, p.all, () => nodesOf(p.b), r + 1);
    }
  }
  p.a.disk.log.length = 0;
  p.a.disk.afterClaim = () => {
    throw new Error("the page went away");
  };
  await put(p.net, p.all, p.a, "notes.md", "x\n");
  p.a.disk.afterClaim = undefined;
  expect([...p.a.disk.claims]).toEqual([
    ["notes.md", { doc: ranked("notes.md", "x\n", rank).documentId, written: false }],
  ]);
  return p;
}

it("FM1c2a1-R1 FO-7 a ranked text cut between its claim and its document is resumed by its rank: one node, never « retiré du projet »", async () => {
  const { net, all, a, b } = await cutAfterClaim(3);
  restart(a);
  await until(net, all, () => pathOf(b, ranked("notes.md", "x\n", 3).nodeId), "notes.md");
  await until(net, all, () => a.disk.claims.size, 0);
  expect(settles(a)).toEqual(["settle:attested"]);
  expect(reasons(a)).toEqual([]);
  expect(all.map(nodesOf)).toEqual([3, 3]);
  expect(at(b, "notes.md")).toBe("x\n");
});

it("FM1c2a1-R2 FO-3 FO-7 a resumption out of time leaves the claim pending, says nothing false, and the next pass ends it", async () => {
  let now = 0;
  let step = 0;
  const { net, all, a, b } = await cutAfterClaim(3, {
    now: () => {
      now += step;
      return now;
    },
  });
  step = 10_000; // each reading of the clock is 10 s later: the time is over before rank 3
  restart(a);
  await quiet(net, all);
  expect([...a.disk.claims.keys()], "pending").toEqual(["notes.md"]);
  expect(settles(a)).toEqual([]);
  expect(reasons(a), "listed while it waits, never « retiré »").toEqual(["notes.md: ranks"]);
  step = 0;
  a.disk.emitListed();
  await until(net, all, () => pathOf(b, ranked("notes.md", "x\n", 3).nodeId), "notes.md");
  await until(net, all, () => a.disk.claims.size, 0);
  expect(settles(a)).toEqual(["settle:attested"]);
  expect(reasons(a)).toEqual([]);
});

it("FM1c2a1-R4 FO-7 a claimed file changed since is told at once, whatever the time left: no rank is computed for it, and its new bytes are shared", async () => {
  let now = 0;
  let step = 0;
  const { net, all, a, b } = await cutAfterClaim(3, {
    now: () => {
      now += step;
      return now;
    },
  });
  a.docs.stop();
  a.disk.files.set("notes.md", "other\n");
  step = 10_000; // no time for a second rank: a resumption that searched would leave the claim pending
  restart(a);
  await until(net, all, () => at(b, "notes.md"), "other\n");
  expect(settles(a)[0]).toBe("settle:retired");
  expect(a.disk.claims.size).toBe(0);
});

it("FM1c2a1-R5 FO-3 FO-7 a claim with no point recorded, its file changed since: every rank is tried for it, it is retired, and the new bytes are shared at once: the resumption's memory is not the discovery's", async () => {
  const { net, all, a, b } = await cutAfterClaim(2);
  a.docs.stop();
  a.disk.files.set("notes.md", "other\n");
  const own = a.disk.records.get("notes.md");
  if (own) own.point = undefined;
  restart(a);
  await until(net, all, () => pathOf(b, ranked("notes.md", "other\n", 1).nodeId), "notes.md");
  expect(settles(a)[0]).toBe("settle:retired");
  expect(reasons(a)).toEqual([]);
});

it("FM1c2a1-R3 FO-7 a claim no rank gives (the file changed since) is retired as today: nothing is deleted, the new bytes are a new file", async () => {
  const { net, all, a, b } = await cutAfterClaim(2);
  a.docs.stop();
  a.disk.files.set("notes.md", "other\n");
  restart(a);
  await until(net, all, () => at(b, "notes.md"), "other\n");
  expect(settles(a)[0]).toBe("settle:retired");
  expect(at(a, "notes.md")).toBe("other\n");
  expect(pathOf(b, ranked("notes.md", "other\n", 1).nodeId)).toBe("notes.md");
});

/** The node id of the bytes `b` at `path`, at `rank`, as the fake Go hashes them. */
async function imageId(b: Uint8Array, path: string, rank: number) {
  const { hash, content } = await blobContentOf(b);
  const id = blobNodeId(PROJECT, hash, b.length, path, rank);
  return { id, identity: blobClaimIdentity(id, content) };
}

/** An image shared at `logo.png` then renamed, and the same image put back there. */
async function imagePutBack() {
  const p = await shared({}, ["a", "b"]);
  const img = blobBytes(1);
  p.a.disk.blobs.set("logo.png", img);
  p.a.disk.emitListed();
  await until(p.net, p.all, () => p.all.map((d) => blobNodesOf(d).length), [1, 1]);
  await quiet(p.net, p.all);
  const one = (await imageId(img, "logo.png", 1)).id;
  move(p.a, one, "old.png");
  await until(p.net, p.all, () => pathOf(p.b, one), "old.png");
  // Go's ApplyTree renames the copy with its record; the fake disk moves no blob, so it is done here.
  const record = p.a.disk.records.get("logo.png");
  if (!record) throw new Error("the shared image has no record");
  p.a.disk.records.delete("logo.png");
  p.a.disk.records.set("old.png", record);
  p.a.disk.blobs.set("old.png", img);
  p.a.disk.log.length = 0;
  return { ...p, img, one, two: await imageId(img, "logo.png", 2) };
}

it("FM1c2a1-I1 FO-2 FO-6 an image put back at its old path: stored, then claimed once under the id of rank 2; two nodes, two paths", async () => {
  const { net, all, a, b, one, two } = await imagePutBack();
  a.disk.emitListed();
  await until(net, all, () => blobNodesOf(b).length, 2);
  await quiet(net, all);
  expect([pathOf(b, one), pathOf(b, two.id)]).toEqual(["old.png", "logo.png"]);
  const ops = a.disk.log.map(([op]) => op).filter((op) => /Blob$|^mark$|^settle/.test(op));
  expect(ops.filter((op) => op !== "blobState")).toEqual([
    "storeBlob",
    "claimBlob",
    "mark",
    "settle:attested",
  ]);
});

for (const collected of [false, true])
  it(`FM1c2a1-I2 FO-7 a ranked image cut between its claim and its node (${collected ? "its bytes left the store" : "its bytes still stored"}) is claimed again under the id its claim names: one node, never « retiré du projet »`, async () => {
    const { net, all, a, b, two } = await imagePutBack();
    a.disk.afterClaimBlob = () => {
      throw new Error("the page went away");
    };
    a.disk.emitListed();
    await until(net, all, () => [...a.disk.claims.values()].map((c) => c.doc), [two.identity]);
    a.disk.afterClaimBlob = undefined;
    // The store may have lost the bytes meanwhile: request 1 then comes first.
    if (collected) {
      a.disk.stored.clear();
      // No room for them now: the claim waits, and the file is listed while it does (FO-7).
      a.disk.quota = 1;
      restart(a);
      await quiet(net, all);
      expect([a.disk.claims.size, reasons(a)]).toEqual([1, ["logo.png: quota"]]);
      a.disk.quota = Number.POSITIVE_INFINITY;
    }
    restart(a);
    await until(net, all, () => pathOf(b, two.id), "logo.png");
    await until(net, all, () => a.disk.claims.size, 0);
    expect(settles(a)).toEqual(["settle:attested"]);
    expect(blobNodesOf(b)).toHaveLength(2);
  });

it("FM1c2a1-I3 FO-6 an image changed between the two requests is not claimed: the next pass shares the new bytes, once", async () => {
  const { net, all, a, b } = await imagePutBack();
  const next = blobBytes(9);
  a.disk.onClaimBlob = () => {
    a.disk.onClaimBlob = undefined;
    a.disk.blobs.set("logo.png", next);
  };
  a.disk.emitListed();
  await quiet(net, all);
  expect(settles(a), "nothing was claimed, so nothing is settled").toEqual([]);
  expect(
    a.disk.log.filter(([op]) => op === "mark"),
    "no node is written for bytes nobody claimed",
  ).toEqual([]);
  a.disk.emitListed(); // the change's own notice (FD-12)
  const fresh = await imageId(next, "logo.png", 1);
  await until(net, all, () => pathOf(b, fresh.id), "logo.png");
  expect(blobNodesOf(b)).toHaveLength(2);
});

/** On `b`, a node of its own, elsewhere, with the id `node` of someone's image. */
async function takeImageId(b: Device, node: string, name: string): Promise<void> {
  const other = await blobContentOf(blobBytes(7));
  b.index.change((g) => {
    g.nodes[node] = {
      type: new A.ImmutableString("blob"),
      name: new A.ImmutableString(name),
      parent: null,
      content: new A.ImmutableString(other.content),
    };
  });
}

/** `a`'s image is at its own path under rank 2, `b`'s node elsewhere under rank 1; nothing of hers is « retiré ». */
async function sharedAtRankTwo(net: SimNet, all: Device[], img: Uint8Array) {
  const [a, b] = all as [Device, Device];
  const two = (await imageId(img, "logo.png", 2)).id;
  await until(net, all, () => pathOf(b, two), "logo.png");
  await until(net, all, () => a.disk.claims.size, 0);
  expect(pathOf(a, (await imageId(img, "logo.png", 1)).id)).toBe("evil.png");
  expect(settles(a)).toEqual(["settle:taken", "settle:attested"]);
  expect(a.disk.retired.size).toBe(0);
  expect(reasons(a)).toEqual([]);
}

it("FM1c2a1-K1 FO-10 the id of a claimed image taken by another writer's node before the restart: the claim ends « pris », and the image is shared at the next rank", async () => {
  const { net, all, a, b } = await shared({}, ["a", "b"]);
  const img = blobBytes(1);
  a.disk.blobs.set("logo.png", img);
  a.disk.afterClaimBlob = () => {
    throw new Error("the page went away");
  };
  a.disk.emitListed();
  await quiet(net, all);
  a.disk.afterClaimBlob = undefined;
  await takeImageId(b, (await imageId(img, "logo.png", 1)).id, "evil.png");
  await quiet(net, all);
  restart(a);
  await sharedAtRankTwo(net, all, img);
});

it("FM1c2a1-K2 FO-10 the same without a crash, the node arriving just before hers is written: it is judged again, and the image is shared at the next rank", async () => {
  const { net, all, a, b } = await shared({}, ["a", "b"]);
  const img = blobBytes(1);
  const one = (await imageId(img, "logo.png", 1)).id;
  net.partition("a", "b");
  await takeImageId(b, one, "evil.png");
  a.disk.afterMark = () => {
    a.disk.afterMark = undefined;
    a.index.merge(b.index); // G as the network brings it, at the last moment
  };
  a.disk.blobs.set("logo.png", img);
  a.disk.emitListed();
  await quiet(net, all);
  net.link("a", "b");
  await sharedAtRankTwo(net, all, img);
});

it("FM1c2a1-K3 FO-10 a text claimed at the rank another device published then renamed: the claim ends « pris », and the file is shared at the next rank", async () => {
  const { net, all, a, b } = await cutAfterClaim(2);
  const two = ranked("notes.md", "x\n", 2).nodeId;
  a.docs.stop();
  await put(net, all, b, "notes.md", "x\n");
  await until(net, all, () => pathOf(b, two), "notes.md");
  move(b, two, "older.md");
  await quiet(net, all);
  restart(a);
  await until(net, all, () => pathOf(b, ranked("notes.md", "x\n", 3).nodeId), "notes.md");
  await until(net, all, () => a.disk.claims.size, 0);
  expect(settles(a)).toEqual(["settle:taken", "settle:attested"]);
  expect([at(a, "older.md"), at(a, "notes.md")]).toEqual(["x\n", "x\n"]);
  expect(elsewhere(a), "nothing was typed, nothing is said").toEqual([]);
});

it("FM1c2a1-K4 FO-10 a text claimed at the rank another device published at the same path: that node is hers too, and it is attested", async () => {
  const { net, all, a, b } = await cutAfterClaim(2);
  const two = ranked("notes.md", "x\n", 2).nodeId;
  a.docs.stop();
  await put(net, all, b, "notes.md", "x\n");
  await until(net, all, () => pathOf(b, two), "notes.md");
  restart(a);
  await until(net, all, () => a.disk.claims.size, 0);
  expect(settles(a)).toEqual(["settle:attested"]);
  expect(all.map(nodesOf)).toEqual([2, 2]);
});

it("FM1c2a1-K5 FO-10 the id of her open file taken by a node that does not name its document: what she typed goes back to her file, which is shared at its own path", async () => {
  const { net, all, a, b } = await shared({}, ["a", "b"]);
  a.disk.files.set("notes.md", "x\n");
  await openFile(a, "notes.md");
  net.partition("a", "b");
  b.index.change((g) => {
    g.nodes[ranked("notes.md", "x\n", 1).nodeId] = {
      type: new A.ImmutableString("dir"),
      name: new A.ImmutableString("evil"),
      parent: null,
    };
  });
  a.disk.afterMark = () => {
    a.disk.afterMark = undefined;
    a.index.merge(b.index);
  };
  type(a, "notes.md", "HERS ");
  await quiet(net, all);
  net.link("a", "b");
  await until(net, all, () => [at(a, "notes.md"), at(b, "notes.md")], ["HERS x\n", "HERS x\n"]);
  expect(settles(a)).toContain("settle:taken");
  expect(elsewhere(a), "her text did not move").toEqual([]);
});

/** `b` writes the node `id` just before `a` writes hers, its claim marked: `a` learns it at the last moment. */
function atTheLastMoment(net: SimNet, a: Device, b: Device, write: () => void): void {
  net.partition("a", "b");
  write();
  a.disk.afterMark = () => {
    a.disk.afterMark = undefined;
    a.index.merge(b.index);
  };
}

it("FM1c2a1-K6 FO-10 the id of her open file taken by a node at her very path that names another document: it is not hers, what she typed stays in her file, a homonym", async () => {
  const { net, all, a, b } = await shared({}, ["a", "b"]);
  a.disk.files.set("notes.md", "x\n");
  await openFile(a, "notes.md");
  const other = fileGenesis(PROJECT, "zz.md", "evil\n");
  b.repo.import<FileDoc>(A.save(other.doc), { docId: other.documentId });
  atTheLastMoment(net, a, b, () =>
    nameText(b, ranked("notes.md", "x\n", 1).nodeId, "notes.md", other.url),
  );
  type(a, "notes.md", "HERS ");
  await quiet(net, all);
  net.link("a", "b");
  await until(net, all, () => homonyms(a), ["notes.md"]);
  expect(settles(a)).toEqual(["settle:taken"]);
  expect(at(a, "notes.md")).toBe("HERS x\n");
  expect(a.docs.handleAt("notes.md")?.documentId).not.toBe(other.documentId);
});

it("FM1c2a1-K7 FO-10 the id of her image taken by a text node at the image's very path: it is not her image's, which stays hers and is never written over", async () => {
  const { net, all, a, b } = await shared({}, ["a", "b"]);
  const img = blobBytes(1);
  const one = (await imageId(img, "logo.png", 1)).id;
  const other = fileGenesis(PROJECT, "zz.md", "evil\n");
  b.repo.import<FileDoc>(A.save(other.doc), { docId: other.documentId });
  atTheLastMoment(net, a, b, () => nameText(b, one, "logo.png", other.url));
  a.disk.blobs.set("logo.png", img);
  a.disk.emitListed();
  await quiet(net, all);
  net.link("a", "b");
  await quiet(net, all);
  expect(settles(a)).toEqual(["settle:taken"]);
  expect(a.disk.blobs.get("logo.png")).toEqual(img);
  expect(a.disk.files.has("logo.png"), "no text is written there").toBe(false);
  expect(a.disk.retired.size).toBe(0);
});

/** Alice's file at rank 2 of notes.md, opened and not shared; Bob published the same one and renamed it older.md. */
async function openedThenTaken(opts: object = {}) {
  const p = await shared({ "notes.md": "x\n" }, ["a", "b"], opts);
  const { net, all, a, b } = p;
  move(a, ranked("notes.md", "x\n", 1).nodeId, "old.md");
  await until(net, all, () => at(b, "old.md"), "x\n");
  net.partition("a", "b");
  a.disk.files.set("notes.md", "x\n");
  await openFile(a, "notes.md");
  await put(net, all, b, "notes.md", "x\n");
  const two = ranked("notes.md", "x\n", 2);
  await until(net, all, () => pathOf(b, two.nodeId), "notes.md");
  move(b, two.nodeId, "older.md");
  await quiet(net, all);
  return { ...p, two };
}

/** Her text `text` is in older.md for both, notes.md is hers again at rank 3, and the page says so. */
async function textFollowed(net: SimNet, all: Device[], text: string) {
  const [a, b] = all as [Device, Device];
  await until(net, all, () => [at(a, "older.md"), at(b, "older.md")], [text, text]);
  a.disk.emitListed();
  await until(net, all, () => pathOf(b, ranked("notes.md", "x\n", 3).nodeId), "notes.md");
  for (const d of all) expect(at(d, "notes.md")).toBe("x\n");
  expect(elsewhere(a)).toEqual([{ kind: "elsewhere", path: "notes.md", at: "older.md" }]);
  expect(elsewhere(b)).toEqual([]);
}

it("FM1c2a1-W1 FO-9 her file open and not shared becomes a node renamed elsewhere, then she types: the view is that node's, her text is in it, and the page says where", async () => {
  const { net, all, a, two } = await openedThenTaken();
  net.link("a", "b");
  await quiet(net, all);
  expect(a.docs.handleAt("notes.md")?.documentId, "no view is left at the old path").not.toBe(
    two.documentId,
  );
  expect(a.docs.handleAt("older.md")?.documentId).toBe(two.documentId);
  type(a, "older.md", "HERS ");
  await textFollowed(net, all, "HERS x\n");
});

it("FM1c2a1-W2 FO-9 FO-10 the same, typed just before the node arrives, her publication under way: nothing typed is lost nor moved, and the page says where it is", async () => {
  const { net, all, a, b } = await openedThenTaken();
  a.disk.afterMark = () => {
    a.disk.afterMark = undefined;
    a.index.merge(b.index);
  };
  type(a, "notes.md", "HERS ");
  await quiet(net, all);
  expect(settles(a)).toContain("settle:taken");
  net.link("a", "b");
  await textFollowed(net, all, "HERS x\n");
});

it("FM1c2a1-W3 FO-9 FD-4 typed, then a crash before Go took the file, and the node arrives meanwhile: after the restart her text is in it, said until she closes the banner, even after a second restart", async () => {
  const storage = new MemoryStorage();
  const { net, all, a } = await openedThenTaken({ storage: alone(storage) });
  a.disk.onClaim = () => {
    throw new Error("the page went away");
  };
  type(a, "notes.md", "HERS ");
  await quiet(net, all);
  a.docs.stop();
  await a.repo.flush();
  a.disk.onClaim = undefined;
  net.link("a", "b");
  await quiet(net, all);
  restart(a);
  await textFollowed(net, all, "HERS x\n");
  restart(a);
  await quiet(net, all);
  expect(elsewhere(a), "not read yet").toHaveLength(1);
  await a.docs.dismissElsewhere("notes.md");
  expect(elsewhere(a)).toEqual([]);
  restart(a);
  await quiet(net, all);
  expect(elsewhere(a), "read once and for all").toEqual([]);
});

it("FM1c2a1-W4 FO-9 her own shared file renamed by someone else says nothing: only a file she had not shared does", async () => {
  const storage = new MemoryStorage();
  const { net, all, a, b } = await shared({}, ["a", "b"], { storage: alone(storage) });
  a.disk.files.set("plan.md", "p\n");
  await openFile(a, "plan.md");
  type(a, "plan.md", "HERS ");
  await until(net, all, () => at(b, "plan.md"), "HERS p\n");
  move(b, ranked("plan.md", "p\n", 1).nodeId, "final.md");
  await until(net, all, () => at(a, "final.md"), "HERS p\n");
  expect(elsewhere(a)).toEqual([]);
  restart(a);
  await quiet(net, all);
  expect(elsewhere(a)).toEqual([]);
});

it("FM1c2a1-W6 FO-9 two nodes elsewhere name the document of her open file: its view and her text follow the one FO-4 would pick, the smallest id of those that keep their name", async () => {
  const { net, all, a, b, two } = await openedThenTaken();
  nameText(b, "00".repeat(16), "first.md", two.url);
  nameText(b, "ff".repeat(16), "last.md", two.url);
  net.link("a", "b");
  await quiet(net, all);
  expect(a.docs.handleAt("first.md")?.documentId).toBe(two.documentId);
  expect(a.docs.nodeOfUrl(two.url)).toBe("00".repeat(16));
  expect(elsewhere(a)).toEqual([{ kind: "elsewhere", path: "notes.md", at: "first.md" }]);
  type(a, "first.md", "HERS ");
  await until(net, all, () => [at(a, "first.md"), at(b, "first.md")], ["HERS x\n", "HERS x\n"]);
});

type Shared = Awaited<ReturnType<typeof project>>;
/** Alice's page is gone, all it saved stored; another starts on what she has, with `opts`, `locked` until told. */
async function nextStart({ net, all, root }: Shared, opts: object, locked = false) {
  const old = all[0] as Device;
  old.docs.stop();
  await old.repo.flush();
  const next = await startAgain(net, all, old, root, { discover: true, isBlob, ...opts }, (d) => {
    d.locked = locked;
  });
  await quiet(net, all);
  return next;
}
/** Two more starts, a pass after each: the text of `path` on every device after each of them. */
async function twoStarts(p: Shared, opts: object, path = "notes.md"): Promise<unknown[]> {
  const seen: unknown[] = [];
  for (let i = 0; i < 2; i++) {
    const a = await nextStart(p, opts);
    a.disk.emitListed();
    await quiet(p.net, p.all);
    seen.push(p.all.map((d) => at(d, path)));
  }
  return seen;
}
const safetyCopies = (storage: MemoryStorage) =>
  [...storage.data.keys()].filter((k) => k.startsWith(KEPT));

/**
 * She types in a file put back at the old path of a renamed one, and the page is hidden in the same moment, no document
 * built yet: `opts` for her page, `first` just before. The clock would end any search the page made then.
 */
async function hiddenWhileTyping(opts: Parameters<typeof project>[1] = {}, first = () => {}) {
  let now = 0;
  let step = 0;
  const storage = new MemoryStorage();
  const idle = { on: true };
  const mine = { storage: alone(storage), ...opts };
  const p = await shared({ "notes.md": "x\n" }, ["a", "b"], {
    ...mine,
    idle: (run: () => void) => (idle.on ? queueMicrotask(run) : undefined),
    now: () => {
      now += step;
      return now;
    },
  });
  const { net, all, a, b } = p;
  move(a, ranked("notes.md", "x\n", 1).nodeId, "old.md");
  await until(net, all, () => at(b, "old.md"), "x\n");
  a.disk.files.set("notes.md", "x\n");
  idle.on = false; // the document of the file shown is not built
  const view = await a.docs.open("notes.md", "x\n");
  view.pending?.edit([{ at: 0, remove: 0, put: "HERS " }]);
  step = 100;
  first();
  a.docs.writeNow();
  step = 0;
  idle.on = true;
  return { ...p, storage, mine, view };
}
const HERS = ["HERS x\n", "HERS x\n"];

it("FM1c2a1-O6 FO-3 FD-4 the page goes while she types in a file put back, its document not built yet: it builds none, and the next start gives her keystrokes back to her file, never to the renamed one", async () => {
  const p = await hiddenWhileTyping();
  const { all, storage, mine, view } = p;
  expect(view.pending?.handle, "it chooses no document").toBeUndefined();
  p.a.docs.stop(); // for good, in the same moment
  expect(await twoStarts(p, mine)).toEqual([HERS, HERS]);
  expect(all.map((d) => at(d, "old.md"))).toEqual(["x\n", "x\n"]);
  expect(safetyCopies(storage)).toEqual([]);
});

it("FM1c2a1-O9 FO-3 the same, the tab reloaded, which cuts the page's requests: the copy is in the tab's session, and the next start gives it back", async () => {
  const session = new Map<string, string>();
  const out = line();
  const store = new MemoryStorage();
  const tab = (alive = () => true) => ({
    getItem: (k: string) => session.get(k) ?? null,
    setItem: (k: string, v: string) => void (alive() && session.set(k, v)),
    removeItem: (k: string) => void (alive() && session.delete(k)),
  });
  const mine = { storage: alone(store), session: tab() };
  // No request the page makes as it is hidden reaches Go, and nothing it does later counts.
  let gone = false;
  const p = await hiddenWhileTyping(
    { storage: alone(out.wrap(store)), session: tab(() => !gone) },
    () => out.cut(),
  );
  gone = true;
  expect(safetyCopies(store)).toEqual([]);
  p.a.docs.stop();
  const a = await startAgain(p.net, p.all, p.a, p.root, { discover: true, isBlob, ...mine });
  await until(p.net, p.all, () => p.all.map((d) => at(d, "notes.md")), HERS);
  expect(at(a, "old.md")).toBe("x\n");
  expect([...session.keys()], "Go has it: the session lets it go").toEqual([]);
});

it("FM1c2a1-O10 FO-3 that page was only hidden and comes back: its view goes on as if nothing had happened, at the rank of its file, and the copy goes once her keystrokes are stored", async () => {
  const { net, all, a, storage, mine, view, ...p } = await hiddenWhileTyping();
  await view.pending?.ready();
  expect(view.pending?.handle?.documentId).toBe(ranked("notes.md", "x\n", 2).documentId);
  type(a, "notes.md", "MORE ");
  const both = ["MORE HERS x\n", "MORE HERS x\n"];
  await until(net, all, () => all.map((d) => at(d, "notes.md")), both);
  expect(safetyCopies(storage)).toEqual([]);
  expect(all.map((d) => at(d, "old.md"))).toEqual(["x\n", "x\n"]);
  expect(await twoStarts({ ...p, net, all }, mine)).toEqual([both, both]);
});

for (const more of ["", "MORE "])
  it(`FM1c2a1-O11 FO-3 FO-4 FD-4 that page was only hidden, then she leaves the file${more && ", opens it again and types"}: all she typed is in her file, once, through a pass and two starts`, async () => {
    const { net, all, a, mine, view, ...p } = await hiddenWhileTyping();
    await view.pending?.ready();
    await closed(net, all, a);
    if (more) {
      await openFile(a, "notes.md");
      type(a, "notes.md", more);
    }
    a.disk.emitListed();
    const both = Array(2).fill(`${more}HERS x\n`);
    await until(net, all, () => all.map((d) => at(d, "notes.md")), both);
    expect(await twoStarts({ ...p, net, all }, mine)).toEqual([both, both]);
  });

/** On `d`, a text node at `name` whose document is `url`, under the key `id`. */
function nameText(d: Device, id: string, name: string, url: string): void {
  d.index.change((g) => {
    g.nodes[id] = {
      type: new A.ImmutableString("text"),
      name: new A.ImmutableString(name),
      parent: null,
      url: new A.ImmutableString(url),
    };
  });
}

it("FM1c2a1-D4 FO-2 another node names the predictable document of a file, elsewhere: the file takes the next rank and is shared at its own path", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false, isBlob });
  const [a, b] = all as [Device, Device];
  nameText(b, "ff".repeat(16), "zzz.md", ranked("notes.md", "x\n", 1).url);
  await net.settle();
  a.disk.files.set("notes.md", "x\n");
  startAll(all);
  await until(net, all, () => pathOf(b, ranked("notes.md", "x\n", 2).nodeId), "notes.md");
  expect([at(a, "notes.md"), at(b, "notes.md")]).toEqual(["x\n", "x\n"]);
});

it("FM1c2a1-O3 FO-4 the node at her file's path has a document that never arrives: her file's own rank says it is that node, so it is adopted at once", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false, isBlob });
  const [a, b] = all as [Device, Device];
  const two = ranked("notes.md", "x\n", 2);
  nameText(b, ranked("notes.md", "x\n", 1).nodeId, "old.md", ranked("notes.md", "x\n", 1).url);
  nameText(b, two.nodeId, "notes.md", two.url);
  await net.settle();
  a.disk.files.set("notes.md", "x\n");
  startAll(all);
  await quiet(net, all);
  expect(a.docs.banners).toEqual([]);
  expect(a.docs.handleAt("notes.md")?.documentId).toBe(two.documentId);
  expect(a.disk.records.has("notes.md"), "hers is the node's file").toBe(true);
  expect(nodesOf(a)).toBe(2);
});

/** Alice's notes.md beside a node at that path whose document, made under random digits, nobody has sent yet. */
async function besideUnknown(opts: object = {}) {
  const { net, all, root } = await project(["a", "b"], { start: false, isBlob, ...opts });
  const [a, b] = all as [Device, Device];
  const made = fileGenesis(PROJECT, "notes.md", "x\n", "0123456789abcdef0123456789abcdef");
  nameText(b, made.nodeId, "notes.md", made.url);
  await net.settle();
  a.disk.files.set("notes.md", "x\n");
  a.docs.start(a.index);
  await quiet(net, all);
  return { net, all, root, a, b, made };
}
const homonyms = (d: Device) =>
  d.docs.banners.flatMap((x) => (x.kind === "homonym" ? [x.path] : []));

it("FM1c2a1-O4 FO-4 ED-14 the document of the node at her file's path never arrives and nothing tells whose it is: the homonym is said at once, and her file opens, editable", async () => {
  const { net, all, a } = await besideUnknown();
  expect(homonyms(a)).toEqual(["notes.md"]);
  const view = await openFile(a, "notes.md");
  expect(view.readOnly).toBe(false);
  type(a, "notes.md", "HERS ");
  await until(net, all, () => at(a, "notes.md"), "HERS x\n");
  expect(nodesOf(a), "hers is shared, beside the other").toBe(2);
});

/** The view of her file is left for main.typ, and the next one is in place. */
async function closed(net: SimNet, all: Device[], d: Device): Promise<void> {
  d.docs.leave();
  d.docs.release();
  await quiet(net, all);
}
/** The document of the node beside her notes.md reaches everyone at last: it holds the bytes of her file. */
async function arrives({ net, all, b, made }: Awaited<ReturnType<typeof besideUnknown>>) {
  b.docs.start(b.index);
  b.repo.import<FileDoc>(A.save(made.doc), { docId: made.documentId });
  await quiet(net, all);
}

it("FM1c2a1-O5 FO-4 ED-15 that document arrives at last with her file's bytes while her file is open: it stays a homonym, its view untouched; closed with nothing typed, it is that node and the banner goes", async () => {
  const p = await besideUnknown();
  const { net, all, a, made } = p;
  const view = await openFile(a, "notes.md");
  await arrives(p);
  expect(homonyms(a), "never under an open view").toEqual(["notes.md"]);
  expect(a.docs.handleAt("notes.md")?.documentId).toBe(view.handle?.documentId);
  expect(view.handle?.documentId).not.toBe(made.documentId);
  await closed(net, all, a);
  await until(net, all, () => homonyms(a), []);
  expect(a.docs.handleAt("notes.md")?.documentId).toBe(made.documentId);
  expect(nodesOf(a)).toBe(1);
  expect(at(a, "notes.md")).toBe("x\n");
});

it("FM1c2a1-O7 FO-4 she typed before that document arrives and Go could not take her file: closed, it stays the homonym it is, and her text is there when she opens it again", async () => {
  const p = await besideUnknown({ storage: alone(new MemoryStorage()) });
  const { net, all, a, made } = p;
  a.disk.onClaim = REFUSES;
  await openFile(a, "notes.md");
  type(a, "notes.md", "HERS ");
  await quiet(net, all);
  a.disk.onClaim = undefined; // only her keystrokes keep the file from the node, never a refusal
  await arrives(p);
  await closed(net, all, a);
  expect(homonyms(a), "her keystrokes keep the file hers").toEqual(["notes.md"]);
  const again = await openFile(a, "notes.md");
  expect(again.handle?.documentId).not.toBe(made.documentId);
  expect(again.handle?.doc()?.text).toBe("HERS x\n");
  type(a, "notes.md", "MORE ");
  await until(net, all, () => at(a, "notes.md"), "MORE HERS x\n");
  expect(nodesOf(a), "hers is shared, beside the other").toBe(2);
});

it("FM1c2a1-O12 FO-3 FO-4 the same, opened again and typed, the page gone before a document is built: the next start puts all her text in her file, and the node's document is untouched", async () => {
  const storage = new MemoryStorage();
  const p = await besideUnknown({ storage: alone(storage) });
  const { net, all, made } = p;
  let { a } = p;
  a.disk.onClaim = REFUSES;
  await openFile(a, "notes.md");
  type(a, "notes.md", "HERS ");
  await quiet(net, all);
  a.disk.onClaim = undefined;
  await arrives(p);
  await closed(net, all, a);
  const again = await a.docs.open("notes.md", "x\n");
  again.pending?.edit([{ at: 0, remove: 0, put: "MORE " }]);
  a.docs.writeNow();
  a = await nextStart(p, { storage: alone(storage) });
  await until(net, all, () => at(a, "notes.md"), "MORE HERS x\n");
  // A homonym nobody typed in since: hers alone until she does (ED-14).
  expect(await twoStarts(p, { storage: alone(storage) })).toEqual(
    Array(2).fill(["MORE HERS x\n", "x\n"]),
  );
  const node = p.b.repo.handles[made.documentId]?.doc() as FileDoc | undefined;
  expect(node?.text).toBe("x\n");
});

it("FM1c2a1-O8 FO-4 she types after that document arrived, in the view she had: her text is in her file, shared beside the other", async () => {
  const p = await besideUnknown();
  const { net, all, a, b, made } = p;
  const view = await openFile(a, "notes.md");
  await arrives(p);
  view.handle?.change((d) => A.splice(d, ["text"], 0, 0, "HERS "));
  await until(net, all, () => at(a, "notes.md"), "HERS x\n");
  await closed(net, all, a);
  await until(net, all, () => all.map(nodesOf), [2, 2]);
  expect(at(a, "notes.md")).toBe("HERS x\n");
  expect([...b.disk.files.values()].sort()).toEqual(["HERS x\n", "x\n"]);
  expect(a.docs.handleAt("notes.md")?.documentId).not.toBe(made.documentId);
});

/** The outbox of the returns (FD-4) holds « HERS x », typed over « x » in notes.md: what a page that went left. */
const leftBehind = (storage: MemoryStorage) =>
  storage.save(
    [KEPT, "opening", "00"],
    new TextEncoder().encode(JSON.stringify({ path: "notes.md", read: "x\n", text: "HERS x\n" })),
  );
/** How many times her file holds `word`. */
const times = (d: Device, word: string) => String(at(d, "notes.md")).split(word).length - 1;
/** Alice's page not started, notes.md on her disk; Bob's, linked, started. */
async function beforeStart(text = "x\n") {
  const storage = new MemoryStorage();
  const mine = { storage: alone(storage) };
  const p = await project(["a", "b"], { discover: true, start: false, isBlob, ...mine });
  const [a, b] = p.all as [Device, Device];
  a.disk.files.set("notes.md", text);
  b.docs.start(b.index);
  return { ...p, a, b, storage, mine };
}

it("FM1c2a1-O13 FD-4 a page only hidden is cut once her keystrokes are in their document, before their copy leaves: the next start never gives them back twice", async () => {
  const storage = new MemoryStorage();
  const dead = Object.assign(Object.create(storage) as MemoryStorage, {
    removeRange: (key: string[]) =>
      key[0] === KEPT ? new Promise<void>(() => {}) : storage.removeRange(key),
  });
  const p = await hiddenWhileTyping({ storage: alone(dead) });
  p.a.disk.onClaim = REFUSES;
  const doc = await p.view.pending?.ready();
  doc?.change((d) => A.splice(d, ["text"], 0, 0, "MORE "));
  await quiet(p.net, p.all);
  await p.a.repo.flush();
  expect(safetyCopies(storage), "its copy is still there").toHaveLength(1);
  p.a.disk.onClaim = undefined;
  const both = Array(2).fill("MORE HERS x\n");
  expect(await twoStarts(p, { storage: alone(storage) })).toEqual([both, both]);
});

it("FM1c2a1-O14 FO-4 FD-4 what she typed still waits to go back to her file, Go refusing to write it: her file is never taken for the node beside it", async () => {
  const p = await beforeStart();
  const { net, all, a, b, storage } = p;
  await put(net, all, b, "notes.md", "x\n");
  await leftBehind(storage);
  a.disk.writeBack = async () => {
    throw new ExternalEditError();
  };
  a.docs.start(a.index);
  await quiet(net, all);
  expect(homonyms(a)).toEqual(["notes.md"]);
  const view = await openFile(a, "notes.md");
  expect(view.handle?.documentId).not.toBe(ranked("notes.md", "x\n", 1).documentId);
  expect(safetyCopies(storage)).toHaveLength(1);
});

it("FM1c2a1-O15 FO-4 ED-14 her file has the node's path and bytes, but Go does not give it to that node: what she types goes to a document of her own, beside it", async () => {
  const p = await beforeStart();
  const { net, all, a, b } = p;
  await put(net, all, b, "notes.md", "x\n");
  const claim = a.disk.claimText.bind(a.disk);
  const node = ranked("notes.md", "x\n", 1).documentId;
  a.disk.claimText = async (...args) => {
    if (args[3] === node) throw new RefusedError("retired");
    await claim(...args);
  };
  a.docs.start(a.index);
  await quiet(net, all);
  const view = await a.docs.open("notes.md", "x\n");
  view.pending?.edit([{ at: 0, remove: 0, put: "HERS " }]);
  await until(net, all, () => at(a, "notes.md"), "HERS x\n");
  expect(at(b, "notes.md"), "the node's document is untouched").toBe("x\n");
});

it("FM1c2a1-O16 FD-4 a copy a crash left is opened again, her file saved outside before she types: nothing is taken out of either", async () => {
  const storage = new MemoryStorage();
  await crashed(storage, "notes.md", "x\n", "HERS ");
  const { net, all } = await project(["a", "b"], { storage: alone(storage) });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("notes.md", "x\n");
  const view = await openFile(a, "notes.md");
  expect(view.handle?.doc()?.text).toBe("HERS x\n");
  a.disk.files.set("notes.md", "x\nMINE\n");
  type(a, "notes.md", "MORE ");
  await until(net, all, () => at(a, "notes.md"), "MORE HERS x\nMINE\n");
  expect(at(b, "notes.md")).toBe("MORE HERS x\nMINE\n");
});

for (const node of [false, true])
  it(`FM1c2a1-R${node ? 8 : 7} FD-4 FO-10 what she typed goes back to a file whose claim a crash left pending, ${node ? "its node written by another device: it waits for that document" : "no node written: the claim ends first"}, and nothing writes over it`, async () => {
    const p = await beforeStart();
    const { net, all, a, b, storage, mine } = p;
    if (node) await put(net, all, b, "notes.md", "x\n");
    const g = ranked("notes.md", "x\n", 1);
    const sum = new Uint8Array(
      await crypto.subtle.digest("SHA-256", new TextEncoder().encode("x\n")),
    );
    await a.disk.claimText("notes.md", encodeSyncPoint([g.hash], "x\n"), sum, g.documentId, true);
    await leftBehind(storage);
    a.docs.start(a.index);
    await until(net, all, () => all.map((d) => at(d, "notes.md")), HERS);
    if (!node) expect(settles(a)[0]).toBe("settle:taken");
    expect(await twoStarts(p, mine)).toEqual([HERS, HERS]);
  });

it("FM1c2a1-R9 FD-4 what she typed goes back to a file saved outside meanwhile, and a crash follows Go's write: it is not written a second time", async () => {
  const p = await beforeStart("x\nMINE\n");
  const { net, all, a, storage, mine } = p;
  await leftBehind(storage);
  const remove = storage.removeRange.bind(storage);
  storage.removeRange = async (key) => (key[0] === KEPT ? undefined : remove(key)); // never reaches Go
  a.docs.start(a.index);
  await until(net, all, () => at(a, "notes.md"), "HERS x\nMINE\n");
  storage.removeRange = remove;
  const once = Array(2).fill("HERS x\nMINE\n");
  expect(await twoStarts(p, mine)).toEqual([once, once]);
});

/** Her file is shared, and a page that went left « HERS » in the outbox, as {@link leftBehind}. */
async function returnAfterShared() {
  const p = await beforeStart();
  p.a.docs.start(p.a.index);
  await until(p.net, p.all, () => at(p.b, "notes.md"), "x\n");
  await leftBehind(p.storage);
  return p;
}
async function giveRights({ net, all }: Shared, a: Device) {
  a.locked = false;
  a.docs.rightsChanged();
  await quiet(net, all);
}

for (const why of [
  "her rights not known yet",
  "a reader made a writer later",
  "her right gone while the return reads the file",
])
  it(`FM1c2a1-R10 FD-4 ED-11 what she typed goes back to a shared file her page may not write at its start, ${why}: it waits, and nothing is written under the document`, async () => {
    const p = await returnAfterShared();
    const { net, all, storage, mine } = p;
    const { disk } = p.a;
    const read = disk.readText.bind(disk);
    const during = why.includes("while");
    let reads = 0;
    // The record is judged against the file, then returned: the second read is the return's.
    if (during)
      disk.readText = async (path) => {
        if (++reads === 2) (all[0] as Device).locked = true;
        return read(path);
      };
    let a = await nextStart(p, mine, !during);
    disk.readText = read;
    if (why.startsWith("a reader")) a = await nextStart(p, mine, true);
    expect([a.locked, at(a, "notes.md"), safetyCopies(storage).length]).toEqual([true, "x\n", 1]);
    await giveRights(p, a);
    await until(net, all, () => all.map((d) => at(d, "notes.md")), HERS);
    expect(await twoStarts(p, mine)).toEqual([HERS, HERS]);
    expect(safetyCopies(storage)).toEqual([]);
  });

it("FM1c2a1-R11 FD-4 two records of one file, which already holds the text of the second: that one leaves before the other is written, and nothing is there twice", async () => {
  const { net, all, a, storage } = await beforeStart("HERS x\n");
  for (const [id, text] of [
    ["00", "MORE x\n"],
    ["11", "HERS x\n"],
  ] as const)
    await storage.save(
      [KEPT, "opening", id],
      new TextEncoder().encode(JSON.stringify({ path: "notes.md", read: "x\n", text })),
    );
  a.docs.start(a.index);
  await quiet(net, all);
  expect([times(a, "HERS"), times(a, "MORE")]).toEqual([1, 1]);
});

it("FM1c2a1-R12 FD-4 what she typed goes into the shared document of her file, changed by someone else since, and the page is cut before its record leaves: it is not given twice", async () => {
  const p = await beforeStart();
  const { net, all, a, b, storage, mine } = p;
  a.docs.start(a.index);
  await until(net, all, () => at(b, "notes.md"), "x\n");
  await openFile(b, "notes.md");
  type(b, "notes.md", "BOB ");
  await until(net, all, () => at(a, "notes.md"), "BOB x\n");
  await leftBehind(storage);
  const remove = storage.removeRange.bind(storage);
  storage.removeRange = async (key) => (key[0] === KEPT ? undefined : remove(key)); // never reaches Go
  await nextStart(p, mine);
  storage.removeRange = remove;
  await twoStarts(p, mine);
  expect(all.map((d) => [times(d, "HERS"), times(d, "BOB")])).toEqual([
    [1, 1],
    [1, 1],
  ]);
});

it("FM1c2a1-R13 FD-4 the document her keystrokes reached could not be stored, then Go refuses her file: they go back to it, and their safety copy leaves with that document, never given back a second time", async () => {
  const p = await hiddenWhileTyping();
  const { net, all, a, storage, mine, view } = p;
  const flush = a.repo.flush.bind(a.repo);
  a.repo.flush = async () => {
    throw new Error("disk full");
  };
  a.disk.onClaim = REFUSES;
  await view.pending?.ready();
  await quiet(net, all);
  expect(safetyCopies(storage), "the copy stays").toHaveLength(1);
  a.repo.flush = flush;
  a.disk.onClaim = () => {
    throw new RefusedError("retired");
  };
  type(a, "notes.md", "MORE ");
  await until(net, all, () => a.disk.files.get("notes.md"), "MORE HERS x\n");
  a.disk.onClaim = undefined;
  const both = Array(2).fill("MORE HERS x\n");
  expect(await twoStarts(p, mine)).toEqual([both, both]);
});

for (const { what, file, start = false } of [
  { what: "renamed" },
  { what: "renamed, then a new file is at its old path", file: "other\n" },
  { what: "removed, then a new file is at its old path", file: "other\n" },
  {
    what: "removed, its page started again, then a new file is there",
    file: "other\n",
    start: true,
  },
])
  it(`FM1c2a1-R14 FD-4 what she typed waits for the right to write in her shared file, which is ${what}: it goes into that document, never into the file at the path`, async () => {
    const p = await returnAfterShared();
    const { net, all, b, storage, mine } = p;
    let a = await nextStart(p, mine, true);
    const { nodeId, url } = ranked("notes.md", "x\n", 1);
    if (what.startsWith("renamed")) move(b, nodeId, "old.md");
    else {
      b.index.change((g) => {
        delete g.nodes[nodeId];
      });
      mineInG(b);
      // Go leaves the file of a node that went (its removal is FM1c-6a's): it is deleted here, and released.
      for (const { disk } of all) for (const m of [disk.files, disk.records]) m.delete("notes.md");
    }
    await quiet(net, all);
    if (start) a = await nextStart(p, mine, true);
    // The same new file on both disks: no keystroke of hers waits for that one, so the node takes it in place.
    if (file) a.disk.files.set("notes.md", file);
    if (file) await put(net, all, b, "notes.md", file);
    expect(safetyCopies(storage), "it waits").toHaveLength(1);
    await giveRights(p, a);
    expect(safetyCopies(storage)).toHaveLength(start ? 1 : 0); // gone, and not held by this page: it waits on
    if (what.startsWith("removed")) {
      b.index.change((g) => {
        g.nodes[nodeId] = {
          type: new A.ImmutableString("text"),
          name: new A.ImmutableString("old.md"),
          parent: null,
          url: new A.ImmutableString(url),
        };
      });
      mineInG(b);
    }
    await until(net, all, () => all.map((d) => at(d, "old.md")), HERS);
    expect(all.map((d) => at(d, "notes.md"))).toEqual([file, file]);
    expect(all.flatMap(homonyms)).toEqual([]);
    expect(await twoStarts(p, mine, "old.md")).toEqual([HERS, HERS]);
    expect(safetyCopies(storage)).toEqual([]);
  });

it("FM1c2a1-R15 FD-4 what she typed reached the shared document of her file, which was not stored; that file is renamed and another is at its path: the next start gives it back to that document", async () => {
  const p = await returnAfterShared();
  const { net, all, b, storage, mine } = p;
  const { nodeId, documentId } = ranked("notes.md", "x\n", 1);
  const landed = { id: documentId, heads: ["00".repeat(32)] };
  await storage.save(
    [KEPT, "opening", "00"],
    new TextEncoder().encode(
      JSON.stringify({ path: "notes.md", read: "x\n", text: "HERS x\n", landed }),
    ),
  );
  move(b, nodeId, "old.md");
  await until(net, all, () => all.map((d) => at(d, "old.md")), ["x\n", "x\n"]);
  await put(net, all, b, "notes.md", "other\n");
  await nextStart(p, mine);
  await until(net, all, () => all.map((d) => at(d, "old.md")), HERS);
  expect(all.map((d) => at(d, "notes.md"))).toEqual(["other\n", "other\n"]);
  expect(safetyCopies(storage)).toEqual([]);
});

it("FM1c2a1-R6 FD-4 Go is told « attested » only once the node is stored: a crash never leaves a file it owns with no node", async () => {
  const { net, all, a, storage } = await beforeStart();
  a.disk.files.clear();
  a.docs.start(a.index);
  const settle = a.disk.settleClaim.bind(a.disk);
  const stored: boolean[] = [];
  a.disk.settleClaim = async (path, doc, outcome) => {
    const chunks = await storage.loadRange([a.index.documentId]);
    let g = A.init<{ nodes?: Record<string, { name: unknown }> }>();
    for (const { data } of chunks) if (data) g = A.loadIncremental(g, data);
    stored.push(Object.values(g.nodes ?? {}).some((n) => String(n.name) === path));
    await settle(path, doc, outcome);
  };
  await put(net, all, a, "notes.md", "x\n");
  expect(stored).toEqual([true]);
});

for (const again of [false, true])
  it(`FM1c2a1-W7 FO-9 FD-4 she typed, Go refuses her file, and its node comes from another device, here${again ? "; the page starts again" : ""}; then it is renamed: the page says where her text is, and still after a restart`, async () => {
    const storage = new MemoryStorage();
    const mine = { storage: alone(storage) };
    const p = await shared({}, ["a", "b"], mine);
    const { net, all, b } = p;
    let a = p.a;
    a.disk.onClaim = REFUSES;
    a.disk.files.set("notes.md", "x\n");
    await openFile(a, "notes.md");
    type(a, "notes.md", "HERS ");
    await quiet(net, all);
    await put(net, all, b, "notes.md", "x\n");
    if (again) a = await nextStart(p, mine);
    move(b, ranked("notes.md", "x\n", 1).nodeId, "old.md");
    await until(net, all, () => at(b, "old.md"), "HERS x\n");
    const said = [{ kind: "elsewhere", path: "notes.md", at: "old.md" }];
    expect(elsewhere(a)).toEqual(said);
    a = await nextStart(p, mine);
    expect(elsewhere(a), "not read yet").toEqual(said);
  });

it("FM1c2a1-W8 FO-9 ED-14 her file is open and unshared, saved outside, when the node of its first bytes comes: with nothing typed, her view goes back to her file", async () => {
  const asked: string[] = [];
  const { net, all, a, b } = await shared({}, ["a", "b"], {
    onReopen: (path: string) => void asked.push(path),
  });
  a.disk.onClaim = REFUSES;
  a.disk.files.set("notes.md", "x\n");
  await openFile(a, "notes.md");
  a.disk.files.set("notes.md", "MINE\n");
  await put(net, all, b, "notes.md", "x\n");
  expect(homonyms(a)).toEqual(["notes.md"]);
  expect(asked).toEqual(["notes.md"]);
  expect(at(a, "notes.md")).toBe("MINE\n");
});

type Taken = { nodeId: string; url: string }[];
const ranksOf = (path: string, text: string, n: number): Taken =>
  Array.from({ length: n }, (_, i) => ranked(path, text, i + 1));

/** A writer that took the ids `ids`, the first ranks of a file, for nodes of its own, elsewhere. */
function occupy(d: Device, ids: Taken, as: "text" | "dir" = "text"): void {
  d.index.change((g) => {
    ids.forEach(({ nodeId, url }, i) => {
      if (as === "dir") {
        g.nodes[nodeId] = {
          type: new A.ImmutableString("dir"),
          name: new A.ImmutableString(`taken${i}`),
          parent: null,
        };
        return;
      }
      g.nodes[nodeId] = {
        type: new A.ImmutableString("text"),
        name: new A.ImmutableString(`taken${i}.md`),
        parent: null,
        url: new A.ImmutableString(url),
      };
    });
  });
}

it("FM1c2a1-B1 FO-3 a writer took every rank of an empty file: the search stops at rank 257, claims nothing and says so; a file whose rank 1 is free is shared by the same pass", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false, isBlob });
  const [a, b] = all as [Device, Device];
  occupy(b, ranksOf("empty.md", "", 257));
  await net.settle();
  a.disk.files.set("empty.md", "");
  a.disk.blobs.set("free.png", blobBytes(1));
  startAll(all);
  await quiet(net, all);
  expect(reasons(a)).toContain("empty.md: ranks");
  expect(a.disk.log.filter(([op]) => op === "claim")).toEqual([]);
  expect(blobNodesOf(b)).toHaveLength(1);
});

it("FM1c2a1-B3 FO-3 a file whose ranks are all taken opens read-only: her keystrokes never go to a document nobody can share", async () => {
  const { net, all } = await project(["a", "b"], { start: false });
  const [a, b] = all as [Device, Device];
  occupy(b, ranksOf("empty.md", "", 257), "dir"); // folders: 257 texts would pass the bound of 256 texts first
  await net.settle();
  startAll(all);
  a.disk.files.set("empty.md", "");
  await a.docs.open("empty.md");
  await quiet(net, all);
  const view = await a.docs.open("empty.md");
  expect({ readOnly: view.readOnly, handle: view.handle }).toEqual({
    readOnly: true,
    handle: undefined,
  });
  expect(a.docs.banners).toContainEqual({ kind: "bound", path: "empty.md", bound: "ranks" });
});

it("FM1c2a1-B5 FO-3 she types while the ranks of her file are searched, and none is free: her keystrokes go back to her file, which opens again", async () => {
  const { net, all } = await project(["a", "b"], { start: false, isBlob });
  const [a, b] = all as [Device, Device];
  occupy(b, ranksOf("empty.md", "", 257), "dir");
  await net.settle();
  startAll(all);
  a.disk.files.set("empty.md", "");
  const view = await a.docs.open("empty.md", "");
  view.pending?.edit([{ at: 0, remove: 0, put: "HERS " }]);
  await view.pending?.ready();
  await until(net, all, () => at(a, "empty.md"), "HERS ");
  expect(view.pending?.closed).toBe(true);
  const again = await a.docs.open("empty.md", "HERS ");
  expect(again.readOnly).toBe(false);
});

/** The passes of a device whose clock is `step` ms later at each reading, others holding the ranks `taken` of big.md */
async function boundedSearch(text: string, taken: Taken, step: number) {
  let now = 0;
  const { net, all } = await project(["a"], {
    discover: true,
    start: false,
    now: () => {
      now += step; // the clock is read before each rank but the first: a rank lasts `step`
      return now;
    },
  });
  const a = all[0] as Device;
  occupy(a, taken);
  a.disk.files.set("big.md", text);
  a.disk.files.set("small.md", "s\n");
  startAll(all);
  await quiet(net, all);
  return { a, spent: () => now };
}

it("FM1c2a1-B2 FO-3 the ranks of a file are taken: the search stops within 10 s of the injected clock, one rank more at most, and leaves the other files alone", async () => {
  const { a, spent } = await boundedSearch("x\n", ranksOf("big.md", "x\n", 12), 3_000);
  expect(reasons(a)).toEqual(["big.md: ranks"]);
  // Read at 3 s (rank 2), 6, 9 and 12 s (rank 5); at 15 s the 10 s are over, and rank 6 is not begun.
  expect(spent()).toBe(15_000);
  expect(a.disk.log.filter(([op]) => op === "claim").map(([, p]) => p)).toEqual(["small.md"]);
});

describe("a file of 256 KiB", () => {
  const text = "0123456789abcde\n".repeat(16_384);
  let taken: Taken;
  // A rank costs real time with the size (the plan's block section: half a second at 1 MiB, too near the 5 s of a
  // test on a loaded machine): made outside the test's own time.
  beforeAll(() => {
    taken = ranksOf("big.md", text, 2);
  });

  it("FM1c2a1-B4 FO-3 its search stops at the same bound: the size of a file changes no bound", async () => {
    const { a, spent } = await boundedSearch(text, taken, 10_000);
    expect(reasons(a)).toEqual(["big.md: ranks"]);
    expect(spent()).toBe(20_000);
    expect(a.disk.log.filter(([op]) => op === "claim").map(([, p]) => p)).toEqual(["small.md"]);
  });
});

it("FM1c2a1-F1 FO-5 a file found in a folder whose old name was given back: a new folder at rank 2, and the file at its own path for everyone", async () => {
  const { net, all, a, b } = await shared({ "chapitres/a.md": "a\n" });
  const folder = dirId("chapitres", 1);
  move(a, folder, "parties");
  await until(net, all, () => at(b, "parties/a.md"), "a\n");
  await put(net, all, a, "chapitres/b.md", "b\n");
  await until(net, all, () => at(b, "chapitres/b.md"), "b\n");
  expect(b.index.doc().nodes[dirId("chapitres", 2)], "the folder of rank 2").toBeDefined();
  // The same bytes at the same path as the moved text: both come at rank 2.
  await put(net, all, a, "chapitres/a.md", "a\n");
  await until(
    net,
    all,
    () => pathOf(b, ranked("chapitres/a.md", "a\n", 2).nodeId),
    "chapitres/a.md",
  );
  expect([...b.disk.files.keys()].sort()).toEqual([
    "chapitres/a.md",
    "chapitres/b.md",
    "parties/a.md",
  ]);
});

it("FM1c2a1-F2 FO-5 a file found in a renamed folder goes under it: the folder is found by its path, never doubled", async () => {
  const { net, all, a, b } = await shared({ "chapitres/a.md": "a\n" });
  move(a, dirId("chapitres", 1), "parties");
  await until(net, all, () => at(b, "parties/a.md"), "a\n");
  await put(net, all, a, "parties/b.md", "b\n");
  await until(net, all, () => at(b, "parties/b.md"), "b\n");
  const dirs = Object.values(b.index.doc().nodes).filter((n) => String(n.type) === "dir");
  expect(dirs).toHaveLength(1);
});

it("FM1c2a1-F3 FO-5 a device that has not received a folder's rename puts its file under the folder's id: in the renamed folder for everyone, nothing lost, nothing doubled", async () => {
  const { net, all, a, b } = await shared({ "chapitres/a.md": "a\n" });
  net.partition("a", "b");
  move(a, dirId("chapitres", 1), "parties");
  await put(net, all, b, "chapitres/b.md", "b\n");
  net.link("a", "b");
  for (const d of all) await until(net, all, () => at(d, "parties/b.md"), "b\n");
  expect(treeOf(a)).toEqual(treeOf(b));
  for (const d of all)
    expect([...d.disk.files.keys()].sort()).toEqual(["parties/a.md", "parties/b.md"]);
});

type Step = { by: number; do: "find" | "rename" | "folder" | "link" | "cut"; n: number };
/** Mostly a file found again where a renamed one, or one in a renamed folder, was: what FO-2 and FO-5 are about. */
const steps = (devices: number) =>
  fc.array(
    fc.record({
      by: fc.integer({ min: 0, max: devices - 1 }),
      do: fc.oneof(
        { weight: 5, arbitrary: fc.constant<Step["do"]>("find") },
        { weight: 3, arbitrary: fc.constant<Step["do"]>("rename") },
        { weight: 2, arbitrary: fc.constant<Step["do"]>("folder") },
        { weight: 1, arbitrary: fc.constantFrom<Step["do"][]>("link", "cut") },
      ),
      n: fc.integer({ min: 0, max: 2 }),
    }),
    { minLength: 8, maxLength: 14 },
  );
/** Each path always holds the same text: two devices that find it find the same file. */
const PATHS = ["f.md", "d/f.md", "d/e/f.md"];

/** One order of events on the devices `ids`, then everyone linked: one tree, and every file found is shared. */
async function anyOrder(ids: string[], run: Step[]) {
  const { net, all } = await project(ids, { discover: true, start: false });
  startAll(all);
  const link = (on: boolean) => {
    for (let i = 0; i < ids.length; i++)
      for (let j = i + 1; j < ids.length; j++)
        net[on ? "link" : "partition"](ids[i] as string, ids[j] as string);
  };
  let linked = true;
  const found = new Set<string>();
  for (const s of run) {
    const d = all[s.by] as Device;
    const nodes = d.index.doc().nodes;
    const of = (t: string) =>
      Object.keys(nodes)
        .filter((id) => String(nodes[id]?.type) === t && String(nodes[id]?.name) !== "main.typ")
        .sort();
    if (s.do === "find") {
      const path = PATHS[s.n] as string;
      if (!d.disk.files.has(path)) {
        const text = `t${s.n}\n`;
        d.disk.files.set(path, text);
        found.add(text);
        d.disk.emitListed();
      }
    } else if (s.do === "link" || s.do === "cut") {
      if (linked !== (s.do === "link")) link(!linked);
      linked = s.do === "link";
    } else {
      const texts = of("text");
      const dirs = of("dir");
      const id = (s.do === "rename" ? texts : dirs)[s.n % 2];
      // A move under another folder may close a cycle: FO-8.
      if (id) move(d, id, s.do === "rename" ? `r${s.n}.md` : `m${s.n}`, dirs[s.n] ?? null);
    }
    await net.settle({ quietSteps: 2 });
    await Promise.all(all.map((x) => x.docs.settled()));
  }
  if (!linked) link(true);
  for (const d of all) d.disk.emitListed();
  // One tree everywhere, at some point after the last event, and it stays.
  const trees = () => new Set(all.map((d) => JSON.stringify(Object.entries(treeOf(d)).sort())));
  await until(net, all, () => trees().size, 1);
  await quiet(net, all);
  expect([...trees()]).toHaveLength(1);
  for (const d of all) {
    for (const text of found) expect([...d.disk.files.values()]).toContain(text);
    // Every file on the disk is a node's: none is left out, whatever was renamed before it came. Go's record does not
    // tell: a file claimed for a node that is elsewhere has one too.
    expect([...d.disk.files.keys()].filter((path) => !d.docs.paths.includes(path))).toEqual([]);
    expect(reasons(d)).toEqual([]);
  }
}

// One run per test, from fixed seeds: a failure names its seed, and no test needs a time of its own.
for (const [ids, seeds] of [
  [["a", "b"], 16],
  [["a", "b", "c"], 10],
] as const)
  fc.sample(steps(ids.length), { seed: 20_261_231, numRuns: seeds }).forEach((run, n) => {
    it(`FM1c2a1-P${ids.length} FO-2 FO-5 FO-8 ${ids.length} devices find, rename and move files and folders in any order, linked or not: one tree everywhere, every file found is shared (order ${n + 1})`, () =>
      anyOrder([...ids], run));
  });
