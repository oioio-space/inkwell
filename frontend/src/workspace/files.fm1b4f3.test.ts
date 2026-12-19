/**
 * FM1b-4f3 (plan docs/plans/2026-12-17-fm1b4f3-files-state.md): an admitted document never reaches #retire, whatever
 * the loader holds (A, S); kept keystrokes are in the outbox before any write-back, and leave it once written (K); a
 * refusal already known schedules no reconciliation (L).
 */
import type { AutomergeUrl } from "@automerge/automerge-repo";
import { afterEach, expect, it, vi } from "vitest";
import { rootRef } from "../net/testkit";
import { fileGenesis, type IndexDoc, indexGenesis, openGenesis } from "../store/genesis";
import {
  alone,
  at,
  crashed,
  type Device,
  nodesOf,
  PROJECT,
  project,
  publish,
  quiet,
  shutdownLive,
  startAll,
  type,
  until,
} from "./ed1kit";
import { HELD_MARK, KEPT, LEFTOVERS_SCANNED } from "./files.svelte";
import { MemoryStorage } from "./memoryStorage";

afterEach(shutdownLive);

/** Alice's next start on `storage`, in the same project (same root, same G), `p.md` holding `text`, Go's records those of `before`. */
async function restart(
  storage: MemoryStorage,
  root: AutomergeUrl,
  text: string,
  before: Device,
  scanned = false,
  held?: string,
) {
  // Unless `scanned`, an upgrade from a build before the once-per-device scan: its mark is not there yet.
  if (!scanned) await storage.remove(LEFTOVERS_SCANNED);
  const again = await project(["a"], { discover: false, start: false, storage: alone(storage) });
  const [a2] = again.all as [Device];
  if (held !== undefined) holdLoader(a2, held);
  const g = indexGenesis(PROJECT, root);
  a2.set.setRoot(rootRef(root));
  a2.set.setIndex(g.documentId);
  a2.set.refresh(undefined);
  a2.index = await openGenesis<IndexDoc>(a2.repo, g, storage);
  a2.disk.files.set("p.md", text);
  // Go keeps its records across the restart.
  for (const [k, v] of before.disk.records) a2.disk.records.set(k, v);
  startAll(again.all);
  await quiet(again.net, again.all);
  return { ...again, a2 };
}

it("FM1b4f3-D1 a published file another editor put back to its genesis text (ExternalSync merge) keeps its stored document at the next start's once-per-device scan", async () => {
  const storage = new MemoryStorage();
  const first = await project(["a", "b"], { discover: false, storage: alone(storage) });
  const [a] = first.all as [Device, Device];
  await quiet(first.net, first.all);
  const g = await publish(first.net, first.all, a, "p.md", "base\n", "typed ");
  a.disk.edit("p.md", "base\n");
  a.docs.notify("p.md");
  await until(first.net, first.all, () => a.docs.handleAt("p.md")?.doc()?.text, "base\n");
  await a.repo.flush();
  expect(storage.docs().has(g.documentId)).toBe(true);
  await shutdownLive();
  const { a2 } = await restart(storage, first.root, "base\n", a);
  expect(Object.keys(a2.index.doc()?.nodes ?? {}).length).toBe(2); // G names p.md
  expect(await storage.load(LEFTOVERS_SCANNED)).toBeDefined();
  expect(storage.docs().has(g.documentId)).toBe(true);
});

it("FM1b4f3-D2 a published file's keystrokes typed after an ExternalSync merge, the file put back to its genesis while closed: the next start keeps the document (no #retire, no record)", async () => {
  const storage = new MemoryStorage();
  const first = await project(["a", "b"], { discover: false, storage: alone(storage) });
  const [a] = first.all as [Device, Device];
  await quiet(first.net, first.all);
  const g = await publish(first.net, first.all, a, "p.md", "base\n", "typed ");
  // Another editor: « base\nmore\n », merged by ExternalSync (no OUTSIDE message).
  a.disk.edit("p.md", "base\nmore\n");
  a.docs.notify("p.md");
  await until(first.net, first.all, () => a.docs.handleAt("p.md")?.doc()?.text, "base\nmore\n");
  // Ctrl+S mode: Alice types X, not saved yet.
  a.manual = true;
  type(a, "p.md", "X");
  await quiet(first.net, first.all);
  expect(at(a, "p.md")).toBe("base\nmore\n");
  await a.repo.flush();
  await shutdownLive();
  // While Inkwell is closed the other editor removes « more »: the file holds the genesis text again.
  const { a2 } = await restart(storage, first.root, "base\n", a);
  // The once-per-device scan ran on the file, whose bytes are the published genesis: no record, the document stays.
  expect(await storage.load(LEFTOVERS_SCANNED)).toBeDefined();
  expect(await storage.loadRange([KEPT])).toEqual([]);
  expect(storage.docs().has(g.documentId)).toBe(true);
  expect(a2.docs.handleAt("p.md")?.doc()?.text).toBe("Xbase\nmore\n");
});

