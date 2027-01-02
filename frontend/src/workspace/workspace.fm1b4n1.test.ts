import { EditorView } from "@codemirror/view";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { session } from "../ui/editorSession.svelte";
import { notice } from "../ui/notice.svelte";
import { workspace } from "./workspace.svelte";

// FM1b-4n1 (docs/design/spec.md §5.7, GF-4): a file renamed or removed outside Inkwell stays in view, and the keyboard
// with it: no word she types on lands in another file. The project is opened on stand-ins, as in
// workspace.fm1b4m1.test.ts: only what FileDocs gives to show matters.

/** A real document URL (DU-1): the workspace parses every root. */
const ROOT = vi.hoisted(() => "automerge:2GhQLH2FZjA34fYBByxLAhnyw4s4");
const files = vi.hoisted(() => [
  { path: "main.typ", size: 1, main: true },
  { path: "notes.md", size: 2, main: false },
  { path: "table.csv", size: 2, main: false },
  { path: "photo.png", size: 2, main: false },
]);
vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Session: {
    LocalPeer: async () => "me",
    Standing: async () => "member",
    CanTakeOver: async () => false,
    Members: async () => [],
    ProjectID: async () => "ab".repeat(32),
    PendingJoin: async () => ({ waiting: false, root: "", inviter: "", name: "" }),
  },
  Projects: { Current: async () => ({ RootURL: ROOT }), SetRootURL: async () => {} },
}));
vi.mock("@automerge/automerge-repo", async (original) => ({
  ...(await original<typeof import("@automerge/automerge-repo")>()),
  Repo: class {
    handles = {};
    on() {}
    off() {}
    async find() {}
    async shutdown() {}
  },
}));
vi.mock("../net/WailsNetworkAdapter", () => ({
  WailsNetworkAdapter: class {
    on() {}
    onRoles() {}
    onLinks() {}
    onSync() {}
    onSealed() {}
    onProject() {
      return () => {};
    }
    setProject() {}
    announcedPeers() {
      return [];
    }
    heardHeads() {
      return new Map();
    }
    disconnect() {}
    projectOf() {}
    roleOf() {
      return { role: "writer", suspended: false };
    }
  },
}));
vi.mock("../net/scope", async (original) => ({
  ...(await original<typeof import("../net/scope")>()),
  openScope: async () => ({ url: ROOT, doc: () => ({ text: "" }), on() {}, off() {} }),
  bindScope: () => () => {},
}));
vi.mock("../store/genesis", async (original) => ({
  ...(await original<typeof import("../store/genesis")>()),
  openGenesis: async () => ({ doc: () => undefined, on() {}, off() {} }),
}));
vi.mock("../store/journal", () => ({
  SaveJournal: class {
    static async replay() {
      return 0;
    }
    watch() {}
    known() {}
    changed() {
      return false;
    }
  },
}));
vi.mock("../store/follow", async (original) => {
  const real = await original<typeof import("../store/follow")>();
  return {
    ...real,
    Followers: class extends real.Followers {
      override follow() {
        return {} as ReturnType<InstanceType<typeof real.Followers>["follow"]>;
      }
      override unfollow() {}
      override stop() {}
    },
  };
});
vi.mock("../store/GoStorageAdapter", () => ({
  GoStorageAdapter: class {
    onExternal() {}
    onLeaving() {}
    onSuperseded() {}
    onProgress() {}
    close() {}
    async readProjection() {}
    async listFiles() {
      return [...files];
    }
  },
}));
/** What FileDocs gives when a file is opened, the files it holds published, and the calls about a file gone. */
const given = vi.hoisted(() => ({
  view: undefined as unknown,
  paths: [] as string[],
  /** The node of each path. */
  nodes: new Map<string, string>(),
  changed: () => {},
  left: [] as string[],
  reopen: (_path: string) => {},
  /** What the window does when a view is made anew: when her keys are put by, and once it is shown. */
  remade: () => {},
}));
vi.mock("./files.svelte", async (original) => ({
  ...(await original<typeof import("./files.svelte")>()),
  FileDocs: class {
    constructor(o: { onReopen(path: string): void; onChange(): void }) {
      given.reopen = o.onReopen;
      given.changed = o.onChange;
    }
    banners = [];
    rightsChanged() {}
    activity = [];
    ready = Promise.resolve();
    get paths() {
      return given.paths;
    }
    start() {}
    stop() {}
    leave() {}
    release() {
      given.remade();
    }
    nodeOfPath(path: string) {
      return given.nodes.get(path);
    }
    nodeOfUrl() {}
    handleAt() {}
    pathsByNode() {
      return new Map([...given.nodes].map(([path, node]) => [node, path]));
    }
    blobVersions() {}
    genesisAuthor() {}
    writeNow() {}
    async written() {}
    async fileGone(path: string) {
      given.left.push(path);
      given.remade();
      given.reopen(path); // a view whose document is not built asks for its file again, before the list is read
    }
    async recreateGone() {
      return "made";
    }
    async open() {
      return given.view;
    }
  },
}));

