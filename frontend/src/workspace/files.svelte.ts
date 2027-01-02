import { next as A } from "@automerge/automerge";
import type { AutomergeUrl, DocHandle, DocumentId, Repo } from "@automerge/automerge-repo";
import {
  type BlobContent,
  blobClaimIdentity,
  blobContentString,
  blobNodeId,
  blobSizeFault,
  fileActor,
  fromHex,
  parseBlobContent,
  splitBlobClaimIdentity,
  toHex,
  tryParseBlobContent,
} from "@inkwell/protocol";
import { authorActor, claimsOf, type DeviceClaim, stepsOf } from "../history/log";
import { headingWatch } from "../history/normalize";
import { type Author, authorBook, type Directory } from "../history/people";
import { type HDoc, OUTSIDE_MESSAGE } from "../history/types";
import { MAX_TEXT_NODES } from "../net/admission";
import { type AdmittedSet, documentIdOf, documentOf, pullAdmitted } from "../net/scope";
import { remember } from "../store/bounded";
import {
  detachedHandle,
  type ExternalSync,
  mergeOutside,
  type Notice,
  type SyncStorage,
} from "../store/externalSync";
import {
  admittedUrls,
  blobContentOf,
  contentAuthorOf,
  contentOf,
  createdByMine,
  creatorOf,
  Dirs,
  derivedFileIds,
  documentIdsOf,
  entryPath,
  type Keep,
  MAIN_PATH,
  MAX_RANKS,
  materialize,
  type NewBlobNode,
  type NewTextNode,
  newNodesAt,
  ownLostContents,
  type Placed,
  referencedOf,
  suffixedName,
  writeContent,
  writeNodes,
} from "../store/fileIndex";
import type { LiftPlan, ProjectFile } from "../store/files";
import { type Follower, Followers } from "../store/follow";
import {
  type ClaimBlobResult,
  ExternalEditError,
  isUnsafeFolder,
  type PutBlobResult,
  RefusedError,
  StoreError,
} from "../store/GoStorageAdapter";
import {
  type ChangeHead,
  type FileDoc,
  type FileGenesis,
  fileGenesis,
  type IndexDoc,
  isFileDoc,
  isFileGenesis,
  isOwnGenesisHash,
  openGenesis,
  type StoredDocs,
  textOf,
} from "../store/genesis";
import { holdsHeads } from "../store/heads";
import type { JournalStorage } from "../store/journal";
import { MAX_EDITABLE_CHARS } from "../store/limits";
import { fold } from "../store/names";
import { afterPaintIdle, type Idle, type MakeDoc, PendingText } from "../store/pendingText";
import type { ProjectionSink } from "../store/projection";
import type { AsideOutcome, BlobState, PendingClaim, Settle } from "../store/protocol";
import type { ExternalPolicy } from "../store/settings.svelte";
import { encodeSyncPoint } from "../store/syncPoint";
import { MAX_LOST, NodeType, type Refusal, type TreeEntry, validPeer } from "../store/tree";
import { mineInMemory } from "../store/visit";
import { type Later, pageLater, type ToastLife, toastLife, toastMs } from "../ui/toastLife";
import {
  Budget,
  boundOf,
  discoverable,
  MAX_TREE_NODES,
  type NotShared,
  type NotSharedReason,
} from "./discover";
import { GoneLooks, LOOK_MS } from "./gone";
import { covers as ruleCovers } from "./optoutScope";
import { copyKey, KEPT, type Kept, keptOf, SafetyCopies } from "./outbox";
import { breathe, SearchClock, saltOf, TEXT_RANKS } from "./ranks";
import { type BlobVersionRecord, UrlHistory } from "./urlHistory";

/**
 * ED1: every text file of the project is an Automerge document of its own (rules ED-1 to ED-17 of
 * docs/plans/2026-12-03-ed1-edit-any-file.md; model docs/protocol/tla/FileDocs.tla).
 *
 * - Opening a file imports its deterministic genesis locally and shares nothing (ED-2).
 * - Its first change publishes it: Go claims the path, the node is written in G, then the change
 *   goes out (ED-3).
 * - Every admitted text node is projected to its path, open or closed, and its outside edits are
 *   merged from its sync point (ED-7, ED-8), each file with its own state (MF-12, MF-20).
 * - Homonyms follow ADR 0023 with ED-14: the person's own file keeps its path on her device.
 * - A reader's outside edit is kept and never shared (ED-17).
 */

/** What FileDocs asks of Go, through the store stream. */
export interface FileDisk extends SyncStorage, ProjectionSink {
  setSyncPoint(name: string, point: string): Promise<void>;
  /** Any listed file of the project as text (UTF-8, LF), owned or not; undefined if absent. */
  readText(path: string): Promise<string | undefined>;
  /** Whether a file is at `path`, text or not; undefined when Go cannot tell (GF-4: that is no look). */
  there(path: string): Promise<boolean | undefined>;
  /** The paths of the project's files. */
  listPaths(): Promise<string[]>;
  /**
   * ClaimText (ED-3, FD-4): `doc` is the claimed genesis's documentId, kept by Go as a pending claim
   * until {@link settleClaim}; `free` is a discovery's claim. Rejects with ExternalEditError if the
   * file changed since it was read, and with RefusedError if Go refuses the path.
   */
  claimText(
    path: string,
    point: string,
    sum: Uint8Array,
    doc: string,
    free: boolean,
  ): Promise<void>;
  /**
   * « Resynchroniser » on her file `path`, the genesis of `doc`, whose document is projected at the
   * suffixed path `aside` (FD-6, ED-15): one operation claims `path`, unbinds `aside` and deletes the
   * copy there if it still is the text whose SHA-256 is `asideSum`. Rejects as `claimText` does.
   */
  adoptInPlace(
    path: string,
    point: string,
    sum: Uint8Array,
    doc: string,
    aside: string,
    asideSum: Uint8Array,
  ): Promise<void>;
  /** FD-4's write-ahead: the pending claim of `path` on `doc` may have its node in G from now on. */
  markNodeWritten(path: string, doc: string): Promise<void>;
  /** Ends the pending claim of `path` on `doc`. */
  settleClaim(path: string, doc: string, outcome: Settle): Promise<void>;
  /** The claims no settlement ended: what a restart resumes (FD-4). */
  pendingClaims(): Promise<PendingClaim[]>;
  /**
   * PutBlob (BN-3, FD-4): Go stores the blob file `path`, claims it (a discovery's free claim, or the
   * resumed claim of the same node) and serves it at once; resolves with its hash and size, or with why
   * it did not take it (a refusal publishes nothing). With `replace`, a blob node's id, her held file is
   * claimed as the replacement of that node's `content` (« Garder le mien », BN-5); with `ifBase` too (hex), the
   * node's `content` hash the webview saw, it is the publication of her file replaced outside Inkwell (BN-11), whose
   * claim writes `content` only over that base, also when a restart resumes it.
   */
  putBlob(path: string, replace?: string, ifBase?: string): Promise<PutBlobResult>;
  /** FO-6, request 1: Go stores the file and claims nothing. */
  storeBlob(path: string): Promise<PutBlobResult>;
  /** FO-6, request 2: Go claims the path under `nodeId` for the stored bytes. */
  claimBlob(path: string, nodeId: string, hash: string, size: number): Promise<ClaimBlobResult>;
  /** BlobState (BN-5, BN-10): what the file at the blob path `path` is, and the SHA-256 of its bytes. */
  blobState(path: string): Promise<{ state: BlobState; sum: Uint8Array; base?: Uint8Array }>;
  /** SetReferenced (BN-3): the hashes G refers to, so Go's collector keeps their blobs. */
  setReferenced(hashes: Uint8Array[]): Promise<void>;
  /**
   * WriteBack (FD-4, « Retour au fichier »): writes `text` to her file under ED-7's hash check;
   * `readSum` is the SHA-256 of the text the caller read (undefined: the file was absent). Rejects
   * with ExternalEditError when the file is no longer that text.
   */
  writeBack(path: string, readSum: Uint8Array | undefined, text: string): Promise<void>;
  /** SetOptOut (FD-6): sets or lifts this device's rule; rejects with RefusedError « shared » for a file Go owns. */
  setOptOut(path: string, set: boolean, folder: boolean): Promise<void>;
  /** LiftPreview (FM1a5): what lifting the rules that cover `path` would free; it changes nothing. */
  liftPreview(path: string, folder: boolean): Promise<LiftPlan>;
  /** The project's files with Go's flags (owned, opted out), in the listing's order. */
  listFiles(): Promise<ProjectFile[]>;
  /** Any listed file as Go decodes it, for a discovery: its text, or why it has none. */
  read(path: string): Promise<ReadResult>;
  /** Go pushes `Listed` when the folder's listing changed (FD-12): a pass is due. */
  onListed(cb: () => void): () => void;
  /** Go pushes `Stored` when its store gained a blob (FM1b-6b), and the adapter once after a reconnection. */
  onStored(cb: () => void): () => void;
  /**
   * Go pushes `Displaced` when a write moved her file off `path` to the kept name `kept` (§14.8), notice number
   * `seq`, again at each connection until {@link ackDisplaced} names that number.
   */
  onDisplaced(cb: (path: string, kept: string, seq: number) => void): () => void;
  /** AckDisplaced (§14.8): the notice `seq` for `path` was dealt with, its kept file is gone; Go stops sending it. */
  ackDisplaced(path: string, seq: number): Promise<void>;
  /** The materialized tree (ADR 0023); resolves with the entries Go refused, each with its reason. */
  sendTree(entries: TreeEntry[]): Promise<Refusal[]>;
  /**
   * SetAside (ED-14): moves her file `path`, which no document holds, aside under the name Go makes
   * from `tag`, if it still is the text whose SHA-256 is `sum`; Go owns neither path. Resolves with
   * what Go did and the aside name.
   */
  setAside(
    path: string,
    tag: string,
    sum: Uint8Array,
  ): Promise<{ outcome: AsideOutcome; name: string }>;
  /**
   * UndoAside (BN-11, « Annuler »): moves her file `path`, published as the node's new version and still the bytes
   * whose SHA-256 is `sum`, aside under the name Go makes from `tag`. Rejects when Go refuses (nothing moved).
   */
  undoAside(
    path: string,
    tag: string,
    sum: Uint8Array,
  ): Promise<{ outcome: AsideOutcome; name: string }>;
  /** Whether Go owns `path`: Inkwell wrote it, or the person claimed it (FileInfo's flag). */
  owned(path: string): Promise<boolean>;
  /**
   * ReviveBlob (BN-13), the first step of going back to a version: Go confirms its store holds the blob `hash` (hex),
   * keeps it referenced for an hour and resolves with its stored size; undefined when the store lacks it.
   */
  reviveBlob(hash: string): Promise<number | undefined>;
  /** BlobsHeld (BN-12): for each hash (hex, 1 to 256), in order, whether Go's store holds the blob. */
  blobsHeld(hashes: readonly string[]): Promise<boolean[]>;
}

/** What « Ne pas synchroniser » answers: done, refused for a shared file (IG-5) or for one the compilation uses (IG-4). */
export type OptOutResult =
  | { ok: true }
  | { ok: false; reason: "shared" }
  | { ok: false; reason: "used"; name: string };

/** What Go finds in a file's bytes (ADR 0027 rule 6): its text, or why it is none (`undefined`: gone). */
export type ReadResult = { text: string } | "binary" | "large" | undefined;

/** What FileDocs reads and writes of this device's storage (automerge-repo's, plus Go's key list). */
export interface FileStorage extends StoredDocs {
  load(key: string[]): Promise<Uint8Array | undefined>;
  save(key: string[], data: Uint8Array): Promise<void>;
  removeRange(prefix: string[]): Promise<void>;
  /** The keys stored under a prefix, never a value (Go's LoadKeys). */
  loadKeys?(prefix: string[]): Promise<string[][]>;
}

/** The storage key that says ED1's orphan copies were purged on this device (OP1, once). */
export const ORPHANS_PURGED = ["inkwell-op1-orphans-purged"];

/**
 * FD-4 (OP1r, plan §5): the write-ahead mark of an unpublished file copy, `[HELD_MARK, id]`, saved before the copy can
 * reach the storage and removed with it; a start reads this prefix, never a listing of the store.
 */
export const HELD_MARK = "inkwell-op1r-held";
export { KEPT } from "./outbox";

/**
 * Why Go refused a tree entry, as the webview records it (ED1 round 4): Go's reason, except that `excluded` at the
 * node's own plain path is `ruledPlain`: her rule keeps her own file there (FD-6), where elsewhere the node has no
 * name here. The split is made once, where the fact is recorded (FM1b-4f2).
 */
type Refused = Refusal["reason"] | "ruledPlain";

/** A file shown on its text, its document not built yet; `read` is the text it opened on, `id` this opening's own. */
type Waiting = { id: string; path: string; read: string; pt: PendingText<FileDoc> };

/** The storage key that says this device scanned once for the copies stored before the marks existed (OP1r). */
export const LEFTOVERS_SCANNED = ["inkwell-op1r-scanned"];

/** FD-3: how long a newly created empty file is held: the watcher's event debounce (WR-2). */
export const HOLD_MS = 200;

/** automerge-repo's default throttle of document saves, and a margin (see {@link FileDocs.#dropDoc}). */
const SAVE_WINDOW_MS = 150;

/** ED-13: the most characters loaded file documents hold together. */
export const MAX_FILE_CHARS = 8 * 1024 * 1024;

/** Why « Prendre la leur » did not move her file aside (`failed`: an error), and the name Go answered. */
export type AsideAnswer = {
  outcome: Exclude<AsideOutcome, "moved"> | "failed";
  name: string;
  /** The file found changed or not written, hers or the other one; hers when absent. */
  file?: string;
};

/** What the person is told about one file, as a banner (never a toast: ED-14, ED-17). */
export type FileBanner =
  /** ED-13: a file not yet published opens read-only at a bound. */
  | { kind: "bound"; path: string; bound: "nodes" | "chars" | "ranks" }
  /**
   * ED-14: her own file keeps `path`; the winning node is shown at `theirs`. `aside` says why Go did
   * not move her file aside when « Prendre la leur » was chosen (`failed`: an error), and where.
   */
  | {
      kind: "homonym";
      path: string;
      theirs: string;
      aside?: AsideAnswer;
    }
  /**
   * K7, §14.8: her file was moved off `path` by Go, unshared, to the name `aside`: one banner per kept file,
   * while that file is there.
   */
  | { kind: "moved"; path: string; aside: string }
  /**
   * ED-14 for one blob node (BN-5, BN-8): her file holds the blob path `path`, the node's version is not
   * written over it. `aside` says why « Prendre la leur » moved nothing, as for a homonym. `reader`: she cannot
   * write (ED-11), so her edit is held and never published (BN-11): one action, « Reprendre la version du projet ».
   */
  | { kind: "held"; path: string; aside?: AsideAnswer; reader?: true }
  /** §14.8: the folder cannot take the write of `path` without risking her change; the file did not change. */
  | { kind: "unsafe"; path: string }
  /** ED-17: a reader edited the file outside the app; `kept` once « Garder ma version » was chosen. */
  | { kind: "diverged"; path: string; kept: boolean; canShare: boolean }
  /** FO-9: her text, of the file at `path` she had not shared, is in the document of a node now shown at `at`. */
  | { kind: "elsewhere"; path: string; at: string }
  /** FD-4, ED-11: what she typed in `path` waits on this device for the right to write in it. */
  | { kind: "waiting"; path: string }
  /** FD-4 « Fichier parti »: `text`, typed in the file `path`, waits: it is gone; `free`, nothing has its name. */
  | { kind: "waitingGone"; path: string; text: string; free: boolean | undefined }
  /** A node of G names a document that is not a file document (`{text: string}`): never projected. */
  | { kind: "invalid"; path: string }
  /** A node's path is one Go refuses (not portable, or colliding as a folder): never written here. */
  | { kind: "unnamed"; path: string }
  /**
   * FD-8: files of the folder this device does not share, each with its reason; one banner for all
   * of them (`path` is "" : it is about no file in particular).
   */
  | { kind: "notShared"; path: ""; files: NotShared[] };

/** What opening a file gives the view. */
export interface FileView {
  path: string;
  handle?: DocHandle<FileDoc>;
  /**
   * A file shown on its text before its document exists (OP1): editable, its document built after
   * the first paint, in idle time (see {@link PendingText}).
   */
  pending?: PendingText<FileDoc>;
  /** The text, for a view that does not edit (a bound reached). */
  text?: string;
  readOnly: boolean;
  /** FD-6: the file is opted out on this device: its view reads the disk and is bound to no document. */
  optedOut?: true;
}

export interface FileDocsOptions {
  repo: Repo;
  projectId: Uint8Array;
  /** This device's peer id, claimed in the change that writes a node (with {@link name}). */
  me: string;
  /** The name this device uses, claimed with {@link me}. */
  name?: () => string;
  /**
   * The actors this device wrote G under, kept on this device only (store/visit, as the history's
   * « mine », compared by its owner `mineOf`): a node one of them created is hers (ED-14). Kept in
   * memory by this FileDocs when absent.
   */
  actors?: { has(actor: string): boolean; add(actor: string): void };
  /**
   * What the page knows of people besides G's claims (presence, the member list): the names of the authors of a blob
   * file's versions and replacements (BN-12, BN-14), resolved as the text history's ({@link authorBook}).
   */
  people?: () => Omit<Directory, "mine" | "genesis">;
  root: AutomergeUrl;
  disk: FileDisk;
  admitted: AdmittedSet;
  /** ED-11: true while this device may not change anything (reader, suspended, removed, sealed). */
  locked: () => boolean;
  /** Whether {@link locked} says her rights: not that they are unknown, nor that the page is going (true when absent). */
  rightsKnown?: () => boolean;
  /** Saving waits for Ctrl+S (ED-10). */
  manual: () => boolean;
  saveDelayMs: () => number;
  policy: () => ExternalPolicy;
  /** Something about the files changed: banners, unsaved flags, paths. */
  onChange?: () => void;
  /** True from a change of G until the reconciliation that sends its tree to Go has ended (AR-6). */
  onTreeDue?: (due: boolean) => void;
  /** An outside edit was merged into a file, for the marks and the toast. */
  onNotice?: (path: string, notice: Notice | null) => void;
  /** The opened file moved aside (« Prendre la leur »): the view reopens `path`. */
  onReopen?: (path: string) => void;
  /** Asks for a document admitted late (ED-6): the workspace's loader. */
  ensure?: (id: string) => void;
  /** What is stored on this device: a document stored here opens with what it holds (ED1-C1). */
  storage?: FileStorage;
  /** The tab's session storage, which a reload keeps (FO-3). */
  session?: JournalStorage;
  /**
   * A file's document was seeded here from its genesis (OP1): `heads`, the genesis, are derivable
   * from its text, so what is only viewed is never journaled (store/journal.ts).
   */
  onSeeded?: (id: string, heads: string[]) => void;
  /** When a pending file's document is built (OP1): after the next paint, in idle time by default. */
  /** How long a file stays shown before its document is built (OP1; default `DWELL_MS`). */
  dwellMs?: number;
  idle?: Idle;
  /** ED-13's character bound; {@link MAX_FILE_CHARS} unless a test lowers it. */
  maxChars?: number;
  /** FO-3: the clock (ms) that bounds a search of ranks. */
  now?: () => number;
  /** The page's followed files (main.typ's among them); a FileDocs of its own when absent. */
  followers?: Followers;
  /**
   * Whether a pass publishes the files found in the folder (FD-1 to FD-12); true unless false. The
   * suites of the rules that predate FM1a run with it off: their files wait for a first edit.
   */
  discover?: boolean;
  /** IG-4: whether the compile entry uses the project file `path`: such a file is never opted out. */
  usedByEntry?: (path: string) => boolean;
  /** Whether the registry keeps the type of `path` as bytes (FM1b: such a file is published as a blob node, BN-6). */
  isBlob?: (path: string) => boolean;
  /** Runs `run` after `ms`, returns its cancel (a timer by default; tests give a clock, FD-3's hold). */
  later?: Later;
  /** FM1b-3: a discovery leaves `path` to a first edit (an instrumented build's e2e hold; never in a shipped one). */
  held?: (path: string) => boolean;
  /** FM1b-3: `path`'s node was written, by a first edit (`firstEdit`) or a discovery; read only. */
  onPublished?: (path: string, firstEdit: boolean) => void;
  /** A file's write failed (`err`), or succeeded again (undefined). */
  onFailed?: (path: string, err: unknown | undefined) => void;
  /** A file is too big to take in (ADR 0028), or small again (undefined). */
  onBig?: (path: string, text: string | undefined) => void;
}

/** A published file document this device projects. */
interface Bound {
  url: string;
  nodeId: string;
  path: string;
  handle: DocHandle<FileDoc>;
  /** The path its projection and merge follow, once Go owns it (see FileDocs #follow). */
  following?: string;
  follower?: Follower;
  /** Stops reading its variants (K4). */
  off: () => void;
  /** Releases its heading watch, held while this device may write (K3c). */
  release?: () => void;
}

/** The file opened but not published yet (at most one, as in the model's `opened`). */
interface Opened {
  path: string;
  genesis: FileGenesis;
  handle: DocHandle<FileDoc>;
  /** The disk text the document last agreed with, and where. */
  read: string;
  point: string;
  stage: "idle" | "claim" | "node";
  /** The view it was built for, whose waiting keystrokes land in it next. */
  view: PendingText<FileDoc> | undefined;
  /** Whether a change of its document publishes it: from {@link on} to {@link off}, shown or not. */
  live: boolean;
  /** Published, or gone back to its file: nothing ends it a second time. */
  ended: boolean;
  on: () => void;
  off: () => void;
}

/** A new key for the safety copy of an opening. */
const openingId = (): string => toHex(crypto.getRandomValues(new Uint8Array(16)));

/** Whether she typed in the opened file `o`: in its document, or in its view, about to land there. */
const typedIn = (o: Opened): boolean =>
  (o.view?.waiting ?? 0) > 0 || textOf(o.handle.doc()) !== o.read;

/** What every publication holds: the file's path, and whether its claim is Go's already. */
interface PubBase {
  path: string;
  /** The claim is Go's already (a resumed publication). */
  claimed?: boolean;
}

/** What a publication takes of one text file (a first edit's or a discovery's). */
interface TextPub extends PubBase {
  kind: "text";
  /** The text the file held when read, and the sync point the document agrees with it at. */
  read: string;
  point: string;
  genesis: FileGenesis;
  /** The document: the view's, or the one a crash left; made after the claim when absent. */
  handle?: DocHandle<FileDoc> | undefined;
  /** The open view this publishes, closed once it is bound. */
  opened?: Opened;
  /** A first edit: a file changed since it was read is merged in and the claim asked again. */
  merge?: boolean;
  /** What Go's refusal of the path leaves of the document: her keystrokes go back to her file. */
  abandon?: () => Promise<void>;
}

/** What StoreBlob answered, and what the node and the claim are made of (BN-2, BN-3). */
interface BlobInfo {
  content: BlobContent;
  /** The node's id: `blobNodeId` of the file's hash, size and path. */
  nodeId: string;
  /** The claim's identity, `<node id>|<content>` (the claimed « doc » of Go's pending claim). */
  identity: string;
}

/** What a publication takes of one blob file: a discovery's, claimed by ClaimBlob (BN-3, BN-6). */
interface BlobPub extends PubBase {
  kind: "blob";
  /** Set once Go took the file (a resumed publication called ClaimBlob itself). */
  info?: BlobInfo;
  /** FO-3: the time its pass has for searches. */
  clock?: SearchClock;
}

type PubItem = TextPub | BlobPub;

/** What Go's refusal of a blob file tells the banner (FD-8); a path Go owns is no pass's business. */
const REPORTED: ReadonlySet<string> = new Set(["optedOut", "retired", "tooBig", "quota"]);
const isReported = (reason: string): reason is NotSharedReason => REPORTED.has(reason);

/** The claimed « doc » of a publication: the document's id, or a blob's identity. */
const claimDoc = (it: PubItem): string =>
  it.kind === "blob" ? (it.info as BlobInfo).identity : it.genesis.documentId;

/** BN-2, BN-3: the node and the claim of the file `path` that StoreBlob stored (`hash`, `size`). */
function blobInfoOf(
  projectId: Uint8Array,
  path: string,
  hash: Uint8Array,
  size: number,
  rank = 1,
): BlobInfo {
  const content = { hash: toHex(hash), size };
  const nodeId = blobNodeId(projectId, content.hash, size, path, rank);
  return { content, nodeId, identity: blobClaimIdentity(nodeId, blobContentString(content)) };
}

/** The file document `id` as its genesis change left it; undefined when `doc` does not hold that change. */
function atGenesis(
  projectId: Uint8Array,
  doc: A.Doc<FileDoc>,
  id: string,
): A.Doc<FileDoc & { salt?: unknown }> | undefined {
  for (const c of A.getAllChanges(doc)) {
    const root = A.decodeChange(c);
    if (isFileGenesis(projectId, id, root)) return A.view(doc, [root.hash as string]);
  }
  return undefined;
}

/**
 * The text a stored file document `id` of `path` was built from: the text at its own genesis change (ED-1, ED-5),
 * whose origin is `path`; undefined when `doc` is not that document of that path (FM1b-4b).
 */
function genesisTextOf(
  projectId: Uint8Array,
  path: string,
  doc: A.Doc<FileDoc>,
  id: string,
): string | undefined {
  const at = atGenesis(projectId, doc, id);
  return at?.origin?.toString() === path ? textOf(at) : undefined;
}

/** FO-4: the genesis of the document `id`, read from it, when its text is `text`. */
function genesisOf(
  projectId: Uint8Array,
  doc: A.Doc<FileDoc>,
  id: string,
  text: string,
): FileGenesis | undefined {
  const at = atGenesis(projectId, doc, id);
  if (!at || textOf(at) !== text) return undefined;
  const salt = at.salt === undefined ? undefined : String(at.salt);
  return fileGenesis(projectId, String(at.origin), text, salt);
}

