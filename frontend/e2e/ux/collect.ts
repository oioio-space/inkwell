/**
 * What the proof harness reads in the page (UX1-0a, docs/plans/2026-11-29-ux10-harness.md, H-5, H-7…H-11): each
 * function runs inside the page through `page.evaluate`, so it is self-contained (no import, no closure). The
 * checks that judge these measures are frontend/src/ux/checks.ts.
 */

/** The selector of what may be interactive or announcing (H-5); `collectNodes` keeps the ones that are. */
export const CANDIDATES =
  "button, a[href], input, select, textarea, dialog, details, summary, header, footer, nav, main, aside, form, section, [role], [tabindex], [contenteditable], [popover], [aria-live]";

export interface RawNode {
  /** Index in this collection (`data-ux` on the element until the run ends). */
  i: number;
  el: string;
  role: string;
  interactive: boolean;
  box: { x: number; y: number; w: number; h: number };
  ctx: "dialog" | "bar" | "other";
  inlineLink: boolean;
  disabled: boolean;
  label: string;
  iconOnly: boolean;
  tooltip: string;
  hit: boolean;
  inView: boolean;
  cmd: string;
  stateOf: string;
  where: string;
}

/** The interactive and announcing nodes of the page, outside the excluded containers, visible (H-5, H-8, H-9, UF-2). */
export function collectNodes(args: {
  candidates: string;
  excluded: string[];
  roles: string[];
}): RawNode[] {
  const roles = new Set(args.roles);
  const tags = new Set(["button", "input", "select", "textarea", "dialog", "details", "summary"]);
  const landmarks = new Set(["header", "footer", "nav", "main", "aside", "form", "section"]);
  const widget = new Set([
    "button",
    "link",
    "menuitem",
    "menuitemcheckbox",
    "menuitemradio",
    "tab",
    "switch",
    "checkbox",
    "radio",
    "option",
    "treeitem",
    "slider",
    "combobox",
    "gridcell",
    "textbox",
  ]);
  const implicit: Record<string, string> = {
    button: "button",
    a: "link",
    input: "textbox",
    select: "combobox",
    textarea: "textbox",
    dialog: "dialog",
    summary: "button",
    header: "banner",
    footer: "contentinfo",
    nav: "navigation",
    main: "main",
    aside: "complementary",
    form: "form",
    section: "region",
  };
  const excluded = args.excluded.join(",");
  // An open modal dialog makes the rest of the page inert: out of the accessibility tree, out of the walk.
  const modal = document.querySelector("dialog:modal");
  const OVERLAY = "dialog[open], [role=dialog], [role=menu], [role=listbox], [popover]";
  /** The part of an element's box that is painted: cut by every ancestor that clips its overflow, and the window. */
  const shown = (e: Element) => {
    const r = e.getBoundingClientRect();
    let [l, t, rr, b] = [
      Math.max(0, r.left),
      Math.max(0, r.top),
      Math.min(innerWidth, r.right),
      Math.min(innerHeight, r.bottom),
    ];
    for (let a = e.parentElement; a; a = a.parentElement) {
      const st = getComputedStyle(a);
      if (st.overflowX === "visible" && st.overflowY === "visible") continue;
      const q = a.getBoundingClientRect();
      [l, t, rr, b] = [
        Math.max(l, q.left),
        Math.max(t, q.top),
        Math.min(rr, q.right),
        Math.min(b, q.bottom),
      ];
    }
    return { l, t, r: rr, b, w: rr - l, h: b - t };
  };
  const out: RawNode[] = [];
  for (const e of document.querySelectorAll<HTMLElement>(args.candidates)) {
    const tag = e.tagName.toLowerCase();
    const explicit = e.getAttribute("role") ?? "";
    const listed =
      tags.has(tag) ||
      landmarks.has(tag) ||
      (tag === "a" && e.hasAttribute("href")) ||
      roles.has(explicit) ||
      e.hasAttribute("tabindex") ||
      e.hasAttribute("contenteditable") ||
      e.hasAttribute("popover") ||
      e.hasAttribute("aria-live");
    if (!listed || (excluded && e.closest(excluded))) continue;
    if (e.closest("[aria-hidden=true], [inert]") || (modal && !modal.contains(e))) continue;
    const r = e.getBoundingClientRect();
    const s = getComputedStyle(e);
    const v = shown(e);
    if (
      r.width < 1 ||
      r.height < 1 ||
      v.w < 1 ||
      v.h < 1 ||
      s.visibility === "hidden" ||
      s.display === "none"
    ) {
      // Laid out but painting nothing in the state as reached (outside the window or a clipping box): focus may
      // scroll it in later, the Tab walk then knows it was out of view (UX1-0b; H-21 measures the overflow).
      if (r.width >= 1 && r.height >= 1 && s.visibility !== "hidden")
        e.setAttribute("data-ux-off", "");
      continue;
    }
    const role =
      explicit ||
      (tag === "input" && e.getAttribute("type") === "checkbox" ? "checkbox" : implicit[tag]) ||
      tag;
    const tabindex = e.getAttribute("tabindex");
    const interactive =
      widget.has(role) || (tabindex !== null && Number(tabindex) >= 0) || e.isContentEditable;
    // The centre of its painted part; a hit on an overlay the person opened (a menu, a dialog) is no defect.
    const cx = v.l + v.w / 2;
    const cy = v.t + v.h / 2;
    const inView = v.w >= 1 && v.h >= 1;
    const at = inView ? document.elementFromPoint(cx, cy) : null;
    const layer = at?.closest(OVERLAY);
    const hit =
      !inView || (!!at && (at === e || e.contains(at) || (!!layer && !layer.contains(e))));
    const near = e.closest(
      "dialog, [role=dialog], [role=alertdialog], [role=menu], [role=listbox], [popover], header, footer, [role=toolbar]",
    );
    const ctx = !near
      ? "other"
      : near.matches("dialog, [role=dialog], [role=alertdialog]")
        ? "dialog"
        : near.matches("header, footer, [role=toolbar]")
          ? "bar"
          : "other";
    const clone = e.cloneNode(true) as HTMLElement;
    for (const x of clone.querySelectorAll("[aria-hidden=true], kbd, [role=tooltip]")) x.remove();
    const label = (clone.textContent ?? "").replace(/\s+/g, " ").trim();
    const described = e
      .getAttribute("aria-describedby")
      ?.split(/\s+/)
      .map((id) => document.getElementById(id)?.textContent ?? "")
      .join(" ");
    const block = (x: Element | null): Element | null =>
      x && getComputedStyle(x).display.startsWith("inline") ? block(x.parentElement) : x;
    const para = tag === "a" ? block(e.parentElement) : null;
    e.setAttribute("data-ux", String(out.length));
    out.push({
      i: out.length,
      el: e.getAttribute("data-el") ?? "",
      role,
      interactive,
      box: { x: r.left, y: r.top, w: r.width, h: r.height },
      ctx,
      inlineLink:
        !!para && (para.textContent ?? "").trim().length > (e.textContent ?? "").trim().length,
      disabled: e.matches(":disabled") || e.getAttribute("aria-disabled") === "true",
      label,
      iconOnly: label === "" && !!e.querySelector("svg, img"),
      tooltip: (e.getAttribute("title") ?? described ?? "").replace(/\s+/g, " ").trim(),
      hit,
      inView,
      cmd: e.getAttribute("data-cmd") ?? "",
      stateOf: e.getAttribute("data-state-of") ?? "",
      where: `${tag}.${e.className}: ${(e.textContent ?? "").trim().slice(0, 30)}`,
    });
  }
  return out;
}

