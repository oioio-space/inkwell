/**
 * The interface language in force (docs/plans/2026-11-29-i18n1b-language.md): Go negotiates it and writes it into
 * the page (`<html lang dir>` and the `ui-locales` meta, rules L-2, L-6); the webview never negotiates. It changes
 * only through `switchLanguage` (i18n/index.ts), on Go's answer to the person's choice (rule L-7).
 */

/** A language: the BCP 47 tag of a catalog. */
export type Locale = string;

/** The language in force: its tag, its direction and the catalogs a key is looked up in (rule L-3). */
export interface Answer {
  readonly lang: Locale;
  readonly dir: "ltr" | "rtl";
  readonly chain: readonly Locale[];
  /** Go's version of the answer (i18n.State.Version): a window keeps the newest it was told (rule L-7). */
  readonly version?: number;
}

/**
 * What the page says, as Go wrote it. Without Go (the Vite dev server, unit tests) the placeholders stay or the
 * attributes are what the page holds: the chain is then `<html lang>`, its BCP 47 truncations (RFC 4647 §3.4
 * lookup), en, fr.
 */
export function fromPage(doc: Document = document): Answer {
  const root = doc.documentElement;
  const lang = tagOr(root.getAttribute("lang"), "en");
  const listed = (doc.querySelector('meta[name="ui-locales"]')?.getAttribute("content") ?? "")
    .split(/\s+/)
    .filter((t) => tagOr(t, "") !== "");
  const chain = listed.length > 0 ? listed : [...truncations(lang), "en", "fr"];
  return {
    lang,
    dir: root.getAttribute("dir") === "rtl" ? "rtl" : "ltr",
    chain: [...new Set(chain)],
  };
}

/** tag when it is a well-formed BCP 47 tag (Go's answer), else fallback (an unreplaced placeholder). */
function tagOr(tag: string | null, fallback: string): string {
  if (!tag) return fallback;
  try {
    return Intl.getCanonicalLocales(tag)[0] ?? fallback;
  } catch {
    return fallback;
  }
}

/** fr-CA-x → fr-CA-x, fr-CA, fr (RFC 4647 §3.4, without the single-letter subtags before a cut). */
function truncations(tag: string): string[] {
  const parts = tag.split("-");
  const out: string[] = [];
  for (let n = parts.length; n > 0; n--) {
    if (n < parts.length && parts[n - 1]?.length === 1) continue;
    out.push(parts.slice(0, n).join("-"));
  }
  return out;
}

// The Node environment of some unit tests has no page: the default answer then (test-setup.ts sets French).
let current: Answer =
  typeof document === "undefined" ? { lang: "en", dir: "ltr", chain: ["en", "fr"] } : fromPage();
const readers: (() => void)[] = [];

/**
 * Called on every read of the language: a reactive layer (i18n/reactive.svelte.ts) registers here, so a template
 * that reads a text re-renders when the language changes. This module stays free of any framework: the restart page
 * imports it (rule N-15).
 */
export function onLanguageRead(read: () => void): void {
  readers.push(read);
}

/** The language in force (rule L-7: read at use, never kept). */
export function answer(): Answer {
  for (const read of readers) read();
  return current;
}

/** The interface's locale. */
export const uiLocale = (): Locale => answer().lang;

/** Puts an answer in force (i18n/index.ts's `switchLanguage`, once its catalog is loaded). */
export function setAnswer(a: Answer): void {
  current = a;
}
