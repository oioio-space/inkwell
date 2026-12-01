// UX1-0b, rules H-19 to H-24 and H-26 (docs/plans/2026-11-29-ux10b-i18n-checks.md §2): the locale runs' checks and
// the list's rules for them, pure. Written at step 1, red until step 3.
import { describe, expect, it } from "vitest";
import { compareFindings, type Finding, type Listed, shrinkList } from "./checks";
import {
  clipFindings,
  type ElBox,
  inkFindings,
  markerFindings,
  mirrorFindings,
  overflowFindings,
  overlapFindings,
  type TextRecord,
} from "./i18n";

const RUN = "shell.document/light/640/chromium/linux-host/en-XA";
const kinds = (fs: readonly Finding[]) => fs.map((f) => f.kind).sort();
const text = (o: Partial<TextRecord>): TextRecord => ({
  el: "header.title",
  text: "⁅Ŝĥåŕé⁆",
  hides: [false, false],
  client: [100, 20],
  scroll: [100, 20],
  ellipsis: false,
  user: false,
  ...o,
});
const box = (el: string, b: ElBox["box"], o: Partial<ElBox> = {}): ElBox => ({
  el,
  parent: "header",
  box: b,
  bar: true,
  ...o,
});

describe("UX1-0b H-19..H-24 checks", () => {
  it("UX1-0b H-19 clipped text is found, and an ellipsis passes only on user content with its tooltip and full name", () => {
    const clipped = clipFindings(
      text({ hides: [true, false], client: [60, 20], scroll: [90, 20] }),
      RUN,
    );
    expect(kinds(clipped)).toEqual(["clipped"]);
    expect(clipped[0]?.measured).toBeCloseTo(60 / 90, 2);
    expect(
      clipFindings(text({ hides: [true, false], client: [60, 20], scroll: [61, 20] }), RUN),
    ).toEqual([]);
    const cut = {
      hides: [true, false] as const,
      client: [60, 20] as const,
      scroll: [90, 20] as const,
    };
    const whole = "main.typ";
    expect(
      clipFindings(
        text({ ...cut, ellipsis: true, user: true, text: whole, tooltip: whole, name: whole }),
        RUN,
      ),
    ).toEqual([]);
    expect(kinds(clipFindings(text({ ...cut, ellipsis: true }), RUN))).toEqual(["truncated"]);
    // Chrome text stays truncated even with its whole text in its tooltip and name: only user content may.
    const chrome = "⁅Ŝĥåŕé⁆";
    expect(
      kinds(clipFindings(text({ ...cut, ellipsis: true, tooltip: chrome, name: chrome }), RUN)),
    ).toEqual(["truncated"]);
    expect(
      kinds(clipFindings(text({ ...cut, ellipsis: true, user: true, text: whole }), RUN)),
    ).toEqual(["truncated"]);
  });

  it("UX1-0b H-20 sibling boxes of a bar that intersect overlap", () => {
    const a = box("a", [0, 0, 40, 30]);
    const b = box("b", [36, 0, 76, 30]);
    const found = overlapFindings([a, b], RUN);
    expect(kinds(found)).toEqual(["overlap"]);
    expect(found[0]?.measured).toBeCloseTo(1 - (4 * 30) / (40 * 30), 2);
    expect(overlapFindings([a, box("b", [40.5, 0, 80, 30])], RUN)).toEqual([]);
    expect(overlapFindings([a, { ...b, parent: "other" }], RUN)).toEqual([]);
    expect(
      overlapFindings(
        [
          { ...a, bar: false },
          { ...b, bar: false },
        ],
        RUN,
      ),
    ).toEqual([]);
  });

  it("UX1-0b H-21 a box outside the window overflows unless a scrolling ancestor holds it", () => {
    const out = overflowFindings([box("insert.menu", [620, 0, 671, 30])], 640, RUN);
    expect(kinds(out)).toEqual(["overflow"]);
    expect(out[0]?.measured).toBeCloseTo(20 / 51, 2);
    expect(
      overflowFindings([box("x", [620, 0, 671, 30], { scroller: [0, 0, 640, 300] })], 640, RUN),
    ).toEqual([]);
    expect(
      overflowFindings([box("x", [620, 0, 671, 30], { scroller: [0, 0, 700, 300] })], 640, RUN),
    ).not.toEqual([]);
    expect(overflowFindings([box("x", [0, 0, 640, 30])], 640, RUN)).toEqual([]);
  });

  it("UX1-0b H-22 chrome text and attributes without markers are unmarked, fixture values compared whole", () => {
    const fixture = new Set(["main.typ", "P"]);
    const found = markerFindings(
      [
        { el: "a", where: "text", text: "Partager" },
        { el: "b", where: "aria-label", text: "Fermer" },
        { el: "c", where: "text", text: "main.typ" },
        { el: "d", where: "text", text: "P" },
        { el: "e", where: "text", text: "1 234 %" },
        { el: "f", where: "title", text: "⁅Ŝĥåŕé⁆" },
        { el: "g", where: "text", text: "main.typ2" },
      ],
      fixture,
      RUN,
    );
    expect(found.map((f) => `${f.el} ${f.kind}`).sort()).toEqual([
      "a unmarked",
      "b unmarked",
      "g unmarked",
    ]);
  });

  it("UX1-0b H-22 markers split in one node are concat, an unbalanced marker or a leading mark is cut", () => {
    const at = (t: string) =>
      kinds(markerFindings([{ el: "x", where: "text", text: t }], new Set(), RUN));
    expect(at("⁅å⁆ ⁅ƀ⁆")).toEqual(["concat"]);
    expect(at("⁅åƀç")).toEqual(["cut"]);
    expect(at("⁅́åƀ⁆")).toEqual(["cut"]);
    expect(at("⁅å\ud800⁆")).toEqual(["cut"]);
    expect(at("⁅åƀç⁆")).toEqual([]);
    // A message whose placeholder holds another message nests: composition, neither cut nor concat nor unmarked.
    expect(at("⁅⁅Ţýþšţ⁆ ƒöŕɱåţ⁆")).toEqual([]);
    expect(at("⁅⁅å⁆ ƀ⁆ ⁅ç⁆")).toEqual(["concat"]);
  });

  it("UX1-0b H-23 every box of the rtl run mirrors its ltr twin within 1 px", () => {
    const ltr = [box("a", [10, 0, 50, 30]), box("b", [60, 0, 100, 30])];
    const good = [box("a", [590, 0, 630, 30]), box("b", [540, 0, 580, 30])];
    expect(mirrorFindings(good, ltr, 640, RUN)).toEqual([]);
    expect(
      mirrorFindings([box("a", [590.8, 0, 630.8, 30]), good[1] as ElBox], ltr, 640, RUN),
    ).toEqual([]);
    const bad = mirrorFindings([box("a", [10, 0, 50, 30]), good[1] as ElBox], ltr, 640, RUN);
    expect(bad.map((f) => `${f.el} ${f.kind}`)).toEqual(["a mirror"]);
  });

  it("UX1-0b H-24 ink outside the clip box and wrapped text under 1.45 line height are found", () => {
    const ink = {
      el: "t",
      ink: [0, 20] as const,
      clip: [4, 20] as const,
      lines: 1,
      lineHeight: 20,
      fontSize: 14,
    };
    const clipped = inkFindings([ink], RUN);
    expect(kinds(clipped)).toEqual(["glyph-clip"]);
    expect(clipped[0]?.measured).toBeCloseTo(16 / 20, 2);
    expect(inkFindings([{ ...ink, clip: [0, 20] }], RUN)).toEqual([]);
    const wrapped = { ...ink, clip: [0, 40] as const, lines: 2, lineHeight: 14 * 1.1 };
    expect(kinds(inkFindings([wrapped], RUN))).toEqual(["line-height"]);
    expect(inkFindings([{ ...wrapped, lineHeight: 14 * 1.45 }], RUN)).toEqual([]);
    expect(kinds(inkFindings([{ ...wrapped, lineHeight: 14 * 1.3 }], RUN))).toEqual([
      "line-height",
    ]);
    expect(inkFindings([{ ...wrapped, lines: 1 }], RUN)).toEqual([]);
  });
});

