import { writeFileSync } from "node:fs";
import type { Page } from "@playwright/test";
import { digestsOf, holdsBytes, readBytes, seededBytes } from "./disk";
import { expect, test } from "./fixtures";
import { fm1bRig, LOGO, noQuestion, PNG, published, sha256 } from "./fm1bRig";
import { judgeBudget } from "./helpers";

// FM1b-5 (docs/plans/2026-12-15-fm1b5-blob-versions.md §4, §5; spec §4.10.2 BN-12, BN-13, BN-14): a binary file's
// earlier versions on screen, going back to one, and the person whose version was replaced is told. Two real
// instances joined by invitation, on the shared rig of fm1bRig.ts. Nothing waits a fixed time: each wait polls a disk
// or the screen.

const rig = fm1bRig("fm1b5");
const { aliceFile, bobFile } = rig;

const versionsOf = (p: Page) => p.getByRole("listbox", { name: "Versions de logo.png" });
const drawer = (p: Page) => p.getByTestId("history-drawer");

/** Opens « Relire » (the header's review toggle) if it is closed. */
async function openDrawer(p: Page) {
  if (!(await drawer(p).isVisible())) await p.locator('header [data-cmd="app.review"]').click();
  await expect(drawer(p)).toBeVisible();
}

/** What a page-side timer waits for: at least `count` elements matching `selector` whose text holds `text`. */
interface Probe {
  selector: string;
  count: number;
  text?: string;
}

/**
 * Arms a timer in the page's clock (W111): from the next click anywhere in the page to the frame after the one in
 * which the DOM first holds what `probe` describes (that frame is painted). Read it with {@link readTimer}.
 */
const armTimer = (p: Page, key: string, probe: Probe) =>
  p.evaluate(
    ({ key, probe }) => {
      const timers = globalThis as unknown as Record<string, Promise<number>>;
      timers[key] = new Promise<number>((resolve) => {
        document.addEventListener(
          "click",
          () => {
            const t0 = performance.now();
            const frame = () => {
              const hits = [...document.querySelectorAll(probe.selector)].filter(
                (e) => !probe.text || (e.textContent ?? "").includes(probe.text),
              );
              if (hits.length >= probe.count)
                requestAnimationFrame(() => resolve(performance.now() - t0));
              else requestAnimationFrame(frame);
            };
            frame();
          },
          { capture: true, once: true },
        );
      });
    },
    { key, probe },
  );
const readTimer = async (p: Page, key: string) =>
  Math.round(
    await p.evaluate((k) => (globalThis as unknown as Record<string, Promise<number>>)[k], key),
  );

