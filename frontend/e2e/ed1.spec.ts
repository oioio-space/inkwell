import type { ChildProcess } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Browser, Page } from "@playwright/test";
import { readDisk } from "./disk";
import { expect, test } from "./fixtures";
import { acceptJoin, editor, freshInvitation, open, rename } from "./helpers";
import { startInstance, stopInstance } from "./instance";
import { DAVE_PORT, SPARE_PORT } from "./ports";
import { cell, grid, pick, projectDir } from "./sheetHelpers";

// ED1 (docs/plans/2026-12-03-ed1-edit-any-file.md §6): a person edits any text file of the project,
// with others, through the way in a person uses: a click on the file in the sidebar. Two real
// instances of their own, joined by invitation, so the disks are the test's to read and write.

const ALICE = `http://127.0.0.1:${SPARE_PORT}/`;
const BOB = `http://127.0.0.1:${DAVE_PORT}/`;
const CRLF = "nom,qte\r\nA,1\r\nB,2\r\nC,3\r\n";

let docsA = "";
let docsB = "";
let apps: ChildProcess[] = [];
let alice: Page;
let bob: Page;

test.describe.configure({ mode: "serial" });

async function joined(browser: Browser) {
  alice = await open(browser, ALICE);
  bob = await open(browser, BOB, true);
  const text = await freshInvitation(alice, "Alice");
  await bob.getByRole("button", { name: "Partager" }).click();
  await rename(bob, "Bob");
  await bob.getByPlaceholder("Collez l'invitation ici").fill(text);
  await acceptJoin(bob);
  for (const p of [alice, bob])
    await expect(p.getByRole("status").first()).toHaveText(/Synchronisé/, { timeout: 60_000 });
  await bob.keyboard.press("Escape");
}

test.beforeAll(async ({ browser }) => {
  test.setTimeout(180_000);
  docsA = mkdtempSync(join(tmpdir(), "inkwell-e2e-ed1-a-"));
  docsB = mkdtempSync(join(tmpdir(), "inkwell-e2e-ed1-b-"));
  apps = [await startInstance(SPARE_PORT, docsA), await startInstance(DAVE_PORT, docsB)];
  await joined(browser);
  // Alice's folder holds a CRLF table, written there by another program.
  writeFileSync(join(await projectDir(ALICE, docsA), "data.csv"), CRLF);
});

test.afterAll(async () => {
  for (const p of [alice, bob]) await p?.context().close();
  for (const app of apps) await stopInstance(app);
  for (const d of [docsA, docsB]) rmSync(d, { recursive: true, force: true });
});

const aliceFile = async (name: string) => join(await projectDir(ALICE, docsA), name);
const bobFile = async (name: string) => join(await projectDir(BOB, docsB), name);

// The bytes of a cell edit follow ADR 0026 (« Édition collaborative »): written while nobody else has the file open,
// minimal RFC 4180 quoting (`9`); written while another person is in it, always quoted (`"7"`), so that two
// concurrent replacements of one cell still merge into one cell (collab.test.ts, CSV-04b). Which form a write takes
// depends on what its writer's grid has heard, so the test first establishes that state, then asserts its bytes.

/** The other person's name tag in `p`'s grid: shown once `p` has heard that person's presence on the open file. */
const tagOf = (p: Page, name: string) => grid(p).locator(".tag", { hasText: name });

