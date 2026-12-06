// SPDX-License-Identifier: MPL-2.0
// @vitest-environment node
// TS conformance reference of spec §3.5 (composite ML-DSA-65 + Ed25519, sigalg 2): every composite_signature and
// signature case of protocol/vectors/hybrid.json, judged with @noble/post-quantum and @noble/curves, independently of
// the Go codec. Conformance only, never an app verdict (plan PQ1d1, ADR 0008).
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { ed25519 } from "@noble/curves/ed25519.js";
import { ml_dsa65 } from "@noble/post-quantum/ml-dsa.js";
import { describe, expect, test } from "vitest";
import { compositeMessage, signature, verifyComposite } from "./reference";
import type { Vector } from "./src/conformance";

const file = fileURLToPath(new URL("../../../protocol/vectors/hybrid.json", import.meta.url));
const cases: Vector[] = JSON.parse(readFileSync(file, "utf8")).vectors.filter(
  (v: Vector) => v.decoder === "composite_signature" || v.decoder === "signature",
);
const hex = (s: unknown) => Buffer.from(String(s ?? ""), "hex");

function verdict(v: Vector): string {
  try {
    if (v.decoder === "composite_signature") {
      const c = (v.context ?? {}) as Record<string, string>;
      verifyComposite(hex(c.public_hex), hex(c.ctx_hex), hex(c.message_hex), hex(v.input_hex));
    } else {
      const e = v.expect ?? {};
      signature(hex(e.public_hex), hex(e.signed_bytes_hex), hex(v.input_hex));
    }
    return "accept";
  } catch {
    return "reject";
  }
}

describe("hybrid.json signatures (spec §3.5)", () => {
  test("carries the 14 cases", () => expect(cases.length).toBe(14));
  test.each(cases.map((v) => [v.id, v] as const))("%s", (_id, v) => {
    expect(verdict(v)).toBe(v.verdict);
  });
});

describe("composite signing with @noble/post-quantum (spec §3.5 signer)", () => {
  test("a signature made from the spec text verifies in its domain only", () => {
    const ml = ml_dsa65.keygen(new Uint8Array(32).fill(7));
    const edSecret = new Uint8Array(32).fill(9);
    const pub = Buffer.concat([ml.publicKey, ed25519.getPublicKey(edSecret)]);
    const msg = Buffer.from("abc");
    const ctx = Buffer.from("inkwell/trust-op/v2");
    const mp = compositeMessage(ctx, msg);
    const sig = Buffer.concat([
      ml_dsa65.sign(mp, ml.secretKey, { context: Buffer.from("COMPSIG-MLDSA65-Ed25519-SHA512") }),
      ed25519.sign(mp, edSecret),
    ]);
    expect(() => verifyComposite(pub, ctx, msg, sig)).not.toThrow();
    expect(() => verifyComposite(pub, Buffer.from("inkwell/attest/v2"), msg, sig)).toThrow();
  });
});
