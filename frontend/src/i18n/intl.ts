/**
 * The `Intl` formatters of the interface (rule I-10, IL-12): built on first use, one per locale and options, never
 * bound to a locale when a module loads, so a change of language (I18N1-b) gets new ones.
 */
import { uiLocale } from "./locale";

const cache = new Map<string, unknown>();

function cached<T>(kind: string, locale: string, options: object, make: () => T): T {
  const key = `${kind}\u0000${locale}\u0000${JSON.stringify(options)}`;
  let f = cache.get(key) as T | undefined;
  if (f === undefined) {
    f = make();
    cache.set(key, f);
  }
  return f;
}

/** The interface's locale, read at use (Go's answer, I18N1-b rule L-7). */
export { uiLocale };

export const numberFormat = (locale: string, options: Intl.NumberFormatOptions = {}) =>
  cached("number", locale, options, () => new Intl.NumberFormat(locale, options));
export const pluralRules = (locale: string, options: Intl.PluralRulesOptions = {}) =>
  cached("plural", locale, options, () => new Intl.PluralRules(locale, options));
export const dateTimeFormat = (locale: string, options: Intl.DateTimeFormatOptions = {}) =>
  cached("date", locale, options, () => new Intl.DateTimeFormat(locale, options));
export const listFormat = (locale: string, options: Intl.ListFormatOptions = {}) =>
  cached("list", locale, options, () => new Intl.ListFormat(locale, options));
export const collator = (locale: string, options: Intl.CollatorOptions = {}) =>
  cached("collator", locale, options, () => new Intl.Collator(locale, options));

/** A clock time (« 10:42 ») in the interface's locale, as « Visible jusqu'à » and the ask deadlines show it. */
export const clockTime = (at: number | string | Date): string =>
  dateTimeFormat(uiLocale(), { hour: "2-digit", minute: "2-digit" }).format(new Date(at));
