import { next as A } from "@automerge/automerge";
import { blobContentString, blobNodeId, toHex } from "@inkwell/protocol";
import { afterEach, expect, it, vi } from "vitest";
import { t } from "../i18n";
import { writeContent, writeNodes } from "../store/fileIndex";
import type { IndexDoc } from "../store/genesis";
import { type Device, mineInG, PROJECT, project, shutdownLive, until } from "./ed1kit";
import { MAX_VERSIONS, UrlHistory } from "./urlHistory";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));

// FM1b-5 (spec BN-12; plan docs/plans/2026-12-15-fm1b5-blob-versions.md §2): the versions of a blob node are every
// well-formed `content` value its history holds, newest first by op order (counter, then actor), the last 256, each
// written by the device of its op's actor; read by G's one history reader (UrlHistory), each change decoded once.

afterEach(async () => {
  await shutdownLive();
});

const NODE = "0123456789abcdef0123456789abcdef";
const actor = (c: string) => c.repeat(32);

/** The `content` value numbered `n` (its hash from n, its size n + 1). */
const value = (n: number) =>
  blobContentString({
    hash: toHex(Uint8Array.from({ length: 32 }, (_, i) => (n * 13 + i) % 256)),
    size: n + 1,
  });

type Raw = { nodes: Record<string, { type: string; content: A.ImmutableString }> };

/** G by `who`, whose node {@link NODE} is made holding `content`, at `time` (seconds). */
function made(content: string, who = actor("1"), time = 1_000): A.Doc<Raw> {
  return A.change(A.init<Raw>({ actor: who }), { time }, (d) => {
    d.nodes = {};
    d.nodes[NODE] = { type: "blob", content: new A.ImmutableString(content) };
  });
}

/** `doc` with the node's `content` replaced by `content`, at `time` (seconds). */
function replaced(doc: A.Doc<Raw>, content: string, time = 1_000): A.Doc<Raw> {
  return A.change(doc, { time }, (d) => {
    (d.nodes[NODE] as { content: A.ImmutableString }).content = new A.ImmutableString(content);
  });
}

/** `doc` replaced by another actor, concurrently with any other fork of `doc`. */
function fork(doc: A.Doc<Raw>, who: string, content: string): A.Doc<Raw> {
  return replaced(A.clone(doc, { actor: who }), content);
}

const read = (h: UrlHistory, doc: A.Doc<Raw>) => h.update(doc as unknown as A.Doc<IndexDoc>);
const contents = (h: UrlHistory) => h.versions(NODE).map((v) => v.content);

it("FM1b5-1 BN-12 versions are newest first by op order, never by the change's time: a later counter written with an older time comes first", () => {
  const first = made(value(1), actor("1"), 5_000);
  const second = replaced(first, value(2), 1_000);
  const h = new UrlHistory();
  read(h, second);
  expect(contents(h)).toEqual([value(2), value(1)]);
  const [newest, oldest] = h.versions(NODE);
  expect(newest?.counter).toBeGreaterThan(oldest?.counter ?? 0);
  // The time is shown only, as its author wrote it (ms).
  expect([newest?.time, oldest?.time]).toEqual([1_000_000, 5_000_000]);
});

it("FM1b5-1b BN-12 two values of equal counter are ordered by actor, the greater first, whatever order they were read in", () => {
  const base = made(value(1));
  const low = fork(base, actor("a"), value(2));
  const high = fork(base, actor("b"), value(3));
  const h = new UrlHistory();
  // The smaller actor's value is read first, the greater one later.
  read(h, A.merge(A.clone(base), low));
  read(h, A.merge(A.merge(A.clone(base), low), high));
  const v = h.versions(NODE);
  expect(v[0]?.counter).toBe(v[1]?.counter);
  expect(contents(h)).toEqual([value(3), value(2), value(1)]);
});

it("FM1b5-2 BN-12 300 replacements keep the 256 newest, newest first", () => {
  let doc = made(value(0));
  for (let n = 1; n <= 300; n++) doc = replaced(doc, value(n));
  const h = new UrlHistory();
  read(h, doc);
  expect(MAX_VERSIONS).toBe(256);
  expect(h.versions(NODE)).toHaveLength(256);
  expect(contents(h)[0]).toBe(value(300));
  expect(contents(h)[255]).toBe(value(45));
});

