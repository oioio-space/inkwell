/**
 * The per-element checks of the proof harness (UX1-0a, docs/plans/2026-11-29-ux10-harness.md, rules H-5, H-7…H-10,
 * H-12), as pure functions over what the browser measured: colours, boxes, styles, the colours behind a box. The
 * e2e fixture (frontend/e2e/ux/fixture.ts) measures; these judge. Never imported by the application.
 */

/** A colour as sRGB bytes and an alpha in [0, 1]. */
export interface Rgba {
  r: number;
  g: number;
  b: number;
  a: number;
}

/** A failed measure (H-12): which check, which element, in which run, what was measured against which limit. */
export interface Finding {
  check: string;
  el: string;
  run: string;
  /**
   * What was measured, so one key never mixes two meanings (UX1-0a review): a ratio (`contrast`), a size (`target`), an
   * area in px (`indicator-area`, FOC1r), a count (`arrows`), or a fact with no measure (`unmeasured`, `no-name`, `label-in-name`, `tooltip`,
   * `hidden`, `unreachable`, `axe:<rule>`, `uf2`).
   */
  kind: string;
  measured: number;
  limit: number;
  detail: string;
}

/** The kinds whose value is a measure: a listed value may tighten, never get worse. The others are facts. */
export const MEASURED = new Set([
  "contrast",
  "indicator-area",
  "target",
  "arrows",
  // UX1-0b's measured kinds (H-19..H-21, H-24, H-25): a share or a ratio, lower worse.
  "clipped",
  "overlap",
  "overflow",
  "glyph-clip",
  "line-height",
  "composing",
]);

const lin = (v: number) => {
  const s = v / 255;
  return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
};

/** WCAG relative luminance. */
export const luminance = (c: Rgba) => 0.2126 * lin(c.r) + 0.7152 * lin(c.g) + 0.0722 * lin(c.b);

/** WCAG contrast ratio of two opaque colours. */
export function ratio(x: Rgba, y: Rgba): number {
  const [a, b] = [luminance(x), luminance(y)];
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
}

/** A colour of alpha a drawn over an opaque one. */
export function over(fg: Rgba, bg: Rgba): Rgba {
  const m = (f: number, b: number) => f * fg.a + b * (1 - fg.a);
  return { r: m(fg.r, bg.r), g: m(fg.g, bg.g), b: m(fg.b, bg.b), a: 1 };
}

/**
 * The lowest contrast of a colour drawn over each of the colours behind it (H-7, H-10): the colour composited over
 * each pixel, compared with that pixel. No pixel behind: NaN (« unmeasured »).
 */
export function minContrast(fg: Rgba, behind: readonly Rgba[]): number {
  let min = Number.NaN;
  for (const bg of behind) {
    const r = ratio(over(fg, bg), bg);
    if (!(r >= min)) min = r;
  }
  return min;
}

/** The alpha a text is drawn with: its colour's, times every ancestor's opacity (H-7). */
export function effectiveAlpha(alpha: number, opacities: readonly number[]): number {
  return opacities.reduce((a, o) => a * o, alpha);
}

/** 1.4.3: large text (≥ 24 px, or ≥ 18.66 px at weight ≥ 700) needs 3:1, other text 4.5:1. */
export function textLimit(sizePx: number, weight: number): number {
  return sizePx >= 24 || (sizePx >= 18.66 && weight >= 700) ? 3 : 4.5;
}

/** 1.4.11: icons and control boundaries need 3:1. */
export const NON_TEXT = 3;

/** One text of a run, as the fixture measured it. */
export interface Text {
  el: string;
  color: Rgba;
  opacities: readonly number[];
  sizePx: number;
  weight: number;
  disabled: boolean;
  /** The colours behind its box, read on the screenshot with the text hidden; empty when the box was not covered. */
  behind: readonly Rgba[];
  /** Why its pixels cannot be read (still painted, covered by another element, under an infinite animation). */
  unmeasured?: string;
  /** Not text but an icon or a field border (1.4.11). */
  nonText?: boolean;
}

/**
 * H-7: the minimum contrast over the pixels behind, against 4.5:1 (3:1 large, 3:1 non-text). A disabled control is
 * exempt (WCAG's inactive components): measured, never a finding. Unmeasured is a finding (measured 0).
 */
