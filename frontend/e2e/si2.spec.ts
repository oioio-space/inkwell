import type { ChildProcess } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Page } from "@playwright/test";
import { expect, test } from "./fixtures";
import { acceptJoin, freshInvitation, open, rename } from "./helpers";
import { startInstance, stopInstance } from "./instance";
import { DAVE_PORT, SPARE_PORT } from "./ports";
import { projectDir } from "./sheetHelpers";

// SI2 (docs/plans/2026-12-13-si2-sync-indicator-cost.md): many documents arriving at once must not
// freeze the pages. Before SI2, 250 files of 14 KB found in Alice's folder left Bob's list empty for
// 249 s while the transport had delivered everything in 1.3 s: each sync event re-walked every
// document's history in the sync indicator. Two real instances of their own, joined by invitation.

const ALICE = `http://127.0.0.1:${SPARE_PORT}/`;
const BOB = `http://127.0.0.1:${DAVE_PORT}/`;
const FILES = 250;
const SIZE = 14_000;

let docsA = "";
let docsB = "";
let apps: ChildProcess[] = [];
let alice: Page;
let bob: Page;

test.describe.configure({ mode: "serial", timeout: 300_000 });

const status = (p: Page) => p.getByRole("status").first();

test.beforeAll(async ({ browser }) => {
  docsA = mkdtempSync(join(tmpdir(), "inkwell-e2e-si2-a-"));
  docsB = mkdtempSync(join(tmpdir(), "inkwell-e2e-si2-b-"));
  apps = [await startInstance(SPARE_PORT, docsA)];
  alice = await open(browser, ALICE);
  apps.push(await startInstance(DAVE_PORT, docsB));
  bob = await open(browser, BOB, true);
  const text = await freshInvitation(alice, "Alice");
  await bob.getByRole("button", { name: "Partager" }).click();
  await rename(bob, "Bob");
  await bob.getByPlaceholder("Collez l'invitation ici").fill(text);
  await acceptJoin(bob);
  for (const p of [alice, bob])
    await expect(status(p)).toHaveText(/Synchronisé/, { timeout: 60_000 });
  await bob.keyboard.press("Escape");
});

test.afterAll(async () => {
  for (const p of [alice, bob]) await p?.context().close();
  for (const app of apps) await stopInstance(app);
  for (const d of [docsA, docsB]) rmSync(d, { recursive: true, force: true });
});

test("SI2-E2E-1 250 files of 14 KB found in Alice's folder all reach Bob's list within 60 s, then both headers say Synchronisé", async () => {
  const dir = join(await projectDir(ALICE, docsA), "bulk");
  mkdirSync(dir, { recursive: true });
  const line = `${"x".repeat(79)}\n`;
  for (let i = 0; i < FILES; i++)
    writeFileSync(join(dir, `f${i}.md`), `file ${i}\n${line.repeat(SIZE / 80)}`);
  await expect(bob.locator(`[data-path^="bulk/"]`)).toHaveCount(FILES, { timeout: 60_000 });
  for (const p of [alice, bob])
    await expect(status(p)).toHaveText(/Synchronisé/, { timeout: 30_000 });
});
