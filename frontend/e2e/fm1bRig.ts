import type { ChildProcess } from "node:child_process";
import { mkdtempSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Browser, Page } from "@playwright/test";
import { digestsOf, readBytes, seededBytes } from "./disk";
import { expect, keepForWorker, test } from "./fixtures";
import { acceptJoin, freshInvitation, open, rename } from "./helpers";
import { startInstance, stopInstance } from "./instance";
import { DAVE_PORT, SPARE_PORT } from "./ports";
import { projectDir } from "./sheetHelpers";

// The two-instance rig of the binary-file tests (FM1b-2c, docs/plans/2026-12-14-fm1b-blobs-on-join.md §8.4; FM1b-5,
// docs/plans/2026-12-15-fm1b5-blob-versions.md §5): Alice's folder holds logo.png, report.pdf and data.csv, written by
// another program, before Bob joins by invitation. One rig per spec file, serial, one worker. The disks are the
// tests' to read and write; every entry goes through a row or a banner. Nothing waits a fixed time.

export const ALICE = `http://127.0.0.1:${SPARE_PORT}/`;
export const BOB = `http://127.0.0.1:${DAVE_PORT}/`;

export const PNG = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
const PDF = Buffer.from("%PDF-1.7\n");
export const sha256 = (b: Uint8Array | undefined) => (b ? digestsOf(b).sha256 : "absent");

export const LOGO = seededBytes(PNG, 3000, 11);
export const REPORT = seededBytes(PDF, 4 * 1024 * 1024, 22);
export const DATA = Buffer.from("name,qty\nbolt,12\nnut,40\n");

/** The copies of logo.png kept under a suffixed name in a folder. */
export const isKeptLogo = (f: string) => /^logo.+\.png$/.test(f);
export const keptLogos = (dir: string) => readdirSync(dir).filter(isKeptLogo);
/** The SHA-256 of the files of `dir` that `keep` picks (by default, the copies of logo.png kept beside it). */
export const keptDigests = (dir: string, keep: (f: string) => boolean = isKeptLogo) =>
  readdirSync(dir)
    .filter(keep)
    .map((f) => sha256(readBytes(join(dir, f))));
/** The toast of a replacement of logo.png published from the path (BN-11). */
export const published = (p: Page) => p.getByText("logo.png mis à jour pour tout le monde");
/** No two-version question on `p`: neither « Garder » action is offered. */
export const noQuestion = (p: Page) =>
  expect(p.getByRole("button", { name: /^Garder/ })).toHaveCount(0);
export const status = (p: Page) => p.getByRole("status").first();
export const row = (p: Page, name: string) => p.locator(`[data-path="${name}"]`);
/** Local network discovery, for two instances that restart apart (ask.spec.ts does the same). */
const LAN = { INKWELL_LAN: "1" };

/** The rig's state: the pages are replaced when the instances restart, so tests read them from here each time. */
export interface Fm1bRig {
  /** Alice's page; reading it before beforeAll opened it throws. */
  readonly alice: Page;
  /** Bob's page; reading it before beforeAll opened it throws. */
  readonly bob: Page;
  dirA: string;
  dirB: string;
  aliceFile(name: string): string;
  bobFile(name: string): string;
  /**
   * A real divergence: Bob, stopped, has his logo.png set to `bobBytes` on his disk while Alice replaces hers with
   * `aliceBytes`; each publishes its own before they meet (Alice first, then Bob alone), then both restart apart on
   * local discovery. The pages reopened keep their web storage (the names), as a restarted app's webview does.
   */
  replaceApart(browser: Browser, bobBytes: Uint8Array, aliceBytes: Uint8Array): Promise<void>;
}

