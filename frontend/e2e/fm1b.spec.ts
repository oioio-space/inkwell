import type { ChildProcess } from "node:child_process";
import { mkdtempSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Page } from "@playwright/test";
import { digestsOf, holdsBytes, readBytes, readDisk, seededBytes } from "./disk";
import { expect, test } from "./fixtures";
import { acceptJoin, freshInvitation, open, rename } from "./helpers";
import { startInstance, stopInstance } from "./instance";
import { DAVE_PORT, SPARE_PORT } from "./ports";
import { projectDir } from "./sheetHelpers";

// FM1b-2c (docs/plans/2026-12-14-fm1b-blobs-on-join.md §8.4): the arrival of binary files, through
// two real instances joined by invitation. The disks are the test's to read and write; every entry
// goes through a row or a banner. Nothing waits a fixed time: each wait polls a disk or the screen.

const ALICE = `http://127.0.0.1:${SPARE_PORT}/`;
const BOB = `http://127.0.0.1:${DAVE_PORT}/`;

let docsA = "";
let docsB = "";
let dirA = "";
let dirB = "";
let logDir = "";
let apps: ChildProcess[] = [];
let alice: Page;
let bob: Page;

test.describe.configure({ mode: "serial", timeout: 600_000 });

const aliceFile = (name: string) => join(dirA, name);
const bobFile = (name: string) => join(dirB, name);
/** The copies of logo.png kept under a suffixed name in `dir`. */
const keptLogos = (dir: string) => readdirSync(dir).filter((f) => /^logo.+\.png$/.test(f));
const status = (p: Page) => p.getByRole("status").first();
const row = (p: Page, name: string) => p.locator(`[data-path="${name}"]`);
/** Bob's instance log: Go says there when a version that arrives finds his own file at its path (BN-5). */
const bobLog = () => join(logDir, "bob.log");
const heldOnArrival = () =>
  (readDisk(bobLog()) ?? "").match(/file of hers at a blob path, not replaced.*path=logo\.png/g)
    ?.length ?? 0;

/** « Garder ma version » (BN-3, BN-5): her replaced file is not the project's, and she publishes it. */
async function keepMine(p: Page) {
  const keep = p.getByRole("button", { name: "Garder ma version" });
  await expect(keep).toBeVisible({ timeout: 60_000 });
  await keep.click();
  await expect(keep).toHaveCount(0, { timeout: 60_000 });
  await expect(status(p)).toHaveText(/Synchronisé/, { timeout: 60_000 });
}

const PNG = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
const PDF = Buffer.from("%PDF-1.7\n");
const sha256 = (b: Uint8Array | undefined) => (b ? digestsOf(b).sha256 : "absent");

const LOGO = seededBytes(PNG, 3000, 11);
const REPORT = seededBytes(PDF, 4 * 1024 * 1024, 22);
const DATA = Buffer.from("name,qty\nbolt,12\nnut,40\n");

test.beforeAll(async ({ browser }) => {
  docsA = mkdtempSync(join(tmpdir(), "inkwell-e2e-fm1b-a-"));
  docsB = mkdtempSync(join(tmpdir(), "inkwell-e2e-fm1b-b-"));
  apps = [await startInstance(SPARE_PORT, docsA)];
  alice = await open(browser, ALICE);
  dirA = await projectDir(ALICE, docsA);
  // Alice's folder holds three binary files written by another program before Bob joins.
  writeFileSync(aliceFile("logo.png"), LOGO);
  writeFileSync(aliceFile("report.pdf"), REPORT);
  writeFileSync(aliceFile("data.csv"), DATA);
  logDir = mkdtempSync(join(tmpdir(), "inkwell-e2e-fm1b-log-"));
  apps.push(await startInstance(DAVE_PORT, docsB, { log: bobLog() }));
  bob = await open(browser, BOB, true);
  const text = await freshInvitation(alice, "Alice");
  await bob.getByRole("button", { name: "Partager" }).click();
  await rename(bob, "Bob");
  await bob.getByPlaceholder("Collez l'invitation ici").fill(text);
  await acceptJoin(bob);
  for (const p of [alice, bob])
    await expect(status(p)).toHaveText(/Synchronisé/, { timeout: 60_000 });
  await bob.keyboard.press("Escape");
  dirB = await projectDir(BOB, docsB);
});

