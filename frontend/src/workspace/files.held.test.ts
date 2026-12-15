import { next as A } from "@automerge/automerge";
import { blobClaimIdentity, blobContentString, blobNodeId, toHex } from "@inkwell/protocol";
import { afterEach, expect, it } from "vitest";
import { loadLocale, t } from "../i18n";
import { writeNodes } from "../store/fileIndex";
import { StoreError, UNSAFE_FOLDER } from "../store/GoStorageAdapter";
import { PROJECTION_RETRY_MS } from "../store/projection";
import {
  blobNodesOf,
  type Device,
  openFile,
  PROJECT,
  project,
  publish,
  quiet,
  shutdownLive,
  type,
  until,
} from "./ed1kit";
import type { FileBanner } from "./files.svelte";

// FM1b-2b (plan §8.3, §8.6; docs/protocol/spec.md BN-3, BN-5, BN-7, ED-14, §14.8): the webview's side of her file
// held at a blob node's path. The tree names each node's writer, so Go asks it first; Go's BlobState drives the
// « Votre fichier n'est pas la version du projet » banner and its two choices; a folder Go cannot write safely
// raises its own banner and is not retried; every Displaced notice is acknowledged under its number.

afterEach(shutdownLive);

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
/** Where the « moved » banner says her file is now. */
function movedTo(d: Device): string {
  const [m] = banners(d, "moved");
  if (m?.kind !== "moved") throw new Error("no moved banner");
  return m.aside;
}
const asked = (d: Device, op: string) => d.disk.log.filter(([o]) => o === op).map(([, p]) => p);

/**
 * Device `a` whose G holds the project's blob node at {@link PATH} (written under `a`'s claim, so `a` its writer)
 * and whose tree reached Go: the node's bytes are `theirs`. With `discover`, `a` runs its passes (the resumption of
 * its claims among them).
 */
async function withNode(discover = false) {
  const { net, all } = await project(["a"], { isBlob, discover });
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
  return { net, all, a, theirs, node };
}

/** {@link withNode}, then her own bytes `mine` at the path, and Go's notice that the arrival found them: held. */
async function held(mine = bytes(2), discover = false) {
  const s = await withNode(discover);
  s.a.disk.blobs.set(PATH, mine);
  s.a.docs.notify(PATH);
  await until(s.net, s.all, () => banners(s.a, "held"), [{ kind: "held", path: PATH }]);
  return { ...s, mine };
}

it("FM1b2b-T2 BN-7 the tree names the device that wrote a blob node's content; an actor no claim names gives none", async () => {
  const { net, all, a } = await withNode();
  expect(a.disk.blobAuthors.get(PATH)).toBe("a");
  // A replacement of `content` merged from an actor no claim names: the entry carries no writer, never the creator.
  const other = await nodeFor(PATH, bytes(5));
  a.index.update((doc) => {
    const fork = A.change(A.clone(doc, { actor: "cc".repeat(16) }), (d) => {
      const n = (d.nodes as unknown as Record<string, { content: A.ImmutableString }>)[
        blobNodesOf(a)[0]?.id as string
      ] as { content: A.ImmutableString };
      n.content = new A.ImmutableString(other.content);
    });
    return A.merge(doc, fork);
  });
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, other.hash);
  expect(a.disk.blobAuthors.has(PATH)).toBe(false);
});

it("FM1b2b-T3 ED-14 her bytes at a blob node's path raise the held banner, named in its text; the node's own bytes raise none", async () => {
  await loadLocale("fr");
  const { net, all, a, theirs } = await held();
  expect(t("files.held", { name: PATH })).toContain(PATH);
  // She puts the project's bytes there: BlobState says « visible », the banner ends.
  a.disk.blobs.set(PATH, theirs);
  a.docs.notify(PATH);
  await until(net, all, () => banners(a, "held"), []);
  expect(asked(a, "blobState")).toEqual([PATH, PATH]);
});

it("FM1b2b-T3 ED-14 Go's notice for a text path asks no BlobState and still merges the outside edit", async () => {
  const { net, all, a } = await withNode();
  await publish(net, all, a, "notes.md", "N\n");
  a.disk.edit("notes.md", "!N\nout\n");
  a.docs.notify("notes.md");
  await until(net, all, () => a.docs.handleAt("notes.md")?.doc()?.text, "!N\nout\n");
  expect(asked(a, "blobState")).toEqual([]);
  expect(a.docs.banners.filter((b: FileBanner) => b.kind === "held")).toEqual([]);
});

/**
 * Code review 3.1: a page reload. Go sends its pending notices as the store stream opens, before the new page placed
 * any blob node: to the followers while no FileDocs exists (`early`), or to a FileDocs not yet reconciled. The held
 * banner still comes once the tree is placed, once, and its choice works.
 */
