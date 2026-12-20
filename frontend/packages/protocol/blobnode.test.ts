// SPDX-License-Identifier: MPL-2.0
// @vitest-environment node
// The blob node's `content` and id (spec §4.10.2 BN-1, BN-2, BN-4; block FM1b-1): the shared corpus
// protocol/vectors/blobnode.json, which Go (protocol/blob) runs too, through the package's grammar,
// through the index's reader on a real Automerge node, and through the conformance runner.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { next as A } from "@automerge/automerge";
import { expect, it } from "vitest";
import { blobContentOf } from "../../src/store/fileIndex";
import { blobReference } from "./blobnode.reference";
import { BlobContentError, parseBlobContent, splitBlobClaimIdentity } from "./src/blobnode";
import { CURRENT_STEP, runConformance, type Vector } from "./src/conformance";

const file = fileURLToPath(new URL("../../../protocol/vectors/blobnode.json", import.meta.url));
const vectors: Vector[] = JSON.parse(readFileSync(file, "utf8")).vectors;

/** The `content` of a vector as a node of G holds it: a scalar string is an ImmutableString (BN-1). */
function nodeOf(context: {
  kind: string;
  content?: unknown;
}): A.Doc<{ node: Record<string, unknown> }> {
  const node: Record<string, unknown> = { type: new A.ImmutableString("blob") };
  if (context.kind === "scalar")
    node.content =
      typeof context.content === "string"
        ? new A.ImmutableString(context.content)
        : context.content;
  // « text »: Automerge 3 makes collaborative text of a plain JS string (BN-4 refuses it).
  else if (context.kind === "text") node.content = context.content;
  return A.from({ node });
}

it("FM1b1-V1 BN-4 the blobnode.json corpus: every verdict, expectation and reason through the grammar, the index's reader on real Automerge nodes, and the conformance runner", async () => {
  const contents = vectors.filter((v) => v.decoder === "blob_content");
  expect(contents.length).toBeGreaterThan(30);
  expect(vectors.filter((v) => v.decoder === "blob_node_id").length).toBeGreaterThan(10);
  // The runner of @inkwell/protocol, at the step the vectors are enforced from.
  const results = await runConformance(vectors, blobReference, CURRENT_STEP);
  expect(results.filter((r) => !r.passed).map((r) => `${r.vector.id}: ${r.error}`)).toEqual([]);
  expect(results.every((r) => r.required)).toBe(true);
  for (const v of contents) {
    const context = v.context as { kind: string; content?: unknown };
    const expect_ = v.expect as { hash_hex?: string; size?: number; reason?: string };
    // The index's reader, on the node as Automerge hands it back.
    const doc = nodeOf(context);
    const got = blobContentOf(doc.node);
    if (v.verdict === "accept") {
      expect(got, v.id).toEqual({ hash: expect_.hash_hex, size: expect_.size });
    } else {
      expect(got, v.id).toBeUndefined();
      // The one grammar says why, for the scalar cases it reads.
      if (context.kind === "scalar") {
        try {
          parseBlobContent(context.content);
          expect.unreachable(v.id);
        } catch (err) {
          expect(err instanceof BlobContentError && err.reason, v.id).toBe(expect_.reason);
        }
      }
    }
  }
});

it("FM1b1-V1b BN-4 a claim identity is `<32 lower-case hex>|<content>` with a content the grammar accepts, as in Go: leading zeros, more than 16 digits and a size past 2^53 - 1 are refused", () => {
  const id = "ab".repeat(16);
  const hash = "cd".repeat(32);
  const ok = (size: string) => splitBlobClaimIdentity(`${id}|blake3:${hash}:${size}`);
  expect(ok("0")).toEqual({ nodeId: id, content: `blake3:${hash}:0` });
  expect(ok("9007199254740991")).toEqual({
    nodeId: id,
    content: `blake3:${hash}:9007199254740991`,
  });
  for (const size of ["00", "007", "9007199254740992", "12345678901234567", "", "-1", "1e3"])
    expect(ok(size), `size ${size}`).toBeUndefined();
  expect(splitBlobClaimIdentity(`${id.toUpperCase()}|blake3:${hash}:1`)).toBeUndefined();
  expect(splitBlobClaimIdentity(`${id}|blake3:${hash.toUpperCase()}:1`)).toBeUndefined();
  expect(splitBlobClaimIdentity(`${id.slice(2)}|blake3:${hash}:1`)).toBeUndefined();
  expect(splitBlobClaimIdentity(`blake3:${hash}:1`)).toBeUndefined();
  expect(splitBlobClaimIdentity(`${id}|${id}|blake3:${hash}:1`)).toBeUndefined();
});
