import { rmSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import type { Page } from "@playwright/test";
import { docsRoot, mainTypIn } from "../disk";
import { expect, test } from "../fixtures";
import { clear, docText, open, pair, resizeViewport, typeAtEnd } from "../helpers";
import { ALICE_PORT, ALICE_URL, BOB_URL } from "../ports";

// E2E4g (docs/plans/2026-12-16-e2e4g-header-and-sides-fit.md): the header and the side panels fit the window.

test.describe.configure({ timeout: 150_000 });

const HEADER = '[data-el="header.bar"]';
const drawer = (p: Page) => p.getByTestId("history-drawer");
const files = (p: Page) => p.locator('aside[data-side="start"]');
const filesButton = (p: Page) => p.locator('header [data-cmd="app.sidebar"]');
const review = (p: Page) => p.locator('header [data-cmd="app.review"]');
const menuButton = (p: Page) => p.getByRole("button", { name: "Menu principal" });

const resize = (p: Page, width: number) => resizeViewport(p, { width, height: 640 });
const reviewChord = (p: Page) => p.keyboard.press("ControlOrMeta+Shift+h");

test("E2E4g-1 every header control is inside the window and hit by its own point, from 1280 to 360 px", async ({
  browser,
}) => {
  /**
   * What the person can reach in the header at the window's width: each drawn button's box against the window's
   * edge and the point at its centre (`elementFromPoint`) against the button itself, and the header's text boxes
   * against one another. Empty when everything is in order; each fault is named.
   */
  const headerFaults = (p: Page) =>
    p.evaluate((sel) => {
      const bar = document.querySelector(sel);
      if (!bar) return ["no header"];
      const drawn = (e: Element) =>
        e.getClientRects().length > 0 && e.getBoundingClientRect().width > 0;
      const name = (e: Element) =>
        e.getAttribute("data-cmd") ?? e.getAttribute("data-el") ?? e.tagName;
      const faults: string[] = [];
      const boxes: [string, DOMRect][] = [];
      for (const b of bar.querySelectorAll("button")) {
        if (!drawn(b)) continue;
        const r = b.getBoundingClientRect();
        if (r.left < -0.5 || r.right > window.innerWidth + 0.5)
          faults.push(
            `${name(b)} outside the window (${r.left}..${r.right} of ${window.innerWidth})`,
          );
        const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
        if (!hit || !(b.contains(hit) || (hit.contains(b) && hit === b)))
          faults.push(`${name(b)} hit ${hit ? name(hit) : "nothing"}`);
        boxes.push([name(b), r]);
      }
      for (const e of bar.querySelectorAll("h1, small, .status")) {
        if (drawn(e)) boxes.push([name(e), e.getBoundingClientRect()]);
      }
      for (const [i, [a, ra]] of boxes.entries())
        for (const [b, rb] of boxes.slice(i + 1)) {
          const w = Math.min(ra.right, rb.right) - Math.max(ra.left, rb.left);
          const h = Math.min(ra.bottom, rb.bottom) - Math.max(ra.top, rb.top);
          if (w > 1 && h > 1) faults.push(`${a} overlaps ${b}`);
        }
      return faults;
    }, HEADER);

  /** The commands the header draws now, by their `data-cmd`. */
  const drawnCommands = (p: Page) =>
    p.evaluate((sel) => {
      const bar = document.querySelector(sel);
      return [...(bar?.querySelectorAll<HTMLElement>("button[data-cmd]") ?? [])]
        .filter((b) => b.getClientRects().length > 0)
        .map((b) => b.dataset.cmd as string)
        .sort();
    }, HEADER);

  async function audit(p: Page, label: string) {
    await expect.poll(() => headerFaults(p), { message: label }).toEqual([]);
    for (const b of [
      filesButton(p),
      p.getByRole("button", { name: "Partager" }),
      p.getByRole("button", { name: "Menu principal" }),
    ])
      await expect(b, label).toBeVisible();
  }

  const page = await open(browser, ALICE_URL);
  try {
    await resize(page, 1280);
    await audit(page, "1280 px");
    const before = await drawnCommands(page);
    for (const width of [1280, 1100, 900, 700, 560, 400, 360]) {
      await resize(page, width);
      await audit(page, `${width} px, files by its setting`);
      await reviewChord(page);
      await expect(drawer(page)).toBeVisible();
      await audit(page, `${width} px, drawer open`);
      expect(await page.evaluate(() => innerWidth)).toBe(width);
      await reviewChord(page);
      await expect(drawer(page)).toBeHidden();
      await audit(page, `${width} px, drawer closed`);
      if (width < 900) {
        await filesButton(page).click();
        await expect(files(page)).toBeVisible();
        await audit(page, `${width} px, files overlay open`);
        await filesButton(page).click();
        await expect(files(page)).toHaveCount(0);
      }
    }
    // Back up: every control that was drawn at 1280 px is drawn again.
    await resize(page, 1280);
    await audit(page, "back at 1280 px");
    await expect.poll(() => drawnCommands(page)).toEqual(before);
  } finally {
    await page.context().close();
  }
});

test("E2E4g-2 at 400 px « Relire » and « Voir les personnes » are in the main menu once, and « Relire » opens the drawer", async ({
  browser,
}) => {
  const page = await open(browser, ALICE_URL);
  try {
    const item = (cmd: string) => page.locator(`[data-el="menu.main.panel"] [data-cmd="${cmd}"]`);
    // Wide enough, the header holds them: the menu does not list them again.
    await resize(page, 1280);
    await menuButton(page).click();
    await expect(page.locator('[data-el="menu.main.panel"]')).toBeVisible();
    await expect(item("app.review")).toHaveCount(0);
    await expect(item("app.people")).toHaveCount(0);
    await page.keyboard.press("Escape");
    await resize(page, 400);
    await expect(review(page)).toHaveCount(1);
    await expect.poll(() => review(page).isVisible()).toBe(false);
    await menuButton(page).click();
    await expect(item("app.review")).toHaveCount(1);
    await expect(item("app.review")).toContainText("Relire");
    await expect(item("app.people")).toHaveCount(1);
    await expect(item("app.people")).toContainText("Voir les personnes");
    await expect(page.getByRole("menu").getByText("Voir les personnes")).toHaveCount(1);
    await item("app.review").click();
    await expect(drawer(page)).toBeVisible();
  } finally {
    await page.context().close();
  }
});

test("E2E4g-3 the drawer sits in the work area: it pushes the panes at 1280 px, overlays them at 1100 and 400 px", async ({
  browser,
}) => {
  const page = await open(browser, ALICE_URL);
  const box = (sel: string) =>
    page.evaluate((s) => {
      const r = document.querySelector(s)?.getBoundingClientRect();
      return r ? { left: r.left, right: r.right, top: r.top, bottom: r.bottom } : undefined;
    }, sel);
  try {
    for (const width of [1280, 1100, 400]) {
      await resize(page, width);
      await reviewChord(page);
      await expect(drawer(page)).toBeVisible();
      const label = `${width} px`;
      const side = await box('[data-testid="history-drawer"]');
      const header = await box('[data-el="header.bar"]');
      const status = await box('[data-el="status.bar"]');
      const source = await box(".side-source");
      if (!side || !header || !status || !source) throw new Error(`${label}: a region is missing`);
      // Never over the header or the status bar: in the work area between them.
      expect(side.top, label).toBeGreaterThanOrEqual(header.bottom - 1);
      expect(side.bottom, label).toBeLessThanOrEqual(status.top + 1);
      if (width === 1280)
        expect(source.right, `${label}: the panes end where the drawer starts`).toBeLessThanOrEqual(
          side.left + 1,
        );
      else
        expect(source.right, `${label}: the drawer overlays the panes`).toBeGreaterThan(
          side.left + 1,
        );
      // A point inside it hits it, whatever lies under.
      const hit = await page.evaluate(
        ([x, y]) =>
          !!document
            .elementFromPoint(x as number, y as number)
            ?.closest('[data-testid="history-drawer"]'),
        [side.left + 40, (side.top + side.bottom) / 2],
      );
      expect(hit, `${label}: a point inside the drawer hits it`).toBe(true);
      // The header and the status bar stay hit by themselves.
      const bars = await page.evaluate(
        ([a, b]) =>
          [a, b].map((s) => {
            const r = document.querySelector(s as string)?.getBoundingClientRect();
            return (
              !!r &&
              !!document.elementFromPoint(r.left + 4, r.top + r.height / 2)?.closest(s as string)
            );
          }),
        ['[data-el="header.bar"]', 'footer[data-el="status.bar"]'],
      );
      expect(bars, `${label}: header and status bar hit`).toEqual([true, true]);
      await reviewChord(page);
      await expect(drawer(page)).toBeHidden();
    }
  } finally {
    await page.context().close();
  }
});

test("E2E4g-4 at 700 px the files side is an overlay: closed at first, one at a time, Escape, a press outside, the setting kept", async ({
  browser,
}) => {
  const alice = await open(browser, ALICE_URL);
  const bob = await open(browser, BOB_URL, true);
  // A file besides main.typ, which has no actions menu: the test brings its own, whatever ran before it.
  const notes = join(dirname(mainTypIn(join(docsRoot, String(ALICE_PORT)))), "e2e4g-notes.md");
  writeFileSync(notes, "# Notes\n");
  /** What the point at the centre of `loc` hits is `loc`'s own element or one inside it. */
  const hits = (loc: ReturnType<Page["locator"]>) =>
    loc.evaluate((el) => {
      const r = el.getBoundingClientRect();
      const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
      return !!hit && el.contains(hit);
    });
  try {
    await clear(bob);
    await pair(alice, bob);
    await typeAtEnd(bob, "Ajout de Bob.\n");
    await expect.poll(() => docText(alice), { timeout: 20_000 }).toContain("Ajout de Bob");
    // By its setting the files side is open at 1100 px.
    await expect(files(alice)).toBeVisible();
    await resize(alice, 700);
    // Narrow: it starts closed, and its button says so.
    await expect(files(alice)).toHaveCount(0);
    await expect(filesButton(alice)).toHaveAttribute("aria-pressed", "false");
    // Its button opens it over the work area, and the button is still hit.
    await filesButton(alice).click();
    await expect(files(alice)).toBeVisible();
    await expect(filesButton(alice)).toHaveAttribute("aria-pressed", "true");
    expect(await hits(filesButton(alice))).toBe(true);
    const over = await alice.evaluate(() => {
      const a = document.querySelector('aside[data-side="start"]')?.getBoundingClientRect();
      const m = document.querySelector('[data-el="shell.main"]')?.getBoundingClientRect();
      const h = document.querySelector('[data-el="header.bar"]')?.getBoundingClientRect();
      if (!a || !m || !h) return false;
      const hit = document.elementFromPoint(a.left + 20, m.top + 60);
      return (
        a.left < m.left + 1 &&
        a.right > m.left &&
        a.top >= h.bottom - 1 &&
        !!hit?.closest('aside[data-side="start"]')
      );
    });
    expect(over, "the files overlay lies over the work area, under the header").toBe(true);
    // With it open, the main menu opens above it, an item of it is hit and runs.
    await alice.getByRole("button", { name: "Menu principal" }).click();
    const about = alice.locator('[data-el="menu.main.panel"] [data-cmd="app.about"]');
    await expect(about).toBeVisible();
    expect(await hits(about)).toBe(true);
    await about.click();
    await expect(alice.getByRole("dialog", { name: "À propos" })).toBeVisible();
    await alice.keyboard.press("Escape");
    await expect(alice.getByRole("dialog", { name: "À propos" })).toBeHidden();
    // One overlay at a time: opening « Relire » closes it.
    await expect(files(alice)).toBeVisible();
    await expect(review(alice)).toHaveAccessibleName(/Relire/);
    await review(alice).click();
    await expect(drawer(alice)).toBeVisible();
    await expect(files(alice)).toHaveCount(0);
    // …and the reverse.
    await filesButton(alice).click();
    await expect(files(alice)).toBeVisible();
    await expect(drawer(alice)).toHaveCount(0);
    // Escape inside it closes it, and the files button has the focus.
    await files(alice).locator("button, [tabindex='0']").first().focus();
    await alice.keyboard.press("Escape");
    await expect(files(alice)).toHaveCount(0);
    await expect(filesButton(alice)).toBeFocused();
    // A menu inside it goes first: one Escape closes the menu, the next the overlay.
    await filesButton(alice).click();
    await expect(files(alice)).toBeVisible();
    const actions = files(alice).locator('[data-el="files.actions"]').first();
    await actions.click();
    await expect(actions).toHaveAttribute("aria-expanded", "true");
    await alice.keyboard.press("Escape");
    await expect(actions).toHaveAttribute("aria-expanded", "false");
    await expect(files(alice)).toBeVisible();
    await actions.focus();
    await alice.keyboard.press("Escape");
    await expect(files(alice)).toHaveCount(0);
    // A press on the work area closes it.
    await filesButton(alice).click();
    await expect(files(alice)).toBeVisible();
    await alice.mouse.click(600, 400);
    await expect(files(alice)).toHaveCount(0);
    // A press inside a dialog opened from the drawer overlay does not close it.
    await review(alice).click();
    await expect(drawer(alice)).toBeVisible();
    await drawer(alice).getByRole("tab", { name: "Historique" }).click();
    await alice
      .getByRole("listbox", { name: "Moments de l'historique" })
      .getByRole("option", { name: /^Bob/ })
      .first()
      .click();
    await alice.getByRole("button", { name: "Voir les changements" }).click();
    const view = alice.getByTestId("diff-view");
    await expect(view).toBeVisible();
    const box = await view.boundingBox();
    if (!box) throw new Error("the diff view has no box");
    await alice.mouse.click(box.x + box.width / 2, box.y + 12);
    await expect(view).toBeVisible();
    await expect(drawer(alice)).toBeVisible();
    await alice.keyboard.press("Escape");
    await expect(view).toBeHidden();
    await expect(drawer(alice)).toBeVisible();
    await reviewChord(alice);
    await expect(drawer(alice)).toHaveCount(0);
    // The narrow presses never wrote the setting: at 1100 px the side is open as it was.
    await resize(alice, 1100);
    await expect(files(alice)).toBeVisible();
    // The person closes it at 1100 px (that writes the setting); the narrow overlay opens and closes; it stays closed.
    await filesButton(alice).click();
    await expect(files(alice)).toHaveCount(0);
    await resize(alice, 700);
    await filesButton(alice).click();
    await expect(files(alice)).toBeVisible();
    await resize(alice, 1100);
    await expect(files(alice)).toHaveCount(0);
    await filesButton(alice).click();
    await expect(files(alice)).toBeVisible();
  } finally {
    rmSync(notes, { force: true });
    await alice.context().close();
    await bob.context().close();
  }
});

test("UX-E2E4g-1 and 2 below 900 px an overlay takes the focus, Escape from its header button closes it, Tab past its end closes it", async ({
  browser,
}) => {
  const page = await open(browser, ALICE_URL);
  const focusIn = (sel: string) => page.evaluate((s) => !!document.activeElement?.closest(s), sel);
  try {
    await resize(page, 400);
    // The files overlay takes the focus as it opens: Tab then moves in its list, not through the header again.
    await filesButton(page).click();
    await expect(files(page)).toBeVisible();
    await expect.poll(() => focusIn('aside[data-side="start"]')).toBe(true);
    // Escape from the header's button closes it too, and the focus stays on that button.
    await filesButton(page).focus();
    await page.keyboard.press("Escape");
    await expect(files(page)).toHaveCount(0);
    await expect(filesButton(page)).toBeFocused();
    // The drawer opened from the main menu takes the focus.
    await menuButton(page).click();
    await page.locator('[data-el="menu.main.panel"] [data-cmd="app.review"]').click();
    await expect(drawer(page)).toBeVisible();
    await expect.poll(() => focusIn('[data-testid="history-drawer"]')).toBe(true);
    // Tab past its end: the focus lands on what it covered, so it closes and that control is seen.
    for (let i = 0; i < 60 && (await focusIn('[data-testid="history-drawer"]')); i++)
      await page.keyboard.press("Tab");
    await expect(drawer(page)).toHaveCount(0);
    const seen = await page.evaluate(() => {
      const a = document.activeElement;
      if (!a || a === document.body) return "nothing focused";
      const r = a.getBoundingClientRect();
      const hit = document.elementFromPoint(
        r.left + Math.min(4, r.width / 2),
        r.top + r.height / 2,
      );
      return hit && (a.contains(hit) || hit.contains(a)) ? "seen" : `covered by ${hit?.tagName}`;
    });
    expect(seen).toBe("seen");
  } finally {
    await page.context().close();
  }
});
