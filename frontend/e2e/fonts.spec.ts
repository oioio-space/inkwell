// Block UX1-0b2 (docs/plans/2026-12-01-ux10b2-bundled-fonts.md): the interface carries Adwaita Sans and Adwaita Mono,
// and the header never overlaps. A face declared by @font-face is fetched only when some text needs it, so a face
// whose status is « loaded » is one the page renders with.
import { expect, test } from "./fixtures";
import { open, typeAtEnd } from "./helpers";
import { ALICE_URL } from "./ports";

test("UX1-0b2-F1 both bundled families are loaded and used by the header title and an editor line", async ({
  browser,
  browserName,
}) => {
  const page = await open(browser, ALICE_URL);
  await typeAtEnd(page, "x");
  await page.evaluate(() => document.fonts.ready);
  const faces = await page.evaluate(() =>
    [...document.fonts].map((f) => ({
      family: f.family.replaceAll('"', ""),
      weight: f.weight,
      style: f.style,
      status: f.status,
    })),
  );
  const loaded = (family: string, weight: string) =>
    faces.some(
      (f) =>
        f.family === family && f.weight === weight && f.style === "normal" && f.status === "loaded",
    );
  expect(loaded("Adwaita Sans", "700"), JSON.stringify(faces)).toBe(true); // the header title (700)
  expect(loaded("Adwaita Sans", "400"), JSON.stringify(faces)).toBe(true); // the interface's text
  expect(loaded("Adwaita Mono", "400"), JSON.stringify(faces)).toBe(true); // the editor's lines
  const family = (selector: string) =>
    page
      .locator(selector)
      .first()
      .evaluate((el) => getComputedStyle(el).fontFamily);
  expect(await family('[data-el="header.title"]')).toMatch(/^"?Adwaita Sans"?,/);
  expect(await family(".cm-line")).toMatch(/^"?Adwaita Mono"?,/);
  // In Chromium, the fonts that actually drew the nodes' glyphs: a custom (web) font, not a system one.
  if (browserName === "chromium") {
    const cdp = await page.context().newCDPSession(page);
    await cdp.send("DOM.enable");
    await cdp.send("CSS.enable");
    const { root } = await cdp.send("DOM.getDocument", { depth: -1 });
    for (const [selector, family] of [
      ['[data-el="header.title"]', "Adwaita Sans"],
      [".cm-line", "Adwaita Mono"],
    ] as const) {
      const { nodeId } = await cdp.send("DOM.querySelector", { nodeId: root.nodeId, selector });
      const { fonts } = await cdp.send("CSS.getPlatformFontsForNode", { nodeId });
      expect(fonts, selector).toContainEqual(
        expect.objectContaining({ familyName: family, isCustomFont: true }),
      );
    }
  }
});

test("UX1-0b2-H1 at 640 px with long texts no header element overlaps another, and the title ends in an ellipsis", async ({
  browser,
}) => {
  const page = await open(browser, ALICE_URL);
  await page.setViewportSize({ width: 640, height: 600 });
  // Texts as long as en-XA's (PL-1 lengthens by 30 % or more): a long document name and status.
  await page.evaluate(() => {
    const set = (sel: string, text: string) => {
      const el = document.querySelector(sel);
      const node = el?.lastChild ?? el;
      if (node) node.textContent = text;
    };
    set(
      '[data-el="header.title"]',
      "[Ŕåþþöŕţ åññûéļ ðû ţŕîƀûñåļ ðé çöɱɱéŕçé ðé ļå ŕéĝîöñ ƀöŕðéļåîšé]",
    );
    set('[data-el="header.subtitle"]', "[ɱåîñ.ţýþ — ðöššîéŕ ðû þŕöĵéţ ţŕåñšɱîš þåŕ ļ'éƀûîþé]");
    set('[data-el="header.status"]', "[Šýñçĥŕöñîšåţîöñ éñ çöûŕš]");
  });
  await page.evaluate(() => document.fonts.ready);
  const boxes = await page.evaluate(() => {
    const header = document.querySelector('[data-el="header.bar"]');
    const els = [
      ...(header?.querySelectorAll(
        ".start > *, .end > *, [data-el='header.title'], [data-el='header.subtitle']",
      ) ?? []),
    ];
    return els
      .map((el) => {
        const r = el.getBoundingClientRect();
        return {
          name: el.getAttribute("data-el") ?? el.className,
          x: r.x,
          y: r.y,
          w: r.width,
          h: r.height,
        };
      })
      .filter((b) => b.w > 0 && b.h > 0);
  });
  const overlaps: string[] = [];
  for (const [i, a] of boxes.entries())
    for (const b of boxes.slice(i + 1)) {
      const w = Math.min(a.x + a.w, b.x + b.w) - Math.max(a.x, b.x);
      const h = Math.min(a.y + a.h, b.y + b.h) - Math.max(a.y, b.y);
      if (w > 0.5 && h > 0.5)
        overlaps.push(`${a.name} × ${b.name}: ${w.toFixed(1)} × ${h.toFixed(1)}`);
    }
  expect(overlaps).toEqual([]);
  const title = page.locator('[data-el="header.title"]');
  expect(await title.evaluate((el) => getComputedStyle(el).textOverflow)).toBe("ellipsis");
  expect(await title.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true);
});
