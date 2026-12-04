import { next as A } from "@automerge/automerge";
import {
  type AutomergeUrl,
  type BinaryDocumentId,
  type DocHandle,
  type DocumentId,
  interpretAsDocumentId,
  type Repo,
  stringifyAutomergeUrl,
} from "@automerge/automerge-repo";
import {
  fileActor,
  fileDocumentId,
  fileNodeId,
  fromHex,
  indexActor,
  indexDocumentId,
  mainNodeId,
  toHex,
} from "@inkwell/protocol";
import type { Meta } from "../history/types";
import { MAIN_PATH } from "./fileIndex";

/**
 * The deterministic geneses of a project's index G (ADR 0030 §3) and of each of its text files
 * (ED1 rule ED-1, ADR 0047, spec §4.10.1). Every device computes the same bytes, and so the same
 * documentId, from the project id and the content: two devices that adopt the same file get one
 * document, never two, and a peer checks a document's first change against its id (ED-5).
 */

/** A text file's document: its text (UTF-8, LF, as Go decodes the file) and its adoption path. */
/**
 * A file document's one shape (K3d), the root's too: its text, and the `meta` the history keeps
 * (versions, variants, the claim of who wrote under an actor). G has another shape and no claim.
 */
export type FileDoc = { text: string; origin?: A.ImmutableString; meta?: Meta };

/**
 * The one test of a document's value (ED1 round 3, B2): it exists and its `text` is a string.
 * Anything else (no document yet, a missing `text`, a list) is refused wherever a text is taken
 * from a document: binding a file, projecting it, counting ED-13's characters. Never read as "".
 */
export const isFileDoc = (doc: unknown): doc is FileDoc =>
  typeof doc === "object" && doc !== null && typeof (doc as { text?: unknown }).text === "string";

/** A document's text through {@link isFileDoc}: undefined for anything that is not a file document. */
export const textOf = (doc: unknown): string | undefined => (isFileDoc(doc) ? doc.text : undefined);

/** A node of the index (ADR 0023): a folder, a text file (its document) or a blob. */
export type IndexNode = {
  type: A.ImmutableString;
  name: A.ImmutableString;
  parent: A.ImmutableString | null;
  url?: A.ImmutableString;
  at?: number;
};
/** The index G: its schema, its nodes by id (32 hex), the packages. */
export type IndexDoc = {
  schema: number;
  nodes: Record<string, IndexNode>;
  packages: Record<string, unknown>;
};

/** What the anchor reads of a change: its header (a decoded change, or a document's change metadata). */
export type ChangeHead = Pick<A.ChangeMetadata, "actor" | "seq" | "startOp" | "time" | "deps"> & {
  hash?: string | undefined;
};

/** A genesis: its one change, its hash, and the document it founds. */
export interface Genesis {
  change: Uint8Array;
  hash: string;
  documentId: DocumentId;
  url: AutomergeUrl;
  /** The genesis actor, hex: written by this change only (ED-1). */
  actor: string;
}
export interface FileGenesis extends Genesis {
  path: string;
  text: string;
  /** The text node that publishes it in G (32 hex). */
  nodeId: string;
}
export interface IndexGenesis extends Genesis {
  /** The node of main.typ, pointing at the root (32 hex). */
  mainNodeId: string;
}

const str = (s: string) => new A.ImmutableString(s);

/** One change of `actor`, seq 1, startOp 1, time 0, deps []: what `build` writes, and its hash. */
function genesisChange<T>(
  actor: string,
  build: (d: T) => void,
): { change: Uint8Array; hash: string } {
  const doc = A.change(A.init<T>({ actor }), { time: 0 }, build);
  const change = A.getLastLocalChange(doc);
  // The document holds this one change, so its one head is the change's hash. Never
  // `A.decodeChange(change).hash`: it decodes every op into JS objects, 1.8 s for a 1 MiB file (MF1).
  const heads = A.getHeads(doc);
  const hash = heads.length === 1 ? heads[0] : undefined;
  if (!change || !hash) throw new Error("empty genesis");
  return { change, hash };
}

/** ED-1: the genesis of the file at `path` holding `text`, in the project `projectId`. */
export function fileGenesis(projectId: Uint8Array, path: string, text: string): FileGenesis {
  const actor = toHex(fileActor(projectId));
  const { change, hash } = genesisChange<FileDoc>(actor, (d) => {
    d.text = text;
    d.origin = str(path);
  });
  const id = fileDocumentId(projectId, fromHex(hash));
  const documentId = interpretAsDocumentId(id as BinaryDocumentId);
  return {
    change,
    hash,
    actor,
    documentId,
    url: stringifyAutomergeUrl(documentId),
    path,
    text,
    nodeId: toHex(fileNodeId(id)),
  };
}

/** ADR 0030 §3: the index G of the project whose root is `rootUrl`. */
export function indexGenesis(projectId: Uint8Array, rootUrl: AutomergeUrl): IndexGenesis {
  const actor = toHex(indexActor(projectId));
  const main = toHex(mainNodeId(rootUrl));
  const { change, hash } = genesisChange<IndexDoc>(actor, (d) => {
    d.schema = 1;
    d.nodes = {
      [main]: { type: str("text"), name: str(MAIN_PATH), parent: null, url: str(rootUrl) },
    };
    d.packages = {};
  });
  const documentId = interpretAsDocumentId(indexDocumentId(fromHex(hash)) as BinaryDocumentId);
  return {
    change,
    hash,
    actor,
    documentId,
    url: stringifyAutomergeUrl(documentId),
    mainNodeId: main,
  };
}

/**
 * ED-5: whether `change` (decoded) is the genesis of the file document `documentId`: the actor aF,
 * seq 1, startOp 1, time 0, deps [], and its hash derives the document's id.
 */
export function isFileGenesis(
  projectId: Uint8Array,
  documentId: string,
  change: ChangeHead,
): boolean {
  return (
    change.actor === toHex(fileActor(projectId)) &&
    change.seq === 1 &&
    change.startOp === 1 &&
    change.time === 0 &&
    change.deps.length === 0 &&
    !!change.hash &&
    interpretAsDocumentId(fileDocumentId(projectId, fromHex(change.hash)) as BinaryDocumentId) ===
      documentId
  );
}

/**
 * Loads a genesis into `repo` locally (ED-2, ED-15): the document `g` founds, with whatever this
 * device already stored of it, merged, never replaced. Nothing is announced: the share policy
 * admits it only once a node of G names it. The handle's own actor, not the genesis actor, makes
 * every later change (ED-1).
 *
 * The stored document is read before the import: automerge-repo 2.5.6 marks an imported handle
 * ready at once, so no later `find` reads the storage (ED1-C1). A handle already held has it, or
 * is asking the network after finding nothing stored.
 */
export async function openGenesis<T>(repo: Repo, g: Genesis): Promise<DocHandle<T>> {
  const held = Object.hasOwn(repo.handles, g.documentId);
  const stored = held
    ? null
    : await repo.storageSubsystem?.loadDoc<T>(g.documentId).catch(() => null);
  const handle = repo.import<T>(g.change, { docId: g.documentId });
  if (stored) handle.update((d) => A.merge(d, stored));
  // A handle a `find` left asking the network (not stored here) holds the genesis now: it is
  // ready, never later wiped as unavailable.
  if (!handle.isReady()) handle.doneLoading();
  return handle;
}
