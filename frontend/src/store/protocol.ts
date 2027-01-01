/**
 * Wire format of the Wails stream `store` (mirror of internal/bridge/storestream.go; both are
 * checked against internal/bridge/testdata/storestream.json). Integers are big-endian.
 *
 *   request:  id u32 | op u8 | nkey u8 | nkey × (len u8 | component) | data
 *   response: id u32 | status u8 | payload
 *
 * Requests are answered one at a time, in order. Go also pushes a response with id 0 and
 * status External: the payload is a project file edited outside Inkwell.
 *
 * ReadProjection and WriteProjection always carry UTF-8 text with LF line ends; Go converts from
 * and to the file's own encoding, BOM and line ending. ListFiles (no key) and FileInfo (the file
 * path) return the versioned payloads defined below.
 *
 * The operations that name a project file (WriteProjection, ReadProjection, Acknowledge, FileInfo,
 * PutBlob) take its path as the key, one component per folder, up to 32. Go refuses any path that
 * is not portable (ADR 0023); the webview's own validator checks the names before it sends them.
 *
 * WriteProjectionAt is WriteProjection that also records a sync point (opaque bytes) with the
 * hash Go computes of what it writes: its data is point length u16 | point | text (see
 * {@link encodeWriteAt}). ReadSyncPoint returns that point (NotFound if none). SetSyncPoint
 * records its data as the point without writing the file (EditedOutside if the file changed). Acknowledge's data,
 * if any, is the sync point to record with it; without data the file has none.
 *
 * ClaimText takes a text file of the project into it before its document's first change is
 * published (ED1 rule ED-3): its data is point length u16 | point | the SHA-256 of the text the
 * genesis holds | flags u8 | the claimed documentId (see {@link encodeClaimText}); EditedOutside if
 * the file changed since it was read, Refused if Go refuses the path (FM1a FD-4). The claim stays
 * pending until SettleClaim; MarkNodeWritten marks it before the node is written, WriteBack writes a
 * document's text back to her file under the hash check, SetOptOut sets or lifts this device's
 * « Ne pas synchroniser » rule, PendingClaims lists the claims a restart resumes. Go pushes Listed
 * (id 0, no payload) when the folder's listing changed.
 * SetAside moves a person's text file no document holds aside, to the name Go makes from a tag
 * (ED-14, « Prendre la leur »), framed as ClaimText with the tag in place of the point (see
 * {@link encodeSetAside}); Go owns neither path, and its payload says what it did and where (see
 * {@link decodeAside}).
 *
 * Tree and Referenced carry the payloads of ./tree.ts: the project tree the webview materialized
 * from the index, and the hashes the index refers to. PutBlob answers with a blob info payload.
 */

import { fromHex, toHex } from "@inkwell/protocol";

export const Op = {
  Load: 1,
  Save: 2,
  Remove: 3,
  LoadRange: 4,
  RemoveRange: 5,
  WriteProjection: 6,
  ReadProjection: 7,
  Acknowledge: 8,
  ListFiles: 9,
  FileInfo: 10,
  Tree: 11,
  Referenced: 12,
  PutBlob: 13,
  WriteProjectionAt: 14,
  ReadSyncPoint: 15,
  SetSyncPoint: 16,
  ClaimText: 17,
  SetAside: 18,
  LoadKeys: 19,
  SetOptOut: 20,
  MarkNodeWritten: 21,
  SettleClaim: 22,
  WriteBack: 23,
  PendingClaims: 24,
  AdoptInPlace: 25,
  /**
   * The webview saw the kept file of a {@link Status.Displaced} notice gone: Go forgets that notice, named by its
   * number in the data (4 bytes, {@link encodeAckDisplaced}; §14.8).
   */
  AckDisplaced: 26,
  /** What the file at a blob path is, and the SHA-256 of its bytes (FM1b BN-5, BN-10; {@link decodeBlobState}). */
  BlobState: 27,
  /**
   * « Annuler » after a file replaced outside Inkwell was published (BN-11): SetAside's data and answer, acting on the
   * bytes that are by now the node's own and only while they are the version this device published from that file.
   */
  UndoAside: 28,
  /**
   * The first step of going back to an earlier version of a blob node (BN-13): no key, the data is the 32-byte hash
   * ({@link encodeReviveBlob}); Go confirms its store holds the blob, keeps it referenced for an hour and answers its
   * stored size ({@link decodeStoredSize}), or NotFound.
   */
  ReviveBlob: 29,
  /**
   * Which of up to {@link MAX_BLOBS_HELD} blobs the store holds (BN-12, the list of versions): no key, the data is
   * {@link encodeBlobsHeld}'s, the answer the bitmap {@link decodeBlobsHeld} reads.
   */
  BlobsHeld: 30,
  /** The dry run of « Resynchroniser » on the file or folder `key` (FM1a5): {@link encodeLiftPreview}'s data. */
  LiftPreview: 31,
  StoreBlob: 32,
  ClaimBlob: 33,
} as const;
export type Op = (typeof Op)[keyof typeof Op];

