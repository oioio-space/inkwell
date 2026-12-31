import { next as A } from "@automerge/automerge";
import { blobContentString, blobNodeId, toHex } from "@inkwell/protocol";
import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { Author } from "../../history/people";
import type { HDoc } from "../../history/types";
import { actionMessage } from "../../history/types";
import { when } from "../../history/when";
import { loadLocale, t } from "../../i18n";
import { writeNodes } from "../../store/fileIndex";
import { type Device, PROJECT, project, shutdownLive, until } from "../../workspace/ed1kit";
import type { BlobActivity, BlobVersion } from "../../workspace/files.svelte";
import { workspace } from "../../workspace/workspace.svelte";
import { box, cleanup, click, press, render } from "../testkit.svelte";
import ActivityPanel from "./ActivityPanel.svelte";
import BlobVersions from "./BlobVersions.svelte";
import { history, ROW_HEIGHT } from "./history.svelte";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

// FM1b-5 (spec BN-12, BN-13, BN-14, ED-11; plan docs/plans/2026-12-15-fm1b5-blob-versions.md §4): « Historique » of a
// binary file lists its versions in the text history's listbox; a version not on this device has no action; a reader
// sees the list with the action disabled; « Activité » lists the files another person replaced.

beforeEach(() => loadLocale("fr"));

afterEach(async () => {
  vi.restoreAllMocks();
  workspace.blobActivity = [];
  history.doc = undefined;
  cleanup();
  await shutdownLive();
});

const PATH = "logo.png";
const hash = (n: number) => toHex(Uint8Array.from({ length: 32 }, (_, i) => (n * 13 + i) % 256));
const AT = Date.UTC(2026, 11, 14, 9, 42);

/** An author as FileDocs resolves it (history/people `authorBook`): named, claimed, mine or not. */
const author = (name: string, peer: string | undefined, mine = false): Author => ({
  actor: "ab".repeat(16),
  name,
  index: 1,
  color: "",
  peer,
  mine,
  known: peer !== undefined,
});

/** A version as FileDocs lists it: numbered `n`, `size` bytes. */
function version(n: number, size: number, more: Partial<BlobVersion> = {}): BlobVersion {
  const content = blobContentString({ hash: hash(n), size });
  return {
    id: `${10 - n}@${"ab".repeat(16)}`,
    content,
    hash: hash(n),
    size,
    time: AT,
    by: author("Bob", "b"),
    current: false,
    over: "",
    gone: false,
    ...more,
  };
}

/** The list « Historique » shows: Bob's current one, hers, and an old one not on this device. */
function versions(): BlobVersion[] {
  const list = [
    version(1, 6 * 1024, { current: true }),
    version(2, 300, { by: author("A", "a", true) }),
    version(3, 3 * 1024 * 1024, { by: author(t("history.someone"), undefined) }),
  ];
  for (const v of list) v.over = list[0]?.content ?? "";
  return list;
}

/** BlobVersions shown on `list`, Go's store holding the hashes `held`; the spies on the workspace. */
async function shown(list: BlobVersion[], held: Set<string>, locked = false) {
  await loadLocale("fr");
  vi.spyOn(workspace, "locked", "get").mockReturnValue(locked);
  vi.spyOn(workspace, "blobVersions").mockReturnValue(list);
  const asked = vi
    .spyOn(workspace, "blobsHeld")
    .mockImplementation(async (hashes) => hashes.map((h) => held.has(h)));
  const restore = vi.spyOn(workspace, "restoreVersion").mockResolvedValue(true);
  const el = render(BlobVersions, { path: PATH });
  await Promise.resolve();
  await Promise.resolve();
  flushSync();
  return { el, asked, restore };
}

const rows = (el: Element) => [...el.querySelectorAll('[role="option"]')] as HTMLElement[];
const revert = (el: Element) =>
  [...el.querySelectorAll("button")].find(
    (b) => b.textContent?.trim() === "Revenir à cette version",
  );

it("FM1b5-17 BN-12 the rows « Bob · <date> · 6 ko », the current one « Actuelle », hers « Vous »; one blobsHeld call for the list", async () => {
  const list = versions();
  const { el, asked } = await shown(list, new Set([hash(1), hash(2), hash(3)]));
  expect(asked).toHaveBeenCalledTimes(1);
  expect(asked.mock.calls[0]?.[0]).toEqual([hash(1), hash(2), hash(3)]);
  const r = rows(el);
  expect(r).toHaveLength(3);
  expect(r.every((x) => x.style.height === `${ROW_HEIGHT}px`)).toBe(true);
  const text = r.map((x) => x.textContent?.replace(/\s+/g, " ").trim());
  // The date as the text history writes a moment (history/when), the sizes as the locale writes them.
  expect(text[0]).toBe(`Bob · ${when(AT)} · 6 ko Actuelle`);
  expect(text[1]).toBe(`Vous · ${when(AT)} · 300 octets`);
  expect(text[2]).toBe(`Quelqu'un · ${when(AT)} · 3 Mo`);
  expect(el.querySelector('[role="listbox"]')?.getAttribute("aria-label")).toBe(
    "Versions de logo.png",
  );
  // The keyboard of the text history: arrows move the selection; the current version offers nothing to go back to.
  const box = el.querySelector('[role="listbox"]') as HTMLElement;
  press(box, "ArrowDown");
  flushSync();
  expect(r[0]?.getAttribute("aria-selected")).toBe("true");
  expect(revert(el)).toBeUndefined();
  press(box, "ArrowDown");
  flushSync();
  expect(r[1]?.getAttribute("aria-selected")).toBe("true");
  expect(revert(el)?.disabled).toBe(false);
});

