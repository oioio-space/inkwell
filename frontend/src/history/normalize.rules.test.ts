// X04b (docs/plans/2026-12-03-x04b-heading-watch.md): the judgment and the write of normalize.ts on plain
// Automerge documents. P1: random concurrent level edits, gossip and device deaths (the rule's node
// simulation, as a property); B1-B3: its cost bound (HW-7), timed only with X04B_BENCH=1.

import { setFlagsFromString } from "node:v8";
import { runInNewContext } from "node:vm";
import { next as A } from "@automerge/automerge";
import fc from "fast-check";
import { describe, expect, it, vi } from "vitest";
import {
  ChangeIndex,
  deleteTargets,
  fixCause,
  fixMessage,
  type HeadingFix,
  judgeHeadings,
} from "./normalize";
import { type HDoc, parseAction } from "./types";

const TEXT = ["text"];
const HEADING = 6; // where the heading line of the documents below starts
const BENCH = process.env.X04B_BENCH === "1";

/** Op ids of the marker run opening the line at `from`. */
function run(doc: A.Doc<HDoc>, from = HEADING): string[] {
  const t = doc.text;
  const out: string[] = [];
  for (let i = from; t[i] === "="; i++) out.push(A.getCursor(doc, TEXT, i));
  return t[from + out.length] === " " ? out : [];
}
const level = (t: string) => (/^=*/.exec(t.split("\n")[1] ?? "") as RegExpExecArray)[0].length;
const actorOf = (op: string) => op.slice(op.indexOf("@") + 1);

/** A device that runs the fix: judges the state and writes the correction it calls for. */
function fix(doc: A.Doc<HDoc>, index: ChangeIndex): A.Doc<HDoc> {
  const f = judgeHeadings(doc, index);
  return f ? A.change(doc, { message: fixMessage(f) }, (d) => deleteTargets(d, f.targets)) : doc;
}

describe("X04b the fix's label (HW-4)", () => {
  it("X04b-T12 HW-4 fixCause reads whose level was kept from a fix's label, and nothing from any other form", () => {
    const kept = { change: "ab12", actor: "0000" };
    const label = parseAction(
      fixMessage({ targets: [], causes: [{ kept, lost: ["cd34"] }] }),
    )?.label;
    expect(fixCause(label as string)).toEqual(kept);
    for (const other of [
      "Heading level made consistent",
      "{",
      "[]",
      "{}",
      '[{"kept":{"actor":1,"change":"x"}}]',
      '[{"kept":{"actor":"a"}}]',
      '[{"lost":[]}]',
      "null",
    ])
      expect(fixCause(other), other).toBeUndefined();
  });
});

describe("X04b the change index whatever order it is fed in (HW-7)", () => {
  it("X04b-T14 HW-7 changes received in reverse order, and documents that do not extend each other: each op's writer and each change's past read right", () => {
    const base = A.from({ text: "intro\n= Titre\n" }, { actor: "0a01" }) as A.Doc<HDoc>;
    const raise = (d: A.Doc<HDoc>) => A.change(d, (x) => A.splice(x, TEXT, HEADING, 0, "="));
    const a = raise(raise(A.clone(base, { actor: "11aa" })));
    const b = raise(A.clone(base, { actor: "33aa" }));
    // A receives B's changes in reverse order: Automerge holds a change until its deps arrive.
    const binsA = A.getChanges(base, a).toReversed();
    const merged = A.applyChanges(A.clone(b), binsA)[0];
    const meta = (d: A.Doc<HDoc>) => new Map(A.getChangesMetaSince(d, []).map((m) => [m.hash, m]));
    const all = meta(merged);
    const [a1, a2] = A.getChanges(base, a).map((c) => all.get(A.decodeChange(c).hash));
    const [b1] = A.getChanges(base, b).map((c) => all.get(A.decodeChange(c).hash));
    const base0 = all.get(A.getHeads(base)[0] as string);
    if (!a1 || !a2 || !b1 || !base0) throw new Error("precondition: every change is in the merge");
    // The index first sees B's side alone, then A's alone (neither extends the other), then the merge.
    const index = new ChangeIndex();
    index.cover(b);
    index.cover(a);
    index.cover(merged);
    for (const [x, y, past] of [
      [base0, a2, true],
      [a1, a2, true],
      [base0, b1, true],
      [a1, b1, false],
      [b1, a2, false],
      [a2, a1, false],
    ] as const)
      expect(index.inPast(x, y), `${x.actor}:${x.seq} in ${y.actor}:${y.seq}`).toBe(past);
    for (let i = 0; i < 4; i++) {
      const op = A.getCursor(merged, TEXT, HEADING + i);
      const w = index.writerOf(op);
      const [counter, actor] = op.split("@");
      expect(w?.actor, op).toBe(actor);
      expect(Number(counter)).toBeGreaterThanOrEqual(w?.startOp ?? Number.NaN);
      expect(Number(counter)).toBeLessThanOrEqual(w?.maxOp ?? Number.NaN);
    }
    // And the judgment: A (11aa) keeps its two levels over B's.
    const f = judgeHeadings(merged, index);
    expect(f?.causes[0]?.kept.actor).toBe("11aa");
    expect(f?.targets).toHaveLength(1);
  });
});

