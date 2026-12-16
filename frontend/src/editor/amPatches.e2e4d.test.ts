// @vitest-environment happy-dom

import type { Patch } from "@automerge/automerge";
import {
  autocompletion,
  type CompletionContext,
  type CompletionResult,
  completionStatus,
  currentCompletions,
  startCompletion,
} from "@codemirror/autocomplete";
import { EditorSelection, EditorState } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { afterEach, describe, expect, it, vi } from "vitest";
import { applyAmPatchesToCm } from "./amPatches";

// The reconcile rule of E2E4d: a document update that leaves the selection where it is must not
// look like a selection change to @codemirror/autocomplete (which resets on a non-typing one).

const target = ["text"];
const options = [{ label: "text" }];
const resultFor = (doc: string): CompletionResult => ({ from: doc.indexOf("tex"), options });

interface Harness {
  view: EditorView;
  /** Calls of the source, in order; each can be answered by `answer`. */
  calls: ((r: CompletionResult | null) => void)[];
  /** When false, the source answers at once instead of waiting for `answer`. */
  hold: { on: boolean };
}

const views: EditorView[] = [];

function harness(doc: string, cursor: number): Harness {
  const calls: Harness["calls"] = [];
  const hold = { on: true };
  const source = (ctx: CompletionContext): Promise<CompletionResult | null> | CompletionResult => {
    if (!hold.on) return resultFor(ctx.state.doc.toString());
    return new Promise((resolve) => calls.push(resolve));
  };
  const parent = document.createElement("div");
  document.body.append(parent);
  const view = new EditorView({
    parent,
    state: EditorState.create({
      doc,
      selection: EditorSelection.cursor(cursor),
      extensions: [autocompletion({ override: [source], activateOnTyping: false })],
    }),
  });
  views.push(view);
  return { view, calls, hold };
}

const splice = (index: number, value: string): Patch =>
  ({ action: "splice", path: [...target, index], value }) as Patch;

afterEach(() => {
  for (const v of views.splice(0)) v.destroy();
});

describe("applyAmPatchesToCm and an open completion", () => {
  it("E2E4d-1 a reconcile with no patch dispatches nothing, so a running explicit query survives and shows its options", async () => {
    const h = harness("tex", 3);
    startCompletion(h.view);
    await vi.waitFor(() => expect(h.calls).toHaveLength(1));
    expect(completionStatus(h.view.state)).toBe("pending");

    const dispatch = vi.spyOn(h.view, "dispatch");
    applyAmPatchesToCm(h.view, target, []);
    expect(dispatch).not.toHaveBeenCalled();

    h.calls[0]?.(resultFor(h.view.state.doc.toString()));
    await vi.waitFor(() => expect(completionStatus(h.view.state)).toBe("active"));
    expect(currentCompletions(h.view.state).map((c) => c.label)).toEqual(["text"]);
  });

  it("E2E4d-2 a peer's insert before the cursor, away from the word, keeps the open list open and shifts the cursor", async () => {
    const h = harness("foo tex", 7);
    h.hold.on = false;
    startCompletion(h.view);
    await vi.waitFor(() => expect(completionStatus(h.view.state)).toBe("active"));

    applyAmPatchesToCm(h.view, target, [splice(0, "XY")]);

    expect(h.view.state.doc.toString()).toBe("XYfoo tex");
    expect(h.view.state.selection.main.head).toBe(9);
    expect(completionStatus(h.view.state)).toBe("active");
    expect(currentCompletions(h.view.state).map((c) => c.label)).toEqual(["text"]);
  });

  it("E2E4d-3 an insert at the cursor leaves the cursor after the inserted text", () => {
    const h = harness("ab", 1);
    applyAmPatchesToCm(h.view, target, [splice(1, "XY")]);
    expect(h.view.state.doc.toString()).toBe("aXYb");
    expect(h.view.state.selection.main.head).toBe(3);
  });

  it("E2E4d-4 a peer's insert away from the cursor while a query runs: the options still show once the source answers", async () => {
    const h = harness("foo tex", 7);
    startCompletion(h.view);
    await vi.waitFor(() => expect(h.calls).toHaveLength(1));

    applyAmPatchesToCm(h.view, target, [splice(0, "XY")]);
    h.hold.on = false;
    for (const answer of h.calls) answer(resultFor(h.view.state.doc.toString()));

    await vi.waitFor(() => expect(completionStatus(h.view.state)).toBe("active"));
    expect(currentCompletions(h.view.state).map((c) => c.label)).toEqual(["text"]);
  });
});
