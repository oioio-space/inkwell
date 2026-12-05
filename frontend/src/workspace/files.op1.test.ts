import { next as A } from "@automerge/automerge";
import {
  type Chunk,
  type DocumentId,
  type PeerId,
  Repo,
  type StorageAdapterInterface,
  type StorageKey,
} from "@automerge/automerge-repo";
import { fileActor, toHex } from "@inkwell/protocol";
import { afterEach, expect, it, vi } from "vitest";
import * as genesis from "../store/genesis";
import type { Idle } from "../store/pendingText";
import { type Device, PROJECT, project, quiet, shutdownLive, until } from "./ed1kit";
import { ORPHANS_PURGED } from "./files.svelte";

// OP1 (docs/plans/2026-12-04-op1-open-speed.md §3 D1-D2, §6): a file opens on the text the
// workspace read, its document built after the paint, kept in memory, stored at its first change.
// Counted, never timed (method v2 rule 16).

vi.mock("../store/genesis", async (original) => {
  const real = await original<typeof import("../store/genesis")>();
  return { ...real, fileGenesis: vi.fn(real.fileGenesis) };
});
const builds = (path: string) =>
  vi.mocked(genesis.fileGenesis).mock.calls.filter(([, p]) => p === path).length;

afterEach(async () => {
  await shutdownLive();
  vi.mocked(genesis.fileGenesis).mockClear();
});

/** A storage in memory that counts the values saved under each document. */
class CountingStorage implements StorageAdapterInterface {
  readonly data = new Map<string, Uint8Array>();
  readonly saves = new Map<string, number>();
  async load(key: StorageKey) {
    return this.data.get(key.join("/"));
  }
  async save(key: StorageKey, value: Uint8Array) {
    this.data.set(key.join("/"), value);
    const doc = key[0] as string;
    this.saves.set(doc, (this.saves.get(doc) ?? 0) + 1);
  }
  async remove(key: StorageKey) {
    this.data.delete(key.join("/"));
  }
  async loadRange(prefix: StorageKey): Promise<Chunk[]> {
    const p = prefix.join("/");
    return [...this.data]
      .filter(([k]) => p === "" || k === p || k.startsWith(`${p}/`))
      .map(([k, data]) => ({ key: k.split("/"), data }));
  }
  async removeRange(prefix: StorageKey) {
    for (const k of [...this.data.keys()]) if (k.startsWith(prefix.join("/"))) this.data.delete(k);
  }
  readonly listed: StorageKey[] = [];
  /** Go's LoadKeys: the keys under a prefix, no value. */
  async loadKeys(prefix: StorageKey): Promise<StorageKey[]> {
    this.listed.push(prefix);
    return (await this.loadRange(prefix)).map((c) => c.key);
  }
  /** The documents something is stored under. */
  docs(): Set<string> {
    return new Set(
      [...this.data.keys()].filter((k) => k.includes("/")).map((k) => k.split("/")[0] as string),
    );
  }
}

/** An idle scheduler run by hand: `run()` runs the idle moments asked for so far. */
function manualIdle(): { idle: Idle; asked: () => number; run: () => void } {
  let waiting: (() => void)[] = [];
  return {
    idle: (fn) => {
      waiting.push(fn);
      return () => {
        waiting = waiting.filter((w) => w !== fn);
      };
    },
    asked: () => waiting.length,
    run: () => {
      const now = waiting;
      waiting = [];
      for (const fn of now) fn();
    },
  };
}

/** Lets the idle moments asked run, a turn of microtasks at a time, until none is asked. */
async function idleUntilDone(clock: ReturnType<typeof manualIdle>): Promise<void> {
  for (let i = 0; i < 10; i++) {
    await new Promise((r) => setTimeout(r, 0));
    if (clock.asked() === 0) continue;
    clock.run();
  }
}

/** The repo's throttled save runs on a timer: one quiet round, then the timer's turn. */
async function saved(net: Parameters<typeof quiet>[0], all: Device[]): Promise<void> {
  await quiet(net, all);
  await new Promise((r) => setTimeout(r, 250));
}

