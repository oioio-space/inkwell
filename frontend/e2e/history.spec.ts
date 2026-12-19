import { randomUUID } from "node:crypto";
import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Locator, Page } from "@playwright/test";
import { expect, test } from "./fixtures";
import {
  acceptJoin,
  clear,
  docText,
  editor,
  freshInvitation,
  open,
  pair,
  pasteAtEnd,
  rename,
  typeAtEnd,
} from "./helpers";
import { startInstance, stopInstance } from "./instance";
import { ALICE_URL, BOB_URL, CAROL_PORT } from "./ports";

// B2: the margin strip, the history drawer, readable differences, variants and the text zoom,
// with two real instances.

const SHOTS =
  "/tmp/claude-1000/-home-mathieu-GolandProjects-inkwell/9e09cb9d-09c5-4b33-8b2b-0d87e3efdfbf/scratchpad/shots";
const shot = (page: Page, name: string, dark: boolean) =>
  page.screenshot({ path: `${SHOTS}/b2-${name}-${dark ? "dark" : "light"}.png` });

test.beforeEach(() => test.setTimeout(90_000));

const drawer = (p: Page) => p.getByTestId("history-drawer");
// The review toggle is `app.review` of the header bar (EX0c1: its testid gave way to its data-cmd).
const toggle = (p: Page) => p.locator('header [data-cmd="app.review"]');

async function openDrawer(p: Page) {
  if (!(await drawer(p).isVisible())) await toggle(p).click();
  await expect(drawer(p)).toBeVisible();
}

