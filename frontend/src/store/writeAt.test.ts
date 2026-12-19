// @vitest-environment node
/**
 * ES1 (plan docs/plans/2026-12-17-es1-changeat-replay.md): `writeAt`, the one way to write as of past heads. The
 * canary pins the library defect it works around (automerge#1270); the properties are the executable model of §3,
 * over random histories, six fixed seeds each.
 */
import { next as A } from "@automerge/automerge";
import { Repo } from "@automerge/automerge-repo";
import fc from "fast-check";
import { describe, expect, it, vi } from "vitest";
import { actorArb, restartedDoc } from "./es1kit";
import { writeAt } from "./writeAt";

// The properties here are CPU-bound and make no timing claim: this timeout only guards against a hang (MR3).
// They take 0.23–0.81 s a seed at rest; Vitest's 5 s default failed them on a loaded CI machine.
vi.setConfig({ testTimeout: 60_000 });
type Doc = { text: string };

const SEEDS = [1, 2, 3, 4, 5, 6];

it("ES1-canary the pinned Automerge still replays a later change in memory on changeAt (automerge#1270; → ES2)", () => {
  // Fixed actors: HIGH typed « X » after the point; the device, LOW, sorts first. When an upgrade fixes #1270 this
  // turns red in that upgrade's own run: ES2 then makes writeAt one plain changeAt.
  const { doc: loaded, point } = restartedDoc();
  const { newDoc } = A.changeAt(loaded, point, (x) => A.splice(x, ["text"], 5, 5, ""));
  expect(A.load<Doc>(A.save(newDoc)).text).toBe("Xbase\n"); // the bytes are right
  expect(newDoc.text).toBe("XXbase\n"); // the memory is not
});

// ---------------------------------------------------------------------------------------------------------------
// Random histories (plan §3, ES1-P1/P2/P4/P5).

/** A splice at a relative place: `frac` of the text, `del` characters out, `ins` in. */
interface Cut {
  frac: number;
  del: number;
  ins: string;
}
const cutArb: fc.Arbitrary<Cut> = fc.record({
  frac: fc.double({ min: 0, max: 1, noNaN: true }),
  del: fc.integer({ min: 0, max: 4 }),
  ins: fc.string({ unit: fc.constantFrom("a", "b", "X", "\n", "é"), maxLength: 4 }),
});
function cutOf(text: string, c: Cut): { at: number; del: number; ins: string } {
  const at = Math.min(text.length, Math.floor(c.frac * (text.length + 1)));
  return { at, del: Math.min(c.del, text.length - at), ins: c.ins };
}

/** One step of the peers: an edit on a replica (never empty), or a replica receiving another's changes. */
type Step = { edit: number; cut: Cut } | { from: number; to: number };
const stepArb = (n: number): fc.Arbitrary<Step> =>
  fc.oneof(
    { weight: 3, arbitrary: fc.record({ edit: fc.nat(n - 1), cut: cutArb }) },
    { weight: 1, arbitrary: fc.record({ from: fc.nat(n - 1), to: fc.nat(n - 1) }) },
  );

type Origin = "load" | "incremental" | "clone" | "cloneRandom" | "merge" | "session";
type Piece = { kind: "splice" | "update"; cut: Cut };

interface History {
  /** Actors of the 2–3 peers, then the device's (all distinct). */
  actors: string[];
  init: string;
  before: Step[];
  /** Which snapshot of the heads taken during `before` is the target. */
  target: number;
  /** The 1–4 changes made after every snapshot. */
  later: { edit: number; cut: Cut }[];
  origin: Origin;
  /** The device types after it is made. */
  own: Cut | undefined;
  pieces: Piece[];
}

const historyArb: fc.Arbitrary<History> = fc.integer({ min: 2, max: 3 }).chain((n) =>
  fc.record({
    actors: fc.uniqueArray(actorArb, { minLength: n + 1, maxLength: n + 1 }),
    init: fc.string({ unit: fc.constantFrom("a", "b", "c", "\n"), minLength: 0, maxLength: 12 }),
    before: fc.array(stepArb(n), { maxLength: 5 }),
    target: fc.nat(),
    later: fc.array(fc.record({ edit: fc.nat(n - 1), cut: cutArb }), {
      minLength: 1,
      maxLength: 4,
    }),
    origin: fc.constantFrom<Origin>(
      "load",
      "incremental",
      "clone",
      "cloneRandom",
      "merge",
      "session",
    ),
    own: fc.option(cutArb, { nil: undefined }),
    pieces: fc.array(fc.record({ kind: fc.constantFrom("splice", "update"), cut: cutArb }), {
      minLength: 1,
      maxLength: 4,
    }),
  }),
);

