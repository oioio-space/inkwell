// Block UX1-0a (docs/plans/2026-11-29-ux10-harness.md, H-13): each check of the proof harness turns red on its seeded
// defect. Small HTML pages in the real browser (no instance), measured by the same capture as UX1-0a-E1.
// UX1-0b-T1…T13 (docs/plans/2026-11-29-ux10b-i18n-checks.md, H-26): the same for the locale checks.
import type { Browser, Page } from "@playwright/test";
import { mirrorFindings } from "../../src/ux/i18n";
import { expect, test } from "../fixtures";
import {
  type Capture,
  capture,
  compositionKeys,
  type LocaleCapture,
  localeCapture,
} from "./fixture";

/** A page holding one seeded defect, in a theme, measured like a run of the shell. */
async function measure(
  browser: Browser,
  body: string,
  theme: "light" | "dark" = "light",
): Promise<Capture> {
  const context = await browser.newContext({
    viewport: { width: 800, height: 600 },
    colorScheme: theme,
  });
  const page: Page = await context.newPage();
  await page.setContent(`<!doctype html><html lang="fr"><head><title>seed</title><style>
    :root { color-scheme: light dark; font: 15px sans-serif; }
    body { margin: 0; background: #fff; color: #222; }
    main { display: block; padding: 16px; }
    button { font: inherit; min-width: 44px; min-height: 44px; border: 1px solid #555; background: #fff; color: #222; }
    button:focus-visible { outline: 2px solid #0461be; outline-offset: 2px; }
  </style></head><body><main data-el="seed.main">${body}</main></body></html>`);
  try {
    return await capture(page, `seed/${theme}/800/${test.info().project.name}`, {
      excluded: [],
      each: new Set(["seed.item"]),
      hosts: ["[data-focus-host]"],
    });
  } finally {
    await context.close();
  }
}

const has = (c: Capture, check: string, el: string, detail?: RegExp) =>
  c.findings.some((f) => f.check === check && f.el === el && (!detail || detail.test(f.detail)));

test("UX1-0a-S1 text at 3:1 is a contrast finding", async ({ browser }) => {
  const c = await measure(browser, `<p data-el="seed.text" style="color:#949494">Texte à 3:1</p>`);
  expect(has(c, "H-7", "seed.text", /contrast 3/)).toBe(true);
});

test("UX1-0a-S2 a text dark only too pale is a finding in dark, none in light", async ({
  browser,
}) => {
  const body = `<p data-el="seed.text" style="color: light-dark(#222, #555); background: light-dark(#fff, #333)">Sombre</p>`;
  expect(has(await measure(browser, body, "dark"), "H-7", "seed.text")).toBe(true);
  expect(has(await measure(browser, body, "light"), "H-7", "seed.text")).toBe(false);
});

test("UX1-0a-S3 an icon at 2:1 is a non-text contrast finding", async ({ browser }) => {
  const c = await measure(
    browser,
    `<button data-el="seed.icon" aria-label="Menu" title="Menu" style="color:#bbb;border-color:#555"><svg width="20" height="20" aria-hidden="true"><rect width="20" height="20" fill="currentColor"/></svg></button>`,
  );
  expect(has(c, "H-7", "seed.icon", /< 3:1/)).toBe(true);
});

test("UX1-0a-S4 a 20 px button is a target finding", async ({ browser }) => {
  const c = await measure(
    browser,
    `<button data-el="seed.small" style="min-width:20px;min-height:20px;width:20px;height:20px;padding:0">x</button>`,
  );
  expect(has(c, "H-8", "seed.small", /20 px < 24 px/)).toBe(true);
});

test("UX1-0a-S5 a 30 px button in a toolbar is a target finding", async ({ browser }) => {
  const c = await measure(
    browser,
    `<div role="toolbar" aria-label="Barre" data-el="seed.bar"><button data-el="seed.tool" style="min-height:30px;height:30px">Outil</button></div>`,
  );
  expect(has(c, "H-8", "seed.tool", /< 34 px \(bar\)/)).toBe(true);
});

