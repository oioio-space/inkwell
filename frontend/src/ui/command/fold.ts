/**
 * How the palette and the shortcuts window compare texts (docs/plans/2026-11-25-ex0b2-palette.md
 * §1, rule P-1): compatibility decomposition (« … » becomes « ... »), marks removed, lower case,
 * the ligatures spelled out, guillemets and double quotes dropped, and every word separator
 * (space ' ’ - / : ( )) one space. A folded text is its words joined by single spaces.
 */
const LIGATURES: Readonly<Record<string, string>> = { œ: "oe", æ: "ae", ß: "ss" };

/** The most of a query that is compared: 64 characters, 8 words. */
export const QUERY_CHARS = 64;
export const QUERY_WORDS = 8;

/**
 * IL-9 (rule I-9): marks are dropped only after a Latin, Greek or Cyrillic letter, so Japanese voicing marks,
 * Indic vowel signs and Arabic harakat stay; no NFC afterwards, so Hangul stays in conjoining jamo and « 하 »
 * starts « 한국어 » as it is typed.
 */
const LATIN_GREEK_CYRILLIC_MARKS =
  /([\p{Script=Latin}\p{Script=Greek}\p{Script=Cyrillic}])\p{M}+/gu;
/** A combining mark: a match may not end just before one (« क » is not « कि »). */
const MARK = /\p{M}/u;

/**
 * The part of folding that depends on the script (rule I-9), shared with the CSV column filter, which decomposes
 * with `NFD` where the palette uses `NFKD`.
 */
export function foldScript(text: string, form: "NFD" | "NFKD"): string {
  return (
    text
      .normalize(form)
      .replace(LATIN_GREEK_CYRILLIC_MARKS, "$1")
      .toLowerCase()
      // Dotless ı stays ı when lowered; İ is I and a dot above, which the line above already dropped.
      .replace(/ı/g, "i")
  );
}

export function fold(text: string): string {
  return foldScript(text, "NFKD")
    .replace(/[œæß]/g, (l) => LIGATURES[l] ?? l)
    .replace(/[«»"“”„‹›]/g, "")
    .replace(/[\s'’\-/:()]+/g, " ")
    .trim();
}

/** A query as it is compared: folded, then cut at 64 characters and 8 words. */
export function foldQuery(text: string): string {
  return fold(text).slice(0, QUERY_CHARS).trim().split(" ").slice(0, QUERY_WORDS).join(" ");
}

/** For each position of a folded text, whether a combining mark is there (rule I-9's matches end before none). */
/** Whether a combining mark starts at UTF-16 index `i` (code points, so marks beyond the BMP count: Brahmi…). */
const markAt = (s: string, i: number): boolean => {
  const c = s.codePointAt(i);
  return c !== undefined && MARK.test(String.fromCodePoint(c));
};

export function marksOf(folded: string): Uint8Array {
  const marks = new Uint8Array(folded.length + 1);
  for (let i = 0; i < folded.length; i++) if (markAt(folded, i)) marks[i] = 1;
  return marks;
}

/** Whether a folded text holds a folded needle that does not end just before a combining mark (the CSV filter). */
export function holds(folded: string, needle: string): boolean {
  for (let at = folded.indexOf(needle); at >= 0; at = folded.indexOf(needle, at + 1)) {
    if (!markAt(folded, at + needle.length)) return true;
  }
  return false;
}