for (const route of ["early", "unplaced"] as const)
  it(`FM1b2b-T3${route === "early" ? "b" : "c"} ED-14 after a reload, Go's notice that comes before the tree (${route}) raises the held banner once, with its choices`, async () => {
    const { net, all, a, mine } = await held();
    a.docs.stop();
    if (route === "early") a.followers.notify(PATH);
    const again = a.remake();
    a.docs = again;
    if (route === "unplaced") again.notify(PATH);
    again.start(a.index);
    await until(net, all, () => banners(a, "held"), [{ kind: "held", path: PATH }]);
    await quiet(net, all);
    expect(banners(a, "held")).toEqual([{ kind: "held", path: PATH }]);
    await again.takeTheirs(PATH);
    await until(net, all, () => banners(a, "moved"), [
      { kind: "moved", path: PATH, aside: expect.stringContaining("img/a") },
    ]);
    expect(a.disk.blobs.get(movedTo(a))).toEqual(mine);
  });

it("FM1b2b-T4 BN-5 « Prendre la leur »: Go moves her file aside, the moved banner says where; nothing is stored, G is unchanged", async () => {
  const { net, all, a, mine } = await held();
  const heads = A.getHeads(a.index.doc());
  await a.docs.takeTheirs(PATH);
  await until(net, all, () => banners(a, "moved"), [
    { kind: "moved", path: PATH, aside: expect.stringContaining("img/a") },
  ]);
  expect(a.disk.blobs.get(movedTo(a))).toEqual(mine);
  expect(banners(a, "held")).toEqual([]);
  expect(a.disk.puts).toEqual([]);
  expect(A.getHeads(a.index.doc())).toEqual(heads);
});

it("FM1b2b-T5 BN-3 « Garder le mien »: PutBlob as the node's replacement, the mark, one change setting content alone, Referenced, the settlement", async () => {
  const { net, all, a, node, mine } = await held();
  const before = blobNodesOf(a).length;
  const at = a.disk.log.length;
  await a.docs.keepMine(PATH);
  const want = await nodeFor(PATH, mine);
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, want.hash);
  expect(a.disk.puts).toEqual([[PATH, node.nodeId]]);
  // The same node, its content now her bytes: no node is created.
  expect(blobNodesOf(a)).toHaveLength(before);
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
  expect(a.disk.claims.size).toBe(0);
  expect(banners(a, "held")).toEqual([]);
});

/**
 * Code review round 2, finding 4: « Garder le mien » cut by a restart after PutBlob. The resumption writes her bytes
 * into the node's `content` only if her file still holds the bytes she kept (Go judges it again); otherwise the claim
 * is retired, `content` stays the node's, and the path stays held (no third version in the node).
 */
for (const changed of [false, true])
  it(`FM1b2b-T5${changed ? "c" : "b"} BN-3 « Garder le mien » cut by a restart, her file ${changed ? "changed since: the claim retires, the node keeps its content, the path stays held" : "unchanged: the replacement resumes"}`, async () => {
    const { net, all, a, node, mine } = await held(bytes(2), true);
    a.disk.afterPut = () => {
      throw new Error("the page went away");
    };
    await a.docs.keepMine(PATH).catch(() => undefined);
    a.disk.afterPut = undefined;
    const kept = await nodeFor(PATH, mine);
    expect([...a.disk.claims]).toEqual([
      [PATH, { doc: blobClaimIdentity(node.nodeId, kept.content), written: false, replace: true }],
    ]);
    const now = changed ? bytes(3) : mine;
    a.disk.blobs.set(PATH, now);
    a.docs.stop();
    const again = a.remake();
    a.docs = again;
    again.start(a.index);
    await until(net, all, () => a.disk.claims.size, 0);
    await quiet(net, all);
    const content = String(
      (a.index.doc().nodes[node.nodeId] as unknown as Record<string, unknown>).content,
    );
    expect(content).toBe(changed ? node.content : kept.content);
    const settled = a.disk.log.map(([op]) => op).filter((op) => op.startsWith("settle"));
    expect(settled).toEqual([changed ? "settle:retired" : "settle:attested"]);
    expect(a.disk.blobs.get(PATH)).toEqual(now);
    if (changed) {
      expect(asked(a, "mark")).toEqual([]);
      expect((await a.disk.blobState(PATH)).state).toBe("held");
    }
    again.stop();
  });

it("FM1b2b-T6 BN-5 « Prendre la leur » on a file that changed since shown: the banner stays and says so; once shown again, it moves", async () => {
  const { net, all, a } = await held();
  a.disk.blobs.set(PATH, bytes(3));
  await a.docs.takeTheirs(PATH);
  await until(net, all, () => banners(a, "held"), [
    { kind: "held", path: PATH, aside: { outcome: "changed", name: expect.any(String) } },
  ]);
  expect(banners(a, "moved")).toEqual([]);
  expect(a.disk.blobs.get(PATH)).toEqual(bytes(3));
  // The banner now shows the new bytes: the second choice moves them.
  await a.docs.takeTheirs(PATH);
  await until(net, all, () => banners(a, "held"), []);
  expect(a.disk.blobs.get(movedTo(a))).toEqual(bytes(3));
});

