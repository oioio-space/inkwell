import { describe, expect, it } from "vitest";
import {
  type Control,
  changedPixels,
  compareFindings,
  contrastFinding,
  type Finding,
  fieldTextBox,
  focusFindings,
  intersects,
  type Listed,
  labelInName,
  minContrast,
  nameFindings,
  platformOf,
  platformOfRun,
  RECORDED_PLATFORM,
  type Rgba,
  ratio,
  requiredArea,
  runtimeProblems,
  type Stop,
  shrinkList,
  strongPixels,
  type Text,
  targetFinding,
  targetLimit,
  textLimit,
} from "./checks";
import bold from "./testdata/foc1r-bold-chromium.json";

const WHITE: Rgba = { r: 255, g: 255, b: 255, a: 1 };
const BLACK: Rgba = { r: 0, g: 0, b: 0, a: 1 };
const BLUE: Rgba = { r: 4, g: 97, b: 190, a: 1 };
const grey = (v: number, a = 1): Rgba => ({ r: v, g: v, b: v, a });
const RUN = "shell.document/light/1280/chromium";

const text = (o: Partial<Text>): Text => ({
  el: "header.status",
  color: grey(118),
  opacities: [],
  sizePx: 14,
  weight: 400,
  disabled: false,
  behind: [WHITE],
  ...o,
});

const control = (o: Partial<Control>): Control => ({
  el: "header/end.app.share",
  role: "button",
  w: 40,
  h: 40,
  ctx: "other",
  inlineLink: false,
  disabled: false,
  name: "Partager",
  label: "Partager",
  iconOnly: false,
  tooltip: "",
  hit: true,
  ...o,
});

/** A ring of `width` px around a 40 × 40 box (perimeter 160): its pixels white unfocused, `to` focused. */
const ring = (width: number, to: Rgba): [Rgba, Rgba][] =>
  Array.from({ length: 160 * width }, () => [WHITE, to] as [Rgba, Rgba]);
const stop = (o: Partial<Stop>): Stop => ({
  el: "header/end.app.share",
  visible: true,
  changed: ring(2, BLUE),
  w: 40,
  h: 40,
  radii: [0, 0, 0, 0],
  covered: 0,
  ...o,
});

const hex = (s: string): Rgba => ({
  r: Number.parseInt(s.slice(0, 2), 16),
  g: Number.parseInt(s.slice(2, 4), 16),
  b: Number.parseInt(s.slice(4, 6), 16),
  a: 1,
});

/**
 * A ring rasterised as an engine draws it, for FOC1r's cases: a band of `width` px at `offset` px from a w × h box
 * (negative: inside), square-cornered like an outline around a square box,
 * each pixel's coverage taken on a 4 × 4 grid and the colour blended over white, so edges and corners carry
 * anti-aliasing pixels under 3:1. Only the pixels that change are returned.
 */
function raster(w: number, h: number, width: number, offset: number): [Rgba, Rgba][] {
  const inside = (x: number, y: number, grow: number) => {
    const [l, t, r, b] = [-grow, -grow, w + grow, h + grow];
    return x >= l && x <= r && y >= t && y <= b;
  };
  const out: [Rgba, Rgba][] = [];
  const m = Math.ceil(Math.abs(offset) + width) + 2;
  for (let py = -m; py < h + m; py++)
    for (let px = -m; px < w + m; px++) {
      let hit = 0;
      for (let sy = 0; sy < 4; sy++)
        for (let sx = 0; sx < 4; sx++) {
          const [x, y] = [px + (sx + 0.5) / 4, py + (sy + 0.5) / 4];
          if (inside(x, y, offset + width) && !inside(x, y, offset)) hit++;
        }
      if (hit === 0) continue;
      const c = (v: number, to: number) => Math.round(v + ((to - v) * hit) / 16);
      out.push([WHITE, { r: c(255, BLUE.r), g: c(255, BLUE.g), b: c(255, BLUE.b), a: 1 }]);
    }
  return out;
}