export interface RawText {
  /** The data-el of the element that owns it; empty for a text no data-el owns (a finding, never skipped). */
  el: string;
  /** Where it is, for a text no data-el owns. */
  where: string;
  /** `[l, t, r, b]`, or a band `[outer…, inner…]` (a field's border against what is next to it). */
  box: number[];
  color: number[];
  opacities: number[];
  sizePx: number;
  weight: number;
  disabled: boolean;
  nonText: boolean;
  /** Why its pixels cannot be read: covered by another element, under an infinite animation. */
  unmeasured?: string;
  /** A single-line field's text: its line height, the box being the content box (FOC1s, `fieldTextBox`). */
  lineHeight?: number;
}

/**
 * Every chrome text with the element that owns it (H-7): text nodes, input values and placeholders, `::before` and
 * `::after` text, icons of icon-only controls and the borders of fields (1.4.11); a text another element covers is
 * unmeasured with its reason. Then every text is made transparent by a constructable stylesheet (the CSP refuses an
 * injected <style>, not this; no inline value is touched), which `restoreTexts` removes.
 */
export function collectTexts(args: { excluded: string[]; animated: number[][] }): RawText[] {
  const excluded = args.excluded.join(",");
  const c = document.createElement("canvas").getContext("2d") as CanvasRenderingContext2D;
  const rgba = (css: string) => {
    c.clearRect(0, 0, 1, 1);
    c.fillStyle = "#000";
    c.fillStyle = css;
    c.fillRect(0, 0, 1, 1);
    const d = c.getImageData(0, 0, 1, 1).data;
    return [d[0] ?? 0, d[1] ?? 0, d[2] ?? 0, (d[3] ?? 0) / 255];
  };
  const opacities = (e: Element) => {
    const out: number[] = [];
    for (let a: Element | null = e; a; a = a.parentElement)
      out.push(Number(getComputedStyle(a).opacity));
    return out;
  };
  const inset = (r: DOMRect, p: DOMRect) => [
    Math.ceil(Math.max(r.left, p.left)) + 1,
    Math.ceil(Math.max(r.top, p.top)) + 1,
    Math.floor(Math.min(r.right, p.right)) - 1,
    Math.floor(Math.min(r.bottom, p.bottom)) - 1,
  ];
  const visible = (r: DOMRect) =>
    r.width >= 1 &&
    r.height >= 1 &&
    r.right > 0 &&
    r.bottom > 0 &&
    r.left < innerWidth &&
    r.top < innerHeight;
  const modal = document.querySelector("dialog:modal");
  /** A box cut by every ancestor that clips its overflow, from element e up. */
  const clipped = (box: number[], e: Element) => {
    let [l = 0, t = 0, r = 0, b = 0] = box;
    for (let a: Element | null = e; a; a = a.parentElement) {
      const st = getComputedStyle(a);
      if (st.overflowX === "visible" && st.overflowY === "visible") continue;
      const q = a.getBoundingClientRect();
      [l, t, r, b] = [
        Math.max(l, q.left),
        Math.max(t, q.top),
        Math.min(r, q.right),
        Math.min(b, q.bottom),
      ];
    }
    return [Math.ceil(l), Math.ceil(t), Math.floor(r), Math.floor(b)];
  };
  const big = (b: number[]) => (b[2] ?? 0) - (b[0] ?? 0) >= 1 && (b[3] ?? 0) - (b[1] ?? 0) >= 1;
  const skip = (e: Element) =>
    (excluded && e.closest(excluded)) ||
    e.closest("[aria-hidden=true], [inert]") ||
    (modal && !modal.contains(e));
  const label = (e: Element | null) =>
    e?.closest("[data-el]")?.getAttribute("data-el") ?? e?.tagName.toLowerCase() ?? "";
  /** The element drawn over a box, if any: its centre and four inner corners must hit e or what e contains. */
  const OVERLAY =
    "dialog[open], [role=dialog], [role=menu], [role=listbox], [popover]:popover-open";
  /** Whether an element paints where it is hit: a background, an image, a graphic, a field, or its own text. */
  const paints = (top: Element, x: number, y: number): boolean => {
    if (top.closest("svg") || /^(IMG|CANVAS|VIDEO|INPUT|TEXTAREA|SELECT)$/.test(top.tagName))
      return true;
    const st = getComputedStyle(top);
    if (st.backgroundImage !== "none" || (rgba(st.backgroundColor)[3] ?? 0) > 0) return true;
    // Its own text, where that text is drawn (a transparent hit area holding a label covers only the label).
    return [...top.childNodes].some((n) => {
      if (n.nodeType !== Node.TEXT_NODE || !(n.textContent ?? "").trim()) return false;
      const range = document.createRange();
      range.selectNodeContents(n);
      return [...range.getClientRects()].some(
        (q) => x >= q.left && x <= q.right && y >= q.top && y <= q.bottom,
      );
    });
  };
  const cover = (box: number[], e: Element): string | undefined => {
    const [l = 0, t = 0, r = 0, b = 0] = box;
    const pts = [
      [(l + r) / 2, (t + b) / 2],
      [l + 1, t + 1],
      [r - 1, t + 1],
      [l + 1, b - 1],
      [r - 1, b - 1],
    ];
    for (const [x = 0, y = 0] of pts) {
      const top = document.elementFromPoint(x, y);
      if (!top || top === e || e.contains(top) || top.contains(e)) continue;
      // An overlay the person opened (a menu, a dialog) hides it for now: not a text of this run.
      const layer = top.closest(OVERLAY);
      if (layer && !layer.contains(e)) return "overlay";
      // Only an element that paints there covers it: a transparent hit area over a row does not.
      if (paints(top, x, y)) return `covered by ${label(top)}`;
    }
    return undefined;
  };
  const overlaps = (a: number[], b: number[]) =>
    (a[0] ?? 0) < (b[2] ?? 0) &&
    (b[0] ?? 0) < (a[2] ?? 0) &&
    (a[1] ?? 0) < (b[3] ?? 0) &&
    (b[1] ?? 0) < (a[3] ?? 0);
  const why = (box: number[], e: Element) =>
    cover(box, e) ??
    (args.animated.some((a) => overlaps(a, box)) ? "under an infinite animation" : undefined);
  const out: RawText[] = [];
  const push = (
    e: Element,
    box: number[],
    color: string,
    s: CSSStyleDeclaration,
    nonText = false,
    lineHeight?: number,
  ) => {
    if (!big(box)) return;
    const reason = why(box, e);
    if (reason === "overlay") return;
    out.push({
      el: e.closest("[data-el]")?.getAttribute("data-el") ?? "",
      where: `${e.tagName.toLowerCase()}.${e.getAttribute("class") ?? ""}: ${(e.textContent ?? "").trim().slice(0, 30)}`,
      box,
      color: rgba(color),
      opacities: opacities(e),
      sizePx: Number.parseFloat(s.fontSize),
      weight: Number(s.fontWeight),
      disabled: !!e.closest(":disabled, [aria-disabled=true]"),
      nonText,
      ...(reason ? { unmeasured: reason } : {}),
      ...(lineHeight ? { lineHeight } : {}),
    });
  };
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let t = walker.nextNode(); t; t = walker.nextNode()) {
    const e = t.parentElement;
    if (!e || !t.textContent?.trim() || skip(e)) continue;
    const s = getComputedStyle(e);
    if (s.visibility === "hidden") continue;
    const range = document.createRange();
    range.selectNodeContents(t);
    const r = range.getBoundingClientRect();
    if (!visible(r)) continue;
    push(e, clipped(inset(r, e.getBoundingClientRect()), e), s.color, s);
  }
  for (const e of document.querySelectorAll<HTMLElement>("body *")) {
    if (skip(e)) continue;
    const r = e.getBoundingClientRect();
    if (!visible(r)) continue;
    const s = getComputedStyle(e);
    if (s.visibility === "hidden" || s.display === "none") continue;
    // Input values and placeholders, in the content box.
    if (e instanceof HTMLInputElement || e instanceof HTMLTextAreaElement) {
      const value = e.value.trim();
      const hint = e.placeholder.trim();
      const pad = (p: string) => Number.parseFloat(s.getPropertyValue(p)) || 0;
      const box = clipped(
        [
          Math.ceil(r.left + pad("border-left-width") + pad("padding-left")) + 1,
          Math.ceil(r.top + pad("border-top-width") + pad("padding-top")) + 1,
          Math.floor(r.right - pad("border-right-width") - pad("padding-right")) - 1,
          Math.floor(r.bottom - pad("border-bottom-width") - pad("padding-bottom")) - 1,
        ],
        e,
      );
      // A single-line field's text sits on one line: `normal` is taken as 1.2 font sizes (CSS 2.1's usual value).
      const line =
        e instanceof HTMLInputElement
          ? Number.parseFloat(s.lineHeight) || 1.2 * Number.parseFloat(s.fontSize)
          : undefined;
      if (value) push(e, box, s.color, s, false, line);
      else if (hint) push(e, box, getComputedStyle(e, "::placeholder").color, s, false, line);
      // A field's border against what is next to it (1.4.11): a band just outside the box.
      if (
        e.type !== "hidden" &&
        (Number.parseFloat(s.borderTopWidth) || 0) >= 1 &&
        s.borderTopStyle !== "none"
      ) {
        const o = [
          Math.floor(r.left) - 2,
          Math.floor(r.top) - 2,
          Math.ceil(r.right) + 2,
          Math.ceil(r.bottom) + 2,
        ];
        const i = [Math.floor(r.left), Math.floor(r.top), Math.ceil(r.right), Math.ceil(r.bottom)];
        {
          const reason = why(o, e);
          if (reason !== "overlay")
            out.push({
              el: e.closest("[data-el]")?.getAttribute("data-el") ?? "",
              where: `${e.tagName.toLowerCase()} border`,
              box: [...o, ...i],
              color: rgba(s.borderTopColor),
              opacities: opacities(e),
              sizePx: 0,
              weight: 0,
              disabled: e.disabled,
              nonText: true,
              ...(reason ? { unmeasured: reason } : {}),
            });
        }
      }
    }
    // `::before` and `::after` text, where there is some to read (letters or digits), in the element's box.
    for (const pseudo of ["::before", "::after"]) {
      const ps = getComputedStyle(e, pseudo);
      const content = ps.content;
      if (!content || content === "none" || content === "normal" || !/[\p{L}\p{N}]/u.test(content))
        continue;
      push(e, clipped(inset(r, r), e), ps.color, ps);
    }
  }
  // Icons of icon-only controls: the glyph's colour (currentColor) against what is behind it (1.4.11).
  for (const svg of document.querySelectorAll<SVGElement>("[data-el] svg")) {
    const host = svg.closest("[data-el]");
    // An icon is aria-hidden itself; what counts is whether its control is.
    if (!host || skip(host) || (host.textContent ?? "").trim() !== "") continue;
    const r = svg.getBoundingClientRect();
    if (!visible(r)) continue;
    push(svg, clipped(inset(r, r), svg), getComputedStyle(svg).color, getComputedStyle(svg), true);
  }
  const sheet = new CSSStyleSheet();
  sheet.replaceSync(
    "*, *::before, *::after, ::placeholder { color: transparent !important; -webkit-text-fill-color: transparent !important; text-shadow: none !important; caret-color: transparent !important; }",
  );
  document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
  (window as unknown as { __uxHide?: CSSStyleSheet }).__uxHide = sheet;
  return out;
}

