import { next as A } from "@automerge/automerge";
import { describe, expect, it } from "vitest";
import { authorActor, claimsOf, stepsOf } from "../history/log";
import { actionMessage } from "../history/types";
import { contentAuthorOf } from "./fileIndex";
import type { IndexDoc } from "./genesis";

// FM1b-2b, BN-7: the device that wrote a blob node's winning `content` is asked first for its bytes. The webview
// reads it from G: the actor of the winning value of `content` (the greatest op id, `counter@actor`), mapped back
// to its author and, by the history's claims, to its device.

const NODE = "0123456789abcdef0123456789abcdef";
const AA = "aa".repeat(16);
const BB = "bb".repeat(16);
const claim = (peer: string) => ({
  message: actionMessage("claim", JSON.stringify({ name: peer, peer })),
});
const content = (n: number) => new A.ImmutableString(`blake3:${"0".repeat(63)}${n}:${n}`);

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

/** `doc` with `content` replaced by the actor `actor`, with a claim of the device `peer` when it is given. */
function replaced(doc: A.Doc<IndexDoc>, actor: string, n: number, peer?: string): A.Doc<IndexDoc> {
  const fork = A.clone(doc, { actor });
  const set = (d: IndexDoc) => {
    (d.nodes[NODE] as unknown as { content: A.ImmutableString }).content = content(n);
  };
  return peer === undefined ? A.change(fork, set) : A.change(fork, claim(peer), set);
}

const authorOf = (doc: A.Doc<IndexDoc>) => contentAuthorOf(doc, NODE, claimsOf(stepsOf(doc)));

describe("FM1b-2b contentAuthorOf", () => {
  it("FM1b2b-T1 BN-7 one write of content: its device", () => {
    expect(authorOf(made(AA, "alice"))).toBe("alice");
    expect(contentAuthorOf(made(AA, "alice"), "f".repeat(32), {})).toBeUndefined();
  });

  it("FM1b2b-T1 BN-7 two concurrent replacements: the device of the winner (the greatest counter@actor), not the first conflict listed", () => {
    const g = made(AA, "alice");
    const mine = replaced(g, AA, 2, "alice");
    const theirs = replaced(g, BB, 3, "bob");
    const merged = A.merge(A.clone(mine), theirs);
    // Same counter, so the greater actor wins: bob's, the one every peer reads.
    expect(String((merged.nodes[NODE] as unknown as { content: unknown }).content)).toBe(
      String(content(3)),
    );
    expect(A.getConflicts(merged.nodes[NODE] as object, "content")).toBeDefined();
    expect(authorOf(merged)).toBe("bob");
    expect(authorOf(A.merge(A.clone(theirs), mine))).toBe("bob");
  });

  it("FM1b2b-T1 BN-7 a change made at older heads (a derived actor) is its author's", () => {
    const g = made(AA, "alice");
    const old = A.getHeads(g);
    // Alice's latest change is past `old`: writing at `old` isolates her change under a derived actor.
    const later = A.merge(replaced(g, AA, 2, "alice"), replaced(g, BB, 2, "bob"));
    const { newDoc } = A.changeAt(later, old, (d) => {
      const n = d.nodes[NODE] as unknown as { name: A.ImmutableString; content: A.ImmutableString };
      // Three ops first, so this content op has the greatest counter and wins.
      for (const name of ["b.png", "c.png", "a.png"]) n.name = new A.ImmutableString(name);
      n.content = content(4);
    });
    const actors = A.getChangesMetaSince(newDoc, []).map((c) => c.actor);
    expect(actors.some((a) => a !== AA && a !== BB && authorActor(a) === AA)).toBe(true);
    expect(String((newDoc.nodes[NODE] as unknown as { content: unknown }).content)).toBe(
      String(content(4)),
    );
    expect(authorOf(newDoc)).toBe("alice");
  });

  it("FM1b2b-T1 BN-7 an actor with no device claim: none, never the node's creator; another device's replacement is that device's", () => {
    const g = made(AA, "alice");
    expect(authorOf(replaced(g, BB, 2))).toBeUndefined();
    expect(authorOf(replaced(g, BB, 2, "bob"))).toBe("bob");
  });
});
