import type { ChildProcess } from "node:child_process";
import { mkdtempSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Page } from "@playwright/test";
import { digestsOf, holdsBytes, readBytes, seededBytes } from "./disk";
import { expect, keepForWorker, test } from "./fixtures";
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
let homeA = "";
let homeB = "";
let apps: ChildProcess[] = [];
let alice: Page;
let bob: Page;

test.describe.configure({ mode: "serial", timeout: 600_000 });

const aliceFile = (name: string) => join(dirA, name);
const bobFile = (name: string) => join(dirB, name);
/** The copies of logo.png kept under a suffixed name in `dir`. */
const isKeptLogo = (f: string) => /^logo.+\.png$/.test(f);
const keptLogos = (dir: string) => readdirSync(dir).filter(isKeptLogo);
/** The SHA-256 of the files of `dir` that `keep` picks (by default, the copies of logo.png kept beside it). */
const keptDigests = (dir: string, keep: (f: string) => boolean = isKeptLogo) =>
  readdirSync(dir)
    .filter(keep)
    .map((f) => sha256(readBytes(join(dir, f))));
/** The toast of a replacement of logo.png published from the path (BN-11). */
const published = (p: Page) => p.getByText("logo.png mis à jour pour tout le monde");
/** No two-version question on `p`: neither « Garder » action is offered. */
const noQuestion = (p: Page) => expect(p.getByRole("button", { name: /^Garder/ })).toHaveCount(0);
const status = (p: Page) => p.getByRole("status").first();
const row = (p: Page, name: string) => p.locator(`[data-path="${name}"]`);
/** Local network discovery, for two instances that restart apart (ask.spec.ts does the same). */
const LAN = { INKWELL_LAN: "1" };
/** Bob's instance log, kept across his restart. */
const bobLog = () => join(logDir, "bob.log");

const PNG = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
const PDF = Buffer.from("%PDF-1.7\n");
const sha256 = (b: Uint8Array | undefined) => (b ? digestsOf(b).sha256 : "absent");

const LOGO = seededBytes(PNG, 3000, 11);
const REPORT = seededBytes(PDF, 4 * 1024 * 1024, 22);
const DATA = Buffer.from("name,qty\nbolt,12\nnut,40\n");

