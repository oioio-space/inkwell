import type { ChildProcess } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Page } from "@playwright/test";
import { expect, test } from "./fixtures";
import { acceptJoin, editor, freshInvitation, open, rename } from "./helpers";
import { startInstance, stopInstance } from "./instance";
import { DAVE_PORT, SPARE_PORT } from "./ports";
import { projectDir } from "./sheetHelpers";

// FM1b4j-A4c (spec §9.5 PF-2, PF-3): a file that has no node when its view opens gets one when it is published; the
// person is then announced on it, and another person's list resolves the node to the path through their own G. Two
// real instances joined by invitation, as ed1.spec.ts.

const ALICE = `http://127.0.0.1:${SPARE_PORT}/`;
const BOB = `http://127.0.0.1:${DAVE_PORT}/`;

let docsA = "";
let docsB = "";
let apps: ChildProcess[] = [];
let alice: Page;
let bob: Page;

test.beforeAll(async ({ browser }) => {
  test.setTimeout(180_000);
  docsA = mkdtempSync(join(tmpdir(), "inkwell-e2e-pf2-a-"));
  docsB = mkdtempSync(join(tmpdir(), "inkwell-e2e-pf2-b-"));
  apps = [await startInstance(SPARE_PORT, docsA), await startInstance(DAVE_PORT, docsB)];
  alice = await open(browser, ALICE);
  bob = await open(browser, BOB, true);
  const text = await freshInvitation(alice, "Alice");
  await bob.getByRole("button", { name: "Partager" }).click();
  await rename(bob, "Bob");
  await bob.getByPlaceholder("Collez l'invitation ici").fill(text);
  await acceptJoin(bob);
  for (const p of [alice, bob])
    await expect(p.getByRole("status").first()).toHaveText(/Synchronisé/, { timeout: 60_000 });
  await bob.keyboard.press("Escape");
});

test.afterAll(async () => {
  for (const p of [alice, bob]) await p?.context().close();
  for (const app of apps) await stopInstance(app);
  for (const d of [docsA, docsB]) rmSync(d, { recursive: true, force: true });
});

test("FM1b4j-A4c a file opened before it has a node is announced once published: Bob's list shows Alice on it", async () => {
  test.setTimeout(120_000);
  // The file exists on Alice's disk only: opening it shares nothing (ED-2), so its view opens with no node.
  writeFileSync(join(await projectDir(ALICE, docsA), "late.md"), "# Late\n");
  await alice.locator(`[data-path="late.md"]`).click({ timeout: 30_000 });
  await expect(editor(alice)).toContainText("Late");
  // The first edit publishes it: FileDocs binds the node after the view is open.
  await editor(alice).click();
  await alice.keyboard.press("ControlOrMeta+End");
  await alice.keyboard.type("Texte.");
  // Bob receives the node in his G, then sees where Alice is.
  await expect(bob.locator(`[data-path="late.md"]`)).toBeVisible({ timeout: 30_000 });
  await bob.getByRole("button", { name: "Voir les personnes" }).click();
  const panel = bob.getByRole("dialog", { name: "Personnes" });
  await expect(panel.getByText(/· late\.md/).first()).toBeVisible({ timeout: 30_000 });
});