test("FM1b5-E2E-1 Alice replaces logo.png twice outside Inkwell; « Versions précédentes » lists three versions; « Revenir à cette version » on the oldest puts its bytes on both disks, « Annuler » the second replacement again; the speed budgets are measured", async () => {
  const { alice, bob } = rig;
  await expect.poll(() => holdsBytes(bobFile("logo.png"), LOGO), { timeout: 60_000 }).toBe(true);
  const first = seededBytes(PNG, 5000, 101);
  const second = seededBytes(PNG, 7000, 102);
  writeFileSync(aliceFile("logo.png"), first);
  await expect(published(alice)).toBeVisible({ timeout: 60_000 });
  await expect.poll(() => holdsBytes(bobFile("logo.png"), first), { timeout: 60_000 }).toBe(true);
  writeFileSync(aliceFile("logo.png"), second);
  await expect.poll(() => holdsBytes(bobFile("logo.png"), second), { timeout: 60_000 }).toBe(true);
  // The second toast ends: the « Annuler » clicked below is the one of going back.
  await expect(published(alice)).toHaveCount(0, { timeout: 30_000 });

  await alice.getByRole("button", { name: "Actions de logo.png" }).click();
  await armTimer(alice, "fm1b5List", {
    selector: '[role="listbox"][aria-label="Versions de logo.png"] [role="option"]',
    count: 3,
  });
  await alice.getByRole("menuitem", { name: "Versions précédentes" }).click();
  const rows = versionsOf(alice).getByRole("option");
  await expect(rows).toHaveCount(3, { timeout: 30_000 });
  const listMs = await readTimer(alice, "fm1b5List");
  // Newest first: the oldest is the creation, LOGO (3000 bytes, « 3 ko »).
  const oldest = rows.last();
  await expect(oldest).toContainText("· 3 ko");
  await oldest.click();

  await armTimer(alice, "fm1b5Toast", {
    selector: '[role="status"]',
    count: 1,
    text: "version précédente reprise",
  });
  const clicked = performance.now();
  await alice.getByRole("button", { name: "Revenir à cette version" }).click();
  await expect
    .poll(() => holdsBytes(bobFile("logo.png"), LOGO), { timeout: 60_000, intervals: [20] })
    .toBe(true);
  const diskMs = Math.round(performance.now() - clicked);
  await expect(alice.getByText("logo.png : version précédente reprise")).toBeVisible();
  const toastMs = await readTimer(alice, "fm1b5Toast");
  await expect.poll(() => holdsBytes(aliceFile("logo.png"), LOGO), { timeout: 60_000 }).toBe(true);
  const want = digestsOf(LOGO);
  for (const file of [aliceFile("logo.png"), bobFile("logo.png")]) {
    const got = digestsOf(readBytes(file) ?? Buffer.alloc(0));
    expect(got.sha256, `${file} SHA-256`).toBe(want.sha256);
    expect(got.blake3, `${file} BLAKE3`).toBe(want.blake3);
  }
  // The version replaced stays in the list: four rows now.
  await expect(rows).toHaveCount(4);

  await alice.getByRole("button", { name: "Annuler" }).click();
  await expect
    .poll(() => holdsBytes(aliceFile("logo.png"), second), { timeout: 60_000 })
    .toBe(true);
  await expect.poll(() => holdsBytes(bobFile("logo.png"), second), { timeout: 60_000 }).toBe(true);
  for (const p of [alice, bob]) await noQuestion(p);

  const speed = { listMs, toastMs, diskMs };
  await test.info().attach("FM1b5-speed", {
    body: JSON.stringify(speed),
    contentType: "application/json",
  });
  judgeBudget(JSON.stringify(speed), () => {
    expect(speed.listMs, "list painted after « Versions précédentes »").toBeLessThanOrEqual(200);
    expect(speed.toastMs, "toast painted after going back").toBeLessThanOrEqual(300);
    expect(speed.diskMs, "Bob's disk after going back").toBeLessThanOrEqual(1_000);
  });
});

