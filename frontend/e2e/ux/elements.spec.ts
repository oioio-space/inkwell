// Block UX1-0a (docs/plans/2026-11-29-ux10-harness.md): the proof harness on the shell. E1 walks every run of
// docs/ux/elements/states.toml on its own instance and measures every element (H-5, H-7…H-12, H-15): a node without
// data-el fails, and the findings must be exactly those of docs/ux/elements/findings.json. E2: the runtime list it
// recorded equals the committed docs/ux/elements/runtime.json. INKWELL_UX_UPDATE=1 rewrites both files instead.
// Block UX1-0b (docs/plans/2026-11-29-ux10b-i18n-checks.md): E1 walks the pseudo-locale runs (and each ar-XB run's
// ltr twin), E3 the real-script runs, both measuring H-5…H-15 and H-19…H-24 with the locale routed by the harness
// (no application change); E2 holds every field's composition (H-25, Chromium's CDP).
import type { ChildProcess } from "node:child_process";
import { createHash, createPrivateKey } from "node:crypto";
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import type { Browser, BrowserContext, Page } from "@playwright/test";
import { catalogModule, compileCatalog } from "../../src/build/mf2Catalogs";
import {
  compareFindings,
  type Finding,
  type Listed,
  platformOf,
  RECORDED_PLATFORM,
  shrinkList,
} from "../../src/ux/checks";
import { mirrorFindings, mirrorPairs } from "../../src/ux/i18n";
import { type Pseudo, pseudoCatalog, type Script, sampleCatalog } from "../../src/ux/pseudo";
import { expect, test } from "../fixtures";
import { editor } from "../helpers";
import { startInstance, stopInstance } from "../instance";
import { SPARE_PORT, SPARE_URL } from "../ports";
import {
  type Capture,
  capture,
  compositionKeys,
  eachLiterals,
  excluded,
  findingRun,
  focusHosts,
  localeCapture,
  type Run,
  runKey,
  runs,
  settle,
} from "./fixture";

const ROOT = resolve(import.meta.dirname, "../../..");
const ELEMENTS = resolve(ROOT, "docs/ux/elements");
const OUT = resolve(ROOT, ".task/ux");
// INKWELL_UX_REBASELINE=1 (UX1-0b2, once, the user's decision of 2026-12-01): the update also writes lower measures.
const REBASELINE = process.env.INKWELL_UX_REBASELINE === "1";
const UPDATE = process.env.INKWELL_UX_UPDATE === "1" || REBASELINE;

let own: ChildProcess | undefined;
test.beforeAll(async () => {
  test.setTimeout(60_000);
  // A fixed device key: the person's colour follows the peer id, and the pixels behind the header's texts with it.
  const home = mkdtempSync(join(tmpdir(), "inkwell-e2e-ux10-home-"));
  const seed = createHash("sha256").update("inkwell UX1-0a harness identity").digest();
  const der = Buffer.concat([Buffer.from("302e020100300506032b657004220420", "hex"), seed]);
  const pem = createPrivateKey({ key: der, format: "der", type: "pkcs8" }).export({
    format: "pem",
    type: "pkcs8",
  });
  writeFileSync(join(home, "device.key"), pem, { mode: 0o600 });
  own = await startInstance(SPARE_PORT, mkdtempSync(join(tmpdir(), "inkwell-e2e-ux10-")), { home });
});
test.afterAll(async () => {
  if (own) await stopInstance(own);
});

/** The recipe of each state (surfaces.toml): from the document open, the gesture that reaches it. */
const RECIPES: Record<string, (page: Page) => Promise<void>> = {
  "shell.document": async () => {},
  "shell.main-menu": async (page) => {
    await page.locator('[data-el="menu.main"]').click();
    await expect(page.locator('[data-el="menu.main.panel"]')).toBeVisible();
  },
  "shell.insert-menu": async (page) => {
    await page.locator('[data-el="insert.menu"]').click();
    await expect(page.locator('[data-el="insert.menu.panel"]')).toBeVisible();
  },
  "shell.palette": async (page) => {
    await editor(page).click();
    await page.keyboard.press("Control+Shift+P");
    await expect(page.locator('[data-el="palette.dialog"]')).toBeVisible();
  },
};

