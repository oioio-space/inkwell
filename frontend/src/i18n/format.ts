/**
 * One message formatted with `messageformat` (docs/plans/2026-11-29-i18n1a-core.md §1): its arguments as text
 * (rule I-5) and every inserted string through `isolatingString` (rule I-7).
 */
import {
  MessageFormat,
  type MessageFormatOptions,
  MessageFunctionError,
  type Model,
} from "messageformat";
import { numberFormat, pluralRules } from "./intl";

/** An MF2 function (messageformat exports its type only under `messageformat/functions`, which N-15 keeps out). */
type MessageFunction = NonNullable<MessageFormatOptions<"string" | "number">["functions"]>[string];

/** A compiled message: its MF2 data model, or its text when it has no placeholder (mf2Catalogs). */
export type Compiled = string | Model.Message;

/** Arguments as callers pass them; each reaches the message as its text. */
export type Args = Readonly<Record<string, string | number>>;

/** Embeddings and overrides (LRE, RLE, PDF, LRO, RLO): never kept in a value, even balanced (UAX #9 BD9). */
const EMBEDDINGS = /[\u202A-\u202E]/g;
/**
 * Where Unicode's default Bidi_Class is R, AL or AN (DerivedBidiClass.txt), and the right-to-left mark: what can
 * reorder a left-to-right line.
 */
const RIGHT_TO_LEFT =
  /[\u0590-\u08FF\u200F\uFB1D-\uFDFF\uFE70-\uFEFF\u{10800}-\u{10FFF}\u{1E800}-\u{1EFFF}]/u;

/**
 * Rule I-7, UAX #9 BD9: a value's embeddings and overrides are removed, and so are its unmatched PDIs and unclosed
 * isolate initiators, which would close or leak out of the isolate around it. Balanced FSI, LRI and RLI…PDI pairs
 * are kept (a list built from t(), whose names are isolated already); `paired` says the value holds one.
 */
export function balanced(value: string): { text: string; paired: boolean } {
  const s = value.replace(EMBEDDINGS, "");
  const open: number[] = [];
  const drop = new Set<number>();
  let paired = false;
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i);
    if (c >= 0x2066 && c <= 0x2068) open.push(i);
    else if (c === 0x2069) {
      if (open.pop() === undefined) drop.add(i);
      else paired = true;
    }
  }
  for (const i of open) drop.add(i);
  if (drop.size === 0) return { text: s, paired };
  let text = "";
  for (let i = 0; i < s.length; i++) if (!drop.has(i)) text += s[i];
  return { text, paired };
}

/**
 * Rule I-7: a value is cleaned (`balanced`); it is left-to-right, so not isolated, only in a left-to-right
 * interface, without a right-to-left code point and without isolates of its own. Otherwise its direction stays
 * `auto` and the library isolates it with FSI…PDI.
 */
export const isolatingString =
  (dir: "ltr" | "rtl"): MessageFunction =>
  (ctx, _options, operand) => {
    // MF2's `:string` (messageformat's lib/functions/string.js), its text cleaned and its direction known.
    const { text, paired } = balanced(String(operand ?? ""));
    const own = dir === "ltr" && !paired && !RIGHT_TO_LEFT.test(text) ? "ltr" : (ctx.dir ?? "auto");
    const selected = text.normalize();
    const locale = ctx.locales[0] ?? "";
    return {
      type: "string",
      dir: own,
      selectKey: (keys) => (keys.has(selected) ? selected : null),
      toParts: () => [
        own === "ltr" || own === "rtl"
          ? { type: "string", dir: own, locale, value: text }
          : { type: "string", locale, value: text },
      ],
      toString: () => text,
      valueOf: () => text,
    };
  };

const DIGIT_OPTIONS = new Set([
  "minimumIntegerDigits",
  "minimumFractionDigits",
  "maximumFractionDigits",
  "minimumSignificantDigits",
  "maximumSignificantDigits",
  "roundingIncrement",
]);
const TEXT_OPTIONS = new Set([
  "roundingMode",
  "roundingPriority",
  "select",
  "signDisplay",
  "trailingZeroDisplay",
  "useGrouping",
]);
const unwrap = (v: unknown): unknown =>
  v !== null && typeof v === "object" && typeof (v as { valueOf?: unknown }).valueOf === "function"
    ? (v as { valueOf(): unknown }).valueOf()
    : v;

/**
 * MF2's `:number` (messageformat's lib/functions/number.js, the options our messages may use) on intl.ts's cached
 * formatters: the library builds a NumberFormat and a PluralRules on every call (review, 25 µs a count). Its
 * direction is the interface's, so a right-to-left interface isolates a number with FSI as any value (I-7).
 */
export const cachedNumber =
  (dir: "ltr" | "rtl"): MessageFunction =>
  (ctx, exprOptions, operand) => {
    let value = unwrap(operand);
    if (typeof value === "string") {
      try {
        value = JSON.parse(value);
      } catch {
        // not numeric: refused below
      }
    }
    if (typeof value !== "number")
      throw new MessageFunctionError("bad-operand", "Input is not numeric");
    const n = value;
    const options: Record<string, unknown> = {};
    for (const [name, raw] of Object.entries(exprOptions)) {
      const v = String(unwrap(raw));
      if (DIGIT_OPTIONS.has(name) && /^(0|[1-9][0-9]*)$/.test(v)) options[name] = Number(v);
      else if (TEXT_OPTIONS.has(name))
        options[name] = name === "useGrouping" && v === "never" ? false : v;
      else ctx.onError("bad-option", `:number does not take ${name}=${v}`);
    }
    const { select, ...format } = options;
    const locale = ctx.locales[0] ?? "en";
    const nf = numberFormat(locale, format as Intl.NumberFormatOptions);
    const own = dir === "ltr" ? "ltr" : "auto";
    return {
      type: "number",
      dir: own,
      options: { ...options },
      selectKey: (keys) => {
        const exact = String(n);
        if (keys.has(exact)) return exact;
        if (select === "exact") return null;
        const type = select === "ordinal" ? "ordinal" : "cardinal";
        const category = pluralRules(locale, { ...format, type } as Intl.PluralRulesOptions).select(
          n,
        );
        return keys.has(category) ? category : null;
      },
      toParts: () => [
        own === "ltr"
          ? { type: "number", dir: own, locale, parts: nf.formatToParts(n) }
          : { type: "number", locale, parts: nf.formatToParts(n) },
      ],
      toString: () => nf.format(n),
      valueOf: () => n,
    };
  };

/** Rule I-5: every argument as its text, so a number is formatted only where the message says `:number`. */
export function asText(args: Args | undefined): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(args ?? {})) out[k] = String(v);
  return out;
}

/** A locale's writing direction (ECMA-402 `Intl.Locale` text info; left-to-right when the engine does not say). */
export function directionOf(locale: string): "ltr" | "rtl" {
  const l = new Intl.Locale(locale) as Intl.Locale & {
    getTextInfo?: () => { direction?: string };
    textInfo?: { direction?: string };
  };
  return (l.getTextInfo?.() ?? l.textInfo)?.direction === "rtl" ? "rtl" : "ltr";
}

/** A formatter of one message in one locale; `dir` overrides the locale's direction (tests of I-7). */
export function formatter(
  locale: string,
  message: Model.Message,
  dir: "ltr" | "rtl" = directionOf(locale),
): MessageFormat<"string" | "number"> {
  const options: MessageFormatOptions<"string" | "number"> = {
    dir,
    functions: { string: isolatingString(dir), number: cachedNumber(dir) },
  };
  return new MessageFormat(locale, message, options);
}
