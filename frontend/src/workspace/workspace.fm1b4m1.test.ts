import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { PendingText } from "../store/pendingText";
import { workspace } from "./workspace.svelte";

// FM1b-4m1 (docs/design/spec.md §5.7, GF-1): the view leaves the screen only for another content. The project is opened
// on stand-ins, as in workspace.fm1b4k.test.ts: only what FileDocs gives to show matters.

/** A real document URL (DU-1): the workspace parses every root. */
const ROOT = vi.hoisted(() => "automerge:2GhQLH2FZjA34fYBByxLAhnyw4s4");
const files = vi.hoisted(() => [
  { path: "main.typ", size: 1, main: true },
  { path: "notes.md", size: 2, main: false },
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
  openGenesis: async () => ({}),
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
      return files;
    }
  },
}));
/** What FileDocs gives the next time a file is opened, and how it asks for it. */
const given = vi.hoisted(() => ({
  view: undefined as unknown,
  reopen: (_: string) => {},
  opened: 0,
}));
vi.mock("./files.svelte", async (original) => ({
  ...(await original<typeof import("./files.svelte")>()),
  FileDocs: class {
    banners = [];
    rightsChanged() {}
    activity = [];
    paths = [];
    ready = Promise.resolve();
    constructor(options: { onReopen: (path: string) => void }) {
      given.reopen = options.onReopen;
    }
    start() {}
    stop() {}
    leave() {}
    release() {}
    nodeOfPath() {}
    nodeOfUrl() {}
    handleAt() {}
    pathsByNode() {
      return new Map();
    }
    blobVersions() {}
    genesisAuthor() {}
    writeNow() {}
    async written() {}
    async open() {
      given.opened++;
      return given.view;
    }
  },
}));

beforeEach(async () => {
  vi.spyOn(globalThis, "fetch").mockImplementation(async (_, init) =>
    init?.method === "HEAD"
      ? new Response(null, { status: 200, headers: { ETag: '"1"' } })
      : new Response("x\n", { status: 200 }),
  );
  await workspace.start();
  await workspace.refreshFiles();
});
afterEach(async () => {
  await workspace.openFile("main.typ");
  await workspace.stop();
  vi.restoreAllMocks();
});

const handle = (url: string) =>
  ({
    url,
    isReady: () => true,
    doc: () => ({ text: "x\n" }),
    on() {},
    off() {},
    change() {},
  }) as never;
const shared = (h: never) => ({ path: "notes.md", handle: h, readOnly: false });
/** FileDocs asks for her file again, as after an opt-out Go refused, and gives `view`. */
async function reopened(view: unknown) {
  const asked = given.opened;
  given.view = view;
  given.reopen("notes.md");
  for (let i = 0; i < 20; i++) await new Promise((r) => setTimeout(r, 0));
  expect(given.opened).toBe(asked + 1);
}

it("FM1b4m1-W1 GF-1 shared meanwhile, her file opened again keeps the text she types in", async () => {
  const doc = handle("first");
  const typed = new PendingText("x\n", async () => ({ handle: doc, base: [] as never }));
  given.view = { path: "notes.md", pending: typed, readOnly: false };
  await workspace.openFile("notes.md");
  await typed.ready();
  const id = workspace.viewId;
  await reopened(shared(doc));
  expect([workspace.viewId, workspace.opened?.pending]).toEqual([id, typed]);
});

it("FM1b4m1-W2 GF-1 opened again on its document it keeps its view; another document is another view", async () => {
  const doc = handle("first");
  given.view = shared(doc);
  await workspace.openFile("notes.md");
  const id = workspace.viewId;
  await reopened(shared(doc));
  expect(workspace.viewId).toBe(id);
  await reopened(shared(handle("second")));
  expect([workspace.viewId, workspace.opened?.handle?.url]).toEqual([id + 1, "second"]);
});

it("FM1b4m1-W3 GF-1 her file left its document for the disk's text: that is another view", async () => {
  given.view = shared(handle("first"));
  await workspace.openFile("notes.md");
  const id = workspace.viewId;
  await reopened({ path: "notes.md", text: "x\n", readOnly: true });
  expect(workspace.viewId).toBe(id + 1);
  await reopened({ path: "notes.md", text: "y\n", readOnly: true });
  expect(workspace.viewId, "two read-only texts, no document in either").toBe(id + 2);
});