it("FM1b4f3-D3 a published, ExternalSync-merged document whose write-ahead mark outlived its publication is not retired by #recoverMarked at the next start", async () => {
  const storage = new MemoryStorage();
  const first = await project(["a", "b"], { discover: false, storage: alone(storage) });
  const [a] = first.all as [Device, Device];
  await quiet(first.net, first.all);
  const g = await publish(first.net, first.all, a, "p.md", "base\n", "typed ");
  a.disk.edit("p.md", "base\nmore\n");
  a.docs.notify("p.md");
  await until(first.net, first.all, () => a.docs.handleAt("p.md")?.doc()?.text, "base\nmore\n");
  await a.repo.flush();
  // Whatever publication left, the mark is there at the next start (as a crash right after the claim leaves it).
  await storage.save([HELD_MARK, g.documentId], new Uint8Array());
  await shutdownLive();
  const { a2 } = await restart(storage, first.root, "base\nmore\n", a, true);
  expect(await storage.loadRange([KEPT])).toEqual([]);
  expect(storage.docs().has(g.documentId)).toBe(true);
  expect(a2.docs.handleAt("p.md")?.doc()?.text).toBe("base\nmore\n");
});

/**
 * The loader of `d` never gets to the document `id` (its four slots busy) and Go's first listing of paths fails (a
 * transient stream error): `id` is admitted once G is read, with no handle in the repo.
 */
function holdLoader(d: Device, id: string) {
  const find = d.repo.find.bind(d.repo);
  d.repo.find = ((url: string, opts?: unknown) =>
    String(url).includes(id)
      ? new Promise(() => {})
      : find(url as never, opts as never)) as typeof d.repo.find;
  const list = d.disk.listPaths.bind(d.disk);
  let failed = false;
  d.disk.listPaths = async () => {
    if (failed) return list();
    failed = true;
    throw new Error("stream closed");
  };
}

it("FM1b4f3-D4 the once-per-device scan keeps the stored document of a published file that is admitted but not loaded yet (first listing failed, loader held)", async () => {
  const storage = new MemoryStorage();
  const first = await project(["a", "b"], { discover: false, storage: alone(storage) });
  const [a] = first.all as [Device, Device];
  await quiet(first.net, first.all);
  const g = await publish(first.net, first.all, a, "p.md", "base\n", "typed ");
  await a.repo.flush();
  await shutdownLive();
  const { a2 } = await restart(storage, first.root, "base\n", a, false, g.documentId);
  expect(a2.set.has(g.documentId)).toBe(true);
  expect(Object.hasOwn(a2.repo.handles, g.documentId)).toBe(false);
  expect(await storage.load(LEFTOVERS_SCANNED)).toBeDefined();
  expect(await storage.loadRange([KEPT])).toEqual([]);
  expect(storage.docs().has(g.documentId)).toBe(true);
});

it("FM1b4f3-D5 a marked copy of a document G admits, not loaded yet (loader held), is not retired: its mark goes, the document stays", async () => {
  const storage = new MemoryStorage();
  const first = await project(["a", "b"], { discover: false, storage: alone(storage) });
  const [a] = first.all as [Device, Device];
  await quiet(first.net, first.all);
  const g = await publish(first.net, first.all, a, "p.md", "base\n", "typed ");
  await a.repo.flush();
  await storage.save([HELD_MARK, g.documentId], new Uint8Array());
  await shutdownLive();
  const { a2 } = await restart(storage, first.root, "base\n", a, true, g.documentId);
  expect(a2.set.has(g.documentId)).toBe(true);
  expect(Object.hasOwn(a2.repo.handles, g.documentId)).toBe(false);
  expect(await storage.loadRange([KEPT])).toEqual([]);
  expect(await storage.loadRange([HELD_MARK])).toEqual([]);
  expect(storage.docs().has(g.documentId)).toBe(true);
});

const kept = async (storage: MemoryStorage) => (await storage.loadRange([KEPT])).length;

/**
 * Alice types « typed » in `p.md`, opted out by Go though the listing does not say so (FM1a-T6s), Bob having
 * published the same bytes: no document may take the keystrokes (#keepTyped). `writeBack` replaces Go's write.
 */
async function keepTyped(storage: MemoryStorage, writeBack?: Device["disk"]["writeBack"]) {
  const { net, all } = await project(["a", "b"], {
    discover: true,
    idle: () => () => {},
    storage: alone(storage),
  });
  const [a, b] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("p.md", "secret\n");
  a.disk.rules.push({ path: "p.md", folder: false });
  const list = a.disk.listFiles.bind(a.disk);
  a.disk.listFiles = async () => (await list()).map((f) => ({ ...f, optOut: false }));
  if (writeBack) a.disk.writeBack = writeBack;
  const view = await a.docs.open("p.md", "secret\n");
  b.disk.files.set("p.md", "secret\n");
  await b.docs.discover();
  await until(net, all, () => nodesOf(a), 1);
  view.pending?.edit([{ at: 0, remove: 0, put: "typed " }]);
  return { net, all, a, b };
}

