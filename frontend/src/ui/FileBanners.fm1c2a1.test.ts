import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { loadLocale } from "../i18n";
import { workspace } from "../workspace/workspace.svelte";
import { renderWithHost } from "./banners/withHost";
import FileBanners from "./FileBanners.svelte";
import { cleanup, click } from "./testkit.svelte";

// FM1c-2a1 (design spec §4.10.3, FO-9): the page says where her text is when the file she had open, not shared,
// became a node shown under another name. One plain sentence, both names, until she closes it.

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

beforeEach(async () => {
  await loadLocale("fr");
});
afterEach(() => {
  cleanup();
  workspace.fileBanners = [];
  vi.restoreAllMocks();
});

it("FM1c2a1-W5 FO-9 the banner names the file her text is in and the one it left, and « Fermer » ends it", () => {
  const ended = vi.spyOn(workspace, "dismissElsewhere").mockReturnValue();
  workspace.fileBanners = [{ kind: "elsewhere", path: "notes.md", at: "plan.md" }];
  const host = renderWithHost(FileBanners, {});
  flushSync();
  // The names are isolated for right-to-left text (MessageFormat 2): invisible marks around each.
  const said = host.textContent?.replace(/[\u2066-\u2069]/g, "") ?? "";
  expect(said).toContain("Votre texte est dans « plan.md », et non plus dans « notes.md ».");
  const close = [...host.querySelectorAll("button")].find(
    (b) => b.textContent?.trim() === "Fermer",
  );
  if (!close) throw new Error("no way to close the banner");
  click(close);
  expect(ended).toHaveBeenCalledWith("notes.md");
});
