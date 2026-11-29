/**
 * The interface's messages (docs/plans/2026-11-29-i18n1a-core.md §1): MessageFormat 2 catalogs compiled at build
 * (`?mf2`, src/build/mf2Catalogs.ts), the active one imported alone at start (rule I-6), each message's formatter
 * built on first use and kept. The language is Go's answer, from the page (i18n/locale.ts), and changes live
 * (docs/plans/2026-11-29-i18n1b-language.md, rule L-7).
 */
import type { MessageFormat } from "messageformat";
import { type Args, asText, type Compiled, directionOf, formatter } from "./format";
import { numberFormat } from "./intl";
import { type Answer, answer, type Locale, setAnswer } from "./locale";

export { uiLocale } from "./locale";
export type { Answer, Locale };

/** A message key of the source catalog (src/i18n/messages.d.ts, generated, rule I-4). */
export type MessageKey = keyof InkwellMessageArgs;
/** The arguments a key takes: none, or its object, each argument required. */
export type ArgsOf<K extends MessageKey> = K extends unknown
  ? InkwellMessageArgs[K] extends undefined
    ? []
    : [InkwellMessageArgs[K]]
  : never;

type Loader = () => Promise<{ default: Record<string, Compiled> }>;
/** Every catalog of this folder, found by file (rule L-4): adding a language needs no code. */
const LOADERS: Readonly<Record<Locale, Loader>> = Object.fromEntries(
  Object.entries(import.meta.glob("./*.json", { query: "?mf2" })).map(([path, load]) => [
    path.slice(2, -".json".length),
    load as Loader,
  ]),
);

/** The tags of the catalogs built into the application (rule L-4). */
export const catalogLocales = (): Locale[] => Object.keys(LOADERS).sort();

interface Catalog {
  readonly messages: Readonly<Record<string, Compiled>>;
  readonly dir: "ltr" | "rtl";
  readonly formatters: Map<string, MessageFormat<"string" | "number">>;
}
const catalogs = new Map<Locale, Catalog>();
const loading = new Map<Locale, Promise<void>>();

/** Loads a language's catalog once (the start loads the active one; a change of language, another). */
export function loadLocale(locale: Locale): Promise<void> {
  let p = loading.get(locale);
  if (!p) {
    const load = LOADERS[locale];
    p = (
      load
        ? load().then((m) => installCatalog(locale, m.default))
        : Promise.reject(new Error(`i18n: no catalog ${locale}`))
    ).catch((e: unknown) => {
      loading.delete(locale); // the next asking tries again
      throw e;
    });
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

/** The catalog an answer is written with: the first of its chain that the application has (rule L-3). */
const catalogOf = (a: Answer): Locale => a.chain.find((l) => l in LOADERS) ?? "en";

/** The catalog of the language in force: what textIn() and the palette read for the interface's labels. */
export const catalogLocale = (): Locale => catalogOf(answer());

/** The active catalog; main.ts and the restart page await it before showing a text. */
export const ready: Promise<void> = loadLocale(catalogOf(answer()));

const changes: ((a: Answer) => void)[] = [];
let requested = 0; // each switch's turn
let applied = 0; // the turn of the answer in force
let version = -1; // Go's version of the answer in force, -1 before any

/** Whether a is older than the answer in force: Go raised its version for a later choice. */
const older = (a: Answer) => a.version !== undefined && a.version < version;

/**
 * Puts Go's new answer in force (rule L-7): its catalog loaded, then the language, `lang` and `dir` of the root, and
 * every listener told (texts written outside templates). An answer older than the one in force (Go's version) is
 * ignored, from the event or from the chooser's own call; a load that ends after a newer switch was applied is not
 * applied: a switch to A then B ends in B, whichever catalog arrives first. A load that fails changes nothing and
 * cancels no other switch.
 */
export async function switchLanguage(a: Answer, doc: Document = document): Promise<void> {
  if (older(a)) return;
  const mine = ++requested;
  await loadLocale(catalogOf(a));
  if (mine < applied || older(a)) return;
  applied = mine;
  if (a.version !== undefined) version = a.version;
  setAnswer({ lang: a.lang, dir: a.dir, chain: [...a.chain] });
  doc.documentElement.lang = a.lang;
  doc.documentElement.dir = a.dir;
  for (const f of changes) f(a);
}

/** Calls f after every change of language (the texts the code writes itself: titles, CodeMirror's labels…). */
export function onLanguageChange(f: (a: Answer) => void): () => void {
  changes.push(f);
  return () => {
    const i = changes.indexOf(f);
    if (i >= 0) changes.splice(i, 1);
  };
}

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

/** Whether key is a message of the active catalog (a code Go sends, for instance). */
export function hasMessage(key: string): boolean {
  return catalogs.get(catalogOf(answer()))?.messages[key] !== undefined;
}

function format(
  locale: Locale,
  chain: readonly Locale[],
  key: string,
  args: Args | undefined,
): string {
  if (!catalogs.get(locale))
    return defect(`« ${key} » read before the ${locale} catalog is loaded`, key);
  // A key the catalog lacks reads the next loaded catalog of the chain (rule L-3; only extension catalogs lack one).
  for (const where of [locale, ...chain]) {
    const c = catalogs.get(where);
    const m = c?.messages[key];
    if (c === undefined || m === undefined) continue;
    if (typeof m === "string") return m;
    let f = c.formatters.get(key);
    if (!f) {
      f = formatter(where, m, c.dir);
      c.formatters.set(key, f);
    }
    return f.format(asText(args), onError);
  }
  return defect(`no message « ${key} » in ${locale}`, key);
}

/** The message for key, its arguments filled in, in the language in force. */
export function t<K extends MessageKey>(key: K, ...[args]: ArgsOf<K>): string {
  const a = answer();
  return format(catalogOf(a), a.chain, key, args);
}

/** The message for key in a given, loaded language. */
export function textIn<K extends MessageKey>(
  language: Locale,
  key: K,
  ...[args]: ArgsOf<K>
): string {
  return format(language, [language, "en", "fr"], key, args);
}

/** A text of this many characters, as the "Mo" a message shows (1 Mo = 2^20 characters). */
export function megabytesOf(chars: number): string {
  return numberFormat(answer().lang, { maximumFractionDigits: 1 }).format(chars / 2 ** 20);
}
