/**
 * The proof harness's capture of one run (UX1-0a, docs/plans/2026-11-29-ux10-harness.md, H-5, H-7…H-11, H-15):
 * settle the page, list its nodes, measure them (axe-core, the pixels behind each text, the Tab walk, the arrow walk
 * of each composite) and judge them with the pure checks of frontend/src/ux/checks.ts.
 */
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import type { CDPSession, Locator, Page } from "@playwright/test";
import {
  changedPixels,
  contrastFinding,
  type Finding,
  fieldTextBox,
  focusFindings,
  hitFinding,
  nameFindings,
  type Rgba,
  runtimeProblems,
  targetFinding,
} from "../../src/ux/checks";
import {
  clipFindings,
  type ElBox,
  inkFindings,
  markerFindings,
  overflowFindings,
  overlapFindings,
} from "../../src/ux/i18n";
import { ROLES } from "../../src/ux/static";
import {
  CANDIDATES,
  changedPairs,
  collectLocale,
  collectNodes,
  collectTexts,
  coloursIn,
  coveredBand,
  extentOf,
  type FocusRegion,
  focused,
  foreignPixels,
  OPENED,
  outlineOf,
  prepareFocus,
  type RawNode,
  restoreTexts,
} from "./collect";

const ROOT = resolve(import.meta.dirname, "../../..");

/** The tables of our TOML files (`[a.b]` headers, `key = value` lines: what surfaces.toml and states.toml hold). */
export function readToml(path: string): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  let table: Record<string, unknown> = out;
  for (const raw of readFileSync(path, "utf8").split("\n")) {
    const line = raw.trim();
    if (!line || line.startsWith("#")) continue;
    const arr = /^\[\[(.+)\]\]$/.exec(line);
    const tab = /^\[(.+)\]$/.exec(line);
    if (arr?.[1]) {
      if (!Array.isArray(out[arr[1]])) out[arr[1]] = [];
      table = {};
      (out[arr[1]] as Record<string, unknown>[]).push(table);
    } else if (tab?.[1]) {
      table = out;
      for (const k of tab[1].split(".")) {
        if (typeof table[k] !== "object" || table[k] === null) table[k] = {};
        table = table[k] as Record<string, unknown>;
      }
    } else {
      const kv = /^("[^"]+"|[\w-]+)\s*=\s*(.+)$/.exec(line);
      if (kv?.[1] && kv[2]) table[kv[1].replace(/^"|"$/g, "")] = JSON.parse(kv[2]);
    }
  }
  return out;
}

export interface Run {
  surface: string;
  state: string;
  theme: "light" | "dark";
  width: number;
  /** The run's locale (UX1-0b, H-16): fr for UX1-0a's runs. */
  locale: string;
}

/** The runs of docs/ux/elements/states.toml (H-4). */
export const runs = (): Run[] =>
  readToml(resolve(ROOT, "docs/ux/elements/states.toml")).run as Run[];

/** The containers the walk does not enter (surfaces.toml `[excluded]`). */
export const excluded = (): string[] =>
  Object.keys(readToml(resolve(ROOT, "docs/ux/elements/surfaces.toml")).excluded as object);

/** The parents that draw their child's focus ring (surfaces.toml `[focus_hosts]`, selectors). */
export const focusHosts = (): string[] =>
  Object.keys(
    (readToml(resolve(ROOT, "docs/ux/elements/surfaces.toml")).focus_hosts as object) ?? {},
  );

/** The literal data-el of `{#each}` sites: they may repeat in a run (H-5). */
export function eachLiterals(): Set<string> {
  const { sites } = JSON.parse(
    readFileSync(resolve(ROOT, "docs/ux/elements/static.json"), "utf8"),
  ) as {
    sites: { el: string; each: boolean }[];
  };
  return new Set(sites.filter((s) => s.each && s.el && !s.el.startsWith("{")).map((s) => s.el));
}

/**
 * `state/theme/width/engine`, the key of a run in runtime.json; findings.json adds `/platform` (FOC1s), and the
 * locale when it is not fr (UX1-0b, H-16: `findingRun`).
 */
