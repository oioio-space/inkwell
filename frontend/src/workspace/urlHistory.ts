import { next as A } from "@automerge/automerge";
import { documentIdOf } from "../net/scope";
import type { IndexDoc } from "../store/genesis";

/**
 * What G's history says of the documents its nodes named (FM1a FD-1, FD-4): every document id a node
 * ever named, with the actor of the change that first named it, read incrementally from G's changes
 * (each change decoded once). A document no node names now, and that some node named, was removed:
 * a file with that genesis's bytes is never discovered again, and a claim whose node is absent is
 * told apart (this device's removal, or a peer's) by that actor.
 */
export class UrlHistory {
  #seen: A.Doc<IndexDoc> | undefined;
  readonly #ever = new Map<string, string>();

  /** Reads the changes G gained since the last call. */
  update(doc: A.Doc<IndexDoc>): void {
    let changes: Uint8Array[];
    try {
      changes = this.#seen ? A.getChanges(this.#seen, doc) : A.getAllChanges(doc);
    } catch {
      // Not a descendant of what was read (a replaced G): read it whole.
      this.#ever.clear();
      changes = A.getAllChanges(doc);
    }
    for (const bytes of changes) {
      const change = A.decodeChange(bytes);
      for (const op of change.ops) {
        if (op.action !== "set" || op.key !== "url" || typeof op.value !== "string") continue;
        const id = documentIdOf(op.value);
        if (id !== undefined && !this.#ever.has(id)) this.#ever.set(id, change.actor);
      }
    }
    this.#seen = doc;
  }

  /** The documents some node named and none names now, each with the actor that named it first. */
  removed(current: ReadonlySet<string>): Map<string, string> {
    const out = new Map<string, string>();
    for (const [id, actor] of this.#ever) if (!current.has(id)) out.set(id, actor);
    return out;
  }
}
