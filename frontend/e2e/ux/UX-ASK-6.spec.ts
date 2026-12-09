import { mkdtempSync, rmSync } from "node:fs";
import { hostname, tmpdir } from "node:os";
import { join } from "node:path";
import { test as base, expect } from "../fixtures";
import { clear, open } from "../helpers";
import { startInstance, stopInstance } from "../instance";
import { CAROL_PORT, SPARE_PORT } from "../ports";

// UX-ASK-6 (walkthrough 2026-12-09, PQ1d2c4c): a sharer who never chose a name has the neutral « Personne 12D3 » that the
// webview stores on first start (every device id starts alike): the nearby row must read their machine, not that name,
// which tells two colleagues apart no better than no name.
const ALICE_URL = `http://127.0.0.1:${SPARE_PORT}/`;
const BOB_URL = `http://127.0.0.1:${CAROL_PORT}/`;

const test = base.extend<{ instances: undefined }>({
  instances: [
    // biome-ignore lint/correctness/noEmptyPattern: Playwright reads a fixture's dependencies from this pattern
    async ({}, use) => {
      const dirs = [0, 1].map(() => mkdtempSync(join(tmpdir(), "inkwell-e2e-ux-ask6-")));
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

test("UX-ASK-6 a sharer who never chose a name is listed by machine, not as « Personne 12D3 »", async ({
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
  const row = bob.getByTestId("ask-join").locator(".people li span").first();
  for (let attempt = 0; attempt < 6; attempt++) {
    await bob.getByTestId("ask-search").click();
    try {
      await expect(row).toBeVisible({ timeout: 3_000 });
      break;
    } catch {
      if (attempt === 5) throw new Error("No nearby row appeared after six searches");
    }
  }
  await expect(row).not.toContainText("Personne");
  await expect(row).toContainText(hostname());
});
