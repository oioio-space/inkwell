// Independent review of the K items (ED1 §9), items 9 and 16: one banner host.
import { Repo } from "@automerge/automerge-repo";
import { flushSync } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import { t } from "../../i18n";
import { workspace } from "../../workspace/workspace.svelte";
import HistoryBars from "../history/HistoryBars.svelte";
import { history } from "../history/history.svelte";
import LargeFileBanner from "../LargeFileBanner.svelte";
import { cleanup, render } from "../testkit.svelte";
import BannerHost from "./BannerHost.svelte";
import { renderWithHost } from "./withHost";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: { Members: async () => [] },
}));

afterEach(() => {
  workspace.variant = undefined;
  cleanup();
});

it("ED1 K review 9: the banner of a variant being edited is the banner host's, never one of the history's own", () => {
  const host = render(BannerHost, {});
  const bars = render(HistoryBars, {});
  history.variantName = "essai";
  workspace.variant = new Repo({ isEphemeral: true }).create({ text: "v" }) as never;
  flushSync();
  const sentence = t("history.variant.editing", { name: "essai" });
  expect(host.textContent).toContain(sentence);
  expect(bars.textContent).not.toContain(sentence);
  const back = [...host.querySelectorAll("button")].find(
    (b) => b.textContent?.trim() === t("history.variant.back"),
  );
  expect(back, "its action is the host's").toBeDefined();
});

it("ED1 K review 16: renderWithHost gives the container of the host and its source, so a test sees nothing else on the page", () => {
  const stray = document.createElement("p");
  stray.textContent = "another component's text";
  document.body.append(stray);
  const host = renderWithHost(LargeFileBanner, {});
  expect(host).not.toBe(document.body);
  expect(host.contains(stray)).toBe(false);
  expect(host.querySelector('[role="status"]')).not.toBeNull();
});
