import { mkdtempSync, rmSync } from "node:fs";
import { hostname, tmpdir } from "node:os";
import { join } from "node:path";
import { test as base, expect } from "./fixtures";
import { clear, open, rename } from "./helpers";
import { startInstance, stopInstance } from "./instance";
import { CAROL_PORT, SPARE_PORT } from "./ports";

// Each test runs its own two instances (fresh profiles): a host remembers for T_ask the key it declined (rule IV-4),
// and a joiner admitted by ASK-1 is a linked member, whom Nearby no longer offers; instances shared between the
// tests would carry both into the next one.
const ALICE_URL = `http://127.0.0.1:${SPARE_PORT}/`;
const BOB_URL = `http://127.0.0.1:${CAROL_PORT}/`;

const test = base.extend<{ instances: undefined }>({
  instances: [
    // biome-ignore lint/correctness/noEmptyPattern: Playwright reads a fixture's dependencies from this pattern
    async ({}, use) => {
      const dirs = [0, 1].map(() => mkdtempSync(join(tmpdir(), "inkwell-e2e-ask-")));
      const alice = await startInstance(SPARE_PORT, dirs[0], { env: { INKWELL_LAN: "1" } });
      const bob = await startInstance(CAROL_PORT, dirs[1], { env: { INKWELL_LAN: "1" } });
      try {
        await use();
      } finally {
        await Promise.all([stopInstance(alice), stopInstance(bob)]);
        for (const d of dirs) rmSync(d, { recursive: true, force: true });
      }
    },
    { auto: true },
  ],
});

/** The four words this device shows other devices, read through the app's e2e hook (the host's, to compare with another's). */
async function ownWordsOf(page: Awaited<ReturnType<typeof open>>): Promise<string[]> {
  return page.evaluate(async () => {
    const words = (
      globalThis as typeof globalThis & { __inkwellOwnWords?: () => Promise<string[]> }
    ).__inkwellOwnWords;
    if (!words) throw new Error("OwnWords e2e hook is absent");
    return words();
  });
}

/** Makes the host visible nearby and returns the four words its screen shows under « Visible à proximité » (AV-4). */
async function visibleHost(
  page: Awaited<ReturnType<typeof open>>,
  name = "Alice",
): Promise<string[]> {
  await clear(page);
  await page.getByRole("button", { name: "Partager" }).click();
  await rename(page, name);
  await page.getByTestId("nearby-visible").check();
  await expect(page.getByTestId("nearby-visible")).toBeChecked();
  const words = page.getByTestId("visible-words").locator("li");
  await expect(words).toHaveCount(4);
  return words.allTextContents();
}

/**
 * Bob chooses the host in the nearby list, types the four words read from the host's screen, and sends the request;
 * `entry` replaces what is typed (the words of the host, by default).
 */
async function askFromBob(
  browser: Parameters<typeof open>[0],
  hostWords: readonly string[],
  { name = "Bob", entry = hostWords.join(" ") }: { name?: string; entry?: string } = {},
) {
  const bob = await open(browser, BOB_URL, true);
  await clear(bob);
  await bob.getByRole("button", { name: "Partager" }).click();
  await rename(bob, name);
  const ask = bob.getByRole("button", { name: "Demander à rejoindre" });
  for (let attempt = 0; attempt < 6; attempt++) {
    await bob.getByTestId("ask-search").click();
    try {
      await expect(ask).toBeVisible({ timeout: 3_000 });
      break;
    } catch {
      if (attempt === 5) throw new Error("No nearby host appeared after six searches");
    }
  }
  await ask.click();
  await bob.getByTestId("ask-entry").fill(entry);
  await bob.getByTestId("ask-send").click();
  return bob;
}

async function noBobMember(page: Awaited<ReturnType<typeof open>>) {
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Voir les personnes" }).click();
  const people = page.getByRole("dialog", { name: "Personnes" });
  await expect(people).toBeVisible();
  await expect(people.getByRole("listitem").filter({ hasText: "Bob" })).toHaveCount(0);
}

/**
 * The machine name as the app shows it: Go cleans os.Hostname by the rule of spec §8.9.1 (internal/identity MachineName,
 * protocol/invite CleanName): keep letters, decimal digits and " -_.[]", trim the spaces, keep the first 40 code points
 * and trim the end again; "machine" when nothing is left.
 */
function machineName(): string {
  let s = [...hostname()]
    .filter((c) => /^[\p{L}\p{Nd} \-_.[\]]$/u.test(c))
    .join("")
    .replace(/^ +| +$/g, "");
  const runes = [...s];
  if (runes.length > 40) s = runes.slice(0, 40).join("").replace(/ +$/, "");
  return s || "machine";
}

