import { watch, writeFileSync } from "node:fs";
import { dirname } from "node:path";
import type { Page, Route } from "@playwright/test";
import { readDisk } from "./disk";
import { expect, test } from "./fixtures";
import { fm1aRig, status } from "./fm1aRig";
import { row } from "./fm1bRig";
import { docText, editor, typeAtEnd } from "./helpers";

// FM1c-2a1 (design spec §4.10.3, FO-2, FO-4, FO-9): files opened by node, through two real instances. FM-OPEN-4 to 6
// (docs/architecture/spec.md §6.6). No interface renames a file before FM1c-3: `__inkwellRename(path, name)`, a hook
// of instrumented builds (VITE_E2E_OBSERVE=1), writes the node's new name in G as that interface will.
// No timeout of its own (the clock-bounds ledger only shrinks, TB1): a wait that crosses the disk or the network is
// a `locator.waitFor()` or an event of the folder ({@link onDisk}), bounded by the runner's time for the test. A slow
// read is a request held by the test and let go by it, never a delay. Each test has files of its own.

const rig = fm1aRig("fm1c2a1", (p) =>
  status(p)
    .filter({ hasText: /Synchronisé/ })
    .waitFor(),
);
let alice: Page;
let bob: Page;

const title = (p: Page, name: string) => p.locator(".ttl small").getByText(name, { exact: true });
const gone = (p: Page, name: string) => p.getByText(`${name} n'est plus dans le projet`);

/** Renames the file at `path`, on the page of the person who does it. */
const renameFile = (p: Page, path: string, name: string) =>
  p.evaluate(
    ([from, to]) => {
      const f = (globalThis as { __inkwellRename?: (path: string, name: string) => Promise<void> })
        .__inkwellRename;
      if (!f) throw new Error("no __inkwellRename (FM1c-2a1; build with VITE_E2E_OBSERVE=1)");
      return f(from as string, to as string);
    },
    [path, name],
  );

/** Resolves once the text of `file` passes `ok`: judged now, then at each event of its folder. */
const onDisk = (file: string, ok: (text: string) => boolean) =>
  new Promise<void>((resolve) => {
    const judge = () => {
      const text = readDisk(file);
      if (text === undefined || !ok(text)) return;
      events.close();
      resolve();
    };
    const events = watch(dirname(file), judge);
    judge();
  });

/** Holds every read of `path`'s text by `p`; `asked` resolves at the first one, `release` lets them go. */
async function holdRead(p: Page, path: string) {
  let free: () => void = () => {};
  let seen: () => void = () => {};
  const freed = new Promise<void>((r) => {
    free = r;
  });
  const asked = new Promise<void>((r) => {
    seen = r;
  });
  const ours = (url: URL) =>
    url.pathname === "/project-text" && url.searchParams.get("path") === path;
  const hold = async (route: Route) => {
    if (route.request().method() === "GET") {
      seen();
      await freed;
    }
    await route.continue();
  };
  await p.route(ours, hold);
  return { asked, release: () => free() };
}

/** Alice finds `files` in her folder; both have them, shared. */
async function share(files: Record<string, string>) {
  for (const [name, text] of Object.entries(files)) writeFileSync(await rig.aliceFile(name), text);
  for (const [name, text] of Object.entries(files)) {
    await row(bob, name).waitFor();
    const copy = await rig.bobFile(name);
    await onDisk(copy, (t) => t === text);
  }
}

test.beforeAll(async ({ browser }) => {
  ({ alice, bob } = await rig.start(browser));
});
test.afterAll(() => rig.stop());

test("FM1c2a1-E2E-1 FO-9 FM-OPEN-4: A, B, A opened in a row shows A, even when B's reading ends last", async () => {
  await share({ "a4.md": "Text of A4\n", "b4.md": "Text of B4\n" });
  const b = await holdRead(alice, "b4.md");
  await row(alice, "a4.md").click();
  await title(alice, "a4.md").waitFor();
  await row(alice, "b4.md").click();
  await b.asked;
  await row(alice, "a4.md").click();
  const answered = alice.waitForResponse(
    (r) => r.request().method() === "GET" && r.url().includes("path=b4.md"),
  );
  b.release();
  await (await answered).finished();
  await row(alice, "main.typ").click();
  await title(alice, "main.typ").waitFor();
  await row(alice, "a4.md").click();
  await title(alice, "a4.md").waitFor();
  expect(await docText(alice)).toBe("Text of A4");
});