test("B2 gutter, versions, who wrote what, readable differences, going back (HIS-02..07, DIF-01, DIF-05)", async ({
  browser,
}) => {
  const alice = await open(browser, ALICE_URL);
  const bob = await open(browser, BOB_URL, true);
  await clear(alice);
  await clear(bob);
  await pair(alice, bob);
  await typeAtEnd(alice, "Un premier paragraphe.\n");
  await expect.poll(() => docText(bob), { timeout: 20_000 }).toContain("premier paragraphe");
  // The title goes in afterwards: the entries then say in which section they changed things.
  await editor(alice).click();
  await alice.keyboard.press("ControlOrMeta+Home");
  await alice.keyboard.type("= Plan de continuité\n");
  await expect.poll(() => docText(bob)).toContain("Plan de continuité");

  // HIS-02/03: what Bob adds is marked on Alice's side; HIS-04: what Alice types is not.
  await typeAtEnd(bob, "Ajout de Bob.\n");
  await expect.poll(() => docText(alice)).toContain("Ajout de Bob");
  await expect(alice.locator(".cm-changed").first()).toBeVisible({
    timeout: 15_000,
  });
  const before = await alice.locator(".cm-changed").count();
  await typeAtEnd(alice, "Mot de Alice.\n");
  await expect.poll(() => docText(bob)).toContain("Mot de Alice");
  await alice.waitForTimeout(1200);
  expect(await alice.locator(".cm-changed").count()).toBe(before);
  await expect(alice.getByTestId("change-strip")).toContainText("Depuis votre dernière visite");
  await expect(alice.locator(".cm-minimap-tick").first()).toBeAttached();
  await alice.locator(".cm-changed").first().hover();
  await shot(alice, "gutter", false);
  await alice.getByRole("radio", { name: "Par personne" }).click();
  await shot(alice, "gutter-person", false);

  // HIS-06: a named version shows up on the other side with its name and author.
  await openDrawer(alice);
  await openDrawer(bob);
  await alice
    .getByRole("listbox", { name: "Moments de l'historique" })
    .getByRole("option", { name: /Maintenant/ })
    .click();
  await alice.getByRole("button", { name: "Nommer cette version" }).click();
  await alice.getByLabel("Nom de la version").fill("Relecture DSI");
  await alice.getByRole("button", { name: "Enregistrer" }).click();
  const version = bob
    .getByRole("listbox", { name: "Moments de l'historique" })
    .getByRole("option", { name: /Version « Relecture DSI »/ });
  await expect(version).toBeVisible({ timeout: 15_000 });
  await expect(version).toContainText("nommée par Alice");
  await shot(alice, "drawer", false);
  await shot(bob, "drawer", true);

  // DIF-01: the entry of Bob, in plain words.
  await alice
    .getByRole("listbox", { name: "Moments de l'historique" })
    .getByRole("option", { name: /^Bob/ })
    .first()
    .click();
  await alice.getByRole("button", { name: "Voir les changements" }).click();
  const view = alice.getByTestId("diff-view");
  await expect(view).toBeVisible();
  await expect(alice.getByTestId("diff-summary")).toContainText(/Bob a ajouté 1 phrase/);
  await expect(view.locator("ins.add").first()).toContainText("Ajout de Bob");
  await shot(alice, "diff", false);
  await alice.keyboard.press("F7");
  await alice.getByRole("radio", { name: "Côte à côte" }).click();
  await expect(view.locator(".cm-mergeView")).toBeVisible();
  await shot(alice, "diff-side", false);
  await alice.keyboard.press("Escape");
  await expect(view).toBeHidden();

  // DIF-05: who wrote what, with the hover.
  await alice.getByLabel("Qui a écrit quoi").check();
  await expect(alice.locator(".cm-who").first()).toBeVisible({ timeout: 15_000 });
  await expect(alice.locator('.cm-who[title*="Bob"]').first()).toBeAttached();
  await shot(alice, "blame", false);
  await alice.getByLabel("Qui a écrit quoi").uncheck();

  // HIS-07: going back to the version: preview first, then the text of the version, on both sides.
  const full = await docText(alice);
  // The count before: the instances keep the history of the tests run before this one, so it is
  // not a constant (CI run 47260196263, after other specs, counted 22 after the typing where a lone run counts 7).
  const count = alice.getByTestId("history-count");
  const entriesBefore = (await count.textContent()) ?? "";
  await typeAtEnd(alice, "Trop tard.\n");
  // The new entry lands above the version once the history refreshes: wait for it, or the click
  // can land while the row moves and leave the earlier selection (Bob's entry) in place.
  await expect(count).not.toHaveText(entriesBefore);
  const versionRow = alice
    .getByRole("listbox", { name: "Moments de l'historique" })
    .getByRole("option", { name: /Version « Relecture DSI »/ });
  await versionRow.click();
  await expect(versionRow).toHaveAttribute("aria-selected", "true");
  await alice.getByRole("button", { name: "Revenir à cette version" }).click();
  const dialog = alice.getByTestId("apply-dialog");
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText("Relecture DSI");
  await expect(alice.getByTestId("apply-summary")).toContainText(/supprimé/);
  await shot(alice, "revert-preview", false);
  await dialog.getByRole("button", { name: "Revenir à ce moment" }).click();
  await expect.poll(() => docText(alice)).toBe(full);
  await expect.poll(() => docText(bob)).toBe(full);
  // Ctrl+Z takes it back.
  await editor(alice).click();
  await alice.keyboard.press("ControlOrMeta+z");
  await expect.poll(() => docText(alice)).toContain("Trop tard");
});

/** The accessible name of a variant's row, this exact name only (`state`: « fusionnée » and the like). */
const variantRow = (name: string, state = ""): RegExp =>
  new RegExp(`Variante « ${name} »${state}`.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));

