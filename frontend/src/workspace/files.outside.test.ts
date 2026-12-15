import { next as A } from "@automerge/automerge";
import { blobClaimIdentity, blobContentString, blobNodeId, toHex } from "@inkwell/protocol";
import { flushSync } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import { loadLocale } from "../i18n";
import { writeNodes } from "../store/fileIndex";
import BannerHost from "../ui/banners/BannerHost.svelte";
import FileBanners from "../ui/FileBanners.svelte";
import ReplacedToast from "../ui/ReplacedToast.svelte";
import { cleanup, click, render } from "../ui/testkit.svelte";
import { blobNodesOf, type Device, PROJECT, project, shutdownLive, until } from "./ed1kit";
import type { FileBanner } from "./files.svelte";
import { workspace } from "./workspace.svelte";

// The Wails runtime dials its host on import; the banners never need it.
vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

// FM1b-2d (plan docs/plans/2026-12-15-fm1b2d-outside-replace.md; docs/protocol/spec.md BN-11, ED-14 amended): the
// webview's side of a binary file replaced outside Inkwell. Go's BlobState says « edited » while the node's `content`
// is still the base of the path; a device that can write publishes the replacement (BN-3's sequence) with a toast and
// « Annuler »; a reader holds it, with one action; a real divergence asks, with buttons that say what they do.

afterEach(async () => {
  vi.restoreAllMocks();
  workspace.fileBanners = [];
  workspace.replaced = undefined;
  cleanup();
  await shutdownLive();
});

const isBlob = (p: string) => /\.png$/.test(p);
const PATH = "img/a.png";
const claim = { name: "A", peer: "a" };

/** The bytes of a test file: `n` bytes of a pattern that depends on `seed`. */
const bytes = (seed: number, n = 8) =>
  Uint8Array.from({ length: n }, (_, i) => (seed * 31 + i) % 251);

/** The fake Go's hash of `b` (SHA-256 stands for BLAKE3: only equality matters). */
async function hashOf(b: Uint8Array): Promise<string> {
  return toHex(new Uint8Array(await crypto.subtle.digest("SHA-256", new Uint8Array(b))));
}

/** The node id and `content` of `b` at `path`. */
async function nodeFor(path: string, b: Uint8Array) {
  const hash = await hashOf(b);
  const content = blobContentString({ hash, size: b.length });
  const nodeId = blobNodeId(PROJECT, hash, b.length, path);
  return { hash, nodeId, content, identity: blobClaimIdentity(nodeId, content) };
}

const banners = (d: Device, kind: FileBanner["kind"]) =>
  d.docs.banners.filter((b: FileBanner) => b.kind === kind);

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

/** `a`'s G gains another device's version of the node: `content` rewritten by an actor of its own, merged in. */
function otherVersion(a: Device, nodeId: string, content: string) {
  a.index.update((doc) => {
    const fork = A.change(A.clone(doc, { actor: "cc".repeat(16) }), (d) => {
      const n = (d.nodes as unknown as Record<string, { content: A.ImmutableString }>)[nodeId] as {
        content: A.ImmutableString;
      };
      n.content = new A.ImmutableString(content);
    });
    return A.merge(doc, fork);
  });
}

/**
 * Device `a` whose G holds the blob node at {@link PATH} (the project's bytes `theirs`) and whose tree reached Go,
 * with her file's base the node's content (as the arrival wrote it, BN-10).
 */
async function withNode(opts: { later?: (run: () => void, ms: number) => () => void } = {}) {
  const { net, all } = await project(["a"], { isBlob, ...opts });
  const [a] = all as [Device];
  const theirs = bytes(1);
  const node = await nodeFor(PATH, theirs);
  writeNodes(
    a.index,
    PROJECT,
    [],
    [{ path: PATH, nodeId: node.nodeId, content: node.content }],
    claim,
  );
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, node.hash);
  a.disk.bases.set(PATH, node.hash);
  return { net, all, a, theirs, node };
}

/** {@link withNode}, then her file replaced outside Inkwell (`mine`) and Go's notice of it. */
async function outsideEdit(
  opts: Parameters<typeof withNode>[0] = {},
  locked = false,
  mine = bytes(2),
) {
  const s = await withNode(opts);
  s.a.locked = locked;
  s.a.disk.blobs.set(PATH, mine);
  const at = s.a.disk.log.length;
  s.a.docs.notify(PATH);
  const want = await nodeFor(PATH, mine);
  return { ...s, mine, want, at };
}

