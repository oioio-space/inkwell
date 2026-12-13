// Block EX0 (docs/plans/2026-11-24-ex0-contribution-registry.md, rule R-11): the entries of the
// built-in extensions load on demand, and a lazily loaded table opens within its budget.
import type { ChildProcess } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import type { Locator, Page } from "@playwright/test";
import { mainTypIn, readDisk } from "./disk";
import { expect, test } from "./fixtures";
import { acceptJoin, editor, freshInvitation, judgeBudget, open, rename } from "./helpers";
import { startInstance, stopInstance } from "./instance";
import { CAROL_PORT, DAVE_PORT, SPARE_PORT } from "./ports";
import { cell, projectDir as instanceDir, pick } from "./sheetHelpers";

/** The chunks of the lazy entries, by their entry's name (Vite names a dynamic chunk after it). */
const LAZY = { grid: /\/assets\/grid-[\w-]+\.js$/, markdown: /\/assets\/markdown-[\w-]+\.js$/ };
const OTHER_LAZY = [/\/assets\/image-[\w-]+\.js$/, /\/assets\/card-[\w-]+\.js$/];

// EX0-E1, EX0-E2, OP1-E1 and OP1-E2 run on an instance of their own (FM1a4, plan §3): every file
// found in the folder is shared (FM1a) and a file deleted from the disk stays in the project (its
// removal is FM1c's), so the tables of a megabyte they write would stay in a shared instance and
// reach every later pairing of the run.
const OWN = `http://127.0.0.1:${CAROL_PORT}/`;
let ownDocs = "";
let own: ChildProcess | undefined;

test.beforeAll(async () => {
  ownDocs = mkdtempSync(join(tmpdir(), "inkwell-e2e-ex0-"));
  own = await startInstance(CAROL_PORT, ownDocs);
});

test.afterAll(async () => {
  if (!own) return;
  await stopInstance(own);
  rmSync(ownDocs, { recursive: true, force: true });
});

/** The project folder of the instance, made by a first save of main.typ. */
async function projectDir(page: Page): Promise<string> {
  await editor(page).fill("= EX0\n");
  await page.keyboard.press("ControlOrMeta+s");
  await expect.poll(() => mainTypIn(ownDocs)).toBeTruthy();
  return dirname(mainTypIn(ownDocs));
}

/** The editor of main.typ takes keys. */
async function mainEditable(page: Page): Promise<void> {
  await expect(page.locator(".cm-content")).toBeVisible({ timeout: 20_000 });
  await expect(page.locator(".cm-content")).toHaveAttribute("contenteditable", "true", {
    timeout: 20_000,
  });
}

/** A fixed pseudo-random table of 10 columns and exactly `bytes` bytes (seeded, so every run reads the same). */
function table(bytes: number): string {
  let seed = 20261124;
  const next = () => {
    seed = (Math.imul(seed, 1103515245) + 12345) & 0x7fffffff;
    return seed;
  };
  const header = "id,name,city,qty,price,date,code,flag,score,note\n";
  const rows: string[] = [header];
  let size = header.length;
  for (let i = 1; size < bytes; i++) {
    const n = next();
    const row = `${i},item${n % 997},city${n % 89},${n % 500},${(n % 10000) / 100},2026-${1 + (n % 12)}-${1 + (n % 28)},C${n % 7919},${n % 2 ? "yes" : "no"},${n % 101},note ${n % 31}\n`;
    rows.push(row);
    size += row.length;
  }
  const text = rows.join("");
  // Trimmed to the exact size on a row boundary, padded in the last note.
  const cut = text.lastIndexOf("\n", bytes - 1) + 1;
  const tail = bytes - cut;
  return text.slice(0, cut) + (tail > 1 ? `${"x".repeat(tail - 1)}\n` : tail === 1 ? "\n" : "");
}

