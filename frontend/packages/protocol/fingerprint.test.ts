// SPDX-License-Identifier: MPL-2.0
// @vitest-environment node
// Independent TypeScript runner of spec §8.9.6 « Mise en mots » and §8.9.8: every case of protocol/vectors/fingerprint.json
// recomputed with @noble/hashes (SHA-256, Argon2id) from the spec text, never from the Go code or its output. The
// webview never computes the four words (Go does); this is conformance only (plan PQ1d2c4a, ADR 0008).
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { argon2id } from "@noble/hashes/argon2.js";
import { sha256 } from "@noble/hashes/sha2.js";
import { bytesToHex, concatBytes, hexToBytes, utf8ToBytes } from "@noble/hashes/utils.js";
import { describe, expect, test } from "vitest";
import type { Vector } from "./src/conformance";

const file = fileURLToPath(new URL("../../../protocol/vectors/fingerprint.json", import.meta.url));
const listFile = fileURLToPath(
  new URL("../../../protocol/fingerprint/wordlist/en.txt", import.meta.url),
);
const cases: Vector[] = JSON.parse(readFileSync(file, "utf8")).vectors;

// The BIP-39 English list (bitcoin/bips bip-0039/english.txt), as the spec pins it.
const BIP39_EN_SHA256 = "2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda";
const DOMAIN = "inkwell/fingerprint/v2";
const SALT = "inkwell-fp-v2";
const ID_BYTES = 32;
const KEY_BYTES = 1952;

const listBytes = readFileSync(listFile);
const words = listBytes
  .toString("utf8")
  .split("\n")
  .filter((w) => w !== "");

// §8.9.6: top 44 bits of the 8-byte tag, big-endian; word k (0..3) is bits 11(3-k)..11(3-k)+10.
function indices(tag: Uint8Array): number[] {
  let v = 0n;
  for (const b of tag) v = (v << 8n) | BigInt(b);
  v >>= 20n; // 64 - 44
  return [0, 1, 2, 3].map((k) => Number((v >> BigInt(11 * (3 - k))) & 0x7ffn));
}

// §8.9.6: d = SHA-256(domain || id || key); t = Argon2id(d, salt, t=1, m=65536 KiB, p=1, v0x13, 8 bytes).
function derive(id: Uint8Array, key: Uint8Array) {
  const digest = sha256(concatBytes(utf8ToBytes(DOMAIN), id, key));
  const tag = argon2id(digest, utf8ToBytes(SALT), {
    t: 1,
    m: 65536,
    p: 1,
    version: 0x13,
    dkLen: 8,
  });
  const idx = indices(tag);
  return {
    digest_hex: bytesToHex(digest),
    tag_hex: bytesToHex(tag),
    indices: idx,
    words_en: idx.map((i) => words[i]),
  };
}

describe("fingerprint.json (spec §8.9.6)", () => {
  test("the English list is the BIP-39 one", () => {
    expect(bytesToHex(sha256(listBytes))).toBe(BIP39_EN_SHA256);
    expect(words.length).toBe(2048);
  });

  test("carries the 29 cases", () => expect(cases.length).toBe(29));

  test.each(cases.map((v) => [v.id, v] as const))("%s", (_id, v) => {
    const e = (v.expect ?? {}) as Record<string, unknown>;
    switch (v.decoder) {
      case "fingerprint_v2": {
        const input = hexToBytes(String(v.input_hex));
        expect(input.length).toBe(ID_BYTES + KEY_BYTES);
        expect(derive(input.subarray(0, ID_BYTES), input.subarray(ID_BYTES))).toEqual(e);
        break;
      }
      case "fingerprint_indices":
        expect({ indices: indices(hexToBytes(String(v.input_hex))) }).toEqual(e);
        break;
      case "fingerprint_wordlist": {
        const samples = Object.fromEntries(
          Object.keys(e.samples as object).map((i) => [i, words[Number(i)]]),
        );
        expect({ sha256_hex: bytesToHex(sha256(listBytes)), count: words.length, samples }).toEqual(
          e,
        );
        break;
      }
      case "fingerprint_entry": {
        // §8.9.6 « Saisie des mots », from the spec text: split at every code point that is neither a letter (L*) nor a
        // decimal digit (Nd); lower A-Z only; a word is its four first letters, or the whole word when it has fewer;
        // the first word from the left that fails decides (not-a-z, then not-a-word), the count of four comes last.
        const entry = String((v.context as { entry: string }).entry);
        const key = (w: string) => w.slice(0, 4);
        const tokens = entry.split(/[^\p{L}\p{Nd}]+/u).filter((t) => t !== "");
        let why: string | undefined;
        const idx: number[] = [];
        for (const t of tokens) {
          const w = [...t].map((c) => (c >= "A" && c <= "Z" ? c.toLowerCase() : c)).join("");
          if ([...w].some((c) => c < "a" || c > "z")) {
            why = "not-a-z";
            break;
          }
          const hit = words.findIndex((x) => key(x) === key(w));
          if (hit < 0) {
            why = "not-a-word";
            break;
          }
          idx.push(hit);
        }
        if (!why && idx.length !== 4) why = "count";
        expect(v.verdict).toBe(why ? "reject" : "accept");
        expect(why ? { why } : { indices: idx }).toEqual(e);
        break;
      }
      default:
        throw new Error(`unknown decoder ${v.decoder}`);
    }
  });
});