/** Gives the texts their colours back: the hiding sheet removed, nothing else touched. */
export function restoreTexts(): void {
  const w = window as unknown as { __uxHide?: CSSStyleSheet };
  document.adoptedStyleSheets = document.adoptedStyleSheets.filter((x) => x !== w.__uxHide);
  w.__uxHide = undefined;
}

/** The colours of a PNG inside each box, decoded where no CSP stands (a blank page): unique colours only (H-7, H-10). */
export async function coloursIn(args: { png: string; boxes: number[][] }): Promise<number[][]> {
  const img = await createImageBitmap(
    await (await fetch(`data:image/png;base64,${args.png}`)).blob(),
  );
  const canvas = new OffscreenCanvas(img.width, img.height);
  const g = canvas.getContext("2d") as OffscreenCanvasRenderingContext2D;
  g.drawImage(img, 0, 0);
  const d = g.getImageData(0, 0, img.width, img.height).data;
  return args.boxes.map((b) => {
    const seen = new Set<number>();
    const [x0, y0, x1, y1, ix0, iy0, ix1, iy1] = b;
    for (let y = Math.max(0, y0 ?? 0); y < Math.min(img.height, y1 ?? 0); y++)
      for (let x = Math.max(0, x0 ?? 0); x < Math.min(img.width, x1 ?? 0); x++) {
        // A ring band: the pixels between the outer box and the inner one.
        if (ix0 !== undefined && x >= ix0 && x < (ix1 ?? 0) && y >= (iy0 ?? 0) && y < (iy1 ?? 0))
          continue;
        const k = (y * img.width + x) * 4;
        seen.add(((d[k] ?? 0) << 16) | ((d[k + 1] ?? 0) << 8) | (d[k + 2] ?? 0));
        if (seen.size > 4096) break;
      }
    return [...seen];
  });
}

