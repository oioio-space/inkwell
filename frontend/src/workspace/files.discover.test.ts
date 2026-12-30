import { next as A } from "@automerge/automerge";
import type { DocumentId } from "@automerge/automerge-repo";
import { afterEach, expect, it, vi } from "vitest";
import { rng } from "../net/simnet";
import { admittedUrls, entryPath, writeTextNode } from "../store/fileIndex";
import { ExternalEditError } from "../store/GoStorageAdapter";
import { type FileDoc, fileGenesis } from "../store/genesis";
import {
  alone,
  at,
  crashed,
  type Device,
  nodesOf,
  openFile,
  PROJECT,
  project,
  quiet,
  shutdownLive,
  startAll,
  type,
  until,
} from "./ed1kit";
import { HELD_MARK, KEPT, LEFTOVERS_SCANNED } from "./files.svelte";
import { incompressible, MemoryStorage, reloaded } from "./memoryStorage";
import { optOutScope } from "./optoutScope";
import { usedByEntry } from "./usedByEntry";

afterEach(shutdownLive);

/** The notShared banner of `d`, as `path: reason`, sorted. */
function notShared(d: Device): string[] {
  const b = d.docs.banners.find((x) => x.kind === "notShared");
  return b && b.kind === "notShared" ? b.files.map((f) => `${f.path}: ${f.reason}`).sort() : [];
}

/** A clock run by hand for FD-3's hold. */
function clock() {
  let waiting: (() => void)[] = [];
  return {
    later: (run: () => void) => {
      waiting.push(run);
      return () => {
        waiting = waiting.filter((w) => w !== run);
      };
    },
    pending: () => waiting.length,
    fire: () => {
      const now = waiting;
      waiting = [];
      for (const run of now) run();
    },
  };
}

it("FM1a-T1 FD-1 a file found in the folder is published on its own: Bob gets it, and what cannot be shared is listed with its reason", async () => {
  const { net, all } = await project(["a", "b"], {
    discover: true,
    start: false,
    isBlob: (p) => p.endsWith(".png"),
  });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("a.md", "# a\n");
  a.disk.files.set("dir/b.typ", "#b\n");
  a.disk.files.set(entryPath(), "main\n");
  // Go owns the entry (the workspace claims it at open).
  a.disk.records.set(entryPath(), { recorded: "main\n", point: undefined });
  a.disk.files.set("logo.png", "png");
  a.disk.files.set("bad:name.md", "x");
  a.disk.files.set("data.bin", "bin");
  a.disk.binary.add("data.bin");
  a.disk.files.set("huge.txt", "huge");
  a.disk.large.add("huge.txt");
  startAll(all);
  await until(net, all, () => at(b, "a.md"), "# a\n");
  await until(net, all, () => at(b, "dir/b.typ"), "#b\n");
  await until(net, all, () => b.disk.blobTree.has("logo.png"), true);
  // Three files were published (BN-6: the png is a blob node, FM1b-1): the entry, the bad name, the binary
  // and the big one were not. Bob's tree carries the png.
  expect(nodesOf(a)).toBe(3);
  expect(nodesOf(b)).toBe(3);
  expect([...b.disk.files.keys()].sort()).toEqual(["a.md", "dir/b.typ"]);
  expect([...b.disk.blobTree.keys()]).toEqual(["logo.png"]);
  // The same genesis on both: one document per (path, bytes).
  expect(a.docs.nodeAt("a.md")).toBe(b.docs.nodeAt("a.md"));
  expect(notShared(a)).toEqual(["bad:name.md: name", "data.bin: notText", "huge.txt: tooBig"]);
});

it("FM1a-T1a FD-1 FD-4 a file Go already owns is never discovered: its claim is free, so Go refuses it, and nothing is published twice", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("a.md", "# a\n");
  a.disk.files.set("owned.md", "mine\n");
  a.disk.records.set("owned.md", { recorded: "mine\n", point: undefined });
  startAll(all);
  await until(net, all, () => at(b, "a.md"), "# a\n");
  await quiet(net, all);
  expect(at(b, "owned.md")).toBeUndefined();
  expect(nodesOf(a)).toBe(1);
  // The claim a pass makes is free (FD-4): the owned file was not even claimed.
  expect(a.disk.log.filter(([op, p]) => op === "claim" && p === "owned.md")).toEqual([]);
});

it("FM1a-T2 FD-2 a locked device, or one whose rights are unknown, publishes nothing; the pass runs when the lock is lifted", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false });
  const [a, b] = all as [Device, Device];
  a.locked = true;
  a.disk.files.set("a.md", "# a\n");
  startAll(all);
  await quiet(net, all);
  await a.docs.discover();
  await quiet(net, all);
  expect(nodesOf(a)).toBe(0);
  expect(a.disk.log.filter(([op]) => op === "claim")).toEqual([]);
  a.locked = false;
  a.docs.rightsChanged();
  await until(net, all, () => at(b, "a.md"), "# a\n");
  expect(nodesOf(b)).toBe(1);
});

it("FM1a-T2a FD-2 two devices that discover the same bytes at the same path build one node: no election is needed", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("same.md", "same\n");
  b.disk.files.set("same.md", "same\n");
  startAll(all);
  await quiet(net, all);
  await until(net, all, () => nodesOf(a) === 1 && nodesOf(b) === 1, true);
  expect(a.docs.nodeAt("same.md")).toBe(b.docs.nodeAt("same.md"));
  expect(at(a, "same.md")).toBe("same\n");
  expect(at(b, "same.md")).toBe("same\n");
});

it("FM1a-T3 FD-3 FD-12 no timer: a pass runs on ready and on each Listed, a new file is published by its Listed alone, and an idle device lists nothing", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("one.md", "1\n");
  startAll(all);
  await quiet(net, all);
  expect(at(b, "one.md")).toBe("1\n");
  const lists = vi.spyOn(a.disk, "listFiles");
  a.disk.files.set("two.md", "2\n");
  await quiet(net, all);
  // No Listed, no pass: the file waits.
  expect(lists).not.toHaveBeenCalled();
  expect(at(b, "two.md")).toBeUndefined();
  a.disk.emitListed();
  await quiet(net, all);
  expect(at(b, "two.md")).toBe("2\n");
  expect(lists).toHaveBeenCalled();
});

it("FM1a-T3a FD-3 several Listed in a row make one pass, and a pass writes all its nodes in one change of G", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false });
  const [a, b] = all as [Device, Device];
  startAll(all);
  await quiet(net, all);
  for (const n of ["x", "y", "z"]) a.disk.files.set(`${n}.md`, `${n}\n`);
  const before = A.getAllChanges(a.index.doc() as A.Doc<unknown>).length;
  const lists = vi.spyOn(a.disk, "listFiles");
  for (let i = 0; i < 5; i++) a.disk.emitListed();
  await quiet(net, all);
  expect(at(b, "z.md")).toBe("z\n");
  expect(lists.mock.calls.length).toBeLessThanOrEqual(2);
  expect(A.getAllChanges(a.index.doc() as A.Doc<unknown>).length - before).toBe(1);
});

it("FM1a-T3b FD-3 an empty file that appeared since the start pass is held one more debounce; one present at the start is published at once", async () => {
  const c = clock();
  const { net, all } = await project(["a", "b"], { discover: true, start: false, later: c.later });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("empty-at-start.md", "");
  startAll(all);
  await quiet(net, all);
  expect(at(b, "empty-at-start.md")).toBe("");
  expect(nodesOf(b)).toBe(1);
  // An editor truncates, then writes: the empty file is not published yet.
  a.disk.files.set("saved.md", "");
  a.disk.emitListed();
  await quiet(net, all);
  expect(nodesOf(a)).toBe(1);
  expect(c.pending()).toBe(1);
  a.disk.files.set("saved.md", "written\n");
  c.fire();
  await quiet(net, all);
  expect(at(b, "saved.md")).toBe("written\n");
  // The bytes published are the written ones: never the empty file.
  expect(a.docs.nodeAt("saved.md")).toBe(b.docs.nodeAt("saved.md"));
  expect(nodesOf(a)).toBe(2);
});

/** The documents a repo holds (the genesis of a file that was claimed shows here, one that was refused does not). */
const held = (d: Device, path: string, text: string) =>
  Object.hasOwn(d.repo.handles, fileGenesis(PROJECT, path, text).documentId);

it("FM1a-T4 FD-4 a claim that fails publishes nothing and leaves no document; the Listed its write causes starts again from the bytes on the disk", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("c.md", "v1\n");
  let first = true;
  a.disk.onClaim = (path) => {
    if (!first || path !== "c.md") return;
    first = false;
    a.disk.files.set("c.md", "v2\n"); // her editor saved after the read
  };
  startAll(all);
  await quiet(net, all);
  expect(nodesOf(a)).toBe(0);
  expect(a.disk.claims.size).toBe(0);
  expect(held(a, "c.md", "v1\n")).toBe(false);
  expect(at(b, "c.md")).toBeUndefined();
  a.disk.emitListed();
  await until(net, all, () => at(b, "c.md"), "v2\n");
  expect(nodesOf(a)).toBe(1);
});

