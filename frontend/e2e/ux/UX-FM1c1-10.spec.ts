import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { seededBytes } from "../disk";
import { expect, test } from "../fixtures";
import { stopInstance } from "../instance";
import { line, type Rig, twoPeople } from "./fm1c1Rig";

// UX-FM1c1-10 (walkthrough 2026-12-31): beside the long waiting sentence the frozen bar shrank to a glitch of 16 px.
let rig: Rig;

test.beforeAll(async ({ browser }) => {
  rig = await twoPeople(browser);
});
test.afterAll(() => rig?.close());

test("UX-FM1c1-10 the bar of a waiting file keeps its width", async () => {
  const { bob } = rig;
  writeFileSync(
    join(rig.dirA, "plan.pdf"),
    seededBytes(Buffer.from("%PDF-1.7\n"), 4 * 1024 * 1024, 77),
  );
  const bar = line(bob, "plan.pdf").getByRole("progressbar");
  await bar.waitFor();
  await stopInstance(rig.aliceApp);
  await line(bob, "plan.pdf").filter({ hasText: "En attente d'une personne qui l'a" }).waitFor();
  expect((await bar.boundingBox())?.width ?? 0).toBeGreaterThanOrEqual(48);
});