/** The focused element: its index in the collection, its data-el, whether it is hidden (H-10, 2.4.11). */
export function focused(excludedList: string[]): {
  i: number;
  el: string;
  visible: boolean;
  excluded: boolean;
} | null {
  const e = document.activeElement as HTMLElement | null;
  if (!e || e === document.body) return null;
  const ex = excludedList.join(",");
  const r = e.getBoundingClientRect();
  const cx = r.left + r.width / 2;
  const cy = r.top + r.height / 2;
  const inView = cx >= 0 && cy >= 0 && cx <= innerWidth && cy <= innerHeight;
  const at = inView ? document.elementFromPoint(cx, cy) : null;
  return {
    i: Number(e.getAttribute("data-ux") ?? -1),
    el: e.getAttribute("data-el") ?? e.closest("[data-el]")?.getAttribute("data-el") ?? "",
    // 2.4.11: content the person opened (a menu) that covers the focus is no failure while it can be dismissed.
    visible:
      inView &&
      !!at &&
      (at === e ||
        e.contains(at) ||
        !!at.closest(
          "dialog[open], [role=dialog], [role=menu], [role=listbox], [popover]:popover-open",
        )),
    excluded: !!ex && !!e.closest(ex),
  };
}

/** The pixels that differ between two PNGs of the same region: `[index, before, after]` (H-10). */
export async function changedPairs(args: { a: string; b: string }): Promise<number[][]> {
  const load = async (png: string) => {
    const img = await createImageBitmap(await (await fetch(`data:image/png;base64,${png}`)).blob());
    const canvas = new OffscreenCanvas(img.width, img.height);
    const g = canvas.getContext("2d") as OffscreenCanvasRenderingContext2D;
    g.drawImage(img, 0, 0);
    return g.getImageData(0, 0, img.width, img.height).data;
  };
  const [a, b] = [await load(args.a), await load(args.b)];
  const out: number[][] = [];
  for (let k = 0; k < Math.min(a.length, b.length); k += 4) {
    const x = ((a[k] ?? 0) << 16) | ((a[k + 1] ?? 0) << 8) | (a[k + 2] ?? 0);
    const y = ((b[k] ?? 0) << 16) | ((b[k + 1] ?? 0) << 8) | (b[k + 2] ?? 0);
    if (x !== y) out.push([k / 4, x, y]);
  }
  return out;
}