/**
 * The payload of the Error answer to a request Go did not take because the session is leaving (a
 * project change was requested, PC1 rule N-16): `ReasonLeaving` of internal/bridge.
 */
export const REASON_LEAVING = "leaving";

/**
 * Binary and InvalidText answer ReadProjection and FileInfo for a file that is not text: the
 * second carries the 1-based line of the first invalid byte as a u32. EditedOutside answers
 * WriteProjection for a file changed outside Inkwell and not yet acknowledged. TooLarge answers
 * PutBlob for a file over the size limit of a blob: its payload is the limit in bytes, as a u64.
 * Superseded is pushed with id 0 and no payload to a page whose stream a newer page replaced: it stays
 * down (ADR 0020, RT1 amendment).
 */
export const Status = {
  OK: 0,
  NotFound: 1,
  Corrupt: 2,
  Error: 3,
  External: 4,
  Binary: 5,
  InvalidText: 6,
  EditedOutside: 7,
  TooLarge: 8,
  Superseded: 9,
  /** Pushed with id 0, no payload: the folder's listing changed, a pass is due (FM1a FD-12). */
  Listed: 10,
  /** Refused for a reason the webview acts on: the payload is one byte, a {@link Refused}. */
  Refused: 11,
  /**
   * Pushed with id 0: Go moved a file of hers off a path it wrote to a kept name (spec §14.8); the
   * payload is the notice's number (u32, never 0), the path, a NUL, the kept name (see {@link decodeDisplaced}).
   * Go sends it again at each (re)connection until {@link Op.AckDisplaced} names its number.
   */
  Displaced: 12,
  /**
   * Pushed with id 0, no payload: the store gained a blob (a fetched version landed), so whoever shows what it holds
   * asks again (FM1b-6b). It names nothing, as {@link Status.Listed}; nothing is kept for a page not connected.
   */
  Stored: 13,
  /** Pushed with id 0 and no payload: the arrival of the files changed (AR-1); ask for it again. */
  Progress: 14,
} as const;
export type Status = (typeof Status)[keyof typeof Status];

export interface Request {
  id: number;
  op: Op;
  key: string[];
  data: Uint8Array;
}

export interface Response {
  id: number;
  status: Status;
  payload: Uint8Array;
}

export interface Entry {
  key: string[];
  data: Uint8Array;
}

export class ProtocolError extends Error {
  override name = "ProtocolError";
}

const MAX_DEPTH = 4;
const MAX_COMPONENT = 128;
/** The operations that name a project file by a path in their key. */
const PATH_OPS: ReadonlySet<number> = new Set([
  Op.WriteProjection,
  Op.ReadProjection,
  Op.Acknowledge,
  Op.FileInfo,
  Op.PutBlob,
  Op.WriteProjectionAt,
  Op.ReadSyncPoint,
  Op.SetSyncPoint,
  Op.ClaimText,
  Op.SetAside,
  Op.SetOptOut,
  Op.LiftPreview,
  Op.StoreBlob,
  Op.ClaimBlob,
  Op.MarkNodeWritten,
  Op.SettleClaim,
  Op.WriteBack,
  Op.AdoptInPlace,
  Op.AckDisplaced,
  Op.BlobState,
]);

/** The operations that take no key: their key is the empty list, framed as such. */
const KEYLESS_OPS: ReadonlySet<number> = new Set([
  Op.Tree,
  Op.Referenced,
  Op.PendingClaims,
  Op.ReviveBlob,
  Op.BlobsHeld,
]);
const MAX_PATH_DEPTH = 32;
const MAX_PATH_COMPONENT = 255;
const textEncoder = new TextEncoder();
const textDecoder = new TextDecoder("utf-8", { fatal: true });

