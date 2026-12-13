import type { ChildProcess } from "node:child_process";
import { createHash } from "node:crypto";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Page } from "@playwright/test";
import { readDisk } from "./disk";
import { expect, test } from "./fixtures";
import { acceptJoin, editor, freshInvitation, open, rename } from "./helpers";
import { startInstance, stopInstance } from "./instance";
import { signalOwned } from "./own";
import { DAVE_PORT, SPARE_PORT } from "./ports";
import { projectDir } from "./sheetHelpers";

// FM1a (docs/plans/2026-12-12-fm1a-discovered-files.md §6): a file found in the folder is shared
// without a first edit. Two real instances of their own, joined by invitation, so the disks are the
// test's to read and write; every entry goes through a click on a row of Fichiers. Nothing waits a
// fixed time: an absence is asserted only after something that arrived after it, and « Synchronisé ».

const ALICE = `http://127.0.0.1:${SPARE_PORT}/`;
const BOB = `http://127.0.0.1:${DAVE_PORT}/`;

let docsA = "";
let docsB = "";
let homeA = "";
let apps: ChildProcess[] = [];
let alice: Page;
let bob: Page;

// One timeout for the file: the hooks and the longest test (a kill and a restart) share it.
test.describe.configure({ mode: "serial", timeout: 600_000 });

const aliceFile = async (name: string) => join(await projectDir(ALICE, docsA), name);
const bobFile = async (name: string) => join(await projectDir(BOB, docsB), name);
const status = (p: Page) => p.getByRole("status").first();

/**
 * The claims Go records for `paths` on the instance's disk (FD-4): one record per owned path under
 * .inkwell/owned (store key ["f", hex SHA-256 of the path], file repo/f/<hex>~: internal/project/owned.go,
 * internal/store/kv.go), JSON behind the store's header.
 * The reader is built once (the folder and the keys), then polled. `pending` holds a claimed
 * document, `marked` also the write-ahead mark, `retired` is a path Go no longer owns and keeps the
 * bytes of (FD-4, « Règlement sans nœud »).
 */
async function claimRecords(url: string, docs: string, paths: readonly string[]) {
  const dir = join(await projectDir(url, docs), ".inkwell", "owned", "repo", "f");
  // A store moved or renamed fails here, never as claims read as none.
  expect(existsSync(dir), `Go's record store at ${dir}`).toBe(true);
  const files = paths.map((rel) => join(dir, `${createHash("sha256").update(rel).digest("hex")}~`));
  return () => {
    let pending = 0;
    let marked = 0;
    let retired = 0;
    for (const file of files) {
      if (!existsSync(file)) continue;
      const rec = readFileSync(file, "latin1");
      if (rec.includes('"retired":true')) retired++;
      if (!rec.includes('"claimedDoc":"')) continue;
      pending++;
      if (rec.includes('"nodeWritten":true')) marked++;
    }
    return { pending, marked, retired };
  };
}

test.beforeAll(async ({ browser }) => {
  docsA = mkdtempSync(join(tmpdir(), "inkwell-e2e-fm1a-a-"));
  docsB = mkdtempSync(join(tmpdir(), "inkwell-e2e-fm1a-b-"));
  homeA = mkdtempSync(join(tmpdir(), "inkwell-e2e-fm1a-home-"));
  apps = [await startInstance(SPARE_PORT, docsA, { home: homeA })];
  alice = await open(browser, ALICE);
  // Alice's folder holds a chapter nobody opened, written by another program before Bob joins.
  writeFileSync(await aliceFile("chapter.typ"), "= Chapitre\n");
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
  for (const d of [docsA, docsB, homeA]) rmSync(d, { recursive: true, force: true });
});