/** A publication done: the node's `content` is her bytes' and the toast is offered. */
async function published(opts: Parameters<typeof withNode>[0] = {}) {
  const s = await outsideEdit(opts);
  await until(s.net, s.all, () => s.a.disk.blobTree.get(PATH)?.hash, s.want.hash);
  await until(s.net, s.all, () => s.a.disk.log.some(([o]) => o === "settle:attested"), true);
  return s;
}

it("FM1b2d-T1 BN-11 a writer's file replaced outside, node still at the base: PutBlob as the node's replacement, one change of content alone, Referenced, the settlement; no banner, a toast with « Annuler »", async () => {
  await loadLocale("fr");
  const { net, all, a, node, want, at } = await outsideEdit();
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, want.hash);
  await until(net, all, () => a.disk.log.some(([o]) => o === "settle:attested"), true);
  expect(a.disk.puts).toEqual([[PATH, node.nodeId]]);
  // The same node, its content now her bytes: no node is made, nothing else is written.
  expect(blobNodesOf(a)).toHaveLength(1);
  const n = a.index.doc().nodes[node.nodeId] as unknown as Record<string, unknown>;
  expect(n.content).toBeInstanceOf(A.ImmutableString);
  expect(String(n.content)).toBe(want.content);
  const last = A.decodeChange(A.getLastLocalChange(a.index.doc()) as Uint8Array);
  expect(last.ops.map((op) => [op.action, op.key])).toEqual([["set", "content"]]);
  // In order: PutBlob, the mark, Referenced, then the settlement.
  const order = ["putBlob", "mark", "referenced", "settle:attested"];
  const ops = a.disk.log.slice(at).filter(([op]) => order.includes(op));
  const first = order.map((o) => ops.findIndex(([op]) => op === o));
  expect(first.every((i) => i >= 0)).toBe(true);
  expect([...first].sort((x, y) => x - y)).toEqual(first);
  // No banner of any kind; the person is told by a toast, which offers « Annuler ».
  expect(a.docs.banners).toEqual([]);
  expect(a.docs.replaced).toEqual({ path: PATH });
  workspace.replaced = a.docs.replaced;
  const undo = vi.spyOn(workspace, "undoReplace").mockResolvedValue();
  const toast = render(ReplacedToast, {});
  expect(toast.textContent).toContain(`${PATH} mis à jour pour tout le monde`);
  const buttons = [...toast.querySelectorAll("button")];
  expect(buttons.map((b) => b.textContent?.trim())).toEqual(["Annuler"]);
  click(buttons[0] as Element);
  expect(undo).toHaveBeenCalledTimes(1);
});

it("FM1b2d-T2 BN-11 the comparison with the base is made again in the change of G: a version arriving after PutBlob is never overwritten, the file is held under the question", async () => {
  const { net, all, a, node } = await outsideEdit({}, false);
  // A version arrives between PutBlob and the change that writes `content`.
  const other = await nodeFor(PATH, bytes(5));
  let arrived: string[] = [];
  a.disk.afterPut = () => {
    otherVersion(a, node.nodeId, other.content);
    arrived = A.getHeads(a.index.doc());
  };
  await until(net, all, () => a.disk.log.some(([o]) => o === "settle:retired"), true);
  await until(net, all, () => banners(a, "held"), [{ kind: "held", path: PATH }]);
  // G holds the other version only: the change that would write hers wrote nothing, and there is no toast.
  expect(arrived).not.toEqual([]);
  expect(A.getHeads(a.index.doc())).toEqual(arrived);
  expect(
    String((a.index.doc().nodes[node.nodeId] as unknown as Record<string, unknown>).content),
  ).toBe(other.content);
  expect(a.disk.puts).toHaveLength(1);
  expect(a.docs.replaced).toBeUndefined();
  expect(a.disk.log.some(([o]) => o === "settle:attested")).toBe(false);
});

