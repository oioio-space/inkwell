// @vitest-environment node
import { afterEach, expect, it } from "vitest";
import { FakeGoStore } from "./fakeStore";
import { GoStorageAdapter } from "./GoStorageAdapter";
import { encodeSetAside, Op, Status } from "./protocol";

// FM1b-2d (BN-11): the adapter's side of the « edited » BlobState (her file replaced outside Inkwell, with the base of
// the path) and of UndoAside (« Annuler » after the replacement was published).

const adapters: GoStorageAdapter[] = [];
afterEach(() => {
  for (const a of adapters.splice(0)) a.close();
});

const connected = async () => {
  const go = new FakeGoStore();
  const a = new GoStorageAdapter(() => go.socket());
  adapters.push(a);
  await a.load(["doc", "snapshot", "h"]);
  return { go, a };
};

const sum = Uint8Array.from({ length: 32 }, (_, i) => i + 1);
const base = Uint8Array.from({ length: 32 }, (_, i) => 200 - i);

it("FM1b2d-T9 BN-11 blobState decodes « edited » (state 5) with her sum and the base; any other state carries none; a wrong length is refused; UndoAside is op 28", async () => {
  const { go, a } = await connected();
  go.blobStates.set("img/a.png", Uint8Array.from([5, ...sum, ...base]));
  expect(await a.blobState("img/a.png")).toEqual({ state: "edited", sum, base });
  expect(go.log.at(-1)).toEqual([Op.BlobState, "img/a.png"]);
  go.blobStates.set("img/a.png", Uint8Array.from([3, ...sum]));
  expect(await a.blobState("img/a.png")).toEqual({ state: "held", sum });
  go.blobStates.set("img/a.png", Uint8Array.from([5, ...sum]));
  await expect(a.blobState("img/a.png")).rejects.toThrow();
  go.blobStates.set("img/a.png", Uint8Array.from([3, ...sum, ...base]));
  await expect(a.blobState("img/a.png")).rejects.toThrow();
  expect(Op.UndoAside).toBe(28);
});

it("FM1b2d-T9b BN-11 undoAside sends SetAside's data under UndoAside and returns Go's outcome and aside name; a refusal rejects", async () => {
  const { go, a } = await connected();
  const name = "img/a (ma version).png";
  go.undoAnswers.set("img/a.png", [
    Status.OK,
    Uint8Array.from([1, ...new TextEncoder().encode(name)]),
  ]);
  expect(await a.undoAside("img/a.png", "ma version", sum)).toEqual({ outcome: "moved", name });
  expect(go.log.at(-1)).toEqual([Op.UndoAside, "img/a.png"]);
  expect(go.data.at(-1)).toEqual(encodeSetAside("ma version", sum));
  await expect(a.undoAside("img/b.png", "ma version", sum)).rejects.toThrow();
});
