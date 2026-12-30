import { existsSync, mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import type { Locator, Page } from "@playwright/test";
import { expect, test } from "./fixtures";
import { ALICE, fm1aRig, status } from "./fm1aRig";
import { editor } from "./helpers";
import { projectDir } from "./sheetHelpers";

// FM1a5 (docs/plans/2026-12-30-fm1a5-folder-rule-resync.md): a file kept private by its folder's rule
// can be shared again. A folder of its own per test.

// A file of its own, apart from fm1a.spec.ts: a project admits 256 text files, and FM1a-E2E-1..6 use all
// of them. Bob stays a writer. No timeout of its own (the clock-bounds ledger only shrinks, TB1): a wait
// that crosses the disk or the network is a `locator.waitFor()`, bounded by the runner's time for the test.

const rig = fm1aRig("fm1a5", (p) =>
  status(p)
    .filter({ hasText: /Synchronisé/ })
    .waitFor(),
);
const { aliceFile, bobFile } = rig;

let docsA = "";
let alice: Page;
let bob: Page;

test.describe.configure({ mode: "serial" });

test.beforeAll(async ({ browser }) => {
  ({ docsA, alice, bob } = await rig.start(browser));
});

test.afterAll(rig.stop);

/** `folder` holds a shared file, Alice opted it out, then wrote `secret.md` in it: private. */
async function ruledFolder(folder: string) {
  mkdirSync(join(await projectDir(ALICE, docsA), folder), { recursive: true });
  writeFileSync(await aliceFile(`${folder}/graine.md`), "graine\n");
  await bob.locator(`[data-path="${folder}/graine.md"]`).waitFor();
  const row = alice.locator(`[data-el="files.folder"]`, { hasText: folder });
  await row.click({ button: "right" });
  await alice.getByRole("menuitem", { name: "Ne pas synchroniser" }).click();
  // The toast that names the folder: the rule is set.
  await alice.getByText(new RegExp(`${folder}.{0,2}reste sur votre ordinateur`)).waitFor();
  writeFileSync(await aliceFile(`${folder}/secret.md`), "secret\n");
  await alice.locator(`[data-path="${folder}/secret.md"]`).waitFor();
  return row;
}

/** The confirmation names the folder and how many files leave this computer. */
const confirmation = (folder: string) =>
  alice.getByRole("dialog", { name: new RegExp(`Resynchroniser le dossier.*${folder}`) });

/** Clicks a control that must be there: an absent one fails here, not at the end of the test's time. */
async function press(control: Locator) {
  await expect(control).toBeVisible();
  await control.click();
}

/** The toast after a folder's rule is lifted and a file shared. */
const syncedAgain = (folder: string) =>
  alice.getByText(
    new RegExp(`fichiers du dossier.{0,4}${folder}.{0,4}sont de nouveau synchronisés`),
  );

async function bobGetsSecret(folder: string) {
  // The row, then the text, cross the network and Bob's disk: only the test's own time bounds these waits.
  const row = bob.locator(`[data-path="${folder}/secret.md"]`);
  await row.waitFor();
  await row.click();
  await editor(bob).filter({ hasText: "secret" }).waitFor();
}

test("FM1a-E2E-7 FM1A5-1 FM1A5-3 the banner of a file under a folder rule names the folder, asks, and shares it: Bob gets it", async () => {
  await ruledFolder("prive7");
  await alice.locator(`[data-path="prive7/secret.md"]`).click();
  await expect(editor(alice)).not.toBeEditable();
  const back = alice.getByRole("button", { name: /Resynchroniser le dossier.*prive7/ });
  await press(back);
  await confirmation("prive7").waitFor();
  await expect(confirmation("prive7")).toContainText("1 fichier de ce dossier sera partagé");
  // « Annuler » changes nothing: the rule holds and the file stays here.
  await press(confirmation("prive7").getByRole("button", { name: "Annuler" }));
  await expect(editor(alice)).not.toBeEditable();
  expect(existsSync(await bobFile("prive7/secret.md"))).toBe(false);
  await press(back);
  await confirmation("prive7").waitFor();
  await press(confirmation("prive7").getByRole("button", { name: "Resynchroniser" }));
  // First the toast, which goes away by itself: the banner says what the row menu says.
  await syncedAgain("prive7").waitFor();
  await bobGetsSecret("prive7");
  await editor(alice).and(alice.locator(`[contenteditable="true"]`)).waitFor();
  await expect(back).toHaveCount(0);
});

test("FM1a-E2E-8 FM1A5-1 FM1A5-3 the row menu of a file under a folder rule shares it, and says so only then", async () => {
  await ruledFolder("prive8");
  await alice.locator(`[data-path="prive8/secret.md"]`).click({ button: "right" });
  await press(alice.getByRole("menuitem", { name: /Resynchroniser le dossier.*prive8/ }));
  await confirmation("prive8").waitFor();
  await expect(alice.getByText(/de nouveau synchronisé/)).toHaveCount(0);
  await press(confirmation("prive8").getByRole("button", { name: "Resynchroniser" }));
  // First the toast, which goes away by itself; Bob's delivery may be slower than its life.
  await syncedAgain("prive8").waitFor();
  await bobGetsSecret("prive8");
});

test("FM1a-E2E-9 FM1A5-2 the menu of a ruled folder offers « Resynchroniser » while it holds a shared file", async () => {
  const row = await ruledFolder("prive9");
  await row.click({ button: "right" });
  // The item that must be there first: only then is the menu open, and the other's absence means something.
  const back = alice.getByRole("menuitem", { name: /Resynchroniser/ });
  await expect(back).toBeVisible();
  await expect(alice.getByRole("menuitem", { name: "Ne pas synchroniser" })).toHaveCount(0);
  await back.click();
  await confirmation("prive9").waitFor();
  await press(confirmation("prive9").getByRole("button", { name: "Resynchroniser" }));
  await bobGetsSecret("prive9");
});

test("FM1a-E2E-10 FM1A5-4 a built-in exclusion offers no « Resynchroniser »: it could not act", async () => {
  writeFileSync(await aliceFile("Thumbs.db"), "litter\n");
  const row = alice.locator(`[data-path="Thumbs.db"]`);
  await row.waitFor();
  await row.click();
  // The banner that names it: once it is up, its action would be there too.
  await alice.getByText(/Thumbs\.db.{0,2}\(non synchronisé\)/).waitFor();
  await expect(editor(alice)).not.toBeEditable();
  await expect(alice.getByRole("button", { name: /Resynchroniser/ })).toHaveCount(0);
  // Its menu would be empty: the row has no « ⋯ » button, where another file's row has one.
  const actions = (path: string) =>
    alice
      .locator("li", { has: alice.locator(`[data-path="${path}"]`) })
      .locator('[data-el="files.actions"]');
  writeFileSync(await aliceFile("control10.md"), "control\n");
  await alice.locator(`[data-path="control10.md"]`).waitFor();
  await expect(actions("control10.md")).toHaveCount(1);
  await expect(actions("Thumbs.db")).toHaveCount(0);
});
