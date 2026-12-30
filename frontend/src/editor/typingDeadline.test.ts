// TY1 (docs/plans/2026-12-03-ty1-write-deadline.md): a typed key reaches the document within a
// deadline, painted or not. A real editor, amSync and DocHandle; only the time and the paint are
// held: `requestAnimationFrame` is a queue the test releases, and the clock is fake.
import { next as A } from "@automerge/automerge";
import { type DocHandle, Repo } from "@automerge/automerge-repo";
import { EditorView } from "@codemirror/view";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { startProjection } from "../store/projection";
import { amSync, typedWrites, typingWaits, whenWritten } from "./amSync";

type Doc = { text: string };

const frames: FrameRequestCallback[] = [];
const views: EditorView[] = [];

const wait = (ms: number) => vi.advanceTimersByTimeAsync(ms);
/** The frame's callbacks run; the task they queue has not yet. */
function releaseFrame(): void {
  for (const cb of frames.splice(0)) cb(0);
}
async function paint(): Promise<void> {
  releaseFrame();
  await wait(0);
}

function mount(text = "") {
  const handle = new Repo().create<Doc>({ text });
  const view = new EditorView({
    parent: document.body,
    doc: text,
    extensions: [amSync({ handle, path: ["text"] })],
  });
  view.dispatch({ selection: { anchor: text.length } });
  views.push(view);
  return { handle, view };
}

/** What CodeMirror's DOM input path does for a typed character. */
function type(view: EditorView, text: string, userEvent = "input.type"): void {
  const at = view.state.selection.main.head;
  const insert = () =>
    view.state.update({
      changes: { from: at, insert: text },
      selection: { anchor: at + text.length },
      userEvent,
    });
  if (!view.state.facet(EditorView.inputHandler).some((h) => h(view, at, at, text, insert)))
    view.dispatch(insert());
}

/** The keys typed so far wait: a frame is held and the document does not have them. */
function expectWaiting(handle: DocHandle<Doc>, written: string): void {
  expect(document.visibilityState).toBe("visible");
  expect(frames.length, "a frame is held").toBeGreaterThan(0);
  expect(handle.doc().text).toBe(written);
  expect(typingWaits(handle)).toBe(true);
}

const changes = (h: DocHandle<Doc>) => A.getAllChanges(h.doc()).length;
/** A click anywhere: one of the other triggers that write what waits. */
const click = () => window.dispatchEvent(new Event("pointerdown"));

