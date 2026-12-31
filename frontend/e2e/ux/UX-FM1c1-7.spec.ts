import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { holdsBytes, seededBytes } from "../disk";
import { expect, test } from "../fixtures";
import { line, type Rig, twoPeople } from "./fm1c1Rig";

// UX-FM1c1-7 (walkthrough 2026-12-31, AR-8): the focus fell to the page after « Plus tard » and « Recevoir le reste ».
// It goes to the status item that brings the question back, then to where she was (here the editor).
const MIB = 1024 * 1024;
const FIRST = seededBytes(Buffer.from("%PDF-1.7\n"), 4 * MIB, 75);
const SECOND = seededBytes(Buffer.from("%PDF-1.7\n"), 3 * MIB, 76);

let rig: Rig;

test.beforeAll(async ({ browser }) => {
  rig = await twoPeople(browser, { INKWELL_TEST_PROJECT_QUOTA: String(6 * MIB) });
});
test.afterAll(() => rig?.close());

test("UX-FM1c1-7 the focus is kept by the answers to the quota question", async () => {
  const { bob } = rig;
  writeFileSync(join(rig.dirA, "first.pdf"), FIRST);
  await line(bob, "first.pdf").waitFor();
  // A file is awaited until its copy is written (AR-2), and is listed before its row's bar goes.
  await line(bob, "first.pdf").getByRole("progressbar").waitFor({ state: "detached" });
  expect(holdsBytes(join(rig.dirB, "first.pdf"), FIRST)).toBe(true);
  writeFileSync(join(rig.dirA, "second.pdf"), SECOND);
  const later = bob.getByRole("button", { name: "Plus tard" });
  await later.waitFor();
  await later.focus();
  await bob.keyboard.press("Enter");
  const paused = bob.locator('button[data-el="status.arrival"]');
  await expect(paused).toBeFocused();
  await bob.keyboard.press("Enter");
  const receive = bob.getByRole("button", { name: "Recevoir le reste" });
  await receive.focus();
  await bob.keyboard.press("Enter");
  await expect(receive).toHaveCount(0);
  await expect(bob.locator(".cm-content")).toBeFocused();
});
