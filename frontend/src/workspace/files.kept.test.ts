import { afterEach, expect, it } from "vitest";
import { type Device, project, shutdownLive, until } from "./ed1kit";
import type { FileBanner } from "./files.svelte";

// FM1b-2a (docs/protocol/spec.md §14 point 8): when Go's write moves a file of hers off a path to a kept name, it
// pushes a Displaced notice; the « moved » banner says where her file is now, for a text as for a blob, and stays
// while the kept file is listed. Once it is gone, the webview acknowledges, once, and Go stops sending it again.

afterEach(shutdownLive);

const moved = (d: Device) => d.docs.banners.filter((b: FileBanner) => b.kind === "moved");

it("FM1b2a-T1 §14.8 a Displaced notice for a text file raises the « moved » banner with the kept name", async () => {
  const { net, all } = await project(["a"]);
  const [a] = all as [Device];
  a.disk.files.set("notes (ma version).md", "hers\n");
  a.disk.emitDisplaced("notes.md", "notes (ma version).md");
  await until(net, all, () => moved(a), [
    { kind: "moved", path: "notes.md", aside: "notes (ma version).md" },
  ]);
  expect(a.disk.ackedDisplaced).toEqual([]);
});

it("FM1b2a-T1 §14.8 a Displaced notice for a blob raises the « moved » banner with the kept name", async () => {
  const { net, all } = await project(["a"]);
  const [a] = all as [Device];
  a.disk.blobs.set("img/a (ma version).png", Uint8Array.of(1, 2, 3));
  a.disk.emitDisplaced("img/a.png", "img/a (ma version).png");
  await until(net, all, () => moved(a), [
    { kind: "moved", path: "img/a.png", aside: "img/a (ma version).png" },
  ]);
  expect(a.disk.ackedDisplaced).toEqual([]);
});

it("FM1b2a-T1 §14.8 a notice sent again, on the same page and after a reload, raises the banner once", async () => {
  const { net, all } = await project(["a"]);
  const [a] = all as [Device];
  const want = [{ kind: "moved", path: "img/a.png", aside: "img/a (ma version).png" }];
  a.disk.blobs.set("img/a (ma version).png", Uint8Array.of(1));
  a.disk.emitDisplaced("img/a.png", "img/a (ma version).png");
  a.disk.emitDisplaced("img/a.png", "img/a (ma version).png");
  await until(net, all, () => moved(a), want);
  // A reload: Go sends the pending notice again to the new page.
  a.docs.stop();
  a.docs = a.remake();
  a.docs.start(a.index);
  a.disk.emitDisplaced("img/a.png", "img/a (ma version).png");
  await until(net, all, () => moved(a), want);
  a.disk.emitDisplaced("img/a.png", "img/a (ma version).png");
  await until(net, all, () => moved(a), want);
  expect(a.disk.ackedDisplaced).toEqual([]);
});

it("FM1b2a-T3 §14.8 the banner stays while the kept file is listed; once it is gone the webview sends AckDisplaced once", async () => {
  const { net, all } = await project(["a"]);
  const [a] = all as [Device];
  const want = [{ kind: "moved", path: "notes.md", aside: "notes (ma version).md" }];
  a.disk.files.set("notes (ma version).md", "hers\n");
  a.disk.emitDisplaced("notes.md", "notes (ma version).md");
  await until(net, all, () => moved(a), want);
  // Listings and reconciliations while her kept file is there: the banner stays, nothing is acknowledged.
  a.disk.emitListed();
  await a.docs.refresh();
  await until(net, all, () => moved(a), want);
  expect(a.disk.ackedDisplaced).toEqual([]);
  // She deletes it: the next listing ends the banner and acknowledges the notice, once.
  a.disk.files.delete("notes (ma version).md");
  a.disk.emitListed();
  await until(net, all, () => a.disk.ackedDisplaced, ["notes.md"]);
  expect(moved(a)).toEqual([]);
  a.disk.emitListed();
  await a.docs.refresh();
  await until(net, all, () => a.disk.ackedDisplaced, ["notes.md"]);
  // A notice sent again for a kept file already gone (the ack lost in a reconnection) is acknowledged again,
  // without a banner left.
  a.disk.emitDisplaced("notes.md", "notes (ma version).md");
  await until(net, all, () => a.disk.ackedDisplaced, ["notes.md", "notes.md"]);
  expect(moved(a)).toEqual([]);
});
