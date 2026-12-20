// SPDX-License-Identifier: MPL-2.0
// @vitest-environment node
// Block FM1b-4j5 (plan docs/plans/2026-12-20-fm1b4j5-runner-reads-seal.md, gates/FM1b-4j5.toml): C2 a context list
// the reference cannot build is a fault of the vector, never a verdict. buildList wraps each refusal as
// `context list op <i>: <reason>` (as protocol/conformance/reference.go does), so a sealed context list throws instead
// of turning « sealed » into a « reject ».
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, test } from "vitest";
import { reference } from "./reference";
import type { Vector } from "./src/conformance";

const dir = fileURLToPath(new URL("../../../protocol/vectors/", import.meta.url));
const pick = (file: string, id: string): Vector => {
  const v = (JSON.parse(readFileSync(`${dir}${file}.json`, "utf8")).vectors as Vector[]).find(
    (x) => x.id === id,
  );
  if (!v) throw new Error(`no vector ${id}`);
  return v;
};
// Building the 1025-op context verifies about 1024 composite signatures (about 2 s here, FM1b-4j4's budget).
const sealedBudget = 30_000;

describe("FM1b4j5-C2 context list refusal (spec §4.12, §6.1)", () => {
  test(
    "FM1b4j5-C2 a sealed context list is a corpus error, not a reject",
    () => {
      const sealed = pick("hybrid_seal", "list-sealed");
      const project = (sealed.context as { project_hex: string }).project_hex;
      // The 1025 distinct ops of list-sealed (its copy at index 100 dropped): the last, at index 1024, is sealed.
      const list = [...new Set(sealed.inputs_hex ?? [])];
      expect(list).toHaveLength(1025);
      // A well-formed attestation whose header project is list-sealed's: it reaches buildList (the signature is
      // checked after it).
      const att = Buffer.from(pick("attest_v2", "attv2-valid-writer").input_hex ?? "", "hex");
      Buffer.from(project, "hex").copy(att, 2);
      const v: Vector = {
        ...pick("attest_v2", "attv2-valid-writer"),
        id: "fm1b4j5-c2",
        input_hex: att.toString("hex"),
        context: { project_hex: project, list_hex: list },
        verdict: "reject",
      };
      // reference (the runner's entry) goes through hybridOutcome, so one call proves both.
      expect(() => reference(v)).toThrow("context list op 1024: sealed");
    },
    sealedBudget,
  );
});
