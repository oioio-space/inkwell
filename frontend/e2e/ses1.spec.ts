import type { ChildProcess } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { crc32, deflateSync } from "node:zlib";
import type { Page } from "@playwright/test";
import { expect, test } from "./fixtures";
import { fm1bRig, row } from "./fm1bRig";
import { clear, open, typeAtEnd } from "./helpers";
import { startInstance, stopInstance } from "./instance";
import { SPARE_PORT, SPARE_URL } from "./ports";
import { projectDir } from "./sheetHelpers";

// SES1 (docs/plans/2027-01-01-ses1-session-defects.md): what the owner saw in the first session, in the real app. A
// file name is taken from the list, and the preview follows a picture that changes on this disk while nobody types.
// No timeout of its own and no fixed wait (the clock-bounds ledger only shrinks, TB1).

/** A PNG of 8 by 8 points of one colour. */
function png(red: number, green: number, blue: number): Buffer {
  const chunk = (type: string, data: Buffer) => {
    const body = Buffer.concat([Buffer.from(type, "latin1"), data]);
    const [size, sum] = [Buffer.alloc(4), Buffer.alloc(4)];
    size.writeUInt32BE(data.length);
    sum.writeUInt32BE(crc32(body));
    return Buffer.concat([size, body, sum]);
  };
  const header = Buffer.from([0, 0, 0, 8, 0, 0, 0, 8, 8, 2, 0, 0, 0]);
  const line = Buffer.from([0, ...Array(8).fill([red, green, blue]).flat()]);
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", header),
    chunk("IDAT", deflateSync(Buffer.concat(Array(8).fill(line)))),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}
const RED = png(255, 0, 0);
const GREEN = png(0, 160, 0);
const BLUE = png(0, 0, 255);

/** The preview's page that shows these bytes: its `src` is an SVG in base64, which holds the file's own base64. */
function picture(p: Page, bytes: Buffer) {
  const inner = bytes.toString("base64");
  // Base64 takes the text three bytes at a time: three alignments, each without the characters its neighbours share.
  const forms = [0, 1, 2].map((shift) =>
    Buffer.from("x".repeat(shift) + inner)
      .toString("base64")
      .replace(/=+$/, "")
      .slice(shift === 0 ? 0 : 4, -4),
  );
  return p.locator(forms.map((f) => `[data-page] img[src*="${f}"]`).join(", ")).first();
}

test.describe("one device", () => {
  // An instance of its own: what these tests leave in the folder is not in the way of the next files.
  let docs = "";
  let home = "";
  let app: ChildProcess;
  test.beforeAll(async () => {
    docs = mkdtempSync(join(tmpdir(), "inkwell-e2e-ses1-docs-"));
    home = mkdtempSync(join(tmpdir(), "inkwell-e2e-ses1-home-"));
    app = await startInstance(SPARE_PORT, docs, { home });
  });
  test.afterAll(async () => {
    await stopInstance(app);
    for (const d of [docs, home]) rmSync(d, { recursive: true, force: true });
  });

  test("SES1-E2E-1 a file name taken from the list completes the path, and Ctrl+Z takes it back in one step", async ({
    browser,
  }) => {
    const page = await open(browser, SPARE_URL);
    writeFileSync(join(await projectDir(SPARE_URL, docs), "ses1.png"), RED);
    await row(page, "ses1.png").waitFor();
    await clear(page);
    await page.waitForFunction(() =>
      (globalThis as { __inkwellLanguageReady?: () => boolean }).__inkwellLanguageReady?.(),
    );
    const typed = '#image("ses1';
    await typeAtEnd(page, typed);
    const option = page.locator(".cm-tooltip-autocomplete li", { hasText: "ses1.png" });
    await page.keyboard.press("ControlOrMeta+Space");
    await option.waitFor();
    await option.click();
    const line = page.locator(".cm-line");
    await expect(line, "SES1-E2E-1 the path").toHaveText('#image("ses1.png")');
    await page.keyboard.press("ControlOrMeta+z");
    await expect(line, "SES1-E2E-1 one undo").toHaveText(typed);
    await page.context().close();
  });

  test("SES1-E2E-2 a private picture changed by another program changes in the preview without a keystroke", async ({
    browser,
  }) => {
    const page = await open(browser, SPARE_URL);
    const folder = join(await projectDir(SPARE_URL, docs), "ses1");
    mkdirSync(folder, { recursive: true });
    writeFileSync(join(folder, "graine.md"), "graine\n");
    await row(page, "ses1/graine.md").waitFor();
    await page.locator('[data-el="files.folder"]', { hasText: "ses1" }).click({ button: "right" });
    await page.getByRole("menuitem", { name: "Ne pas synchroniser" }).click();
    await page.getByText(/ses1.{0,2}reste sur votre ordinateur/).waitFor();
    writeFileSync(join(folder, "photo.png"), RED);
    await row(page, "ses1/photo.png").waitFor();
    await clear(page);
    await typeAtEnd(page, '#image("ses1/photo.png")');
    await picture(page, RED).waitFor();

    writeFileSync(join(folder, "photo.png"), BLUE);
    await expect(picture(page, BLUE), "SES1-E2E-2 the preview").toBeVisible();
    await page.context().close();
  });
});

test.describe("two devices", () => {
  const rig = fm1bRig("ses1");

  test("SES1-E2E-3 « Garder celui reçu » puts the received picture in the preview without a keystroke", async ({
    browser,
  }) => {
    writeFileSync(rig.aliceFile("logo.png"), RED);
    await clear(rig.alice);
    await typeAtEnd(rig.alice, '#image("logo.png")');
    await picture(rig.bob, RED).waitFor();

    await rig.replaceApart(browser, GREEN, BLUE);
    // Either device may lose (last writer wins): the one that lost is asked.
    const keep = (p: Page) =>
      p.getByRole("button", { name: "Garder celui reçu (le mien est mis de côté)" });
    const loser = await Promise.race(
      [rig.alice, rig.bob].map(async (p) => {
        await keep(p).waitFor();
        return p;
      }),
    );
    const [mine, theirs] = loser === rig.alice ? [BLUE, GREEN] : [GREEN, BLUE];
    await picture(loser, mine).waitFor();

    await keep(loser).click();
    await expect(picture(loser, theirs), "SES1-E2E-3 the preview").toBeVisible();

    // Another program changes the received picture, then takes its change back: the file's first bytes are no news for
    // the document, and the preview shows them again all the same.
    const file = (loser === rig.alice ? rig.aliceFile : rig.bobFile)("logo.png");
    writeFileSync(file, RED);
    await expect(picture(loser, RED), "SES1-E2E-3 edited outside").toBeVisible();
    writeFileSync(file, theirs);
    await expect(picture(loser, theirs), "SES1-E2E-3 put back outside").toBeVisible();
  });
});
