import { mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { hostname } from "node:os";
import { join, resolve } from "node:path";
import { test as base, expect } from "../fixtures";
import { clear, open } from "../helpers";
import { startInstance, stopInstance } from "../instance";
import { CAROL_PORT, SPARE_PORT } from "../ports";

// UX-VER-1 (walkthrough 2026-12-10, PQ1d2c6): a joiner who types another device's four words reads « Ce ne sont pas les
// mots de l'appareil joint ». « L'appareil joint » names nobody and « joint » is not a word the person uses: they typed
// the words of a colleague they chose from the list and must read that colleague's name again, as the title above the
// field does (« Vérifiez que c'est l'appareil de … »). Expected: the message names the person, with no « joint ».
// Fixme: the text is pinned by the frozen gate PQ1d2c6 (join.verify.differ); PQ1d2c4d supersedes it → PQ1d2c4d
const ALICE_URL = `http://127.0.0.1:${SPARE_PORT}/`;
const BOB_URL = `http://127.0.0.1:${CAROL_PORT}/`;
const scratchRoot = resolve(import.meta.dirname, "../../../.task/e2e");

const test = base.extend<{ instances: undefined }>({
  instances: [
    // biome-ignore lint/correctness/noEmptyPattern: Playwright reads a fixture's dependencies from this pattern
    async ({}, use) => {
      mkdirSync(scratchRoot, { recursive: true });
      const dirs = [0, 1].map(() => mkdtempSync(join(scratchRoot, "ux-ver1-")));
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

// Block PQ1d2c4d (UX-VER-1): the text is pinned by the frozen gate PQ1d2c6.
test.fixme("UX-VER-1 the « words differ » message names the person whose words were typed", async ({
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
  await bob.getByRole("button", { name: "Partager" }).click();
  const choose = bob.getByTestId("ask-join").getByRole("button", { name: "Demander à rejoindre" });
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
  await bob.getByTestId("ask-entry").fill("abandon ability able about");
  await bob.getByTestId("ask-entry").press("Enter");
  await expect(bob.getByTestId("ask-send")).toBeEnabled();
  await bob.getByTestId("ask-send").click();
  const differ = bob.getByTestId("ask-differ");
  await expect(differ).toBeVisible();
  await expect(differ).not.toContainText("joint");
  await expect(differ).toContainText(hostname());
});
