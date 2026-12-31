import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { TYPST } from "../../editor/format/testkit";
import FileCard from "../../ext/files/native/FileCard.svelte";
import ImageView from "../../ext/images/native/ImageView.svelte";
import { registry } from "../../extensions";
import { setLive } from "../../extensions/live.svelte";
import { loadLocale } from "../../i18n";
import { arrivalSentence } from "../../workspace/arrivalText";
import { workspace } from "../../workspace/workspace.svelte";
import ArrivalBanner from "../ArrivalBanner.svelte";
import { banners } from "../banners/banners.svelte";
import { cleanup, fakeEditor, render } from "../testkit.svelte";
import Sidebar from "./Sidebar.svelte";
import StatusBar from "./StatusBar.svelte";

// FM1c-1 (design spec §4.16.1): the words of an arrival are not announced as they change (AR-9), and the quota
// question takes the rank of a question among the banners (AR-8, L-8).

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

void registry;

beforeEach(() => loadLocale("fr"));
afterEach(() => {
  cleanup();
  workspace.quotaLater = false;
  Reflect.deleteProperty(workspace, "arrival");
});

function arrival(needsConfirmation: boolean, state = "receiving", refused: string[] = []) {
  Object.defineProperty(workspace, "arrival", {
    configurable: true,
    get: () => ({
      awaited: refused.length ? [] : [{ path: "a.png", hash: "aa", size: 100, held: 42, state }],
      files: 1,
      stored: 0,
      bytes: 100,
      receivedBytes: 42,
      refused,
      sizeFaults: [],
      limit: 6 * 1024 * 1024,
      needsConfirmation,
    }),
  });
}

it("FM1c1-AR9 neither the row nor the status item is in a region announced on change", () => {
  arrival(false);
  const editor = fakeEditor("a‸");
  setLive({ fileType: TYPST.id, text: true, main: true, previewOpen: false });
  const bar = render(StatusBar, {
    lang: TYPST,
    status: "alone",
    peerCount: 0,
    get editorState() {
      return editor.state;
    },
    info: undefined,
  });
  const side = render(Sidebar, { files: [], current: "main.typ", onOpen: () => {} });
  for (const el of [
    bar.querySelector('[data-el="status.arrival"]'),
    side.querySelector('[data-el="files.arrival"]'),
  ]) {
    expect(el).not.toBeNull();
    expect(el?.closest('[aria-live], [role="status"], [role="alert"]')).toBeNull();
  }
});

it("FM1c1-AR9 the view of a file on its way, whose percentage changes, is not announced either", async () => {
  arrival(false);
  const views = [
    render(ImageView, { path: "a.png", readImage: async () => undefined }),
    render(FileCard, { path: "a.png", failed: true, large: false, opening: { notice: false } }),
  ];
  await Promise.resolve();
  flushSync();
  for (const view of views) {
    const said = [...view.querySelectorAll("p")].find((p) => p.textContent?.includes("42 %"));
    expect(said).toBeDefined();
    expect(said?.closest('[aria-live], [role="status"], [role="alert"]')).toBeNull();
  }
});

it.each([
  ["failed", []],
  ["paused", []],
  ["refused", ["a.png"]],
])("FM1c1-AR9 the view of a file that is %s says so in one live region", async (state, refused) => {
  arrival(false, state, refused);
  const views = [
    render(ImageView, { path: "a.png", readImage: async () => undefined }),
    render(FileCard, { path: "a.png", failed: true, large: false, opening: { notice: false } }),
  ];
  await Promise.resolve();
  flushSync();
  for (const view of views) {
    const regions = view.querySelectorAll('[aria-live], [role="status"], [role="alert"]');
    expect(regions).toHaveLength(1);
    const sentence = regions[0]?.querySelector("p")?.textContent;
    expect(sentence).toBe(arrivalSentence({ kind: state as "failed" | "paused" | "refused" }));
  }
});

it("FM1c1-L8 the quota question is a question; « Plus tard » withdraws it", () => {
  arrival(true);
  render(ArrivalBanner, {});
  const shown = banners.all.find((e) => e.id === "quota");
  expect(shown?.cls).toBe("question");
  const banner = shown?.banner as { text: string; actions: { label: string; run: () => void }[] };
  expect(banner.text.replace(/\s/g, " ")).toBe("Ce projet dépasse 6 Mo. Recevoir le reste ?");
  banner.actions.find((a) => a.label === "Plus tard")?.run();
  flushSync();
  expect(banners.all.some((e) => e.id === "quota")).toBe(false);
});
