// @vitest-environment node
/**
 * FM1b-4f3 (plan docs/plans/2026-12-17-fm1b4f3-files-state.md, item G): one own-genesis predicate, the hash derives
 * the document id.
 */
import { next as A } from "@automerge/automerge";
import fc from "fast-check";
import { expect, it } from "vitest";
import { fileGenesis, isOwnGenesisHash } from "./genesis";

const PROJECT = Uint8Array.from({ length: 32 }, (_, i) => i * 7);

it("FM1b4f3-G1 isOwnGenesisHash holds exactly for the genesis hash of the id: never another file's genesis nor a later change", () => {
  const file = fc.record({ path: fc.string({ minLength: 1, maxLength: 12 }), text: fc.string() });
  fc.assert(
    fc.property(file, file, fc.string({ minLength: 1 }), (f, other, typed) => {
      const g = fileGenesis(PROJECT, f.path, f.text);
      expect(isOwnGenesisHash(PROJECT, g.documentId, g.hash)).toBe(true);
      const o = fileGenesis(PROJECT, other.path, other.text);
      expect(isOwnGenesisHash(PROJECT, g.documentId, o.hash)).toBe(o.hash === g.hash);
      const later = A.change(A.clone(g.doc as A.Doc<{ text: string }>), (d) =>
        A.splice(d, ["text"], 0, 0, typed),
      );
      for (const h of A.getHeads(later))
        expect(isOwnGenesisHash(PROJECT, g.documentId, h)).toBe(false);
    }),
    { numRuns: 200 },
  );
});