export const runKey = (r: Run, engine: string) => `${r.state}/${r.theme}/${r.width}/${engine}`;

/** A finding's run: `state/theme/width/engine/platform`, then the locale when it is not fr (H-16). */
export const findingRun = (r: Run, engine: string, platform: string) =>
  `${runKey(r, engine)}/${platform}${r.locale && r.locale !== "fr" ? `/${r.locale}` : ""}`;

/** What the person's own content is in the fixture project (IL-2, H-22): its file, its stem, the avatar's initial. */
export const FIXTURE_VALUES = ["main.typ", "main", "P"];

/** What the locale checks found in one run (UX1-0b, H-19…H-24), and the boxes the mirror compares. */
export interface LocaleCapture {
  findings: Finding[];
  boxes: ElBox[];
  /** Whether a PL-1 marker is visible (the run guard of H-26). */
  marker: boolean;
}

/**
 * Measures one run for H-19…H-24 (UX1-0b) on a page already in its state; `pseudo` adds H-22 (PL-1's markers).
 * The mirror (H-23) compares two captures, so the boxes are given back.
 */
export async function localeCapture(
  page: Page,
  key: string,
  opts: { excluded: string[]; width: number; pseudo: boolean },
): Promise<LocaleCapture> {
  const raw = await page.evaluate(collectLocale, {
    excluded: opts.excluded,
    fixture: FIXTURE_VALUES,
  });
  const findings = [
    ...raw.texts.flatMap((t) => clipFindings(t, key)),
    ...overlapFindings(raw.boxes, key),
    ...overflowFindings(raw.boxes, opts.width, key),
    ...inkFindings(raw.ink, key),
    ...(opts.pseudo ? markerFindings(raw.marked, new Set(FIXTURE_VALUES), key) : []),
  ];
  return { findings, boxes: raw.boxes, marker: raw.marker };
}

/** What one run measured. */
export interface Capture {
  nodes: (RawNode & { name: string; keyboard: string })[];
  findings: Finding[];
  problems: string[];
  /** The infinite animations named by H-15 (their texts are unmeasured). */
  animations: string[];
  ms: number;
}

const rgba = (n: number): Rgba => ({ r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255, a: 1 });

/** What H-15 found: finite animations not settled (problems), infinite ones named with their boxes. */
export interface Settled {
  problems: string[];
  infinite: { name: string; box: number[] }[];
}

/**
 * H-15: reduced motion, fonts loaded, every finite animation finished (5 s at most, else a problem naming it);
 * each infinite one (a caret, a spinner) named with its box, whose texts are then unmeasured.
 */
export async function settle(page: Page): Promise<Settled> {
  await page.emulateMedia({ reducedMotion: "reduce" });
  return page.evaluate(async () => {
    await document.fonts.ready;
    const all = document.getAnimations();
    const isInfinite = (a: Animation) =>
      a.effect?.getComputedTiming().iterations === Number.POSITIVE_INFINITY;
    const finite = all.filter((a) => !isInfinite(a));
    const done = await Promise.race([
      Promise.all(finite.map((a) => a.finished.catch(() => undefined))).then(() => true),
      new Promise<boolean>((r) => setTimeout(() => r(false), 5000)),
    ]);
    const name = (a: Animation) =>
      (a as CSSAnimation).animationName ?? (a as CSSTransition).transitionProperty ?? "animation";
    const target = (a: Animation) => (a.effect as KeyframeEffect | null)?.target ?? null;
    return {
      problems: done
        ? []
        : finite
            .filter((a) => a.playState === "running")
            .map((a) => `not settled in 5 s: ${name(a)}`),
      infinite: all.filter(isInfinite).flatMap((a) => {
        const e = target(a);
        if (!e) return [];
        const r = e.getBoundingClientRect();
        return [
          {
            name: `${name(a)} on ${e.closest("[data-el]")?.getAttribute("data-el") ?? e.tagName.toLowerCase()}`,
            box: [r.left, r.top, r.right, r.bottom],
          },
        ];
      }),
    };
  });
}