/** A focusable element's region for H-10: the box of the element that draws its ring, grown by 6 px. */
export interface FocusRegion {
  i: number;
  clip: { x: number; y: number; width: number; height: number };
  /** The host's box in the clip's coordinates `[l, t, r, b]`. */
  box: number[];
  /** The host's computed corner radii (top left, top right, bottom right, bottom left), in px. */
  radii: number[];
}

/**
 * Before the Tab walk, nothing focused (H-10, UX1-0a review): each Tab stop's region, the box of the element that
 * draws its ring (itself, or a near parent declared in surfaces.toml `[focus_hosts]`) grown by 6 px, and which element
 * is on top at each of its pixels, kept in the page; the unfocused pixels are taken then, never once focused.
 */
export function prepareFocus(args: { hosts: string[] }): FocusRegion[] {
  const ids = new WeakMap<Element, number>();
  let next = 1;
  const idOf = (e: Element | null) => {
    if (!e) return 0;
    let v = ids.get(e);
    if (v === undefined) {
      v = next++;
      ids.set(e, v);
    }
    return v;
  };
  const hostSel = args.hosts.join(",");
  const store = new Map<
    number,
    {
      host: Element;
      w: number;
      h: number;
      x: number;
      y: number;
      tops: Int32Array;
      step: number;
      cols: number;
    }
  >();
  const out: FocusRegion[] = [];
  for (const e of document.querySelectorAll<HTMLElement>("[data-ux]")) {
    // Every node Tab can reach: a scroll container too (Chromium makes it focusable without tabindex).
    const st = getComputedStyle(e);
    const scroller =
      /(auto|scroll)/.test(`${st.overflowX} ${st.overflowY}`) &&
      (e.scrollHeight > e.clientHeight || e.scrollWidth > e.clientWidth);
    // A dialog too: WebKit gives it the focus when its content has none to take.
    if ((e.tabIndex < 0 && !scroller && !e.matches("dialog")) || e.matches(":disabled")) continue;
    let host: Element = e;
    for (let a = e.parentElement, k = 0; a && k < 2; a = a.parentElement, k++) {
      if (hostSel && a.matches(hostSel)) {
        host = a;
        break;
      }
    }
    const r = host.getBoundingClientRect();
    const x = Math.max(0, Math.floor(r.left) - 6);
    const y = Math.max(0, Math.floor(r.top) - 6);
    const width = Math.min(innerWidth, Math.ceil(r.right) + 6) - x;
    const height = Math.min(innerHeight, Math.ceil(r.bottom) + 6) - y;
    if (width < 1 || height < 1) continue;
    // Which element is on top, sampled every `step` px (at most about 4 000 samples a region: a dialog's region
    // would otherwise cost hundreds of thousands of hit tests).
    const step = Math.max(1, Math.ceil(Math.sqrt((width * height) / 4000)));
    const cols = Math.ceil(width / step);
    const tops = new Int32Array(cols * Math.ceil(height / step));
    for (let py = 0; py < height; py += step)
      for (let px = 0; px < width; px += step)
        tops[(py / step) * cols + px / step] = idOf(
          document.elementFromPoint(x + px + 0.5, y + py + 0.5),
        );
    const i = Number(e.getAttribute("data-ux"));
    store.set(i, { host, w: width, h: height, x, y, tops, step, cols });
    const hs = getComputedStyle(host);
    // A radius is its horizontal value (`9px` or `9px 4px`); a percentage is of the box's width.
    const radius = (v: string) =>
      v.endsWith("%") ? (Number.parseFloat(v) / 100) * r.width : Number.parseFloat(v) || 0;
    out.push({
      i,
      clip: { x, y, width, height },
      box: [r.left - x, r.top - y, r.right - x, r.bottom - y],
      radii: [
        hs.borderTopLeftRadius,
        hs.borderTopRightRadius,
        hs.borderBottomRightRadius,
        hs.borderBottomLeftRadius,
      ].map(radius),
    });
  }
  (window as unknown as { __uxFocus?: unknown }).__uxFocus = { store, idOf };
  return out;
}

