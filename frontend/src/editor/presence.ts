import { getCursor, getCursorPosition } from "@automerge/automerge";
import { type DocHandle, Presence } from "@automerge/automerge-repo";
import type { Extension } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { presenceName } from "@inkwell/protocol";
import { closePublisher } from "../workspace/closePage";
import { whenWritten } from "./amSync";
import { type RemoteCursor, setRemoteCursors } from "./remoteCursors";

type Doc = { text: string };

/**
 * What each person broadcasts: who they are, the G node of the file they show (PF-1: a node id, never a path;
 * absent when the file has none, PF-2) and where their selection is.
 */
export type CursorState = { name: string; file?: string; anchor?: string; head?: string };

/** A person currently present in the document; `file` is the G node id they announced. */
export type Person = { peerId: string; name: string; file?: string };

const PATH = ["text"];

/**
 * What a person announces when they start (PF-1, PF-2, PF-4): the name without the code points of H, and the G node of
 * the file shown, absent while the file has none.
 */
export function initialPresence(me: { name: string; node?: string | undefined }): CursorState {
  return { name: presenceName(me.name), ...(me.node ? { file: me.node } : {}) };
}

/**
 * PF-1, PF-2: announces the G node of the file shown once it is known or when it changes, and withdraws it when the
 * file has none any more. Presence has no way to remove a channel (an `undefined` value would make every peer
 * refuse the update, PF-5), so a withdrawal says goodbye and announces the state again without `file`.
 */
export function announcePlace(
  presence: Presence<CursorState, Doc>,
  node: string | undefined,
): void {
  const state = presence.getLocalState();
  if (state.file === node) return;
  if (node) {
    presence.broadcast("file", node);
    return;
  }
  const { file: _withdrawn, ...rest } = state;
  presence.stop();
  presence.start({ initialState: rest });
}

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
  const presence = new Presence<CursorState, Doc>({ handle });
  presence.start({ initialState: initialPresence(me) });
  const unregister = closePublisher(
    () => presence.stop(),
    () => presence.start({ initialState: presence.getLocalState() }),
  );

  const refresh = () => {
    const states = Object.values(presence.getPeerStates().value);
    onPeople(
      states.map((p) => ({
        peerId: p.peerId,
        name: p.value.name,
        ...(p.value.file ? { file: p.value.file } : {}),
      })),
    );
    const view = getView();
    const doc = handle.doc();
    if (!view || !doc) return;
    const cursors: RemoteCursor[] = [];
    for (const peer of states) {
      const { name, anchor, head } = peer.value;
      if (peer.value.file && peer.value.file !== presence.getLocalState().file) continue;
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
  for (const event of ["update", "snapshot", "goodbye", "pruning"] as const)
    presence.on(event, refresh);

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
    presence.broadcast("anchor", getCursor(doc, PATH, sel.anchor));
    presence.broadcast("head", getCursor(doc, PATH, sel.head));
  };
  const extension = EditorView.updateListener.of((u) => {
    if ((!u.selectionSet && !u.docChanged) || cursorQueued) return;
    cursorQueued = true;
    whenWritten(handle, sendCursor);
  });

  return {
    extension,
    rename: (name) => presence.broadcast("name", presenceName(name)),
    place: (node) => announcePlace(presence, node),
    stop: () => {
      stopped = true;
      unregister();
      handle.off("change", onDocumentChange);
      presence.stop();
    },
  };
}
