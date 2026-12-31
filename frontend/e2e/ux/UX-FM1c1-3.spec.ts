import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { seededBytes } from "../disk";
import { expect, test } from "../fixtures";
import { line, type Rig, twoPeople } from "./fm1c1Rig";

// UX-FM1c1-3 (walkthrough 2026-12-31, WCAG 1.4.11): in forced colours the progress bar of a row disappeared, being
// backgrounds only. Its track keeps a border and its fill a colour of its own.
let rig: Rig;

test.beforeAll(async ({ browser }) => {
  rig = await twoPeople(browser);
});
test.afterAll(() => rig?.close());

test("UX-FM1c1-3 the progress bar stays visible in forced colours", async () => {
  const { bob } = rig;
  await bob.emulateMedia({ forcedColors: "active" });
  writeFileSync(
    join(rig.dirA, "big.pdf"),
    seededBytes(Buffer.from("%PDF-1.7\n"), 4 * 1024 * 1024, 74),
  );
  const bar = line(bob, "big.pdf").getByRole("progressbar");
  await bar.waitFor();
  const seen = await bar.evaluate((track) => {
    const probe = document.createElement("div");
    probe.style.background = "Canvas";
    document.body.append(probe);
    const canvas = getComputedStyle(probe).backgroundColor;
    probe.remove();
    const fill = track.firstElementChild;
    return {
      border: Number.parseFloat(getComputedStyle(track).borderTopWidth),
      fill: fill ? getComputedStyle(fill).backgroundColor : canvas,
      canvas,
    };
  });
  expect(seen.border, "the track has a border").toBeGreaterThan(0);
  expect(seen.fill, "the fill stands out from the page").not.toBe(seen.canvas);
});