export function contrastFinding(t: Text, run: string): Finding | undefined {
  if (t.disabled) return undefined;
  const limit = t.nonText ? NON_TEXT : textLimit(t.sizePx, t.weight);
  const fg = { ...t.color, a: effectiveAlpha(t.color.a, t.opacities) };
  const min = t.unmeasured ? Number.NaN : minContrast(fg, t.behind);
  if (Number.isNaN(min))
    return {
      check: "H-7",
      el: t.el,
      run,
      kind: "unmeasured",
      measured: 0,
      limit,
      detail: `contrast unmeasured: ${t.unmeasured ?? "nothing behind"}`,
    };
  if (min >= limit) return undefined;
  return {
    check: "H-7",
    el: t.el,
    run,
    kind: "contrast",
    measured: round(min),
    limit,
    detail: `contrast ${round(min)}:1 < ${limit}:1`,
  };
}

const round = (x: number) => Math.round(x * 100) / 100;

/** Where a target sits, for spec A-7. */
export type Context = "dialog" | "bar" | "other";

/** Spec A-7: 24 px anywhere, 34 px in a bar, 44 px in a dialog. WCAG 2.5.8's spacing exception is not adopted. */
export function targetLimit(ctx: Context): number {
  if (ctx === "dialog") return 44;
  if (ctx === "bar") return 34;
  return 24;
}

/** One interactive element of a run. */
export interface Control {
  el: string;
  role: string;
  w: number;
  h: number;
  ctx: Context;
  /** An `a[href]` inside a sentence: exempt from A-7, as WCAG 2.5.8's inline exception. */
  inlineLink: boolean;
  disabled: boolean;
  /** The accessible name (Playwright's ariaSnapshot). */
  name: string;
  /** The visible text without aria-hidden subtrees and without <kbd>. */
  label: string;
  /** No visible text: its tooltip must begin with its name (the tooltip adds the chord, spec P22). */
  iconOnly: boolean;
  tooltip: string;
  /** UF-2: the centre hits the element or a descendant. */
  hit: boolean;
}

/** H-8: the smaller side of the box against A-7. */
export function targetFinding(c: Control, run: string): Finding | undefined {
  if (c.inlineLink) return undefined;
  const limit = targetLimit(c.ctx);
  const side = Math.min(c.w, c.h);
  if (side >= limit) return undefined;
  return {
    check: "H-8",
    el: c.el,
    run,
    kind: "target",
    measured: round(side),
    limit,
    detail: `target ${round(side)} px < ${limit} px (${c.ctx})`,
  };
}

/** Text prepared for the label-in-name comparison: case-folded, punctuation dropped, spaces collapsed. */
export function prepare(s: string): string {
  return s
    .normalize("NFC")
    .toLocaleLowerCase()
    .replace(/[\p{P}\p{S}]/gu, " ")
    .replace(/\s+/g, " ")
    .trim();
}

/** 2.5.3: the visible label, prepared, starts the name, prepared. */
export function labelInName(label: string, name: string): boolean {
  const l = prepare(label);
  return l === "" || prepare(name).startsWith(l);
}

/** H-9: a name, its visible label in it, an icon-only control's tooltip that begins with its name. */
export function nameFindings(c: Control, run: string): Finding[] {
  const out: Finding[] = [];
  const f = (kind: string, detail: string) =>
    out.push({ check: "H-9", el: c.el, run, kind, measured: 0, limit: 1, detail });
  if (prepare(c.name) === "") f("no-name", "no accessible name");
  else if (!c.iconOnly && !labelInName(c.label, c.name))
    f("label-in-name", `name « ${c.name} » does not start with its label « ${c.label} »`);
  else if (c.iconOnly && c.tooltip && !prepare(c.tooltip).startsWith(prepare(c.name)))
    f("tooltip", `icon-only name « ${c.name} » does not begin its tooltip « ${c.tooltip} »`);
  return out;
}

/** UF-2: the centre of a visible interactive element hits it. */
export function hitFinding(c: Control, run: string): Finding | undefined {
  return c.hit
    ? undefined
    : {
        check: "UF-2",
        el: c.el,
        run,
        kind: "uf2",
        measured: 0,
        limit: 1,
        detail: "its centre hits another element",
      };
}

/**
 * The pixels a focus indicator changes (H-10): the pairs (unfocused, focused) of the host's region whose colour
 * changed, without the pixels another element drew there once focused (a tooltip, the next control's ring).
 * `foreign` holds the indexes of those pixels.
 */
