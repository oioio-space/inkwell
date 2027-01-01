// SPDX-License-Identifier: MPL-2.0
/**
 * The deterministic ids of a project's index G and of its file documents (spec §4.10, §4.10.1;
 * ADR 0030 §3, ADR 0047). Each is the first 16 bytes of BLAKE3 over a versioned domain string and
 * the parts it names, so every device computes the same id with no network. The `…/v1` domains
 * are this part's version: a change of shape changes the version.
 */
import { blake3 } from "@noble/hashes/blake3.js";

const utf8 = new TextEncoder();

/** BLAKE3(domain ‖ parts…)[:16]. */
export function derive(domain: string, ...parts: Uint8Array[]): Uint8Array {
  const h = blake3.create({ dkLen: 16 });
  h.update(utf8.encode(domain));
  for (const p of parts) h.update(p);
  return h.digest();
}

/** Lower-case hex of bytes. */
export function toHex(b: Uint8Array): string {
  return Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
}

/** Bytes of a hex string; throws on an odd length or a non-hex digit. */
export function fromHex(s: string): Uint8Array {
  if (s.length % 2 !== 0 || !/^[0-9a-f]*$/i.test(s)) throw new Error("invalid hex");
  return Uint8Array.from(s.match(/../g) ?? [], (h) => Number.parseInt(h, 16));
}

/** The actor of the index genesis: BLAKE3("inkwell/index-actor/v1" ‖ ProjectID)[:16]. */
export const indexActor = (projectId: Uint8Array): Uint8Array =>
  derive("inkwell/index-actor/v1", projectId);

/** The main node's id: BLAKE3("inkwell/main-node/v1" ‖ RootURL)[:16]. */
export const mainNodeId = (rootUrl: string): Uint8Array =>
  derive("inkwell/main-node/v1", utf8.encode(rootUrl));

/** The index's documentId: BLAKE3("inkwell/index/v1" ‖ hash(G))[:16]. */
export const indexDocumentId = (genesisHash: Uint8Array): Uint8Array =>
  derive("inkwell/index/v1", genesisHash);

/** The actor of every file genesis: BLAKE3("inkwell/file-actor/v1" ‖ ProjectID)[:16]. */
export const fileActor = (projectId: Uint8Array): Uint8Array =>
  derive("inkwell/file-actor/v1", projectId);

/** A file document's id: BLAKE3("inkwell/file/v1" ‖ ProjectID ‖ hash of its genesis)[:16]. */
export const fileDocumentId = (projectId: Uint8Array, genesisHash: Uint8Array): Uint8Array =>
  derive("inkwell/file/v1", projectId, genesisHash);

/** A text node's id: BLAKE3("inkwell/file-node/v1" ‖ documentId)[:16]. */
export const fileNodeId = (documentId: Uint8Array): Uint8Array =>
  derive("inkwell/file-node/v1", documentId);

/** A folder node's id: BLAKE3("inkwell/dir-node/v1" ‖ ProjectID ‖ its path)[:16]. */
export const dirNodeId = (projectId: Uint8Array, path: string, rank = 1): Uint8Array =>
  rank === 1
    ? derive("inkwell/dir-node/v1", projectId, utf8.encode(path))
    : derive("inkwell/dir-node/v2", projectId, rankBytes(rank), utf8.encode(path));

/** FO-1: a rank as a big-endian u32; 0 and what is no u32 are refused. */
export function rankBytes(rank: number): Uint8Array {
  if (!Number.isInteger(rank) || rank < 1 || rank > 0xffff_ffff) throw new Error("invalid rank");
  const b = new Uint8Array(4);
  new DataView(b.buffer).setUint32(0, rank);
  return b;
}