/** The colours inside boxes of a PNG, decoded in a blank page of the same context (the app's CSP refuses data:). */
async function colours(page: Page, png: Buffer, boxes: number[][]): Promise<Rgba[][]> {
  if (boxes.length === 0) return [];
  const blank = await page.context().newPage();
  try {
    const out = await blank.evaluate(coloursIn, { png: png.toString("base64"), boxes });
    return out.map((list) => list.map(rgba));
  } finally {
    await blank.close();
  }
}

/** The accessible name Playwright computes, from the element's ARIA snapshot (`- role "name"`). A snapshot that
 * fails or times out is an error of the run, never an empty name (UX1-0a review). */
async function nameOf(page: Page, i: number): Promise<string> {
  const snap = await page.locator(`[data-ux="${i}"]`).ariaSnapshot({ timeout: 5000 });
  // `- role "name"`, or YAML-quoted when the name holds a colon: `- 'role "name"': text`.
  let first = (snap.split("\n")[0] ?? "").replace(/^- /, "");
  if (first.startsWith("'")) {
    let out = "";
    for (let k = 1; k < first.length; k++) {
      if (first[k] !== "'") out += first[k];
      else if (first[k + 1] === "'") out += first[++k];
      else break;
    }
    first = out;
  }
  const m = /^[\w-]+ "((?:[^"\\]|\\.)*)"/.exec(first);
  return m?.[1] ? JSON.parse(`"${m[1]}"`) : "";
}

/** Each name, at most eight snapshots at a time. */
async function namesOf(page: Page, ids: readonly number[]): Promise<string[]> {
  const out: string[] = [];
  for (let k = 0; k < ids.length; k += 8)
    out.push(...(await Promise.all(ids.slice(k, k + 8).map((i) => nameOf(page, i)))));
  return out;
}

const COMPOSITES = new Set([
  "toolbar",
  "menu",
  "menubar",
  "tablist",
  "tree",
  "grid",
  "listbox",
  "radiogroup",
]);
const HORIZONTAL = new Set(["toolbar", "menubar", "tablist"]);

/** UF-1: axe-core, WCAG 2.2 AA (target-size runs only through wcag22aa); each violation a finding of its element. */
async function axeFindings(page: Page, key: string, excluded: string[]): Promise<Finding[]> {
  const findings: Finding[] = [];
  let axe = new AxeBuilder({ page }).withTags([
    "wcag2a",
    "wcag2aa",
    "wcag21a",
    "wcag21aa",
    "wcag22aa",
  ]);
  for (const x of excluded) axe = axe.exclude(x);
  for (const v of (await axe.analyze()).violations)
    for (const n of v.nodes) {
      const target = n.target.join(" ");
      const el = await page
        .locator(target)
        .first()
        .evaluate((e) => e.closest("[data-el]")?.getAttribute("data-el") ?? "")
        .catch(() => "");
      findings.push({
        check: "UF-1",
        el,
        run: key,
        kind: `axe:${v.id}`,
        measured: 0,
        limit: 1,
        detail: `axe ${v.id} on ${target}`,
      });
    }

  return findings;
}

/**
 * H-7: the pixels behind each text, the texts hidden; a box whose pixels did not change kept its text painted, a box
 * another element covers or an infinite animation crosses is unmeasured with its reason; a text no data-el owns is a
 * finding of its own.
 */