test("EX0-E1 entries load on demand: main.typ loads none, a CSV its grid, a Markdown file its grammar", async ({
  browser,
}) => {
  const page = await open(browser, OWN);
  const scripts: string[] = [];
  page.on("request", (r) => {
    if (r.resourceType() === "script") scripts.push(new URL(r.url()).pathname);
  });
  const dir = await projectDir(page);
  const files = {
    "ex0-list.csv": "nom,qte\nPomme,3\nPoire,5\n",
    "ex0-notes.md": "# Notes\n\n**gras**\n",
    "ex0-stock.txt": "nom\tqte\nPomme\t3\nPoire\t5\nKiwi\t7\n",
  };
  try {
    for (const [name, text] of Object.entries(files)) writeFileSync(join(dir, name), text);
    await page.reload();
    await mainEditable(page);
    const loaded = (re: RegExp) => scripts.some((s) => re.test(s));
    expect(loaded(LAZY.grid), "grid at start").toBe(false);
    expect(loaded(LAZY.markdown), "markdown at start").toBe(false);
    for (const re of OTHER_LAZY) expect(loaded(re), `${re} at start`).toBe(false);

    await page.locator('[data-path="ex0-list.csv"]').click();
    await expect(page.getByRole("grid")).toContainText("Pomme");
    expect(loaded(LAZY.grid), "grid after the CSV").toBe(true);
    expect(loaded(LAZY.markdown), "markdown after the CSV").toBe(false);

    // W79: the table offers its text in the view bar, and the text its table, from the manifests.
    await page.getByRole("button", { name: "Voir le texte" }).first().click();
    await expect(editor(page)).toContainText("Pomme,3");
    await page.getByRole("button", { name: "Voir le tableau" }).click();
    await expect(page.getByRole("grid")).toContainText("Pomme");

    // A text that reads as a table is offered as one, and opens as one on request.
    await page.locator('[data-path="ex0-stock.txt"]').click();
    await expect(editor(page)).toContainText("Kiwi");
    await page.getByRole("button", { name: "Ouvrir comme tableau ?" }).click();
    await expect(page.getByRole("grid")).toContainText("Kiwi");

    await page.locator('[data-path="ex0-notes.md"]').click();
    await expect(editor(page)).toContainText("Notes");
    await expect
      .poll(() => loaded(LAZY.markdown), { message: "markdown after the .md" })
      .toBe(true);
    // The grammar colours the file once loaded: the heading gets its class.
    await expect(
      page.locator(".cm-content .cm-line").first().locator("span").first(),
    ).toHaveAttribute("class", /ͼ/);
  } finally {
    for (const name of Object.keys(files)) rmSync(join(dir, name), { force: true });
    await page.context().close();
  }
});

test("EX0-E2 PERF-EXT-VIEWER-CSV opens a 1 MiB table within budget", async ({ browser }) => {
  test.setTimeout(180_000);
  const page = await open(browser, OWN);
  const dir = await projectDir(page);
  const file = join(dir, "table-1mib.csv");
  const values: number[] = [];
  try {
    const text = table(1_048_576);
    expect(Buffer.byteLength(text)).toBe(1_048_576);
    writeFileSync(file, text);
    for (let run = 0; run <= 10; run++) {
      // An app already running, the grid's chunk not loaded: the page is reloaded before each run.
      await page.reload();
      await mainEditable(page);
      await page.locator('[data-path="table-1mib.csv"]').click();
      await expect(page.getByRole("grid")).toBeVisible({ timeout: 20_000 });
      const ms = await page.waitForFunction(
        () => performance.getEntriesByName("ex0:open-render")[0]?.duration,
        undefined,
        { timeout: 20_000 },
      );
      const value = (await ms.jsonValue()) as number;
      if (run > 0) values.push(value); // the first run is the warm-up
    }
    const sorted = [...values].sort((a, b) => a - b);
    // Nearest-rank p95 of 10 values: the 10th, the slowest.
    const p95 = sorted[Math.ceil(0.95 * sorted.length) - 1] ?? Number.POSITIVE_INFINITY;
    console.log(
      `PERF-EXT-VIEWER-CSV ms: ${sorted.map((v) => v.toFixed(1)).join(" ")}; p95 ${p95.toFixed(1)}`,
    );
    expect(values).toHaveLength(10);
    // Judged by the gate's exclusive e2e criterion, reported elsewhere (`judgeBudget`).
    judgeBudget(`p95 ${p95.toFixed(1)} ms in a shared slot`, () =>
      expect(p95).toBeLessThanOrEqual(200),
    );
  } finally {
    rmSync(file, { force: true });
    await page.context().close();
  }
});

