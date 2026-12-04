import { next as A } from "@automerge/automerge";
import { beforeEach, expect, it } from "vitest";
import { personOfMine } from "../history/log";
import { authorBook, sessionAuthor } from "../history/people";
import { createdByMine } from "./fileIndex";
import type { IndexDoc } from "./genesis";
import { type Mine, mineFrom, mineOf, rememberActor } from "./visit";

// COH1a1 (docs/plans/2026-12-04-coh1a-core-owners.md §1 « Mine »): which actors are mine has one owner,
// store/visit `mineOf(doc)`, and every reader asks it. The property: for my actor, the actors Automerge derives
// from it (real ones from `A.changeAt`, and the format at random levels) and a stranger's, every reader gives
// the owner's verdict.

/** Mulberry32: a small seeded generator, so a failing seed replays. */
function generator(seed: number): () => number {
  let s = seed >>> 0;
  return () => {
    s = (s + 0x6d2b79f5) >>> 0;
    let t = s;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const actorOf = (rnd: () => number): string => {
  // Never the 13b22309 prefix of a derived actor: a fresh actor is 16 random bytes.
  const bytes = Array.from(
    { length: 16 },
    (_, i) => (i === 0 ? 0x20 : 0) + Math.floor(rnd() * (i === 0 ? 0xd0 : 256)),
  );
  return bytes.map((b) => b.toString(16).padStart(2, "0")).join("");
};

/** LEB128 of `n`, as the hex of its bytes. */
const leb = (n: number): string => {
  let out = "";
  let rest = n;
  do {
    const byte = rest & 0x7f;
    rest = Math.floor(rest / 128);
    out += (rest > 0 ? byte | 0x80 : byte).toString(16).padStart(2, "0");
  } while (rest > 0);
  return out;
};
const derive = (level: number, base: string): string => `13b22309${leb(level)}${base}`;

type G = { nodes: Record<string, Record<string, string>> };

/** Nodes `${tag}0..${tag}levels` created under `actor`: the first under the actor, the others under its derived actors. */
function nodesBy(doc: A.Doc<G>, tag: string, levels: number): A.Doc<G> {
  let d = A.change(doc, (x) => {
    x.nodes[`${tag}0`] = { kind: "file" };
  });
  const stale = A.getHeads(d);
  d = A.change(d, (x) => {
    x.nodes[`${tag}x`] = { kind: "file" };
  });
  for (let i = 1; i <= levels; i++)
    d = A.changeAt(d, stale, (x) => {
      x.nodes[`${tag}${i}`] = { kind: "file" };
    }).newDoc;
  return d;
}

const creator = (doc: A.Doc<G>, id: string): string => {
  const objId = A.getObjectId(doc.nodes[id] as object) as string;
  return objId.slice(objId.indexOf("@") + 1);
};

beforeEach(() => localStorage.clear());

it("COH1a1 mine: every reader gives the same verdict for my actor, its derived actors and a stranger", () => {
  for (let seed = 1; seed <= 10; seed++) {
    const rnd = generator(seed);
    const me = actorOf(rnd);
    const stranger = actorOf(rnd);
    const url = `automerge:coh1a1-${seed}`;
    rememberActor(url, me);
    const mine: Mine = mineOf(url);

    // A G document: my nodes under my actor and its derived ones, a stranger's under theirs.
    const levels = 1 + Math.floor(rnd() * 3);
    let g = nodesBy(A.from<G>({ nodes: {} }, { actor: me }), "m", levels);
    g = A.merge(g, nodesBy(A.clone(g, { actor: stranger }), "s", levels));

    const cases: { actor: string; mineExpected: boolean; node?: string }[] = [];
    for (const id of Object.keys(g.nodes))
      cases.push({ actor: creator(g, id), mineExpected: id.startsWith("m"), node: id });
    for (let k = 0; k < 4; k++) {
      const level = 1 + Math.floor(rnd() * 2 ** 30);
      cases.push({ actor: derive(level, me), mineExpected: true });
      cases.push({ actor: derive(level, stranger), mineExpected: false });
    }
    // The real derived actors are there, at every level made.
    expect(cases.filter((c) => c.node && c.actor !== me && c.mineExpected)).toHaveLength(levels);

    const book = authorBook(undefined, { mine });
    const worker = mineFrom(mine.actors);
    for (const c of cases) {
      const verdicts = {
        owner: mine.has(c.actor),
        worker: worker.has(c.actor),
        personOfMine: personOfMine(mine)(c.actor) === "me",
        authorBook: book(c.actor).mine,
        sessionAuthor: sessionAuthor(
          book,
          { id: "genesis", actor: c.actor, from: 0, to: 0 },
          { mine, genesis: { hash: "genesis", claim: undefined } },
        ).mine,
        ...(c.node ? { isMine: createdByMine(g as unknown as IndexDoc, c.node, mine) } : {}),
      };
      const want = Object.fromEntries(Object.keys(verdicts).map((k) => [k, c.mineExpected]));
      expect(verdicts, `seed ${seed}, actor ${c.actor}`).toEqual(want);
    }
  }
});
