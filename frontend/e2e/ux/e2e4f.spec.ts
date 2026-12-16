import type { Page } from "@playwright/test";
import { expect, test } from "../fixtures";
import { editor, open, statusOverlaps } from "../helpers";
import { ALICE_URL } from "../ports";

// E2E4f (docs/plans/2026-12-16-e2e4f-status-bar-fit.md): the status bar fits its room, says its count across
// zero, and tells its gestures.

const CLEAN = "= Accueil\n\nBonjour.\n";
const ONE = `${CLEAN}\n#titreInconnu("x")\n`;
// Typst reports the syntax errors of a file together, an unknown name only once.
const TWO = `${CLEAN}\n#let x = (\n\n#let y = )\n`;

const save = (p: Page) => p.keyboard.press("ControlOrMeta+s");
const counter = (p: Page) => p.getByTestId("problems");
const button = (p: Page) => p.locator('[data-el="status.problems"]');

async function withText(page: Page, text: string, errors: string) {
  await editor(page).fill(text);
  await save(page);
  await expect(counter(page)).toHaveAttribute("data-errors", errors, { timeout: 30_000 });
}

/**
 * The slots of each side that the fit hides, against the drop order of the plan (§2): groups extensions,
 * type, file, preview, caret and presence, each from its end. On each side the hidden ones must be a prefix
 * of that order among the slots present (drawn, or hidden by the fit).
 */
const hiddenOutOfOrder = (p: Page) =>
  p.locator("footer.bot").evaluate((bar) => {
    const GROUPS = ["extensions", "type", "file", "preview", "caret", "presence"];
    const sp = bar.querySelector(".sp");
    const bad: string[] = [];
    const slots = [...bar.querySelectorAll<HTMLElement>(":scope > [data-status-item]")];
    for (const side of ["start", "end"]) {
      const mine = slots.filter(
        (s) =>
          (sp ? !!(sp.compareDocumentPosition(s) & Node.DOCUMENT_POSITION_FOLLOWING) : false) ===
          (side === "end"),
      );
      // Present: drawn, or hidden by the fit. A slot another rule hides (the narrow form) or with nothing in
      // it (its item's `when` is false) is not in the fit's order (UX-E2E4f-2).
      const drawn = (s: HTMLElement) =>
        s.dataset.fit === "hidden" ||
        [...s.children].some((c) => c.getBoundingClientRect().width > 0);
      const order = GROUPS.flatMap((g) =>
        mine.filter((s) => s.dataset.group === g && drawn(s)).reverse(),
      );
      const flags = order.map((s) => s.dataset.fit === "hidden");
      const firstShown = flags.indexOf(false);
      if (firstShown >= 0 && flags.slice(firstShown).some(Boolean))
        bad.push(
          `${side}: ${order.map((s, i) => `${s.dataset.statusItem}${flags[i] ? "(hidden)" : ""}`).join(" ")}`,
        );
    }
    return { bad, hidden: slots.filter((s) => s.dataset.fit === "hidden").length };
  });

test("E2E4f-1 the bar fits 900 px with the problems panel open, 600, 400 and 360 px, hiding in order", async ({
  browser,
}) => {
  const page = await open(browser, ALICE_URL);
  try {
    await withText(page, ONE, "1");
    await page.setViewportSize({ width: 900, height: 640 });
    await counter(page).click({ modifiers: ["Shift"] });
    const panel = page.getByRole("region", { name: "Problèmes" });
    await expect(panel).toBeVisible();
    for (const width of [900, 600, 400, 360]) {
      // The panel is open at 900 px only: it takes the room of the bar at the narrower widths.
      if (width === 600) {
        // Closed with its shortcut: at 900 px the drawer's tabs cover the header's « Relire » button (UX-E2E4f-1 → E2E4g).
        await page.keyboard.press("ControlOrMeta+Shift+h");
        await expect(panel).toBeHidden();
      }
      await page.setViewportSize({ width, height: 640 });
      await expect.poll(() => statusOverlaps(page), { message: `${width} px` }).toEqual([]);
      await expect(page.locator('[data-el="status.problems"]'), `${width} px`).toBeVisible();
      await expect(counter(page), `${width} px`).toBeVisible();
      const r = await hiddenOutOfOrder(page);
      expect(r.bad, `${width} px: hidden in drop order`).toEqual([]);
    }
    // A hidden item carries data-fit; at 360 px something has had to go.
    await expect(page.locator('footer.bot [data-fit="hidden"]').first()).toBeAttached();
    await page.setViewportSize({ width: 1200, height: 640 });
    await expect(page.locator('footer.bot [data-fit="hidden"]')).toHaveCount(0);
    await expect.poll(() => statusOverlaps(page)).toEqual([]);
    // A jump of the width, as when a window is restored or tiled: the fit must not count an item another
    // rule already hides as room it made (UX-E2E4f-2).
    await page.setViewportSize({ width: 600, height: 640 });
    await expect.poll(() => statusOverlaps(page), { message: "1200 → 600 px" }).toEqual([]);
  } finally {
    await editor(page).fill("");
  }
});

test("E2E4f-2 the count is spoken across zero only, in the counter's own region", async ({
  browser,
}) => {
  // Four compilations in a row.
  test.slow();
  const page = await open(browser, ALICE_URL);
  try {
    await withText(page, CLEAN, "0");
    await withText(page, ONE, "1");
    await expect(page.getByTestId("problems-speech")).toHaveText(/1 erreur/);
    await withText(page, TWO, "2");
    await expect(counter(page)).toHaveAttribute("data-errors", "2");
    // 1 → 2 crosses no zero: nothing is said, and the region keeps no count the button no longer shows.
    await expect(page.getByTestId("problems-speech")).toHaveText("");
    await withText(page, CLEAN, "0");
    await expect(page.getByTestId("problems-speech")).toHaveText(/Aucun problème/);
  } finally {
    await editor(page).fill("");
  }
});

test("E2E4f-3 the hint and the name offer a next problem only when there is one", async ({
  browser,
}) => {
  const page = await open(browser, ALICE_URL);
  try {
    await withText(page, CLEAN, "0");
    await expect(button(page)).toHaveAttribute("title", /Maj\+clic ou clic droit/);
    await expect(button(page)).not.toHaveAttribute("title", /Problème suivant/);
    await expect(button(page)).not.toHaveAttribute("aria-label", /Problème suivant/);
    await withText(page, ONE, "1");
    await expect(button(page)).toHaveAttribute("title", /Problème suivant.*clic droit/);
    await expect(button(page)).toHaveAttribute("aria-label", /Problème suivant/);
  } finally {
    await editor(page).fill("");
  }
});