/** A key component: 1 to 128 of [A-Za-z0-9._-], never "." or "..". */
export function validComponent(c: string): boolean {
  return (
    c.length > 0 && c.length <= MAX_COMPONENT && /^[A-Za-z0-9._-]+$/.test(c) && !/^\.\.?$/.test(c)
  );
}

/** A path key: 1 to 32 components of 1 to 255 UTF-8 bytes, none with a slash. */
function appendPathKey(out: number[], key: string[]): void {
  if (key.length === 0 || key.length > MAX_PATH_DEPTH) {
    throw new ProtocolError(`path of ${key.length} components`);
  }
  out.push(key.length);
  for (const c of key) {
    const bytes = textEncoder.encode(c);
    if (bytes.length === 0 || bytes.length > MAX_PATH_COMPONENT || c.includes("/")) {
      throw new ProtocolError(`invalid path component of ${bytes.length} bytes`);
    }
    out.push(bytes.length, ...bytes);
  }
}

function appendKey(out: number[], key: string[]): void {
  if (key.length > MAX_DEPTH) throw new ProtocolError(`key of ${key.length} components`);
  out.push(key.length);
  for (const c of key) {
    if (!validComponent(c)) throw new ProtocolError(`invalid key component of ${c.length} chars`);
    out.push(c.length, ...textEncoder.encode(c));
  }
}

function u32(value: number): number[] {
  return [(value >>> 24) & 0xff, (value >>> 16) & 0xff, (value >>> 8) & 0xff, value & 0xff];
}

const readU32 = (b: Uint8Array, at: number): number =>
  new DataView(b.buffer, b.byteOffset, b.byteLength).getUint32(at);

/** `n` as a big-endian u16 (the caller checks it fits). */
export function u16(n: number): Uint8Array {
  return Uint8Array.of(n >>> 8, n & 0xff);
}

/**
 * `head` as a u16 length then its bytes, then each of `rest` as is: the frame shape of the requests
 * that open with a sync point (the caller checks the length fits).
 */
function u16Prefixed(head: Uint8Array, ...rest: Uint8Array[]): Uint8Array {
  const out = new Uint8Array(2 + head.length + rest.reduce((n, b) => n + b.length, 0));
  out.set(u16(head.length));
  out.set(head, 2);
  let at = 2 + head.length;
  for (const b of rest) {
    out.set(b, at);
    at += b.length;
  }
  return out;
}

/** The data of a WriteProjectionAt request: the length of `point` as a u16, `point`, then `text`. */
export function encodeWriteAt(point: Uint8Array, text: Uint8Array): Uint8Array {
  if (point.length > 0xffff) throw new ProtocolError(`sync point of ${point.length} bytes`);
  return u16Prefixed(point, text);
}

/** The longest documentId of a claim, in bytes (internal/project MaxClaimedDoc). */
const MAX_CLAIMED_DOC = 128;

function checkDoc(doc: Uint8Array): void {
  if (doc.length === 0 || doc.length > MAX_CLAIMED_DOC)
    throw new ProtocolError(`claimed document of ${doc.length} bytes`);
}

/**
 * The data of a ClaimText request: the length of `point` as a u16, `point`, the 32-byte `sum`, a flags
 * byte (bit 0: `free`, a discovery's claim that Go also refuses for a path it owns, FD-4), and the
 * documentId of the claimed genesis (u8 length, 1 to 128 bytes), which Go keeps until the claim settles.
 */
export function encodeClaimText(
  point: Uint8Array,
  sum: Uint8Array,
  doc: string,
  free: boolean,
): Uint8Array {
  const id = textEncoder.encode(doc);
  if (point.length === 0 || point.length > 0xffff || sum.length !== 32)
    throw new ProtocolError(
      `claim with a point of ${point.length} bytes and a sum of ${sum.length}`,
    );
  checkDoc(id);
  return u16Prefixed(point, sum, Uint8Array.of(free ? 1 : 0, id.length), id);
}

/**
 * The data of an AdoptInPlace request: the length of `point` as a u16, `point`, the 32-byte `sum` of
 * her file's text, the 32-byte `asideSum` of the suffixed copy's text as the webview read and merged
 * it, the documentId (u8 length, 1 to 128 bytes), then the suffixed path to the end of the frame.
 */