test("ED1-E2E-1 a CSV clicked in the sidebar is edited by both, on both disks, each in its own line endings", async () => {
  test.setTimeout(120_000);
  // Alone in the file: Bob has not opened it, so his instance holds no presence on its document and Alice's
  // write is minimally quoted.
  await alice.locator(`[data-path="data.csv"]`).click();
  await expect(grid(alice)).toHaveAttribute("aria-readonly", "false");
  await pick(alice, 1, 1);
  await alice.keyboard.type("9");
  await alice.keyboard.press("Enter");
  const a = await aliceFile("data.csv");
  await expect
    .poll(() => readDisk(a), { timeout: 20_000 })
    .toBe("nom,qte\r\nA,1\r\nB,9\r\nC,3\r\n");
  // Bob's sidebar lists it; his copy is new on his disk: UTF-8 with the system's line ending.
  await bob.locator(`[data-path="data.csv"]`).click({ timeout: 30_000 });
  await expect(cell(bob, 1, 1)).toContainText("9"); // the other person's cursor tag may sit in it
  const b = await bobFile("data.csv");
  await expect.poll(() => readDisk(b), { timeout: 20_000 }).toBe("nom,qte\nA,1\nB,9\nC,3\n");
  // Both in the file: the tag and the quoting come from the same presence update (Sheet.svelte), so Bob's visible
  // tag of Alice implies his model quotes; Alice's tag of Bob keeps the scenario symmetric.
  await expect(tagOf(bob, "Alice")).toBeVisible({ timeout: 30_000 });
  await pick(bob, 2, 1);
  await expect(tagOf(alice, "Bob")).toBeVisible({ timeout: 30_000 });
  // Bob edits another cell: Alice's grid and both disks follow, each in its own line endings.
  await bob.keyboard.type("7");
  await bob.keyboard.press("Enter");
  await expect(cell(alice, 2, 1)).toContainText("7", { timeout: 20_000 });
  await expect
    .poll(() => readDisk(a), { timeout: 20_000 })
    .toBe('nom,qte\r\nA,1\r\nB,9\r\nC,"7"\r\n');
  await expect.poll(() => readDisk(b), { timeout: 20_000 }).toBe('nom,qte\nA,1\nB,9\nC,"7"\n');
});

test("ED1-E2E-2 a Markdown note clicked in the sidebar has its formatting bar; Bold then typing writes **x**", async () => {
  test.setTimeout(60_000);
  const file = await aliceFile("notes.md");
  writeFileSync(file, "# Notes\n");
  await alice.locator(`[data-path="notes.md"]`).click({ timeout: 20_000 });
  await expect(alice.getByRole("toolbar", { name: /mise en forme/i })).toBeVisible();
  await editor(alice).click();
  await alice.keyboard.press("ControlOrMeta+End");
  await alice.keyboard.press("Enter");
  await alice
    .getByRole("toolbar", { name: /mise en forme/i })
    .getByRole("button", { name: "Gras" })
    .click();
  await alice.keyboard.type("x");
  await expect.poll(() => readDisk(file), { timeout: 20_000 }).toContain("**x**");
});

test("ED1-E2E-3 an outside edit of the open CSV is merged, its cells marked, and reaches Bob", async () => {
  test.setTimeout(60_000);
  await alice.locator(`[data-path="data.csv"]`).click();
  const a = await aliceFile("data.csv");
  await expect.poll(() => readDisk(a)).toBe('nom,qte\r\nA,1\r\nB,9\r\nC,"7"\r\n');
  writeFileSync(a, readFileSync(a, "utf8").replace("A,1", "A,5"));
  await expect(cell(alice, 0, 1)).toHaveText("5", { timeout: 20_000 });
  await expect(cell(alice, 0, 1)).toHaveClass(/fresh/);
  await expect(cell(bob, 0, 1)).toContainText("5", { timeout: 20_000 });
});

/** Chooses `option` among the radios of Preferences (the person's own way to set it), then closes. */
async function prefer(p: Page, option: string) {
  await p.getByRole("button", { name: "Menu principal" }).click();
  await p.getByRole("menuitem", { name: "Préférences" }).click();
  await p.getByRole("radio", { name: option }).click();
  await p.keyboard.press("Escape");
}

/** Chooses `option` in the « Quand un fichier change sur le disque » dropdown of Preferences, then closes. */
async function preferOutside(p: Page, option: string) {
  await p.getByRole("button", { name: "Menu principal" }).click();
  await p.getByRole("menuitem", { name: "Préférences" }).click();
  await p
    .getByRole("combobox", { name: /Quand un fichier change sur le disque/ })
    .selectOption({ label: option });
  await p.keyboard.press("Escape");
}