describe("UX1-0b H-26 the list", () => {
  const finding = (el: string, kind: string, run: string, measured = 0.5): Finding => ({
    check: "H-19",
    el,
    run,
    kind,
    measured,
    limit: 1,
    detail: "",
  });
  const listed = (el: string, kind: string, runs: Record<string, number>): Listed => ({
    check: "H-19",
    el,
    kind,
    block: "UX1-1",
    limit: 1,
    runs,
    filed: "2026-11-30 UX1-0b test",
  });
  const chromium = new Set(["chromium"]);

  it("UX1-0b H-26 a finding of the new kinds follows the list: filed, only shrinks", () => {
    const list = [listed("a", "clipped", { [RUN]: 0.6 })];
    expect(
      compareFindings([finding("a", "clipped", RUN, 0.6)], list, chromium, "linux-host"),
    ).toEqual([]);
    expect(
      compareFindings([finding("a", "clipped", RUN, 0.4)], list, chromium, "linux-host"),
    ).not.toEqual([]);
    expect(
      compareFindings([finding("a", "clipped", RUN, 0.8)], list, chromium, "linux-host"),
    ).not.toEqual([]);
    expect(compareFindings([], list, chromium, "linux-host")).not.toEqual([]);
    expect(compareFindings([finding("b", "overlap", RUN)], [], chromium, "linux-host")).not.toEqual(
      [],
    );
    const { list: shrunk, unfiled } = shrinkList(
      list,
      [finding("a", "clipped", RUN, 0.8), finding("b", "cut", RUN)],
      chromium,
    );
    expect(shrunk[0]?.runs[RUN]).toBe(0.8);
    expect(unfiled.map((f) => f.el)).toEqual(["b"]);
  });

  it("UX1-0b H-26 each E compares and shrinks only its own runs, a locale run keyed state/theme/width/engine/platform/locale", () => {
    const FR = "shell.document/light/640/chromium/linux-host";
    const list = [listed("a", "clipped", { [RUN]: 0.6 }), listed("z", "contrast", { [FR]: 2 })];
    const locale = (run: string) => run.split("/").length === 6;
    // UX1-0b-E1 walks the locale runs only: the fr entry is out of its scope, neither vanished nor dropped.
    expect(
      compareFindings([finding("a", "clipped", RUN, 0.6)], list, chromium, "linux-host", locale),
    ).toEqual([]);
    const { list: kept } = shrinkList(list, [finding("a", "clipped", RUN, 0.6)], chromium, locale);
    expect(kept.find((l) => l.el === "z")?.runs[FR]).toBe(2);
    // UX1-0a-E1 walks the fr runs only: the locale entry is out of its scope.
    const fr = (run: string) => run.split("/").length === 5;
    expect(
      compareFindings([finding("z", "contrast", FR, 2)], list, chromium, "linux-host", fr),
    ).toEqual([]);
  });

  it("UX1-0b H-26 off the recording platform a locale run's fact carries its locale: one locale's fact hides no other's", () => {
    const TH = "shell.document/light/640/chromium/linux-host/th";
    const JA_CI = "shell.document/light/640/chromium/gh-ubuntu24/ja";
    const TH_CI = "shell.document/light/640/chromium/gh-ubuntu24/th";
    const list = [listed("t", "glyph-clip", { [TH]: 0.8 })];
    expect(
      compareFindings([finding("t", "glyph-clip", TH_CI, 0.3)], list, chromium, "gh-ubuntu24"),
    ).toEqual([]);
    expect(
      compareFindings([finding("t", "glyph-clip", JA_CI)], list, chromium, "gh-ubuntu24"),
    ).not.toEqual([]);
  });
});
