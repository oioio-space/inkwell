// @vitest-environment node
/**
 * ES1 (plan docs/plans/2026-12-17-es1-changeat-replay.md): the production merge of an outside edit (`mergeOutside`,
 * through `integrate`) writes as of the sync point with `writeAt`, so the text in memory is the document's even on a
 * document loaded with a later change of an actor that sorts after the device's (automerge#1270). ES1-C/H/I are the
 * fixed-actor cases; ES1-M the model-based test of §3 against a line reference.
 */
import { next as A } from "@automerge/automerge";
import fc from "fast-check";
import { describe, expect, it, vi } from "vitest";
import { actorArb, restartedDoc } from "./es1kit";
import { detachedHandle, mergeOutside } from "./externalSync";
import { encodeSyncPoint } from "./syncPoint";

// The properties here are CPU-bound and make no timing claim: this timeout only guards against a hang (MR3).
// They take up to 0.5 s a test at rest; Vitest's 5 s default failed them on a loaded CI machine.
vi.setConfig({ testTimeout: 60_000 });
type Doc = { text: string };

const bytesOf = (doc: A.Doc<Doc>) => A.load<Doc>(A.save(doc)).text;

it("ES1-C mergeOutside on a loaded document holding a later change: memory and bytes « Xbase\\n »", () => {
  const { doc, point } = restartedDoc();
  const handle = detachedHandle(doc);
  const merged = mergeOutside(handle, encodeSyncPoint(point, "base\nmore\n"), "base\n");
  expect(merged?.done?.branch.length).toBeGreaterThan(0);
  expect(handle.doc().text).toBe("Xbase\n");
  expect(bytesOf(handle.doc())).toBe("Xbase\n");
});

it("ES1-H a file grown by 130 Ki, merged in several pieces on the ES1 history: memory = bytes = expected", () => {
  const { doc, point } = restartedDoc();
  const handle = detachedHandle(doc);
  const before = A.getHeads(doc);
  const big = "abcdefghij\n".repeat(12_200); // 134 200 characters: three pieces of at most 64 Ki
  mergeOutside(handle, encodeSyncPoint(point, "base\nmore\n"), `base\nmore\n${big}`);
  const after = handle.doc();
  expect(A.getChangesSince(after, before).length).toBeGreaterThanOrEqual(2);
  expect(after.text).toBe(`Xbase\nmore\n${big}`);
  expect(bytesOf(after)).toBe(`Xbase\nmore\n${big}`);
});

it("ES1-I « keep my version » (fileWins) on the ES1 history: the file wins its line, memory = bytes", () => {
  const { doc, point } = restartedDoc();
  const handle = detachedHandle(doc);
  mergeOutside(handle, encodeSyncPoint(point, "base\nmore\n"), "BASE\nmore\n", { fileWins: true });
  expect(handle.doc().text).toBe("BASE\nmore\n");
  expect(bytesOf(handle.doc())).toBe("BASE\nmore\n");
});

// ---------------------------------------------------------------------------------------------------------------
// ES1-M: fc.commands over mergeOutside. The reference is a line array: every command replaces one line's content
// (the number of lines never changes); a line with an undelivered peer edit is edited nowhere else; without
// fileWins, a line changed since the file's sync point is not edited from the file.

const LINES = 4;
const PEERS = 2;

interface Model {
  /** The device's lines. */
  ref: string[];
  /** The file's lines, which the document held at the sync point. */
  file: string[];
  /**
   * The lines the document changed after the sync point, in its history: a « keep my version » rewrite counts even
   * when it gives back the file's text. The point is the integration's own heads, which hold none of them: the set
   * only grows.
   */
  changed: Set<number>;
  /** Each peer's lines. */
  views: string[][];
  /** The lines each peer edited and the device has not received. */
  pending: Set<number>[];
  /** Every actor used so far: a new session never reuses one. */
  actors: Set<string>;
  next: number;
}

