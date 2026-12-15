import { next as A } from "@automerge/automerge";
import { describe, expect, it } from "vitest";
import { claimsOf, stepsOf } from "../history/log";
import { actionMessage } from "../history/types";
import { ownLostContents } from "./fileIndex";
import type { IndexDoc } from "./genesis";

// FM1b-2d2, BN-5a (docs/protocol/spec.md §4.10.2; model BlobArrival, ConcurrentLoserAsked): the webview reads every
// value of a blob node's `content` (Automerge keeps concurrent values until a write that saw them), leaves out the
// winner (the greatest op id, `counter@actor`), and keeps the others whose op's actor this device claimed in G's
// history (DeviceClaim): their hashes go to Go in the node's tree entry, and a file holding one of them is held.

const NODE = "0123456789abcdef0123456789abcdef";
const AA = "aa".repeat(16);
const BB = "bb".repeat(16);
const CC = "cc".repeat(16);
const claim = (peer: string) => ({
  message: actionMessage("claim", JSON.stringify({ name: peer, peer })),
});
const hashOf = (n: number) => `${"0".repeat(63)}${n}`;
const content = (n: number) => new A.ImmutableString(`blake3:${hashOf(n)}:${n}`);

/** G with one blob node, made by the actor `actor` under the claim of the device `peer`. */
function made(actor: string, peer: string): A.Doc<IndexDoc> {
  return A.change(A.init<IndexDoc>({ actor }), claim(peer), (d) => {
    (d as unknown as { nodes: Record<string, unknown> }).nodes = {
      [NODE]: {
        type: new A.ImmutableString("blob"),
        name: new A.ImmutableString("a.png"),
        parent: null,
        content: content(1),
      },
    };
  });
}

/** `doc` with `content` replaced by the actor `actor`, under the claim of the device `peer`. */
function replaced(doc: A.Doc<IndexDoc>, actor: string, n: number, peer: string): A.Doc<IndexDoc> {
  return A.change(A.clone(doc, { actor }), claim(peer), (d) => {
    (d.nodes[NODE] as unknown as { content: A.ImmutableString }).content = content(n);
  });
}

const lostOf = (doc: A.Doc<IndexDoc>, me: string) =>
  ownLostContents(doc, NODE, claimsOf(stepsOf(doc)), me);

/** Alice made the node; Bob (n = 2) and Carol (n = 3) replaced it concurrently; Carol's op id is the greater. */
function concurrent(): A.Doc<IndexDoc> {
  const g = made(AA, "alice");
  const merged = A.merge(A.clone(replaced(g, BB, 2, "bob")), replaced(g, CC, 3, "carol"));
  expect(String((merged.nodes[NODE] as unknown as { content: unknown }).content)).toBe(
    String(content(3)),
  );
  return merged;
}

describe("FM1b-2d2 ownLostContents", () => {
  it("FM1b2d2-T1 BN-5a two concurrent replacements: this device's losing value → its hash", () => {
    expect(lostOf(concurrent(), "bob")).toEqual([hashOf(2)]);
  });

  it("FM1b2d2-T1 BN-5a this device's winning value → none", () => {
    expect(lostOf(concurrent(), "carol")).toEqual([]);
  });

  it("FM1b2d2-T1 BN-5a another device's losing value → none; never the node's creator nor the winner's author", () => {
    // Alice created the node: Bob's losing value is not hers, nor Carol's (the winner's author).
    expect(lostOf(concurrent(), "alice")).toEqual([]);
    expect(lostOf(concurrent(), "dave")).toEqual([]);
    expect(ownLostContents(concurrent(), "f".repeat(32), {}, "bob")).toEqual([]);
    expect(ownLostContents(undefined, NODE, {}, "bob")).toEqual([]);
  });

  it("FM1b2d2-T2 BN-5a a later write that saw hers supersedes the conflict: one value, none is lost", () => {
    const merged = concurrent();
    const later = A.change(A.clone(merged, { actor: CC }), claim("carol"), (d) => {
      (d.nodes[NODE] as unknown as { content: A.ImmutableString }).content = content(4);
    });
    expect(
      A.getBackend(later).getAll(A.getObjectId(later.nodes[NODE] as object) as string, "content"),
    ).toHaveLength(1);
    expect(lostOf(later, "bob")).toEqual([]);
    expect(lostOf(later, "carol")).toEqual([]);
  });
});
