// SPDX-License-Identifier: MPL-2.0
// @vitest-environment node
// The fingerprint corpus (spec §8.9.6, §8.9.8) case by case; the check itself is fingerprint.reference.ts, which the
// one corpus runner (FM1b4j-C1) enforces too.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { sha256 } from "@noble/hashes/sha2.js";
import { bytesToHex } from "@noble/hashes/utils.js";
import { describe, expect, test } from "vitest";
import { BIP39_EN_SHA256, fingerprintReference, listBytes, words } from "./fingerprint.reference";
import type { Vector } from "./src/conformance";

const file = fileURLToPath(new URL("../../../protocol/vectors/fingerprint.json", import.meta.url));
const cases: Vector[] = JSON.parse(readFileSync(file, "utf8")).vectors;

describe("fingerprint.json (spec §8.9.6)", () => {
  test("the English list is the BIP-39 one", () => {
    expect(bytesToHex(sha256(listBytes))).toBe(BIP39_EN_SHA256);
    expect(words.length).toBe(2048);
  });

  test("carries the 29 cases", () => expect(cases.length).toBe(29));

  test.each(cases.map((v) => [v.id, v] as const))("%s", (_id, v) => {
    fingerprintReference(v);
  });
});