beforeEach(() => {
  vi.useFakeTimers();
  frames.length = 0;
  vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => frames.push(cb));
});
afterEach(() => {
  for (const view of views.splice(0)) view.destroy();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("TY1 a typed key reaches the document within the deadline", () => {
  it("TY1-T1 TY1-1 TY1-6 with the paint held the key is written at 100 ms, one change", async () => {
    const { handle, view } = mount();
    const before = changes(handle);
    const counted = typedWrites().deadline;
    const written = vi.fn();
    type(view, "d");
    whenWritten(handle, written);
    await wait(99);
    expectWaiting(handle, "");
    await wait(1);
    expect(handle.doc().text).toBe("d");
    expect(changes(handle) - before).toBe(1);
    expect(written).toHaveBeenCalledOnce();
    expect(typedWrites().deadline - counted).toBe(1);
  });

  it("TY1-T2 TY1-2 continuous typing does not push the deadline back", async () => {
    const { handle, view } = mount();
    // A key every 30 ms from 0 to 300: each batch is written 100 ms after its first key.
    const written = (ms: number) => (ms < 100 ? 0 : ms < 220 ? 4 : ms < 340 ? 8 : 11);
    for (let ms = 0; ms <= 350; ms += 10) {
      expect(handle.doc().text.length, `at ${ms} ms`).toBe(written(ms));
      if (ms % 30 === 0 && ms <= 300) type(view, "k");
      if (ms === 0) expectWaiting(handle, "");
      await wait(10);
    }
    expect(handle.doc().text).toBe("k".repeat(11));
  });

  it("TY1-T3 TY1-4 TY1-6 a window that paints writes after the paint, one change per frame", async () => {
    const { handle, view } = mount();
    const before = changes(handle);
    const counted = typedWrites();
    for (let frame = 1; frame <= 5; frame++) {
      const was = handle.doc().text;
      type(view, "a");
      type(view, "b");
      await wait(16);
      expectWaiting(handle, was);
      releaseFrame();
      expect(handle.doc().text, "nothing within the frame").toBe(was);
      await wait(0);
      expect(handle.doc().text).toBe("ab".repeat(frame));
      expect(changes(handle) - before).toBe(frame);
    }
    await wait(200);
    expect(changes(handle) - before).toBe(5);
    expect(typedWrites().deadline - counted.deadline).toBe(0);
    expect(typedWrites().paint - counted.paint).toBe(5);
  });

  it("TY1-T4a TY1-3 a flush voids the pending deadline", async () => {
    const { handle, view } = mount();
    type(view, "a");
    await wait(10);
    click();
    expect(handle.doc().text).toBe("a");
    await wait(85);
    type(view, "b");
    await wait(5);
    expectWaiting(handle, "a"); // 100 ms after "a": its deadline is void
    await paint();
    expect(handle.doc().text).toBe("ab");
  });

  it("TY1-T4b TY1-3 a flush voids the pending frame's task", async () => {
    const { handle, view } = mount();
    type(view, "a");
    click();
    releaseFrame(); // the frame of "a" runs late; its task has not
    type(view, "b");
    await wait(0);
    expectWaiting(handle, "a");
    await paint();
    expect(handle.doc().text).toBe("ab");
  });

  it("TY1-T4c TY1-3 a rebase voids the pending write", async () => {
    const { handle, view } = mount("x");
    type(view, "a");
    releaseFrame();
    const peer = A.change(A.merge(A.init<Doc>(), handle.doc()), (d) =>
      A.splice(d, ["text"], 0, 0, ">"),
    );
    handle.update((d) => A.merge(d, peer));
    expect(handle.doc().text).toBe(">xa");
    type(view, "c");
    await wait(0);
    expectWaiting(handle, ">xa");
    await paint();
    expect(handle.doc().text).toBe(">xac");
  });

  it("TY1-T6 TY1-5 the unsaved state and the file follow a key within the deadline", async () => {
    const { handle, view } = mount();
    const onDirty = vi.fn();
    const writeProjection = vi.fn(async () => {});
    const projection = startProjection(handle, { writeProjection }, { onDirty });
    await wait(0);
    writeProjection.mockClear(); // the write at open
    type(view, "d");
    await wait(99);
    expectWaiting(handle, "");
    expect(onDirty).not.toHaveBeenCalled();
    await wait(1);
    expect(onDirty.mock.calls).toEqual([[true]]);
    expect(writeProjection).not.toHaveBeenCalled();
    await wait(300);
    expect(writeProjection).toHaveBeenCalledExactlyOnceWith("main.typ", "d", expect.any(String));
    projection.stop();
  });

  it("TY1-T7 TY1-7 a composition does not delay the deadline", async () => {
    const { handle, view } = mount();
    const before = changes(handle);
    view.contentDOM.dispatchEvent(new CompositionEvent("compositionstart"));
    expect(view.compositionStarted).toBe(true);
    type(view, "é", "input.type.compose");
    const state = view.state;
    await wait(99);
    expectWaiting(handle, "");
    await wait(1);
    expect(handle.doc().text).toBe("é");
    expect(changes(handle) - before).toBe(1);
    expect(view.compositionStarted, "the composition is still open").toBe(true);
    expect(view.state, "the editor is left alone").toBe(state);
    view.contentDOM.dispatchEvent(new CompositionEvent("compositionend"));
  });
});