const historyDrawer = (p: Page) => p.getByTestId("history-drawer");
const moments = (p: Page) => p.getByRole("listbox", { name: "Moments de l'historique" });

test("ED1-K1e chapter.typ clicked in the sidebar is editable, shows the entry's preview and offers Present; notes.md shows neither; Bob's people list shows Alice on the file she has open", async () => {
  test.setTimeout(90_000);
  writeFileSync(await aliceFile("chapter.typ"), "= Chapitre\n");
  await alice.locator(`[data-path="chapter.typ"]`).click({ timeout: 20_000 });
  await expect(editor(alice)).toContainText("Chapitre");
  await expect(editor(alice)).toHaveAttribute("contenteditable", "true");
  await editor(alice).click();
  await alice.keyboard.press("ControlOrMeta+End");
  await alice.keyboard.type("Texte du chapitre.");
  await expect
    .poll(async () => readDisk(await aliceFile("chapter.typ")), { timeout: 20_000 })
    .toContain("Texte du chapitre.");
  // The entry's preview, and Present (the palette offers it, enabled).
  await expect(alice.locator(".side-preview")).toBeVisible();
  await alice.keyboard.press("Control+Shift+P");
  await alice.getByRole("combobox", { name: "Rechercher une commande" }).fill("présenter");
  const present = alice.getByRole("listbox", { name: "Commandes" }).getByRole("option").first();
  await expect(present).toContainText("Présenter");
  await expect(present).not.toHaveAttribute("aria-disabled", "true");
  await alice.keyboard.press("Escape");
  // A Markdown note: neither.
  await alice.locator(`[data-path="notes.md"]`).click();
  await expect(alice.locator(".side-preview")).toBeHidden();
  // Bob, on the same chapter, sees Alice there.
  await bob.locator(`[data-path="chapter.typ"]`).click({ timeout: 30_000 });
  await alice.locator(`[data-path="chapter.typ"]`).click();
  await bob.getByRole("button", { name: "Voir les personnes" }).click();
  const panel = bob.getByRole("dialog", { name: "Personnes" });
  await expect(panel.getByText(/· chapter\.typ/).first()).toBeVisible({ timeout: 20_000 });
  await panel.getByRole("button", { name: "Fermer" }).click();
});

test("ED1-K2e manual mode: Alice types in notes.md and main.typ, ● shows on each; Ctrl+S on notes.md writes both; notes.md deleted outside, Ctrl+S recreates notes.md and leaves main.typ as it is", async () => {
  test.setTimeout(90_000);
  await prefer(alice, "Avec Ctrl+S");
  const notes = await aliceFile("notes.md");
  const main = await aliceFile("main.typ");
  try {
    await alice.locator(`[data-path="notes.md"]`).click();
    await editor(alice).click();
    await alice.keyboard.press("ControlOrMeta+End");
    await alice.keyboard.type(" note-k2");
    await expect(alice.getByTestId("unsaved-dot")).toBeVisible();
    await alice.locator(`[data-path="main.typ"]`).click();
    await editor(alice).click();
    await alice.keyboard.press("ControlOrMeta+End");
    await alice.keyboard.type(" main-k2");
    await expect(alice.getByTestId("unsaved-dot")).toBeVisible();
    expect(readDisk(notes)).not.toContain("note-k2");
    expect(readDisk(main) ?? "").not.toContain("main-k2");
    // Ctrl+S on notes.md writes both files.
    await alice.locator(`[data-path="notes.md"]`).click();
    await editor(alice).click();
    await alice.keyboard.press("ControlOrMeta+s");
    await expect.poll(() => readDisk(notes), { timeout: 10_000 }).toContain("note-k2");
    await expect.poll(() => readDisk(main), { timeout: 10_000 }).toContain("main-k2");
    await expect(alice.getByTestId("unsaved-dot")).toBeHidden();
    // notes.md deleted outside: Ctrl+S recreates it, main.typ stays as it is.
    const mainBefore = readDisk(main);
    rmSync(notes);
    await expect(alice.getByText(/notes\.md/).first()).toBeVisible();
    await expect(alice.getByTestId("unsaved-dot")).toBeVisible({ timeout: 20_000 });
    await editor(alice).click();
    await alice.keyboard.press("ControlOrMeta+s");
    await expect.poll(() => readDisk(notes), { timeout: 10_000 }).toContain("note-k2");
    expect(readDisk(main)).toBe(mainBefore);
  } finally {
    await prefer(alice, "Automatiquement");
  }
});

