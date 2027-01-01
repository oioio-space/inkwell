// SES1 (c), docs/plans/2027-01-01-ses1-session-defects.md: a word typed from the host's screen and read as another one
// is told under the reading, before the device is accused. Nothing is refused and no other word is proposed (AV-2).
import { flushSync } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Session } from "../../bindings/github.com/oioio-space/inkwell/internal/app/index";
import { loadLocale } from "../i18n";
import AskJoin from "./AskJoin.svelte";
import { cleanup, click, render } from "./testkit.svelte";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: { Nearby: vi.fn(), OwnWords: vi.fn(), Ask: vi.fn(), Requests: vi.fn() },
}));

const told = "Lu « start » pour « startegy ». Vérifiez ce mot.";
const at = (root: ParentNode, id: string) =>
  root.querySelector<HTMLElement>(`[data-testid="${id}"]`);
const need = (root: ParentNode, id: string): HTMLElement => {
  const found = at(root, id);
  if (!found) throw new Error(`missing ${id}`);
  return found;
};
const settle = async () => {
  await Promise.resolve();
  await Promise.resolve();
  flushSync();
};
const type = (root: ParentNode, text: string) => {
  const field = need(root, "ask-entry") as HTMLInputElement;
  field.value = text;
  field.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
};
/** The card at the four words of the person asked. */
async function verifying(): Promise<HTMLElement> {
  const root = render(AskJoin, { dialogOpen: true, name: "Bob" });
  click(need(root, "ask-search"));
  await settle();
  click(need(root, "ask-peer-host"));
  await settle();
  return root;
}

beforeEach(async () => {
  await loadLocale("fr");
  vi.mocked(Session.Nearby).mockResolvedValue([
    { peer: "host", title: "Report", machine: "Mac", name: "Marc" },
  ] as never);
  vi.mocked(Session.OwnWords).mockResolvedValue(["one", "two", "three", "four"] as never);
  vi.mocked(Session.Ask).mockRejectedValue(new Error("ask-words-differ"));
});
afterEach(async () => {
  cleanup();
  vi.clearAllMocks();
  await loadLocale("en");
});

describe("SES1-c a word read as another", () => {
  it("SES1-c is told under the reading, and the request can be sent", async () => {
    const root = await verifying();
    type(root, "startegy sand stereo skate");
    expect(need(root, "ask-reading").textContent).toBe("Lu : start sand stereo skate");
    expect(at(root, "ask-altered")?.textContent, "SES1-c the word read as another").toBe(told);
    expect((need(root, "ask-send") as HTMLButtonElement).disabled).toBe(false);
  });

  it("SES1-c comes before the accusation of the device when the words differ", async () => {
    const root = await verifying();
    type(root, "startegy sand stereo skate");
    click(need(root, "ask-send"));
    for (let i = 0; i < 5; i++) await settle();
    const lines = [...need(root, "ask-feedback").children].map((p) =>
      p.getAttribute("data-testid"),
    );
    expect(lines, "SES1-c the word, then the device").toEqual([
      "ask-reading",
      "ask-altered",
      "ask-differ",
    ]);
    expect(need(root, "ask-altered").textContent).toBe(told);
  });

  it("SES1-c never names a word that was neither typed nor read", async () => {
    const root = await verifying();
    type(root, "startegy sand stereo skate");
    expect(need(root, "ask-feedback").textContent).not.toContain("strategy");
    type(root, "strategy sand stereo skate");
    expect(at(root, "ask-altered")).toBeNull();
  });
});
