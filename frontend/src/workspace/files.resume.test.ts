import { next as A } from "@automerge/automerge";
import { blobContentString, blobNodeId, toHex } from "@inkwell/protocol";
import { afterEach, expect, it, vi } from "vitest";
import { writeNodes } from "../store/fileIndex";
import { type Device, PROJECT, project, quiet, shutdownLive, until } from "./ed1kit";
import type { FileBanner } from "./files.svelte";

// FM1b-2d2 review (docs/protocol/spec.md BN-11, LostRace): a publication of her file replaced outside Inkwell, cut by
// a restart after PutBlob, resumes the write of `content` only while the node is still at the base it replaced. A
// version that arrived meanwhile is never overwritten: the claim retires and her file stays held, asked.

afterEach(async () => {
  vi.restoreAllMocks();
  await shutdownLive();
});

const isBlob = (p: string) => /\.png$/.test(p);
const PATH = "img/a.png";
const claim = { name: "A", peer: "a" };
const bytes = (seed: number, n = 8) =>
  Uint8Array.from({ length: n }, (_, i) => (seed * 31 + i) % 251);
async function nodeFor(b: Uint8Array) {
  const hash = toHex(new Uint8Array(await crypto.subtle.digest("SHA-256", new Uint8Array(b))));
  return {
    hash,
    content: blobContentString({ hash, size: b.length }),
    nodeId: blobNodeId(PROJECT, hash, b.length, PATH),
  };
}
const contentOf = (a: Device, nodeId: string) =>
  String((a.index.doc().nodes[nodeId] as unknown as Record<string, unknown>).content);

it("FM1b2d2-T5 BN-11 a publication cut by a restart after PutBlob resumes only over its base: a newer version arrived meanwhile is not overwritten, her file is held", async () => {
  const { net, all } = await project(["a"], { isBlob, discover: true });
  const [a] = all as [Device];
  const theirs = await nodeFor(bytes(1));
  writeNodes(
    a.index,
    PROJECT,
    [],
    [{ path: PATH, nodeId: theirs.nodeId, content: theirs.content }],
    claim,
  );
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, theirs.hash);
  a.disk.bases.set(PATH, theirs.hash);
  // Her file replaced outside Inkwell is published; the page goes away right after PutBlob.
  a.disk.blobs.set(PATH, bytes(2));
  a.disk.afterPut = () => {
    throw new Error("the page went away");
  };
  a.docs.notify(PATH);
  await until(net, all, () => a.disk.claims.size, 1);
  a.disk.afterPut = undefined;
  expect([...a.disk.claims.values()][0]).toMatchObject({ replace: true, ifBase: theirs.hash });
  // Meanwhile another device's version arrives.
  const other = await nodeFor(bytes(5));
  a.index.update((doc) => {
    const fork = A.change(A.clone(doc, { actor: "cc".repeat(16) }), (d) => {
      const n = (d.nodes as unknown as Record<string, { content: A.ImmutableString }>)[
        theirs.nodeId
      ] as { content: A.ImmutableString };
      n.content = new A.ImmutableString(other.content);
    });
    return A.merge(doc, fork);
  });
  a.docs.stop();
  const again = a.remake();
  a.docs = again;
  again.start(a.index);
  await quiet(net, all);
  await until(net, all, () => a.disk.claims.size, 0);
  await quiet(net, all);
  expect(contentOf(a, theirs.nodeId)).toBe(other.content);
  expect(a.disk.log.filter(([op]) => op.startsWith("settle")).map(([op]) => op)).toEqual([
    "settle:retired",
  ]);
  expect(a.disk.blobs.get(PATH)).toEqual(bytes(2));
  expect((await a.disk.blobState(PATH)).state).toBe("held");
  await until(
    net,
    all,
    () => again.banners.filter((b: FileBanner) => b.kind === "held").map((b) => b.path),
    [PATH],
  );
  again.stop();
});

it("FM1b2d2-T6 BN-11 the publication tells Go the base it saw: a version that reaches Go before its claim leaves the claim on that base, and a restart does not write over the version", async () => {
  const { net, all } = await project(["a"], { isBlob, discover: true });
  const [a] = all as [Device];
  const theirs = await nodeFor(bytes(1));
  writeNodes(
    a.index,
    PROJECT,
    [],
    [{ path: PATH, nodeId: theirs.nodeId, content: theirs.content }],
    claim,
  );
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, theirs.hash);
  a.disk.bases.set(PATH, theirs.hash);
  a.disk.blobs.set(PATH, bytes(2));
  // Another device's version reaches Go's tree after the webview saw the node at its base, before Go claims: Go
  // judges her file held now, not edited; only the webview knows the claim is a publication over that base.
  const other = await nodeFor(bytes(5));
  a.disk.onPut = () => a.disk.blobTree.set(PATH, { hash: other.hash, size: 8 });
  a.disk.afterPut = () => {
    throw new Error("the page went away");
  };
  a.docs.notify(PATH);
  await until(net, all, () => a.disk.claims.size, 1);
  a.disk.onPut = undefined;
  a.disk.afterPut = undefined;
  expect(a.disk.putBases).toEqual([theirs.hash]);
  expect([...a.disk.claims.values()][0]).toMatchObject({ replace: true, ifBase: theirs.hash });
  a.index.update((doc) => {
    const fork = A.change(A.clone(doc, { actor: "cc".repeat(16) }), (d) => {
      const n = (d.nodes as unknown as Record<string, { content: A.ImmutableString }>)[
        theirs.nodeId
      ] as { content: A.ImmutableString };
      n.content = new A.ImmutableString(other.content);
    });
    return A.merge(doc, fork);
  });
  a.docs.stop();
  const again = a.remake();
  a.docs = again;
  again.start(a.index);
  await quiet(net, all);
  await until(net, all, () => a.disk.claims.size, 0);
  await quiet(net, all);
  expect(contentOf(a, theirs.nodeId)).toBe(other.content);
  expect(a.disk.blobs.get(PATH)).toEqual(bytes(2));
  again.stop();
});
