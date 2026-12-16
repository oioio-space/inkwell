import { next as A } from "@automerge/automerge";
import { blobContentString, blobNodeId, toHex } from "@inkwell/protocol";
import { afterEach, expect, it, vi } from "vitest";
import { actionMessage } from "../history/types";
import { loadLocale } from "../i18n";
import { writeNodes } from "../store/fileIndex";
import ReplacedToast from "../ui/ReplacedToast.svelte";
import { cleanup, render } from "../ui/testkit.svelte";
import { type Device, PROJECT, project, shutdownLive, until } from "./ed1kit";
import type { FileBanner } from "./files.svelte";
import { workspace } from "./workspace.svelte";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

// FM1b-5 (spec BN-13, BN-11's « Annuler »; plan docs/plans/2026-12-15-fm1b5-blob-versions.md §2, §4): going back to a
// version of a binary file. In BN-3's order, bytes first: ReviveBlob, then one change of G that writes
// `blake3:<hash>:<stored size>` only while the whole winning value is still the one the list showed; never a write to
// the disk (BN-10 writes the copy); a toast with « Annuler » for 10 s, the same rule back.

afterEach(async () => {
  vi.restoreAllMocks();
  workspace.replaced = undefined;
  cleanup();
  await shutdownLive();
});

const isBlob = (p: string) => /\.png$/.test(p);
const PATH = "img/a.png";
const BOB = "bb".repeat(16);

/** The bytes of a test file: `n` bytes of a pattern that depends on `seed`. */
const bytes = (seed: number, n = 8) =>
  Uint8Array.from({ length: n }, (_, i) => (seed * 31 + i) % 251);

/** The fake Go's hash of `b` (SHA-256 stands for BLAKE3: only equality matters). */
async function hashOf(b: Uint8Array): Promise<string> {
  return toHex(new Uint8Array(await crypto.subtle.digest("SHA-256", new Uint8Array(b))));
}

/** The `content` of `b`, with its size, or with `size` in its place (a forged one). */
async function contentOf(b: Uint8Array, size = b.length) {
  const hash = await hashOf(b);
  return { hash, content: blobContentString({ hash, size }) };
}

/** Bob's device writes `content` on the node, under his claim, and `a` merges it. */
function bobWrites(a: Device, nodeId: string, content: string) {
  a.index.update((doc) => {
    const fork = A.change(
      A.clone(doc, { actor: BOB }),
      { message: actionMessage("claim", JSON.stringify({ name: "Bob", peer: "b" })) },
      (d) => {
        (d.nodes[nodeId] as unknown as { content: A.ImmutableString }).content =
          new A.ImmutableString(content);
      },
    );
    return A.merge(doc, fork);
  });
}

const winner = (a: Device, nodeId: string) =>
  String((a.index.doc().nodes[nodeId] as unknown as { content: unknown }).content);

/** A controlled clock for FileDocs' timers: `tick(ms)` runs what falls due. */
function clock() {
  let now = 0;
  const timers: { at: number; run: () => void; live: boolean }[] = [];
  return {
    later: (run: () => void, ms: number) => {
      const t = { at: now + ms, run, live: true };
      timers.push(t);
      return () => {
        t.live = false;
      };
    },
    tick(ms: number) {
      now += ms;
      for (const t of timers)
        if (t.live && t.at <= now) {
          t.live = false;
          t.run();
        }
    },
  };
}

/**
 * Device `a` whose G holds the blob node at {@link PATH}: made by `a` with `one`, then replaced by Bob with `two` (and
 * `between` first, when given); Go's store holds both, each fetched when a tree named it (BN-10). The list of versions
 * as « Historique » shows it.
 */
