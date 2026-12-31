import { blobContentString, toHex } from "@inkwell/protocol";
import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { loadLocale } from "../../i18n";
import type { BlobVersion } from "../../workspace/files.svelte";
import { workspace } from "../../workspace/workspace.svelte";
import { cleanup, render } from "../testkit.svelte";
import BlobVersions from "./BlobVersions.svelte";

// FM1c-1 (design spec §4.16.1, AR-7): while Go has not answered for the last tree, the current version says nothing
// of this device.

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

beforeEach(() => loadLocale("fr"));
afterEach(() => {
  vi.restoreAllMocks();
  cleanup();
  Reflect.deleteProperty(workspace, "arrival");
});

it("FM1c1-AR7e a stale answer of Go says nothing of the current version", async () => {
  const hash = toHex(new Uint8Array(32).fill(7));
  const current: BlobVersion = {
    id: "1@ab",
    content: blobContentString({ hash, size: 10 }),
    hash,
    size: 10,
    time: 0,
    by: { actor: "ab", name: "Bob", index: 1, color: "", peer: "b", mine: false, known: true },
    current: true,
    over: "",
    gone: false,
  };
  Object.defineProperty(workspace, "arrival", {
    configurable: true,
    get: () => ({
      awaited: [],
      files: 1,
      stored: 0,
      bytes: 10,
      receivedBytes: 0,
      refused: [],
      sizeFaults: [],
      limit: 1,
      needsConfirmation: false,
      stale: true,
    }),
  });
  vi.spyOn(workspace, "blobVersions").mockReturnValue([current]);
  vi.spyOn(workspace, "blobsHeld").mockResolvedValue([false]);
  const el = render(BlobVersions, { path: "logo.png" });
  await Promise.resolve();
  await Promise.resolve();
  flushSync();
  expect(el.querySelector('[role="option"]')?.textContent).not.toContain("Pas sur cet appareil");
});