export function encodeAdoptInPlace(
  point: Uint8Array,
  sum: Uint8Array,
  asideSum: Uint8Array,
  doc: string,
  aside: string,
): Uint8Array {
  const id = textEncoder.encode(doc);
  const at = textEncoder.encode(aside);
  if (
    point.length === 0 ||
    point.length > 0xffff ||
    sum.length !== 32 ||
    asideSum.length !== 32 ||
    at.length === 0
  )
    throw new ProtocolError(
      `adoption with a point of ${point.length} bytes, sums of ${sum.length} and ${asideSum.length}, a path of ${at.length}`,
    );
  checkDoc(id);
  return u16Prefixed(point, sum, asideSum, Uint8Array.of(id.length), id, at);
}

/** The data of a SetAside request: the point's frame of ClaimText without its flags nor document. */
function encodeTagged(tag: Uint8Array, sum: Uint8Array): Uint8Array {
  if (tag.length === 0 || tag.length > 0xffff || sum.length !== 32)
    throw new ProtocolError(`aside with a tag of ${tag.length} bytes and a sum of ${sum.length}`);
  return u16Prefixed(tag, sum);
}

/** Why Go refused a request with {@link Status.Refused} (internal/bridge `RefusedReason`). */
export const Refused = {
  /** A free claim of a path Go owns. */
  owned: 1,
  /** A claim of a path this device opted out. */
  optedOut: 2,
  /** A claim of a path Go retired, its bytes unchanged. */
  retired: 3,
  /** A claim of a path whose claim of another document is pending. */
  inFlight: 4,
  /** An opt-out of a file already shared. */
  shared: 5,
  /** A mark or a settlement with no pending claim of that document. */
  noClaim: 6,
  /** A PutBlob the project's storage quota refuses (FM1b BN-6). */
  quota: 7,
  /** An UndoAside of a file that is not the version this device published (FM1b-2d BN-11). */
  undo: 8,
} as const;
export type Refused = keyof typeof Refused;
const REFUSED = Object.fromEntries(Object.entries(Refused).map(([k, v]) => [v, k])) as Record<
  number,
  Refused
>;

/** The reason in the payload of a {@link Status.Refused} response. */
export function decodeRefused(payload: Uint8Array): Refused {
  const reason = payload.length === 1 ? REFUSED[payload[0] as number] : undefined;
  if (!reason) throw new ProtocolError(`refused payload of ${payload.length} bytes`);
  return reason;
}

/**
 * A {@link Status.Displaced} notice: its number (Go's, per connection's server, never 0), the path Go wrote, and
 * the name her file was kept under. The acknowledgement names the number, so a notice sent again, or a kept name
 * used again, never ends another one.
 */
export interface Displaced {
  seq: number;
  path: string;
  kept: string;
}

/** The payload of a {@link Status.Displaced} push: the number (u32, not 0), path, one NUL, kept name, neither empty. */
export function decodeDisplaced(payload: Uint8Array): Displaced {
  if (payload.length < 4) throw new ProtocolError(`displaced payload of ${payload.length} bytes`);
  const seq = new DataView(payload.buffer, payload.byteOffset, 4).getUint32(0);
  const parts = textDecoder.decode(payload.subarray(4)).split("\0");
  const [path, kept] = parts;
  if (seq === 0 || parts.length !== 2 || !path || !kept)
    throw new ProtocolError(`displaced payload of ${parts.length} parts`);
  return { seq, path, kept };
}

/** The data of an AckDisplaced request: the notice's number, 4 bytes big-endian. */
export function encodeAckDisplaced(seq: number): Uint8Array {
  if (!Number.isInteger(seq) || seq <= 0 || seq > 0xffffffff)
    throw new ProtocolError(`displaced notice number ${seq}`);
  const out = new Uint8Array(4);
  new DataView(out.buffer).setUint32(0, seq);
  return out;
}

/**
 * What the file at a blob path is (internal/project `BlobState`, FM1b BN-5, BN-10, BN-11): no blob node there (`none`),
 * no file (`absent`), the node's bytes or Inkwell's earlier copy (`visible`), her file (`held`: claimed, or edited
 * outside Inkwell while another version came, never written over), her copy replaced outside Inkwell while the node's
 * `content` is still the base of the path (`edited`, BN-11), or a path the folder cannot write without risking her
 * change (`unsafe`).
 */