async function withVersions(
  opts: { later?: (run: () => void, ms: number) => () => void; between?: string } = {},
) {
  const { net, all } = await project(["a"], {
    isBlob,
    ...(opts.later ? { later: opts.later } : {}),
  });
  const [a] = all as [Device];
  const one = await contentOf(bytes(1));
  const two = await contentOf(bytes(2));
  const nodeId = blobNodeId(PROJECT, one.hash, 8, PATH);
  writeNodes(a.index, PROJECT, [], [{ path: PATH, nodeId, content: one.content }], {
    name: "A",
    peer: "a",
  });
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, one.hash);
  if (opts.between) bobWrites(a, nodeId, opts.between);
  bobWrites(a, nodeId, two.content);
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, two.hash);
  const list = a.docs.blobVersions(PATH) ?? [];
  const old = list.at(-1);
  if (!old) throw new Error("no versions");
  return { net, all, a, nodeId, one, two, list, old };
}

it("FM1b5-5 BN-13 RestoreOverOther: a newer version arrived after the list was shown: no change of G, the list refreshed, no toast", async () => {
  const { net, all, a, nodeId, old } = await withVersions();
  const three = await contentOf(bytes(3));
  bobWrites(a, nodeId, three.content);
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, three.hash);
  const heads = A.getHeads(a.index.doc());
  // BN-14 told her of Bob's replacement already; going back that writes nothing adds no toast of its own.
  const told = a.docs.toast;
  expect(await a.docs.restoreVersion(PATH, old)).toBe(false);
  expect(A.getHeads(a.index.doc())).toEqual(heads);
  expect(winner(a, nodeId)).toBe(three.content);
  const now = a.docs.blobVersions(PATH) ?? [];
  expect(now[0]?.content).toBe(three.content);
  expect(now.every((v) => v.over === three.content)).toBe(true);
  expect(a.docs.replaced).toBeUndefined();
  expect(a.docs.toast).toBe(told);
});

it("FM1b5-5b BN-13 the whole content value is compared: a winner with the shown hash but another size (a forged size rewritten) is another version, nothing is written", async () => {
  const { net, all, a, nodeId, two, old } = await withVersions();
  const forged = blobContentString({ hash: two.hash, size: 999 });
  bobWrites(a, nodeId, forged);
  await until(net, all, () => a.docs.blobVersions(PATH)?.[0]?.content, forged);
  const heads = A.getHeads(a.index.doc());
  expect(old.over).toBe(two.content);
  expect(await a.docs.restoreVersion(PATH, old)).toBe(false);
  expect(A.getHeads(a.index.doc())).toEqual(heads);
  expect(winner(a, nodeId)).toBe(forged);
});

it("FM1b5-6 BN-13 RestoreUnrevived: bytes first: ReviveBlob answers before the change of G, then G holds the version", async () => {
  const { a, nodeId, one, old } = await withVersions();
  const before = A.getHeads(a.index.doc());
  let atRevive: A.Heads | undefined;
  a.disk.onRevive = () => {
    atRevive = A.getHeads(a.index.doc());
  };
  const at = a.disk.log.length;
  expect(await a.docs.restoreVersion(PATH, old)).toBe(true);
  expect(atRevive).toEqual(before);
  expect(winner(a, nodeId)).toBe(one.content);
  const ops = a.disk.log.slice(at).map(([o]) => o);
  expect(ops.indexOf("reviveBlob")).toBeGreaterThanOrEqual(0);
  expect(ops.indexOf("reviveBlob")).toBeLessThan(ops.indexOf("referenced"));
  expect(a.disk.referenced).toContain(one.hash);
});

it("FM1b5-6b BN-13 a revive answering NotFound writes nothing, and the version reads « Pas sur cet appareil »", async () => {
  const { net, all, a, nodeId, two, one, old } = await withVersions();
  // G refers to Bob's version only: Go's collector, past its delay, takes the first one, which nothing refers to.
  await until(net, all, () => a.disk.referenced, [two.hash]);
  a.disk.collect();
  expect(await a.disk.blobsHeld([one.hash, two.hash])).toEqual([false, true]);
  const heads = A.getHeads(a.index.doc());
  expect(await a.docs.restoreVersion(PATH, old)).toBe(false);
  expect(A.getHeads(a.index.doc())).toEqual(heads);
  expect(winner(a, nodeId)).toBe(two.content);
  expect(a.disk.log.filter(([o]) => o === "reviveBlob")).toHaveLength(1);
  expect(a.docs.blobVersions(PATH)?.map((v) => v.gone)).toEqual([false, true]);
  expect(a.docs.replaced).toBeUndefined();
});

