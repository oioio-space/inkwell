import { flushSync } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import { type Locale, switchLanguage } from "../i18n";
import { workspace } from "../workspace/workspace.svelte";
import { banners } from "./banners/banners.svelte";
import { renderWithHost } from "./banners/withHost";
import FileBanners from "./FileBanners.svelte";
import { cleanup } from "./testkit.svelte";

// FM1b-4k (docs/protocol/spec.md §4.10.1, FD-4 « Attente »): a person who may not write is told that what she typed is
// kept here and will join her file. One plain sentence, nothing to press: it ends by itself.

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

const speak = (lang: Locale) => switchLanguage({ lang, dir: "ltr", chain: [lang] });

afterEach(async () => {
  cleanup();
  workspace.fileBanners = [];
  await speak("fr");
});

const SAID: [Locale, string][] = [
  [
    "fr",
    "Ce que vous avez tapé dans notes.md est gardé sur cet appareil : le texte rejoindra le fichier dès que vous " +
      "pourrez de nouveau modifier ce projet.",
  ],
  [
    "en",
    "What you typed in notes.md is kept on this device: it will join the file as soon as you can edit this project " +
      "again.",
  ],
];

for (const [locale, text] of SAID)
  it(`FM1b4k-D3 FD-4 the banner says that her text waits, and that nothing is asked of her (${locale})`, async () => {
    await speak(locale);
    workspace.fileBanners = [{ kind: "waiting", path: "notes.md" }];
    const host = renderWithHost(FileBanners, {});
    flushSync();
    // The names are isolated for right-to-left text (MessageFormat 2): invisible marks around each.
    expect(host.textContent?.replace(/[\u2066-\u2069]/g, "") ?? "").toContain(text);
    expect(host.querySelectorAll("button")).toHaveLength(0);
  });

it("FM1b4k-D6 FD-4 under the access banner: it is the one on screen about the file shown, behind it about another", () => {
  const withdraw = banners.post("access", "blocking", { text: "Read only" });
  workspace.fileBanners = [{ kind: "waiting", path: "notes.md" }];
  const shown = workspace.current;
  const host = renderWithHost(FileBanners, {});
  const order = (current: string) => {
    workspace.current = current;
    flushSync();
    expect(host.querySelector('[data-el="banner.more"]'), "the other one").not.toBeNull();
    return [banners.shown?.id, ...banners.others.map((e) => e.id)];
  };
  expect(order("notes.md")).toEqual(["file:waiting:notes.md", "access"]);
  expect(host.querySelector('[role="alert"]')?.textContent).toContain("notes.md");
  expect(order("main.typ")).toEqual(["access", "file:waiting:notes.md"]);
  // A person the list no longer names: her way back (ask for an invitation) is on the access banner.
  for (const standing of ["removed", "notNamed"] as const) {
    workspace.standing = standing;
    expect(order("notes.md"), standing).toEqual(["access", "file:waiting:notes.md"]);
  }
  workspace.standing = "member";
  workspace.current = shown;
  withdraw();
});
