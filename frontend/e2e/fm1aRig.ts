import type { ChildProcess } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Browser, Page } from "@playwright/test";
import { acceptJoin, freshInvitation, open, rename } from "./helpers";
import { startInstance, stopInstance } from "./instance";
import { DAVE_PORT, SPARE_PORT } from "./ports";
import { projectDir } from "./sheetHelpers";

// The two-instance rig of FM1a and FM1a5 (fm1a.spec.ts, fm1a5.spec.ts): Alice and Bob, two real
// instances of their own joined by invitation, so the disks are the tests' to read and write. It holds no
// clock bound: each spec file says how it waits for « Synchronisé ».

export const ALICE = `http://127.0.0.1:${SPARE_PORT}/`;
export const BOB = `http://127.0.0.1:${DAVE_PORT}/`;

export const status = (p: Page) => p.getByRole("status").first();

/** `tag` names the temporary folders; `synced` resolves once a page says it is synced. */
export function fm1aRig(tag: string, synced: (p: Page) => Promise<void>) {
  let docsA = "";
  let docsB = "";
  let homeA = "";
  const apps: ChildProcess[] = [];
  const pages: Page[] = [];
  const temp = (what: string) => mkdtempSync(join(tmpdir(), `inkwell-e2e-${tag}-${what}-`));
  return {
    aliceFile: async (name: string) => join(await projectDir(ALICE, docsA), name),
    bobFile: async (name: string) => join(await projectDir(BOB, docsB), name),
    /** Starts Alice, runs `beforeBob`, then starts Bob, who joins by invitation. */
    async start(browser: Browser, beforeBob?: () => Promise<void>) {
      docsA = temp("a");
      docsB = temp("b");
      homeA = temp("home");
      apps.push(await startInstance(SPARE_PORT, docsA, { home: homeA }));
      const alice = await open(browser, ALICE);
      pages.push(alice);
      await beforeBob?.();
      apps.push(await startInstance(DAVE_PORT, docsB));
      const bob = await open(browser, BOB, true);
      pages.push(bob);
      const text = await freshInvitation(alice, "Alice");
      await bob.getByRole("button", { name: "Partager" }).click();
      await rename(bob, "Bob");
      await bob.getByPlaceholder("Collez l'invitation ici").fill(text);
      await acceptJoin(bob);
      for (const p of pages) await synced(p);
      await bob.keyboard.press("Escape");
      // `apps` is the rig's own list: a test that restarts an instance replaces its entry there.
      return { docsA, docsB, homeA, apps, alice, bob };
    },
    stop: async () => {
      for (const p of pages) await p.context().close();
      for (const app of apps) await stopInstance(app);
      for (const d of [docsA, docsB, homeA]) if (d) rmSync(d, { recursive: true, force: true });
    },
  };
}