async function textFindings(
  page: Page,
  key: string,
  excluded: string[],
  animated: number[][],
): Promise<Finding[]> {
  const findings: Finding[] = [];
  const shot = () => page.screenshot({ animations: "disabled", caret: "hide", scale: "css" });
  const shown = await shot();
  const texts = await page.evaluate(collectTexts, { excluded, animated });
  const hidden = await shot();
  await page.evaluate(restoreTexts);
  const boxes = texts.map((t) => (t.lineHeight ? fieldTextBox(t.box, t.lineHeight) : t.box));
  const [behind, before] = [await colours(page, hidden, boxes), await colours(page, shown, boxes)];
  texts.forEach((t, k) => {
    if (!t.el) {
      findings.push({
        check: "H-7",
        el: "(no data-el)",
        run: key,
        kind: "no-data-el",
        measured: 0,
        limit: 1,
        detail: `a text no data-el owns: ${t.where}`,
      });
      return;
    }
    const b = behind[k] ?? [];
    const s = new Set((before[k] ?? []).map((c) => (c.r << 16) | (c.g << 8) | c.b));
    const still =
      !t.nonText &&
      b.length > 0 &&
      b.length === s.size &&
      b.every((c) => s.has((c.r << 16) | (c.g << 8) | c.b));
    const [r = 0, g = 0, bl = 0, a = 1] = t.color;
    const unmeasured = t.unmeasured ?? (still ? "its text still painted once hidden" : undefined);
    const f = contrastFinding(
      { ...t, color: { r, g, b: bl, a }, behind: b, ...(unmeasured ? { unmeasured } : {}) },
      key,
    );
    if (f) findings.push(f);
  });
  return findings;
}

/** H-10, arrows: each composite walked once with the arrow keys of its orientation, every item reached. */
async function arrowWalk(page: Page, nodes: Capture["nodes"], key: string): Promise<Finding[]> {
  const findings: Finding[] = [];
  for (const comp of nodes.filter((n) => COMPOSITES.has(n.role))) {
    const res = await page.evaluate(
      async ({ i, horizontal }) => {
        const host = document.querySelector(`[data-ux="${i}"]`);
        if (!host) return null;
        const items = [
          ...host.querySelectorAll<HTMLElement>(
            '[role^="menuitem"], [role=tab], [role=treeitem], [role=option], [role=radio], [role=gridcell], button, input',
          ),
        ].filter(
          (x) =>
            x.getBoundingClientRect().width > 0 &&
            !x.matches(":disabled") &&
            x.closest("[role]") !== null,
        );
        if (items.length < 2) return null;
        const controller = host.id
          ? document.querySelector<HTMLElement>(`[aria-controls="${host.id}"]`)
          : null;
        const first = items[0];
        if (!first) return null;
        (first.tabIndex >= -1 && first.matches("button, input, [tabindex]")
          ? first
          : (controller ?? first)
        ).focus();
        return {
          n: items.length,
          key: horizontal ? "ArrowRight" : "ArrowDown",
          items: items.map((x) => x.getAttribute("data-ux") ?? x.id),
        };
      },
      { i: comp.i, horizontal: HORIZONTAL.has(comp.role) },
    );
    if (!res) continue;
    const reached = new Set<string>();
    const where = () =>
      page.evaluate(() => {
        const a = document.activeElement as HTMLElement | null;
        const desc = a?.getAttribute("aria-activedescendant");
        const e = (desc ? document.getElementById(desc) : a) as HTMLElement | null;
        return e ? (e.getAttribute("data-ux") ?? e.id) : "";
      });
    reached.add(await where());
    for (let k = 0; k < res.n; k++) {
      await page.keyboard.press(res.key);
      reached.add(await where());
    }
    const got = res.items.filter((x) => reached.has(x)).length;
    for (const n of nodes)
      if (res.items.includes(String(n.i)) && reached.has(String(n.i)))
        n.keyboard = `arrows in ${comp.el}`;
    if (got < res.n)
      findings.push({
        check: "H-10",
        el: comp.el,
        run: key,
        kind: "arrows",
        measured: got,
        limit: res.n,
        detail: `focus: the arrow keys reach ${got} of the ${res.n} items of this ${comp.role}`,
      });
  }

  return findings;
}

/**
 * H-10, Tab: from the page start until a stop repeats. Each stop is judged on pixels (UX1-0a review): its region
 * unfocused, taken before the walk with nothing focused, against the same region focused, without the pixels another
 * element took there; then a dialog still open after, and every visible interactive element a Tab stop or an item
 * the arrow walk reached.
 */
