// X04b (docs/plans/2026-12-03-x04b-heading-watch.md, rules HW-1..HW-7): the X-04 heading correction through the
// watch, on real DocHandles and real Automerge, no mock. Only what `main` exported before X04b is used
// (`watchHeadings`), so every test that main failed fails there by assertion, not by a missing name.
import { next as A } from "@automerge/automerge";
import { type DocHandle, Repo } from "@automerge/automerge-repo";
import { afterEach, describe, expect, it, vi } from "vitest";
import { watchHeadings } from "./normalize";
import { type HDoc, parseAction } from "./types";

const BASE = "intro\n= Titre\ncorps\n";
/** Where the heading line of BASE starts. */
const AT = 6;
const TEXT = ["text"];
const fixed = (level: number, title = "Titre") => `intro\n${"=".repeat(level)} ${title}\ncorps\n`;

const repo = new Repo({});
const stops: (() => void)[] = [];
afterEach(() => {
  for (const stop of stops.splice(0)) stop();
  vi.restoreAllMocks();
});

/**
 * The document every device starts from, written by a device of its own. Automerge stamps a change with the wall
 * clock, so two `A.from` calls a second apart are two different seq-1 changes of 0a01 that refuse to merge
 * (« duplicate seq 1 »): the first call per text is saved and every call loads those bytes, so all bases are one change.
 */
const bases = new Map<string, Uint8Array>();
const base = (text = BASE): A.Doc<HDoc> => {
  let bytes = bases.get(text);
  if (!bytes) {
    bytes = A.save(A.from({ text }, { actor: "0a01" }));
    bases.set(text, bytes);
  }
  return A.load<HDoc>(bytes, { actor: "0a01" });
};

/** A device: a handle on its own copy of `from`, writing as `actor`; `watch` false: a device without the fix. */
function device(actor: string, from: A.Doc<HDoc>, watch = true): DocHandle<HDoc> {
  const h = repo.import<HDoc>(A.save(from));
  h.update((d) => A.clone(d, { actor }));
  if (watch) stops.push(watchHeadings(h));
  return h;
}

const insert = (h: DocHandle<HDoc>, at: number, s: string) =>
  h.change((d) => A.splice(d, TEXT, at, 0, s));
/** Raises the heading starting at `at` by `n` levels, in one change. */
const raise = (h: DocHandle<HDoc>, n = 1, at = AT) => insert(h, at, "=".repeat(n));
/** `to` receives everything `from` has, in one sync. */
const pull = (to: DocHandle<HDoc>, from: DocHandle<HDoc> | A.Doc<HDoc>) => {
  const doc = "doc" in from && typeof from.doc === "function" ? from.doc() : (from as A.Doc<HDoc>);
  to.update((d) => A.merge(d, doc));
};
/** `to` receives the changes of `from` it lacks one sync per change, in causal order. */
function pullEach(to: DocHandle<HDoc>, from: DocHandle<HDoc>): void {
  const have = new Set(A.getChangesMetaSince(to.doc(), []).map((m) => m.hash));
  for (const bin of A.getAllChanges(from.doc())) {
    if (have.has(A.decodeChange(bin).hash)) continue;
    to.update((d) => A.applyChanges(d, [bin])[0]);
  }
}
const heads = (h: DocHandle<HDoc>) => A.getHeads(h.doc()).sort().join();
const fixesOf = (h: DocHandle<HDoc>) =>
  A.getChangesMetaSince(h.doc(), []).filter((m) => parseAction(m.message)?.kind === "fix");
/** Op ids of the marker run opening line `n`. */
function runOps(doc: A.Doc<HDoc>, n = 1): string[] {
  const t = doc.text;
  let from = 0;
  for (let i = 0; i < n; i++) from = t.indexOf("\n", from) + 1;
  const out: string[] = [];
  for (let i = from; t[i] === "=" || t[i] === "#"; i++) out.push(A.getCursor(doc, TEXT, i));
  return out;
}
/** Op ids of the characters `h` inserted in its last change at `[at, at + n)`. */
const opsAt = (h: DocHandle<HDoc>, at: number, n: number) =>
  Array.from({ length: n }, (_, i) => A.getCursor(h.doc(), TEXT, at + i));