/** The text of the files on the disk: undefined once the open one was renamed or removed outside Inkwell. */
let onDisk: string | undefined;
/** Go cannot tell: a refused permission, a network folder that does not answer. */
let silent = false;
/** Go answers what version the file is, and its text cannot be read. */
let unreadable = false;
let said: { mock: { calls: unknown[][] } };

beforeEach(async () => {
  onDisk = "x\n";
  silent = false;
  unreadable = false;
  given.remade = () => {};
  given.paths = [];
  given.nodes.clear();
  given.left = [];
  vi.spyOn(globalThis, "fetch").mockImplementation(async (_, init) => {
    if (silent) return new Response(null, { status: 503 });
    if (onDisk === undefined) return new Response(null, { status: 404 });
    return init?.method === "HEAD"
      ? new Response(null, { status: 200, headers: { ETag: `"${onDisk}"` } })
      : new Response(onDisk, { status: unreadable ? 503 : 200 });
  });
  said = vi.spyOn(notice, "showLive");
  await workspace.start();
  await workspace.refreshFiles();
  vi.useFakeTimers();
});
afterEach(async () => {
  vi.useRealTimers();
  session.view = undefined;
  document.body.replaceChildren();
  await workspace.openFile("main.typ");
  await workspace.stop();
  vi.restoreAllMocks();
});

const handle = () =>
  ({
    url: ROOT,
    isReady: () => true,
    doc: () => ({ text: "typed x\n" }),
    on() {},
    off() {},
    change() {},
  }) as never;

/** Opens `path` on `view`, then takes its file away; resolves once the view has looked twice. */
async function gone(path: string, view: unknown) {
  given.view = view;
  await workspace.openFile(path);
  onDisk = undefined;
  await vi.advanceTimersByTimeAsync(5000);
}
/** The file shown, why it is read-only, and the text its view shows when it has no document. */
const shown = () => [workspace.current, workspace.file.readOnly, workspace.opened?.text];

