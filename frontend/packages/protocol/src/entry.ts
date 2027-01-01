// SPDX-License-Identifier: MPL-2.0
// What a person typed from the screen of the device they join, read as four words of the English list (spec §8.9.6,
// « Saisie des mots »). It exists for the inline feedback only (the reading shown before « Send », the word to
// re-check): the device that sends decides in Go (`fingerprint.ParseEntry`, then `invite.AskCheck`), by the same rule
// and the vectors of `fingerprint.json` (decoder `fingerprint_entry`).
import { WORDS_EN } from "./wordlist";

/** How long a request to join waits for an answer, in ms: `T_ask` of spec §8.2.2 (Go: `invite.AskTimeout`). */
export const ASK_TIMEOUT_MS = 120_000;

/** Why an entry is refused: a word with a digit or a letter outside a-z, a word not on the list, not four words. */
export type EntryCause = "not-a-z" | "not-a-word" | "count";

/** The words of an entry as far as they were read, and either its four indices or the first reason it is refused. */
export type EntryReading = { words: string[]; altered: Altered[] } & (
  | { ok: true; indices: number[] }
  | { ok: false; cause: EntryCause; word?: string }
);

/** A word the person typed and the entry it was read as, which its later letters contradict. */
export type Altered = { typed: string; read: string };

let byKey: Map<string, number> | undefined;

/** The entries of the list, each recognised by its first four letters (the whole word when it is shorter); built on the first reading. */
function keys(): Map<string, number> {
  if (byKey) return byKey;
  const built = new Map<string, number>();
  WORDS_EN.forEach((w, i) => {
    const key = w.slice(0, 4);
    if (built.has(key)) throw new Error(`two entries of the word list share the key ${key}`);
    built.set(key, i);
  });
  byKey = built;
  return built;
}

/**
 * Reads s as a person's typed words: it splits at every code point that is neither a letter nor a decimal digit,
 * lowers the ASCII capitals of each word (no locale), and finds its entry by its first four letters. The first word
 * from the left that holds a digit or a character outside a-z, or designates no entry, decides the refusal; another
 * number of words than four is `count`. `words` holds the entries read before the refusal, in full.
 */
export function parseEntry(s: string): EntryReading {
  const words: string[] = [];
  const indices: number[] = [];
  const altered: Altered[] = [];
  for (const token of s.split(/[^\p{L}\p{Nd}]+/u)) {
    if (token === "") continue;
    const w = token.replace(/[A-Z]/g, (c) => String.fromCharCode(c.charCodeAt(0) + 32));
    if (/[^a-z]/.test(w)) return { ok: false, cause: "not-a-z", words, altered, word: token };
    const i = keys().get(w.slice(0, 4));
    if (i === undefined) return { ok: false, cause: "not-a-word", words, altered, word: token };
    indices.push(i);
    const read = WORDS_EN[i] ?? "";
    words.push(read);
    // Only the first four letters choose the entry. A prefix of it is a word still being typed, not another one.
    if (!read.startsWith(w)) altered.push({ typed: token, read });
  }
  if (indices.length !== 4) return { ok: false, cause: "count", words, altered };
  return { ok: true, words, indices, altered };
}
