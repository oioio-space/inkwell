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
 * genesis holds (see {@link encodeClaimText}); EditedOutside if the file changed since it was read.
 * SetAside moves a person's text file no document holds aside, to the name Go makes from a tag
 * (ED-14, « Prendre la leur »), framed as ClaimText with the tag in place of the point (see
 * {@link encodeSetAside}); Go owns neither path, and its payload says what it did and where (see
 * {@link decodeAside}).
 *
 * Tree and Referenced carry the payloads of ./tree.ts: the project tree the webview materialized
 * from the index, and the hashes the index refers to. PutBlob answers with a blob info payload.
 */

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

/** The data of a WriteProjectionAt request: the length of `point` as a u16, `point`, then `text`. */
export function encodeWriteAt(point: Uint8Array, text: Uint8Array): Uint8Array {
  if (point.length > 0xffff) throw new ProtocolError(`sync point of ${point.length} bytes`);
  const out = new Uint8Array(2 + point.length + text.length);
  out.set([point.length >>> 8, point.length & 0xff]);
  out.set(point, 2);
  out.set(text, 2 + point.length);
  return out;
}

/** The data of a ClaimText request: the length of `point` as a u16, `point`, then the 32-byte `sum`. */
export function encodeClaimText(point: Uint8Array, sum: Uint8Array): Uint8Array {
  if (point.length === 0 || point.length > 0xffff || sum.length !== 32)
    throw new ProtocolError(
      `claim with a point of ${point.length} bytes and a sum of ${sum.length}`,
    );
  const out = new Uint8Array(2 + point.length + 32);
  out.set([point.length >>> 8, point.length & 0xff]);
  out.set(point, 2);
  out.set(sum, 2 + point.length);
  return out;
}

/** The data of a SetAside request: framed as {@link encodeClaimText}, the tag for the point. */
export function encodeSetAside(tag: string, sum: Uint8Array): Uint8Array {
  return encodeClaimText(textEncoder.encode(tag), sum);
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
  else if (r.op === Op.Tree || r.op === Op.Referenced) {
    if (r.key.length !== 0) throw new ProtocolError("Tree and Referenced take no key");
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
  if (status > Status.Superseded) throw new ProtocolError(`unknown status ${status}`);
  return { id: readU32(b, 0), status: status as Status, payload: b.subarray(5) };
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
