import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { build, type Rollup } from "vite";
import { expect, test } from "./fixtures";
import { clear, docText, editor, open, pair, typeAtEnd } from "./helpers";
import type { Pr1a } from "./pages/remoteCaretPage";
import { ALICE_URL, BOB_URL } from "./ports";

/** The page of remoteCaretPage.ts, seen from inside it. */
type WithPr1a = typeof globalThis & { pr1a: Pr1a };

// PR1a (docs/plans/2026-11-30-pr1a-remote-carets-layer.md, run 46310557155): under WebKit, text that arrives without
// a key event (Playwright's insertText, an input method, dictation) landed at the line start when the first caret of
// another person an editor draws had just appeared at that line's start, as in W58a: the host's caret is first shown on
// the joiner's page while the joiner types. WebKit misplaced only an insertion that came a few milliseconds after that
// drawing (none at once, none 20 ms later), a window shorter than a presence update's way through two instances: E1
// hits it with the real extension in a bare editor; E2 replays W58a's order in the app.

// No trace: Playwright's trace snapshots the page after each action, a rendering pass that closes WebKit's window
// (measured: 13/20 misplaced in a bare WebKit context, 0/60 in this spec with the trace on).
test.use({ trace: "off" });

const LINE = "Texte du premier profil. Puis le deuxi";
const WHOLE = "Texte du premier profil. Puis le deuxième.";
const ROUNDS = 4;
const TRIALS = 20;

let built: Promise<string> | undefined;
/** remoteCaretPage.ts and what it imports, bundled once for a page of its own, with the app's design tokens. */
const remoteCaretPage = (): Promise<string> => {
  built ??= bundleRemoteCaretPage();
  return built;
};

async function bundleRemoteCaretPage(): Promise<string> {
  const out = (await build({
    configFile: false,
    logLevel: "warn",
    root: import.meta.dirname,
    build: {
      write: false,
      minify: false,
      lib: {
        entry: resolve(import.meta.dirname, "pages/remoteCaretPage.ts"),
        formats: ["iife"],
        name: "pr1aPage",
      },
    },
  })) as Rollup.RollupOutput[];
  const chunk = out[0]?.output.find((o) => o.type === "chunk");
  if (chunk?.type !== "chunk") throw new Error("remoteCaretPage: no bundle");
  // The app's design tokens: the caret's name label is set in `--font-ui`, and without it its `font` is invalid and
  // WebKit lays the label out otherwise (no misplacement then, measured).
  const tokens = readFileSync(resolve(import.meta.dirname, "../src/theme/tokens.css"), "utf8");
  return `<!doctype html><html><head><style>${tokens}</style></head><body><div id="ed" style="width:360px;height:400px;font:16px sans-serif"></div><script>${chunk.code}</script></body></html>`;
}

test("PR1a-E2E1 text inserted right after the first remote caret is drawn at its line start lands at the caret", async ({
  browser,
}) => {
  test.setTimeout(180_000);
  const html = await remoteCaretPage();
  const misplaced: string[] = [];
  for (let trial = 1; trial <= TRIALS; trial++) {
    const page = await (await browser.newContext()).newPage();
    await page.setContent(html);
    await typeAtEnd(page, " Puis le deuxi");
    await page.evaluate(() => (globalThis as WithPr1a).pr1a.show(0));
    await page.keyboard.insertText("è");
    const text = await page.evaluate(() => (globalThis as WithPr1a).pr1a.text());
    if (text !== `${LINE}è`) misplaced.push(`trial ${trial}: ${JSON.stringify(text)}`);
    // The caret was drawn (checked after the insertion, which must follow its drawing at once).
    await expect(page.locator(".cm-remote-caret"), `trial ${trial}: the remote caret`).toHaveCount(
      1,
    );
    await page.context().close();
  }
  expect(misplaced, `misplaced insertions out of ${TRIALS}`).toEqual([]);
});