it("FM1b4n1-V1 GF-4 a file not shared, gone: the same file stays shown, read-only, with its text", async () => {
  await gone("notes.md", { path: "notes.md", text: "x\n", readOnly: true, optedOut: true });
  expect(shown()).toEqual(["notes.md", "gone", "x\n"]);
  expect(said.mock.calls.length, "said once").toBe(1);
  const [say] = said.mock.calls[0] as [() => string];
  const text = say().replace(/[\u2068\u2069]/g, "");
  expect(text, "true too of a file another person removed").toMatch(
    /^notes\.md (n'est plus dans le projet|is no longer in the project)$/,
  );
});

it("FM1b4n1-V2 GF-4 a table and an image: main.typ never takes their place", async () => {
  for (const path of ["table.csv", "photo.png"]) {
    onDisk = "x\n";
    await gone(path, { path, text: "x\n", readOnly: true });
    expect([workspace.current, workspace.file.readOnly]).toEqual([path, "gone"]);
  }
  // An image has no text to type in: whatever is under its name opens again.
  onDisk = "another image";
  await vi.advanceTimersByTimeAsync(2500);
  expect([workspace.current, workspace.file.readOnly]).toEqual(["photo.png", undefined]);
});

it("FM1b4n1-V3 GF-4 her first edit, not in the file yet: no document takes a key, her text is kept", async () => {
  await gone("notes.md", { path: "notes.md", handle: handle(), readOnly: false });
  expect(shown()).toEqual(["notes.md", "gone", "typed x\n"]);
  expect([workspace.opened?.handle, given.left]).toEqual([undefined, ["notes.md"]]);
});

it("FM1b4n1-V4 GF-4 a shared file keeps its document, and stays hers to write in", async () => {
  given.paths = ["notes.md"];
  const mine = handle();
  await gone("notes.md", { path: "notes.md", handle: mine, readOnly: false });
  expect([workspace.current, workspace.file.readOnly]).toEqual(["notes.md", undefined]);
  expect([workspace.opened?.handle === mine, given.left]).toEqual([true, []]);
  expect(said.mock.calls.length, "the banner of its document says it").toBe(0);
});

it("FM1b4n1-V5 GF-4 the file is back, shared by someone meanwhile or not: it opens on the same text only", async () => {
  await gone("notes.md", { path: "notes.md", text: "x\n", readOnly: true });
  given.paths = ["notes.md"];
  given.view = { path: "notes.md", handle: handle(), readOnly: false };
  onDisk = "y\n";
  await vi.advanceTimersByTimeAsync(2500);
  expect(shown(), "shared, and not her text").toEqual(["notes.md", "replaced", "x\n"]);
  onDisk = "x\n";
  await vi.advanceTimersByTimeAsync(2500);
  expect([workspace.current, workspace.file.readOnly]).toEqual(["notes.md", undefined]);
  expect(workspace.opened?.handle).toBeDefined();
});

it("FM1b4n1-V6 GF-4 a shared file, gone, then removed by someone: read-only at the next look", async () => {
  given.paths = ["notes.md"];
  await gone("notes.md", { path: "notes.md", handle: handle(), readOnly: false });
  expect(workspace.file.readOnly, "its document is there to write in").toBeUndefined();
  given.paths = [];
  await vi.advanceTimersByTimeAsync(3000);
  expect(shown()).toEqual(["notes.md", "gone", "typed x\n"]);
  expect(workspace.opened?.handle, "no document takes a word nobody would read").toBeUndefined();
});

it("FM1b4n1-V7 GF-4 absent at one look only, as when an editor saves: nothing said, the view is the same", async () => {
  given.view = { path: "notes.md", handle: handle(), readOnly: false };
  await workspace.openFile("notes.md");
  const view = workspace.viewId;
  onDisk = undefined;
  await vi.advanceTimersByTimeAsync(1100);
  onDisk = "x\n";
  await vi.advanceTimersByTimeAsync(4000);
  expect([workspace.current, workspace.file.readOnly]).toEqual(["notes.md", undefined]);
  expect([workspace.viewId - view, said.mock.calls.length, given.left]).toEqual([0, 0, []]);
});

it("FM1b4n1-V8 GF-4 the file is back as it was, byte for byte and date for date: it opens again", async () => {
  await gone("notes.md", { path: "notes.md", text: "x\n", readOnly: true });
  expect(workspace.file.readOnly).toBe("gone");
  onDisk = "x\n";
  await vi.advanceTimersByTimeAsync(2500);
  expect([workspace.file.readOnly, workspace.opened?.text]).toEqual([undefined, "x\n"]);
});

it("FM1b4n1-V9 GF-4 no answer is no look: a folder that does not answer does not make a file gone", async () => {
  given.view = { path: "notes.md", handle: handle(), readOnly: false };
  await workspace.openFile("notes.md");
  const view = workspace.viewId;
  silent = true;
  await vi.advanceTimersByTimeAsync(6000);
  expect([workspace.current, workspace.file.readOnly]).toEqual(["notes.md", undefined]);
  expect([workspace.viewId - view, said.mock.calls.length, given.left]).toEqual([0, 0, []]);
});

it("FM1b4n1-V10 GF-4 a shared file gone, back, then not shared any more: one look is one look again", async () => {
  given.paths = ["notes.md"];
  await gone("notes.md", { path: "notes.md", handle: handle(), readOnly: false });
  onDisk = "x\n";
  await vi.advanceTimersByTimeAsync(3000);
  given.paths = [];
  onDisk = undefined;
  await vi.advanceTimersByTimeAsync(1000);
  onDisk = "x\n";
  await vi.advanceTimersByTimeAsync(3000);
  expect([workspace.file.readOnly, said.mock.calls.length, given.left]).toEqual([undefined, 0, []]);
});

it("FM1b4n1-V11 GF-4 the window is hidden: the disk is not asked until it is shown", async () => {
  given.view = { path: "notes.md", text: "x\n", readOnly: true };
  await workspace.openFile("notes.md");
  const hidden = vi.spyOn(document, "hidden", "get").mockReturnValue(true);
  const asked = vi.mocked(globalThis.fetch).mock.calls.length;
  onDisk = undefined;
  await vi.advanceTimersByTimeAsync(5000);
  expect(vi.mocked(globalThis.fetch).mock.calls.length - asked).toBe(0);
  hidden.mockReturnValue(false);
  await vi.advanceTimersByTimeAsync(3000);
  expect(workspace.file.readOnly).toBe("gone");
});

it("FM1b4n1-V12 GF-4 missed once, left, then opened again: one look is one look again", async () => {
  given.view = { path: "notes.md", text: "x\n", readOnly: true };
  await workspace.openFile("notes.md");
  onDisk = undefined;
  await vi.advanceTimersByTimeAsync(1100);
  await workspace.openFile("main.typ");
  onDisk = "x\n";
  await workspace.openFile("notes.md");
  onDisk = undefined;
  await vi.advanceTimersByTimeAsync(1100);
  onDisk = "x\n";
  await vi.advanceTimersByTimeAsync(3000);
  expect([workspace.file.readOnly, said.mock.calls.length, given.left]).toEqual([undefined, 0, []]);
});

it("FM1b4n1-V13 FD-4 « Recréer »: the sidebar lists the file made again", async () => {
  files.push({ path: "lettre.md", size: 2, main: false });
  expect(await workspace.recreateGone("lettre.md")).toBe("made");
  files.pop();
  expect(workspace.files.map((f) => f.path)).toContain("lettre.md");
});

/** Takes the open file away and puts another one under its name; resolves once the view has looked at it. */
async function replaced(view: unknown, text = "another\n") {
  await gone("notes.md", view);
  onDisk = text;
  await vi.advanceTimersByTimeAsync(2500);
}
/** A view of her first keys, not in the file yet: shown on its text, its document not built. */
const typing = () => ({
  path: "notes.md",
  pending: { text: () => "typed x\n", onReady: () => () => {}, onTakenBack: () => () => {} },
  readOnly: false,
});

it("FM1b4n1-V14 GF-4 another file takes the name: the view stays as it was, read-only, and says so", async () => {
  const w = inWindow();
  await gone("notes.md", typing());
  const kept = w.at();
  const view = workspace.viewId;
  given.view = { path: "notes.md", handle: handle(), readOnly: false };
  onDisk = "another\n";
  await vi.advanceTimersByTimeAsync(5000);
  expect(shown()).toEqual(["notes.md", "replaced", "typed x\n"]);
  expect([workspace.viewId - view, workspace.opened?.handle]).toEqual([0, undefined]);
  expect(said.mock.calls.length, "the toast of the file gone, no other").toBe(1);
  expect([document.activeElement === kept, given.left]).toEqual([true, ["notes.md"]]);
});

it("FM1b4n1-V15 GF-4 she chooses that name in the list: the other file opens", async () => {
  await replaced(typing());
  expect(workspace.file.readOnly, "not by itself").toBe("replaced");
  await workspace.openFile("notes.md");
  expect([workspace.current, workspace.file.readOnly]).toEqual(["notes.md", undefined]);
});

it("FM1b4n1-V16 GF-4 no answer decides nothing; the other file leaves: the first line is back", async () => {
  await gone("notes.md", typing());
  onDisk = "another\n";
  unreadable = true;
  await vi.advanceTimersByTimeAsync(3000);
  expect(workspace.file.readOnly, "its text cannot be read").toBe("gone");
  unreadable = false;
  await vi.advanceTimersByTimeAsync(2000);
  expect(workspace.file.readOnly).toBe("replaced");
  silent = true;
  await vi.advanceTimersByTimeAsync(3000);
  expect(workspace.file.readOnly, "no answer").toBe("replaced");
  silent = false;
  onDisk = undefined;
  await vi.advanceTimersByTimeAsync(3000);
  expect(workspace.file.readOnly).toBe("gone");
  onDisk = "x\n";
  await vi.advanceTimersByTimeAsync(2500);
  expect(workspace.file.readOnly, "and hers is hers when it comes back").toBeUndefined();
});

// A browser tells of a selection later; happy-dom at once, in the middle of the editor's own update, which refuses it.
document.addEventListener("selectionchange", (e) => e.stopImmediatePropagation());

/** The view in the window, an editor on the text shown: the keyboard is there while `at()` is the element focused. */
function inWindow() {
  const pane = document.createElement("div");
  pane.className = "side-source";
  const aside = document.createElement("button");
  document.body.replaceChildren(pane, aside);
  let view: EditorView;
  /** The view is made anew; the editor takes a keyboard that nothing holds, a read-only text does not. */
  const remade = () => {
    const doc = workspace.opened?.text ?? workspace.opened?.pending?.text() ?? "";
    pane.replaceChildren();
    view = new EditorView({ doc, parent: pane });
    session.view = view;
    if (document.activeElement === document.body && !workspace.opened?.gone) view.focus();
  };
  remade();
  given.remade = remade;
  return { aside, at: () => view.contentDOM, view: () => view };
}

it("FM1b4n1-V17 GF-4 the keyboard stays in the text, and follows the file back only if it was there", async () => {
  const w = inWindow();
  await gone("notes.md", typing());
  expect(document.activeElement).toBe(w.at());
  onDisk = "x\n";
  await vi.advanceTimersByTimeAsync(2500);
  expect([workspace.file.readOnly, document.activeElement === w.at()]).toEqual([undefined, true]);
  onDisk = undefined;
  await vi.advanceTimersByTimeAsync(5000);
  (document.activeElement as HTMLElement).blur(); // she clicks elsewhere
  onDisk = "x\n";
  await vi.advanceTimersByTimeAsync(2500);
  expect([workspace.file.readOnly, document.activeElement === document.body]).toEqual([
    undefined,
    true,
  ]);
});

it("FM1b4n1-V18 ED-8 a published file is not read again at each of her saves", async () => {
  given.paths = ["notes.md"];
  given.view = { path: "notes.md", handle: handle(), readOnly: false };
  await workspace.openFile("notes.md");
  const reads = () =>
    vi.mocked(globalThis.fetch).mock.calls.filter(([, i]) => i?.method !== "HEAD").length;
  const before = reads();
  for (const text of ["a\n", "b\n", "c\n"]) {
    onDisk = text;
    await vi.advanceTimersByTimeAsync(2000);
  }
  expect(reads() - before).toBe(0);
});

it("FM1b4n1-V19 GF-4 « Recréer », two texts joined: the file opens, hers to write in", async () => {
  await gone("notes.md", typing());
  given.view = { path: "notes.md", handle: handle(), readOnly: false };
  onDisk = "typed x\ntyped twice\n";
  expect(await workspace.recreateGone("notes.md")).toBe("made");
  expect([workspace.current, workspace.file.readOnly]).toEqual(["notes.md", undefined]);
});

it("FM1b4n1-V20 GF-4 what is under the name holds the very text shown: it opens", async () => {
  await replaced(typing());
  expect(workspace.file.readOnly).toBe("replaced");
  onDisk = "typed x\n";
  await vi.advanceTimersByTimeAsync(2500);
  expect(workspace.file.readOnly).toBeUndefined();
});

it("FM1b4n1-V21 GF-4 a shared file is known by what its view shows, not by what it read at opening", async () => {
  given.paths = ["notes.md"];
  given.nodes.set("notes.md", "hers");
  await gone("notes.md", typing());
  given.paths = []; // someone removes it
  given.nodes.clear();
  await vi.advanceTimersByTimeAsync(3000);
  onDisk = "x\n";
  await vi.advanceTimersByTimeAsync(2500);
  expect(workspace.file.readOnly).toBe("replaced");
  onDisk = "typed x\n";
  await vi.advanceTimersByTimeAsync(2500);
  expect(workspace.file.readOnly).toBeUndefined();
});

it("FM1b4n1-V22 GF-4 back unchanged under her first keys, on their document: it opens, her words in it or not", async () => {
  const view = typing();
  const onReady = (built: (h: never) => void) => {
    built(handle());
    return () => {};
  };
  await gone("notes.md", { ...view, pending: { ...view.pending, onReady } });
  expect(workspace.file.readOnly).toBe("gone");
  onDisk = "x\n"; // she had her words forgotten: nothing will write them
  await vi.advanceTimersByTimeAsync(2500);
  expect([workspace.current, workspace.file.readOnly]).toEqual(["notes.md", undefined]);
});

it("FM1b4n1-V23 GF-4 the other file is shared, then renamed in the project: the view does not follow it", async () => {
  await replaced(typing());
  given.nodes.set("notes.md", "other");
  given.changed();
  given.nodes.clear();
  given.nodes.set("letter.md", "other");
  given.changed();
  await vi.advanceTimersByTimeAsync(100);
  expect(shown()).toEqual(["notes.md", "replaced", "typed x\n"]);
});

it("FM1b4n1-V24 GF-4 the caret stays where it was: read-only, the file back, and made again by « Recréer »", async () => {
  const w = inWindow();
  given.view = typing();
  await workspace.openFile("notes.md");
  const caret = () => w.view().state.selection.main.head;
  w.view().dispatch({ selection: { anchor: 7 } }); // after the x of « typed x »
  const scrolled = vi.spyOn(EditorView.prototype, "scrollSnapshot");
  onDisk = undefined;
  await vi.advanceTimersByTimeAsync(5000);
  expect([workspace.file.readOnly, caret()]).toEqual(["gone", 7]);
  expect(scrolled, "the scroll goes with it").toHaveBeenCalled();
  given.view = { ...typing(), pending: { ...typing().pending, text: () => "x\n" } };
  onDisk = "x\n"; // back without her words: still after its x
  await vi.advanceTimersByTimeAsync(2500);
  expect([workspace.file.readOnly, caret()]).toEqual([undefined, 1]);
  onDisk = undefined;
  await vi.advanceTimersByTimeAsync(5000);
  given.view = { ...typing(), pending: { ...typing().pending, text: () => "typed x\n" } };
  onDisk = "typed x\n";
  expect(await workspace.recreateGone("notes.md")).toBe("made");
  expect([workspace.file.readOnly, caret()]).toEqual([undefined, 7]);
});

it("FM1b4n1-V25 GF-4 she opens another file while hers is read again: her place is not given to that one", async () => {
  const w = inWindow();
  given.view = typing();
  await workspace.openFile("notes.md");
  w.view().dispatch({ selection: { anchor: 7 } });
  onDisk = undefined;
  await vi.advanceTimersByTimeAsync(5000);
  let arrive = (_view: unknown) => {};
  given.view = new Promise((resolve) => {
    arrive = resolve;
  });
  onDisk = "typed x\n";
  const made = workspace.recreateGone("notes.md");
  await vi.advanceTimersByTimeAsync(1);
  given.view = { ...typing(), path: "table.csv" };
  await workspace.openFile("table.csv");
  arrive(typing());
  await made;
  expect([workspace.current, w.view().state.selection.main.head]).toEqual(["table.csv", 0]);
});
