// Plan §9 « Map conformance »: the K items the workspace owns (K1, K2, K3a, K3b, K8).
import { next as A } from "@automerge/automerge";
import { type DocHandle, Repo } from "@automerge/automerge-repo";
import { afterEach, expect, it, vi } from "vitest";
import { PreviewService } from "../../bindings/github.com/oioio-space/inkwell/internal/app/index";
import { loadLocale, t } from "../i18n";
import en from "../i18n/en.json";
import fr from "../i18n/fr.json";
import { exportPdf } from "../preview/actions";
import type { Notice } from "../store/externalSync";
import { SLOW_CHARS } from "../store/limits";
import { settings } from "../store/settings.svelte";
import { currentFile } from "./current";
import { type Device, project, publish, shutdownLive, type } from "./ed1kit";
import { locks, READ_ONLY_TEXT, REASONS, readOnlyReason, readOnlyText } from "./readOnly";
import { SizeWatch } from "./size.svelte";
import { workspace } from "./workspace.svelte";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
  PreviewService: { ExportPDF: vi.fn(async () => ({ Cancelled: true })) },
}));

afterEach(async () => {
  vi.restoreAllMocks();
  await shutdownLive();
});

type Doc = { text: string };
const repo = new Repo({ isEphemeral: true });
const doc = (text: string) => repo.create<Doc>({ text });

it("ED1-K1a the current file gives each path its own handle: the entry's root, a file's document, the variant of the file shown, never another file's", () => {
  const root = doc("= Root\n");
  const chapter = doc("= Chapter\n");
  const notesVariant = doc("a variant of notes\n");
  const rootVariant = doc("a variant of the root\n");
  const opening = { viewer: {} } as never;
  const variants = new Map<string, DocHandle<Doc>>([["notes.md", notesVariant]]);
  const of = (path: string, shown?: DocHandle<Doc>) =>
    currentFile<Doc>({
      path,
      entry: "main.typ",
      root,
      shown: shown ? { opening, handle: shown } : undefined,
      variants,
    });
  // The entry: its root, never the document a stale opened file left behind.
  expect(of("main.typ", chapter).handle).toBe(root);
  expect(of("main.typ", chapter).isEntry).toBe(true);
  expect(of("main.typ", chapter).opening).toBeUndefined();
  // A file: its own document; the variant of notes.md is notes.md's only.
  expect(of("chapter.typ", chapter).handle).toBe(chapter);
  expect(of("chapter.typ", chapter).own).toBe(chapter);
  expect(of("chapter.typ", chapter).isEntry).toBe(false);
  expect(of("notes.md", chapter).handle).toBe(notesVariant);
  expect(of("notes.md", chapter).own).toBe(chapter);
  // The root's variant is the entry's, and the entry's own stays the root.
  variants.set("main.typ", rootVariant);
  expect(of("main.typ").handle).toBe(rootVariant);
  expect(of("main.typ").own).toBe(root);
  expect(of("chapter.typ", chapter).handle).toBe(chapter);
  // A file shown without a document has none: never the root's.
  expect(of("image.png").handle).toBeUndefined();
});

