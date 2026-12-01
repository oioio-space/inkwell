/**
 * UX1-0b, rules H-17 and H-18 (docs/plans/2026-11-29-ux10b-i18n-checks.md): the pseudo-locales and the real-script
 * samples the harness routes as the `en` catalog. Pure, over the MF2 data model of each message: only text parts
 * change; placeholders, declarations, selectors and markup are kept as they are.
 */
import { type Model, parseMessage, stringifyMessage } from "messageformat";
import corpus from "./corpus.json" with { type: "json" };

/** The pseudo-locales (Android's tags, well-formed and never real). */
export type Pseudo = "en-XA" | "en-XS" | "ar-XB";

/** The real scripts of the corpus (H-18). */
export type Script = "ja" | "zh-Hans" | "ko" | "th" | "ar" | "hi" | "tr";

/** Where an expanded message starts and ends (PL-1): text outside them was never a message. */
export const OPEN = "⁅";
export const CLOSE = "⁆";

const PLAIN = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ";
// One fixed accented letter per Latin letter (Latin-1 Supplement, Latin Extended-A/B and Additional).
const ACCENTED = [..."åƀçðéƒĝĥîĵķļɱñöþǫŕšţûṽŵẋýžÅƁÇÐÉƑĜĤÎĴĶĻṀÑÖÞǪŔŠŢÛṼŴẊÝŽ"];
const ACCENT = new Map([...PLAIN].map((c, i) => [c, ACCENTED[i] as string]));
const UNACCENT = new Map([...ACCENT].map(([k, v]) => [v, k]));
/** Stacked above a letter in four: circumflex then acute, ascender height (PL-1). */
const STACK = "̂́";
// The expansion's filler, accented like any text; it starts with a space so that it never joins a word.
const FILLER =
  " one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen";

/** IL-3's expansion factor for a source text of `n` characters (W3C, Text size in translation; IBM's table). */
export function expansion(n: number): number {
  if (n <= 10) return 2;
  if (n <= 20) return 1.8;
  if (n <= 30) return 1.6;
  if (n <= 70) return 1.4;
  return 1.3;
}

const accent = (s: string, letters: { n: number }) =>
  [...s]
    .map((c) => {
      const a = ACCENT.get(c);
      if (!a) return c;
      return letters.n++ % 4 === 0 ? a + STACK : a;
    })
    .join("");

const textLength = (p: Model.Pattern) =>
  p.reduce((n, x) => n + (typeof x === "string" ? [...x].length : 0), 0);

/** Adjacent text parts joined, empty ones dropped (the model a parser gives). */
const tidy = (p: Model.Pattern): Model.Pattern => {
  const out: Model.Pattern = [];
  for (const x of p) {
    const last = out[out.length - 1];
    if (typeof x === "string" && typeof last === "string") out[out.length - 1] = last + x;
    else if (x !== "") out.push(x);
  }
  return out;
};

const mapText = (p: Model.Pattern, f: (s: string) => string): Model.Pattern =>
  tidy(p.map((x) => (typeof x === "string" ? f(x) : x)));

/** PL-1 on one pattern: accented, stacked, expanded within its IL-3 band, bracketed; `tag` names a variant. */
function longPattern(p: Model.Pattern, tag = ""): Model.Pattern {
  const letters = { n: 0 };
  const n = textLength(p);
  const extra = Math.round(n * (expansion(n) - 1));
  const fill = FILLER.repeat(Math.ceil(extra / FILLER.length) + 1).slice(0, extra);
  return tidy([
    OPEN,
    ...mapText(p, (s) => accent(s, letters)),
    accent(fill, letters) + (tag ? ` ~${accent(tag, { n: 1 })}` : "") + CLOSE,
  ]);
}

const graphemes = new Intl.Segmenter("und", { granularity: "grapheme" });
const reversed = (s: string) =>
  [...graphemes.segment(s)]
    .map((g) => g.segment)
    .reverse()
    .join("");

/** PL-2: each word cut to ⌈n/2⌉ letters, at least one. */
const short = (s: string) =>
  s.replace(/\p{L}[\p{L}\p{M}]*/gu, (w) => {
    const g = [...graphemes.segment(w)].map((x) => x.segment);
    return g.slice(0, Math.max(1, Math.ceil(g.length / 2))).join("");
  });

/** Arabic's plural categories in CLDR's order, `*` last (other). */
const AR_PLURALS = ["zero", "one", "two", "few", "many"] as const;

const isPlural = (m: Model.SelectMessage) => {
  if (m.selectors.length !== 1) return false;
  const name = m.selectors[0]?.name;
  const decl = m.declarations.find((d) => d.name === name);
  const fn = decl?.value.functionRef;
  return (
    !!fn && (fn.name === "number" || fn.name === "integer") && fn.options?.select === undefined
  );
};

