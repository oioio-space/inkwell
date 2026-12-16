import { describe, expect, it } from "vitest";
import type { StatusItem } from "../../extensions/registry";
import { dropOrder, fitStatus, statusLayout } from "./status.svelte";

// The drop order of the plan (E2E4f §2): the first is dropped first.
const ORDER = ["x2", "x1", "type", "enc", "zoom", "page", "words", "pos", "peers"];
const W: Record<string, number> = {
  x2: 60,
  x1: 60,
  type: 80,
  enc: 70,
  zoom: 50,
  page: 40,
  words: 90,
  pos: 100,
  peers: 30,
};

/** What the bar would measure for a given hidden set: the deficit, or the slack, from a total room. */
function measure(hidden: readonly string[], room: number, fixed: number) {
  const shown = ORDER.filter((id) => !hidden.includes(id)).reduce(
    (s, id) => s + (W[id] ?? 0),
    fixed,
  );
  return { deficit: Math.max(0, shown - room), slack: Math.max(0, room - shown) };
}
const fitAt = (hidden: readonly string[], room: number, fixed = 100) => {
  const m = measure(hidden, room, fixed);
  return fitStatus(ORDER, hidden, W, m.deficit, m.slack);
};

describe("fitStatus", () => {
  it("E2E4f-1u drops from the front of the order, the extensions first and the position last", () => {
    expect(fitAt([], 680 - 1)).toEqual(["x2"]);
    expect(fitAt([], 680 - 61)).toEqual(["x2", "x1"]);
    // The words go before the position; the presence after both.
    const all = ORDER.reduce((s, id) => s + (W[id] ?? 0), 100);
    const r = fitAt([], all - 440);
    expect(r).toEqual(ORDER.slice(0, r.length));
    expect(r).not.toContain("pos");
    expect(fitAt([], 100)).toEqual(ORDER);
  });

  it("E2E4f-1u drops exactly enough for the deficit, no item more", () => {
    // deficit 61: x2 (60) is not enough, x2 and x1 (120) are.
    expect(fitStatus(ORDER, [], W, 61, 0)).toEqual(["x2", "x1"]);
    // deficit 60: x2 alone covers it exactly.
    expect(fitStatus(ORDER, [], W, 60, 0)).toEqual(["x2"]);
    expect(fitStatus(ORDER, [], W, 1, 0)).toEqual(["x2"]);
    expect(fitStatus(ORDER, [], W, 0, 0)).toEqual([]);
  });

  it("E2E4f-1u shows the last hidden again from the back while its width and 8 px fit the slack", () => {
    const hidden = ["x2", "x1", "type"];
    expect(fitStatus(ORDER, hidden, W, 0, 80 + 8)).toEqual(["x2", "x1"]);
    // 87 px: type (80) plus the margin does not fit; nothing comes back.
    expect(fitStatus(ORDER, hidden, W, 0, 87)).toEqual(hidden);
    // 60 + 8 for x1... but the last hidden is type, so a prefix is kept: nothing before it comes back first.
    expect(fitStatus(ORDER, hidden, W, 0, 68)).toEqual(hidden);
    // Enough for type (88) and x1 (68 more): both return, in turn from the back.
    expect(fitStatus(ORDER, hidden, W, 0, 80 + 60 + 8)).toEqual(["x2"]);
    expect(fitStatus(ORDER, hidden, W, 0, 1000)).toEqual([]);
  });

  it("E2E4f-1u never drops what is not in the order (problems, unsaved, more)", () => {
    const r = fitStatus(ORDER, [], W, 1e6, 0);
    expect(r).toEqual(ORDER);
    // An id the order no longer holds (the item left) is forgotten.
    expect(fitStatus(ORDER, ["gone", "x2"], W, 0, 0)).toEqual(["x2"]);
  });

  it("E2E4f-1u a hidden item of unknown width is taken for 0 and can come back", () => {
    expect(fitStatus(["a", "b"], ["a"], {}, 0, 8)).toEqual([]);
  });

  it("E2E4f-1u is a fixed point: fitting its own result changes nothing, at every room", () => {
    for (let room = 90; room <= 800; room += 7) {
      let hidden: readonly string[] = [];
      // Starting from any earlier state (wide, then narrowed, then widened again).
      for (const r of [800, room, 300, room, 800, room]) hidden = fitAt(hidden, r);
      const again = fitAt(hidden, room);
      expect(again, `room ${room}`).toEqual(hidden);
      // What is hidden is a prefix of the order.
      expect(hidden).toEqual(ORDER.slice(0, hidden.length));
    }
  });
});

const item = (id: string, side: "start" | "end", group: string) =>
  ({ id, side, group }) as StatusItem;

it("E2E4f-1u the drop order comes from the manifest's ranks, each group from its end; unranked groups never go", () => {
  const bar = [
    item("problems", "start", "problems"),
    item("peers", "start", "presence"),
    item("page", "end", "preview"),
    item("unsaved", "end", "save"),
    item("pos", "end", "caret"),
    item("words", "end", "caret"),
    item("zoom", "end", "file"),
    item("enc", "end", "file"),
    item("type", "end", "type"),
    item("x1", "end", "extensions"),
    item("x2", "end", "extensions"),
  ];
  expect(dropOrder(bar).map((x) => x.id)).toEqual(ORDER);
});

it("E2E4f-1u an extension item the fit drops goes to ⋯; a dropped built-in stays in the bar", () => {
  const bar = [item("pos", "end", "caret"), item("x1", "end", "extensions")];
  const out = statusLayout(bar, false, new Set(["x1", "pos"]));
  expect(out.more.map((x) => x.id)).toEqual(["x1"]);
  expect(out.end.map((x) => x.id)).toEqual(["pos"]);
});