/**
 * OP1 (docs/plans/2026-12-04-op1-open-speed.md §5): the click in the file panel to the first
 * content of `path` (`ex0:open-render`), the page reloaded before each run as in EX0-E2, `shown`
 * visible; 1 warm-up and 10 runs, sorted. The nearest-rank p95 of 10 is the slowest.
 */
async function opens(page: Page, path: string, shown: (p: Page) => Locator): Promise<number[]> {
  const values: number[] = [];
  for (let run = 0; run <= 10; run++) {
    await page.reload();
    await mainEditable(page);
    await page.locator(`[data-path="${path}"]`).click();
    await expect(shown(page)).toBeVisible({ timeout: 20_000 });
    const ms = await page.waitForFunction(
      () => performance.getEntriesByName("ex0:open-render")[0]?.duration,
      undefined,
      { timeout: 20_000 },
    );
    const value = (await ms.jsonValue()) as number;
    if (run > 0) values.push(value);
  }
  return values.sort((a, b) => a - b);
}

/** Prints the runs and judges the p95 against PERF-EXT-VIEWER-CSV's 200 ms (in an exclusive slot). */
function judgeOpens(label: string, sorted: number[]): void {
  const p95 = sorted[Math.ceil(0.95 * sorted.length) - 1] ?? Number.POSITIVE_INFINITY;
  console.log(`${label} ms: ${sorted.map((v) => v.toFixed(1)).join(" ")}; p95 ${p95.toFixed(1)}`);
  expect(sorted).toHaveLength(10);
  judgeBudget(`p95 ${p95.toFixed(1)} ms in a shared slot`, () =>
    expect(p95).toBeLessThanOrEqual(200),
  );
}

test("OP1-E1 the same 1 MiB table once published opens within budget after a reload", async ({
  browser,
}) => {
  test.setTimeout(240_000);
  const page = await open(browser, OWN);
  const dir = await projectDir(page);
  const file = join(dir, "published-1mib.csv");
  try {
    const text = table(1_048_576);
    writeFileSync(file, text);
    await page.reload();
    await mainEditable(page);
    // Her first change publishes it (ED-3): the disk then holds the edit.
    await page.locator('[data-path="published-1mib.csv"]').click();
    await pick(page, 1, 1);
    await page.keyboard.type("P");
    await page.keyboard.press("Enter");
    await expect
      .poll(() => readDisk(file)?.startsWith(secondNameAs(text, "P")), {
        timeout: 60_000,
      })
      .toBe(true);
    judgeOpens("OP1-E1", await opens(page, "published-1mib.csv", (p) => p.getByRole("grid")));
  } finally {
    rmSync(file, { force: true });
    await page.context().close();
  }
});

/**
 * Notes of exactly `bytes` bytes as people write them: headings, short paragraphs, lists (never one
 * paragraph of a megabyte, which no grammar parses in pieces).
 */
function notes(bytes: number): string {
  const parts: string[] = ["# Notes\n\n"];
  for (let i = 1, size = 9; size < bytes; i++) {
    // ASCII, so characters are bytes.
    const part = `## Point ${i}\n\nA line of notes, long enough to look like real text.\nAnd a second one, *in italics*, with a **bold word**.\n\n- one item\n- another\n\n`;
    parts.push(part);
    size += part.length;
  }
  return `${parts.join("").slice(0, bytes - 1)}\n`;
}

