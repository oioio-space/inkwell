import { flushSync } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { workspace } from "../../workspace/workspace.svelte";
import ExternalChangeToast from "../ExternalChangeToast.svelte";
import FileBanners from "../FileBanners.svelte";
import { cleanup, click, render } from "../testkit.svelte";
import BannerHost from "./BannerHost.svelte";
import { Banners } from "./banners.svelte";

// The Wails runtime dials its host on import; the banners never need it.
vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

afterEach(() => {
  vi.restoreAllMocks();
  workspace.notice = null;
  workspace.fileBanners = [];
  cleanup();
});

const text = (message: string) => ({ text: message, tone: "info" as const, actions: [] });
/** Lets an answer end: its buttons wait for it. */
const settle = async () => {
  await new Promise((resolve) => setTimeout(resolve, 0));
  flushSync();
};
const labels = (root: ParentNode) =>
  [...root.querySelectorAll("button")].map((b) => b.textContent?.trim());

describe("the banner host", () => {
  it("ED1-K6a the host shows one banner by L-8's order and lists the others, a question first in its button", () => {
    const bus = new Banners();
    const host = render(BannerHost, { source: bus });
    // §4.11: both live regions are in the DOM before any text.
    expect(host.querySelectorAll('[role="status"]')).toHaveLength(1);
    expect(host.querySelectorAll('[role="alert"]')).toHaveLength(1);
    expect(host.textContent?.trim()).toBe("");

    bus.post("present", "information", text("Paul présente."));
    bus.post("sealed", "blocking", text("Liste saturée"));
    bus.post("ask1", "question", text("Question 1"));
    bus.post("ask2", "question", text("Question 2"));
    bus.post("gone", "critical", text("Fichier disparu"));
    flushSync();
    // A critical state is never hidden by a question; a question is never invisible (L-8b).
    expect(host.querySelector('[role="alert"]')?.textContent).toContain("Fichier disparu");
    expect(host.querySelector('[role="status"]')?.textContent?.trim()).toBe("");
    expect(bus.others.map((e) => e.id)).toEqual(["ask1", "ask2", "sealed", "present"]);
    const more = host.querySelector<HTMLElement>('[data-el="banner.more"]');
    expect(more?.textContent?.trim()).toBe("+2 questions");
    expect(more?.classList.contains("suggested")).toBe(true);

    // The popover lists every message in order.
    click(more as Element);
    const list = [...document.querySelectorAll('[data-el="banner.more.panel"] [data-banner]')];
    expect(list.map((el) => el.getAttribute("data-banner"))).toEqual([
      "ask1",
      "ask2",
      "sealed",
      "present",
    ]);
    click(more as Element);

    bus.withdraw("gone");
    flushSync();
    expect(host.querySelector('[role="alert"]')?.textContent).toContain("Question 1");
    expect(host.textContent).not.toContain("Fichier disparu");
    expect(host.querySelector('[data-el="banner.more"]')?.textContent?.trim()).toBe("+1 question");

    // Posting an id again updates it and keeps its order.
    bus.post("ask1", "question", text("Question 1 bis"));
    flushSync();
    expect(bus.shown?.id).toBe("ask1");
    expect(host.querySelector('[role="alert"]')?.textContent).toContain("Question 1 bis");

    // The returned function withdraws; with no question left the button counts the others.
    const withdraw = bus.post("ask2", "question", text("Question 2"));
    withdraw();
    bus.withdraw("ask1");
    flushSync();
    expect(bus.shown?.id).toBe("sealed");
    const rest = host.querySelector<HTMLElement>('[data-el="banner.more"]');
    expect(rest?.textContent?.trim()).toBe("+1 autre");
    expect(rest?.classList.contains("suggested")).toBe(false);

    // Information alone is announced as a status, never as an alert (§4.11).
    bus.withdraw("sealed");
    flushSync();
    expect(host.querySelector('[role="status"]')?.textContent).toContain("Paul présente.");
    expect(host.querySelector('[role="alert"]')?.textContent?.trim()).toBe("");
    expect(host.querySelector('[data-el="banner.more"]')).toBeNull();
  });
});