test("PR1a-E2E3 another person's selection and named caret are drawn beside the text, in their colour, where they are", async ({
  browser,
}) => {
  const page = await (await browser.newContext()).newPage();
  await page.setContent(await remoteCaretPage());
  await page.evaluate(() => (globalThis as WithPr1a).pr1a.show(16, 6));
  const caret = page.locator(".cm-remoteCaretLayer > .cm-remote-caret");
  await expect(caret).toHaveCount(1);
  await expect(caret).toHaveClass(/\bcm-who-\d+\b/);
  await expect(caret.locator(".cm-remote-name")).toHaveText("Premier");
  const selection = page.locator(".cm-remoteSelectionLayer > .cm-remote-selection");
  await expect(selection.first()).toHaveClass(/\bcm-who-\d+\b/);
  await expect(
    page.locator(".cm-content .cm-remote-caret, .cm-content .cm-remote-selection"),
  ).toHaveCount(0);
  // The caret stands at offset 16 and the selection covers 6..16, as CodeMirror places those positions.
  const at16 = await page.evaluate(() => (globalThis as WithPr1a).pr1a.coords(16));
  const at6 = await page.evaluate(() => (globalThis as WithPr1a).pr1a.coords(6));
  const box = await caret.boundingBox();
  expect(at16 && at6 && box, "measured").toBeTruthy();
  if (!at16 || !at6 || !box) return;
  expect(box.height).toBeGreaterThan(0);
  expect(Math.abs(box.x - at16.left), "caret left at offset 16").toBeLessThan(3);
  expect(Math.abs(box.y - at16.top), "caret top at offset 16").toBeLessThan(3);
  const boxes = await selection.evaluateAll((els) =>
    els.map((e) => e.getBoundingClientRect().toJSON()),
  );
  const left = Math.min(...boxes.map((b) => b.left));
  const right = Math.max(...boxes.map((b) => b.right));
  expect(Math.abs(left - at6.left), "selection starts at offset 6").toBeLessThan(3);
  expect(Math.abs(right - at16.left), "selection ends at offset 16").toBeLessThan(3);
});

test("PR1a-E2E2 in the app, text inserted when another person's caret first appears on its line lands at the caret", async ({
  browser,
}) => {
  test.setTimeout(300_000);
  {
    const alice = await open(browser, ALICE_URL);
    const bob = await open(browser, BOB_URL);
    await clear(alice);
    await clear(bob);
    await pair(alice, bob);
    await alice.context().close();
    await bob.context().close();
  }

  for (let round = 1; round <= ROUNDS; round++) {
    // Bob types the line on a page that has never shown anyone's caret.
    const bob = await open(browser, BOB_URL);
    await clear(bob);
    await typeAtEnd(bob, LINE);
    await expect(bob.locator(".cm-remote-caret")).toHaveCount(0);

    // Alice opens her page and puts her caret at the start: her caret, the first Bob's page draws, appears on the line
    // he types in. Bob's page resolves the moment that caret is added to its DOM, and Bob inserts « è » without a key
    // event (as an input method or dictation does) at once: WebKit misplaced an insertion that followed that first
    // drawing within a few milliseconds (repro: 16/20 at once, 0/20 20 ms later), the window W58a's typing fell in. Here
    // the page's answer and the insertion take 30-60 ms, mostly past it (0 of 12 rounds misplaced before the fix): E1 is
    // the behavioural proof, this round keeps W58a's order in the app and checks the app's page for R-1.
    const drawn = bob.evaluate(
      () =>
        new Promise<void>((resolve) => {
          new MutationObserver((_, observer) => {
            if (!document.querySelector(".cm-remote-caret")) return;
            observer.disconnect();
            resolve();
          }).observe(document.body, { childList: true, subtree: true });
        }),
    );
    const aliceOpens = (async () => {
      const page = await open(browser, ALICE_URL);
      await editor(page).focus();
      await page.keyboard.press("ControlOrMeta+Home");
      return page;
    })();
    await drawn;
    await bob.keyboard.insertText("è");
    const alice = await aliceOpens;
    await bob.keyboard.type("me.");

    // Bob's caret never moved: what he entered follows « deuxi ».
    const typed = await docText(bob);
    expect.soft(typed, `round ${round}: Bob's text`).toBe(WHOLE);
    await expect
      .poll(() => docText(alice), { timeout: 30_000, message: `round ${round}: Alice's text` })
      .toBe(typed);

    // Alice's caret and name are shown to Bob, outside the editable text.
    await expect(bob.locator(".cm-remote-name").first()).toBeVisible();
    await expect
      .soft(
        bob.locator(
          ".cm-content .cm-remote-caret, .cm-content .cm-remote-name, .cm-content .cm-remote-selection",
        ),
        `round ${round}: a remote caret, name or selection inside .cm-content`,
      )
      .toHaveCount(0);
    await alice.context().close();
    await bob.context().close();
  }
});