describe("UX1-0a contrast (H-7)", () => {
  it("UX1-0a H-7 text and non-text contrast against the composited background", () => {
    expect(ratio(WHITE, BLACK)).toBeCloseTo(21, 5);
    expect(ratio(grey(118), WHITE)).toBeCloseTo(4.54, 1);
    expect(textLimit(14, 400)).toBe(4.5);
    expect(textLimit(20, 400)).toBe(4.5);
    expect(textLimit(20, 700)).toBe(3);
    expect(textLimit(24, 400)).toBe(3);
    // #949494 on white is 3.03:1: a finding for body text, none for large text, none for an icon (1.4.11).
    expect(contrastFinding(text({ color: grey(148) }), RUN)).toMatchObject({
      limit: 4.5,
      kind: "contrast",
    });
    expect(
      contrastFinding(text({ color: grey(148), sizePx: 20, weight: 700 }), RUN),
    ).toBeUndefined();
    expect(contrastFinding(text({ color: grey(148), sizePx: 20, weight: 400 }), RUN)?.check).toBe(
      "H-7",
    );
    expect(contrastFinding(text({ color: grey(148), nonText: true }), RUN)).toBeUndefined();
    expect(contrastFinding(text({ color: grey(180), nonText: true }), RUN)?.limit).toBe(3);
    expect(contrastFinding(text({ color: grey(80) }), RUN)).toBeUndefined();
  });

  it("UX1-0a H-7 the minimum over the pixels behind the text, alpha and ancestor opacity composited, disabled exempt", () => {
    // A gradient whose light end passes and whose dark end fails: the minimum decides.
    const gradient = [WHITE, grey(230), grey(160)];
    expect(minContrast(BLACK, gradient)).toBeCloseTo(ratio(BLACK, grey(160)), 5);
    expect(contrastFinding(text({ color: grey(60), behind: gradient }), RUN)?.detail).toMatch(
      /contrast/,
    );
    // Black at half alpha over white is mid grey (≈ 3.9:1): opaque black would pass.
    expect(contrastFinding(text({ color: grey(0, 0.5) }), RUN)?.check).toBe("H-7");
    expect(contrastFinding(text({ color: grey(0, 1), opacities: [0.5] }), RUN)?.check).toBe("H-7");
    expect(contrastFinding(text({ color: grey(0, 1), opacities: [1] }), RUN)).toBeUndefined();
    // Disabled: exempt; enabled at the same colour: a finding.
    expect(contrastFinding(text({ color: grey(200), disabled: true }), RUN)).toBeUndefined();
    expect(contrastFinding(text({ color: grey(200) }), RUN)?.check).toBe("H-7");
    // Nothing behind, or a reason the pixels cannot be read: unmeasured, itself a finding with its reason.
    expect(contrastFinding(text({ behind: [] }), RUN)).toMatchObject({ kind: "unmeasured" });
    expect(
      contrastFinding(text({ color: grey(0), unmeasured: "covered by header.people" }), RUN)
        ?.detail,
    ).toBe("contrast unmeasured: covered by header.people");
  });
});

describe("UX1-0a targets (H-8)", () => {
  it("UX1-0a H-8 target size by context, as spec A-7 says", () => {
    expect([targetLimit("other"), targetLimit("bar"), targetLimit("dialog")]).toEqual([24, 34, 44]);
    expect(targetFinding(control({ w: 20, h: 40 }), RUN)?.measured).toBe(20);
    expect(targetFinding(control({ w: 60, h: 28 }), RUN)).toBeUndefined();
    expect(targetFinding(control({ w: 60, h: 30, ctx: "bar" }), RUN)?.limit).toBe(34);
    expect(targetFinding(control({ w: 60, h: 40, ctx: "dialog" }), RUN)?.limit).toBe(44);
    expect(targetFinding(control({ w: 10, h: 10, inlineLink: true }), RUN)).toBeUndefined();
  });
});

