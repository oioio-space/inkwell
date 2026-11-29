// Block I18N1-b rule L-8 (docs/plans/2026-11-29-i18n1b-language.md): the « Langue de l'interface » row.
import { flushSync } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render } from "../testkit.svelte";
import { languageOptions, ownName, SYSTEM } from "./language";
import Preferences from "./Preferences.svelte";

const state = {
  choice: SYSTEM,
  system: "fr",
  offered: ["de", "en", "fr"],
  lang: "fr",
  dir: "ltr",
  chain: ["fr", "en"],
  version: 0,
};
const set = vi.fn(async (choice: string) => ({
  ...state,
  choice,
  lang: choice === SYSTEM ? "fr" : choice,
}));

vi.mock("../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  LanguageService: { State: async () => state, Set: (c: string) => set(c) },
}));

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = function showModal() {
    this.setAttribute("open", "");
  };
  HTMLDialogElement.prototype.close = function close() {
    this.removeAttribute("open");
  };
});
afterEach(cleanup);

describe("I18N1-b L-8", () => {
  it("I18N1b L-8 the language row offers the system's language first, then each complete language by its own name", async () => {
    expect(languageOptions(state, "fr")).toEqual([
      { value: SYSTEM, label: "Langue du système (Français)" },
      { value: "de", label: "Deutsch" },
      { value: "en", label: "English" },
      { value: "fr", label: "Français" },
    ]);
    expect(ownName("en")).toBe("English");
    // In the dialog: the last section, its own select after the two of the other sections.
    const host = render(Preferences, { open: true });
    await vi.waitFor(() => expect(host.querySelectorAll("select")[2]?.disabled).toBe(false));
    const select = host.querySelectorAll<HTMLSelectElement>("select")[2] as HTMLSelectElement;
    expect([...select.options].map((o) => o.textContent)).toEqual([
      "Langue du système (Français)",
      "Deutsch",
      "English",
      "Français",
    ]);
    expect(select.value).toBe(SYSTEM);
    expect(select.closest("label")?.textContent).toContain("Langue de l'interface");
    select.value = "en";
    select.dispatchEvent(new Event("change", { bubbles: true }));
    flushSync();
    await vi.waitFor(() => expect(set).toHaveBeenCalledWith("en"));
  });
});