export type BlobState = "none" | "absent" | "visible" | "held" | "unsafe" | "edited";
const BLOB_STATES: readonly BlobState[] = ["none", "absent", "visible", "held", "unsafe", "edited"];

/**
 * The payload of a BlobState answer: the state byte, then the SHA-256 of the file's bytes (zeros: none); for `edited`,
 * then the base of the path, the node's `content` hash this device last wrote, adopted or published there (32 bytes,
 * BLAKE3).
 */
export function decodeBlobState(payload: Uint8Array): {
  state: BlobState;
  sum: Uint8Array;
  base?: Uint8Array;
} {
  const state = BLOB_STATES[payload[0] ?? 255];
  if (!state || payload.length !== (state === "edited" ? 65 : 33))
    throw new ProtocolError(`blob state payload of ${payload.length} bytes`);
  return state === "edited"
    ? { state, sum: payload.slice(1, 33), base: payload.slice(33) }
    : { state, sum: payload.slice(1) };
}

/** The flag of a PutBlob request that names the node whose `content` her file replaces (« Garder le mien »). */
const PUT_BLOB_REPLACE = 1;
/** With {@link PUT_BLOB_REPLACE}, the flag of a publication only over a base, sent after the node id (BN-11). */
const PUT_BLOB_IF_BASE = 1 << 1;
/** A BLAKE3 hash in lower-case hex. */
const HASH_HEX = /^[0-9a-f]{64}$/;

/** The 32 bytes of a BLAKE3 hash from its lower-case hex; anything else is a {@link ProtocolError} naming `what`. */
function hashBytes(hex: string, what: string): Uint8Array {
  if (!HASH_HEX.test(hex)) throw new ProtocolError(`bad ${what}`);
  return fromHex(hex);
}
/** A node id of G (BN-2, ADR 0023): 32 lower-case hex digits. */
export const NODE_ID = /^[0-9a-f]{32}$/;

/**
 * The data of a PutBlob request: empty for the free claim (FD-4, BN-3); for « Garder le mien », the flag byte 1
 * then the id of the node whose `content` her held file replaces (32 lower-case hex digits, BN-2); for the
 * publication of her file replaced outside Inkwell (BN-11), the flag byte 3, the id, then the 32 bytes of `ifBase`,
 * the node's `content` hash the webview saw: Go's claim writes only over it.
 */
export function encodePutBlob(replace?: string, ifBase?: string): Uint8Array {
  if (replace === undefined) return new Uint8Array();
  if (!NODE_ID.test(replace)) throw new ProtocolError("bad node id");
  if (ifBase === undefined)
    return Uint8Array.from([PUT_BLOB_REPLACE, ...textEncoder.encode(replace)]);
  return Uint8Array.from([
    PUT_BLOB_REPLACE | PUT_BLOB_IF_BASE,
    ...textEncoder.encode(replace),
    ...hashBytes(ifBase, "base"),
  ]);
}

/** ClaimBlob's data (FO-6): the node id (16), the hash (32), the size (u64). */
export function encodeClaimBlob(nodeId: string, hash: string, size: number): Uint8Array {
  if (!NODE_ID.test(nodeId)) throw new ProtocolError("bad node id");
  if (!Number.isSafeInteger(size) || size < 0) throw new ProtocolError("bad size");
  const out = new Uint8Array(56);
  out.set(fromHex(nodeId));
  out.set(hashBytes(hash, "hash"), 16);
  new DataView(out.buffer).setBigUint64(48, BigInt(size));
  return out;
}

/** How a claim ended, as Go's SettleClaim takes it (internal/project `SettleOutcome`). */
export const Settle = { attested: 1, released: 2, retired: 3, taken: 4 } as const;
export type Settle = keyof typeof Settle;

/** The data of a SettleClaim request: the outcome byte, then the documentId. */
export function encodeSettle(outcome: Settle, doc: string): Uint8Array {
  const id = textEncoder.encode(doc);
  checkDoc(id);
  return Uint8Array.from([Settle[outcome], ...id]);
}

/** The data of a LiftPreview request: SetOptOut's folder bit alone. */
export function encodeLiftPreview(folder: boolean): Uint8Array {
  return Uint8Array.of(folder ? 2 : 0);
}

