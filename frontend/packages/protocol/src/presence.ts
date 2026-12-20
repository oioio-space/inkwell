// SPDX-License-Identifier: MPL-2.0
/**
 * Presence names (spec §9.5, PF-4): the set H of code points a name never holds. H has one normative source,
 * protocol/testdata/presence-h.json (derived from the Unicode 16.0.0 files by protocol/cmd/presence-h); this
 * module reads it and lists no range of its own, so the verdict never follows the engine's Unicode tables.
 */
import presenceH from "../../../../protocol/testdata/presence-h.json" with { type: "json" };

const RANGES: readonly (readonly [number, number])[] = presenceH.ranges.map(
  (range) =>
    [Number.parseInt(String(range[0]), 16), Number.parseInt(String(range[1]), 16)] as const,
);

const utf8 = new TextEncoder();

/** Longest `name`, in UTF-8 bytes (PF-4). */
export const PRESENCE_NAME_MAX = 128;

/** Whether the code point is in H. */
export function inPresenceH(cp: number): boolean {
  for (const [lo, hi] of RANGES) {
    if (cp < lo) return false; // the ranges are sorted and disjoint
    if (cp >= lo && cp <= hi) return true;
  }
  return false;
}

/** Whether the text holds a code point of H. */
export function hasPresenceH(s: string): boolean {
  for (const ch of s) if (inPresenceH(ch.codePointAt(0) ?? 0)) return true;
  return false;
}

/** Length in UTF-8 bytes (PF-4: never UTF-16 units nor code points). */
export function utf8Length(s: string): number {
  return utf8.encode(s).length;
}

/**
 * The name a sender announces (PF-4): `s` without the code points of H, cut at a code point boundary to at
 * most 128 UTF-8 bytes. A receiver accepts exactly what this returns unchanged.
 */
export function presenceName(s: string): string {
  let out = "";
  let bytes = 0;
  for (const ch of s) {
    if (inPresenceH(ch.codePointAt(0) ?? 0)) continue;
    const cp = ch.codePointAt(0) ?? 0;
    const n = cp < 0x80 ? 1 : cp < 0x800 ? 2 : cp < 0x10000 ? 3 : 4;
    if (bytes + n > PRESENCE_NAME_MAX) break;
    out += ch;
    bytes += n;
  }
  return out;
}
