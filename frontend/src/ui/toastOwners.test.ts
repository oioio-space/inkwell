import { next as A } from "@automerge/automerge";
import { blobContentString, blobNodeId, toHex } from "@inkwell/protocol";
import { flushSync } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CsvModel } from "../editor/csv/model";
import { type DocPort, SheetDoc } from "../editor/csv/sheetDoc";
import { actionMessage } from "../history/types";
import { writeNodes } from "../store/fileIndex";
import {
  clock,
  type Device,
  mineInG,
  PROJECT,
  project,
  shutdownLive,
  until,
} from "../workspace/ed1kit";
import { workspace } from "../workspace/workspace.svelte";
import { renderWithHost } from "./banners/withHost";
import ExternalChangeToast from "./ExternalChangeToast.svelte";
import NoticeToast from "./NoticeToast.svelte";
import { notice } from "./notice.svelte";
import { SheetController } from "./sheet/sheet.svelte";
import { cleanup, enter, leave } from "./testkit.svelte";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

// FM1b-6a (plan docs/plans/2026-12-16-fm1b6a-accent-text-and-toast-life.md §2, §3): each owner of a toast gives it the
// spec's life (5 s, 10 s with an action) and keeps it up while it is held.

const S5 = 5000;
const S10 = 10_000;

/** The page's timers under test control (the files store runs on its own clock, and its helpers wait on real ones). */
const fakeTimers = () => beforeEach(() => vi.useFakeTimers());
afterEach(async () => {
  vi.useRealTimers();
  while (notice.text) notice.hide();
  workspace.notice = null;
  workspace.blobToast = undefined;
  workspace.replaced = undefined;
  workspace.toastLife = undefined;
  workspace.undoLife = undefined;
  cleanup();
  await shutdownLive();
});

/** The toast of `host` (the pill). */
const pill = (host: HTMLElement) => host.querySelector(".toast") as HTMLElement;

describe("notice", () => {
  fakeTimers();
  it("FM1b6a-4 notice.show hides at 5 s, not before", () => {
    notice.show("Done");
    vi.advanceTimersByTime(S5 - 1);
    expect(notice.text).toBe("Done");
    vi.advanceTimersByTime(1);
    expect(notice.text).toBe("");
  });

  it("FM1b6a-4 notice held survives past 5 s, and lives its full 5 s once released", () => {
    notice.show("Done");
    notice.life?.hold();
    vi.advanceTimersByTime(3 * S5);
    expect(notice.text).toBe("Done");
    notice.life?.release();
    vi.advanceTimersByTime(S5 - 1);
    expect(notice.text).toBe("Done");
    vi.advanceTimersByTime(1);
    expect(notice.text).toBe("");
  });

  it("FM1b6a-4 a notice held and closed with a queued one behind: once released, the queued one lives its full 5 s", () => {
    const host = renderWithHost(NoticeToast, {});
    notice.show("First");
    notice.queue("Second");
    flushSync();
    enter(pill(host));
    notice.hide(); // the close button
    flushSync();
    expect(notice.text).toBe("Second");
    // The pointer still rests on the toast: the queued notice is held with it.
    vi.advanceTimersByTime(3 * S5);
    expect(notice.text).toBe("Second");
    leave(pill(host));
    vi.advanceTimersByTime(S5 - 1);
    expect(notice.text).toBe("Second");
    vi.advanceTimersByTime(1);
    expect(notice.text).toBe("");
  });

  it("FM1b6a-4 a stale life never hides the notice that replaced it", () => {
    notice.show("First");
    vi.advanceTimersByTime(S5 - 1000);
    notice.show("Second");
    vi.advanceTimersByTime(1000);
    expect(notice.text).toBe("Second");
  });
});

