import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { notice } from "../ui/notice.svelte";
import type { Arrival } from "./arrival";
import { workspace } from "./workspace.svelte";

// FM1c-1 (design spec §4.16.1, AR-7): « n'est plus dans le projet » is said of a file that is gone, never of one whose
// copy was written while the open view asked about it.

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: { Files: async () => [{ path: "a.png", size: 100 }] },
  Session: {},
}));

const arrival = (path?: string): Arrival => ({
  awaited: path ? [{ path, hash: "aa", size: 100, held: 42, state: "receiving" }] : [],
  files: 1,
  stored: 0,
  bytes: 100,
  receivedBytes: 42,
  refused: [],
  sizeFaults: [],
  limit: 1,
  needsConfirmation: false,
});

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  workspace.arrival = undefined;
});

/** Opens a.png, then has its next check find no file; `written` is what happens while Go is asked. */
async function checked(written: () => void) {
  let gone = false;
  vi.stubGlobal("fetch", async () => {
    if (!gone) return new Response("", { status: 200, headers: { ETag: "1" } });
    written();
    return new Response("", { status: 404 });
  });
  const said = vi.spyOn(notice, "showLive");
  workspace.files = [{ path: "a.png", size: 100, main: false }];
  await workspace.openFile("a.png");
  gone = true;
  await vi.advanceTimersByTimeAsync(2000);
  return said;
}

it("FM1c1-N4 a copy written between the read and the check is not said gone", async () => {
  workspace.arrival = arrival("a.png");
  const said = await checked(() => {
    workspace.arrival = arrival();
  });
  expect(said).not.toHaveBeenCalled();
});

it("FM1c1-N4 a file removed outside Inkwell is said gone", async () => {
  const said = await checked(() => {});
  expect(said).toHaveBeenCalledTimes(1);
});