async function tabWalk(
  page: Page,
  nodes: Capture["nodes"],
  key: string,
  excluded: string[],
  hosts: string[],
): Promise<{ findings: Finding[]; problems: string[] }> {
  const findings: Finding[] = [];
  const problems: string[] = [];
  const shot = (clip: FocusRegion["clip"]) =>
    page.screenshot({ clip, animations: "disabled", caret: "hide", scale: "css" });
  const overlays = await page.evaluate(
    () =>
      [...document.querySelectorAll("dialog[open], [role=dialog]")].filter(
        (d) => d.getBoundingClientRect().width > 0,
      ).length,
  );
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
  const regions = new Map((await page.evaluate(prepareFocus, { hosts })).map((r) => [r.i, r]));
  const unfocused = new Map<number, Buffer>();
  for (const [i, r] of regions) unfocused.set(i, await shot(r.clip));
  const seen = new Set<number>();
  for (let k = 0; k < 200; k++) {
    await page.keyboard.press("Tab");
    const f = await page.evaluate(focused, excluded);
    if (!f) continue;
    if (f.i >= 0 && seen.has(f.i)) break;
    if (f.i >= 0) seen.add(f.i);
    if (f.excluded) continue;
    const node = nodes.find((n) => n.i === f.i);
    if (node) node.keyboard = "tab";
    const region = regions.get(f.i);
    const before = unfocused.get(f.i);
    if (!node || !region || !before) {
      // A stop that painted nothing when the state was reached (a longer text pushed it out, UX1-0b): focus scrolls
      // its clipping container to show it. Its ring has no unfocused picture to compare; H-21 files the overflow.
      if (await page.evaluate(() => document.activeElement?.hasAttribute("data-ux-off"))) continue;
      problems.push(`${key}: a Tab stop the list did not hold (${f.el || "no data-el"})`);
      continue;
    }
    const after = await shot(region.clip);
    const blank = await page.context().newPage();
    const pairs = await blank.evaluate(changedPairs, {
      a: before.toString("base64"),
      b: after.toString("base64"),
    });
    await blank.close();
    const foreign = new Set(
      await page.evaluate(foreignPixels, { i: f.i, changed: pairs.map(([k = 0]) => k) }),
    );
    // Only the host's box and the band its own focused styles draw around it.
    const ext = await page.evaluate(extentOf, f.i);
    const [bl = 0, bt = 0, br = 0, bb = 0] = region.box;
    const within = (i: number) => {
      const x = i % region.clip.width;
      const y = Math.floor(i / region.clip.width);
      return x + 1 > bl - ext && x < br + ext && y + 1 > bt - ext && y < bb + ext;
    };
    // The ring's band under an overlay the person opened (FOC1r): out of the changed pixels and of the requirement.
    const cover = await page.evaluate(coveredBand, { i: f.i, ext, opened: OPENED });
    const covered = new Set(cover.covered);
    const changed = changedPixels(
      pairs
        .filter(([i = 0]) => within(i) && !covered.has(i))
        .map(([i = 0, x = 0, y = 0]) => [i, rgba(x), rgba(y)] as const),
      foreign,
    );
    const outline = await page.evaluate(outlineOf, f.i);
    const stop = {
      el: f.el,
      visible: f.visible,
      changed,
      w: br - bl,
      h: bb - bt,
      radii: region.radii,
      covered: cover.band > 0 ? cover.covered.length / cover.band : 0,
    };
    findings.push(
      ...focusFindings(stop, key).map((x) =>
        x.kind === "indicator-area" ? { ...x, detail: `${x.detail} (outline ${outline})` } : x,
      ),
    );
  }
  const after = await page.evaluate(
    () =>
      [...document.querySelectorAll("dialog[open], [role=dialog]")].filter(
        (d) => d.getBoundingClientRect().width > 0,
      ).length,
  );
  if (after < overlays)
    problems.push(`${key}: focus: the Tab walk closed a dialog its pattern keeps open (H-10)`);
  // Every visible interactive element is a Tab stop or an item the arrow walk reached.
  for (const n of nodes.filter(
    (x) => x.interactive && x.inView && !x.disabled && x.keyboard === "none",
  ))
    findings.push({
      check: "H-10",
      el: n.el,
      run: key,
      kind: "unreachable",
      measured: 0,
      limit: 1,
      detail: "focus: neither a Tab stop nor reached by the arrow keys",
    });
  return { findings, problems };
}

