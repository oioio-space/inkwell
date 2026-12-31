import type { ChildProcess } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Page } from "@playwright/test";
import { holdsBytes, seededBytes } from "./disk";
import { expect, test } from "./fixtures";
import { row, status } from "./fm1bRig";
import { acceptJoin, freshInvitation, open, rename } from "./helpers";
import { startInstance, stopInstance } from "./instance";
import { DAVE_PORT, SPARE_PORT } from "./ports";
import { projectDir } from "./sheetHelpers";

// FM1c-1 (design spec §4.16.1, AR-1 to AR-9): what a person sees of a file on its way, through two real instances.
// Alice sends slowly (INKWELL_TEST_BULK_RATE) so that the arrival can be watched; Bob's project takes 6 MiB
// (INKWELL_TEST_PROJECT_QUOTA), so that the second file asks. Both knobs exist in the server build only. Serial,
// one rig; nothing waits a fixed time.
// No timeout of its own (the clock-bounds ledger only shrinks, TB1): a wait that crosses the disk or the network is
// a `locator.waitFor()`, bounded by the runner's time for the test.

const ALICE = `http://127.0.0.1:${SPARE_PORT}/`;
const BOB = `http://127.0.0.1:${DAVE_PORT}/`;
const MIB = 1024 * 1024;
const PDF = Buffer.from("%PDF-1.7\n");
const FIRST = seededBytes(PDF, 4 * MIB, 61);
const SECOND = seededBytes(PDF, 3 * MIB, 62);
const THIRD = seededBytes(PDF, 4 * MIB, 63);

test.describe.configure({ mode: "serial" });

let dirs: string[] = [];
let apps: ChildProcess[] = [];
let alice: Page;
let bob: Page;
let dirA = "";
let dirB = "";

const temp = (what: string) => {
  const d = mkdtempSync(join(tmpdir(), `inkwell-e2e-fm1c1-${what}-`));
  dirs.push(d);
  return d;
};
/** The progress bar of a file's row: beside the row's button, whose children have no role (AR-9). */
const bar = (p: Page, name: string) =>
  p.locator("li", { has: row(p, name) }).getByRole("progressbar");
const item = (p: Page, name: string) => p.locator("li", { has: row(p, name) });
const statusBar = (p: Page) => p.locator('[data-el="status.bar"]');

test.beforeAll(async ({ browser }) => {
  const docsA = temp("a");
  const docsB = temp("b");
  apps = [
    await startInstance(SPARE_PORT, docsA, {
      home: temp("home-a"),
      env: { INKWELL_TEST_BULK_RATE: String(512 * 1024) },
    }),
  ];
  alice = await open(browser, ALICE);
  dirA = await projectDir(ALICE, docsA);
  apps.push(
    await startInstance(DAVE_PORT, docsB, {
      home: temp("home-b"),
      env: { INKWELL_TEST_PROJECT_QUOTA: String(6 * MIB) },
    }),
  );
  bob = await open(browser, BOB, true);
  const text = await freshInvitation(alice, "Alice");
  await bob.getByRole("button", { name: "Partager" }).click();
  await rename(bob, "Bob");
  await bob.getByPlaceholder("Collez l'invitation ici").fill(text);
  await acceptJoin(bob);
  for (const p of [alice, bob])
    await status(p)
      .filter({ hasText: /Synchronisé/ })
      .waitFor();
  await bob.keyboard.press("Escape");
  dirB = await projectDir(BOB, docsB);
});

test.afterAll(async () => {
  for (const p of [alice, bob]) await p?.context().close();
  for (const app of apps) await stopInstance(app);
  for (const d of dirs) rmSync(d, { recursive: true, force: true });
  dirs = [];
});

test("FM1c1-E2E-1 a slow file shows its progress as soon as it has a row, « Synchronisé » only at the end", async () => {
  writeFileSync(join(dirA, "first.pdf"), FIRST);
  await row(bob, "first.pdf").waitFor();
  // No wait: the row is there because the file is awaited (AR-2), so its bar and the item are there with it.
  expect(await bar(bob, "first.pdf").count(), "the row's bar").toBe(1);
  expect(await statusBar(bob).textContent()).toMatch(/Réception : \d+ sur \d+ fichiers?, /);
  expect(holdsBytes(join(dirB, "first.pdf"), FIRST), "the file is not here yet").toBe(false);
  expect(await status(bob).textContent()).not.toMatch(/Synchronisé/);
  await bar(bob, "first.pdf").waitFor({ state: "detached" });
  // The path is awaited until its copy is written (AR-2): the bar gone, the disk holds it.
  expect(holdsBytes(join(dirB, "first.pdf"), FIRST)).toBe(true);
  await expect(statusBar(bob)).not.toContainText("Réception");
  await status(bob)
    .filter({ hasText: /Synchronisé/ })
    .waitFor();
});

test("FM1c1-E2E-2 over the size Bob is asked; « Plus tard » stops cleanly, « Recevoir le reste » brings it", async () => {
  writeFileSync(join(dirA, "second.pdf"), SECOND);
  const receive = bob.getByRole("button", { name: "Recevoir le reste" });
  await receive.waitFor();
  await expect(bob.getByText(/Ce projet dépasse 6\sMo/)).toBeVisible();
  await bob.getByRole("button", { name: "Plus tard" }).click();
  await expect(receive).toHaveCount(0);
  await expect(item(bob, "second.pdf")).toContainText("En pause");
  await expect(statusBar(bob)).toContainText(/En pause : 1 fichier, /);
  expect(await status(bob).textContent()).not.toMatch(/Synchronisé/);
  expect(holdsBytes(join(dirB, "second.pdf"), SECOND)).toBe(false);
  await statusBar(bob)
    .getByRole("button", { name: /En pause/ })
    .click();
  await receive.click();
  // A paused row has no bar, so none can be waited away: AR-6 keeps « Synchronisé » off until the file is here.
  await status(bob)
    .filter({ hasText: /Synchronisé/ })
    .waitFor();
  expect(holdsBytes(join(dirB, "second.pdf"), SECOND)).toBe(true);
});

test("FM1c1-E2E-3 the only holder leaves mid-transfer: the file waits for someone, never « Synchronisé »", async () => {
  writeFileSync(join(dirA, "third.pdf"), THIRD);
  await bar(bob, "third.pdf").waitFor();
  await stopInstance(apps[0] as ChildProcess);
  await item(bob, "third.pdf").filter({ hasText: "En attente d'une personne qui l'a" }).waitFor();
  await expect(statusBar(bob)).toContainText(/En attente : 1 fichier/);
  expect(await status(bob).textContent()).not.toMatch(/Synchronisé/);
  expect(holdsBytes(join(dirB, "third.pdf"), THIRD)).toBe(false);
});
