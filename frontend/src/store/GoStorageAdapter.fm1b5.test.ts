// @vitest-environment node
import { toHex } from "@inkwell/protocol";
import { afterEach, expect, it } from "vitest";
import { FakeGoStore } from "./fakeStore";
import { GoStorageAdapter } from "./GoStorageAdapter";
import { decodeBlobsHeld, encodeBlobsHeld, Op, ProtocolError } from "./protocol";

// FM1b-5 (BN-12, BN-13): the adapter's side of ReviveBlob (going back to a version: bytes first, the size from the
// store) and BlobsHeld (the list of versions asks once which of them this device's store holds).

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

/** The hash (hex) numbered `n`. */
const hash = (n: number) => toHex(Uint8Array.from({ length: 32 }, (_, i) => (n * 7 + i) % 256));

it("FM1b5-15 BN-13 blobsHeld sends one keyless request for up to 256 hashes and decodes the bitmap least significant bit first", async () => {
  const { go, a } = await connected();
  const hashes = Array.from({ length: 256 }, (_, i) => hash(i));
  const held = hashes.map((_, i) => i % 3 === 0 || i === 9);
  for (const [i, h] of hashes.entries()) if (held[i]) go.heldBlobs.add(h);
  const at = go.log.length;
  expect(await a.blobsHeld(hashes)).toEqual(held);
  expect(go.log.slice(at)).toEqual([[Op.BlobsHeld, ""]]);
  expect(go.data.at(-1)).toEqual(encodeBlobsHeld(hashes));
  // Bit i is byte i >> 3, mask 1 << (i & 7): 0x4d 0x02 holds 0, 2, 3, 6 and 9.
  expect(decodeBlobsHeld(Uint8Array.of(0x4d, 0x02), 10)).toEqual([
    true,
    false,
    true,
    true,
    false,
    false,
    true,
    false,
    false,
    true,
  ]);
  expect(decodeBlobsHeld(Uint8Array.of(0x01), 1)).toEqual([true]);
  expect(decodeBlobsHeld(Uint8Array.of(0x80), 8)).toEqual([...Array(7).fill(false), true]);
  // The bitmap is exactly ceil(count / 8) bytes; a request is 1 to 256 hashes.
  expect(() => decodeBlobsHeld(Uint8Array.of(0, 0), 8)).toThrow(ProtocolError);
  expect(() => encodeBlobsHeld([])).toThrow(ProtocolError);
  expect(() => encodeBlobsHeld([...hashes, hash(999)])).toThrow(ProtocolError);
  expect(Op.BlobsHeld).toBe(30);
});

it("FM1b5-15b BN-13 reviveBlob sends the 32-byte hash under op 29 and decodes the 8-byte stored size; NotFound is undefined", async () => {
  const { go, a } = await connected();
  const h = hash(1);
  go.revived.set(h, 4_328_719_365);
  expect(await a.reviveBlob(h)).toBe(4_328_719_365);
  expect(go.log.at(-1)).toEqual([Op.ReviveBlob, ""]);
  expect(toHex(go.data.at(-1) as Uint8Array)).toBe(h);
  expect(await a.reviveBlob(hash(2))).toBeUndefined();
  await expect(a.reviveBlob("not a hash")).rejects.toThrow(ProtocolError);
  expect(Op.ReviveBlob).toBe(29);
});
