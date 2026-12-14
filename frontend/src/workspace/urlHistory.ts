import { next as A } from "@automerge/automerge";
import { tryParseBlobContent } from "@inkwell/protocol";
import { documentIdOf } from "../net/scope";
import type { IndexDoc } from "../store/genesis";

/**
 * What G's history says of the nodes it named (FM1a FD-1, FD-4; FM1b BN-3): every document id a node
 * ever named, with the actor of the change that first named it, and every blob node ever made, by node
 * id, with its actor; read incrementally from G's changes (each change decoded
 * once). A document no node names now, and that some node named, was removed: a file with that
 * genesis's bytes is never discovered again, and a claim whose node is absent is told apart (this
 * device's removal, or a peer's) by that actor. The same for a blob node: its id, from the file's hash,
 * size and path, is how FD-1's condition 9 knows a removed file.
 */
export class UrlHistory {
  #seen: A.Doc<IndexDoc> | undefined;
  readonly #ever = new Map<string, string>();
  readonly #blobs = new Map<string, string>();

  /** Reads the changes G gained since the last call. */
  update(doc: A.Doc<IndexDoc>): void {
    let changes: Uint8Array[];
    try {
      changes = this.#seen ? A.getChanges(this.#seen, doc) : A.getAllChanges(doc);
    } catch {
      // Not a descendant of what was read (a replaced G): read it whole.
      this.#ever.clear();
      this.#blobs.clear();
      changes = A.getAllChanges(doc);
    }
    for (const bytes of changes) {
      const change = A.decodeChange(bytes);
      // The nodes this change made, by the id of their map (« counter@actor »): operation i of the change
      // has the counter startOp + i.
      const made = new Map<string, string>();
      change.ops.forEach((op, i) => {
        if (op.action === "makeMap" && op.key !== undefined)
          made.set(`${change.startOp + i}@${change.actor}`, op.key);
        if (op.action !== "set" || typeof op.value !== "string") return;
        if (op.key === "url") {
          const id = documentIdOf(op.value);
          if (id !== undefined && !this.#ever.has(id)) this.#ever.set(id, change.actor);
        } else if (op.key === "content") {
          // A node's creation: its map is made in this very change (a replacement is no new node).
          const node = made.get(String(op.obj));
          const content = node === undefined ? undefined : tryParseBlobContent(op.value);
          if (node !== undefined && content && !this.#blobs.has(node))
            this.#blobs.set(node, change.actor);
        }
      });
    }
    this.#seen = doc;
  }

  /** The documents some node named and none names now, each with the actor that named it first. */
  removed(current: ReadonlySet<string>): Map<string, string> {
    const out = new Map<string, string>();
    for (const [id, actor] of this.#ever) if (!current.has(id)) out.set(id, actor);
    return out;
  }

  /** The blob nodes some change made and none holds now (`current`: the ids of G's nodes), by node id. */
  removedBlobs(current: ReadonlySet<string>): Map<string, string> {
    const out = new Map<string, string>();
    for (const [id, actor] of this.#blobs) if (!current.has(id)) out.set(id, actor);
    return out;
  }
}