it("OP1-T1 a file only viewed: opened on the text read once, no document made at open, nothing stored, after the idle prebuild too (ED-2)", async () => {
  const clock = manualIdle();
  const stores = new Map<string, CountingStorage>();
  const { net, all } = await project(["a"], {
    storage: (id) => {
      const s = new CountingStorage();
      stores.set(id, s);
      return s;
    },
    idle: clock.idle,
  });
  const [a] = all as [Device];
  const text = "# notes\nune ligne\n";
  a.disk.files.set("notes.md", text);
  const reads = vi.spyOn(a.disk, "readText");
  const g = genesis.fileGenesis(PROJECT, "notes.md", text);
  vi.mocked(genesis.fileGenesis).mockClear();
  const view = await a.docs.open("notes.md", text);
  // The text the workspace read is the one shown: FileDocs reads nothing more, builds nothing.
  expect(reads).not.toHaveBeenCalled();
  expect(view.readOnly).toBe(false);
  expect(view.pending?.text()).toBe(text);
  expect(view.handle).toBeUndefined();
  expect(builds("notes.md")).toBe(0);
  expect(a.repo.handles[g.documentId as DocumentId]).toBeUndefined();
  // Nothing is built before the view is painted, however idle the page.
  await idleUntilDone(clock);
  expect(builds("notes.md")).toBe(0);
  // Painted: the document is built in idle time, kept in memory, never stored.
  view.pending?.shown();
  await idleUntilDone(clock);
  expect(await view.pending?.ready()).toBeDefined();
  expect(builds("notes.md")).toBe(1);
  await saved(net, all);
  expect(stores.get("a")?.saves.get(g.documentId) ?? 0).toBe(0);
  expect(reads).not.toHaveBeenCalled();
});

it("OP1-T2 the genesis is built once across open, idle prebuild and first edit; the seeded document has heads [g.hash], an actor other than aF and the read text; the prebuild stops when the view leaves", async () => {
  const clock = manualIdle();
  const { net, all } = await project(["a", "b"], { idle: clock.idle });
  const [a, b] = all as [Device, Device];
  const text = "a,b\n1,2\n";
  a.disk.files.set("data.csv", text);
  a.disk.files.set("other.csv", "x\n");
  const g = genesis.fileGenesis(PROJECT, "data.csv", text);
  vi.mocked(genesis.fileGenesis).mockClear();
  const view = await a.docs.open("data.csv", text);
  view.pending?.shown();
  await idleUntilDone(clock);
  const handle = view.pending?.handle;
  expect(handle?.documentId).toBe(g.documentId);
  const doc = handle?.doc() as A.Doc<genesis.FileDoc>;
  expect(A.getHeads(doc)).toEqual([g.hash]);
  expect(A.getActorId(doc)).not.toBe(toHex(fileActor(PROJECT)));
  expect(doc.text).toBe(text);
  expect(builds("data.csv")).toBe(1);
  view.pending?.edit([{ at: 0, remove: 0, put: "z" }]);
  await until(net, all, () => b.disk.files.get("data.csv"), `z${text}`);
  expect(builds("data.csv")).toBe(1);
  // Another file opened before the idle moment: the first one's build never runs.
  const left = await a.docs.open("other.csv", "x\n");
  left.pending?.shown();
  const next = await a.docs.open("data.csv", `z${text}`);
  expect(next.handle).toBeDefined();
  await idleUntilDone(clock);
  expect(await left.pending?.ready()).toBeUndefined();
  expect(builds("other.csv")).toBe(0);
});

it("OP1-T3 a keystroke before the document is built is kept, shown at once, written once it is (K9b), and publishes in ED-3's order; its anchors follow", async () => {
  const clock = manualIdle();
  const { net, all } = await project(["a", "b"], { idle: clock.idle });
  const [a, b] = all as [Device, Device];
  const text = "a,b\n1,2\n";
  a.disk.files.set("data.csv", text);
  const view = await a.docs.open("data.csv", text);
  const pending = view.pending;
  if (!pending) throw new Error("not pending");
  // An anchor on « b » before anything is typed, then a keystroke before any idle moment.
  const anchor = pending.cursor(2);
  pending.edit([{ at: 0, remove: 0, put: "x" }]);
  expect(pending.text()).toBe(`x${text}`);
  expect(pending.resolve(anchor)).toBe(3);
  // The keystroke asked for the document: built without waiting for the page's idle time.
  await until(net, all, () => b.disk.files.get("data.csv"), `x${text}`);
  expect(a.disk.files.get("data.csv")).toBe(`x${text}`);
  expect(pending.handle?.doc()?.text).toBe(`x${text}`);
  expect(pending.resolve(anchor)).toBe(3);
  // ED-3: Go claims the path before the node is written in G.
  const ops = a.disk.log.map(([op]) => op);
  expect(ops.indexOf("claim")).toBeGreaterThanOrEqual(0);
  expect(ops.indexOf("claim")).toBeLessThan(ops.lastIndexOf("tree"));
  // After the build, an edit goes straight to the document.
  pending.edit([{ at: 1, remove: 0, put: "y" }]);
  await until(net, all, () => b.disk.files.get("data.csv"), `xy${text}`);
  expect(pending.resolve(anchor)).toBe(4);
});

