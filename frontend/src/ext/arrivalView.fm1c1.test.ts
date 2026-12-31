import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { loadLocale } from "../i18n";
import { cleanup, render } from "../ui/testkit.svelte";
import { workspace } from "../workspace/workspace.svelte";
import FileCard from "./files/native/FileCard.svelte";
import ImageView from "./images/native/ImageView.svelte";

// FM1c-1 (design spec §4.16.1, AR-7): opening a file on its way says so, never « Ce fichier ne peut pas être ouvert ».

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

beforeEach(() => loadLocale("fr"));
afterEach(() => {
  cleanup();
  Reflect.deleteProperty(workspace, "arrival");
});

it("FM1c1-AR7d the view of an awaited file says it is being received", async () => {
  Object.defineProperty(workspace, "arrival", {
    configurable: true,
    get: () => ({
      awaited: [{ path: "a.png", hash: "aa", size: 100, held: 42, state: "receiving" }],
      files: 1,
      stored: 0,
      bytes: 100,
      receivedBytes: 42,
      refused: [],
      sizeFaults: [],
      limit: 1,
      needsConfirmation: false,
    }),
  });
  const image = render(ImageView, { path: "a.png", readImage: async () => undefined });
  const card = render(FileCard, {
    path: "a.png",
    failed: true,
    large: false,
    opening: { notice: false },
  });
  await Promise.resolve();
  await Promise.resolve();
  for (const view of [image, card]) {
    const text = view.textContent?.replace(/\s+/g, " ");
    expect(text).not.toContain("Ce fichier ne peut pas être ouvert");
    expect(text).toContain("Réception… 42 %");
  }
});
