import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { PendingText } from "../store/pendingText";
import type { FileView } from "./files.svelte";
import { workspace } from "./workspace.svelte";

// FM1b-4k (docs/protocol/spec.md §4.10.1, FD-4 « Quitter le document »): what the workspace owns of a first edit that
// comes back to its file. The project is opened on stand-ins: only what FileDocs gives to show matters.

/** A real document URL (DU-1): the workspace parses every root. */
const ROOT = vi.hoisted(() => "automerge:2GhQLH2FZjA34fYBByxLAhnyw4s4");
const files = vi.hoisted(() => [
  { path: "main.typ", size: 1, main: true },
  { path: "notes.md", size: 2, main: false },
]);
/** What Go and the net adapter say of this device, and how the latter tells it changed. */
const rights = vi.hoisted(() => ({
  standing: "member",
  role: { role: "writer", suspended: false } as { role: string; suspended: boolean } | undefined,
  roles: () => {},
  seal: () => {},
}));
vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Session: {
    LocalPeer: async () => "me",
    Standing: async () => rights.standing,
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
    onRoles(f: () => void) {
      rights.roles = f;
    }
    onLinks() {}
    onSync() {}
    onSealed(f: () => void) {
      rights.seal = f;
    }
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
      return rights.role;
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
/** What FileDocs gives the next time a file is opened, and what the workspace told it at its start. */
const given = vi.hoisted(() => ({
  view: undefined as unknown,
  options: undefined as unknown,
  opened: () => {},
}));
vi.mock("./files.svelte", async (original) => ({
  ...(await original<typeof import("./files.svelte")>()),
  FileDocs: class {
    /** As FileDocs does it (FD-4): a text that waits for the right to write is said, once rights are known. */
    get banners() {
      const o = given.options as Options;
      return o.locked() && o.rightsKnown() ? [{ kind: "waiting", path: "notes.md" }] : [];
    }
    rightsChanged() {
      (given.options as Options).onChange();
    }
    activity = [];
    paths = [];
    ready = Promise.resolve();
    constructor(options: unknown) {
      given.options = options;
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
      given.opened();
      return given.view;
    }
  },
}));

beforeEach(() => {
  vi.spyOn(globalThis, "fetch").mockImplementation(async (_, init) =>
    init?.method === "HEAD"
      ? new Response(null, { status: 200, headers: { ETag: '"1"' } })
      : new Response("x\n", { status: 200 }),
  );
});
afterEach(async () => {
  await workspace.openFile("main.typ");
  await workspace.stop();
  vi.restoreAllMocks();
});

const never = () => new Promise<undefined>(() => {});
const view = (pending: PendingText): FileView => ({ path: "notes.md", pending, readOnly: false });
type Options = {
  onReopen: (path: string) => void;
  onChange: () => void;
  locked: () => boolean;
  rightsKnown: () => boolean;
};

it("FM1b4k-W1 FD-4 her file opened again on the very text she types in is the same view: no remount, her caret stays", async () => {
  await workspace.start();
  await workspace.refreshFiles();
  const shown = new PendingText("x\n", never);
  const opened = vi.fn();
  given.opened = opened;
  given.view = view(shown);
  await workspace.openFile("notes.md");
  const id = workspace.viewId;
  expect(workspace.opened?.pending).toBe(shown);
  (given.options as Options).onReopen("notes.md"); // the first edit came back to its file
  for (let i = 0; i < 20; i++) await new Promise((r) => setTimeout(r, 0));
  expect(opened, "FileDocs was asked for it again").toHaveBeenCalledTimes(2);
  expect([workspace.viewId, workspace.opened?.pending]).toEqual([id, shown]);
  // Another text is another view.
  given.view = view(new PendingText("x\n", never));
  await workspace.openFile("notes.md");
  expect(workspace.viewId).toBe(id + 1);
});

it("FM1b4k-W2 FD-4 the document shown with her file goes when her view leaves it, and the next one comes", async () => {
  await workspace.start();
  await workspace.refreshFiles();
  const handles = ["first", "second"].map((url) => ({
    url,
    isReady: () => true,
    doc: () => ({ text: "x\n" }),
    on() {},
    off() {},
    change() {},
  }));
  const made = (i: number) => async () => ({ handle: handles[i] as never, base: [] as never });
  const shown = new PendingText("x\n", made(0));
  given.view = view(shown);
  await workspace.openFile("notes.md");
  await shown.ready();
  expect(workspace.opened?.handle?.url).toBe("first");
  shown.takeBack(made(1));
  expect(workspace.opened?.handle, "the history and the presence leave it too").toBeUndefined();
  await shown.ready();
  expect(workspace.opened?.handle?.url).toBe("second");
});

it("FM1b4k-W3 FD-4 FileDocs knows whether her rights are known: no banner says that her text waits before", async () => {
  await workspace.start();
  expect((given.options as Options).rightsKnown()).toBe(workspace.rightsKnown);
});

/** Every answer Go owes has come. */
async function answered() {
  for (let i = 0; i < 20; i++) await new Promise((r) => setTimeout(r, 0));
}
const said = () => workspace.fileBanners.map((b) => b.kind);

/** A writer of the project, her rights known. */
async function writing() {
  rights.standing = "member";
  rights.role = { role: "writer", suspended: false };
  await workspace.start();
  await workspace.refreshFiles();
  rights.roles();
  await answered();
  expect([workspace.locked, said()]).toEqual([false, []]);
}

it("FM1b4k-W4 FD-4 removed from the project, the role goes first and the standing is answered after: she is told", async () => {
  await writing();
  rights.standing = "removed";
  rights.role = undefined;
  rights.roles();
  await answered();
  expect([workspace.locked, said()]).toEqual([true, ["waiting"]]);
});

it("FM1b4k-W5 FD-4 the member list is sealed: she is told", async () => {
  await writing();
  rights.seal();
  expect([workspace.locked, said()]).toEqual([true, ["waiting"]]);
  workspace.sealed = false; // the workspace is the page's one: the next test starts unsealed
});