describe("UX1-0a names (H-9)", () => {
  it("UX1-0a H-9 every control has a name, and its visible label is in it", () => {
    expect(nameFindings(control({ name: "", label: "" }), RUN).map((f) => f.kind)).toEqual([
      "no-name",
    ]);
    expect(
      nameFindings(control({ name: "Ouvrir", label: "Partager" }), RUN).map((f) => f.kind),
    ).toEqual(["label-in-name"]);
    expect(nameFindings(control({ name: "Partager le projet", label: "Partager" }), RUN)).toEqual(
      [],
    );
    // Punctuation, case and spaces do not count.
    expect(labelInName("Mise à jour…", "mise à jour")).toBe(true);
    expect(labelInName("Problèmes : 2", "Problèmes du document")).toBe(false);
    expect(
      nameFindings(
        control({ iconOnly: true, label: "", name: "Menu", tooltip: "Menu (F10)" }),
        RUN,
      ),
    ).toEqual([]);
    expect(
      nameFindings(control({ iconOnly: true, label: "", name: "Menu", tooltip: "Réglages" }), RUN),
    ).toHaveLength(1);
  });
});

describe("UX1-0a focus (H-10)", () => {
  it("UX1-0a H-10 a focus stop shows a 2 px ring at 3:1 and is not hidden", () => {
    expect(focusFindings(stop({}), RUN)).toEqual([]);
    // A 1 px ring changes half the area a 2 px ring does.
    expect(focusFindings(stop({ changed: ring(1, BLUE) }), RUN)[0]?.kind).toBe("indicator-area");
    // A ring always drawn, or one hidden under another element: no pixel changes.
    expect(focusFindings(stop({ changed: [] }), RUN)[0]).toMatchObject({
      kind: "indicator-area",
      measured: 0,
    });
    expect(focusFindings(stop({ visible: false }), RUN).map((f) => f.kind)).toEqual(["hidden"]);
    // A pale ring: its pixels change by less than 3:1.
    expect(focusFindings(stop({ changed: ring(2, grey(200)) }), RUN)[0]?.check).toBe("H-10");
  });

  it("UX1-0a H-10 a box-shadow ring is read for its spread and composited colour, outline auto on pixels", () => {
    // Whatever draws it (an outline, a box-shadow, the engine's auto ring, a background), the pixels decide:
    // a blue at 0.3 alpha over white is a pale blue, under 3:1 against the white it replaced.
    const pale = {
      r: 255 * 0.7 + 4 * 0.3,
      g: 255 * 0.7 + 97 * 0.3,
      b: 255 * 0.7 + 190 * 0.3,
      a: 1,
    };
    expect(ratio(WHITE, pale)).toBeLessThan(3);
    expect(focusFindings(stop({ changed: ring(2, pale) }), RUN)).toHaveLength(1);
    expect(strongPixels(ring(2, BLUE))).toBe(320);
    // Another element's pixels (a tooltip shown on focus) are not the indicator.
    const tooltip = ring(2, BLACK).map(([a, b], i) => [i, a, b] as const);
    const foreign = new Set(tooltip.map(([i]) => i));
    expect(focusFindings(stop({ changed: changedPixels(tooltip, foreign) }), RUN)[0]?.kind).toBe(
      "indicator-area",
    );
    expect(focusFindings(stop({ changed: changedPixels(tooltip, new Set()) }), RUN)).toEqual([]);
    // A region larger than a call's arguments holds no RangeError.
    expect(strongPixels(ring(1000, BLUE))).toBe(160_000);
  });
});

