/**
 * The interface's messages (docs/plans/2026-11-29-i18n1a-core.md §1): MessageFormat 2 catalogs compiled at build
 * (`?mf2`, src/build/mf2Catalogs.ts), the active one imported alone at start (rule I-6), each message's formatter
 * built on first use and kept.
 */
import type { MessageFormat } from "messageformat";
import { type Args, asText, type Compiled, directionOf, formatter } from "./format";
import { numberFormat } from "./intl";
import { type Locale, lang } from "./locale";

export type { Locale };

/** A message key of the source catalog (src/i18n/messages.d.ts, generated, rule I-4). */
export type MessageKey = keyof InkwellMessageArgs;
/** The arguments a key takes: none, or its object, each argument required. */
export type ArgsOf<K extends MessageKey> = K extends unknown
  ? InkwellMessageArgs[K] extends undefined
    ? []
    : [InkwellMessageArgs[K]]
  : never;
export { lang };

const LOADERS: Readonly<Record<Locale, () => Promise<{ default: Record<string, Compiled> }>>> = {
  fr: () => import("./fr.json?mf2"),
  en: () => import("./en.json?mf2"),
};

interface Catalog {
  readonly messages: Readonly<Record<string, Compiled>>;
  readonly dir: "ltr" | "rtl";
  readonly formatters: Map<string, MessageFormat<"string" | "number">>;
}
const catalogs = new Map<Locale, Catalog>();
const loading = new Map<Locale, Promise<void>>();

/** Loads a language's catalog once (the start loads the active one; tests and I18N1-b's switch, another). */
export function loadLocale(locale: Locale): Promise<void> {
  let p = loading.get(locale);
  if (!p) {
    p = LOADERS[locale]().then((m) => installCatalog(locale, m.default));
    loading.set(locale, p);
  }
  return p;
}

/** Puts a compiled catalog in force for a language (loadLocale; tests; I18N1-d's extension catalogs). */
export function installCatalog(locale: Locale, messages: Readonly<Record<string, Compiled>>): void {
  catalogs.set(locale, { messages, dir: directionOf(locale), formatters: new Map() });
}

/** The languages whose catalog is in memory (rule I-6). */
export const loadedLocales = (): Locale[] => [...catalogs.keys()];

/** The active catalog; main.ts and the restart page await it before showing a text. */
export const ready: Promise<void> = loadLocale(lang);

// A text read before its catalog, a key no catalog holds, a missing argument (a type error, messages.d.ts): defects,
// thrown in development and tests; in production logged, never thrown (the key, or MF2's fallback `{$name}`, shows).
const DEV = import.meta.env.MODE !== "production";
const onError = DEV
  ? (e: unknown) => {
      throw e;
    }
  : (e: unknown) => console.warn("i18n:", e);

function defect(message: string, key: string): string {
  if (DEV) throw new Error(`i18n: ${message}`);
  console.warn(`i18n: ${message}`);
  return key;
}

function format(locale: Locale, key: string, args: Args | undefined): string {
  let c = catalogs.get(locale);
  if (!c) return defect(`« ${key} » read before the ${locale} catalog is loaded`, key);
  let where = locale;
  let m = c.messages[key];
  // As before I18N1-a: a key the active catalog lacks reads the French source, when it is loaded.
  const source = catalogs.get("fr");
  if (m === undefined && source && locale !== "fr") {
    c = source;
    where = "fr";
    m = c.messages[key];
  }
  if (m === undefined) return defect(`no message « ${key} » in ${locale}`, key);
  if (typeof m === "string") return m;
  let f = c.formatters.get(key);
  if (!f) {
    f = formatter(where, m, c.dir);
    c.formatters.set(key, f);
  }
  return f.format(asText(args), onError);
}

/** The message for key, its arguments filled in. */
export function t<K extends MessageKey>(key: K, ...[args]: ArgsOf<K>): string {
  return format(lang, key, args);
}

/** The message for key in a given, loaded language. */
export function textIn<K extends MessageKey>(
  language: Locale,
  key: K,
  ...[args]: ArgsOf<K>
): string {
  return format(language, key, args);
}

/** A text of this many characters, as the "Mo" a message shows (1 Mo = 2^20 characters). */
export function megabytesOf(chars: number): string {
  return numberFormat(lang, { maximumFractionDigits: 1 }).format(chars / 2 ** 20);
}