it("FM1a3-A1 FD-6 a large file opened, opted out, resynchronised and typed in is stored whole", async () => {
  const storage = new MemoryStorage();
  const { net, all } = await project(["a", "b"], { discover: true, storage: alone(storage) });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  const text = `${incompressible(4096)}\n`;
  a.disk.files.set("g.md", text);
  // Opening saves the genesis (#dropDoc flushes it before the opt-out removes it): heads the repo then remembers.
  await a.docs.open("g.md");
  await a.docs.optOut("g.md");
  await a.docs.resync("g.md");
  await until(net, all, () => at(b, "g.md"), text);
  type(a, "g.md", "x");
  await a.repo.flush();
  const id = fileGenesis(PROJECT, "g.md", text).documentId as DocumentId;
  expect(await reloaded(storage, id)).toBe(`x${text}`);
});

it("FM1a-T4a FD-4 a crash between the claim and the node: the next start finds the claim pending, writes the node and attests, by the claimed document", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("c.md", "v1\n");
  a.disk.afterClaim = () => {
    throw new Error("the page went away");
  };
  startAll(all);
  await quiet(net, all);
  expect(nodesOf(a)).toBe(0);
  expect([...a.disk.claims.keys()]).toEqual(["c.md"]);
  expect(a.disk.claims.get("c.md")?.written).toBe(false);
  // The page reloads: a new FileDocs over the same disk.
  a.docs.stop();
  a.disk.afterClaim = undefined;
  const again = a.remake();
  again.start(a.index);
  await until(net, all, () => at(b, "c.md"), "v1\n");
  expect(a.disk.claims.size).toBe(0);
  expect(a.disk.log.map(([op]) => op).filter((op) => op.startsWith("settle"))).toEqual([
    "settle:attested",
  ]);
  expect(nodesOf(a)).toBe(1);
  again.stop();
});

it("FM1a-T4b FD-4 a claim marked written whose node is absent is never written again, and the file is never deleted: it is retired and listed", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("c.md", "v1\n");
  a.disk.afterMark = () => {
    throw new Error("the page went away after the mark");
  };
  startAll(all);
  await quiet(net, all);
  expect(a.disk.claims.get("c.md")?.written).toBe(true);
  expect(nodesOf(a)).toBe(0);
  a.docs.stop();
  a.disk.afterMark = undefined;
  const again = a.remake();
  again.start(a.index);
  await quiet(net, all);
  await again.settled();
  expect(a.disk.claims.size).toBe(0);
  expect(nodesOf(a)).toBe(0);
  expect(at(a, "c.md")).toBe("v1\n"); // never deleted: this device never wrote the node
  expect(a.disk.retired.get("c.md")).toBe("v1\n");
  expect(at(b, "c.md")).toBeUndefined();
  expect(again.banners.some((x) => x.kind === "notShared")).toBe(true);
  again.stop();
});

it("FM1a-T4c FD-4 the keystrokes a crash left in a file's document are published as a first edit, whether or not its view is open", async () => {
  const storage = new MemoryStorage();
  await crashed(storage, "c.md", "base\n", "typed ");
  const { net, all } = await project(["a", "b"], {
    discover: true,
    start: false,
    storage: alone(storage),
  });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("c.md", "base\n");
  startAll(all);
  await until(net, all, () => at(b, "c.md"), "typed base\n");
  await until(net, all, () => at(a, "c.md"), "typed base\n");
  expect(nodesOf(b)).toBe(1);
});

it("FM1a-T4d FD-4 retour au fichier: a document that holds only its genesis writes nothing and leaves the repo; a typed one merges what she saved meanwhile and loses neither", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a] = all as [Device, Device];
  await quiet(net, all);
  // Only its genesis: nothing is written to her file.
  a.disk.files.set("g.md", "only\n");
  await a.docs.open("g.md");
  const writes = () => a.disk.log.filter(([op]) => op === "writeBack");
  await a.docs.optOut("g.md");
  expect(writes()).toEqual([]);
  expect(at(a, "g.md")).toBe("only\n");
  expect(held(a, "g.md", "only\n")).toBe(false);
  // Typed: her editor saved a line before the opt-out ran; both survive.
  a.disk.files.set("t.md", "base\n");
  const view = await a.docs.open("t.md");
  expect(view.handle).toBeDefined();
  const out = a.docs.optOut("t.md");
  type(a, "t.md", "typed ");
  a.disk.files.set("t.md", "base\nsaved\n");
  expect((await out).ok).toBe(true);
  await quiet(net, all);
  const text = at(a, "t.md") ?? "";
  expect(text).toContain("typed ");
  expect(text).toContain("saved\n");
  expect(held(a, "t.md", "base\n")).toBe(false);
  expect(nodesOf(a)).toBe(0);
});

it("FM1a-T4e FD-4 the keystrokes a crash left in the document of an opted-out file go back to her file, and nothing is published", async () => {
  const storage = new MemoryStorage();
  const { g } = await crashed(storage, "s.md", "secret\n", "typed ");
  const { net, all } = await project(["a", "b"], {
    discover: true,
    start: false,
    storage: alone(storage),
  });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("s.md", "secret\n");
  a.disk.rules.push({ path: "s.md", folder: false });
  startAll(all);
  await until(net, all, () => at(a, "s.md"), "typed secret\n");
  await quiet(net, all);
  expect(nodesOf(b)).toBe(0);
  expect(at(b, "s.md")).toBeUndefined();
  expect(Object.hasOwn(a.repo.handles, g.documentId)).toBe(false);
  await a.repo.flush();
  expect(storage.docs().has(g.documentId)).toBe(false);
});

// OP1r (C2, docs/plans/2026-12-13-op1r-open-budget-after-fm1a.md §5, gate OP1r2): FD-4's start recovery reads the
// copies a write-ahead mark names, never every owned or opted-out file, except once per device for older copies.
const OPTED = ["o1.md", "o2.md", "o3.md"];

/** Opts `OPTED` out on `d`'s disk, each holding `text(path)`; returns the OPTED paths read since. */
function optedReads(d: Device, text: (path: string) => string): () => string[] {
  for (const path of OPTED) {
    d.disk.files.set(path, text(path));
    d.disk.rules.push({ path, folder: false });
  }
  const read = vi.spyOn(d.disk, "read");
  return () => read.mock.calls.map(([path]) => path).filter((path) => OPTED.includes(path));
}

/** A device past its once-per-device scan of the copies older than the marks. */
async function scanned(storage: MemoryStorage): Promise<MemoryStorage> {
  await storage.save(LEFTOVERS_SCANNED, new Uint8Array([1]));
  return storage;
}

const markOf = (id: string) => [HELD_MARK, id];

it("OP1r-R1 past its one scan, a start with no marked copy reads none of the owned or opted-out files", async () => {
  const storage = await scanned(new MemoryStorage());
  const { net, all } = await project(["a", "b"], {
    discover: true,
    start: false,
    storage: alone(storage),
  });
  const [a] = all as [Device, Device];
  const reads = optedReads(a, (path) => `${path}\n`.repeat(50));
  startAll(all);
  await quiet(net, all);
  expect(reads()).toEqual([]);
});

it("OP1r-R2 a marked copy a crash left still goes back to its file, its mark goes, and only its file is read", async () => {
  const storage = await scanned(new MemoryStorage());
  const { g } = await crashed(storage, "s.md", "secret\n", "typed ");
  await storage.save(markOf(g.documentId), new Uint8Array());
  const { net, all } = await project(["a", "b"], {
    discover: true,
    start: false,
    storage: alone(storage),
  });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("s.md", "secret\n");
  a.disk.rules.push({ path: "s.md", folder: false });
  const reads = optedReads(a, (path) => `${path}\n`);
  startAll(all);
  await until(net, all, () => at(a, "s.md"), "typed secret\n");
  await quiet(net, all);
  expect(nodesOf(b)).toBe(0);
  expect(reads()).toEqual([]);
  await a.repo.flush();
  expect(storage.docs().has(g.documentId)).toBe(false);
  await until(net, all, () => storage.data.has(markOf(g.documentId).join("/")), false);
});

it("OP1r-R3 an unpublished copy is marked before its first chunk is stored, and its mark goes with it", async () => {
  const storage = new MemoryStorage();
  const order: string[] = [];
  const save = storage.save.bind(storage);
  storage.save = async (key, value) => {
    order.push(key.join("/"));
    return save(key, value);
  };
  const { net, all } = await project(["a", "b"], { discover: false, storage: alone(storage) });
  const [a] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("t.md", "base\n");
  const view = await openFile(a, "t.md");
  const id = view.handle?.documentId as string;
  expect(id).toBeDefined();
  type(a, "t.md", "typed ");
  await a.repo.flush();
  const mark = markOf(id).join("/");
  const first = order.findIndex((k) => k.startsWith(`${id}/`));
  expect(first).toBeGreaterThan(-1);
  expect(order.indexOf(mark)).toBeGreaterThan(-1);
  expect(order.indexOf(mark)).toBeLessThan(first);
  // A copy dropped (« Ne pas synchroniser » while she types, FD-6): its keystrokes go to her file, and the copy
  // and its mark leave the storage.
  a.disk.files.set("u.md", "other\n");
  const u = (await openFile(a, "u.md")).handle?.documentId as string;
  expect(storage.data.has(markOf(u).join("/"))).toBe(true);
  const out = a.docs.optOut("u.md");
  type(a, "u.md", "typed ");
  expect((await out).ok).toBe(true);
  await quiet(net, all);
  expect(at(a, "u.md")).toBe("typed other\n");
  await until(net, all, () => storage.data.has(markOf(u).join("/")), false);
  expect(storage.docs().has(u)).toBe(false);
});

