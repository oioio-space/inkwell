// SPDX-License-Identifier: MPL-2.0
/**
 * The blob node of the index G (spec §4.10.2, block FM1b): the `content` scalar that names a binary
 * file by its hash and size (BN-1, strict decoding BN-4, the offline size rule BN-9) and the node's
 * deterministic id (BN-2). The same grammar and id as protocol/blob (Go); the vectors
 * protocol/vectors/blobnode.json are run against both.
 */
import { derive, fromHex, rankBytes, toHex } from "./fileids";

const utf8 = new TextEncoder();

/** The size of the biggest file this device asks for: 100 MiB (spec BN-4; Go's `blob.DefaultMaxFile`). */
export const BLOB_FILE_LIMIT = 100 * 1024 * 1024;

/** BLAKE3-256 of the empty file, hexadecimal: the one hash that goes with a size of 0 (BN-9). */
const EMPTY_HASH = "af1349b9f5f9a1a6a0404dea36dcc9499bcb25c9adc112b7cc9a93cae41f3262";

/** A decoded `content`: the file's hash (64 lower-case hex digits) and its size in bytes. */
export interface BlobContent {
  hash: string;
  size: number;
}

/** A `content` the grammar refuses; `reason` is the vector's (« #blob-content-hash »). */
export class BlobContentError extends Error {
  override name = "BlobContentError";
  constructor(readonly reason: string) {
    super(`blob content: ${reason}`);
  }
}

/** An input of the node id the grammar refuses; `reason` is the vector's (« #blob-node-id-size »). */
export class BlobNodeIdError extends Error {
  override name = "BlobNodeIdError";
  constructor(readonly reason: string) {
    super(`blob node id: ${reason}`);
  }
}

const refuse = (what: string): never => {
  throw new BlobContentError(`#blob-content-${what}`);
};

const PREFIX = "blake3:";
const MAX_SAFE = BigInt(Number.MAX_SAFE_INTEGER);

const isDigit = (c: number) => c >= 0x30 && c <= 0x39;
const isHexLower = (c: number) => isDigit(c) || (c >= 0x61 && c <= 0x66);

/** Whether `s` is 64 lower-case hexadecimal digits. */
function isHash(s: string): boolean {
  if (s.length !== 64) return false;
  for (let i = 0; i < s.length; i++) if (!isHexLower(s.charCodeAt(i))) return false;
  return true;
}

/** BN-1's `taille`: "0" or a digit run of up to 16 with no leading zero, at most 2^53 - 1. */
function parseSize(s: string): number {
  if (s.length === 0 || s.length > 16) return refuse("size");
  for (let i = 0; i < s.length; i++) if (!isDigit(s.charCodeAt(i))) return refuse("size");
  if (s.length > 1 && s.charCodeAt(0) === 0x30) return refuse("size");
  if (BigInt(s) > MAX_SAFE) return refuse("size");
  return Number(s);
}

/**
 * BN-1, BN-4: decodes a `content` by the one grammar, byte for byte. `value` is what the caller read
 * of the node: anything but a string is refused (« type »). Throws a {@link BlobContentError}.
 */
export function parseBlobContent(value: unknown): BlobContent {
  if (typeof value !== "string") return refuse("type");
  if (!value.startsWith(PREFIX)) return refuse("prefix");
  const rest = value.slice(PREFIX.length);
  const colon = rest.indexOf(":");
  if (colon < 0) return refuse("form");
  const hash = rest.slice(0, colon);
  if (!isHash(hash)) return refuse("hash");
  const size = rest.slice(colon + 1);
  if (size.includes(":")) return refuse("form");
  return { hash, size: parseSize(size) };
}

/** {@link parseBlobContent} that answers undefined for what the grammar refuses. */
export function tryParseBlobContent(value: unknown): BlobContent | undefined {
  try {
    return parseBlobContent(value);
  } catch {
    return undefined;
  }
}

/** A `content`, written: « blake3:<hash>:<size> ». */
export const blobContentString = (c: BlobContent): string => `${PREFIX}${c.hash}:${c.size}`;

/**
 * The identity of a blob's claim in Go (spec §4.10.2, BN-3): `<node id: 32 hex>|<content>`, which a
 * text claim's document id never matches.
 */
export const blobClaimIdentity = (nodeId: string, content: string): string =>
  `${nodeId}|${content}`;

const NODE_ID = /^[0-9a-f]{32}$/;

/** Whether s is a G node id: 32 lowercase hexadecimal characters (spec §9.7 R-nodes). */
export const isNodeId = (s: string): boolean => NODE_ID.test(s);

/**
 * The node id and the `content` string of a blob claim's identity; undefined for any other claimed doc,
 * as in Go (`SplitClaimIdentity`): 32 lower-case hex digits, `|`, then a `content` {@link parseBlobContent}
 * accepts (leading zeros, more than 16 digits and a size past 2^53 - 1 are refused).
 */
export function splitBlobClaimIdentity(s: string): { nodeId: string; content: string } | undefined {
  const bar = s.indexOf("|");
  if (bar < 0) return undefined;
  const nodeId = s.slice(0, bar);
  const content = s.slice(bar + 1);
  if (!NODE_ID.test(nodeId) || tryParseBlobContent(content) === undefined) return undefined;
  return { nodeId, content };
}

/**
 * BN-9's offline rule: a size that cannot be this hash's, whatever the bytes are (the empty file's
 * hash with a size other than 0, or any other hash with 0). Such a node keeps its path and asks for
 * nothing.
 */
export const blobSizeFault = (c: BlobContent): boolean =>
  c.size === 0 ? c.hash !== EMPTY_HASH : c.hash === EMPTY_HASH;

/** Whether the size is past what this device takes (BN-4): its path is reserved, nothing is asked. */
export const blobOverLimit = (c: BlobContent): boolean => c.size > BLOB_FILE_LIMIT;

const reject = (what: string): never => {
  throw new BlobNodeIdError(`#blob-node-id-${what}`);
};

/**
 * BN-2: BLAKE3("inkwell/blob-node/v1" ‖ ProjectID ‖ hash (32 bytes) ‖ size (u64 big-endian) ‖ path
 * (UTF-8 as is))[:16], in hexadecimal. Throws a {@link BlobNodeIdError} for inputs no decoded
 * `content` and Go path can have.
 */
export function blobNodeId(
  project: Uint8Array,
  hash: string,
  size: number,
  path: string,
  rank = 1,
): string {
  if (project.length !== 32) reject("project");
  if (!isHash(hash)) reject("hash");
  if (!Number.isSafeInteger(size) || size < 0) reject("size");
  if (path === "") reject("path");
  if (!Number.isInteger(rank) || rank < 1 || rank > 0xffff_ffff) reject("rank");
  const sizeBytes = new Uint8Array(8);
  new DataView(sizeBytes.buffer).setBigUint64(0, BigInt(size));
  return toHex(
    rank === 1
      ? derive("inkwell/blob-node/v1", project, fromHex(hash), sizeBytes, utf8.encode(path))
      : derive(
          "inkwell/blob-node/v2",
          project,
          fromHex(hash),
          sizeBytes,
          rankBytes(rank),
          utf8.encode(path),
        ),
  );
}