describe("FOC1r focus area (H-10, W3C Understanding 2.4.13)", () => {
  it("FOC1r H-10 Chromium's pixels of the spec ring on a 34 px button of radius 9 pass: the W3C area 4h + 4w − (16 − 4π)r", () => {
    // Chromium's own pixels (testdata): 361 changed, 264 by 3:1, the others the anti-aliasing of the rounded corners.
    const changed = bold.pixels.map(
      ([, , a, b]) => [hex(String(a)), hex(String(b))] as [Rgba, Rgba],
    );
    expect(changed).toHaveLength(361);
    expect(strongPixels(changed)).toBe(264);
    expect(requiredArea(34, 34, [9, 9, 9, 9])).toBeCloseTo(
      4 * 34 + 4 * 34 - (16 - 4 * Math.PI) * 9,
      9,
    );
    expect(focusFindings(stop({ changed, w: 34, h: 34, radii: [9, 9, 9, 9] }), RUN)).toEqual([]);
  });

  it("FOC1r H-10 a square 2 px ring at offset 2 passes", () => {
    expect(focusFindings(stop({ changed: raster(34, 34, 2, 2), w: 34, h: 34 }), RUN)).toEqual([]);
    expect(focusFindings(stop({ changed: raster(120, 34, 2, 2), w: 120, h: 34 }), RUN)).toEqual([]);
  });

  it("FOC1r H-10 a 1 px ring fails as indicator-area, in px, its pixels under 3:1 not counted", () => {
    // A 1 px ring on a half-pixel grid: two rows of half-covered pixels under 3:1, more than 272 pixels changed in
    // all, only the four corners' overlaps at 3:1.
    const half = raster(34, 34, 1, 1.5);
    expect(half.length).toBeGreaterThanOrEqual(272);
    expect(strongPixels(half)).toBe(4);
    expect(focusFindings(stop({ changed: half, w: 34, h: 34 }), RUN)).toEqual([
      {
        check: "H-10",
        el: "header/end.app.share",
        run: RUN,
        kind: "indicator-area",
        measured: 4,
        limit: 272,
        detail: "focus: the indicator changes 4 px by 3:1 < 272 px, the area of a 2 px perimeter",
      },
    ]);
    // On whole pixels at offset 2: 40² − 38² = 156 strong pixels, short of the 272 px a 2 px perimeter needs.
    const [f] = focusFindings(stop({ changed: raster(34, 34, 1, 2), w: 34, h: 34 }), RUN);
    expect(f).toMatchObject({ kind: "indicator-area", measured: 156, limit: 272 });
  });

  it("FOC1r H-10 a 2 px ring 3 px inside the box fails", () => {
    const inner = raster(34, 34, 2, -5);
    expect(strongPixels(inner)).toBe(4 * 28 - 4 + 4 * 26 - 4);
    expect(focusFindings(stop({ changed: inner, w: 34, h: 34 }), RUN)[0]).toMatchObject({
      kind: "indicator-area",
      measured: 208,
      limit: 272,
    });
  });

  it("FOC1r H-10 a ring half under an opened overlay is no indicator failure", () => {
    // Half the band is under a menu the person opened: those pixels cannot change, and leave the requirement too.
    const half = ring(2, BLUE).slice(0, 170);
    expect(focusFindings(stop({ changed: half, covered: 0.5 }), RUN)).toEqual([]);
    // Without the overlay, the same pixels are half an indicator.
    expect(focusFindings(stop({ changed: half }), RUN)[0]).toMatchObject({
      kind: "indicator-area",
      measured: 170,
      limit: 320,
    });
  });
});

describe("UX1-0a runtime list (H-5)", () => {
  it("UX1-0a H-5 a node without data-el, or a data-el twice outside a list, fails", () => {
    const n = (el: string) => ({ el, role: "button" });
    expect(
      runtimeProblems([n("header.status"), n("header/end.app.share")], new Set(), RUN),
    ).toEqual([]);
    expect(runtimeProblems([n("")], new Set(), RUN)[0]).toMatch(/without data-el/);
    expect(runtimeProblems([n("Header")], new Set(), RUN)[0]).toMatch(/malformed/);
    expect(runtimeProblems([n("files.file"), n("files.file")], new Set(), RUN)[0]).toMatch(/twice/);
    expect(
      runtimeProblems([n("files.file"), n("files.file")], new Set(["files.file"]), RUN),
    ).toEqual([]);
  });
});

