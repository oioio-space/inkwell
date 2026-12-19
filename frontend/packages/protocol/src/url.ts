// SPDX-License-Identifier: MPL-2.0
/**
 * The document-URL grammar of spec §9.2.4, the one owner every reader calls (DU-4).
 *
 * DU-1: `automerge:` then the base58check of exactly 16 bytes, 31 to 38 characters in all.
 * DU-2: a node or variant url is a DU-1 url, optionally followed by `#` and zero or more `|`-separated heads, each
 * the base58check of a 32-byte change hash, at most 160 characters in all. Every length is tested before any
 * decoding, so a hostile url costs nothing (base58 decoding is quadratic). The base58check decoder is `bs58check`
 * 3.0.1, the one automerge-repo 2.5.6 runs on the same string in `repo.find`.
 */
import bs58check from "bs58check";

/** The prefix of every document URL (DU-1). */
export const DOCUMENT_URL_PREFIX = "automerge:";
/** Size of the id a document URL encodes, in bytes (DU-1; Go `protocol.DocumentIDPayloadBytes`). */
export const DOCUMENT_ID_PAYLOAD_BYTES = 16;
/** Bounds of a document URL, in characters (DU-1; Go `protocol.MinDocumentURLBytes`, `MaxDocumentURLBytes`). */
export const MIN_DOCUMENT_URL_LENGTH = 31;
export const MAX_DOCUMENT_URL_LENGTH = 38;
/** Bound of a node or variant URL, heads included, in characters (DU-2; Go `protocol.MaxNodeURLBytes`). */
export const MAX_NODE_URL_LENGTH = 160;

const HEAD_BYTES = 32;
/** The base58 of 36 bytes has at most 50 digits. */
const MAX_HEAD_LENGTH = 50;
const BASE58 = /^[1-9A-HJ-NP-Za-km-z]+$/;

/** A parsed document URL: its documentId, the 16 bytes it encodes, and the bare url (`automerge:` + documentId). */
export type DocumentUrl = {
  readonly documentId: string;
  readonly binary: Uint8Array;
  readonly url: string;
};

/** The payload of s when s is the base58check of exactly size bytes; callers bound s's length first. */
function checked(s: string, size: number): Uint8Array | undefined {
  // The alphabet is tested here rather than left to base-x, whose leniency (e.g. whitespace) varies by version.
  if (!BASE58.test(s)) return undefined;
  const payload = bs58check.decodeUnsafe(s);
  return payload?.length === size ? payload : undefined;
}

/** DU-1: the parsed document URL s, or undefined. Its `url` is s itself. */
export function parseDocumentUrl(s: unknown): DocumentUrl | undefined {
  if (
    typeof s !== "string" ||
    s.length < MIN_DOCUMENT_URL_LENGTH ||
    s.length > MAX_DOCUMENT_URL_LENGTH
  ) {
    return undefined;
  }
  if (!s.startsWith(DOCUMENT_URL_PREFIX)) return undefined;
  const documentId = s.slice(DOCUMENT_URL_PREFIX.length);
  const binary = checked(documentId, DOCUMENT_ID_PAYLOAD_BYTES);
  return binary === undefined ? undefined : { documentId, binary, url: s };
}

/** DU-2: the parsed document part of the node URL s, its heads checked then ignored (K5), or undefined. */
export function parseNodeUrl(s: unknown): DocumentUrl | undefined {
  if (typeof s !== "string" || s.length > MAX_NODE_URL_LENGTH) return undefined;
  const at = s.indexOf("#");
  const doc = parseDocumentUrl(at < 0 ? s : s.slice(0, at));
  if (doc === undefined || at < 0 || at === s.length - 1) return doc;
  const heads = s.slice(at + 1).split("|");
  return heads.every((h) => h.length <= MAX_HEAD_LENGTH && checked(h, HEAD_BYTES) !== undefined)
    ? doc
    : undefined;
}