it("FM1b2b-T8 §14.8 a write the folder cannot make safely raises the unsafe banner, naming the file, and is not retried; the next edit writes again", async () => {
  await loadLocale("fr");
  const { net, all } = await project(["a"]);
  const [a] = all as [Device];
  await publish(net, all, a, "notes.md", "N\n");
  a.disk.writeFails.set("notes.md", new StoreError(UNSAFE_FOLDER));
  await openFile(a, "notes.md");
  type(a, "notes.md", "x");
  await until(net, all, () => banners(a, "unsafe"), [{ kind: "unsafe", path: "notes.md" }]);
  expect(t("files.unsafe", { name: "notes.md" })).toContain("notes.md");
  const failed = asked(a, "writeFailed").length;
  expect(failed).toBe(1);
  // No retry on the projection's timer: the folder will not take it any better.
  await new Promise((r) => setTimeout(r, PROJECTION_RETRY_MS + 500));
  await until(net, all, () => asked(a, "writeFailed").length, failed);
  // Her next edit writes again; once it is written, the banner ends.
  a.disk.writeFails.delete("notes.md");
  type(a, "notes.md", "y");
  await until(net, all, () => a.disk.files.get("notes.md"), "yx!N\n");
  await until(net, all, () => banners(a, "unsafe"), []);
}, 20_000);

it("FM1b2b-T9 §14.8 two kept names give two banners; each notice is acknowledged under its own number, once", async () => {
  const { net, all } = await project(["a"]);
  const [a] = all as [Device];
  const k1 = "img/a (ma version).png";
  const k2 = "img/a (ma version 2).png";
  a.disk.blobs.set(k1, bytes(1));
  a.disk.blobs.set(k2, bytes(2));
  const n1 = a.disk.emitDisplaced(PATH, k1);
  const n2 = a.disk.emitDisplaced(PATH, k2);
  expect(n2).not.toBe(n1);
  await until(net, all, () => banners(a, "moved").length, 2);
  // She deletes the first kept file: its banner ends, and its notice is acknowledged under its number.
  a.disk.blobs.delete(k1);
  a.disk.emitListed();
  await until(net, all, () => a.disk.acks, [[PATH, n1]]);
  expect(banners(a, "moved")).toEqual([{ kind: "moved", path: PATH, aside: k2 }]);
  a.disk.emitListed();
  await a.docs.refresh();
  await until(net, all, () => a.disk.acks, [[PATH, n1]]);
  // A new file kept at the first name: a new notice, a new banner.
  a.disk.blobs.set(k1, bytes(3));
  const n3 = a.disk.emitDisplaced(PATH, k1);
  expect(n3).not.toBe(n1);
  await until(net, all, () => banners(a, "moved").length, 2);
  expect(a.disk.acks).toEqual([[PATH, n1]]);
});

it("FM1b2b-T11 §14.8 a blob path the arrival could not write safely raises the unsafe banner, not the held one", async () => {
  const { net, all, a } = await withNode();
  a.disk.blobs.set(PATH, bytes(2));
  a.disk.unsafeBlobs.add(PATH);
  a.docs.notify(PATH);
  await until(net, all, () => banners(a, "unsafe"), [{ kind: "unsafe", path: PATH }]);
  expect(banners(a, "held")).toEqual([]);
});

/**
 * Code review round 2, finding 3: a blob node that leaves the tree ends the held or unsafe banner of its path, and the
 * page reads the path's state once more, so that Go, which then answers « none », ends its notice instead of sending
 * it again to every connection.
 */
for (const kind of ["held", "unsafe"] as const)
  it(`FM1b2b-T3${kind === "held" ? "d" : "e"} ED-14 a blob node that leaves the tree ends its ${kind} banner, and its state is read once more`, async () => {
    const { net, all, a, node } = await withNode();
    a.disk.blobs.set(PATH, bytes(2));
    if (kind === "unsafe") a.disk.unsafeBlobs.add(PATH);
    a.docs.notify(PATH);
    await until(net, all, () => banners(a, kind), [{ kind, path: PATH }]);
    const reads = asked(a, "blobState").length;
    a.index.change((d) => {
      delete d.nodes[node.nodeId];
    });
    await until(net, all, () => banners(a, kind), []);
    await quiet(net, all);
    expect(asked(a, "blobState")).toHaveLength(reads + 1);
    expect((await a.disk.blobState(PATH)).state).toBe("none");
    expect(
      a.docs.banners.filter((b: FileBanner) => b.kind === "held" || b.kind === "unsafe"),
    ).toEqual([]);
  });
