import type { Chunk, StorageAdapterInterface, StorageKey } from "@automerge/automerge-repo";
import type { SocketLike } from "../net/WailsNetworkAdapter";
import {
  decodeFileInfo,
  decodeFileList,
  decodeInvalidLine,
  decodeLiftPlan,
  type FileInfo,
  type LiftPlan,
  type ProjectFile,
} from "./files";
import {
  type AsideOutcome,
  type BlobState,
  type Displaced,
  decodeAside,
  decodeBlobState,
  decodeBlobsHeld,
  decodeDisplaced,
  decodeKeys,
  decodePendingClaims,
  decodeRange,
  decodeRefused,
  decodeResponse,
  decodeStoredSize,
  encodeAckDisplaced,
  encodeAdoptInPlace,
  encodeBlobsHeld,
  encodeClaimBlob,
  encodeClaimedDoc,
  encodeClaimText,
  encodeLiftPreview,
  encodePutBlob,
  encodeRequest,
  encodeReviveBlob,
  encodeSetAside,
  encodeSetOptOut,
  encodeSettle,
  encodeWriteAt,
  encodeWriteBack,
  Op,
  type PendingClaim,
  ProtocolError,
  REASON_LEAVING,
  type Refused,
  type Response,
  type Settle,
  Status,
} from "./protocol";
import {
  decodeBlobInfo,
  decodeTooLarge,
  decodeTreeResult,
  encodeReferenced,
  encodeTree,
  type Refusal,
  type TreeEntry,
} from "./tree";

/** A storage request that Go refused or could not carry out. */
export class StoreError extends Error {
  override name = "StoreError";
}

export class SaveError extends StoreError {
  constructor(
    readonly document: string | undefined,
    readonly failure: unknown,
  ) {
    super(failure instanceof Error ? failure.message : "unconfirmed save");
  }
}

/** A project file that is not text Inkwell can edit: it is binary, or has invalid UTF-8 bytes. */
export class NotTextError extends StoreError {
  override name = "NotTextError";
  constructor(
    readonly reason: "binary" | "invalid-utf8",
    /** For "invalid-utf8", the 1-based line of the first invalid byte. */
    readonly line?: number,
  ) {
    super(reason === "binary" ? "file is not text" : `invalid UTF-8 at line ${line}`);
  }
}

/** A request lost because the store stream ended before Go answered it. */
export class StreamClosedError extends StoreError {
  override name = "StreamClosedError";
  constructor() {
    super("store stream closed");
  }
}

/**
 * A request refused because a newer page took the store (ADR 0020, RT1 rule C-2): this page never
 * reconnects.
 */
export class StoreSupersededError extends StoreError {
  override name = "StoreSupersededError";
  constructor() {
    super("store superseded");
  }
}

/** A write refused because the project file was edited outside Inkwell and not yet acknowledged. */
export class ExternalEditError extends StoreError {
  override name = "ExternalEditError";
  constructor() {
    super("file edited outside Inkwell");
  }
}

/**
 * The code of Go's answer to a projection write the folder cannot make safely (spec §14.8: no exchange, no
 * rename without replacement, no link): nothing was written, the file did not change. It reads as
 * `error.unsafe-folder` in the catalogue, and the write is not tried again until the document changes.
 */
export const UNSAFE_FOLDER = "unsafe-folder";

/** Whether `err` is Go's {@link UNSAFE_FOLDER} answer. */
export const isUnsafeFolder = (err: unknown): boolean =>
  err instanceof StoreError && err.message === UNSAFE_FOLDER;

/** Why Go refused a request: the reasons of {@link Refused}, as a union. */
export type RefusedReason = Refused;

/**
 * A request Go refused for a reason the webview acts on (FM1a FD-4, FD-6): a path Go owns or
 * retired, an opt-out rule, a claim in flight, a file already shared.
 */
export class RefusedError extends StoreError {
  override name = "RefusedError";
  constructor(readonly reason: RefusedReason) {
    super(`refused: ${reason}`);
  }
}

