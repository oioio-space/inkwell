// I18N1-a's rule tests (docs/plans/2026-11-29-i18n1a-core.md §2), one per rule, each the target of its mutant (§4).
import { readFileSync } from "node:fs";
import { MessageFormat, parseMessage } from "messageformat";
import { describe, expect, it, vi } from "vitest";
import { catalogModule, compileCatalog } from "../build/mf2Catalogs";
import { messageTypes, variables } from "../build/mf2Types";
import { count } from "../ui/shell/count";
import en from "./en.json";
import { asText, formatter } from "./format";
import fr from "./fr.json";
import { t, textIn } from "./index";
import plurals from "./testdata/plurals.json";

const [LRE, RLE, PDF, LRO, RLO] = [0x202a, 0x202b, 0x202c, 0x202d, 0x202e].map((c) =>
  String.fromCharCode(c),
);
const [RLI, FSI, PDI, RLM] = [0x2067, 0x2068, 0x2069, 0x200f].map((c) => String.fromCharCode(c));
const plain = (s: string) => s.replace(/\s/gu, " ");
const sources: Record<string, Record<string, string>> = { fr, en };

describe("I18N1a catalog core", () => {
  it("I18N1a I-1 a catalog compiles at build, and a malformed message fails the build with its key", () => {
    const ok = compileCatalog(
      {
        a: "Texte \\{seul\\}",
        b: "Ouvrir {$name}",
        c: ".input {$n :number}\n.match $n\none {{un}}\n* {{plus}}",
      },
      "fr.json",
    );
    expect(ok.a).toBe("Texte {seul}");
    expect(typeof ok.b).toBe("object");
    expect(catalogModule(ok).startsWith("export default JSON.parse(")).toBe(true);
    expect(
      JSON.parse(JSON.parse(catalogModule(ok).slice("export default JSON.parse(".length, -2))),
    ).toEqual(ok);
    // A syntax error, then two errors only `validate` reports: a `.match` without `*`, a duplicate `.input`.
    for (const [key, text] of [
      ["k.syntax", "Ouvrir {$name"],
      ["k.fallback", ".input {$n :number}\n.match $n\none {{un}}"],
      ["k.twice", ".input {$n :number}\n.input {$n :number}\n{{{$n}}}"],
    ] as const) {
      expect(() => compileCatalog({ fine: "ok", [key]: text }, "fr.json")).toThrow(
        `fr.json: message « ${key} »`,
      );
    }
  });

  it("I18N1a I-2 every catalog has the same keys and variables, valid MF2, and plural keys from its locale's CLDR categories", () => {
    expect(Object.keys(en).sort()).toEqual(Object.keys(fr).sort());
    const problems: string[] = [];
    for (const [locale, catalog] of Object.entries(sources)) {
      compileCatalog(catalog, `${locale}.json`);
      const categories = new Set<string>(
        new Intl.PluralRules(locale).resolvedOptions().pluralCategories,
      );
      for (const [key, text] of Object.entries(catalog)) {
        if (/\p{Bidi_Control}/u.test(text)) problems.push(`${locale} ${key}: a bidi control`);
        const m = parseMessage(text);
        const mine = [...variables(m)].sort();
        const theirs = [...variables(parseMessage(fr[key as keyof typeof fr]))].sort();
        if (JSON.stringify(mine) !== JSON.stringify(theirs))
          problems.push(`${locale} ${key}: variables differ from fr`);
        if (m.type !== "select") continue;
        const fns = m.selectors.map((s) => {
          const d = m.declarations.find((x) => x.name === s.name);
          return d?.type === "input" ? d.value.functionRef?.name : undefined;
        });
        if (fns.some((f) => f !== "number" && f !== "string"))
          problems.push(`${locale} ${key}: .match on ${fns}`);
        // `validate` (compileCatalog above) already requires the `*` variant.
        for (const v of m.variants) {
          v.keys.forEach((k, i) => {
            if (k.type === "*" || fns[i] !== "number") return;
            if (!categories.has(k.value) && !/^-?\d+(\.\d+)?$/.test(k.value)) {
              problems.push(`${locale} ${key}: « ${k.value} » is not a ${locale} plural category`);
            }
          });
        }
      }
    }
    expect(problems).toEqual([]);
  });

  it("I18N1a I-3 plural selection follows the CLDR 48 samples of ar, pl, ru, fr, en and ja", () => {
    const message = parseMessage(
      ".input {$n :number}\n.match $n\nzero {{zero}}\none {{one}}\ntwo {{two}}\nfew {{few}}\nmany {{many}}\n* {{other}}",
    );
    const wrong: string[] = [];
    for (const locale of ["ar", "pl", "ru", "fr", "en", "ja"] as const) {
      const f = formatter(locale, message);
      for (const [category, samples] of Object.entries(plurals[locale])) {
        for (const n of samples) {
          const got = f.format({ n: String(n) });
          if (got !== category) wrong.push(`${locale} ${n}: ${got}, CLDR ${category}`);
        }
      }
    }
    expect(wrong).toEqual([]);
  });

  it("I18N1a I-4 messages.ts is generated from the source catalog, keys and arguments typed", () => {
    const committed = readFileSync("src/i18n/messages.d.ts", "utf8");
    expect(messageTypes(fr), "run `node scripts/i18n-types.mjs` in frontend/").toBe(committed);
    expect(committed).toContain('"people.count": { count: number };');
    expect(committed).toContain(
      '"history.counter": { shown: string | number; total: string | number };',
    );
    // Never called: svelte-check reads these lines (an unused @ts-expect-error is an error).
    const typeErrors = () => {
      // @ts-expect-error an unknown key
      t("no.such.key");
      // @ts-expect-error a missing argument
      t("people.count");
      // @ts-expect-error a missing argument in the object
      t("history.counter", { shown: 1 });
      // @ts-expect-error an unknown argument
      t("people.count", { count: 1, name: "x" });
      // @ts-expect-error a text where the message says :number
      t("people.count", { count: "1" });
      // @ts-expect-error arguments for a key that takes none
      t("palette.none", { count: 1 });
    };
    expect(typeof typeErrors).toBe("function");
  });

  it("I18N1a I-5 a number is formatted only where its message says :number", () => {
    expect(asText({ a: 1e6, b: 1.5, c: "x" })).toEqual({ a: "1000000", b: "1.5", c: "x" });
    expect(t("history.counter", { shown: 1e6, total: 1.5 })).toBe("1000000 sur 1.5");
    expect(plain(t("people.count", { count: 1e6 }))).toBe("1 000 000 personnes");
    expect(plain(textIn("en", "people.count", { count: 1.5 }))).toBe("1.5 people");
  });

  it("I18N1a I-6 the start loads the active catalog alone, another only when asked", async () => {
    for (const [language, active, other] of [
      ["fr-FR", "fr", "en"],
      ["en-US", "en", "fr"],
    ] as const) {
      vi.resetModules();
      Object.defineProperty(navigator, "language", { value: language, configurable: true });
      const i18n = await import("./index");
      expect(() => i18n.t("palette.none"), "t() before the catalog").toThrow("before the");
      await i18n.ready;
      expect(i18n.loadedLocales()).toEqual([active]);
      expect(i18n.t("palette.none")).toBe(active === "fr" ? "Aucune commande" : "No command");
      expect(() => i18n.textIn(other, "palette.none")).toThrow("before the");
      await i18n.loadLocale(other);
      expect(i18n.loadedLocales().sort()).toEqual(["en", "fr"]);
    }
    Object.defineProperty(navigator, "language", { value: "fr-FR", configurable: true });
    vi.resetModules();
  });

  it("I18N1a I-7 a value is isolated when the interface is right-to-left or the value can reorder the sentence, with FSI", () => {
    const m = parseMessage("Ouvrir {$f} ici");
    const ltr = formatter("fr", m);
    expect(ltr.format({ f: "main.typ" })).toBe("Ouvrir main.typ ici");
    expect(ltr.format({ f: "ملف.typ" })).toBe(`Ouvrir ${FSI}ملف.typ${PDI} ici`);
    // UAX #9 BD9 (review major 1): embeddings and overrides (U+202A..E), an unmatched PDI and an unclosed
    // initiator are removed: a value's own PDI would close our isolate, its RLO then reverse « ici ».
    expect(ltr.format({ f: `a${PDI}${RLO}b` })).toBe("Ouvrir ab ici");
    expect(ltr.format({ f: `ملف${PDI}${RLO}` })).toBe(`Ouvrir ${FSI}ملف${PDI} ici`);
    expect(ltr.format({ f: `${LRE}a${PDF}${RLE}b${LRO}c${RLO}d` })).toBe("Ouvrir abcd ici");
    expect(ltr.format({ f: `a${FSI}b` })).toBe("Ouvrir ab ici");
    // Balanced isolates are kept (safe under BD9), and a value holding one is isolated itself.
    expect(ltr.format({ f: `a${FSI}b${PDI}c` })).toBe(`Ouvrir ${FSI}a${FSI}b${PDI}c${PDI} ici`);
    expect(ltr.format({ f: `${RLI}x${PDI}${PDI}` })).toBe(`Ouvrir ${FSI}${RLI}x${PDI}${PDI} ici`);
    // A right-to-left mark is a strong right-to-left character: the value is isolated, its mark kept.
    expect(ltr.format({ f: `a${RLM}b` })).toBe(`Ouvrir ${FSI}a${RLM}b${PDI} ici`);
    // A list built from t() (openRequests' names, the history's summary): each inner isolate survives, so an
    // Arabic first name does not reverse the names after it.
    const names = [
      t("open.summary.name", { name: "ملف" }),
      t("open.summary.name", { name: "notes.md" }),
    ].join(", ");
    expect(names).toBe(`« ${FSI}ملف${PDI} », « notes.md »`);
    expect(ltr.format({ f: names })).toBe(
      `Ouvrir ${FSI}« ${FSI}ملف${PDI} », « notes.md »${PDI} ici`,
    );
    // A right-to-left interface isolates every value, Latin included, always with FSI (U+2068), never LRI or RLI.
    const rtl = formatter("fr", m, "rtl");
    expect(rtl.format({ f: "main.typ" })).toBe(`Ouvrir ${FSI}main.typ${PDI} ici`);
    expect(rtl.format({ f: "ملف" })).toBe(`Ouvrir ${FSI}ملف${PDI} ici`);
    expect(rtl.format({ f: `a${PDI}${RLO}b` })).toBe(`Ouvrir ${FSI}ab${PDI} ici`);
    // Through t(): today's text for a Latin name, an isolated Arabic one.
    expect(t("open.fail.failed", { name: "notes.md" })).toBe("« notes.md » n'a pas pu s'ouvrir");
    expect(t("open.fail.failed", { name: "ملف" })).toBe(`« ${FSI}ملف${PDI} » n'a pas pu s'ouvrir`);
  });

  it("I18N1a I-8 counts are plural messages, the same in French and English as before", () => {
    expect([0, 1, 2, 1.5, 1e6].map((n) => plain(count(n, "mot")))).toEqual([
      "0 mot",
      "1 mot",
      "2 mots",
      "1,5 mot",
      "1 000 000 mots",
    ]);
    expect(count(2, "caractère")).toBe("2 caractères");
    const english = (n: number) => textIn("en", "count.mot", { count: n });
    expect([0, 1, 2, 1.5, 1e6].map(english)).toEqual([
      "0 words",
      "1 word",
      "2 words",
      "1.5 words",
      "1,000,000 words",
    ]);
    // Declared: CLDR's « one » for -1 (the old count() tested n === 1).
    expect(english(-1)).toBe("-1 word");
  });

  it("I18N1a I-10 formatters come from intl.ts, per locale, built on first use", async () => {
    vi.resetModules();
    const made = vi.spyOn(Intl, "NumberFormat");
    const intl = await import("./intl");
    expect(made, "nothing built when the module loads").not.toHaveBeenCalled();
    const fr1 = intl.numberFormat("fr");
    expect(intl.numberFormat("fr")).toBe(fr1);
    expect(made).toHaveBeenCalledTimes(1);
    const en1 = intl.numberFormat("en");
    expect(en1).not.toBe(fr1);
    expect([fr1.format(1.5), en1.format(1.5)]).toEqual(["1,5", "1.5"]);
    expect(intl.numberFormat("fr", { maximumFractionDigits: 0 })).not.toBe(fr1);
    expect(intl.dateTimeFormat("en", { weekday: "long" })).toBe(
      intl.dateTimeFormat("en", { weekday: "long" }),
    );
    made.mockRestore();
    vi.resetModules();
  });

  // The blind code review's fixes (gates/I18N1a/SIMPLIFY.md, « Code review »), each with its own test.
  it("I18N1a :number formats through intl.ts's cached formatters, never a new Intl object per call", () => {
    count(3, "mot");
    textIn("en", "count.mot", { count: 3 });
    const numbers = vi.spyOn(Intl, "NumberFormat");
    const plurals = vi.spyOn(Intl, "PluralRules");
    for (let i = 0; i < 1000; i++) count(i, "mot");
    expect(numbers, "no NumberFormat built per call").not.toHaveBeenCalled();
    expect(plurals, "no PluralRules built per call").not.toHaveBeenCalled();
    numbers.mockRestore();
    plurals.mockRestore();
    // Paired and interleaved against the library's own :number on the same message (25 µs against 2.6 µs at rest,
    // review): a ratio, so a loaded machine slows both sides alike (an absolute bound failed under the full run).
    const message = parseMessage(
      ".input {$count :number}\n.match $count\none {{{$count} mot}}\n* {{{$count} mots}}",
    );
    const library = new MessageFormat("fr", message);
    const cached = formatter("fr", message);
    const time = (f: { format(a: Record<string, string>): string }) => {
      const start = performance.now();
      for (let i = 0; i < 1000; i++) f.format({ count: String(i) });
      return performance.now() - start;
    };
    const ratios: number[] = [];
    for (let round = 0; round < 9; round++) {
      const [a, b] =
        round % 2 ? [time(cached), time(library)] : [time(library), time(cached)].reverse();
      ratios.push((a ?? 0) / (b ?? 1));
    }
    ratios.sort((x, y) => x - y);
    expect(ratios[4], "median time of the cached :number over the library's").toBeLessThan(1 / 3);
    expect(plain(count(1234.5, "mot"))).toBe("1 234,5 mots");
  });

  it("I18N1a a key the active catalog lacks falls back to French, and production never throws", async () => {
    vi.resetModules();
    Object.defineProperty(navigator, "language", { value: "en-US", configurable: true });
    let i18n = await import("./index");
    await Promise.all([i18n.ready, i18n.loadLocale("fr")]);
    i18n.installCatalog("en", {});
    expect(i18n.t("palette.none")).toBe("Aucune commande");
    expect(() => i18n.textIn("en", "people.count", { count: 2 })).not.toThrow();
    // In production nothing throws: before the catalog, a missing key, a missing argument.
    vi.stubEnv("MODE", "production");
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.resetModules();
    i18n = await import("./index");
    expect(i18n.t("palette.none")).toBe("palette.none");
    await i18n.ready;
    i18n.installCatalog("en", {});
    expect(i18n.t("palette.none")).toBe("palette.none");
    expect(warn).toHaveBeenCalled();
    warn.mockRestore();
    vi.unstubAllEnvs();
    Object.defineProperty(navigator, "language", { value: "fr-FR", configurable: true });
    vi.resetModules();
  });

  it("I18N1a messageTypes reads the variables of .local declarations and of function options", () => {
    const source =
      ".local $a = {$n :number}\n.input {$c :number}\n{{{$a} {$x :number minimumFractionDigits=$d}}}";
    expect(messageTypes({ k: source })).toContain(
      '"k": { c: number; d: string | number; n: string | number; x: string | number };',
    );
  });
});
