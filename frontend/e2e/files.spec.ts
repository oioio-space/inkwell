import { rmSync, unlinkSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { docsRoot, mainTypIn } from "./disk";
import { expect, test } from "./fixtures";
import { editor, open } from "./helpers";
import { ALICE_PORT, ALICE_URL } from "./ports";

test("FM-OPEN-1 FM-OPEN-2 FM-OPEN-3: sidebar opens each projection and names the active file", async ({
  browser,
}, info) => {
  const page = await open(browser, ALICE_URL);
  await editor(page).fill("= Main L2\n");
  await page.keyboard.press("ControlOrMeta+s");
  await expect.poll(() => mainTypIn(join(docsRoot, String(ALICE_PORT)))).toBeTruthy();
  const dir = dirname(mainTypIn(join(docsRoot, String(ALICE_PORT))));
  const files = {
    "l2.txt": "Plain L2",
    "l2.md": "# Markdown L2",
    "l2.typ": "= Typst L2",
    "l2.csv": "Name,Count\nApple,42\n",
    "l2.png": Buffer.from(
      "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=",
      "base64",
    ),
    "l2.bin": Buffer.from([0, 255, 0]),
  };
  try {
    for (const [name, text] of Object.entries(files)) writeFileSync(join(dir, name), text);
    for (const [name, text] of Object.entries(files)) {
      await page.locator(`[data-path="${name}"]`).click();
      await expect(page.locator(".ttl small")).toHaveText(name);
      await expect(page.locator(`[data-path="${name}"]`)).toHaveAttribute("aria-current", "page");
      // ED1: every text file opens editable, the grid included; opening shares nothing (ED-2).
      if (name.endsWith(".csv")) {
        await expect(page.getByRole("grid")).toHaveAttribute("aria-readonly", "false");
        await expect(page.getByRole("grid")).toContainText("Apple");
        for (const colorScheme of ["light", "dark"] as const) {
          await page.emulateMedia({ colorScheme });
          await page.screenshot({ path: info.outputPath(`files-editable-${colorScheme}.png`) });
        }
        await page.emulateMedia({ colorScheme: "light" });
      } else if (typeof text === "string") {
        await expect(editor(page)).toContainText(text);
        await expect(editor(page)).not.toHaveAttribute("aria-readonly", "true");
      } else if (name.endsWith(".png")) {
        await expect(page.getByRole("img", { name })).toBeVisible();
      } else {
        await expect(page.getByText("Aucun aperçu pour ce type de fichier.")).toBeVisible();
      }
      // The read-only wording of lot G-0a is gone: ED1 replaces it (design §4.16, spec §6.6).
      await expect(
        page.getByText("Dans cette version, ce fichier s'affiche en lecture seule", {
          exact: true,
        }),
      ).toHaveCount(0);
    }
    // Edited, then deleted outside Inkwell while open (design §4.16): the view follows the
    // disk, then the banner of a shared file says it is gone. It stays in view, on its document
    // (§5.7, GF-4, FM1b-4n1: main.typ took its place here, and what she typed next).
    await page.locator('[data-path="l2.txt"]').click();
    await expect(editor(page)).toContainText("Plain L2");
    writeFileSync(join(dir, "l2.txt"), "Plain L2, edited outside");
    await expect(editor(page)).toContainText("edited outside");
    unlinkSync(join(dir, "l2.txt"));
    // The view looks at the file, finds nothing, and looks on: it has not left for another one.
    for (let look = 0; look < 2; look++)
      await page.waitForResponse((r) => r.url().endsWith("l2.txt") && r.status() === 404);
    await expect(page.getByText("l2.txt a été supprimé du disque", { exact: false })).toBeVisible();
    await expect(page.locator('[data-path="l2.txt"]')).toHaveCount(0);
    await expect(editor(page)).toContainText("edited outside");
    await expect(page.locator('[data-path="main.typ"]')).not.toHaveAttribute(
      "aria-current",
      "page",
    );
    await page.locator('[data-path="main.typ"]').click();
    await expect(editor(page)).toContainText("Main L2");
    await expect(editor(page)).not.toHaveAttribute("aria-readonly", "true");
    expect(new URL(page.url()).search).toBe("");
    await editor(page).fill("");
  } finally {
    for (const name of Object.keys(files)) rmSync(join(dir, name), { force: true });
    await page.context().close();
  }
});