test("ED1-K3e ask mode: notes.md edited outside while main.typ is shown: the host's +1 question shows; a click on notes.md shows its banner, and main.typ's area has none", async () => {
  test.setTimeout(90_000);
  await preferOutside(alice, "Me demander");
  const notes = await aliceFile("notes.md");
  const outside = alice.getByRole("button", { name: "Garder ma version" });
  try {
    await alice.locator(`[data-path="main.typ"]`).click();
    await expect.poll(() => readDisk(notes), { timeout: 10_000 }).toContain("note-k2");
    writeFileSync(notes, `${readDisk(notes)}\nligne-k3\n`);
    // Listed by the host while main.typ is shown: the question for notes.md, never dropped.
    await expect(
      alice
        .getByText("notes.md a été modifié en dehors d'Inkwell")
        .or(alice.getByRole("button", { name: "+1 question" })),
    ).toBeVisible({ timeout: 20_000 });
    await expect(outside).toBeHidden();
    // notes.md opens: its own question, with the two versions.
    await alice.locator(`[data-path="notes.md"]`).click();
    await expect(outside).toBeVisible({ timeout: 20_000 });
    await expect(alice.getByRole("button", { name: "Garder la version du projet" })).toBeVisible();
    // Back on main.typ: its area has no such banner.
    await alice.locator(`[data-path="main.typ"]`).click();
    await expect(outside).toBeHidden();
    await alice.locator(`[data-path="notes.md"]`).click();
    await outside.click();
    await expect(editor(alice)).toContainText("ligne-k3", { timeout: 20_000 });
  } finally {
    await preferOutside(alice, "L'intégrer");
  }
});

test("ED1-K4e Alice makes a variant of notes.md in its history; Bob sees it in notes.md's history with its text", async () => {
  test.setTimeout(90_000);
  await alice.locator(`[data-path="notes.md"]`).click();
  await bob.locator(`[data-path="notes.md"]`).click({ timeout: 30_000 });
  for (const p of [alice, bob]) {
    if (!(await historyDrawer(p).isVisible()))
      await p.locator('header [data-cmd="app.review"]').click();
    await expect(historyDrawer(p)).toBeVisible();
  }
  await moments(alice)
    .getByRole("option", { name: /Maintenant/ })
    .click();
  await alice.getByRole("button", { name: "Créer une variante ici" }).click();
  await alice.getByLabel("Nom de la variante").fill("note courte");
  await alice.getByRole("button", { name: "Enregistrer" }).click();
  const row = (p: Page) => moments(p).getByRole("option", { name: /Variante « note courte »/ });
  await row(alice).click();
  await alice.getByRole("button", { name: "Modifier la variante" }).click();
  await editor(alice).click();
  await alice.keyboard.press("ControlOrMeta+End");
  await alice.keyboard.type(" texte-de-variante");
  await alice.getByRole("button", { name: "Revenir au texte principal" }).click();
  // Bob, in notes.md's history: the variant, with its text. The history shows a variant's text in
  // its comparison with the main text (« Comparer avec le texte principal »): a row shows only its
  // name, author and state.
  await expect(row(bob)).toBeVisible({ timeout: 30_000 });
  await row(bob).click();
  await bob.getByRole("button", { name: "Comparer avec le texte principal" }).click();
  const diff = bob.getByTestId("diff-view");
  await expect(diff).toContainText("la variante « note courte »");
  await expect(diff).toContainText("texte-de-variante", { timeout: 30_000 });
  await diff.getByRole("button", { name: "Fermer" }).click();
  await expect(diff).toBeHidden();
  for (const p of [alice, bob]) await p.locator('header [data-cmd="app.review"]').click();
});