/** The data of a SetOptOut request: bit 0 sets the rule (else lifts it), bit 1 is for a folder. */
export function encodeSetOptOut(set: boolean, folder: boolean): Uint8Array {
  return Uint8Array.of((set ? 1 : 0) | (folder ? 2 : 0));
}

/** The data of a MarkNodeWritten request: the documentId. */
export function encodeClaimedDoc(doc: string): Uint8Array {
  const id = textEncoder.encode(doc);
  checkDoc(id);
  return id;
}

/** The data of a WriteBack request: the SHA-256 of the text read (zeros: none), then the text. */
export function encodeWriteBack(readSum: Uint8Array | undefined, text: Uint8Array): Uint8Array {
  if (readSum && readSum.length !== 32) throw new ProtocolError(`sum of ${readSum.length} bytes`);
  const out = new Uint8Array(32 + text.length);
  if (readSum) out.set(readSum);
  out.set(text, 32);
  return out;
}

/** A claim no SettleClaim ended: what a restart resumes. */
export interface PendingClaim {
  path: string;
  doc: string;
  /** The write-ahead mark: the node may be in G. */
  written: boolean;
  /** « Garder le mien »: the claim replaces the `content` of the node its identity names (BN-3, BN-5). */
  replace?: true;
  /**
   * A replacement published from the path (BN-11): the hex BLAKE3 base it replaces. Its resumption writes `content`
   * only while the node is still at that base (LostRace across a restart).
   */
  ifBase?: string;
}

/** The flag bits of a claim in a PendingClaims answer: the write-ahead mark, and a replacement (BN-3, BN-5). */
const CLAIM_WRITTEN = 1 << 0;
const CLAIM_REPLACE = 1 << 1;
/** A replacement published from the path (BN-11): its 32-byte base follows the path. */
const CLAIM_IF_BASE = 1 << 2;

/**
 * The payload of a PendingClaims answer: count u32 | count × (flags u8 | doc u8+bytes | path u16+bytes); flags bit
 * 0 is the write-ahead mark ({@link CLAIM_WRITTEN}), bit 1 a replacement ({@link CLAIM_REPLACE}), bit 2 a base of 32
 * bytes after the path ({@link CLAIM_IF_BASE}, BN-11).
 */
export function decodePendingClaims(b: Uint8Array): PendingClaim[] {
  if (b.length < 4) throw new ProtocolError("truncated pending claims");
  const view = new DataView(b.buffer, b.byteOffset, b.byteLength);
  const count = view.getUint32(0);
  const out: PendingClaim[] = [];
  let at = 4;
  for (let i = 0; i < count; i++) {
    if (at + 2 > b.length) throw new ProtocolError("truncated pending claim");
    const flags = b[at] as number;
    const n = b[at + 1] as number;
    if (
      (flags & ~(CLAIM_WRITTEN | CLAIM_REPLACE | CLAIM_IF_BASE)) !== 0 ||
      n === 0 ||
      at + 2 + n + 2 > b.length
    )
      throw new ProtocolError("bad pending claim");
    const doc = textDecoder.decode(b.subarray(at + 2, at + 2 + n));
    const m = view.getUint16(at + 2 + n);
    at += 2 + n + 2;
    const base = flags & CLAIM_IF_BASE ? 32 : 0;
    if (m === 0 || at + m + base > b.length) throw new ProtocolError("bad pending claim path");
    out.push({
      path: textDecoder.decode(b.subarray(at, at + m)),
      doc,
      written: (flags & CLAIM_WRITTEN) !== 0,
      ...(flags & CLAIM_REPLACE ? { replace: true as const } : {}),
      ...(base
        ? {
            ifBase: toHex(b.subarray(at + m, at + m + base)),
          }
        : {}),
    });
    at += m + base;
  }
  if (at !== b.length) throw new ProtocolError("trailing bytes in pending claims");
  return out;
}

/** The data of a SetAside request: the tag in the place of the point, then the sum. */
export function encodeSetAside(tag: string, sum: Uint8Array): Uint8Array {
  return encodeTagged(textEncoder.encode(tag), sum);
}

/** What Go's SetAside did (internal/project `AsideOutcome`): only `moved` moved anything. */
export type AsideOutcome = "changed" | "moved" | "taken" | "notHers";
const OUTCOMES: readonly AsideOutcome[] = ["changed", "moved", "taken", "notHers"];