test("ASK-1 two devices show the joiner's four English words on both screens before admission", async ({
  browser,
}) => {
  test.setTimeout(120_000);
  const alice = await open(browser, ALICE_URL);
  const hostWords = await visibleHost(alice);
  const bob = await askFromBob(browser, hostWords);

  const ownWords = bob.getByTestId("own-words").locator("li");
  await expect(ownWords).toHaveCount(4);
  const requestWords = alice.locator('[data-testid^="request-words-"]').first().locator("li");
  await expect(requestWords).toHaveCount(4, { timeout: 20_000 });
  const bobWords = await ownWords.allTextContents();
  const shownWords = await requestWords.allTextContents();
  expect(bobWords).toEqual(shownWords);
  const aliceWords = await ownWordsOf(alice);
  expect(aliceWords).toHaveLength(4);
  expect(aliceWords).not.toEqual(bobWords);
  await test
    .info()
    .attach("ASK-1-Bob-own-words", { body: await bob.screenshot(), contentType: "image/png" });
  await test.info().attach("ASK-1-Alice-request-words", {
    body: await alice.screenshot(),
    contentType: "image/png",
  });

  await alice.getByRole("button", { name: "Accepter (écriture)" }).click();
  const confirm = bob.getByTestId("join-confirm");
  await expect(confirm).toBeVisible({ timeout: 60_000 });
  await confirm.getByRole("button", { name: "Redémarrer et ouvrir" }).click();
  await expect(bob.getByRole("status").first()).toHaveText(/Synchronisé/, { timeout: 60_000 });
});

test("ASK-2 refusal reports the decline and admits nobody", async ({ browser }) => {
  test.setTimeout(120_000);
  const alice = await open(browser, ALICE_URL);
  const hostWords = await visibleHost(alice);
  const bob = await askFromBob(browser, hostWords);
  await expect(alice.locator('[data-testid^="request-words-"]').first().locator("li")).toHaveCount(
    4,
    { timeout: 20_000 },
  );
  await alice.getByRole("button", { name: "Refuser" }).click();
  const alert = bob.getByTestId("ask-join").getByRole("alert");
  await expect(alert).toContainText("Alice n'a pas accepté votre demande", { timeout: 20_000 });
  await expect(alert).not.toContainText("n'a pas répondu");
  // The rows stay, and Alice's waits until her device has forgotten the refusal (T_ask), with the time told.
  const again = bob.getByTestId("ask-join").getByRole("button", { name: "Demander à rejoindre" });
  await expect(again).toBeDisabled();
  await expect(bob.getByTestId("ask-join")).toContainText("Nouvelle demande possible à");
  await noBobMember(alice);
});

test("ASK-4 the nearby row names the sharer", async ({ browser }) => {
  test.setTimeout(120_000);
  const alice = await open(browser, ALICE_URL);
  await visibleHost(alice, "Alice");
  const bob = await open(browser, BOB_URL, true);
  await clear(bob);
  await bob.getByRole("button", { name: "Partager" }).click();
  const rows = bob.getByTestId("ask-join").locator(".people li span");
  const search = async (expected: RegExp) => {
    for (let attempt = 0; attempt < 6; attempt++) {
      await bob.getByTestId("ask-search").click();
      try {
        await expect(rows.first()).toHaveText(expected, { timeout: 3_000 });
        return;
      } catch {
        if (attempt === 5) throw new Error(`No nearby row matched ${expected} after six searches`);
      }
    }
  };
  await search(/ — Alice$/);
  await test
    .info()
    .attach("ASK-4-Bob-named-row", { body: await bob.screenshot(), contentType: "image/png" });

  // With no name chosen, the window opens nameless and the row reads the machine.
  await alice.getByTestId("nearby-visible").uncheck();
  await expect(alice.getByTestId("nearby-visible")).not.toBeChecked();
  await rename(alice, "");
  await alice.getByTestId("nearby-visible").check();
  await expect(alice.getByTestId("nearby-visible")).toBeChecked();
  await search(new RegExp(` — ${machineName().replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}$`));
  await expect(rows.first()).not.toContainText("Alice");
});

