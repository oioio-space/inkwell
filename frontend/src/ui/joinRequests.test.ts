import { flushSync } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Session } from "../../bindings/github.com/oioio-space/inkwell/internal/app/index";
import type { JoinRequest } from "../../bindings/github.com/oioio-space/inkwell/internal/app/models";
import { withMutant } from "../mutant";
import { inviteRequests } from "./inviteRequests.svelte";
import JoinRequests from "./JoinRequests.svelte";
import { notice } from "./notice.svelte";
import { cleanup, click, render } from "./testkit.svelte";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: { Answer: vi.fn() },
}));

const ana: JoinRequest = { id: 1, peer: "a", name: "Ana", words: ["a1", "a2", "a3", "a4"] };
const bo: JoinRequest = { id: 2, peer: "b", name: "Bo", words: ["b1", "b2", "b3", "b4"] };
const rows = [ana, bo];
const status = (root: ParentNode): string =>
  root.querySelector('[aria-live="polite"]')?.textContent?.trim() ?? "";
const required = (root: ParentNode, selector: string): Element => {
  const found = root.querySelector(selector);
  if (!found) throw new Error(`missing ${selector}`);
  return found;
};
beforeEach(() => {
  inviteRequests.dialogOpen = true;
  inviteRequests.replace(rows);
  notice.hide();
  vi.mocked(Session.Answer).mockResolvedValue(undefined as never);
});
afterEach(() => {
  cleanup();
  inviteRequests.replace([]);
  inviteRequests.clearOutcomes();
  inviteRequests.dialogOpen = false;
  notice.hide();
  vi.clearAllMocks();
});

