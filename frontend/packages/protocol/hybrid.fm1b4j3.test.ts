// SPDX-License-Identifier: MPL-2.0
// @vitest-environment node
// Block FM1b-4j3 (plan docs/plans/2026-12-20-fm1b4j-one-repo-decoder.md, gates/FM1b-4j3.toml): the TypeScript reference
// checks the 40 hybrid vectors (attestation_v2+verify, trust_op_v3+verify, trust_list of attest_v2.json and
// hybrid.json), written from the spec text (§4.11.1-§4.11.3, §4.12, §4.3, §3.5, §1.3). X1 the table runs them all,
// A1 and O1 one test per attestation and op (verdict and refusal reason), A2 and O2 a bit flipped in the signature,
// O3 the expectations of an op are compared, L1 one test per list, L2 the expectations of a list are compared.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, test } from "vitest";
import { hybridOutcome, PENDING_TS, REFERENCE, reference } from "./reference";
import { runConformance, stepFromEnv, type Vector } from "./src/conformance";

const dir = fileURLToPath(new URL("../../../protocol/vectors/", import.meta.url));
const load = (f: string): Vector[] => JSON.parse(readFileSync(`${dir}${f}.json`, "utf8")).vectors;
const corpus = [...load("attest_v2"), ...load("hybrid")];
const ofDecoder = (d: string) => corpus.filter((v) => v.decoder === d);
const byId = (id: string): Vector => {
  const v = corpus.find((x) => x.id === id);
  if (!v) throw new Error(`no vector ${id}`);
  return v;
};
const hybrid = ["attestation_v2+verify", "trust_op_v3+verify", "trust_list"].flatMap(ofDecoder);

// The frozen verdict and reason of each vector (gates/FM1b-4j3/FREEZE.md « Reasons »); a reason with `|` is a set.
const ATT: Record<string, [string, string]> = {
  "attv2-valid-writer": ["accept", ""],
  "attv2-valid-admin": ["accept", ""],
  "attv2-reader": ["reject", "role"],
  "attv2-suspended": ["reject", "suspended"],
  "attv2-removed-signer": ["reject", "key|role"],
  "attv2-wrong-key": ["reject", "signature"],
  "attv2-v1-refused": ["reject", "malformed/version"],
  "attv2-sigalg-0": ["reject", "malformed/sigalg"],
  "attv2-sigalg-1": ["reject", "malformed/sigalg"],
  "attv2-other-project": ["reject", "project"],
  "attv2-domain-trust-op": ["reject", "signature"],
  "attv2-heads-unsorted": ["reject", "malformed/heads"],
  "attv2-heads-65": ["reject", "malformed/heads"],
  "attv2-trailing": ["reject", "malformed/trailing"],
  "attv2-truncated": ["reject", "malformed/truncated"],
  "attv2-oversize": ["reject", "malformed/size"],
  "attv2-sigalg-unknown": ["ignore", "ignored"],
};
const OP: Record<string, [string, string]> = {
  "opv3-genesis": ["accept", ""],
  "opv3-add": ["accept", ""],
  "opv3-genesis-without-key": ["reject", "malformed/key"],
  "opv3-add-wrong-author-key": ["reject", "signature"],
  "opv3-add-without-key": ["reject", "malformed/key"],
  "opv3-key-on-setrole": ["reject", "malformed/key"],
  "opv3-add-key-length": ["reject", "malformed/key"],
  "opv3-root-url-on-add": ["reject", "malformed/root"],
  "opv3-kind-7": ["reject", "malformed/kind"],
  "opv3-sigalg-1": ["reject", "malformed/sigalg"],
  "opv3-sigalg-0": ["reject", "malformed/sigalg"],
  "opv3-sigalg-unknown": ["ignore", "ignored"],
  "opv3-trailing": ["reject", "malformed/trailing"],
  "opv3-nkey-huge": ["reject", "malformed/length"],
  "opv3-ed25519-half-v1": ["reject", "signature"],
  "op-v1-refused": ["reject", "malformed/version"],
};
const compositeBytes = 3373;
const lists = ofDecoder("trust_list");

describe("FM1b4j3-X1 the decoder table", () => {
  test("FM1b4j3-X1 the table runs the 40 hybrid vectors at the step, none missing, none failed, the ledger empty", async () => {
    expect(hybrid.length).toBe(40);
    // The frozen tables below are the corpus, no vector more and none less.
    expect(
      ofDecoder("attestation_v2+verify")
        .map((v) => v.id)
        .sort(),
    ).toEqual(Object.keys(ATT).sort());
    expect(
      ofDecoder("trust_op_v3+verify")
        .map((v) => v.id)
        .sort(),
    ).toEqual(Object.keys(OP).sort());
    expect(lists.length).toBe(7);
    expect(PENDING_TS).toEqual([]);
    for (const d of ["attestation_v2+verify", "trust_op_v3+verify", "trust_list"])
      expect(REFERENCE[d]).toBeTypeOf("function");
    const results = await runConformance(hybrid, (v) => reference(v), stepFromEnv(process.env));
    expect(results.length).toBe(40);
    expect(results.filter((r) => !r.passed).map((r) => `${r.vector.id}: ${r.error}`)).toEqual([]);
  });
});

