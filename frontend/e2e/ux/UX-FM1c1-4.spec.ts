import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { holdsBytes } from "../disk";
import { expect, test } from "../fixtures";
import { line, type Rig, twoPeople } from "./fm1c1Rig";

// UX-FM1c1-4 (walkthrough 2026-12-31, AR-7): the open picture kept showing the old version with no word about the new
// one on its way. The old picture stays, with the line that says where the new one stands.
const DOT = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhWmMIQAAAABJRU5ErkJggg==",
  "base64",
);
// A decoder stops at the end of the picture: what follows only makes the transfer long.
const NEXT = Buffer.concat([DOT, Buffer.alloc(4 * 1024 * 1024, 7)]);

let rig: Rig;

test.beforeAll(async ({ browser }) => {
  rig = await twoPeople(browser);
});
test.afterAll(() => rig?.close());

test("UX-FM1c1-4 the open picture says that a new version is on its way", async () => {
  const { bob } = rig;
  writeFileSync(join(rig.dirA, "photo.png"), DOT);
  await line(bob, "photo.png").waitFor();
  // A file is awaited until its copy is written (AR-2), and is listed before its row's bar goes.
  await line(bob, "photo.png").getByRole("progressbar").waitFor({ state: "detached" });
  expect(holdsBytes(join(rig.dirB, "photo.png"), DOT)).toBe(true);
  await bob.locator('[data-path="photo.png"]').click();
  const picture = bob.getByRole("img", { name: "photo.png" });
  await picture.waitFor();

  writeFileSync(join(rig.dirA, "photo.png"), NEXT);
  await line(bob, "photo.png").getByRole("progressbar").waitFor();
  await expect(bob.getByText(/Réception… \d+ %/)).toBeVisible();
  await expect(picture, "the old picture stays").toBeVisible();
  await line(bob, "photo.png").getByRole("progressbar").waitFor({ state: "detached" });
  await expect(bob.getByText(/Réception…/)).toHaveCount(0);
});
