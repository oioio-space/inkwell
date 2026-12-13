import { next as A } from "@automerge/automerge";

/**
 * Whether `doc` holds every change of `heads` (applied, not merely received and staged): the answer of `A.hasHeads`,
 * at the cost of a lookup in the change graph (OP1r, C1).
 *
 * `A.hasHeads` asks `getChangeByHash` per head, which rebuilds the whole change from the document's columns: about
 * 250 ms for a 1 MiB change, on every call. `getChangeMetaByHash` reads the same change graph without its operations
 * (0.09 ms on that document) and, like `getChangeByHash`, knows no staged change. `A.getMissingDeps` is as cheap but
 * does not name a staged head, so it would call a peer's received-but-unapplied heads held.
 * An undecodable hash throws, as `A.hasHeads` does. frontend/src asks this question here only (gate OP1r).
 */
export function holdsHeads(doc: A.Doc<unknown>, heads: readonly string[]): boolean {
  const backend = A.getBackend(doc);
  return heads.every((hash) => backend.getChangeMetaByHash(hash) != null);
}