it("FM1b5-7 BN-13 RestoreHistoricSize: a version whose historical string carries a forged size is written back with the store's size", async () => {
  const one = await contentOf(bytes(1));
  const forged = blobContentString({ hash: one.hash, size: 999 });
  const { a, nodeId, list } = await withVersions({ between: forged });
  const version = list.find((v) => v.content === forged);
  expect(version?.size).toBe(999);
  expect(await a.docs.restoreVersion(PATH, version as NonNullable<typeof version>)).toBe(true);
  expect(winner(a, nodeId)).toBe(one.content);
  expect(winner(a, nodeId)).toBe(blobContentString({ hash: one.hash, size: 8 }));
});

it("FM1b5-9 BN-13 a held path (ED-14 banner): restoreVersion writes nothing and asks Go nothing; the question comes first", async () => {
  const { net, all, a, old } = await withVersions();
  // Her own file at the path, which no version of the node is: held under the question.
  a.disk.bases.set(PATH, (await contentOf(bytes(7))).hash);
  a.disk.blobs.set(PATH, bytes(9));
  a.docs.notify(PATH);
  const held = () => a.docs.banners.filter((b: FileBanner) => b.kind === "held");
  await until(net, all, held, [{ kind: "held", path: PATH }]);
  const heads = A.getHeads(a.index.doc());
  const at = a.disk.log.length;
  expect(await a.docs.restoreVersion(PATH, old)).toBe(false);
  expect(A.getHeads(a.index.doc())).toEqual(heads);
  expect(a.disk.log.slice(at).filter(([o]) => o === "reviveBlob")).toEqual([]);
  expect(held()).toEqual([{ kind: "held", path: PATH }]);
});

it("FM1b5-10 BN-13 after going back: the toast « logo.png : version précédente reprise » with « Annuler », present at 9.9 s, gone at 10 s", async () => {
  await loadLocale("fr");
  const c = clock();
  const { a, old } = await withVersions({ later: c.later });
  expect(await a.docs.restoreVersion(PATH, old)).toBe(true);
  expect(a.docs.replaced).toEqual({ path: PATH, restored: true });
  workspace.replaced = a.docs.replaced;
  const toast = render(ReplacedToast, {});
  expect(toast.textContent).toContain(`${PATH} : version précédente reprise`);
  expect([...toast.querySelectorAll("button")].map((b) => b.textContent?.trim())).toEqual([
    "Annuler",
  ]);
  c.tick(9_900);
  expect(a.docs.replaced).toEqual({ path: PATH, restored: true });
  c.tick(100);
  expect(a.docs.replaced).toBeUndefined();
});

it("FM1b5-10b BN-13 « Annuler » goes back to the replaced version by the same rule (revive, guard); once another version came, it writes nothing", async () => {
  const { net, all, a, nodeId, two, old } = await withVersions();
  expect(await a.docs.restoreVersion(PATH, old)).toBe(true);
  let at = a.disk.log.length;
  await a.docs.undoReplace();
  expect(winner(a, nodeId)).toBe(two.content);
  expect(a.disk.log.slice(at).filter(([o]) => o === "reviveBlob")).toEqual([
    ["reviveBlob", two.hash],
  ]);
  expect(a.docs.replaced).toBeUndefined();
  // Again, and while Go revives the replaced version, another version comes: « Annuler » writes nothing over it.
  const list = a.docs.blobVersions(PATH) ?? [];
  const back = list.find((v) => !v.current && v.content !== two.content);
  expect(await a.docs.restoreVersion(PATH, back as NonNullable<typeof back>)).toBe(true);
  const three = await contentOf(bytes(3));
  a.disk.onRevive = () => bobWrites(a, nodeId, three.content);
  at = a.disk.log.length;
  await a.docs.undoReplace();
  await until(net, all, () => winner(a, nodeId), three.content);
  expect(a.disk.log.slice(at).filter(([o]) => o === "reviveBlob")).toHaveLength(1);
  const mine = A.getAllChanges(a.index.doc())
    .map((ch) => A.decodeChange(ch))
    .filter((ch) => ch.actor !== BOB);
  expect(mine.at(-1)?.ops.map((op) => op.value)).not.toContain(two.content);
});

