import { afterEach, expect, it, vi } from "vitest";
import { SyncedHoldMs } from "../net/syncIndicator";
import { notice } from "../ui/notice.svelte";
import { workspace } from "./workspace.svelte";

// FM1c-1 (design spec §4.16.1): the witness's own tests of rules the frozen workspace test leaves free. The stand-ins
// are those of workspace.fm1c1.test.ts.

const ROOT = vi.hoisted(() => "automerge:2GhQLH2FZjA34fYBByxLAhnyw4s4");
const PEER = vi.hoisted(() => "b".repeat(32));
/** What the stand-ins hand to the test. */
const rig = vi.hoisted(() => ({
  /** BlobProgress calls still unanswered, in order. */
  asked: [] as ((status: object) => void)[],
  calls: 0,
  push: () => {},
  peerArrives: () => {},
  sendTree: undefined as undefined | ((entries: unknown[]) => Promise<unknown>),
  /** Go's answer to a tree; a test replaces it to leave the answer pending. */
  taken: (): Promise<unknown[]> => Promise.resolve([]),
  /** FileDocs tells the workspace a change of G has not given its tree to Go yet. */
  treeDue: undefined as undefined | ((due: boolean) => void),
}));
vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Session: {
    LocalPeer: async () => "me",
    ProjectID: async () => "ab".repeat(32),
    PendingJoin: async () => ({ waiting: false, root: "", inviter: "", name: "" }),
  },
  Projects: {
    Current: async () => ({ RootURL: ROOT }),
    SetRootURL: async () => {},
    ConfirmBlobs: () => Promise.reject(new Error("not now")),
    BlobProgress: () => {
      rig.calls++;
      return new Promise((resolve) => rig.asked.push(resolve));
    },
  },
}));
// The one shared document, the root, held by both ends with the same (empty) heads.
vi.mock("@automerge/automerge-repo", async (original) => {
  const A = await import("@automerge/automerge");
  const doc = A.init();
  return {
    ...(await original<typeof import("@automerge/automerge-repo")>()),
    Repo: class {
      handles = {
        [ROOT.slice("automerge:".length)]: {
          isReady: () => true,
          inState: () => true,
          doc: () => doc,
          on() {},
          off() {},
          async whenReady() {},
        },
      };
      on() {}
      off() {}
      async find() {}
      async shutdown() {}
    },
  };
});
vi.mock("../net/WailsNetworkAdapter", () => ({
  WailsNetworkAdapter: class {
    #peers: string[] = [];
    on(event: string, cb: (e: { peerId: string }) => void) {
      if (event !== "peer-candidate") return;
      rig.peerArrives = () => {
        this.#peers = [PEER];
        cb({ peerId: PEER });
      };
    }
    onRoles() {}
    onLinks() {}
    onSync() {}
    onSealed() {}
    onProject() {
      return () => {};
    }
    setProject() {}
    announcedPeers() {
      return this.#peers;
    }
    heardHeads() {
      return new Map([[ROOT.slice("automerge:".length), []]]);
    }
    disconnect() {}
    projectOf() {}
    roleOf() {}
  },
}));
vi.mock("../net/scope", async (original) => {
  const real = await original<typeof import("../net/scope")>();
  return {
    ...real,
    AdmittedSet: class extends real.AdmittedSet {
      override has = () => true; // the stand-in peer's document is shared
    },
    openScope: async () => ({ url: ROOT, doc: () => ({ text: "" }), on() {}, off() {} }),
    bindScope: () => () => {},
  };
});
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
    onProgress(cb: () => void) {
      rig.push = cb;
      return () => {};
    }
    sendTree() {
      return rig.taken();
    }
    close() {}
    async readProjection() {}
    async listFiles() {
      return [];
    }
  },
}));
vi.mock("./files.svelte", async (original) => ({
  ...(await original<typeof import("./files.svelte")>()),
  FileDocs: class {
    banners = [];
    constructor(options: {
      disk: { sendTree(entries: unknown[]): Promise<unknown> };
      onTreeDue(due: boolean): void;
    }) {
      rig.sendTree = (entries) => options.disk.sendTree(entries);
      rig.treeDue = (due) => options.onTreeDue(due);
    }
    start() {}
    stop() {}
    async written() {}
  },
}));

