// Block I18N1-b (docs/plans/2026-11-29-i18n1b-language.md §2): one language, negotiated by Go and written into the
// page; « Langue de l'interface » in the Preferences, applied live and kept on the device. Each test runs its own
// instance on a fresh profile: the choice it writes must not reach the other specs.
import { mkdtempSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Page } from "@playwright/test";
import { expect, test } from "./fixtures";
import { editor } from "./helpers";
import { startInstance, stopInstance } from "./instance";
import { SPARE_PORT, SPARE_URL } from "./ports";

test.beforeEach(() => test.setTimeout(120_000));

const catalog = (l: string): Record<string, string> =>
  JSON.parse(readFileSync(`src/i18n/${l}.json`, "utf8"));
const fr = catalog("fr");
const en = catalog("en");
/** The French texts that English writes otherwise, without placeholders, of four characters or more. */
const frenchOnly = new Set(
  Object.keys(fr)
    .filter((k) => !/[{}]/.test(`${fr[k]}${en[k]}`) && fr[k] !== en[k] && (fr[k] ?? "").length >= 4)
    .map((k) => fr[k] as string),
);

/** Every visible text, accessible name, title and placeholder of the page (the editor's content aside). */
const shownTexts = (page: Page) =>
  page.evaluate(() => {
    const out: string[] = [];
    const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let n = walk.nextNode(); n; n = walk.nextNode()) {
      if (n.parentElement?.closest(".cm-content")) continue;
      const s = (n.textContent ?? "").trim();
      if (s) out.push(s);
    }
    for (const el of document.querySelectorAll("[aria-label],[title],[placeholder]"))
      for (const a of ["aria-label", "title", "placeholder"]) {
        const v = el.getAttribute(a)?.trim();
        if (v) out.push(v);
      }
    return out;
  });

// A page request sends no Accept-Language of its own: the browser's, as the page loads it.
const FRENCH = { headers: { "Accept-Language": "fr-FR,fr;q=0.9" } };

async function own() {
  const instance = await startInstance(
    SPARE_PORT,
    mkdtempSync(join(tmpdir(), "inkwell-e2e-i18n1b-")),
  );
  return { stop: () => stopInstance(instance) };
}

async function openPreferences(page: Page, menu: string, item: string) {
  await page.getByRole("button", { name: menu }).click();
  await page.getByRole("menuitem", { name: item }).click();
}

test("I18N1b-E1 the language setting: the system's French, English at once and kept, then the system again", async ({
  browser,
}) => {
  const { stop } = await own();
  try {
    const page = await (
      await browser.newContext({ locale: "fr-FR", viewport: { width: 1100, height: 640 } })
    ).newPage();
    const served = await page.request.get(SPARE_URL, FRENCH);
    expect(await served.text()).toContain('<html lang="fr" dir="ltr">');
    await page.goto(SPARE_URL);
    await expect(editor(page)).toBeVisible();
    await openPreferences(page, "Menu principal", "Préférences");
    const row = page.getByRole("combobox", { name: "Langue de l'interface" });
    await expect(row).toBeEnabled();
    await expect(row).toHaveValue("system");
    expect(await row.locator("option").allTextContents()).toEqual([
      "Langue du système (Français)",
      "English",
      "Français",
    ]);

    await row.selectOption("en");
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
    await expect(page.locator("html")).toHaveAttribute("dir", "ltr");
    await expect(page.getByRole("heading", { name: "Preferences" })).toBeVisible();
    await expect(page.getByRole("combobox", { name: "Interface language" })).toHaveValue("en");
    // No text of the old language left on screen: the window, the dialog, the status bar (rule L-7).
    const left = (await shownTexts(page)).filter((s) => frenchOnly.has(s));
    expect(left, "French texts still shown after the switch").toEqual([]);
    await page.keyboard.press("Escape");
    await page.keyboard.press("Control+Shift+P");
    await expect(page.getByRole("combobox", { name: "Search for a command" })).toBeFocused();
    await page.keyboard.press("Escape");

    // Kept on the device: a reload stays English, written so by Go before any script.
    await page.reload();
    await expect(editor(page)).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
    expect(await (await page.request.get(SPARE_URL, FRENCH)).text()).toContain(
      '<html lang="en" dir="ltr">',
    );
    await openPreferences(page, "Main menu", "Preferences");
    await page.getByRole("combobox", { name: "Interface language" }).selectOption("system");
    await expect(page.locator("html")).toHaveAttribute("lang", "fr");
    await expect(page.getByRole("heading", { name: "Préférences" })).toBeVisible();
  } finally {
    await stop();
  }
});

test("I18N1b-E2 the served page carries Go's answer for each Accept-Language", async ({
  playwright,
}) => {
  const { stop } = await own();
  try {
    const api = await playwright.request.newContext();
    for (const [accept, lang] of [
      ["fr-CA,fr;q=0.9", "fr"],
      ["en-GB", "en"],
      ["de-DE,de;q=0.9", "en"],
      ["zh-TW", "en"],
      ["", "en"],
    ] as const) {
      const html = await (
        await api.get(SPARE_URL, { headers: { "Accept-Language": accept } })
      ).text();
      const chain = lang === "fr" ? "fr en" : "en fr";
      expect(html, accept).toContain(`<html lang="${lang}" dir="ltr">`);
      expect(html, accept).toContain(`<meta name="ui-locales" content="${chain}" />`);
    }
    await api.dispose();
  } finally {
    await stop();
  }
});
