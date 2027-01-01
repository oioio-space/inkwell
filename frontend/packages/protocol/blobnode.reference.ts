// SPDX-License-Identifier: MPL-2.0
// Test-side judge of the blobnode.json vectors (spec §4.10.2): `blob_content` (BN-1, BN-4, BN-9) and
// `blob_node_id` (BN-2). It imports only the blob node's own module, so a copy of this package judges
// the copy's grammar.

import {
  BlobContentError,
  BlobNodeIdError,
  blobNodeId,
  blobOverLimit,
  blobSizeFault,
  parseBlobContent,
} from "./src/blobnode";
import type { Vector } from "./src/conformance";

const unhex = (s: string) => Uint8Array.from(Buffer.from(s, "hex"));

function assert(ok: unknown, why: string): asserts ok {
  if (!ok) throw new Error(why);
}

/** What a `blob_content` vector's context holds, as the decoder is given it (BN-4: only a scalar string is one). */
function contentOf(context: Record<string, unknown>): unknown {
  if (context.kind === "absent") return undefined;
  // « text »: Automerge text where a scalar is due; whatever its characters, it is no string value.
  if (context.kind === "text") return { text: context.content };
  return context.content;
}

/** Runs one `blob_content` or `blob_node_id` vector: its verdict, its expectations and its reason. */
export function blobReference(v: Vector): void {
  const e = (v.expect ?? {}) as Record<string, unknown>;
  const c = (v.context ?? {}) as Record<string, unknown>;
  let reason: string | undefined;
  try {
    if (v.decoder === "blob_content") {
      const got = parseBlobContent(contentOf(c));
      assert(v.verdict === "accept", "accepted a content the vector rejects");
      assert(got.hash === e.hash_hex && got.size === e.size, "hash or size differ");
      assert((e.over_file_limit ?? false) === blobOverLimit(got), "over_file_limit differs");
      assert((e.fault === "node") === blobSizeFault(got), "size fault differs");
    } else {
      const id = blobNodeId(
        unhex(String(c.project_id_hex)),
        String(c.hash_hex),
        Number(c.size),
        String(c.path),
        c.rank === undefined ? 1 : Number(c.rank),
      );
      assert(v.verdict === "accept", "made an id the vector rejects");
      assert(id === e.node_id, `node id ${id}`);
    }
  } catch (err) {
    if (!(err instanceof BlobContentError || err instanceof BlobNodeIdError)) throw err;
    reason = err.reason;
  }
  if (reason === undefined) return;
  assert(v.verdict === "reject", `rejected a vector it should accept: ${reason}`);
  assert(reason === e.reason, `reason ${reason}, want ${String(e.reason)}`);
}