it("FM1b5-2b BN-12 a malformed content (not BN-4) is no version and takes no place in the bound", () => {
  let doc = made(value(0));
  for (let n = 1; n < 256; n++) doc = replaced(doc, value(n));
  const malformed = ["blake3:zz:1", `${value(7)}x`, "sha256:00:1"];
  for (const m of malformed) doc = replaced(doc, m);
  const h = new UrlHistory();
  read(h, doc);
  expect(h.versions(NODE)).toHaveLength(256);
  for (const m of malformed) expect(contents(h)).not.toContain(m);
  // The creation is still the oldest of the 256: no malformed value took its place.
  expect(contents(h)[255]).toBe(value(0));
  expect(contents(h)[0]).toBe(value(255));
});

it("FM1b5-3 BN-12 a value that lost a concurrent write is a version, beside the winner", () => {
  const base = made(value(1));
  const mine = fork(base, actor("a"), value(2));
  const theirs = fork(base, actor("b"), value(3));
  const g = A.merge(A.merge(A.clone(base), mine), theirs);
  const h = new UrlHistory();
  read(h, g);
  // Automerge keeps both, the greater op wins; the list holds the winner first, the loser beside it.
  expect(String(g.nodes[NODE]?.content)).toBe(value(3));
  expect(contents(h)).toEqual([value(3), value(2), value(1)]);
  const [winner, loser] = h.versions(NODE);
  expect(winner?.pred).toEqual(loser?.pred);
});

// The author of each version, read through FileDocs on two devices: a creates the node, b replaces it.

const isBlob = (p: string) => /\.png$/.test(p);
const PATH = "img/a.png";

async function twoDevices() {
  const { net, all } = await project(["a", "b"], { isBlob });
  const [a, b] = all as [Device, Device];
  const first = value(1);
  const hash = first.split(":")[1] as string;
  const nodeId = blobNodeId(PROJECT, hash, 2, PATH);
  writeNodes(a.index, PROJECT, [], [{ path: PATH, nodeId, content: first }], {
    name: "Alice",
    peer: "a",
  });
  mineInG(a);
  await until(net, all, () => b.docs.isBlobPath(PATH), true);
  return { net, all, a, b, nodeId };
}

it("FM1b5-4 BN-12 a version's author is the device of its op's actor, not the node's creator nor the change's message", async () => {
  const { net, all, a, b, nodeId } = await twoDevices();
  writeContent(b.index, nodeId, value(2), { name: "Bob", peer: "b" });
  await until(net, all, () => a.docs.blobVersions(PATH)?.length, 2);
  const list = a.docs.blobVersions(PATH) ?? [];
  expect(list.map((v) => [v.content, v.by.name, v.by.mine, v.current])).toEqual([
    [value(2), "Bob", false, true],
    [value(1), "Alice", true, false],
  ]);
  // Each version shows the winner it was listed under, the only value going back writes over (BN-13).
  expect(list.every((v) => v.over === value(2))).toBe(true);
  // A change of Bob's actor that carries no claim is still Bob's: the actor says who, not a change's message.
  b.index.change((d) => {
    (d.nodes[nodeId] as unknown as { content: A.ImmutableString }).content = new A.ImmutableString(
      value(3),
    );
  });
  await until(net, all, () => a.docs.blobVersions(PATH)?.length, 3);
  expect(A.decodeChange(A.getLastLocalChange(b.index.doc()) as Uint8Array).message).toBeNull();
  expect(a.docs.blobVersions(PATH)?.[0]?.by.peer).toBe("b");
});

it("FM1b5-4b BN-12 an actor no device claimed reads « quelqu'un »: no author", async () => {
  const { net, all, a, nodeId } = await twoDevices();
  a.index.update((doc) => {
    const other = A.change(A.clone(doc, { actor: actor("c") }), (d) => {
      (d.nodes[nodeId] as unknown as { content: A.ImmutableString }).content =
        new A.ImmutableString(value(4));
    });
    return A.merge(doc, other);
  });
  await until(net, all, () => a.docs.blobVersions(PATH)?.length, 2);
  const [newest, oldest] = a.docs.blobVersions(PATH) ?? [];
  expect(newest?.content).toBe(value(4));
  expect(newest?.by.known).toBe(false);
  expect(newest?.by.name).toBe(t("history.someone"));
  expect(newest?.by.mine).toBe(false);
  expect(oldest?.by.peer).toBe("a");
});
