// TY1 (docs/plans/2026-12-03-ty1-write-deadline.md): a typed key reaches the document, hence the
// other person, when the window stops painting; a window that paints keeps the after-paint write.

import type { Browser, Page } from "@playwright/test";
import { expect, test } from "./fixtures";
import { clear, editor, pair } from "./helpers";
import { ALICE_URL, BOB_URL } from "./ports";

interface Instrumented {
  __hold: boolean;
  __held: number;
  __inkwellTypedWrites?: () => { paint: number; deadline: number };
  __inkwellSaveNow?: () => Promise<void>;
}

/** The compositor withholding frames, on a switch: every animation frame callback then waits for ever. */
function holdableFrames(): void {
  const w = window as unknown as Instrumented;
  const frame = window.requestAnimationFrame.bind(window);
  w.__hold = false;
  w.__held = 0;
  window.requestAnimationFrame = (callback) => {
    if (!w.__hold) return frame(callback);
    w.__held++;
    return 0;
  };
}

/** An instance on an empty document; `stallable`: its frames can be held, its timers run ahead. */
async function openEmpty(browser: Browser, url: string, stallable = false): Promise<Page> {
  const context = await browser.newContext({
    locale: "fr-FR",
    viewport: { width: 1100, height: 640 },
  });
  if (stallable) {
    // Installed in this order: the switch wraps the clock's frames.
    await context.clock.install();
    await context.addInitScript(holdableFrames);
  }
  const page = await context.newPage();
  await page.goto(url);
  // Keys typed before the editor is writable are lost.
  await expect(page.locator('.cm-content:not([aria-readonly="true"])')).toBeVisible();
  await clear(page);
  return page;
}

const typedWrites = (p: Page) =>
  p.evaluate(() => {
    const read = (window as unknown as Instrumented).__inkwellTypedWrites;
    if (!read) throw new Error("no __inkwellTypedWrites (build with VITE_E2E_OBSERVE=1)");
    return read();
  });

test("TY1-E1 a key typed in a window that stops painting reaches the other person", async ({
  browser,
}) => {
  const alice = await openEmpty(browser, ALICE_URL, true);
  const bob = await openEmpty(browser, BOB_URL);
  await pair(alice, bob);

  await editor(alice).click();
  await alice.keyboard.type("Bonjour ");
  await expect(editor(bob)).toContainText("Bonjour ");

  // Her page's own time passes: the claim (2 s after her typing) and the autosave it arms (1 s)
  // run, and nothing of her page is left to write. Then the case that matters: one last key, which
  // nothing answers (no completion for « . »), in a window that stops painting.
  await alice.clock.runFor(5_000);
  const before = await typedWrites(alice);
  await alice.evaluate(() => {
    (window as unknown as Instrumented).__hold = true;
  });
  await alice.keyboard.type(".");
  await expect(editor(bob)).toContainText("Bonjour .");

  const seen = await alice.evaluate(() => ({
    held: (window as unknown as Instrumented).__held,
    visible: document.visibilityState,
    focused: document.activeElement?.classList.contains("cm-content"),
  }));
  expect(seen.held).toBeGreaterThan(0);
  expect(seen.visible).toBe("visible");
  expect(seen.focused).toBe(true);
  expect((await typedWrites(alice)).deadline).toBeGreaterThan(before.deadline);
});

test("TY1-E2 a window that paints writes after the paint, and every key is in the document", async ({
  browser,
}) => {
  const page = await openEmpty(browser, ALICE_URL);
  await editor(page).click();
  const before = await typedWrites(page);
  const text = "abcdefghij".repeat(6);
  await page.keyboard.type(text, { delay: 40 });
  await expect(editor(page)).toHaveText(text);
  expect((await typedWrites(page)).paint).toBeGreaterThan(before.paint);
  // Every key is in the document: what a save stores is what a reload shows.
  await page.evaluate(() => {
    const save = (window as unknown as Instrumented).__inkwellSaveNow;
    if (typeof save !== "function") throw new Error("no __inkwellSaveNow (VITE_E2E_OBSERVE=1)");
    return save();
  });
  await page.reload();
  await expect(editor(page)).toHaveText(text);
});