it("ED1-K2a export, Ctrl+S and an automatic close write every changed file through writeAll, a chapter typed just before the export among them", async () => {
  // The one « write all »: every followed file, a chapter typed a moment ago among them.
  const { net, all } = await project(["a"]);
  const [a] = all as [Device];
  await publish(net, all, a, "chapter.typ", "= C\n");
  await publish(net, all, a, "notes.md", "n\n");
  a.manual = true;
  a.docs.reschedule();
  type(a, "notes.md", "1");
  type(a, "chapter.typ", "2");
  expect([a.followers.dirty("chapter.typ"), a.followers.dirty("notes.md")]).toEqual([true, true]);
  await a.followers.writeAll();
  expect([a.disk.files.get("chapter.typ"), a.disk.files.get("notes.md")]).toEqual([
    "2!= C\n",
    "1!n\n",
  ]);
  expect([a.followers.dirty("chapter.typ"), a.followers.dirty("notes.md")]).toEqual([false, false]);
  // Export, Ctrl+S and an automatic close (a project change in automatic saving) go through it.
  const writeAll = vi.spyOn(workspace, "writeAll").mockResolvedValue();
  await exportPdf();
  expect(PreviewService.ExportPDF).toHaveBeenCalled();
  expect(writeAll).toHaveBeenCalledTimes(1);
  await workspace.save();
  expect(writeAll).toHaveBeenCalledTimes(2);
  const mode = settings.saveMode;
  settings.saveMode = "auto" as never;
  try {
    await workspace.leave("about:blank", "takeOver", () => {});
  } finally {
    settings.saveMode = mode;
    workspace.leaving = false;
  }
  expect(writeAll).toHaveBeenCalledTimes(3);
});

const ask = (name: string): Notice => ({ kind: "ask", name }) as Notice;
const deleted = (name: string): Notice => ({ kind: "deleted", name }) as Notice;

it("ED1-K3a an outside-edit question for a closed file is listed and shown when the file opens; main.typ's notice leaves with main.typ and comes back with it", () => {
  workspace.current = "main.typ";
  workspace.notice = deleted("main.typ");
  // notes.md, closed, is asked about: its question is listed, main.typ's notice is the one shown.
  workspace.current = "notes.md";
  workspace.notice = ask("notes.md");
  workspace.current = "main.typ";
  expect(workspace.notice).toEqual(deleted("main.typ"));
  expect(workspace.questions).toEqual([{ path: "notes.md", notice: ask("notes.md") }]);
  // notes.md opens: its question shows, main.typ's notice leaves with main.typ.
  workspace.current = "notes.md";
  expect(workspace.notice).toEqual(ask("notes.md"));
  expect(workspace.questions).toEqual([]);
  // Back on main.typ: its notice comes back with it.
  workspace.current = "main.typ";
  expect(workspace.notice).toEqual(deleted("main.typ"));
  workspace.dismissNotice();
  workspace.current = "notes.md";
  workspace.dismissNotice();
  workspace.current = "main.typ";
  expect([workspace.notice, workspace.questions]).toEqual([null, []]);
});

it("ED1 UX 2: a file whose disk differs pending a question about it shows as not saved, never as in step with its disk", () => {
  workspace.current = "data.csv";
  expect(workspace.unsavedOf("data.csv")).toBe(false);
  workspace.notice = ask("data.csv");
  expect(workspace.unsavedOf("data.csv")).toBe(true);
  workspace.dismissNotice();
  expect(workspace.unsavedOf("data.csv")).toBe(false);
  workspace.current = "main.typ";
});

it("ED1 UX 4: a merge report of a file goes when the file is left and never comes back on opening it", () => {
  const merged = (name: string): Notice =>
    ({ kind: "merged", id: 1, name, lines: 3, ranges: [], skipped: [] }) as Notice;
  workspace.current = "data.csv";
  workspace.notice = merged("data.csv");
  expect(workspace.notice).toEqual(merged("data.csv"));
  workspace.current = "main.typ";
  workspace.current = "data.csv";
  expect(workspace.notice).toBeNull();
  // A question stays with its file (K3a); only the report of a done merge goes.
  workspace.notice = ask("data.csv");
  workspace.current = "main.typ";
  workspace.current = "data.csv";
  expect(workspace.notice).toEqual(ask("data.csv"));
  workspace.dismissNotice();
  workspace.current = "main.typ";
});

