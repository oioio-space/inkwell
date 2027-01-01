// @vitest-environment node
import { next as A } from "@automerge/automerge";
import { dirNodeId, toHex } from "@inkwell/protocol";
import { afterEach, expect, it, vi } from "vitest";
import { Dirs, materialize, movedFrom } from "../store/fileIndex";
import { RefusedError } from "../store/GoStorageAdapter";
import { fileGenesis, type IndexDoc } from "../store/genesis";
import {
  alone,
  at,
  blobBytes,
  type Device,
  openFile,
  PROJECT,
  project,
  quiet,
  shutdownLive,
  startAll,
  until,
} from "./ed1kit";
import { KEPT } from "./files.svelte";
import { MemoryStorage } from "./memoryStorage";
import { breathe } from "./ranks";

// FM1c-2a1: the rules of docs/protocol/spec.md §4.10.3 (FO-5, FO-9, FO-10) and FD-4 that the blind review of the code
// found unproven.

afterEach(() => {
  vi.restoreAllMocks();
  return shutdownLive();
});

const isBlob = (p: string) => p.endsWith(".png");

/** A lone device whose discovery runs, quiet. */
async function alice() {
  const p = await project(["a"], { discover: true, start: false, isBlob });
  startAll(p.all);
  await quiet(p.net, p.all);
  return { ...p, a: p.all[0] as Device };
}

const node = (type: "dir" | "blob", name: string, parent: string | null = null) => ({
  type: new A.ImmutableString(type),
  name: new A.ImmutableString(name),
  parent: parent === null ? null : new A.ImmutableString(parent),
  ...(type === "blob" ? { content: new A.ImmutableString(`blake3:${"ab".repeat(32)}:1`) } : {}),
});
const index = (nodes: Record<string, ReturnType<typeof node>>) =>
  ({ nodes }) as unknown as IndexDoc;
const FOLDER = "0d".repeat(16);
const OTHER = "0e".repeat(16);
const FILE = "0f".repeat(16);

/** The readings of G's nodes during one pass over `files` images Go has no room for. */
async function readings(files: number): Promise<number> {
  const { net, all, a } = await alice();
  a.disk.storeBlob = async () => ({ ok: false, reason: "quota" });
  for (let i = 0; i < files; i++) a.disk.blobs.set(`d${i}/f.png`, blobBytes(i));
  await a.docs.discover();
  await quiet(net, all);
  const nodes = a.index.doc().nodes;
  let count = 0;
  const { entries, keys } = Object;
  vi.spyOn(Object, "entries").mockImplementation((o: object) => {
    if (o === nodes) count++;
    return entries(o);
  });
  vi.spyOn(Object, "keys").mockImplementation((o: object) => {
    if (o === nodes) count++;
    return keys(o);
  });
  await a.docs.discover();
  vi.restoreAllMocks();
  return count;
}

it("FM1c2a1-X1 FO-5 FD-1 a pass reads G's nodes as often for twenty files as for two: nothing is read once for each file", async () => {
  const two = await readings(2);
  expect(two).toBeGreaterThan(0);
  expect(await readings(20)).toBe(two);
});

it("FM1c2a1-X2 FO-9 a file moved into a folder under the same name changed its path: it is not gone", () => {
  const before = index({ [FOLDER]: node("dir", "d"), [FILE]: node("blob", "a.png") });
  const after = index({ [FOLDER]: node("dir", "d"), [FILE]: node("blob", "a.png", FOLDER) });
  expect(movedFrom(before, undefined, FILE, "a.png")).toBe(false);
  expect(movedFrom(after, undefined, FILE, "a.png")).toBe(true);
  expect(movedFrom(after, undefined, OTHER, "a.png"), "a node G does not show").toBe(false);
  const twins = index({ [FILE]: node("blob", "a.png"), [OTHER]: node("blob", "a.png") });
  const suffixed = materialize(twins, undefined).find((p) => p.path !== p.plain);
  expect(suffixed, "one of two homonyms is shown under a suffix").toBeDefined();
  expect(
    movedFrom(twins, undefined, suffixed?.node.id ?? "", suffixed?.path ?? ""),
    "a homonym that did not move",
  ).toBe(false);
});

it("FM1c2a1-X3 FO-9 a file whose folder was renamed changed its path: it is not gone", () => {
  const g = index({ [FOLDER]: node("dir", "new"), [FILE]: node("blob", "a.png", FOLDER) });
  expect(movedFrom(g, undefined, FILE, "old/a.png")).toBe(true);
  expect(movedFrom(g, undefined, FILE, "new/a.png")).toBe(false);
});

