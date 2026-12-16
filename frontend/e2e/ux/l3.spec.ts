import type { Page } from "@playwright/test";
import { openWith } from "../disk";
import { expect, test } from "../fixtures";
import { editor, open, typeAtEnd } from "../helpers";
import { ALICE_URL } from "../ports";

const _SHOT = "../gates/L3-setup/ux";

/** The person can see and click the editor: what sits at its centre is the editor itself. */
const editorReachable = (p: Page) =>
  editor(p).evaluate((el) => {
    const r = el.getBoundingClientRect();
    if (r.width < 50 || r.height < 20) return false;
    const hit = document.elementFromPoint(r.left + Math.min(r.width / 2, 60), r.top + 10);
    return !!hit && !!hit.closest(".cm-editor");
  });

/** Status-bar items that overlap each other: the text becomes unreadable. */
const statusOverlaps = (p: Page) =>
  p.locator("footer.bot").evaluate((bar) => {
    const boxes = [...bar.children]
      .map((c) => {
        // The text's own box: a shrunk item can let its text spill over the next one.
        const range = document.createRange();
        range.selectNodeContents(c);
        return { name: (c.textContent ?? "").trim(), r: range.getBoundingClientRect() };
      })
      .filter((b) => b.r.width > 0);
    const out: string[] = [];
    for (let i = 0; i < boxes.length; i++)
      for (let j = i + 1; j < boxes.length; j++) {
        const a = boxes[i]?.r,
          b = boxes[j]?.r;
        if (a && b && a.left < b.right - 1 && b.left < a.right - 1)
          out.push(`${boxes[i]?.name} / ${boxes[j]?.name}`);
      }
    const last = boxes.at(-1)?.r;
    if (last && last.right > bar.getBoundingClientRect().right + 1)
      out.push("cut off at the right");
    return out;
  });

async function withError(page: Page) {
  await editor(page).fill('= Accueil\n\nBonjour.\n\n#titreInconnu("x")\n');
  await page.keyboard.press("ControlOrMeta+s");
  await expect(page.getByTestId("problems")).toHaveAttribute("data-errors", "1", {
    timeout: 30_000,
  });
}

test("UX-L3-1: clicking a problem in a narrow window shows the editor, not the preview", async ({
  browser,
}, info) => {
  const page = await open(browser, ALICE_URL);
  try {
    await withError(page);
    await page.getByTestId("problems").click({ modifiers: ["Shift"] });
    const panel = page.getByRole("region", { name: "Problèmes" });
    await panel.getByRole("button").first().click();
    await expect.poll(() => editorReachable(page)).toBe(true);
    await page.screenshot({ path: info.outputPath("l3-1.png") });
  } finally {
    await editor(page).fill("");
  }
});

test("UX-L3-2: the status bar never overlaps itself with the problems panel open", async ({
  browser,
}) => {
  const page = await open(browser, ALICE_URL);
  try {
    await editor(page).fill("= Accueil\n\nBonjour.\n");
    await expect(page.getByTestId("page-indicator")).toBeVisible({ timeout: 30_000 });
    await editor(page).press("ControlOrMeta+End");
    await page.keyboard.type("#titreInconnu");
    await page.keyboard.press("ControlOrMeta+s");
    await expect(page.getByTestId("problems")).toHaveAttribute("data-errors", "1", {
      timeout: 30_000,
    });
    await page.getByTestId("problems").click({ modifiers: ["Shift"] });
    await expect.poll(() => statusOverlaps(page)).toEqual([]);
  } finally {
    await editor(page).fill("");
  }
});

const ready = (p: Page) =>
  expect
    .poll(() =>
      p.evaluate(() =>
        (
          globalThis as typeof globalThis & { __inkwellLanguageReady?: () => boolean }
        ).__inkwellLanguageReady?.(),
      ),
    )
    .toBe(true);

test("UX-L3-3: signature help reads as plain text and fits the window", async ({
  browser,
}, info) => {
  const page = await open(browser, ALICE_URL);
  try {
    await page.setViewportSize({ width: 800, height: 600 });
    await editor(page).fill("Bonjour\n#image");
    await ready(page);
    await page.keyboard.press("ControlOrMeta+End");
    await page.keyboard.type("(");
    await page.keyboard.press("ControlOrMeta+Shift+Space");
    const help = page.locator(".writing-help").last();
    await expect(help).toContainText("source");
    await page.screenshot({ path: info.outputPath("l3-3.png") });
    const text = await help.innerText();
    expect(text).not.toContain("```");
    expect(text).not.toMatch(/\]\(https?:/);
    expect(text).not.toMatch(/^---$/m);
    const box = await help.boundingBox();
    expect(box && box.y + box.height).toBeLessThanOrEqual(600 - 36);
  } finally {
    await page.keyboard.press("Escape");
    await editor(page).fill("");
  }
});

