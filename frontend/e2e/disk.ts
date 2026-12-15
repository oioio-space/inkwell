import { createHash } from "node:crypto";
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { blake3 } from "@noble/hashes/blake3.js";
import type { Browser, Page } from "@playwright/test";
import { expect } from "./fixtures";
import { editor } from "./helpers";

/** Where the instances keep their projects (see playwright.config.ts). */
export const docsRoot = process.env.INKWELL_E2E_DOCS ?? "";

/**
 * The `main.typ` of the project an instance has open: among its project folders, the one whose
 * file was written last (an instance that joined another's project has both).
 */
export function mainTypIn(instanceDocs: string): string {
  let best = "";
  let bestTime = -1;
  for (const dir of existsSync(instanceDocs) ? readdirSync(instanceDocs) : []) {
    const file = join(instanceDocs, dir, "main.typ");
    if (!existsSync(file)) continue;
    const time = statSync(file).mtimeMs;
    if (time > bestTime) [best, bestTime] = [file, time];
  }
  expect(best, `a project with a main.typ in ${instanceDocs}`).not.toBe("");
  return best;
}

export const readDisk = (file: string): string | undefined =>
  existsSync(file) ? readFileSync(file, "utf8") : undefined;

/** The bytes of a file on disk, or undefined while it is absent. */
export const readBytes = (file: string): Buffer | undefined =>
  existsSync(file) ? readFileSync(file) : undefined;

/** Whether `file` holds exactly `want`: its size is checked first, so a poll reads a large file only once it may match. */
export const holdsBytes = (file: string, want: Uint8Array): boolean =>
  existsSync(file) && statSync(file).size === want.length && readFileSync(file).equals(want);

/** SHA-256 and BLAKE3 of some bytes, in hex: the two digests a binary file is compared by. */
export const digestsOf = (b: Uint8Array) => ({
  sha256: createHash("sha256").update(b).digest("hex"),
  blake3: Buffer.from(blake3(b)).toString("hex"),
});

/** `size` deterministic bytes: `header`, then a xorshift32 stream seeded by `seed`. */
export function seededBytes(header: Uint8Array, size: number, seed: number): Buffer {
  const out = Buffer.alloc(size);
  out.set(header);
  let x = seed >>> 0 || 1;
  for (let i = header.length; i < size; i++) {
    x ^= x << 13;
    x >>>= 0;
    x ^= x >>> 17;
    x ^= x << 5;
    x >>>= 0;
    out[i] = x & 0xff;
  }
  return out;
}

/** Opens an instance with the saving settings already chosen, as Preferences would store them. */
export async function openWith(
  browser: Browser,
  url: string,
  prefs: {
    saveMode?: "auto" | "manual";
    saveDelay?: number;
    externalPolicy?: "ask" | "import" | "keep";
  },
): Promise<Page> {
  const context = await browser.newContext({
    locale: "fr-FR",
    viewport: { width: 1100, height: 640 },
  });
  await context.addInitScript((value) => {
    localStorage.setItem("inkwell.settings", JSON.stringify(value));
  }, prefs);
  const page = await context.newPage();
  await page.goto(url);
  await expect(editor(page)).toBeVisible();
  return page;
}

/**
 * Checks `condition` over a window of `ms` and fails as soon as it is false: for "nothing happens"
 * assertions, which no single condition can wait for.
 */
export async function holds(what: string, condition: () => boolean, ms: number): Promise<void> {
  const end = Date.now() + ms;
  do {
    expect(condition(), what).toBe(true);
    await new Promise((r) => setTimeout(r, 50));
  } while (Date.now() < end);
}