test("OP1-E2 a 1 MiB Markdown file shows its first line within budget", async ({ browser }) => {
  test.setTimeout(180_000);
  const page = await open(browser, OWN);
  const dir = await projectDir(page);
  const file = join(dir, "notes-1mib.md");
  try {
    writeFileSync(file, notes(1_048_576));
    judgeOpens(
      "OP1-E2",
      await opens(page, "notes-1mib.md", (p) =>
        p.locator('[data-file="notes-1mib.md"] .cm-line').first(),
      ),
    );
  } finally {
    rmSync(file, { force: true });
    await page.context().close();
  }
});

/**
 * `text` (a table of {@link table}) up to its second data row, whose name is set to `name`: the
 * grid's cell (1, 1) (row 0 is the first data row, the header is the columns' heads).
 */
function secondNameAs(text: string, name: string): string {
  const lines = text.split("\n", 3);
  const fields = (lines[2] as string).split(",");
  fields[1] = name;
  return `${lines[0]}\n${lines[1]}\n${fields.join(",")}`;
}

test.describe("OP1-E3", () => {
  let docsA = "";
  let docsB = "";
  let apps: ChildProcess[] = [];
  const ALICE = `http://127.0.0.1:${SPARE_PORT}/`;
  const BOB = `http://127.0.0.1:${DAVE_PORT}/`;

  test.afterAll(async () => {
    for (const app of apps) await stopInstance(app);
    for (const d of [docsA, docsB]) if (d) rmSync(d, { recursive: true, force: true });
  });

  test("OP1-E3 the first keystroke in an unpublished 1 MiB table is kept, published and seen by the other person", async ({
    browser,
  }) => {
    test.setTimeout(300_000);
    docsA = mkdtempSync(join(tmpdir(), "inkwell-e2e-op1-a-"));
    docsB = mkdtempSync(join(tmpdir(), "inkwell-e2e-op1-b-"));
    apps = [await startInstance(SPARE_PORT, docsA), await startInstance(DAVE_PORT, docsB)];
    const alice = await open(browser, ALICE);
    const bob = await open(browser, BOB, true);
    try {
      const invitation = await freshInvitation(alice, "Alice");
      await bob.getByRole("button", { name: "Partager" }).click();
      await rename(bob, "Bob");
      await bob.getByPlaceholder("Collez l'invitation ici").fill(invitation);
      await acceptJoin(bob);
      for (const p of [alice, bob])
        await expect(p.getByRole("status").first()).toHaveText(/Synchronisé/, { timeout: 60_000 });
      await bob.keyboard.press("Escape");
      const text = table(1_048_576);
      const file = join(await instanceDir(ALICE, docsA), "first-edit.csv");
      writeFileSync(file, text);
      await alice.reload();
      await mainEditable(alice);
      // At once: the keystroke may come before the document is built (OP1 §6.1, K9b).
      await alice.locator('[data-path="first-edit.csv"]').click();
      await pick(alice, 1, 1);
      await alice.keyboard.type("Z");
      const typed = await alice.evaluate(() => performance.now());
      await alice.keyboard.press("Enter");
      await expect(cell(alice, 1, 1)).toHaveText("Z", { timeout: 20_000 });
      await expect
        .poll(() => readDisk(file)?.startsWith(secondNameAs(text, "Z")), { timeout: 60_000 })
        .toBe(true);
      const built = await alice.evaluate(
        () => performance.getEntriesByName("ex0:doc")[0]?.startTime ?? Number.NaN,
      );
      // The wait the keystroke paid for the build: 0 when the document was built before it.
      const wait = Number.isNaN(built) ? Number.NaN : Math.max(0, built - typed);
      console.log(`OP1-E3 first-edit build ms: ${wait.toFixed(1)}`);
      expect(Number.isNaN(wait), "ex0:doc marked").toBe(false);
      await bob.locator('[data-path="first-edit.csv"]').click({ timeout: 60_000 });
      await expect(cell(bob, 1, 1)).toContainText("Z", { timeout: 60_000 });
    } finally {
      for (const p of [alice, bob]) await p.context().close();
    }
  });
});