test("UX1-0a-S6 an icon button without a name is a name finding", async ({ browser }) => {
  const c = await measure(
    browser,
    `<button data-el="seed.icon"><svg width="20" height="20"><rect width="20" height="20"/></svg></button>`,
  );
  expect(has(c, "H-9", "seed.icon", /no accessible name/)).toBe(true);
});

test("UX1-0a-S7 a name that leaves out its visible label is a name finding", async ({
  browser,
}) => {
  const c = await measure(
    browser,
    `<button data-el="seed.share" aria-label="Ouvrir">Partager</button>`,
  );
  expect(has(c, "H-9", "seed.share", /does not start with its label/)).toBe(true);
});

test("UX1-0a-S8 outline none with no other indicator is a focus finding", async ({ browser }) => {
  const c = await measure(
    browser,
    `<button data-el="seed.ring" style="outline:none">Sans anneau</button>`,
  );
  expect(has(c, "H-10", "seed.ring", /focus/)).toBe(true);
});

test("UX1-0a-S9 a button under a transparent overlay fails UF-2", async ({ browser }) => {
  const c = await measure(
    browser,
    `<button data-el="seed.under">Dessous</button><div data-el="seed.veil" style="position:fixed;inset:0;background:transparent"></div>`,
  );
  expect(has(c, "UF-2", "seed.under")).toBe(true);
});

test("UX1-0a-S10 a clickable div no key reaches is a focus finding", async ({ browser }) => {
  const c = await measure(
    browser,
    `<div role="button" data-el="seed.div" onclick="void 0" style="padding:16px">Cliquer</div>`,
  );
  expect(has(c, "H-10", "seed.div", /neither a Tab stop/)).toBe(true);
});

test("UX1-0a-S11 a button without data-el fails the runtime list", async ({ browser }) => {
  const c = await measure(browser, `<button>Anonyme</button>`);
  expect(c.problems.join("\n")).toMatch(/a button without data-el/);
});

test("UX1-0a-S12 one data-el twice outside a list fails the runtime list", async ({ browser }) => {
  const c = await measure(
    browser,
    `<button data-el="seed.twice">Un</button><button data-el="seed.twice">Deux</button><button data-el="seed.item">a</button><button data-el="seed.item">b</button>`,
  );
  const text = c.problems.join("\n");
  expect(text).toMatch(/seed\.twice » twice outside a list/);
  expect(text).not.toMatch(/seed\.item/);
});

test("UX1-0a-S13 an image without alt fails UF-1", async ({ browser }) => {
  const c = await measure(
    browser,
    `<img data-el="seed.img" src="data:image/gif;base64,R0lGODlhAQABAAAAACw=" width="40" height="40">`,
  );
  expect(c.findings.some((f) => f.check === "UF-1" && /image-alt/.test(f.detail))).toBe(true);
});

test("UX1-0a-S14 text on its own translucent background over a dark parent is a contrast finding", async ({
  browser,
}) => {
  const c = await measure(
    browser,
    `<div style="background:#222;padding:8px"><p data-el="seed.text" style="color:#444;background:rgba(255,255,255,0.2)">Sur voile</p></div>`,
  );
  expect(has(c, "H-7", "seed.text")).toBe(true);
});

test("UX1-0a-S15 a 1 px box-shadow ring and a 2 px one at 0.3 alpha are focus findings", async ({
  browser,
}) => {
  const c = await measure(
    browser,
    `<style>.a:focus-visible{outline:none;box-shadow:0 0 0 1px #0461be}.b:focus-visible{outline:none;box-shadow:0 0 0 2px rgba(4,97,190,0.3)}</style>
     <button class="a" data-el="seed.thin">Fin</button><button class="b" data-el="seed.pale">Pâle</button>`,
  );
  expect(has(c, "H-10", "seed.thin", /focus/)).toBe(true);
  expect(has(c, "H-10", "seed.pale", /focus/)).toBe(true);
});

test("UX1-0a-S16 text over a gradient whose dark end fails is a contrast finding", async ({
  browser,
}) => {
  const c = await measure(
    browser,
    `<p data-el="seed.text" style="color:#333;background:linear-gradient(to right,#888,#fff 40%,#fff);padding:4px;width:300px">Un texte sur un dégradé qui fonce</p>`,
  );
  expect(has(c, "H-7", "seed.text")).toBe(true);
});

