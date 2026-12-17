/**
 * FM1b-4b (plan docs/plans/2026-12-17-fm1b4b-kept-keystrokes.md): keystrokes no document may keep (FD-4, FD-6,
 * FD-11) wait in one outbox of records, are taken back by their own genesis whatever the file became, are never
 * dropped before they are written, and never sit under a document id.
 */
import { next as A } from "@automerge/automerge";
import { type DocumentId, type PeerId, Repo } from "@automerge/automerge-repo";
import { afterEach, expect, it } from "vitest";
import { ExternalEditError } from "../store/GoStorageAdapter";
import { type FileDoc, fileGenesis } from "../store/genesis";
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
import { HELD_MARK, KEPT, keptKey, LEFTOVERS_SCANNED } from "./files.svelte";
import { MemoryStorage, reloaded } from "./memoryStorage";

afterEach(shutdownLive);

const alone = (storage: MemoryStorage) => (id: string) => (id === "a" ? storage : undefined);
const at = (d: Device, path: string) => d.disk.files.get(path);
const marks = async (storage: MemoryStorage) => (await storage.loadRange([HELD_MARK])).length;
const kept = async (storage: MemoryStorage) => (await storage.loadRange([KEPT])).length;

/** Every write-back of `d` refused: her editor saves `saved` under each one (ED-7's hash check fails). */
function refuseAll(d: Device, saved: string) {
  d.disk.writeBack = async (path) => {
    d.disk.files.set(path, saved);
    throw new ExternalEditError();
  };
}

/** A copy of `path` a crash left in `storage`, `typed` typed at the start of `text`, marked (OP1r); its document. */
async function crashed(storage: MemoryStorage, path: string, text: string, typed: string) {
  const g = fileGenesis(PROJECT, path, text);
  const before = new Repo({ peerId: "old" as PeerId, network: [], storage });
  const h = before.import<FileDoc>(A.save(g.doc), { docId: g.documentId });
  h.change((d) => A.splice(d, ["text"], 0, 0, typed));
  const doc = h.doc() as A.Doc<FileDoc>;
  await before.flush();
  await before.shutdown();
  await storage.save([HELD_MARK, g.documentId], new Uint8Array());
  await storage.save(LEFTOVERS_SCANNED, new Uint8Array([1]));
  return { g, doc };
}

/**
 * Alice types « typed » in `p.md`, opted out by Go though her listing does not say so, and every write-back is
 * refused, her editor saving `saved` (FM1a-T6s): the keystrokes wait in the outbox.
 */
async function keepRefused(storage: MemoryStorage, saved = "secret\nher save\n") {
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
  refuseAll(a, saved);
  const view = await a.docs.open("p.md", "secret\n");
  b.disk.files.set("p.md", "secret\n");
  await b.docs.discover();
  await until(net, all, () => nodesOf(a), 1);
  view.pending?.edit([{ at: 0, remove: 0, put: "typed " }]);
  await quiet(net, all);
  expect(await kept(storage)).toBe(1);
  return { net, all, a, b };
}

/** A new start of Alice on `storage`, `path` holding `text` under an opt-out rule; `refuse` refuses every write. */
async function start(storage: MemoryStorage, text: string, refuse?: string, path = "p.md") {
  const again = await project(["a", "b"], {
    discover: true,
    start: false,
    storage: alone(storage),
  });
  const [a2] = again.all as [Device, Device];
  a2.disk.files.set(path, text);
  a2.disk.rules.push({ path, folder: false });
  if (refuse !== undefined) refuseAll(a2, refuse);
  for (const d of again.all) d.docs.start(d.index);
  return { ...again, a2 };
}

it("FM1b4b-1u FD-4 keystrokes kept after four refusals reach her file at the next start although the file changed again meanwhile: her saves and the keystrokes, no record, copy or mark left", async () => {
  const storage = new MemoryStorage();
  await keepRefused(storage);
  await shutdownLive();
  // Her editor saved once more before the next start.
  const { net, all, a2 } = await start(storage, "secret\nher save\nanother\n");
  await until(net, all, () => at(a2, "p.md"), "typed secret\nher save\nanother\n");
  await quiet(net, all);
  expect(await kept(storage)).toBe(0);
  expect(await marks(storage)).toBe(0);
  expect(storage.docs().has(fileGenesis(PROJECT, "p.md", "secret\nher save\n").documentId)).toBe(
    false,
  );
});

it("FM1b4b-2u FD-4 a take-back refused four times at start keeps the keystrokes in the outbox, and the following start writes them", async () => {
  const storage = new MemoryStorage();
  await keepRefused(storage);
  await shutdownLive();
  const second = await start(storage, "secret\nher save\n", "secret\nher save\nagain\n");
  await quiet(second.net, second.all);
  expect(at(second.a2, "p.md")).toBe("secret\nher save\nagain\n");
  expect(await kept(storage)).toBe(1);
  await shutdownLive();
  const { net, all, a2 } = await start(storage, "secret\nher save\nagain\n");
  await until(net, all, () => at(a2, "p.md"), "typed secret\nher save\nagain\n");
  await quiet(net, all);
  expect(await kept(storage)).toBe(0);
});