describe("the question about the file shown", () => {
  it("ED1 UX 2: the question about the file in view is the banner; an older one about another file is listed", () => {
    vi.spyOn(Object.getPrototypeOf(workspace), "locked", "get").mockReturnValue(false);
    const host = render(BannerHost, {});
    render(ExternalChangeToast, {});
    workspace.current = "main.typ";
    workspace.notice = { kind: "ask", name: "main.typ" };
    flushSync();
    // data.csv opens, then is asked about: main.typ's question is older, data.csv's is shown.
    workspace.current = "data.csv";
    flushSync();
    workspace.notice = { kind: "ask", name: "data.csv" };
    flushSync();
    const shown = host.querySelector('[data-two-versions="outside"]');
    expect(shown?.textContent).toContain("data.csv");
    expect(host.querySelector('[data-el="banner.more"]')?.textContent?.trim()).toBe("+1 question");
    workspace.notice = null;
    workspace.current = "main.typ";
    workspace.notice = null;
  });
});

describe("the two versions component", () => {
  const spy = <
    K extends
      | "integrateExternal"
      | "keepOurs"
      | "keepMine"
      | "takeTheirs"
      | "keepUnshared"
      | "restoreShared"
      | "shareMine",
  >(
    name: K,
  ) => vi.spyOn(workspace, name).mockImplementation((() => Promise.resolve()) as never);

  it("ED1-K6b the three sources render one component with the same two verbs, each calling its source's action", async () => {
    const project = "Garder la version du projet";

    // 1. A file changed outside Inkwell, in « Demander » mode.
    vi.spyOn(Object.getPrototypeOf(workspace), "locked", "get").mockReturnValue(false);
    const integrate = spy("integrateExternal");
    const keepOurs = spy("keepOurs");
    render(BannerHost, {});
    render(ExternalChangeToast, {});
    workspace.notice = { kind: "ask", name: "main.typ" };
    flushSync();
    let two = document.querySelectorAll('[data-two-versions="outside"]');
    expect(two).toHaveLength(1);
    expect(labels(two[0] as Element)).toEqual(["Garder ma version", project]);
    click(two[0]?.querySelectorAll("button")[0] as Element);
    expect(integrate).toHaveBeenCalledTimes(1);
    // The first answer ends (its buttons wait for it) before the second can be given.
    await settle();
    click(two[0]?.querySelectorAll("button")[1] as Element);
    expect(keepOurs).toHaveBeenCalledTimes(1);
    workspace.notice = null;
    cleanup();

    // 2. Her own file and a shared one with the same name (ED-14).
    const keepMine = spy("keepMine");
    const takeTheirs = spy("takeTheirs");
    render(BannerHost, {});
    render(FileBanners, {});
    workspace.fileBanners = [{ kind: "homonym", path: "a.typ", theirs: "a-1f.typ" }];
    flushSync();
    two = document.querySelectorAll('[data-two-versions="homonym"]');
    expect(two).toHaveLength(1);
    expect(labels(two[0] as Element)).toEqual(["Garder ma version", project]);
    click(two[0]?.querySelectorAll("button")[0] as Element);
    expect(keepMine).toHaveBeenCalledWith("a.typ");
    await settle();
    click(two[0]?.querySelectorAll("button")[1] as Element);
    expect(takeTheirs).toHaveBeenCalledWith("a.typ");
    workspace.fileBanners = [];
    cleanup();

    // 3. A reader's copy edited outside (ED-17), then kept and promoted.
    const keepUnshared = spy("keepUnshared");
    const restore = spy("restoreShared");
    const share = spy("shareMine");
    render(BannerHost, {});
    render(FileBanners, {});
    workspace.fileBanners = [{ kind: "diverged", path: "n.md", kept: false, canShare: false }];
    flushSync();
    two = document.querySelectorAll('[data-two-versions="reader"]');
    expect(two).toHaveLength(1);
    expect(labels(two[0] as Element)).toEqual(["Garder ma version", project]);
    click(two[0]?.querySelectorAll("button")[0] as Element);
    expect(keepUnshared).toHaveBeenCalledWith("n.md");
    await settle();
    click(two[0]?.querySelectorAll("button")[1] as Element);
    expect(restore).toHaveBeenCalledWith("n.md");
    await settle();
    workspace.fileBanners = [{ kind: "diverged", path: "n.md", kept: true, canShare: true }];
    flushSync();
    two = document.querySelectorAll('[data-two-versions="reader"]');
    expect(labels(two[0] as Element)).toEqual([project, "Partager ma version"]);
    click(two[0]?.querySelectorAll("button")[1] as Element);
    expect(share).toHaveBeenCalledWith("n.md");
    // Two buttons at most, and « Intégrer » nowhere (BN-1, the glossary).
    expect(document.body.textContent).not.toContain("Intégrer");
  });
});