/** Why Go did not take a blob file (FM1b BN-3, BN-6, FD-4, FD-8): no node is written for it. */
export type BlobRefusal =
  /** Go owns the path, or this device opted it out, or Go retired it (these bytes), or another claim of it is pending. */
  | "owned"
  | "optedOut"
  | "retired"
  | "inFlight"
  /** The project's storage quota (BN-6). */
  | "quota"
  /** Over the file limit of a blob (BN-4): the limit is `limit`. */
  | "tooBig"
  /** The file is gone. */
  | "absent"
  /** The file changed while Go read it. */
  | "changed";

/** What PutBlob answers: the stored file's hash and size, or why it was not taken. */
export type PutBlobResult =
  | { ok: true; hash: Uint8Array; size: number }
  | { ok: false; reason: BlobRefusal; limit?: number };

export type ClaimBlobResult = { ok: true } | { ok: false; reason: BlobRefusal };

const BLOB_REFUSALS: ReadonlySet<Refused> = new Set([
  "owned",
  "optedOut",
  "retired",
  "inFlight",
  "quota",
]);

interface Pending {
  resolve: (r: Response) => void;
  reject: (e: Error) => void;
  /** Whether the request writes: one lost with its stream is reported as not saved. */
  write: boolean;
}

/** The requests that write the storage or a project file. */
const WRITES: ReadonlySet<Op> = new Set([
  Op.Save,
  Op.Remove,
  Op.RemoveRange,
  Op.WriteProjection,
  Op.WriteProjectionAt,
  Op.SetSyncPoint,
  Op.PutBlob,
  Op.ClaimText,
  Op.SetAside,
  Op.Tree,
  Op.Referenced,
  Op.SetOptOut,
  Op.MarkNodeWritten,
  Op.SettleClaim,
  Op.WriteBack,
  Op.AdoptInPlace,
]);

const textDecoder = new TextDecoder();
const textEncoder = new TextEncoder();

/** The key of a project file: one component per folder (internal/bridge validPathKey). */
const pathKey = (name: string): string[] => name.split("/");

/**
 * The automerge-repo storage adapter backed by Go (ADR 0020): chunks live in the project folder,
 * written atomically and checksummed, reached through the Wails stream `store`. Go answers
 * requests one at a time, in order, so a load issued after a save sees it.
 *
 * The same stream carries the project's `.typ` files: {@link writeProjection},
 * {@link readProjection}, and the notices of files edited outside Inkwell ({@link onExternal}).
 */
export class GoStorageAdapter implements StorageAdapterInterface {
  #open: () => SocketLike;
  #conn: Promise<SocketLike> | undefined;
  #pending = new Map<number, Pending>();
  /** The writes in flight, each with its order and, for a document save, its document (WC1h, H2). */
  #writes = new Map<Promise<Response>, { seq: number; doc: string | undefined }>();
  #writeSeq = 0;
  /**
   * By document, the order of its latest save that succeeded: one entry per document saved in this session, so bounded
   * by the project's documents; a removed document's entry goes with it ({@link removeRange}: [D], or [D, "snapshot"]
   * from automerge-repo's removeDoc).
   */
  #docSaved = new Map<string, number>();
  #external = new Set<(rel: string) => void>();
  #leaving = new Set<() => void>();
  #superseded = new Set<() => void>();
  #listed = new Set<() => void>();
  #stored = new Set<() => void>();
  #progress = new Set<() => void>();
  /** Set once a stream closed: the next one that opens may follow a lost {@link Status.Stored} or `Progress` push. */
  #closedBefore = false;
  #displaced = new Set<(path: string, kept: string, seq: number) => void>();
  /** Set once Go said a newer page took the store: every request fails from then on (rule C-2). */
  #gone = false;
  #nextId = 0;

  constructor(open: () => SocketLike) {
    this.#open = open;
    // Connect now, not at the first request: Go pushes the pending external-edit notices on attach.
    this.#connect().catch(() => {});
  }