it("FM1b4b-3u FD-4 a marked copy a crash left goes back by its own genesis when her file changed since, though the file is neither owned nor opted out", async () => {
  const storage = new MemoryStorage();
  const { g } = await crashed(storage, "s.md", "secret\n", "typed ");
  const { net, all } = await project(["a", "b"], {
    discover: true,
    start: false,
    storage: alone(storage),
  });
  const [a] = all as [Device, Device];
  a.disk.files.set("s.md", "secret\nher save\n");
  for (const d of all) d.docs.start(d.index);
  await until(net, all, () => at(a, "s.md"), "typed secret\nher save\n");
  await quiet(net, all);
  // Her file is then discovered and published under its own new document: only the copy's mark is gone.
  expect(storage.data.has([HELD_MARK, g.documentId].join("/"))).toBe(false);
  expect(await kept(storage)).toBe(0);
  expect(storage.docs().has(g.documentId)).toBe(false);
});

it("FM1b4b-4u FD-6 « Ne pas synchroniser » while every write-back is refused keeps the keystrokes of the open copy, and the next start writes them", async () => {
  const storage = new MemoryStorage();
  const { net, all } = await project(["a", "b"], { discover: false, storage: alone(storage) });
  const [a] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("t.md", "base\n");
  const id = (await openFile(a, "t.md")).handle?.documentId as string;
  refuseAll(a, "base\nher save\n");
  // The rule is asked first, then she types: her first edit's publication waits behind it (OP1r-R3).
  const out = a.docs.optOut("t.md");
  type(a, "t.md", "typed ");
  expect((await out).ok).toBe(true);
  await quiet(net, all);
  expect(at(a, "t.md")).toBe("base\nher save\n");
  expect(await kept(storage)).toBe(1);
  await until(net, all, () => storage.docs().has(id), false);
  await shutdownLive();
  const next = await start(storage, "base\nher save\n", undefined, "t.md");
  await until(next.net, next.all, () => at(next.a2, "t.md"), "typed base\nher save\n");
  await quiet(next.net, next.all);
  expect(await kept(storage)).toBe(0);
});

it("FM1b4b-5u FD-11 keystrokes refused while the last bytes read are a peer's published genesis are kept under no document id: the peer's document never holds them", async () => {
  const storage = new MemoryStorage();
  // Her editor puts back the bytes Bob published under every write-back.
  const { a, b } = await keepRefused(storage, "secret\n");
  const id = fileGenesis(PROJECT, "p.md", "secret\n").documentId;
  expect(at(a, "p.md")).toBe("secret\n");
  await a.repo.flush();
  expect(await reloaded(storage, id as DocumentId)).toBe("secret\n");
  for (const d of [a, b])
    expect(
      (d.repo.handles[id as keyof typeof d.repo.handles] as { doc(): FileDoc } | undefined)?.doc()
        ?.text,
    ).toBe("secret\n");
});

it("FM1b4b-6u FD-4 a crash between the record and the drop of a copy leaves one record, never two: the copy names it", async () => {
  const storage = new MemoryStorage();
  const { g, doc } = await crashed(storage, "s.md", "secret\n", "typed ");
  // The record the abandon saved before the crash took its drop: the copy's very heads.
  const record = { path: "s.md", read: "secret\n", text: "typed secret\n" };
  await storage.save(
    await keptKey(g.documentId, doc),
    new TextEncoder().encode(JSON.stringify(record)),
  );
  const first = await start(storage, "secret\n", "secret\nher save\n", "s.md");
  await quiet(first.net, first.all);
  expect(at(first.a2, "s.md")).toBe("secret\nher save\n");
  expect(await kept(storage)).toBe(1);
  expect(storage.docs().has(g.documentId)).toBe(false);
  await shutdownLive();
  const { net, all, a2 } = await start(storage, "secret\nher save\n", undefined, "s.md");
  await until(net, all, () => at(a2, "s.md"), "typed secret\nher save\n");
  await quiet(net, all);
  expect(await kept(storage)).toBe(0);
});

it("FM1b4b-7u FD-4 a copy that took in her save during a claim, then a crash: the next start takes its keystrokes back from that save, which her file holds once", async () => {
  const storage = new MemoryStorage();
  const { net, all } = await project(["a", "b"], { discover: false, storage: alone(storage) });
  const [a] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("p.md", "secret\n");
  await openFile(a, "p.md");
  // Her editor saves during the first edit's claim; the image is the storage when the claim is asked again.
  const claim = a.disk.claimText.bind(a.disk);
  let image: MemoryStorage | undefined;
  a.disk.claimText = async (...args) => {
    if (!a.disk.files.get("p.md")?.includes("her save")) {
      a.disk.files.set("p.md", "secret\nher save\n");
      throw new ExternalEditError();
    }
    await a.repo.flush();
    image ??= new MemoryStorage();
    if (image.data.size === 0) for (const [k, v] of storage.data) image.data.set(k, v);
    return claim(...args);
  };
  type(a, "p.md", "typed ");
  await until(net, all, () => image !== undefined, true);
  await shutdownLive();
  const crash = image as MemoryStorage;
  await crash.save(LEFTOVERS_SCANNED, new Uint8Array([1]));
  const { net: n2, all: all2, a2 } = await start(crash, "secret\nher save\n");
  await until(n2, all2, () => at(a2, "p.md"), "typed secret\nher save\n");
  await quiet(n2, all2);
  expect(at(a2, "p.md")).toBe("typed secret\nher save\n");
  expect(await kept(crash)).toBe(0);
});