test("UX-L3-4: file completion hides the internal folder and shows no empty card", async ({
  browser,
}) => {
  const page = await open(browser, ALICE_URL);
  try {
    await editor(page).fill("#image");
    await ready(page);
    await page.keyboard.press("ControlOrMeta+End");
    await page.keyboard.type('("');
    await page.keyboard.press("ControlOrMeta+Space");
    const list = page.locator(".cm-tooltip-autocomplete");
    await expect(list).toBeVisible();
    await expect(list).not.toContainText(".inkwell");
    await expect(
      page.locator(".cm-completionInfo:empty, .cm-completionInfo .writing-help:empty"),
    ).toHaveCount(0);
    for (const card of await page.locator(".cm-completionInfo").all())
      expect((await card.innerText()).trim()).not.toBe("");
  } finally {
    await page.keyboard.press("Escape");
    await editor(page).fill("");
  }
});

test("UX-L3-5: an error found by the compiler alone stays clickable after saving", async ({
  browser,
}) => {
  const page = await open(browser, ALICE_URL);
  try {
    await page.setViewportSize({ width: 1440, height: 900 });
    await editor(page).fill('#image("absent.png")\n');
    await page.keyboard.press("ControlOrMeta+s");
    await expect(page.getByTestId("problems")).toHaveAttribute("data-errors", "1", {
      timeout: 30_000,
    });
    await page.getByTestId("problems").click({ modifiers: ["Shift"] });
    const panel = page.getByRole("region", { name: "Problèmes" });
    // Saving writes the same text again: it must not make the verified problem "to check again".
    await expect(panel.getByRole("button").first()).toBeEnabled({ timeout: 10_000 });
    // The disk echo of the save comes a few seconds later; the problem must survive it.
    await page.waitForTimeout(8_000);
    await expect(panel.getByRole("button").first()).toBeEnabled();
    await expect(panel).not.toContainText("vérifié à nouveau");
    await panel.getByRole("button").first().click();
    await expect
      .poll(() =>
        page.evaluate(() =>
          (
            globalThis as typeof globalThis & { __inkwellSelection?: () => string }
          ).__inkwellSelection?.(),
        ),
      )
      .not.toBe("");
  } finally {
    await editor(page).fill("");
  }
});

test("UX-L3-6: common compiler messages are in French in the problems panel", async ({
  browser,
}) => {
  const page = await open(browser, ALICE_URL);
  try {
    await page.setViewportSize({ width: 1440, height: 900 });
    // Each source waits for what only its own compilation shows, its French summary in the panel: a counter can be
    // stale (UX-L3-5 leaves one error on this document; « 0 » is any clean result's), L3F1.
    const problems = page.getByTestId("problems");
    const panel = page.getByRole("region", { name: "Problèmes" });
    // The English original stays in "Détails techniques" (closed), never as the summary.
    const summaryOnly = async () => {
      await expect(panel.getByRole("button").first()).toBeVisible();
      const shown = await panel.evaluate((el) => {
        const copy = el.cloneNode(true) as HTMLElement;
        for (const d of copy.querySelectorAll("details")) d.remove();
        return copy.textContent ?? "";
      });
      expect(shown).not.toMatch(/expected comma|unknown font|policeinexistante/i);
      expect(shown).not.toContain("Consultez les détails techniques");
    };

    await editor(page).fill("#let f(a b) = a\n");
    await page.keyboard.press("ControlOrMeta+s");
    await problems.click({ modifiers: ["Shift"] });
    await expect(panel).toContainText("Il manque une virgule.", { timeout: 30_000 });
    await expect(problems).toHaveAttribute("data-errors", "1");
    await expect(problems).toHaveAttribute("data-warnings", "0");
    await summaryOnly();

    await editor(page).fill('#set text(font: "PoliceInexistante")\nBonjour\n');
    await page.keyboard.press("ControlOrMeta+s");
    await problems.click({ modifiers: ["Shift"] });
    await expect(panel).toContainText("Cette police n'est pas installée.", { timeout: 30_000 });
    await expect(problems).toHaveAttribute("data-errors", "0");
    await expect(problems).toHaveAttribute("data-warnings", "1");
    await summaryOnly();
  } finally {
    await editor(page).fill("");
  }
});

