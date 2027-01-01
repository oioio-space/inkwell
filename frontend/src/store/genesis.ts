import { next as A } from "@automerge/automerge";
import {
  type AutomergeUrl,
  type BinaryDocumentId,
  type DocHandle,
  type DocumentId,
  documentIdToBinary,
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
  /** A blob node's one `content` scalar (spec §4.10.2 BN-1). */
  content?: A.ImmutableString;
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
  /**
   * The one change's bytes, encoded when first read (vectors, tests, a peer's anchor check): 0.3 s
   * for a 1 MiB file, never paid to open or seed a document (OP1).
   */
  readonly change: Uint8Array;
  /** The document holding the genesis alone, under the genesis actor; never changed (ED-1). */
  readonly doc: A.Doc<unknown>;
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

/**
 * One change of `actor`, seq 1, startOp 1, time 0, deps []: what `build` writes. Gives the document
 * it makes, its one head (the change's hash), and the change's bytes, encoded when first asked.
 */
function genesisChange<T>(
  actor: string,
  build: (d: T) => void,
): { doc: A.Doc<T>; hash: string; change: () => Uint8Array } {
  const doc = A.change(A.init<T>({ actor }), { time: 0 }, build);
  // The document holds this one change, so its one head is the change's hash. Never decoded to
  // read it: decoding turns every op into JS objects, 1.8 s for a 1 MiB file (MF1).
  const heads = A.getHeads(doc);
  const hash = heads.length === 1 ? heads[0] : undefined;
  if (!hash) throw new Error("empty genesis");
  let bytes: Uint8Array | undefined;
  const change = () => {
    bytes ??= A.getLastLocalChange(doc);
    if (!bytes) throw new Error("empty genesis");
    return bytes;
  };
  return { doc, hash, change };
}

/** ED-1: the genesis of the file at `path` holding `text`, in the project `projectId`. */
export function fileGenesis(
  projectId: Uint8Array,
  path: string,
  text: string,
  salt?: string,
): FileGenesis {
  const actor = toHex(fileActor(projectId));
  const { doc, change, hash } = genesisChange<FileDoc>(actor, (d) => {
    d.text = text;
    d.origin = str(path);
    if (salt !== undefined) (d as { salt?: A.ImmutableString }).salt = str(salt);
  });
  const documentId = fileDocumentIdOf(projectId, hash);
  return {
    get change() {
      return change();
    },
    doc,
    hash,
    actor,
    documentId,
    url: stringifyAutomergeUrl(documentId),
    path,
    text,
    nodeId: toHex(fileNodeId(documentIdToBinary(documentId) as Uint8Array)),
  };
}

/** ADR 0030 §3: the index G of the project whose root is `rootUrl`. */
export function indexGenesis(projectId: Uint8Array, rootUrl: AutomergeUrl): IndexGenesis {
  const actor = toHex(indexActor(projectId));
  const main = toHex(mainNodeId(rootUrl));
  const { doc, change, hash } = genesisChange<IndexDoc>(actor, (d) => {
    d.schema = 1;
    d.nodes = {
      [main]: { type: str("text"), name: str(MAIN_PATH), parent: null, url: str(rootUrl) },
    };
    d.packages = {};
  });
  const documentId = interpretAsDocumentId(indexDocumentId(fromHex(hash)) as BinaryDocumentId);
  return {
    get change() {
      return change();
    },
    doc,
    hash,
    actor,
    documentId,
    url: stringifyAutomergeUrl(documentId),
    mainNodeId: main,
  };
}

/** ED-1: the id of the file document whose genesis change is `hash` (hex), in the project `projectId`. */
export function fileDocumentIdOf(projectId: Uint8Array, hash: string): DocumentId {
  return interpretAsDocumentId(fileDocumentId(projectId, fromHex(hash)) as BinaryDocumentId);
}

/** ED-1: whether the change `hash` (hex) derives the id of the file document `documentId`: its own genesis. */
export function isOwnGenesisHash(projectId: Uint8Array, documentId: string, hash: string): boolean {
  return fileDocumentIdOf(projectId, hash) === documentId;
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
    isOwnGenesisHash(projectId, documentId, change.hash)
  );
}

/** What {@link openGenesis} reads of the storage: whether anything is stored under a document. */
export interface StoredDocs {
  loadRange(prefix: string[]): Promise<{ key: string[]; data: Uint8Array | undefined }[]>;
}

/**
 * Loads a genesis into `repo` locally (ED-2, ED-15): the document `g` founds, with whatever this
 * device already stored of it, merged, never replaced. Nothing is announced: the share policy
 * admits it only once a node of G names it. The handle's own actor, not the genesis actor, makes
 * every later change (ED-1).
 *
 * Only public automerge-repo calls (OP1, decision 2): a document stored here is found through the
 * repo, which reads the storage, and the genesis imported over it; anything else is seeded from the
 * genesis alone ({@link seedGenesis}). automerge-repo 2.5.6 marks an imported handle ready at once,
 * so a later `find` never reads the storage again (ED1-C1): the stored copy is read first.
 */
export async function openGenesis<T>(
  repo: Repo,
  g: Genesis,
  storage?: StoredDocs,
): Promise<DocHandle<T>> {
  const held = Object.hasOwn(repo.handles, g.documentId);
  const stored =
    !held &&
    storage !== undefined &&
    (await storage.loadRange([g.documentId]).catch(() => [])).length > 0;
  if (stored) {
    const found = await repo.find<T>(g.url).catch(() => undefined);
    if (found) {
      repo.import<T>(A.save(g.doc), { docId: g.documentId });
      return found;
    }
  }
  return seedGenesis<T>(repo, g);
}

/**
 * The handle of `g`'s document seeded from the genesis, with what the repo already holds of it
 * (a handle a `find` left asking the network holds the genesis now: ready, never later wiped as
 * unavailable). Synchronous: the genesis is saved whole (`A.save`, ms) and loaded in one pass,
 * not re-applied op by op as its change bytes would be (OP1: 0.5 s against 0.9–1.1 s for 1 MiB).
 * Its handle's actor is a fresh one, never the genesis actor (ED-1).
 */
export function seedGenesis<T>(repo: Repo, g: Genesis): DocHandle<T> {
  const handle = repo.import<T>(A.save(g.doc), { docId: g.documentId });
  if (!handle.isReady()) handle.doneLoading();
  return handle;
}
