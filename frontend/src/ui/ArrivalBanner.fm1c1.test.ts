import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { loadLocale } from "../i18n";
import { workspace } from "../workspace/workspace.svelte";
import ArrivalBanner from "./ArrivalBanner.svelte";
import { renderWithHost } from "./banners/withHost";
import { cleanup, click } from "./testkit.svelte";

// FM1c-1 (design spec §4.16.1, AR-8; walkthrough UX-FM1c1-7): the answers to the quota question keep the focus. After
// « Plus tard » it goes to the status item that brings the question back, after « Recevoir le reste » to where she was.

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

beforeEach(() => {
  loadLocale("fr");
  Object.defineProperty(workspace, "arrival", {
    configurable: true,
    get: () => ({ awaited: [], needsConfirmation: true, limit: 1024 }),
  });
});
afterEach(() => {
  cleanup();
  workspace.quotaLater = false;
  Reflect.deleteProperty(workspace, "arrival");
  vi.restoreAllMocks();
});

/** The banner, a place she was, and the status item that stands for a pause. */
function page() {
  const where = document.createElement("input");
  const status = document.createElement("button");
  status.dataset.el = "status.arrival";
  document.body.append(where, status);
  const host = renderWithHost(ArrivalBanner, {});
  flushSync();
  where.focus();
  const button = (name: string) => {
    const found = [...host.querySelectorAll("button")].find((b) => b.textContent?.trim() === name);
    if (!found) throw new Error(`no button « ${name} »`);
    found.focus();
    return found;
  };
  return { where, status, button };
}

it("FM1c1-F1 « Plus tard » moves the focus to the status item", () => {
  const { status, button } = page();
  click(button("Plus tard"));
  expect(document.activeElement).toBe(status);
});

it("FM1c1-F2 « Recevoir le reste » gives the focus back to where she was", () => {
  vi.spyOn(workspace, "receiveRest").mockResolvedValue();
  const { where, button } = page();
  click(button("Recevoir le reste"));
  expect(document.activeElement).toBe(where);
});

it("FM1c1-F3 when where she was is hidden, « Recevoir le reste » gives the focus to the content", () => {
  vi.spyOn(workspace, "receiveRest").mockResolvedValue();
  const { where, button } = page();
  const content = document.createElement("div");
  content.className = "file-view";
  content.tabIndex = -1;
  document.body.append(content);
  // What a hidden element does in a browser: happy-dom lays nothing out and would focus it.
  where.focus = () => {};
  click(button("Recevoir le reste"));
  expect(document.activeElement).toBe(content);
});
