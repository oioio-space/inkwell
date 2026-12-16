import { next as A } from "@automerge/automerge";
import { tryParseBlobContent } from "@inkwell/protocol";
import { documentIdOf } from "../net/scope";
import { newestOpFirst } from "../store/fileIndex";
import type { IndexDoc } from "../store/genesis";
import { holdsHeads } from "../store/heads";

/** BN-12: the versions kept per blob node, the newest. */
export const MAX_VERSIONS = 256;

/**
 * BN-12: one version of a blob node, a well-formed `content` value (BN-4) some change wrote to it: its creation, a
 * replacement, or a value that lost a concurrent write.
 */
export interface BlobVersionRecord {
  /** The value written, whole (`blake3:<hash>:<size>`), as G's history holds it. */
  content: string;
  /** Its hash and size, parsed once (the size is shown, never written back). */
  hash: string;
  size: number;
  /** The op that wrote it: its counter and actor (« counter@actor »), the order Automerge picks a winner by. */
  counter: number;
  actor: string;
  /** The ops whose values this one replaced (Automerge's `pred`): what was the winner where it was written. */
  pred: readonly string[];
  /** The change's time, in milliseconds, as its author wrote it: shown, never an order. */
  time: number;
}

/** What one {@link UrlHistory.update} did: nothing new, the changes G gained, or G read whole (first, concurrent or replaced). */
export type HistoryRead = "unchanged" | "gained" | "whole";

/**
 * What G's history says of the nodes it named (FM1a FD-1, FD-4; FM1b BN-3): every document id a node
 * ever named, with the actor of the change that first named it, and every blob node ever made, by node
 * id, with its actor; read incrementally from G's changes (each change decoded
 * once). A document no node names now, and that some node named, was removed: a file with that
 * genesis's bytes is never discovered again, and a claim whose node is absent is told apart (this
 * device's removal, or a peer's) by that actor. The same for a blob node: its id, from the file's hash,
 * size and path, is how FD-1's condition 9 knows a removed file. In the same pass, the versions of each blob node
 * (BN-12): every well-formed `content` value written to it, newest first by op order, the last 256.
 */
export class UrlHistory {
  #seen: A.Doc<IndexDoc> | undefined;
  /**
   * The heads the last read reached: its backend's, not `#seen`'s own. The snapshots of one document share a backend
   * changed in place, and a read of it runs to its end, past an older snapshot's heads; the next read starts there.
   */
  #reached: A.Heads = [];
  readonly #ever = new Map<string, string>();
  readonly #blobs = new Map<string, string>();
  /** The node each map of G is (its object id « counter@actor » → its key), for the `content` ops on it. */
  readonly #nodeOf = new Map<string, string>();
  /** BN-12: the versions of each blob node, newest first, at most {@link MAX_VERSIONS}. */
  readonly #versions = new Map<string, BlobVersionRecord[]>();

  /**
   * Reads the changes G gained since the last call, forward only; says what it read. An older doc than the one read
   * reads nothing (`unchanged`), a concurrent or replaced one is read whole from cleared maps (`whole`).
   */
  update(doc: A.Doc<IndexDoc>): HistoryRead {
    const seen = this.#seen;
    // Taken in the same synchronous step as the read below: what this read reaches.
    const backend = A.getBackend(doc);
    const end = backend.getHeads();
    if (seen && sameHeads(this.#reached, end)) return "unchanged";
    let changes: Uint8Array[];
    let read: HistoryRead;
    if (seen === undefined) {
      changes = backend.getChanges([]);
      read = "whole";
    } else if (holdsHeads(doc, this.#reached)) {
      // A descendant of what was read: only what it gained.
      changes = backend.getChanges(this.#reached);
      read = "gained";
    } else if (holdsHeads(seen, A.getHeads(doc))) {
      // An older doc than what was read: nothing new, and `#seen` stays at the newer one (a change is read once).
      return "unchanged";
    } else {
      // Concurrent with what was read, or replaced: read it whole, from empty maps.
      this.#ever.clear();
      this.#blobs.clear();
      this.#nodeOf.clear();
      this.#versions.clear();
      changes = backend.getChanges([]);
      read = "whole";
    }
    /** BN-12: the versions this read found, by node, merged into each node's list once, after the pass. */
    const found = new Map<string, BlobVersionRecord[]>();
    for (const bytes of changes) {
      const change = A.decodeChange(bytes);
      // The nodes this change made, by the id of their map (« counter@actor »): operation i of the change
      // has the counter startOp + i.
      const made = new Map<string, string>();
      change.ops.forEach((op, i) => {
        if (op.action === "makeMap" && op.key !== undefined) {
          made.set(`${change.startOp + i}@${change.actor}`, op.key);
          this.#nodeOf.set(`${change.startOp + i}@${change.actor}`, op.key);
        }
        if (op.action !== "set" || typeof op.value !== "string") return;
        if (op.key === "url") {
          const id = documentIdOf(op.value);
          if (id !== undefined && !this.#ever.has(id)) this.#ever.set(id, change.actor);
        } else if (op.key === "content") {
          // A node's creation: its map is made in this very change (a replacement is no new node).
          const node = made.get(String(op.obj));
          const content = tryParseBlobContent(op.value);
          if (node !== undefined && content && !this.#blobs.has(node))
            this.#blobs.set(node, change.actor);
          const at = this.#nodeOf.get(String(op.obj));
          if (at === undefined || !content) return;
          const record: BlobVersionRecord = {
            content: op.value,
            ...content,
            counter: change.startOp + i,
            actor: change.actor,
            pred: op.pred ?? [],
            time: change.time * 1000,
          };
          const list = found.get(at);
          if (list) list.push(record);
          else found.set(at, [record]);
        }
      });
    }
    for (const [node, records] of found) this.#keep(node, records);
    this.#seen = doc;
    this.#reached = end;
    return read;
  }

  /** BN-12: `records` among the versions of node `node`, in op order, the newest {@link MAX_VERSIONS} kept. */
  #keep(node: string, records: readonly BlobVersionRecord[]): void {
    const list = newestOpFirst([...(this.#versions.get(node) ?? []), ...records]);
    if (list.length > MAX_VERSIONS) list.length = MAX_VERSIONS;
    this.#versions.set(node, list);
  }

  /** BN-12: the versions of blob node `node`, newest first by op order (counter, then actor), the last 256. */
  versions(node: string): readonly BlobVersionRecord[] {
    return this.#versions.get(node) ?? [];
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

/** Whether two sets of heads are the same (Automerge gives them sorted). */
function sameHeads(a: A.Heads, b: A.Heads): boolean {
  return a.length === b.length && a.every((h, i) => h === b[i]);
}