test("B2 variants: branch, edit apart, merge (HIS-10, HIS-11, HIS-16)", async ({ browser }) => {
  const alice = await open(browser, ALICE_URL);
  const bob = await open(browser, BOB_URL, true);
  await clear(alice);
  await clear(bob);
  await pair(alice, bob);
  await typeAtEnd(alice, "= Texte commun\n");
  await expect.poll(() => docText(bob)).toContain("Texte commun");
  await openDrawer(alice);
  await openDrawer(bob);
  await alice
    .getByRole("listbox", { name: "Moments de l'historique" })
    .getByRole("option", { name: /Maintenant/ })
    .click();
  await alice.getByRole("button", { name: "Créer une variante ici" }).click();
  // Alice and Bob are shared by every run: a name of this run's own, so a retry or a repeat never
  // meets an earlier run's variant (MR2).
  const { repeatEachIndex, retry } = test.info();
  const name = `procédure courte ${repeatEachIndex}-${retry}`;
  await alice.getByLabel("Nom de la variante").fill(name);
  await alice.getByRole("button", { name: "Enregistrer" }).click();
  const row = (p: Page) =>
    p
      .getByRole("listbox", { name: "Moments de l'historique" })
      .getByRole("option", { name: variantRow(name) });
  await expect(row(alice)).toBeVisible();
  await expect(row(bob)).toBeVisible({ timeout: 15_000 });

  // Edited apart: the common text does not change.
  await row(alice).click();
  await alice.getByRole("button", { name: "Modifier la variante" }).click();
  await expect(alice.getByText("Vous modifiez la variante")).toBeVisible();
  await typeAtEnd(alice, "Dans la variante.\n");
  await shot(alice, "variant-editing", false);
  await alice.getByRole("button", { name: "Revenir au texte principal" }).click();
  await expect.poll(() => docText(alice)).not.toContain("Dans la variante");
  await typeAtEnd(bob, "Pendant ce temps.\n");

  // Merge: the union, on both sides.
  await row(alice).click();
  await alice.getByRole("button", { name: "Fusionner" }).click();
  await expect.poll(() => docText(alice)).toContain("Dans la variante");
  await expect.poll(() => docText(alice)).toContain("Pendant ce temps");
  await expect.poll(() => docText(bob)).toContain("Dans la variante");
  await expect(
    alice
      .getByRole("listbox", { name: "Moments de l'historique" })
      .getByRole("option", { name: variantRow(name, " fusionnée") }),
  ).toBeVisible();
  await shot(alice, "variant-merged", false);
});

test("B2 text zoom: keys, indicator, kept per project, no sideways overflow (ZOOM-01..03)", async ({
  browser,
}) => {
  const page = await open(browser, ALICE_URL);
  await clear(page);
  await typeAtEnd(page, `${"un mot très long ".repeat(40)}\nfin`);
  const size = () =>
    page.locator(".cm-content").evaluate((el) => Number.parseFloat(getComputedStyle(el).fontSize));
  const indicator = page.getByTestId("text-zoom");
  await expect(indicator).toHaveText("100 %");
  const base = await size();
  await page.keyboard.press("ControlOrMeta+=");
  await expect(indicator).toHaveText("110 %");
  expect(await size()).toBeGreaterThan(base);
  await page.keyboard.press("ControlOrMeta+-");
  await page.keyboard.press("ControlOrMeta+-");
  await expect(indicator).toHaveText("90 %");
  await page.keyboard.press("ControlOrMeta+0");
  await expect(indicator).toHaveText("100 %");
  // The wheel, with Ctrl.
  await page.locator(".cm-content").hover();
  await page.keyboard.down("Control");
  await page.mouse.wheel(0, -100);
  await page.keyboard.up("Control");
  await expect(indicator).toHaveText("110 %");
  // The caret stays where it was.
  const caret = await page.getByTestId("position").textContent();
  await page.keyboard.press("ControlOrMeta+=");
  expect(await page.getByTestId("position").textContent()).toBe(caret);
  // 300 % in a narrow window: lines wrap, nothing sideways.
  for (let i = 0; i < 25; i++) await page.keyboard.press("ControlOrMeta+=");
  await expect(indicator).toHaveText("300 %");
  await page.setViewportSize({ width: 480, height: 640 });
  const overflow = await page
    .locator(".cm-scroller")
    .evaluate((el) => el.scrollWidth - el.clientWidth);
  expect(overflow).toBeLessThanOrEqual(1);
  await shot(page, "zoom-300", false);
  // ZOOM-02: kept when the project is reopened.
  await page.reload();
  await expect(page.getByTestId("text-zoom")).toHaveText("300 %");
  await page.keyboard.press("ControlOrMeta+0");
});

async function variantHeads(page: Page, name: string): Promise<string[]> {
  return page.evaluate((name) => {
    const observe = (window as Window & { __inkwellVariantHeads?: (name: string) => string[] })
      .__inkwellVariantHeads;
    if (!observe)
      throw new Error("variant heads observer missing; rebuild with VITE_E2E_OBSERVE=1");
    return observe(name);
  }, name);
}
const row = (p: Page, name: string) =>
  p
    .getByRole("listbox", { name: "Moments de l'historique" })
    .getByRole("option", { name: new RegExp(`Variante « ${name} »`) });

