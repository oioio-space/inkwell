import { describe, expect, it } from "vitest";
import {
  forcedHidden,
  headerExtras,
  headerOrder,
  openOverlay,
  STATUS_TEXT,
  sidebarToggle,
  windowState,
} from "./windowState";

// E2E4g (docs/plans/2026-12-16-e2e4g-header-and-sides-fit.md §2): the window states of spec §3.4 and what each decides.

describe("window states", () => {
  it("E2E4g-1u the states change at 1200, 900 and 560 px, each bound belonging to the wider state", () => {
    const at = (w: number) => windowState(w);
    expect([at(1920), at(1200)]).toEqual(["wide", "wide"]);
    expect(at(1199)).toBe("medium");
    expect(at(900)).toBe("medium");
    expect(at(899)).toBe("narrow");
    expect(at(560)).toBe("narrow");
    expect(at(559)).toBe("tiny");
    expect(at(360)).toBe("tiny");
  });
});

const ITEMS = [
  { id: "app.preview", group: "view" },
  { id: "typst.present", group: "view" },
  { id: "app.review", group: "review" },
];

describe("the header's drop order and menu", () => {
  it("E2E4g-2u the header drops the view group from its end, then people, then review, then the status text", () => {
    expect(headerOrder(ITEMS)).toEqual([
      "typst.present",
      "app.preview",
      "app.people",
      "app.review",
      STATUS_TEXT,
    ]);
    // Without the commands a file type adds, the rest keeps its order.
    expect(headerOrder([{ id: "app.preview", group: "view" }])).toEqual([
      "app.preview",
      "app.people",
      STATUS_TEXT,
    ]);
  });

  it("E2E4g-2u the tiny header forces every command out, never the status text, other states force nothing", () => {
    const order = headerOrder(ITEMS);
    expect(forcedHidden("tiny", order)).toEqual([
      "typst.present",
      "app.preview",
      "app.people",
      "app.review",
    ]);
    for (const s of ["wide", "medium", "narrow"] as const)
      expect(forcedHidden(s, order)).toEqual([]);
  });

  it("E2E4g-2u the menu lists the hidden commands it does not list yet, once each, the status text never", () => {
    const hidden = ["app.preview", "app.people", "app.review", STATUS_TEXT, "app.review"];
    expect(headerExtras(hidden, ["app.preview", "app.about"])).toEqual([
      "app.people",
      "app.review",
    ]);
    expect(headerExtras([], ["app.preview"])).toEqual([]);
    expect(headerExtras(["app.preview"], ["app.preview"])).toEqual([]);
  });
});

describe("overlays", () => {
  const none = { files: false, drawer: false };

  it("E2E4g-3u below 900 px one overlay is open at a time, in either order", () => {
    for (const s of ["narrow", "tiny"] as const) {
      expect(openOverlay({ files: false, drawer: true }, "files", s)).toEqual({
        files: true,
        drawer: false,
      });
      expect(openOverlay({ files: true, drawer: false }, "drawer", s)).toEqual({
        files: false,
        drawer: true,
      });
      expect(openOverlay(none, "files", s)).toEqual({ files: true, drawer: false });
    }
  });

  it("E2E4g-3u from 900 px the files side and the drawer stay open together", () => {
    for (const s of ["wide", "medium"] as const) {
      expect(openOverlay({ files: true, drawer: false }, "drawer", s)).toEqual({
        files: true,
        drawer: true,
      });
      expect(openOverlay({ files: false, drawer: true }, "files", s)).toEqual({
        files: true,
        drawer: true,
      });
    }
  });

  it("E2E4g-3u a press on the files button below 900 px never writes the per-project setting", () => {
    expect(sidebarToggle("wide")).toBe("setting");
    expect(sidebarToggle("medium")).toBe("setting");
    expect(sidebarToggle("narrow")).toBe("session");
    expect(sidebarToggle("tiny")).toBe("session");
  });
});