describe("X04b the judgment on random histories (HW-2, HW-3, HW-5)", () => {
  it("X04b-P1 HW-5 the shipped judgment on random concurrent level edits, bundlings, orders, forks, hand deletions and device deaths: same text, no conflict, quiet within three rounds, the smallest raw actor's characters kept", () => {
    fc.assert(
      fc.property(fc.gen(), (g) => {
        const pick = (n: number) => g(fc.nat, { max: n - 1 });
        const base = A.from(
          { text: `intro\n${"=".repeat(1 + pick(3))} Titre\ncorps\n` },
          { actor: "0a01" },
        ) as A.Doc<HDoc>;
        const baseOps = run(base);
        const names = ["11aa", "33aa", "55aa", "77aa"].slice(0, 2 + pick(3));
        const sideOps: string[][] = [];
        const sides: number[] = [];
        // The marker characters people deleted by hand (on any device). Their run may keep a level its own
        // writer wrote with other characters (HW-2 b, T7), and two of them may take every marker away.
        const gone = new Set<string>();
        const docs = names.map((n) => {
          let x = A.clone(base, { actor: n });
          const k = pick(4);
          for (let j = 0; j < k; j++) x = A.change(x, (d) => A.splice(d, TEXT, HEADING, 0, "="));
          if (pick(4) === 0 && level(x.text) > 1) {
            gone.add(A.getCursor(x, TEXT, HEADING));
            x = A.change(x, (d) => A.splice(d, TEXT, HEADING, 1, ""));
          }
          if (pick(3) === 0) x = A.change(x, (d) => A.splice(d, TEXT, d.text.length, 0, "z"));
          if (k > 0 && pick(3) === 0) {
            // A fork of this device: an edit integrated at the old heads, under a derived actor.
            x = A.changeAt(x, A.getHeads(base), (d) => A.splice(d, TEXT, HEADING, 0, "==")).newDoc;
          }
          sides.push(level(x.text));
          sideOps.push(run(x).filter((o) => !baseOps.includes(o)));
          return x;
        });
        const indexes = docs.map(() => new ChangeIndex());
        const dead = new Set<number>();
        for (let s = 0; s < 12; s++) {
          const i = pick(docs.length);
          const j = pick(docs.length);
          if (i === j || dead.has(j)) continue;
          const merged = A.merge(docs[j] as A.Doc<HDoc>, docs[i] as A.Doc<HDoc>);
          if (pick(6) === 0) {
            // A device without the fix, whose person may delete marker characters by hand.
            docs[j] = merged;
            const l = level(merged.text);
            if (pick(2) === 0 && l > 1) {
              const at = HEADING + pick(l);
              gone.add(A.getCursor(merged, TEXT, at));
              docs[j] = A.change(merged, (d) => A.splice(d, TEXT, at, 1, ""));
            }
          } else docs[j] = fix(merged, indexes[j] as ChangeIndex);
          if (pick(5) === 0)
            docs[j] = A.change(docs[j] as A.Doc<HDoc>, (d) =>
              A.splice(d, TEXT, d.text.length, 0, "y"),
            );
          if (pick(10) === 0) dead.add(i);
        }
        // The live devices open the document and sync until quiet; a dead one's last state went to whoever got it.
        const live = docs.map((_, i) => i).filter((i) => !dead.has(i));
        let rounds = 0;
        for (let wrote = true; wrote && rounds < 10; ) {
          wrote = false;
          rounds++;
          for (const j of live)
            for (const i of live) {
              // With itself: what the device's attach scan judges (HW-6), its only judgment when alone.
              const m =
                i === j
                  ? (docs[j] as A.Doc<HDoc>)
                  : A.merge(docs[j] as A.Doc<HDoc>, docs[i] as A.Doc<HDoc>);
              const f = fix(m, indexes[j] as ChangeIndex);
              if (A.getHeads(f).join() !== A.getHeads(m).join()) wrote = true;
              docs[j] = f;
            }
        }
        const texts = live.map((i) => (docs[i] as A.Doc<HDoc>).text);
        const fin = docs[live[0] as number] as A.Doc<HDoc>;
        expect(new Set(texts).size, "same text").toBe(1);
        expect(judgeHeadings(fin, new ChangeIndex()), "no conflict").toBeUndefined();
        expect(rounds, "quiet within three rounds").toBeLessThanOrEqual(3);
        expect(level(fin.text)).toBeLessThanOrEqual(Math.max(...sides, 1));
        if (gone.size === 0) expect(level(fin.text)).toBeGreaterThanOrEqual(1);
        // The smallest raw actor among the sides that reached the state keeps all its characters that
        // no person deleted, and, when no one deleted any, only the base's and its own remain.
        const reached = new Set(A.getChangesMetaSince(fin, []).map((m) => m.actor));
        const inState = sideOps.flat().filter((o) => reached.has(actorOf(o)));
        const smallest = inState.map(actorOf).sort()[0];
        const got = run(fin);
        const mine = inState.filter((o) => actorOf(o) === smallest && !gone.has(o));
        expect(
          mine.every((o) => got.includes(o)),
          "all the smallest's characters",
        ).toBe(true);
        if (gone.size === 0)
          expect(
            got.every((o) => baseOps.includes(o) || actorOf(o) === smallest),
            "only them",
          ).toBe(true);
      }),
      { numRuns: 1000 },
    );
  }, 120_000);
});