test("UX-L3-7: the problem counter tells how to reach the next problem and the list", async ({
  browser,
}) => {
  const page = await open(browser, ALICE_URL);
  try {
    await withError(page);
    const hint = await page
      .getByRole("button", { name: /Problèmes du document/ })
      .getAttribute("title");
    expect(hint).toContain("F8");
    expect(hint).toMatch(/Maj/);
  } finally {
    await editor(page).fill("");
  }
});

test("E2E4d-E1: the problem counter keeps one box in every state, and a click aimed at it opens the list", async ({
  browser,
}) => {
  // Manual saving, so that « Non enregistré » comes and goes with the person's own Ctrl+S.
  const page = await openWith(browser, ALICE_URL, { saveMode: "manual" });
  const problems = page.getByTestId("problems");
  const unsaved = page.getByTestId("unsaved");
  type Box = { x: number; width: number };
  const same = (a: Box | null, b: Box | null) => {
    expect(a).not.toBeNull();
    expect(b).not.toBeNull();
    expect(Math.abs((a?.x ?? 0) - (b?.x ?? 0))).toBeLessThanOrEqual(0.5);
    expect(Math.abs((a?.width ?? 0) - (b?.width ?? 0))).toBeLessThanOrEqual(0.5);
  };
  try {
    // 1. No problem, saved.
    await editor(page).fill("= Accueil\n\nBonjour.\n");
    await page.keyboard.press("ControlOrMeta+s");
    await expect(problems).toContainText("Aucun problème", { timeout: 30_000 });
    await expect(unsaved).toBeHidden();
    const clean = await problems.boundingBox();

    // 2. No problem, before Ctrl+S takes « Non enregistré » away; 3. and after.
    await typeAtEnd(page, "Encore.");
    await expect(unsaved).toHaveText("Non enregistré");
    await expect(problems).toContainText("Aucun problème", { timeout: 30_000 });
    const beforeSave = await problems.boundingBox();
    await page.keyboard.press("ControlOrMeta+s");
    await expect(unsaved).toBeHidden();
    const afterSave = await problems.boundingBox();
    same(clean, beforeSave);
    same(clean, afterSave);

    // 4. One error: the text no longer holds the clean sentence (no hidden copy in the DOM).
    await editor(page).fill('= Accueil\n\nBonjour.\n\n#titreInconnu("x")\n');
    await page.keyboard.press("ControlOrMeta+s");
    await expect(problems).toHaveAttribute("data-errors", "1", { timeout: 30_000 });
    await expect(problems).toHaveAttribute("data-warnings", "0");
    await expect(problems).not.toContainText("Aucun problème");
    const oneError = await problems.boundingBox();
    same(clean, oneError);

    // 5. One error and one warning.
    await editor(page).fill('#set text(font: "PoliceInexistante")\n#titreInconnu("x")\n');
    await page.keyboard.press("ControlOrMeta+s");
    await expect(problems).toHaveAttribute("data-warnings", "1", { timeout: 30_000 });
    await expect(problems).toHaveAttribute("data-errors", "1");
    const both = await problems.boundingBox();
    same(clean, both);

    // 6. The word count changes with typing: the counter does not move.
    const words = page.getByTestId("words");
    const count = await words.textContent();
    await typeAtEnd(page, "un deux trois quatre cinq six sept huit neuf dix");
    await expect(words).not.toHaveText(count ?? "");
    const typed = await problems.boundingBox();
    same(clean, typed);

    // A click aimed where the counter was in its first state (page coordinates, not its box now)
    // still lands on it: Shift+click opens the list. Playwright clicks at that point and fails if
    // the counter is not what receives it.
    const now = await problems.boundingBox();
    if (!clean || !now) throw new Error("the counter has no box");
    await problems.click({
      modifiers: ["Shift"],
      position: { x: clean.x + clean.width / 2 - now.x, y: clean.y + clean.height / 2 - now.y },
    });
    await expect(page.getByRole("region", { name: "Problèmes" })).toBeVisible();
  } finally {
    await editor(page).fill("");
    await page.context().close();
  }
});