test("UX1-0a-S17 a disabled button at 2:1 is exempt, an enabled one is a finding", async ({
  browser,
}) => {
  const c = await measure(
    browser,
    `<button data-el="seed.off" disabled style="color:#aaa">Inactif</button><button data-el="seed.on" style="color:#aaa">Actif</button>`,
  );
  expect(c.findings.filter((f) => f.check === "H-7").map((f) => f.el)).toEqual(["seed.on"]);
});

test("UX1-0a-S18 a dialog that closes on Tab fails the walk", async ({ browser }) => {
  const c = await measure(
    browser,
    `<div role="dialog" aria-label="Fenêtre" data-el="seed.dialog" id="d"><button data-el="seed.in">Dedans</button></div>
     <button data-el="seed.out">Dehors</button>
     <script>document.getElementById("d").addEventListener("focusout", (e) => { if (!e.currentTarget.contains(e.relatedTarget)) e.currentTarget.remove(); });</script>`,
  );
  expect(c.problems.join("\n")).toMatch(/closed a dialog/);
});

test("UX1-0a-S19 a toolbar whose arrow keys do not move the focus is a focus finding", async ({
  browser,
}) => {
  const c = await measure(
    browser,
    `<div role="toolbar" aria-label="Barre" data-el="seed.bar"><button data-el="seed.b1">Un</button><button data-el="seed.b2">Deux</button><button data-el="seed.b3">Trois</button></div>`,
  );
  expect(has(c, "H-10", "seed.bar", /arrow keys reach 1 of the 3/)).toBe(true);
});

// UX1-0a review (2026-11-29): each seed below failed on the harness before its fix.

test("UX1-0a-R1 the capture gives back every inline style it found", async ({ browser }) => {
  const context = await browser.newContext({ viewport: { width: 800, height: 600 } });
  const page = await context.newPage();
  await page.setContent(
    `<main data-el="seed.main"><button data-el="seed.b" style="color: rgb(0, 0, 200); box-shadow: rgb(0, 0, 0) 0px 0px 0px 1px">Bleu</button></main>`,
  );
  await capture(page, `seed/light/800/${test.info().project.name}`, {
    excluded: [],
    each: new Set(),
    hosts: [],
  });
  expect(await page.locator("button").getAttribute("style")).toBe(
    "color: rgb(0, 0, 200); box-shadow: rgb(0, 0, 0) 0px 0px 0px 1px",
  );
  await context.close();
});

test("UX1-0a-R2 a ring always drawn, or drawn under another element, is no indicator", async ({
  browser,
}) => {
  const c = await measure(
    browser,
    `<style>.always{outline:2px solid #0461be;outline-offset:2px}.under:focus-visible{outline:2px solid #0461be;outline-offset:2px}</style>
     <button class="always" data-el="seed.always">Toujours</button>
     <div style="position:relative;display:inline-block"><button class="under" data-el="seed.under">Dessous</button><div style="position:absolute;inset:-8px;background:#fff;pointer-events:none"></div></div>`,
  );
  expect(has(c, "H-10", "seed.always", /indicator/)).toBe(true);
  expect(has(c, "H-10", "seed.under", /indicator/)).toBe(true);
});

test("UX1-0a-R3 a tooltip shown on focus is not the indicator", async ({ browser }) => {
  const c = await measure(
    browser,
    `<style>button:focus-visible{outline:none} .tip{display:none;position:absolute;left:0;top:0;width:48px;height:48px;background:#000}
     button:focus-visible + .tip{display:block}</style>
     <span style="position:relative;display:inline-block"><button data-el="seed.tipped">Info</button><span class="tip"></span></span>`,
  );
  expect(has(c, "H-10", "seed.tipped", /indicator/)).toBe(true);
});