it("OP1r-R4 an unmarked copy an older build left is brought back by the one scan, which runs once per device", async () => {
  const storage = new MemoryStorage();
  const { g } = await crashed(storage, "s.md", "secret\n", "typed ");
  const { net, all } = await project(["a", "b"], {
    discover: true,
    start: false,
    storage: alone(storage),
  });
  const [a] = all as [Device, Device];
  a.disk.files.set("s.md", "secret\n");
  a.disk.rules.push({ path: "s.md", folder: false });
  const reads = optedReads(a, (path) => `${path}\n`);
  startAll(all);
  await until(net, all, () => at(a, "s.md"), "typed secret\n");
  await quiet(net, all);
  expect(await storage.load(LEFTOVERS_SCANNED)).toBeDefined();
  expect(reads().sort()).toEqual([...OPTED].sort());
  // The next start of this device reads none of them again.
  const again = a.remake();
  const before = reads().length;
  again.start(a.index);
  await again.ready;
  await quiet(net, all);
  again.stop();
  expect(reads().length).toBe(before);
  await a.repo.flush();
  expect(storage.docs().has(g.documentId)).toBe(false);
});

it("FM1a-T5 FD-5 an open view with no keystroke becomes the bound document when the pass publishes the file; what is typed afterwards reaches Bob", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("v.md", "view\n");
  const view = await a.docs.open("v.md");
  expect(view.handle).toBeDefined();
  expect(nodesOf(a)).toBe(0);
  a.disk.emitListed();
  await until(net, all, () => at(b, "v.md"), "view\n");
  // One document: the view's, now bound at the path.
  expect(a.docs.handleAt("v.md")?.documentId).toBe(view.handle?.documentId);
  type(a, "v.md", "typed ");
  await until(net, all, () => at(b, "v.md"), "typed view\n");
  expect(nodesOf(b)).toBe(1);
});

it("FM1a-T5a FD-5 keystrokes typed in an open view before the pass are kept: the first edit's publication takes the file, once, with them", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("v.md", "view\n");
  await a.docs.open("v.md");
  type(a, "v.md", "kept ");
  a.disk.emitListed();
  await until(net, all, () => at(b, "v.md"), "kept view\n");
  expect(nodesOf(a)).toBe(1);
  expect(nodesOf(b)).toBe(1);
  expect(a.disk.log.filter(([op, p]) => op === "claim" && p === "v.md").length).toBe(1);
});

it("FM1a-T5b FD-5 an open view of a file that changed since it was opened is read again: the pass never publishes the stale genesis, the reopened view's bytes are the file's", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("v.md", "old\n");
  await a.docs.open("v.md");
  a.disk.files.set("v.md", "new\n"); // her editor saved after the view was made
  a.disk.emitListed();
  await quiet(net, all);
  expect(nodesOf(a)).toBe(0);
  expect(at(b, "v.md")).toBeUndefined();
  await a.docs.open("v.md"); // the view reads the disk again
  a.disk.emitListed();
  await until(net, all, () => at(b, "v.md"), "new\n");
  expect(nodesOf(b)).toBe(1);
});

it("FM1a-T6 FD-6 an opted-out file is never published: not discovered, never claimed, listed with its reason; a peer's node at the same bytes takes a suffixed name here", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("p.md", "secret\n");
  expect(await a.docs.optOut("p.md")).toEqual({ ok: true });
  a.disk.emitListed();
  await quiet(net, all);
  expect(nodesOf(b)).toBe(0);
  expect(a.disk.log.filter(([op, p]) => op === "claim" && p === "p.md")).toEqual([]);
  expect(notShared(a)).toEqual(["p.md: optedOut"]);
  // Bob publishes the same bytes: Alice's file stays hers, the node is projected under another name.
  b.disk.files.set("p.md", "secret\n");
  b.disk.emitListed();
  await until(net, all, () => nodesOf(a), 1);
  await quiet(net, all);
  expect(at(a, "p.md")).toBe("secret\n");
  expect(a.docs.nodeAt("p.md")).toBeUndefined();
  const others = [...a.disk.files.keys()].filter((k) => k !== "p.md");
  expect(others.length).toBe(1);
  expect(at(a, others[0] as string)).toBe("secret\n");
});

it("FM1a-T6a FD-6 a folder rule covers the files of the folder not yet published and the ones created later, and nothing else", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("priv/one.md", "1\n");
  a.disk.files.set("pub.md", "2\n");
  expect(await a.docs.optOut("priv", true)).toEqual({ ok: true });
  a.disk.emitListed();
  await until(net, all, () => at(b, "pub.md"), "2\n");
  a.disk.files.set("priv/two.md", "3\n"); // created after the rule
  a.disk.files.set("Priv/three.md", "4\n"); // another case of the same folder
  a.disk.emitListed();
  await quiet(net, all);
  expect([...b.disk.files.keys()]).toEqual(["pub.md"]);
  expect(nodesOf(a)).toBe(1);
  expect(notShared(a)).toEqual([
    "Priv/three.md: optedOut",
    "priv/one.md: optedOut",
    "priv/two.md: optedOut",
  ]);
});

it("FM1a-T6f FD-6 a folder rule leaves the files of the folder that are already shared syncing, and covers the rest and what comes later", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("priv/shared.md", "shared\n");
  a.disk.emitListed();
  await until(net, all, () => at(b, "priv/shared.md"), "shared\n");
  a.disk.files.set("priv/waiting.md", "waiting\n");
  expect(await a.docs.optOut("priv", true)).toEqual({ ok: true });
  a.disk.files.set("priv/later.md", "later\n");
  a.disk.emitListed();
  await quiet(net, all);
  // The listing marks only what Go does not own (OptOut = !Owned && excluded).
  const listed = await a.disk.listFiles();
  expect(listed.filter((f) => f.optOut).map((f) => f.path)).toEqual([
    "priv/later.md",
    "priv/waiting.md",
  ]);
  expect(notShared(a)).toEqual(["priv/later.md: optedOut", "priv/waiting.md: optedOut"]);
  expect(at(b, "priv/waiting.md")).toBeUndefined();
  expect(at(b, "priv/later.md")).toBeUndefined();
  // The shared one keeps syncing, both ways.
  await openFile(a, "priv/shared.md");
  type(a, "priv/shared.md", "more ");
  await until(net, all, () => at(b, "priv/shared.md"), "more shared\n");
});

it("FM1a-T6b FD-6 « Resynchroniser » lifts the rule and nothing else: the next pass publishes the file as a new one, and an opt-out of a shared file is refused", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("p.md", "later\n");
  await a.docs.optOut("p.md");
  a.disk.emitListed();
  await quiet(net, all);
  expect(nodesOf(b)).toBe(0);
  await a.docs.resync("p.md");
  await until(net, all, () => at(b, "p.md"), "later\n");
  expect(a.disk.rules).toEqual([]);
  // Now it is shared: « Ne pas synchroniser » is refused, as IG-5 says.
  expect(await a.docs.optOut("p.md")).toEqual({ ok: false, reason: "shared" });
  expect(a.disk.rules).toEqual([]);
});

it("FM1a-T6c FD-6 an opt-out waits for a publication of the file in flight, never interrupts it, and is then refused", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("p.md", "race\n");
  await a.docs.open("p.md");
  type(a, "p.md", "typed ");
  const out = await a.docs.optOut("p.md");
  expect(out).toEqual({ ok: false, reason: "shared" });
  await until(net, all, () => at(b, "p.md"), "typed race\n");
  expect(a.disk.rules).toEqual([]);
});

it("FM1a-T6d FD-6 an opt-out takes the unpublished document of the file out of the repo and closes its view, so a peer's node at the same bytes never binds to it", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("p.md", "secret\n");
  const view = await a.docs.open("p.md");
  expect(view.handle).toBeDefined();
  expect(held(a, "p.md", "secret\n")).toBe(true);
  await a.docs.optOut("p.md");
  expect(held(a, "p.md", "secret\n")).toBe(false);
  expect(a.docs.handleAt("p.md")).toBeUndefined();
  b.disk.files.set("p.md", "secret\n");
  b.disk.emitListed();
  await until(net, all, () => nodesOf(a), 1);
  await quiet(net, all);
  expect(a.docs.handleAt("p.md")).toBeUndefined();
  expect(at(a, "p.md")).toBe("secret\n");
});

it("FM1a-T6e FD-6 the view of an opted-out file reads the disk, read-only, bound to no document, even once a peer published the same bytes", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("p.md", "secret\n");
  await a.docs.optOut("p.md");
  const first = await a.docs.open("p.md");
  expect(first).toMatchObject({ path: "p.md", readOnly: true, optedOut: true });
  expect(first.handle).toBeUndefined();
  expect(first.pending).toBeUndefined();
  b.disk.files.set("p.md", "secret\n");
  b.disk.emitListed();
  await until(net, all, () => nodesOf(a), 1);
  const again = await a.docs.open("p.md");
  expect(again).toMatchObject({ readOnly: true, optedOut: true });
  expect(again.handle).toBeUndefined();
});

it("FM1a-T7 FD-7 « Prendre la leur » on a never-adopted file opts the aside name out: nothing of the file moved aside is shared", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  // Bob's file appears after his start pass and no Listed is pushed: it stays unpublished.
  b.disk.files.set("notes.md", "bob\n");
  const ga = await publishFound(net, all, a, "notes.md", "alice\n");
  await until(net, all, () => b.docs.banners.some((x) => x.kind === "homonym"), true);
  await b.docs.takeTheirs("notes.md");
  await quiet(net, all);
  const aside = [...b.disk.files].find(([, t]) => t === "bob\n")?.[0];
  expect(aside).toBeDefined();
  expect(b.disk.excluded(aside as string)).toBe(true);
  expect(b.disk.excluded("notes.md")).toBe(false);
  b.disk.emitListed();
  await quiet(net, all);
  expect(nodesOf(a)).toBe(1);
  expect(nodesOf(b)).toBe(1);
  expect(at(a, aside as string)).toBeUndefined();
  expect(at(b, "notes.md")).toBe("alice\n");
  expect(ga.documentId).toBeDefined();
});

