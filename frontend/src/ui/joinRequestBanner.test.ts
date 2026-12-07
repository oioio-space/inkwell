import { afterEach, describe, expect, it, vi } from "vitest";
import type { JoinRequest } from "../../bindings/github.com/oioio-space/inkwell/internal/app/models";
import { withMutant } from "../mutant";
import { renderWithHost } from "./banners/withHost";
import { inviteRequests } from "./inviteRequests.svelte";
import JoinRequestBanner from "./JoinRequestBanner.svelte";
import { cleanup, click } from "./testkit.svelte";

const rows: JoinRequest[] = [
  { id: 1, peer: "a", name: "Ana", words: ["a1", "a2", "a3", "a4"] },
  { id: 2, peer: "b", name: "Bo", words: ["b1", "b2", "b3", "b4"] },
];
afterEach(() => {
  cleanup();
  inviteRequests.replace([]);
  vi.clearAllMocks();
});

async function check(Component: typeof JoinRequestBanner) {
  const onOpen = vi.fn();
  const root = renderWithHost(Component, { requests: rows, onOpen });
  expect(root.textContent).toContain("Ana");
  const actions = [...root.querySelectorAll('[data-el="banner.action"]')];
  expect(actions, "M11 banner should have one action").toHaveLength(1);
  const [action] = actions;
  if (!action) throw new Error("the banner has no action");
  expect(action.textContent).toContain("Comparer les mots");
  expect(root.textContent).not.toContain("Accepter");
  click(action);
  expect(onOpen).toHaveBeenCalledOnce();
}

describe("joinRequestBanner question", () => {
  it("opens the dialog with one action and never offers acceptance", async () => {
    await check(JoinRequestBanner);
  });

  it("M11 keeps the question banner free of an accept action", async () => {
    await expect(
      withMutant<{ default: typeof JoinRequestBanner }, void>(
        "ui/JoinRequestBanner.svelte",
        "M11",
        'actions: [{ label: t("banner.joinRequest.open"), run: onOpen }]',
        'actions: [{ label: t("banner.joinRequest.open"), run: onOpen }, { label: "Accepter", run: onOpen }]',
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("M11 banner should have one action");
  });
});