test("UX1-0a-R4 a ring the host declares counts, one an undeclared parent draws does not", async ({
  browser,
}) => {
  const c = await measure(
    browser,
    `<style>.row button:focus-visible{outline:none} .row:has(button:focus-visible){outline:2px solid #0461be;outline-offset:1px}</style>
     <div class="row" data-focus-host style="padding:2px;margin-bottom:16px"><button data-el="seed.declared">Déclaré</button></div>
     <div class="row" style="padding:2px"><button data-el="seed.undeclared">Non déclaré</button></div>`,
  );
  expect(c.findings.filter((f) => f.check === "H-10" && f.el === "seed.declared")).toEqual([]);
  expect(has(c, "H-10", "seed.undeclared", /indicator/)).toBe(true);
});

test("UX1-0a-R5 a field's placeholder, value and border are measured", async ({ browser }) => {
  const c = await measure(
    browser,
    `<style>input::placeholder{color:#bbb}</style>
     <input data-el="seed.hint" aria-label="Indice" placeholder="Indice pâle" style="border:1px solid #ddd">
     <input data-el="seed.value" aria-label="Valeur" value="Valeur pâle" style="color:#bbb;border:1px solid #333">`,
  );
  expect(c.findings.filter((f) => f.el === "seed.hint" && f.check === "H-7").length).toBe(2);
  expect(has(c, "H-7", "seed.value", /contrast/)).toBe(true);
});

test("FOC1s-S1 a focused field with an inset 2 px ring keeps its placeholder ratio", async ({
  browser,
}) => {
  // Two identical fields, a placeholder at about 3:1; the first holds the focus, its inset ring on its edge rows
  // (the palette's field): its placeholder's measure is the unfocused one's (H-7 over the line box, FOC1s).
  const c = await measure(
    browser,
    `<style>input{height:36px;padding:0 10px;border:0;background:#f0f0f0;font:15px sans-serif}
     input::placeholder{color:#8a8a8a} input:focus{outline:2px solid #0461be;outline-offset:-2px}</style>
     <input data-el="seed.ringed" aria-label="Avec anneau" placeholder="Indice" autofocus>
     <input data-el="seed.plain" aria-label="Sans anneau" placeholder="Indice">`,
  );
  const ratio = (el: string) =>
    c.findings.find((f) => f.check === "H-7" && f.el === el && f.kind === "contrast")?.measured;
  expect(ratio("seed.plain")).toBeGreaterThan(2);
  expect(ratio("seed.ringed")).toBe(ratio("seed.plain"));
});

test("UX1-0a-R6 text drawn by ::before is measured", async ({ browser }) => {
  const c = await measure(
    browser,
    `<style>.pale::before{content:"Avant";color:#ccc}</style><p class="pale" data-el="seed.before"></p>`,
  );
  expect(has(c, "H-7", "seed.before", /contrast/)).toBe(true);
});

test("UX1-0a-R7 a text no data-el owns is a finding", async ({ browser }) => {
  const context = await browser.newContext({ viewport: { width: 800, height: 600 } });
  const page = await context.newPage();
  await page.setContent(`<main data-el="seed.main"></main><p>Orphelin</p>`);
  const c = await capture(page, `seed/light/800/${test.info().project.name}`, {
    excluded: [],
    each: new Set(),
    hosts: [],
  });
  expect(c.findings.some((f) => f.kind === "no-data-el" && /Orphelin/.test(f.detail))).toBe(true);
  await context.close();
});

test("UX1-0a-R8 a text another element covers is unmeasured, saying by what", async ({
  browser,
}) => {
  const c = await measure(
    browser,
    `<div style="position:relative"><p data-el="seed.text">Sous le voile</p><div data-el="seed.veil" style="position:absolute;inset:0;background:#fff"></div></div>`,
  );
  expect(has(c, "H-7", "seed.text", /unmeasured: covered by seed\.veil/)).toBe(true);
});

test("UX1-0a-R9 an infinite animation is named and the text under it unmeasured", async ({
  browser,
}) => {
  const c = await measure(
    browser,
    `<style>@keyframes blink{50%{opacity:.5}} .spin{animation:blink 1s infinite}</style><p class="spin" data-el="seed.text">Clignote</p>`,
  );
  expect(c.animations.join(" ")).toMatch(/blink on seed\.text/);
  expect(has(c, "H-7", "seed.text", /infinite animation/)).toBe(true);
});