/** A document of `changes` changes typed one character at a time by `actor`, opening with `head`. */
function long(changes: number, head: string, actor = "0a01"): A.Doc<HDoc> {
  let d = A.from({ text: head }, { actor }) as A.Doc<HDoc>;
  for (let i = 1; i < changes; i++)
    d = A.change(d, (x) => A.splice(x, TEXT, x.text.length, 0, i % 50 === 0 ? "\n" : "x"));
  return d;
}

/** `n` devices each inserting `=` at `at` concurrently in `doc`: their changes, applied at once. */
function concurrentRaises(doc: A.Doc<HDoc>, n: number, at = HEADING): A.Doc<HDoc> {
  const bins: Uint8Array[] = [];
  for (let i = 0; i < n; i++) {
    const x = A.change(A.clone(doc, { actor: (0x1000 + i).toString(16) }), (d) =>
      A.splice(d, TEXT, at, 0, "="),
    );
    bins.push(A.getLastLocalChange(x) as Uint8Array);
  }
  return A.applyChanges(A.clone(doc), bins)[0];
}

/**
 * 200 level-1 headings: the first 100 written by 0a01 in one change, the next 100 each by an author of its
 * own; then 20 000 changes typed by 0b02; then each heading raised by a person of its own, one after the
 * other, each raise followed by 20 typed changes. No conflict.
 */
function raisedOneAfterAnother(): A.Doc<HDoc> {
  const line = (i: number) => `= H${i}\n`;
  let d = A.from(
    { text: Array.from({ length: 100 }, (_, i) => line(i)).join("") },
    { actor: "0a01" },
  ) as A.Doc<HDoc>;
  const as = (actor: string) => {
    // A clone is a new document in Automerge's memory: the one left behind is freed at once.
    const next = A.clone(d, { actor });
    A.free(d);
    d = next;
  };
  for (let h = 100; h < 200; h++) {
    as((0x2000 + h).toString(16));
    d = A.change(d, (x) => A.splice(x, TEXT, x.text.length, 0, line(h)));
  }
  as("0b02");
  for (let i = 0; i < 20_000; i++)
    d = A.change(d, (x) => A.splice(x, TEXT, x.text.length, 0, i % 50 === 0 ? "\n" : "x"));
  for (let h = 0; h < 200; h++) {
    as((0x1000 + h).toString(16));
    const at = d.text.split("\n").slice(0, h).join("\n").length + (h === 0 ? 0 : 1);
    d = A.change(d, (x) => A.splice(x, TEXT, at, 0, "="));
    for (let k = 0; k < 20; k++) d = A.change(d, (x) => A.splice(x, TEXT, x.text.length, 0, "y"));
  }
  return d;
}

/** A full collection, so a heap reading counts what is held, not garbage not yet collected. */
const collect: () => void = (() => {
  setFlagsFromString("--expose-gc");
  return runInNewContext("gc");
})();

/** Heap held, after a full collection, by what `fn` returns while it is still referenced. */
function heldBytes(fn: () => unknown): number {
  collect();
  const before = process.memoryUsage().heapUsed;
  const kept = fn();
  collect();
  const held = process.memoryUsage().heapUsed - before;
  void kept;
  return held;
}