/** Alice's pass publishes `path`: the file is written, a Listed pushed, and the node reaches everyone. */
async function publishFound(
  net: Parameters<typeof quiet>[0],
  all: Device[],
  a: Device,
  path: string,
  text: string,
) {
  a.disk.files.set(path, text);
  a.disk.emitListed();
  await until(net, all, () => all.every((d) => d.docs.nodeAt(path) !== undefined || d !== a), true);
  await until(net, all, () => nodesOf(a), 1);
  return fileGenesis(PROJECT, path, text);
}

it("FM1a-T8 FD-8 at 256 nodes the files past the bound are listed with their reason, in the listing's order, and every file under it is published", {
  timeout: 60_000,
}, async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false });
  const [a, b] = all as [Device, Device];
  for (let i = 0; i < 258; i++) a.disk.files.set(`f${String(i).padStart(3, "0")}.md`, `${i}\n`);
  startAll(all);
  await until(net, all, () => nodesOf(b), 256, { maxRounds: 60 });
  expect(nodesOf(a)).toBe(256);
  expect(notShared(a)).toEqual(["f256.md: nodes", "f257.md: nodes"]);
});

it("FM1a-T8a FD-8 at the loaded-characters bound the file that would pass it is left out, named by the bound, and the smaller ones after it still go", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false, maxChars: 100 });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("a.md", "x".repeat(60));
  a.disk.files.set("b.md", "y".repeat(60));
  a.disk.files.set("c.md", "z".repeat(30));
  startAll(all);
  await until(net, all, () => at(b, "c.md"), "z".repeat(30));
  expect(at(b, "a.md")).toBe("x".repeat(60));
  expect(at(b, "b.md")).toBeUndefined();
  expect(notShared(a)).toEqual(["b.md: chars"]);
});

it("FM1a-T9 FD-9 FD-1 a pass never publishes over a node: a different file at a path a node of G holds stays hers, ED-14's, and nothing is published for it", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("n.md", "alice\n");
  a.docs.start(a.index);
  await until(net, all, () => nodesOf(b), 1);
  // Bob's G has the node; only now does his folder show a different file at that path.
  b.disk.files.set("n.md", "bob\n");
  b.docs.start(b.index);
  await quiet(net, all);
  b.disk.emitListed();
  await quiet(net, all);
  expect(nodesOf(a)).toBe(1);
  expect(nodesOf(b)).toBe(1);
  expect(at(b, "n.md")).toBe("bob\n");
  expect(b.disk.log.filter(([op, p]) => op === "claim" && p === "n.md")).toEqual([]);
  expect(b.docs.banners.some((x) => x.kind === "homonym" && x.path === "n.md")).toBe(true);
});

it("FM1a-T10 FD-10 a device that joins finds only files Go owns: it discovers none, claims none, and receives every published file", async () => {
  const { net, all } = await project(["a", "b", "c"], { discover: true, start: false });
  const [a, b, c] = all as [Device, Device, Device];
  a.disk.files.set("one.md", "1\n");
  a.disk.files.set("dir/two.md", "2\n");
  a.docs.start(a.index);
  b.docs.start(b.index);
  await until(net, all, () => nodesOf(a), 2);
  c.docs.start(c.index);
  await until(net, all, () => [at(c, "one.md"), at(c, "dir/two.md")], ["1\n", "2\n"]);
  await quiet(net, all);
  expect(c.disk.log.filter(([op]) => op === "claim")).toEqual([]);
  expect(nodesOf(c)).toBe(2);
  expect(nodesOf(a)).toBe(2);
});

it("FM1a-T11 FD-11 an opted-out file is linked to no document and nothing typed in its view leaves: its bytes stay on this device while a peer edits the node at the same bytes", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("s.md", "secret\n");
  await a.docs.optOut("s.md");
  b.disk.files.set("s.md", "secret\n");
  b.disk.emitListed();
  await until(net, all, () => at(b, "s.md") !== undefined && nodesOf(a), 1);
  type(b, "s.md", "bob ");
  await until(net, all, () => [...a.disk.files.values()].includes("bob secret\n"), true);
  // Alice's own file is untouched and bound to nothing.
  expect(at(a, "s.md")).toBe("secret\n");
  expect(a.docs.handleAt("s.md")).toBeUndefined();
  const view = await a.docs.open("s.md");
  expect(view).toMatchObject({ readOnly: true, optedOut: true });
  expect(view.handle).toBeUndefined();
  // Adoption (ED-15) never asks Go to claim an opted-out path.
  expect(a.disk.log.filter(([op, p]) => op === "claim" && p === "s.md")).toEqual([]);
  expect(a.disk.records.has("s.md")).toBe(false);
});

it("FM1a-T4f FD-4 FD-12 a claim Go refuses because it owns the path by now (the free claim) publishes nothing, leaves no document and starts no loop", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, start: false });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("r.md", "raced\n");
  a.disk.onClaim = (path) => {
    // The projection of a peer's file took the path between the listing and the claim.
    a.disk.records.set(path, { recorded: "raced\n", point: undefined });
  };
  startAll(all);
  await quiet(net, all);
  expect(nodesOf(a)).toBe(0);
  expect(nodesOf(b)).toBe(0);
  expect(held(a, "r.md", "raced\n")).toBe(false);
  expect(a.disk.claims.size).toBe(0);
  expect(a.disk.log.filter(([op, p]) => op === "claim" && p === "r.md").length).toBe(1);
});

/**
 * One run of the discovery model on three real repos over simnet: files appear on the disks, some are
 * opted out, passes run, a device joins late. At every quiescent point: one document per (path,
 * bytes), every discoverable file of a writer is in every device's G, no opted-out byte is on another
 * device.
 */
async function discoverRun(seed: number): Promise<void> {
  const random = rng(seed);
  const pick = <T>(xs: readonly T[]): T => xs[Math.floor(random() * xs.length)] as T;
  const ids = ["a", "b", "c"];
  const { net, all } = await project(ids, { discover: true, start: false }, seed);
  // A path used by one device only: no homonym can hide a file from G.
  const written = new Map<string, { device: string; text: string }>(); // path → who wrote it
  const optedOut = new Map<string, string>(); // `${device}/${path}` → its secret bytes
  let joined = 2;
  all[0]?.docs.start(all[0].index);
  all[1]?.docs.start(all[1].index);
  const shared = ["same one\n", "same two\n"];
  for (let step = 0; step < 18; step++) {
    const d = pick(all.slice(0, joined));
    const r = random();
    if (r < 0.5) {
      // A new file: a path of its own, or one every device may write with shared bytes.
      const own = random() < 0.6;
      const path = own ? `${d.id}/n${step}.md` : `common/s${Math.floor(random() * 3)}.md`;
      if (d.disk.files.has(path)) continue;
      const text = own ? `${d.id} wrote ${step}\n` : pick(shared);
      d.disk.files.set(path, text);
      if (own) written.set(path, { device: d.id, text });
      d.disk.emitListed();
    } else if (r < 0.7) {
      const mine = [...written].filter(([, w]) => w.device === d.id);
      const pending = mine.filter(([p]) => !d.disk.records.has(p) && !optedOut.has(`${d.id}/${p}`));
      if (pending.length === 0) continue;
      const [path, w] = pick(pending);
      // Opted out before any pass saw it: a rule on a file Go does not own yet.
      if ((await d.docs.optOut(path)).ok) optedOut.set(`${d.id}/${path}`, w.text);
    } else if (r < 0.85) {
      d.disk.emitListed();
    } else if (joined < 3) {
      const c = all[2] as Device;
      c.docs.start(c.index);
      joined = 3;
    }
    if (step % 5 === 4) await quiet(net, all);
  }
  if (joined < 3) {
    (all[2] as Device).docs.start((all[2] as Device).index);
  }
  for (const d of all) d.disk.emitListed();
  await quiet(net, all);
  await quiet(net, all);
  expect(written.size, `seed ${seed}: the run wrote files`).toBeGreaterThan(0);
  // One document per (path, bytes): no genesis named by two nodes of G, on any device.
  for (const d of all) {
    const urls = admittedUrls(d.index.doc(), undefined);
    expect(new Set(urls).size, `seed ${seed}: ${d.id} names a document twice`).toBe(urls.length);
  }
  // Every discoverable file of a writer is in every device's G.
  for (const [path, w] of written) {
    if (optedOut.has(`${w.device}/${path}`)) continue;
    const id = fileGenesis(PROJECT, path, w.text).url;
    for (const d of all)
      expect(
        admittedUrls(d.index.doc(), undefined),
        `seed ${seed}: ${path} in ${d.id}'s G`,
      ).toContain(id);
  }
  // No opted-out byte is on another device.
  for (const [key, text] of optedOut) {
    const owner = key.split("/")[0];
    for (const d of all)
      if (d.id !== owner)
        expect([...d.disk.files.values()], `seed ${seed}: ${key} on ${d.id}`).not.toContain(text);
  }
  // Each device's own opted-out file is still what she had.
  for (const [key, text] of optedOut) {
    const [owner, ...rest] = key.split("/");
    const d = all.find((x) => x.id === owner) as Device;
    expect(d.disk.files.get(rest.join("/")), `seed ${seed}: ${key} untouched`).toBe(text);
  }
}