export function changedPixels(
  pairs: readonly (readonly [number, Rgba, Rgba])[],
  foreign: ReadonlySet<number>,
): [Rgba, Rgba][] {
  const out: [Rgba, Rgba][] = [];
  for (const [i, a, b] of pairs) if (!foreign.has(i)) out.push([a, b]);
  return out;
}

/**
 * The area of a 2 CSS px perimeter of a box (H-10, W3C Understanding 2.4.13): 4h + 4w for a rectangle, less
 * (4 − π) r for each corner of radius r (4h + 4w − (16 − 4π)r when the four are equal). A radius never exceeds half
 * a side.
 */
export function requiredArea(w: number, h: number, radii: readonly number[]): number {
  let area = 4 * w + 4 * h;
  for (const r of radii) area -= (4 - Math.PI) * Math.min(Math.max(r, 0), w / 2, h / 2);
  return area;
}

/**
 * 2.4.13's measure, adopted for H-10: the pixels focus changes by at least 3:1 between the same pixel unfocused and
 * focused. A pixel under 3:1 (the anti-aliasing of an edge, W3C's Note 3, or a part of the indicator under 3:1)
 * neither counts nor fails.
 */
export function strongPixels(changed: readonly (readonly [Rgba, Rgba])[]): number {
  let strong = 0;
  for (const [a, b] of changed) if (ratio(a, b) >= NON_TEXT) strong++;
  return strong;
}

/** One Tab stop as the walk met it. */
export interface Stop {
  el: string;
  /** 2.4.11: centre inside the window and hitting the element (an overlay the person opened aside). */
  visible: boolean;
  /** The pixels focus changed in the host's region, unfocused then focused, other elements' and covered ones left out. */
  changed: readonly (readonly [Rgba, Rgba])[];
  /** The host's box, in px. */
  w: number;
  h: number;
  /** Its computed corner radii in px (top left, top right, bottom right, bottom left). */
  radii: readonly number[];
  /** The share of the ring's band under an overlay the person opened (a menu, a dialog), in [0, 1]. */
  covered: number;
}

/**
 * H-10: the pixels changed by 3:1 cover at least the area of a 2 px perimeter (outline, shadow, background alike),
 * less the share an opened overlay covers (its pixels cannot change: they leave both sides), and the stop is not
 * hidden. A shortfall is an area in px (`indicator-area`), never a ratio.
 */
export function focusFindings(s: Stop, run: string): Finding[] {
  const out: Finding[] = [];
  if (!s.visible)
    out.push({
      check: "H-10",
      el: s.el,
      run,
      kind: "hidden",
      measured: 0,
      limit: 1,
      detail: "focus stop hidden (2.4.11)",
    });
  const need = round(requiredArea(s.w, s.h, s.radii) * (1 - s.covered));
  const strong = strongPixels(s.changed);
  if (strong < need)
    out.push({
      check: "H-10",
      el: s.el,
      run,
      kind: "indicator-area",
      measured: strong,
      limit: need,
      detail: `focus: the indicator changes ${strong} px by 3:1 < ${need} px, the area of a 2 px perimeter`,
    });
  return out;
}

/** Whether two boxes `[left, top, right, bottom]` overlap (H-15: a text under an infinite animation). */
export function intersects(a: readonly number[], b: readonly number[]): boolean {
  const [al = 0, at = 0, ar = 0, ab = 0] = a;
  const [bl = 0, bt = 0, br = 0, bb = 0] = b;
  return al < br && bl < ar && at < bb && bt < ab;
}

/**
 * H-7 (FOC1s): the pixels behind a single-line field's text (its value or placeholder) are those of its line box,
 * `lineHeight` tall and centred in the content box `[l, t, r, b]`, not the whole content box: a field's own inset
 * focus ring or rounded edge above and below the line is not behind its text.
 */
export function fieldTextBox(box: readonly number[], lineHeight: number): number[] {
  const [l = 0, t = 0, r = 0, b = 0] = box;
  const mid = (t + b) / 2;
  const top = Math.max(t, Math.floor(mid - lineHeight / 2));
  const bottom = Math.min(b, Math.ceil(mid + lineHeight / 2));
  return [l, top, r, bottom];
}

/** One accessible node of a run (H-5). */
export interface Node {
  el: string;
  role: string;
  /** Where it is, for the message: tag, class, text. */
  where?: string;
}

