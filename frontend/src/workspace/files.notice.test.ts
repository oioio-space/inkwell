import { next as A } from "@automerge/automerge";
import { blobContentString, blobNodeId, toHex } from "@inkwell/protocol";
import { afterEach, expect, it, vi } from "vitest";
import { actionMessage } from "../history/types";
import { loadLocale, t } from "../i18n";
import { writeContent, writeNodes } from "../store/fileIndex";
import ReplacedToast from "../ui/ReplacedToast.svelte";
import { cleanup, render } from "../ui/testkit.svelte";
import { type Device, mineInG, PROJECT, project, shutdownLive, until } from "./ed1kit";
import type { FileBanner } from "./files.svelte";
import { workspace } from "./workspace.svelte";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

// FM1b-5 (spec BN-14; plan docs/plans/2026-12-15-fm1b5-blob-versions.md §2, §4): on each update of G after its first
// read, a blob node whose winner moved to a version another device wrote gets a line in « Activité »; when the replaced
// winner was this device's and the path is not held, a toast says so, one per update at most.

afterEach(async () => {
  vi.restoreAllMocks();
  workspace.blobToast = undefined;
  cleanup();
  await shutdownLive();
});

const isBlob = (p: string) => /\.png$/.test(p);
const BOB = { actor: "bb".repeat(16), name: "Bob", peer: "b" };
const CAROL = { actor: "dd".repeat(16), name: "Carol", peer: "c" };

/** The `content` value numbered `n`: its hash from n, 8 bytes. */
const value = (n: number) =>
  blobContentString({
    hash: toHex(Uint8Array.from({ length: 32 }, (_, i) => (n * 13 + i) % 256)),
    size: 8,
  });
const hashOf = (content: string) => content.split(":")[1] as string;

/** Another device writes the `content` of each node of `writes` in one change, under its claim; `a` merges it. */
function othersWrite(
  a: Device,
  who: { actor: string; name: string; peer: string },
  writes: [string, string][],
) {
  a.index.update((doc) => {
    const fork = A.change(
      A.clone(doc, { actor: who.actor }),
      { message: actionMessage("claim", JSON.stringify({ name: who.name, peer: who.peer })) },
      (d) => {
        for (const [nodeId, content] of writes)
          (d.nodes[nodeId] as unknown as { content: A.ImmutableString }).content =
            new A.ImmutableString(content);
      },
    );
    return A.merge(doc, fork);
  });
}

/** Device `a` with her blob files at `paths`, each made by her with value(i + 1), placed. */
async function withFiles(paths = ["img/logo.png"]) {
  const { net, all } = await project(["a"], { isBlob });
  const [a] = all as [Device];
  const nodes = paths.map((path, i) => ({
    path,
    nodeId: blobNodeId(PROJECT, hashOf(value(i + 1)), 8, path),
    content: value(i + 1),
  }));
  writeNodes(a.index, PROJECT, [], nodes, { name: "A", peer: "a" });
  mineInG(a);
  for (const n of nodes)
    await until(net, all, () => a.disk.blobTree.get(n.path)?.hash, hashOf(n.content));
  return { net, all, a, nodes };
}

const placed = (
  net: Parameters<typeof until>[0],
  all: Device[],
  a: Device,
  path: string,
  v: string,
) => until(net, all, () => a.disk.blobTree.get(path)?.hash, hashOf(v));

it("FM1b5-12 BN-14 no toast at the first read of G: the stored G at start-up, with her version replaced, tells nothing", async () => {
  const { net, all, a, nodes } = await withFiles();
  const [n] = nodes as [(typeof nodes)[0]];
  othersWrite(a, BOB, [[n.nodeId, value(9)]]);
  await placed(net, all, a, n.path, value(9));
  // A page that starts on that G: its first read is the stored G.
  a.docs.stop();
  const docs = a.remake();
  docs.start(a.index);
  await until(net, all, () => docs.isBlobPath(n.path), true);
  await docs.settled();
  expect(docs.blobVersions(n.path)).toHaveLength(2);
  expect(docs.toast).toBeUndefined();
  expect(docs.activity).toEqual([]);
  docs.stop();
});

it("FM1b5-12b BN-14 on a live update, a toast for her replaced version: « Bob a remplacé votre version de logo.png » with « Versions précédentes »", async () => {
  await loadLocale("fr");
  const { net, all, a, nodes } = await withFiles();
  const [n] = nodes as [(typeof nodes)[0]];
  othersWrite(a, BOB, [[n.nodeId, value(9)]]);
  await placed(net, all, a, n.path, value(9));
  expect(a.docs.toast).toEqual({ kind: "replacedBy", name: "Bob", path: n.path });
  workspace.blobToast = a.docs.toast;
  const toast = render(ReplacedToast, {});
  expect(toast.textContent).toContain("Bob a remplacé votre version de img/logo.png");
  const actions = [...toast.querySelectorAll("button")].map((b) => b.textContent?.trim());
  expect(actions).toContain("Versions précédentes");
});