it("OP1-T4 a genesis already published elsewhere is adopted at the first edit (ED-15): one document, both edits", async () => {
  const clock = manualIdle();
  const { net, all } = await project(["a", "b"], { idle: clock.idle });
  const [a, b] = all as [Device, Device];
  const text = "# notes\n";
  const g = genesis.fileGenesis(PROJECT, "notes.md", text);
  // Bob's own copy of the file, open on its text, nothing built yet.
  b.disk.files.set("notes.md", text);
  const bob = await b.docs.open("notes.md", text);
  expect(bob.pending).toBeDefined();
  // Alice publishes the same file (same path, same bytes) and types in it.
  a.disk.files.set("notes.md", text);
  const alice = await a.docs.open("notes.md", text);
  alice.pending?.edit([{ at: 0, remove: 0, put: "!" }]);
  await quiet(net, all);
  // Bob types: his edit lands in Alice's document, adopted in place.
  bob.pending?.edit([{ at: text.length, remove: 0, put: "?" }]);
  await until(net, all, () => a.disk.files.get("notes.md"), `!${text}?`);
  expect(bob.pending?.handle?.documentId).toBe(g.documentId);
  expect(b.disk.files.get("notes.md")).toBe(`!${text}?`);
  expect(b.docs.paths).toEqual(["notes.md"]);
});

it("OP1-T5 ED1's orphan copies (a file genesis alone, named by no node) are purged once; an edited copy is kept, and a second start lists nothing", async () => {
  // A session before OP1 stored a copy of a file only viewed, and one of a file edited but never
  // published (its claim refused, say).
  const storage = new CountingStorage();
  const viewed = genesis.fileGenesis(PROJECT, "viewed.md", "seen\n");
  const edited = genesis.fileGenesis(PROJECT, "edited.md", "typed\n");
  const before = new Repo({ peerId: "old" as PeerId, network: [], storage });
  before.import(A.save(viewed.doc), { docId: viewed.documentId });
  before
    .import<genesis.FileDoc>(A.save(edited.doc), { docId: edited.documentId })
    .change((d) => A.splice(d, ["text"], 0, 0, "!"));
  await before.flush();
  await before.shutdown();
  expect(storage.docs()).toEqual(new Set([viewed.documentId, edited.documentId]));
  // This start purges the copy of the file only viewed, keeps the edited one, and says so once.
  const { net, all } = await project(["a"], { storage: () => storage });
  const [a] = all as [Device];
  await until(net, all, () => storage.data.has(ORPHANS_PURGED.join("/")), true);
  const left = storage.docs();
  expect(left.has(viewed.documentId)).toBe(false);
  expect(left.has(edited.documentId)).toBe(true);
  expect(storage.listed).toEqual([[]]);
  // Read from the storage, never loaded into the repo.
  expect(a.repo.handles[viewed.documentId as DocumentId]).toBeUndefined();
  expect(a.repo.handles[edited.documentId as DocumentId]).toBeUndefined();
  // A second start lists nothing again.
  const again = a.remake();
  again.start(a.index);
  await again.ready;
  await quiet(net, all);
  again.stop();
  expect(storage.listed).toEqual([[]]);
  expect(storage.docs().has(edited.documentId)).toBe(true);
});

/** The text of `id` as stored (its chunks loaded), or undefined if nothing is stored. */
async function storedText(storage: CountingStorage, id: string): Promise<string | undefined> {
  let doc = A.init<genesis.FileDoc>();
  const chunks = await storage.loadRange([id]);
  for (const c of chunks) if (c.data) doc = A.loadIncremental(doc, c.data);
  return chunks.length > 0 ? doc.text : undefined;
}

