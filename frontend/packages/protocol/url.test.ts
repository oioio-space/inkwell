// SPDX-License-Identifier: MPL-2.0
// @vitest-environment node
// The document-URL grammar (spec §9.2.4 DU-1 to DU-4; block FM1b-4f4): the shared vectors through the reference
// (V1), the owner against automerge-repo 2.5.6's own parser plus DU's length and size rules (P1, P2), and the length
// tested before any decoding (B1).
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { isValidAutomergeUrl, parseAutomergeUrl } from "@automerge/automerge-repo";
import bs58check from "bs58check";
import fc from "fast-check";
import { beforeEach, expect, it, vi } from "vitest";
import { reference } from "./reference";
import type { Vector } from "./src/conformance";
import { MAX_NODE_URL_LENGTH, parseDocumentUrl, parseNodeUrl } from "./src/url";

/** Calls of the base58check decoder the owner runs (B1). */
const count = vi.hoisted(() => ({ decodes: 0 }));
vi.mock("bs58check", async (original) => {
  type Codec = {
    encode(b: Uint8Array): string;
    decode(s: string): Uint8Array;
    decodeUnsafe(s: string): Uint8Array | undefined;
  };
  const real = ((await original()) as { default: Codec }).default;
  const counted =
    <R>(f: (s: string) => R) =>
    (s: string): R => {
      count.decodes++;
      return f(s);
    };
  return {
    default: { ...real, decode: counted(real.decode), decodeUnsafe: counted(real.decodeUnsafe) },
  };
});

beforeEach(() => {
  count.decodes = 0;
});

const dir = fileURLToPath(new URL("../../../protocol/vectors/", import.meta.url));
const read = (file: string): Vector[] => JSON.parse(readFileSync(`${dir}/${file}`, "utf8")).vectors;
const vectors = [
  ...read("docurl.json").filter((v) => v.decoder === "document_url"),
  ...read("repo.json").filter((v) => v.decoder === "repo_message"),
];

// Required whatever INKWELL_PROTOCOL_STEP says: the reference is the one parser of DU-4.
for (const v of vectors) {
  it(`FM1b4f4-V1 ${v.id}`, () => {
    expect(() => reference(v)).not.toThrow();
  });
}

const ALPHABET = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz";
const OUTSIDE = "0OIl_ -é#/|:";
const SEEDS = [1, 2, 3, 4, 5, 6];

/** A payload of 0 to 48 bytes, often with leading zero bytes (each one a leading "1"). */
const payload = (min = 0, max = 48) =>
  fc
    .integer({ min, max })
    .chain((n) =>
      fc.tuple(fc.integer({ min: 0, max: n }), fc.uint8Array({ minLength: n, maxLength: n })),
    )
    .map(([zeros, b]) => b.fill(0, 0, zeros));

/** s, or s with one character flipped, inserted, deleted, or replaced by one outside the alphabet. */
const nearMiss = (s: string) =>
  fc.oneof(
    { arbitrary: fc.constant(s), weight: 4 },
    fc.tuple(fc.nat(), fc.constantFrom(...ALPHABET)).map(([i, c]) => {
      const at = i % Math.max(s.length, 1);
      return s.slice(0, at) + c + s.slice(at + 1);
    }),
    fc.tuple(fc.nat(), fc.constantFrom(...ALPHABET)).map(([i, c]) => {
      const at = i % (s.length + 1);
      return s.slice(0, at) + c + s.slice(at);
    }),
    fc.nat().map((i) => {
      const at = i % Math.max(s.length, 1);
      return s.slice(0, at) + s.slice(at + 1);
    }),
    fc.tuple(fc.nat(), fc.constantFrom(...OUTSIDE)).map(([i, c]) => {
      const at = i % Math.max(s.length, 1);
      return s.slice(0, at) + c + s.slice(at + 1);
    }),
  );

/** An encoded id: mostly 16 bytes, else any size from 0 to 48, then perhaps a near miss. */
const id = fc
  .oneof({ arbitrary: payload(16, 16), weight: 4 }, payload(0, 16), payload())
  .map((b) => bs58check.encode(b))
  .chain(nearMiss);
