import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { workspace } from "./workspace.svelte";

// FM1b-4m1 (docs/protocol/spec.md §4.10.1, FD-4 « Attente »): a close or a project change takes no right from her. The
// project is opened on the stand-ins of workspace.fm1b4m1.test.ts; only what the workspace tells FileDocs matters.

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
/** What FileDocs was told: how the workspace answered each time it said her rights moved, and what it answers now. */
const told = vi.hoisted(() => ({
  judged: [] as boolean[],
  locked: () => false as boolean,
  rightsKnown: () => true as boolean,
}));
vi.mock("./files.svelte", async (original) => ({
  ...(await original<typeof import("./files.svelte")>()),
  FileDocs: class {
    banners = [];
    activity = [];
    paths = [];
    ready = Promise.resolve();
    constructor(options: { locked: () => boolean; rightsKnown: () => boolean }) {
      told.locked = options.locked;
      told.rightsKnown = options.rightsKnown;
    }
    rightsChanged() {
      told.judged.push(told.locked());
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
    async open() {}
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
  told.judged = [];
});
afterEach(async () => {
  await workspace.stop();
  vi.restoreAllMocks();
});

it("FM1b4m1-X2 a project change given up: her rights are judged again, unlocked", async () => {
  vi.spyOn(
    workspace as unknown as { flushBeforeRestart(): Promise<boolean> },
    "flushBeforeRestart",
  ).mockResolvedValue(false);
  expect(await workspace.leave("about:blank", "takeOver", () => {})).toBe(false);
  expect(told.judged).toEqual([false]);
});

it("FM1b4m1-X3 a close given up: her rights are judged again, unlocked", () => {
  workspace.closing = true;
  workspace.resumeAfterClose();
  expect(told.judged).toEqual([false]);
});

it("FM1b4m1-X4 while the window closes or the project changes she is not told that she may not write", () => {
  const during = (set: (on: boolean) => void) => {
    set(true);
    const said = [told.locked(), told.rightsKnown()];
    set(false);
    return said;
  };
  expect([told.locked(), told.rightsKnown()]).toEqual([false, true]);
  expect(during((on) => (workspace.closing = on))).toEqual([true, false]);
  expect(during((on) => (workspace.leaving = on))).toEqual([true, false]);
});