/** The payload of a SetAside answer: the outcome byte, then the aside name (UTF-8). */
export function decodeAside(payload: Uint8Array): { outcome: AsideOutcome; name: string } {
  const outcome = OUTCOMES[payload[0] ?? 255];
  let name: string | undefined;
  try {
    name = new TextDecoder("utf-8", { fatal: true }).decode(payload.subarray(1));
  } catch {
    name = undefined;
  }
  if (!outcome || name === undefined || (outcome === "moved" && name === ""))
    throw new ProtocolError(`set aside payload of ${payload.length} bytes`);
  return { outcome, name };
}

/** Splits the data of a WriteProjectionAt request. Only Go-side fakes and tests need it. */
export function decodeWriteAt(data: Uint8Array): { point: Uint8Array; text: Uint8Array } {
  if (data.length < 2) throw new ProtocolError("short write");
  const n = ((data[0] as number) << 8) | (data[1] as number);
  if (data.length < 2 + n) throw new ProtocolError("truncated sync point");
  return { point: data.subarray(2, 2 + n), text: data.subarray(2 + n) };
}

export function encodeRequest(r: Request): Uint8Array {
  if (!Number.isInteger(r.id) || r.id <= 0 || r.id > 0xffffffff) {
    throw new ProtocolError("request id out of range");
  }
  const head: number[] = [...u32(r.id), r.op];
  if (PATH_OPS.has(r.op)) appendPathKey(head, r.key);
  else if (KEYLESS_OPS.has(r.op)) {
    if (r.key.length !== 0) {
      const name = Object.entries(Op).find(([, op]) => op === r.op)?.[0];
      throw new ProtocolError(`${name} takes no key`);
    }
    head.push(0);
  } else appendKey(head, r.key);
  const out = new Uint8Array(head.length + r.data.length);
  out.set(head);
  out.set(r.data, head.length);
  return out;
}

/** Decodes a request. Only Go-side fakes and tests need it. */
export function decodeRequest(b: Uint8Array): Request {
  if (b.length < 6) throw new ProtocolError("short request");
  const key: string[] = [];
  const nkey = b[5] as number;
  let at = 6;
  for (let i = 0; i < nkey; i++) {
    const len = b[at];
    if (len === undefined || at + 1 + len > b.length) throw new ProtocolError("truncated key");
    key.push(textDecoder.decode(b.subarray(at + 1, at + 1 + len)));
    at += 1 + len;
  }
  return { id: readU32(b, 0), op: b[4] as Op, key, data: b.subarray(at) };
}

export function encodeResponse(r: Response): Uint8Array {
  const out = new Uint8Array(5 + r.payload.length);
  out.set([...u32(r.id), r.status]);
  out.set(r.payload, 5);
  return out;
}

/** Decodes a frame from Go; the payload is a view on `b`, not a copy. */
export function decodeResponse(b: Uint8Array): Response {
  if (b.length < 5) throw new ProtocolError("short response");
  const status = b[4] as number;
  if (status > Status.Progress) throw new ProtocolError(`unknown status ${status}`);
  return { id: readU32(b, 0), status: status as Status, payload: b.subarray(5) };
}

/** The data of a ReviveBlob request (BN-13): the blob's BLAKE3 hash, 32 bytes, from its lower-case hex. */
export function encodeReviveBlob(hash: string): Uint8Array {
  return hashBytes(hash, "hash");
}

/** The payload of a ReviveBlob answer (BN-13): the blob's stored size, a u64, big-endian. */
export function decodeStoredSize(payload: Uint8Array): number {
  return decodeU64(payload, "stored size");
}

/**
 * A payload that is one u64, big-endian (a stored size, a limit), as a safe integer; anything else is a
 * {@link ProtocolError} naming `what`.
 */
export function decodeU64(payload: Uint8Array, what: string): number {
  if (payload.length !== 8) throw new ProtocolError(`bad ${what} payload`);
  const n = new DataView(payload.buffer, payload.byteOffset, 8).getBigUint64(0);
  if (n > BigInt(Number.MAX_SAFE_INTEGER)) throw new ProtocolError(`bad ${what}`);
  return Number(n);
}