describe("ExternalChangeToast", () => {
  fakeTimers();
  const merged = (ranges: { from: number; to: number }[]): typeof workspace.notice => ({
    kind: "merged",
    id: 1,
    name: "main.typ",
    lines: 1,
    ranges,
    skipped: [],
  });
  const show = (n: typeof workspace.notice) => {
    workspace.notice = n;
    flushSync();
  };

  it("FM1b6a-4 ExternalChangeToast lives 10 s with ranges", () => {
    renderWithHost(ExternalChangeToast, {});
    show(merged([{ from: 0, to: 1 }]));
    vi.advanceTimersByTime(S10 - 1);
    expect(workspace.notice?.kind).toBe("merged");
    vi.advanceTimersByTime(1);
    expect(workspace.notice).toBeNull();
  });

  it("FM1b6a-4 ExternalChangeToast lives 5 s without ranges", () => {
    renderWithHost(ExternalChangeToast, {});
    show(merged([]));
    vi.advanceTimersByTime(S5 - 1);
    expect(workspace.notice?.kind).toBe("merged");
    vi.advanceTimersByTime(1);
    expect(workspace.notice).toBeNull();
  });

  it("FM1b6a-4 ExternalChangeToast held survives past its ms, and goes once released", () => {
    const host = renderWithHost(ExternalChangeToast, {});
    show(merged([]));
    enter(pill(host));
    vi.advanceTimersByTime(3 * S10);
    expect(workspace.notice?.kind).toBe("merged");
    leave(pill(host));
    vi.advanceTimersByTime(S5);
    expect(workspace.notice).toBeNull();
  });
});

describe("SheetController.notice", () => {
  fakeTimers();
  function sheet() {
    const text = "a;b\n1;2\n";
    const state = { doc: A.from({ text }) };
    const port: DocPort = {
      text: () => state.doc.text,
      change: () => {},
      cursor: (pos) => A.getCursor(state.doc, ["text"], pos),
      resolve: (c) => A.getCursorPosition(state.doc, ["text"], c),
    };
    return new SheetController(
      new SheetDoc(port, new CsvModel(text, { delimiter: ";", header: true, decimal: "," })),
      {},
    );
  }

  it("FM1b6a-4 a notice without an action goes at 5 s", () => {
    const c = sheet();
    c.notice = { text: "x" };
    vi.advanceTimersByTime(S5 - 1);
    expect(c.notice?.text).toBe("x");
    vi.advanceTimersByTime(1);
    expect(c.notice).toBeUndefined();
  });

  it("FM1b6a-4 a notice with an action goes at 10 s", () => {
    const c = sheet();
    c.notice = { text: "x", action: { label: "Annuler", run: () => {} } };
    vi.advanceTimersByTime(S10 - 1);
    expect(c.notice?.text).toBe("x");
    vi.advanceTimersByTime(1);
    expect(c.notice).toBeUndefined();
  });

  it("FM1b6a-4 a held notice survives past its ms; a replaced one is not hidden by the old life", () => {
    const c = sheet();
    c.notice = { text: "x" };
    c.noticeLife?.hold();
    vi.advanceTimersByTime(3 * S10);
    expect(c.notice?.text).toBe("x");
    c.notice = { text: "y" };
    vi.advanceTimersByTime(S5 - 1);
    expect(c.notice?.text).toBe("y");
    vi.advanceTimersByTime(1);
    expect(c.notice).toBeUndefined();
  });
});

// The files store, on a clock of its own (FileDocs' `later`).
const isBlob = (p: string) => /\.png$/.test(p);
const PATH = "img/a.png";
const BOB = "bb".repeat(16);
const bytes = (seed: number, n = 8) =>
  Uint8Array.from({ length: n }, (_, i) => (seed * 31 + i) % 251);