/** A fresh page on the run's theme and width, in its state; `setup` routes its requests first (UX1-0b). */
async function reach(
  browser: Browser,
  run: Run,
  setup?: (context: BrowserContext) => Promise<void>,
): Promise<Page> {
  const context = await browser.newContext({
    locale: "fr-FR",
    viewport: { width: run.width, height: 800 },
    colorScheme: run.theme,
    reducedMotion: "reduce",
  });
  if (setup) await setup(context);
  const page = await context.newPage();
  await page.goto(SPARE_URL);
  await expect(editor(page)).toBeVisible();
  await expect(page.locator('.cm-content:not([aria-readonly="true"])')).toBeVisible();
  // The application's own state settled too (H-15): alone on a fresh profile, so the header's texts stop moving.
  await expect(page.locator('[data-el="header.status"]')).toHaveAttribute("data-status", "alone");
  // The first compile done: the status bar's problems item is drawn again when it ends.
  await expect(page.locator("section.preview .busy")).toHaveCount(0, { timeout: 30_000 });
  const recipe = RECIPES[run.state];
  if (!recipe) throw new Error(`state ${run.state} has no recipe (surfaces.toml)`);
  await recipe(page);
  return page;
}

interface Entry {
  role: string;
  names: string[];
  cmd: string;
  stateOf: string;
  runs: string[];
  keyboard: string;
}

/** The union of the runs per data-el: what runtime.json holds (deterministic fields only, sorted). */
function union(captures: Map<string, Capture>): Record<string, Entry> {
  const out: Record<string, Entry> = {};
  const ways = new Map<string, Set<string>>();
  for (const [key, c] of [...captures].sort(([a], [b]) => a.localeCompare(b))) {
    for (const n of c.nodes) {
      if (!n.el) continue;
      const e = out[n.el] ?? {
        role: n.role,
        names: [],
        cmd: n.cmd,
        stateOf: n.stateOf,
        runs: [],
        keyboard: n.keyboard,
      };
      out[n.el] = e;
      if (n.name && !e.names.includes(n.name)) e.names.push(n.name);
      if (!e.runs.includes(key)) e.runs.push(key);
      const w = ways.get(n.el) ?? new Set<string>();
      if (n.keyboard !== "none") w.add(n.keyboard);
      ways.set(n.el, w);
    }
  }
  // Every way the keyboard reached it, in any run, sorted: no order of the runs shows through.
  for (const [el, e] of Object.entries(out)) {
    e.names.sort();
    e.runs.sort();
    e.keyboard = [...(ways.get(el) ?? [])].sort().join("; ") || "none";
  }
  return Object.fromEntries(Object.entries(out).sort(([a], [b]) => a.localeCompare(b)));
}

const json = (v: unknown) => `${JSON.stringify(v, null, 2)}\n`;

/** UX1-0a-E1's runs in findings.json: five parts, no locale (H-16). */
const FR_RUN = (run: string) => run.split("/").length === 5;
/** H-25's entries are UX1-0b-E2's to judge, on fr runs too; every other E leaves them out. */
const NOT_H25 = (l: Listed) => l.check !== "H-25";
const id = (l: { check: string; el: string; kind: string }) => `${l.check}|${l.el}|${l.kind}`;

/** The list is written only where its values are recorded (FOC1s), before anything is measured. */
function refuseUpdateElsewhere(engine: string, platform: string): void {
  if (UPDATE && RECORDED_PLATFORM[engine] !== platform)
    throw new Error(
      `INKWELL_UX_UPDATE writes ${engine}'s findings only on ${RECORDED_PLATFORM[engine]}, not ${platform}`,
    );
}

/**
 * H-12 on the entries an E judges (`mine`, its runs in `scope`): compared with what it found; under
 * INKWELL_UX_UPDATE only shrunk and tightened (UX1-0a review), a new finding never written but returned, to be filed
 * by hand with its block and `filed`.
 */
function judge(
  found: readonly Finding[],
  engine: string,
  platform: string,
  scope: (run: string) => boolean,
  mine: (l: Listed) => boolean,
): string[] {
  const path = resolve(ELEMENTS, "findings.json");
  const listed = JSON.parse(readFileSync(path, "utf8")) as Listed[];
  const engines = new Set([engine]);
  if (!UPDATE) return compareFindings(found, listed.filter(mine), engines, platform, scope);
  const shrunk = shrinkPart(listed, found, engines, scope, mine);
  writeFileSync(path, json(shrunk.list));
  return shrunk.unfiled.map(
    (f) => `new finding ${f.check} ${f.el} (${f.kind}) in ${f.run}, to file by hand: ${f.detail}`,
  );
}