/** A runtime `data-el`: a literal, or a value built from a location and a command id. */
export const RUNTIME_EL = /^[a-z][a-z0-9/-]*(\.[a-z0-9/-]+)+$/;

/** H-5: a node without data-el, a malformed one, one met twice in a run unless its literal site is in an `{#each}`. */
export function runtimeProblems(
  nodes: readonly Node[],
  eachLiterals: ReadonlySet<string>,
  run: string,
): string[] {
  const bad: string[] = [];
  const seen = new Set<string>();
  for (const n of nodes) {
    if (!n.el) {
      bad.push(`${run}: a ${n.role} without data-el${n.where ? ` (${n.where})` : ""}`);
      continue;
    }
    if (!RUNTIME_EL.test(n.el)) bad.push(`${run}: data-el « ${n.el} » malformed`);
    if (seen.has(n.el) && !eachLiterals.has(n.el))
      bad.push(`${run}: data-el « ${n.el} » twice outside a list`);
    seen.add(n.el);
  }
  return bad;
}

/** One accepted finding of docs/ux/elements/findings.json: per check, element and kind, its value per run. */
export interface Listed {
  check: string;
  el: string;
  kind: string;
  block: string;
  limit: number;
  runs: Readonly<Record<string, number>>;
  cause?: string;
  /** Who filed it, when: a defect enters the list only by hand (« 2026-11-29 UX1-1 … »). */
  filed?: string;
}

/** The engine of a run (`state/theme/width/engine`, and `/platform` in findings.json). */
export const engineOf = (run: string) => run.split("/")[3] ?? "";

/** The platform of a finding's run (`state/theme/width/engine/platform`, FOC1s); empty for a 4-part key. */
export const platformOfRun = (run: string) => run.split("/")[4] ?? "";

/** The locale of a finding's run (UX1-0b, H-16): its sixth part; empty for fr, whose runs keep five. */
export const localeOfRun = (run: string) => run.split("/")[5] ?? "";

/**
 * Where the browser that measures runs (FOC1s): fonts, anti-aliasing and sub-pixel layout differ from one to another,
 * so a pixel measure is exact only where it was recorded. Stated sources, in order: GitHub Actions' runner variables
 * (`GITHUB_ACTIONS`, `ImageOS`, documented for every hosted runner), then the Playwright container that
 * `mise run e2e:webkit` starts (it sets `INKWELL_E2E_WS`), then the host's OS.
 */
export function platformOf(env: Readonly<Record<string, string | undefined>>, os: string): string {
  if (env.GITHUB_ACTIONS === "true") return `gh-${env.ImageOS ?? "unknown"}`;
  if (env.INKWELL_E2E_WS) return "pw-container";
  return `${os}-host`;
}

/**
 * The platform on which each engine's findings are recorded (FOC1s): Chromium on the developer's Linux host, WebKit
 * in the Playwright container (Playwright's WebKit does not run on Fedora). Only there are values exact.
 */
export const RECORDED_PLATFORM: Readonly<Record<string, string>> = {
  chromium: "linux-host",
  webkit: "pw-container",
};

/**
 * The resolution of a measure (FOC1s): two values closer than it are the same. A ratio or a size keeps 0.02 (two
 * decimals, as recorded). `indicator-area` is a count of whole pixels, the same in repeated runs on one platform:
 * its resolution is 1 px, so a change of one pixel is a change, and nothing coarser lets a ring shrink unseen.
 */
export const RESOLUTION: Readonly<Record<string, number>> = { "indicator-area": 1 };
const tolerance = (kind: string) => (RESOLUTION[kind] ?? 0.02) / 2;

const keyOf = (check: string, el: string, kind: string, run: string) =>
  `${check}|${el}|${kind}|${run}`;

/** The worst value of each key a run measured. */
function worst(found: readonly Finding[]): Map<string, Finding> {
  const got = new Map<string, Finding>();
  for (const f of found) {
    const key = keyOf(f.check, f.el, f.kind, f.run);
    const old = got.get(key);
    if (!old || f.measured < old.measured) got.set(key, f);
  }
  return got;
}

/**
 * H-12, in E1: per check, element, kind and run, a finding not listed fails, a listed one no longer found fails, a
 * measure that got worse fails, and one that got better fails too until the list is tightened (it only shrinks).
 * Only the runs of the engines measured are compared (WebKit's run does not judge Chromium's entries). With a
 * `platform` (FOC1s): values compare only on the engine's recording platform; elsewhere (CI's runner) only the facts
 * {check, el, kind} do: a new fact fails, a value or a vanished fact does not (the recording platform shrinks the
 * list).
 */