/**
 * Of the pixels focus changed in a stop's region, those another element took once it was focused (a tooltip, a
 * popup): not its indicator. Only the changed pixels are hit-tested, against the element on top before (sampled).
 */
export function foreignPixels(args: { i: number; changed: number[] }): number[] {
  const w = window as unknown as {
    __uxFocus?: {
      store: Map<
        number,
        {
          host: Element;
          w: number;
          h: number;
          x: number;
          y: number;
          tops: Int32Array;
          step: number;
          cols: number;
        }
      >;
      idOf: (e: Element | null) => number;
    };
  };
  const f = w.__uxFocus;
  const r = f?.store.get(args.i);
  if (!f || !r) return [];
  const out: number[] = [];
  for (const k of args.changed) {
    const px = k % r.w;
    const py = Math.floor(k / r.w);
    const before = r.tops[Math.floor(py / r.step) * r.cols + Math.floor(px / r.step)];
    const top = document.elementFromPoint(r.x + px + 0.5, r.y + py + 0.5);
    if (f.idOf(top) !== before && top && !r.host.contains(top) && !top.contains(r.host))
      out.push(k);
  }
  return out;
}

/** What 2.4.11 lets cover a focused element: content the person opened. Sent to `coveredBand` as data. */
export const OPENED =
  "dialog[open], [role=dialog], [role=menu], [role=listbox], [popover]:popover-open";

/**
 * The ring's band of a focused stop (H-10, FOC1r): the pixels from 2 px inside the host's box to `ext` px outside it,
 * and which of them an overlay the person opened (`opened`, a selector) covers: on top there, neither inside the host
 * nor holding it. Those pixels cannot change: they leave the changed pixels and the requirement alike. Indexes are
 * the region's. Nothing opened: no hit test.
 */
export function coveredBand(args: { i: number; ext: number; opened: string }): {
  band: number;
  covered: number[];
} {
  const w = window as unknown as {
    __uxFocus?: {
      store: Map<number, { host: Element; w: number; h: number; x: number; y: number }>;
    };
  };
  const r = w.__uxFocus?.store.get(args.i);
  if (!r || !document.querySelector(args.opened)) return { band: 0, covered: [] };
  const box = r.host.getBoundingClientRect();
  const ext = Math.max(0, args.ext);
  const [l, t, rr, b] = [box.left - r.x, box.top - r.y, box.right - r.x, box.bottom - r.y];
  let band = 0;
  const covered: number[] = [];
  for (let py = Math.max(0, Math.floor(t - ext)); py < Math.min(r.h, Math.ceil(b + ext)); py++)
    for (let px = Math.max(0, Math.floor(l - ext)); px < Math.min(r.w, Math.ceil(rr + ext)); px++) {
      const [cx, cy] = [px + 0.5, py + 0.5];
      const outer = cx > l - ext && cx < rr + ext && cy > t - ext && cy < b + ext;
      const inner = cx > l + 2 && cx < rr - 2 && cy > t + 2 && cy < b - 2;
      if (!outer || inner) continue;
      band++;
      const top = document.elementFromPoint(r.x + cx, r.y + cy);
      const over = top?.closest(args.opened);
      if (top && over && !r.host.contains(top) && !top.contains(r.host) && !over.contains(r.host))
        covered.push(py * r.w + px);
    }
  return { band, covered };
}

