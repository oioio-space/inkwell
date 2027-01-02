import { flushSync } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import { loadLocale } from "../i18n";
import { workspace } from "../workspace/workspace.svelte";
import { renderWithHost } from "./banners/withHost";
import FileBanners from "./FileBanners.svelte";
import { notice } from "./notice.svelte";
import { cleanup } from "./testkit.svelte";

// FM1b-4n1 (docs/design/spec.md §5.7, GF-4; docs/protocol/spec.md §4.10.1, FD-4 « Fichier parti »): what she reads
// while her words wait for a file that is gone, and what she can do of them.

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

afterEach(() => {
  cleanup();
  workspace.fileBanners = [];
  notice.hide();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

/** The banner of a text that waits for lettre.md is up, in French; its sentence, its buttons, and a click on one. */
async function up(free: boolean | undefined) {
  await loadLocale("fr");
  const banner = { kind: "waitingGone", path: "lettre.md", text: "HERS x\n", free };
  workspace.fileBanners = [banner as never];
  const host = renderWithHost(FileBanners, {});
  flushSync();
  const buttons = () => [...host.querySelectorAll("button")].filter((b) => b.textContent?.trim());
  const click = async (label: string) => {
    buttons()
      .find((b) => b.textContent?.trim() === label)
      ?.click();
    for (let i = 0; i < 20; i++) await Promise.resolve();
  };
  const text = (host.textContent ?? "").replace(/[\u2068\u2069]/g, "");
  /** What the toast says, and how. */
  const said = () => [notice.text.replace(/[\u2068\u2069]/g, ""), notice.role];
  return { host, text, labels: buttons().map((b) => b.textContent?.trim()), click, said };
}
/** The system clipboard takes what is copied, or refuses it. */
function clipboard(write: (text: string) => Promise<void>) {
  const copied = vi.fn(write);
  vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText: copied } });
  return copied;
}

it("FM1b4n1-B1 FD-4 her words that wait: said, with « Recréer » and « Copier le texte », which says so", async () => {
  const recreate = vi.fn(async () => "made");
  Object.assign(workspace, { recreateGone: recreate });
  const copied = clipboard(async () => {});
  const { text, click, said } = await up(true);
  expect(text).toContain(
    "Ce que vous avez tapé dans lettre.md est gardé sur cet appareil : ce fichier n'est plus à sa place sur le disque.",
  );
  await click("Copier le texte");
  expect(copied.mock.calls).toEqual([["HERS x\n"]]);
  expect(said()).toEqual(["Copié", "status"]);
  await click("Recréer");
  expect(recreate.mock.calls).toEqual([["lettre.md"]]);
});

it("FM1b4n1-B2 FD-4 another file has the name: no « Recréer »", async () => {
  const { labels } = await up(false);
  expect(labels).toEqual(["Copier le texte", "Oublier ce texte"]);
});

it("FM1b4n1-B3 FD-4 the copy is refused: she is told, before she relies on it", async () => {
  clipboard(() => Promise.reject(new Error("denied")));
  const { click, said } = await up(false);
  await click("Copier le texte");
  expect(said()).toEqual(["Impossible de copier", "alert"]);
});

it("FM1b4n1-B4 FD-4 « Recréer » wrote nothing: she is told why, and that her text is still kept", async () => {
  const recreate = vi.fn(async () => "taken");
  Object.assign(workspace, { recreateGone: recreate });
  const { click, said } = await up(true);
  await click("Recréer");
  expect(said()).toEqual([
    "lettre.md est maintenant le nom d'un autre fichier : rien n'a été écrit, et votre texte reste gardé.",
    "alert",
  ]);
  recreate.mockRejectedValue(new Error("no space left"));
  await click("Recréer");
  expect(said()).toEqual(["Impossible de recréer lettre.md. Votre texte reste gardé.", "alert"]);
});

it("FM1b4n1-B5 FD-4 « Oublier ce texte » destroys words: asked first, and nothing on a no", async () => {
  const forget = vi.fn(async () => {});
  Object.assign(workspace, { forgetGone: forget });
  const { host, click } = await up(true);
  const dialog = () => host.querySelector("dialog");
  await click("Oublier ce texte");
  flushSync();
  const asked = (dialog()?.textContent ?? "").replace(/[\u2068\u2069]/g, "");
  expect(asked).toContain("Oublier ce que vous avez tapé dans lettre.md ?");
  expect(asked).toContain(
    "Ce texte sera effacé de cet appareil. Vous ne pourrez pas le retrouver.",
  );
  expect(forget, "asked first").not.toHaveBeenCalled();
  const answers = () => [...(dialog()?.querySelectorAll("button") ?? [])];
  expect(answers().map((b) => b.textContent?.trim())).toEqual(["Annuler", "Oublier ce texte"]);
  answers()[0]?.click();
  flushSync();
  expect([dialog(), forget.mock.calls.length], "« Annuler » forgets nothing").toEqual([null, 0]);
  await click("Oublier ce texte");
  flushSync();
  answers()[1]?.click();
  flushSync();
  await Promise.resolve();
  expect(forget.mock.calls).toEqual([["lettre.md", "HERS x\n"]]);
  expect(dialog()).toBeNull();
});

it("FM1b4n1-B6 FD-4 « Oublier ce texte » could not erase it: she is told that it is still kept", async () => {
  const forget = vi.fn(() => Promise.reject(new Error("no space left")));
  Object.assign(workspace, { forgetGone: forget });
  const { host, click, said } = await up(true);
  await click("Oublier ce texte");
  flushSync();
  [...(host.querySelector("dialog")?.querySelectorAll("button") ?? [])][1]?.click();
  flushSync();
  for (let i = 0; i < 20; i++) await Promise.resolve();
  expect(said()).toEqual([
    "Impossible d'oublier ce que vous avez tapé dans lettre.md. Ce texte reste gardé.",
    "alert",
  ]);
});

it("FM1b4n1-B7 FD-4 another file has the name: said; Go not answering says nothing of it", async () => {
  const other = await up(false);
  expect(other.text).toContain(
    "Ce que vous avez tapé dans lettre.md est gardé sur cet appareil : un autre fichier porte maintenant ce nom.",
  );
  cleanup();
  const unknown = await up(undefined);
  expect(unknown.text).toContain("ce fichier n'est plus à sa place sur le disque.");
  expect(unknown.labels).toEqual(["Copier le texte", "Oublier ce texte"]);
});
