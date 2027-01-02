import { readFileSync, renameSync, writeFileSync } from "node:fs";
import type { Page } from "@playwright/test";
import { expect, test } from "./fixtures";
import { fm1aRig, status } from "./fm1aRig";
import { row } from "./fm1bRig";
import { docText, editor, typeAtEnd } from "./helpers";

// FM1b-4n1 (docs/design/spec.md §5.7, GF-4): the open file is renamed outside Inkwell while she writes, and no word of
// hers lands in another file. Real renames in the folder of a real instance, a second one that receives.
// No timeout of its own (the clock-bounds ledger only shrinks, TB1): a wait is a `locator.waitFor()`, bounded by the
// runner's time for the test.

const rig = fm1aRig("fm1b4n1", (p) =>
  status(p)
    .filter({ hasText: /Synchronisé/ })
    .waitFor(),
);
let alice: Page;
let bob: Page;

const title = (p: Page, name: string) => p.locator(".ttl small").getByText(name, { exact: true });

/** A file of Alice's that nothing holds back, seen by Bob: what left before it has arrived. */
async function witness(name: string) {
  writeFileSync(await rig.aliceFile(name), "témoin\n");
  await row(bob, name).waitFor();
}

/** Nothing of `words` is in the shared document main.typ, as Bob has it. */
async function notInMain(words: string) {
  await row(bob, "main.typ").click();
  await title(bob, "main.typ").waitFor();
  expect(await docText(bob), "nothing of it in the shared document").not.toContain(words);
}

/**
 * The view has been told that `name` is gone. Name and words in one piece: apart, they are also found in what holds both
 * the list of files and the toast of another file, before anything is said of this one.
 */
const toldGone = (name: string) => alice.getByText(`${name} n'est plus dans le projet`).waitFor();

/** How many characters of her text come before the caret. */
const caret = (p: Page) =>
  editor(p).evaluate((el) => {
    const { focusNode, focusOffset } = document.getSelection() ?? {};
    if (!focusNode || !el.contains(focusNode)) return -1;
    const before = document.createRange();
    before.setStart(el, 0);
    before.setEnd(focusNode, focusOffset ?? 0);
    return before.toString().length;
  });

test.beforeAll(async ({ browser }) => {
  ({ alice, bob } = await rig.start(browser));
});
test.afterAll(() => rig.stop());

test("FM1b4n1-E2E-1 GF-4 a shared file renamed outside while she writes: she writes on, in the same file", async () => {
  const file = await rig.aliceFile("lettre.md");
  writeFileSync(file, "Chère Inès,\n");
  await row(bob, "lettre.md").waitFor();
  await row(alice, "lettre.md").click();
  await title(alice, "lettre.md").waitFor();
  await typeAtEnd(alice, "je voulais");

  renameSync(file, await rig.aliceFile("lettre-finale.md"));
  // Told, by the banner of a shared file or the toast of any other; then she types on, without a click.
  await alice
    .getByText(/lettre\.md.* (a été supprimé du disque|n'est plus dans le projet)/)
    .first()
    .waitFor();
  await witness("apres-1.md"); // the view has had the time to leave
  await alice.keyboard.type(" te dire ceci");
  await witness("apres-2.md");
  await expect(title(alice, "lettre.md"), "the same file is shown").toBeVisible();
  await expect(editor(alice)).toContainText("je voulais te dire ceci");
  await notInMain("te dire ceci");
});

test("FM1b4n1-E2E-2 GF-4 a file not shared, renamed outside: it stays shown, and takes no key any more", async () => {
  await alice.evaluate(() => {
    (globalThis as { __inkwellHoldDiscovery?: string[] }).__inkwellHoldDiscovery = ["carnet.md"];
  });
  const file = await rig.aliceFile("carnet.md");
  writeFileSync(file, "mes idées\n");
  await row(alice, "carnet.md").click();
  await title(alice, "carnet.md").waitFor();
  await editor(alice).click();

  renameSync(file, await rig.aliceFile("idees.md"));
  await toldGone("carnet.md");
  await alice.keyboard.type("perdu ou égaré");
  await witness("apres-3.md");
  await expect(title(alice, "carnet.md"), "the same file is shown").toBeVisible();
  await expect(editor(alice)).toHaveAttribute("aria-readonly", "true");
  await expect(editor(alice)).toContainText("mes idées");
  await expect(editor(alice)).not.toContainText("égaré");
  await expect(alice.getByText(/Ce fichier n'est plus à sa place sur le disque/)).toBeVisible();
  await notInMain("égaré");
});

test("FM1b4n1-E2E-3 GF-4 she types without stopping while another file takes the name: no key goes into it", async () => {
  await alice.evaluate(() => {
    (globalThis as { __inkwellHoldDiscovery?: string[] }).__inkwellHoldDiscovery = ["journal.md"];
  });
  const file = await rig.aliceFile("journal.md");
  writeFileSync(file, "mon journal\n");
  await row(alice, "journal.md").click();
  await title(alice, "journal.md").waitFor();
  await editor(alice).click();
  await alice.keyboard.press("ControlOrMeta+Home");
  for (let i = 0; i < 4; i++) await alice.keyboard.press("ArrowRight");
  expect(await caret(alice), "after « mon »").toBe(4);

  // Renamed before her first key: a key would share the file, which then keeps its document (E2E-1).
  renameSync(file, await rig.aliceFile("journal-ancien.md"));
  await toldGone("journal.md");
  expect(await caret(alice), "read-only, the caret where it was").toBe(4);
  const typing = alice.keyboard.type("abcdefghij klmnopqrst uvwxyz 0123456789 ".repeat(2), {
    delay: 90,
  });
  await witness("apres-4.md"); // she is typing, and the name is taken under her keys
  writeFileSync(file, "AUTRE FICHIER\n");
  await alice.getByText(/Un autre fichier porte maintenant ce nom\. Pour l'ouvrir/).waitFor();
  await typing;
  await witness("apres-5.md");
  await expect(editor(alice), "read-only, on what she had").toHaveAttribute(
    "aria-readonly",
    "true",
  );
  await expect(editor(alice)).toBeFocused();
  await expect(editor(alice)).not.toContainText("AUTRE FICHIER");
  expect(readFileSync(file, "utf8"), "no key in the other file").toBe("AUTRE FICHIER\n");
  expect(await caret(alice)).toBe(4);

  // Her file back under its name: she writes on where she was.
  renameSync(await rig.aliceFile("journal-ancien.md"), file);
  await expect(editor(alice)).not.toHaveAttribute("aria-readonly", "true");
  await expect(editor(alice)).toBeFocused();
  expect(await caret(alice), "back, the caret where it was").toBe(4);
  await alice.keyboard.type("vieux ");
  await expect(editor(alice)).toContainText("mon vieux journal");
  await notInMain("0123456789");
});