/**
 * How far the focused stop's host draws outside its box, read on its focused styles: its outline (offset and width)
 * and its box-shadows (offset, blur and spread). Only that band is its indicator: a ring an undeclared parent draws
 * a few pixels further is not (H-10, UX1-0a review).
 */
export function extentOf(i: number): number {
  const w = window as unknown as { __uxFocus?: { store: Map<number, { host: Element }> } };
  const host = w.__uxFocus?.store.get(i)?.host;
  if (!host) return 0;
  const s = getComputedStyle(host);
  const outline =
    s.outlineStyle === "none"
      ? 0
      : (Number.parseFloat(s.outlineOffset) || 0) + (Number.parseFloat(s.outlineWidth) || 0);
  let shadow = 0;
  for (const layer of s.boxShadow === "none" ? [] : s.boxShadow.split(/,(?![^(]*\))/)) {
    if (/\binset\b/.test(layer)) continue;
    const n = [...layer.replace(/\([^)]*\)/g, "").matchAll(/(-?[\d.]+)px/g)].map((m) =>
      Number(m[1]),
    );
    shadow = Math.max(
      shadow,
      Math.max(Math.abs(n[0] ?? 0), Math.abs(n[1] ?? 0)) + (n[2] ?? 0) + (n[3] ?? 0),
    );
  }
  return Math.ceil(Math.max(0, outline, shadow));
}

/** The focused host's outline as its computed styles write it, for the finding's detail (which token draws it). */
export function outlineOf(i: number): string {
  const w = window as unknown as { __uxFocus?: { store: Map<number, { host: Element }> } };
  const host = w.__uxFocus?.store.get(i)?.host;
  if (!host) return "";
  const s = getComputedStyle(host);
  return `${s.outlineStyle} ${s.outlineWidth} ${s.outlineColor}`;
}

/** What the locale checks read in one run (UX1-0b, H-19…H-24; types of src/ux/i18n.ts, kept structural here). */
export interface RawLocale {
  texts: {
    el: string;
    text: string;
    hides: [boolean, boolean];
    client: [number, number];
    scroll: [number, number];
    ellipsis: boolean;
    user: boolean;
    tooltip?: string;
    name?: string;
  }[];
  boxes: {
    el: string;
    parent: string;
    box: [number, number, number, number];
    bar: boolean;
    scroller?: [number, number, number, number];
  }[];
  marked: {
    el: string;
    where: "text" | "aria-label" | "title" | "placeholder" | "alt";
    text: string;
  }[];
  ink: {
    el: string;
    ink: [number, number];
    clip: [number, number];
    lines: number;
    lineHeight: number;
    fontSize: number;
  }[];
  /** Whether a PL-1 marker is visible anywhere (the run guard of H-26). */
  marker: boolean;
}

/**
 * The records of H-19…H-24, outside the excluded containers, visible elements only: each text-bearing element
 * (its overflow, client and scroll sizes, ellipsis, tooltip and name), each `data-el` box (its `data-el` parent,
 * whether a bar holds it, the ancestor that scrolls it), each text node and labelling attribute, each text's ink
 * (canvas `measureText` with its computed font, around the baseline of each line box) and its nearest clip box.
 * `fixture` names the values that are the person's content (IL-2): their ellipsis may pass (H-19).
 */
