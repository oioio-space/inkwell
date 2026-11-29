import { describe, expect, it } from "vitest";
import {
  type Control,
  changedPixels,
  compareFindings,
  contrastFinding,
  type Finding,
  focusFindings,
  indicatorContrast,
  intersects,
  type Listed,
  labelInName,
  minContrast,
  nameFindings,
  type Rgba,
  ratio,
  runtimeProblems,
  type Stop,
  shrinkList,
  type Text,
  targetFinding,
  targetLimit,
  textLimit,
} from "./checks";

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
  perimeter: 160,
  ...o,
});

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
    expect(focusFindings(stop({ changed: ring(1, BLUE) }), RUN)[0]?.kind).toBe("indicator");
    // A ring always drawn, or one hidden under another element: no pixel changes.
    expect(focusFindings(stop({ changed: [] }), RUN)[0]).toMatchObject({
      kind: "indicator",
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
    expect(indicatorContrast(ring(2, BLUE), 160)).toBeGreaterThanOrEqual(3);
    // Another element's pixels (a tooltip shown on focus) are not the indicator.
    const tooltip = ring(2, BLACK).map(([a, b], i) => [i, a, b] as const);
    const foreign = new Set(tooltip.map(([i]) => i));
    expect(focusFindings(stop({ changed: changedPixels(tooltip, foreign) }), RUN)[0]?.kind).toBe(
      "indicator",
    );
    expect(focusFindings(stop({ changed: changedPixels(tooltip, new Set()) }), RUN)).toEqual([]);
    // A region larger than a call's arguments holds no RangeError.
    expect(indicatorContrast(ring(1000, BLUE), 160)).toBeGreaterThanOrEqual(3);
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

  it("UX1-0a review a box under an infinite animation is found by overlap", () => {
    expect(intersects([0, 0, 10, 10], [5, 5, 20, 20])).toBe(true);
    expect(intersects([0, 0, 10, 10], [10, 0, 20, 10])).toBe(false);
  });
});