it("FM1b2d-T3 BN-11 a reader's file replaced outside is held, never published: no PutBlob, no change of G; « Reprendre la version du projet » sets it aside", async () => {
  const { net, all, a, mine } = await outsideEdit({}, true);
  const heads = A.getHeads(a.index.doc());
  await until(net, all, () => banners(a, "held"), [{ kind: "held", path: PATH, reader: true }]);
  expect(a.disk.puts).toEqual([]);
  expect(A.getHeads(a.index.doc())).toEqual(heads);
  expect(a.docs.replaced).toBeUndefined();
  // Her action: the take-theirs branch, SetAside on the bytes Go showed.
  await a.docs.takeTheirs(PATH);
  await until(net, all, () => banners(a, "moved").length, 1);
  expect(a.disk.log.filter(([o]) => o === "aside")).toEqual([["aside", PATH]]);
  const [moved] = banners(a, "moved");
  expect(moved?.kind === "moved" && a.disk.blobs.get(moved.aside)).toEqual(mine);
  expect(banners(a, "held")).toEqual([]);
  expect(a.disk.puts).toEqual([]);
});

it("FM1b2d-T3b BN-11 a reader's banner: the sentence, one action « Reprendre la version du projet », no « Garder le mien »; the action asks for her file to be set aside", async () => {
  await loadLocale("fr");
  const take = vi.spyOn(workspace, "takeTheirs").mockResolvedValue();
  const keep = vi.spyOn(workspace, "keepMine").mockResolvedValue();
  render(BannerHost, {});
  render(FileBanners, {});
  workspace.fileBanners = [{ kind: "held", path: "logo.png", reader: true }];
  flushSync();
  expect(document.body.textContent).toContain(
    "Vous ne pouvez que lire ce projet : votre modification de logo.png n'est pas partagée.",
  );
  expect(document.body.textContent).not.toContain("Garder le mien");
  expect(document.querySelectorAll("[data-two-versions]")).toHaveLength(0);
  const buttons = [...document.querySelectorAll("button")].filter((b) =>
    b.textContent?.includes("Reprendre"),
  );
  expect(buttons.map((b) => b.textContent?.trim())).toEqual(["Reprendre la version du projet"]);
  click(buttons[0] as Element);
  expect(take).toHaveBeenCalledWith("logo.png");
  expect(keep).not.toHaveBeenCalled();
});

it("FM1b2d-T4 ED-14 the question of a real divergence at a blob path: two buttons that say what they do, neither in the primary style", async () => {
  await loadLocale("fr");
  const keep = vi.spyOn(workspace, "keepMine").mockResolvedValue();
  const take = vi.spyOn(workspace, "takeTheirs").mockResolvedValue();
  render(BannerHost, {});
  render(FileBanners, {});
  workspace.fileBanners = [{ kind: "held", path: "logo.png" }];
  flushSync();
  const two = document.querySelectorAll("[data-two-versions]");
  expect(two).toHaveLength(1);
  const buttons = [...(two[0] as Element).querySelectorAll("button")];
  expect(buttons.map((b) => b.textContent?.trim())).toEqual([
    "Garder le mien (le partager avec tout le monde)",
    "Garder celui reçu (le mien est mis de côté)",
  ]);
  expect(buttons.some((b) => b.classList.contains("sug"))).toBe(false);
  click(buttons[0] as Element);
  expect(keep).toHaveBeenCalledWith("logo.png");
  // The first answer ends (its buttons wait for it) before the second can be given.
  await new Promise((resolve) => setTimeout(resolve, 0));
  flushSync();
  click(buttons[1] as Element);
  expect(take).toHaveBeenCalledWith("logo.png");
});