it("FM1b5-17b BN-12 BN-13 a version not held here reads « Pas sur cet appareil » and has no action", async () => {
  const list = versions();
  const { el, restore } = await shown(list, new Set([hash(1), hash(2)]));
  const r = rows(el);
  expect(r[2]?.textContent).toContain("Pas sur cet appareil");
  expect(r[1]?.textContent).not.toContain("Pas sur cet appareil");
  click(r[2] as Element);
  flushSync();
  expect(revert(el)).toBeUndefined();
  click(r[1] as Element);
  flushSync();
  click(revert(el) as Element);
  expect(restore).toHaveBeenCalledWith(PATH, list[1]);
  // A version Go's store answered it lacks (`gone`) is not here either, whatever BlobsHeld said.
  cleanup();
  vi.restoreAllMocks();
  const gone = versions();
  gone[1] = { ...(gone[1] as BlobVersion), gone: true };
  const again = await shown(gone, new Set([hash(1), hash(2), hash(3)]));
  click(rows(again.el)[1] as Element);
  flushSync();
  expect(rows(again.el)[1]?.textContent).toContain("Pas sur cet appareil");
  expect(revert(again.el)).toBeUndefined();
});

it("FM1b5-8 BN-13 ED-11 a reader sees the list; « Revenir à cette version » is disabled with the reason history.readonly", async () => {
  const { el, restore } = await shown(versions(), new Set([hash(1), hash(2), hash(3)]), true);
  expect(rows(el)).toHaveLength(3);
  click(rows(el)[1] as Element);
  flushSync();
  const b = revert(el);
  expect(b?.disabled).toBe(true);
  expect(b?.title).toBe("Vous pouvez lire et comparer, pas modifier : votre rôle est lecteur.");
  click(b as Element);
  expect(restore).not.toHaveBeenCalled();
});

it("FM1b5-8b BN-13 ED-11 RestoreByReader: a reader's restoreVersion writes nothing and asks Go for no ReviveBlob", async () => {
  const { net, all } = await project(["a"], { isBlob: (p) => p.endsWith(".png") });
  const [a] = all as [Device];
  const one = blobContentString({ hash: hash(1), size: 8 });
  const nodeId = blobNodeId(PROJECT, hash(1), 8, PATH);
  writeNodes(a.index, PROJECT, [], [{ path: PATH, nodeId, content: one }], {
    name: "A",
    peer: "a",
  });
  await until(net, all, () => a.docs.isBlobPath(PATH), true);
  a.index.update((doc) =>
    A.merge(
      doc,
      A.change(
        A.clone(doc, { actor: "bb".repeat(16) }),
        { message: actionMessage("claim", JSON.stringify({ name: "Bob", peer: "b" })) },
        (d) => {
          (d.nodes[nodeId] as unknown as { content: A.ImmutableString }).content =
            new A.ImmutableString(blobContentString({ hash: hash(2), size: 8 }));
        },
      ),
    ),
  );
  await until(net, all, () => a.docs.blobVersions(PATH)?.length, 2);
  const old = a.docs.blobVersions(PATH)?.[1] as BlobVersion;
  a.locked = true;
  const heads = A.getHeads(a.index.doc());
  const at = a.disk.log.length;
  expect(await a.docs.restoreVersion(PATH, old)).toBe(false);
  expect(A.getHeads(a.index.doc())).toEqual(heads);
  expect(a.disk.log.slice(at).filter(([o]) => o === "reviveBlob")).toEqual([]);
  // The same, able to write: it goes back.
  a.locked = false;
  expect(await a.docs.restoreVersion(PATH, old)).toBe(true);
});

it("FM1b5-16 BN-14 « Activité » lists the files another person replaced with the other events, newest first", async () => {
  await loadLocale("fr");
  const doc: HDoc = {
    text: "",
    meta: { versions: [{ name: "Relue", heads: [], by: "cc".repeat(16), at: 2_000 }] },
  };
  history.doc = A.from(doc as unknown as Record<string, unknown>) as unknown as A.Doc<HDoc>;
  const lines: BlobActivity[] = [
    { key: "1@bb", name: "Bob", path: "logo.png", when: 3_000 },
    { key: "2@dd", name: t("history.someone"), path: "fond.png", when: 1_000 },
  ];
  workspace.blobActivity = lines;
  const el = render(ActivityPanel, {});
  const items = [...el.querySelectorAll("li > span")].map((s) => s.textContent?.trim());
  expect(items).toHaveLength(3);
  expect(items[0]).toBe("Bob a remplacé logo.png");
  expect(items[1]).toMatch(/a nommé la version « Relue »$/);
  expect(items[2]).toBe("Quelqu'un a remplacé fond.png");
});

