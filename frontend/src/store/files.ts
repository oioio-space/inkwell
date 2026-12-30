/**
 * Payloads of the `store` stream's ListFiles and FileInfo operations (mirror of
 * internal/bridge/files.go; both are checked against internal/bridge/testdata/storestream.json).
 * Integers are big-endian. Each starts with its own version byte, so a webview and a Go side of
 * different ages fail cleanly instead of misreading each other. The file list carries no kind:
 * what a file is comes from its name, in the webview's registry (ADR 0027).
 *
 *   file list (version 3): version u8 | count u32 | count × (flags u8 (bit 0 main, 1 owned, 2 opt-out, 3 retired,
 *     4 liftable) | size u64 | len u16 | path | rule u16 (bytes of path that are its ruled folder, 0 for none))
 *   lift plan (version 1): version u8 | len u16 | folder | count u32 | count × (len u16 | path)
 *   file info (version 1): version u8 | flags u8 | eol u8 | len u8 | encoding
 */
import { ProtocolError, u16 } from "./protocol";

const FILE_LIST_VERSION = 3;
const FILE_INFO_VERSION = 1;
const LIFT_PLAN_VERSION = 1;
const MAX_PATH = 0xffff;
const ENTRY_HEAD = 11;

const textEncoder = new TextEncoder();
const textDecoder = new TextDecoder("utf-8", { fatal: true });

/** An entry of the project's file list. */
export interface ProjectFile {
  /** Relative to the project folder, with forward slashes. */
  path: string;
  size: number;
  /** The project's main document. */
  main: boolean;
  /** Go owns the file: Inkwell wrote it, or the person claimed it. */
  owned?: boolean;
  /** This device does not share the file (« Ne pas synchroniser », or a built-in exclusion). */
  optOut?: boolean;
  /** Go retired the file and its bytes are unchanged: it is not offered again (FD-1 condition 9). */
  retired?: boolean;
  /** This device's rules alone keep the file private, no built-in does: « Resynchroniser » can share it. */
  liftable?: boolean;
  /** The outermost folder above the file that a rule of this device names, a prefix of `path`. */
  ruleFolder?: string;
}

/** What « Resynchroniser » on a file or a folder would do (Go's `LiftPreview`, a dry run). */
export interface LiftPlan {
  /** The outermost ruled folder it would lift, "" for none. */
  folder: string;
  /** The listed files that would stop being excluded. */
  freed: string[];
}

/** Line endings Go writes back. */
export const Eol = { LF: 0, CRLF: 1, CR: 2 } as const;
export type Eol = (typeof Eol)[keyof typeof Eol];

/** How a text file is stored on disk; the editor itself always sees UTF-8 with LF. */
export interface FileInfo {
  /** "utf-8", "utf-16le", "utf-16be" or "windows-1252". */
  encoding: string;
  /** The line ending written back (the most frequent one if `mixed`). */
  eol: Eol;
  bom: boolean;
  /** The file mixed line endings, which saving unifies. */
  mixed: boolean;
  /** Go owns the file: Inkwell wrote it, or the person claimed it (ED1); absent when not. */
  owned?: boolean;
}

function concat(pieces: Uint8Array[]): Uint8Array {
  const out = new Uint8Array(pieces.reduce((n, p) => n + p.length, 0));
  let at = 0;
  for (const p of pieces) {
    out.set(p, at);
    at += p.length;
  }
  return out;
}

/** Encodes the payload of a ListFiles response. */
export function encodeFileList(files: ProjectFile[]): Uint8Array {
  const first = new Uint8Array(5);
  first[0] = FILE_LIST_VERSION;
  new DataView(first.buffer).setUint32(1, files.length);
  const pieces: Uint8Array[] = [first];
  for (const f of files) {
    const path = textEncoder.encode(f.path);
    if (path.length === 0 || path.length > MAX_PATH) throw new ProtocolError("bad file path");
    const head = new Uint8Array(ENTRY_HEAD);
    const view = new DataView(head.buffer);
    head[0] =
      (f.main ? 1 : 0) |
      (f.owned ? 2 : 0) |
      (f.optOut ? 4 : 0) |
      (f.retired ? 8 : 0) |
      (f.liftable ? 16 : 0);
    view.setBigUint64(1, BigInt(f.size));
    view.setUint16(9, path.length);
    pieces.push(head, path, u16(textEncoder.encode(f.ruleFolder ?? "").length));
  }
  return concat(pieces);
}

