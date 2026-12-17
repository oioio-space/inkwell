import { next as A } from "@automerge/automerge";
import type { DocHandle } from "@automerge/automerge-repo";

/** The metadata of each change {@link writeAt} makes, as `A.changeAt` takes it (an empty or undefined message is none). */
export interface WriteAtOptions {
  message?: string | undefined;
  time?: number;
}

/**
 * Writes `pieces` as of `heads`: each piece is one change, made on the previous one's (as a chain of
 * `A.changeAt` would), concurrent with whatever the document holds after `heads`. Returns the
 * document with them, and the heads of the last change written (undefined, and `doc` itself, when no
 * piece changed anything).
 *
 * The one way to write as of past heads (ES1, plan docs/plans/2026-12-17-es1-changeat-replay.md):
 * Automerge 3.5's `changeAt` on a document holding a later change can replay that change in the
 * document it returns (automerge/automerge#1270; the saved bytes are right). So the pieces are written
 * on a copy with the document's own actor, which makes the very same changes (W2), and those changes
 * are applied to `doc` the ordinary way, which materializes them right (W1). A piece that throws fails
 * the copy only: `doc` is untouched and writable (W3). ES2 makes this one `changeAt` again once a
 * stable Automerge carries the fix.
 */
export function writeAt<T>(
  doc: A.Doc<T>,
  heads: A.Heads,
  pieces: readonly A.ChangeFn<T>[],
  options: WriteAtOptions = {},
): { doc: A.Doc<T>; heads: A.Heads | undefined } {
  const { message, ...rest } = options;
  const meta: A.ChangeOptions<T> = !message ? rest : { ...rest, message };
  let scratch = A.clone(doc, { actor: A.getActorId(doc) });
  try {
    let at = heads;
    let written: A.Heads | undefined;
    for (const piece of pieces) {
      // A copy of the options each time: changeAt sets `time` on the object it is given.
      const made = A.changeAt(scratch, at, { ...meta }, piece);
      scratch = made.newDoc;
      if (made.newHeads) at = written = made.newHeads;
    }
    if (!written) return { doc, heads: undefined };
    const [next] = A.applyChanges(doc, A.getChanges(doc, scratch));
    return { doc: next, heads: written };
  } finally {
    A.free(scratch);
  }
}

/**
 * {@link writeAt} on a Repo handle, as `DocHandle.changeAt` would write (which it replaces, ES1): refused on a
 * handle that is not ready or is read-only (a view at fixed heads), then one `update`. Returns the heads of the
 * last change written, undefined when no piece changed anything.
 */
export function writeAtHandle<T>(
  handle: DocHandle<T>,
  heads: A.Heads,
  pieces: readonly A.ChangeFn<T>[],
  options: WriteAtOptions = {},
): A.Heads | undefined {
  if (!handle.isReady() || handle.isReadOnly())
    throw new Error(`the document ${handle.documentId} cannot be written as of past heads`);
  let written: A.Heads | undefined;
  handle.update((doc) => {
    const made = writeAt(doc, heads, pieces, options);
    written = made.heads;
    return made.doc;
  });
  return written;
}
