// PR1a: the real remote-cursor extension in a bare CodeMirror editor (no instance, no presence), bundled by
// remote-caret.spec.ts, so a test can draw another person's caret and insert text a few milliseconds later: the window
// in which WebKit misplaced the insertion (docs/plans/2026-11-30-pr1a-remote-carets-layer.md), shorter than a
// presence update's way through two instances.
import { EditorState } from "@codemirror/state";
import { drawSelection, EditorView } from "@codemirror/view";
import { remoteCursors, setRemoteCursors } from "../../src/editor/remoteCursors";

const parent = document.getElementById("ed");
if (!parent) throw new Error("remoteCaretPage: no #ed");
const view = new EditorView({
  state: EditorState.create({
    doc: "Texte du premier profil.",
    extensions: [remoteCursors(), drawSelection(), EditorView.lineWrapping],
  }),
  parent,
});

/** What the page offers its spec, on `globalThis.pr1a`. */
export interface Pr1a {
  text: () => string;
  /** Draws one other person's caret at `head` (and selection from `anchor`), as `presence.ts`'s `refresh` does. */
  show: (head: number, anchor?: number) => void;
  /** Where the editor puts position `pos` on screen (CodeMirror's own measure), to compare a marker with. */
  coords: (pos: number) => { left: number; top: number } | null;
}

const pr1a: Pr1a = {
  text: () => view.state.doc.toString(),
  show: (head, anchor = head) =>
    view.dispatch({
      effects: setRemoteCursors.of([{ peerId: "premier", name: "Premier", anchor, head }]),
    }),
  coords: (pos) => view.coordsAtPos(pos),
};
Object.assign(globalThis, { pr1a });