interface Real {
  handle: ReturnType<typeof detachedHandle<Doc>>;
  peers: A.Doc<Doc>[];
  /** The file's sync point (encoded, as Go records it). */
  point: string;
}

const textOf = (lines: readonly string[]) => lines.map((l) => `${l}\n`).join("");
/** A line's next content: new text, or (`append`) more text typed at its end, a pure insertion. */
const content = (m: Model, line: number, old: string, append: boolean) =>
  append ? `${old}+${m.next++}` : `L${line}.${m.next++}`;
const pendingElsewhere = (m: Readonly<Model>, line: number, but = -1) =>
  m.pending.some((s, p) => p !== but && s.has(line));

/** `doc` with line `line`'s content replaced by `text`: one splice after what they share at the start. */
function replaceLine(doc: A.Doc<Doc>, line: number, text: string): A.Doc<Doc> {
  const lines = doc.text.split("\n");
  const old = lines[line] as string;
  let at = 0;
  for (let i = 0; i < line; i++) at += (lines[i] as string).length + 1;
  let same = 0;
  while (same < old.length && old[same] === text[same]) same++;
  return A.change(doc, (d) =>
    A.splice(d, ["text"], at + same, old.length - same, text.slice(same)),
  );
}

function check(m: Model, r: Real): void {
  const doc = r.handle.doc();
  expect(doc.text).toBe(textOf(m.ref));
  expect(A.view(doc, A.getHeads(doc)).text).toBe(doc.text);
}

class PeerEdit implements fc.Command<Model, Real> {
  constructor(
    readonly peer: number,
    readonly line: number,
    readonly append: boolean,
  ) {}
  check(m: Readonly<Model>) {
    const own = m.pending[this.peer]?.has(this.line) ?? false;
    return (
      !pendingElsewhere(m, this.line, this.peer) &&
      (own || m.views[this.peer]?.[this.line] === m.ref[this.line])
    );
  }
  run(m: Model, r: Real) {
    const text = content(
      m,
      this.line,
      (m.views[this.peer] as string[])[this.line] as string,
      this.append,
    );
    r.peers[this.peer] = replaceLine(r.peers[this.peer] as A.Doc<Doc>, this.line, text);
    (m.views[this.peer] as string[])[this.line] = text;
    m.pending[this.peer]?.add(this.line);
    expect((r.peers[this.peer] as A.Doc<Doc>).text).toBe(textOf(m.views[this.peer] as string[]));
    check(m, r);
  }
  toString() {
    return `PeerEdit(${this.peer}, ${this.line}${this.append ? ", append" : ""})`;
  }
}

class Deliver implements fc.Command<Model, Real> {
  constructor(readonly peer: number) {}
  check() {
    return true;
  }
  run(m: Model, r: Real) {
    const peer = r.peers[this.peer] as A.Doc<Doc>;
    r.handle.update((d) => A.merge(d, peer));
    r.peers[this.peer] = A.merge(peer, r.handle.doc());
    for (const l of m.pending[this.peer] ?? []) {
      m.ref[l] = (m.views[this.peer] as string[])[l] as string;
      m.changed.add(l);
    }
    m.pending[this.peer]?.clear();
    m.views[this.peer] = [...m.ref];
    check(m, r);
  }
  toString() {
    return `Deliver(${this.peer})`;
  }
}

class Restart implements fc.Command<Model, Real> {
  constructor(
    readonly how: "load" | "incremental" | "clone",
    readonly actor: string,
  ) {}
  check(m: Readonly<Model>) {
    return !m.actors.has(this.actor);
  }
  run(m: Model, r: Real) {
    m.actors.add(this.actor);
    const actor = this.actor;
    r.handle.update((d) => {
      if (this.how === "load") return A.load<Doc>(A.save(d), { actor });
      if (this.how === "incremental") return A.loadIncremental(A.init<Doc>({ actor }), A.save(d));
      return A.clone(d, { actor });
    });
    check(m, r);
  }
  toString() {
    return `Restart(${this.how}, ${this.actor})`;
  }
}