test("FM1b5-E2E-2 concurrent replacements: the device whose version lost keeps its own; the other is told, follows « Versions précédentes » and goes back to its bytes; both disks end at them, and the first one's « Activité » says who replaced logo.png", async ({
  browser,
}) => {
  // Bob's and Alice's own bytes, of different sizes so that their rows tell them apart (« 9 Ko », « 11 Ko »).
  const bobOwn = seededBytes(PNG, 9000, 201);
  const aliceOwn = seededBytes(PNG, 11000, 202);
  await rig.replaceApart(browser, bobOwn, aliceOwn);
  const { alice, bob } = rig;
  // Last-writer-wins: either device may lose. The loser is asked (ED-14) and read in the same poll that sees exactly
  // one asked; it chooses its own version, whichever it is.
  const asked = (p: Page) =>
    p.getByRole("button", { name: "Garder le mien (le partager avec tout le monde)" });
  let lost = "";
  await expect
    .poll(
      async () => {
        const [a, b] = [await asked(alice).count(), await asked(bob).count()];
        lost = a + b === 1 ? (a === 1 ? "alice" : "bob") : "";
        return lost;
      },
      { timeout: 120_000 },
    )
    .toMatch(/^(alice|bob)$/);
  const [loser, other] = lost === "alice" ? [alice, bob] : [bob, alice];
  const [loserName, otherName] = lost === "alice" ? ["Alice", "Bob"] : ["Bob", "Alice"];
  const [loserOwn, otherOwn, otherSize] =
    lost === "alice" ? [aliceOwn, bobOwn, "· 9 ko"] : [bobOwn, aliceOwn, "· 11 ko"];
  await noQuestion(other);
  await loser
    .getByRole("button", { name: "Garder le mien (le partager avec tout le monde)" })
    .click();
  await expect
    .poll(() => holdsBytes(aliceFile("logo.png"), loserOwn), { timeout: 60_000 })
    .toBe(true);
  await expect
    .poll(() => holdsBytes(bobFile("logo.png"), loserOwn), { timeout: 60_000 })
    .toBe(true);

  // The other's published version was replaced by another person: it is told, with the way back (BN-14).
  await expect(other.getByText(`${loserName} a remplacé votre version de logo.png`)).toBeVisible({
    timeout: 60_000,
  });
  await other.getByRole("button", { name: "Versions précédentes" }).click();
  await versionsOf(other)
    .getByRole("option")
    .filter({ hasText: "Vous ·" })
    .filter({ hasText: otherSize })
    .first()
    .click();
  // The loser's « Activité » is opened first: going back adds one line to it (the meeting may have added its own).
  await openDrawer(loser);
  const activityTab = drawer(loser).getByRole("tab", { name: "Activité" });
  await activityTab.click();
  await expect(activityTab).toHaveAttribute("aria-selected", "true");
  const told = drawer(loser).getByText(`${otherName} a remplacé logo.png`);
  const linesBefore = await told.count();
  await other.getByRole("button", { name: "Revenir à cette version" }).click();
  await expect
    .poll(() => holdsBytes(aliceFile("logo.png"), otherOwn), { timeout: 60_000 })
    .toBe(true);
  await expect
    .poll(() => holdsBytes(bobFile("logo.png"), otherOwn), { timeout: 60_000 })
    .toBe(true);
  expect(sha256(readBytes(bobFile("logo.png")))).toBe(sha256(otherOwn));
  expect(sha256(readBytes(aliceFile("logo.png")))).toBe(sha256(otherOwn));

  // The loser's « Activité » holds the line of the replacement made over its version.
  await expect.poll(() => told.count(), { timeout: 30_000 }).toBe(linesBefore + 1);
  for (const p of [alice, bob]) await noQuestion(p);
});

test("FM1b5-E2E-3 Bob, a reader: « Versions précédentes » shows the versions, « Revenir à cette version » is disabled with the reason; both disks unchanged", async () => {
  const { alice, bob } = rig;
  const current = Buffer.from(readBytes(aliceFile("logo.png")) ?? []);
  expect(holdsBytes(bobFile("logo.png"), current)).toBe(true);
  await alice.getByRole("button", { name: "Voir les personnes" }).click();
  const panel = alice.getByRole("dialog", { name: "Personnes" });
  await panel.getByLabel("Rôle de Bob").selectOption("reader");
  await panel.getByRole("button", { name: "Fermer" }).click();

  await bob.getByRole("button", { name: "Actions de logo.png" }).click();
  await bob.getByRole("menuitem", { name: "Versions précédentes" }).click();
  const rows = versionsOf(bob).getByRole("option");
  await expect.poll(() => rows.count(), { timeout: 30_000 }).toBeGreaterThanOrEqual(3);
  // A version Bob's store holds, not the current one: the only kind that offers the action.
  await rows
    .filter({ hasNotText: /Actuelle|Pas sur cet appareil/ })
    .first()
    .click();
  const revert = bob.getByRole("button", { name: "Revenir à cette version" });
  await expect(bob.getByRole("button", { name: "Revenir à cette version" })).toBeDisabled({
    timeout: 60_000,
  });
  await expect(revert).toHaveAttribute("title", /Vous pouvez lire et comparer, pas modifier/);
  expect(holdsBytes(aliceFile("logo.png"), current)).toBe(true);
  expect(holdsBytes(bobFile("logo.png"), current)).toBe(true);
});