/** A new start of Alice on `storage`, `p.md` holding `text` under the opt-out rule. */
async function startOptedOut(storage: MemoryStorage, text: string) {
  const again = await project(["a", "b"], {
    discover: true,
    start: false,
    storage: alone(storage),
  });
  const [a2] = again.all as [Device, Device];
  a2.disk.files.set("p.md", text);
  a2.disk.rules.push({ path: "p.md", folder: false });
  const writeBack = a2.disk.writeBack.bind(a2.disk);
  const writes: string[] = [];
  a2.disk.writeBack = (path, sum, typed) => {
    writes.push(typed);
    return writeBack(path, sum, typed);
  };
  startAll(again.all);
  return { ...again, a2, writes };
}

it("FM1b4f3-K1 a stop while an opted-out file's keystrokes are being written back keeps them: the next start writes them", async () => {
  const storage = new MemoryStorage();
  let writing = false;
  await keepTyped(storage, () => {
    writing = true;
    return new Promise(() => {}); // Go never answers before the stop
  });
  await vi.waitFor(() => expect(writing).toBe(true));
  await shutdownLive();
  const { net, all, a2 } = await startOptedOut(storage, "secret\n");
  await until(net, all, () => at(a2, "p.md"), "typed secret\n");
  await quiet(net, all);
  expect(await kept(storage)).toBe(0);
});

it("FM1b4f3-K2 an opted-out file's keystrokes written back at once leave no record in the outbox", async () => {
  const storage = new MemoryStorage();
  const { net, all, a } = await keepTyped(storage);
  await until(net, all, () => at(a, "p.md"), "typed secret\n");
  await quiet(net, all);
  expect(await kept(storage)).toBe(0);
});

it("FM1b4f3-K3 a record whose text the file already holds is removed without a replay: no keystroke is written twice", async () => {
  const storage = new MemoryStorage();
  // A crash right after Go wrote the record's text, before the record left the outbox.
  const g = fileGenesis(PROJECT, "p.md", "secret\n");
  const record = { path: "p.md", read: "secret\n", text: "typed secret\n" };
  await storage.save([KEPT, g.documentId, "00"], new TextEncoder().encode(JSON.stringify(record)));
  await storage.save(LEFTOVERS_SCANNED, new Uint8Array([1]));
  const { net, all, a2, writes } = await startOptedOut(storage, "typed secret\n");
  await quiet(net, all);
  await vi.waitFor(async () => expect(await kept(storage)).toBe(0));
  await quiet(net, all);
  expect(at(a2, "p.md")).toBe("typed secret\n");
  expect(writes).toEqual([]);
});

it("FM1b4f3-L1 a refusal Go sends again once known schedules no reconciliation: one reconciliation per new fact", async () => {
  const { net, all } = await project(["a", "b"], { discover: false });
  const [a] = all as [Device, Device];
  await quiet(net, all);
  await publish(net, all, a, "p.md", "base\n", "typed ");
  await quiet(net, all);
  // Go refuses p.md by its name, then sends that very refusal once more (a stale answer).
  const send = a.disk.sendTree.bind(a.disk);
  let repeats = 2;
  a.disk.sendTree = async (entries) => {
    const out = await send(entries);
    return repeats-- > 0 ? [...out, { path: "p.md", reason: "name" }] : out;
  };
  const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
  const trees = () => a.disk.log.filter(([op]) => op === "tree").length;
  const before = trees();
  await a.docs.refresh();
  await quiet(net, all);
  warn.mockRestore();
  expect(at(a, "p.md")).toBe("typed base\n");
  // The refresh's own tree, then the one reconciliation the new fact asked for; the repeat asks none.
  expect(trees() - before).toBe(2);
  expect(a.docs.inspect().bound).toEqual([[expect.any(String), ""]]);
});

it("FM1b4f3-D6 a marked copy G admits while #retire is under way (after its record is saved) is not removed, and its record leaves: no keystroke replayed twice", async () => {
  const storage = new MemoryStorage();
  const { g } = await crashed(storage, "s.md", "secret\n", "typed ");
  await storage.save([HELD_MARK, g.documentId], new Uint8Array());
  await storage.save(LEFTOVERS_SCANNED, new Uint8Array([1]));
  const { net, all } = await project(["a", "b"], {
    discover: true,
    start: false,
    storage: alone(storage),
  });
  const [a] = all as [Device, Device];
  a.disk.files.set("s.md", "secret\n");
  a.disk.rules.push({ path: "s.md", folder: false });
  // G admits the document the moment #retire has saved its record (a peer's node naming it, merged meanwhile).
  const has = a.set.has.bind(a.set);
  let admitted = false;
  a.set.has = (id: string) => (admitted && id === g.documentId) || has(id);
  const save = storage.save.bind(storage);
  storage.save = async (key, value) => {
    await save(key, value);
    if (key[0] === KEPT && key[1] === g.documentId) admitted = true;
  };
  startAll(all);
  await quiet(net, all);
  expect(admitted).toBe(true);
  expect(storage.docs().has(g.documentId)).toBe(true);
  expect(await kept(storage)).toBe(0);
  expect(await storage.loadRange([HELD_MARK])).toEqual([]);
  expect(at(a, "s.md")).toBe("secret\n");
});