test("ASK-5 a closed window reads as no answer, not a refusal", async ({ browser }) => {
  test.setTimeout(120_000);
  const alice = await open(browser, ALICE_URL);
  const hostWords = await visibleHost(alice, "Alice");
  const bob = await askFromBob(browser, hostWords);
  await expect(alice.locator('[data-testid^="request-words-"]').first().locator("li")).toHaveCount(
    4,
    { timeout: 20_000 },
  );
  await alice.getByTestId("nearby-visible").uncheck();
  const alert = bob.getByTestId("ask-join").getByRole("alert");
  await expect(alert).toHaveText(
    "Alice n'a pas répondu. Demandez-lui de garder Inkwell ouvert et visible, puis demandez de nouveau.",
    { timeout: 20_000 },
  );
  await expect(alert).not.toContainText("n'a pas accepté");
  await test
    .info()
    .attach("ASK-5-Bob-no-answer", { body: await bob.screenshot(), contentType: "image/png" });
  await noBobMember(alice);
});

test("ASK-6 the joiner types the host's words, the host sees the request with the joiner's words, and the joiner is in", async ({
  browser,
}) => {
  test.setTimeout(120_000);
  const alice = await open(browser, ALICE_URL);
  const hostWords = await visibleHost(alice);
  const bob = await askFromBob(browser, hostWords);

  // Both ways: Bob typed what Alice's screen shows, and Alice's request row shows what Bob's screen shows.
  const ownWords = bob.getByTestId("own-words").locator("li");
  await expect(ownWords).toHaveCount(4);
  const requestWords = alice.locator('[data-testid^="request-words-"]').first().locator("li");
  await expect(requestWords).toHaveCount(4, { timeout: 20_000 });
  const bobWords = await ownWords.allTextContents();
  expect(await requestWords.allTextContents()).toEqual(bobWords);
  expect(bobWords).not.toEqual(hostWords);
  await test
    .info()
    .attach("ASK-6-Alice-words", { body: await alice.screenshot(), contentType: "image/png" });
  await test
    .info()
    .attach("ASK-6-Bob-own-words", { body: await bob.screenshot(), contentType: "image/png" });

  await alice.getByRole("button", { name: "Accepter (écriture)" }).click();
  const confirm = bob.getByTestId("join-confirm");
  await expect(confirm).toBeVisible({ timeout: 60_000 });
  await confirm.getByRole("button", { name: "Redémarrer et ouvrir" }).click();
  await expect(bob.getByRole("status").first()).toHaveText(/Synchronisé/, { timeout: 60_000 });
});

test("ASK-7 a wrong entry shows words differ next to the field and the host never shows a request", async ({
  browser,
}) => {
  test.setTimeout(120_000);
  const alice = await open(browser, ALICE_URL);
  const hostWords = await visibleHost(alice);
  // Four real words, but not the host's: the words of Bob's own screen, which a careless person might read out.
  const bobOwn = await open(browser, BOB_URL, true);
  const own = await ownWordsOf(bobOwn);
  expect(own).not.toEqual(hostWords);
  const bob = await askFromBob(browser, hostWords, { entry: own.join(" ") });

  const differ = bob.getByTestId("ask-feedback").getByTestId("ask-differ");
  await expect(differ).toContainText(
    "Ces mots ne correspondent pas à l'appareil qui apparaît sous le nom Alice",
    { timeout: 20_000 },
  );
  await expect(bob.getByTestId("ask-entry")).toHaveValue(own.join(" "));
  // The same entry would get the same answer: Send waits for a change of the entry.
  await expect(bob.getByTestId("ask-send")).toBeDisabled();
  await expect(bob.getByTestId("own-words")).toHaveCount(0);
  await test
    .info()
    .attach("ASK-7-Bob-words-differ", { body: await bob.screenshot(), contentType: "image/png" });
  // Nothing reached Alice: no request row, no request card.
  await expect(alice.getByTestId("join-requests")).not.toBeVisible();
  await expect(alice.locator("[data-request-id]")).toHaveCount(0);
  await noBobMember(alice);
});

