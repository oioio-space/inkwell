import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { loadLocale } from "../../../i18n";
import { cleanup, render } from "../../../ui/testkit.svelte";
import type { Arrival, ArrivalFile } from "../../../workspace/arrival";
import { workspace } from "../../../workspace/workspace.svelte";
import ImageView from "./ImageView.svelte";

// FM1c-1 (design spec §4.16.1, AR-7): a picture opened while it arrives keeps the keyboard focus when it lands.

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

const arrival = (...awaited: ArrivalFile[]): Arrival => ({
  awaited,
  files: 1,
  stored: 0,
  bytes: 100,
  receivedBytes: 42,
  refused: [],
  sizeFaults: [],
  limit: 1,
  needsConfirmation: false,
});
const receiving: ArrivalFile = {
  path: "a.png",
  hash: "aa",
  size: 100,
  held: 42,
  state: "receiving",
};

const settle = async () => {
  for (let i = 0; i < 5; i++) await Promise.resolve();
  flushSync();
};
const focusView = (view: HTMLElement) => {
  const el = view.querySelector<HTMLElement>(".file-view");
  el?.focus();
  expect(document.activeElement).toBe(el);
  return el;
};

beforeEach(() => loadLocale("fr"));
afterEach(() => {
  cleanup();
  workspace.arrival = undefined;
});

it("FM1c1-AR7 the focus stays when the awaited picture lands", async () => {
  workspace.arrival = arrival(receiving);
  let url: string | undefined;
  const view = render(ImageView, { path: "a.png", readImage: async () => url });
  await settle();
  const focused = focusView(view);
  url = "data:image/png;base64,AA";
  workspace.arrival = arrival();
  flushSync();
  await settle();
  expect(view.querySelector("img")).not.toBeNull();
  expect(document.activeElement).toBe(focused);
});

it("FM1c1-AR7 the focus stays when a picture that was loading is shown", async () => {
  let done = (_url: string) => {};
  const view = render(ImageView, {
    path: "a.png",
    readImage: () => new Promise<string>((resolve) => (done = resolve)),
  });
  const focused = focusView(view);
  done("data:image/png;base64,AA");
  await settle();
  expect(view.querySelector("img")).not.toBeNull();
  expect(focused?.getAttribute("role")).toBeNull();
  expect(document.activeElement).toBe(focused);
});
