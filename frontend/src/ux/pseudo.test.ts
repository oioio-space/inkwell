// UX1-0b, rules H-17 and H-18 (docs/plans/2026-11-29-ux10b-i18n-checks.md §2): the pseudo-locales and the
// real-script samples, pure. Written at step 1, red until step 2.
import { MessageFormat, parseMessage } from "messageformat";
import { describe, expect, it } from "vitest";
import { compileCatalog } from "../build/mf2Catalogs";
import en from "../i18n/en.json";
import { expansion, type Pseudo, pseudoMessage, type Script, sampleMessage } from "./pseudo";

const catalog = en as Readonly<Record<string, string>>;
const PLURAL =
  ".input {$count :number}\n.match $count\none {{{$count} person}}\n* {{{$count} people}}";
const PSEUDOS: readonly Pseudo[] = ["en-XA", "en-XS", "ar-XB"];
const SCRIPTS: readonly Script[] = ["ja", "zh-Hans", "ko", "th", "ar", "hi", "tr"];

/** The text parts of a message (every variant's), placeholders left out. */
const textParts = (source: string): string[] => {
  const m = parseMessage(source);
  const patterns = m.type === "message" ? [m.pattern] : m.variants.map((v) => v.value);
  return patterns.flat().filter((p): p is string => typeof p === "string");
};
/** Placeholders, declarations and variant keys: what a generator never touches. */
const skeleton = (source: string): string => {
  const m = parseMessage(source);
  // Text parts are what a generator writes (it may add some, PL-1's brackets): only the rest, in order.
  const pat = (p: readonly unknown[]) =>
    p
      .filter((x) => typeof x !== "string")
      .map((x) => JSON.stringify(x))
      .join("");
  return JSON.stringify(
    m.type === "message"
      ? { d: m.declarations, p: pat(m.pattern) }
      : {
          d: m.declarations,
          s: m.selectors,
          v: m.variants.map((v) => ({ k: v.keys, p: pat(v.value) })),
        },
  );
};
const sample = Object.entries(catalog).slice(0, 200);

describe("UX1-0b H-17 pseudo-locales", () => {
  it("UX1-0b H-17 PL-1 accents, stacks, brackets every message and variant, within its IL-3 band", () => {
    expect([1, 10, 11, 20, 21, 30, 31, 70, 71].map(expansion)).toEqual([
      2, 2, 1.8, 1.8, 1.6, 1.6, 1.4, 1.4, 1.3,
    ]);
    for (const [key, source] of sample) {
      const out = pseudoMessage("en-XA", source);
      for (const part of textParts(out).join("").split("⁆").slice(0, -1))
        expect(part.includes("⁅"), `${key}: every text bracketed`).toBe(true);
      const plain = textParts(source).join("");
      const shown = textParts(out)
        .join("")
        .replace(/[⁅⁆]/g, "")
        .normalize("NFD")
        .replace(/\p{M}/gu, "");
      expect(
        /[A-Za-z]/.test(textParts(out).join("").normalize("NFC")),
        `${key}: no bare ASCII letter`,
      ).toBe(false);
      // A plural grows to Arabic's six variants (its own test): the band is judged on the other messages.
      if (plain.length > 0 && parseMessage(source).type === "message") {
        const ratio = shown.length / plain.length;
        expect(ratio, `${key}: within its band`).toBeGreaterThanOrEqual(
          expansion(plain.length) - 0.15,
        );
        expect(ratio, `${key}: within its band`).toBeLessThanOrEqual(
          expansion(plain.length) + 0.25,
        );
      }
    }
    // One letter in four topped by the stacked marks U+0302 U+0301.
    expect(pseudoMessage("en-XA", "abcdefgh")).toContain("̂́");
  });

  it("UX1-0b H-17 PL-1 expands each plural to Arabic's six categories, each reached under ar rules", () => {
    const out = parseMessage(pseudoMessage("en-XA", PLURAL));
    expect(out.type).toBe("select");
    if (out.type !== "select") return;
    const keys = out.variants.map((v) =>
      v.keys.map((k) => (k.type === "*" ? "*" : k.value)).join(" "),
    );
    expect(keys.sort()).toEqual(["*", "few", "many", "one", "two", "zero"].sort());
    // CLDR's ar samples: 0 zero, 1 one, 2 two, 3 few, 11 many, 100 other; each selects its own tagged variant.
    const mf = new MessageFormat("ar", pseudoMessage("en-XA", PLURAL));
    const shown = [0, 1, 2, 3, 11, 100].map((count) => mf.format({ count }));
    expect(new Set(shown).size, shown.join(" | ")).toBe(6);
  });

  it("UX1-0b H-17 PL-2 halves every word and PL-3 reverses text parts only", () => {
    expect(pseudoMessage("en-XS", "Share document")).toBe("Sha docu");
    expect(pseudoMessage("en-XS", "a I")).toBe("a I");
    const rtl = parseMessage(pseudoMessage("ar-XB", "Share {$name} now"));
    expect(rtl.type === "message" && rtl.pattern[0]).toBe(" erahS");
    expect(rtl.type === "message" && rtl.pattern[2]).toBe("won ");
    expect(rtl.type === "message" && JSON.stringify(rtl.pattern[1])).toBe(
      JSON.stringify({ type: "expression", arg: { type: "variable", name: "name" } }),
    );
  });

  it("UX1-0b H-17 every generator keeps placeholders and variant keys, compiles, and is deterministic", () => {
    for (const locale of PSEUDOS)
      for (const [key, source] of [...sample, ["plural", PLURAL] as const]) {
        const out = pseudoMessage(locale, source);
        expect(pseudoMessage(locale, source), `${locale} ${key}: deterministic`).toBe(out);
        expect(
          () => compileCatalog({ [key]: out }, locale),
          `${locale} ${key}: compiles`,
        ).not.toThrow();
        const [m, o] = [parseMessage(source), parseMessage(out)];
        if (locale !== "en-XA" || m.type === "message")
          expect(skeleton(out), `${locale} ${key}: skeleton kept`).toBe(skeleton(source));
        else if (o.type === "select") {
          // A plural grows to Arabic's categories: its declarations, selectors and every source key are kept.
          expect(JSON.stringify([o.declarations, o.selectors])).toBe(
            JSON.stringify([m.declarations, m.selectors]),
          );
          const keys = (s: typeof o) => s.variants.map((v) => JSON.stringify(v.keys));
          for (const k of keys(m)) expect(keys(o), `${key}: key ${k} kept`).toContain(k);
        }
      }
  });
});

describe("UX1-0b H-18 real-script samples", () => {
  it("UX1-0b H-18 the samples keep placeholders, carry no space where the script has none, and are deterministic", () => {
    for (const script of SCRIPTS)
      for (const [key, source] of [...sample, ["plural", PLURAL] as const]) {
        const out = sampleMessage(script, source);
        expect(sampleMessage(script, source), `${script} ${key}`).toBe(out);
        expect(skeleton(out), `${script} ${key}: skeleton kept`).toBe(skeleton(source));
        expect(() => compileCatalog({ [key]: out }, script)).not.toThrow();
        if (["ja", "zh-Hans", "th"].includes(script))
          expect(/[ 　]/.test(textParts(out).join("")), `${script} ${key}: no space`).toBe(false);
      }
  });
});