/** Median of five timings of `fn`, each on a fresh index. */
function median5(fn: () => unknown): number {
  const ms: number[] = [];
  for (let i = 0; i < 5; i++) {
    const t = performance.now();
    fn();
    ms.push(performance.now() - t);
  }
  return ms.sort((a, b) => a - b)[2] as number;
}

describe("X04b the cost bound (HW-7)", () => {
  it.runIf(BENCH)(
    "X04b-B1 HW-7 20000 changes with two writers in conflict: index and judgment within 500 ms",
    () => {
      const doc = concurrentRaises(long(19_998, "intro\n= Titre\n"), 2);
      expect(A.getChangesMetaSince(doc, []).length).toBe(20_000);
      let f: HeadingFix | undefined;
      const ms = median5(() => {
        f = judgeHeadings(doc, new ChangeIndex());
      });
      expect(f?.targets).toHaveLength(1);
      expect(ms).toBeLessThanOrEqual(500);
      // The attach scan (a fresh index) of 200 headings each raised later by another person after
      // 20 000 typed changes, half of the headings written in one change, half each by an author of
      // its own (no author shared along a walk): within 500 ms, and the index it keeps within 64 MB.
      const many = raisedOneAfterAnother();
      expect(A.getChangesMetaSince(many, []).length).toBeGreaterThanOrEqual(24_000);
      let g: HeadingFix | undefined = { targets: [], causes: [] };
      const scan = median5(() => {
        g = judgeHeadings(many, new ChangeIndex());
      });
      const held = heldBytes(() => {
        const index = new ChangeIndex();
        judgeHeadings(many, index);
        return index;
      });
      expect(g).toBeUndefined();
      expect(scan).toBeLessThanOrEqual(500);
      expect(held).toBeLessThanOrEqual(64 * 1024 * 1024);
      A.free(many);
    },
    120_000,
  );

  it.runIf(BENCH)(
    "X04b-B2 HW-7 a 1000-change run and 64 forks over 20000 changes, beyond the caps: each within 500 ms and 64 MB",
    () => {
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      // A run of 1000 characters from 1000 concurrent changes (beyond 64 characters).
      const wide = concurrentRaises(long(19_000, "intro\n= Titre\n"), 1000);
      // A run of 64 characters from 64 concurrent changes (within 64 characters, beyond 16 writers).
      const forks = concurrentRaises(long(19_936, "intro\nx Titre\n"), 64);
      const fixedForks = A.change(forks, (d) => A.splice(d, TEXT, HEADING + 64, 1, " "));
      for (const doc of [wide, fixedForks]) {
        expect(A.getChangesMetaSince(doc, []).length).toBeGreaterThanOrEqual(20_000);
        let f: HeadingFix | undefined;
        const ms = median5(() => {
          f = judgeHeadings(doc, new ChangeIndex());
        });
        expect(f, "not judged").toBeUndefined();
        expect(ms).toBeLessThanOrEqual(500);
        // Heap growth of one judgment, from a collected heap (earlier tests' and the timed runs'
        // garbage is not this judgment's), and what its index keeps once collected. Measured 62 MB
        // (2026-12-03), almost all Automerge's change-metadata conversion: an Automerge bump may cross
        // the 64 MB bound; find what grew, never raise the bound to pass.
        collect();
        const heap = process.memoryUsage().heapUsed;
        const index = new ChangeIndex();
        judgeHeadings(doc, index);
        const grown = process.memoryUsage().heapUsed - heap;
        collect();
        const held = process.memoryUsage().heapUsed - heap;
        expect(index.warned, "the index is still referenced").toBe(true);
        expect(grown, "one judgment").toBeLessThanOrEqual(64 * 1024 * 1024);
        expect(held, "its index, collected").toBeLessThanOrEqual(64 * 1024 * 1024);
      }
      expect(warn).toHaveBeenCalled();
    },
    120_000,
  );

  it.runIf(BENCH)(
    "X04b-B3 HW-7 a 1 MB document with two writers in conflict: two views and the judgment within 500 ms",
    () => {
      const body = `${"x".repeat(99)}\n`.repeat(10_000);
      const doc = concurrentRaises(A.from({ text: `intro\n= Titre\n${body}` }) as A.Doc<HDoc>, 2);
      expect(doc.text.length).toBeGreaterThan(1_000_000);
      let f: HeadingFix | undefined;
      const ms = median5(() => {
        f = judgeHeadings(doc, new ChangeIndex());
      });
      expect(f?.targets).toHaveLength(1);
      expect(ms).toBeLessThanOrEqual(500);
    },
    120_000,
  );
});