describe("joinRequests host card", () => {
  it("H2 answers from the clicked row's English words and announces success", async () => {
    const root = render(JoinRequests, {});
    expect(
      [...root.querySelectorAll('[data-testid="request-words-2"] li')].map((li) => li.textContent),
    ).toEqual(bo.words);
    const accept = required(root, '[data-testid="writer-2"]') as HTMLButtonElement;
    expect(accept.classList.contains("sug")).toBe(false);
    expect(accept.hasAttribute("autofocus")).toBe(false);
    click(accept);
    await vi.waitFor(() => expect(Session.Answer).toHaveBeenCalledWith(2, "writer", bo.words));
    await vi.waitFor(() => expect(status(root)).toBe("Bo a rejoint le document."));
  });

  it("a refusal replaces the row by its decline status", async () => {
    const root = render(JoinRequests, {});
    click(required(root, '[data-testid="refuse-1"]'));
    await vi.waitFor(() => expect(Session.Answer).toHaveBeenCalledWith(1, "refuse", ana.words));
    await vi.waitFor(() => expect(status(root)).toBe("Demande de Ana refusée."));
  });

  it("H3 disables every row action while one answer is pending", async () => {
    let resolve!: () => void;
    vi.mocked(Session.Answer).mockReturnValue(
      new Promise<void>((done) => (resolve = done)) as never,
    );
    const root = render(JoinRequests, {});
    click(required(root, '[data-testid="writer-2"]'));
    expect(
      [...root.querySelectorAll(".actions button")].every(
        (button) => (button as HTMLButtonElement).disabled,
      ),
    ).toBe(true);
    resolve();
    await vi.waitFor(() =>
      expect(
        [...root.querySelectorAll(".actions button")].every(
          (button) => !(button as HTMLButtonElement).disabled,
        ),
      ).toBe(true),
    );
  });

  it("request-gone removes the row and shows its status toast", async () => {
    vi.mocked(Session.Answer).mockRejectedValue(new Error("request-gone"));
    const root = render(JoinRequests, {});
    click(required(root, '[data-testid="writer-2"]'));
    await vi.waitFor(() => expect(root.querySelector('[data-request-id="2"]')).toBeNull());
    expect(root.querySelector('[data-request-id="1"]')).not.toBeNull();
    await vi.waitFor(() => expect(status(root)).toContain("plus en attente"));
  });

  it("a full invite:requests snapshot replaces the host rows", async () => {
    const root = render(JoinRequests, {});
    inviteRequests.replace([{ id: 3, peer: "c", name: "Cam", words: ["c1", "c2", "c3", "c4"] }]);
    await vi.waitFor(() => expect(root.querySelector('[data-request-id="1"]')).toBeNull());
    expect(root.querySelector('[data-request-id="2"]')).toBeNull();
    expect(root.querySelector('[data-request-id="3"]')).not.toBeNull();
  });

  it("M4 answers with the words read from the clicked request row", async () => {
    const check = async (Component: typeof JoinRequests) => {
      const root = render(Component, {});
      click(required(root, '[data-testid="writer-2"]'));
      await vi.waitFor(() => expect(Session.Answer).toHaveBeenCalled());
      expect(Session.Answer, "M4 must use the clicked row's DOM words").toHaveBeenCalledWith(
        2,
        "writer",
        bo.words,
      );
    };
    await expect(
      withMutant<{ default: typeof JoinRequests }, void>(
        "ui/JoinRequests.svelte",
        "M4",
        'const row = (event.currentTarget as HTMLElement).closest("li[data-request-id]");',
        'const row = document.querySelector("li[data-request-id]");',
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("M4 must use the clicked row's DOM words");
  });

  it("M7 keeps host-side English words verbatim", async () => {
    const check = async (Component: typeof JoinRequests) => {
      const root = render(Component, {});
      expect(
        [...root.querySelectorAll('[data-testid="request-words-2"] li')].map(
          (li) => li.textContent,
        ),
        "M7 must preserve English words",
      ).toEqual(bo.words);
    };
    await expect(
      withMutant<{ default: typeof JoinRequests }, void>(
        "ui/JoinRequests.svelte",
        "M7-host",
        "words={request.words}",
        'words={request.words.map((word) => (word === "b1" ? "un" : word))}',
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("M7 must preserve English words");
  });

  it("M13 keeps accept neutral and without autofocus", async () => {
    const check = async (Component: typeof JoinRequests) => {
      const root = render(Component, {});
      const accept = required(root, '[data-testid="writer-2"]') as HTMLButtonElement;
      expect(
        accept.classList.contains("btn") && !accept.hasAttribute("autofocus"),
        "M13 must keep accept neutral",
      ).toBe(true);
    };
    await expect(
      withMutant<{ default: typeof JoinRequests }, void>(
        "ui/JoinRequests.svelte",
        "M13",
        // biome-ignore lint/suspicious/noTemplateCurlyInString: Svelte source text to patch, not a JavaScript template
        'class="btn" disabled={answering !== undefined} data-testid={`writer-${request.id}`}',
        // biome-ignore lint/suspicious/noTemplateCurlyInString: Svelte source text to patch, not a JavaScript template
        'class="sug" autofocus disabled={answering !== undefined} data-testid={`writer-${request.id}`}',
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("M13 must keep accept neutral");
  });
});

describe("joinRequests expiry", () => {
  it("ASK-UX5 with the dialog open, the expiry replaces the request's row by a status line, not a toast", () => {
    inviteRequests.dialogOpen = true;
    const root = render(JoinRequests, {});
    inviteRequests.expired(ana);
    flushSync();
    expect(status(root)).toBe("La demande de Ana a expiré sans réponse.");
    expect(root.querySelector('[data-request-id="1"]')).toBeNull();
    expect(root.querySelector('[data-request-id="2"]')).not.toBeNull();
    expect(root.querySelector('[aria-live="polite"]')).not.toBeNull();
    expect(notice.text).toBe("");
    inviteRequests.clearOutcomes();
    flushSync();
    expect(status(root)).toBe("");
  });

  it("ASK-UX6 with the dialog closed, the expiry is a toast", () => {
    inviteRequests.dialogOpen = false;
    inviteRequests.expired(ana);
    expect(notice.text).toBe("La demande de Ana a expiré sans réponse.");
    expect(inviteRequests.outcomes).toEqual([]);
  });
});

describe("joinRequests empty rows", () => {
  it("R1e leaves no empty row once the last request has its outcome", async () => {
    const check = async (Component: typeof JoinRequests) => {
      const emptyChildren = (root: ParentNode) =>
        [...(root.querySelector('[data-testid="join-requests"]')?.children ?? [])].filter(
          (child) => !(child.textContent ?? "").trim(),
        );
      inviteRequests.clearOutcomes();
      inviteRequests.replace([ana]);
      const root = render(Component, {});
      click(required(root, '[data-testid="refuse-1"]'));
      await vi.waitFor(() => expect(status(root)).toBe("Demande de Ana refusée."));
      expect(emptyChildren(root).length, "R1e after a refusal").toBe(0);
      inviteRequests.clearOutcomes();
      inviteRequests.replace([bo]);
      flushSync();
      inviteRequests.expired(bo);
      flushSync();
      expect(status(root)).toBe("La demande de Bo a expiré sans réponse.");
      expect(emptyChildren(root).length, "R1e after an expiry").toBe(0);
      cleanup();
    };
    await check(JoinRequests);
    await expect(
      withMutant<{ default: typeof JoinRequests }, void>(
        "ui/JoinRequests.svelte",
        "D6",
        "{#if waiting.length}",
        "{#if true}",
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("R1e");
  });
});

describe("joinRequests feedback", () => {
  it("ASK-UX7 an answer that returns after the dialog closed is a toast, and nothing is kept for the next opening", async () => {
    let finish!: () => void;
    vi.mocked(Session.Answer).mockReturnValue(
      new Promise<void>((resolve) => (finish = resolve)) as never,
    );
    const root = render(JoinRequests, {});
    click(required(root, '[data-testid="refuse-1"]'));
    await vi.waitFor(() => expect(Session.Answer).toHaveBeenCalled());
    inviteRequests.dialogOpen = false; // the dialog is closed while Go answers
    finish();
    await vi.waitFor(() => expect(notice.text).toBe("Demande de Ana refusée."));
    expect(inviteRequests.outcomes).toEqual([]);
  });

  it("ASK-UX8 a failed answer keeps the row and its buttons, with the error under it, outside the polite region", async () => {
    vi.mocked(Session.Answer).mockRejectedValueOnce({ cause: { code: "internal" } });
    const root = render(JoinRequests, {});
    click(required(root, '[data-testid="refuse-1"]'));
    const alert = await vi.waitFor(() => required(root, '[role="alert"]'));
    expect(alert.closest('[data-request-id="1"]')).not.toBeNull();
    expect(alert.closest('[aria-live="polite"]')).toBeNull();
    expect(status(root)).toBe(""); // announced once, as the alert
    const retry = required(root, '[data-testid="refuse-1"]') as HTMLButtonElement;
    await vi.waitFor(() => expect(retry.disabled).toBe(false));
    click(retry);
    await vi.waitFor(() => expect(status(root)).toBe("Demande de Ana refusée."));
    expect(root.querySelector('[role="alert"]')).toBeNull();
  });
});