/** shrinkList on the entries an E judges (`mine`), the others kept as they are, in the list's order. */
function shrinkPart(
  listed: readonly Listed[],
  found: readonly Finding[],
  engines: ReadonlySet<string>,
  scope: (run: string) => boolean,
  mine: (l: Listed) => boolean,
): { list: Listed[]; unfiled: Finding[] } {
  const shrunk = shrinkList(listed.filter(mine), found, engines, scope, REBASELINE);
  const kept = new Map(shrunk.list.map((l) => [id(l), l]));
  const list = listed.flatMap((l) =>
    mine(l) ? (kept.has(id(l)) ? [kept.get(id(l)) as Listed] : []) : [l],
  );
  return { list, unfiled: shrunk.unfiled };
}

// UX1-0a-E2 reads what E1 wrote: the two run in order. UX1-0b's Es stand alone, so one failing does not stop the next.
test.describe("UX1-0a", () => {
  test.describe.configure({ mode: "serial" });

  test("UX1-0a-E1 every run of states.toml on the shell: every node has a data-el, every finding listed", async ({
    browser,
  }, info) => {
    test.setTimeout(600_000);
    const engine = info.project.name;
    const platform = platformOf(process.env, process.platform);
    refuseUpdateElsewhere(engine, platform);
    const opts = { excluded: excluded(), each: eachLiterals(), hosts: focusHosts() };
    const captures = new Map<string, Capture>();
    const problems: string[] = [];
    const findings: Finding[] = [];
    // UX1-0a's runs are the fr rows (H-16); the locale rows are UX1-0b's.
    for (const run of runs().filter((r) => r.locale === "fr")) {
      const key = runKey(run, engine);
      const page = await reach(browser, run);
      const c = await capture(page, key, opts);
      await page.context().close();
      captures.set(key, c);
      problems.push(...c.problems);
      // A finding's run names its platform (FOC1s): values compare only where they were recorded.
      findings.push(...c.findings.map((f) => ({ ...f, run: `${f.run}/${platform}` })));
    }
    mkdirSync(OUT, { recursive: true });
    writeFileSync(resolve(OUT, `runtime-${engine}.json`), json(union(captures)));
    writeFileSync(resolve(OUT, `findings-${engine}.json`), json(findings));
    const ms = [...captures.values()].map((c) => c.ms);
    const els = Object.keys(union(captures));
    // H-14, cost (first half): elements, states, runs, seconds per run.
    writeFileSync(
      resolve(OUT, `report-${engine}.json`),
      json({
        elements: els.length,
        states: new Set(runs().map((r) => r.state)).size,
        runs: captures.size,
        secondsPerRun: Math.round(ms.reduce((a, b) => a + b, 0) / ms.length) / 1000,
        findings: findings.length,
      }),
    );
    if (UPDATE && engine === "chromium")
      writeFileSync(resolve(ELEMENTS, "runtime.json"), json(union(captures)));
    const bad = [...problems, ...judge(findings, engine, platform, FR_RUN, NOT_H25)];
    expect(bad, bad.join("\n")).toEqual([]);
  });

  test("UX1-0a-E2 runtime.json regenerated equals the committed one", async () => {
    // The committed list is Chromium's (the gate's engine). Another engine must find the same elements with the same
    // roles; its names, chords and keyboard paths may differ (WebKit's Tab and key names), and are its own to record.
    const engine = test.info().project.name;
    const got = readFileSync(resolve(OUT, `runtime-${engine}.json`), "utf8");
    const committed = readFileSync(resolve(ELEMENTS, "runtime.json"), "utf8");
    if (engine === "chromium") {
      expect(got).toBe(committed);
      return;
    }
    const roles = (text: string) =>
      Object.fromEntries(
        Object.entries(JSON.parse(text) as Record<string, Entry>).map(([k, e]) => [k, e.role]),
      );
    expect(roles(got)).toEqual(roles(committed));
  });
});

// ---- UX1-0b: the locale runs ----

const EN = JSON.parse(readFileSync(resolve(ROOT, "frontend/src/i18n/en.json"), "utf8")) as Record<
  string,
  string
