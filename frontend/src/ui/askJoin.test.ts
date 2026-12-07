import { flushSync } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Session } from "../../bindings/github.com/oioio-space/inkwell/internal/app/index";
import { t } from "../i18n";
import { withMutant } from "../mutant";
import { workspace } from "../workspace/workspace.svelte";
import AskJoin from "./AskJoin.svelte";
import AskJoinTestHarness from "./AskJoinTestHarness.svelte";
import { notice } from "./notice.svelte";
import { cleanup, click, render } from "./testkit.svelte";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: { Nearby: vi.fn(), OwnWords: vi.fn(), Ask: vi.fn(), Requests: vi.fn() },
}));

const own = ["one", "two", "three", "four"];
const host = ["host", "words", "must", "not-show"];
const element = (root: ParentNode, selector: string): Element => {
  const found = root.querySelector(selector);
  if (!found) throw new Error(`missing ${selector}`);
  return found;
};
const settle = async () => {
  await Promise.resolve();
  await Promise.resolve();
  flushSync();
};
async function startAsk(root: HTMLElement) {
  click(element(root, '[data-testid="ask-search"]'));
  await settle();
  click(element(root, '[data-testid="ask-peer-host"]'));
  await settle();
}
async function askTwice(Component: typeof AskJoin): Promise<string> {
  let wordCalls = 0;
  vi.mocked(Session.OwnWords).mockImplementation(() => {
    wordCalls++;
    return (wordCalls === 1 ? Promise.resolve(own) : new Promise<string[]>(() => {})) as never;
  });
  vi.mocked(Session.Ask).mockImplementation(() => new Promise(() => {}) as never);
  const root = render(Component, { dialogOpen: true, name: "Bob" });
  await startAsk(root);
  expect(root.querySelector('[data-testid="own-words"]')?.textContent).toContain("one");
  click(element(root, '[data-testid="ask-cancel"]'));
  click(element(root, '[data-testid="ask-search"]'));
  await settle();
  click(element(root, '[data-testid="ask-peer-host"]'));
  await settle();
  return root.querySelector('[data-testid="own-words"]')?.textContent ?? "";
}

beforeEach(() => {
  workspace.joining = false;
  workspace.listPending = false;
  workspace.error = "";
  notice.hide();
  vi.mocked(Session.Nearby).mockResolvedValue([
    { peer: "host", title: "Report", machine: "Mac" },
  ] as never);
  vi.mocked(Session.OwnWords).mockResolvedValue(own as never);
  vi.mocked(Session.Requests).mockResolvedValue([
    { id: 1, peer: "host", name: "Ana", words: host },
  ] as never);
  vi.mocked(Session.Ask).mockImplementation(() => new Promise(() => {}) as never);
});
afterEach(() => {
  cleanup();
  workspace.joining = false;
  workspace.listPending = false;
  workspace.error = "";
  notice.hide();
  vi.clearAllMocks();
});

