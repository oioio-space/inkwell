import type { ChildProcess } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Browser, Page } from "@playwright/test";
import { status } from "../fm1bRig";
import { acceptJoin, freshInvitation, open, rename } from "../helpers";
import { startInstance, stopInstance } from "../instance";
import { DAVE_PORT, SPARE_PORT } from "../ports";
import { projectDir } from "../sheetHelpers";

// The rig of the FM1c-1 walkthrough defects (design spec §4.16.1): Alice sends slowly, so that an arrival can be
// watched, and Bob receives. The knobs exist in the server build only. No timeout and no fixed wait of its own.

const ALICE = `http://127.0.0.1:${SPARE_PORT}/`;
const BOB = `http://127.0.0.1:${DAVE_PORT}/`;

export interface Rig {
  alice: Page;
  bob: Page;
  dirA: string;
  dirB: string;
  aliceApp: ChildProcess;
  close(): Promise<void>;
}

/** Alice and Bob on one shared project; `bobEnv` adds to Bob's instance (its quota). */
export async function twoPeople(
  browser: Browser,
  bobEnv: Record<string, string> = {},
): Promise<Rig> {
  const dirs: string[] = [];
  const temp = (what: string) => {
    const d = mkdtempSync(join(tmpdir(), `inkwell-e2e-ux-fm1c1-${what}-`));
    dirs.push(d);
    return d;
  };
  const docsA = temp("a");
  const docsB = temp("b");
  const aliceApp = await startInstance(SPARE_PORT, docsA, {
    home: temp("home-a"),
    env: { INKWELL_TEST_BULK_RATE: String(512 * 1024) },
  });
  const apps = [aliceApp];
  const pages: Page[] = [];
  const close = async () => {
    for (const p of pages) await p.context().close();
    for (const app of apps) await stopInstance(app);
    for (const d of dirs) rmSync(d, { recursive: true, force: true });
  };
  try {
    const alice = await open(browser, ALICE);
    pages.push(alice);
    const dirA = await projectDir(ALICE, docsA);
    apps.push(await startInstance(DAVE_PORT, docsB, { home: temp("home-b"), env: bobEnv }));
    const bob = await open(browser, BOB, true);
    pages.push(bob);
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
    const dirB = await projectDir(BOB, docsB);
    return { alice, bob, dirA, dirB, aliceApp, close };
  } catch (err) {
    await close();
    throw err;
  }
}

/** The line of a file's row, its progress bar beside the row's button (AR-9). */
export const line = (p: Page, name: string) =>
  p.locator("li", { has: p.locator(`[data-path="${name}"]`) });