function edited(doc: A.Doc<Doc>, cut: Cut): A.Doc<Doc> {
  const c = cutOf(doc.text, cut);
  const ins = c.del === 0 && c.ins === "" ? "y" : c.ins;
  return A.change(doc, (d) => A.splice(d, ["text"], c.at, c.del, ins));
}

/** The device's document, the target heads, and the pieces to write there. */
function build(h: History): { device: A.Doc<Doc>; target: A.Heads; pieces: A.ChangeFn<Doc>[] } {
  const peers = h.actors.slice(0, -1);
  const dev = h.actors.at(-1) as string;
  const first = A.from<Doc>({ text: h.init }, { actor: peers[0] as string });
  const replicas = peers.map((actor, i) =>
    i === 0 ? first : A.merge(A.init<Doc>({ actor }), first),
  );
  const snapshots: A.Heads[] = [A.getHeads(first)];
  for (const s of h.before) {
    if ("edit" in s) {
      replicas[s.edit] = edited(replicas[s.edit] as A.Doc<Doc>, s.cut);
      snapshots.push(A.getHeads(replicas[s.edit] as A.Doc<Doc>));
    } else if (s.from !== s.to) {
      replicas[s.to] = A.merge(replicas[s.to] as A.Doc<Doc>, replicas[s.from] as A.Doc<Doc>);
      snapshots.push(A.getHeads(replicas[s.to] as A.Doc<Doc>));
    }
  }
  const target = snapshots[h.target % snapshots.length] as A.Heads;
  for (const l of h.later) replicas[l.edit] = edited(replicas[l.edit] as A.Doc<Doc>, l.cut);
  let full = A.clone(replicas[0] as A.Doc<Doc>);
  for (const r of replicas.slice(1)) full = A.merge(full, r);
  const bytes = A.save(full);
  let device: A.Doc<Doc>;
  switch (h.origin) {
    case "load":
      device = A.load<Doc>(bytes, { actor: dev });
      break;
    case "incremental":
      device = A.loadIncremental(A.init<Doc>({ actor: dev }), bytes);
      break;
    case "clone":
      device = A.clone(full, { actor: dev });
      break;
    case "cloneRandom":
      device = A.clone(full);
      break;
    case "merge":
      device = A.merge(A.init<Doc>({ actor: dev }), full);
      break;
    case "session":
      device = A.merge(replicas[0] as A.Doc<Doc>, full);
      break;
  }
  if (h.own) device = edited(device, h.own);
  const pieces = h.pieces.map(
    (p): A.ChangeFn<Doc> =>
      (d) => {
        const c = cutOf(d.text, p.cut);
        if (p.kind === "splice") A.splice(d, ["text"], c.at, c.del, c.ins);
        else A.updateText(d, ["text"], d.text.slice(0, c.at) + c.ins + d.text.slice(c.at + c.del));
      },
  );
  return { device, target, pieces };
}

describe("ES1-P1 W1: the text in memory after writeAt is the document's", () => {
  for (const seed of SEEDS)
    it(`ES1-P1 memory = view at the heads = load(save), random histories, seed ${seed}`, () => {
      fc.assert(
        fc.property(historyArb, (h) => {
          const { device, target, pieces } = build(h);
          const out = writeAt(device, target, pieces).doc;
          expect(out.text).toBe(A.view(out, A.getHeads(out)).text);
          expect(out.text).toBe(A.load<Doc>(A.save(out)).text);
        }),
        { seed, numRuns: 200 },
      );
    });
});

const decoded = (doc: A.Doc<Doc>, since: A.Heads) =>
  A.getChangesSince(doc, since)
    .map((c) => {
      const d = A.decodeChange(c);
      return {
        hash: d.hash,
        actor: d.actor,
        seq: d.seq,
        deps: [...d.deps].sort(),
        message: d.message,
        time: d.time,
      };
    })
    .sort((a, b) => String(a.hash).localeCompare(String(b.hash)));

