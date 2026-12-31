import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { seededBytes } from "../disk";
import { expect, test } from "../fixtures";
import { line, type Rig, twoPeople } from "./fm1c1Rig";

// UX-FM1c1-1 (walkthrough 2026-12-31, AR-7): a click or Enter on the row of a file on its way did nothing. It opens:
// the header names it and the view says « Réception… 42 % ». Its row has its « … » menu with the versions.
const PNG = Buffer.from("\x89PNG\r\n\x1a\n", "latin1");
const MIB = 1024 * 1024;

let rig: Rig;

test.beforeAll(async ({ browser }) => {
  rig = await twoPeople(browser);
});
test.afterAll(() => rig?.close());

test("UX-FM1c1-1 a file on its way opens, by click and by Enter, and says where it stands", async () => {
  const { bob } = rig;
  const header = bob.locator('[data-el="header.subtitle"]');
  const view = bob.locator('[data-el="file.view"]');

  writeFileSync(join(rig.dirA, "report.pdf"), seededBytes(Buffer.from("%PDF-1.7\n"), 4 * MIB, 71));
  await line(bob, "report.pdf").getByRole("progressbar").waitFor();
  await bob.locator('[data-path="report.pdf"]').click();
  await expect(header).toContainText("report.pdf");
  await expect(view).toContainText(/Réception… \d+ %/);
  await line(bob, "report.pdf").locator('[data-el="files.actions"]').click();
  await expect(bob.locator('[data-el="files.versions"]')).toBeVisible();
  await bob.keyboard.press("Escape");

  writeFileSync(join(rig.dirA, "photo.png"), seededBytes(PNG, 4 * MIB, 72));
  const row = bob.locator('[data-path="photo.png"]');
  await row.focus();
  await bob.keyboard.press("Enter");
  await expect(header).toContainText("photo.png");
  await expect(view).toContainText(/Réception… \d+ %/);
});