it("ED1-K3b the large-file notice describes the file shown", () => {
  const size = new SizeWatch();
  const small = doc("x");
  const large = doc("y".repeat(SLOW_CHARS + 1));
  const listeners = (h: DocHandle<Doc>) =>
    (h as unknown as { listenerCount(e: string): number }).listenerCount("change");
  const before = listeners(small);
  size.follow(small);
  expect(size.tier).toBe("fluid");
  expect(listeners(small)).toBe(before + 1);
  size.follow(large); // the file shown is the large one: the notice is about it
  expect(size.tier).toBe("large");
  // The file left (the root behind a chapter) is no longer measured: its growth changes nothing.
  expect(listeners(small)).toBe(before);
  size.follow(doc("small again"));
  expect(size.tier).toBe("fluid");
  size.stop();
});

it("ED1-K8a each read-only file has one reason in that order, and the editor, the grid and the banner show its one sentence", async () => {
  // Every fact true: the first in the order wins; each one removed gives the next.
  const facts = {
    rightsKnown: false,
    access: "removed" as const,
    sealed: true,
    malformed: true,
    bound: "nodes" as const,
    tooBig: true,
  };
  expect(readOnlyReason(facts)).toBe("rightsUnknown");
  const gone = { gone: true, optedOut: true }; // GF-4 (FM1b-4n1)
  const order = [
    readOnlyReason({ ...facts, rightsKnown: true }),
    readOnlyReason({ ...facts, rightsKnown: true, access: "notNamed" }),
    readOnlyReason({ ...facts, rightsKnown: true, access: "suspended" }),
    readOnlyReason({ ...facts, rightsKnown: true, access: "reader" }),
    readOnlyReason({ ...facts, rightsKnown: true, access: undefined }),
    readOnlyReason({ ...facts, rightsKnown: true, access: undefined, sealed: false }),
    readOnlyReason({
      ...facts,
      rightsKnown: true,
      access: undefined,
      sealed: false,
      malformed: false,
      ...gone,
    }),
    readOnlyReason({ rightsKnown: true, replaced: true, optedOut: true }),
    readOnlyReason({ rightsKnown: true, optedOut: true, bound: "nodes", tooBig: true }),
    readOnlyReason({ rightsKnown: true, bound: "nodes", tooBig: true }),
    readOnlyReason({ rightsKnown: true, bound: "chars", tooBig: true }),
    readOnlyReason({ rightsKnown: true, bound: "ranks", tooBig: true }),
    readOnlyReason({ rightsKnown: true, tooBig: true }),
    readOnlyReason({ rightsKnown: true }),
  ];
  expect(order).toEqual([...REASONS.slice(1), undefined]);
  // One sentence per reason, in both languages, distinct; the one function every surface calls.
  const keys = Object.values(READ_ONLY_TEXT);
  expect(new Set(keys).size).toBe(REASONS.length);
  for (const key of keys) {
    expect(Object.hasOwn(en, key)).toBe(true);
    expect(Object.hasOwn(fr, key)).toBe(true);
  }
  await loadLocale("fr");
  expect(readOnlyText("boundNodes", "x.md")).toBe(t("files.bound.nodes", { name: "x.md" }));
  expect(readOnlyText("reader", "x.md")).toBe(t("access.reader"));
});

it("ED1-K8b a sealed list makes main.typ and every file read-only", () => {
  expect(readOnlyReason({ rightsKnown: true, sealed: true })).toBe("sealed");
  expect(locks("sealed")).toBe(true);
  expect(locks("boundNodes")).toBe(false);
  vi.spyOn(workspace, "rightsKnown", "get").mockReturnValue(true);
  vi.spyOn(workspace, "access", "get").mockReturnValue(undefined);
  workspace.sealed = false;
  expect(workspace.locked).toBe(false);
  workspace.sealed = true;
  try {
    expect(workspace.locked).toBe(true);
    for (const path of ["main.typ", "notes.md", "data.csv"]) {
      workspace.current = path;
      expect([path, workspace.file.readOnly]).toEqual([path, "sealed"]);
    }
  } finally {
    workspace.sealed = false;
    workspace.current = "main.typ";
  }
});