export function collectLocale(args: { excluded: string[]; fixture: string[] }): RawLocale {
  const out: RawLocale = { texts: [], boxes: [], marked: [], ink: [], marker: false };
  const fixture = new Set(args.fixture);
  const skip = (e: Element) => args.excluded.some((s) => e.closest(s));
  // Visible: more than one pixel each way (a visually hidden live region is 1 × 1 px, clipped on purpose).
  const shown = (e: Element) => {
    const r = e.getBoundingClientRect();
    const s = getComputedStyle(e);
    return (
      r.width > 1 &&
      r.height > 1 &&
      s.visibility !== "hidden" &&
      !e.closest("[inert], [aria-hidden=true]")
    );
  };
  const elOf = (e: Element) => e.closest("[data-el]")?.getAttribute("data-el") ?? "";
  const rect = (r: DOMRect): [number, number, number, number] => [r.left, r.top, r.right, r.bottom];
  const clipped = (s: CSSStyleDeclaration, a: "X" | "Y") =>
    !["visible", ""].includes(a === "X" ? s.overflowX : s.overflowY);
  const clipOf = (e: Element): DOMRect | undefined => {
    for (let p = e.parentElement; p; p = p.parentElement) {
      const s = getComputedStyle(p);
      if (clipped(s, "Y")) return p.getBoundingClientRect();
    }
    return undefined;
  };
  const canvas = document.createElement("canvas").getContext("2d");
  const textOf = (e: Element) =>
    [...e.childNodes]
      .filter((n) => n.nodeType === Node.TEXT_NODE)
      .map((n) => n.textContent ?? "")
      .join("")
      .trim();
  for (const e of document.body.querySelectorAll("*")) {
    if (skip(e) || !shown(e) || e.closest("svg")) continue;
    const s = getComputedStyle(e);
    const el = elOf(e);
    const own = textOf(e);
    if (own.includes("⟦") || own.includes("⟧")) out.marker = true;
    if (own && el) {
      const h = e as HTMLElement;
      const named = e.closest("[aria-label]")?.getAttribute("aria-label") ?? undefined;
      out.texts.push({
        el,
        text: own,
        hides: [clipped(s, "X"), clipped(s, "Y")],
        client: [h.clientWidth, h.clientHeight],
        scroll: [h.scrollWidth, h.scrollHeight],
        ellipsis: s.textOverflow === "ellipsis",
        user: fixture.has(own),
        tooltip: e.closest("[title]")?.getAttribute("title") ?? undefined,
        name: named ?? (h.textContent?.trim() || undefined),
      });
      // Ink: each line box of each text node, its baseline at the font's ascent below the box's top.
      const tops = new Set<number>();
      let top = Number.POSITIVE_INFINITY;
      let bottom = Number.NEGATIVE_INFINITY;
      if (canvas) canvas.font = s.font || `${s.fontSize} ${s.fontFamily}`;
      for (const n of e.childNodes) {
        if (n.nodeType !== Node.TEXT_NODE || !n.textContent?.trim()) continue;
        const range = document.createRange();
        range.selectNodeContents(n);
        const m = canvas?.measureText(n.textContent);
        for (const r of range.getClientRects()) {
          if (r.width === 0) continue;
          tops.add(Math.round(r.top));
          const base = r.top + (m?.fontBoundingBoxAscent ?? r.height * 0.8);
          top = Math.min(top, base - (m?.actualBoundingBoxAscent ?? 0));
          bottom = Math.max(bottom, base + (m?.actualBoundingBoxDescent ?? 0));
        }
      }
      const clip = clipOf(e) ?? (clipped(s, "Y") ? e.getBoundingClientRect() : undefined);
      const fontSize = Number.parseFloat(s.fontSize);
      // Only a text whose element lies inside its clip box: a row scrolled out of a list is hidden by scrolling,
      // not clipped (H-24 judges the glyphs that overflow the box the text sits in).
      const at = e.getBoundingClientRect();
      const within = !clip || (at.top >= clip.top - 1 && at.bottom <= clip.bottom + 1);
      if (Number.isFinite(top) && within)
        out.ink.push({
          el,
          ink: [top, bottom],
          clip: clip ? [clip.top, clip.bottom] : [top, bottom],
          lines: tops.size,
          lineHeight: Number.parseFloat(s.lineHeight) || (m0(canvas, s) ?? 1.2 * fontSize),
          fontSize,
        });
    }
    // HTML's `translate="no"` (code, a product name): its text and attributes are not messages (H-22).
    const kept = !!e.closest('[translate="no"]');
    for (const where of kept ? [] : (["aria-label", "title", "placeholder", "alt"] as const)) {
      const v = e.getAttribute(where);
      if (v?.trim()) out.marked.push({ el, where, text: v.trim() });
    }
    const data = e.getAttribute("data-el");
    if (data) {
      let scroller: Element | null = null;
      for (let p = e.parentElement; p && !scroller; p = p.parentElement)
        if (["auto", "scroll"].includes(getComputedStyle(p).overflowX)) scroller = p;
      out.boxes.push({
        el: data,
        parent: e.parentElement ? elOf(e.parentElement) : "",
        box: rect(e.getBoundingClientRect()),
        bar: !!e.closest("header, footer, [role=toolbar]"),
        ...(scroller ? { scroller: rect(scroller.getBoundingClientRect()) } : {}),
      });
    }
  }
  // Text nodes, each one by itself: a node that joins two messages is concat (H-22).
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    const p = n.parentElement;
    const text = n.textContent?.trim() ?? "";
    if (!p || !text || skip(p) || !shown(p) || p.closest('script, style, [translate="no"]'))
      continue;
    out.marked.push({ el: elOf(p), where: "text", text });
  }
  return out;

  /** `line-height: normal`: the font's own ascent and descent. */
  function m0(c: CanvasRenderingContext2D | null, st: CSSStyleDeclaration): number | undefined {
    if (!c) return undefined;
    c.font = st.font || `${st.fontSize} ${st.fontFamily}`;
    const m = c.measureText("Hg");
    return m.fontBoundingBoxAscent + m.fontBoundingBoxDescent || undefined;
  }
}
