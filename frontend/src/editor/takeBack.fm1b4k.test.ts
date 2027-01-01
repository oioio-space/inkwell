import { next as A } from "@automerge/automerge";
import { Repo } from "@automerge/automerge-repo";
import { undo } from "@codemirror/commands";
import { EditorView } from "@codemirror/view";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { type Idle, PendingText } from "../store/pendingText";
import { createEditor } from "./setup";

// FM1b-4k (docs/protocol/spec.md §4.10.1, FD-4 « Quitter le document »), with the real editor: its keys reach the
// document at the next paint (TY1), so some are still in the editor alone when her first edit goes back to its file.

type Doc = { text: string };
const frames: FrameRequestCallback[] = [];
const ends: (() => void)[] = [];
const now: Idle = (run) => {
  run();
  return () => {};
};

beforeEach(() => {
  frames.length = 0;
  vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => frames.push(cb));
});
afterEach(() => {
  for (const end of ends.splice(0)) end();
  vi.unstubAllGlobals();
});

/** What CodeMirror's DOM input path does for a typed character. */
function type(view: EditorView, text: string): void {
  const at = view.state.selection.main.head;
  const insert = () =>
    view.state.update({
      changes: { from: at, insert: text },
      selection: { anchor: at + text.length },
      userEvent: "input.type",
    });
  if (!view.state.facet(EditorView.inputHandler).some((h) => h(view, at, at, text, insert)))
    view.dispatch(insert());
}

/** The editor of a file whose document is built, the caret after `x`. */
async function editing() {
  const repo = new Repo({ isEphemeral: true });
  const made = (text: string) => {
    const handle = repo.create<Doc>({ text });
    return { handle, base: A.getHeads(handle.doc()) };
  };
  const first = made("x\n");
  const pending = new PendingText<Doc>("x\n", async () => first, now, 0);
  let view: EditorView | undefined;
  const parent = document.body.appendChild(document.createElement("div"));
  // happy-dom tells a focused editor of its selection in the middle of its own update; a browser does it later.
  const elsewhere = document.body.appendChild(document.createElement("button"));
  elsewhere.focus();
  const editor = createEditor(parent, pending, { id: "me", name: "Moi" }, undefined, {
    onView: (v) => {
      view = v;
    },
  });
  ends.push(() => {
    editor.destroy();
    parent.remove();
    elsewhere.remove();
  });
  await pending.ready();
  if (!view) throw new Error("no view");
  view.dispatch({ selection: { anchor: 1 } });
  return { pending, made, first: first.handle, view };
}

it("FM1b4k-E1 FD-4 a key the editor still held is in the text taken back, and the next one in the next document", async () => {
  const { pending, made, first, view } = await editing();
  type(view, "a");
  expect(first.doc().text, "the paint is held: the editor alone has the key").toBe("x\n");
  let land: (next: ReturnType<typeof made>) => void = () => {};
  const next = new Promise<ReturnType<typeof made>>((resolve) => {
    land = resolve;
  });
  const back = pending.takeBack(() => next);
  expect(back).toBe("xa\n");
  // Neither its sync nor its presence listens to the document left.
  expect(first.eventNames()).toEqual(made("").handle.eventNames());
  type(view, "b");
  expect([view.state.doc.toString(), view.state.selection.main.head]).toEqual(["xab\n", 3]);
  const second = made(back);
  land(second);
  await pending.ready();
  expect([first.doc().text, second.handle.doc().text]).toEqual(["xa\n", "xab\n"]);
  type(view, "c");
  for (const frame of frames.splice(0)) frame(0); // the paint, then the task it queues (TY1)
  for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r, 0));
  expect(second.handle.doc().text).toBe("xabc\n");
  expect(view.state.doc.toString(), "the same editor, at the same place").toBe("xabc\n");
});

it("FM1b4k-E2 FD-4 a change of the document left no longer reaches her text, and she can undo what she typed before", async () => {
  const { pending, made, first, view } = await editing();
  type(view, "a");
  const back = pending.takeBack(async () => made("xa\n"));
  first.change((d) => {
    d.text = "someone else's";
  });
  await pending.ready();
  expect([back, view.state.doc.toString()]).toEqual(["xa\n", "xa\n"]);
  expect(undo(view)).toBe(true);
  expect(view.state.doc.toString()).toBe("x\n");
});