it("OP1 review 1: a keystroke typed before the document is built and the page closes at once is stored, as before OP1", async () => {
  const clock = manualIdle();
  const storage = new CountingStorage();
  const { all } = await project(["a"], { storage: () => storage, idle: clock.idle });
  const [a] = all as [Device];
  const text = "a,b\n";
  const g = genesis.fileGenesis(PROJECT, "data.csv", text);
  const view = await a.docs.open("data.csv", text);
  view.pending?.edit([{ at: 0, remove: 0, put: "x" }]);
  // The page goes: FileDocs stops, then the page waits for what was typed, then flushes.
  a.docs.stop();
  await a.docs.written();
  await a.repo.flush();
  expect(await storedText(storage, g.documentId)).toBe(`x${text}`);
});

it("OP1 review 2: a keystroke typed before the document is built, then another file opened, is published on its file and kept there", async () => {
  const clock = manualIdle();
  const { net, all } = await project(["a", "b"], { idle: clock.idle });
  const [a, b] = all as [Device, Device];
  a.disk.files.set("one.csv", "a,b\n");
  a.disk.files.set("two.csv", "c,d\n");
  const one = await a.docs.open("one.csv", "a,b\n");
  one.pending?.edit([{ at: 0, remove: 0, put: "x" }]);
  const two = await a.docs.open("two.csv", "c,d\n");
  expect(two.pending).toBeDefined();
  await until(net, all, () => b.disk.files.get("one.csv"), "xa,b\n");
  expect(a.disk.files.get("one.csv")).toBe("xa,b\n");
  // Opened again: its published document, with the keystroke.
  const again = await a.docs.open("one.csv", "xa,b\n");
  expect(again.handle?.doc()?.text).toBe("xa,b\n");
});

it("OP1 review 3: a stored copy whose file is opened while the purge waits for idle time is kept (checked again before the removal)", async () => {
  const clock = manualIdle();
  const storage = new CountingStorage();
  const late = genesis.fileGenesis(PROJECT, "late.md", "late\n");
  const before = new Repo({ peerId: "old" as PeerId, network: [], storage });
  before.import(A.save(late.doc), { docId: late.documentId });
  await before.flush();
  await before.shutdown();
  const { net, all } = await project(["a"], { storage: () => storage, idle: clock.idle });
  const [a] = all as [Device];
  // The purge has listed the copy and waits for an idle moment; the file opens meanwhile.
  await quiet(net, all);
  expect(clock.asked()).toBeGreaterThan(0);
  const view = await a.docs.open("late.md", "late\n");
  expect(await view.pending?.ready()).toBeDefined();
  await idleUntilDone(clock);
  await until(net, all, () => storage.data.has(ORPHANS_PURGED.join("/")), true);
  expect(storage.docs().has(late.documentId)).toBe(true);
});

it("OP1 review 1b: the page going writes a keystroke typed before the document was built in the same call, before the flush starts", async () => {
  const clock = manualIdle();
  const storage = new CountingStorage();
  const { all } = await project(["a"], { storage: () => storage, idle: clock.idle });
  const [a] = all as [Device];
  const text = "a,b\n";
  const g = genesis.fileGenesis(PROJECT, "data.csv", text);
  const view = await a.docs.open("data.csv", text);
  view.pending?.edit([{ at: 0, remove: 0, put: "x" }]);
  // pagehide: no await between the keystroke's write and the flush (E2E1).
  a.docs.writeNow();
  expect(view.pending?.handle?.doc()?.text).toBe(`x${text}`);
  const flushed = a.repo.flush();
  a.docs.stop();
  await flushed;
  expect(await storedText(storage, g.documentId)).toBe(`x${text}`);
  // The build that ends later writes nothing twice.
  await a.docs.written();
  expect(view.pending?.handle?.doc()?.text).toBe(`x${text}`);
});

it("OP1 review 2b: the page going writes every pending file's keystrokes, even if one of them fails", async () => {
  const clock = manualIdle();
  const { all } = await project(["a"], { idle: clock.idle });
  const [a] = all as [Device];
  const one = await a.docs.open("one.csv", "a,b\n");
  one.pending?.edit([{ at: 0, remove: 0, put: "x" }]);
  const two = await a.docs.open("two.csv", "c,d\n");
  two.pending?.edit([{ at: 0, remove: 0, put: "y" }]);
  // Building the first file's genesis fails (the left one is written first).
  vi.mocked(genesis.fileGenesis).mockImplementationOnce(() => {
    throw new Error("out of memory");
  });
  expect(() => a.docs.writeNow()).not.toThrow();
  expect(two.pending?.handle?.doc()?.text).toBe("yc,d\n");
});