test("ED1-K6e a problem in chapter.typ opens chapter.typ at its line", async () => {
  test.setTimeout(90_000);
  // A chapter with an error on its third line, included by the entry.
  await alice.locator(`[data-path="chapter.typ"]`).click();
  await editor(alice).click();
  await alice.keyboard.press("ControlOrMeta+a");
  await alice.keyboard.type("= Chapitre\nUn texte.\n#nimporte-quoi-k6\n");
  await expect
    .poll(async () => readDisk(await aliceFile("chapter.typ")), { timeout: 20_000 })
    .toContain("nimporte-quoi-k6");
  await alice.locator(`[data-path="main.typ"]`).click();
  await editor(alice).click();
  await alice.keyboard.press("ControlOrMeta+End");
  await alice.keyboard.type('\n#include "chapter.typ"\n');
  await expect(alice.getByTestId("problems")).toHaveAttribute("data-errors", /[1-9]/, {
    timeout: 60_000,
  });
  // A plain click on the counter steps to the next problem, here the only one, in chapter.typ.
  await alice.locator('[data-el="status.problems"]').click();
  // chapter.typ is open, the caret on its third line.
  await expect(editor(alice)).toContainText("nimporte-quoi-k6", { timeout: 20_000 });
  await expect(alice.locator(".cm-activeLine")).toContainText("nimporte-quoi-k6");
});

test("ED1-E2E-4 for a reader the grid is read-only and the reader banner shows", async () => {
  test.setTimeout(60_000);
  await alice.getByRole("button", { name: "Voir les personnes" }).click();
  const panel = alice.getByRole("dialog", { name: "Personnes" });
  await panel.getByLabel("Rôle de Bob").selectOption("reader");
  await panel.getByRole("button", { name: "Fermer" }).click();
  await bob.locator(`[data-path="data.csv"]`).click();
  await expect(bob.getByTestId("access-banner")).toContainText(
    "Vous lisez ce document sans pouvoir le modifier",
    { timeout: 20_000 },
  );
  await expect(grid(bob)).toHaveAttribute("aria-readonly", "true");
});

test("ED1 UX 3: for a reader on data.csv the read-only sentence is said once, by the banner", async () => {
  test.setTimeout(60_000);
  await bob.locator(`[data-path="data.csv"]`).click();
  await expect(grid(bob)).toHaveAttribute("aria-readonly", "true", { timeout: 20_000 });
  const sentence = bob.getByText("Vous lisez ce document sans pouvoir le modifier");
  await expect(bob.getByTestId("access-banner")).toBeVisible();
  await expect(sentence).toHaveCount(1);
});

test("ED1-E2E-5 a reader's outside edit stays his: the diverged banner shows and Alice's text is unchanged", async () => {
  test.setTimeout(60_000);
  await bob.locator(`[data-path="data.csv"]`).click();
  const b = await bobFile("data.csv");
  writeFileSync(b, readFileSync(b, "utf8").replace("B,9", "B,0"));
  await expect(
    bob.getByText("data.csv a été modifié hors d'Inkwell : cette modification n'est pas partagée"),
  ).toBeVisible({ timeout: 20_000 });
  // Never shared: both say « Synchronisé » (their heads are equal, W33) and Alice keeps 9.
  for (const p of [alice, bob])
    await expect(p.getByRole("status").first()).toHaveText(/Synchronisé/, { timeout: 30_000 });
  await alice.locator(`[data-path="data.csv"]`).click();
  await expect(cell(alice, 1, 1)).toHaveText("9");
  expect(readDisk(b)).toContain("B,0");
});