async function makeVariant(p: Page, name: string, text: string) {
  await openDrawer(p);
  await p
    .getByRole("listbox", { name: "Moments de l'historique" })
    .getByRole("option", { name: /Maintenant/ })
    .click();
  await p.getByRole("button", { name: "Créer une variante ici" }).click();
  await p.getByLabel("Nom de la variante").fill(name);
  await p.getByRole("button", { name: "Enregistrer" }).click();
  await expect(row(p, name)).toBeVisible();
  await row(p, name).click();
  await p.getByRole("button", { name: "Modifier la variante" }).click();
  await expect(p.getByText("Vous modifiez la variante")).toBeVisible();
  await typeAtEnd(p, text);
  await p.getByRole("button", { name: "Revenir au texte principal" }).click();
}

async function openVariant(p: Page, name: string) {
  await openDrawer(p);
  await expect(row(p, name)).toBeVisible({ timeout: 20_000 });
  await row(p, name).click();
  await p.getByRole("button", { name: "Modifier la variante" }).click();
}

test("ZZ-1 a variant created after pairing reaches the other person when opened (creator online)", async ({
  browser,
}) => {
  const alice = await open(browser, ALICE_URL);
  const bob = await open(browser, BOB_URL, true);
  await clear(alice);
  await clear(bob);
  await pair(alice, bob);
  await typeAtEnd(alice, "= Commun\n");
  await expect.poll(() => docText(bob)).toContain("Commun");
  // The instances keep their history between attempts.
  const name = `v-en-ligne-${randomUUID()}`;
  await makeVariant(alice, name, "Texte de la variante.\n");
  await openVariant(bob, name);
  await expect.poll(() => docText(bob), { timeout: 20_000 }).toContain("Texte de la variante");
});

test("ZZ-2 a variant created by a person who then leaves is still available to the others", async ({
  browser,
}) => {
  const alice = await open(browser, ALICE_URL);
  const bob = await open(browser, BOB_URL, true);
  await clear(alice);
  await clear(bob);
  await pair(alice, bob);
  await typeAtEnd(alice, "= Commun\n");
  await expect.poll(() => docText(bob)).toContain("Commun");
  const carolApp = await startInstance(
    CAROL_PORT,
    mkdtempSync(join(tmpdir(), "inkwell-e2e-carol-")),
  );
  let stopped = false;
  try {
    const carol = await open(browser, `http://127.0.0.1:${CAROL_PORT}/`);
    const text = await freshInvitation(alice);
    await carol.getByRole("button", { name: "Partager" }).click();
    await rename(carol, "Carole");
    await carol.getByPlaceholder("Collez l'invitation ici").fill(text);
    await acceptJoin(carol);
    await expect(carol.getByRole("status").first()).toHaveText(/Synchronisé/, { timeout: 60_000 });
    await expect.poll(() => docText(carol), { timeout: 20_000 }).toContain("Commun");
    await carol.keyboard.press("Escape");
    await makeVariant(carol, "v-partie", "Variante de Carole.\n");
    await openDrawer(bob);
    await expect(row(bob, "v-partie")).toBeVisible({ timeout: 20_000 });
    const heads = await variantHeads(carol, "v-partie");
    expect(heads.length).toBeGreaterThan(0);
    await expect.poll(() => variantHeads(bob, "v-partie"), { timeout: 20_000 }).toEqual(heads);
    await stopInstance(carolApp);
    stopped = true;
    await openVariant(bob, "v-partie");
    await expect.poll(() => docText(bob), { timeout: 20_000 }).toContain("Variante de Carole");
  } finally {
    if (!stopped) await stopInstance(carolApp);
  }
});