it("FM1b5-12c BN-14 no toast for a replaced version another device wrote", async () => {
  const { net, all, a, nodes } = await withFiles();
  const [n] = nodes as [(typeof nodes)[0]];
  othersWrite(a, BOB, [[n.nodeId, value(9)]]);
  await placed(net, all, a, n.path, value(9));
  a.docs.closeToast();
  expect(a.docs.toast).toBeUndefined();
  // Carol replaces Bob's version: not hers, no toast.
  othersWrite(a, CAROL, [[n.nodeId, value(10)]]);
  await placed(net, all, a, n.path, value(10));
  await a.docs.settled();
  expect(a.docs.toast).toBeUndefined();
  expect(a.docs.activity.map((l) => l.name)).toEqual(["Carol", "Bob"]);
});

it("FM1b5-12d BN-14 no toast for a held path: its ED-14 banner tells her already", async () => {
  const { net, all, a, nodes } = await withFiles();
  const [n] = nodes as [(typeof nodes)[0]];
  // Her own file at the path, which is no version of the node: held under the question.
  a.disk.bases.set(n.path, hashOf(value(7)));
  a.disk.blobs.set(n.path, Uint8Array.of(1, 2, 3));
  a.docs.notify(n.path);
  const held = () => a.docs.banners.filter((b: FileBanner) => b.kind === "held");
  await until(net, all, held, [{ kind: "held", path: n.path }]);
  othersWrite(a, BOB, [[n.nodeId, value(9)]]);
  await placed(net, all, a, n.path, value(9));
  await a.docs.settled();
  expect(held()).toEqual([{ kind: "held", path: n.path }]);
  expect(a.docs.toast).toBeUndefined();
  expect(a.docs.activity.map((l) => [l.name, l.path])).toEqual([["Bob", n.path]]);
});

it("FM1b5-13 BN-14 one toast per update: two of her files replaced in one update give « 2 de vos fichiers ont été remplacés » with « Voir l'activité », no per-file toast", async () => {
  await loadLocale("fr");
  const { net, all, a, nodes } = await withFiles(["img/logo.png", "img/fond.png"]);
  const [x, y] = nodes as [(typeof nodes)[0], (typeof nodes)[0]];
  othersWrite(a, BOB, [
    [x.nodeId, value(8)],
    [y.nodeId, value(9)],
  ]);
  await placed(net, all, a, x.path, value(8));
  await placed(net, all, a, y.path, value(9));
  await a.docs.settled();
  expect(a.docs.toast).toEqual({ kind: "replacedMany", count: 2 });
  workspace.blobToast = a.docs.toast;
  const toast = render(ReplacedToast, {});
  expect(toast.textContent).toContain("2 de vos fichiers ont été remplacés");
  const actions = [...toast.querySelectorAll("button")].map((b) => b.textContent?.trim());
  expect(actions).toContain("Voir l'activité");
  expect(actions).not.toContain("Versions précédentes");
});

it("FM1b5-14 BN-14 the activity line « Bob a remplacé logo.png » for every replacement by another device, hers or not; none for this device's own write", async () => {
  await loadLocale("fr");
  const { net, all, a, nodes } = await withFiles();
  const [n] = nodes as [(typeof nodes)[0]];
  othersWrite(a, BOB, [[n.nodeId, value(9)]]);
  await placed(net, all, a, n.path, value(9));
  othersWrite(a, CAROL, [[n.nodeId, value(10)]]);
  await placed(net, all, a, n.path, value(10));
  // Her own write: no line.
  writeContent(a.index, n.nodeId, value(11), { name: "A", peer: "a" });
  await placed(net, all, a, n.path, value(11));
  await a.docs.settled();
  const lines = a.docs.activity.map((l) =>
    t("files.act.replaced", { name: l.name ?? t("history.someone"), file: l.path }),
  );
  expect(lines).toEqual(["Carol a remplacé img/logo.png", "Bob a remplacé img/logo.png"]);
});

it("FM1b5-12e BN-14 a writer whose claim names this device is not this device: her version replaced under it still gets the toast, and no « Vous »", async () => {
  const { net, all, a, nodes } = await withFiles();
  const [n] = nodes as [(typeof nodes)[0]];
  // Mallory's device claims a's peer id: a claim is the word of its device, never what makes a write hers.
  const MALLORY = { actor: "ee".repeat(16), name: "Mallory", peer: "a" };
  othersWrite(a, MALLORY, [[n.nodeId, value(9)]]);
  await placed(net, all, a, n.path, value(9));
  await a.docs.settled();
  expect(a.docs.toast).toEqual({ kind: "replacedBy", name: "Mallory", path: n.path });
  expect(a.docs.activity.map((l) => l.name)).toEqual(["Mallory"]);
  const [theirs, hers] = a.docs.blobVersions(n.path) ?? [];
  expect([theirs?.by.peer, theirs?.by.mine, theirs?.by.name]).toEqual(["a", false, "Mallory"]);
  expect(hers?.by.mine).toBe(true);
});