>;
const PSEUDOS = new Set<string>(["en-XA", "en-XS", "ar-XB"]);
const SCRIPTS = new Set<string>(["ja", "zh-Hans", "ko", "th", "ar", "hi", "tr"]);
const RTL = new Set(["ar-XB", "ar"]);
const catalogs = new Map<string, string>();
/** The generated `en` chunk of a locale: the catalog built by the build's own compiler (step plan §1). */
function chunkOf(locale: string): string {
  let m = catalogs.get(locale);
  if (!m) {
    const source = PSEUDOS.has(locale)
      ? pseudoCatalog(locale as Pseudo, EN)
      : sampleCatalog(locale as Script, EN);
    m = catalogModule(compileCatalog(source, locale));
    catalogs.set(locale, m);
  }
  return m;
}

/**
 * Puts a locale in force in a context with no application change (step plan §1): the page's `lang`, `dir` and
 * `ui-locales` rewritten (`<tag> en`), the `en` catalog chunk answered with the locale's, any other catalog chunk
 * aborted and recorded (a fallback can never show French silently).
 */
function routeLocale(locale: string, dir: "ltr" | "rtl", others: string[]) {
  return async (context: BrowserContext) => {
    await context.route(
      (url) => url.pathname === "/" || url.pathname === "/index.html",
      async (route) => {
        const response = await route.fetch();
        const body = (await response.text())
          .replace(/<html lang="[^"]*" dir="[^"]*"/, `<html lang="${locale}" dir="${dir}"`)
          .replace(/(<meta name="ui-locales" content=")[^"]*"/, `$1${locale} en"`);
        await route.fulfill({
          response,
          body,
          headers: { ...response.headers(), "content-length": "" },
        });
      },
    );
    await context.route(/\/assets\/[^/]+\.json\.catalog-[^/]+\.js$/, async (route) => {
      const name = new URL(route.request().url()).pathname.split("/").pop() ?? "";
      if (!name.startsWith("en.json.catalog-")) {
        others.push(name);
        await route.abort();
        return;
      }
      await route.fulfill({ contentType: "text/javascript", body: chunkOf(locale) });
    });
  };
}

/** UX1-0b's runs of an E in findings.json: six parts, the locale one of its set. */
const scopeOf = (locales: Set<string>) => (run: string) => {
  const p = run.split("/");
  return p.length === 6 && locales.has(p[5] ?? "");
};

/** One UX1-0b E: every run of its locales, measured whole, with the run guards and the list's comparison (H-26). */
async function localeRuns(browser: Browser, id: string, locales: Set<string>) {
  const engine = test.info().project.name;
  const platform = platformOf(process.env, process.platform);
  refuseUpdateElsewhere(engine, platform);
  const opts = { excluded: excluded(), each: eachLiterals(), hosts: focusHosts() };
  const problems: string[] = [];
  const findings: Finding[] = [];
  const mine = runs().filter((r) => locales.has(r.locale));
  if (mine.length === 0)
    problems.push(`${id}: no run of ${[...locales].join(", ")} in states.toml`);
  for (const run of mine) {
    const key = runKey(run, engine);
    const fkey = findingRun(run, engine, platform);
    const others: string[] = [];
    const dir = RTL.has(run.locale) ? "rtl" : "ltr";
    const page = await reach(browser, run, routeLocale(run.locale, dir, others));
    const lang = await page.evaluate(() => document.documentElement.lang);
    if (lang !== run.locale) problems.push(`${fkey}: locale: <html lang> is ${lang}`);
    // The locale checks read the state as reached: the Tab walk that follows may scroll a clipping container.
    await settle(page);
    const lc = await localeCapture(page, key, {
      excluded: opts.excluded,
      width: run.width,
      pseudo: run.locale === "en-XA",
    });
    const c = await capture(page, key, opts);
    await page.context().close();
    if (others.length > 0)
      problems.push(`${fkey}: locale: another catalog was asked for: ${others}`);
    if (run.locale === "en-XA" && !lc.marker)
      problems.push(`${fkey}: locale: no PL-1 marker visible, the catalog is not in force`);
    problems.push(...c.problems);
    const local = [...c.findings, ...lc.findings];
    if (run.locale === "ar-XB") {
      // The mirror's reference (H-23): the same run left to right; it only gives its boxes.
      const twin = await reach(browser, run, routeLocale(run.locale, "ltr", others));
      await settle(twin);
      const ltr = await localeCapture(twin, key, {
        excluded: opts.excluded,
        width: run.width,
        pseudo: false,
      });
      await twin.context().close();
      if (mirrorPairs(lc.boxes, ltr.boxes) === 0)
        problems.push(`${fkey}: mirror: the twin compares no box`);
      local.push(...mirrorFindings(lc.boxes, ltr.boxes, run.width, key));
    }
    findings.push(...local.map((f) => ({ ...f, run: fkey })));
  }
  mkdirSync(OUT, { recursive: true });
  writeFileSync(resolve(OUT, `${id}-findings-${engine}.json`), json(findings));
  const bad = [...problems, ...judge(findings, engine, platform, scopeOf(locales), NOT_H25)];
  expect(bad, bad.join("\n")).toEqual([]);
}

test("UX1-0b-E1 the pseudo-locale runs (en-XA, en-XS, ar-XB and its twins): every finding listed", async ({
  browser,
}) => {
  test.setTimeout(600_000);
  await localeRuns(browser, "UX1-0b-E1", PSEUDOS);
});

test("UX1-0b-E3 the real-script runs (ja, zh-Hans, ko, th, ar, hi, tr): every finding listed", async ({
  browser,
}) => {
  test.setTimeout(600_000);
  await localeRuns(browser, "UX1-0b-E3", SCRIPTS);
});

test("UX1-0b-E2 a text field outside the editor holds its composition on Enter and Escape", async ({
  browser,
}, info) => {
  // Engine platform limit: H-25 needs CDP's input methods, which only Chromium has; WebKitGTK's are UX1-D's walk.
  test.skip(info.project.name !== "chromium", "CDP Input.imeSetComposition is Chromium's");
  test.setTimeout(300_000);
  const engine = info.project.name;
  const platform = platformOf(process.env, process.platform);
  refuseUpdateElsewhere(engine, platform);
  const problems: string[] = [];
  const findings: Finding[] = [];
  let fields = 0;
  // Each state once, on its first fr run: the composition does not depend on the interface's language.
  const states = [...new Set(runs().map((r) => r.state))];
  for (const state of states) {
    const run = runs().find((r) => r.state === state && r.locale === "fr") as Run;
    const fkey = findingRun(run, engine, platform);
    const page = await reach(browser, run);
    const cdp = await page.context().newCDPSession(page);
    const ids = await page.evaluate(() =>
      [...document.querySelectorAll("input, textarea")]
        .filter((e) => !e.closest(".cm-content") && (e as HTMLElement).offsetParent !== null)
        .map((e, i) => {
          e.setAttribute("data-ux-field", String(i));
          return { i, el: e.closest("[data-el]")?.getAttribute("data-el") ?? "" };
        }),
    );
    for (const { i, el } of ids) {
      fields++;
      const field = page.locator(`[data-ux-field="${i}"]`);
      const overlay = page.locator("dialog[open], [role=dialog]").first();
      const open = await overlay.isVisible();
      // In a list of commands, compose the first one's name: an Enter let through would run it.
      const first = page.locator("[role=option]").first();
      const label = (await first.count()) ? (await first.innerText()).split("\n")[0]?.trim() : "";
      const keys = await compositionKeys(page, cdp, field, overlay, label || undefined);
      if (keys.acted.length > 0)
        findings.push({
          check: "H-25",
          el,
          run: fkey,
          kind: "composing",
          measured: Math.round((keys.held.length / 2) * 100) / 100,
          limit: 1,
          detail: `${keys.acted.join(" and ")} acted while a composition was open`,
        });
      // The control: a committed text naming a command, then Enter runs it (the overlay goes).
      if (open && (await overlay.isVisible()) && (await field.isVisible())) {
        await field.fill("");
        const option = page.locator("[role=option]").first();
        const name = (await option.innerText({ timeout: 5_000 })).split("\n")[0]?.trim() ?? "";
        await cdp.send("Input.imeSetComposition", {
          text: name,
          selectionStart: 0,
          selectionEnd: 0,
        });
        await cdp.send("Input.insertText", { text: name });
        await page.keyboard.press("Enter");
        if (await overlay.isVisible())
          problems.push(
            `${state} ${el}: composing: the committed « ${name} » did not run on Enter`,
          );
      }
    }
    await page.context().close();
  }
  if (fields === 0) problems.push("composing: no text field outside the editor in any state");
  mkdirSync(OUT, { recursive: true });
  writeFileSync(resolve(OUT, `UX1-0b-E2-findings-${engine}.json`), json(findings));
  const bad = [...problems, ...judge(findings, engine, platform, FR_RUN, (l) => !NOT_H25(l))];
  expect(bad, bad.join("\n")).toEqual([]);
});
