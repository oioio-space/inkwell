import { afterEach, expect, it, vi } from "vitest";
import { workspace } from "./workspace.svelte";

// FM1a5 (docs/plans/2026-12-30-fm1a5-folder-rule-resync.md, « The seam and the wire »): what the workspace owns
// of « Resynchroniser ». The project is opened on stand-ins: only the file list and FileDocs' `resync` matter.

/** A real document URL (DU-1): the workspace parses every root. */
const ROOT = vi.hoisted(() => "automerge:2GhQLH2FZjA34fYBByxLAhnyw4s4");
const disk = vi.hoisted(() => ({
  files: [] as { path: string; size: number; main: boolean }[],
}));
vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Session: {
    LocalPeer: async () => "me",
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
    roleOf() {}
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
      return disk.files;
    }
  },
}));
/** A lift that fails after it removed a rule. */
vi.mock("./files.svelte", async (original) => ({
  ...(await original<typeof import("./files.svelte")>()),
  FileDocs: class {
    banners = [];
    start() {}
    stop() {}
    async written() {}
    async resync() {
      disk.files = [{ path: "main.typ", size: 2, main: true }];
      throw new Error("store failed");
    }
  },
}));

afterEach(async () => {
  await workspace.stop();
});

it("FM1A5-C9 FM1A5-6 a lift that fails still refreshes the listing: a rule it removed leaves no mark on the rows", async () => {
  disk.files = [{ path: "main.typ", size: 1, main: true }];
  await workspace.start();
  await workspace.refreshFiles();
  expect(workspace.files.map((f) => f.size)).toEqual([1]);
  await expect(workspace.resync("priv/secret.md")).rejects.toThrow("store failed");
  expect(workspace.files.map((f) => f.size)).toEqual([2]);
});