for (const seed of [3, 11, 29, 47, 83, 131]) {
  it(`FM1a-P1 FD-1 FD-4 FD-6 FD-9 discovery, opt-out and a late join over simnet converge (seed ${seed})`, async () => {
    process.stderr.write(`FM1a-P1: seed ${seed}\n`);
    await discoverRun(seed);
  }, 60_000);
}

it("FM1a-T4g FD-4 FD-11 a dropped document leaves no chunk in the storage, and a peer's document of the same id never loads her keystrokes", async () => {
  const storage = new MemoryStorage();
  const { g } = await crashed(storage, "s.md", "secret\n", "typed ");
  const { net, all } = await project(["a", "b"], {
    discover: true,
    start: false,
    storage: alone(storage),
  });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("s.md", "secret\n");
  a.disk.rules.push({ path: "s.md", folder: false });
  startAll(all);
  await until(net, all, () => at(a, "s.md"), "typed secret\n");
  await quiet(net, all);
  await a.repo.flush();
  expect(storage.docs().has(g.documentId)).toBe(false);
  // Bob publishes the same bytes: the same document id, which Alice now loads as a peer's.
  b.disk.files.set("s.md", "secret\n");
  b.disk.emitListed();
  await until(net, all, () => nodesOf(a), 1);
  await quiet(net, all);
  const copies = [...a.disk.files].filter(([p]) => p !== "s.md").map(([, t]) => t);
  expect(copies).toEqual(["secret\n"]);
});

it("FM1a-T8b FD-8 a file published under the bound whose node G then pushes past ED-13's target is listed under the bound too", {
  timeout: 120_000,
}, async () => {
  const { net, all } = await project(["a", "b", "c"], { discover: true, start: false });
  const [a, b, c] = all as [Device, Device, Device];
  net.partition("a", "c");
  net.partition("b", "c");
  const paths = Array.from({ length: 256 }, (_, i) => `f${String(i).padStart(3, "0")}.md`);
  for (const p of paths) a.disk.files.set(p, `${p}\n`);
  // Carol's file gets a node id below Alice's largest, so the target leaves that one out once G joins.
  const id = (p: string, t: string) => fileGenesis(PROJECT, p, t).nodeId;
  const largest = paths.reduce((m, p) => (id(p, `${p}\n`) > id(m, `${m}\n`) ? p : m));
  let text = "";
  for (let i = 0; !text; i++)
    if (id("new.md", `n${i}\n`) < id(largest, `${largest}\n`)) text = `n${i}\n`;
  c.disk.files.set("new.md", text);
  startAll(all);
  await until(net, all, () => [nodesOf(b), nodesOf(c)], [256, 1], { maxRounds: 60 });
  net.link("a", "c");
  net.link("b", "c");
  await until(net, all, () => notShared(a).includes(`${largest}: nodes`), true, { maxRounds: 60 });
  expect(a.docs.banners.some((x) => x.kind === "bound" && x.path === largest)).toBe(true);
});

it("FM1a-T4h FD-4 the keystrokes a crash left in the document of a file Go owns go back to her file, Go refreshes what it recorded, and nothing is published", async () => {
  const storage = new MemoryStorage();
  const { g } = await crashed(storage, "own.md", "base\n", "typed ");
  const { net, all } = await project(["a", "b"], {
    discover: true,
    start: false,
    storage: alone(storage),
  });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("own.md", "base\n");
  a.disk.records.set("own.md", { recorded: "base\n", point: undefined });
  startAll(all);
  await until(net, all, () => at(a, "own.md"), "typed base\n");
  await quiet(net, all);
  expect(a.disk.records.get("own.md")?.recorded).toBe("typed base\n");
  expect(nodesOf(a)).toBe(0);
  expect(nodesOf(b)).toBe(0);
  expect(Object.hasOwn(a.repo.handles, g.documentId)).toBe(false);
});

it("FM1a-T6g FD-6 the preview of a rule counts the files it concerns and the ones already shared that keep syncing", () => {
  const f = (path: string, owned = false) => ({ path, size: 1, main: false, owned, optOut: false });
  const files = [
    f("priv/a.md"),
    f("priv/b.md", true),
    f("Priv/sub/c.md"),
    f("other/d.md"),
    f("priv.md"),
  ];
  expect(optOutScope(files, "priv", true)).toEqual({ covered: 2, kept: 1 });
  expect(optOutScope(files, "priv.md", false)).toEqual({ covered: 1, kept: 0 });
  expect(optOutScope(files, "priv/b.md", false)).toEqual({ covered: 0, kept: 1 });
});

it("FM1a-T6h FD-6 IG-4 a file the compile entry uses is never opted out: the rule is refused and nothing changes", async () => {
  const entry = '#include "chapter.typ"\n#image("/figs/logo.svg")';
  const { net, all } = await project(["a", "b"], {
    discover: true,
    usedByEntry: (p) => usedByEntry(entry, p),
  });
  const [a] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("chapter.typ", "= c\n");
  a.disk.files.set("figs/logo.svg", "<svg/>");
  a.disk.files.set("other.md", "x\n");
  expect(await a.docs.optOut("chapter.typ")).toEqual({
    ok: false,
    reason: "used",
    name: "chapter.typ",
  });
  expect(await a.docs.optOut("figs", true)).toEqual({
    ok: false,
    reason: "used",
    name: "figs/logo.svg",
  });
  expect(a.disk.rules).toEqual([]);
  expect(await a.docs.optOut("other.md")).toEqual({ ok: true });
  expect(usedByEntry(entry, "Chapter.typ")).toBe(true);
  expect(usedByEntry(entry, "other.md")).toBe(false);
});

async function optedOutWithPeerNode(bytes: string) {
  const p = await project(["a", "b"], { discover: true });
  const [a, b] = p.all as [Device, Device];
  await quiet(p.net, p.all);
  a.disk.files.set("p.md", "secret\n");
  await a.docs.optOut("p.md");
  a.disk.emitListed();
  await quiet(p.net, p.all);
  b.disk.files.set("p.md", bytes);
  b.disk.emitListed();
  await until(p.net, p.all, () => nodesOf(a), 1);
  await quiet(p.net, p.all);
  const aside = [...a.disk.files.keys()].find((k) => k !== "p.md") as string;
  return { ...p, a, b, aside };
}

it("FM1a-T6i FD-6 « Resynchroniser » on a node of G at the path, same bytes: her file is adopted in place, the copy unbound and deleted, one document", async () => {
  const { net, all, a, aside } = await optedOutWithPeerNode("secret\n");
  expect(aside).toBeDefined();
  const copy = a.docs.nodeAt(aside);
  expect(copy).toBeDefined();
  await a.docs.resync("p.md");
  await quiet(net, all);
  expect(a.disk.log.filter(([op, p]) => op === "adopt" && p === "p.md")).toEqual([
    ["adopt", "p.md"],
  ]);
  expect([...a.disk.files.keys()]).toEqual(["p.md"]);
  expect(a.docs.nodeAt("p.md")).toBe(copy);
  expect(a.docs.nodeAt(aside)).toBeUndefined();
  expect(nodesOf(a)).toBe(1);
  expect(a.disk.claims.size).toBe(0);
  expect(a.disk.records.has("p.md")).toBe(true);
  expect(a.disk.records.has(aside)).toBe(false);
  expect(a.docs.banners.some((x) => x.kind === "homonym")).toBe(false);
});

it("FM1a-T6l FD-6 « Resynchroniser » adopting in place: an edit of the copy made outside is merged first, never deleted with it", async () => {
  const { net, all, a, aside } = await optedOutWithPeerNode("secret\n");
  a.disk.files.set(aside, "secret\nedited\n");
  await a.docs.resync("p.md");
  await quiet(net, all);
  expect(a.disk.log.some(([op]) => op === "adopt")).toBe(true);
  expect(a.disk.files.has(aside)).toBe(false);
  expect(at(a, "p.md")).toBe("secret\nedited\n");
});

it("FM1a-T6m FD-6 « Resynchroniser » on a node of G at the path, other bytes: an ED-14 homonym, nothing is adopted and nothing deleted", async () => {
  const { net, all, a, b, aside } = await optedOutWithPeerNode("theirs\n");
  await a.docs.resync("p.md");
  await quiet(net, all);
  expect(a.disk.log.some(([op]) => op === "adopt")).toBe(false);
  expect(at(a, "p.md")).toBe("secret\n");
  expect(at(a, aside)).toBe("theirs\n");
  expect(at(b, "p.md")).toBe("theirs\n");
  expect(a.docs.banners.some((x) => x.kind === "homonym" && x.path === "p.md")).toBe(true);
});

it("FM1a-T6n FD-6 « Resynchroniser » with no node at the path: the next pass discovers the file as a new one", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("n.md", "new\n");
  await a.docs.optOut("n.md");
  await a.docs.resync("n.md");
  await until(net, all, () => at(b, "n.md"), "new\n");
  expect(a.disk.log.some(([op]) => op === "adopt")).toBe(false);
});

/** G gains the node of `path` holding `text` and loses it in the next change: its document was named, then removed. */
function nodeCameAndWent(d: Device, path: string, text: string, peer = d.id): void {
  const g = fileGenesis(PROJECT, path, text);
  writeTextNode(d.index, PROJECT, path, g.nodeId, g.url, { peer, name: peer });
  d.index.change((doc) => {
    delete doc.nodes[g.nodeId];
  });
}

