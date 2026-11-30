// Block UX1-0a (docs/plans/2026-11-29-ux10-harness.md): the proof harness on the shell. E1 walks every run of
// docs/ux/elements/states.toml on its own instance and measures every element (H-5, H-7…H-12, H-15): a node without
// data-el fails, and the findings must be exactly those of docs/ux/elements/findings.json. E2: the runtime list it
// recorded equals the committed docs/ux/elements/runtime.json. INKWELL_UX_UPDATE=1 rewrites both files instead.
import type { ChildProcess } from "node:child_process";
import { createHash, createPrivateKey } from "node:crypto";
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import type { Browser, Page } from "@playwright/test";
import {
  compareFindings,
  type Finding,
  type Listed,
  platformOf,
  RECORDED_PLATFORM,
  shrinkList,
} from "../../src/ux/checks";
import { expect, test } from "../fixtures";
import { editor } from "../helpers";
import { startInstance, stopInstance } from "../instance";
import { SPARE_PORT, SPARE_URL } from "../ports";
import {
  type Capture,
  capture,
  eachLiterals,
  excluded,
  focusHosts,
  type Run,
  runKey,
  runs,
} from "./fixture";

const ROOT = resolve(import.meta.dirname, "../../..");
const ELEMENTS = resolve(ROOT, "docs/ux/elements");
const OUT = resolve(ROOT, ".task/ux");
const UPDATE = process.env.INKWELL_UX_UPDATE === "1";

test.describe.configure({ mode: "serial" });

let own: ChildProcess | undefined;
test.beforeAll(async () => {
  test.setTimeout(60_000);
  // A fixed device key: the person's colour follows the peer id, and the pixels behind the header's texts with it.
  const home = mkdtempSync(join(tmpdir(), "inkwell-e2e-ux10-home-"));
  const seed = createHash("sha256").update("inkwell UX1-0a harness identity").digest();
  const der = Buffer.concat([Buffer.from("302e020100300506032b657004220420", "hex"), seed]);
  const pem = createPrivateKey({ key: der, format: "der", type: "pkcs8" }).export({
    format: "pem",
    type: "pkcs8",
  });
  writeFileSync(join(home, "device.key"), pem, { mode: 0o600 });
  own = await startInstance(SPARE_PORT, mkdtempSync(join(tmpdir(), "inkwell-e2e-ux10-")), { home });
});
test.afterAll(async () => {
  if (own) await stopInstance(own);
});

/** The recipe of each state (surfaces.toml): from the document open, the gesture that reaches it. */
const RECIPES: Record<string, (page: Page) => Promise<void>> = {
  "shell.document": async () => {},
  "shell.main-menu": async (page) => {
    await page.locator('[data-el="menu.main"]').click();
    await expect(page.locator('[data-el="menu.main.panel"]')).toBeVisible();
  },
  "shell.insert-menu": async (page) => {
    await page.locator('[data-el="insert.menu"]').click();
    await expect(page.locator('[data-el="insert.menu.panel"]')).toBeVisible();
  },
  "shell.palette": async (page) => {
    await editor(page).click();
    await page.keyboard.press("Control+Shift+P");
    await expect(page.locator('[data-el="palette.dialog"]')).toBeVisible();
  },
};

/** A fresh page on the run's theme and width, in its state. */
async function reach(browser: Browser, run: Run): Promise<Page> {
  const context = await browser.newContext({
    locale: "fr-FR",
    viewport: { width: run.width, height: 800 },
    colorScheme: run.theme,
    reducedMotion: "reduce",
  });
  const page = await context.newPage();
  await page.goto(SPARE_URL);
  await expect(editor(page)).toBeVisible();
  await expect(page.locator('.cm-content:not([aria-readonly="true"])')).toBeVisible();
  // The application's own state settled too (H-15): alone on a fresh profile, so the header's texts stop moving.
  await expect(page.locator('[data-el="header.status"]')).toHaveAttribute("data-status", "alone");
  // The first compile done: the status bar's problems item is drawn again when it ends.
  await expect(page.locator("section.preview .busy")).toHaveCount(0, { timeout: 30_000 });
  const recipe = RECIPES[run.state];
  if (!recipe) throw new Error(`state ${run.state} has no recipe (surfaces.toml)`);
  await recipe(page);
  return page;
}

interface Entry {
  role: string;
  names: string[];
  cmd: string;
  stateOf: string;
  runs: string[];
  keyboard: string;
}

