import { chmodSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { holdsBytes, seededBytes } from "../disk";
import { expect, test } from "../fixtures";
import { line, type Rig, twoPeople } from "./fm1c1Rig";

// UX-FM1c1-2 (walkthrough 2026-12-31, AR-2): « Impossible d'écrire sur ce disque » never healed without a restart.
// Once the folder is writable again, the copy is written and the sentence goes.
const PDF = seededBytes(Buffer.from("%PDF-1.7\n"), 256 * 1024, 73);

let rig: Rig;

test.beforeAll(async ({ browser }) => {
  rig = await twoPeople(browser);
});
test.afterAll(() => rig?.close());

test("UX-FM1c1-2 a copy refused by the folder is written once it is writable again", async () => {
  const { bob } = rig;
  const failed = () => line(bob, "scan.pdf").getByText("Impossible d'écrire sur ce disque");
  try {
    chmodSync(rig.dirB, 0o500);
    writeFileSync(join(rig.dirA, "scan.pdf"), PDF);
    await failed().waitFor();
    chmodSync(rig.dirB, 0o700);
    writeFileSync(join(rig.dirA, "note.txt"), "bonjour\n");
    await failed().waitFor({ state: "detached" });
    expect(holdsBytes(join(rig.dirB, "scan.pdf"), PDF), "the file is on the disk").toBe(true);
  } finally {
    chmodSync(rig.dirB, 0o700);
  }
});