it("FM1a-T4i FD-4 a first edit whose node G shows removed when it would be written ends retired: her keystrokes go back to her file and its document leaves the repo", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("c.md", "v1\n");
  a.disk.onClaim = (path) => {
    if (path === "c.md") nodeCameAndWent(a, "c.md", "v1\n"); // G removes it while Go claims the path
  };
  await a.docs.open("c.md");
  type(a, "c.md", "typed ");
  await until(net, all, () => at(a, "c.md"), "typed v1\n");
  await quiet(net, all);
  expect(a.disk.log.some(([op, p]) => op === "settle:retired" && p === "c.md")).toBe(true);
  expect(a.disk.claims.size).toBe(0);
  expect(held(a, "c.md", "v1\n")).toBe(false);
  expect(a.index.doc()?.nodes[fileGenesis(PROJECT, "c.md", "v1\n").nodeId]).toBeUndefined();
});

it("FM1a-T4j FD-4 a discovered file whose node G shows removed when it would be written ends retired: its seeded genesis leaves the repo and her file is untouched", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("c.md", "v1\n");
  a.disk.onClaim = (path) => {
    if (path === "c.md") nodeCameAndWent(a, "c.md", "v1\n");
  };
  await a.docs.discover();
  await until(net, all, () => a.disk.retired.get("c.md"), "v1\n");
  await quiet(net, all);
  expect(a.disk.claims.size).toBe(0);
  expect(at(a, "c.md")).toBe("v1\n");
  expect(held(a, "c.md", "v1\n")).toBe(false);
  expect(notShared(a)).toEqual(["c.md: retired"]);
});

/** A claim marked written is pending on `c.md`, and its node came and went in G. */
async function pendingGone(writer: "a" | "b") {
  const p = await project(["a", "b"], { discover: true });
  const [a, b] = p.all as [Device, Device];
  await quiet(p.net, p.all);
  a.disk.files.set("other.md", "o\n"); // Alice writes a node: her actor is hers
  await a.docs.discover();
  await until(p.net, p.all, () => at(b, "other.md"), "o\n");
  a.disk.files.set("c.md", "v1\n");
  a.disk.records.set("c.md", { recorded: "v1\n", point: undefined });
  a.disk.claims.set("c.md", {
    doc: fileGenesis(PROJECT, "c.md", "v1\n").documentId,
    written: true,
  });
  nodeCameAndWent(writer === "a" ? a : b, "c.md", "v1\n");
  await quiet(p.net, p.all);
  await a.docs.discover();
  return { ...p, a };
}

it("FM1a-T4k FD-4 the restart settles a claim marked written whose node this device wrote and G removed as released: her unchanged file is deleted as a removal does, her unchanged file is deleted as a removal does", async () => {
  const { a } = await pendingGone("a");
  expect(a.disk.log.some(([op, path]) => op === "settle:released" && path === "c.md")).toBe(true);
  expect(at(a, "c.md")).toBeUndefined();
});

it("FM1a-T4m FD-4 the restart settles a claim marked written whose node another device wrote and G removed as retired: her file stays and is never deleted, her file stays and is never deleted", async () => {
  const { a } = await pendingGone("b");
  expect(a.disk.log.some(([op, path]) => op === "settle:retired" && path === "c.md")).toBe(true);
  expect(at(a, "c.md")).toBe("v1\n");
});

/**
 * What her repo gains while a file opted out here is written back (FD-6, FD-11): no document at all,
 * private or shared. `during` runs at the write-back, once the file's keystrokes were taken.
 */
function watchGains(
  a: Device,
  storage: MemoryStorage,
  during?: () => void,
): { gained: () => string[]; stored: () => string[] } {
  const before = new Set(Object.keys(a.repo.handles));
  const kept = new Set(storage.docs());
  before.add(fileGenesis(PROJECT, "p.md", "secret\n").documentId); // the peer's document is no gain of hers
  const write = a.disk.writeBack.bind(a.disk);
  a.disk.writeBack = async (path, sum, text) => {
    during?.();
    await write(path, sum, text);
  };
  return {
    gained: () => Object.keys(a.repo.handles).filter((k) => !before.has(k)),
    stored: () => [...storage.docs()].filter((k) => !kept.has(k) && !before.has(k)),
  };
}

/** No document of hers was made nor stored for the file: her keystrokes only went to the file. */
async function expectNoDocument(seen: { gained: () => string[]; stored: () => string[] }) {
  expect(seen.gained()).toEqual([]);
  expect(seen.stored()).toEqual([]);
}

it("FM1a-T6j FD-6 FD-11 keystrokes typed while a file's document is being built go to her file when she opts it out, never into the peer's document of the same bytes", async () => {
  const storage = new MemoryStorage();
  const { net, all } = await project(["a", "b"], {
    discover: true,
    idle: () => () => {},
    storage: alone(storage),
  }); // no idle moment: the build waits for a keystroke
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  const seen = watchGains(a, storage);
  const id = fileGenesis(PROJECT, "p.md", "secret\n").documentId;
  a.disk.files.set("p.md", "secret\n");
  const view = await a.docs.open("p.md", "secret\n"); // the text given: no document is asked for
  // The queue of jobs is held, so the build of the document waits behind the opt-out and the peer's node.
  let release = () => {};
  const gate = new Promise<void>((r) => {
    release = r;
  });
  const list = a.disk.listFiles.bind(a.disk);
  let first = true;
  a.disk.listFiles = () => {
    if (!first) return list();
    first = false;
    return gate.then(list);
  };
  const held = a.docs.discover();
  const out = a.docs.optOut("p.md");
  b.disk.files.set("p.md", "secret\n");
  await b.docs.discover();
  // Alice's queue is held: only the network and Bob run until the node reaches her index.
  for (let i = 0; i < 10 && nodesOf(a) < 1; i++) {
    await net.settle();
    await b.docs.settled();
  }
  expect(nodesOf(a)).toBe(1);
  // Now the build is asked for: it waits for the queue, which holds the opt-out and the node's reconciliation.
  view.pending?.edit([{ at: 0, remove: 0, put: "typed " }]);
  release();
  await held;
  expect(await out).toEqual({ ok: true });
  await until(net, all, () => at(a, "p.md"), "typed secret\n");
  await quiet(net, all);
  const text = (d: Device) =>
    (d.repo.handles[id as keyof typeof d.repo.handles] as { doc(): FileDoc } | undefined)?.doc()
      ?.text;
  expect(text(b)).toBe("secret\n"); // the peer's document never saw her keystrokes
  expect(text(a)).not.toContain("typed");
  expect(a.disk.log.filter(([op, p]) => op === "claim" && p === "p.md")).toEqual([]);
  await expectNoDocument(seen);
});

it("FM1a-T6r FD-6 FD-11 keystrokes waiting when Go refuses the file reach her file, and the view is read-only before the write-back starts: no handle is ever exposed to it", async () => {
  const storage = new MemoryStorage();
  const { net, all } = await project(["a", "b"], {
    discover: true,
    idle: () => () => {},
    storage: alone(storage),
  }); // no idle moment: the build waits for a keystroke
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  const seen = watchGains(a, storage, () => {
    expect(view.pending?.closed).toBe(true); // read-only before the write-back starts
    view.pending?.edit([{ at: 0, remove: 0, put: "more " }]); // a key typed now goes nowhere
    expect(view.pending?.handle).toBeUndefined();
  });
  const id = fileGenesis(PROJECT, "p.md", "secret\n").documentId;
  a.disk.files.set("p.md", "secret\n");
  const view = await a.docs.open("p.md", "secret\n"); // the text given: no document is asked for
  // The queue of jobs is held, so the build of the document waits behind the opt-out and the peer's node.
  let release = () => {};
  const gate = new Promise<void>((r) => {
    release = r;
  });
  const list = a.disk.listFiles.bind(a.disk);
  let first = true;
  a.disk.listFiles = () => {
    if (!first) return list();
    first = false;
    return gate.then(list);
  };
  const held = a.docs.discover();
  const out = a.docs.optOut("p.md");
  b.disk.files.set("p.md", "secret\n");
  await b.docs.discover();
  // Alice's queue is held: only the network and Bob run until the node reaches her index.
  for (let i = 0; i < 10 && nodesOf(a) < 1; i++) {
    await net.settle();
    await b.docs.settled();
  }
  expect(nodesOf(a)).toBe(1);
  // Now the build is asked for: it waits for the queue, which holds the opt-out and the node's reconciliation.
  view.pending?.edit([{ at: 0, remove: 0, put: "typed " }]);
  release();
  await held;
  expect(await out).toEqual({ ok: true });
  await until(net, all, () => at(a, "p.md"), "typed secret\n");
  await quiet(net, all);
  const text = (d: Device) =>
    (d.repo.handles[id as keyof typeof d.repo.handles] as { doc(): FileDoc } | undefined)?.doc()
      ?.text;
  expect(text(b)).toBe("secret\n"); // the peer's document never saw her keystrokes
  expect(text(a)).not.toContain("typed");
  expect(a.disk.log.filter(([op, p]) => op === "claim" && p === "p.md")).toEqual([]);
  await expectNoDocument(seen);
});

async function restarted(opts: { discover: boolean; locked: boolean }) {
  const storage = new MemoryStorage();
  const { g } = await crashed(storage, "own.md", "base\n", "typed ");
  const p = await project(["a", "b"], {
    discover: opts.discover,
    start: false,
    storage: alone(storage),
  });
  const [a] = p.all as [Device, Device];
  a.locked = opts.locked;
  a.disk.files.set("own.md", "base\n");
  a.disk.records.set("own.md", { recorded: "base\n", point: undefined });
  startAll(p.all);
  await until(p.net, p.all, () => at(a, "own.md"), "typed base\n");
  await quiet(p.net, p.all);
  expect(a.disk.records.get("own.md")?.recorded).toBe("typed base\n");
  expect(Object.hasOwn(a.repo.handles, g.documentId)).toBe(false);
  expect(a.disk.log.filter(([op]) => op === "claim")).toEqual([]);
}