  async load(key: StorageKey): Promise<Uint8Array | undefined> {
    const r = await this.#call(Op.Load, key);
    if (r.status === Status.OK) return r.payload;
    if (r.status === Status.NotFound) return undefined;
    if (r.status === Status.Corrupt) {
      // Go quarantined the damaged value and had no backup: the repo carries on without it, and
      // its peers send the missing changes again.
      console.warn("store: a damaged value was quarantined:", key.join("/"));
      return undefined;
    }
    throw failure(r);
  }

  async save(key: StorageKey, data: Uint8Array): Promise<void> {
    try {
      expectOk(await this.#call(Op.Save, key, data));
    } catch (error) {
      throw new SaveError(key[0], error);
    }
  }

  /**
   * Store replies still owed to writes started before an explicit Repo.flush: every write in flight, an aborted close
   * hold's included. A rejection fails the wait unless it is a superseded document save (WC1h, H2): a save of D at
   * [D, "incremental" | "snapshot", h], automerge-repo's StorageSubsystem's only document keys, and a save of D
   * started after it has succeeded. That later save wrote all the failed one held: the subsystem moves D's saved heads
   * only after a save succeeds. While such a later save is still in flight, nothing is decided: the wait follows it.
   * An excused failure is logged by its error name only.
   */
  async pendingWrites(): Promise<void> {
    await Promise.all(
      [...this.#writes].map(async ([write, { seq, doc }]) => {
        try {
          expectOk(await write);
        } catch (error) {
          if (doc === undefined || !(await this.#supersededSave(doc, seq))) throw error;
          console.warn(
            "store: a superseded document save failed:",
            error instanceof Error ? error.name : "unnamed error",
          );
        }
      }),
    );
  }

  /** Whether a save of doc started after the write numbered seq has succeeded, once the later ones settled. */
  async #supersededSave(doc: string, seq: number): Promise<boolean> {
    for (;;) {
      if ((this.#docSaved.get(doc) ?? 0) > seq) return true;
      const later = [...this.#writes]
        .filter(([, w]) => w.doc === doc && w.seq > seq)
        .map(([p]) => p);
      if (later.length === 0) return false;
      await Promise.allSettled(later);
    }
  }

  async remove(key: StorageKey): Promise<void> {
    expectOk(await this.#call(Op.Remove, key));
  }

  async loadRange(keyPrefix: StorageKey): Promise<Chunk[]> {
    const r = await this.#call(Op.LoadRange, keyPrefix);
    expectOk(r);
    return decodeRange(r.payload);
  }

  /** The keys stored under `keyPrefix` (all for []), never a value (OP1's one-time purge). */
  async loadKeys(keyPrefix: StorageKey): Promise<StorageKey[]> {
    const r = await this.#call(Op.LoadKeys, keyPrefix);
    expectOk(r);
    return decodeKeys(r.payload);
  }

  async removeRange(keyPrefix: StorageKey): Promise<void> {
    if (keyPrefix.length === 1 || keyPrefix[1] === "snapshot")
      this.#docSaved.delete(keyPrefix[0] ?? "");
    expectOk(await this.#call(Op.RemoveRange, keyPrefix));
  }

  /**
   * Writes a project file (a projection of the document). Rejects if it was edited outside. With
   * `point`, Go records it with the hash of what it wrote, in one record: the point where the
   * file and the document agree (see ./syncPoint.ts).
   */
  async writeProjection(name: string, text: string, point?: string): Promise<void> {
    if (point === undefined) {
      expectOk(await this.#call(Op.WriteProjection, pathKey(name), textEncoder.encode(text)));
      return;
    }
    const data = encodeWriteAt(textEncoder.encode(point), textEncoder.encode(text));
    expectOk(await this.#call(Op.WriteProjectionAt, pathKey(name), data));
  }

  /**
   * Records `point` for a file Inkwell has not written (it opened it in the Ctrl+S mode with the
   * document equal to it). Rejects with {@link ExternalEditError} if the file changed since.
   */
  async setSyncPoint(name: string, point: string): Promise<void> {
    expectOk(await this.#call(Op.SetSyncPoint, pathKey(name), textEncoder.encode(point)));
  }

  /** The point recorded with the file's hash by the last write or acknowledgement; undefined if none. */
  async readSyncPoint(name: string): Promise<string | undefined> {
    const r = await this.#call(Op.ReadSyncPoint, pathKey(name));
    if (r.status === Status.NotFound) return undefined;
    expectOk(r);
    return textDecoder.decode(r.payload);
  }

  /**
   * Reads a project file as it is on disk, as UTF-8 text with LF line ends whatever its own
   * encoding; undefined if it does not exist. Rejects with {@link NotTextError} for a file that
   * is not text.
   */
  async readProjection(name: string): Promise<string | undefined> {
    const r = await this.#call(Op.ReadProjection, pathKey(name));
    if (r.status === Status.NotFound) return undefined;
    expectOk(r);
    return textDecoder.decode(r.payload);
  }

  /**
   * Takes the text file `name` into the project before its document's first change is published
   * (ED1 rule ED-3, FM1a FD-4): Go checks the file still decodes to the text whose SHA-256 is `sum`,
   * records `point` as its sync point and the claim as pending for the document `doc` until
   * {@link settleClaim}. With `free` (a discovery) Go also refuses a path it owns. Rejects with
   * {@link ExternalEditError} if the file changed since it was read, and with {@link RefusedError}
   * if Go refuses the path (it owns or retired it, the person opted it out, another claim of it is
   * pending).
   */
  async claimText(
    name: string,
    point: string,
    sum: Uint8Array,
    doc: string,
    free: boolean,
  ): Promise<void> {
    const data = encodeClaimText(textEncoder.encode(point), sum, doc, free);
    expectOk(await this.#call(Op.ClaimText, pathKey(name), data));
  }

  /**
   * « Resynchroniser » on her file `name`, which is the genesis of `doc`, already projected at the
   * suffixed path `aside` (FD-6, ED-15): in one operation Go claims `name` for `doc` (pending until
   * {@link settleClaim}), unbinds `aside` and deletes the copy there, if it still is the text whose
   * SHA-256 is `asideSum`. Rejects as {@link claimText} does, and with {@link ExternalEditError} if
   * her file or the copy changed since it was read.
   */
  async adoptInPlace(
    name: string,
    point: string,
    sum: Uint8Array,
    doc: string,
    aside: string,
    asideSum: Uint8Array,
  ): Promise<void> {
    const data = encodeAdoptInPlace(textEncoder.encode(point), sum, asideSum, doc, aside);
    expectOk(await this.#call(Op.AdoptInPlace, pathKey(name), data));
  }

  /** Marks the pending claim of `name` on `doc` « node written », before the node goes to G (write-ahead). */
  async markNodeWritten(name: string, doc: string): Promise<void> {
    expectOk(await this.#call(Op.MarkNodeWritten, pathKey(name), encodeClaimedDoc(doc)));
  }

  /** Ends the pending claim of `name` on `doc`: the document attested, or no node (released, retired). */
  async settleClaim(name: string, doc: string, outcome: Settle): Promise<void> {
    expectOk(await this.#call(Op.SettleClaim, pathKey(name), encodeSettle(outcome, doc)));
  }

  /**
   * PutBlob (BN-3, FD-4): stores the project file `name` in the blob store, claims it (the free claim
   * of a discovery, or the resumed claim of the same node) and makes it servable at once. With `replace`,
   * the id of a blob node, it is « Garder le mien » (BN-5): her held file replaces that node's `content`, a
   * claim Go takes only for a held path; with `ifBase` too (hex), the publication of her file replaced outside
   * Inkwell, only over that base (BN-11). Resolves with its hash and size, or with why Go did not take it: a
   * refusal publishes nothing. Anything else rejects.
   */
  async putBlob(name: string, replace?: string, ifBase?: string): Promise<PutBlobResult> {
    return this.#blobResult(
      await this.#call(Op.PutBlob, pathKey(name), encodePutBlob(replace, ifBase)),
    );
  }

  #blobResult(r: Response): PutBlobResult {
    if (r.status === Status.OK) return { ok: true, ...decodeBlobInfo(r.payload) };
    if (r.status === Status.TooLarge)
      return { ok: false, reason: "tooBig", limit: decodeTooLarge(r.payload) };
    if (r.status === Status.NotFound) return { ok: false, reason: "absent" };
    if (r.status === Status.EditedOutside) return { ok: false, reason: "changed" };
    if (r.status === Status.Refused) {
      const reason = decodeRefused(r.payload);
      if (BLOB_REFUSALS.has(reason)) return { ok: false, reason: reason as BlobRefusal };
    }
    throw failure(r);
  }

  /** StoreBlob (FO-6). */
  async storeBlob(name: string): Promise<PutBlobResult> {
    return this.#blobResult(await this.#call(Op.StoreBlob, pathKey(name)));
  }

  /** ClaimBlob (FO-6). */
  async claimBlob(
    name: string,
    node: string,
    hash: string,
    size: number,
  ): Promise<ClaimBlobResult> {
    const r = await this.#call(Op.ClaimBlob, pathKey(name), encodeClaimBlob(node, hash, size));
    return r.status === Status.OK ? { ok: true } : (this.#blobResult(r) as ClaimBlobResult);
  }

  /**
   * What the file at the blob path `name` is, and the SHA-256 of its bytes (BN-5, BN-10): the sum « Prendre la
   * leur » sends back to {@link setAside}; for `edited` (BN-11), the base of the path, the node's `content` hash this
   * device last wrote there.
   */
  async blobState(name: string): Promise<{ state: BlobState; sum: Uint8Array; base?: Uint8Array }> {
    const r = await this.#call(Op.BlobState, pathKey(name));
    expectOk(r);
    return decodeBlobState(r.payload);
  }

  /**
   * ReviveBlob (BN-13), the first step of going back to a version: Go confirms its store holds the blob `hash` (lower-
   * case hex), keeps it referenced for an hour and resolves with its stored size; undefined when the store lacks it.
   */
  async reviveBlob(hash: string): Promise<number | undefined> {
    const r = await this.#call(Op.ReviveBlob, [], encodeReviveBlob(hash));
    if (r.status === Status.NotFound) return undefined;
    expectOk(r);
    return decodeStoredSize(r.payload);
  }

  /** BlobsHeld (BN-12): for each hash (lower-case hex, 1 to 256), in order, whether Go's store holds the blob. */
  async blobsHeld(hashes: readonly string[]): Promise<boolean[]> {
    const r = await this.#call(Op.BlobsHeld, [], encodeBlobsHeld(hashes));
    expectOk(r);
    return decodeBlobsHeld(r.payload, hashes.length);
  }

  /**
   * SetReferenced (BN-3): the hashes G refers to, derived from G by the webview; Go's collector keeps
   * every blob in the list. The list replaces the last one.
   */
  async setReferenced(hashes: Uint8Array[]): Promise<void> {
    expectOk(await this.#call(Op.Referenced, [], encodeReferenced(hashes)));
  }

  /** The claims no settlement ended: what a restart resumes (FD-4). */
  async pendingClaims(): Promise<PendingClaim[]> {
    const r = await this.#call(Op.PendingClaims, []);
    expectOk(r);
    return decodePendingClaims(r.payload);
  }

  /**
   * Writes `text` (UTF-8, LF) back to her file `name`, under ED-7's hash check: `readSum` is the
   * SHA-256 of the text the caller read and merged into (undefined: it read nothing, the file being
   * absent). Rejects with {@link ExternalEditError} if the file is no longer that text.
   */
  async writeBack(name: string, readSum: Uint8Array | undefined, text: string): Promise<void> {
    expectOk(
      await this.#call(
        Op.WriteBack,
        pathKey(name),
        encodeWriteBack(readSum, textEncoder.encode(text)),
      ),
    );
  }

  /** What « Resynchroniser » on the file or folder `name` would do; it changes nothing (FM1a5). */
  async liftPreview(name: string, folder: boolean): Promise<LiftPlan> {
    const r = await this.#call(Op.LiftPreview, pathKey(name), encodeLiftPreview(folder));
    expectOk(r);
    return decodeLiftPlan(r.payload);
  }

  /**
   * Sets or lifts this device's « Ne pas synchroniser » rule for the file or folder `name` (FD-6).
   * Rejects with {@link RefusedError} (`shared`) for a file Go owns.
   */
  async setOptOut(name: string, set: boolean, folder: boolean): Promise<void> {
    expectOk(await this.#call(Op.SetOptOut, pathKey(name), encodeSetOptOut(set, folder)));
  }

  /**
   * Moves the person's text file `name`, which no document holds, aside under the name Go makes
   * from `tag`, if it still decodes to the text whose SHA-256 is `sum` (ED1 rule ED-14, « Prendre la
   * leur »). Go owns neither path. Resolves with what Go did and the aside name: the facts the
   * caller acts on, never the request.
   */
  async setAside(
    name: string,
    tag: string,
    sum: Uint8Array,
  ): Promise<{ outcome: AsideOutcome; name: string }> {
    const r = await this.#call(Op.SetAside, pathKey(name), encodeSetAside(tag, sum));
    expectOk(r);
    return decodeAside(r.payload);
  }

  /**
   * « Annuler » (BN-11): moves her file `name`, published as the node's new version, aside under the name Go makes
   * from `tag`, if it still is the bytes whose SHA-256 is `sum` and the version this device published from it. Rejects
   * when Go refuses (another version came, her file changed): nothing moved.
   */
  async undoAside(
    name: string,
    tag: string,
    sum: Uint8Array,
  ): Promise<{ outcome: AsideOutcome; name: string }> {
    const r = await this.#call(Op.UndoAside, pathKey(name), encodeSetAside(tag, sum));
    expectOk(r);
    return decodeAside(r.payload);
  }

  /**
   * Sends Go the project tree the webview materialized from G (ADR 0023): Go owns and projects the
   * text files it lists, and moves a renamed one under the hash check. Resolves with the entries Go
   * refused, each with its reason.
   */
  async sendTree(entries: TreeEntry[]): Promise<Refusal[]> {
    const r = await this.#call(Op.Tree, [], encodeTree(entries));
    expectOk(r);
    return decodeTreeResult(r.payload);
  }

  /** Lists the project's files (not Inkwell's own): folders first, then natural order. */
  async listFiles(): Promise<ProjectFile[]> {
    const r = await this.#call(Op.ListFiles, []);
    expectOk(r);
    return decodeFileList(r.payload);
  }

  /**
   * How a project file is stored on disk (encoding, BOM, line ending), for the banner and the
   * conversion offer; undefined if it does not exist. Rejects with {@link NotTextError}.
   */
  async fileInfo(name: string): Promise<FileInfo | undefined> {
    const r = await this.#call(Op.FileInfo, pathKey(name));
    if (r.status === Status.NotFound) return undefined;
    expectOk(r);
    return decodeFileInfo(r.payload);
  }

  /**
   * Tells Go the outside edit of `name` was dealt with, so Inkwell may write it again. With
   * `point`, Go records it with the hash of the file as it is now; without, the file has none.
   */
  async acknowledge(name: string, point?: string): Promise<void> {
    expectOk(
      await this.#call(
        Op.Acknowledge,
        pathKey(name),
        point ? textEncoder.encode(point) : undefined,
      ),
    );
  }

  /** Calls `cb` with the name of each project file edited outside Inkwell. Returns an unsubscribe. */
  onExternal(cb: (name: string) => void): () => void {
    this.#external.add(cb);
    return () => this.#external.delete(cb);
  }

  /**
   * Calls `cb` each time Go refuses a request because the session is leaving (a project change was
   * requested, rule N-16), and each time Go ends the stream with a write still unanswered (its
   * drain may close the stream before the refusal is out): what was sent is not saved, as far as
   * the page knows. Returns an unsubscribe.
   */
  onLeaving(cb: () => void): () => void {
    this.#leaving.add(cb);
    return () => this.#leaving.delete(cb);
  }

  /**
   * Calls `cb` once when Go says a newer page took the store (ADR 0020, RT1 rule C-2). Returns an
   * unsubscribe.
   */
  onSuperseded(cb: () => void): () => void {
    this.#superseded.add(cb);
    return () => this.#superseded.delete(cb);
  }

  /**
   * Calls `cb` each time Go says the folder's listing changed (FD-12): a pass over the listing is
   * due. It names no file and carries no content. Returns an unsubscribe.
   */
  onListed(cb: () => void): () => void {
    this.#listed.add(cb);
    return () => this.#listed.delete(cb);
  }

  /**
   * Calls `cb` each time Go says the store gained a blob (FM1b-6b), and once when a stream opens again after a close,
   * since a push may have been lost in between. It names no blob. Returns an unsubscribe.
   */
  onStored(cb: () => void): () => void {
    this.#stored.add(cb);
    return () => this.#stored.delete(cb);
  }

  /**
   * Calls `cb` each time Go says the arrival of the files changed (AR-1), and once when a stream opens again after a
   * close, as {@link onStored}. It carries nothing: the status is asked. Returns an unsubscribe.
   */
  onProgress(cb: () => void): () => void {
    this.#progress.add(cb);
    return () => this.#progress.delete(cb);
  }

  /**
   * Calls `cb` with each file of hers Go moved off a path it wrote, the name it kept her bytes under, and the
   * notice's number (§14.8). Go sends a notice again at each connection until {@link ackDisplaced} names its
   * number: the same notice may come more than once. Returns an unsubscribe.
   */
  onDisplaced(cb: (path: string, kept: string, seq: number) => void): () => void {
    this.#displaced.add(cb);
    return () => this.#displaced.delete(cb);
  }

  /** Tells Go the notice `seq` for `path` was dealt with (its kept file is gone): Go stops sending it. */
  async ackDisplaced(path: string, seq: number): Promise<void> {
    expectOk(await this.#call(Op.AckDisplaced, pathKey(path), encodeAckDisplaced(seq)));
  }

  /** Closes the stream; requests still waiting fail. */
  close(): void {
    const conn = this.#conn;
    this.#conn = undefined;
    conn?.then((socket) => socket.close()).catch(() => {});
    this.#failAll(new StoreError("store closed"));
  }

  #connect(): Promise<SocketLike> {
    if (this.#gone) return Promise.reject(new StoreSupersededError());
    if (this.#conn) return this.#conn;
    const socket = this.#open();
    socket.binaryType = "arraybuffer";
    const conn = new Promise<SocketLike>((resolve, reject) => {
      socket.onopen = () => {
        resolve(socket);
        if (this.#closedBefore) for (const cb of [...this.#stored, ...this.#progress]) cb();
      };
      socket.onclose = () => {
        this.#closedBefore = true;
        if (this.#conn === conn) this.#conn = undefined; // the next request reconnects
        const lostWrite = [...this.#pending.values()].some((p) => p.write);
        const closed = new StreamClosedError();
        this.#failAll(closed);
        if (lostWrite) for (const cb of this.#leaving) cb();
        reject(closed);
      };
    });
    socket.onmessage = (ev) => this.#receive(new Uint8Array(ev.data as ArrayBuffer));
    this.#conn = conn;
    return conn;
  }

  #receive(frame: Uint8Array): void {
    let r: Response;
    try {
      r = decodeResponse(frame);
    } catch (err) {
      console.warn(
        "store: dropped frame:",
        err instanceof ProtocolError ? err.message : "undecodable",
      );
      return;
    }
    if (r.id === 0) {
      if (r.status === Status.External) {
        const name = textDecoder.decode(r.payload);
        for (const cb of this.#external) cb(name);
      } else if (r.status === Status.Listed) {
        for (const cb of this.#listed) cb();
      } else if (r.status === Status.Stored) {
        for (const cb of this.#stored) cb();
      } else if (r.status === Status.Progress) {
        for (const cb of this.#progress) cb();
      } else if (r.status === Status.Displaced) {
        this.#onDisplaced(r.payload);
      } else if (r.status === Status.Superseded && !this.#gone) {
        this.#gone = true;
        this.#failAll(new StoreSupersededError());
        const told = [...this.#superseded];
        this.#superseded.clear(); // said once: the page never reconnects
        for (const cb of told) cb();
      }
      return;
    }
    const pending = this.#pending.get(r.id);
    if (!pending) return;
    this.#pending.delete(r.id);
    if (isLeaving(r)) for (const cb of this.#leaving) cb();
    pending.resolve(r);
  }

  #onDisplaced(payload: Uint8Array): void {
    let d: Displaced;
    try {
      d = decodeDisplaced(payload);
    } catch (err) {
      console.warn(
        "store: dropped a displaced notice:",
        err instanceof ProtocolError ? err.message : "undecodable",
      );
      return;
    }
    for (const cb of this.#displaced) cb(d.path, d.kept, d.seq);
  }

  #failAll(err: Error): void {
    const all = [...this.#pending.values()];
    this.#pending.clear();
    for (const p of all) p.reject(err);
  }

  #call(op: Op, key: string[], data: Uint8Array = new Uint8Array()): Promise<Response> {
    // A read cut by a stream close is sent again, once, on the next stream: it is idempotent, and
    // automerge-repo's find() never settles after one failed read (RT1 rule A-2). A write is never
    // sent again: onLeaving reports it as not saved.
    const write = WRITES.has(op);
    const sent = this.#request(op, key, data);
    const reply = write
      ? sent
      : sent.catch((err: unknown) => {
          if (err instanceof StreamClosedError) return this.#request(op, key, data);
          throw err;
        });
    if (write) {
      const seq = ++this.#writeSeq;
      const doc = documentSaved(op, key);
      this.#writes.set(reply, { seq, doc });
      const remove = () => this.#writes.delete(reply);
      void reply.then((r) => {
        if (doc !== undefined && r.status === Status.OK)
          this.#docSaved.set(doc, Math.max(this.#docSaved.get(doc) ?? 0, seq));
        remove();
      }, remove);
    }
    return reply;
  }

  async #request(op: Op, key: string[], data: Uint8Array): Promise<Response> {
    const socket = await this.#connect();
    this.#nextId = (this.#nextId % 0xffffffff) + 1; // never 0: that id is Go's pushes
    const id = this.#nextId;
    const reply = new Promise<Response>((resolve, reject) => {
      this.#pending.set(id, { resolve, reject, write: WRITES.has(op) });
    });
    try {
      socket.send(encodeRequest({ id, op, key, data }));
    } catch (err) {
      this.#pending.delete(id);
      throw err;
    }
    return reply;
  }
}

/** The document a write saves, for an automerge-repo document save ([D, "incremental" | "snapshot", h]); else none. */
function documentSaved(op: Op, key: string[]): string | undefined {
  return op === Op.Save && key.length === 3 && (key[1] === "incremental" || key[1] === "snapshot")
    ? key[0]
    : undefined;
}

function isLeaving(r: Response): boolean {
  return r.status === Status.Error && textDecoder.decode(r.payload) === REASON_LEAVING;
}

function expectOk(r: Response): void {
  if (r.status !== Status.OK) throw failure(r);
}

function failure(r: Response): StoreError {
  if (r.status === Status.Binary) return new NotTextError("binary");
  if (r.status === Status.InvalidText) {
    return new NotTextError("invalid-utf8", decodeInvalidLine(r.payload));
  }
  if (r.status === Status.EditedOutside) return new ExternalEditError();
  if (r.status === Status.Refused) return new RefusedError(decodeRefused(r.payload));
  if (r.status === Status.Error) return new StoreError(textDecoder.decode(r.payload));
  return new StoreError(`unexpected status ${r.status}`);
}