class DeviceType implements fc.Command<Model, Real> {
  constructor(
    readonly line: number,
    readonly append: boolean,
  ) {}
  check(m: Readonly<Model>) {
    return !pendingElsewhere(m, this.line);
  }
  run(m: Model, r: Real) {
    const text = content(m, this.line, m.ref[this.line] as string, this.append);
    r.handle.update((d) => replaceLine(d, this.line, text));
    m.ref[this.line] = text;
    m.changed.add(this.line);
    check(m, r);
  }
  toString() {
    return `DeviceType(${this.line}${this.append ? ", append" : ""})`;
  }
}

class Outside implements fc.Command<Model, Real> {
  constructor(
    readonly line: number,
    readonly fileWins: boolean,
  ) {}
  check(m: Readonly<Model>) {
    if (pendingElsewhere(m, this.line)) return false;
    return this.fileWins || !m.changed.has(this.line);
  }
  run(m: Model, r: Real) {
    const text = content(m, this.line, m.file[this.line] as string, false);
    const file = [...m.file];
    file[this.line] = text;
    const merged = mergeOutside(r.handle, r.point, textOf(file), { fileWins: this.fileWins });
    expect(merged).toBeDefined();
    r.point = encodeSyncPoint(merged?.heads ?? [], textOf(file));
    m.file = file;
    m.ref[this.line] = text;
    check(m, r);
  }
  toString() {
    return `Outside(${this.line}, ${this.fileWins ? "fileWins" : "merge"})`;
  }
}

const lineArb = fc.integer({ min: 0, max: LINES - 1 });
const peerArb = fc.integer({ min: 0, max: PEERS - 1 });
const commandsArb = fc.commands(
  [
    fc.tuple(peerArb, lineArb, fc.boolean()).map(([p, l, a]) => new PeerEdit(p, l, a)),
    peerArb.map((p) => new Deliver(p)),
    fc
      .tuple(
        fc.constantFrom<"load" | "incremental" | "clone">("load", "incremental", "clone"),
        actorArb,
      )
      .map(([how, actor]) => new Restart(how, actor)),
    fc.tuple(lineArb, fc.boolean()).map(([l, a]) => new DeviceType(l, a)),
    fc.tuple(lineArb, fc.boolean()).map(([l, w]) => new Outside(l, w)),
  ],
  { maxCommands: 16 },
);

describe("ES1-M the production merge against a line reference (fc.commands over mergeOutside)", () => {
  for (const seed of [1, 2, 3, 4, 5, 6])
    it(`ES1-M after each command text = reference = view, at the end = load(save), seed ${seed}`, () => {
      fc.assert(
        fc.property(
          fc.uniqueArray(actorArb, { minLength: PEERS + 1, maxLength: PEERS + 1 }),
          commandsArb,
          (actors, cmds) => {
            const [dev, ...peerActors] = actors as [string, ...string[]];
            const lines = Array.from({ length: LINES }, (_, i) => `L${i}.0`);
            const genesis = A.from<Doc>({ text: textOf(lines) }, { actor: dev });
            const real: Real = {
              handle: detachedHandle(genesis),
              peers: peerActors.map((actor) => A.merge(A.init<Doc>({ actor }), genesis)),
              point: encodeSyncPoint(A.getHeads(genesis), textOf(lines)),
            };
            const model: Model = {
              ref: [...lines],
              file: [...lines],
              changed: new Set<number>(),
              views: peerActors.map(() => [...lines]),
              pending: peerActors.map(() => new Set<number>()),
              actors: new Set(actors),
              next: 1,
            };
            fc.modelRun(() => ({ model, real }), cmds);
            const doc = real.handle.doc();
            expect(A.load<Doc>(A.save(doc)).text).toBe(textOf(model.ref));
          },
        ),
        { seed, numRuns: 60 },
      );
    });
});