test("FM1a-E2E-1 Bob joins and gets an untouched chapter.typ: his row shows, his disk holds its text, it opens editable, and Alice's later edit reaches him", async () => {
  await expect(bob.locator(`[data-path="chapter.typ"]`)).toBeVisible({ timeout: 60_000 });
  await expect
    .poll(async () => readDisk(await bobFile("chapter.typ")), { timeout: 30_000 })
    .toBe("= Chapitre\n");
  await bob.locator(`[data-path="chapter.typ"]`).click();
  await expect(editor(bob)).toContainText("Chapitre");
  await expect(editor(bob)).toHaveAttribute("contenteditable", "true");
  // Alice's later edit reaches Bob's open file.
  await alice.locator(`[data-path="chapter.typ"]`).click();
  await editor(alice).click();
  await alice.keyboard.press("ControlOrMeta+End");
  await alice.keyboard.type("Suite du chapitre.");
  await expect(editor(bob)).toContainText("Suite du chapitre.", { timeout: 30_000 });
  await expect
    .poll(async () => readDisk(await bobFile("chapter.typ")), { timeout: 30_000 })
    .toContain("Suite du chapitre.");
});

test("FM1a-E2E-2 main.typ includes the untouched chapter: Bob's preview compiles, and nothing says it is not found", async () => {
  writeFileSync(await aliceFile("chapter2.typ"), "= Deuxième chapitre\n");
  await bob.locator(`[data-path="chapter2.typ"]`).click({ timeout: 60_000 });
  await alice.locator(`[data-path="main.typ"]`).click();
  await editor(alice).click();
  await alice.keyboard.press("ControlOrMeta+a");
  await alice.keyboard.type('#include "chapter2.typ"');
  await bob.locator(`[data-path="main.typ"]`).click();
  await expect(editor(bob)).toContainText("chapter2.typ", { timeout: 30_000 });
  await expect(status(alice)).toHaveText(/Synchronisé/, { timeout: 60_000 });
  await expect(status(bob)).toHaveText(/Synchronisé/, { timeout: 60_000 });
  const preview = bob.locator(".side-preview");
  await expect(preview).toBeVisible({ timeout: 60_000 });
  await expect(bob.getByText("introuvable")).toHaveCount(0);
});

test("FM1a-E2E-3 a file Alice creates while Bob is connected appears in Bob's list and on his disk", async () => {
  writeFileSync(await aliceFile("later.md"), "# Plus tard\n");
  await expect(bob.locator(`[data-path="later.md"]`)).toBeVisible({ timeout: 60_000 });
  await bob.locator(`[data-path="later.md"]`).click();
  await expect(editor(bob)).toContainText("Plus tard");
  await expect
    .poll(async () => readDisk(await bobFile("later.md")), { timeout: 30_000 })
    .toBe("# Plus tard\n");
});

test("FM1a-E2E-4 a folder Alice does not sync: what she writes there never reaches Bob, and its view is read-only with « Resynchroniser »", async () => {
  // The folder shows in Fichiers once it holds a file; she opts the folder out from its row.
  mkdirSync(join(await projectDir(ALICE, docsA), "private"), { recursive: true });
  writeFileSync(await aliceFile("private/seed.md"), "seed\n");
  const folder = alice.locator(`[data-el="files.folder"]`, { hasText: "private" });
  await expect(folder).toBeVisible({ timeout: 30_000 });
  await folder.click({ button: "right" });
  await alice.getByRole("menuitem", { name: "Ne pas synchroniser" }).click();
  await expect(alice.getByText(/reste sur votre ordinateur/)).toBeVisible();
  writeFileSync(await aliceFile("private/a.md"), "secret\n");
  writeFileSync(await aliceFile("public.md"), "public\n");
  await expect(bob.locator(`[data-path="public.md"]`)).toBeVisible({ timeout: 60_000 });
  await expect(status(alice)).toHaveText(/Synchronisé/, { timeout: 60_000 });
  await expect(status(bob)).toHaveText(/Synchronisé/, { timeout: 60_000 });
  await expect(bob.locator(`[data-path="private/a.md"]`)).toHaveCount(0);
  expect(existsSync(await bobFile("private/a.md"))).toBe(false);
  // Alice opens the file from its row: read-only, with the way back.
  await alice.locator(`[data-path="private/a.md"]`).click();
  await expect(editor(alice)).toContainText("secret");
  await expect(editor(alice)).not.toBeEditable();
  await expect(alice.getByRole("button", { name: "Resynchroniser" })).toBeVisible();
});

