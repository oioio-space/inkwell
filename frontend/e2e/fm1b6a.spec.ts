import { writeFileSync } from "node:fs";
import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { seededBytes } from "./disk";
import { expect, test } from "./fixtures";
import { fm1bRig, PNG, published } from "./fm1bRig";

// FM1b-6a (docs/plans/2026-12-16-fm1b6a-accent-text-and-toast-life.md §3; UX-FM1b5-1 and UX-FM1b5-3): the « Actuelle »
// tag reads in both themes, and a toast waits for the person. Two real instances on the shared rig of fm1bRig.ts.

const rig = fm1bRig("fm1b6a");
const { aliceFile } = rig;

const drawer = (p: Page) => p.getByTestId("history-drawer");

test("FM1b6a-6 « Versions précédentes » on logo.png passes axe color-contrast on the history drawer, in the light theme and in the dark one", async () => {
  const { alice } = rig;
  await alice.emulateMedia({ colorScheme: "light" });
  await alice.getByRole("button", { name: "Actions de logo.png" }).click();
  await alice.getByRole("menuitem", { name: "Versions précédentes" }).click();
  await expect(drawer(alice)).toBeVisible();
  await expect(alice.getByRole("listbox", { name: "Versions de logo.png" })).toBeVisible();
  await expect(drawer(alice)).toContainText("Actuelle");

  const contrast = () =>
    new AxeBuilder({ page: alice })
      .include('[data-testid="history-drawer"]')
      .withRules(["color-contrast"])
      .analyze();
  expect((await contrast()).violations, "light theme").toEqual([]);

  await alice.emulateMedia({ colorScheme: "dark" });
  await expect(drawer(alice)).toBeVisible();
  expect((await contrast()).violations, "dark theme").toEqual([]);
  await alice.emulateMedia({ colorScheme: "light" });
});

test("FM1b6a-7 Alice's « logo.png mis à jour pour tout le monde » toast, hovered for 12 s, is still there; once the pointer leaves, it is still there at 8 s and gone soon after", async () => {
  const { alice } = rig;
  writeFileSync(aliceFile("logo.png"), seededBytes(PNG, 5000, 301));
  const toast = published(alice);
  await expect(toast).toBeVisible({ timeout: 60_000 });
  await toast.hover();

  const holdMs = 12_000;
  await alice.waitForTimeout(holdMs);
  await expect(toast).toBeVisible();

  await alice.mouse.move(2, 2);
  const leftMs = 8_000;
  await alice.waitForTimeout(leftMs);
  await expect(toast).toBeVisible();
  // The offer lives 10 s from the moment the pointer left.
  await expect(toast).toBeHidden({ timeout: 4_000 });
});