/** The document of `genesis` with its text replaced by `typed`: a detached copy, in memory only. */
function typedFrom(genesis: FileGenesis, typed: string): A.Doc<FileDoc> {
  return A.change(A.load<FileDoc>(A.save(genesis.doc)), (d) => A.updateText(d, ["text"], typed));
}

/** FO-4's order among nodes given by id: those that keep their name, then the others. */
const nameKept = (nodes: readonly Placed[]): Placed[] => [
  ...nodes.filter((p) => !p.homonym),
  ...nodes.filter((p) => p.homonym),
];

/** Whether `doc` holds the genesis `genesis` alone: nothing typed in it. */
function onlyGenesis(doc: A.Doc<FileDoc>, genesis: { hash: string }): boolean {
  const heads = A.getHeads(doc);
  return heads.length === 1 && heads[0] === genesis.hash;
}

/** A record of the outbox as it is replayed: the genesis of its `read`, and its `text` typed on it (a detached copy). */
type Replay = { kept: Kept; genesis: FileGenesis; doc: A.Doc<FileDoc> };

/**
 * FD-4 « Fichier parti »: a record of the outbox that waits for a file gone; `free`, nothing has its name here,
 * undefined while Go cannot tell.
 */
interface Parted {
  key: string[];
  kept: Kept;
  free: boolean | undefined;
}

/** What she typed in one file, over the records that wait for it. */
const textOfParted = (hers: readonly Parted[]) => hers.map((g) => g.kept.text).join("\n");

/** The replay of `kept`: its genesis and document built once. */
function replayOf(projectId: Uint8Array, kept: Kept): Replay {
  const genesis = fileGenesis(projectId, kept.path, kept.read);
  return { kept, genesis, doc: typedFrom(genesis, kept.text) };
}

/** What G shows of its nodes: the text nodes by document, every node by id, and each document a node names. */
type Standings = {
  byDoc: Map<string, Placed[]>;
  byId: Map<string, Placed>;
  named: ReadonlySet<string>;
};
/** How a claim ended: made, tried again later, or refused by Go (`reason` for the banner). */
type ClaimResult = { ok: true } | { ok: false; refused?: true; reason?: NotSharedReason };

const utf8 = new TextEncoder();

/** The document a node's url names ("" for none), by the one id parser (K5). */
const idOf = (url: string): string => documentIdOf(url) ?? "";
/** The node id derived from the document `id` (ADR 0047), "" for what is not one. */
const nodeIdOf = (id: string): string => documentOf(`automerge:${id}`)?.nodeId ?? "";

/** ED-14: the tag of the name Go gives her file set aside, « notes (ma version).md ». */
const ASIDE_TAG = "ma version";
/** The names Go tries for it (internal/project maxAsideNames). */
const ASIDE_NAMES = 99;

/**
 * BN-11: the replacement just published from her file, which « Annuler » takes back; with `restored`, BN-13: the
 * version she went back to, which « Annuler » takes back the same way.
 */
export interface Replaced {
  path: string;
  restored?: true;
}

/**
 * What {@link Replaced} needs to take it back. BN-11: her version, the base it replaced, and her bytes' SHA-256. BN-13:
 * the value going back wrote, the only one « Annuler » writes over, and the value it replaced.
 */
type UndoOffer =
  | {
      kind: "edited";
      path: string;
      /** The `content` hash of her version, the only version « Annuler » acts on. */
      hash: string;
      /** The `content` the node had, her base, republished by « Annuler ». */
      base: string;
      sum: Uint8Array;
    }
  | { kind: "restored"; path: string; content: string; back: string };
type Undo = UndoOffer & { life: ToastLife };

/**
 * BN-12, BN-13: one version of a blob file, as « Historique » lists it: a well-formed `content` value of its node,
 * newest first.
 */
export interface BlobVersion {
  /** Its op (« counter@actor »): the row's key. */
  id: string;
  /** The value, whole, and its hash and size as the history holds them (the size is shown, never written back). */
  content: string;
  hash: string;
  size: number;
  /** When its author's device says it was written (ms): shown only. */
  time: number;
  /**
   * Who wrote it: the author of its op's actor, by that actor's claim in G (never the node's creator), mine by this
   * device's actors, never by a claim ({@link authorBook}).
   */
  by: Author;
  /** The node's winning value now (« Actuelle »). */
  current: boolean;
  /** The winning value when the list was read: going back writes only over it (BN-13). */
  over: string;
  /** Go's store answered that it does not hold it (« Pas sur cet appareil »). */
  gone: boolean;
}

/** BN-14: a blob file another device replaced, a line of « Activité ». */
export interface BlobActivity {
  key: string;
  /** The writer, as {@link authorBook} names them (« quelqu'un » when nothing knows the actor). */
  name: string;
  path: string;
  /** When its device says it wrote it (ms). */
  when: number;
}

/** BN-13, BN-14: what the toast of a blob file tells, besides {@link Replaced}. */
export type BlobToast =
  /** Another device replaced her version of `path` (BN-14). */
  | { kind: "replacedBy"; name: string; path: string }
  /** Another device replaced `count` of her files in one update (BN-14). */
  | { kind: "replacedMany"; count: number }
  /** « Annuler » found the version it goes back to no longer in Go's store: nothing was written (BN-13). */
  | { kind: "gone"; path: string };

/** The question before a folder rule shares files (FM1A5-3): the ruled folder, and how many files. */
export interface ResyncQuestion {
  folder: string;
  count: number;
}

/** What « Resynchroniser » did: the files its pass published, and the ruled folder it lifted ("" for none). */
export interface Resynced {
  shared: number;
  folder: string;
}

/** BN-14: the lines of « Activité » kept, the newest. */
const MAX_ACTIVITY = 256;

async function sha256(text: string): Promise<Uint8Array> {
  return new Uint8Array(await crypto.subtle.digest("SHA-256", utf8.encode(text)));
}

/** The outbox key of the keystrokes of `doc`, the document `id`, as it stands (FM1b-4b). */
export async function keptKey(id: string, doc: A.Doc<FileDoc>): Promise<string[]> {
  return [KEPT, id, toHex(await sha256(A.getHeads(doc).sort().join("")))];
}

/**
 * FM1b-4b: the message of the changes that bring her file's text into a file document (ED-8, `mergeOutside`), so
 * that a copy tells in its own history, written with those changes, which text of her file it took in last.
 */
const OUTSIDE = { message: OUTSIDE_MESSAGE } as const;

/**
 * The text of her file that `doc` took in last: its text at the outside changes no other outside change follows;
 * undefined when it took none in.
 */
function outsideText(doc: A.Doc<FileDoc>): string | undefined {
  const outside = A.getAllChanges(doc)
    .map((c) => A.decodeChange(c))
    .filter((c) => c.message === OUTSIDE.message);
  const followed = new Set(outside.flatMap((c) => c.deps));
  const tips = outside.filter((c) => !followed.has(c.hash)).map((c) => c.hash as string);
  return tips.length > 0 ? textOf(A.view(doc, tips)) : undefined;
}