/** The union of the runs per data-el: what runtime.json holds (deterministic fields only, sorted). */
function union(captures: Map<string, Capture>): Record<string, Entry> {
  const out: Record<string, Entry> = {};
  const ways = new Map<string, Set<string>>();
  for (const [key, c] of [...captures].sort(([a], [b]) => a.localeCompare(b))) {
    for (const n of c.nodes) {
      if (!n.el) continue;
      const e = out[n.el] ?? {
        role: n.role,
        names: [],
        cmd: n.cmd,
        stateOf: n.stateOf,
        runs: [],
        keyboard: n.keyboard,
      };
      out[n.el] = e;
      if (n.name && !e.names.includes(n.name)) e.names.push(n.name);
      if (!e.runs.includes(key)) e.runs.push(key);
      const w = ways.get(n.el) ?? new Set<string>();
      if (n.keyboard !== "none") w.add(n.keyboard);
      ways.set(n.el, w);
    }
  }
  // Every way the keyboard reached it, in any run, sorted: no order of the runs shows through.
  for (const [el, e] of Object.entries(out)) {
    e.names.sort();
    e.runs.sort();
    e.keyboard = [...(ways.get(el) ?? [])].sort().join("; ") || "none";
  }
  return Object.fromEntries(Object.entries(out).sort(([a], [b]) => a.localeCompare(b)));
}

const json = (v: unknown) => `${JSON.stringify(v, null, 2)}\n`;

test("UX1-0a-E1 every run of states.toml on the shell: every node has a data-el, every finding listed", async ({
  browser,
}, info) => {
  test.setTimeout(600_000);
  const engine = info.project.name;
  const platform = platformOf(process.env, process.platform);
  // The list is written only where its values are recorded (FOC1s), before anything is measured.
  if (UPDATE && RECORDED_PLATFORM[engine] !== platform)
    throw new Error(
      `INKWELL_UX_UPDATE writes ${engine}'s findings only on ${RECORDED_PLATFORM[engine]}, not ${platform}`,
    );
  const opts = { excluded: excluded(), each: eachLiterals(), hosts: focusHosts() };
  const captures = new Map<string, Capture>();
  const problems: string[] = [];
  const findings: Finding[] = [];
  for (const run of runs()) {
    const key = runKey(run, engine);
    const page = await reach(browser, run);
    const c = await capture(page, key, opts);
    await page.context().close();
    captures.set(key, c);
    problems.push(...c.problems);
    // A finding's run names its platform (FOC1s): values compare only where they were recorded.
    findings.push(...c.findings.map((f) => ({ ...f, run: `${f.run}/${platform}` })));
  }
  const listedPath = resolve(ELEMENTS, "findings.json");
  const listed = JSON.parse(readFileSync(listedPath, "utf8")) as Listed[];
  const engines = new Set([engine]);
  mkdirSync(OUT, { recursive: true });
  writeFileSync(resolve(OUT, `runtime-${engine}.json`), json(union(captures)));
  writeFileSync(resolve(OUT, `findings-${engine}.json`), json(findings));
  const ms = [...captures.values()].map((c) => c.ms);
  const els = Object.keys(union(captures));
  // H-14, cost (first half): elements, states, runs, seconds per run.
  writeFileSync(
    resolve(OUT, `report-${engine}.json`),
    json({
      elements: els.length,
      states: new Set(runs().map((r) => r.state)).size,
      runs: captures.size,
      secondsPerRun: Math.round(ms.reduce((a, b) => a + b, 0) / ms.length) / 1000,
      findings: findings.length,
    }),
  );
  // INKWELL_UX_UPDATE only shrinks and tightens the list (H-12, UX1-0a review): a new finding is never written by the
  // run, it stays a failure until a person files it by hand with its block and `filed`.
  let unfiled: Finding[] = [];
  if (UPDATE) {
    const shrunk = shrinkList(listed, findings, engines);
    unfiled = shrunk.unfiled;
    writeFileSync(listedPath, json(shrunk.list));
    if (engine === "chromium")
      writeFileSync(resolve(ELEMENTS, "runtime.json"), json(union(captures)));
  }
  const bad = [
    ...problems,
    ...(UPDATE
      ? unfiled.map(
          (f) =>
            `new finding ${f.check} ${f.el} (${f.kind}) in ${f.run}, to file by hand: ${f.detail}`,
        )
      : compareFindings(findings, listed, engines, platform)),
  ];
  expect(bad, bad.join("\n")).toEqual([]);
});

test("UX1-0a-E2 runtime.json regenerated equals the committed one", async () => {
  // The committed list is Chromium's (the gate's engine). Another engine must find the same elements with the same
  // roles; its names, chords and keyboard paths may differ (WebKit's Tab and key names), and are its own to record.
  const engine = test.info().project.name;
  const got = readFileSync(resolve(OUT, `runtime-${engine}.json`), "utf8");
  const committed = readFileSync(resolve(ELEMENTS, "runtime.json"), "utf8");
  if (engine === "chromium") {
    expect(got).toBe(committed);
    return;
  }
  const roles = (text: string) =>
    Object.fromEntries(
      Object.entries(JSON.parse(text) as Record<string, Entry>).map(([k, e]) => [k, e.role]),
    );
  expect(roles(got)).toEqual(roles(committed));
});