describe("UX1-0a findings (H-12)", () => {
  const f = (el: string, measured: number, kind = "target", run = RUN): Finding => ({
    check: "H-8",
    el,
    run,
    kind,
    measured,
    limit: 34,
    detail: "",
  });
  const zoom: Listed = {
    check: "H-8",
    el: "status.zoom",
    kind: "target",
    block: "UX1-1",
    limit: 34,
    runs: { [RUN]: 28 },
  };
  const chromium = new Set(["chromium"]);

  it("UX1-0a H-12 a finding not listed fails, and a listed one no longer found fails", () => {
    expect(compareFindings([f("status.zoom", 28)], [zoom], chromium)).toEqual([]);
    expect(
      compareFindings([f("status.zoom", 28), f("status.words", 28)], [zoom], chromium)[0],
    ).toMatch(/new finding/);
    expect(compareFindings([], [zoom], chromium)[0]).toMatch(/no longer found/);
    expect(compareFindings([f("status.zoom", 20)], [zoom], chromium)[0]).toMatch(/worse/);
    // WebKit's run does not judge Chromium's entries.
    expect(compareFindings([], [zoom], new Set(["webkit"]))).toEqual([]);
  });

  it("UX1-0a review the key holds the kind, a better measure tightens the list, the update never grows it", () => {
    // A listed fact of one kind does not hide another kind of the same check and element.
    const noName: Listed = { ...zoom, check: "H-9", kind: "no-name", runs: { [RUN]: 0 } };
    const h9 = (kind: string): Finding => ({ ...f("status.zoom", 0, kind), check: "H-9" });
    expect(compareFindings([h9("no-name"), h9("label-in-name")], [noName], chromium)[0]).toMatch(
      /new finding.*label-in-name/,
    );
    // A better measure fails until the list is tightened.
    expect(compareFindings([f("status.zoom", 31)], [zoom], chromium)[0]).toMatch(/improved/);
    // The update tightens and removes, never adds.
    const { list, unfiled } = shrinkList(
      [zoom],
      [f("status.zoom", 31), f("status.words", 28)],
      chromium,
    );
    expect(list).toEqual([{ ...zoom, runs: { [RUN]: 31 } }]);
    expect(unfiled.map((x) => x.el)).toEqual(["status.words"]);
    expect(shrinkList([zoom], [], chromium).list).toEqual([]);
    // A worse measure is not written over the listed one.
    expect(shrinkList([zoom], [f("status.zoom", 20)], chromium).list).toEqual([zoom]);
  });

  it("UX1-0b2 the one re-baseline writes a lower measure, and still never a new finding", () => {
    const re = shrinkList(
      [zoom],
      [f("status.zoom", 20), f("status.words", 28)],
      chromium,
      undefined,
      true,
    );
    expect(re.list).toEqual([{ ...zoom, runs: { [RUN]: 20 } }]);
    expect(re.unfiled.map((x) => x.el)).toEqual(["status.words"]);
    expect(shrinkList([zoom], [], chromium, undefined, true).list).toEqual([]);
  });

  it("UX1-0a review a box under an infinite animation is found by overlap", () => {
    expect(intersects([0, 0, 10, 10], [5, 5, 20, 20])).toBe(true);
    expect(intersects([0, 0, 10, 10], [10, 0, 20, 10])).toBe(false);
  });
});

