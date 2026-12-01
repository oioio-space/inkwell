/**
 * UX1-0b, rules H-19 to H-24 (docs/plans/2026-11-29-ux10b-i18n-checks.md): the checks of the locale runs, pure, over
 * records the page collects. A measure is kept to two decimals, as findings.json records it.
 */
import type { Finding } from "./checks";
import { unpseudo } from "./pseudo";

/** A box: left, top, right, bottom, in CSS px of the viewport. */
export type Box = readonly [number, number, number, number];

/** A text-bearing element (H-19). */
export interface TextRecord {
  el: string;
  text: string;
  /** Overflow not visible in x, in y. */
  hides: readonly [boolean, boolean];
  client: readonly [number, number];
  scroll: readonly [number, number];
  /** `text-overflow: ellipsis` in effect. */
  ellipsis: boolean;
  /** One-line user content (a fixture value, IL-2). */
  user: boolean;
  tooltip?: string;
  name?: string;
}

/** A `data-el` box (H-20, H-21, H-23). */
export interface ElBox {
  el: string;
  parent: string;
  box: Box;
  /** Inside a bar: header, footer, [role=toolbar]. */
  bar: boolean;
  /** The box of the nearest ancestor that scrolls it, if any. */
  scroller?: Box;
}

/** A text node or attribute read under PL-1 (H-22). */
export interface Marked {
  el: string;
  where: "text" | "aria-label" | "title" | "placeholder" | "alt" | "name";
  text: string;
}

/** A text's ink and line boxes (H-24). */
export interface Ink {
  el: string;
  /** Ink top and bottom (canvas `actualBoundingBoxAscent/Descent` around the baseline). */
  ink: readonly [number, number];
  /** Top and bottom of its nearest clipping ancestor. */
  clip: readonly [number, number];
  lines: number;
  lineHeight: number;
  fontSize: number;
}

const round = (v: number) => Math.round(v * 100) / 100;
const fact = (check: string, el: string, run: string, kind: string, detail: string): Finding => ({
  check,
  el,
  run,
  kind,
  measured: 0,
  limit: 1,
  detail,
});
const measure = (
  check: string,
  el: string,
  run: string,
  kind: string,
  measured: number,
  limit: number,
  detail: string,
): Finding => ({ check, el, run, kind, measured: round(measured), limit, detail });

/** H-19: clipped (its overflow hidden and its content larger by more than 1 px), or truncated by an ellipsis. */
export function clipFindings(t: TextRecord, run: string): Finding[] {
  const over = [0, 1].map((a) =>
    t.hides[a] ? (t.scroll[a] ?? 0) - (t.client[a] ?? 0) > 1 : false,
  );
  if (t.ellipsis && over[0]) {
    // IL-2: only one-line user content may end in an ellipsis, its whole text in its tooltip and its name.
    const whole = (s?: string) => !!s?.includes(t.text);
    return t.user && whole(t.tooltip) && whole(t.name)
      ? []
      : [fact("H-19", t.el, run, "truncated", `« ${t.text} » ends in an ellipsis`)];
  }
  const ratios = [0, 1].filter((a) => over[a]).map((a) => (t.client[a] ?? 0) / (t.scroll[a] || 1));
  if (ratios.length === 0) return [];
  const worst = Math.min(...ratios);
  return [
    measure(
      "H-19",
      t.el,
      run,
      "clipped",
      worst,
      1,
      `« ${t.text} » shows ${round(worst)} of itself`,
    ),
  ];
}

const area = (b: Box) => Math.max(0, b[2] - b[0]) * Math.max(0, b[3] - b[1]);

/** H-20: two `data-el` siblings of a bar whose boxes intersect by more than 1 px in both axes. */
export function overlapFindings(boxes: readonly ElBox[], run: string): Finding[] {
  const out: Finding[] = [];
  const bar = boxes.filter((b) => b.bar);
  for (let i = 0; i < bar.length; i++)
    for (let j = i + 1; j < bar.length; j++) {
      const [a, b] = [bar[i] as ElBox, bar[j] as ElBox];
      if (a.parent !== b.parent) continue;
      const w = Math.min(a.box[2], b.box[2]) - Math.max(a.box[0], b.box[0]);
      const h = Math.min(a.box[3], b.box[3]) - Math.max(a.box[1], b.box[1]);
      if (w <= 1 || h <= 1) continue;
      const share = 1 - (w * h) / Math.max(1, Math.min(area(a.box), area(b.box)));
      out.push(
        measure(
          "H-20",
          b.el,
          run,
          "overlap",
          share,
          1,
          `overlaps ${a.el} by ${round(w)} × ${round(h)} px`,
        ),
      );
    }
  return out;
}

/** H-21: a visible box not inside the window horizontally, unless an ancestor inside the window scrolls it. */
export function overflowFindings(boxes: readonly ElBox[], width: number, run: string): Finding[] {
  const inside = (b: Box) => b[0] >= -1 && b[2] <= width + 1;
  return boxes
    .filter((b) => b.box[2] > b.box[0] && !inside(b.box) && !(b.scroller && inside(b.scroller)))
    .map((b) => {
      const w = b.box[2] - b.box[0];
      const share = Math.max(0, Math.min(b.box[2], width) - Math.max(b.box[0], 0)) / w;
      return measure(
        "H-21",
        b.el,
        run,
        "overflow",
        share,
        1,
        `spans ${round(b.box[0])}–${round(b.box[2])} px in ${width}`,
      );
    });
}