async function contentOf(b: Uint8Array) {
  const hash = toHex(new Uint8Array(await crypto.subtle.digest("SHA-256", new Uint8Array(b))));
  return { hash, content: blobContentString({ hash, size: b.length }) };
}
/** Device `a`, her blob file at PATH, and the clock of its timers. */
async function withFile() {
  const c = clock();
  const { net, all } = await project(["a"], { isBlob, later: c.later });
  const [a] = all as [Device];
  const base = await contentOf(bytes(1));
  const nodeId = blobNodeId(PROJECT, base.hash, 8, PATH);
  writeNodes(a.index, PROJECT, [], [{ path: PATH, nodeId, content: base.content }], {
    name: "A",
    peer: "a",
  });
  await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, base.hash);
  a.disk.bases.set(PATH, base.hash);
  return { c, net, all, a, nodeId, base };
}

/** The file replaced outside Inkwell and published: « Annuler » is offered. */
async function published() {
  const s = await withFile();
  s.a.disk.blobs.set(PATH, bytes(2));
  s.a.docs.notify(PATH);
  const hers = await contentOf(bytes(2));
  await until(s.net, s.all, () => s.a.disk.blobTree.get(PATH)?.hash, hers.hash);
  await until(s.net, s.all, () => s.a.docs.replaced, { path: PATH });
  return { ...s, hers };
}

describe("the files store", () => {
  it("FM1b6a-4 the replacedBy toast lives 10 s, and held it survives past 10 s", async () => {
    const { c, net, all, a, nodeId } = await withFile();
    mineInG(a);
    const theirs = await contentOf(bytes(9));
    a.index.update((doc) => {
      const fork = A.change(
        A.clone(doc, { actor: BOB }),
        { message: actionMessage("claim", JSON.stringify({ name: "Bob", peer: "b" })) },
        (d) => {
          (d.nodes[nodeId] as unknown as { content: A.ImmutableString }).content =
            new A.ImmutableString(theirs.content);
        },
      );
      return A.merge(doc, fork);
    });
    await until(net, all, () => a.disk.blobTree.get(PATH)?.hash, theirs.hash);
    await until(net, all, () => a.docs.toast?.kind, "replacedBy");
    a.docs.toastLife?.hold();
    c.tick(3 * S10);
    expect(a.docs.toast?.kind).toBe("replacedBy");
    a.docs.toastLife?.release();
    c.tick(S10 - 1);
    expect(a.docs.toast?.kind).toBe("replacedBy");
    c.tick(1);
    expect(a.docs.toast).toBeUndefined();
  });

  it("FM1b6a-4 the « Annuler » offer lives 10 s, and held it survives past 10 s; undoLife is its life", async () => {
    const { c, a } = await published();
    expect(a.docs.replaced).toEqual({ path: PATH });
    a.docs.undoLife?.hold();
    c.tick(3 * S10);
    expect(a.docs.replaced).toEqual({ path: PATH });
    a.docs.undoLife?.release();
    c.tick(S10 - 1);
    expect(a.docs.replaced).toEqual({ path: PATH });
    c.tick(1);
    expect(a.docs.replaced).toBeUndefined();
  });

  it("FM1b6a-4 the gone toast lives 5 s, and held it survives past 5 s; toastLife is the toast's own", async () => {
    const { c, net, all, a, hers, base } = await published();
    // G refers to her version only: the collector takes the base, and « Annuler » finds it gone.
    await until(net, all, () => a.disk.referenced, [hers.hash]);
    a.disk.collect();
    expect(await a.disk.blobsHeld([base.hash, hers.hash])).toEqual([false, true]);
    await a.docs.undoReplace();
    expect(a.docs.toast).toEqual({ kind: "gone", path: PATH });
    expect(a.docs.replaced).toBeUndefined();
    a.docs.toastLife?.hold();
    c.tick(3 * S5);
    expect(a.docs.toast?.kind).toBe("gone");
    a.docs.toastLife?.release();
    c.tick(S5 - 1);
    expect(a.docs.toast?.kind).toBe("gone");
    c.tick(1);
    expect(a.docs.toast).toBeUndefined();
  });
});
