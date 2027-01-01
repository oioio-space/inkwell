import { Repo } from "@automerge/automerge-repo";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { notice } from "../ui/notice.svelte";
import { workspace } from "./workspace.svelte";

// FM1c-2a1, FO-9 (docs/protocol/spec.md §4.10.3, MF-5): what `open(nodeId)` promises whatever G holds, and how the
// view shown follows its node when G changes. The same renames are driven through two real instances in
// e2e/fm1c2a1.spec.ts.

// The Wails runtime dials its host on import; opening a file never needs it.
vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

const A = "0a".repeat(16);
const B = "0b".repeat(16);
/** What G gives: the path of each node on this device. */
const paths = new Map<string, string>();
const repo = new Repo({ isEphemeral: true });
/** A promise and what settles it. */
function signal(): { on: Promise<void>; give: () => void } {
  let give: () => void = () => {};
  const on = new Promise<void>((resolve) => {
    give = resolve;
  });
  return { on, give };
}
/** The reading of a file: `asked` once the page asks for its text, which goes once `release` is given. */
type Reading = { asked: ReturnType<typeof signal>; release: ReturnType<typeof signal> };
let readings: Map<string, Reading>;
const reading = (path: string): Reading => {
  const known = readings.get(path) ?? { asked: signal(), release: signal() };
  readings.set(path, known);
  return known;
};

beforeEach(async () => {
  readings = new Map();
  paths.set(A, "a.md").set(B, "b.md");
  vi.spyOn(globalThis, "fetch").mockImplementation(async (url, init) => {
    if (init?.method === "HEAD")
      return new Response(null, { status: 200, headers: { ETag: '"1"' } });
    const path = new URL(String(url), "http://inkwell.test").searchParams.get("path") ?? "";
    reading(path).asked.give();
    await reading(path).release.on;
    return new Response(`text of ${path}\n`, { status: 200 });
  });
  vi.spyOn(workspace, "refreshInfo").mockResolvedValue();
  vi.spyOn(workspace, "pathOfNode").mockImplementation((node) => paths.get(node));
  workspace.files = ["main.typ", ...paths.values()].map((path) => ({
    path,
    size: 8,
    main: path === "main.typ",
  }));
  await workspace.openFile("main.typ");
  notice.hide();
});
afterEach(async () => {
  vi.restoreAllMocks();
  await workspace.openFile("main.typ");
  workspace.files = [];
  notice.hide();
});

/** Opens the file of `node` and lets its text go once it is asked for. */
async function openShown(node: string): Promise<void> {
  const read = reading(paths.get(node) ?? "");
  const opening = workspace.openNode(node);
  await read.asked.on;
  read.release.give();
  await opening;
}

it("FM1c2a1-N1 FO-9 a node G does not have opens nothing: the file shown stays, and the person is told", async () => {
  await openShown(A);
  expect(workspace.current).toBe("a.md");
  await workspace.openNode("0c".repeat(16));
  expect(workspace.current).toBe("a.md");
  expect(workspace.opened?.text).toBe("text of a.md\n");
  expect([...readings.keys()], "no other file was read").toEqual(["a.md"]);
  expect(notice.text).toBeTruthy();
});

it("FM1c2a1-N2 FO-9 of two openings the last one asked for wins, even when the first one ends after it", async () => {
  const first = workspace.openNode(A);
  await reading("a.md").asked.on;
  await openShown(B);
  reading("a.md").release.give();
  await first;
  expect(workspace.current).toBe("b.md");
  expect(workspace.opened?.text).toBe("text of b.md\n");
});

/** The file shown is on a document from now on, as FileDocs gives it: her place in it is the editor's. */
function onDocument() {
  const handle = repo.create({ text: workspace.opened?.text ?? "" });
  if (workspace.opened) workspace.opened = { ...workspace.opened, handle };
  return { handle, opened: workspace.opened, view: workspace.viewId };
}

it("FM1c2a1-N3 FO-9 the file shown is renamed in G: the same view, under its new name, neither closed nor read again", async () => {
  await openShown(A);
  const before = onDocument();
  paths.set(A, "moved.md");
  workspace.followNode();
  expect(workspace.current).toBe("moved.md");
  expect(workspace.viewId, "no other view").toBe(before.view);
  expect(workspace.opened, "the same document and state").toBe(before.opened);
  expect([...readings.keys()], "read once, when it was opened").toEqual(["a.md"]);
});

it("FM1c2a1-N4 FO-9 a file shown, not shared, whose document became the one of a node elsewhere: the same view, under that node's name", async () => {
  workspace.files = [...workspace.files, { path: "mine.md", size: 8, main: false }];
  const opening = workspace.openFile("mine.md");
  await reading("mine.md").asked.on;
  reading("mine.md").release.give();
  await opening;
  const before = onDocument();
  workspace.followNode();
  expect(workspace.current, "no node: nothing to follow").toBe("mine.md");
  const named = vi.spyOn(workspace, "nodeOfDocument");
  named.mockImplementation((url) => (url === before.handle.url ? A : undefined));
  workspace.followNode();
  expect(workspace.current).toBe("a.md");
  expect(workspace.viewId).toBe(before.view);
  expect(workspace.opened).toBe(before.opened);
  expect([...readings.keys()]).toEqual(["mine.md"]);
});
