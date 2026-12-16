import { writeFileSync } from "node:fs";
import type { Page } from "@playwright/test";
import { holdsBytes, seededBytes } from "./disk";
import { expect, test } from "./fixtures";
import { fm1bRig, PNG, published } from "./fm1bRig";

// FM1b-6b (docs/plans/2026-12-16-fm1b6b-versions-list-holds.md §3), guards of the person's path, green on main as after
// the block: after a concurrent replacement of logo.png, the list of its versions opens on both pages with distinct
// option ids and no page error (the path of UX-FM1b6a-2, which FM1b-6c reproduces); the current version stops saying
// « Pas sur cet appareil » once its bytes are on the disk, the list kept open (UX-FM1b5-2). Two real instances on the
// shared rig of fm1bRig.ts; nothing waits a fixed time.
const rig = fm1bRig("fm1b6b");
const { aliceFile, bobFile } = rig;
const versionsOf = (p: Page) => p.getByRole("listbox", { name: "Versions de logo.png" });
const keepMine = (p: Page) =>
  p.getByRole("button", { name: "Garder le mien (le partager avec tout le monde)" });

/** The page errors (an uncaught exception, Svelte's each_key_duplicate among them) of `pages`, from now on. */
function pageErrors(pages: Page[]): string[] {
  const errors: string[] = [];
  for (const p of pages) p.on("pageerror", (e) => errors.push(e.message));
  return errors;
}

/**
 * Bob and Alice each replace logo.png apart, then meet: the device whose version lost is asked and keeps its own,
 * the other is told. Returns the two pages, the bytes the loser kept and the page errors since the pages reopened.
 */
async function meet(browser: Parameters<typeof rig.replaceApart>[0], seed: number) {
  const bobOwn = seededBytes(PNG, 9000, seed);
  const aliceOwn = seededBytes(PNG, 11000, seed + 1);
  await rig.replaceApart(browser, bobOwn, aliceOwn);
  const { alice, bob } = rig;
  const errors = pageErrors([alice, bob]);
  let lost = "";
  await expect
    .poll(
      async () => {
        const [a, b] = [await keepMine(alice).count(), await keepMine(bob).count()];
        lost = a + b === 1 ? (a === 1 ? "alice" : "bob") : "";
        return lost;
      },
      { timeout: 120_000 },
    )
    .toMatch(/^(alice|bob)$/);
  const [loser, told] = lost === "alice" ? [alice, bob] : [bob, alice];
  const [loserName, toldFile] =
    lost === "alice" ? ["Alice", bobFile("logo.png")] : ["Bob", aliceFile("logo.png")];
  const kept = lost === "alice" ? aliceOwn : bobOwn;
  await keepMine(loser).click();
  const toast = told.getByText(`${loserName} a remplacé votre version de logo.png`);
  return { alice, bob, told, toldFile, kept, toast, errors };
}

test("FM1b6b-6 guard: after a concurrent replacement, « Actions de logo.png » then « Versions précédentes » opens the list on both pages, distinct option ids, no page error", async ({
  browser,
}) => {
  // The walkthrough's history before the meeting: Alice replaced logo.png several times, each version reaching Bob.
  for (let i = 0; i < 4; i++) {
    const bytes = seededBytes(PNG, 4000 + i, 500 + i);
    writeFileSync(aliceFile("logo.png"), bytes);
    await expect(published(rig.alice)).toBeVisible({ timeout: 60_000 });
    await expect.poll(() => holdsBytes(bobFile("logo.png"), bytes), { timeout: 60_000 }).toBe(true);
  }
  const { alice, bob, toast, errors } = await meet(browser, 301);
  await expect(toast).toBeVisible({ timeout: 60_000 });
  // The walkthrough met the defect through the file menu, once the toast had gone.
  await expect(toast).toHaveCount(0, { timeout: 30_000 });
  for (const p of [alice, bob]) {
    await p.getByRole("button", { name: "Actions de logo.png" }).click();
    await p.getByRole("menuitem", { name: "Versions précédentes" }).click();
    const rows = versionsOf(p).getByRole("option");
    await expect(rows.first()).toBeVisible({ timeout: 10_000 });
    const ids = await rows.evaluateAll((els) => els.map((e) => e.id));
    expect(new Set(ids).size, `option ids ${ids.join(" ")}`).toBe(ids.length);
  }
  expect(errors).toEqual([]);
});

test("FM1b6b-7 the told page follows the toast to the list while the bytes arrive: once they are on the disk, the current version no longer says « Pas sur cet appareil », the list kept open", async ({
  browser,
}) => {
  const { told, toldFile, kept, toast } = await meet(browser, 401);
  await expect(toast).toBeVisible({ timeout: 60_000 });
  await told.getByRole("button", { name: "Versions précédentes" }).click();
  const current = versionsOf(told).getByRole("option").first();
  await expect(current).toBeVisible({ timeout: 10_000 });
  await expect.poll(() => holdsBytes(toldFile, kept), { timeout: 60_000 }).toBe(true);
  await expect(current).not.toContainText("Pas sur cet appareil", { timeout: 5_000 });
});