describe("FOC1s field text and platforms", () => {
  it("FOC1s H-7 a field with an inset 2 px ring keeps its placeholder ratio", () => {
    // A 200 × 34 field (#f0f0f0), its content box inset by 10 px of padding, a 2 px inset ring (#0461be) on its edge
    // rows, the placeholder #767676 on one 17 px line in the middle: only the line's pixels are behind it.
    const FIELD = grey(240);
    const pixel = (y: number) => (y < 2 || y >= 32 ? BLUE : FIELD);
    const behind = (box: readonly number[]) => {
      const out: Rgba[] = [];
      for (let y = box[1] ?? 0; y < (box[3] ?? 0); y++) out.push(pixel(y));
      return out;
    };
    const content = [11, 1, 189, 33];
    const line = fieldTextBox(content, 17);
    expect(line).toEqual([11, 8, 189, 26]);
    const placeholder = (b: readonly Rgba[]) =>
      contrastFinding(text({ el: "palette.input", color: grey(118), behind: b }), RUN);
    const ringless = placeholder(Array(18).fill(FIELD));
    expect(placeholder(behind(line))).toEqual(ringless);
    // Over the whole content box the ring would be « behind » the text.
    expect(placeholder(behind(content))?.measured).toBeLessThan(2);
  });

  it("FOC1s platform the platform comes from GitHub's runner variables, the Playwright container, or the host", () => {
    expect(platformOf({ GITHUB_ACTIONS: "true", ImageOS: "ubuntu24" }, "linux")).toBe(
      "gh-ubuntu24",
    );
    expect(
      platformOf(
        { GITHUB_ACTIONS: "true", ImageOS: "ubuntu24", INKWELL_E2E_WS: "ws://x" },
        "linux",
      ),
    ).toBe("gh-ubuntu24");
    expect(platformOf({ INKWELL_E2E_WS: "ws://127.0.0.1:37000/" }, "linux")).toBe("pw-container");
    expect(platformOf({}, "linux")).toBe("linux-host");
    expect(RECORDED_PLATFORM).toEqual({ chromium: "linux-host", webkit: "pw-container" });
    expect(platformOfRun("shell.document/light/1280/webkit/pw-container")).toBe("pw-container");
  });

  it("FOC1s platform on the recording platform values compare exactly, indicator-area to 1 px", () => {
    const run = "shell.document/light/1280/webkit/pw-container";
    const area = (v: number): Finding => ({
      check: "H-10",
      el: "status.words",
      run,
      kind: "indicator-area",
      measured: v,
      limit: 297,
      detail: "",
    });
    const listed: Listed = { ...area(296), block: "UX1-1", runs: { [run]: 296 } };
    const webkit = new Set(["webkit"]);
    expect(compareFindings([area(296)], [listed], webkit, "pw-container")).toEqual([]);
    expect(compareFindings([area(295)], [listed], webkit, "pw-container")[0]).toMatch(/worse/);
    expect(compareFindings([area(297)], [listed], webkit, "pw-container")[0]).toMatch(/improved/);
    expect(compareFindings([], [listed], webkit, "pw-container")[0]).toMatch(/no longer found/);
  });

  it("FOC1s platform on another platform only new facts fail, values and vanished facts do not", () => {
    // CI simulated: the runner's WebKit measures other values on the same elements than the container recorded.
    const rec = "shell.main-menu/light/640/webkit/pw-container";
    const ci = "shell.main-menu/light/640/webkit/gh-ubuntu24";
    const on = (el: string, run: string, v: number): Finding => ({
      check: "H-10",
      el,
      run,
      kind: "indicator-area",
      measured: v,
      limit: 300,
      detail: "",
    });
    const listed: Listed[] = [
      { ...on("format.heading", rec, 91), block: "UX1-1", runs: { [rec]: 91 } },
      { ...on("format.more", rec, 120), block: "UX1-1", runs: { [rec]: 120 } },
    ];
    const webkit = new Set(["webkit"]);
    // Other values, and format.more no longer found: no failure on the runner.
    expect(compareFindings([on("format.heading", ci, 158)], listed, webkit, "gh-ubuntu24")).toEqual(
      [],
    );
    // A fact the list does not hold fails there too.
    expect(compareFindings([on("format.bold", ci, 10)], listed, webkit, "gh-ubuntu24")[0]).toMatch(
      /new finding H-10 format.bold \(indicator-area\) on gh-ubuntu24/,
    );
    // UX1-0b2: the message names the run and the measure, so the fact can be filed by hand from CI's log.
    expect(
      compareFindings([on("format.bold", ci, 10)], listed, webkit, "gh-ubuntu24")[0],
    ).toContain(`in ${ci} (measured 10)`);
    // The same values on the recording platform are judged exactly.
    expect(
      compareFindings([on("format.heading", rec, 158)], listed, webkit, "pw-container").join(),
    ).toMatch(/improved.*no longer found|no longer found.*improved/s);
  });
});