export class FileDocs {
  readonly #o: FileDocsOptions;
  /** FO-3: the safety copies of the page that goes. */
  readonly #safety: SafetyCopies;
  #index: DocHandle<IndexDoc> | undefined;
  /** Published documents bound to a path here, by url. */
  #bound = new Map<string, Bound>();
  /** The unpublished copies marked this session (OP1r): each mark is saved once while it stands. */
  readonly #marked = new Set<string>();
  #opened: Opened | undefined;
  /** The file shown on its text, its document not built yet (OP1). */
  #pending: Waiting | undefined;
  /**
   * Go's refusals of tree entries, facts it reported (ED1 round 4): by url, the node's plain path
   * then and each refused path with its reason. They hold while the node's plain path is the same
   * (a `taken` one also while the thing in the way is still there); each reconciliation derives
   * them again from G and the disk, never adds a guess.
   */
  #refusals = new Map<
    string,
    { plain: string; paths: Map<string, Refused>; listed: Set<string> }
  >();
  /** Why « Prendre la leur » did not move her file aside, by her path (a homonym's, or a held blob's): Go's answer, shown. */
  #asides = new Map<string, AsideAnswer>();
  /**
   * K7, §14.8: her files Go moved aside, by the name each is kept under, while that file is there: the path it
   * left, and the numbers of Go's Displaced notices for it, each acknowledged when the banner ends.
   */
  #moved = new Map<string, { path: string; seqs: number[] }>();
  /** ED-14 for a blob node (BN-5): her held file at a blob path, and the SHA-256 of the bytes Go showed. */
  #held = new Map<string, Uint8Array>();
  /** ED-14, BN-11: the paths held for a reader, whose edit is never published (ED-11). */
  #readerHeld = new Set<string>();
  /** BN-11: the node's `content` hash a held path was judged at; a new version judges it again. */
  #judged = new Map<string, string>();
  /** BN-6, FD-8: her edited file Go refused to publish (too big, over the quota...), by path. */
  #refusedEdits = new Map<string, NotSharedReason>();
  /** BN-11, BN-13: the replacement published last, or the version gone back to, offered back as a toast with an action (10 s). */
  #undo: Undo | undefined;
  /** BN-13: the hashes Go's store answered it does not hold, this session. */
  #gone = new Set<string>();
  /** FM1b-6b: the `Stored` notices heard, reactive: what the versions list shows of Go's store is asked again. */
  #stored = $state(0);
  /** BN-14: the replacements by another device, newest first. */
  #activity: BlobActivity[] = [];
  /** BN-13, BN-14: the toast of a blob file, and its timer's cancel. */
  #toast: { toast: BlobToast; life: ToastLife } | undefined;
  /** BN-14: the winning version of each placed blob node when last seen, the notice's reference. */
  #winners = new Map<string, BlobVersionRecord>();
  /** §14.8: the paths whose write the folder cannot make safely, until a write or a new state says otherwise. */
  #unsafe = new Set<string>();
  /** ED-17: a reader's outside edit at a path, and whether it is kept unshared. */
  #diverged = new Map<string, { kept: boolean; canShare: boolean }>();
  /** ED-14: a path her own file keeps, the winner's suffixed path, and her file's text then. */
  #homonyms = new Map<string, { theirs: string; text?: string }>();
  /** Paths whose node names a document that is not a file document (refused, never projected). */
  #invalid = new Set<string>();
  /** The ids of {@link #invalid}'s documents: ready, not file documents, awaited by `#find`. */
  #invalidIds = new Set<string>();
  /** Paths of admitted nodes Go would refuse (materialize's `refused`): never sent nor retried. */
  #unnamed: string[] = [];
  /** FD-6: nodes of G with no free name on this device, every name being under a folder rule. */
  #folded: NotShared[] = [];
  /** Admitted file documents past the first 256 by node id (ED-13: sticky, shown at the bound). */
  #over = new Set<string>();
  /** Where the last reconciliation placed each published document: path → url. */
  #placed = new Map<string, string>();
  /** The blob nodes the last reconciliation placed (BN-6): their paths, as the tree sends them. */
  #blobs: Placed[] = [];
  /** {@link #blobs} by path. */
  #blobByPath = new Map<string, Placed>();
  /** What Go was told G refers to (BN-3): G's heads then and the hashes (hex, in order); sent only when they change. */
  #referenced: { heads: string | undefined; hashes: string | undefined } = {
    heads: undefined,
    hashes: undefined,
  };
  #bounds = new Map<string, "nodes" | "chars" | "ranks">();
  /** The text for which each file past « ranks » found none. */
  #rankless = new Map<string, string>();
  #chain: Promise<void> = Promise.resolve();
  #started: () => void = () => {};
  /**
   * Resolves once G was read once ({@link start}): the workspace opens files only then, so a file
   * published in an earlier session opens on its document, never on a second genesis.
   */
  readonly ready = new Promise<void>((resolve) => {
    this.#started = resolve;
  });
  #stopped = false;
  #offIndex: (() => void) | undefined;
  #offListed: (() => void) | undefined;
  #offStored: (() => void) | undefined;
  #offDisplaced: (() => void) | undefined;
  /** FD-3: the passes that ran; the first is the start pass (an empty file there is published at once). */
  #passes = 0;
  /** The paths of the last listing: a new empty file is one this has not seen (FD-3's hold). */
  #seenPaths = new Set<string>();
  /** FD-8: the files the last pass left out, each with its reason. */
  #notShared: NotShared[] = [];
  #cancelHold: (() => void) | undefined;
  #queuedDiscover: Promise<void> | undefined;
  /** The reconciliation that will send the tree of G's last change (AR-6). */
  #treeJob: Promise<void> | undefined;
  /** G's history of the documents its nodes named: what was removed (FD-1, FD-4). */
  readonly #urls = new UrlHistory();
  /** The folded plain paths of G's text nodes at the last reconciliation (a freed one is due a pass, FD-3). */
  #keys = new Set<string>();
  /** The path shown in the editor, for the caller; every file is projected whether shown or not. */
  current: string | undefined;

  readonly #followers: Followers;
  readonly #actors: { has(actor: string): boolean; add(actor: string): void };

  constructor(options: FileDocsOptions) {
    this.#o = options;
    this.#followers = options.followers ?? new Followers();
    this.#actors = options.actors ?? mineInMemory();
    this.#safety = new SafetyCopies(options.projectId, options.session, {
      save: (key, kept) => this.#keep(key, kept),
      remove: async (key) => options.storage?.removeRange(key),
    });
  }

  /** Starts following G: its text nodes are admitted, loaded, projected (ED-4, ED-6, ED-7). */
  start(index: DocHandle<IndexDoc>): void {
    this.#index = index;
    this.#safety.restore();
    const changed = () => this.#treeDueSoon();
    index.on("change", changed);
    this.#offIndex = () => index.off("change", changed);
    changed();
    void this.#chain.then(this.#started);
    void this.ready.then(() => this.#purgeOrphans());
    // FD-3: a pass when G has been read once, and on each push of Go's `Listed`.
    this.#offListed = this.#o.disk.onListed(() => void this.#discoverSoon());
    // FM1b-6b: the store gained a blob, so a version once judged gone is judged again by Go's answer.
    this.#offStored = this.#o.disk.onStored(() => {
      this.#stored++;
      this.#gone.clear();
      this.#o.onChange?.();
    });
    // §14.8: Go kept her file under another name; the banner says where, until that file leaves the listing
    // (each pass, so each `Listed`, ends the banners whose kept file is gone).
    this.#offDisplaced = this.#o.disk.onDisplaced((path, kept, seq) => {
      const known = this.#moved.get(kept);
      if (known?.path === path) {
        if (!known.seqs.includes(seq)) known.seqs.push(seq); // the same file, told again
      } else {
        // A kept name used again: the file the earlier notice named is gone, so is its banner.
        if (known) for (const n of known.seqs) this.#ack(known.path, n);
        this.#moved.set(kept, { path, seqs: [seq] });
      }
      this.#o.onChange?.();
      void this.#enqueue(() => this.#pruneMoved());
    });
    // FD-4, the restart: first what a crash left (whatever the discovery setting or the lock), then the pass.
    void this.ready.then(() => {
      void this.#enqueue(() => this.#recoverAtStart());
      return this.#discoverSoon();
    });
  }

  /**
   * FD-4 at the start (FM1b-4b): the copies a crash left become kept keystrokes, each taken by its own genesis, except
   * a copy whose file still holds that genesis and is neither owned nor opted out (FD-4's pass publishes it); then
   * every record of the outbox goes back to her file.
   */
  async #recoverAtStart(): Promise<void> {
    if (this.#stopped) return;
    const listing = await this.#listOptOuts();
    const storage = this.#o.storage;
    if (!storage) return;
    const byPath = new Map(listing.map((f) => [f.path, f]));
    // Once per device, every owned or opted-out file: the copies a crash left before the marks existed (OP1r, plan §5).
    if (!(await storage.load(LEFTOVERS_SCANNED).catch(() => undefined))) {
      await this.#recoverLeft(listing.filter((f) => f.optOut || f.owned));
      await storage.save(LEFTOVERS_SCANNED, new Uint8Array([1]));
    }
    await this.#settleCopies(storage);
    await this.#recoverMarked(storage, byPath);
    await this.#replayKept(storage, byPath);
  }

  /**
   * FD-4 (OP1r, FM1b-4b): each marked copy a crash left becomes kept keystrokes, taken by its own genesis whatever her
   * file became since; one whose file is no longer listed waits for it there ({@link #waitGone}). A copy a view
   * already shows is skipped, its mark kept; one the tab's journal brought back into the repo (store/journal.ts) is
   * judged as the others, now: left to a later start, it would come after what this page writes in the file.
   */
  async #recoverMarked(
    storage: FileStorage,
    byPath: ReadonlyMap<string, ProjectFile>,
  ): Promise<void> {
    const clock = this.#clock();
    for (const { key } of await storage.loadRange([HELD_MARK]).catch(() => [])) {
      const id = key[1];
      if (key.length !== 2 || id === undefined) continue;
      if (this.#o.admitted.has(id)) {
        await this.#tellCopy(id);
        continue;
      }
      this.#copies.add(id);
      const held = this.#o.repo.handles[id as DocumentId] as DocHandle<FileDoc> | undefined;
      if (held && (!held.isReady() || this.#opened?.genesis.documentId === id)) continue;
      const doc = held ? (held.doc() as A.Doc<FileDoc>) : await this.#readStored(id);
      if (!doc) {
        await this.#unmark(id);
        continue;
      }
      const origin = doc.origin?.toString();
      const genesisText = origin && genesisTextOf(this.#o.projectId, origin, doc, id);
      if (!origin || genesisText === undefined) continue;
      const f = byPath.get(origin); // none: her file is gone, and what she typed waits for it in the outbox (FD-4)
      // A copy the pass will publish goes to it, unless a crash left its record already: its file still holds its
      // genesis, no node is at its path, and its id is the rank G gives. The others' keystrokes go back to the file.
      const pass =
        f !== undefined &&
        !f.owned &&
        !f.optOut &&
        !this.#materialize(this.#index?.doc()).some((p) => p.key === fold(f.path)) &&
        (await this.#textAt(f.path)) === genesisText &&
        (await this.#isRank(f.path, genesisText, id, clock));
      if (pass && !(await storage.load(await keptKey(id, doc)))) continue;
      const genesis = held && genesisOf(this.#o.projectId, doc, id, genesisText);
      if (genesis) {
        await this.#returnToFile(origin, held, outsideText(doc) ?? genesisText, genesis);
        await this.#dropDoc(id as DocumentId);
      } else await this.#retire(origin, id, genesisText, doc);
    }
  }

  /**
   * Once per device (OP1, decision 3): removes the copies ED1 stored of files only viewed. Before
   * OP1, opening a file imported its genesis and the repo stored it: one copy per file viewed,
   * never shared, never used. Such a copy holds the genesis alone (its one head derives its id,
   * ED-1) and no node of G names it; any other stored document (named, edited, held now, or not a
   * file genesis) is kept. Each one is read in the page's idle time; a failed pass is retried at the
   * next start, and the mark is written only once every copy was looked at.
   */
  async #purgeOrphans(): Promise<void> {
    const storage = this.#o.storage;
    if (!storage?.loadKeys || this.#stopped) return;
    try {
      if (await storage.load(ORPHANS_PURGED)) return;
      const ids = new Set(
        (await storage.loadKeys([])).filter((k) => k.length >= 2).map((k) => k[0] as string),
      );
      const idle = this.#o.idle ?? afterPaintIdle;
      for (const id of ids) {
        if (this.#stopped) return;
        if (!this.#unheld(id)) continue;
        await new Promise<void>((resolve) => idle(resolve));
        const heads = A.getHeads((await this.#readStored(id)) ?? A.init());
        const own =
          heads.length === 1 && isOwnGenesisHash(this.#o.projectId, id, heads[0] as string);
        if (!own || !this.#unheld(id)) continue;
        await this.#removeStored(id as DocumentId);
        // #removeStored swallows a failure: a copy left behind fails the pass, which the next start retries.
        if ((await storage.loadRange([id])).length > 0) throw new Error("a copy was not removed");
      }
      await storage.save(ORPHANS_PURGED, new Uint8Array([1]));
    } catch (err) {
      console.warn("files: orphans:", err instanceof Error ? err.message : "failed");
    }
  }

  /** A document neither admitted in G nor held by the repo: a stored copy only this device knows. */
  #unheld(id: string): boolean {
    return !this.#o.admitted.has(id) && !Object.hasOwn(this.#o.repo.handles, id);
  }

  /**
   * The stored document `id`, read from its chunks, never through the repo: a document the repo loaded would stay in
   * its cache. Undefined when the storage holds nothing of it.
   */
  async #readStored(id: string): Promise<A.Doc<FileDoc> | undefined> {
    const chunks = (await this.#o.storage?.loadRange([id]).catch(() => [])) ?? [];
    if (chunks.length === 0) return undefined;
    let doc = A.init<FileDoc>();
    for (const chunk of chunks) {
      try {
        if (chunk.data) doc = A.loadIncremental(doc, chunk.data);
      } catch {
        // Not a document's chunk (a sync state): nothing of the history.
      }
    }
    return doc;
  }

  /**
   * Marks the unpublished file copy `id` before it can reach the storage (OP1r, plan §5): once per id while its mark
   * stands, never for a document G admits, unless it says again after a restart where her text is (`told`, FO-9).
   */
  async #mark(id: string, told = false): Promise<void> {
    const storage = this.#o.storage;
    if (!storage || this.#marked.has(id) || (!told && this.#o.admitted.has(id))) return;
    await storage.save([HELD_MARK, id], new Uint8Array());
    this.#marked.add(id);
  }

  /**
   * Removes the mark of `id`: its copy left the storage, or G names it. In that case once G is stored (FD-4): a crash
   * before would leave a document no node and no mark tells, with what she typed in it.
   */
  async #unmark(id: string): Promise<void> {
    if (this.#o.admitted.has(id)) await this.#indexStored();
    this.#marked.delete(id);
    await this.#o.storage?.removeRange([HELD_MARK, id]).catch(() => {});
  }

  /** FD-4: what told of a file before G did (Go's claim, a mark) leaves once the G that names it is stored. */
  async #indexStored(): Promise<void> {
    if (this.#index) await this.#o.repo.flush([this.#index.documentId]);
  }

  stop(): void {
    this.writeNow();
    this.#stopped = true;
    this.#treeJob = undefined; // a reconciliation still running must not end the next project's « tree due » (AR-6)
    this.#undo?.life.end();
    this.#toast?.life.end();
    this.#offIndex?.();
    this.#offListed?.();
    this.#offStored?.();
    this.#offDisplaced?.();
    this.#cancelHold?.();
    this.#opened?.off();
    this.#leavePending();
    this.#holdHeadings();
    for (const b of this.#bound.values()) {
      b.off();
      if (b.follower) this.#followers.unfollow(b.follower);
    }
    for (const id of [...this.#finding.keys()]) this.#found(id);
  }

  /** Runs `job` in the queue, for its result or its failure. */
  async #queued<T>(job: () => Promise<T>): Promise<T> {
    let done: Promise<T> | undefined;
    await this.#enqueue(async () => {
      done = job();
      await done.catch(() => {});
    });
    return done as Promise<T>;
  }

  /** Runs after the jobs already queued: the reconciliations and publications, one at a time. */
  #enqueue(job: () => Promise<void>): Promise<void> {
    this.#queuedReconcile = undefined;
    this.#queuedDiscover = undefined;
    const next = this.#chain.then(job).catch((err: unknown) => {
      console.warn("files:", err instanceof Error ? err.message : "failed");
    });
    this.#chain = next;
    return next;
  }

  /**
   * The last job queued, when it is a reconciliation that has not started: it reads G and the disk
   * when it starts, so it already covers any later request (MF2).
   */
  #queuedReconcile: Promise<void> | undefined;

  /**
   * Queues a reconciliation, unless the last job queued is one that has not started yet: a burst of
   * G's changes (a peer's many nodes, a sync of a large G) then costs one reconciliation, not one
   * per change, each over every node (MF2: 256 changes cost 256 × 257 nodes).
   */
  #reconcileSoon(): Promise<void> {
    if (this.#queuedReconcile) return this.#queuedReconcile;
    const next = this.#enqueue(() => {
      if (this.#queuedReconcile === next) this.#queuedReconcile = undefined;
      return this.#reconcile();
    });
    this.#queuedReconcile = next;
    return next;
  }

  /** A change of G: its reconciliation is queued, and its tree is due until that one ends (early or not). */
  #treeDueSoon(): void {
    const job = this.#reconcileSoon();
    if (job === this.#treeJob) return;
    this.#treeJob = job;
    this.#o.onTreeDue?.(true);
    void job.then(() => {
      if (this.#treeJob !== job) return; // a later change: its own job answers
      this.#treeJob = undefined;
      this.#o.onTreeDue?.(false);
    });
  }

  /** Reads G and the disk again: one reconciliation, after the queued work (tests, diagnostics). */
  refresh(): Promise<void> {
    return this.#reconcileSoon();
  }

  /**
   * What this device binds and places now (tests, diagnostics): each bound document's path ("" for
   * none), and the wanted placement, path → url. Sorted, so two snapshots compare as values.
   */
  inspect(): { bound: [string, string][]; placed: [string, string][] } {
    const byKey = (x: [string, string], y: [string, string]) =>
      x[0] < y[0] ? -1 : x[0] > y[0] ? 1 : 0;
    return {
      bound: [...this.#bound.values()].map((b): [string, string] => [b.url, b.path]).sort(byKey),
      placed: [...this.#placed].sort(byKey),
    };
  }

  /** Resolves once every queued reconciliation and publication is done (tests, saving). */
  settled(): Promise<void> {
    return this.#chain;
  }

  /** The banners to show, one per file at most. */
  get banners(): FileBanner[] {
    const out: FileBanner[] = [];
    for (const [path, bound] of this.#bounds) out.push({ kind: "bound", path, bound });
    for (const b of this.#bound.values())
      if (this.#over.has(b.url) && b.path)
        out.push({ kind: "bound", path: b.path, bound: "nodes" });
    for (const [path, h] of this.#homonyms)
      out.push({ kind: "homonym", path, theirs: h.theirs, ...this.#asideOf(path) });
    for (const [aside, m] of this.#moved) out.push({ kind: "moved", path: m.path, aside });
    for (const path of this.#held.keys())
      out.push({
        kind: "held",
        path,
        ...(this.#readerHeld.has(path) ? { reader: true as const } : {}),
        ...this.#asideOf(path),
      });
    for (const path of this.#unsafe) out.push({ kind: "unsafe", path });
    for (const [path, d] of this.#diverged) out.push({ kind: "diverged", path, ...d });
    for (const [path, id] of this.#elsewhere) {
      const at = this.#shownPath(id);
      if (at !== undefined && at !== path) out.push({ kind: "elsewhere", path, at });
    }
    if (this.#o.locked() && (this.#o.rightsKnown?.() ?? true))
      for (const path of this.#waitingPaths()) out.push({ kind: "waiting", path });
    for (const path of new Set([...this.#parted.values()].map((g) => g.kept.path))) {
      const hers = this.#partedAt(path);
      const free = hers.some((g) => g.free === false)
        ? false
        : hers.every((g) => g.free) || undefined;
      out.push({ kind: "waitingGone", path, text: textOfParted(hers), free });
    }
    for (const path of this.#invalid) out.push({ kind: "invalid", path });
    for (const path of this.#unnamed) out.push({ kind: "unnamed", path });
    // FD-8, item 8: a file whose node G grew past ED-13's target after it was published is listed too.
    const past: NotShared[] = [];
    for (const b of this.#bound.values())
      if (this.#over.has(b.url) && b.path) past.push({ path: b.path, reason: "nodes" });
    for (const path of this.#blobsOver()) past.push({ path, reason: "nodes" });
    for (const [path, reason] of this.#refusedEdits) past.push({ path, reason });
    const left = [...this.#notShared, ...this.#folded, ...past];
    if (left.length > 0) out.push({ kind: "notShared", path: "", files: left });
    return out;
  }

  /** FO-9: her unshared path → the document of a node elsewhere that holds what she typed there. */
  #elsewhere = new Map<string, string>();
  /** The marked copies a crash left that G does not hold yet, judged when it does ({@link #tellCopy}). */
  #copies = new Set<string>();

  /** FD-4: the records of the outbox that wait for the right to write, by key. */
  #waits = new Map<string, Kept>();
  /** FD-4 « Fichier parti »: the records that wait for a file gone, by key. */
  #parted = new Map<string, Parted>();
  #partedAt(path: string): Parted[] {
    return [...this.#parted.values()].filter((g) => g.kept.path === path);
  }
  /** GF-4: the looks of the outbox at the files its records wait for. */
  #looks = new GoneLooks(() => (this.#o.now ?? (() => performance.now()))());
  /** The records whose file was missed once and is looked at again soon, by key. */
  #lookAgain = new Set<string>();
  /** GF-4: the file the view tells gone, while what she typed in it goes to the outbox. */
  #leftDisk: string | undefined;
  /**
   * FD-4: the files whose text waits for the right to write, each once: a return's record (none once G places its
   * document nowhere: nothing is promised then), a first edit's document, and the keys a view still holds while its
   * document is not built.
   */
  #waitingPaths(): Set<string> {
    const paths = new Set<string>();
    for (const k of this.#waits.values()) {
      const path = k.to ? this.#shownPath(k.to) : undefined;
      if (path !== undefined) paths.add(path);
    }
    for (const o of this.#firstEdits(() => true)) if (typedIn(o)) paths.add(o.path);
    for (const p of this.#waiting()) if (p.pt.waiting > 0) paths.add(p.path);
    return paths;
  }

  /** Where the document `id` is shown here, else the name G gives it. */
  #shownPath(id: string): string | undefined {
    for (const b of this.#bound.values()) if (idOf(b.url) === id && b.path) return b.path;
    return this.#standings(this.#index?.doc()).byDoc.get(id)?.[0]?.plain;
  }

  /** The node of the document `id`: of several, FO-4's first. */
  #nodeOfDoc(id: string): string | undefined {
    return this.#standings(this.#index?.doc()).byDoc.get(id)?.[0]?.node.id;
  }

  /** FO-9: she read where her text is; a restart no longer says it. */
  async dismissElsewhere(path: string): Promise<void> {
    const id = this.#elsewhere.get(path);
    this.#elsewhere.delete(path);
    this.#o.onChange?.();
    if (id !== undefined) await this.#unmark(id);
  }

  /** FO-9: the view of the file `o`, not shared, is now the one of a node; said when that node is elsewhere. */
  #followed(o: Opened): void {
    const { nodeId, documentId } = o.genesis;
    const typed = typedIn(o);
    if (this.#standing(o.path, nodeId, documentId) === "elsewhere")
      void this.#tellElsewhere(o.path, documentId, typed);
    else if (typed) this.#copies.add(documentId); // told if that node leaves before her file is it
    // Nothing typed: a restart has nothing of hers to tell.
    if (!typed) void this.#unmark(documentId);
  }

  /** FO-9: says where the file `path` is now; with keystrokes of hers, a mark says it again after a restart. */
  async #tellElsewhere(path: string, id: string, typed: boolean): Promise<void> {
    this.#elsewhere.set(path, id);
    this.#o.onChange?.();
    if (typed) await this.#mark(id, true).catch(() => {});
  }

  /** FO-9, FD-4: a copy a crash left whose document G holds now: told until she closes the banner, if she typed. */
  async #tellCopy(id: string): Promise<void> {
    const handle = Object.hasOwn(this.#o.repo.handles, id)
      ? this.#o.repo.handles[id as DocumentId]
      : undefined;
    const doc = handle?.isReady() ? (handle.doc() as A.Doc<FileDoc>) : await this.#readStored(id);
    const path = doc?.origin?.toString();
    const typed = doc && path && genesisTextOf(this.#o.projectId, path, doc, id) !== textOf(doc);
    const is = typed && this.#standing(path, nodeIdOf(id), id);
    const at = [...this.#bound.values()].find((b) => idOf(b.url) === id)?.path;
    if (
      is === "here" &&
      path !== undefined &&
      at !== path &&
      !(at === undefined && (await this.#o.disk.owned(path)))
    ) {
      this.#copies.add(id); // her file is not that node yet, or stays beside it: a rename may still come
      return;
    }
    this.#copies.delete(id);
    if (typed && is === "elsewhere") await this.#tellElsewhere(path, id, true);
    else await this.#unmark(id);
  }

  /** The node of G whose document is `url`, once bound here (FO-9: the view of a file just followed). */
  nodeOfUrl(url: string | undefined): string | undefined {
    return (url && this.#bound.get(url)?.nodeId) || undefined;
  }

  /** The node of G whose document is bound at `path`, once published (K1's `node`). */
  nodeAt(path: string): string | undefined {
    for (const b of this.#bound.values()) if (b.path === path) return b.nodeId || undefined;
    return undefined;
  }

  /**
   * The G node of the file at `path`, text or binary (PF-1): the bound text document's, else the placed
   * blob's. Nothing for a file that has no node here (opted out, refused, mid-publication: PF-2).
   */
  nodeOfPath(path: string): string | undefined {
    return this.nodeAt(path) ?? this.#blobAt(path)?.node.id;
  }

  /** The path shown for each G node this device knows (PF-3): the bound documents' and the placed blobs'. */
  pathsByNode(): Map<string, string> {
    const out = new Map<string, string>();
    for (const [path, p] of this.#blobByPath) out.set(p.node.id, path);
    for (const b of this.#bound.values()) if (b.nodeId) out.set(b.nodeId, b.path);
    return out;
  }

  /** The handle bound at `path`, if a published document is projected there. */
  handleAt(path: string): DocHandle<FileDoc> | undefined {
    for (const b of this.#bound.values()) if (b.path === path) return b.handle;
    return this.#opened?.path === path ? this.#opened.handle : undefined;
  }

  /** The outside-edit merge of the file bound at `path` (its toast, Ctrl+Z, « Intégrer »). */
  syncAt(path: string): ExternalSync | undefined {
    for (const b of this.#bound.values()) if (b.path === path) return b.follower?.sync;
    return undefined;
  }

  /** The paths every published text file has on this device. */
  get paths(): string[] {
    return [...this.#bound.values()].map((b) => b.path).filter((path) => path !== "");
  }

  /** ED-13: the characters the loaded file documents hold. */
  #loadedChars(): number {
    const chars = (doc: unknown) => (isFileDoc(doc) ? doc.text.length : 0);
    let n = 0;
    for (const b of this.#bound.values()) n += chars(b.handle.doc());
    const p = this.#pending;
    return n + chars(this.#opened?.handle.doc()) + (p && !p.pt.handle ? p.read.length : 0);
  }

  /**
   * Opens `path`, whose text the workspace just read, for the editor (ED-12): the file is read once
   * (OP1). A published file gives its document. Any other file opens at once on its text, editable,
   * its document built after the first paint (see {@link PendingText}): nothing is made nor stored
   * for a file only viewed (ED-2), and its first change publishes it (ED-3). At a bound of ED-13 it
   * opens read-only with a banner naming the bound.
   */
  async open(path: string, text: string): Promise<FileView> {
    await this.settled();
    // FD-6: which paths this device opted out is held (every pass and every opt-out refreshes it); the
    // first open of a page reads it. Never a wait after the view of the previous file was left: the
    // build of its document could end meanwhile, and the swap below would close it with its edit.
    if (!this.#optedOutAt) await this.#listOptOuts();
    // Judged here for the same reason: at a bound, a file that is a node's is searched for (FO-4).
    const bound = await this.#boundAt(path, text);
    this.current = path;
    const held = [...this.#bound.values()].find((b) => b.path === path);
    // A file bound meanwhile has another view: the pending one of that path is left too.
    if (held || this.#pending?.path !== path) this.#leavePending();
    // A document that is not `{text: string}` opens read-only (ED1 round 4, B2).
    const ro = (h: DocHandle<FileDoc>) => this.#o.locked() || !isFileDoc(h.doc());
    if (held) return { path, handle: held.handle, readOnly: ro(held.handle) };
    // A published document placed at this path, still loading here: its view is that document.
    const placed = this.#placed.get(path);
    if (placed) {
      const handle = await this.#o.repo
        .find<FileDoc>(placed as AutomergeUrl)
        .catch(() => undefined);
      if (handle) return { path, handle, readOnly: ro(handle) };
    }
    // FD-6: a file opted out on this device is never bound to a document, not even an unpublished
    // one: its view reads the disk, read-only. Privacy is structural: at the same bytes its genesis's
    // document is a peer's node's (ED-1), and a keystroke in it would leave with it (FD-11).
    if (this.#optedOutAt?.has(fold(path))) return { path, text, readOnly: true, optedOut: true };
    // The opened file again: the same view, unless the disk changed and nothing was typed in it.
    const o = this.#opened;
    if (o?.path === path && (o.read === text || typedIn(o))) {
      o.view?.back();
      // The same view, which a first edit that comes back to its file never changes (FD-4).
      return {
        path,
        ...(o.view ? { pending: o.view } : { handle: o.handle }),
        readOnly: this.#o.locked(),
      };
    }
    const p = this.#pending;
    if (p?.path === path && (p.read === text || p.pt.waiting > 0))
      return { path, pending: p.pt, readOnly: this.#o.locked() };
    if (this.#bounds.get(path) === "ranks" && this.#rankless.get(path) === text)
      return { path, text, readOnly: true };
    if (bound) {
      this.#bounds.set(path, bound);
      this.#o.onChange?.();
      return { path, text, readOnly: true };
    }
    this.#bounds.delete(path);
    if (this.#opened?.path !== path) this.#close();
    this.#leavePending();
    const holder: { pt?: PendingText<FileDoc> } = {};
    const id = openingId();
    const make = this.#builder(path, text, id, () => holder.pt);
    const pt = new PendingText<FileDoc>(text, make, this.#o.idle, this.#o.dwellMs);
    holder.pt = pt;
    this.#ids.set(pt, id);
    pt.onReady((handle) => this.#landed(pt, handle));
    this.#pending = { id, path, read: text, pt };
    return { path, pending: pt, readOnly: this.#o.locked() };
  }

  /**
   * ED-13: the bound an unpublished file holding `text` would pass, if any. A file already
   * published (its genesis admitted as a file document) is past no bound: it is adopted.
   */
  async #boundAt(path: string, text: string): Promise<"nodes" | "chars" | undefined> {
    const g = this.#index?.doc();
    const nodes = this.#fileUrls(g, derivedFileIds(g)).length;
    const bound = boundOf(
      nodes,
      this.#loadedChars(),
      text.length,
      this.#o.maxChars ?? MAX_FILE_CHARS,
    );
    // Rare: only at a bound is the genesis built now, to tell a published file (K review 8).
    if (bound && (await this.#genesisHere(path, text, this.#clock()))) return undefined;
    return bound;
  }

  /** The file shown on its text is no longer shown (main.typ is): see {@link #leavePending}. */
  leave(): void {
    this.#leavePending();
    this.current = undefined;
  }

  /** FO-3: by what is searched, the first rank not judged yet. */
  #ranks = new Map<string, number>();
  #clock = () => new SearchClock(this.#o.now ?? (() => performance.now()));

  /** FO-3: tries `judge` on the ranks from the first not judged; undefined: past a bound. */
  async #search<T>(
    key: string,
    max: number,
    clock: SearchClock,
    judge: (rank: number) => T | undefined,
  ): Promise<{ found: T } | "time" | "none"> {
    let r = this.#ranks.get(key) ?? 1;
    for (; r <= max; r++) {
      if (r > 1) {
        if (clock.out()) {
          this.#ranks.set(key, r);
          return "time";
        }
        await breathe();
      }
      const found = judge(r);
      if (found !== undefined) {
        this.#ranks.set(key, r); // the ranks below are taken for good: the next search starts here
        return { found };
      }
    }
    this.#ranks.set(key, r);
    return "none";
  }

  /** The nodes G shows, by document and by id; read once per materialization. */
  #standings(doc: IndexDoc | undefined): Standings {
    const all = this.#materialize(doc);
    const known = this.#standingsOf.get(all);
    if (known) return known;
    const byDoc = new Map<string, Placed[]>();
    const byId = new Map<string, Placed>();
    for (const p of all) {
      byId.set(p.node.id, p);
      if (p.node.type !== "text" || !p.url) continue;
      const id = idOf(p.url);
      byDoc.set(id, nameKept([...(byDoc.get(id) ?? []), p]));
    }
    const out = { byDoc, byId, named: documentIdsOf(doc) };
    this.#standingsOf.set(all, out);
    return out;
  }
  #standingsOf = new WeakMap<Placed[], Standings>();

  /**
   * FO-2, FO-10: what G holds at the id `nodeId` of the file `path`; for a text, also under any key that names its
   * document `documentId`. « mine »: elsewhere, made by this device. Only a node of this very file counts for these
   * two: a text node that names its document, or for an image a well-formed blob node. Any other is « elsewhere »,
   * wherever it is.
   */
  #standing(
    path: string,
    nodeId: string,
    documentId?: string,
  ): "absent" | "here" | "mine" | "elsewhere" {
    const doc = this.#index?.doc();
    const s = this.#standings(doc);
    const keyed = Object.hasOwn(doc?.nodes ?? {}, nodeId);
    if (!keyed && (documentId === undefined || !s.named.has(documentId))) return "absent";
    const at = s.byId.get(nodeId);
    const blob = at?.node.type === "blob" ? [at] : [];
    const nodes = documentId === undefined ? blob : (s.byDoc.get(documentId) ?? []);
    if (nodes.some((p) => p.plain === path && !p.refused)) return "here";
    return nodes.some((p) => this.#isMine(p.node.id)) ? "mine" : "elsewhere";
  }

  /**
   * FO-2, the rank G gives (« rang selon G ») of a text file: its genesis at `rank`; undefined when a node took that id.
   * `here`: the documents of the nodes at `path` still loading, one of which this file may be (FO-4).
   */
  #judgeText(
    path: string,
    text: string,
    rank: number,
    here: ReadonlySet<string> = new Set(),
  ): { genesis: FileGenesis; is: "free" | "here" | "retired" } | undefined {
    const genesis = fileGenesis(this.#o.projectId, path, text, saltOf(rank));
    const { documentId, nodeId } = genesis;
    if (here.has(documentId)) return { genesis, is: "here" };
    if (this.#removed(this.#index?.doc()).ids.has(documentId)) return { genesis, is: "retired" };
    return this.#standing(path, nodeId, documentId) === "absent"
      ? { genesis, is: "free" }
      : undefined;
  }

  /** The key of a text file's own memory of ranks (FO-3). */
  async #rankKey(path: string, text: string): Promise<string> {
    return `t|${path}|${toHex(await sha256(text))}`;
  }

  /** FO-2 for a text file, within FO-3's bounds; undefined past one. */
  async #rankText(path: string, text: string, clock: SearchClock) {
    const key = await this.#rankKey(path, text);
    const r = await this.#search(key, TEXT_RANKS, clock, (k) => this.#judgeText(path, text, k));
    return typeof r === "object" ? r.found : undefined;
  }

  /**
   * FO-2, FO-4: the rank of a file that is here or that she types in, within FO-3's bounds: it goes past the ranks of
   * removed files. Undefined past a bound. What was passed is remembered by `here`: a search that knows of no document
   * still loading passes the rank of one, which the search for it must still find.
   */
  async #rankPast(
    path: string,
    text: string,
    clock: SearchClock,
    here: ReadonlySet<string> = new Set(),
  ) {
    const key = `p|${[...here].sort().join()}|${await this.#rankKey(path, text)}`;
    const r = await this.#search(key, TEXT_RANKS, clock, (k) => {
      const j = this.#judgeText(path, text, k, here);
      return j?.is === "retired" ? undefined : j;
    });
    return typeof r === "object" ? r.found : undefined;
  }

  /** Whether `id` is the document FO-2 gives the file `path` holding `text`, free now. */
  async #isRank(path: string, text: string, id: string, clock: SearchClock): Promise<boolean> {
    const r = await this.#rankText(path, text, clock);
    return r?.is === "free" && r.genesis.documentId === id;
  }

  /** The text nodes at `path` that name a file document, the one that keeps the name first (FO-4). */
  #nodesAt(path: string): Placed[] {
    const here = this.#materialize(this.#index?.doc()).filter(
      (p) =>
        p.node.type === "text" &&
        p.plain === path &&
        !p.refused &&
        this.isFileDocument(idOf(p.url)),
    );
    return nameKept(here);
  }

  /**
   * FO-4: the genesis of the node her file at `path` holding `text` is: one that is here and was made from `text`. A
   * loaded document says so itself; one that is not is recognized by the rank of her own file, never waited for.
   */
  async #genesisHere(
    path: string,
    text: string,
    clock: SearchClock,
  ): Promise<FileGenesis | undefined> {
    const waiting = new Set<string>();
    for (const p of this.#nodesAt(path)) {
      const id = idOf(p.url);
      const handle = this.#loaded(p.url);
      if (!handle) waiting.add(id);
      else {
        const g = genesisOf(this.#o.projectId, handle.doc() as A.Doc<FileDoc>, id, text);
        if (g?.documentId === id) return g;
      }
    }
    if (waiting.size === 0) return undefined;
    const r = await this.#rankPast(path, text, clock, waiting);
    return r?.is === "here" ? r.genesis : undefined;
  }

  /** The view of the pending file left: its build stops, unless an edit waits (never dropped). */
  #leavePending(): void {
    const p = this.#pending;
    this.#pending = undefined;
    if (!p) return;
    p.pt.leave();
    this.#left.add(p);
  }

  /** The views whose document is not built: those that left, and the one shown. */
  #waiting(): Waiting[] {
    return [...this.#left, ...(this.#pending ? [this.#pending] : [])];
  }

  /**
   * FD-11: each view of a file under `covers` whose document is not built turns read-only now, and what she typed in it
   * goes to her file (`to`: its name now).
   */
  #closeWaiting(covers: (path: string) => boolean, to?: string): void {
    for (const p of this.#waiting())
      if (covers(p.path)) this.#keepTyped(to ?? p.path, p.read, () => p.pt, p.id);
  }

  /**
   * FD-6, FD-11: no file under `covers` keeps a document nobody shares. What she typed there goes back to her file, and
   * the view of the one shown opens again, on what the file is now.
   */
  async #unbind(covers: (path: string) => boolean): Promise<void> {
    // In the queue, so no publication is under way here; one queued after finds its view gone.
    for (const o of this.#firstEdits(covers)) await this.#giveUp(o);
    this.#closeWaiting(covers);
  }

  /** GF-4: the file at `path` left the disk under its view: her keys wait in the outbox for it, never in a document. */
  fileGone(path: string): Promise<void> {
    return this.#enqueue(async () => {
      this.#leftDisk = path;
      try {
        await this.#unbind((p) => p === path);
      } finally {
        this.#leftDisk = undefined;
      }
    });
  }

  /** The record of what she typed in her file `path` (FD-4), which says so when the view tells that file gone. */
  #keptAt(path: string, read: string, text: string): Kept {
    return { path, read, text, ...(this.#leftDisk === path && { gone: true as const }) };
  }

  /**
   * « Recréer » (FD-4): the file `path` is made again with what waits for it, the newest last. « taken »: something has
   * its name by now, a file or a document of the project; nothing is written. Rejects when Go could not write it.
   */
  recreateGone(path: string): Promise<"made" | "taken"> {
    return this.#queued(async () => {
      const [first, ...more] = this.#partedAt(path);
      if (!first) return "made"; // it went back to its file meanwhile
      const aim = await this.#aimOf(first.kept);
      const taken =
        !aim ||
        aim.shared !== undefined ||
        (await this.#o.disk.writeBack(path, undefined, first.kept.text).then(
          () => false,
          (err: unknown) => {
            if (err instanceof ExternalEditError) return true;
            throw err;
          },
        ));
      if (taken) {
        await this.#waitGone(first.key, first.kept, !aim);
        return "taken";
      }
      await this.#ended(first.key);
      // What she typed on the same text in another view of it merges into it, as an edit of the file (ED-8).
      await this.#replayAll(more.map(({ key, kept: { gone: _, ...kept } }) => ({ key, kept })));
      return "made";
    });
  }

  /**
   * « Oublier ce texte » (FD-4): what waits for the file `path` is erased, if it is still the `text` she was shown.
   * Rejects when a record could not be removed: it is still said.
   */
  forgetGone(path: string, text: string): Promise<void> {
    return this.#queued(async () => {
      const hers = this.#partedAt(path);
      if (textOfParted(hers) !== text) return;
      for (const { key } of hers) {
        await this.#o.storage?.removeRange(key); // refused, it throws here: the banner stays
        await this.#ended(key);
      }
    });
  }

  /**
   * FD-4 « Fichier parti »: the record `kept` waits, for its file is not there, or is not it. She is told once that
   * file is gone (GF-4, {@link GoneLooks}); `taken`, a document of the project has its name.
   */
  async #waitGone(key: string[], kept: Kept, taken = false): Promise<void> {
    this.#keptLeft = true; // each pass looks again
    const at = key.join("/");
    const there = await this.#o.disk.there(kept.path);
    if (!kept.gone) {
      if (there === undefined) return; // no answer is no look
      if (!this.#looks.look(kept.path, there)) {
        if (!there) this.#lookSoon(key);
        return;
      }
      await this.#keep(key, { ...kept, gone: true });
    }
    const free = taken || there === true ? false : there === false || undefined;
    if (this.#parted.has(at) && this.#parted.get(at)?.free === free) return;
    this.#parted.set(at, { key, kept: { ...kept, gone: true }, free });
    this.#o.onChange?.();
  }

  /** The record at `key` goes back to its file, or is told, at the next look. */
  #lookSoon(key: string[]): void {
    const at = key.join("/");
    if (this.#lookAgain.has(at)) return;
    this.#lookAgain.add(at);
    const again = async () => {
      this.#lookAgain.delete(at);
      if (this.#stopped) return;
      const kept = keptOf(await this.#o.storage?.load(key).catch(() => undefined));
      if (kept) await this.#replayAll([{ key, kept }]);
    };
    (this.#o.later ?? pageLater)(() => void this.#enqueue(again), LOOK_MS);
  }

  /** The record at `key` of the outbox has nothing to give back any more. */
  async #ended(key: string[]): Promise<void> {
    this.#waits.delete(key.join("/"));
    if (this.#parted.delete(key.join("/"))) this.#o.onChange?.();
    await this.#o.storage?.removeRange(key).catch(() => {});
  }

  /** The first edits under `covers` that did not end: the one shown, and those a view that left may still hold. */
  #firstEdits(covers: (path: string) => boolean): Opened[] {
    return [...(this.#opened ? [this.#opened] : []), ...this.#released].filter((o) =>
      covers(o.path),
    );
  }

  /** The first edit whose document is `id`, shown or not. */
  #firstEditOn(id: string): Opened | undefined {
    return this.#firstEdits(() => true).find((o) => o.genesis.documentId === id);
  }

  /** The opening of each view: the key of its safety copy. */
  readonly #ids = new WeakMap<PendingText<FileDoc>, string>();

  /** The writes under way for her waiting keystrokes: {@link written} waits for them. */
  #writing = new Set<Promise<void>>();
  /**
   * The pending files left: a key may still come until the next view is in place ({@link release}), and what waits is
   * hers to save until it is in its document ({@link writeNow}, {@link written}).
   */
  #left = new Set<Waiting>();

  /**
   * The page goes, or may (pagehide, hidden, the window's close, another project; FO-3): the keystrokes that still wait
   * for their document are copied to the outbox (FD-4), in this call (E2E1). It chooses no document and searches no
   * rank. A page only hidden goes on as if nothing had happened: the copy leaves once they are in their document
   * ({@link #landed}) or in her file ({@link #keepTyped}); else the next start gives them back to her file. A copy whose
   * save failed is saved again.
   */
  writeNow(): void {
    this.#safety.retry();
    for (const p of this.#waiting())
      if (p.pt.waiting > 0)
        void this.#safety.write(p.id, { path: p.path, read: p.read, text: p.pt.text() });
  }

  /**
   * The keystrokes that waited are in their document. Their safety copy says so before that document is saved (the repo
   * saves later than this call), so a crash between the two never gives them back a second time; it leaves once the
   * document is stored.
   */
  #landed(pt: PendingText<FileDoc>, handle: DocHandle<FileDoc>): void {
    for (const p of this.#left) if (p.pt === pt) this.#left.delete(p);
    const id = this.#ids.get(pt) ?? "";
    const kept = this.#safety.get(id);
    if (!kept) return;
    const landed = { id: handle.documentId, heads: pt.heads ?? [] };
    const job = this.#safety
      .write(id, { ...kept, landed })
      .then(() => this.#o.repo.flush([handle.documentId]))
      .then(() => this.#safety.drop(id))
      .catch(() => {}); // not stored: the copy stays, the next start judges it
    this.#writing.add(job);
    void job.finally(() => this.#writing.delete(job));
  }

  /** At the start: a safety copy whose keystrokes are in a stored document leaves; they are never given back twice. */
  async #settleCopies(storage: FileStorage): Promise<void> {
    for (const { key, data } of await storage.loadRange([KEPT]).catch(() => [])) {
      const at = keptOf(data)?.landed;
      if (!at) continue;
      const held = this.#o.repo.handles[at.id as DocumentId];
      const doc = held?.isReady() ? held.doc() : await this.#readStored(at.id);
      if (doc && holdsHeads(doc, at.heads)) await storage.removeRange(key).catch(() => {});
    }
  }

  /**
   * Resolves once every edit typed on a file shown on its text is in a document (OP1): the
   * pending one shown (its build asked for now) and those left. Saving and closing wait for it
   * before they flush the repo, so a keystroke made before a document existed is stored as any
   * other (K9b, WC1's close cut).
   */
  async written(): Promise<void> {
    for (const p of this.#waiting()) if (p.pt.waiting > 0) await p.pt.ready();
    await Promise.all(this.#writing);
  }

  /**
   * The build of the file shown on its text ({@link #make}). One that fails (its mark not stored, say) is tried again at
   * her first keystroke when nothing is typed; else no document takes what she typed, which goes to her file.
   */
  #builder(
    path: string,
    text: string,
    id: string,
    self: () => PendingText<FileDoc> | undefined,
  ): MakeDoc<FileDoc> {
    return async (wait) => {
      for (let again = false; ; again = true) {
        try {
          return await this.#make(path, text, wait, self, id);
        } catch (err) {
          const waits = (self()?.waiting ?? 0) > 0;
          if (!waits && again) throw err;
          console.warn("files: a document not built:", err instanceof Error ? err.name : "failed");
          if (!waits && (await wait(true))) continue;
          if (waits) this.#keepTyped(path, text, self, id);
          return undefined;
        }
      }
    };
  }

  /**
   * Builds the document of the file shown on its text (OP1, plan §6): the genesis in one idle
   * moment, then, in the next, the document it founds: adopted if it is already published (ED-15),
   * else seeded locally, publishing nothing (ED-2), its first change publishing it (ED-3).
   */
  async #make(
    path: string,
    text: string,
    wait: () => Promise<boolean>,
    self: () => PendingText<FileDoc> | undefined,
    id: string,
    apart = false,
  ): Promise<{ handle: DocHandle<FileDoc>; base: A.Heads } | undefined> {
    // A view left or a FileDocs stopped stops the build, unless an edit waits: it is written to
    // the document and stored, never dropped (K9b), as an edit made on the document would be.
    const gone = () => {
      const pt = self();
      if ((pt?.waiting ?? 0) > 0) return false;
      return this.#stopped || this.#pending?.pt !== pt;
    };
    if (!(await wait()) || gone()) return undefined;
    await this.settled();
    if (gone()) return undefined;
    const clock = this.#clock();
    // FO-4: never the node's document while keystrokes of hers wait in one of her own.
    const found = apart ? undefined : await this.#genesisHere(path, text, clock);
    const here = found && !(await this.#typedApart(path)) ? found : undefined;
    // A file with the bytes of a removed one is a file of its own once typed in: never that one's document, which a
    // keystroke would reach with no node to write it back to her file.
    const ranked = here ? undefined : await this.#rankPast(path, text, clock);
    const genesis = here ?? ranked?.genesis;
    if (!genesis) {
      this.#bounds.set(path, "ranks");
      this.#rankless.set(path, text);
      // What she typed while the ranks were searched goes back to her file.
      this.#keepTyped(path, text, self, id);
      return undefined;
    }
    if (!(await wait()) || gone()) return undefined;
    await this.settled();
    if (gone()) return undefined;
    // A node took that free rank while it was searched: judged again before a copy of it is seeded, and not at the
    // publication alone (FO-4). The search's own judgement (what G holds, never what was admitted) skips it next time.
    if (
      ranked?.is === "free" &&
      this.#standing(path, genesis.nodeId, genesis.documentId) !== "absent"
    )
      return this.#make(path, text, wait, self, id, apart);
    const base = [genesis.hash];
    // Published: admitted as a file document; a listed variant of the same id is not (K review 8).
    if (here) {
      // ED-15: her file is that document (same path, same bytes): it is adopted in place.
      // In the queue: a reconciliation run meanwhile would name the document twice in Go.
      const handle = await this.#queued(() => this.#adopt(path, genesis, text));
      // Go does not give her file to that node: it stays hers, beside it, with a document of its own (ED-14).
      if (handle === "apart") return this.#make(path, text, wait, self, id, true);
      if (this.#pending?.pt === self()) this.#pending = undefined;
      void this.#reconcileSoon();
      if (handle) return { handle, base };
      // FD-6, FD-11: not hers to share (opted out here, or Go refused the path): no document takes her
      // keystrokes, they go to her file.
      this.#keepTyped(path, text, self, id);
      return undefined;
    }
    await this.#mark(genesis.documentId);
    const handle = await openGenesis<FileDoc>(this.#o.repo, genesis, this.#o.storage);
    this.#o.onSeeded?.(handle.documentId, base);
    const onChange = () => this.#publishSoon(opened);
    const opened: Opened = {
      path,
      genesis,
      handle,
      read: text,
      // Where it agrees with her file: its genesis, never what a crash left typed in it.
      point: encodeSyncPoint(base, text),
      stage: "idle",
      view: self(),
      live: false,
      ended: false,
      on: () => {
        opened.live = true;
        handle.on("change", onChange);
      },
      off: () => {
        opened.live = false;
        handle.off("change", onChange);
      },
    };
    const shown = this.#pending?.pt === self();
    if (shown) this.#close();
    // An earlier view of that document: this one holds it from now on.
    for (const o of this.#released) if (o.genesis.documentId === genesis.documentId) this.#end(o);
    opened.on();
    if (shown) {
      this.#opened = opened;
      this.#pending = undefined;
    } else this.#released.push(opened); // its view left: what she typed is published, and the file shown stays so
    return { handle, base };
  }

  /** Asks for the publication of the first edit `o`, unless one is asked already or this device may not write. */
  #publishSoon(o: Opened): void {
    if (this.#o.locked() || o.stage !== "idle" || !o.live) return;
    o.stage = "claim";
    void this.#enqueue(() => this.#publish(o));
  }

  /**
   * Closes the view of the unpublished file: nothing of it was shared, and its document leaves the
   * repo at the next {@link release} (it is imported again, from the disk, if the file reopens).
   */
  #close(): void {
    const o = this.#opened;
    this.#opened = undefined;
    if (!o) return;
    // What waits for the right to write waits on, its view left or not (FD-4).
    if (!(this.#o.locked() && typedIn(o))) o.off();
    this.#released.push(o);
  }

  /** The first edit `o` ends, whatever is shown now: nothing typed in its document publishes it any more. */
  #end(o: Opened): void {
    o.off();
    o.ended = true;
    if (this.#opened === o) this.#opened = undefined;
    this.#released = this.#released.filter((x) => x !== o);
  }

  /**
   * Unpublished files whose view closed or left. Their documents leave the repo once no view reads them; one still
   * `live` and typed in holds keystrokes that are to be published first.
   */
  #released: Opened[] = [];

  /**
   * Removes from the repo the documents of the unpublished files whose view closed. The caller
   * calls it once the next view is in place: an editor still mounted on such a document would read
   * an unloaded handle. A file closed beside a node at its path may now be that node's (FO-4).
   */
  release(): void {
    for (const p of this.#left) if (p.pt.waiting === 0) this.#left.delete(p);
    void this.#enqueue(async () => {
      // main.typ or a shared file is shown; this job runs after a first edit under way.
      if (this.#opened && this.#opened.path !== this.current) this.#close();
      const left: Opened[] = [];
      for (const o of this.#released.splice(0))
        if (o.live && typedIn(o)) this.#released.push(o);
        else {
          o.off();
          left.push(o);
        }
      for (const o of left) {
        const id = o.genesis.documentId;
        if (this.#opened?.genesis.documentId === id || this.#o.admitted.has(id)) continue;
        // One that holds keystrokes stays: automerge-repo saves the empty document an unload leaves over its copy.
        if (await this.#leftGone(o)) continue;
        if (typedIn(o)) await this.#o.repo.flush([id]).catch(() => {});
        else await this.#o.repo.removeFromCache(id).catch(() => {});
      }
      if (left.some((o) => this.#homonyms.has(o.path))) await this.#reconcile();
    });
  }

  /** The document the file `path` is, once shared here. */
  #sharedAt(path: string): DocHandle<FileDoc> | undefined {
    return [...this.#bound.values()].find((b) => b.path === path)?.handle;
  }

  /**
   * FD-4: where the return of `k` goes. To its document once it names one G holds, wherever its file is now (`path` ""
   * when it has none here), never to another file at its old path; else to the file at its path, or to the document of
   * that file if it is shared ({@link #isOf}). Undefined: the record waits, for the document it names is not here, or
   * the one at its path is another file's, or not here yet either.
   */
  async #aimOf(k: Kept): Promise<{ path: string; shared?: DocHandle<FileDoc> } | undefined> {
    const to = this.#docOf(k);
    const b = [...this.#bound.values()].find((x) => (to ? idOf(x.url) === to : x.path === k.path));
    if (b) return to || this.#isOf(b, k) ? { path: b.path, shared: b.handle } : undefined;
    if (to) return undefined;
    // Inkwell's file, of a document placed there and not here yet: whose it is is judged then.
    const awaited = this.#placed.has(k.path) && (await this.#o.disk.owned(k.path));
    return awaited ? undefined : { path: k.path };
  }

  /** FD-4: the document the record `k` names, if it is one of G or a return named it. */
  #docOf(k: Kept): string | undefined {
    const landed = k.landed?.id ?? "";
    return k.to ?? (this.#standings(this.#index?.doc()).named.has(landed) ? landed : undefined);
  }

  /**
   * FD-4, the one judge: whether the document `b`, shared at the path of `k`, is the file she typed in. It is when it was
   * founded at that path, on the very bytes she typed on (ED-15) or by this device, which shares there the file she
   * has; not once her file is gone, for what she shares there since is another. Any other took a name her file left:
   * what she typed is hers alone, and never goes to it.
   */
  #isOf(b: Bound, k: Kept): boolean {
    const doc = b.handle.doc() as A.Doc<FileDoc> | undefined;
    const founded = doc && genesisTextOf(this.#o.projectId, k.path, doc, idOf(b.url));
    return founded !== undefined && (founded === k.read || (!k.gone && this.#isMine(b.nodeId)));
  }

  /**
   * ED-14: the record `k` under the name of her file now, when Go set it aside and the page went before the answer: of
   * the names Go gives, the private file that holds the bytes she typed on. Any other record is given as it is.
   */
  async #underAsideName(k: Kept, files: ReadonlyMap<string, ProjectFile>): Promise<Kept> {
    const here = files.get(k.path);
    if ((here && !here.owned) || this.#docOf(k) || (await this.#aimOf(k))?.shared) return k;
    for (let n = 1; n <= ASIDE_NAMES; n++) {
      const f = files.get(suffixedName(k.path, ASIDE_TAG, n));
      if (f?.optOut && !f.owned && (await this.#textAt(f.path)) === k.read)
        return { ...k, path: f.path };
    }
    return k;
  }

  /** Whether a view shows the file `path`, not shared: one, or one just left, is on it or will be. */
  #shown(path: string): boolean {
    const left = [...this.#left].filter((p) => p.pt.waiting > 0);
    return [this.#opened, this.#pending, ...left, ...this.#released].some((o) => o?.path === path);
  }

  /**
   * FO-4: whether keystrokes of hers for the file `path` wait in the outbox, or in a document of her own no node has.
   * Those that wait for a file gone are not for the one under its name now.
   */
  async #typedApart(path: string): Promise<boolean> {
    for (const { key, data } of (await this.#o.storage?.loadRange([KEPT]).catch(() => [])) ?? []) {
      const kept = this.#safety.has(key[2] ?? "") ? undefined : keptOf(data);
      if (kept?.path === path && kept.to === undefined && !kept.gone) return true;
    }
    for (const { key } of (await this.#o.storage?.loadRange([HELD_MARK]).catch(() => [])) ?? []) {
      const id = key[1];
      if (key.length !== 2 || id === undefined || this.#o.admitted.has(id)) continue;
      const doc = await this.#readStored(id);
      if (doc?.origin?.toString() !== path) continue;
      if (genesisTextOf(this.#o.projectId, path, doc, id) !== textOf(doc)) return true;
    }
    return false;
  }

  /**
   * ED-3: the first change of an opened file publishes it, in order: Go claims the path (a file
   * changed since it was read is merged in as an outside edit, and the claim is tried again), the
   * node is written in G, and then the document is admitted and its changes go out. One path with
   * a discovery's: {@link #publishFile}.
   */
  async #publish(o: Opened): Promise<void> {
    if (this.#stopped || !o.live || this.#o.locked()) {
      o.stage = "idle";
      return;
    }
    // A node named its document while the queue was busy: nothing to publish, the reconciliation gives it her file (ED-15).
    if (this.isFileDocument(o.genesis.documentId)) {
      o.stage = "idle";
      return this.#reconcile();
    }
    // The keystrokes of an earlier view shared her file meanwhile: these go to its document, never to a second one.
    if (this.#sharedAt(o.path)) return this.#abandon(o);
    const item: TextPub = {
      kind: "text",
      path: o.path,
      read: o.read,
      point: o.point,
      genesis: o.genesis,
      handle: o.handle,
      opened: o,
      merge: true,
      abandon: () => this.#abandon(o),
    };
    // A publication that fails (storage, Go) leaves the view free: the next keystroke publishes again (FM1b-3).
    try {
      await this.#publishFile([item], false, []);
    } finally {
      o.stage = "idle";
    }
    if (this.#opened !== o) await this.#leftGone(o);
  }

  /**
   * FD-4 « Fichier parti »: no view shows the first edit `o`, and its file left before it was shared: what she typed
   * waits for that file in the outbox, where it is told. Says whether it does.
   */
  async #leftGone(o: Opened): Promise<boolean> {
    if (o.ended || !typedIn(o) || (await this.#o.disk.there(o.path)) !== false) return false;
    await this.#giveUp(o);
    return true;
  }

  /**
   * FD-4: the one publication path, a first edit's and a discovery's, of text and of blob files. Each
   * file's claim comes first (Go, under its lock: `free` also refuses a path it owns, and any path this
   * device opted out; a blob's claim is ClaimBlob itself); then the write-ahead mark; then every node in
   * one change of G, the blob nodes in changes of at most 1024 (BN-6; one sync message and one
   * reconciliation on each peer, MF2); then each text document is bound; then Go is told what G
   * refers to (BN-3) and the claim is settled, in that order. A claim that fails publishes nothing and
   * leaves nothing in the repo: a first edit's document goes back to her file (`abandon`) when Go
   * refuses the path, and is merged and claimed again when the file changed; a discovery is tried
   * again by the next `Listed`, which its cause fires.
   */
  async #publishFile(items: PubItem[], free: boolean, notShared: NotShared[]): Promise<void> {
    const disk = this.#o.disk;
    const claimed: PubItem[] = [];
    for (const it of items) {
      if (this.#stopped) return;
      const r = it.claimed ? ({ ok: true } as const) : await this.#claim(it, free);
      if (r.ok) claimed.push(it);
      else if (r.refused) {
        if (r.reason) notShared.push({ path: it.path, reason: r.reason });
        if (it.kind === "text") await it.abandon?.();
      }
    }
    if (claimed.length === 0) return;
    const texts = claimed.filter((it): it is TextPub => it.kind === "text");
    for (const it of texts) it.handle ??= await this.#holdGenesis(it.genesis);
    // A node is never written before its document is durable: automerge-repo's import (the genesis a
    // discovery seeds) saves nothing until a later change, so a page closed after the node would leave
    // a node whose document nobody holds (every peer then waits on it, FM1a2).
    await this.#o.repo.flush(texts.map((it) => it.genesis.documentId as DocumentId));
    for (const it of claimed) await disk.markNodeWritten(it.path, claimDoc(it));
    // FO-10: each id is judged again on the G of now, and the nodes are written before any other wait. Never a node G
    // shows removed (FD-4): the claim ends with no node, its path retired.
    const removed = this.#removed(this.#index?.doc());
    const live: PubItem[] = [];
    const ours: PubItem[] = [];
    const ended: { it: PubItem; outcome: "retired" | "taken" }[] = [];
    for (const it of claimed) {
      const [nodeId, id] =
        it.kind === "blob"
          ? [(it.info as BlobInfo).nodeId, undefined]
          : [it.genesis.nodeId, it.genesis.documentId];
      const is = this.#standing(it.path, nodeId, id);
      if (id === undefined ? removed.blobs.has(nodeId) : removed.ids.has(id))
        ended.push({ it, outcome: "retired" });
      else if (is === "elsewhere") ended.push({ it, outcome: "taken" });
      else {
        ours.push(it);
        if (is === "absent") live.push(it);
      }
    }
    for (const it of ours) if (it.kind === "text" && it.opened) it.opened.stage = "node";
    if (live.length > 0) this.#writeNodes(live);
    for (const it of ours) {
      if (it.kind !== "text") continue;
      if (it.opened) {
        it.opened.stage = "idle";
        this.#end(it.opened);
      }
      this.#bind(it.genesis.url, it.path, it.handle as DocHandle<FileDoc>, it.genesis.nodeId);
    }
    // Once each view is closed and bound: an observer that throws never leaves a written node publishable again.
    for (const it of ours) this.#o.onPublished?.(it.path, !free);
    for (const { it, outcome } of ended) {
      if (outcome === "retired") notShared.push({ path: it.path, reason: "retired" });
      await this.#settle(it.path, claimDoc(it), outcome);
      if (outcome === "retired") await this.#giveBack(it);
      else await this.#taken(it);
    }
    if (ours.length + ended.filter((e) => e.outcome === "taken").length === 0) return;
    await this.#reconcile();
    for (const it of ours) await this.#settle(it.path, claimDoc(it), "attested");
  }

  /**
   * FO-10: the claim of `it` ended « taken ». Its document is a node's elsewhere: what she typed stays in it, and the
   * page says where (FO-9; an open view follows at the reconciliation). A node that took the id alone, naming another
   * document or none, leaves hers to nobody: her keystrokes go back to her file, which opens again.
   */
  async #taken(it: PubItem): Promise<void> {
    if (it.kind === "blob") return;
    const id = it.genesis.documentId;
    if (!this.#standings(this.#index?.doc()).named.has(id)) return this.#giveBack(it);
    if (it.opened) return;
    if (it.handle && !onlyGenesis(it.handle.doc() as A.Doc<FileDoc>, it.genesis))
      await this.#tellElsewhere(it.path, id, true);
    else await this.#unmark(id);
  }

  /**
   * FD-4: a publication that ends with no node leaves its document nowhere: the keystrokes it holds go
   * back to her file (`abandon`, or the first edit's on that document), and a genesis only a discovery seeded leaves the
   * repo, with what an earlier view may have left in it written back first.
   */
  async #giveBack(it: PubItem): Promise<void> {
    if (it.kind === "blob") return; // no document: nothing of hers is held
    const o = it.opened ?? this.#firstEditOn(it.genesis.documentId);
    if (it.abandon) await it.abandon();
    else if (o) await this.#abandon(o);
    else {
      if (it.handle) await this.#returnToFile(it.path, it.handle, it.read, it.genesis);
      await this.#dropDoc(it.genesis.documentId as DocumentId);
    }
  }

  /**
   * BN-3 step 1 for a blob file: StoreBlob stores it and ClaimBlob claims it (always free: a blob is found, or
   * added, never typed). What Go refuses publishes nothing: an opt-out, a path retired with these
   * bytes, a file over the limit and a project over its quota are told in the banner (FD-8); a path Go
   * owns is no pass's business; a claim of other bytes pending, a file gone or changed meanwhile wait
   * for the next `Listed`.
   */
  async #claimBlob(it: BlobPub): Promise<ClaimResult> {
    const doc = this.#index?.doc();
    const removed = this.#removed(doc).blobs;
    for (let attempt = 0; attempt < 2; attempt++) {
      const r = await this.#o.disk.storeBlob(it.path);
      if (!r.ok) {
        if (isReported(r.reason)) return { ok: false, refused: true, reason: r.reason };
        return r.reason === "owned" ? { ok: false, refused: true } : { ok: false };
      }
      const rank = await this.#search(
        `b|${it.path}|${toHex(r.hash)}`,
        MAX_RANKS,
        it.clock ?? this.#clock(),
        (k) => {
          const info = blobInfoOf(this.#o.projectId, it.path, r.hash, r.size, k);
          if (removed.has(info.nodeId)) return "retired" as const;
          return this.#standing(it.path, info.nodeId) === "absent" ? info : undefined;
        },
      );
      if (typeof rank !== "object") return { ok: false, refused: true, reason: "ranks" };
      if (rank.found === "retired") return { ok: false, refused: true, reason: "retired" };
      const info = rank.found;
      const c = await this.#o.disk.claimBlob(it.path, info.nodeId, info.content.hash, r.size);
      if (c.ok) {
        it.info = info;
        return { ok: true };
      }
      if (c.reason === "absent") continue;
      if (isReported(c.reason)) return { ok: false, refused: true, reason: c.reason };
      return c.reason === "owned" ? { ok: false, refused: true } : { ok: false };
    }
    return { ok: false };
  }

  /** ED-3 step 1, with the re-read of a file changed since it was read (model `Claim`). */
  async #claim(it: PubItem, free: boolean): Promise<ClaimResult> {
    if (it.kind === "blob") return this.#claimBlob(it);
    for (let attempt = 0; attempt < (it.merge ? 3 : 1); attempt++) {
      try {
        await this.#o.disk.claimText(
          it.path,
          it.point,
          await sha256(it.read),
          it.genesis.documentId,
          free,
        );
        return { ok: true };
      } catch (err) {
        if (err instanceof RefusedError) {
          // Her view opens again on a rule this page had not read (FD-6).
          if (err.reason === "optedOut") await this.#listOptOuts();
          const reason =
            err.reason === "optedOut" || err.reason === "retired" ? err.reason : undefined;
          return { ok: false, refused: true, ...(reason ? { reason } : {}) };
        }
        if (err instanceof ExternalEditError) {
          if (!it.merge || !it.handle) return { ok: false };
        } else if (err instanceof StoreError) {
          console.warn("files: claim:", err.message);
          return { ok: false };
        } else throw err;
      }
      // Nothing was published: the disk's text is merged in from where the document agreed with
      // it, and the claim is asked again for what the disk holds now.
      const text = await this.#o.disk.readText(it.path);
      if (text === undefined) break;
      const merged = mergeOutside(it.handle, it.point, text, OUTSIDE);
      if (!merged) break;
      it.read = text;
      it.point = encodeSyncPoint(merged.heads, text);
      if (it.opened) {
        it.opened.read = it.read;
        it.opened.point = it.point;
      }
    }
    return { ok: false };
  }

  /** ED-3 step 2: the nodes, then (by G's change) the admission. */
  #writeNodes(items: readonly PubItem[]): void {
    if (!this.#index) throw new Error("no index");
    const doc = this.#index.doc();
    if (doc) this.#actors.add(A.getActorId(doc));
    const texts: NewTextNode[] = [];
    const blobs: NewBlobNode[] = [];
    for (const it of items) {
      if (it.kind === "text")
        texts.push({ path: it.path, nodeId: it.genesis.nodeId, url: it.genesis.url });
      else {
        const { nodeId, content } = it.info as BlobInfo;
        blobs.push({ path: it.path, nodeId, content: blobContentString(content) });
      }
    }
    writeNodes(this.#index, this.#o.projectId, texts, blobs, {
      peer: this.#o.me,
      name: this.#o.name?.() ?? "",
    });
  }

  /**
   * The step that ends a claim in Go; one the removal already took is no failure. « Attested » once G is stored (FD-4):
   * else a crash leaves a file Go owns with no node, which another node at that path would write over.
   */
  async #settle(path: string, doc: string, outcome: Settle): Promise<void> {
    if (outcome === "attested") await this.#indexStored();
    try {
      await this.#o.disk.settleClaim(path, doc, outcome);
    } catch (err) {
      if (!(err instanceof RefusedError)) throw err;
    }
  }

  /** The handle of a genesis, seeded here (OP1): what only a discovery holds is never journaled. */
  async #holdGenesis(g: FileGenesis): Promise<DocHandle<FileDoc>> {
    const known = Object.hasOwn(this.#o.repo.handles, g.documentId)
      ? (this.#o.repo.handles[g.documentId] as DocHandle<FileDoc>)
      : undefined;
    if (known?.isReady()) return known;
    await this.#mark(g.documentId);
    const handle = await openGenesis<FileDoc>(this.#o.repo, g, this.#o.storage);
    this.#o.onSeeded?.(handle.documentId, [g.hash]);
    return handle;
  }

  /**
   * FD-4, « Retour au fichier »: the record of `r` goes to the file, replayed on its detached document. The disk's
   * current bytes (`first`, read by the caller, at the first attempt) are merged into it first (ED-8), then Go writes
   * the merged text under ED-7's hash check against those bytes, and reads, merges and writes again if the file
   * changed meanwhile: writing the typed text without the merge would erase a save made in another editor since.
   * Returns what four refusals left (the last bytes read, the text not written), or the record that waits for its
   * document, or for the right to write in it.
   */
  async #backToFile(
    key: string[],
    r: Replay,
    first: string | undefined,
  ): Promise<Kept | undefined> {
    const { path } = r.kept;
    const handle = detachedHandle(r.doc);
    let point = encodeSyncPoint([r.genesis.hash], r.kept.read);
    let read = r.kept.read;
    for (let attempt = 0; attempt < 4; attempt++) {
      // The file is a shared document's by now: what she typed goes to that document, which its projection writes. Go
      // records what a return writes as Inkwell's own, so the document would write over it.
      const aim = await this.#aimOf(r.kept);
      const shared = aim?.shared;
      // This device may not write in it (ED-11: its rights not known yet, a reader, or lost since the file was read).
      const its = shared && !this.#o.locked() ? textOf(shared.doc()) : undefined;
      if (!aim || (shared && its === undefined)) {
        this.#keptLeft = true;
        return shared ? { ...r.kept, to: shared.documentId } : r.kept;
      }
      const cur = its ?? (attempt === 0 ? first : await this.#o.disk.readText(path));
      if (cur === undefined) {
        this.#keptLeft = true; // it left between two attempts: it does not come back this way (« Fichier parti »)
        return r.kept;
      }
      if (cur !== read) {
        const merged = mergeOutside(handle, point, cur, OUTSIDE);
        if (merged) point = encodeSyncPoint(merged.heads, cur);
        read = cur;
      }
      if (shared && its !== undefined) {
        const text = textOf(handle.doc()) ?? its;
        shared.change((d) => A.updateText(d, ["text"], text));
        // As a safety copy that landed ({@link #landed}): a crash now never writes them twice.
        const landed = { id: shared.documentId, heads: A.getHeads(shared.doc() as A.Doc<FileDoc>) };
        await this.#keep(key, { ...r.kept, landed }).catch(() => {}); // the record leaves next, all the same
        await this.#o.repo.flush([shared.documentId]);
        return undefined;
      }
      const text = textOf(handle.doc()) ?? "";
      // Written ahead as it will stand in the file: a crash after Go's write is told by the file holding that text.
      if (text !== r.kept.text) await this.#keep(key, { path, read, text });
      try {
        await this.#o.disk.writeBack(path, await sha256(cur), text);
        return undefined;
      } catch (err) {
        if (!(err instanceof ExternalEditError)) throw err;
      }
    }
    // Every attempt refused: the last bytes read and the text that never reached them.
    return { path, read, text: textOf(handle.doc()) ?? "" };
  }

  /**
   * Takes the document of an unpublished file out of the repo and the storage (FD-4, FD-6). A save
   * automerge-repo scheduled before (its throttle, `saveDebounceRate` 100 ms by default, cannot be
   * cancelled) may still write the range back after the first removal, so the range is removed a
   * second time once that window is over: no chunk of the document survives (privacy: her keystrokes
   * never come back when a peer's document of the same id is loaded).
   */
  async #dropDoc(id: DocumentId): Promise<void> {
    if (this.#o.admitted.has(id)) return;
    const storage = this.#o.storage;
    await this.#o.repo.flush([id]).catch(() => {});
    await this.#o.repo.removeFromCache(id).catch(() => {});
    await this.#removeStored(id);
    if (!storage) return;
    await new Promise((r) => setTimeout(r, SAVE_WINDOW_MS));
    if (this.#o.admitted.has(id)) return;
    await this.#removeStored(id);
    // After the copy's chunks: a crash in between leaves a mark the next start finds with nothing stored.
    await this.#unmark(id);
  }

  /** Removes the stored chunks of `id` through automerge-repo, so it also forgets their heads (FM1a3). */
  async #removeStored(id: DocumentId): Promise<void> {
    // A safety copy judged by this document (FO-3) leaves before it.
    await this.#safety.dropLanded(id);
    const subsystem = this.#o.repo.storageSubsystem;
    // biome-ignore format: one line, the anchor of gates/FM1a3.toml's mutant M5.
    await (subsystem ? subsystem.removeDoc(id) : this.#o.storage?.removeRange([id]))?.catch(() => {});
  }

  /**
   * A first edit that ends without its node: her keystrokes go back to her file and the document leaves. The view left
   * it first ({@link #leaveDocument}): what she types on waits for the document of the file as it will be.
   */
  async #abandon(o: Opened): Promise<void> {
    if (o.ended) return;
    await this.#giveUp(o);
    this.#o.onChange?.();
    if (this.current === o.path) this.#o.onReopen?.(o.path);
  }

  /** FD-4: {@link #backFrom}, then the document of `o` leaves. Nothing for one ended meanwhile. */
  async #giveUp(o: Opened): Promise<void> {
    if (o.ended) return;
    await this.#backFrom(o);
    await this.#dropDoc(o.genesis.documentId);
  }

  /** FD-4: the view leaves the document of `o`, then the keystrokes that document holds go back to her file. */
  async #backFrom(o: Opened): Promise<void> {
    o.stage = "idle";
    let settle: (returned: boolean) => void = () => {};
    const returned = new Promise<boolean>((resolve) => {
      settle = resolve;
    });
    this.#leaveDocument(o, returned);
    let ok = false;
    try {
      await this.#returnToFile(o.path, o.handle, o.read, o.genesis);
      ok = true;
    } finally {
      settle(ok);
    }
  }

  /**
   * FD-4, the one way a view leaves the document of a first edit: in this call the document is read for the last time
   * and takes no other key, and the view edits that text again, its next keys waiting for a document built once the
   * return is over (`returned`). A return that failed gives the view its document back: it still holds the keystrokes.
   * What decides is the document the view holds (`o.view`), never what is shown: the editor of a view that left stays
   * on the screen until the next one is in place.
   */
  #leaveDocument(o: Opened, returned: Promise<boolean>): void {
    const pt = o.view;
    // `#opened` outlives the click to main.typ or to a shared file: `release` ends it later, in the queue.
    const shown = this.#opened === o && this.current === o.path;
    this.#end(o);
    o.view = undefined;
    if (!pt) return;
    if (!shown) pt.leave();
    // Its next keys have a safety copy of their own: the one of the keys in the document is not written over.
    const p: Waiting = { id: openingId(), path: o.path, read: "", pt };
    this.#ids.set(pt, p.id);
    // `takeBack` starts the build, which reads `p.read` only after `returned`, once it is set.
    p.read = pt.takeBack(async (wait) => {
      if (await returned) return this.#builder(p.path, p.read, p.id, () => pt)(wait);
      if (pt.left && pt.waiting === 0) return undefined;
      o.view = pt;
      o.ended = false;
      o.on();
      if (this.#pending === p) {
        this.#pending = undefined;
        this.#opened = o;
      } else this.#released.push(o);
      return { handle: o.handle, base: A.getHeads(o.handle.doc() as A.Doc<FileDoc>) };
    });
    if (pt.left) this.#left.add(p);
    else this.#pending = p;
  }

  /**
   * The copy Go still has of the document `g` founds, beside her file at `path`, that this page does not follow (an
   * earlier page's, or left when Go refused the node a path): bound.
   */
  async #leftAside(
    path: string,
    g: FileGenesis,
    handle: DocHandle<FileDoc>,
  ): Promise<Bound | undefined> {
    const beside = this.#materialize(this.#index?.doc(), { paths: new Set([path]) });
    const at = beside.find((p) => p.url === g.url)?.path;
    if (at === undefined || at === path || !(await this.#o.disk.owned(at))) return undefined;
    this.#bind(g.url, at, handle, g.nodeId);
    const b = this.#bound.get(g.url);
    if (b) b.following = at;
    return b;
  }

  /**
   * ED-15: her file at `path` is the published document `g` founds (same path, same bytes): it is
   * loaded, merged with what this device holds of it, claimed in place and bound, never suffixed.
   * A reader only shows it (ED-11); a file changed since it was read stays hers.
   */
  async #adopt(
    path: string,
    g: FileGenesis,
    text: string,
  ): Promise<DocHandle<FileDoc> | "apart" | undefined> {
    const handle = await openGenesis<FileDoc>(this.#o.repo, g, this.#o.storage);
    // FD-6: an opted-out path is never claimed, not even to be refused (Go refuses it all the same),
    // and no view of it ever gets the peer's document: nothing is returned.
    if (this.#optedOutAt?.has(fold(path))) return undefined;
    if (this.#o.locked()) return handle;
    const bound = this.#bound.get(g.url);
    const there = bound?.following ? bound : ((await this.#leftAside(path, g, handle)) ?? bound);
    if (there) {
      // Bound elsewhere already: projected at a suffixed path (it took that name while her file held the
      // plain one), or named nowhere here. One Go operation claims her path and unbinds the copy
      // (FD-6, ED-15); Go says whether the path is opted out.
      const where = there.following ?? there.path;
      if (fold(where) === fold(path)) return handle;
      const is = await this.#adoptBound(there, path, g, text);
      if (is === "adopted") return handle;
      // Opted out: nothing of the peer's document is hers to type in. Changed: her file is not that document any more.
      return is === "apart" ? is : undefined;
    }
    try {
      await this.#o.disk.claimText(
        path,
        encodeSyncPoint([g.hash], text),
        await sha256(text),
        g.documentId,
        false,
      );
    } catch (err) {
      // Reached on a stale listing while the node is not yet in #bound (defence in depth, no test).
      if (err instanceof RefusedError && err.reason === "optedOut") return undefined;
      // Other bytes since it was judged: her file is not that document any more (FO-4), it is read again.
      if (err instanceof ExternalEditError) return undefined;
      if (err instanceof RefusedError) return "apart";
      throw err;
    }
    this.#bind(g.url, path, handle, g.nodeId);
    await this.#settle(path, g.documentId, "attested");
    // It is the node's here: a later rename has nothing to tell her of this copy (FO-9).
    await this.#unmark(g.documentId);
    return handle;
  }

  /**
   * FD-6, FD-11: the keystrokes a file opted out here has waiting, when no document may take them (its
   * genesis's is a peer's, which they would leave with). The pending text is closed at once, so the
   * view is read-only before any await and no handle is ever exposed to it. Its text is a record of the
   * outbox first, then goes back to the file by {@link #saveKept}, merged on a detached document that is
   * never in the repo; then the view reads the disk. A stop, or four refusals, leave the record: the next
   * start takes it back (FD-4, {@link #recoverAtStart}).
   */
  #keepTyped(
    path: string,
    text: string,
    self: () => PendingText<FileDoc> | undefined,
    id: string,
  ): void {
    const pt = self();
    if (this.#pending?.pt === pt) this.#pending = undefined;
    for (const p of this.#left) if (p.pt === pt) this.#left.delete(p);
    const kept = this.#keptAt(path, text, pt?.close() ?? text);
    // The safety copy of the opening, written over in one save if the page was hidden meanwhile (FO-3).
    const copied = kept.text === text ? this.#safety.drop(id) : this.#safety.write(id, kept);
    const job = this.#enqueue(async () => {
      await copied;
      if (kept.text !== text) {
        await this.#replay(copyKey(id), replayOf(this.#o.projectId, kept));
        this.#safety.forget(id, kept);
      }
      this.#o.onChange?.();
      if (this.current === path) this.#o.onReopen?.(path);
    });
    this.#writing.add(job);
    void job.finally(() => this.#writing.delete(job));
  }

  /**
   * FD-4, FD-11 (FM1b-4b, FM1b-4f3): the keystrokes of `handle` (of the document `genesis` founds), typed against the
   * file's text `read`, go back to the file by {@link #saveKept}, the record keyed by the document's heads as stored
   * (the repo is flushed first). The merge runs on a detached copy, so the stored copy's heads never move once its
   * record is written: a crash before the caller drops it leaves a copy that names this very record. A document
   * holding only its genesis writes nothing.
   */
  async #returnToFile(
    path: string,
    handle: DocHandle<FileDoc>,
    read: string,
    genesis: FileGenesis,
  ): Promise<void> {
    const id = genesis.documentId;
    if (Object.hasOwn(this.#o.repo.handles, id)) await this.#o.repo.flush([id]).catch(() => {});
    const doc = handle.doc() as A.Doc<FileDoc>;
    if (onlyGenesis(doc, genesis)) return;
    const kept = this.#keptAt(path, read, textOf(doc) ?? read);
    const key = await keptKey(id, doc);
    try {
      await this.#saveKept(key, replayOf(this.#o.projectId, kept));
    } catch (err) {
      // The document stays, with these keystrokes and those to come: a record too would give them back twice.
      await this.#o.storage?.removeRange(key).catch(() => {});
      throw err;
    }
  }

  /** Saves the record `kept` at `key` of the outbox, in the storage alone. */
  async #keep(key: string[], kept: Kept): Promise<void> {
    const storage = this.#o.storage;
    if (!storage) {
      console.warn("files: keystrokes not kept (no storage)");
      return;
    }
    await storage.save(key, utf8.encode(JSON.stringify(kept)));
  }

  /**
   * The one write-ahead rule (FM1b-4f3, K): the record `kept` is saved at `key` unless one is there already (the
   * newest: a rewrite of what refusals left, or the record a crash left for these very heads).
   */
  async #keepUnlessPresent(key: string[], kept: Kept): Promise<boolean> {
    const storage = this.#o.storage;
    if (!storage || (await storage.load(key).catch(() => undefined))) return false;
    await this.#keep(key, kept);
    return true;
  }

  /**
   * ED-15 after the fact: her file at `path` is the genesis of the document `b` projects at a suffixed
   * path (or names nowhere yet: then Go is asked for the plain claim, which it refuses for an opted-out path). An outside edit of the copy is merged first and the projection written, so the copy is the
   * document's text (ED-7: Go deletes it only if it is still the text read), then Go adopts her file in
   * place and the document follows `path`. A copy that cannot be made current stays: her file keeps
   * its homonym banner and the next pass tries again (« apart »); « changed »: her file holds other bytes than `text`.
   */
  async #adoptBound(
    b: Bound,
    path: string,
    g: FileGenesis,
    text: string,
  ): Promise<"adopted" | "optedOut" | "changed" | "apart"> {
    const disk = this.#o.disk;
    const aside = b.following ?? "";
    const apart = async () => ((await disk.readText(path)) === text ? "apart" : "changed");
    let copy: string | undefined;
    if (aside !== "") {
      await b.follower?.sync.integrateAsked();
      await b.follower?.projection.flush(true);
      copy = await disk.readText(aside).catch(() => undefined);
      if (copy !== undefined && copy !== textOf(b.handle.doc())) return apart();
    }
    try {
      if (aside === "")
        await disk.claimText(
          path,
          encodeSyncPoint([g.hash], text),
          await sha256(text),
          g.documentId,
          false,
        );
      else
        await disk.adoptInPlace(
          path,
          encodeSyncPoint([g.hash], text),
          await sha256(text),
          g.documentId,
          aside,
          await sha256(copy ?? ""),
        );
    } catch (err) {
      if (err instanceof RefusedError && err.reason === "optedOut") return "optedOut";
      if (err instanceof ExternalEditError || err instanceof RefusedError) return apart();
      throw err;
    }
    if (b.follower) this.#followers.unfollow(b.follower);
    delete b.follower;
    delete b.following;
    b.path = path;
    this.#refusals.delete(b.url); // Go refused it this path for the file that is now its own
    this.#follow(b);
    await this.#settle(path, g.documentId, "attested");
    return "adopted";
  }

  /**
   * FD-3: a pass over the folder's listing, once the queued work is done; a burst of requests (a
   * `Listed` per file of a copied folder) costs one pass, as a burst of G's changes costs one
   * reconciliation (MF2).
   */
  #discoverSoon(): Promise<void> {
    if (this.#queuedDiscover) return this.#queuedDiscover;
    const next = this.#enqueue(() => {
      if (this.#queuedDiscover === next) this.#queuedDiscover = undefined;
      return this.#discover();
    });
    this.#queuedDiscover = next;
    return next;
  }

  /** FO-3: the time the searches of the running pass share. */
  #searches = new SearchClock(() => (this.#o.now ?? (() => performance.now()))());

  /** Runs a pass now, after the queued work (tests, diagnostics); the triggers of FD-3 call it themselves. */
  discover(): Promise<void> {
    return this.#discoverSoon();
  }

  /**
   * What G's history shows removed (FD-1 conditions 7 and 9, FD-4), read once for a pass: the documents
   * some node named and none names now, with the actor that named each, and the blob nodes some change
   * made and none holds now, by node id, with the actor that made each.
   */
  #removed(doc: IndexDoc | undefined): {
    ids: Map<string, string>;
    blobs: Map<string, string>;
  } {
    if (!doc) return { ids: new Map(), blobs: new Map() };
    this.#readHistory(doc);
    // Asked at each rank of each search: read once for a G, as its materialization is.
    const all = this.#materialize(doc);
    let out = this.#removedOf.get(all);
    if (!out) {
      out = {
        ids: this.#urls.removed(documentIdsOf(doc)),
        blobs: this.#urls.removedBlobs(new Set(Object.keys(doc.nodes ?? {}))),
      };
      this.#removedOf.set(all, out);
    }
    return out;
  }
  #removedOf = new WeakMap<Placed[], { ids: Map<string, string>; blobs: Map<string, string> }>();

  /**
   * Reads what G's history gained ({@link UrlHistory}): the documents and blob nodes it named, and the versions of each
   * blob node (BN-12). A G read whole (the first read, or a replaced G) is BN-14's new reference: nothing it holds is
   * told ({@link #noticeReplaced}).
   */
  #readHistory(doc: IndexDoc): void {
    const read = this.#urls.update(doc as A.Doc<IndexDoc>);
    if (read === "unchanged") return;
    if (read === "whole") this.#winners.clear();
    this.#o.onChange?.();
  }

  /**
   * Who wrote under `actor` in G: the shared resolver of the history ({@link authorBook}) over G's claims, the actor
   * mapped back to its author ({@link authorActor}), mine by this device's actors only.
   */
  #authors(doc: IndexDoc): (actor: string) => Author {
    const book = authorBook(this.#claimsOf(doc), { ...this.#o.people?.(), mine: this.#actors });
    return (actor) => book(authorActor(actor));
  }

  /**
   * BN-14, once the tree is placed: each placed blob node whose winning version is not the one last seen moved. When
   * another device wrote the new winner, a line of « Activité »; and, when the winner it replaced was this device's
   * and the path is not held (its banner tells her), a toast: one per update at most, naming the file, or counting
   * them. A node seen for the first time (the first read, a G read whole, a node new here) is only noted.
   */
  #noticeReplaced(doc: IndexDoc): void {
    const author = this.#authors(doc);
    const hers: { path: string; name: string }[] = [];
    for (const { path, node } of this.#blobs) {
      const winner = this.#urls.versions(node.id)[0];
      const last = this.#winners.get(node.id);
      if (!winner || winner === last) continue;
      this.#winners.set(node.id, winner);
      if (last === undefined) continue;
      const by = author(winner.actor);
      if (by.mine) continue;
      const mine = author(last.actor).mine;
      // « Activité » always, hers or not, held or not.
      this.#activity.unshift({
        key: `${winner.counter}@${winner.actor}`,
        name: by.name,
        path,
        when: winner.time,
      });
      if (mine && !this.#held.has(path)) hers.push({ path, name: by.name });
    }
    this.#activity.length = Math.min(this.#activity.length, MAX_ACTIVITY);
    const [one] = hers;
    if (one && hers.length > 1) this.#showToast({ kind: "replacedMany", count: hers.length });
    else if (one) this.#showToast({ kind: "replacedBy", name: one.name, path: one.path });
  }

  /** A life of `ms` on FileDocs' clock; once it expires, `onExpire` runs and the page is told. */
  #life(ms: number, onExpire: () => void): ToastLife {
    return toastLife(
      ms,
      () => {
        onExpire();
        this.#o.onChange?.();
      },
      this.#o.later,
    );
  }

  /** BN-13, BN-14: shows `toast` in place of the one shown, 10 s with an action, else 5 s. */
  #showToast(toast: BlobToast): void {
    this.#toast?.life.end();
    const life = this.#life(toastMs(toast.kind !== "gone"), () => {
      if (this.#toast?.toast === toast) this.#toast = undefined;
    });
    this.#toast = { toast, life };
    this.#o.onChange?.();
  }

  /** The life of the toast of a blob file; the toast holds it while the pointer or the focus is on it. */
  get toastLife(): ToastLife | undefined {
    return this.#toast?.life;
  }

  /** The life of the « Annuler » offer, held the same way (shown only while {@link replaced} is defined). */
  get undoLife(): ToastLife | undefined {
    return this.#undo?.life;
  }

  /** BN-13, BN-14: the toast of a blob file to show, if any. */
  get toast(): BlobToast | undefined {
    return this.#toast?.toast;
  }

  /** The toast of a blob file is closed. */
  closeToast(): void {
    this.#toast?.life.end();
    this.#toast = undefined;
    this.#o.onChange?.();
  }

  /** BN-14: the lines of « Activité » for the blob files another device replaced, newest first. */
  get activity(): readonly BlobActivity[] {
    return this.#activity;
  }

  /** The paths of the placed blob files of the project (their versions are BN-12's list). */
  get blobPaths(): ReadonlySet<string> {
    return new Set(this.#blobByPath.keys());
  }

  /** FM1b-6b: how many `Stored` notices were heard; it rises when the store gained a blob. */
  get stored(): number {
    return this.#stored;
  }

  /** Whether `path` is a blob file of the project (its versions are BN-12's list). */
  isBlobPath(path: string): boolean {
    return this.#blobAt(path) !== undefined;
  }

  /**
   * BN-12: the versions of the blob file `path`, newest first by op order (counter, then actor), the last 256, each
   * with the device that wrote it; undefined when `path` is no blob file.
   */
  blobVersions(path: string): BlobVersion[] | undefined {
    void this.#stored; // a `Stored` notice clears `#gone`: the flags are derived again
    const doc = this.#index?.doc();
    const node = this.#blobAt(path)?.node;
    if (!doc || !node) return undefined;
    const author = this.#authors(doc);
    const records = this.#urls.versions(node.id);
    const over = records[0]?.content ?? "";
    return records.map((r, i) => {
      const by = author(r.actor);
      return {
        id: `${r.counter}@${r.actor}`,
        content: r.content,
        hash: r.hash,
        size: r.size,
        time: r.time,
        by,
        current: i === 0,
        over,
        gone: this.#gone.has(r.hash),
      };
    });
  }

  /** BN-12: for each hash (hex, at most 256), whether Go's store holds the blob: one BlobsHeld. */
  blobsHeld(hashes: readonly string[]): Promise<boolean[]> {
    return hashes.length === 0 ? Promise.resolve([]) : this.#o.disk.blobsHeld(hashes);
  }

  /** Whether this device's storage holds anything of the document `id` (the storage alone: callers judge admission). */
  async #hasStored(id: string): Promise<boolean> {
    const storage = this.#o.storage;
    if (!storage) return false;
    return (await storage.loadRange([id]).catch(() => [])).length > 0;
  }

  /**
   * FD-1 to FD-5, FD-8, FD-9: one pass. A device that may write publishes every file of the folder
   * that is discoverable, in the listing's order up to ED-13's bounds, and records the others with
   * their reason for the banner. The claims of the pass come first, then one change of G.
   */
  async #discover(): Promise<void> {
    const index = this.#index;
    if (!index || this.#stopped) return;
    if (!this.#publishes()) {
      // FD-2: nothing is published; the opt-outs are read all the same (FD-6: a view never binds one).
      this.#dropMoved(new Set((await this.#listOptOuts()).map((f) => f.path)));
      return;
    }
    const disk = this.#o.disk;
    const pass = ++this.#passes;
    this.#searches = this.#clock();
    const waiting = await this.#resume();
    const listing = await this.#listOptOuts();
    this.#dropMoved(new Set(listing.map((f) => f.path)));
    const g = index.doc();
    const all = this.#materialize(g);
    const isBlob = this.#o.isBlob ?? (() => false);
    const { publish: found, notShared } = this.#discoverable(listing, all);
    notShared.push(...waiting);
    // FM1b-3: an instrumented build's e2e hold leaves a path to its first edit (never in a shipped build).
    const publish = found.filter((f) => !this.#o.held?.(f.path));
    const clock = this.#searches;
    const budget = new Budget(
      this.#fileUrls(g, derivedFileIds(g)).length,
      this.#loadedChars(),
      this.#o.maxChars ?? MAX_FILE_CHARS,
    );
    const items: PubItem[] = [];
    let held = false;
    // The nodes G holds, then the pass adds: a tree over MAX_TREE_NODES is refused whole (ADR 0023), so a
    // blob file that would pass it is left out as ED-13's bound leaves out a text (« nodes »).
    let nodes = Object.keys(g?.nodes ?? {}).length;
    const made = new Set<string>();
    const dirs = new Dirs(g, this.#o.projectId); // one reading of G's folders for the pass
    for (const f of publish) {
      if (this.#stopped) return;
      if (isBlob(f.path)) {
        // BN-6: a blob file is published without a document, and ED-13's bounds do not count it. Its
        // hash, hence its node id, is Go's to compute: FD-1's condition 9 (a node G removed) is judged
        // once StoreBlob answered, in #publishFile.
        const would = new Set(made);
        const add = newNodesAt(g, this.#o.projectId, f.path, would, dirs);
        if (nodes + add > MAX_TREE_NODES) {
          notShared.push({ path: f.path, reason: "nodes" });
          continue;
        }
        nodes += add;
        for (const d of would) made.add(d);
        items.push({ kind: "blob", path: f.path, clock });
        continue;
      }
      const o = this.#opened?.path === f.path ? this.#opened : undefined;
      const p = this.#pending?.path === f.path ? this.#pending : undefined;
      // A first edit is under way: its publication is the file's (FD-5).
      if (o && (o.stage !== "idle" || typedIn(o))) continue;
      if (p && p.pt.waiting > 0) continue;
      const read = await disk.read(f.path);
      if (read === undefined) continue;
      if (read === "binary") notShared.push({ path: f.path, reason: "notText" });
      else if (read === "large" || read.text.length > MAX_EDITABLE_CHARS)
        notShared.push({ path: f.path, reason: "tooBig" });
      else {
        const text = read.text;
        // Shown with other bytes than the file has now: the view reads it again first (FD-5).
        if ((o && o.read !== text) || (p && p.read !== text)) continue;
        // An empty file that just appeared is held one more debounce: editors truncate, then write.
        if (text === "" && pass > 1 && !this.#seenPaths.has(f.path)) {
          held = true;
          continue;
        }
        const ranked = await this.#rankText(f.path, text, clock);
        if (ranked?.is !== "free") {
          notShared.push({ path: f.path, reason: ranked ? "retired" : "ranks" });
          continue;
        }
        const genesis = ranked.genesis;
        const bound = budget.take(text.length);
        if (bound) {
          notShared.push({ path: f.path, reason: bound });
          continue;
        }
        const item = await this.#itemOf(f.path, text, genesis, o, pass === 1);
        if (item) {
          items.push(item);
          nodes += newNodesAt(g, this.#o.projectId, f.path, made, dirs);
        }
      }
    }
    this.#seenPaths = new Set(listing.map((f) => f.path));
    if (held) {
      this.#cancelHold?.();
      this.#cancelHold = (this.#o.later ?? pageLater)(() => void this.#discoverSoon(), HOLD_MS);
    }
    await this.#publishFile(items, true, notShared);
    this.#notShared = notShared;
    this.#o.onChange?.();
    const storage = this.#o.storage;
    if (!this.#keptLeft || !storage) return;
    this.#keptLeft = false;
    void this.#enqueue(() => this.#replayKept(storage, new Map(listing.map((f) => [f.path, f]))));
  }

  /**
   * What a discovery publishes of the file at `path` holding `text`: the open view's document when it
   * has no keystroke (it becomes the published document, FD-5), the document a crash left with
   * keystrokes (a first edit starting again, FD-4), or the genesis alone, whose document is made
   * only once Go claimed the path (a refused discovery leaves nothing in the repo).
   */
  async #itemOf(
    path: string,
    text: string,
    genesis: FileGenesis,
    o: Opened | undefined,
    restart: boolean,
  ): Promise<TextPub> {
    if (o)
      return {
        kind: "text",
        path,
        read: text,
        point: o.point,
        genesis: o.genesis,
        handle: o.handle,
        opened: o,
      };
    if (
      restart &&
      this.#unheld(genesis.documentId) &&
      (await this.#hasStored(genesis.documentId))
    ) {
      const handle = await this.#holdGenesis(genesis);
      const doc = handle.doc() as A.Doc<FileDoc>;
      if (!onlyGenesis(doc, genesis))
        return {
          kind: "text",
          path,
          read: text,
          point: encodeSyncPoint([genesis.hash], text),
          genesis,
          handle,
          merge: true,
          abandon: async () => {
            await this.#returnToFile(path, handle, text, genesis);
            await this.#dropDoc(genesis.documentId);
          },
        };
    }
    return {
      kind: "text",
      path,
      read: text,
      point: encodeSyncPoint([genesis.hash], text),
      genesis,
    };
  }

  /**
   * FD-4, once per device: the copies an older build left unmarked, of a file that is owned or opted out, found by the
   * genesis of its bytes (no mark names them), are marked (never a document G admits, {@link #mark}): the loop of
   * marked copies, {@link #recoverMarked}, takes them. Marking is idempotent: a crash before the scan's flag rescans.
   */
  async #recoverLeft(files: readonly ProjectFile[]): Promise<void> {
    for (const f of files) {
      const text = await this.#textAt(f.path);
      if (text === undefined) continue;
      const genesis = fileGenesis(this.#o.projectId, f.path, text);
      if (Object.hasOwn(this.#o.repo.handles, genesis.documentId)) continue;
      if (await this.#hasStored(genesis.documentId)) await this.#mark(genesis.documentId);
    }
  }

  /** The text of her file at `path`, undefined when it is not a text file Go reads. */
  async #textAt(path: string): Promise<string | undefined> {
    const read = await this.#o.disk.read(path);
    return read && typeof read !== "string" ? read.text : undefined;
  }

  /**
   * FM1b-4b: the stored copy `doc` of the document `genesis` founds becomes a record of the outbox, then leaves the
   * storage. Its keystrokes are typed against the text of her file it took in last (its own history says which,
   * {@link outsideText}), else against the genesis. A copy a crash left after its record was saved names that very
   * record (same heads): it is only removed, never doubled.
   */
  async #retire(path: string, id: string, genesisText: string, doc: A.Doc<FileDoc>): Promise<void> {
    // The one admission guard (FM1b-4f3, A): a document G admits, or the repo holds, is never retired; G's is unmarked.
    // Judged at entry and again right before the removal: admission may arrive while the record is saved.
    const held = async () => {
      if (this.#unheld(id)) return false;
      if (this.#o.admitted.has(id)) await this.#unmark(id);
      return true;
    };
    if (await held()) return;
    const key = await keptKey(id, doc);
    const read = outsideText(doc) ?? genesisText;
    const text = textOf(doc) ?? read;
    const wrote = text !== read && (await this.#keepUnlessPresent(key, { path, read, text }));
    if (await held()) {
      // The document keeps these keystrokes: the record this call wrote would replay them a second time.
      if (wrote) await this.#o.storage?.removeRange(key).catch(() => {});
      return;
    }
    await this.#removeStored(id as DocumentId);
    await this.#unmark(id);
  }

  /**
   * FM1b-4b: each record of the outbox goes back to the file ({@link #replay}); one whose file is no longer listed waits
   * ({@link #waitGone}). The one a crash left after Go's write is told by the file, so before another one is written
   * there.
   */
  async #replayKept(storage: FileStorage, byPath: ReadonlyMap<string, ProjectFile>): Promise<void> {
    const left: { key: string[]; kept: Kept }[] = [];
    for (const { key, data } of await storage.loadRange([KEPT]).catch(() => [])) {
      const read = keptOf(data);
      const kept = read && (await this.#underAsideName(read, byPath));
      if (!kept) continue;
      const aim = await this.#aimOf(kept);
      if (!aim) {
        this.#keptLeft = true;
        if (kept.gone) await this.#waitGone(key, kept, true);
        continue;
      }
      if (!aim.shared && !byPath.has(aim.path)) {
        await this.#waitGone(key, kept);
        continue;
      }
      if (aim.path && (await this.#o.disk.readText(aim.path)) === kept.text) await this.#ended(key);
      else left.push({ key, kept });
    }
    await this.#replayAll(left);
  }

  /** Each record of the outbox in `left` goes back to its file, one after the other ({@link #replay}). */
  async #replayAll(left: readonly { key: string[]; kept: Kept }[]): Promise<void> {
    for (const { key, kept } of left) await this.#replay(key, replayOf(this.#o.projectId, kept));
  }

  /**
   * FM1b-4f3 (K): new kept keystrokes go back to the file record first (write-ahead): the record is in the outbox at
   * `key` before anything is written, then replayed ({@link #replay}).
   */
  async #saveKept(key: string[], r: Replay): Promise<void> {
    await this.#keepUnlessPresent(key, r.kept);
    await this.#replay(key, r);
  }

  /** Records of the outbox wait for their file's document, or for the right to write in it: the next pass replays them. */
  #keptLeft = false;

  /**
   * FM1b-4f3 (K): the record at `key` of the outbox, as `r`, goes back to the file by {@link #backToFile}. Written, it
   * leaves; refused four times, or made to wait, it is rewritten in place with what was left. A file that already holds
   * its text (a crash after Go's write, nothing edited since) only removes it: no keystroke is written twice.
   */
  async #replay(key: string[], r: Replay): Promise<void> {
    const { path } = r.kept;
    const aim = await this.#aimOf(r.kept);
    if (aim && !aim.shared) {
      // A publication of that file was cut short: what Go claimed is the text it had then, and once attested its document
      // would write over a return. A node has it: the record waits for that document (a later pass, {@link #keptLeft}).
      // None has: the claim ends first, and the file is hers with what she typed (FO-10).
      const claims = await this.#o.disk.pendingClaims();
      const claim = claims.find((c) => c.path === path && !splitBlobClaimIdentity(c.doc));
      if (claim && this.#standing(path, nodeIdOf(claim.doc), claim.doc) === "here") {
        this.#keptLeft = true;
        await this.#keep(key, { ...r.kept, to: claim.doc });
        return;
      }
      if (claim) await this.#settle(path, claim.doc, "taken");
    }
    // Named from now on: a file renamed while it is read stays the one she typed in.
    const kept = aim?.shared ? { ...r.kept, to: aim.shared.documentId } : r.kept;
    const cur = aim?.path ? await this.#o.disk.readText(aim.path) : undefined;
    if (cur !== undefined) this.#looks.look(path, true);
    if (cur !== kept.text) {
      if (aim && !aim.shared && (cur === undefined || (kept.gone && cur !== kept.read))) {
        // She renamed or removed her file: it does not come back this way, and another one under its name is not it.
        await this.#waitGone(key, kept);
        return;
      }
      const refused = await this.#backToFile(key, { ...r, kept }, cur);
      if (refused) {
        await this.#keep(key, refused);
        if (refused.to && this.#o.locked()) {
          this.#waits.set(key.join("/"), refused);
          this.#o.onChange?.();
        }
        return;
      }
    }
    await this.#ended(key);
  }

  /**
   * FD-4: resumes the claims an interrupted publication left in Go, each by its claimed document
   * (never by its path), without reading G's history for it: its node in G, it only attests; never
   * marked written, it writes the node; marked and absent, it is never written again and the claim
   * settles with no node (released when this device wrote the node and then saw it removed, retired
   * otherwise, so a file whose node this device never wrote is never deleted). A blob's claim is
   * resumed by its node id ({@link #resumeBlob}).
   */
  async #resume(): Promise<NotShared[]> {
    /** FO-7: the claims this pass leaves pending, told while they wait. */
    const waiting: NotShared[] = [];
    const claims = await this.#o.disk.pendingClaims();
    if (claims.length === 0) return waiting;
    const index = this.#index;
    const g = index?.doc();
    const { ids: removed, blobs: removedBlobs } = this.#removed(g);
    const items: PubItem[] = [];
    for (const c of claims) {
      const blob = splitBlobClaimIdentity(c.doc);
      if (blob) {
        if (await this.#resumeBlob(c, blob.nodeId, g, removedBlobs, items))
          waiting.push({ path: c.path, reason: "quota" });
        continue;
      }
      if (await this.#resumeText(c, removed, items))
        waiting.push({ path: c.path, reason: "ranks" });
    }
    await this.#publishFile(items, true, []);
    return waiting;
  }

  /**
   * FD-4, FO-7, FO-10: ends or resumes the claim `c` of a text. True when its search ran out of time: it stays pending,
   * and the next pass goes on.
   */
  async #resumeText(
    c: PendingClaim,
    removed: ReadonlyMap<string, string>,
    items: PubItem[],
  ): Promise<boolean> {
    // FO-10: judged first, marked or not.
    const is = this.#standing(c.path, nodeIdOf(c.doc), c.doc);
    if (is === "elsewhere") {
      await this.#settle(c.path, c.doc, "taken");
      return false;
    }
    const there = is !== "absent";
    const needed = there || (!c.written && !removed.has(c.doc));
    const found = needed ? await this.#claimedGenesis(c) : undefined;
    if (found === "time") return true;
    if (there) {
      if (found) await this.#holdGenesis(found);
      await this.#settle(c.path, c.doc, "attested");
    } else if (!c.written && found && !removed.has(c.doc)) {
      items.push({
        kind: "text",
        path: c.path,
        read: found.text,
        point: encodeSyncPoint([found.hash], found.text),
        genesis: found,
        claimed: true,
      });
    } else if (!c.written) await this.#settle(c.path, c.doc, "retired");
    else {
      const actor = removed.get(c.doc);
      const wroteIt = actor !== undefined && this.#actors.has(authorActor(actor));
      await this.#settle(c.path, c.doc, wroteIt ? "released" : "retired");
    }
    return false;
  }

  /**
   * FO-7: the genesis of the claim `c` of a text, searched at the ranks of the file's bytes with the claim's own memory;
   * undefined when the file changed since, or no rank gives the claimed document.
   */
  async #claimedGenesis(c: PendingClaim): Promise<FileGenesis | "time" | undefined> {
    const read = await this.#o.disk.read(c.path);
    const text = read && typeof read === "object" ? read.text : undefined;
    if (text === undefined || !(await this.#asClaimed(c.path))) return undefined;
    const r = await this.#search(
      `c|${c.path}|${c.doc}|${toHex(await sha256(text))}`,
      TEXT_RANKS,
      this.#searches,
      (k) => {
        const g = fileGenesis(this.#o.projectId, c.path, text, saltOf(k));
        return g.documentId === c.doc ? g : undefined;
      },
    );
    if (r === "time") return r;
    return typeof r === "object" ? r.found : undefined;
  }

  /**
   * FO-7: whether the file `path` still holds the bytes its claim recorded. Go says it: the sync point of the claim is
   * read and set again as it is, which Go refuses for a file changed since. Asked before any rank is computed.
   */
  async #asClaimed(path: string): Promise<boolean> {
    const point = await this.#o.disk.readSyncPoint(path);
    if (point === undefined) return true; // nothing recorded to compare: the ranks tell
    try {
      await this.#o.disk.setSyncPoint(path, point);
      return true;
    } catch (err) {
      if (err instanceof ExternalEditError) return false;
      throw err;
    }
  }

  /**
   * FD-4 for a blob claim `c`, whose identity names the node `nodeId` (BN-2): resumed by that id and
   * never by the path, which a move changes, nor by a recomputed id, which a replacement changes. The
   * node in G, whatever its `content` and path now: a peer that replaced or moved it published it, so
   * the claim only attests (BN-3). Marked and absent: never written again, released when this device
   * wrote it and then saw it removed, retired otherwise. Not marked and absent: Go takes the file
   * again, and accepts the same identity only for the same bytes; a file gone, changed or refused
   * settles the claim retired and deletes nothing (other bytes are a new file for the next pass); a refusal for room
   * (quota) leaves it pending; a file now over the size limit is other bytes, so the claim retires and the file is listed tooBig.
   */
  async #resumeBlob(
    c: PendingClaim,
    nodeId: string,
    g: IndexDoc | undefined,
    removedBlobs: ReadonlyMap<string, string>,
    items: PubItem[],
  ): Promise<boolean> {
    if (c.replace) {
      await this.#resumeReplace(c, nodeId, g);
      return false;
    }
    // FO-10: judged first, marked or not.
    const is = this.#standing(c.path, nodeId);
    if (is !== "absent") {
      await this.#settle(c.path, c.doc, is === "elsewhere" ? "taken" : "attested");
      return false;
    }
    const removedBy = removedBlobs.get(nodeId);
    if (c.written) {
      const wroteIt = removedBy !== undefined && this.#actors.has(authorActor(removedBy));
      await this.#settle(c.path, c.doc, wroteIt ? "released" : "retired");
      return false;
    }
    const claimed = splitBlobClaimIdentity(c.doc)?.content ?? "";
    const content = parseBlobContent(claimed);
    const again = () => this.#o.disk.claimBlob(c.path, nodeId, content.hash, content.size);
    let r = removedBy ? undefined : await again();
    if (r && !r.ok && r.reason === "absent") {
      const s = await this.#o.disk.storeBlob(c.path);
      r = s.ok ? await again() : s;
    }
    // Room or size refused it now: the file is still hers and unpublished, so the claim stays pending and
    // the next pass asks again. Only a real mismatch (the file gone, other bytes, a path Go owns) retires it.
    if (r && !r.ok && r.reason === "quota") return true;
    if (!r?.ok) {
      await this.#settle(c.path, c.doc, "retired");
      return false;
    }
    const info: BlobInfo = { content, nodeId, identity: c.doc };
    items.push({ kind: "blob", path: c.path, info, claimed: true });
    return false;
  }

  /**
   * FD-4 for « Garder le mien » cut by a restart (BN-3, BN-5): the claim replaces the `content` of node `nodeId`.
   * The node gone, the claim retires; its `content` already hers, the claim only attests; otherwise Go judges her
   * file again (PutBlob as the replacement, which takes only the same bytes under the pending claim), and the
   * replacement resumes from the mark, her file held (never written over) until then. A file that no longer holds
   * the bytes she kept retires the claim: `content` stays the node's and Go keeps the path held, so the node never
   * gets a third version; a refusal for room leaves the claim pending for the next pass. A publication of her file
   * replaced outside Inkwell (BN-11) resumes only while `content` is still the base it replaced (`ifBase`).
   */
  async #resumeReplace(c: PendingClaim, nodeId: string, g: IndexDoc | undefined): Promise<void> {
    const node = g && Object.hasOwn(g.nodes ?? {}, nodeId) ? g.nodes[nodeId] : undefined;
    const content = splitBlobClaimIdentity(c.doc)?.content;
    if (!node || content === undefined) {
      await this.#settle(c.path, c.doc, "retired");
      return;
    }
    const now = blobContentOf(node);
    if (now && blobContentString(now) === content) {
      await this.#settle(c.path, c.doc, "attested");
      return;
    }
    const r = await this.#o.disk.putBlob(c.path, nodeId, c.ifBase);
    if (!r.ok && r.reason === "quota") return;
    if (!r.ok || blobContentString({ hash: toHex(r.hash), size: r.size }) !== content) {
      await this.#settle(c.path, c.doc, "retired");
      return;
    }
    if (!c.written) await this.#o.disk.markNodeWritten(c.path, c.doc);
    // BN-11 (LostRace): a publication from the path writes only over the base it replaced; a version that came
    // meanwhile leaves her file held under the question. « Garder le mien » (no base) writes unconditionally.
    await this.#replaceContent(c.path, nodeId, content, c.doc, c.ifBase);
  }

  /**
   * The collision keys of the files the last listing showed opted out (FD-6): adoption never claims
   * them. Undefined until the listing was read once.
   */
  #optedOutAt: ReadonlySet<string> | undefined;

  /** Reads Go's listing for the files opted out here (a rule just set or lifted); returns the listing. */
  async #listOptOuts(): Promise<ProjectFile[]> {
    const listing = await this.#o.disk.listFiles();
    this.#optedOutAt = new Set(listing.filter((f) => f.optOut).map((f) => fold(f.path)));
    // FD-6: a file not shared may be shown, or typed in, since before these rules were read. After the queue: a
    // publication under way there is refused by Go first.
    void this.#enqueue(() => this.#unbind((path) => this.#optedOutAt?.has(fold(path)) === true));
    return listing;
  }

  /**
   * FD-6 « Ne pas synchroniser » on the file or folder `path`, as one job of the queue: an
   * opt-out of a path whose publication is in flight waits until it ends, and never aborts it. If
   * that published, Go refuses (IG-5: a file already shared keeps syncing). If not, before Go
   * records the rule, the text of each unpublished document under it goes back to her file and the
   * document leaves; a view open on it closes, then reads the disk (read-only, bound to nothing).
   */
  optOut(path: string, folder = false): Promise<OptOutResult> {
    let result: OptOutResult = { ok: true };
    return this.#enqueue(async () => {
      const covers = (p: string) => ruleCovers(p, path, folder);
      // IG-4: a file the compilation uses stays shared; the rule is refused, nothing is touched.
      const used = this.#o.usedByEntry;
      if (used) {
        const hit = (await this.#o.disk.listFiles()).find(
          (f) => !f.owned && covers(f.path) && used(f.path),
        );
        if (hit) {
          result = { ok: false, reason: "used", name: hit.path };
          return;
        }
      }
      await this.#unbind(covers);
      try {
        await this.#o.disk.setOptOut(path, true, folder);
      } catch (err) {
        if (!(err instanceof RefusedError && err.reason === "shared")) throw err;
        result = { ok: false, reason: "shared" };
      }
      await this.#listOptOuts();
      this.#o.onChange?.();
      if (this.current !== undefined && covers(this.current)) this.#o.onReopen?.(this.current);
    }).then(() => result);
  }

  /**
   * FD-6 « Resynchroniser »: lifts every rule of this device that covers `path` (FM1A5-1), then runs a pass, so
   * that the ordinary rules apply (a node of G at the path, other bytes: an ED-14 homonym; no node: the file is
   * discovered and imported as a new one). A folder rule frees more than what was pointed at, and sharing cannot
   * be undone: when one is lifted and a file would be shared, `confirm` is asked first, outside the queue, which
   * an open question must not hold. Resolves to undefined, nothing lifted, when `confirm` says no or is absent.
   * Rejects when the preview or the lift fails: the rules not removed still apply.
   */
  async resync(
    path: string,
    folder = false,
    confirm?: (ask: ResyncQuestion) => Promise<boolean>,
  ): Promise<Resynced | undefined> {
    const plan = await this.#o.disk.liftPreview(path, folder);
    const freed = new Set(plan.freed);
    const count = plan.folder ? await this.#wouldShare(freed) : 0;
    if (this.#stopped) return undefined; // no question, and no lift, for a project just left
    if (count > 0 && !(await confirm?.({ folder: plan.folder, count }))) return undefined;
    let failed: { err: unknown } | undefined;
    let shared = 0;
    await this.#enqueue(async () => {
      try {
        await this.#o.disk.setOptOut(path, false, folder);
      } catch (err) {
        failed = { err }; // the queue only logs a job's error: it is thrown once the job is over
        return;
      }
      await this.#listOptOuts();
      // The nodes that had no name here under the rule may have one now.
      for (const [url, r] of this.#refusals) {
        for (const [p, reason] of r.paths)
          if (reason === "excluded" || reason === "ruledPlain") r.paths.delete(p);
        if (r.paths.size === 0) this.#refusals.delete(url);
      }
      await this.#reconcile();
      await this.#discover();
      const listing = await this.#o.disk.listFiles();
      shared = listing.filter((f) => f.owned && freed.has(f.path)).length;
      if (this.current !== undefined) this.#o.onReopen?.(this.current);
    });
    if (failed) throw failed.err;
    return { shared, folder: plan.folder };
  }

  /** How many of the files `freed` by a lift a pass would publish: none where nothing is (FD-2, a reader). */
  async #wouldShare(freed: ReadonlySet<string>): Promise<number> {
    if (!this.#publishes()) return 0;
    const listing = (await this.#o.disk.listFiles())
      .filter((f) => freed.has(f.path))
      .map((f) => ({ ...f, optOut: false }));
    return this.#discoverable(listing, this.#materialize(this.#index?.doc())).publish.length;
  }

  /** FD-2: whether this device publishes what it finds in its folder. */
  #publishes(): boolean {
    return this.#o.discover !== false && !this.#o.locked();
  }

  /** FD-1's conditions that need no content, for `listing` beside the nodes `placed`. */
  #discoverable(listing: readonly ProjectFile[], placed: readonly Placed[]) {
    return discoverable(listing, {
      entry: entryPath(),
      taken: new Set(placed.map((p) => p.key)),
      isBlob: this.#o.isBlob ?? (() => false),
    });
  }

  /**
   * Follows G (ED-4, ED-6, ED-7, ED-14): admits its text nodes, pulls the new ones, decides each
   * node's path on this device, binds the loaded ones, and sends Go the tree.
   */
  /**
   * G's text nodes that name a file document: never the root, G or a variant (base set), but a
   * listed variant that G names under its derived node id, which is that file (ED1 K review 8).
   */
  #fileUrls(doc: IndexDoc | undefined, derived: ReadonlySet<string>): string[] {
    return admittedUrls(doc, this.#o.root).filter(
      (u) => !this.#o.admitted.isBase(idOf(u)) || derived.has(idOf(u)),
    );
  }

  /** Ends the « moved » banners whose kept file left the listing (BN-2, §14.8). */
  async #pruneMoved(): Promise<void> {
    if (this.#moved.size === 0 || this.#stopped) return;
    this.#dropMoved(new Set(await this.#o.disk.listPaths()));
  }

  /**
   * The banner of a file moved aside stays while her file is there under its aside name (BN-2); one that
   * came from Go's Displaced notice is then acknowledged, once, so Go stops sending it (§14.8).
   */
  #dropMoved(disk: ReadonlySet<string>): void {
    let changed = false;
    for (const [kept, m] of this.#moved) {
      if (disk.has(kept)) continue;
      this.#moved.delete(kept);
      changed = true;
      for (const seq of m.seqs) this.#ack(m.path, seq);
    }
    if (changed) this.#o.onChange?.();
  }

  /** Acknowledges Go's Displaced notice `seq` for `path`, once its banner ended (§14.8). */
  #ack(path: string, seq: number): void {
    this.#o.disk.ackDisplaced(path, seq).catch((err: unknown) => {
      // Go sends the notice again at the next connection, and it is acknowledged then.
      console.warn("files: the displaced notice was not acknowledged:", path, err);
    });
  }

  async #reconcile(): Promise<void> {
    const index = this.#index;
    if (!index || this.#stopped) return;
    const doc = index.doc();
    const derived = derivedFileIds(doc);
    const urls = this.#fileUrls(doc, derived);
    const added = this.#o.admitted.refreshIndex(urls, derived);
    // K9: one state per document. The opened view ends the moment its document is admitted: from
    // then on no change of it (a peer's, now let through) can start a publication here, and the
    // placement below adopts it in place (ED-15) or keeps her file (ED-14). Before admission AH-2
    // drops every frame of it, so a change then was her own first edit.
    const o = this.#opened;
    const followed = o && this.isFileDocument(o.genesis.documentId) ? o : undefined;
    // So does one whose view left before it was published.
    const late = this.#released.filter((x) => x.live && this.isFileDocument(x.genesis.documentId));
    for (const x of followed ? [followed, ...late] : late) {
      this.#followed(x);
      this.#end(x);
    }
    for (const id of this.#copies) if (this.#o.admitted.has(id)) await this.#tellCopy(id);
    // ED-13: a node admitted earlier stays (sticky), past the first 256 it is shown as at the bound.
    const target = new Set(urls.slice(0, MAX_TEXT_NODES));
    if (added.length > 0)
      pullAdmitted(this.#o.repo, added, this.#o.ensure ?? ((id) => this.#find(id)));
    const files = new Set(urls);
    const disk = new Set(await this.#o.disk.listPaths());
    this.#dropMoved(disk);
    // Go's refusals hold while their node keeps its plain path, and a « taken » one while the thing
    // in the way is still on the disk (or was never listed: a folder).
    const onDisk = new Set([...disk].map(fold));
    const plainOf = new Map(this.#materialize(doc).map((p) => [p.url, p.plain]));
    for (const [url, r] of this.#refusals) {
      if (plainOf.get(url) !== r.plain) this.#refusals.delete(url);
      else
        for (const [path, reason] of r.paths)
          if (reason === "taken" && r.listed.has(path) && !onDisk.has(fold(path)))
            r.paths.delete(path);
    }
    for (const r of this.#refusals.values())
      for (const path of r.paths.keys()) if (onDisk.has(fold(path))) r.listed.add(path);
    const all = this.#materialize(doc);
    // FD-3: a node that leaves G frees its plain path: a file of hers there may be discoverable now.
    const keys = new Set(all.map((p) => p.key));
    const freed = [...this.#keys].some((k) => !keys.has(k));
    this.#keys = keys;
    if (freed) void this.#discoverSoon();
    const placed = all.filter((p) => files.has(p.url) && this.#o.admitted.has(idOf(p.url)));
    this.#over = new Set(placed.filter((p) => !target.has(p.url)).map((p) => p.url));
    const { want, unnamed, blobs } = await this.#place(placed, disk, all);
    this.#unnamed = unnamed;
    this.#blobs = blobs;
    this.#blobByPath = new Map(blobs.map((p) => [p.path, p]));
    this.#readHistory(doc);
    this.#noticeReplaced(doc);
    // Go's notice of a blob path that came before the tree placed it (a reload: Go sends its pending notices as the
    // stream opens) waited with the followers: the path's state is read now, its banner raised (BN-8, §14.8).
    for (const p of blobs)
      if (this.#followers.takePending(p.path))
        void this.#enqueue(() => this.#readBlobState(p.path));
    // A blob node that left the tree ends its held or unsafe banner. Its state is read once more, after the tree
    // below reached Go, so that Go reads « none » and ends its notice (BN-8, §14.8).
    const blobPaths = new Set(blobs.map((p) => p.path));
    for (const path of new Set([...this.#held.keys(), ...this.#unsafe]))
      if (!blobPaths.has(path)) {
        this.#dropHeld(path);
        this.#unsafe.delete(path);
        void this.#enqueue(() => this.#readBlobState(path));
      }
    // BN-11: a held file is judged again at each new version of its node (its `content` back to her base leaves
    // nothing to choose); a replacement offered back is withdrawn once another version came.
    if (this.#judged.size > 0)
      for (const p of blobs) {
        const at = this.#judged.get(p.path);
        if (at !== undefined && at !== p.node.blob?.hash)
          void this.#enqueue(() => this.#readBlobState(p.path));
      }
    const invalid = new Set<string>();
    /** The documents still followed until bound (K10): loading, or ready but not a file document. */
    const awaited = new Set<string>();
    const invalidIds = new Set<string>();
    for (const [url, path] of want) {
      const handle = this.#loaded(url);
      if (!handle) {
        awaited.add(idOf(url));
        continue; // ED-7: bound once its document is complete
      }
      const b = this.#bound.get(url);
      if (b) b.path = path;
      else if (isFileDoc(handle.doc()))
        this.#bind(url, path, handle, this.#nodeOfDoc(idOf(url)) ?? "");
      else {
        // Fail closed: a document that is not `{text: string}` is never opened nor projected.
        invalid.add(path);
        want.delete(url);
        awaited.add(idOf(url));
        invalidIds.add(idOf(url));
      }
    }
    // ED1 K review 5: a document no longer to be bound here (its node unnamed, refused or gone) is
    // no longer followed; G's own changes reconcile it again if it comes back.
    for (const id of this.#finding.keys()) if (!awaited.has(id)) this.#found(id);
    // Total (ED1 round 4, F1): a bound document the result does not place has no path here and is
    // no longer followed, so no two documents ever hold one path.
    for (const b of this.#bound.values()) if (!want.has(b.url)) this.#unplace(b);
    this.#invalid = invalid;
    this.#invalidIds = invalidIds;
    this.#placed = new Map([...want].map(([url, path]) => [path, url]));
    // FO-9: her file changed meanwhile and stays beside that node (ED-14): with nothing typed, her view goes back to it.
    if (followed && this.current === followed.path && this.#homonyms.has(followed.path))
      if (typedIn(followed)) this.#copies.add(followed.genesis.documentId);
      else this.#o.onReopen?.(followed.path);
    // BN-3: Go learns what G refers to before it learns the tree, and on every start (a restart finds its
    // blobs unreferenced until then).
    await this.#sendReferenced(doc);
    await this.#sendTree();
    this.#o.onChange?.();
  }

  /**
   * BN-3: tells Go the hashes G refers to, when they changed since the last time. The first
   * reconciliation of a start sends them whatever the passes do: Go forgets them with its process.
   */
  async #sendReferenced(doc: IndexDoc | undefined): Promise<void> {
    // The set is a function of G: the same heads, the same set. At a start both are undefined, so the first
    // reconciliation always sends, an empty set included: Go's GC runs only once it knows the set.
    const heads = doc ? A.getHeads(doc as A.Doc<IndexDoc>).join(",") : "";
    if (heads === this.#referenced.heads) return;
    const hashes = referencedOf(doc);
    const key = hashes.map(toHex).join(",");
    if (key === this.#referenced.hashes) {
      this.#referenced.heads = heads;
      return;
    }
    try {
      await this.#o.disk.setReferenced(hashes);
    } catch (err) {
      // Not sent: the next reconciliation sends it again.
      if (!(err instanceof StoreError)) throw err;
      console.warn("files: referenced:", err.message);
      return;
    }
    this.#referenced = { heads, hashes: key };
  }

  /** `b` has no path on this device: nothing projects it nor merges into it. */
  #unplace(b: Bound): void {
    b.path = "";
    if (b.follower) this.#followers.unfollow(b.follower);
    delete b.follower;
    delete b.following;
  }

  /** The last materializations, by G's heads and what this device keeps (ED1 round 4, F3). */
  #memo = new Map<string, Placed[]>();
  /** materialize(G) once per state of G and `keep`: reconciliations and genesisAuthor share it. */
  #materialize(doc: IndexDoc | undefined, keep: Omit<Keep, "refused"> = {}): Placed[] {
    const refused = this.#refusedByName();
    const name = [
      doc ? A.getHeads(doc as A.Doc<IndexDoc>).join(",") : "",
      [...(keep.urls ?? [])].sort().join(","),
      [...(keep.paths ?? [])].sort().join("\u0000"),
      [...refused].sort().join(","),
    ].join("|");
    const known = this.#memo.get(name);
    if (known) return known;
    const out = materialize(doc, this.#o.root, { ...keep, refused });
    remember(this.#memo, name, out, 4);
    return out;
  }

  /** The nodes Go refused by its rules or the disk failed for: never placed, never sent again. */
  #refusedByName(): Set<string> {
    const out = new Set<string>();
    for (const [url, r] of this.#refusals)
      for (const reason of r.paths.values())
        if (reason !== "taken" && reason !== "ruledPlain") out.add(url);
    return out;
  }

  /** The handle of `url` once its document is ready here, else undefined (a find is under way). */
  #loaded(url: string): DocHandle<FileDoc> | undefined {
    const id = idOf(url) as DocumentId;
    const handle = Object.hasOwn(this.#o.repo.handles, id) ? this.#o.repo.handles[id] : undefined;
    if (handle?.isReady()) return handle as DocHandle<FileDoc>;
    this.#find(id);
    return undefined;
  }

  /** K10: the handles followed until their document is bound here, by id → stop following. */
  #finding = new Map<string, () => void>();
  /**
   * Takes the handle of `id` as the loader does (ready, requesting or unavailable: a node named before
   * any device held its document leaves it unavailable until a peer sends it) and reconciles on each
   * of its `heads-changed` until the document is bound, then stops listening. Event-driven: no retry.
   * A ready document that is not a file document reconciles nothing until an edit makes it one
   * (ED1 K review 5): its other edits cost one check, never a reconciliation.
   */
  #find(id: string): void {
    if (this.#finding.has(id) || this.#stopped) return;
    let off = () => {};
    this.#finding.set(id, () => off());
    void this.#o.repo
      .find<FileDoc>(id as DocumentId, { allowableStates: ["ready", "requesting", "unavailable"] })
      .then((handle) => {
        if (this.#finding.get(id) === undefined) return; // bound or stopped meanwhile
        const changed = () => {
          if (this.#invalidIds.has(id) && !isFileDoc(handle.doc())) return;
          void this.#reconcileSoon();
        };
        handle.on("heads-changed", changed);
        off = () => handle.off("heads-changed", changed);
        if (handle.isReady()) changed();
      })
      .catch(() => this.#finding.delete(id));
  }

  /** Stops following the handle of `id` (K10): bound, or this FileDocs stopped. */
  #found(id: string): void {
    this.#finding.get(id)?.();
    this.#finding.delete(id);
  }

  /**
   * Where each admitted text node goes on this device (ADR 0023 with ED-14 and ED-15). The paths are
   * materialize's alone (round 3, B1): this only says which plain paths her own files keep, her
   * published document, or a file of hers never adopted, and materialize gives every node its path
   * around them (the winning node its collision-free suffix). Homonyms are materialize's groups
   * (case-folded). A file of hers whose bytes are a node's genesis is that document: adopted in
   * place. A path Go would refuse is never placed: it is returned as `unnamed`.
   */
  async #place(
    placed: Placed[],
    disk: Set<string>,
    all: Placed[],
  ): Promise<{ want: Map<string, string>; unnamed: string[]; blobs: Placed[] }> {
    /** Her published documents that keep their plain path: url → that path. */
    const want = new Map<string, string>();
    /** Paths her files hold that no document holds, and those where Go found something of hers. */
    const local = new Set<string>();
    // FD-6: a path this device's rule covers is no node's here: the node takes its suffixed name; when
    // that name is covered too (a folder rule covers every name under it) it has no file here.
    const noName = new Set<string>();
    for (const [url, r] of this.#refusals)
      for (const [path, reason] of r.paths) {
        if (reason === "taken" || reason === "ruledPlain") local.add(path);
        else if (reason === "excluded") noName.add(url);
      }
    /** The banners: her path → the winning node, and her file's text then. */
    const told = new Map<string, { winner: Placed; text?: string }>();
    const onDisk = new Map([...disk].map((p) => [fold(p), p]));
    /** The paths Go projects for this device now: confirmed by the trees it accepted. */
    const projected = new Set([...this.#bound.values()].map((b) => b.following));
    /** Go's pending claims, asked for once, when a path is owned and no document of this page is there. */
    let claims: PendingClaim[] | undefined;
    const groups = new Map<string, Placed[]>();
    for (const p of placed) if (!p.refused) groups.set(p.key, [...(groups.get(p.key) ?? []), p]);
    const clock = this.#clock();
    for (const [, group] of groups) {
      const winner = group.find((p) => !p.homonym) ?? (group[0] as Placed);
      const hers = group.filter((p) => this.#bound.has(p.url) && this.#isMine(p.node.id));
      // ED-14: her own published file holds the plain path while Go has it there (or claimed it
      // there, not yet in a tree); once Go moved it away (« Prendre la leur »), it does not. Of
      // several of hers, the one Go has there: a fact, never the first by node id (ED1 P2, seed 6).
      const holding = hers.find((p) => {
        const b = this.#bound.get(p.url) as Bound;
        return (b.following ?? b.path) === p.plain;
      });
      const mine = holding ?? hers[0];
      if (holding) {
        // ED-14: her own published file keeps the plain path on her device; it is what Go refused another node for.
        want.set(holding.url, holding.plain);
        local.delete(holding.plain);
        if (holding !== winner) told.set(holding.plain, { winner });
        continue;
      }
      // A file Inkwell wrote there (this session's tree, or an earlier one: Go owns it) is no person's.
      const at = onDisk.get(winner.key);
      if (mine || at === undefined) continue;
      if (projected.has(at)) continue;
      if (await this.#o.disk.owned(at)) {
        // Owned for a publication of hers not ended yet (its claim names another document): still her file (FD-4).
        claims ??= await this.#o.disk.pendingClaims();
        const claim = claims.find((c) => fold(c.path) === fold(at));
        if (!claim || claim.doc === idOf(winner.url) || claim.replace) continue;
      }
      const text = await this.#o.disk.readText(at).catch(() => undefined);
      // FO-4: never under an open view, nor while keystrokes of hers wait in a document of her own.
      const g =
        text === undefined || this.#shown(at)
          ? undefined
          : await this.#genesisHere(at, text, clock);
      if (g && text !== undefined && !(await this.#typedApart(at))) {
        // ED-15: same path, same bytes: her file is that document, adopted in place.
        await this.#adopt(at, g, text);
        continue;
      }
      // ED-14: a file of hers never adopted keeps the path; the node takes its suffixed name.
      local.add(at);
      told.set(at, text === undefined ? { winner } : { winner, text });
    }
    const final =
      want.size + local.size === 0
        ? all
        : this.#materialize(this.#index?.doc(), { urls: new Set(want.keys()), paths: local });
    // Of two nodes of one document, FO-4's first gives the path (the last one set wins).
    const at = new Map(
      nameKept(final)
        .reverse()
        .map((p) => [p.url, p]),
    );
    const out = new Map<string, string>();
    const unnamed: string[] = [];
    const folded: NotShared[] = [];
    for (const p of placed) {
      const q = at.get(p.url) ?? p;
      if (q.refused && noName.has(p.url)) folded.push({ path: q.plain, reason: "folder" });
      else if (q.refused) unnamed.push(q.plain);
      else out.set(p.url, q.path);
    }
    this.#folded = folded;
    const homonyms = new Map<string, { theirs: string; text?: string }>();
    for (const [path, { winner, text }] of told) {
      const theirs = out.get(winner.url);
      if (theirs) homonyms.set(path, text === undefined ? { theirs } : { theirs, text });
    }
    this.#homonyms = homonyms;
    for (const path of this.#asides.keys())
      if (!homonyms.has(path) && !this.#held.has(path)) this.#asides.delete(path);
    // The blob nodes at the paths this placement leaves them: what the tree carries for them (BN-6).
    const blobs = final.filter((p) => p.node.type === "blob" && !p.refused);
    return { want: out, unnamed, blobs };
  }

  /** Starts projecting a published document to `path`, with its own outside-edit merge (MF-12). */
  #bind(url: string, path: string, handle: DocHandle<FileDoc>, nodeId: string): void {
    const id = idOf(url);
    this.#found(id);
    if (this.#bound.has(url)) return;
    // K4: the variants a file document lists are admitted with it, and pulled (ED-6).
    const variants = () => {
      const added = this.#o.admitted.refreshVariants(id, handle.doc());
      if (added.length > 0)
        pullAdmitted(
          this.#o.repo,
          added,
          this.#o.ensure ?? ((v) => void this.#o.repo.find(v as DocumentId).catch(() => {})),
        );
    };
    handle.on("change", variants);
    this.#bound.set(url, {
      url,
      nodeId,
      path,
      handle,
      off: () => handle.off("change", variants),
    });
    variants();
    this.#holdHeadings();
  }

  /**
   * K3c: every bound file document is watched for heading conflicts while this device may write,
   * through the one registry, closed or open; locked, the hold is released (ED-11).
   */
  #holdHeadings(): void {
    const locked = this.#o.locked() || this.#stopped;
    for (const b of this.#bound.values()) {
      if (locked) {
        b.release?.();
        delete b.release;
      } else b.release ??= headingWatch.hold(b.handle as unknown as DocHandle<HDoc>);
    }
  }

  /**
   * (Re)starts the projection and the outside-edit merge of `b` at its path (MF-12), once Go owns
   * it: after the tree that lists it (ED-7). A file moved to another path follows it there.
   */
  #follow(b: Bound): void {
    if (b.following === b.path) return;
    if (b.follower) this.#followers.unfollow(b.follower);
    const path = b.path;
    b.following = path;
    delete b.follower;
    if (!this.#o.manual()) {
      this.#startFollower(b, path, {});
      return;
    }
    // Ctrl+S mode holds back what is written to a file already on disk, never the first writing of a
    // file that only exists as a peer's document: the copy is read first, and `known` set only when
    // one exists (a file with none is written once, at start).
    // A read that fails (the file is there but unreadable, or not text) is not an absence: the
    // follower then starts as before, writing nothing until the save.
    void this.#o.disk.readProjection(path).then(
      (copy) =>
        this.#startFollower(b, path, copy === undefined ? { absent: true } : { known: copy }),
      () => this.#startFollower(b, path, {}),
    );
  }

  /**
   * Starts the follower of `b` at `path`, unless `b` moved on meanwhile. `disk`, in Ctrl+S mode: what
   * the file holds (`known`), or that it has no copy (`absent`); empty when that is unknown.
   */
  #startFollower(b: Bound, path: string, disk: { known?: string; absent?: true }): void {
    if (b.following !== path || b.follower || this.#stopped) return;
    const o = this.#o;
    b.follower = this.#followers.follow({
      handle: b.handle as DocHandle<{ text: string }>,
      name: path,
      storage: o.disk,
      policy: o.policy,
      manual: o.manual,
      saveDelayMs: o.saveDelayMs,
      ...(o.manual() ? disk : {}),
      onNotice: (notice) => {
        o.onNotice?.(path, notice);
        // A merged outside edit may unblock a move Go skipped: the next tree tries again.
        if (notice?.kind === "merged") void this.#reconcileSoon();
      },
      onDirty: () => o.onChange?.(), // per file, in the followers (K2: unsavedOf)
      onFailed: (err) => {
        this.#writeFailed(path, err);
        o.onFailed?.(path, err);
      },
      onBig: (text) => o.onBig?.(path, text),
      external: (sync) => this.#external(path, sync),
    });
    if (this.#diverged.has(path)) b.follower.projection.hold(true);
  }

  /**
   * ED-7: Go owns and projects the bound paths; then each projection follows its path. A move Go
   * skipped (the file changed outside since Inkwell wrote it: `moveRenamed`'s hash check) is taken
   * back: the file keeps its path and document, and whoever wanted that path waits for the next
   * tree, sent once the outside edit is merged (ADR 0023 with ED-14; model `Rename`).
   */
  async #sendTree(): Promise<void> {
    const disk = this.#o.disk;
    // Go moves a file only from the path its last tree gave it, and only when the new tree no longer
    // lists that path (moveRenamed). So a move is sent while its file is still where Go has it, and
    // the path it leaves stays out of the tree until Go answered for it: the move is then Go's to
    // make or skip by the file alone (a swap sent in one tree was skipped by construction, then taken
    // back against materialize: ED1 P2). A move whose new path another pending move still holds waits
    // at its old path; each round sends at least one, so a chain ends; a cycle, which Go cannot move,
    // is sent whole, and its moves are taken back.
    let pending = [...this.#bound.values()].filter(
      (b) => b.following !== undefined && b.path !== "" && b.following !== b.path,
    );
    for (;;) {
      const held = new Set(pending.map((b) => fold(b.following as string)));
      const ready = pending.filter((b) => !held.has(fold(b.path)));
      const cycle = ready.length === 0 && pending.length > 0;
      const sent = new Set(cycle ? pending : ready);
      const waiting = pending.filter((b) => !sent.has(b));
      const at = (b: Bound) =>
        waiting.includes(b)
          ? (b.following as string)
          : !cycle && !sent.has(b) && held.has(fold(b.path))
            ? ""
            : b.path;
      await this.#treeFacts(await disk.sendTree(this.#tree(at)));
      if (sent.size > 0) {
        // A move Go skipped (the file changed outside since Inkwell wrote it: the hash check) is
        // taken back: the file keeps its path and document until its outside edit is merged.
        const on = new Set(await disk.listPaths());
        for (const b of sent) {
          const from = b.following as string;
          if (b.path === "" || !on.has(from) || on.has(b.path)) continue;
          for (const c of this.#bound.values()) if (c !== b && c.path === from) this.#unplace(c);
          b.path = from;
        }
      }
      if (held.size === 0 || cycle) break;
      pending = waiting;
    }
    for (const b of this.#bound.values()) if (b.path) this.#follow(b);
  }

  /**
   * Go's answer to a tree is the fact (ED1 round 4): each refused entry is recorded with its reason,
   * its document loses that path here, and the next reconciliation places it elsewhere (« taken »)
   * or shows it « unnamed » (its rules, or the disk): never sent there again.
   */
  async #treeFacts(refused: Refusal[]): Promise<void> {
    if (refused.length === 0) return;
    const plain = new Map(this.#materialize(this.#index?.doc()).map((p) => [p.url, p.plain]));
    let learnt = false;
    for (const r of refused)
      for (const b of this.#bound.values()) {
        if (b.path !== r.path) continue;
        const fact = this.#refusals.get(b.url) ?? {
          plain: plain.get(b.url) ?? "",
          paths: new Map(),
          listed: new Set(),
        };
        // Go's one `excluded` read once (FM1b-4f2): at the node's plain path her rule keeps her own file there.
        const reason = r.reason === "excluded" && r.path === fact.plain ? "ruledPlain" : r.reason;
        learnt ||= fact.paths.get(r.path) !== reason;
        fact.paths.set(r.path, reason);
        this.#refusals.set(b.url, fact);
        this.#unplace(b);
      }
    // FM1b-4f3 (L): a fixpoint by new facts only (worklist iteration): a refusal already known is a placement fault,
    // told, never another reconciliation (one such fault would otherwise loop and freeze the page).
    if (learnt) void this.#reconcileSoon();
    else console.warn("files: a refused path was sent again");
  }

  /** The tree of the bound files, main.typ first, each at `at`'s path for it ("" for none). */
  #tree(at: (b: Bound) => string = (b) => b.path): TreeEntry[] {
    const text = (path: string, url: string, main = false): TreeEntry => ({
      path,
      type: NodeType.text,
      url,
      size: 0,
      main,
    });
    return [
      text(MAIN_PATH, this.#o.root, true),
      ...[...this.#bound.values()]
        .map((b) => ({ url: b.url, path: at(b) }))
        .filter((b) => b.path !== "")
        .map((b) => text(b.path, b.url)),
      ...this.#blobEntries(),
    ];
  }

  /**
   * The tree entries of the placed blob nodes (BN-6): their hash and size, at their path, in path order. A
   * node whose size cannot be its hash's (BN-9) keeps its path and is not sent: it asks for nothing. Go
   * refuses a tree of more than MAX_TREE_NODES entries whole (ADR 0023), so after the text entries (ED-13)
   * only the blob nodes that fit are sent ({@link #blobsOver} lists the others).
   */
  #blobEntries(): TreeEntry[] {
    return this.#blobSplit(true).sent;
  }

  /**
   * BN-7: the device claims of G's history ({@link claimsOf}), read on from the heads last seen instead of from the
   * start at each tree: one actor's changes form a line, so the newest claim of each actor is the same.
   */
  #claims: {
    index: DocHandle<IndexDoc> | undefined;
    heads: A.Heads;
    byActor: Record<string, DeviceClaim>;
  } = { index: undefined, heads: [], byActor: {} };

  /** The device claims of `g`, the document of the index (see {@link #claims}). */
  #claimsOf(g: IndexDoc): Readonly<Record<string, DeviceClaim>> {
    if (this.#claims.index !== this.#index)
      this.#claims = { index: this.#index, heads: [], byActor: {} };
    const c = this.#claims;
    Object.assign(c.byActor, claimsOf(stepsOf(g, c.heads)));
    c.heads = A.getHeads(g);
    return c.byActor;
  }

  /** The paths of the blob nodes the tree leaves out at its bound, reported as ED-13's bound reports a text node past it (« nodes »). */
  #blobsOver(): string[] {
    return this.#blobSplit().over;
  }

  /**
   * The placed blob nodes that fit in the tree after its text entries (main.typ included), and the paths of the
   * others. With `authors`, each entry names the device that wrote its winning `content` (BN-7), when G's history
   * knows it: Go asks it first; and it lists this device's own losing values of `content` (BN-5a).
   */
  #blobSplit(authors = false): { sent: TreeEntry[]; over: string[] } {
    const g = authors ? this.#index?.doc() : undefined;
    const claims = g ? this.#claimsOf(g) : {};
    const fit: Placed[] = [];
    for (const p of this.#blobs) if (p.node.blob && !blobSizeFault(p.node.blob)) fit.push(p);
    fit.sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : 0));
    const texts = 1 + [...this.#bound.values()].filter((b) => b.path !== "").length;
    const room = Math.max(0, MAX_TREE_NODES - texts);
    const sent: TreeEntry[] = [];
    for (const p of fit.slice(0, room)) {
      const blob = p.node.blob as NonNullable<typeof p.node.blob>;
      const author = g && contentAuthorOf(g, p.node.id, claims);
      // BN-5a: this device's own values of `content` that lost to a concurrent one: Go holds a file holding one.
      const lost = g ? ownLostContents(g, p.node.id, claims, this.#o.me).slice(0, MAX_LOST) : [];
      sent.push({
        path: p.path,
        type: NodeType.blob,
        hash: fromHex(blob.hash),
        size: blob.size,
        main: false,
        ...(author && validPeer(author) ? { author } : {}),
        ...(lost.length > 0 ? { lost: lost.map(fromHex) } : {}),
      });
    }
    return { sent, over: fit.slice(room).map((p) => p.path) };
  }

  /**
   * Go reported an outside edit of `path` (ED-8): merged from its sync point whether the file is
   * open or not. A reader's is never merged nor overwritten: the file is marked as diverged (ED-17).
   * At a blob node's path, Go tells that the arrival found her file there or could not write it (BN-8,
   * §14.8): its state is asked, and the banner follows it.
   */
  notify(path: string): void {
    if (this.#blobs.some((p) => p.path === path))
      void this.#enqueue(() => this.#readBlobState(path));
    else this.#followers.notify(path);
  }

  /**
   * ED-14 for one blob node (BN-5, BN-10, BN-11), §14.8: what Go's BlobState says of the blob path `path`, the banner
   * says: her held file (the two choices, on the bytes Go showed), a folder that cannot take the write, or her file
   * replaced outside Inkwell while the node is still its base: published, unless she cannot write (held, one
   * action); any other state ends them.
   */
  async #readBlobState(path: string): Promise<void> {
    if (this.#stopped) return;
    const { state, sum, base } = await this.#o.disk.blobState(path);
    this.#unsafe.delete(path);
    this.#refusedEdits.delete(path);
    this.#readerHeld.delete(path);
    const at = this.#blobAt(path)?.node.blob?.hash;
    if (state === "edited" && base && !this.#o.locked()) {
      this.#dropHeld(path);
      await this.#publishEdited(path, sum, toHex(base));
      return;
    }
    if (state === "held" || state === "edited") {
      this.#hold(path, sum, at);
      if (this.#o.locked()) this.#readerHeld.add(path);
    } else this.#dropHeld(path);
    if (state === "unsafe") this.#unsafe.add(path);
    this.#o.onChange?.();
  }

  /**
   * BN-11: her file at the blob path `path` replaced its copy outside Inkwell while the node's `content` is still
   * its base (`base`, hex): published as BN-3's replacement, through the « Garder le mien » path, no question. The
   * comparison with the base is made again in the change of G that writes `content` (`LostRace`): a version arrived
   * since leaves her file held, never written over. A refusal of PutBlob publishes nothing and says why (FD-8).
   */
  async #publishEdited(path: string, sum: Uint8Array, base: string): Promise<void> {
    const index = this.#index;
    const node = this.#blobAt(path)?.node;
    if (!index || !node?.blob || this.#stopped) return;
    if (node.blob.hash !== base) {
      // G moved past Go's tree already: another version came, the file is held (BN-5); the next state says so.
      this.#hold(path, sum, node.blob.hash);
      this.#o.onChange?.();
      return;
    }
    const was = blobContentString(node.blob);
    const r = await this.#o.disk.putBlob(path, node.id, base);
    if (!r.ok) {
      if (isReported(r.reason)) this.#refusedEdits.set(path, r.reason);
      else console.warn("files: her edited file was not taken for the node:", path, r.reason);
      this.#o.onChange?.();
      return;
    }
    const content = blobContentString({ hash: toHex(r.hash), size: r.size });
    const identity = blobClaimIdentity(node.id, content);
    await this.#o.disk.markNodeWritten(path, identity);
    if (await this.#replaceContent(path, node.id, content, identity, base)) {
      this.#offerUndo({ kind: "edited", path, hash: toHex(r.hash), base: was, sum });
    }
    this.#o.onChange?.();
  }

  /** Her file at the blob path `path` held, on the bytes Go showed (`sum`), judged at the node's version `at`. */
  #hold(path: string, sum: Uint8Array, at: string | undefined): void {
    this.#held.set(path, sum);
    if (at !== undefined) this.#judged.set(path, at);
  }

  /** The placed blob path `path`, if the tree has one. */
  #blobAt(path: string): Placed | undefined {
    return this.#blobByPath.get(path);
  }

  /**
   * BN-11, BN-13: what was just written at `u.path` is offered back for `ms`; any « Annuler » offered before ends (a
   * single toast, `RestoreKeepsUndo`).
   */
  #offerUndo(u: UndoOffer): void {
    this.#undo?.life.end();
    const life = this.#life(toastMs(true), () => {
      this.#undo = undefined;
    });
    this.#undo = { ...u, life };
    // FM1A5-5: her own change of a file ends the notice about it, or « Annuler » would bring it back.
    const told = this.#toast?.toast;
    if (told && "path" in told && told.path === u.path) this.closeToast();
  }

  /**
   * The replacement « Annuler » can take back: only while her version is still the node's `content`; another
   * version, arrived since, withdraws the action (`UndoOverOther`: never overwrite another's version). For a version
   * gone back to (BN-13), while it is still the whole winning value.
   */
  get replaced(): Replaced | undefined {
    const u = this.#undo;
    if (!u) return undefined;
    if (u.kind === "restored")
      return this.#winnerAt(u.path) === u.content ? { path: u.path, restored: true } : undefined;
    const now = this.#blobAt(u.path)?.node.blob?.hash;
    return now === u.hash ? { path: u.path } : undefined;
  }

  /** The whole winning `content` of the blob node at `path`, as G holds it now. */
  #winnerAt(path: string): string | undefined {
    const id = this.#blobAt(path)?.node.id;
    return id === undefined ? undefined : contentOf(this.#index?.doc(), id);
  }

  /**
   * BN-11 « Annuler »: Go revives the base first (its bytes must still be in the store: `UndoUnheld`, nothing is
   * written otherwise and the toast says so); her edited file moves aside (local, excluded, « … (ma version) »: no
   * byte is lost), then the base is republished as a new replacement, in one change of G that compares `content` with
   * her version. Go's refusal (another version, her file changed) writes nothing. BN-13 « Annuler »: going back
   * again, to the value just replaced, by the same rule and guard ({@link #restoreTo}).
   */
  undoReplace(): Promise<void> {
    return this.#enqueue(async () => {
      const index = this.#index;
      const u = this.#undo;
      const node = u && this.replaced ? this.#blobAt(u.path)?.node : undefined;
      if (!index || !u || !node || this.#stopped) return;
      u.life.end();
      this.#undo = undefined;
      this.#o.onChange?.();
      if (u.kind === "restored") {
        await this.#restoreTo(u.path, u.back, u.content);
        return;
      }
      const base = tryParseBlobContent(u.base);
      const size = base && (await this.#o.disk.reviveBlob(base.hash));
      if (!base || size === undefined) {
        this.#showToast({ kind: "gone", path: u.path });
        return;
      }
      const done = await this.#o.disk.undoAside(u.path, ASIDE_TAG, u.sum).catch(() => undefined);
      if (done?.outcome !== "moved") return;
      this.#markMoved(done.name, u.path);
      this.#writeContent(index, node.id, blobContentString({ hash: base.hash, size }), u.hash);
      await this.#reconcile();
    });
  }

  /**
   * BN-13: goes back to `version` of the blob file `path`, for a device that can write (ED-11) and a path not held
   * under ED-14's question (it comes first). Says whether it wrote; then the toast offers « Annuler » for 10 s.
   */
  async restoreVersion(path: string, version: BlobVersion): Promise<boolean> {
    let done = false;
    await this.#enqueue(async () => {
      if (this.#o.locked() || this.#held.has(path)) return;
      const wrote = await this.#restoreTo(path, version.content, version.over);
      if (wrote) this.#offerUndo({ kind: "restored", path, content: wrote, back: version.over });
      done = wrote !== undefined;
      this.#o.onChange?.();
    });
    return done;
  }

  /**
   * BN-13 in BN-3's order, bytes first: Go revives the blob of `content` and answers its stored size (a blob it lacks
   * writes nothing: « Pas sur cet appareil »); then one change of G writes `blake3:<hash>:<stored size>`, the size
   * always the store's, only while the whole winning value is still `over`; the reconciliation sends Referenced and
   * BN-10 writes the copy. Nothing else is written: Go is asked for no write. Resolves with the value written.
   */
  async #restoreTo(path: string, content: string, over: string): Promise<string | undefined> {
    const index = this.#index;
    const node = this.#blobAt(path)?.node;
    const blob = tryParseBlobContent(content);
    if (!index || !node || !blob || this.#stopped) return undefined;
    const size = await this.#o.disk.reviveBlob(blob.hash);
    if (size === undefined) {
      this.#gone.add(blob.hash);
      return undefined;
    }
    this.#gone.delete(blob.hash);
    const value = blobContentString({ hash: blob.hash, size });
    const wrote = this.#writeContent(index, node.id, value, undefined, over);
    await this.#reconcile();
    return wrote ? value : undefined;
  }

  /** §14.8: a write the folder could not make safely raises the file's banner; the next write ends it. */
  #writeFailed(path: string, err: unknown): void {
    const unsafe = err !== undefined && isUnsafeFolder(err);
    if (unsafe === this.#unsafe.has(path)) return;
    if (unsafe) this.#unsafe.add(path);
    else this.#unsafe.delete(path);
    this.#o.onChange?.();
  }

  /**
   * What an outside edit of a followed file does: the merge, or, for a reader, the mark that it
   * diverged; it is never merged nor overwritten (ED-17).
   */
  #external(path: string, sync: ExternalSync): void {
    const b = [...this.#bound.values()].find((x) => x.path === path);
    if (!b) return;
    const d = this.#diverged.get(path);
    if (this.#o.locked() || d) {
      b.follower?.projection.hold(true);
      if (!d) this.#diverged.set(path, { kept: false, canShare: false });
      this.#o.onChange?.();
      return;
    }
    sync.notify(path);
  }

  /** ED-17 « Restaurer la version partagée »: her edit is acknowledged and the document projected again. */
  async restore(path: string): Promise<void> {
    const b = [...this.#bound.values()].find((x) => x.path === path);
    if (!b) return;
    await this.#o.disk.acknowledge(path);
    this.#diverged.delete(path);
    b.follower?.projection.hold(false);
    await b.follower?.projection.flush(true);
    this.#o.onChange?.();
  }

  /** ED-17 « Garder la mienne (non partagée) »: the path stops following its document here. */
  keep(path: string): void {
    const d = this.#diverged.get(path);
    if (!d) return;
    d.kept = true;
    d.canShare = !this.#o.locked();
    this.#o.onChange?.();
  }

  /**
   * The rights changed (a reader promoted, a writer demoted). A file kept unshared stays unshared:
   * promotion publishes nothing, it only offers « Partager ma version » (ED-17).
   */
  rightsChanged(): void {
    this.#holdHeadings();
    // FD-3: a device that may write now runs a pass (it ran none while locked).
    if (!this.#o.locked()) void this.#discoverSoon();
    for (const d of this.#diverged.values()) if (d.kept) d.canShare = !this.#o.locked();
    // BN-11: a reader promoted publishes the edit she held, a writer demoted holds it.
    for (const path of this.#readerHeld) void this.#enqueue(() => this.#readBlobState(path));
    // FD-4 « Attente »: what she typed in a file not shared yet leaves now, without another key.
    for (const o of this.#firstEdits(() => true)) if (typedIn(o)) this.#publishSoon(o);
    this.#o.onChange?.();
  }

  /** ED-17 « Partager ma version », once she can write: her disk text is merged as an outside edit. */
  async share(path: string): Promise<void> {
    const b = [...this.#bound.values()].find((x) => x.path === path);
    if (!b || this.#o.locked()) return;
    this.#diverged.delete(path);
    b.follower?.projection.hold(false);
    await b.follower?.sync.integrateAsked();
    this.#o.onChange?.();
  }

  /**
   * ED-14 « Garder le mien »: the banner goes, nothing moves. For her held file at a blob path (BN-5), her
   * bytes replace the node's `content` ({@link #keepMineBlob}).
   */
  keepMine(path: string): Promise<void> {
    if (this.#held.has(path))
      return this.#enqueue(() =>
        this.#keepMineBlob(path).catch((err: unknown) => {
          // GF-3: the question stays, and says that her answer had no effect.
          this.#asides.set(path, { outcome: "failed", name: "" });
          this.#o.onChange?.();
          throw err;
        }),
      );
    this.#homonyms.delete(path);
    this.#asides.delete(path); // the reason of the answer it replaces: asked again, it is not said
    this.#o.onChange?.();
    return Promise.resolve();
  }

  /**
   * « Garder le mien » on her held file at the blob path `path` (BN-3's replacement, BN-5): Go stores it and claims
   * it as the replacement of the node's `content` (a claim Go takes only for a held path, kept with the claim so a
   * restart resumes it); then the write-ahead mark, one change of G writing `content` alone on the same node, the
   * Referenced that follows it, and the settlement. A refusal changes nothing: the banner stays.
   */
  async #keepMineBlob(path: string): Promise<void> {
    const index = this.#index;
    const node = this.#blobAt(path)?.node;
    if (!index || !node || this.#stopped) return;
    const r = await this.#o.disk.putBlob(path, node.id);
    if (!r.ok) {
      // GF-3: what Go refuses for good is said as for any file it does not share (FD-8); else the file changed.
      if (!isReported(r.reason)) this.#asides.set(path, { outcome: "changed", name: "" });
      await this.#readBlobState(path);
      if (isReported(r.reason)) this.#refusedEdits.set(path, r.reason);
      this.#o.onChange?.();
      return;
    }
    const content = blobContentString({ hash: toHex(r.hash), size: r.size });
    const identity = blobClaimIdentity(node.id, content);
    await this.#o.disk.markNodeWritten(path, identity);
    await this.#replaceContent(path, node.id, content, identity);
    this.#dropHeld(path);
    this.#o.onChange?.();
  }

  /**
   * BN-3's replacement, from the mark on: `content` alone in G (with `onlyIfHash`, only while it still has that hash:
   * BN-11), then Referenced (by the reconciliation), then the settlement (retired when nothing was written). A race
   * lost to a version that came meanwhile (BN-11, `LostRace`) judges the path again: her file stays held under the
   * question, nothing written.
   */
  async #replaceContent(
    path: string,
    nodeId: string,
    content: string,
    identity: string,
    onlyIfHash?: string,
  ): Promise<boolean> {
    const index = this.#index;
    if (!index) return false;
    const wrote = this.#writeContent(index, nodeId, content, onlyIfHash);
    await this.#reconcile();
    await this.#settle(path, identity, wrote ? "attested" : "retired");
    if (!wrote && onlyIfHash !== undefined) await this.#readBlobState(path);
    return wrote;
  }

  /**
   * `content` of node `nodeId` written by this device, under its claim (only while it has `onlyIfHash`, or while its
   * whole winning value is `onlyIfContent`, if given).
   */
  #writeContent(
    index: DocHandle<IndexDoc>,
    nodeId: string,
    content: string,
    onlyIfHash?: string,
    onlyIfContent?: string,
  ): boolean {
    const doc = index.doc();
    if (doc) this.#actors.add(A.getActorId(doc));
    return writeContent(
      index,
      nodeId,
      content,
      { peer: this.#o.me, name: this.#o.name?.() ?? "" },
      onlyIfHash,
      onlyIfContent,
    );
  }

  /**
   * « Prendre la leur » on her held file at the blob path `path` (BN-5, G6): Go moves it aside, unshared, if its
   * bytes are still the ones it showed (their SHA-256), then the path is the node's and Go writes its copy. A file
   * that changed meanwhile keeps the banner, which says so and now shows its new bytes.
   */
  async #takeTheirsBlob(path: string): Promise<void> {
    const held = this.#held.get(path);
    if (!held) return;
    const done = await this.#o.disk
      .setAside(path, ASIDE_TAG, held)
      .catch(() => ({ outcome: "failed" as const, name: "" }));
    if (done.outcome === "moved") {
      this.#dropHeld(path);
      this.#markMoved(done.name, path);
    } else {
      // Go did not move it: the banner stays and says why; a file that changed shows its new bytes.
      this.#asides.set(path, { outcome: done.outcome, name: done.name });
      if (done.outcome === "changed") await this.#readBlobState(path);
    }
    this.#o.onChange?.();
  }

  /** Her held file no longer holds `path` (BN-5): its banner ends, and Go's answer to a set-aside with it. */
  #dropHeld(path: string): void {
    this.#held.delete(path);
    this.#readerHeld.delete(path);
    this.#judged.delete(path);
    this.#asides.delete(path);
  }

  /** The aside answer shown on the banner of `path`, if « Prendre la leur » left her file there. */
  #asideOf(path: string): { aside?: AsideAnswer } {
    const aside = this.#asides.get(path);
    return aside ? { aside } : {};
  }

  /** K7: Go moved her file off `path` to `kept`; the « moved » banner says where it is now. */
  #markMoved(kept: string, path: string): void {
    this.#moved.set(kept, { path, seqs: [] });
  }

  /**
   * ED-14 « Prendre la leur »: the winning node takes the plain path. Her published document moves
   * to the path materialize gives it; a file of hers never adopted moves aside, unshared. Each move
   * is Go's, under the hash check, and only what Go reports it did changes anything here (round 3,
   * B4): a file Go did not move stays, and so does the banner.
   */
  takeTheirs(path: string): Promise<void> {
    if (this.#held.has(path)) return this.#enqueue(() => this.#takeTheirsBlob(path));
    return this.#enqueue(async () => {
      const told = this.#homonyms.get(path);
      if (told === undefined) return; // no question any more
      const why = await this.#leave(path, told).catch((err: unknown) => {
        console.warn("files: her file not moved:", err instanceof Error ? err.name : "failed");
        return { outcome: "failed" as const, name: "" };
      });
      if (why) return this.#stays(path, why);
      this.#asides.delete(path);
      this.#homonyms.delete(path);
      await this.#reconcile();
      if (this.current === path) this.#o.onReopen?.(path);
    });
  }

  /**
   * ED-14: her file leaves `path` for the document that won the name. Gives why it did not: the one way out without a
   * move, which the banner says (GF-3); a failure is told too.
   */
  #leave(path: string, told: { theirs: string; text?: string }): Promise<AsideAnswer | undefined> {
    const mine = [...this.#bound.values()].find((b) => b.path === path);
    return mine ? this.#leaveShared(mine, told.theirs) : this.#leaveUnshared(path, told.text);
  }

  /**
   * Her published document moves to its own suffixed name first, then the winner takes the path: only while both
   * files are what Inkwell wrote (model `SwapOK`).
   */
  async #leaveShared(mine: Bound, theirs: string): Promise<AsideAnswer | undefined> {
    const path = mine.path;
    const winner = [...this.#bound.values()].find((b) => b.path === theirs);
    const not = (await this.#projectNow(mine, path)) ?? (await this.#projectNow(winner, theirs));
    if (not) return not;
    const hers = this.#materialize(this.#index?.doc()).find((p) => p.url === mine.url);
    if (!hers || hers.refused || hers.path === theirs) return { outcome: "failed", name: "" };
    mine.path = hers.path;
    let moved = false;
    try {
      await this.#sendTree();
      // Go's move is the fact: her file left the path and is at its new one.
      const on = await this.#o.disk.listPaths();
      moved = !on.includes(path) && on.includes(hers.path);
    } finally {
      if (!moved) mine.path = path;
    }
    if (moved) return undefined;
    await this.#sendTree(); // Go kept it where it was: changed meanwhile
    return { outcome: "changed", name: "" };
  }

  /**
   * Her file was never adopted: Go moves it aside, unshared, under a local name, if it is still what she had when the
   * question was asked (`asked`).
   */
  async #leaveUnshared(path: string, asked: string | undefined): Promise<AsideAnswer | undefined> {
    if (asked === undefined) return { outcome: "failed", name: "" }; // not text: it never moves this way
    const found = await this.#o.disk.readText(path);
    if (found === undefined) return { outcome: "changed", name: "" };
    const at = (p: string) => p === path;
    // FD-4: what she typed is in her file before Go moves it. A stop right after the move finds it whole under its new
    // name, and no document left whose path is the other file's by then.
    for (const o of this.#firstEdits(at)) await this.#giveUp(o);
    if (await this.#returnOwed(path)) return { outcome: "changed", name: "" };
    // A view read on other bytes than the file holds would name them for a key typed during the move, and they may be
    // the ones the other file was founded on: it opens again first.
    const now = await this.#o.disk.readText(path);
    const stale = this.#waiting().some((p) => p.path === path && p.read !== now);
    if (stale) this.#closeWaiting(at);
    if (stale || found !== asked) return { outcome: "changed", name: "" };
    const { outcome, name } = await this.#o.disk.setAside(path, ASIDE_TAG, await sha256(now ?? ""));
    // Go did not move it: the banner says why, and what she typed meanwhile is published as any first edit.
    if (outcome !== "moved") return { outcome, name };
    // Each view of it closes with the move, shown or not: no keystroke into one can start a publication.
    this.#closeWaiting(at, name);
    this.#markMoved(name, path);
    return undefined;
  }

  /** FD-4: text of the outbox owed to her file at `path` goes to it now; says whether some still does not reach it. */
  async #returnOwed(path: string): Promise<boolean> {
    const owed = async () => {
      const left: { key: string[]; kept: Kept }[] = [];
      for (const { key, data } of (await this.#o.storage?.loadRange([KEPT])) ?? []) {
        const kept = this.#safety.has(key[2] ?? "") ? undefined : keptOf(data);
        const aim = kept && (await this.#aimOf(kept));
        if (kept && aim && !aim.shared && aim.path === path) left.push({ key, kept });
      }
      return left;
    };
    await this.#replayAll(await owed());
    return (await owed()).length > 0;
  }

  /**
   * ED-14: writes the last keys of `b` to its file at `path` now, whatever the save setting: they are never a reason to
   * ignore her answer. A file deleted outside waits for her decision: it does not come back this way. Gives why the file
   * is not its document's text all the same: changed outside, or not written.
   */
  async #projectNow(b: Bound | undefined, path: string): Promise<AsideAnswer | undefined> {
    const known = b?.follower?.projection.holds();
    await b?.follower?.projection.flush();
    const written = textOf(b?.handle.doc()); // a key that comes while the file is read leaves with the next write
    const here = await this.#o.disk.readText(path);
    if (here !== undefined && here === written) return undefined;
    return { outcome: here === known ? "failed" : "changed", name: "", file: path };
  }

  /** ED-14: her file keeps `path`; its banner says why, and is judged again on what the file holds now. */
  async #stays(path: string, why: AsideAnswer): Promise<void> {
    this.#asides.set(path, why);
    this.#o.onChange?.();
    await this.#reconcile();
  }

  /** The save settings changed: every file follows them. */
  reschedule(): void {
    for (const b of this.#bound.values()) b.follower?.projection.reschedule();
  }

  /** Whether node `id` of G was created by one of this device's actors (never by a field of it). */
  #isMine(id: string): boolean {
    return createdByMine(this.#index?.doc(), id, this.#actors);
  }

  /**
   * Who added the file document `url` (decision 7): its genesis, by its change hash (only that change
   * is the genesis, never another change of the same actor: round 3, B3), and the claim in G of the
   * actor that created its node (undefined without one: the history says « quelqu'un »).
   */
  genesisAuthor(
    url: string | undefined,
  ): { hash: string; claim: DeviceClaim | undefined } | undefined {
    const doc = this.#index?.doc();
    const node = url ? this.#materialize(doc).find((p) => p.url === url)?.node : undefined;
    const creator = node && creatorOf(doc, node.id);
    const hash = url && this.#genesisHash(url);
    if (!doc || !creator || !hash) return undefined;
    return { hash, claim: claimsOf(stepsOf(doc))[creator] };
  }

  /** The hash of the genesis change of the file document `url`, once loaded here (cached). */
  #genesisHashes = new Map<string, string>();
  #genesisHash(url: string): string | undefined {
    const known = this.#genesisHashes.get(url);
    if (known) return known;
    const id = idOf(url);
    const handle = Object.hasOwn(this.#o.repo.handles, id)
      ? this.#o.repo.handles[id as DocumentId]
      : undefined;
    const doc = handle?.isReady() ? handle.doc() : undefined;
    if (!doc) return undefined;
    const genesis = A.getChangesMetaSince(doc, []).find(
      (c) => c.deps.length === 0 && isFileGenesis(this.#o.projectId, id, c),
    );
    if (genesis) this.#genesisHashes.set(url, genesis.hash);
    return genesis?.hash;
  }

  /** ED-5: aF, the actor no change but a file's genesis may carry. */
  get genesisActor(): string {
    return toHex(fileActor(this.#o.projectId));
  }

  /** ED-5: whether `documentId` is a file document, for the network adapter's anchor. */
  isFileDocument(documentId: string): boolean {
    // Admission is sticky (ED-4): a document stays a file document once admitted as one, whatever
    // its node names now (round 3, B3).
    return this.#o.admitted.has(documentId) && !this.#o.admitted.isBase(documentId);
  }

  /** ED-5: whether `change` is the genesis of the file document `documentId`. */
  isGenesis(documentId: string, change: ChangeHead): boolean {
    return isFileGenesis(this.#o.projectId, documentId, change);
  }
}
