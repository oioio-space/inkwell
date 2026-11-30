import { EditorState } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { afterEach, describe, expect, it } from "vitest";
import { remoteCursorField, remoteCursors, setRemoteCursors } from "./remoteCursors";

describe("remote cursors", () => {
  it("maps a remote cursor through a concurrent local edit", () => {
    let state = EditorState.create({ doc: "bonjour le monde", extensions: [remoteCursorField] });
    state = state.update({
      effects: setRemoteCursors.of([{ peerId: "b", name: "Paul", anchor: 8, head: 10 }]),
    }).state;
    state = state.update({ changes: { from: 0, insert: "Oh, " }, userEvent: "input.type" }).state;

    const [cursor] = state.field(remoteCursorField);
    expect(cursor).toMatchObject({ peerId: "b", anchor: 12, head: 14 });
  });

  it("clamps cursors announced beyond the end of the document", () => {
    let state = EditorState.create({ doc: "abc", extensions: [remoteCursorField] });
    state = state.update({
      effects: setRemoteCursors.of([{ peerId: "b", name: "Paul", anchor: 99, head: 99 }]),
    }).state;
    expect(state.field(remoteCursorField)[0]).toMatchObject({ anchor: 3, head: 3 });
  });
});

// PR1a (docs/plans/2026-11-30-pr1a-remote-carets-layer.md): another person's caret and selection are drawn beside the
// editable text, never in it. A widget or a mark inside `.cm-content` is a node of the contenteditable, and WebKit
// moves its insertion point to the line start when that node is redrawn just before text arrives without a key event
// (insertText, IME, dictation).
describe("PR1a remote carets and selections", () => {
  let view: EditorView | undefined;
  afterEach(() => {
    view?.destroy();
    view = undefined;
  });
  const withPeople = () => {
    const parent = document.createElement("div");
    document.body.append(parent);
    const v = new EditorView({
      state: EditorState.create({
        doc: "Texte du premier profil.\nPuis le deuxième.",
        extensions: [remoteCursors()],
      }),
      parent,
    });
    view = v;
    v.dispatch({
      effects: setRemoteCursors.of([
        { peerId: "a", name: "Premier", anchor: 0, head: 0 },
        { peerId: "b", name: "Paul", anchor: 6, head: 16 },
      ]),
    });
    return v;
  };

  it("PR1a no remote caret, name or selection is a descendant of .cm-content", () => {
    const inside = withPeople().contentDOM.querySelectorAll(
      ".cm-remote-caret, .cm-remote-name, .cm-remote-selection",
    );
    expect([...inside].map((e) => e.className)).toEqual([]);
  });

  it("PR1a remote carets and selections have their own layers beside the text", () => {
    const v = withPeople();
    for (const cls of ["cm-remoteSelectionLayer", "cm-remoteCaretLayer"]) {
      const layer = v.scrollDOM.querySelector(`:scope > .${cls}`);
      expect(layer, cls).not.toBeNull();
      expect(v.contentDOM.contains(layer), cls).toBe(false);
      expect(layer?.getAttribute("aria-hidden"), cls).toBe("true");
    }
  });
});