test.beforeAll(async ({ browser }) => {
  docsA = mkdtempSync(join(tmpdir(), "inkwell-e2e-fm1b-a-"));
  docsB = mkdtempSync(join(tmpdir(), "inkwell-e2e-fm1b-b-"));
  homeA = mkdtempSync(join(tmpdir(), "inkwell-e2e-fm1b-home-a-"));
  apps = [await startInstance(SPARE_PORT, docsA, { home: homeA })];
  alice = await open(browser, ALICE);
  dirA = await projectDir(ALICE, docsA);
  // Alice's folder holds three binary files written by another program before Bob joins.
  writeFileSync(aliceFile("logo.png"), LOGO);
  writeFileSync(aliceFile("report.pdf"), REPORT);
  writeFileSync(aliceFile("data.csv"), DATA);
  logDir = mkdtempSync(join(tmpdir(), "inkwell-e2e-fm1b-log-"));
  homeB = mkdtempSync(join(tmpdir(), "inkwell-e2e-fm1b-home-b-"));
  apps.push(await startInstance(DAVE_PORT, docsB, { home: homeB, log: bobLog() }));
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
  for (const d of [docsA, docsB, logDir, homeA, homeB])
    if (d) rmSync(d, { recursive: true, force: true });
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

test("FM1b2-E2E-2 Alice replaces her own logo.png outside Inkwell while Bob is connected: no banner on either side, a toast for Alice, Bob's file takes the new bytes, one row", async () => {
  const next = seededBytes(PNG, 5000, 33);
  writeFileSync(aliceFile("logo.png"), next);
  // Nobody else touched it: it is published as a new version, with no question (BN-11). The toast is spelled out:
  // FM1b-2e's static check reads it in this test's body.
  await expect(alice.getByText("logo.png mis à jour pour tout le monde")).toBeVisible({
    timeout: 60_000,
  });
  await expect.poll(() => holdsBytes(bobFile("logo.png"), next), { timeout: 60_000 }).toBe(true);
  await expect(status(bob)).toHaveText(/Synchronisé/, { timeout: 60_000 });
  for (const p of [alice, bob]) {
    await noQuestion(p);
    // One node: no second logo row (a second node at this path would show under a suffixed name).
    await expect(p.locator('[data-path^="logo"]')).toHaveCount(1);
  }
  expect(holdsBytes(aliceFile("logo.png"), next)).toBe(true);
});

test("FM1b2-E2E-3 a real divergence: Bob, stopped, has his logo.png changed on his disk while Alice replaces hers; each publishes its own before they meet; the device whose version lost is asked, the other is not; « Garder celui reçu » keeps its bytes beside it and both disks hold the same logo.png", async ({
  browser,
}) => {
  const mine = seededBytes(PNG, 4000, 44);
  const theirs = seededBytes(PNG, 6000, 55);
  // Bob is stopped: neither device sees the other's replacement before making its own (BN-5a).
  // Each page's web storage is kept across its restart, as the webview of a restarted app keeps it (their names).
  const bobState = await bob.context().storageState();
  await bob.context().close();
  await stopInstance(apps[1] as ChildProcess);
  writeFileSync(bobFile("logo.png"), mine);
  writeFileSync(aliceFile("logo.png"), theirs);
  await expect(published(alice)).toBeVisible({ timeout: 60_000 });
  // Alice stops in turn, so that Bob publishes his own version alone: two concurrent writes of `content`, each
  // device's own value in G when they meet, its claim settled (the case only the lost values hold, BN-5a).
  const aliceState = await alice.context().storageState();
  await alice.context().close();
  await stopInstance(apps[0] as ChildProcess);
  // Both restart apart, each on another port than the one the other's address book holds (the default port is
  // taken or goes to whoever starts first), and the rendezvous is off: local discovery is how the two meet again.
  apps[1] = await startInstance(DAVE_PORT, docsB, { home: homeB, log: bobLog(), env: LAN });
  bob = await open(browser, BOB, true, bobState);
  // The pages reopened here serve the next tests of this serial file; afterAll closes them.
  keepForWorker(bob.context());
  await expect(published(bob)).toBeVisible({ timeout: 60_000 });
  apps[0] = await startInstance(SPARE_PORT, docsA, { home: homeA, env: LAN });
  alice = await open(browser, ALICE, false, aliceState);
  keepForWorker(alice.context());
  // Concurrent replacements resolve by last-writer-wins: either device may lose. The one whose version lost is asked
  // (ED-14), the other is not; the loser is read in the same poll that sees exactly one asked.
  const asked = (p: Page) =>
    p.getByRole("button", { name: "Garder celui reçu (le mien est mis de côté)" });
  let lost = "";
  await expect
    .poll(
      async () => {
        const [a, b] = [await asked(alice).count(), await asked(bob).count()];
        lost = a + b === 1 ? (a === 1 ? "alice" : "bob") : "";
        return lost;
      },
      { timeout: 120_000 },
    )
    .toMatch(/^(alice|bob)$/);
  const loser = lost === "alice" ? alice : bob;
  const other = lost === "alice" ? bob : alice;
  const [lostBytes, lostDir, won] = lost === "alice" ? [theirs, dirA, mine] : [mine, dirB, theirs];
  await noQuestion(other);
  await loser.getByRole("button", { name: "Garder celui reçu (le mien est mis de côté)" }).click();
  // Both disks hold the winner at logo.png; the loser's bytes are kept beside it on its own disk, never lost.
  await expect.poll(() => holdsBytes(aliceFile("logo.png"), won), { timeout: 60_000 }).toBe(true);
  await expect.poll(() => holdsBytes(bobFile("logo.png"), won), { timeout: 60_000 }).toBe(true);
  await expect
    .poll(() => keptDigests(lostDir), {
      timeout: 60_000,
    })
    .toContain(sha256(lostBytes));
  expect(sha256(readBytes(bobFile("logo.png")))).toBe(sha256(readBytes(aliceFile("logo.png"))));
  for (const p of [alice, bob])
    await expect(status(p)).toHaveText(/Synchronisé/, { timeout: 60_000 });
  for (const p of [alice, bob]) await noQuestion(p);
});

test("FM1b2-E2E-4 Alice replaces logo.png, then « Annuler » on the toast: both disks hold the base again, her edited bytes are beside it on her disk alone", async () => {
  const base = Buffer.from(readBytes(aliceFile("logo.png")) ?? []);
  const edited = seededBytes(PNG, 7000, 66);
  expect(holdsBytes(bobFile("logo.png"), base)).toBe(true);
  // The toast of an earlier publication is gone: « Annuler » below is for this one.
  await expect(published(alice)).toHaveCount(0, {
    timeout: 30_000,
  });
  const keptBob = keptLogos(dirB).length;
  writeFileSync(aliceFile("logo.png"), edited);
  await expect(published(alice)).toBeVisible({
    timeout: 60_000,
  });
  await expect.poll(() => holdsBytes(bobFile("logo.png"), edited), { timeout: 60_000 }).toBe(true);
  await alice.getByRole("button", { name: "Annuler" }).click();
  await expect.poll(() => holdsBytes(aliceFile("logo.png"), base), { timeout: 60_000 }).toBe(true);
  await expect.poll(() => holdsBytes(bobFile("logo.png"), base), { timeout: 60_000 }).toBe(true);
  // No byte is lost: her edited file is kept under its suffixed name, on her disk only.
  const aside = () => keptDigests(dirA, (f) => f.includes("ma version"));
  await expect.poll(aside, { timeout: 60_000 }).toContain(sha256(edited));
  for (const p of [alice, bob])
    await expect(status(p)).toHaveText(/Synchronisé/, { timeout: 60_000 });
  expect(keptLogos(dirB)).toHaveLength(keptBob);
});

test("FM1b2-E2E-5 Bob, a reader, changes his logo.png outside Inkwell: one banner with one action, nothing published; « Reprendre la version du projet » puts the project's bytes back and his own beside them", async () => {
  const base = Buffer.from(readBytes(aliceFile("logo.png")) ?? []);
  const theirs = seededBytes(PNG, 8000, 77);
  const keptAlice = keptLogos(dirA);
  await alice.getByRole("button", { name: "Voir les personnes" }).click();
  const panel = alice.getByRole("dialog", { name: "Personnes" });
  await panel.getByLabel("Rôle de Bob").selectOption("reader");
  await panel.getByRole("button", { name: "Fermer" }).click();
  writeFileSync(bobFile("logo.png"), theirs);
  const take = bob.getByRole("button", { name: "Reprendre la version du projet" });
  await expect(take).toBeVisible({ timeout: 60_000 });
  await expect(bob.getByText("Vous ne pouvez que lire ce projet")).toBeVisible();
  await expect(bob.getByRole("button", { name: /Garder le mien/ })).toHaveCount(0);
  // Nothing of his is shared: Alice's file is unchanged and her disk holds no new copy.
  expect(holdsBytes(aliceFile("logo.png"), base)).toBe(true);
  await bob.getByRole("button", { name: "Reprendre la version du projet" }).click();
  await expect.poll(() => holdsBytes(bobFile("logo.png"), base), { timeout: 60_000 }).toBe(true);
  await expect.poll(() => keptDigests(dirB), { timeout: 60_000 }).toContain(sha256(theirs));
  await expect(take).toHaveCount(0);
  expect(holdsBytes(aliceFile("logo.png"), base)).toBe(true);
  expect(keptLogos(dirA)).toEqual(keptAlice);
});