describe("ES1-P2 W2: writeAt writes the very changes the library's own chain writes", () => {
  for (const seed of SEEDS)
    it(`ES1-P2 same heads and decoded changes as the chain of changeAt, seed ${seed}`, () => {
      fc.assert(
        fc.property(
          historyArb,
          fc.integer({ min: 1, max: 2_000_000_000 }),
          fc.option(fc.string({ maxLength: 8 }), { nil: undefined }),
          (h, time, message) => {
            const { device, target, pieces } = build(h);
            const twin = A.load<Doc>(A.save(device), { actor: A.getActorId(device) });
            const before = A.getHeads(device);
            const options = message === undefined ? { time } : { time, message };

            const ours = writeAt(device, target, pieces, options);

            let lib = twin;
            let at = target;
            let last: A.Heads | undefined;
            for (const piece of pieces) {
              const made = A.changeAt(lib, at, { ...options }, piece);
              lib = made.newDoc;
              if (made.newHeads) at = last = made.newHeads;
            }
            expect(ours.heads).toEqual(last);
            expect(A.getHeads(ours.doc).sort()).toEqual(A.getHeads(lib).sort());
            expect(decoded(ours.doc, before)).toEqual(decoded(lib, before));
          },
        ),
        { seed, numRuns: 200 },
      );
    });
});

describe("ES1-P4 W3: a piece that throws leaves the document untouched and writable", () => {
  for (const seed of SEEDS)
    it(`ES1-P4 the error propagates; heads, text, actor unchanged; a later change works, seed ${seed}`, () => {
      fc.assert(
        fc.property(historyArb, fc.nat(), fc.boolean(), (h, which, afterEdit) => {
          const { device, target, pieces } = build(h);
          const k = which % pieces.length;
          const boom = new Error(`piece ${k}`);
          const throwing = pieces.map(
            (p, i): A.ChangeFn<Doc> =>
              i !== k
                ? p
                : (d) => {
                    if (afterEdit) p(d);
                    throw boom;
                  },
          );
          const heads = A.getHeads(device);
          const text = device.text;
          const actor = A.getActorId(device);
          expect(() => writeAt(device, target, throwing)).toThrow(boom);
          expect(A.getHeads(device)).toEqual(heads);
          expect(device.text).toBe(text);
          expect(A.getActorId(device)).toBe(actor);
          const next = A.change(device, (d) => A.splice(d, ["text"], 0, 0, "Z"));
          expect(next.text).toBe(`Z${text}`);
          expect(A.load<Doc>(A.save(next)).text).toBe(`Z${text}`);
        }),
        { seed, numRuns: 100 },
      );
    });
});

/** `text` with Automerge's text patches applied (splice and del on ["text", i]). */
function patched(text: string, patches: readonly A.Patch[]): string {
  let out = text;
  for (const p of patches) {
    if (p.path[0] !== "text") continue;
    if (p.action === "put" && p.path.length === 1) out = String(p.value);
    if (p.path.length !== 2) continue;
    const i = p.path[1] as number;
    if (p.action === "splice") out = out.slice(0, i) + p.value + out.slice(i);
    else if (p.action === "del") out = out.slice(0, i) + out.slice(i + (p.length ?? 1));
  }
  return out;
}

describe("ES1-P5 W4: a Repo handle tells its listeners the right patches", () => {
  for (const seed of SEEDS)
    it(`ES1-P5 the change event's patches turn the previous text into the new one, seed ${seed}`, () => {
      const repo = new Repo();
      fc.assert(
        fc.property(historyArb, (h) => {
          const { device, target, pieces } = build(h);
          const handle = repo.import<Doc>(A.save(device));
          handle.update(() => device);
          const before = handle.doc().text;
          const seen: A.Patch[][] = [];
          handle.on("change", (e) => seen.push(e.patches));
          handle.update((d) => writeAt(d, target, pieces).doc);
          const after = handle.doc().text;
          expect(after).toBe(A.load<Doc>(A.save(handle.doc())).text);
          expect(patched(before, seen.flat())).toBe(after);
        }),
        { seed, numRuns: 100 },
      );
    });
});