describe("askJoin J-state card", () => {
  it("J1 and J2e show searching, then the empty-nearby message and a way to search again", async () => {
    let resolveNearby!: (people: { peer: string; title: string; machine: string }[]) => void;
    vi.mocked(Session.Nearby).mockReturnValue(
      new Promise((resolve) => (resolveNearby = resolve)) as never,
    );
    const root = render(AskJoin, { dialogOpen: true, name: "Bob" });
    click(element(root, '[data-testid="ask-search"]'));
    await settle();
    expect(root.querySelector('[role="status"]')).not.toBeNull();
    resolveNearby([]);
    await settle();
    expect(root.textContent).toContain(t("share.nearby.none"));
    expect(element(root, '[data-testid="ask-search"]')).toBeTruthy();
  });

  it("J2 shows nearby rows and starts an Ask with this device's own words", async () => {
    const cancel = vi.fn();
    vi.mocked(Session.Ask).mockImplementation(
      () => Object.assign(new Promise(() => {}), { cancel }) as never,
    );
    const root = render(AskJoin, { dialogOpen: true, name: "Bob" });
    await startAsk(root);
    expect(root.textContent).toContain("Report — Mac");
    expect(
      [...root.querySelectorAll('[data-testid="own-words"] li')].map((li) => li.textContent),
    ).toEqual(own);
    expect(root.textContent).not.toContain(host.join(" "));
    expect(Session.OwnWords).toHaveBeenCalledOnce();
    expect(Session.Ask).toHaveBeenCalledWith("host", "Bob");
    click(element(root, '[data-testid="ask-cancel"]'));
    expect(cancel).toHaveBeenCalledOnce();
    expect(workspace.joining).toBe(false);
  });

  it("J3 shows a placeholder until OwnWords resolves and disables other asks", async () => {
    let resolveWords!: (words: string[]) => void;
    vi.mocked(Session.OwnWords).mockReturnValue(
      new Promise((resolve) => (resolveWords = resolve)) as never,
    );
    vi.mocked(Session.Nearby).mockResolvedValue([
      { peer: "host", title: "Report", machine: "Mac" },
      { peer: "other", title: "Notes", machine: "Pc" },
    ] as never);
    const root = render(AskJoin, { dialogOpen: true, name: "Bob" });
    click(element(root, '[data-testid="ask-search"]'));
    await settle();
    click(element(root, '[data-testid="ask-peer-host"]'));
    await settle();
    expect(
      [...root.querySelectorAll('[data-testid="own-words"] li')].map((li) => li.textContent),
    ).toEqual(["…"]);
    expect((element(root, '[data-testid="ask-peer-host"]') as HTMLButtonElement).disabled).toBe(
      true,
    );
    expect((element(root, '[data-testid="ask-peer-other"]') as HTMLButtonElement).disabled).toBe(
      true,
    );
    expect(root.textContent).not.toContain(host.join(" "));
    resolveWords(own);
    await settle();
    expect(
      [...root.querySelectorAll('[data-testid="own-words"] li')].map((li) => li.textContent),
    ).toEqual(own);
    expect(Session.Requests).not.toHaveBeenCalled();
  });

  it("J4 closes the dialog and follows an accepted Ask without turning a follow error into J5", async () => {
    vi.mocked(Session.Ask).mockResolvedValue({ peer: "host", restart: false } as never);
    const onClose = vi.fn();
    const onJoined = vi.fn().mockRejectedValue(new Error("follow failed"));
    workspace.listPending = true;
    const root = render(AskJoin, { dialogOpen: true, name: "Bob", onClose, onJoined });
    await startAsk(root);
    await vi.waitFor(() => expect(onJoined).toHaveBeenCalledOnce());
    await settle();
    expect(onClose).toHaveBeenCalledOnce();
    expect(root.querySelector('[role="alert"]')).toBeNull();
    expect(workspace.listPending).toBe(false);
    expect(workspace.joining).toBe(false);
    expect(workspace.error).toBe(t("error.join"));
    expect(notice.text).toBe(t("error.join"));
  });

  it("J5 shows the coded error and returns to a searchable state", async () => {
    vi.mocked(Session.Ask).mockRejectedValue(new Error("ask-busy"));
    const root = render(AskJoin, { dialogOpen: true, name: "Bob" });
    await startAsk(root);
    await vi.waitFor(() =>
      expect(root.querySelector('[role="alert"]')?.textContent).toBe(t("error.ask-busy")),
    );
    expect(root.querySelector('[data-testid="ask-search"]')).not.toBeNull();
    expect(workspace.joining).toBe(false);
  });

  it("J6 cancellation shows its message and allows a new search", async () => {
    const cancel = vi.fn();
    vi.mocked(Session.Ask).mockImplementation(
      () => Object.assign(new Promise(() => {}), { cancel }) as never,
    );
    const root = render(AskJoin, { dialogOpen: true, name: "Bob" });
    await startAsk(root);
    click(element(root, '[data-testid="ask-cancel"]'));
    expect(cancel).toHaveBeenCalledOnce();
    expect(root.textContent).toContain(t("join.ask.cancelled"));
    expect(element(root, '[data-testid="ask-search"]')).toBeTruthy();
  });

  it("closing the dialog cancels the outstanding Ask", async () => {
    const cancel = vi.fn();
    vi.mocked(Session.Ask).mockImplementation(
      () => Object.assign(new Promise(() => {}), { cancel }) as never,
    );
    const root = render(AskJoinTestHarness, {});
    await startAsk(root);
    click(element(root, '[data-testid="close-ask-dialog"]'));
    await settle();
    expect(cancel).toHaveBeenCalledOnce();
    expect(workspace.joining).toBe(false);
  });

  it("M2 renders this device's OwnWords, not the host request words", async () => {
    const check = async (Component: typeof AskJoin) => {
      const root = render(Component, { dialogOpen: true, name: "Bob" });
      await startAsk(root);
      expect(
        [...root.querySelectorAll('[data-testid="own-words"] li')].map((li) => li.textContent),
        "M2 must render OwnWords",
      ).toEqual(own);
      expect(root.textContent).not.toContain(host.join(" "));
    };
    await expect(
      withMutant<{ default: typeof AskJoin }, void>(
        "ui/AskJoin.svelte",
        "M2",
        "own = await Session.OwnWords();",
        "own = (await Session.Requests())[0]?.words ?? [];",
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("M2 must render OwnWords");
  });

  it("M7 renders English words exactly as supplied", async () => {
    const check = async (Component: typeof AskJoin) => {
      const root = render(Component, { dialogOpen: true, name: "Bob" });
      await startAsk(root);
      expect(
        [...root.querySelectorAll('[data-testid="own-words"] li')].map((li) => li.textContent),
        "M7 must preserve English words",
      ).toEqual(own);
    };
    await expect(
      withMutant<{ default: typeof AskJoin }, void>(
        "ui/AskJoin.svelte",
        "M7-ask",
        'words={words ?? ["…"]}',
        'words={(words ?? ["…"]).map((word) => (word === "one" ? "un" : word))}',
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("M7 must preserve English words");
  });

  it("M12 never carries the previous Ask's words while OwnWords is pending", async () => {
    expect(await askTwice(AskJoin)).not.toContain("one");
    await expect(
      withMutant<{ default: typeof AskJoin }, void>(
        "ui/AskJoin.svelte",
        "M12",
        "words = undefined;",
        "// M12 mutant: retain previous words",
        async (mutant) =>
          expect(await askTwice(mutant.default), "M12 must clear prior words").not.toContain("one"),
      ),
    ).rejects.toThrow("M12 must clear prior words");
  });
});

describe("askJoin ASK-UX defects", () => {
  it("ASK-UX1 the own words are a list inside a row: never a direct child of the boxed card (its children are flex rows)", async () => {
    const root = render(AskJoin, { dialogOpen: true, name: "Bob" });
    await startAsk(root);
    const list = element(root, '[data-testid="own-words"]');
    expect(list.parentElement?.classList.contains("boxed")).toBe(false);
    expect(list.closest(".boxed")).not.toBeNull();
  });
});
