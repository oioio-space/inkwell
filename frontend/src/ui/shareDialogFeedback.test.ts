import { flushSync } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Session } from "../../bindings/github.com/oioio-space/inkwell/internal/app/index";
import type { JoinRequest } from "../../bindings/github.com/oioio-space/inkwell/internal/app/models";
import { withMutant } from "../mutant";
import { workspace } from "../workspace/workspace.svelte";
import { inviteRequests } from "./inviteRequests.svelte";
import { notice } from "./notice.svelte";
import ShareDialog from "./ShareDialog.svelte";
import ShareDialogTestHarness from "./ShareDialogTestHarness.svelte";
import { cleanup, click, render } from "./testkit.svelte";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {
    Invite: vi.fn(),
    InvitationState: vi.fn(async () => "none"),
    Join: vi.fn(),
    Nearby: vi.fn(async () => []),
    OwnWords: vi.fn(async () => []),
    Ask: vi.fn(),
    Answer: vi.fn(async () => undefined),
    Visible: vi.fn(async () => false),
    VisibleUntil: vi.fn(async () => ""),
    SetVisible: vi.fn(),
    SetVisibleName: vi.fn(async () => undefined),
  },
}));

const ana: JoinRequest = { id: 1, peer: "a", name: "Ana", words: ["a1", "a2", "a3", "a4"] };
const bo: JoinRequest = { id: 2, peer: "b", name: "Bo", words: ["b1", "b2", "b3", "b4"] };
const polite = (root: ParentNode) =>
  root.querySelector('[aria-live="polite"]')?.textContent?.trim() ?? "";
const pressed = (root: ParentNode, id: string) => {
  click(root.querySelector(`[data-testid="${id}"]`) as Element);
  flushSync();
};

beforeEach(() => {
  inviteRequests.replace([ana, bo]);
  notice.hide();
});
afterEach(() => {
  cleanup();
  inviteRequests.replace([]);
  inviteRequests.clearOutcomes();
  notice.hide();
  vi.clearAllMocks();
});

describe("share dialog feedback", () => {
  it("ASK-UX9 an answer is told inside the open dialog, an expiry after it closed is a toast, and nothing stale is shown at the next opening", async () => {
    const root = render(ShareDialogTestHarness, {});
    flushSync();
    // Open: the answer replaces the row, in the dialog.
    click(root.querySelector('[data-testid="refuse-1"]') as Element);
    await vi.waitFor(() => expect(polite(root)).toBe("Demande de Ana refusée."));
    expect(notice.text).toBe("");
    // Closed: the dialog keeps nothing, and an expiry now has no dialog to show it in.
    pressed(root, "harness-close");
    expect(inviteRequests.outcomes).toEqual([]);
    inviteRequests.expired(bo);
    expect(notice.text).toBe("La demande de Bo a expiré sans réponse.");
    expect(inviteRequests.outcomes).toEqual([]);
    // Reopened: no stale status.
    inviteRequests.replace([]);
    pressed(root, "harness-open");
    expect(root.textContent).not.toContain("refusée");
    expect(root.textContent).not.toContain("a expiré");
    expect(Session.Answer).toHaveBeenCalledOnce();
  });
  it("UX-S7-4b a person who cannot invite reads why once, not once per row", () => {
    vi.spyOn(workspace, "inviteState", "get").mockReturnValue("nonAdmin");
    const root = render(ShareDialogTestHarness, {});
    flushSync();
    const said = root.textContent?.split("Seul un admin peut inviter quelqu'un.").length ?? 0;
    expect(said - 1).toBe(1);
    expect(root.querySelector('[data-testid="nearby-visible"]')?.hasAttribute("disabled")).toBe(
      true,
    );
    expect(root.querySelector('[data-testid="nearby-host"]')?.textContent).toContain(
      "Visible à proximité",
    );
  });
  it("S10n gives every change of the chosen name to Go at once", async () => {
    const check = async (Component: typeof ShareDialog) => {
      const root = render(Component, { open: true });
      flushSync();
      const field = root.querySelector('[data-el="share.name"]') as HTMLInputElement;
      const names: [string, string][] = [
        ["Léa", "Léa"],
        ["", ""],
      ];
      for (const [typed, given] of names) {
        vi.mocked(Session.SetVisibleName).mockClear();
        field.value = typed;
        field.dispatchEvent(new Event("change", { bubbles: true }));
        flushSync();
        expect(
          vi.mocked(Session.SetVisibleName).mock.calls,
          `S10n the name ${JSON.stringify(typed)} is given to Go`,
        ).toEqual([[given]]);
      }
      cleanup();
    };
    await check(ShareDialog);
    await expect(
      withMutant<{ default: typeof ShareDialog }, void>(
        "ui/ShareDialog.svelte",
        "D7",
        "Session.SetVisibleName(workspace.chosenName).catch(() => undefined);",
        "",
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("S10n");
  });
  it("S9w shows the device's own words while visible, not when hidden", async () => {
    const own = ["expect", "maid", "patient", "cushion"];
    const check = async (Component: typeof ShareDialog, visible: boolean) => {
      vi.mocked(Session.Visible).mockResolvedValue(visible);
      vi.mocked(Session.VisibleUntil).mockResolvedValue(
        visible ? new Date(Date.now() + 600_000).toISOString() : "",
      );
      vi.mocked(Session.OwnWords).mockResolvedValue(own as never);
      const root = render(Component, { open: true });
      await vi.waitFor(() =>
        expect(
          (root.querySelector('[data-testid="nearby-visible"]') as HTMLInputElement).checked,
        ).toBe(visible),
      );
      await new Promise((resolve) => setTimeout(resolve, 0));
      flushSync();
      const words = [...root.querySelectorAll('[data-testid="visible-words"] li')].map(
        (li) => li.textContent,
      );
      cleanup();
      return words;
    };
    expect(await check(ShareDialog, true), "S9w shows the words while visible").toEqual(own);
    expect(await check(ShareDialog, false), "S9w hides the words when hidden").toEqual([]);
    await expect(
      withMutant<{ default: typeof ShareDialog }, void>(
        "ui/ShareDialog.svelte",
        "U4",
        "{#if nearbyVisible && ownWords.length}",
        "{#if false}",
        async (mutant) => {
          expect(await check(mutant.default, true), "S9w shows the words while visible").toEqual(
            own,
          );
        },
      ),
    ).rejects.toThrow("S9w shows the words while visible");
  });
});