/** Syncs every pair until a round changes nothing; returns the number of rounds that wrote or moved. */
function settle(...hs: DocHandle<HDoc>[]): number {
  for (let round = 1; round <= 8; round++) {
    const before = hs.map(heads).join("|");
    for (const a of hs) for (const b of hs) if (a !== b) pull(a, b);
    const after = hs.map(heads);
    if (after.join("|") === before && after.every((x) => x === after[0])) return round - 1;
  }
  throw new Error("the devices never went quiet");
}

describe("X04b the X-04 heading correction runs and converges (HW-1..HW-6)", () => {
  it("X04b-S1 automerge-repo 2.5.6 emits source change for a local change and for a merge alike", () => {
    // One base for both: two `base()` calls a second apart are two different changes of seq 1 by 0a01,
    // which Automerge refuses to merge (« duplicate seq 1 found for actor 0a01 »).
    const b0 = base();
    const a = device("11aa", b0, false);
    const b = device("33aa", b0, false);
    const sources: string[] = [];
    a.on("change", ({ patchInfo }) => sources.push(patchInfo.source));
    raise(a);
    raise(b, 2);
    pull(a, b);
    expect(sources).toEqual(["change", "change"]);
  });

  it("X04b-T1 HW-3 HW-5 two people change one heading's level at once: same text, the smaller raw actor's level, same deleted op set, unchanged by two more sync rounds", () => {
    const b0 = base();
    const a = device("11aa", b0);
    const b = device("33aa", b0);
    raise(a, 1);
    raise(b, 2);
    const conflict = A.merge(A.clone(a.doc()), b.doc());
    expect(conflict.text, "precondition: the merge alone gives a level no one wrote").toBe(
      fixed(4),
    );
    const da = a.doc();
    const db = b.doc();
    pull(a, db);
    pull(b, da);
    // Each device judged the merge on its own: the same text, the level of A (11aa < 33aa).
    expect(a.doc().text).toBe(fixed(2));
    expect(b.doc().text).toBe(fixed(2));
    const deleted = (h: DocHandle<HDoc>) =>
      runOps(conflict).filter((o) => !runOps(h.doc()).includes(o));
    expect(deleted(a)).toEqual(deleted(b));
    expect(deleted(a)).toEqual(runOps(db).filter((o) => o.endsWith("@33aa")));
    expect(fixesOf(a)).toHaveLength(1);
    expect(fixesOf(b)).toHaveLength(1);
    pull(a, b);
    pull(b, a);
    const h = heads(a);
    expect(heads(b)).toBe(h);
    pull(a, b);
    pull(b, a);
    pull(a, b);
    pull(b, a);
    expect([heads(a), heads(b)]).toEqual([h, h]);
    expect(a.doc().text).toBe(fixed(2));
  });

  it("X04b-T2 HW-2 HW-5 typing a level, two people raising it one after the other, and the fix's own event write nothing", () => {
    // One person types a level, one key per change.
    const a = device("11aa", base());
    raise(a);
    raise(a);
    expect(a.doc().text).toBe(fixed(3));
    expect(fixesOf(a)).toHaveLength(0);
    // Two people, one after the other.
    const b = device("33aa", base());
    pull(b, a);
    raise(b);
    pull(a, b);
    expect(a.doc().text).toBe(fixed(4));
    expect([fixesOf(a), fixesOf(b)]).toEqual([[], []]);
    // The fix's own event: A types two keys, B raises by three at once; A's one fix keeps the base and A's.
    const c = device("11aa", base());
    const d = device("33aa", base());
    raise(c);
    raise(c);
    raise(d, 3);
    let events = 0;
    c.on("change", () => events++);
    pull(c, d);
    expect(c.doc().text).toBe(fixed(3));
    expect(events, "the merge, then the fix: nothing after").toBe(2);
    expect(fixesOf(c)).toHaveLength(1);
    // The base is two changes back, through a direct child of it that wrote no marker (HW-7's Lamport
    // bound): still in the past of A's raise, so A's one fix keeps the base's character with A's.
    const b0 = base();
    const n = device("22aa", b0, false);
    insert(n, BASE.length, "plus\n"); // the base's direct child: startOp = the base's maxOp + 1
    const e = device("11aa", b0);
    const f = device("33aa", b0, false);
    pull(e, n);
    raise(e);
    raise(f, 3);
    pull(e, f);
    expect(e.doc().text).toBe(`${fixed(2)}plus\n`);
    expect(fixesOf(e)).toHaveLength(1);
  });

  it("X04b-T2b HW-3 a fork of this device is corrected to one level", () => {
    const b0 = base();
    const a = device("33aa", b0);
    raise(a);
    // An outside edit integrated at the old heads while A typed: Automerge writes it under a derived actor.
    a.update((d) => A.changeAt(d, A.getHeads(b0), (x) => A.splice(x, TEXT, AT, 0, "==")).newDoc);
    const actors = new Set(A.getChangesMetaSince(a.doc(), []).map((m) => m.actor));
    expect(
      [...actors].some((x) => x.startsWith("13b22309")),
      "precondition: a fork",
    ).toBe(true);
    // The derived actor (13b22309…) is smaller than 33aa: the fork's level is kept.
    expect(a.doc().text).toBe(fixed(3));
    expect(fixesOf(a)).toHaveLength(1);
  });

  it("X04b-T3 HW-5 three devices receiving the edits one at a time or bundled, in every order, end on the same text", () => {
    const orders = [
      [0, 1, 2],
      [0, 2, 1],
      [1, 0, 2],
      [1, 2, 0],
      [2, 0, 1],
      [2, 1, 0],
    ];
    for (const bundled of [false, true]) {
      for (const order of orders) {
        const b0 = base();
        const ds = ["11aa", "33aa", "55aa"].map((x) => device(x, b0));
        ds.forEach((d, i) => {
          raise(d, i + 1);
        });
        const raw = ds.map((d) => d.doc());
        for (const i of order) {
          const to = ds[i] as DocHandle<HDoc>;
          const others = order.filter((j) => j !== i).map((j) => raw[j] as A.Doc<HDoc>);
          if (bundled)
            pull(to, A.merge(A.clone(others[0] as A.Doc<HDoc>), others[1] as A.Doc<HDoc>));
          else for (const o of others) pull(to, o);
        }
        const rounds = settle(...ds);
        const texts = ds.map((d) => d.doc().text);
        expect(texts, `bundled ${bundled}, order ${order}`).toEqual([fixed(2), fixed(2), fixed(2)]);
        expect(rounds).toBeLessThanOrEqual(3);
      }
    }
  });

  it("X04b-T3b HW-5 a third device with the smallest actor receiving the edits one at a time ends on the same text", () => {
    const b0 = base();
    const a = device("11aa", b0);
    const b = device("33aa", b0);
    const c = device("05aa", b0);
    raise(a, 2);
    raise(b, 1);
    pullEach(c, a);
    pullEach(c, b);
    expect(c.doc().text).toBe(fixed(3));
    settle(a, b, c);
    expect([a, b, c].map((h) => h.doc().text)).toEqual([fixed(3), fixed(3), fixed(3)]);
  });

  it("X04b-T3c HW-3 an unrelated smaller-actor change bundled with the edit does not change the result", () => {
    const b0 = base();
    const a = device("11aa", b0);
    const b = device("33aa", b0);
    const z = device("05aa", b0, false);
    raise(a, 1);
    raise(b, 2);
    insert(z, BASE.length, "plus\n");
    pull(z, b); // z carries B's edit with its own typing
    pull(a, z);
    expect(a.doc().text).toBe(`${fixed(2)}plus\n`);
    settle(a, b, z);
    expect(b.doc().text).toBe(`${fixed(2)}plus\n`);
  });

  it("X04b-T3d HW-5 B types after receiving A's edit; A receives B's edit and the typing in one sync: corrected", () => {
    for (const bHasFix of [false, true]) {
      const b0 = base();
      const a = device("11aa", b0);
      const b = device("33aa", b0, bHasFix);
      raise(a, 1);
      raise(b, 2);
      pull(b, a);
      insert(b, b.doc().text.length, "suite");
      pull(a, b);
      expect(a.doc().text, `B with the fix: ${bHasFix}`).toBe(`${fixed(2)}suite`);
      settle(a, b);
      expect(b.doc().text).toBe(`${fixed(2)}suite`);
    }
  });

  it("X04b-T3e HW-3 the repeat: one fix deletes the side concurrent with the winner, then the larger of two raises built on it", () => {
    const b0 = base();
    const w = device("11aa", b0);
    const z = device("77aa", b0, false);
    raise(w);
    raise(z);
    const p = device("33aa", b0, false);
    const q = device("55aa", b0, false);
    pull(p, w);
    pull(q, w);
    raise(p);
    raise(q);
    // W receives Z, P and Q in one sync.
    pull(z, p);
    pull(z, q);
    expect(z.doc().text, "precondition: no device judged").toBe(fixed(5));
    pull(w, z);
    // Z goes (concurrent with W), then Q (larger than P): base, W and P remain.
    expect(w.doc().text).toBe(fixed(3));
    expect(fixesOf(w)).toHaveLength(1);
    expect(runOps(w.doc())).toEqual(
      runOps(p.doc()).filter((o) => !o.endsWith("@55aa") && !o.endsWith("@77aa")),
    );
  });

  it("X04b-T3f HW-3 a raise built on the winner's change, concurrent with the winner's later typing elsewhere, is kept", () => {
    const b0 = base();
    const a = device("11aa", b0);
    const b = device("33aa", b0, false);
    const c = device("55aa", b0, false);
    raise(a);
    raise(b);
    pull(c, a);
    raise(c); // built on A's raise
    insert(a, a.doc().text.length, "fin"); // A types elsewhere, concurrently with C
    pull(b, c);
    pull(a, b);
    // B goes; C's raise, built on A's, stays.
    expect(a.doc().text).toBe(`${fixed(3)}fin`);
  });

  it("X04b-T3g HW-2 a run a person raised on a device without the fix is a level someone wrote: untouched", () => {
    const b0 = base();
    const a = device("11aa", b0);
    const b = device("33aa", b0, false);
    const c = device("55aa", b0, false);
    raise(a);
    raise(b);
    pull(c, A.merge(A.clone(a.doc()), b.doc()));
    raise(c); // C, without the fix, made `===` into `====`
    pull(a, c);
    expect(a.doc().text).toBe(fixed(4));
    expect(fixesOf(a)).toHaveLength(0);
  });

  it("X04b-T4 HW-4 a write queued by an earlier listener before the heading does not move the deletions", () => {
    const b0 = base();
    const a = repo.import<HDoc>(A.save(b0));
    a.update((d) => A.clone(d, { actor: "11aa" }));
    let once = false;
    a.on("change", () => {
      if (once) return;
      once = true;
      a.change((d) => A.splice(d, TEXT, 0, 0, "XYZ")); // queued: runs after every listener
    });
    stops.push(watchHeadings(a));
    const b = device("33aa", b0);
    raise(b, 2);
    once = true;
    raise(a, 1);
    once = false;
    pull(a, b);
    expect(a.doc().text).toBe(`XYZ${fixed(2)}`);
  });

  it("X04b-T4b HW-4 targets already deleted by a queued write: no change written", () => {
    const b0 = base();
    const a = repo.import<HDoc>(A.save(b0));
    a.update((d) => A.clone(d, { actor: "11aa" }));
    const b = device("33aa", b0);
    raise(b, 2);
    const targets = opsAt(b, AT, 2);
    let armed = false;
    a.on("change", () => {
      if (!armed) return;
      armed = false;
      // B's two characters go before the fix runs.
      a.change((d) => {
        for (const op of targets) A.splice(d, TEXT, A.getCursorPosition(d, TEXT, op), 1, "");
      });
    });
    stops.push(watchHeadings(a));
    raise(a, 1);
    armed = true;
    pull(a, b);
    expect(a.doc().text).toBe(fixed(2));
    expect(fixesOf(a)).toHaveLength(0);
  });

  it("X04b-T4c HW-2 a key typed in the title concurrently does not stop the correction", () => {
    const b0 = base();
    const a = device("11aa", b0);
    const b = device("33aa", b0);
    raise(a, 1);
    raise(b, 2);
    insert(b, AT + 9, "s"); // B types in the title: `=== Titres`
    pull(a, b);
    expect(a.doc().text).toBe(fixed(2, "Titres"));
  });

  it("X04b-T4d HW-2 two headings with one title: only the run in conflict is touched", () => {
    const text = "intro\n= Titre\ncorps\n= Titre\nfin\n";
    const second = text.indexOf("= Titre", AT + 1);
    const b0 = base(text);
    const a = device("11aa", b0);
    const b = device("33aa", b0);
    raise(a, 1);
    raise(b, 1, second + 1); // only B raises the second heading
    raise(b, 2);
    pull(a, b);
    expect(a.doc().text).toBe("intro\n== Titre\ncorps\n== Titre\nfin\n");
  });

  it("X04b-T4e HW-4 a queued write deleting a target and the line's newline: only the remaining targets go, neighbours intact", () => {
    const b0 = base();
    const a = repo.import<HDoc>(A.save(b0));
    a.update((d) => A.clone(d, { actor: "11aa" }));
    const b = device("33aa", b0);
    raise(b, 2);
    const [first] = opsAt(b, AT, 2);
    let armed = false;
    a.on("change", () => {
      if (!armed) return;
      armed = false;
      a.change((d) => {
        A.splice(d, TEXT, A.getCursorPosition(d, TEXT, first as string), 1, "");
        A.splice(d, TEXT, AT - 1, 1, ""); // the newline before the heading
      });
    });
    stops.push(watchHeadings(a));
    raise(a, 1);
    armed = true;
    pull(a, b);
    // B's other character goes; the base's and A's stay, and so does every neighbour.
    expect(a.doc().text).toBe("intro== Titre\ncorps\n");
  });

  it("X04b-T5 HW-1 a load into a document without text and an attach on it write nothing and throw nothing", () => {
    const error = vi.spyOn(console, "error");
    const h = repo.import<HDoc>(A.save(A.from({ meta: {} }, { actor: "0a02" })));
    const before = heads(h);
    stops.push(watchHeadings(h));
    h.update((d) => A.merge(d, A.from({ meta: { claimedAt: 1 } }) as unknown as A.Doc<HDoc>));
    expect(error).not.toHaveBeenCalled();
    expect(
      A.getChangesMetaSince(h.doc(), []).filter((m) => m.actor === A.getActorId(h.doc())),
    ).toEqual([]);
    expect(heads(h)).not.toBe(before); // the load arrived
  });

  it("X04b-T5b HW-1 a throwing write is reported and a later listener still runs", () => {
    const b0 = base();
    const a = device("11aa", b0);
    const b = device("33aa", b0);
    let later = 0;
    a.on("change", () => later++);
    raise(a, 1);
    raise(b, 2);
    const error = vi.spyOn(console, "error").mockImplementation(() => {});
    vi.spyOn(a, "change").mockImplementation(() => {
      throw new Error("refused");
    });
    later = 0;
    pull(a, b);
    expect(later, "the later listener ran").toBe(1);
    expect(error).toHaveBeenCalledTimes(1);
    expect(String(error.mock.calls[0])).toContain(a.url);
  });

  it("X04b-T7 HW-2 a run fixed by hand to exactly one writer's length, and two people lowering by deletion, are untouched", () => {
    // A and B each make it level 2; a device without the fix sees `===` and deletes the base character.
    const b0 = base();
    const a = device("11aa", b0);
    const b = device("33aa", b0, false);
    raise(a);
    raise(b);
    const legacy = device("55aa", b0, false);
    pull(legacy, A.merge(A.clone(a.doc()), b.doc()));
    const ops = runOps(legacy.doc());
    const baseOp = ops.find((o) => o.endsWith("@0a01")) as string;
    legacy.change((d) => A.splice(d, TEXT, A.getCursorPosition(d, TEXT, baseOp), 1, ""));
    expect(
      new Set(runOps(legacy.doc()).map((o) => o.split("@")[1])),
      "precondition: mixed",
    ).toEqual(new Set(["11aa", "33aa"]));
    pull(a, legacy);
    expect(a.doc().text).toBe(fixed(2));
    expect(fixesOf(a)).toHaveLength(0);

    // Two people lower `===` by deleting different characters; A lowers while B raises.
    const b3 = base(fixed(3));
    for (const [da, db] of [
      [
        (h: DocHandle<HDoc>) => h.change((d) => A.splice(d, TEXT, AT, 1, "")),
        (h: DocHandle<HDoc>) => h.change((d) => A.splice(d, TEXT, AT + 1, 1, "")),
      ],
      [
        (h: DocHandle<HDoc>) => h.change((d) => A.splice(d, TEXT, AT, 1, "")),
        (h: DocHandle<HDoc>) => raise(h),
      ],
    ] as const) {
      const x = device("11aa", b3);
      const y = device("33aa", b3);
      da(x);
      db(y);
      settle(x, y);
      expect([fixesOf(x), fixesOf(y)]).toEqual([[], []]);
    }
  });

  it("X04b-T8 HW-4 a forged change with old deps that wins is named as the cause in the fix's history entry", () => {
    const b0 = base();
    const a = device("11aa", b0);
    raise(a);
    const mine = A.getHeads(a.doc())[0];
    let forged = A.clone(b0, { actor: "0000" });
    forged = A.change(forged, (d) => A.splice(d, TEXT, AT, 0, "="));
    const hash = A.getHeads(forged)[0] as string;
    pull(a, forged);
    expect(a.doc().text).toBe(fixed(2));
    const [fix] = fixesOf(a);
    expect(fix, "a fix was written").toBeDefined();
    const label = parseAction(fix?.message ?? null)?.label ?? "";
    expect(JSON.parse(label)).toEqual([{ kept: { change: hash, actor: "0000" }, lost: [mine] }]);
  });
  it("X04b-T9 HW-2 HW-7 one change raising two headings: each heading is judged against its own line", () => {
    const b0 = base("= A\n= B\n");
    const x = device("11aa", b0);
    const y = device("33aa", b0, false);
    x.change((d) => {
      A.splice(d, TEXT, 0, 0, "===");
      A.splice(d, TEXT, 7, 0, "=");
    });
    y.change((d) => {
      A.splice(d, TEXT, 0, 0, "=");
      A.splice(d, TEXT, 5, 0, "=");
    });
    pull(x, y);
    // X's run is 4 on the first line and 2 on the second: each line is X's own level.
    expect(x.doc().text).toBe("==== A\n== B\n");
  });

  it("X04b-T10 HW-1 events of several patches: a run completed by its space or by a newline, and a raise among other edits, are judged", () => {
    // P and Q raise at once; a device without the fix merges them and takes the space, then the
    // newline, away: W, with the fix, sees no run until the one patch that puts it back.
    for (const [cut, at, put] of [
      [AT + 4, AT + 4, " "], // `====Titre`, then the space right after the run
      [AT - 1, AT - 1, "\n"], // `intro==== Titre`, then the newline before it
    ] as const) {
      const b0 = base();
      const p = device("11aa", b0, false);
      const q = device("33aa", b0, false);
      const c = device("55aa", b0, false);
      const w = device("77aa", b0);
      raise(p, 1);
      raise(q, 2);
      pull(c, p);
      pull(c, q);
      c.change((d) => A.splice(d, TEXT, cut, 1, ""));
      pull(w, c);
      expect(fixesOf(w), `precondition: no run to judge (${JSON.stringify(put)})`).toEqual([]);
      c.change((d) => A.splice(d, TEXT, at, 0, put));
      pull(w, c);
      expect(w.doc().text).toBe(fixed(2));
    }
    // A raise among edits before and after the heading, in one event of several patches.
    const b0 = base();
    const a = device("11aa", b0);
    const b = device("33aa", b0, false);
    raise(a, 1);
    b.change((d) => {
      A.splice(d, TEXT, 0, 0, "Z");
      A.splice(d, TEXT, AT + 1, 0, "==");
      A.splice(d, TEXT, d.text.length, 0, "Y");
    });
    let patches = 0;
    a.once("change", (e) => {
      patches = e.patches.length;
    });
    pull(a, b);
    expect(patches, "precondition: several patches").toBeGreaterThan(2);
    expect(a.doc().text).toBe(`Z${fixed(2)}Y`);
  });
  it("X04b-T13 HW-3 HW-7 a raise built on a later change of the winner's person is after the winner's raise: kept", () => {
    const b0 = base();
    const a = device("11aa", b0);
    const b = device("33aa", b0, false);
    const c = device("55aa", b0, false);
    raise(a);
    insert(a, a.doc().text.length, "fin"); // A's later change, elsewhere
    pull(b, a);
    raise(b); // built on A's later change, so on A's raise
    raise(c, 2); // concurrent with both
    pull(c, b);
    pull(a, c);
    // C goes; B's raise, after A's, stays.
    expect(a.doc().text).toBe(`${fixed(3)}fin`);
  });
});