test("UX1-0a-R10 a field focused when the run starts is judged against its unfocused pixels", async ({
  browser,
}) => {
  const c = await measure(
    browser,
    `<style>input:focus-visible{outline:2px solid #0461be;outline-offset:2px}</style>
     <input data-el="seed.field" aria-label="Champ" autofocus style="border:1px solid #333">`,
  );
  expect(has(c, "H-10", "seed.field")).toBe(false);
});

/** A page holding one seeded locale defect (UX1-0b), measured like a locale run: PL-1's markers judged. */
async function measureLocale(
  browser: Browser,
  body: string,
  o: { lang?: string; dir?: "ltr" | "rtl"; width?: number } = {},
): Promise<LocaleCapture> {
  const width = o.width ?? 800;
  const context = await browser.newContext({ viewport: { width, height: 600 } });
  const page = await context.newPage();
  await page.setContent(`<!doctype html><html lang="${o.lang ?? "en-XA"}" dir="${o.dir ?? "ltr"}"><head><title>seed</title><style>
    :root { font: 15px sans-serif; } body { margin: 0; } main { display: block; position: relative; }
  </style></head><body><main data-el="seed.main">${body}</main></body></html>`);
  try {
    return await localeCapture(page, `seed/light/${width}/${test.info().project.name}`, {
      excluded: [],
      width,
      pseudo: true,
    });
  } finally {
    await context.close();
  }
}

const found = (c: LocaleCapture, kind: string, el: string) =>
  c.findings.some((f) => f.kind === kind && f.el === el);
const LONG = "⟦Ŝĥåŕé ţĥé ðöçûɱéñţ öñé ţŵö⟧";
const CLIP = "width:60px;overflow:hidden;white-space:nowrap";

test("UX1-0b-T1 a 60 px button with PL-1 text and its overflow hidden is clipped", async ({
  browser,
}) => {
  const c = await measureLocale(
    browser,
    `<button data-el="seed.b" style="${CLIP}">${LONG}</button>`,
  );
  expect(found(c, "clipped", "seed.b")).toBe(true);
});

test("UX1-0b-T2 chrome text ending in an ellipsis without a tooltip is truncated", async ({
  browser,
}) => {
  const c = await measureLocale(
    browser,
    `<p data-el="seed.t" style="${CLIP};text-overflow:ellipsis">${LONG}</p>`,
  );
  expect(found(c, "truncated", "seed.t")).toBe(true);
});

test("UX1-0b-T3 two buttons of a bar overlapping by 4 px overlap", async ({ browser }) => {
  const c = await measureLocale(
    browser,
    `<div role="toolbar" aria-label="⟦ƀåŕ⟧" data-el="seed.bar" style="position:relative;height:40px">
      <button data-el="seed.a" style="position:absolute;left:0;width:40px;height:30px">⟦å⟧</button>
      <button data-el="seed.b" style="position:absolute;left:36px;width:40px;height:30px">⟦ƀ⟧</button></div>`,
  );
  expect(found(c, "overlap", "seed.b")).toBe(true);
});

test("UX1-0b-T4 a button at left 620 px in a 640 px window overflows", async ({ browser }) => {
  const c = await measureLocale(
    browser,
    `<button data-el="seed.far" style="position:absolute;left:620px;width:60px">⟦ẋ⟧</button>`,
    { width: 640 },
  );
  expect(found(c, "overflow", "seed.far")).toBe(true);
});

test("UX1-0b-T5 a hard-coded « Partager » under PL-1 is unmarked", async ({ browser }) => {
  const c = await measureLocale(
    browser,
    `<button data-el="seed.share">Partager</button><code data-el="seed.code" translate="no">#figure()</code>`,
  );
  expect(found(c, "unmarked", "seed.share")).toBe(true);
  // HTML's translate="no" marks text that is no message (code): exempt.
  expect(found(c, "unmarked", "seed.code")).toBe(false);
});

test("UX1-0b-T6 two messages in one text node are concat", async ({ browser }) => {
  const c = await measureLocale(browser, `<p data-el="seed.join">⟦å⟧ ⟦ƀ⟧</p>`);
  expect(found(c, "concat", "seed.join")).toBe(true);
});