it("FM1b2d-T5 BN-11 « Annuler » within the toast: her file is set aside, then one change of G writes the base back on the same node; her bytes are never dropped", async () => {
  const { net, all, a, node, mine, want } = await published();
  const at = a.disk.log.length;
  await a.docs.undoReplace();
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, node.hash);
  // Her edited bytes are beside it, on her disk (UndoAside), and the path is free for the base.
  expect(a.disk.log.slice(at).filter(([o]) => o === "undoAside")).toEqual([["undoAside", PATH]]);
  const aside = [...a.disk.blobs].find(([p]) => p !== PATH && p.includes("ma version"));
  expect(aside?.[1]).toEqual(mine);
  expect(a.disk.blobs.has(PATH)).toBe(false);
  // The same node again at the base; nothing else was written.
  expect(blobNodesOf(a)).toHaveLength(1);
  expect(
    String((a.index.doc().nodes[node.nodeId] as unknown as Record<string, unknown>).content),
  ).toBe(node.content);
  const last = A.decodeChange(A.getLastLocalChange(a.index.doc()) as Uint8Array);
  expect(last.ops.map((op) => [op.action, op.key])).toEqual([["set", "content"]]);
  // Referenced keeps the base, in order: the set-aside first.
  expect(a.disk.referenced).toEqual([node.hash]);
  const order = a.disk.log.slice(at).map(([o]) => o);
  expect(order.indexOf("undoAside")).toBeLessThan(order.indexOf("referenced"));
  expect(want.hash).not.toBe(node.hash);
  expect(a.docs.replaced).toBeUndefined();
});

it("FM1b2d-T6 BN-11 another version arriving before « Annuler » withdraws the action: clicking where it was writes nothing and sets nothing aside", async () => {
  const { net, all, a, node, want } = await published();
  expect(a.docs.replaced).toEqual({ path: PATH });
  const other = await nodeFor(PATH, bytes(9));
  otherVersion(a, node.nodeId, other.content);
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, other.hash);
  expect(want.hash).not.toBe(other.hash);
  expect(a.docs.replaced).toBeUndefined();
  const heads = A.getHeads(a.index.doc());
  const at = a.disk.log.length;
  await a.docs.undoReplace();
  expect(A.getHeads(a.index.doc())).toEqual(heads);
  expect(a.disk.log.slice(at).filter(([o]) => o === "undoAside" || o === "aside")).toEqual([]);
});

it("FM1b2d-T7 BN-11 « Annuler » is offered for 10 s, then gone", async () => {
  const c = clock();
  const { a } = await published({ later: c.later });
  expect(a.docs.replaced).toEqual({ path: PATH });
  c.tick(9_900);
  expect(a.docs.replaced).toEqual({ path: PATH });
  c.tick(100);
  expect(a.docs.replaced).toBeUndefined();
  const at = a.disk.log.length;
  await a.docs.undoReplace();
  expect(a.disk.log.slice(at).filter(([o]) => o === "undoAside")).toEqual([]);
});

for (const [reason, set] of [
  ["tooBig", (a: Device) => (a.disk.blobLimit = 4)],
  ["quota", (a: Device) => (a.disk.quota = 0)],
] as const)
  it(`FM1b2d-T8 BN-6 PutBlob refuses her replacement (${reason}): nothing is published, no toast, the file's « not shared » banner says why`, async () => {
    const s = await withNode();
    set(s.a);
    s.a.disk.blobs.set(PATH, bytes(2));
    const heads = A.getHeads(s.a.index.doc());
    s.a.docs.notify(PATH);
    await until(s.net, s.all, () => s.a.docs.banners.map((b: FileBanner) => b.kind), ["notShared"]);
    expect(A.getHeads(s.a.index.doc())).toEqual(heads);
    expect(s.a.docs.replaced).toBeUndefined();
    const [b] = s.a.docs.banners;
    expect(b).toEqual({ kind: "notShared", path: "", files: [{ path: PATH, reason }] });
  });

it("FM1b2d-T10 BN-11 a held file is judged again at a new version: its content back to her base closes the banner and publishes her file", async () => {
  const s = await withNode();
  const { net, all, a, node } = s;
  // Her base is a version this node left (another came since): the question is true.
  const base = await nodeFor(PATH, bytes(7));
  a.disk.bases.set(PATH, base.hash);
  a.disk.blobs.set(PATH, bytes(2));
  a.docs.notify(PATH);
  await until(net, all, () => banners(a, "held"), [{ kind: "held", path: PATH }]);
  expect(a.disk.puts).toEqual([]);
  // A new version: the content is her base again. Nothing is left to choose.
  otherVersion(a, node.nodeId, base.content);
  const want = await nodeFor(PATH, bytes(2));
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, want.hash);
  expect(banners(a, "held")).toEqual([]);
  expect(a.disk.puts).toEqual([[PATH, node.nodeId]]);
  expect(a.docs.replaced).toEqual({ path: PATH });
});