test("ASK-8 a name changed while visible is the one the next search shows, the window unchanged", async ({
  browser,
}) => {
  test.setTimeout(120_000);
  const alice = await open(browser, ALICE_URL);
  await visibleHost(alice, "Alice");
  const until = alice.getByText(/Visible jusqu'à/);
  const windowEnd = await until.textContent();
  const bob = await open(browser, BOB_URL, true);
  await clear(bob);
  await bob.getByRole("button", { name: "Partager" }).click();
  const rows = bob.getByTestId("ask-join").locator(".people li span");
  const search = async (expected: RegExp) => {
    for (let attempt = 0; attempt < 6; attempt++) {
      await bob.getByTestId("ask-search").click();
      try {
        await expect(rows.first()).toHaveText(expected, { timeout: 3_000 });
        return;
      } catch {
        if (attempt === 5) throw new Error(`No nearby row matched ${expected} after six searches`);
      }
    }
  };
  await search(/ — Alice$/);

  // Alice renames without touching « Visible à proximité »: the next Hello carries the new name.
  await rename(alice, "Alice Martin");
  await expect(alice.getByTestId("nearby-visible")).toBeChecked();
  await search(/ — Alice Martin$/);
  await expect(until).toHaveText(windowEnd ?? "");
  await test
    .info()
    .attach("ASK-8-Bob-renamed-row", { body: await bob.screenshot(), contentType: "image/png" });
});

test("ASK-3 cancellation removes the waiting row and admits nobody", async ({ browser }) => {
  test.setTimeout(120_000);
  const alice = await open(browser, ALICE_URL);
  const hostWords = await visibleHost(alice);
  const bob = await askFromBob(browser, hostWords);
  const row = alice.locator("[data-request-id]");
  await expect(row).toHaveCount(1, { timeout: 20_000 });
  await bob.getByRole("button", { name: "Annuler" }).click();
  await expect(bob.getByTestId("ask-join").getByRole("status")).toContainText("Demande annulée");
  await expect(row).toHaveCount(0, { timeout: 20_000 });
  await noBobMember(alice);
});

test("ASK-UX1 the joiner's four own words are stacked, one per line, without overlap", async ({
  browser,
}) => {
  test.setTimeout(120_000);
  const alice = await open(browser, ALICE_URL);
  const hostWords = await visibleHost(alice);
  const bob = await askFromBob(browser, hostWords);
  const words = bob.getByTestId("own-words").locator("li");
  await expect(words).toHaveCount(4);
  const boxes = [];
  for (let i = 0; i < 4; i++) {
    const box = await words.nth(i).boundingBox();
    if (!box) throw new Error(`word ${i} has no box`);
    boxes.push(box);
  }
  for (let i = 1; i < boxes.length; i++) {
    expect(boxes[i].y, `word ${i + 1} starts below word ${i}`).toBeGreaterThanOrEqual(
      boxes[i - 1].y + boxes[i - 1].height - 1,
    );
  }
});

test("ASK-UX2 the host's answer is told inside the dialog, in view", async ({ browser }) => {
  test.setTimeout(120_000);
  const alice = await open(browser, ALICE_URL);
  const hostWords = await visibleHost(alice);
  await askFromBob(browser, hostWords);
  await expect(alice.locator('[data-testid^="request-words-"]').first().locator("li")).toHaveCount(
    4,
    { timeout: 20_000 },
  );
  await alice.getByRole("button", { name: "Refuser" }).click();
  const status = alice.getByRole("dialog").locator('[aria-live="polite"]');
  await expect(status).toHaveText("Demande de Bob refusée.");
  await expect(status).toBeInViewport();
  await expect(alice.locator("[data-request-id]")).toHaveCount(0);
});

test("ASK-UX3 the answer and cancel buttons are in view in a 1100 x 700 window", async ({
  browser,
}) => {
  test.setTimeout(120_000);
  const alice = await open(browser, ALICE_URL);
  const hostWords = await visibleHost(alice);
  const bob = await askFromBob(browser, hostWords);
  await expect(alice.locator('[data-testid^="request-words-"]').first().locator("li")).toHaveCount(
    4,
    { timeout: 20_000 },
  );
  for (const page of [alice, bob]) await page.setViewportSize({ width: 1100, height: 700 });
  // Keyboard order is screen order: the request to answer comes before the name field in the markup.
  const first = await alice.evaluate(() => {
    const accept = [...document.querySelectorAll("button")].find((b) =>
      b.textContent?.includes("Accepter (écriture)"),
    );
    const name = document.querySelector("dialog input[maxlength='40']");
    return (
      !!accept &&
      !!name &&
      !!(name.compareDocumentPosition(accept) & Node.DOCUMENT_POSITION_PRECEDING)
    );
  });
  expect(first).toBe(true);
  const accept = await alice.getByRole("button", { name: "Accepter (écriture)" }).boundingBox();
  const cancel = await bob.getByRole("button", { name: "Annuler" }).boundingBox();
  expect(accept?.y !== undefined && accept.y + accept.height).toBeLessThanOrEqual(700);
  expect(cancel?.y !== undefined && cancel.y + cancel.height).toBeLessThanOrEqual(700);
});
