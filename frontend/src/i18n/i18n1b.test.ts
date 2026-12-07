// Block I18N1-b (docs/plans/2026-11-29-i18n1b-language.md §2): the language comes from Go through the page, and
// changes live. Each test names the rule it proves; scripts/netsim/mutants.toml's LB10..LB14 and LB18 target them.
import { readdirSync, readFileSync } from "node:fs";
import { parseMessage } from "messageformat";
import { afterEach, describe, expect, it, vi } from "vitest";
import fr from "./fr.json";

type I18n = typeof import("./index");

const PDI = "\u2069";

/** The page as Go writes it: the language, its direction and its chain. */
function page(lang: string, chain?: string, dir = "ltr") {
  document.documentElement.lang = lang;
  document.documentElement.dir = dir;
  for (const m of document.querySelectorAll('meta[name="ui-locales"]')) m.remove();
  if (chain !== undefined) {
    const meta = document.createElement("meta");
    meta.name = "ui-locales";
    meta.content = chain;
    document.head.append(meta);
  }
}

/** A fresh i18n module that reads the page as it is now. */
async function fresh(): Promise<I18n> {
  vi.resetModules();
  const i18n = await import("./index");
  await i18n.ready;
  return i18n;
}

afterEach(async () => {
  // Back to what test-setup.ts gives the other tests: French, both catalogs loaded.
  page("fr-FR");
  vi.unstubAllEnvs();
  const i18n = await fresh();
  await i18n.loadLocale("en");
});