it("FM1b6b-3a BN-12 a version Go does not hold yet reads « Pas sur cet appareil »; once Go holds it and blobsStored rises, the same row offers going back, with no remount", async () => {
  const held = new Set([hash(1), hash(2)]);
  const stored = box(0);
  vi.spyOn(workspace, "blobsStored", "get").mockImplementation(() => stored.value);
  const list = versions();
  const { el, asked, restore } = await shown(list, held);
  const row = rows(el)[2] as HTMLElement;
  expect(row.textContent).toContain("Pas sur cet appareil");
  click(row);
  flushSync();
  expect(revert(el)).toBeUndefined();
  expect(asked).toHaveBeenCalledTimes(1);
  // The bytes land in Go's store, and Go says so: the list asks again.
  held.add(hash(3));
  stored.value = 1;
  flushSync();
  await Promise.resolve();
  await Promise.resolve();
  flushSync();
  expect(asked).toHaveBeenCalledTimes(2);
  expect(rows(el)[2]).toBe(row);
  expect(row.textContent).not.toContain("Pas sur cet appareil");
  click(row);
  flushSync();
  click(revert(el) as Element);
  expect(restore).toHaveBeenCalledWith(PATH, list[2]);
});

it("FM1c1-AR7 the current version on its way reads « Réception… 42 % », then the waiting sentence, never « Pas sur cet appareil » (design spec §4.16.1)", async () => {
  const state = box<"receiving" | "waiting">("receiving");
  const list = versions();
  // The arrival the workspace holds (AR-1): the current version of logo.png, 42 % of it here.
  Object.defineProperty(workspace, "arrival", {
    configurable: true,
    get: () => ({
      awaited: [{ path: PATH, hash: hash(1), size: 100, held: 42, state: state.value }],
      files: 1,
      stored: 0,
      bytes: 100,
      receivedBytes: 42,
      refused: [],
      sizeFaults: [],
      limit: 1,
      needsConfirmation: false,
    }),
  });
  try {
    const { el } = await shown(list, new Set([hash(2), hash(3)]));
    const current = rows(el)[0] as HTMLElement;
    expect(current.textContent).not.toContain("Pas sur cet appareil");
    expect(current.textContent?.replace(/\s+/g, " ")).toContain("Réception… 42 %");
    state.value = "waiting";
    flushSync();
    expect(current.textContent).toContain("En attente d'une personne qui l'a");
    expect(current.textContent).not.toContain("Pas sur cet appareil");
  } finally {
    Reflect.deleteProperty(workspace, "arrival");
  }
});

/** The workspace's arrival (AR-1), `undefined` while Go has not answered the last tree (AR-6). */
function arrivalIs(read: () => object | undefined) {
  Object.defineProperty(workspace, "arrival", { configurable: true, get: read });
}
const arrived = (awaited: object[]) => ({
  awaited,
  files: 1,
  stored: 0,
  bytes: 100,
  receivedBytes: 0,
  refused: [],
  sizeFaults: [],
  limit: 1,
  needsConfirmation: false,
});
/** What the current version's row says once the pending answers are in. */
async function currentRow(el: Element) {
  await Promise.resolve();
  await Promise.resolve();
  flushSync();
  return rows(el)[0]?.textContent ?? "";
}

it("FM1c1-AR7b the current version says nothing of this device before Go answered the last tree (AR-7)", async () => {
  const answered = box(false);
  arrivalIs(() => (answered.value ? arrived([]) : undefined));
  try {
    const { el } = await shown(versions(), new Set([hash(2), hash(3)]));
    expect(await currentRow(el)).not.toContain("Pas sur cet appareil");
    answered.value = true;
    flushSync();
    // Answered, nothing awaited and the store says no: now it is true.
    expect(await currentRow(el)).toContain("Pas sur cet appareil");
  } finally {
    Reflect.deleteProperty(workspace, "arrival");
  }
});

it("FM1c1-AR7c an arrival just ended: the answer given while it was awaited does not count (AR-7)", async () => {
  const awaited = box(true);
  arrivalIs(() =>
    arrived(
      awaited.value ? [{ path: PATH, hash: hash(1), size: 100, held: 99, state: "receiving" }] : [],
    ),
  );
  try {
    const { el, asked } = await shown(versions(), new Set([hash(2), hash(3)]));
    asked.mockImplementation(() => new Promise<boolean[]>(() => {})); // the store has not answered again
    awaited.value = false;
    flushSync();
    expect(await currentRow(el)).not.toContain("Pas sur cet appareil");
  } finally {
    Reflect.deleteProperty(workspace, "arrival");
  }
});
