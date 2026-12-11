import { ASK_TIMEOUT_MS } from "@inkwell/protocol";
import { flushSync } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Session } from "../../bindings/github.com/oioio-space/inkwell/internal/app/index";
import { loadLocale, t, textIn } from "../i18n";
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
// What the person types from the host's screen: the four words, here by their first four letters.
const typed = "expe maid pati cush";
const type = (root: ParentNode, text: string) => {
  const field = element(root, '[data-testid="ask-entry"]') as HTMLInputElement;
  field.value = text;
  field.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
};
async function chooseHost(root: HTMLElement) {
  click(element(root, '[data-testid="ask-search"]'));
  await settle();
  click(element(root, '[data-testid="ask-peer-host"]'));
  await settle();
}
async function startAsk(root: HTMLElement) {
  await chooseHost(root);
  type(root, typed);
  click(element(root, '[data-testid="ask-send"]'));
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
  await startAsk(root);
  return root.querySelector('[data-testid="own-words"]')?.textContent ?? "";
}

beforeEach(() => {
  workspace.joining = false;
  workspace.listPending = false;
  workspace.error = "";
  notice.hide();
  vi.mocked(Session.Nearby).mockResolvedValue([
    { peer: "host", title: "Report", machine: "Mac", name: "" },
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
    let resolveNearby!: (
      people: { peer: string; title: string; machine: string; name: string }[],
    ) => void;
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
    expect(Session.Ask).toHaveBeenCalledWith("host", "Bob", typed);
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
      { peer: "host", title: "Report", machine: "Mac", name: "" },
      { peer: "other", title: "Notes", machine: "Pc", name: "" },
    ] as never);
    const root = render(AskJoin, { dialogOpen: true, name: "Bob" });
    await startAsk(root);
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

  it("J2n shows the sharer's name in each nearby row, the machine when the name is empty", async () => {
    vi.mocked(Session.Nearby).mockResolvedValue([
      { peer: "host", title: "Report", machine: "Mac", name: "Marc" },
      { peer: "other", title: "Notes", machine: "Pc", name: "" },
    ] as never);
    const check = async (Component: typeof AskJoin) => {
      const root = render(Component, { dialogOpen: true, name: "Bob" });
      click(element(root, '[data-testid="ask-search"]'));
      await settle();
      const rows = [...root.querySelectorAll(".people li span")].map((row) => row.textContent);
      expect(rows, "J2n rows").toEqual(["Report — Marc", "Notes — Pc"]);
      cleanup();
    };
    await check(AskJoin);
    await expect(
      withMutant<{ default: typeof AskJoin }, void>(
        "ui/AskJoin.svelte",
        "U1",
        "return person.name || person.machine;",
        "return person.machine;",
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("J2n rows");
    await expect(
      withMutant<{ default: typeof AskJoin }, void>(
        "ui/AskJoin.svelte",
        "U2",
        "return person.name || person.machine;",
        "return person.name;",
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("J2n rows");
  });

  it("J3n names the person in the sent message", async () => {
    vi.mocked(Session.Nearby).mockResolvedValue([
      { peer: "host", title: "Report", machine: "Mac", name: "Marc" },
    ] as never);
    const root = render(AskJoin, { dialogOpen: true, name: "Bob" });
    await startAsk(root);
    const sent = element(root, '[data-el="ask.sent"]').textContent;
    expect(sent).toBe(t("join.ask.sent", { machine: "Marc" }));
    expect(sent).not.toContain("Mac");
  });

  it("J5d shows the refusal text for ask-declined and the no-answer text for ask-no-answer", async () => {
    await loadLocale("en");
    const asked = async (Component: typeof AskJoin, code: string, people: object[]) => {
      vi.mocked(Session.Nearby).mockResolvedValue(people as never);
      vi.mocked(Session.Ask).mockRejectedValue(new Error(code));
      const root = render(Component, { dialogOpen: true, name: "Bob" });
      await startAsk(root);
      await vi.waitFor(() => expect(root.querySelector('[role="alert"]')).not.toBeNull());
      const text = root.querySelector('[role="alert"]')?.textContent;
      cleanup();
      return text;
    };
    const marc = [{ peer: "host", title: "Report", machine: "Mac", name: "Marc" }];
    const nameless = [{ peer: "host", title: "Report", machine: "Mac", name: "" }];
    const anonymous = [{ peer: "host", title: "Report", machine: "", name: "" }];
    const noAnswer =
      "n'a pas répondu. Demandez-lui de garder Inkwell ouvert et visible, puis demandez de nouveau.";
    const check = async (Component: typeof AskJoin) => {
      expect(await asked(Component, "ask-no-answer", marc), "J5d name").toBe(`Marc ${noAnswer}`);
      expect(await asked(Component, "ask-no-answer", nameless), "J5d machine").toBe(
        `Mac ${noAnswer}`,
      );
      expect(await asked(Component, "ask-no-answer", anonymous), "J5d static").toBe(
        `La personne ${noAnswer}`,
      );
      const declined = (who: string) =>
        `${who} n'a pas accepté votre demande. Vérifiez avec ${who}, puis demandez de nouveau dans quelques minutes.`;
      expect(await asked(Component, "ask-declined", marc), "J5d refusal name").toBe(
        declined("Marc"),
      );
      expect(await asked(Component, "ask-declined", nameless), "J5d refusal machine").toBe(
        declined("Mac"),
      );
      expect(await asked(Component, "ask-declined", anonymous), "J5d refusal static").toBe(
        "La personne n'a pas accepté votre demande. Vérifiez avec elle, puis demandez de nouveau dans quelques minutes.",
      );
    };
    await check(AskJoin);
    expect(textIn("en", "join.ask.no-answer", { name: "Marc" })).toBe(
      "Marc did not answer. Ask them to keep Inkwell open and visible, then ask again.",
    );
    expect(textIn("en", "error.ask-no-answer")).toBe(
      "They did not answer. Ask them to keep Inkwell open and visible, then ask again.",
    );
    await expect(
      withMutant<{ default: typeof AskJoin }, void>(
        "ui/AskJoin.svelte",
        "U3",
        't("join.ask.no-answer", { name: shown })',
        't("error.ask-declined")',
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("J5d");
    await expect(
      withMutant<{ default: typeof AskJoin }, void>(
        "ui/AskJoin.svelte",
        "D1",
        't("join.ask.declined", { name: shown })',
        't("error.ask-declined")',
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("J5d refusal");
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

  it("J6v shows the entry's reading and enables Send only on four read words", async () => {
    const check = async (Component: typeof AskJoin) => {
      const root = render(Component, { dialogOpen: true, name: "Bob" });
      await chooseHost(root);
      const send = element(root, '[data-testid="ask-send"]') as HTMLButtonElement;
      expect(element(root, '[data-testid="ask-entry"]'), "J6v field").toBeTruthy();
      expect(root.querySelector('[data-testid="ask-reading"]'), "J6v nothing read yet").toBeNull();
      expect(send.disabled, "J6v send disabled on an empty entry").toBe(true);
      type(root, "expe maid pati");
      expect(element(root, '[data-testid="ask-reading"]').textContent).toBe(
        t("join.verify.read", { words: "expect maid patient" }),
      );
      expect(send.disabled, "J6v send disabled on three words").toBe(true);
      type(root, "expe maid pati xyzw");
      expect(send.disabled, "J6v send disabled on a word that is not one of the list").toBe(true);
      type(root, typed);
      expect(element(root, '[data-testid="ask-reading"]').textContent).toBe(
        t("join.verify.read", { words: "expect maid patient cushion" }),
      );
      expect(send.disabled, "J6v send enabled on four read words").toBe(false);
      expect(Session.Ask, "J6v nothing is sent before Send").not.toHaveBeenCalled();
      cleanup();
    };
    await check(AskJoin);
    // A word that is not on the list is told once the field is left, with the word and the person.
    const root = render(AskJoin, { dialogOpen: true, name: "Bob" });
    await chooseHost(root);
    type(root, "expe maid pati xyzw");
    expect(root.querySelector('[data-testid="ask-not-a-word"]')).toBeNull();
    element(root, '[data-testid="ask-entry"]').dispatchEvent(new Event("blur"));
    flushSync();
    expect(element(root, '[data-testid="ask-not-a-word"]').textContent).toBe(
      t("join.verify.notAWord", { word: "xyzw", name: "Mac" }),
    );
    cleanup();
    await expect(
      withMutant<{ default: typeof AskJoin }, void>(
        "ui/AskJoin.svelte",
        "U1",
        'disabled={!reading.ok || verifyError !== ""}',
        'disabled={verifyError !== ""}',
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("J6v send disabled");
  });

  it("J7v shows words-differ next to the field and keeps the entry", async () => {
    vi.mocked(Session.Ask).mockRejectedValue(new Error("ask-words-differ"));
    const check = async (Component: typeof AskJoin) => {
      const root = render(Component, { dialogOpen: true, name: "Bob" });
      await startAsk(root);
      await vi.waitFor(() =>
        expect(root.querySelector('[data-testid="ask-differ"]')).not.toBeNull(),
      );
      expect(element(root, '[data-testid="ask-differ"]').textContent).toBe(
        t("join.verify.differ", { name: "Mac" }),
      );
      expect(
        root.querySelector('[data-testid="ask-feedback"] [data-testid="ask-differ"]'),
      ).not.toBeNull();
      expect(
        (element(root, '[data-testid="ask-entry"]') as HTMLInputElement).value,
        "J7v keeps the entry",
      ).toBe(typed);
      expect(Session.Ask).toHaveBeenCalledOnce();
      expect(workspace.joining).toBe(false);
      expect(root.querySelector('[data-testid="own-words"]')).toBeNull();
      // Correcting the entry takes the error away; a second Send is a new request.
      type(root, "expe maid pati cush ");
      expect(root.querySelector('[data-testid="ask-differ"]')).toBeNull();
      cleanup();
      vi.clearAllMocks();
      vi.mocked(Session.Ask).mockRejectedValue(new Error("ask-words-differ"));
    };
    await check(AskJoin);
    await expect(
      withMutant<{ default: typeof AskJoin }, void>(
        "ui/AskJoin.svelte",
        "U2",
        "// The words are wrong, not the connection: back to the field, the entry kept, nothing was sent.",
        'entry = "";',
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("J7v keeps the entry");
  });

  it("J10v keeps Send disabled after words-differ until the entry changes", async () => {
    vi.mocked(Session.Ask).mockRejectedValue(new Error("ask-words-differ"));
    const check = async (Component: typeof AskJoin) => {
      const root = render(Component, { dialogOpen: true, name: "Bob" });
      await startAsk(root);
      await vi.waitFor(() =>
        expect(root.querySelector('[data-testid="ask-differ"]')).not.toBeNull(),
      );
      const send = element(root, '[data-testid="ask-send"]') as HTMLButtonElement;
      expect(send.disabled, "J10v send disabled while the words-differ text stands").toBe(true);
      click(send);
      await settle();
      expect(Session.Ask, "J10v the same entry is not sent again").toHaveBeenCalledOnce();
      type(root, "expe maid pati cush ");
      expect(send.disabled, "J10v one keystroke enables Send again").toBe(false);
      cleanup();
      vi.clearAllMocks();
      vi.mocked(Session.Ask).mockRejectedValue(new Error("ask-words-differ"));
    };
    await check(AskJoin);
    await expect(
      withMutant<{ default: typeof AskJoin }, void>(
        "ui/AskJoin.svelte",
        "D5",
        'disabled={!reading.ok || verifyError !== ""}',
        "disabled={!reading.ok}",
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("J10v send disabled");
  });

  it("J12r keeps the rows after a refusal or no answer and holds the asked row until the host has forgotten it", async () => {
    await loadLocale("fr");
    vi.mocked(Session.Nearby).mockResolvedValue([
      { peer: "host", title: "Report", machine: "Mac", name: "Marc" },
      { peer: "other", title: "Notes", machine: "Pi", name: "" },
    ] as never);
    const button = (root: ParentNode, peer: string) =>
      element(root, `[data-testid="ask-peer-${peer}"]`) as HTMLButtonElement;
    const check = async (Component: typeof AskJoin) => {
      for (const code of ["ask-declined", "ask-no-answer"]) {
        vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
        try {
          vi.setSystemTime(new Date(2026, 11, 11, 10, 0, 0));
          vi.mocked(Session.Ask).mockRejectedValue(new Error(code));
          const root = render(Component, { dialogOpen: true, name: "Bob" });
          await startAsk(root);
          for (let i = 0; i < 5; i++) await settle();
          expect(root.querySelector('[role="alert"]'), `J12r ${code} alert`).not.toBeNull();
          expect(root.querySelectorAll(".people li").length, `J12r ${code} rows kept`).toBe(2);
          expect(button(root, "host").disabled, `J12r ${code} asked row waits`).toBe(true);
          expect(button(root, "other").disabled, `J12r ${code} other row enabled`).toBe(false);
          expect(element(root, '[data-testid="ask-again-host"]').textContent).toBe(
            "Nouvelle demande possible à 10:02",
          );
          expect(root.querySelector('[data-testid="ask-again-other"]')).toBeNull();
          await vi.advanceTimersByTimeAsync(ASK_TIMEOUT_MS - 1);
          flushSync();
          expect(button(root, "host").disabled, `J12r ${code} 1 ms early`).toBe(true);
          await vi.advanceTimersByTimeAsync(1);
          flushSync();
          expect(button(root, "host").disabled, `J12r ${code} at the end of the wait`).toBe(false);
          expect(root.querySelector('[data-testid="ask-again-host"]')).toBeNull();
          cleanup();
        } finally {
          vi.useRealTimers();
        }
      }
      vi.mocked(Session.Ask).mockRejectedValue(new Error("ask-busy"));
      const root = render(Component, { dialogOpen: true, name: "Bob" });
      await startAsk(root);
      for (let i = 0; i < 5; i++) await settle();
      expect(root.querySelectorAll(".people li").length, "J12r busy rows kept").toBe(2);
      expect(button(root, "host").disabled, "J12r busy: no row waits").toBe(false);
      cleanup();
    };
    await check(AskJoin);
    await expect(
      withMutant<{ default: typeof AskJoin }, void>(
        "ui/AskJoin.svelte",
        "D2",
        '{#if phase === "list" || phase === "stopped"}',
        '{#if phase === "list"}',
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("J12r");
    await expect(
      withMutant<{ default: typeof AskJoin }, void>(
        "ui/AskJoin.svelte",
        "D3",
        "disabled={holding(person.peer)}",
        "disabled={false}",
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("J12r");
  });

  it("J13w tells when the request stops without an answer", async () => {
    await loadLocale("fr");
    vi.mocked(Session.Ask).mockImplementation(() => new Promise(() => {}) as never);
    const check = async (Component: typeof AskJoin) => {
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
      try {
        vi.setSystemTime(new Date(2026, 11, 11, 10, 0, 0));
        const root = render(Component, { dialogOpen: true, name: "Bob" });
        await startAsk(root);
        const until = root.querySelector('[data-testid="ask-until"]');
        if (!until) throw new Error("J13w no deadline line");
        expect(until.textContent, "J13w deadline").toBe(
          "Sans réponse, la demande s'arrêtera vers 10:02.",
        );
        expect(until.closest("[aria-live]"), "J13w static, not a live region").toBeNull();
        expect(until.closest("[role]"), "J13w static, no role").toBeNull();
        await vi.advanceTimersByTimeAsync(30_000);
        flushSync();
        expect(
          root.querySelector('[data-testid="ask-until"]')?.textContent,
          "J13w does not tick",
        ).toBe("Sans réponse, la demande s'arrêtera vers 10:02.");
        cleanup();
      } finally {
        vi.useRealTimers();
      }
    };
    await check(AskJoin);
    await expect(
      withMutant<{ default: typeof AskJoin }, void>(
        "ui/AskJoin.svelte",
        "D4",
        '<p data-el="ask.until" data-testid="ask-until">{t("join.ask.until", { time: clock(sentAt + ASK_TIMEOUT_MS) })}</p>',
        "",
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("J13w");
  });

  it("J8v never renders words that the entry did not give", async () => {
    const check = async (Component: typeof AskJoin) => {
      const root = render(Component, { dialogOpen: true, name: "Bob" });
      await chooseHost(root);
      type(root, "expe maid");
      const shown = root.textContent ?? "";
      for (const word of [...host, ...own]) {
        expect(shown, `J8v renders ${word}`).not.toContain(word);
      }
      expect(
        root.querySelector('[data-testid="own-words"]'),
        "J8v renders two sets of words",
      ).toBeNull();
      expect(
        [...root.querySelectorAll("li")].map((li) => li.textContent),
        "J8v lists no words",
      ).toEqual([]);
      expect(element(root, '[data-testid="ask-reading"]').textContent).toBe(
        t("join.verify.read", { words: "expect maid" }),
      );
      expect(Session.OwnWords, "J8v asks for no words before Send").not.toHaveBeenCalled();
      cleanup();
    };
    await check(AskJoin);
    await expect(
      withMutant<{ default: typeof AskJoin }, void>(
        "ui/AskJoin.svelte",
        "U3",
        '<p data-el="ask.read"',
        '<WordList words={["one", "two", "three", "four"]} testid="own-words" /><p data-el="ask.read"',
        async (mutant) => check(mutant.default),
      ),
    ).rejects.toThrow("J8v renders");
  });

  it("J9v says what is missing when Enter is pressed on an entry that is not four read words, and sends nothing", async () => {
    const root = render(AskJoin, { dialogOpen: true, name: "Bob" });
    await chooseHost(root);
    expect(element(root, "h4").textContent).toBe(t("join.verify.title", { name: "Mac" }));
    const enter = () => {
      element(root, '[data-testid="ask-entry"]').dispatchEvent(
        new KeyboardEvent("keydown", { key: "Enter", bubbles: true }),
      );
      flushSync();
    };
    type(root, "expe maid");
    expect(
      root.querySelector('[data-testid="ask-count"]'),
      "nothing is told while typing",
    ).toBeNull();
    enter();
    expect(element(root, '[data-testid="ask-count"]').textContent).toBe(
      t("join.verify.count", { read: 2 }),
    );
    type(root, "expe maid pati");
    expect(element(root, '[data-testid="ask-count"]').textContent).toBe(
      t("join.verify.count", { read: 3 }),
    );
    type(root, "expe maid pati xyzw");
    enter();
    expect(element(root, '[data-testid="ask-not-a-word"]').textContent).toBe(
      t("join.verify.notAWord", { word: "xyzw", name: "Mac" }),
    );
    expect(Session.Ask).not.toHaveBeenCalled();
    type(root, typed);
    expect(root.querySelector('[data-testid="ask-count"]')).toBeNull();
    enter();
    await settle();
    expect(Session.Ask).toHaveBeenCalledWith("host", "Bob", typed);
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
