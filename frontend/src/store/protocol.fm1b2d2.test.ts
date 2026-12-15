import { describe, expect, it } from "vitest";
import { decodePendingClaims, ProtocolError } from "./protocol";
import { decodeTree, encodeTree, MAX_LOST, NodeType, type TreeEntry } from "./tree";

// FM1b-2d2, BN-5a (docs/protocol/spec.md §4.10.2): a blob entry of the tree carries this device's own losing values
// of the node's `content` (their BLAKE3 hashes), after the reference and the writer, behind flags bit 2: a count u8,
// then the 32-byte hashes. An entry with none has no flag and no byte more.

const hash = (n: number) => new Uint8Array(32).fill(n);
const blob = (extra: Partial<TreeEntry> = {}): TreeEntry => ({
  path: "a.png",
  type: NodeType.blob,
  hash: hash(0xab),
  size: 3,
  main: false,
  ...extra,
});
/** The bytes of the one entry of `b`, after the 5-byte header. */
const entry = (b: Uint8Array) => b.subarray(5);

describe("FM1b-2d2 tree lost values", () => {
  it("FM1b2d2-T4 BN-5a the encoder writes flags bit 2, the count and the hashes after the reference and the writer", () => {
    const lost = [hash(1), hash(2)];
    const b = encodeTree([blob({ author: "12D3KooWAlice", lost })]);
    const e = entry(b);
    expect(e[1]).toBe((1 << 1) | (1 << 2));
    // type, flags, size u64, len u16, path, rlen, ref, alen, author, then the lost values.
    const at = 12 + "a.png".length + 1 + 32 + 1 + "12D3KooWAlice".length;
    expect(e[at]).toBe(2);
    expect([...e.subarray(at + 1)]).toEqual([...hash(1), ...hash(2)]);
    expect(decodeTree(b)).toEqual([blob({ author: "12D3KooWAlice", lost })]);
    const plain = encodeTree([blob({ lost: [hash(7)] })]);
    expect(entry(plain)[1]).toBe(1 << 2);
    expect([...entry(plain).subarray(12 + 5 + 1 + 32)]).toEqual([1, ...hash(7)]);
  });

  it("FM1b2d2-T4 BN-5a no flag and no byte without lost values; none on a text; at most MAX_LOST", () => {
    const none = encodeTree([blob()]);
    expect(entry(none)[1]).toBe(0);
    expect(none.length).toBe(5 + 12 + 5 + 1 + 32);
    expect(encodeTree([blob({ lost: [] })])).toEqual(none);
    expect(() =>
      encodeTree([
        {
          path: "a.typ",
          type: NodeType.text,
          url: "automerge:3Ab",
          size: 0,
          main: false,
          lost: [hash(1)],
        },
      ]),
    ).toThrow(ProtocolError);
    expect(() =>
      encodeTree([blob({ lost: Array.from({ length: MAX_LOST + 1 }, (_, i) => hash(i)) })]),
    ).toThrow(ProtocolError);
    expect(() => encodeTree([blob({ lost: [new Uint8Array(31)] })])).toThrow(ProtocolError);
  });
});

describe("FM1b-2d2 review: a pending publication carries its base", () => {
  it("FM1b2d2-T5 BN-11 decodePendingClaims reads flags bit 2 and the 32-byte base after the path; a base cut short is refused", () => {
    const doc = new TextEncoder().encode(`${"0".repeat(32)}|blake3:${"a".repeat(64)}:3`);
    const path = new TextEncoder().encode("a.png");
    const claim = Uint8Array.of(
      0,
      0,
      0,
      1,
      0b111,
      doc.length,
      ...doc,
      0,
      path.length,
      ...path,
      ...hash(9),
    );
    expect(decodePendingClaims(claim)).toEqual([
      {
        path: "a.png",
        doc: new TextDecoder().decode(doc),
        written: true,
        replace: true,
        ifBase: "09".repeat(32),
      },
    ]);
    expect(() => decodePendingClaims(claim.subarray(0, claim.length - 1))).toThrow(ProtocolError);
  });
});