afterEach(async () => {
  vi.useRealTimers();
  rig.taken = () => Promise.resolve([]);
  notice.hide();
  await workspace.stop();
});

/** A status as the binding gives it, with `awaited` files. */
const status = (awaited: object[] = []) => ({
  Refused: null,
  SizeFaults: null,
  Awaited: awaited,
  Files: awaited.length,
  Stored: 0,
  Bytes: 0,
  StoredBytes: 0,
  ReceivedBytes: 0,
  Limit: 1,
  NeedsConfirmation: false,
});
/** Answers every unanswered BlobProgress and lets the page take it. */
async function answer(awaited: object[] = []) {
  for (const resolve of rig.asked.splice(0)) resolve(status(awaited));
  await vi.advanceTimersByTimeAsync(0);
}
/** Past the hold of « Synchronisé » (DS-1). */
const hold = () => vi.advanceTimersByTimeAsync(SyncedHoldMs);

it("FM1c1-W2 AR-7 AR-6 while a change of G has not given its tree to Go, the answer is stale", async () => {
  vi.useFakeTimers();
  await workspace.start();
  await rig.sendTree?.([]);
  await answer();
  expect(workspace.arrival?.stale).toBe(false);
  rig.treeDue?.(true);
  expect(workspace.arrival?.stale, "the history list must not say « not on this device » yet").toBe(
    true,
  );
  rig.treeDue?.(false);
  expect(workspace.arrival?.stale).toBe(false);
});

it("FM1c1-W3 AR-6 a tree sent by a project since stopped does not hold the next one's header", async () => {
  vi.useFakeTimers();
  await workspace.start();
  const old = rig.sendTree;
  await workspace.stop();
  await workspace.start();
  rig.peerArrives();
  await answer();
  await hold();
  await hold();
  expect(workspace.status).toBe("synced");
  const calls = rig.calls;
  await old?.([]);
  expect(workspace.status).toBe("synced");
  expect(rig.calls, "nothing asked for a stopped project").toBe(calls);
});

it("FM1c1-W6 AR-6 the answer to a tree sent before a stop leaves the next project's arrival alone", async () => {
  vi.useFakeTimers();
  const pending: ((rejected: unknown[]) => void)[] = [];
  rig.taken = () => new Promise((resolve) => pending.push(resolve));
  await workspace.start();
  const sentBefore = rig.sendTree?.([]);
  await workspace.stop();
  await workspace.start();
  await answer();
  void rig.sendTree?.([]); // the new project's own tree, still unanswered
  await answer();
  expect(workspace.arrival?.stale).toBe(true);
  const calls = rig.calls;
  pending[0]?.([]);
  await sentBefore;
  await answer();
  expect(rig.calls, "nothing asked for a stopped project").toBe(calls);
  expect(workspace.arrival?.stale, "the new tree is still not taken").toBe(true);
});

it("FM1c1-W4 AR-8 « Plus tard » lasts until the project is opened again", async () => {
  await workspace.start();
  workspace.quotaLater = true;
  await workspace.stop();
  expect(workspace.quotaLater).toBe(false);
});

it("FM1c1-W5 AR-8 « Recevoir le reste » refused by Go is logged, never an unhandled rejection", async () => {
  const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
  await expect(workspace.receiveRest()).resolves.toBeUndefined();
  expect(warn).toHaveBeenCalledWith("arrival:", "not now");
  expect(notice.text, "the person is told").toContain("Recevoir le reste");
  expect(notice.role).toBe("alert");
});
