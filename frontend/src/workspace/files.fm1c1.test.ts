import { blobNodeId } from "@inkwell/protocol";
import { afterEach, expect, it, vi } from "vitest";
import { writeNodes } from "../store/fileIndex";
import {
  blobBytes,
  blobContentOf,
  type Device,
  PROJECT,
  project,
  quiet,
  shutdownLive,
} from "./ed1kit";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

// FM1c-1 (design spec §4.16.1, AR-6), the real FileDocs: the tree of a change of G is due until it was sent to Go,
// and a reconciliation that fails does not leave the header held for good.

afterEach(async () => {
  vi.restoreAllMocks();
  await shutdownLive();
});

/** A device whose events hold each « due », each tree sent and each « done », in order. */
async function watched() {
  const events: string[] = [];
  const { net, all } = await project(["a"], {
    isBlob: (p) => p.endsWith(".png"),
    onTreeDue: (due) => events.push(due ? "due" : "done"),
  });
  const [a] = all as [Device];
  await quiet(net, all);
  const send = a.disk.sendTree.bind(a.disk);
  a.disk.sendTree = (entries) => {
    events.push("tree");
    return send(entries);
  };
  events.length = 0;
  return { net, all, a, events };
}

async function addBlobNode(a: Device, path: string) {
  const { hash, content } = await blobContentOf(blobBytes(1));
  writeNodes(
    a.index,
    PROJECT,
    [],
    [{ path, nodeId: blobNodeId(PROJECT, hash, 8, path), content }],
    {
      name: "A",
      peer: "a",
    },
  );
}

it("FM1c1-F1 AR-6 the tree of a change of G is due from the change until it was sent", async () => {
  const { net, all, a, events } = await watched();
  await addBlobNode(a, "a.png");
  expect(events, "said at once, before any reconciliation").toEqual(["due"]);
  await quiet(net, all);
  expect(events[0]).toBe("due");
  expect(events.indexOf("tree")).toBeGreaterThan(0);
  expect(events.at(-1)).toBe("done");
  expect(events.lastIndexOf("done")).toBeGreaterThan(events.indexOf("tree"));
});

it("FM1c1-F2 AR-6 a reconciliation that fails ends the wait all the same", async () => {
  const { net, all, a, events } = await watched();
  vi.spyOn(console, "warn").mockImplementation(() => {});
  a.disk.sendTree = () => Promise.reject(new Error("refused"));
  await addBlobNode(a, "a.png");
  await quiet(net, all);
  expect(events[0]).toBe("due");
  expect(events.at(-1)).toBe("done");
});

it("FM1c1-F3 AR-6 a stopped project's reconciliation does not end the wait of the next one", async () => {
  const { net, all, a, events } = await watched();
  await addBlobNode(a, "a.png");
  expect(events).toEqual(["due"]);
  a.docs.stop();
  await quiet(net, all);
  expect(events).not.toContain("done");
});
