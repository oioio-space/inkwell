import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { movedFrom } from "../store/fileIndex";
import { notice } from "../ui/notice.svelte";
import { workspace } from "./workspace.svelte";

// FM1c-2a1, FO-9: the file shown, gone from its path, is asked of G by its nominal path before it is called gone.
// What « moved » is, is proved in files.fm1c2a1.code.test.ts.

// The Wails runtime dials its host on import; opening a file never needs it.
vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

vi.mock("../store/fileIndex", async (original) => ({
  ...(await original<object>()),
  movedFrom: vi.fn(() => false),
}));

const A = "0a".repeat(16);
const B = "0b".repeat(16);
/** What G gives: the path of each node on this device. */
const paths = new Map<string, string>();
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

it("FM1c2a1-X8 FO-9 the file shown whose node changed its path stays shown until the tree gives the new one", async () => {
  vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
  try {
    await openShown(A);
    vi.mocked(fetch).mockImplementation(async () => new Response(null, { status: 404 }));
    vi.mocked(movedFrom).mockReturnValue(true);
    await vi.advanceTimersByTimeAsync(5_000);
    expect(movedFrom).toHaveBeenLastCalledWith(undefined, undefined, A, "a.md");
    expect(workspace.current).toBe("a.md");
  } finally {
    vi.mocked(movedFrom).mockReturnValue(false);
    vi.useRealTimers();
  }
});
