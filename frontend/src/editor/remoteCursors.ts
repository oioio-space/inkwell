import { EditorSelection, type Extension, StateEffect, StateField } from "@codemirror/state";
import {
  EditorView,
  type LayerMarker,
  layer,
  RectangleMarker,
  type ViewUpdate,
} from "@codemirror/view";
import { PERSON_COLORS, personIndex } from "../ui/people";

/** Where another person's cursor is, already resolved to document offsets. */
export interface RemoteCursor {
  peerId: string;
  name: string;
  anchor: number;
  head: number;
}

/** Replaces the set of remote cursors (from presence updates). */
export const setRemoteCursors = StateEffect.define<RemoteCursor[]>();

/** Remote cursors, mapped through every edit until the next presence update. */
export const remoteCursorField = StateField.define<RemoteCursor[]>({
  create: () => [],
  update(cursors, tr) {
    for (const e of tr.effects) {
      if (e.is(setRemoteCursors)) {
        const max = tr.state.doc.length;
        return e.value.map((c) => ({
          ...c,
          anchor: Math.min(c.anchor, max),
          head: Math.min(c.head, max),
        }));
      }
    }
    if (!tr.docChanged) return cursors;
    return cursors.map((c) => ({
      ...c,
      anchor: tr.changes.mapPos(c.anchor, 1),
      head: tr.changes.mapPos(c.head, 1),
    }));
  },
});

/**
 * Another person's caret with their name, drawn in a layer beside the editable text, never in it: a node inside the
 * contenteditable moved WebKit's insertion point to the line start for text arriving without a key event (PR1a,
 * docs/plans/2026-11-30-pr1a-remote-carets-layer.md). The caret is CodeMirror's own RectangleMarker (placed through
 * CSSOM properties: the CSP forbids style attributes, not `element.style`) with the name label appended.
 */
class CaretMarker implements LayerMarker {
  constructor(
    readonly name: string,
    readonly rect: RectangleMarker,
  ) {}

  eq(other: LayerMarker): boolean {
    return other instanceof CaretMarker && other.name === this.name && this.rect.eq(other.rect);
  }

  draw(): HTMLElement {
    const caret = this.rect.draw();
    const label = document.createElement("span");
    label.className = "cm-remote-name";
    label.textContent = this.name; // the name is always shown: colour is never the only cue
    caret.append(label);
    return caret;
  }

  update(dom: HTMLElement, prev: LayerMarker): boolean {
    return (
      prev instanceof CaretMarker && prev.name === this.name && this.rect.update(dom, prev.rect)
    );
  }
}

/**
 * Redraw when the cursors changed (an edit maps them, so it changes them too). CodeMirror itself redraws a layer on
 * geometry changes and on every DOM update, which also covers text moved sideways by another extension.
 */
const cursorsMoved = (u: ViewUpdate): boolean =>
  u.startState.field(remoteCursorField) !== u.state.field(remoteCursorField);

/** Other people's selections, behind the text. */
const selectionLayer = layer({
  above: false,
  class: "cm-remoteSelectionLayer",
  update: cursorsMoved,
  markers: (view) =>
    view.state
      .field(remoteCursorField)
      .filter((c) => c.anchor !== c.head)
      .flatMap((c) =>
        RectangleMarker.forRange(
          view,
          `cm-remote-selection cm-who-${personIndex(c.peerId)}`,
          EditorSelection.range(c.anchor, c.head),
        ),
      ),
});

/** Other people's carets and names, above the text. */
const caretLayer = layer({
  above: true,
  class: "cm-remoteCaretLayer",
  update: cursorsMoved,
  markers: (view) =>
    view.state
      .field(remoteCursorField)
      .flatMap((c) =>
        RectangleMarker.forRange(
          view,
          `cm-remote-caret cm-who-${personIndex(c.peerId)}`,
          EditorSelection.cursor(c.head, 1),
        ).map((r) => new CaretMarker(c.name, r)),
      ),
});

const slots = Object.fromEntries(
  PERSON_COLORS.map((color, i) => [`.cm-who-${i + 1}`, { "--who": color }]),
);

const theme = EditorView.baseTheme({
  ...slots,
  ".cm-remoteSelectionLayer, .cm-remoteCaretLayer": { pointerEvents: "none" },
  ".cm-remote-selection": { backgroundColor: "color-mix(in srgb, var(--who) 25%, transparent)" },
  ".cm-remote-caret": {
    borderLeft: "2px solid var(--who)",
    marginLeft: "-1px",
  },
  ".cm-remote-name": {
    position: "absolute",
    bottom: "100%",
    left: "-2px",
    padding: "0 4px",
    borderRadius: "4px 4px 4px 0",
    font: "600 11px/1.6 var(--font-ui)",
    whiteSpace: "nowrap",
    color: "#000",
    backgroundColor: "var(--who)",
  },
});

/** Shows other people's cursors and selections, each labelled with their name. */
export function remoteCursors(): Extension {
  return [remoteCursorField, selectionLayer, caretLayer, theme];
}