/** The most hashes one BlobsHeld request asks for (BN-12: a node keeps 256 versions). */
export const MAX_BLOBS_HELD = 256;

/** The data of a BlobsHeld request (BN-12): the count (u16, big-endian, 1 to 256), then each 32-byte hash. */
export function encodeBlobsHeld(hashes: readonly string[]): Uint8Array {
  if (hashes.length === 0 || hashes.length > MAX_BLOBS_HELD)
    throw new ProtocolError(`blobs held of ${hashes.length} hashes`);
  const out = new Uint8Array(2 + 32 * hashes.length);
  new DataView(out.buffer).setUint16(0, hashes.length);
  for (const [i, h] of hashes.entries()) out.set(hashBytes(h, "hash"), 2 + 32 * i);
  return out;
}

/**
 * The payload of a BlobsHeld answer for `count` hashes (BN-12): a bitmap of ceil(count / 8) bytes, least significant
 * bit first, whose bit i says whether the store holds the i-th hash.
 */
export function decodeBlobsHeld(payload: Uint8Array, count: number): boolean[] {
  if (payload.length !== Math.ceil(count / 8))
    throw new ProtocolError(`blobs held bitmap of ${payload.length} bytes for ${count}`);
  return Array.from({ length: count }, (_, i) => ((payload[i >> 3] ?? 0) & (1 << (i & 7))) !== 0);
}

/** Encodes the payload of a LoadRange response. */
export function encodeRange(entries: Entry[]): Uint8Array {
  const pieces: Uint8Array[] = [Uint8Array.from(u32(entries.length))];
  for (const e of entries) {
    const head: number[] = [];
    appendKey(head, e.key);
    head.push(...u32(e.data.length));
    pieces.push(Uint8Array.from(head), e.data);
  }
  const out = new Uint8Array(pieces.reduce((n, p) => n + p.length, 0));
  let at = 0;
  for (const p of pieces) {
    out.set(p, at);
    at += p.length;
  }
  return out;
}

/** Decodes the payload of a LoadKeys response: the keys stored under a prefix, no value. */
export function decodeKeys(b: Uint8Array): string[][] {
  if (b.length < 4) throw new ProtocolError("truncated keys");
  const count = readU32(b, 0);
  const out: string[][] = [];
  let at = 4;
  for (let i = 0; i < count; i++) {
    const nkey = b[at++];
    if (nkey === undefined || nkey > MAX_DEPTH) throw new ProtocolError("bad key");
    const key: string[] = [];
    for (let k = 0; k < nkey; k++) {
      const len = b[at];
      if (len === undefined || at + 1 + len > b.length) throw new ProtocolError("truncated keys");
      key.push(textDecoder.decode(b.subarray(at + 1, at + 1 + len)));
      at += 1 + len;
    }
    out.push(key);
  }
  if (at !== b.length) throw new ProtocolError("trailing bytes in keys");
  return out;
}

/** Encodes the payload of a LoadKeys response (the fake store's, as Go's EncodeKeys). */
export function encodeKeys(keys: string[][]): Uint8Array {
  const out: number[] = [...u32(keys.length)];
  for (const k of keys) appendKey(out, k);
  return Uint8Array.from(out);
}

/** Decodes the payload of a LoadRange response; the data are views on `b`. */
export function decodeRange(b: Uint8Array): Entry[] {
  if (b.length < 4) throw new ProtocolError("truncated range");
  const count = readU32(b, 0);
  const out: Entry[] = [];
  let at = 4;
  for (let i = 0; i < count; i++) {
    const nkey = b[at++];
    if (nkey === undefined || nkey > MAX_DEPTH) throw new ProtocolError("bad range entry");
    const key: string[] = [];
    for (let k = 0; k < nkey; k++) {
      const len = b[at];
      if (len === undefined || at + 1 + len > b.length) throw new ProtocolError("truncated range");
      key.push(textDecoder.decode(b.subarray(at + 1, at + 1 + len)));
      at += 1 + len;
    }
    if (at + 4 > b.length) throw new ProtocolError("truncated range");
    const n = readU32(b, at);
    at += 4;
    if (at + n > b.length) throw new ProtocolError("truncated range entry");
    out.push({ key, data: b.subarray(at, at + n) });
    at += n;
  }
  if (at !== b.length) throw new ProtocolError("trailing bytes in range");
  return out;
}