describe("I18N1-b", () => {
  it("I18N1b L-2 the front end takes Go's answer from the page and never negotiates", async () => {
    Object.defineProperty(navigator, "language", { value: "fr-FR", configurable: true });
    Object.defineProperty(navigator, "languages", { value: ["fr-FR", "fr"], configurable: true });
    page("en", "en fr");
    const i18n = await fresh();
    expect(i18n.uiLocale()).toBe("en");
    expect(i18n.loadedLocales()).toEqual(["en"]);
    expect(i18n.t("palette.none")).toBe("No command");
    // Without Go (a page whose placeholders were not replaced): English, never the browser's language.
    page("__UI_LANG__", "__UI_LOCALES__");
    const { fromPage } = await import("./locale");
    expect(fromPage()).toEqual({ lang: "en", dir: "ltr", chain: ["en", "fr"] });
    // No module of the application reads the browser's language.
    const sources = (dir: string): string[] =>
      readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
        e.isDirectory()
          ? sources(`${dir}/${e.name}`)
          : /\.(ts|svelte)$/.test(e.name) && !/\.test\.|test-setup|testkit|\.mutant-/.test(e.name)
            ? [`${dir}/${e.name}`]
            : [],
      );
    // Other test files create and remove throwaway sources meanwhile: one gone is skipped.
    const text = (f: string) => {
      try {
        return readFileSync(f, "utf8");
      } catch {
        return "";
      }
    };
    const readers = sources("src").filter((f) =>
      text(f)
        .split("\n")
        .some((l) => !/^\s*(\/\/|\*|\/\*)/.test(l) && /navigator\.languages?\b/.test(l)),
    );
    expect(readers).toEqual([]);
  });

  it("I18N1b L-3 a key missing from the active catalog follows the chain of the page", async () => {
    page("en", "en fr");
    let i18n = await fresh();
    await i18n.loadLocale("fr");
    i18n.installCatalog("en", {});
    expect(i18n.t("palette.none")).toBe(fr["palette.none"]);
    // A chain without French: the key is not read in French (it follows the chain, not a fixed language).
    page("en", "en");
    i18n = await fresh();
    await i18n.loadLocale("fr");
    i18n.installCatalog("en", {});
    expect(() => i18n.t("palette.none")).toThrow("no message");
    // Without the meta (no Go): the tag's truncations, then en, then fr.
    page("fr-CA");
    const { fromPage } = await import("./locale");
    expect(fromPage().chain).toEqual(["fr-CA", "fr", "en"]);
  });

  it("I18N1b L-4 the catalogs are found by file, with no list in code", async () => {
    const i18n = await fresh();
    const files = readdirSync("src/i18n")
      .filter((f) => f.endsWith(".json"))
      .map((f) => f.slice(0, -5))
      .sort();
    expect(i18n.catalogLocales()).toEqual(files);
    expect(files).toEqual(["en", "fr"]);
    const index = readFileSync("src/i18n/index.ts", "utf8");
    expect(index).toContain('import.meta.glob("./*.json", { query: "?mf2" })');
    expect(index).not.toMatch(/["']\.\/(fr|en)\.json/);
  });

  it("I18N1b L-6 dir follows the language as Go computes it", async () => {
    const { directionOf } = await import("./format");
    const v = JSON.parse(readFileSync("src/i18n/testdata/language.json", "utf8")) as {
      dir: Record<"ltr" | "rtl", string[]>;
    };
    for (const dir of ["ltr", "rtl"] as const) {
      for (const tag of v.dir[dir]) expect(directionOf(tag), tag).toBe(dir);
    }
    page("fr", "fr en", "rtl");
    const { fromPage } = await import("./locale");
    expect(fromPage().dir).toBe("rtl");
  });

  it("I18N1b L-7 a change of language applies at once: texts, formatters, lang and dir", async () => {
    page("fr", "fr en");
    const i18n = await fresh();
    // The Svelte runtime of the modules just loaded (vi.resetModules gave them a new one).
    const { flushSync } = await import("svelte");
    const { installReactiveLanguage } = await import("./reactive.svelte");
    const { watch } = await import("./testdata/watch.svelte");
    installReactiveLanguage();
    const told: string[] = [];
    i18n.onLanguageChange((a) => told.push(a.lang));
    const text = watch(() => i18n.t("palette.none"));
    flushSync();
    expect(text.value).toBe("Aucune commande");
    expect(i18n.megabytesOf(1.5 * 2 ** 20)).toBe("1,5");
    await i18n.switchLanguage({ lang: "en", dir: "ltr", chain: ["en", "fr"] });
    flushSync();
    expect(text.value, "a template text re-renders").toBe("No command");
    expect(i18n.uiLocale()).toBe("en");
    expect(i18n.megabytesOf(1.5 * 2 ** 20), "formatters of the new language").toBe("1.5");
    expect(document.documentElement.lang).toBe("en");
    expect(document.documentElement.dir).toBe("ltr");
    expect(told).toEqual(["en"]);
    await i18n.switchLanguage({ lang: "fr", dir: "rtl", chain: ["fr", "en"] });
    expect(document.documentElement.dir).toBe("rtl");
    text.stop();
  });

  it("I18N1b L-7 a switch to A then B ends in B, whichever catalog loads first", async () => {
    page("fr", "fr en");
    const i18n = await fresh();
    expect(i18n.loadedLocales()).toEqual(["fr"]);
    // A (English) must load its catalog; B (French) is loaded already and arrives first.
    const a = i18n.switchLanguage({ lang: "en", dir: "ltr", chain: ["en", "fr"] });
    const b = i18n.switchLanguage({ lang: "fr", dir: "ltr", chain: ["fr", "en"] });
    await Promise.all([a, b]);
    expect(i18n.uiLocale()).toBe("fr");
    expect(document.documentElement.lang).toBe("fr");
    // And the other order: B loads after A.
    const c = i18n.switchLanguage({ lang: "fr", dir: "ltr", chain: ["fr", "en"] });
    const d = i18n.switchLanguage({ lang: "en", dir: "ltr", chain: ["en", "fr"] });
    await Promise.all([c, d]);
    expect(i18n.uiLocale()).toBe("en");
  });

  it("I18N1b L-7 concurrent choices end on the newest answer, in whatever order they arrive", async () => {
    page("fr", "fr en");
    const i18n = await fresh();
    // Go's versions: the event of choice 3 arrives, then the late answer of choice 2 (told after its lock).
    await i18n.switchLanguage({ lang: "en", dir: "ltr", chain: ["en", "fr"], version: 3 });
    await i18n.switchLanguage({ lang: "fr", dir: "ltr", chain: ["fr", "en"], version: 2 });
    expect(i18n.uiLocale(), "an older answer is not applied").toBe("en");
    // Both at once, the older one's catalog the faster: still the newest.
    await Promise.all([
      i18n.switchLanguage({ lang: "fr", dir: "ltr", chain: ["fr", "en"], version: 5 }),
      i18n.switchLanguage({ lang: "en", dir: "ltr", chain: ["en", "fr"], version: 4 }),
    ]);
    expect(i18n.uiLocale()).toBe("fr");
  });

  it("I18N1b L-7 a catalog that fails to load is tried again, and a failing switch cancels no other", async () => {
    page("fr", "fr en");
    // The English chunk cannot be fetched (a lost connection, say).
    vi.doMock("./en.json?mf2", () => {
      throw new Error("offline");
    });
    const i18n = await fresh();
    // An older switch, then a newer one whose catalog fails: the older one still applies.
    const older = i18n.switchLanguage({ lang: "fr", dir: "rtl", chain: ["fr", "en"] });
    const failing = i18n.switchLanguage({ lang: "en", dir: "ltr", chain: ["en", "fr"] });
    await expect(failing).rejects.toThrow();
    await older;
    expect(document.documentElement.dir, "the older switch applied").toBe("rtl");
    expect(i18n.uiLocale()).toBe("fr");
    // The chunk is back: the next switch loads it, the failure was not kept.
    vi.doUnmock("./en.json?mf2");
    await i18n.switchLanguage({ lang: "en", dir: "ltr", chain: ["en", "fr"] });
    expect(i18n.uiLocale()).toBe("en");
  });

  it("I18N1b L-9 a coded Go error is written by the webview in its language", async () => {
    const i18n = await fresh();
    await i18n.loadLocale("en");
    const { errorCode, errorText } = await import("./errors");
    const call = (code: string, message = "Go's own text, never shown") =>
      Object.assign(new Error(message), { cause: { code } });
    expect(errorText(call("unknown-person"))).toBe(fr["error.unknown-person"]);
    expect(errorText(call("self"))).toBe(fr["error.self"]);
    expect(errorText(call("no-such-code"))).toBe(fr["error.internal"]);
    expect(errorText(new Error("disk-full")), "the store stream's reason").toBe(
      fr["error.disk-full"],
    );
    expect(errorText(new Error("open /home/ana: permission denied"))).toBe(fr["error.internal"]);
    expect(errorCode("not an error")).toBe("internal");
    await i18n.switchLanguage({ lang: "en", dir: "ltr", chain: ["en", "fr"] });
    expect(errorText(call("unknown-person"))).toBe("no such person");
  });

  it("I18N1b L-10 isolation vectors shared with Go", async () => {
    const { formatter } = await import("./format");
    const v = JSON.parse(readFileSync("src/i18n/testdata/isolation.json", "utf8")) as {
      message: string;
      cases: { dir: "ltr" | "rtl"; value: string; want: string }[];
    };
    const m = parseMessage(v.message);
    for (const c of v.cases) {
      expect(formatter("fr", m, c.dir).format({ f: c.value }), JSON.stringify(c)).toBe(c.want);
    }
    expect(v.cases.some((c) => c.want.includes(PDI))).toBe(true);
  });
});