test("UX1-0b-T7 a message sliced by code unit is cut", async ({ browser }) => {
  const c = await measureLocale(browser, `<p data-el="seed.cut">⟦åƀç</p>`);
  expect(found(c, "cut", "seed.cut")).toBe(true);
});

test("UX1-0b-T8 margin-left where margin-inline-start belongs breaks the mirror", async ({
  browser,
}) => {
  const body = `<div data-el="seed.box" style="margin-left:20px;width:100px;height:20px">⟦ƀöẋ⟧</div>`;
  const rtl = await measureLocale(browser, body, { lang: "ar-XB", dir: "rtl", width: 640 });
  const ltr = await measureLocale(browser, body, { lang: "ar-XB", dir: "ltr", width: 640 });
  const bad = mirrorFindings(rtl.boxes, ltr.boxes, 640, "seed");
  expect(bad.map((f) => `${f.el} ${f.kind}`)).toContain("seed.box mirror");
  const good = `<div data-el="seed.box" style="margin-inline-start:20px;width:100px;height:20px">⟦ƀöẋ⟧</div>`;
  const [r2, l2] = [
    await measureLocale(browser, good, { lang: "ar-XB", dir: "rtl", width: 640 }),
    await measureLocale(browser, good, { lang: "ar-XB", dir: "ltr", width: 640 }),
  ];
  expect(mirrorFindings(r2.boxes, l2.boxes, 640, "seed").map((f) => f.el)).not.toContain(
    "seed.box",
  );
});

test("UX1-0b-T9 Thai in a box one em high, its overflow hidden, has its glyphs clipped", async ({
  browser,
}) => {
  const c = await measureLocale(
    browser,
    `<p data-el="seed.thai" lang="th" style="font-size:24px;line-height:1em;height:1em;overflow:hidden">ญี่ปุ่นปู่ฎฏ</p>`,
    { lang: "th" },
  );
  expect(found(c, "glyph-clip", "seed.thai")).toBe(true);
});

test("UX1-0b-T10 wrapped Devanagari at line height 1.1 is a line-height finding", async ({
  browser,
}) => {
  const c = await measureLocale(
    browser,
    `<p data-el="seed.hi" lang="hi" style="width:120px;font-size:16px;line-height:1.1">सभी मनुष्यों को गौरव और अधिकारों के मामले में जन्मजात स्वतन्त्रता</p>`,
    { lang: "hi" },
  );
  expect(found(c, "line-height", "seed.hi")).toBe(true);
});

test("UX1-0b-T11 a field that submits on Enter while composing is a composing failure", async ({
  browser,
}, info) => {
  // Engine platform limit: CDP's input methods are Chromium's only; WebKitGTK's are UX1-D's walk.
  test.skip(info.project.name !== "chromium", "CDP Input.imeSetComposition is Chromium's");
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.setContent(`<!doctype html><html lang="ja"><body>
    <input data-el="seed.field" aria-label="⟦ƒîéļð⟧">
    <script>document.querySelector("input").addEventListener("keydown", (e) => {
      if (e.key === "Enter") e.target.remove(); });</script></body></html>`);
  const cdp = await context.newCDPSession(page);
  const keys = await compositionKeys(page, cdp, page.locator('[data-el="seed.field"]'));
  await context.close();
  expect(keys.acted).toContain("Enter");
});

test("UX1-0b-T12 user content in an ellipsis with its tooltip and name passes, chrome beside it does not", async ({
  browser,
}) => {
  const c = await measureLocale(
    browser,
    `<p data-el="seed.user" title="main.typ" aria-label="main.typ" style="width:20px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis">main.typ</p>
     <p data-el="seed.chrome" style="${CLIP};text-overflow:ellipsis">${LONG}</p>`,
  );
  expect(c.findings.filter((f) => f.check === "H-19").map((f) => `${f.el} ${f.kind}`)).toEqual([
    "seed.chrome truncated",
  ]);
});

test("UX1-0b-T13 « 1 234 % » is formatting, not an unmarked message", async ({ browser }) => {
  const c = await measureLocale(browser, `<p data-el="seed.num">1 234 %</p>`);
  expect(c.findings.filter((f) => f.check === "H-22")).toEqual([]);
});
