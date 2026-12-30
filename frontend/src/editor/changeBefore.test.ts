/**
 * CL2 (plan docs/plans/2026-12-30-cl2-stale-heads-in-place.md): after a write as of past heads, the `before` of the
 * handle's `change` event is the document as it was, so `A.diff(before, after)` and `getChangesMetaSince` report what
 * that write brought and nothing this device had already written. On a real Repo and DocHandle. The event's
 * `patches` are checked too: Automerge 3.6.0 fixes `before` but not them (plan, « Upstream »).
 */
import { next as A } from "@automerge/automerge";
import { type DocHandle, type DocHandleChangePayload, Repo } from "@automerge/automerge-repo";
import { EditorView } from "@codemirror/view";
import { describe, expect, it } from "vitest";
import { integrate } from "../store/merge";
import { writeAtHandle } from "../store/writeAt";
import { amSync } from "./amSync";

type Doc = { text: string };
const repo = new Repo();

interface Seen {
  /** Whether `before` is at the heads the handle held after the previous event (or before the run). */
  chained: boolean;
  /** The messages of the changes `after` holds beyond `before`. */
  brought: (string | null)[];
  patches: Compact[];
}

/** A patch as [action, index, value or length]; a one-character deletion has no length. */
type Compact = (string | number)[];

const compact = (patches: A.Patch[]): Compact[] =>
  patches.map((p) => {
    const rest = p.action === "splice" ? p.value : p.action === "del" ? p.length : undefined;
    const at = p.path.at(-1) as number;
    return rest === undefined ? [p.action, at] : [p.action, at, rest];
  });

/** The `change` events `run` makes the handle emit. */
function events(handle: DocHandle<Doc>, run: () => void): Seen[] {
  let last = A.getHeads(handle.doc());
  const seen: Seen[] = [];
  const on = ({ patches, patchInfo: { before, after } }: DocHandleChangePayload<Doc>) => {
    const since = A.getHeads(before);
    seen.push({
      chained: A.equals(since, last),
      brought: A.getChangesMetaSince(after, since).map((m) => m.message),
      patches: compact(patches),
    });
    last = A.getHeads(after);
  };
  handle.on("change", on);
  run();
  handle.off("change", on);
  return seen;
}

/** « base », then this device's change « one »: a write at `stale` is concurrent with it. */
function written(at = 5, insert = "one\n") {
  const handle = repo.create<Doc>({ text: "base\n" });
  const stale = A.getHeads(handle.doc());
  handle.change((d) => A.splice(d, ["text"], at, 0, insert), { message: "one" });
  return { handle, stale };
}

const insertAtStart = (d: Doc) => A.splice(d, ["text"], 0, 0, ">");

/** An editor on « abc » with a typed key « d » that still waits for the paint. */
function waitingKey() {
  const handle = repo.create<Doc>({ text: "abc" });
  const view = new EditorView({
    parent: document.body,
    doc: "abc",
    selection: { anchor: 3 },
    extensions: amSync({ handle, path: ["text"] }),
  });
  const insert = () =>
    view.state.update({ changes: { from: 3, insert: "d" }, userEvent: "input.type" });
  if (!view.state.facet(EditorView.inputHandler).some((h) => h(view, 3, 3, "d", insert)))
    view.dispatch(insert());
  expect(handle.doc().text, "precondition: the key waits").toBe("abc");
  return { handle, view };
}

/** The key (the newest change without a message) was written as of past heads: it does not follow `other`. */
function expectConcurrentKey(handle: DocHandle<Doc>, other: string): void {
  const newest = (message: string | null) =>
    A.getChangesMetaSince(handle.doc(), []).findLast((m) => m.message === message);
  expect(newest(null)?.deps, "precondition: the key was written as of past heads").not.toContain(
    newest(other)?.hash,
  );
}

describe("CL2: the `before` of a write as of past heads", () => {
  // Canary (→ ES2): red at the Automerge upgrade whose `before` is right (3.6.0). Delete it there and keep
  // CL2-1..4, which still hold the event to its patches.
  it("CL2-0 canary (→ ES2): the library's changeAt in place (3.5.0) reports this device's « one » again", () => {
    const { handle, stale } = written();
    const seen = events(handle, () =>
      handle.update(
        (d) => A.changeAt(d, stale, { message: "stale" }, insertAtStart).newDoc as A.Doc<Doc>,
      ),
    );
    expect(seen).toEqual([
      {
        chained: false,
        brought: ["one", "stale"],
        patches: [
          ["del", 5, 4],
          ["splice", 0, ">"],
          ["splice", 6, "one\n"],
        ],
      },
    ]);
  });

  it("CL2-1 writeAtHandle brings its own change alone", () => {
    const { handle, stale } = written();
    const seen = events(handle, () => {
      writeAtHandle(handle, stale, [insertAtStart], { message: "stale" });
    });
    expect(seen).toEqual([{ chained: true, brought: ["stale"], patches: [["splice", 0, ">"]] }]);
  });

  const edit: Compact[] = [
    ["splice", 0, "BASE"],
    ["del", 4, 4],
  ];
  const big = `base\n${"abcdefghij\n".repeat(6_000)}`; // two pieces of at most 64 Ki
  for (const [name, text, opts, patches, pieces] of [
    ["plain", "BASE\n", {}, edit, 1],
    ["fileWins with no conflict", "BASE\n", { fileWins: true }, edit, 1],
    [
      "skip",
      "BASE\n",
      { skip: () => false },
      [
        ["splice", 0, "BASE\n"],
        ["del", 5, 5],
      ],
      1,
    ],
    ["several pieces", big, {}, [["splice", 5, big.slice(5)]], 2],
  ] as const) {
    it(`CL2-2 integrate brings the outside edit alone: ${name}`, () => {
      const { handle, stale } = written();
      const seen = events(handle, () => {
        integrate(handle, stale, text, { ...opts, message: "disk" });
      });
      expect(seen).toEqual([{ chained: true, brought: Array(pieces).fill("disk"), patches }]);
    });
  }

  it("CL2-2 integrate with fileWins over a conflict brings the edit and its correction", () => {
    const { handle, stale } = written(4, " mine");
    const seen = events(handle, () => {
      integrate(handle, stale, "BASE\n", { fileWins: true, message: "disk" });
    });
    expect(seen).toEqual([
      {
        chained: true,
        brought: ["disk", null],
        patches: [
          ["splice", 0, "BASE\n"],
          ["del", 5, 10],
        ],
      },
    ]);
    expect(handle.doc().text).toBe("BASE\n");
  });

  it("CL2-3 a rebase of a waiting key over a peer's change reports the peer's, then the key", () => {
    const { handle, view } = waitingKey();
    const peer = A.change(A.merge(A.init<Doc>(), handle.doc()), "peer", insertAtStart);
    const seen = events(handle, () => handle.update((d) => A.merge(d, peer)));
    expect(seen).toEqual([
      { chained: true, brought: ["peer"], patches: [["splice", 0, ">"]] },
      { chained: true, brought: [null], patches: [["splice", 4, "d"]] },
    ]);
    expectConcurrentKey(handle, "peer");
    view.destroy();
  });

  it("CL2-4 a rebase over this device's own claim reports the claim once, then the key", () => {
    const { handle, view } = waitingKey();
    const seen = events(handle, () => handle.change(insertAtStart, { message: "claim" }));
    expect(seen).toEqual([
      { chained: true, brought: ["claim"], patches: [["splice", 0, ">"]] },
      { chained: true, brought: [null], patches: [["splice", 4, "d"]] },
    ]);
    expectConcurrentKey(handle, "claim");
    view.destroy();
  });
});
