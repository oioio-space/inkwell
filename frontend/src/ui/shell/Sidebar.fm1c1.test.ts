import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { loadLocale } from "../../i18n";
import { workspace } from "../../workspace/workspace.svelte";
import { cleanup, render } from "../testkit.svelte";
import Sidebar from "./Sidebar.svelte";

// FM1c-1 (design spec §4.16.1, AR-5, AR-9, AR-10): the rows of the panel « Fichiers » for files on their way or
// refused.

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

beforeEach(() => loadLocale("fr"));
afterEach(() => {
  cleanup();
  Reflect.deleteProperty(workspace, "arrival");
});

const file = (path: string, state: string, held = 0) => ({
  path,
  hash: path,
  size: 100,
  held,
  state,
});

it("FM1c1-S1 each state is said on the file's row; the bar is beside the button and names the file", () => {
  Object.defineProperty(workspace, "arrival", {
    configurable: true,
    get: () => ({
      awaited: [
        file("a.png", "receiving", 42),
        file("w.png", "waiting", 10),
        file("p.png", "paused"),
        file("f.png", "failed"),
      ],
      files: 4,
      stored: 0,
      bytes: 400,
      receivedBytes: 52,
      refused: ["big.mov"],
      sizeFaults: ["bad.pdf"],
      limit: 1,
      needsConfirmation: false,
    }),
  });
  const host = render(Sidebar, {
    files: [{ path: "main.typ", size: 1, main: true }],
    current: "main.typ",
    onOpen: () => {},
  });
  const item = (path: string) => host.querySelector(`[data-path="${path}"]`)?.closest("li");
  const text = (path: string) => item(path)?.textContent?.replace(/\s+/g, " ") ?? "";

  expect(text("a.png")).toContain("42 %");
  expect(text("w.png")).toContain("En attente d'une personne qui l'a");
  expect(text("p.png")).toContain("En pause");
  expect(text("f.png")).toContain("Impossible d'écrire sur ce disque");
  expect(text("big.mov")).toContain("Pas sur cet appareil : trop gros");
  expect(text("bad.pdf")).toContain("Pas sur cet appareil : endommagé chez son auteur");

  const bar = item("a.png")?.querySelector('[role="progressbar"]');
  expect(bar?.getAttribute("aria-valuenow")).toBe("42");
  const by = bar?.getAttribute("aria-labelledby");
  const name = bar?.getAttribute("aria-label") ?? document.getElementById(by ?? "")?.textContent;
  expect(name).toContain("a.png");
  expect(bar?.closest("button"), "beside the button, not inside").toBeNull();
  expect(item("big.mov")?.querySelector('[role="progressbar"]')).toBeNull();
});