const LONE = /[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/;
/**
 * A text split at its top-level markers: even parts are outside every ⁅…⁆, odd parts each one message (nested ones
 * kept inside: a message whose placeholder holds another message, « ⁅⁅Typst⁆ formatting⁆ », is composition, not a
 * cut); `paired` when the markers pair up.
 */
function split(s: string): { parts: string[]; paired: boolean } {
  const parts = [""];
  let depth = 0;
  for (const c of s) {
    if (c === "⁅" && depth++ === 0) parts.push("");
    else if (c === "⁆" && depth === 0) return { parts, paired: false };
    else if (c === "⁆" && --depth === 0) parts.push("");
    else parts[parts.length - 1] += c;
  }
  return { parts, paired: depth === 0 };
}

/**
 * H-22 under PL-1: a text or attribute holding a letter outside ⁅…⁆ is unmarked (hard-coded) unless that text is a
 * fixture value, whole; ⁆…⁅ in one node is concat; an unbalanced marker, a leading combining mark or a lone
 * surrogate is cut. Letter-free text (digits, signs) is formatting, not a message.
 */
export function markerFindings(
  texts: readonly Marked[],
  fixture: ReadonlySet<string>,
  run: string,
): Finding[] {
  const out: Finding[] = [];
  for (const t of texts) {
    const where = t.where === "text" ? "" : ` (${t.where})`;
    const { parts, paired } = split(t.text);
    if (!paired || /(^|⁅)\p{M}/u.test(t.text) || LONE.test(t.text)) {
      out.push(fact("H-22", t.el, run, "cut", `« ${t.text} »${where} is cut`));
      continue;
    }
    // Two messages side by side at depth 0 (⁆…⁅): the text was assembled from pieces, each named in English by
    // inverting PL-1 (n top-level messages give 2n + 1 parts).
    const messages = parts.filter((_, i) => i % 2 === 1);
    if (messages.length > 1)
      out.push(
        fact(
          "H-22",
          t.el,
          run,
          "concat",
          `${messages.map((m) => `« ${unpseudo(m)} »`).join(" + ")}${where}: several messages in one text`,
        ),
      );
    const outside = parts
      .filter((_, i) => i % 2 === 0)
      .map((s) => s.trim())
      .filter((s) => /\p{L}/u.test(s) && !fixture.has(s));
    if (outside.length > 0)
      out.push(
        fact("H-22", t.el, run, "unmarked", `« ${outside.join(" … ")} »${where} is no message`),
      );
  }
  return out;
}

/** Boxes keyed by `data-el`, a repeated one by its order. */
const keyed = (boxes: readonly ElBox[]) => {
  const seen = new Map<string, number>();
  return new Map(
    boxes.map((b) => {
      const n = seen.get(b.el) ?? 0;
      seen.set(b.el, n + 1);
      return [`${b.el}#${n}`, b] as const;
    }),
  );
};

/** H-23: the boxes both runs hold, by `data-el` (the mirror's guard asks for at least one). */
export const mirrorPairs = (rtl: readonly ElBox[], ltr: readonly ElBox[]): number => {
  const l = keyed(ltr);
  return [...keyed(rtl).keys()].filter((k) => l.has(k)).length;
};

/** H-23: each box of the rtl run is its ltr twin's mirror within 1 px: left_rtl = W − right_ltr. */
export function mirrorFindings(
  rtl: readonly ElBox[],
  ltr: readonly ElBox[],
  width: number,
  run: string,
): Finding[] {
  const l = keyed(ltr);
  const out: Finding[] = [];
  for (const [k, r] of keyed(rtl)) {
    const t = l.get(k);
    if (!t) continue;
    const off = Math.max(
      Math.abs(r.box[0] - (width - t.box[2])),
      Math.abs(r.box[2] - (width - t.box[0])),
    );
    if (off > 1) out.push(fact("H-23", r.el, run, "mirror", `off its mirror by ${round(off)} px`));
  }
  return out;
}

/** H-24: ink outside the nearest clipping box by more than 1 px; wrapped text under 1.45 × its font size. */
export function inkFindings(texts: readonly Ink[], run: string): Finding[] {
  const out: Finding[] = [];
  for (const t of texts) {
    const [top, bottom] = t.ink;
    const cut = Math.max(0, t.clip[0] - top) + Math.max(0, bottom - t.clip[1]);
    if (cut > 1 && bottom > top)
      out.push(
        measure(
          "H-24",
          t.el,
          run,
          "glyph-clip",
          1 - cut / (bottom - top),
          1,
          `${round(cut)} px of ink clipped`,
        ),
      );
    const ratio = t.lineHeight / t.fontSize;
    if (t.lines > 1 && ratio < 1.45 - 0.005)
      out.push(
        measure(
          "H-24",
          t.el,
          run,
          "line-height",
          ratio,
          1.45,
          `wraps at ${round(ratio)} × its font size`,
        ),
      );
  }
  return out;
}