it("FM1c2a1-X4 FO-10 the nodes are written on the G their ids were judged on: no task runs between the marks and the write", async () => {
  const { net, all, a } = await alice();
  let later = false;
  const mark = a.disk.markNodeWritten.bind(a.disk);
  a.disk.markNodeWritten = async (path, doc) => {
    await mark(path, doc);
    later = false;
    void breathe().then(() => {
      later = true;
    });
  };
  const seen: boolean[] = [];
  const change = a.index.change.bind(a.index);
  a.index.change = (...args: Parameters<typeof change>) => {
    seen.push(later);
    change(...args);
  };
  a.disk.files.set("notes.md", "x\n");
  a.disk.emitListed();
  await quiet(net, all);
  expect(seen[0]).toBe(false);
});

it("FM1c2a1-X5 FO-5 of two folders of one path, a file goes under the one of the smallest id", () => {
  const [small, large] = ["01".repeat(16), "fe".repeat(16)];
  for (const ids of [
    [small, large],
    [large, small],
  ]) {
    const g = index(Object.fromEntries(ids.map((id) => [id, node("dir", "d")])));
    expect(new Dirs(g, PROJECT).at("d")).toEqual({ id: small, isNew: false });
  }
  expect(new Dirs(index({}), PROJECT).at("d").id).toBe(toHex(dirNodeId(PROJECT, "d", 1)));
});

it("FM1c2a1-X6 FO-10 a marked claim whose id names another document ends « pris », never attested", async () => {
  const { net, all, a } = await alice();
  a.disk.afterMark = () => {
    throw new Error("the page went away");
  };
  a.disk.files.set("notes.md", "x\n");
  a.disk.emitListed();
  await quiet(net, all);
  a.disk.afterMark = undefined;
  expect([...a.disk.claims.values()].map((c) => c.written)).toEqual([true]);
  const other = fileGenesis(PROJECT, "zz.md", "evil\n");
  a.index.change((g) => {
    g.nodes[fileGenesis(PROJECT, "notes.md", "x\n").nodeId] = {
      type: new A.ImmutableString("text"),
      name: new A.ImmutableString("evil.md"),
      parent: null,
      url: new A.ImmutableString(other.url),
    };
  });
  a.docs.stop();
  a.docs = a.remake();
  a.docs.start(a.index);
  await quiet(net, all);
  const settles = a.disk.log.filter(([op]) => op.startsWith("settle")).map(([op]) => op);
  expect(settles[0]).toBe("settle:taken");
});

it("FM1c2a1-X7 BN-3 a claim Go answers « absent » again and again is asked twice in a pass, then waits for the next one", async () => {
  const { net, all, a } = await alice();
  a.disk.claimBlob = async () => ({ ok: false, reason: "absent" });
  a.disk.blobs.set("logo.png", blobBytes(1));
  a.disk.log.length = 0;
  await a.docs.discover();
  await quiet(net, all);
  expect(a.disk.log.filter(([op]) => op === "storeBlob")).toHaveLength(2);
});

// FD-4 (FM1b-4f3, K): keystrokes that go back to their file are a record of the outbox before Go is asked to write
// them, and no record is left once they are written.
it("FM1c2a1-L2 FD-4 keystrokes of a first edit Go refuses are in the outbox before they are written back", async () => {
  const storage = new MemoryStorage();
  const { net, all } = await project(["a", "b"], { discover: false, storage: alone(storage) });
  const [a] = all as [Device, Device];
  await quiet(net, all);
  a.disk.files.set("p.md", "base\n");
  a.disk.claimText = async () => {
    throw new RefusedError("retired");
  };
  const recorded: number[] = [];
  const write = a.disk.writeBack.bind(a.disk);
  a.disk.writeBack = async (...args: Parameters<typeof write>) => {
    recorded.push((await storage.loadRange([KEPT])).length);
    return write(...args);
  };
  const view = await openFile(a, "p.md");
  view.pending?.edit([{ at: 0, remove: 0, put: "typed " }]);
  await until(net, all, () => at(a, "p.md"), "typed base\n");
  await quiet(net, all);
  expect(recorded).toEqual([1]);
  expect(await storage.loadRange([KEPT])).toEqual([]);
});
