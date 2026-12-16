import { blobNodeId } from "@inkwell/protocol";
import { afterEach, expect, it, vi } from "vitest";
import { writeNodes } from "../store/fileIndex";
import {
  blobBytes,
  blobContentOf,
  bobWrites,
  type Device,
  PROJECT,
  project,
  shutdownLive,
  until,
} from "./ed1kit";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

// FM1b-6b (plan docs/plans/2026-12-16-fm1b6b-versions-list-holds.md §2): Go's `Stored` notice (its store gained a
// blob) is counted by FileDocs in a reactive `stored`, and clears the hashes judged gone, so the list's flags are
// derived again from Go's answer.

afterEach(async () => {
  vi.restoreAllMocks();
  await shutdownLive();
});

const isBlob = (p: string) => /\.png$/.test(p);
const PATH = "img/a.png";
const BOB = "bb".repeat(16);

/** Device `a` whose node at PATH was made with `one`, then replaced by Bob with `two`; `one` is no longer in Go's store. */
async function withGoneVersion() {
  const { net, all } = await project(["a"], { isBlob });
  const [a] = all as [Device];
  const one = await blobContentOf(blobBytes(1));
  const two = await blobContentOf(blobBytes(2));
  const nodeId = blobNodeId(PROJECT, one.hash, 8, PATH);
  writeNodes(a.index, PROJECT, [], [{ path: PATH, nodeId, content: one.content }], {
    name: "A",
    peer: "a",
  });
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, one.hash);
  bobWrites(a, nodeId, two.content, BOB);
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, two.hash);
  await until(net, all, () => a.disk.referenced, [two.hash]);
  a.disk.collect();
  const old = (a.docs.blobVersions(PATH) ?? []).at(-1);
  if (!old) throw new Error("no versions");
  return { a, old };
}

it("FM1b6b-3b a Stored notice raises `stored`, and a version whose revive failed (gone) is no longer gone after it", async () => {
  const { a, old } = await withGoneVersion();
  expect(a.docs.stored).toBe(0);
  expect(await a.docs.restoreVersion(PATH, old)).toBe(false); // Go's store lacks it: revive says NotFound
  expect(a.docs.blobVersions(PATH)?.map((v) => v.gone)).toEqual([false, true]);
  a.disk.pushStored();
  expect(a.docs.stored).toBe(1);
  expect(a.docs.blobVersions(PATH)?.map((v) => v.gone)).toEqual([false, false]);
  a.disk.pushStored();
  expect(a.docs.stored).toBe(2);
});
