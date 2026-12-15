import { next as A } from "@automerge/automerge";
import { blobContentString, blobNodeId, toHex } from "@inkwell/protocol";
import { afterEach, expect, it, vi } from "vitest";
import { writeContent, writeNodes } from "../store/fileIndex";
import type { TreeEntry } from "../store/tree";
import { type Device, PROJECT, project, shutdownLive, until } from "./ed1kit";

// FM1b-2d2, BN-5a (docs/protocol/spec.md §4.10.2): #tree() sends, in each blob entry, the hashes of this device's own
// losing values of the node's `content`, read from G; none on a text entry, none while the key holds one value.

afterEach(async () => {
  vi.restoreAllMocks();
  await shutdownLive();
});

const isBlob = (p: string) => /\.png$/.test(p);
const PATH = "img/a.png";
const hashOf = (n: number) => `${"0".repeat(63)}${n}`;
const content = (n: number) => blobContentString({ hash: hashOf(n), size: n });

/** The lost values of each entry of the last tree `a` sent, by path (hex), the entries with none left out. */
function lostSent(trees: TreeEntry[][]): Record<string, string[]> {
  const last = trees.at(-1) ?? [];
  return Object.fromEntries(
    last.filter((e) => e.lost).map((e) => [e.path, (e.lost ?? []).map(toHex)]),
  );
}

it("FM1b2d2-T3 BN-5a #tree() sends each blob entry's own lost values (none on a text, none without a conflict)", async () => {
  const { net, all } = await project(["a"], { isBlob });
  const [a] = all as [Device];
  const trees: TreeEntry[][] = [];
  const send = a.disk.sendTree.bind(a.disk);
  vi.spyOn(a.disk, "sendTree").mockImplementation((entries: TreeEntry[]) => {
    trees.push(entries);
    return send(entries);
  });
  const claim = { name: "A", peer: "a" };
  const nodeId = blobNodeId(PROJECT, hashOf(1), 1, PATH);
  writeNodes(a.index, PROJECT, [], [{ path: PATH, nodeId, content: content(1) }], claim);
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, hashOf(1));
  const before = a.index.doc() as A.Doc<unknown>;
  writeContent(a.index, nodeId, content(2), claim); // her replacement, from this device
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, hashOf(2));
  expect(lostSent(trees)).toEqual({}); // one value: no conflict
  // Another device replaced it concurrently, without seeing hers; three ops give its op the greater counter: it wins.
  a.index.update((doc) => {
    const fork = A.change(
      A.clone(before as A.Doc<typeof doc>, { actor: "ee".repeat(16) }),
      { message: '{"kind":"claim"}' },
      (d) => {
        const n = (d.nodes as unknown as Record<string, { content: A.ImmutableString }>)[
          nodeId
        ] as {
          content: A.ImmutableString;
        };
        for (const k of [7, 8, 3]) n.content = new A.ImmutableString(content(k));
      },
    );
    return A.merge(doc, fork);
  });
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, hashOf(3));
  expect(lostSent(trees)).toEqual({ [PATH]: [hashOf(2)] });
  const last = trees.at(-1) ?? [];
  expect(last.filter((e) => e.path !== PATH).every((e) => e.lost === undefined)).toBe(true);
  expect(last.some((e) => e.path === "main.typ")).toBe(true);
});