/** Decodes the payload of a ListFiles response. */
export function decodeFileList(b: Uint8Array): ProjectFile[] {
  if (b.length < 5 || b[0] !== FILE_LIST_VERSION) throw new ProtocolError("bad file list header");
  const count = new DataView(b.buffer, b.byteOffset, b.byteLength).getUint32(1);
  const out: ProjectFile[] = [];
  let at = 5;
  for (let i = 0; i < count; i++) {
    if (at + ENTRY_HEAD > b.length) throw new ProtocolError("truncated file entry");
    const view = new DataView(b.buffer, b.byteOffset + at, ENTRY_HEAD);
    const flags = view.getUint8(0);
    const size = view.getBigUint64(1);
    const n = view.getUint16(9);
    at += ENTRY_HEAD;
    const path = b.subarray(at, at + n);
    const rule = at + n + 2 > b.length ? 0 : ((b[at + n] ?? 0) << 8) | (b[at + n + 1] ?? 0);
    if (
      flags > 31 ||
      (flags & 20) === 16 || // liftable without opted out
      size > BigInt(Number.MAX_SAFE_INTEGER) ||
      n === 0 ||
      at + n + 2 > b.length ||
      (rule > 0 && path[rule] !== 0x2f) // the ruled folder is a folder of the path
    ) {
      throw new ProtocolError("bad file entry");
    }
    out.push({
      path: decodePath(path),
      size: Number(size),
      main: (flags & 1) !== 0,
      owned: (flags & 2) !== 0,
      optOut: (flags & 4) !== 0,
      // The marks below are absent unless set: most entries have none.
      ...((flags & 8) !== 0 && { retired: true }),
      ...((flags & 16) !== 0 && { liftable: true }),
      ...(rule > 0 && { ruleFolder: decodePath(path.subarray(0, rule)) }),
    });
    at += n + 2;
  }
  if (at !== b.length) throw new ProtocolError("trailing bytes in file list");
  return out;
}

function decodePath(b: Uint8Array): string {
  try {
    return textDecoder.decode(b);
  } catch {
    throw new ProtocolError("file path is not UTF-8");
  }
}

/** Encodes the payload of a FileInfo response. */
export function encodeFileInfo(i: FileInfo): Uint8Array {
  const name = textEncoder.encode(i.encoding);
  if (name.length > 0xff) throw new ProtocolError("encoding name too long");
  const flags = (i.bom ? 1 : 0) | (i.mixed ? 2 : 0) | (i.owned ? 4 : 0);
  return concat([Uint8Array.from([FILE_INFO_VERSION, flags, i.eol, name.length]), name]);
}

/** Decodes the payload of a FileInfo response. */
export function decodeFileInfo(b: Uint8Array): FileInfo {
  const flags = b[1] ?? 0;
  const eol = b[2] ?? 0;
  if (
    b.length < 4 ||
    b[0] !== FILE_INFO_VERSION ||
    flags > 7 ||
    eol > Eol.CR ||
    b.length !== 4 + (b[3] ?? 0)
  ) {
    throw new ProtocolError("bad file info");
  }
  return {
    encoding: decodePath(b.subarray(4)),
    eol: eol as Eol,
    bom: (flags & 1) !== 0,
    mixed: (flags & 2) !== 0,
    ...((flags & 4) !== 0 ? { owned: true } : {}),
  };
}

/** The line of the first invalid byte, from the payload of an InvalidText response. */
export function decodeInvalidLine(payload: Uint8Array): number {
  if (payload.length !== 4) throw new ProtocolError("bad invalid-text payload");
  return new DataView(payload.buffer, payload.byteOffset, 4).getUint32(0);
}

/** Encodes the payload of a LiftPreview response. */
export function encodeLiftPlan(p: LiftPlan): Uint8Array {
  const string = (s: string) => {
    const bytes = textEncoder.encode(s);
    if (bytes.length > MAX_PATH) throw new ProtocolError("bad file path");
    return [u16(bytes.length), bytes];
  };
  const count = new Uint8Array(4);
  new DataView(count.buffer).setUint32(0, p.freed.length);
  return concat([
    Uint8Array.of(LIFT_PLAN_VERSION),
    ...string(p.folder),
    count,
    ...p.freed.flatMap(string),
  ]);
}

/** Decodes the payload of a LiftPreview response. */
export function decodeLiftPlan(b: Uint8Array): LiftPlan {
  const view = new DataView(b.buffer, b.byteOffset, b.byteLength);
  let at = 0;
  /** The offset of the next `n` bytes, which it consumes. */
  const take = (n: number) => {
    if (at + n > b.length) throw new ProtocolError("bad lift plan");
    at += n;
    return at - n;
  };
  const string = () => {
    const n = view.getUint16(take(2));
    const from = take(n);
    return decodePath(b.subarray(from, from + n));
  };
  if (view.getUint8(take(1)) !== LIFT_PLAN_VERSION) throw new ProtocolError("bad lift plan");
  const folder = string();
  const count = view.getUint32(take(4));
  const freed: string[] = [];
  for (let i = 0; i < count; i++) freed.push(string());
  if (at !== b.length) throw new ProtocolError("bad lift plan");
  return { folder, freed };
}
