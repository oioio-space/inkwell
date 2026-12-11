import { mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { join, resolve } from "node:path";
import { test as base, expect } from "../fixtures";
import { clear, open } from "../helpers";
import { startInstance, stopInstance } from "../instance";
import { CAROL_PORT, SPARE_PORT } from "../ports";

// UX-VER-3 (walkthrough 2026-12-10, PQ1d2c6): at 360 px the field of the verification step overflowed its row, as the
// join address does. Root: `.field { flex: 0 1 220px }`, a flex item whose `min-width: auto` keeps it wider than a
// narrow row that never wraps. Expected (PQ1d2c4d): a row with a field wraps it under its label, and a field keeps at
// least 160 px; nothing of the dialog extends past its box.
const ALICE_URL = `http://127.0.0.1:${SPARE_PORT}/`;
const BOB_URL = `http://127.0.0.1:${CAROL_PORT}/`;
const scratchRoot = resolve(import.meta.dirname, "../../../.task/e2e");

const test = base.extend<{ instances: undefined }>({
  instances: [
    // biome-ignore lint/correctness/noEmptyPattern: Playwright reads a fixture's dependencies from this pattern
    async ({}, use) => {
      mkdirSync(scratchRoot, { recursive: true });
      const dirs = [0, 1].map(() => mkdtempSync(join(scratchRoot, "ux-ver3-")));
      const alice = await startInstance(SPARE_PORT, dirs[0], { env: { INKWELL_LAN: "1" } });
      const bob = await startInstance(CAROL_PORT, dirs[1], { env: { INKWELL_LAN: "1" } });
      try {
        await use();
      } finally {
        await Promise.all([stopInstance(alice), stopInstance(bob)]);
        for (const d of dirs) rmSync(d, { recursive: true, force: true });
      }
    },
    { auto: true },
  ],
});

/** What overflows its own box inside the dialog, and the width of each field in it. */
async function measure(dialog: import("@playwright/test").Locator) {
  return dialog.evaluate((root) => {
    const all = [root, ...root.querySelectorAll("*")] as HTMLElement[];
    return {
      overflowing: all
        // The close button's 44 px target overhangs the header by design, inside the dialog's own padding.
        .filter((el) => el.tagName !== "HEADER" && el.scrollWidth > el.clientWidth)
        .map(
          (el) => `${el.tagName.toLowerCase()}.${el.className} ${el.scrollWidth}>${el.clientWidth}`,
        ),
      fields: [...root.querySelectorAll<HTMLElement>(".field")].map(
        (el) => el.getBoundingClientRect().width,
      ),
    };
  });
}

test("UX-VER-3 at 360 px the verification step and the join card fit their dialog, every field at least 160 px", async ({
  browser,
}) => {
  test.setTimeout(120_000);
  const alice = await open(browser, ALICE_URL);
  await clear(alice);
  await alice.getByRole("button", { name: "Partager" }).click();
  await alice.getByTestId("nearby-visible").check();
  await expect(alice.getByTestId("nearby-visible")).toBeChecked();

  const bob = await open(browser, BOB_URL, true);
  await clear(bob);
  await bob.setViewportSize({ width: 360, height: 640 });
  await bob.getByRole("button", { name: "Partager" }).click();
  const dialog = bob.getByRole("dialog").first();
  await expect(dialog).toBeVisible();

  // The join card, with its address field.
  const card = await measure(dialog);
  expect(card.fields.length).toBeGreaterThan(0);
  expect(card.overflowing, "the share dialog at 360 px").toEqual([]);
  for (const width of card.fields) expect(width).toBeGreaterThanOrEqual(160);

  // The verification step, with the field of the host's four words.
  const choose = dialog
    .getByTestId("ask-join")
    .getByRole("button", { name: "Demander à rejoindre" });
  for (let attempt = 0; attempt < 6; attempt++) {
    await bob.getByTestId("ask-search").click();
    try {
      await expect(choose.first()).toBeVisible({ timeout: 3_000 });
      break;
    } catch {
      if (attempt === 5) throw new Error("No nearby row appeared after six searches");
    }
  }
  await choose.first().click();
  await expect(bob.getByTestId("ask-entry")).toBeVisible();
  const verify = await measure(dialog);
  await test
    .info()
    .attach("UX-VER-3-Bob-360", { body: await bob.screenshot(), contentType: "image/png" });
  expect(verify.overflowing, "the verification step at 360 px").toEqual([]);
  expect(verify.fields.length).toBeGreaterThan(0);
  for (const width of verify.fields) expect(width).toBeGreaterThanOrEqual(160);
});