/** PL-1 on a plural: Arabic's six categories, each from the source variant of that key or its catch-all, tagged. */
function arabicVariants(m: Model.SelectMessage): Model.Variant[] {
  const catchall = m.variants.find((v) => v.keys[0]?.type === "*");
  const keyed = (k: string) =>
    m.variants.find((v) => v.keys[0]?.type === "literal" && v.keys[0].value === k);
  const exact = m.variants.filter(
    (v) =>
      v.keys[0]?.type === "literal" && !(AR_PLURALS as readonly string[]).includes(v.keys[0].value),
  );
  const pick = (k: string) => (keyed(k) ?? catchall)?.value ?? [];
  return [
    ...exact.map((v) => ({
      keys: v.keys,
      value: longPattern(v.value, (v.keys[0] as Model.Literal).value),
    })),
    ...AR_PLURALS.map((k) => ({
      keys: [{ type: "literal", value: k } as Model.Literal],
      value: longPattern(pick(k), k),
    })),
    {
      keys: [{ type: "*" } as Model.CatchallKey],
      value: longPattern(catchall?.value ?? [], "other"),
    },
  ];
}

const transform = (m: Model.Message, f: (p: Model.Pattern) => Model.Pattern): Model.Message =>
  m.type === "message"
    ? { ...m, pattern: f(m.pattern) }
    : { ...m, variants: m.variants.map((v) => ({ ...v, value: f(v.value) })) };

/** The MF2 source of one message under a pseudo-locale (PL-1 en-XA, PL-2 en-XS, PL-3 ar-XB). */
export function pseudoMessage(locale: Pseudo, source: string): string {
  const m = parseMessage(source);
  if (locale === "en-XA")
    return stringifyMessage(
      m.type === "select" && isPlural(m)
        ? { ...m, variants: arabicVariants(m) }
        : transform(m, (p) => longPattern(p)),
    );
  const f = locale === "en-XS" ? short : reversed;
  return stringifyMessage(transform(m, (p) => mapText(p, f)));
}

/** A pseudo-locale's catalog of MF2 sources, from the `en` one. */
export const pseudoCatalog = (
  locale: Pseudo,
  catalog: Readonly<Record<string, string>>,
): Record<string, string> =>
  Object.fromEntries(Object.entries(catalog).map(([k, v]) => [k, pseudoMessage(locale, v)]));

/**
 * The text a PL-1 bracket holds, back in plain Latin (H-22: the key is named by inverting the generator): marks and
 * the filler dropped, letters unaccented. Deterministic, so the same text names the same key.
 */
export function unpseudo(marked: string): string {
  const plain = [...marked.normalize("NFD").replace(/[̀-ͯ]/g, "")]
    .map((c) => UNACCENT.get(c.normalize("NFC")) ?? c)
    .join("")
    .replace(/[⁅⁆]/g, "")
    .replace(/ ~\w+$/, "");
  for (let i = 0; i < plain.length; i++)
    if (FILLER.startsWith(plain.slice(i))) return plain.slice(0, i);
  return plain;
}

type Band = "1-10" | "11-20" | "21-30" | "31-70" | "71+";
const bandOf = (n: number): Band =>
  n <= 10 ? "1-10" : n <= 20 ? "11-20" : n <= 30 ? "21-30" : n <= 70 ? "31-70" : "71+";
/** Scripts written without spaces between words (UAX #14: ja, zh-Hans and th break by dictionary or by character). */
const UNSPACED = new Set<Script>(["ja", "zh-Hans", "th"]);
/** CJK text takes about half the characters of the English source. */
const HALF = new Set<Script>(["ja", "zh-Hans", "ko"]);

/** One text part as its script's sample: its band's filler, at the length the script gives, cut by grapheme. */
function sampleText(script: Script, s: string): string {
  const n = [...s].length;
  if (!/\p{L}/u.test(s)) return UNSPACED.has(script) ? s.replace(/[ 　]/g, "") : s;
  const source = (corpus as Record<Script, { bands: Record<Band, string> }>)[script].bands[
    bandOf(n)
  ];
  const g = [...graphemes.segment(source)].map((x) => x.segment);
  const want = Math.max(1, HALF.has(script) ? Math.ceil(n / 2) : n);
  const body = Array.from({ length: want }, (_, i) => g[i % g.length]).join("");
  if (UNSPACED.has(script)) return body.replace(/[ 　]/g, "");
  const lead = /^\s*/.exec(s)?.[0] ?? "";
  const trail = /\s*$/.exec(s)?.[0] ?? "";
  return lead + body.trim() + trail;
}

/** The MF2 source of one message as a real-script sample (H-18), deterministic. */
export function sampleMessage(script: Script, source: string): string {
  return stringifyMessage(
    transform(parseMessage(source), (p) => mapText(p, (s) => sampleText(script, s))),
  );
}

/** A real script's catalog of MF2 sources, from the `en` one. */
export const sampleCatalog = (
  script: Script,
  catalog: Readonly<Record<string, string>>,
): Record<string, string> =>
  Object.fromEntries(Object.entries(catalog).map(([k, v]) => [k, sampleMessage(script, v)]));
