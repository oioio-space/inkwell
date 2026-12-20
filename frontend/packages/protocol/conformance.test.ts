// SPDX-License-Identifier: MPL-2.0
// @vitest-environment node
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { expect, test } from "vitest";
import { PENDING_TS, reference } from "./reference";
import { runConformance, stepFromEnv, type Vector } from "./src/conformance";

const dir = fileURLToPath(new URL("../../../protocol/vectors/", import.meta.url));
const vectors: Vector[] = readdirSync(dir)
  // step.json is the step source, not a corpus file.
  .filter((f) => f.endsWith(".json") && f !== "step.json")
  .sort()
  .flatMap((f) => JSON.parse(readFileSync(`${dir}/${f}`, "utf8")).vectors)
  // Spec §21: scope "transport" is the libp2p layer (linkprobe, §8.5), which never reaches the
  // webview; @inkwell/protocol does not implement it, the Go runner does.
  .filter((v: Vector) => v.scope !== "transport");
const step = stepFromEnv(process.env);
const pending = new Set(PENDING_TS.map((p) => p.decoder));

// The one corpus runner: every vector enforced at the step, through the decoder table of reference.ts, verdict,
// reason and expectations. A decoder of the ledger (PENDING_TS) is not yet checked; FM1b4j-R1 keeps the ledger honest.
test(`FM1b4j-C1 shared protocol corpus, step ${step}`, async () => {
  const results = await runConformance(vectors, (v) => reference(v), step);
  const failures = results
    .filter((r) => r.required && !r.passed && !pending.has(String(r.vector.decoder)))
    .map((r) => `${r.vector.id}: ${r.error}`);
  expect(failures).toEqual([]);
  expect(results.length).toBe(vectors.length);
  // Budget: the corpus holds the sealed list (hybrid_seal.json, 1026 ops, each verified under a composite signature by
  // this reference's own Ed25519 and ML-DSA-65): about 3.6 s on the development machine (FM1b-4j4), slower on CI.
}, 30_000);