/** Measures one run on a page already in its state. */
export async function capture(
  page: Page,
  key: string,
  opts: { excluded: string[]; each: Set<string>; hosts: string[] },
): Promise<Capture> {
  const t0 = Date.now();
  const settled = await settle(page);
  const problems = settled.problems.map((p) => `${key}: ${p}`);
  const raw = await page.evaluate(collectNodes, {
    candidates: CANDIDATES,
    excluded: opts.excluded,
    roles: [...ROLES],
  });
  const names = await namesOf(
    page,
    raw.map((n) => n.i),
  );
  const nodes = raw.map((n, k) => ({
    ...n,
    name: names[k] ?? "",
    keyboard: "none",
  }));
  problems.push(...runtimeProblems(nodes, opts.each, key));
  const findings: Finding[] = [];

  findings.push(...(await axeFindings(page, key, opts.excluded)));

  // H-8, H-9, UF-2 on the interactive nodes.
  for (const n of nodes.filter((x) => x.interactive && x.inView)) {
    const c = { ...n, w: n.box.w, h: n.box.h };
    for (const f of [targetFinding(c, key), hitFinding(c, key), ...nameFindings(c, key)])
      if (f) findings.push(f);
  }

  findings.push(
    ...(await textFindings(
      page,
      key,
      opts.excluded,
      settled.infinite.map((a) => a.box),
    )),
  );
  findings.push(...(await arrowWalk(page, nodes, key)));
  const walked = await tabWalk(page, nodes, key, opts.excluded, opts.hosts);
  findings.push(...walked.findings);
  problems.push(...walked.problems);
  await page.evaluate(() => {
    for (const e of document.querySelectorAll("[data-ux]")) e.removeAttribute("data-ux");
    for (const e of document.querySelectorAll("[data-ux-off]")) e.removeAttribute("data-ux-off");
  });
  return {
    nodes,
    findings,
    problems,
    animations: settled.infinite.map((a) => a.name),
    ms: Date.now() - t0,
  };
}

/**
 * H-25 on one field (UX1-0b, Chromium's CDP `Input.imeSetComposition`): with a composition open, Enter and Escape
 * change nothing (the field keeps its focus and its composition, an overlay open stays open). `text` is what is
 * composed: a command's name in the palette, so that an Enter let through would run it. Returns the keys that held
 * and the ones that acted.
 */
export async function compositionKeys(
  page: Page,
  cdp: CDPSession,
  field: Locator,
  overlay?: Locator,
  text = "にほん",
): Promise<{ held: string[]; acted: string[] }> {
  const out = { held: [] as string[], acted: [] as string[] };
  const open = overlay ? await overlay.isVisible() : false;
  for (const key of ["Enter", "Escape"]) {
    // The field gone or hidden (the overlay closed, another opened over it): the key before acted.
    if (!(await field.isVisible()) || (open && overlay && !(await overlay.isVisible()))) {
      out.acted.push(key);
      continue;
    }
    await field.focus();
    await field.fill("");
    await cdp.send("Input.imeSetComposition", {
      text,
      selectionStart: text.length,
      selectionEnd: text.length,
    });
    await page.keyboard.press(key);
    const held =
      (await field.isVisible()) &&
      (await field.evaluate((e) => e === document.activeElement)) &&
      (await field.inputValue()).includes(text) &&
      (!open || (overlay ? await overlay.isVisible() : true));
    (held ? out.held : out.acted).push(key);
    if (await field.isVisible()) await cdp.send("Input.insertText", { text: "" });
  }
  return out;
}
