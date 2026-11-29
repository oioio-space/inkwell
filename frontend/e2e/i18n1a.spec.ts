// Block I18N1-a (docs/plans/2026-11-29-i18n1a-core.md §2): the MessageFormat 2 catalogs in the real application.
// E1 (French) and E2 (English): the start requests exactly one catalog, its own; the plural messages read as
// before; opening the palette requests no other catalog (rule I-6).
import type { ChildProcess } from "node:child_process";
import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Browser, Page } from "@playwright/test";
import { expect, test } from "./fixtures";
import { clear, editor, typeAtEnd } from "./helpers";
import { startInstance, stopInstance } from "./instance";
import { SPARE_PORT, SPARE_URL } from "./ports";

test.beforeEach(() => test.setTimeout(120_000));

// Its own instance and profile (I18N1-b, review major 2): the shared instances keep nothing these tests type.
let own: ChildProcess | undefined;
test.beforeAll(async () => {
  test.setTimeout(60_000);
  own = await startInstance(SPARE_PORT, mkdtempSync(join(tmpdir(), "inkwell-e2e-i18n1a-")));
});
test.afterAll(async () => {
  if (own) await stopInstance(own);
});

/** A text each catalog holds and no other script: which catalog a script of the page is. */
const MARKS = { fr: "Aucune commande", en: "No command" } as const;

/** Opens Alice's page in a language, recording which catalog each script it loads holds. */
async function start(browser: Browser, locale: "fr-FR" | "en-US") {
  const context = await browser.newContext({ locale, viewport: { width: 1100, height: 640 } });
  const page = await context.newPage();
  const seen: Promise<string[]>[] = [];
  page.on("response", (res) => {
    if (res.request().resourceType() !== "script") return;
    seen.push(
      res
        .text()
        .then((body) =>
          Object.entries(MARKS).flatMap(([l, mark]) => (body.includes(mark) ? [l] : [])),
        )
        .catch(() => []),
    );
  });
  await page.goto(SPARE_URL);
  await expect(editor(page)).toBeVisible();
  const catalogs = async () => (await Promise.all(seen)).flat().sort();
  return { page, catalogs };
}

async function paletteCount(page: Page, label: string, query: string, said: RegExp) {
  await page.keyboard.press("Control+Shift+P");
  const box = page.getByRole("combobox", { name: label });
  await expect(box).toBeFocused();
  await box.fill(query);
  await expect(page.getByRole("status").filter({ hasText: said })).toHaveCount(1);
  await page.keyboard.press("Escape");
  await expect(box).toBeHidden();
}

test("I18N1a-E1 French start: one catalog, French plurals, no other catalog at the palette's opening", async ({
  browser,
}) => {
  const { page, catalogs } = await start(browser, "fr-FR");
  expect(await catalogs(), "the start's catalogs").toEqual(["fr"]);
  await clear(page);
  await typeAtEnd(page, "un deux trois");
  await expect(page.getByTestId("words")).toHaveText(/^3 mots$/);
  await clear(page);
  await typeAtEnd(page, "seul");
  await expect(page.getByTestId("words")).toHaveText(/^1 mot$/);
  await paletteCount(page, "Rechercher une commande", "a", /^\d+ commandes$/);
  expect(await catalogs(), "after the palette").toEqual(["fr"]);
});

test("I18N1a-E2 English start: one catalog, English plurals, no other catalog at the palette's opening", async ({
  browser,
}) => {
  const { page, catalogs } = await start(browser, "en-US");
  expect(await catalogs(), "the start's catalogs").toEqual(["en"]);
  await clear(page);
  await typeAtEnd(page, "one two three");
  await expect(page.getByTestId("words")).toHaveText(/^3 words$/);
  await clear(page);
  await typeAtEnd(page, "alone");
  await expect(page.getByTestId("words")).toHaveText(/^1 word$/);
  await paletteCount(page, "Search for a command", "a", /^\d+ commands$/);
  expect(await catalogs(), "after the palette").toEqual(["en"]);
});