it("FM1b5-11 BN-13 RestoreWritesDisk: going back asks Go for no write (no projection, PutBlob, set-aside): the copy is BN-10's", async () => {
  const { a, old } = await withVersions();
  const writes = ["writeProjection", "writeProjectionAt", "putBlob", "setAside", "undoAside"]
    .filter((m) => typeof (a.disk as unknown as Record<string, unknown>)[m] === "function")
    .map((m) => vi.spyOn(a.disk as unknown as Record<string, () => unknown>, m));
  expect(writes.length).toBeGreaterThanOrEqual(4);
  expect(await a.docs.restoreVersion(PATH, old)).toBe(true);
  for (const w of writes) expect(w).not.toHaveBeenCalled();
});

/** Device `a` with her file at {@link PATH} replaced outside Inkwell and published (BN-11): « Annuler » is offered. */
async function published() {
  const { net, all } = await project(["a"], { isBlob });
  const [a] = all as [Device];
  const base = await contentOf(bytes(1));
  const nodeId = blobNodeId(PROJECT, base.hash, 8, PATH);
  writeNodes(a.index, PROJECT, [], [{ path: PATH, nodeId, content: base.content }], {
    name: "A",
    peer: "a",
  });
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, base.hash);
  a.disk.bases.set(PATH, base.hash);
  a.disk.blobs.set(PATH, bytes(2));
  a.docs.notify(PATH);
  const hers = await contentOf(bytes(2));
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, hers.hash);
  await until(net, all, () => a.docs.replaced, { path: PATH });
  return { net, all, a, nodeId, base, hers };
}

it("FM1b5-18 BN-11 BN-13 UndoUnheld: BN-11's « Annuler » revives the base first; a revive answering NotFound writes nothing, sets nothing aside, and the toast says the version is no longer on this device", async () => {
  await loadLocale("fr");
  const { net, all, a, nodeId, base, hers } = await published();
  // G refers to her version only (kept anyway, put an instant ago): the collector takes the base, fetched long ago.
  await until(net, all, () => a.disk.referenced, [hers.hash]);
  a.disk.collect();
  expect(await a.disk.blobsHeld([base.hash, hers.hash])).toEqual([false, true]);
  const heads = A.getHeads(a.index.doc());
  const at = a.disk.log.length;
  await a.docs.undoReplace();
  expect(A.getHeads(a.index.doc())).toEqual(heads);
  expect(winner(a, nodeId)).toBe(hers.content);
  const ops = a.disk.log.slice(at).map(([o]) => o);
  expect(ops).toContain("reviveBlob");
  expect(ops).not.toContain("undoAside");
  expect(a.docs.toast).toEqual({ kind: "gone", path: PATH });
  workspace.blobToast = a.docs.toast;
  const toast = render(ReplacedToast, {});
  expect(toast.textContent).toContain(`${PATH} : cette version n'est plus sur cet appareil`);
  workspace.blobToast = undefined;
});

it("FM1b5-19 BN-13 RestoreKeepsUndo: going back while BN-11's toast is up replaces it; its « Annuler » is the going back's, never a set-aside of Inkwell's copy", async () => {
  const { a, nodeId, base, hers } = await published();
  const list = a.docs.blobVersions(PATH) ?? [];
  const older = list.find((v) => v.content === base.content);
  expect(list[0]?.content).toBe(hers.content);
  expect(await a.docs.restoreVersion(PATH, older as NonNullable<typeof older>)).toBe(true);
  expect(winner(a, nodeId)).toBe(base.content);
  expect(a.docs.replaced).toEqual({ path: PATH, restored: true });
  const at = a.disk.log.length;
  await a.docs.undoReplace();
  expect(winner(a, nodeId)).toBe(hers.content);
  const ops = a.disk.log.slice(at).map(([o]) => o);
  expect(ops).not.toContain("undoAside");
  expect(ops).not.toContain("aside");
});