test("FM1a-E2E-5 a reader's own new file is never shared: it stays on the reader's disk, out of the writer's list", async () => {
  await alice.getByRole("button", { name: "Voir les personnes" }).click();
  const panel = alice.getByRole("dialog", { name: "Personnes" });
  await panel.getByLabel("Rôle de Bob").selectOption("reader");
  await panel.getByRole("button", { name: "Fermer" }).click();
  await bob.locator(`[data-path="public.md"]`).click();
  await expect(bob.getByTestId("access-banner")).toBeVisible({ timeout: 30_000 });
  writeFileSync(await bobFile("reader.md"), "mine\n");
  writeFileSync(await aliceFile("sentinel.md"), "sentinel\n");
  await expect(bob.locator(`[data-path="sentinel.md"]`)).toBeVisible({ timeout: 60_000 });
  await expect(status(alice)).toHaveText(/Synchronisé/, { timeout: 60_000 });
  await expect(status(bob)).toHaveText(/Synchronisé/, { timeout: 60_000 });
  await expect(alice.locator(`[data-path="reader.md"]`)).toHaveCount(0);
  expect(existsSync(await aliceFile("reader.md"))).toBe(false);
  await alice.locator(`[data-path="sentinel.md"]`).click();
});

test("FM1a-E2E-6 Alice's instance is killed during the discovery pass of many files nobody opened: restarted, every file reaches Bob exactly once", async ({
  browser,
}) => {
  const FILES = 250;
  const dir = join(await projectDir(ALICE, docsA), "bulk");
  mkdirSync(dir, { recursive: true });
  for (let i = 0; i < FILES; i++) writeFileSync(join(dir, `f${i}.md`), `file ${i}\n`.repeat(40));
  // The kill lands while the pass claims (FD-4): a claim is pending on Alice's disk and none is
  // marked « node written », so no node is in G yet and the restart resumes every claim by writing
  // its node. A kill after a mark and before G is saved retires the path instead (spec FD-4,
  // « Règlement sans nœud »): that ending is not this test's. Claims run one Go call per file, so
  // the first pending one leaves the whole claim phase between it and the first mark (FM1a4 plan §3).
  const bulk = Array.from({ length: FILES }, (_, i) => `bulk/f${i}.md`);
  const claimsOn = await claimRecords(ALICE, docsA, bulk);
  await expect
    .poll(() => claimsOn().pending, {
      timeout: 120_000,
      intervals: [10],
    })
    .toBeGreaterThan(0);
  const before = claimsOn();
  expect(before.marked).toBe(0);
  // No node is in G before the first mark: Bob has no row of the folder yet (fewer than one).
  expect(await bob.locator(`[data-path^="bulk/"]`).count()).toBeLessThan(1);
  signalOwned(apps[0] as ChildProcess, "SIGKILL");
  await alice.context().close();
  apps[0] = await startInstance(SPARE_PORT, docsA, { home: homeA });
  alice = await open(browser, ALICE);
  // The restart resumes every claim the kill left by writing its node (FD-4): none stays pending, and
  // none is retired, which only a crash after a mark may do.
  await expect.poll(() => claimsOn().pending, { timeout: 120_000 }).toBe(0);
  expect(claimsOn().retired, "a claim the kill left is retired").toBe(0);
  await expect(status(alice)).toHaveText(/Synchronisé/, { timeout: 120_000 });
  await expect(status(bob)).toHaveText(/Synchronisé/, { timeout: 120_000 });
  // One row per file: no file twice, no suffixed copy.
  await expect(bob.locator(`[data-path^="bulk/"]`)).toHaveCount(FILES, { timeout: 120_000 });
  for (let i = 0; i < FILES; i++)
    await expect(bob.locator(`[data-path="bulk/f${i}.md"]`)).toHaveCount(1);
  const on = readdirSync(join(await projectDir(BOB, docsB), "bulk")).sort();
  expect(on).toEqual(Array.from({ length: FILES }, (_, i) => `f${i}.md`).sort());
  for (const name of on)
    expect(readFileSync(join(await projectDir(BOB, docsB), "bulk", name), "utf8")).toBe(
      readFileSync(join(dir, name), "utf8"),
    );
  await bob.locator(`[data-path="bulk/f0.md"]`).click();
});
