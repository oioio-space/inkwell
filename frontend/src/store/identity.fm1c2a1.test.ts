// @vitest-environment node
import { readFileSync, realpathSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { next as A } from "@automerge/automerge";
import { blobNodeId, dirNodeId, fromHex, toHex } from "@inkwell/protocol";
import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { materialize } from "./fileIndex";
import { type FileDoc, fileGenesis, type IndexDoc, isFileGenesis } from "./genesis";
import { decodeRequest, encodeClaimBlob, encodeRequest, encodeSettle, Op } from "./protocol";

// FM1c-2a1 (docs/protocol/spec.md §4.10.3): the forms of a salted genesis and of the ranked node ids (FO-1), the two
// requests that publish a blob (FO-6), the settlement of a taken id (FO-10) and the one place where a cycle of
// folders is cut (FO-8).

const repo = join(
  dirname(realpathSync(fileURLToPath(new URL("../../node_modules", import.meta.url)))),
  "..",
);
type Vector = {
  id: string;
  context: Record<string, unknown>;
  expect: Record<string, unknown>;
};
const vectors = (file: string): Vector[] =>
  JSON.parse(readFileSync(join(repo, file), "utf8")).vectors;
const genesisVectors = vectors("protocol/vectors/filegenesis.json");
const vector = (id: string) => genesisVectors.find((v) => v.id === id) as Vector;

const bytesOf = (g: ReturnType<typeof fileGenesis>) => ({
  actor_hex: g.actor,
  change_hex: toHex(g.change),
  change_hash: g.hash,
  document_id: g.documentId,
  node_id: g.nodeId,
});

describe("FO-1 forms", () => {
  it("FM1c2a1-V1 FO-1 the genesis with a rank and with random digits: bytes, documentId and node id; without a salt, today's bytes; every reader takes each as its document's genesis", () => {
    for (const id of ["FILE-GENESIS-4", "FILE-GENESIS-5", "FILE-GENESIS-6"]) {
      const { context, expect: want } = vector(id);
      const project = fromHex(context.project_id_hex as string);
      const make = (salt?: unknown) =>
        fileGenesis(
          project,
          context.path as string,
          context.text as string,
          salt as string | undefined,
        );
      const { other, ...own } = want;
      const g = make(context.salt);
      const o = make(context.other_salt);
      expect(bytesOf(g), id).toEqual(own);
      expect(bytesOf(o), id).toEqual(other);
      for (const x of [g, o])
        expect(isFileGenesis(project, x.documentId, A.decodeChange(x.change)), id).toBe(true);
      const salt = (A.load<FileDoc>(g.change) as { salt?: unknown }).salt;
      expect(salt === undefined ? undefined : String(salt), id).toBe(context.salt);
    }
    // Rank 1 is the genesis of ED-1, byte for byte.
    expect(vector("FILE-GENESIS-6").expect.change_hex).toBe(
      vector("FILE-GENESIS-2").expect.change_hex,
    );
  });

  it("FM1c2a1-V2 FO-1 the folder node ids by rank: rank 1 is today's form, the others the v2 form; rank 0 is refused", () => {
    const { context, expect: want } = vector("DIR-NODE-1");
    const project = fromHex(context.project_id_hex as string);
    const ids = want.node_ids as Record<string, string[]>;
    for (const path of context.paths as string[])
      expect(
        (context.ranks as number[]).map((r) => toHex(dirNodeId(project, path, r))),
        path,
      ).toEqual(ids[path]);
    expect(toHex(dirNodeId(project, "tables"))).toBe(vector("FILE-GENESIS-1").expect.dir_node_id);
    for (const bad of [0, -1, 1.5, 2 ** 32])
      expect(() => dirNodeId(project, "tables", bad), String(bad)).toThrow();
  });

  it("FM1c2a1-V3 FO-1 the blob node ids by rank (blobnode.json): rank 1 is BN-2's form, rank 0 is refused", () => {
    const ranked = vectors("protocol/vectors/blobnode.json").filter(
      (v) => v.context.rank !== undefined,
    );
    expect(ranked.length).toBeGreaterThanOrEqual(5);
    for (const { id, context: c, expect: want } of ranked) {
      const make = () =>
        blobNodeId(
          fromHex(c.project_id_hex as string),
          c.hash_hex as string,
          c.size as number,
          c.path as string,
          c.rank as number,
        );
      if (want.reason) expect(make, id).toThrow(want.reason as string);
      else expect(make(), id).toBe(want.node_id);
    }
  });

  it("FM1c2a1-V4 FO-6 FO-10 the frames of StoreBlob, ClaimBlob and the « taken » settlement are the bytes Go's vectors fix", () => {
    const wire = JSON.parse(
      readFileSync(join(repo, "internal/bridge/testdata/storestream_fm1c2a1.json"), "utf8"),
    ).vectors as {
      name: string;
      type: string;
      id: number;
      op: keyof typeof Op;
      key: string[];
      dataHex: string;
      wireHex: string;
      decoded?: { node: string; hashHex: string; size: number } | { outcome: 4; doc: string };
    }[];
    const requests = wire.filter((v) => v.type === "request");
    expect(requests.length).toBeGreaterThanOrEqual(7);
    for (const v of requests) {
      const d = v.decoded;
      const data = !d
        ? new Uint8Array(0)
        : "doc" in d
          ? encodeSettle("taken", d.doc)
          : encodeClaimBlob(d.node, d.hashHex, d.size);
      expect(toHex(data), v.name).toBe(v.dataHex);
      const req = { id: v.id, op: Op[v.op], key: v.key, data };
      expect(toHex(encodeRequest(req)), v.name).toBe(v.wireHex);
      expect(decodeRequest(fromHex(v.wireHex)), v.name).toEqual(req);
    }
  });
});

const id = (n: number) => n.toString(16).padStart(32, "0");
const str = (s: string) => new A.ImmutableString(s);

/** G with the folders `parents` (each one's parent, by index; null for the root) and one text in each folder. */
function forest(parents: readonly (number | null)[]): A.Doc<IndexDoc> {
  const nodes: Record<string, unknown> = {};
  parents.forEach((p, i) => {
    nodes[id(i + 1)] = {
      type: str("dir"),
      name: str(`d${i}`),
      parent: p === null ? null : str(id(p + 1)),
    };
    nodes[id(100_000 + i)] = {
      type: str("text"),
      name: str("f.md"),
      parent: str(id(i + 1)),
      url: str(fileGenesis(new Uint8Array(32), `d${i}`, "").url),
    };
  });
  return A.from({ schema: 1, nodes, packages: {} }) as unknown as A.Doc<IndexDoc>;
}

/** `Tree.als`: the smallest id of each cycle is attached to the root, every other folder keeps its parent. */
function modelPaths(parents: readonly (number | null)[]): string[] {
  const up = (i: number): number | null => parents[i] ?? null;
  const breaker = (i: number): boolean => {
    let least = i;
    for (let p = up(i), n = 0; p !== null && n <= parents.length; p = up(p), n++) {
      least = Math.min(least, p);
      if (p === i) return least === i;
    }
    return false; // the walk never came back: not on a cycle
  };
  return parents.map((_, i) => {
    const names = ["f.md"];
    for (let d: number | null = i; d !== null; d = breaker(d) ? null : up(d))
      names.unshift(`d${d}`);
    return names.join("/");
  });
}

/** Each folder's text, where `materialize` puts it. */
const paths = (parents: readonly (number | null)[]) => {
  const at = new Map(materialize(forest(parents)).map((p) => [p.node.id, p.plain]));
  return parents.map((_, i) => at.get(id(100_000 + i)));
};

describe("FO-8 cycles of folders", () => {
  it("FM1c2a1-C1 FO-8 two folders moved into each other: one tree, cut at the smallest id, whatever file is looked at", () => {
    expect(paths([1, 0])).toEqual(["d0/f.md", "d0/d1/f.md"]);
    expect(paths([2, 0, 1, 1])).toEqual([
      "d0/f.md",
      "d0/d1/f.md",
      "d0/d1/d2/f.md",
      "d0/d1/d3/f.md",
    ]);
  });

  it("FM1c2a1-C2 FO-8 any parents, cycles included: the tree of the Alloy model (Tree.als)", () => {
    const parents = fc.integer({ min: 1, max: 9 }).chain((n) =>
      fc.array(fc.option(fc.integer({ min: 0, max: n - 1 }), { freq: 6 }), {
        minLength: n,
        maxLength: n,
      }),
    );
    fc.assert(
      fc.property(parents, (ps) => {
        expect(paths(ps)).toEqual(modelPaths(ps));
      }),
    );
  });

  it("FM1c2a1-C3 FO-8 a cycle and a chain of 10,000 folders are materialized whole: the shallow files keep a path, the deep ones are refused, never a walk without end", () => {
    const n = 10_000;
    const chain = Array.from({ length: n }, (_, i) => (i === 0 ? null : i - 1));
    const cycle = [n - 1, ...chain.slice(1)];
    for (const parents of [chain, cycle]) {
      const nodes: Record<string, unknown> = {};
      parents.forEach((p, i) => {
        nodes[id(i + 1)] = {
          type: str("dir"),
          name: str("d"),
          parent: p === null ? null : str(id((p as number) + 1)),
        };
      });
      const file = (at: number) => ({
        type: str("text"),
        name: str("f.md"),
        parent: str(id(at + 1)),
        url: str(fileGenesis(new Uint8Array(32), `d${at}`, "").url),
      });
      nodes[id(100_001)] = file(1);
      nodes[id(100_002)] = file(n - 1);
      const placed = materialize({ schema: 1, nodes, packages: {} } as unknown as IndexDoc);
      expect(placed.map((p) => [p.node.id, p.refused])).toEqual([
        [id(100_001), false],
        [id(100_002), true],
      ]);
      expect(placed[0]?.plain).toBe("d/d/f.md");
    }
  });
});
