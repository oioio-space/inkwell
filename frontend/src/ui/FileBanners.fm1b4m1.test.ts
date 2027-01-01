import { flushSync } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import { loadLocale } from "../i18n";
import { workspace } from "../workspace/workspace.svelte";
import { banners } from "./banners/banners.svelte";
import { renderWithHost } from "./banners/withHost";
import { session } from "./editorSession.svelte";
import FileBanners from "./FileBanners.svelte";
import { cleanup } from "./testkit.svelte";

// FM1b-4m1 (docs/design/spec.md §5.7, GF-2 and GF-3; docs/protocol/spec.md §4.10.1, FD-4 « Attente », ED-14): the
// banner of a text that waits among those that can be up with it, and the keyboard after an answer.

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

const shown = workspace.current;
afterEach(() => {
  cleanup();
  workspace.fileBanners = [];
  workspace.current = shown;
  vi.restoreAllMocks();
});

const homonym = { kind: "homonym", path: "notes.md", theirs: "notes (Bob).md" } as const;
/** The banners are up, `notes.md` shown; the buttons of the one on screen. */
function up(list: typeof workspace.fileBanners) {
  workspace.current = "notes.md";
  workspace.fileBanners = list;
  const host = renderWithHost(FileBanners, {});
  flushSync();
  return () => [...host.querySelectorAll<HTMLButtonElement>('[data-el="banner.two-action"]')];
}
/** Her answer ran, and the screen followed. */
async function answered() {
  for (let i = 0; i < 20; i++) await Promise.resolve();
  flushSync();
}
/** Clicks the answer `button` as a person does: it has the focus first. */
function click(button: HTMLButtonElement | undefined) {
  button?.focus();
  expect(document.activeElement).toBe(button);
  button?.click();
}

it("FM1b4m1-B1 FD-4 beside the question on the file and the access banner: question, wait, access", () => {
  const withdraw = banners.post("access", "blocking", { text: "Read only" });
  up([{ kind: "waiting", path: "notes.md" }, homonym]);
  expect([banners.shown?.id, ...banners.others.map((e) => e.id)]).toEqual([
    "file:homonym:notes.md",
    "file:waiting:notes.md",
    "access",
  ]);
  withdraw();
});

it("FM1b4m1-B2 GF-2 her answer takes the question away: the keyboard is in the content again", async () => {
  const content = vi.spyOn(session, "focus");
  const buttons = up([homonym]);
  vi.spyOn(workspace, "takeTheirs").mockImplementation(async () => {
    workspace.fileBanners = [];
  });
  click(buttons()[1]);
  await answered();
  expect([content.mock.calls.length, buttons()]).toEqual([1, []]);
});

it("FM1b4m1-B3 GF-2 she went to another control while her answer ran: it keeps the keyboard", async () => {
  const content = vi.spyOn(session, "focus");
  const elsewhere = document.body.appendChild(document.createElement("input"));
  const buttons = up([homonym]);
  vi.spyOn(workspace, "takeTheirs").mockImplementation(async () => {
    workspace.fileBanners = [];
    elsewhere.focus();
  });
  click(buttons()[1]);
  await answered();
  expect([content.mock.calls.length, document.activeElement]).toEqual([0, elsewhere]);
  elsewhere.remove();
});

it("FM1b4m1-B4 GF-3 the other file is the one that changed: the question names it, not hers", async () => {
  await loadLocale("fr");
  const aside = { outcome: "changed", name: "", file: homonym.theirs } as const;
  up([{ ...homonym, aside }]);
  expect(JSON.stringify(banners.shown?.banner).replace(/[\u2068\u2069]/g, "")).toContain(
    "notes (Bob).md a changé depuis le bandeau",
  );
});
