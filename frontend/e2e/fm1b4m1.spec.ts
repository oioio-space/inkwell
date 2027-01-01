import { watch, writeFileSync } from "node:fs";
import { dirname } from "node:path";
import type { Page } from "@playwright/test";
import { readDisk } from "./disk";
import { expect, test } from "./fixtures";
import { fm1aRig, status } from "./fm1aRig";
import { row } from "./fm1bRig";
import { editor } from "./helpers";
import { cell, grid } from "./sheetHelpers";

// FM1b-4m1 (docs/design/spec.md §5.7, GF-1 to GF-3): what she does to an open file, from the file list or a banner,
// costs her neither her place, nor a key, nor a click. Real clicks and keys through two real instances; the files are
// left to their first edit (`__inkwellHoldDiscovery`), the short state of a file just put in the folder.
// No timeout of its own (the clock-bounds ledger only shrinks, TB1): waits are `waitFor()` or events of the folder.

const rig = fm1aRig("fm1b4m1", (p) =>
  status(p)
    .filter({ hasText: /Synchronisé/ })
    .waitFor(),
);
let alice: Page;
let bob: Page;

const title = (p: Page, name: string) => p.locator(".ttl small").getByText(name, { exact: true });

/** Resolves once the text of `file` passes `ok`: judged now, then at each event of its folder. */
const onDisk = (file: string, ok: (text: string) => boolean) =>
  new Promise<void>((resolve) => {
    const judge = () => {
      const text = readDisk(file);
      if (text === undefined || !ok(text)) return;
      events.close();
      resolve();
    };
    const events = watch(dirname(file), judge);
    judge();
  });

/** `p` opens `name`, a file of hers holding `text` that no discovery shares before she types in it. */
async function openOwn(p: Page, file: string, name: string, text: string) {
  await p.evaluate((n) => {
    const g = globalThis as { __inkwellHoldDiscovery?: string[] };
    g.__inkwellHoldDiscovery = [...(g.__inkwellHoldDiscovery ?? []), n];
  }, name);
  writeFileSync(file, text);
  await row(p, name).click();
  await title(p, name).waitFor();
}

/** « Ne pas synchroniser » from the row's menu, as a person does it: a right click, then the item. */
async function optOut(p: Page, name: string) {
  await row(p, name).click({ button: "right" });
  await p.getByRole("menuitem", { name: "Ne pas synchroniser" }).click();
  await p.getByText(/déjà partagé/).waitFor();
}

test.beforeAll(async ({ browser }) => {
  ({ alice, bob } = await rig.start(browser));
});
test.afterAll(() => rig.stop());

test("FM1b4m1-E2E-1 GF-1 « Ne pas synchroniser » while she writes: same editor and caret, no word cut", async () => {
  const file = await rig.aliceFile("place.md");
  await openOwn(alice, file, "place.md", "Ligne un\n\nLigne trois\n");
  await editor(alice).locator(".cm-line").nth(1).click();
  await alice.keyboard.type("alpha beta gamma delta");
  const shown = await editor(alice).elementHandle();
  await optOut(alice, "place.md");
  await alice.keyboard.type(" epsilon zeta");
  await onDisk(file, (t) => t.includes("zeta"));
  expect(readDisk(file)).toBe("Ligne un\nalpha beta gamma delta epsilon zeta\nLigne trois\n");
  expect(await editor(alice).evaluate((now, then) => now === then, shown), "the same editor").toBe(
    true,
  );
});

test("FM1b4m1-E2E-2 GF-1 GF-2 in a table: the cell keeps the keyboard, and Ctrl+Z undoes her key", async () => {
  const file = await rig.aliceFile("place.csv");
  await openOwn(alice, file, "place.csv", "nom,total\na,1\nb,2\n");
  await cell(alice, 0, 1).click();
  await alice.keyboard.type("99");
  await alice.keyboard.press("Enter");
  await onDisk(file, (t) => t.includes("a,99"));
  await optOut(alice, "place.csv");
  await expect(grid(alice)).toBeFocused();
  await alice.keyboard.type("5");
  await alice.keyboard.press("Enter");
  await onDisk(file, (t) => t === "nom,total\na,99\nb,5\n");
  await alice.keyboard.press("Control+z");
  await alice.keyboard.press("Control+z");
  await onDisk(file, (t) => t === "nom,total\na,1\nb,2\n");
});

test("FM1b4m1-E2E-3 GF-2 GF-3 « Garder la version du projet » right after a key: one click is enough", async () => {
  // Each shares a file of that name. The identifiers say whose takes the name for everyone: the other one is asked.
  const files = { Alice: await rig.aliceFile("both.md"), Bob: await rig.bobFile("both.md") };
  await openOwn(alice, files.Alice, "both.md", "Alice\n");
  await openOwn(bob, files.Bob, "both.md", "Bob\n");
  for (const p of [alice, bob]) {
    await editor(p).click();
    await p.keyboard.type("shared ");
    const other = p === alice ? bob : alice;
    await other.locator('[data-path^="both ("]').waitFor();
  }
  const keep = (p: Page) => p.getByRole("button", { name: "Garder la version du projet" });
  const she = await Promise.any(
    [alice, bob].map((p) =>
      keep(p)
        .waitFor()
        .then(() => p),
    ),
  );
  const [hers, theirs] = she === alice ? (["Alice", "Bob"] as const) : (["Bob", "Alice"] as const);
  await editor(she).click();
  await she.keyboard.type("last ");
  await keep(she).click();
  await expect(keep(she), "one click answers").toHaveCount(0);
  await onDisk(files[hers], (t) => t.includes(theirs)); // the name is theirs now
  // Her page follows her file under its other name (FO-9), her last key in it.
  await she
    .locator(".ttl small")
    .getByText(/^both \(/)
    .waitFor();
  await expect(editor(she)).toContainText("last");
  await expect(editor(she)).toBeFocused();
});
