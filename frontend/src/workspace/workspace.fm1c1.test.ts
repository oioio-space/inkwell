import { afterEach, expect, it, vi } from "vitest";
import { SyncedHoldMs } from "../net/syncIndicator";
import { workspace } from "./workspace.svelte";

// FM1c-1 (design spec §4.16.1, AR-1 and AR-6): the workspace owns « has Go answered the last tree ». The header never
// says « Synchronisé » before that answer; the condition is part of the true state DS-1 holds for a second, so the
// header does not blink. Go is asked at open, after a tree and after a push, never on a timer.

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
    async sendTree() {
      return [];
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

it("FM1c1-W1 AR-6 AR-1 « Synchronisé » waits for Go's answer to the last tree; Go is asked on events only", async () => {
  vi.useFakeTimers();
  await workspace.start();
  rig.peerArrives();
  await hold();
  await hold();
  expect(workspace.status, "asked at open, not answered").toBe("behind");

  // A tree sent while that request is still unanswered: its answer is about the former tree.
  await rig.sendTree?.([]);
  rig.asked.shift()?.(status());
  await vi.advanceTimersByTimeAsync(0);
  await hold();
  expect(workspace.status, "answered, but before the last tree").toBe("behind");
  await answer();
  expect(workspace.status, "no « Synchronisé » before the hold").not.toBe("synced");
  await hold();
  expect(workspace.status).toBe("synced");

  rig.treeDue?.(true);
  expect(workspace.status, "G changed, its tree not sent yet").toBe("behind");
  rig.treeDue?.(false);
  expect(workspace.status, "the header does not blink back").toBe("behind");
  await hold();
  expect(workspace.status).toBe("synced");

  await rig.sendTree?.([]);
  expect(workspace.status, "a tree sent, no answer yet").toBe("behind");
  await answer([{ Path: "a.png", Hash: "aa", Size: 10, Held: 1, State: "receiving" }]);
  await hold();
  expect(workspace.status, "a file awaited").toBe("behind");
  rig.push();
  await answer();
  await hold();
  expect(workspace.status).toBe("synced");

  const calls = rig.calls;
  expect(calls, "one at open, one per tree, one for the push").toBe(4);
  await vi.advanceTimersByTimeAsync(60_000);
  expect(rig.calls, "nothing asks on a timer").toBe(calls);
});
