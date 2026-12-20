import { getCursor, getCursorPosition } from "@automerge/automerge";
import type { DocHandle } from "@automerge/automerge-repo";
import type { Extension } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { whenWritten } from "./amSync";
import { type RemoteCursor, setRemoteCursors } from "./remoteCursors";
import { leasePresence, type Person } from "./sharedPresence";

type Doc = { text: string };

const PATH = ["text"];

/**
 * Shares this person's selection as Automerge cursors (stable under concurrent
 * edits) and shows everyone else's. Presence is never persisted (design doc:
 * "La présence n'est jamais enregistrée").
 */
export function presenceSync(
  handle: DocHandle<Doc>,
  /** Who announces, and the G node of the file shown on this document (K1; none yet: nothing announced): only its cursors show here. */
  me: { id: string; name: string; node?: string | undefined },
  getView: () => EditorView | undefined,
  onPeople: (people: Person[]) => void = () => {},
): {
  extension: Extension;
  rename: (name: string) => void;
  /** Announces the node of the file shown, once it has one (PF-2). */
  place: (node: string | undefined) => void;
  stop: () => void;
} {
  const lease = leasePresence(handle, me);

  const refresh = () => {
    const states = lease.peers();
    onPeople(lease.people());
    const view = getView();
    const doc = handle.doc();
    if (!view || !doc) return;
    const cursors: RemoteCursor[] = [];
    for (const peer of states) {
      const { name, anchor, head } = peer.value;
      if (peer.value.file && peer.value.file !== lease.file()) continue;
      if (!anchor || !head) continue;
      try {
        cursors.push({
          peerId: peer.peerId,
          name,
          anchor: getCursorPosition(doc, PATH, anchor),
          head: getCursorPosition(doc, PATH, head),
        });
      } catch {
        // Cursor refers to text this replica has not received yet: skip until next update.
      }
    }
    view.dispatch({ effects: setRemoteCursors.of(cursors) });
  };
  lease.listen(refresh);

  // A cursor may arrive before the text it refers to. Retry once that text arrives.
  let stopped = false;
  const onDocumentChange = () =>
    queueMicrotask(() => {
      if (!stopped) refresh();
    });
  handle.on("change", onDocumentChange);

  // A cursor is a place in the document: it is taken once the keys typed before it are written
  // (amSync writes them after the paint), else it would point one character off.
  let cursorQueued = false;
  const sendCursor = () => {
    cursorQueued = false;
    const view = getView();
    const doc = handle.doc();
    if (stopped || !view || !doc) return;
    const sel = view.state.selection.main;
    lease.broadcast("anchor", getCursor(doc, PATH, sel.anchor));
    lease.broadcast("head", getCursor(doc, PATH, sel.head));
  };
  const extension = EditorView.updateListener.of((u) => {
    if ((!u.selectionSet && !u.docChanged) || cursorQueued) return;
    cursorQueued = true;
    whenWritten(handle, sendCursor);
  });

  return {
    extension,
    rename: lease.rename,
    place: lease.place,
    stop: () => {
      stopped = true;
      handle.off("change", onDocumentChange);
      lease.release();
    },
  };
}
