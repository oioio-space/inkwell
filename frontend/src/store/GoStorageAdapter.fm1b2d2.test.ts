// @vitest-environment node
import { afterEach, expect, it } from "vitest";
import { FakeGoStore } from "./fakeStore";
import { GoStorageAdapter } from "./GoStorageAdapter";
import { Op } from "./protocol";

// FM1b-2d2 review (docs/protocol/spec.md BN-11, LostRace): the publication of her file replaced outside Inkwell tells
// Go the base the webview saw, which Go's claim keeps; « Garder le mien » sends none.

const adapters: GoStorageAdapter[] = [];
afterEach(() => {
  for (const a of adapters.splice(0)) a.close();
});

it("FM1b2d2-T6 BN-11 putBlob with a base sends flags 3, the node id, then the 32 bytes of the base; a bad base is refused", async () => {
  const go = new FakeGoStore();
  const a = new GoStorageAdapter(() => go.socket());
  adapters.push(a);
  await a.load(["doc", "snapshot", "h"]);
  const node = "a92384fa53e27cca52c05d71b2ad300c";
  const base = Uint8Array.from({ length: 32 }, (_, i) => 255 - i);
  const hex = Array.from(base, (x) => x.toString(16).padStart(2, "0")).join("");
  await a.putBlob("img/a.png", node, hex).catch(() => undefined);
  expect(go.log.at(-1)).toEqual([Op.PutBlob, "img/a.png"]);
  expect(Array.from(go.data.at(-1) as Uint8Array)).toEqual([
    3,
    ...new TextEncoder().encode(node),
    ...base,
  ]);
  await expect(a.putBlob("img/a.png", node, hex.toUpperCase())).rejects.toThrow();
  await expect(a.putBlob("img/a.png", node, hex.slice(2))).rejects.toThrow();
});