test("FM1c2a1-E2E-2 FO-9 FM-OPEN-5: a file renamed while it loads opens under its new name, and is edited there", async () => {
  await share({ "a5.md": "Text of A5\n" });
  const a = await holdRead(alice, "a5.md");
  await row(alice, "a5.md").click();
  await a.asked;
  await renameFile(bob, "a5.md", "renamed5.md");
  await row(alice, "renamed5.md").waitFor();
  a.release();
  await title(alice, "renamed5.md").waitFor();
  expect(await docText(alice)).toBe("Text of A5");
  await typeAtEnd(alice, "typed by Alice");
  const copy = await rig.bobFile("renamed5.md");
  await onDisk(copy, (t) => t.includes("typed by Alice"));
  await expect(gone(alice, "a5.md")).toHaveCount(0);
});

test("FM1c2a1-E2E-3 FO-9 an open file renamed by someone else keeps its view, its text and the caret, and is never said gone", async () => {
  await share({ "open.md": "First line\n" });
  await row(alice, "open.md").click();
  await title(alice, "open.md").waitFor();
  await expect(editor(alice)).toContainText("First line");
  // Her place is in the middle of the line, where no opening puts a caret.
  await editor(alice).click();
  await alice.keyboard.press("Control+Home");
  for (const _ of "First ") await alice.keyboard.press("ArrowRight");
  await alice.keyboard.type("before ");
  const shown = await editor(alice).elementHandle();
  const reads: string[] = [];
  alice.on("request", (r) => {
    if (r.method() === "GET" && r.url().includes("/project-text?")) reads.push(r.url());
  });
  await renameFile(bob, "open.md", "moved.md");
  await title(alice, "moved.md").waitFor();
  await alice.keyboard.type("after ");
  await expect(editor(alice)).toContainText("First before after line");
  expect(await editor(alice).evaluate((now, then) => now === then, shown), "the same view").toBe(
    true,
  );
  expect(reads, "nothing was read again").toEqual([]);
  await expect(gone(alice, "open.md")).toHaveCount(0);
  const copy = await rig.bobFile("moved.md");
  await onDisk(copy, (t) => t.includes("First before after line"));
});

test("FM1c2a1-E2E-4 FO-9 FM-OPEN-6: a change to a file closed here is written to the disk", async () => {
  await share({ "b6.md": "Text of B6\n" });
  await row(alice, "main.typ").click();
  await title(alice, "main.typ").waitFor();
  await row(bob, "b6.md").click();
  await title(bob, "b6.md").waitFor();
  await typeAtEnd(bob, "typed by Bob");
  const copy = await rig.aliceFile("b6.md");
  await onDisk(copy, (t) => t.includes("typed by Bob"));
  await title(alice, "main.typ").waitFor();
});

test("FM1c2a1-E2E-5 FO-2: a file put back at the old path of a renamed one is a second file, for both", async () => {
  const text = "Same bytes\n";
  await share({ "old.md": text });
  await renameFile(bob, "old.md", "new.md");
  for (const file of [await rig.aliceFile("new.md"), await rig.bobFile("new.md")])
    await onDisk(file, (t) => t === text);
  await row(alice, "old.md").waitFor({ state: "detached" });
  writeFileSync(await rig.aliceFile("old.md"), text);
  await row(alice, "old.md").click();
  await title(alice, "old.md").waitFor();
  const back = await rig.bobFile("old.md");
  await onDisk(back, (t) => t === text);
  for (const file of [await rig.aliceFile("new.md"), await rig.bobFile("new.md")])
    expect(readDisk(file)).toBe(text);
});
