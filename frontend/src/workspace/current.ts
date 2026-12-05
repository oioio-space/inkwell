import type { DocHandle } from "@automerge/automerge-repo";
import type { FileType, Opening } from "../extensions";
import type { PendingText } from "../store/pendingText";
import type { ReadOnlyReason } from "./readOnly";

/**
 * K1, the one « current file » (plan ED1 §9): the file shown, whatever its kind. Everything that
 * follows the file shown (the editor, the preview and Present of the entry, the history, the status
 * bar, Problems, presence) reads it, never a pick of its own among the root, the opened file and a
 * variant.
 */
export interface CurrentFile<D = { text: string }> {
  path: string;
  /** Its node in G, once published (FM1 keeps the context through a rename by it). */
  node: string | undefined;
  /** The registry's file type. */
  kind: FileType | undefined;
  /** Whether it is the project's compile entry (`entryPath(G)`). */
  isEntry: boolean;
  /** The document shown: the variant of this file if one is open, else its own (the root for the entry). */
  handle: DocHandle<D> | undefined;
  /** Its own document, whatever variant is open: its history's (the root for the entry). */
  own: DocHandle<D> | undefined;
  /**
   * Shown on its text before its document is built (OP1): its view edits it, and keeps it once
   * `own` is built (the view is not remade then).
   */
  pending: PendingText<D> | undefined;
  /** Why it cannot be edited (K8), undefined when it can. */
  readOnly: ReadOnlyReason | undefined;
  /** How it opens (its type and viewer, ADR 0027); undefined for the entry, which the editor shows. */
  opening: Opening | undefined;
  /** Its text when it is shown without a document (too big, or not yet read into one). */
  text: string | undefined;
  /** It could not be read; it is over what a document holds. */
  failed: boolean;
  large: boolean;
}

/** How a file other than the entry was read (the workspace's opened file). */
export interface Shown<D> {
  opening: Opening;
  handle?: DocHandle<D> | undefined;
  pending?: PendingText<D> | undefined;
  text?: string | undefined;
  failed?: boolean | undefined;
  large?: boolean | undefined;
}

/** What the current file is made of. */
export interface CurrentInputs<D> {
  path: string;
  entry: string;
  /** The project's root document: the entry's own. */
  root: DocHandle<D> | undefined;
  /** How `path` was read and opened (not the entry), with its own document if it has one. */
  shown: Shown<D> | undefined;
  /** The open variants, by the path of the file each was forked from. */
  variants: ReadonlyMap<string, DocHandle<D>>;
  node?: string | undefined;
  kind?: FileType | undefined;
  readOnly?: ReadOnlyReason | undefined;
}

/** The current file for `path`: its own handle, the variant of that file, never another file's. */
export function currentFile<D>(i: CurrentInputs<D>): CurrentFile<D> {
  const isEntry = i.path === i.entry;
  const shown = isEntry ? undefined : i.shown;
  const own = isEntry ? i.root : shown?.handle;
  return {
    path: i.path,
    node: i.node,
    kind: i.kind,
    isEntry,
    handle: i.variants.get(i.path) ?? own,
    own,
    pending: shown?.pending,
    readOnly: i.readOnly,
    opening: shown?.opening,
    text: shown?.text,
    failed: shown?.failed === true,
    large: shown?.large === true,
  };
}

/**
 * `next`, or `previous` when they hold the same values: the current file is a value, and its
 * identity changes only with it. The shell hands `file.handle` and `file.path` to the viewer as
 * getters on the object, so a new object with the same values (an unrelated refresh, such as the
 * banners after every edit) would rerun the viewer's opening and reset its view (the grid's
 * selection and focus).
 */
export function sameOrNext<D>(
  previous: CurrentFile<D> | undefined,
  next: CurrentFile<D>,
): CurrentFile<D> {
  if (!previous) return next;
  for (const key of Object.keys(next) as (keyof CurrentFile<D>)[])
    if (previous[key] !== next[key]) return next;
  return previous;
}