/** The verdict and the reason (a prefix before `: detail`, one of a `|` set) of one vector. */
function judge(tag: string, id: string, [verdict, reason]: [string, string]) {
  test(`FM1b4j3-${tag} ${id} ${verdict}${reason ? ` ${reason}` : ""}`, () => {
    const v = byId(id);
    expect(v.verdict).toBe(verdict);
    const got = hybridOutcome(v);
    expect(got.verdict).toBe(verdict);
    if (verdict === "accept") expect(got.reason).toBe("");
    else expect(reason.split("|")).toContain(got.reason.split(":")[0]);
    reference(v);
  });
}
describe("FM1b4j3-A1 attestation v2 (spec §4.12, §4.3)", () => {
  for (const [id, f] of Object.entries(ATT)) judge("A1", id, f);
});
describe("FM1b4j3-O1 op v3 (spec §4.11.1, §4.11.2)", () => {
  for (const [id, f] of Object.entries(OP)) judge("O1", id, f);
});

/** A copy of an input whose signature (the last 3373 bytes) has one bit flipped in its first or last byte. */
function flipped(v: Vector, where: "first" | "last"): Vector {
  const b = Buffer.from(v.input_hex ?? "", "hex");
  const i = where === "first" ? b.length - compositeBytes : b.length - 1;
  b[i] = (b[i] ?? 0) ^ 0x01;
  return { ...v, input_hex: b.toString("hex") };
}
for (const [tag, ids] of [
  ["A2", ["attv2-valid-writer", "attv2-valid-admin"]],
  ["O2", ["opv3-genesis", "opv3-add"]],
] as const)
  describe(`FM1b4j3-${tag} tamper`, () => {
    for (const id of ids)
      for (const where of ["first", "last"] as const)
        test(`FM1b4j3-${tag} ${id} ${where} signature byte flipped signature`, () => {
          const v = byId(id);
          expect(hybridOutcome(v).verdict).toBe("accept");
          const got = hybridOutcome(flipped(v, where));
          expect(got.verdict).toBe("reject");
          expect(got.reason).toBe("signature");
          expect(() => reference({ ...flipped(v, where), verdict: "accept" })).toThrow();
        });
  });

describe("FM1b4j3-O3 op expectations", () => {
  test("FM1b4j3-O3 a flipped expected hash is refused", () => {
    const v = byId("opv3-add");
    const want = String(v.expect?.hash_hex);
    expect(want).toMatch(/^[0-9a-f]{64}$/);
    const other = `${want[0] === "0" ? "1" : "0"}${want.slice(1)}`;
    expect(() => reference({ ...v, expect: { ...v.expect, hash_hex: other } })).toThrow();
    reference(v);
  });
  test("FM1b4j3-O3 a flipped expected project id is refused", () => {
    const v = byId("opv3-genesis");
    const want = String(v.expect?.project_id_hex);
    expect(want).toMatch(/^[0-9a-f]{64}$/);
    const other = `${want[0] === "0" ? "1" : "0"}${want.slice(1)}`;
    expect(() => reference({ ...v, expect: { ...v.expect, project_id_hex: other } })).toThrow();
    reference(v);
  });
});

type Listed = { ops: { hash_hex: string; stored: boolean }[]; keys: { key_sha256: string }[] };
describe("FM1b4j3-L1 trust_list (spec §4.11.3)", () => {
  for (const v of lists) {
    const ops = (v.expect as Listed).ops;
    test(`FM1b4j3-L1 ${v.id} stored ${ops.filter((o) => o.stored).length}/${ops.length}`, () => {
      expect(v.verdict).toBe("accept");
      reference(v);
    });
  }
});

describe("FM1b4j3-L2 trust_list expectations", () => {
  test("FM1b4j3-L2 two swapped stored flags are refused", () => {
    const v = byId("list-hybrid");
    const e = v.expect as Listed;
    const ops = e.ops.map((o) => ({ ...o }));
    const stored = ops.findIndex((o) => o.stored);
    const refused = ops.findIndex((o) => !o.stored);
    expect(stored).toBeGreaterThanOrEqual(0);
    expect(refused).toBeGreaterThanOrEqual(0);
    const flags = ops.map((o, j) => (j === stored ? false : j === refused ? true : o.stored));
    ops.forEach((o, j) => {
      o.stored = flags[j] ?? o.stored;
    });
    expect(ops.filter((o) => o.stored).length).toBe(e.ops.filter((o) => o.stored).length);
    expect(() => reference({ ...v, expect: { ...e, ops } })).toThrow();
  });
  test("FM1b4j3-L2 a none bound-key hash turned into a hash is refused", () => {
    const v = lists.find((x) => (x.expect as Listed).keys.some((k) => k.key_sha256 === "none"));
    if (!v) throw new Error("no trust_list vector with a none bound key");
    const e = v.expect as Listed;
    const i = e.keys.findIndex((k) => k.key_sha256 === "none");
    const keys = e.keys.map((k, j) => (j === i ? { ...k, key_sha256: "00".repeat(32) } : k));
    expect(() => reference({ ...v, expect: { ...e, keys } })).toThrow();
  });
});
