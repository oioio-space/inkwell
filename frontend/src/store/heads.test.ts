// @vitest-environment node
import { next as A } from "@automerge/automerge";
import * as fc from "fast-check";
import { expect, it, vi } from "vitest";
import { holdsHeads } from "./heads";

// OP1r (docs/plans/2026-12-13-op1r-open-budget-after-fm1a.md, C1): « does this document hold these heads » answers
// as A.hasHeads does, from the change graph, without decoding a change.

type Doc = { n: number; text?: string };

/** A history of `n` changes on one actor, and the heads after each. */
function history(n: number): { doc: A.Doc<Doc>; heads: string[][] } {
  let doc = A.from<Doc>({ n: 0 });
  const heads = [A.getHeads(doc)];
  for (let i = 1; i <= n; i++) {
    doc = A.change(doc, (d) => {
      d.n = i;
    });
    heads.push(A.getHeads(doc));
  }
  return { doc, heads };
}

it("OP1r-H1 a head of the document's past or present is held, as hasHeads says", () => {
  fc.assert(
    fc.property(fc.integer({ min: 1, max: 12 }), fc.nat(), (n, pick) => {
      const { doc, heads } = history(n);
      const loaded = A.load<Doc>(A.save(doc));
      const at = heads[pick % heads.length] as string[];
      expect(holdsHeads(loaded, at)).toBe(true);
      expect(holdsHeads(loaded, at)).toBe(A.hasHeads(loaded, at));
    }),
  );
});

it("OP1r-H2 a head the document never saw is not held; the empty list is held; an undecodable hash throws", () => {
  const { doc } = history(3);
  const other = A.change(A.clone(doc, { actor: "ab".repeat(16) }), (d) => {
    d.n = 99;
  });
  const foreign = A.getHeads(other);
  expect(holdsHeads(doc, foreign)).toBe(false);
  expect(A.hasHeads(doc, foreign)).toBe(false);
  // One held and one not: not held.
  expect(holdsHeads(doc, [...A.getHeads(doc), ...foreign])).toBe(false);
  expect(holdsHeads(doc, [])).toBe(true);
  expect(A.hasHeads(doc, [])).toBe(true);
  expect(() => holdsHeads(doc, ["zz"])).toThrow();
  expect(() => A.hasHeads(doc, ["zz"])).toThrow();
});

it("OP1r-H3 a change received but staged (its dependency missing) is not held", () => {
  const base = A.from<Doc>({ n: 0 });
  const one = A.change(A.clone(base), (d) => {
    d.n = 1;
  });
  const two = A.change(A.clone(one), (d) => {
    d.n = 2;
  });
  const last = A.getLastLocalChange(two) as Uint8Array;
  const [staged] = A.applyChanges(A.clone(base), [last]);
  const head = A.getHeads(two);
  expect(A.hasHeads(staged, head)).toBe(false);
  expect(holdsHeads(staged, head)).toBe(false);
  // Its dependency arrives: both changes apply, the head is held.
  const [whole] = A.applyChanges(staged, [A.getLastLocalChange(one) as Uint8Array]);
  expect(holdsHeads(whole, head)).toBe(true);
});

it("OP1r-H4 the check never decodes a change (a 1 MiB change costs ~250 ms to decode)", () => {
  // Any size proves it: a decoder called at all throws. A loaded document, as the app's are, keeps its changes encoded.
  const built = A.change(A.from<Doc>({ n: 0 }), (d) => {
    d.text = "x".repeat(64);
  });
  const doc = A.load<Doc>(A.save(built));
  const backend = A.getBackend(doc) as unknown as Record<string, unknown>;
  const decoders = ["getChangeByHash", "getDecodedChangeByHash"] as const;
  const spies = decoders.map((name) =>
    vi.spyOn(backend as Record<string, () => unknown>, name).mockImplementation(() => {
      throw new Error(`${name} decodes a change`);
    }),
  );
  try {
    expect(holdsHeads(doc, A.getHeads(doc))).toBe(true);
    for (const spy of spies) expect(spy).not.toHaveBeenCalled();
  } finally {
    for (const spy of spies) spy.mockRestore();
  }
});