it("FM1a-T4l FD-4 the keystrokes a crash left in the document of a file Go owns go back to her file at every start, with discovery off", () =>
  restarted({ discover: false, locked: false }));
it("FM1a-T4n FD-4 the keystrokes a crash left in the document of a file Go owns go back to her file at every start, on a locked device", () =>
  restarted({ discover: true, locked: true }));

it("FM1a-T6o FD-6 FD-11 when Go refuses the adoption of a file in a folder it has opted out and no copy of the node is bound here (a folder rule covers every name), the keystrokes go to her file, never into the peer's document", async () => {
  const { net, all } = await project(["a", "b"], { discover: true, idle: () => () => {} });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  const id = fileGenesis(PROJECT, "priv/p.md", "secret\n").documentId;
  a.disk.files.set("priv/p.md", "secret\n");
  // Go holds the folder rule, but the listing the webview reads does not say so.
  a.disk.rules.push({ path: "priv", folder: true });
  const list = a.disk.listFiles.bind(a.disk);
  a.disk.listFiles = async () => (await list()).map((f) => ({ ...f, optOut: false }));
  const view = await a.docs.open("priv/p.md", "secret\n");
  b.disk.files.set("priv/p.md", "secret\n");
  await b.docs.discover();
  await until(net, all, () => nodesOf(a), 1);
  expect(a.docs.nodeAt("priv/p.md")).toBeUndefined(); // no name here: nothing is bound
  view.pending?.edit([{ at: 0, remove: 0, put: "typed " }]);
  await until(net, all, () => at(a, "priv/p.md"), "typed secret\n");
  const text = (d: Device) =>
    (d.repo.handles[id as keyof typeof d.repo.handles] as { doc(): FileDoc } | undefined)?.doc()
      ?.text;
  expect(text(b)).toBe("secret\n");
  expect(text(a)).not.toContain("typed");
  expect([...a.disk.files.keys()]).toEqual(["priv/p.md"]); // no copy anywhere
});

it("FM1a-T6k FD-6 FD-11 when Go refuses the adoption of a file it has opted out (this device's listing was stale), the keystrokes go to her file, never into the peer's document", async () => {
  const storage = new MemoryStorage();
  const { net, all } = await project(["a", "b"], {
    discover: true,
    idle: () => () => {},
    storage: alone(storage),
  });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  const seen = watchGains(a, storage);
  const id = fileGenesis(PROJECT, "p.md", "secret\n").documentId;
  a.disk.files.set("p.md", "secret\n");
  // Go holds the rule, but the listing the webview reads does not say so.
  a.disk.rules.push({ path: "p.md", folder: false });
  const list = a.disk.listFiles.bind(a.disk);
  a.disk.listFiles = async () => (await list()).map((f) => ({ ...f, optOut: false }));
  const view = await a.docs.open("p.md", "secret\n");
  b.disk.files.set("p.md", "secret\n");
  await b.docs.discover();
  await until(net, all, () => nodesOf(a), 1);
  view.pending?.edit([{ at: 0, remove: 0, put: "typed " }]);
  await until(net, all, () => at(a, "p.md"), "typed secret\n");
  const text = (d: Device) =>
    (d.repo.handles[id as keyof typeof d.repo.handles] as { doc(): FileDoc } | undefined)?.doc()
      ?.text;
  expect(text(b)).toBe("secret\n");
  expect(text(a)).not.toContain("typed");
  await expectNoDocument(seen);
});

it("FM1a-T6s FD-4 FD-6 FD-11 keystrokes whose write-back Go refuses four times stay in the storage alone, in the outbox of kept keystrokes (FM1b-4b), never in the repo, and the next start takes them back to her file as after a crash", async () => {
  const storage = new MemoryStorage();
  const { net, all } = await project(["a", "b"], {
    discover: true,
    idle: () => () => {},
    storage: alone(storage),
  });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  const id = fileGenesis(PROJECT, "p.md", "secret\n").documentId;
  a.disk.files.set("p.md", "secret\n");
  a.disk.rules.push({ path: "p.md", folder: false }); // Go holds the rule; the listing does not say so
  const list = a.disk.listFiles.bind(a.disk);
  a.disk.listFiles = async () => (await list()).map((f) => ({ ...f, optOut: false }));
  let refused = 0;
  a.disk.writeBack = async () => {
    refused++;
    a.disk.files.set("p.md", "secret\nher save\n"); // her editor saved after the first read, and not since
    throw new ExternalEditError(); // the file changed under the hash check, whatever is written
  };
  const view = await a.docs.open("p.md", "secret\n");
  b.disk.files.set("p.md", "secret\n");
  await b.docs.discover();
  await until(net, all, () => nodesOf(a), 1);
  view.pending?.edit([{ at: 0, remove: 0, put: "typed " }]);
  await quiet(net, all);
  expect(refused).toBe(4); // ED-8 then ED-7, four attempts, never more
  expect(at(a, "p.md")).toBe("secret\nher save\n");
  const typedIn = (d: Device) =>
    (d.repo.handles[id as keyof typeof d.repo.handles] as { doc(): FileDoc } | undefined)?.doc()
      ?.text;
  expect(typedIn(a) ?? "").not.toContain("typed"); // never in a document of the repo
  expect(typedIn(b)).toBe("secret\n");
  // Kept in the storage alone, in the outbox of kept keystrokes, under no document id (FM1b-4b).
  expect(await storage.loadRange([KEPT])).toHaveLength(1);
  expect(storage.docs().has(fileGenesis(PROJECT, "p.md", "secret\nher save\n").documentId)).toBe(
    false,
  );
  // The next start: the very recovery of a crash returns them to her file.
  const again = await project(["a", "b"], {
    discover: true,
    start: false,
    storage: alone(storage),
  });
  const [a2] = again.all as [Device, Device];
  a2.disk.files.set("p.md", "secret\nher save\n"); // unchanged since the last read
  a2.disk.rules.push({ path: "p.md", folder: false });
  startAll(again.all);
  await until(again.net, again.all, () => at(a2, "p.md"), "typed secret\nher save\n");
});

it("FM1a-T6u FD-4 FD-6 FD-11 a save from her editor between the read and the write-back is merged: both her save and the keystrokes end up in the file, in no document of the repo", async () => {
  const storage = new MemoryStorage();
  const { net, all } = await project(["a", "b"], {
    discover: true,
    idle: () => () => {},
    storage: alone(storage),
  });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  const id = fileGenesis(PROJECT, "p.md", "secret\n").documentId;
  a.disk.files.set("p.md", "secret\n");
  a.disk.rules.push({ path: "p.md", folder: false }); // Go holds the rule; the listing does not say so
  const list = a.disk.listFiles.bind(a.disk);
  a.disk.listFiles = async () => (await list()).map((f) => ({ ...f, optOut: false }));
  const write = a.disk.writeBack.bind(a.disk);
  let saved = false;
  a.disk.writeBack = async (path, sum, text) => {
    if (!saved) {
      saved = true;
      a.disk.files.set("p.md", "secret\nher save\n"); // her editor saves after the read
    }
    await write(path, sum, text);
  };
  const view = await a.docs.open("p.md", "secret\n");
  b.disk.files.set("p.md", "secret\n");
  await b.docs.discover();
  await until(net, all, () => nodesOf(a), 1);
  view.pending?.edit([{ at: 0, remove: 0, put: "typed " }]);
  await quiet(net, all);
  const typedIn = (d: Device) =>
    (d.repo.handles[id as keyof typeof d.repo.handles] as { doc(): FileDoc } | undefined)?.doc()
      ?.text;
  const merged = a.disk.files.get("p.md") ?? "";
  expect(merged).toContain("typed ");
  expect(merged).toContain("her save");
  expect(typedIn(a) ?? "").not.toContain("typed"); // never in a document of the repo
});

it("FM1a-T6t FD-6 FD-2 a Listed push on a device that publishes nothing (discovery off, or a reader) still refreshes what is opted out: its view of that file is read-only on the disk", async () => {
  for (const locked of [false, true]) {
    const { net, all } = await project(["a", "b"], { discover: locked });
    const [a] = all as [Device, Device];
    a.locked = locked;
    await quiet(net, all);
    a.disk.files.set("p.md", "secret\n");
    a.disk.rules.push({ path: "p.md", folder: false }); // set by another window, learned by the push
    await a.docs.discover();
    const view = await a.docs.open("p.md", "secret\n");
    expect(view).toMatchObject({ readOnly: true, optedOut: true });
  }
});

it("FM1a-T5c FD-5 FD-9 a guest in Ctrl+S mode that receives a peer's new file has it on its disk, so it appears in its listing", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  b.manual = true; // the native walk's guest saves with Ctrl+S
  await quiet(net, all);
  await publishFound(net, all, a, "sheet.csv", "x,y\n1,2\n");
  await until(net, all, () => at(b, "sheet.csv"), "x,y\n1,2\n");
  expect((await b.disk.listPaths()).includes("sheet.csv")).toBe(true);
  // Later changes of a file that is on disk wait for the save.
  type(a, "sheet.csv", "z", 0);
  await quiet(net, all);
  expect(at(b, "sheet.csv")).toBe("x,y\n1,2\n");
});

