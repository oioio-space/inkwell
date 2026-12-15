// @vitest-environment node
import { afterEach, expect, it } from "vitest";
import { FakeGoStore } from "./fakeStore";
import { GoStorageAdapter } from "./GoStorageAdapter";
import { Op } from "./protocol";

// FM1b-2b: the adapter's side of BlobState (BN-5, BN-10), of PutBlob's replacement (« Garder le mien »), and of
// the numbered Displaced notices (§14.8).

const adapters: GoStorageAdapter[] = [];
afterEach(() => {
  for (const a of adapters.splice(0)) a.close();
});

const until = async (cond: () => boolean) => {
  for (let i = 0; i < 500 && !cond(); i++) await new Promise((r) => setTimeout(r, 2));
  expect(cond()).toBe(true);
};

const connected = async () => {
  const go = new FakeGoStore();
  const a = new GoStorageAdapter(() => go.socket());
  adapters.push(a);
  await a.load(["doc", "snapshot", "h"]);
  return { go, a };
};

const sum = Uint8Array.from({ length: 32 }, (_, i) => i + 1);

it("FM1b2b-T7 BN-5 blobState decodes every state with its sum; putBlob with replace sends the flag and the node id", async () => {
  const { go, a } = await connected();
  const states = ["none", "absent", "visible", "held", "unsafe"] as const;
  for (const [i, state] of states.entries()) {
    go.blobStates.set("img/a.png", Uint8Array.from([i, ...sum]));
    expect(await a.blobState("img/a.png")).toEqual({ state, sum });
    expect(go.log.at(-1)).toEqual([Op.BlobState, "img/a.png"]);
  }
  go.blobStates.set("img/a.png", Uint8Array.from([5, ...sum]));
  await expect(a.blobState("img/a.png")).rejects.toThrow();
  go.blobStates.set("img/a.png", Uint8Array.of(3));
  await expect(a.blobState("img/a.png")).rejects.toThrow();

  const node = "a92384fa53e27cca52c05d71b2ad300c";
  await a.putBlob("img/a.png", node).catch(() => undefined);
  expect(go.log.at(-1)).toEqual([Op.PutBlob, "img/a.png"]);
  expect(Array.from(go.data.at(-1) as Uint8Array)).toEqual([1, ...new TextEncoder().encode(node)]);
  await a.putBlob("img/b.png").catch(() => undefined);
  expect(go.data.at(-1)).toEqual(new Uint8Array());
  await expect(a.putBlob("img/a.png", "NOT-A-NODE")).rejects.toThrow();
});

it("FM1b2b-T10 §14.8 the Displaced payload's number reaches the page, and ackDisplaced(path, n) sends it as 4 bytes big-endian", async () => {
  const { go, a } = await connected();
  const seen: [string, string, number][] = [];
  a.onDisplaced((path, kept, seq) => seen.push([path, kept, seq]));
  go.pushDisplaced("img/a.png", "img/a (ma version).png", 0x01020304);
  go.pushDisplaced("img/a.png", "img/a (ma version 2).png", 7);
  await until(() => seen.length === 2);
  expect(seen).toEqual([
    ["img/a.png", "img/a (ma version).png", 0x01020304],
    ["img/a.png", "img/a (ma version 2).png", 7],
  ]);
  await a.ackDisplaced("img/a.png", 0x01020304);
  expect(go.log.at(-1)).toEqual([Op.AckDisplaced, "img/a.png"]);
  expect(Array.from(go.data.at(-1) as Uint8Array)).toEqual([1, 2, 3, 4]);
  await a.ackDisplaced("img/a.png", 7);
  expect(Array.from(go.data.at(-1) as Uint8Array)).toEqual([0, 0, 0, 7]);
  // A notice numbered 0 is no notice: dropped.
  go.pushDisplaced("notes.md", "notes (ma version).md", 0);
  go.pushDisplaced("notes.md", "notes (ma version).md", 9);
  await until(() => seen.length === 3);
  expect(seen.at(-1)).toEqual(["notes.md", "notes (ma version).md", 9]);
});