/** Registers the rig's beforeAll and afterAll in the calling spec file; `tag` names its temporary folders. */
export function fm1bRig(tag: string): Fm1bRig {
  let docsA = "";
  let docsB = "";
  let logDir = "";
  let homeA = "";
  let homeB = "";
  let apps: ChildProcess[] = [];
  /** Bob's instance log, kept across his restart. */
  const bobLog = () => join(logDir, "bob.log");
  const temp = (what: string) => mkdtempSync(join(tmpdir(), `inkwell-e2e-${tag}-${what}-`));
  let alice: Page | undefined;
  let bob: Page | undefined;
  const opened = (p: Page | undefined, who: string): Page => {
    if (!p) throw new Error(`fm1bRig: ${who}'s page is not open (beforeAll has not run)`);
    return p;
  };

  const rig: Fm1bRig = {
    get alice() {
      return opened(alice, "Alice");
    },
    get bob() {
      return opened(bob, "Bob");
    },
    dirA: "",
    dirB: "",
    aliceFile: (name) => join(rig.dirA, name),
    bobFile: (name) => join(rig.dirB, name),
    async replaceApart(browser, bobBytes, aliceBytes) {
      // Bob is stopped: neither device sees the other's replacement before making its own (BN-5a).
      const bobState = await rig.bob.context().storageState();
      await rig.bob.context().close();
      await stopInstance(apps[1] as ChildProcess);
      writeFileSync(rig.bobFile("logo.png"), bobBytes);
      writeFileSync(rig.aliceFile("logo.png"), aliceBytes);
      await expect(published(rig.alice)).toBeVisible({ timeout: 60_000 });
      // Alice stops in turn, so that Bob publishes his own version alone: two concurrent writes of `content`, each
      // device's own value in G when they meet, its claim settled (the case only the lost values hold, BN-5a).
      const aliceState = await rig.alice.context().storageState();
      await rig.alice.context().close();
      await stopInstance(apps[0] as ChildProcess);
      // Both restart apart, each on another port than the one the other's address book holds (the default port is
      // taken or goes to whoever starts first), and the rendezvous is off: local discovery is how the two meet again.
      apps[1] = await startInstance(DAVE_PORT, docsB, { home: homeB, log: bobLog(), env: LAN });
      bob = await open(browser, BOB, true, bobState);
      // The pages reopened here serve the next tests of the serial file; afterAll closes them.
      keepForWorker(rig.bob.context());
      await expect(published(rig.bob)).toBeVisible({ timeout: 60_000 });
      apps[0] = await startInstance(SPARE_PORT, docsA, { home: homeA, env: LAN });
      alice = await open(browser, ALICE, false, aliceState);
      keepForWorker(rig.alice.context());
    },
  };

  test.describe.configure({ mode: "serial", timeout: 600_000 });

  test.beforeAll(async ({ browser }) => {
    docsA = temp("a");
    docsB = temp("b");
    homeA = temp("home-a");
    apps = [await startInstance(SPARE_PORT, docsA, { home: homeA })];
    alice = await open(browser, ALICE);
    rig.dirA = await projectDir(ALICE, docsA);
    // Alice's folder holds three binary files written by another program before Bob joins.
    writeFileSync(rig.aliceFile("logo.png"), LOGO);
    writeFileSync(rig.aliceFile("report.pdf"), REPORT);
    writeFileSync(rig.aliceFile("data.csv"), DATA);
    logDir = temp("log");
    homeB = temp("home-b");
    apps.push(await startInstance(DAVE_PORT, docsB, { home: homeB, log: bobLog() }));
    bob = await open(browser, BOB, true);
    const text = await freshInvitation(rig.alice, "Alice");
    await rig.bob.getByRole("button", { name: "Partager" }).click();
    await rename(rig.bob, "Bob");
    await rig.bob.getByPlaceholder("Collez l'invitation ici").fill(text);
    await acceptJoin(rig.bob);
    for (const p of [rig.alice, rig.bob])
      await expect(status(p)).toHaveText(/Synchronisé/, { timeout: 60_000 });
    await rig.bob.keyboard.press("Escape");
    rig.dirB = await projectDir(BOB, docsB);
  });

  test.afterAll(async () => {
    for (const p of [alice, bob]) await p?.context().close();
    for (const app of apps) await stopInstance(app);
    for (const d of [docsA, docsB, logDir, homeA, homeB])
      if (d) rmSync(d, { recursive: true, force: true });
  });

  return rig;
}
