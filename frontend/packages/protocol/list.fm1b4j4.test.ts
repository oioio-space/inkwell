// SPDX-License-Identifier: MPL-2.0
// @vitest-environment node
// Block FM1b-4j4 (plan docs/plans/2026-12-20-fm1b4j4-list-edge-vectors.md, gates/FM1b-4j4.toml): the TypeScript
// reference follows three rules of the member list that Go enforces. D1 a demoted admin's Add is stored but binds
// nothing (§4.11.3), S1 the list sealed at 1024 ops (§4.1, §6.1), S2 an op already held is ignored, before and after the
// seal (§6.1 « Verdicts »), S3 one distinct op fewer and the last one is stored.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, test } from "vitest";
import { applyOp, op, reference } from "./reference";
import type { Vector } from "./src/conformance";

const dir = fileURLToPath(new URL("../../../protocol/vectors/", import.meta.url));
const load = (f: string): Vector[] => JSON.parse(readFileSync(`${dir}${f}.json`, "utf8")).vectors;
const pick = (file: string, id: string): Vector => {
  const v = load(file).find((x) => x.id === id);
  if (!v) throw new Error(`no vector ${id}`);
  return v;
};
const projectOf = (v: Vector) =>
  Buffer.from((v.context as { project_hex: string }).project_hex, "hex");
/** Apply the inputs in order to a fresh list: the list and the outcome of each. */
function run(v: Vector, inputs = v.inputs_hex ?? []) {
  const project = projectOf(v);
  const list: ReturnType<typeof op>[] = [];
  const got = inputs.map((x) => applyOp(list, op(Buffer.from(x, "hex")), project));
  return { list, got, project };
}

// The sealed list is built once, by the first test that needs it.
let sealed: Vector | undefined;
const seal = () => {
  sealed ??= pick("hybrid_seal", "list-sealed");
  return sealed;
};
const distinctOf = (v: Vector) => [...new Set(v.inputs_hex ?? [])];
// Each test below verifies about 1024 composite signatures with this reference's own Ed25519 and ML-DSA-65 (about 2 s
// on the development machine, FM1b-4j4): a budget sized for slower CI runners, not the 5 s default.
const sealedBudget = 30_000;

describe("FM1b4j4-D1 demoted admin (spec §4.11.3)", () => {
  test("FM1b4j4-D1 list-demoted-admin the Add of a demoted admin is stored and binds nothing", () => {
    const v = pick("hybrid", "list-demoted-admin");
    const { got } = run(v);
    expect(got).toEqual(["stored", "stored", "stored", "stored", "key", "role"]);
    reference(v);
  });
});

describe("FM1b4j4-S1 the sealed list (spec §4.1, §6.1)", () => {
  test(
    "FM1b4j4-S1 list-sealed 1024 distinct ops are stored, a copy does not count, the 1025th is refused",
    () => {
      const v = seal();
      const distinct = distinctOf(v);
      expect(v.inputs_hex?.length).toBe(1026);
      expect(distinct.length).toBe(1025);
      const { list, got } = run(v);
      expect(list.length).toBe(1024);
      expect(got.filter((r) => r === "held").length).toBe(1);
      expect(got.filter((r) => r === "stored").length).toBe(1024);
      expect(got.at(-1)).toBe("sealed");
      // The vector's own expectations (stored flags, bound keys) are checked by FM1b4j-C1, which runs the whole corpus.
      expect(got.map((r) => r === "held" || r === "stored")).toEqual(
        (v.expect as { ops: { stored: boolean }[] }).ops.map((o) => o.stored),
      );
    },
    sealedBudget,
  );
});

describe("FM1b4j4-S2 an op already held (spec §6.1 « Verdicts »)", () => {
  test(
    "FM1b4j4-S2 copies of held ops change nothing, on a sealed list they are held, not refused",
    () => {
      const v = seal();
      const distinct = distinctOf(v);
      const { list, project } = run(v, distinct.slice(0, 1024));
      expect(list.length).toBe(1024);
      const before = list.map((o) => o.h);
      for (const i of [0, 1, 33, 500, 1023]) {
        const o = op(Buffer.from(distinct[i] ?? "", "hex"));
        expect(applyOp(list, o, project)).toBe("held");
        expect(applyOp(list, o, project)).toBe("held");
      }
      expect(list.map((o) => o.h)).toEqual(before);
      // A new op is still refused by the seal.
      expect(applyOp(list, op(Buffer.from(distinct[1024] ?? "", "hex")), project)).toBe("sealed");
      expect(list.length).toBe(1024);
    },
    sealedBudget,
  );
});

describe("FM1b4j4-S3 the bound is exact (spec §4.1)", () => {
  test(
    "FM1b4j4-S3 one distinct SetRole fewer before the seal: the last op is stored",
    () => {
      const v = seal();
      const distinct = distinctOf(v);
      // A leaf: a SetRole, which no other op names as a parent.
      const drop = distinct[100] ?? "";
      const { list, got } = run(
        v,
        distinct.filter((x) => x !== drop),
      );
      expect(got.every((r) => r === "stored")).toBe(true);
      expect(list.length).toBe(1024);
    },
    sealedBudget,
  );
});