test.afterAll(async () => {
  for (const p of [alice, bob]) await p?.context().close();
  for (const app of apps) await stopInstance(app);
  for (const d of [docsA, docsB, logDir]) if (d) rmSync(d, { recursive: true, force: true });
});

test("FM1b2-E2E-1 Bob joins: his three rows show, « Synchronisé », and his three files equal Alice's, SHA-256 and BLAKE3", async () => {
  for (const name of ["logo.png", "report.pdf", "data.csv"])
    await expect(row(bob, name)).toBeVisible({ timeout: 60_000 });
  await expect(status(bob)).toHaveText(/Synchronisé/, { timeout: 60_000 });
  for (const [name, want] of [
    ["logo.png", LOGO],
    ["report.pdf", REPORT],
    ["data.csv", DATA],
  ] as const) {
    // The copy of the other disk arrives with the row; both disks are read and compared by digest.
    await expect.poll(() => holdsBytes(bobFile(name), want), { timeout: 60_000 }).toBe(true);
    const a = digestsOf(readBytes(aliceFile(name)) ?? Buffer.alloc(0));
    const b = digestsOf(readBytes(bobFile(name)) ?? Buffer.alloc(0));
    expect(b.sha256, `${name} SHA-256`).toBe(a.sha256);
    expect(b.blake3, `${name} BLAKE3`).toBe(a.blake3);
  }
});

test("FM1b2-E2E-2 Alice replaces logo.png while Bob is connected: Bob's file takes the new bytes and the project keeps one row for it", async () => {
  const next = seededBytes(PNG, 5000, 33);
  writeFileSync(aliceFile("logo.png"), next);
  await keepMine(alice);
  await expect.poll(() => holdsBytes(bobFile("logo.png"), next), { timeout: 60_000 }).toBe(true);
  await expect(status(bob)).toHaveText(/Synchronisé/, { timeout: 60_000 });
  // One node: no second logo row (a second node at this path would show under a suffixed name).
  for (const p of [alice, bob]) await expect(p.locator('[data-path^="logo"]')).toHaveCount(1);
});

test("FM1b2-E2E-3 Bob changes his logo.png outside Inkwell, Alice replaces hers: Bob takes the project's, his bytes at the suffixed name, nothing of his published", async () => {
  const mine = seededBytes(PNG, 4000, 44);
  const theirs = seededBytes(PNG, 6000, 55);
  const held = heldOnArrival();
  writeFileSync(bobFile("logo.png"), mine);
  writeFileSync(aliceFile("logo.png"), theirs);
  await keepMine(alice);
  // Alice's version reaches Bob and finds his own file at its path: held, not written (BN-5, BN-8).
  await expect.poll(heldOnArrival, { timeout: 60_000 }).toBeGreaterThan(held);
  expect(holdsBytes(bobFile("logo.png"), mine)).toBe(true);
  // ED-14: his file differs from the project's, the banner asks which version he keeps.
  const take = bob.getByRole("button", { name: "Garder la version du projet" });
  await expect(take).toBeVisible({ timeout: 60_000 });
  await take.click();
  await expect.poll(() => holdsBytes(bobFile("logo.png"), theirs), { timeout: 60_000 }).toBe(true);
  // His bytes are kept beside it under a suffixed name.
  await expect
    .poll(() => keptLogos(dirB).map((f) => sha256(readBytes(bobFile(f)))), { timeout: 60_000 })
    .toContain(sha256(mine));
  // A later change of Bob's reaches Alice: whatever he would have published before it has reached her too.
  writeFileSync(bobFile("after.txt"), "after\n");
  await expect.poll(() => readDisk(aliceFile("after.txt")), { timeout: 60_000 }).toBe("after\n");
  // Nothing of Bob's reached Alice: her logo.png is the one she wrote, and she has no kept copy.
  expect(holdsBytes(aliceFile("logo.png"), theirs)).toBe(true);
  expect(keptLogos(dirA)).toEqual([]);
});