export function compareFindings(
  found: readonly Finding[],
  listed: readonly Listed[],
  engines: ReadonlySet<string>,
  platform?: string,
  // UX1-0b H-26: the runs this E walks; every run when absent. Entries of other runs are not this E's to judge.
  scope: (run: string) => boolean = () => true,
): string[] {
  const bad: string[] = [];
  const exact = (engine: string) =>
    platform === undefined || RECORDED_PLATFORM[engine] === platform;
  // A locale run's fact carries its locale (UX1-0b, H-26): one locale's fact hides no other's.
  const fact = (f: { check: string; el: string; kind: string; run: string }, engine: string) =>
    `${f.check}|${f.el}|${f.kind}|${engine}|${localeOfRun(f.run)}`;
  const want = new Map<string, number>();
  const facts = new Set<string>();
  for (const l of listed)
    for (const [run, v] of Object.entries(l.runs)) {
      const engine = engineOf(run);
      if (!engines.has(engine) || !scope(run)) continue;
      if (!exact(engine)) facts.add(fact({ ...l, run }, engine));
      else if (platform === undefined || platformOfRun(run) === platform)
        want.set(keyOf(l.check, l.el, l.kind, run), v);
    }
  const got = worst(found);
  for (const [key, f] of got) {
    if (!exact(engineOf(f.run))) {
      if (!facts.has(fact(f, engineOf(f.run))))
        bad.push(
          `new finding ${f.check} ${f.el} (${f.kind}) on ${platform} in ${f.run} (measured ${f.measured}): ${f.detail}`,
        );
      got.delete(key);
      continue;
    }
    const v = want.get(key);
    const tol = tolerance(f.kind);
    if (v === undefined)
      bad.push(`new finding ${f.check} ${f.el} (${f.kind}) in ${f.run}: ${f.detail}`);
    else if (MEASURED.has(f.kind) && f.measured < v - tol)
      bad.push(
        `finding ${f.check} ${f.el} (${f.kind}) in ${f.run} got worse: ${f.measured} < ${v} (${f.detail})`,
      );
    else if (MEASURED.has(f.kind) && f.measured > v + tol)
      bad.push(
        `finding ${f.check} ${f.el} (${f.kind}) in ${f.run} improved: ${f.measured} > ${v}, tighten the list`,
      );
  }
  for (const key of want.keys())
    if (!got.has(key))
      bad.push(`listed finding ${key.replaceAll("|", " ")} no longer found: remove it`);
  return bad;
}

/**
 * The list INKWELL_UX_UPDATE may write (H-12, UX1-0a review): only shrunk and tightened, never grown. Entries the
 * run no longer finds lose their runs (and go when none is left); a better measure replaces the listed one; a new
 * finding is never written, it is returned to be filed by hand with its block. `rebaseline` (UX1-0b2, the user's
 * decision of 2026-12-01: once, for a design change that moves every measure) writes the measure even when lower;
 * check 8 then accepts it only for the content docs/ux/elements/rebaselines.toml lists.
 */
export function shrinkList(
  listed: readonly Listed[],
  found: readonly Finding[],
  engines: ReadonlySet<string>,
  // UX1-0b H-26: the runs this E walks; every run when absent. The others are kept as they are.
  scope: (run: string) => boolean = () => true,
  rebaseline = false,
): { list: Listed[]; unfiled: Finding[] } {
  const got = worst(found);
  const list: Listed[] = [];
  const known = new Set<string>();
  for (const l of listed) {
    const runs: Record<string, number> = {};
    for (const [run, v] of Object.entries(l.runs)) {
      const key = keyOf(l.check, l.el, l.kind, run);
      known.add(key);
      if (!engines.has(engineOf(run)) || !scope(run)) runs[run] = v;
      else {
        const f = got.get(key);
        if (f)
          runs[run] = MEASURED.has(l.kind)
            ? rebaseline
              ? f.measured
              : Math.max(v, f.measured)
            : v;
      }
    }
    if (Object.keys(runs).length > 0) list.push({ ...l, runs });
  }
  const unfiled = [...got].filter(([key]) => !known.has(key)).map(([, f]) => f);
  return { list, unfiled };
}