it("FM1a-T5d FD-5 in Ctrl+S mode a file whose read fails (there, but unreadable) is no absent file: nothing is written at start and it keeps its bytes", async () => {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a] = all as [Device, Device];
  a.manual = true;
  await quiet(net, all);
  a.disk.readProjection = async () => {
    throw new Error("unreadable");
  };
  await publishFound(net, all, a, "p.md", "mine\n");
  await quiet(net, all);
  expect(a.disk.log.filter(([op, p]) => op === "write" && p === "p.md")).toEqual([]);
  expect(a.disk.files.get("p.md")).toBe("mine\n");
});

it("FM1a2-T1 FD-4 a discovered file's node is written only once its document is in the storage: a page closed after the publication leaves no node without its document", async () => {
  const storage = new MemoryStorage();
  const { net, all } = await project(["a", "b"], {
    discover: true,
    start: false,
    storage: alone(storage),
  });
  const [a] = all as [Device, Device];
  a.disk.files.set("found.md", "untouched\n");
  const id = fileGenesis(PROJECT, "found.md", "untouched\n").documentId;
  // When G gains the node, the document it names must already be durable (automerge-repo's import
  // saves nothing until a later change: the publication has to make it so).
  const stored: boolean[] = [];
  a.index.on("change", () => {
    if (nodesOf(a) > stored.length) stored.push(storage.docs().has(id));
  });
  startAll(all);
  await until(net, all, () => nodesOf(a), 1);
  await quiet(net, all);
  expect(stored).toEqual([true]);
});

/** What the confirmation is asked before a folder rule shares files (FM1A5-3). */
type Ask = { folder: string; count: number };

/**
 * « Resynchroniser » with the person's `answer`: what was asked, and what it says it shared and which ruled folder
 * it lifted (undefined when she cancelled).
 */
async function lift(d: Device, path: string, folder = false, answer = true) {
  const asked: Ask[] = [];
  const resync = d.docs.resync.bind(d.docs) as unknown as (
    path: string,
    folder: boolean,
    confirm: (ask: Ask) => Promise<boolean>,
  ) => Promise<{ shared: number; folder: string } | undefined>;
  const done = await resync(path, folder, async (ask) => {
    asked.push(ask);
    return answer;
  });
  return { asked, done };
}

/** Two devices; `a` opts out `rules`, then finds `files` in its folder. */
async function ruled(rules: [string, boolean][], files: string[]) {
  const { net, all } = await project(["a", "b"], { discover: true });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  for (const [path, folder] of rules)
    expect(await a.docs.optOut(path, folder)).toEqual({ ok: true });
  for (const path of files) a.disk.files.set(path, `${path}\n`);
  a.disk.emitListed();
  await quiet(net, all);
  expect(nodesOf(b)).toBe(0);
  return { net, all, a, b };
}

it("FM1A5-T1 FM1A5-1 « Resynchroniser » on a file kept private by its folder's rule lifts that rule: Bob gets it, a rule elsewhere stays", async () => {
  const { net, all, a, b } = await ruled(
    [
      ["priv", true],
      ["other", true],
    ],
    ["priv/secret.md"],
  );
  const { asked, done } = await lift(a, "priv/secret.md");
  expect(a.disk.rules).toEqual([{ path: "other", folder: true }]);
  expect(asked).toEqual([{ folder: "priv", count: 1 }]);
  expect(done).toEqual({ shared: 1, folder: "priv" });
  await until(net, all, () => at(b, "priv/secret.md"), "priv/secret.md\n");
});

it("FM1A5-T2 FM1A5-1 « Resynchroniser » on a file lifts every rule that covers it: its own and each folder above, in another case too", async () => {
  const { net, all, a, b } = await ruled(
    [
      ["Priv", true],
      ["priv/sub", true],
      ["priv/sub/n.md", false],
      ["priv2", true],
    ],
    ["priv/sub/n.md"],
  );
  await lift(a, "priv/sub/n.md");
  expect(a.disk.rules).toEqual([{ path: "priv2", folder: true }]);
  await until(net, all, () => at(b, "priv/sub/n.md"), "priv/sub/n.md\n");
});

it("FM1A5-T3 FM1A5-1 « Resynchroniser » on a subfolder lifts the rule above; a rule below stays and is not counted", async () => {
  const { net, all, a, b } = await ruled(
    [
      ["priv", true],
      ["priv/sub/x.md", false],
    ],
    ["priv/sub/n.md", "priv/sub/x.md"],
  );
  const { asked } = await lift(a, "priv/sub", true);
  expect(a.disk.rules).toEqual([{ path: "priv/sub/x.md", folder: false }]);
  expect(asked).toEqual([{ folder: "priv", count: 1 }]);
  await until(net, all, () => at(b, "priv/sub/n.md"), "priv/sub/n.md\n");
  expect(nodesOf(b)).toBe(1);
});

it("FM1A5-T4 FM1A5-3 a cancelled confirmation changes nothing: the rule stays and nothing is shared", async () => {
  const { net, all, a, b } = await ruled([["priv", true]], ["priv/secret.md"]);
  const { asked, done } = await lift(a, "priv/secret.md", false, false);
  expect(asked).toEqual([{ folder: "priv", count: 1 }]);
  expect(done).toBeUndefined();
  await quiet(net, all);
  expect(a.disk.rules).toEqual([{ path: "priv", folder: true }]);
  expect(nodesOf(b)).toBe(0);
});

it("FM1A5-T9 FM1A5-3 the count is the files that would be shared: those kept private by their own rule or a built-in are left out", async () => {
  const { a } = await ruled(
    [
      ["priv", true],
      ["priv/x.md", false],
    ],
    ["priv/a.md", "priv/b.md", "priv/x.md", "priv/Thumbs.db"],
  );
  expect((await lift(a, "priv/a.md", false, false)).asked).toEqual([{ folder: "priv", count: 2 }]);
});

it("FM1A5-T10 FM1A5-3 a folder rule with nothing to share is lifted without a question, and claims no sharing", async () => {
  const { a } = await ruled([["priv", true]], []);
  const { asked, done } = await lift(a, "priv", true);
  expect(asked).toEqual([]);
  expect(a.disk.rules).toEqual([]);
  expect(done).toEqual({ shared: 0, folder: "priv" });
});

it("FM1A5-T11 FM1A5-3 a reader shares nothing: no question, the rule is lifted, the answer counts no file", async () => {
  const { net, all, a, b } = await ruled([["priv", true]], ["priv/secret.md"]);
  a.locked = true;
  const { asked, done } = await lift(a, "priv/secret.md");
  expect(a.disk.rules).toEqual([]);
  expect(asked).toEqual([]);
  expect(done).toEqual({ shared: 0, folder: "priv" });
  await quiet(net, all);
  expect(nodesOf(b)).toBe(0);
});

it("FM1A5-T12 FM1A5-6 a lift that fails rejects, which is not a cancel: the rules stay and nothing is shared", async () => {
  const { net, all, a, b } = await ruled([["priv", true]], ["priv/secret.md"]);
  vi.spyOn(a.disk, "setOptOut").mockRejectedValue(new Error("store failed"));
  await expect(lift(a, "priv/secret.md")).rejects.toThrow("store failed");
  await quiet(net, all);
  expect(a.disk.rules).toEqual([{ path: "priv", folder: true }]);
  expect(nodesOf(b)).toBe(0);
});

it("FM1A5-T13 FM1A5-6 a preview that fails rejects too: nothing is asked and no rule is lifted", async () => {
  const { a } = await ruled([["priv", true]], ["priv/secret.md"]);
  Object.assign(a.disk, { liftPreview: () => Promise.reject(new Error("preview failed")) });
  await expect(lift(a, "priv/secret.md")).rejects.toThrow("preview failed");
  expect(a.disk.rules).toEqual([{ path: "priv", folder: true }]);
});

it("FM1A5-T14 FM1A5-3 what is said shared is what the pass published: a file that is not text is asked for, not counted", async () => {
  const { net, all, a, b } = await ruled([["priv", true]], ["priv/data.md"]);
  a.disk.binary.add("priv/data.md");
  const { asked, done } = await lift(a, "priv/data.md");
  expect(asked).toEqual([{ folder: "priv", count: 1 }]);
  expect(done).toEqual({ shared: 0, folder: "priv" });
  await quiet(net, all);
  expect(nodesOf(b)).toBe(0);
});

it("FM1A5-T15 FM1A5-3 the question does not hold the queue: while it is open, a new file of Bob's still reaches Alice", async () => {
  const { net, a, b } = await ruled([["priv", true]], ["priv/secret.md"]);
  let answer: (yes: boolean) => void = () => {};
  let asked = () => {};
  const open = new Promise<string>((resolve) => {
    asked = () => resolve("asked");
  });
  const resync = a.docs.resync.bind(a.docs) as unknown as (
    path: string,
    folder: boolean,
    confirm: () => Promise<boolean>,
  ) => Promise<unknown>;
  const done = resync("priv/secret.md", false, () => {
    asked();
    return new Promise<boolean>((resolve) => {
      answer = resolve;
    });
  });
  expect(await Promise.race([open, done.then(() => "done without asking")])).toBe("asked");
  b.disk.files.set("bob.md", "bob\n");
  b.disk.emitListed();
  // Only Bob's queue and the network are awaited: Alice's would never settle if the question held it.
  await until(net, [b], () => at(a, "bob.md"), "bob\n");
  answer(false);
  await done;
});