/** A head: mostly a 32-byte change hash, else 31, 33 or 0 bytes, empty, or long junk; perhaps a near miss. */
const head = fc
  .oneof(
    { arbitrary: fc.uint8Array({ minLength: 32, maxLength: 32 }), weight: 4 },
    fc.uint8Array({ minLength: 31, maxLength: 33 }),
  )
  .map((b) => bs58check.encode(b))
  .chain(nearMiss)
  .chain((h) => fc.oneof({ arbitrary: fc.constant(h), weight: 8 }, fc.constant("")));
const prefix = fc.oneof(
  { arbitrary: fc.constant("automerge:"), weight: 8 },
  fc.constantFrom("Automerge:", "automerge", "", "automerge::", "AUTOMERGE:", " automerge:"),
);
const suffix = fc.oneof(
  { arbitrary: fc.constant(""), weight: 6 },
  fc.array(head, { maxLength: 4 }).map((hs) => `#${hs.join("|")}`),
  fc.constantFrom("#", "/text", " ", "#a#b", "##"),
  fc.string({ maxLength: 8 }),
);
/** Padding that brings a url near a bound (38 or 160 characters). */
const padded = fc
  .tuple(prefix, id, fc.constantFrom(37, 38, 39, 159, 160, 161, 200))
  .map(([p, i, n]) => {
    const base = `${p}${i}#`;
    return base + "z".repeat(Math.max(0, n - base.length));
  });
const input = fc.oneof(
  fc.string({ maxLength: 60 }),
  fc.tuple(prefix, id, suffix).map(([p, i, s]) => p + i + s),
  padded,
);

const binary = (s: string) => parseAutomergeUrl(s as never).binaryDocumentId;
const sameBytes = (a: Uint8Array, b: Uint8Array) =>
  a.length === b.length && a.every((x, i) => x === b[i]);

for (const seed of SEEDS) {
  it(`FM1b4f4-P1 parseDocumentUrl is automerge-repo's parser with no heads, a 16-byte id and 31 to 38 characters — seed ${seed}`, () => {
    fc.assert(
      fc.property(input, (s) => {
        const oracle =
          s.length >= 31 &&
          s.length <= 38 &&
          !s.includes("#") &&
          isValidAutomergeUrl(s) &&
          binary(s).length === 16;
        const got = parseDocumentUrl(s);
        if ((got !== undefined) !== oracle) return false;
        if (!got) return true;
        const want = parseAutomergeUrl(s as never);
        return (
          got.documentId === want.documentId && sameBytes(got.binary, binary(s)) && got.url === s
        );
      }),
      { seed, numRuns: 2_000 },
    );
  }, 30_000);

  it(`FM1b4f4-P2 parseNodeUrl is automerge-repo's parser with a 16-byte id, 32-byte heads and at most 160 characters — seed ${seed}`, () => {
    fc.assert(
      fc.property(input, (s) => {
        let oracle = s.length <= MAX_NODE_URL_LENGTH && isValidAutomergeUrl(s);
        if (oracle) {
          const { hexHeads } = parseAutomergeUrl(s as never);
          oracle = binary(s).length === 16 && (hexHeads ?? []).every((h) => h.length === 64);
        }
        const got = parseNodeUrl(s);
        if ((got !== undefined) !== oracle) return false;
        if (!got) return true;
        const bare = s.split("#")[0] ?? "";
        return (
          got.documentId === parseAutomergeUrl(s as never).documentId &&
          got.url === bare &&
          sameBytes(got.binary, binary(s))
        );
      }),
      { seed, numRuns: 2_000 },
    );
  }, 30_000);
}

it("FM1b4f4-B1 a node url of 64 000 characters and a document url of 39 are refused before any decoding", () => {
  const url = `automerge:${bs58check.encode(new Uint8Array(16).fill(7))}`;
  const long = `${url}#${"z".repeat(64_000 - url.length - 1)}`;
  expect(long.length).toBe(64_000);
  const over = `${url}${"1".repeat(39 - url.length)}`;
  expect(over.length).toBe(39);
  count.decodes = 0;
  expect(parseNodeUrl(long)).toBeUndefined();
  expect(parseDocumentUrl(over)).toBeUndefined();
  expect(parseNodeUrl(`${url}#${"z".repeat(MAX_NODE_URL_LENGTH)}`)).toBeUndefined();
  expect(count.decodes).toBe(0);
  // The control: the same id is decoded once when its length is in bounds.
  expect(parseDocumentUrl(url)?.url).toBe(url);
  expect(count.decodes).toBe(1);
});
