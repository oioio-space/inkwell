import { flushSync } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Session } from "../../bindings/github.com/oioio-space/inkwell/internal/app/index";
import type { JoinRequest } from "../../bindings/github.com/oioio-space/inkwell/internal/app/models";
import { workspace } from "../workspace/workspace.svelte";
import { inviteRequests } from "./inviteRequests.svelte";
import { notice } from "./notice.svelte";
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
    expect(notice.text).toBe("La demande de Bo a expiré : personne n'a répondu à temps.");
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
});