test("E2E3j-E1 another person's claim arriving while Bob types leaves Bob's typing one entry of the history", async ({
  browser,
}) => {
  const alice = await open(browser, ALICE_URL);
  const bob = await open(browser, BOB_URL, true);
  // No clearing here: a page's claim is written once, after its first change, so a change made
  // before Bob is connected would write Alice's claim too early for it to meet his typing. What the
  // earlier runs left in the history is noted first and set apart.
  await pair(alice, bob);
  type Claim = { actor: string; mine: boolean; at: number };
  const claims = (p: Page) =>
    p.evaluate(() => (globalThis as { __inkwellClaims?: () => Claim[] }).__inkwellClaims?.() ?? []);
  await openDrawer(alice);
  const bobs = alice
    .getByRole("listbox", { name: "Moments de l'historique" })
    .getByRole("option", { name: /^Bob/ });
  // Alice writes her text as one edit, and her claim follows CLAIM_PAUSE_MS later (CL1 C-3): from then on
  // she has a claim, and a change of her name writes it again at once (CL1: the name changed, the document
  // says it). That second claim is the one that lands in Bob's typing, at a moment the test chooses (the
  // first one lands when the pairing and the cold page decide, which is what made this run vacuous).
  await pasteAtEnd(alice, "= Commun\nUn texte de Alice.\n");
  await expect
    .poll(async () => (await claims(alice)).some((c) => c.mine), { timeout: 30_000 })
    .toBe(true);
  await expect.poll(() => docText(bob), { timeout: 20_000 }).toContain("Un texte de Alice");
  // The list draws only the rows in view (HistoryPanel), newest first: a new row pushes the older ones down
  // and out of view, so counting Bob's drawn rows is not counting his entries (MF1, CI run 47305477924: his
  // earlier row left the view as his typing came in, and the count stayed at 1). The sessions drawn before
  // he types are noted by key (a session keeps its key as it grows; Alice's text makes one at least); his
  // new entries are his rows drawn above all of them, where only a newer session can be.
  const keysOf = (rows: Locator) =>
    rows.evaluateAll((os) => os.map((o) => o.getAttribute("data-key") ?? ""));
  const moments = alice
    .getByRole("listbox", { name: "Moments de l'historique" })
    .getByRole("option");
  const sessions = async () => (await keysOf(moments)).filter((k) => k.startsWith("s:"));
  await expect.poll(async () => (await sessions()).length, { timeout: 20_000 }).toBeGreaterThan(0);
  const before = new Set(await sessions());
  const newBobs = async () => {
    const keys = await keysOf(moments);
    const firstOld = keys.findIndex((k) => before.has(k));
    const above = new Set(keys.slice(0, firstOld < 0 ? keys.length : firstOld));
    return (await keysOf(bobs)).filter((k) => above.has(k)).length;
  };
  // Both pages are ready before the stretch starts: Alice's name field is in front of her, Bob's cursor
  // is at the start of the document, where nothing Alice wrote at the end can land and split his text.
  await alice.getByRole("button", { name: "Partager" }).click();
  await alice.getByLabel(/Votre nom/).waitFor();
  await editor(bob).click();
  await bob.keyboard.press("ControlOrMeta+Home");
  // Bob's own page clock: the claims he sees are stamped by it.
  const now = () => bob.evaluate(() => Date.now());
  // Bob types one character every 200 ms for 8 s; Alice changes her name after the fourth.
  const typed = "abcdefghijklmnopqrstuvwxyz0123456789ABCD";
  await bob.keyboard.type(typed[0] as string);
  const startedAt = await now();
  let renamed: Promise<void> | undefined;
  for (const [i, ch] of [...typed].slice(1).entries()) {
    if (i === 3) renamed = rename(alice, "Alicia");
    await bob.waitForTimeout(200);
    await bob.keyboard.type(ch);
  }
  const endedAt = await now();
  await renamed;
  await rename(alice, "Alice");
  await alice.getByRole("button", { name: "Fermer" }).click();
  // Alice's claim must come with at least two of Bob's keystrokes after it (400 ms), else the run is vacuous.
  const during = (c: Claim) => !c.mine && c.at >= startedAt && c.at <= endedAt - 400;
  // The run proves something only if Alice's claim reached Bob while he was typing.
  const all = await claims(bob);
  if (!all.some(during)) await bob.waitForTimeout(3000);
  const later = await claims(bob);
  const seen = all.filter(during);
  expect(
    seen.length,
    `Alice's claim arrived while Bob was typing, two keystrokes before he stopped (else this run is vacuous); typing ${startedAt}-${endedAt}, bob sees ${JSON.stringify(all)}, 3 s later ${JSON.stringify(later)}, alice ${JSON.stringify(await claims(alice))}`,
  ).toBeGreaterThan(0);
  await expect.poll(() => docText(alice), { timeout: 20_000 }).toContain(typed);
  await expect.poll(newBobs, { timeout: 20_000 }).toBe(1);
  await bobs.first().click();
  await alice.getByRole("button", { name: "Voir les changements" }).click();
  await expect(alice.getByTestId("diff-view").locator("ins.add").first()).toContainText(typed);
});
