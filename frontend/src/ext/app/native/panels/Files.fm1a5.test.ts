import { flushSync } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import { t } from "../../../../i18n";
import type { ProjectFile } from "../../../../store/files";
import { notice } from "../../../../ui/notice.svelte";
import { cleanup, click, render } from "../../../../ui/testkit.svelte";
import { workspace } from "../../../../workspace/workspace.svelte";
import Files from "./Files.svelte";

// The Wails runtime dials its host on import; the panel never needs it.
vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

afterEach(() => {
  vi.restoreAllMocks();
  workspace.files = [];
  cleanup();
});

interface Answer {
  shared: number;
  /** The ruled folder that was lifted, "" for none. */
  folder: string;
}

/** The toasts' arguments after the file's « Resynchroniser », FileDocs answering `answer` or failing with it. */
async function toastAfter(path: string, answer: Answer | Error | undefined, marks: object = {}) {
  const show = vi.spyOn(notice, "show").mockImplementation(() => {});
  const resync = vi.spyOn(workspace, "resync");
  if (answer instanceof Error) resync.mockRejectedValue(answer);
  else resync.mockResolvedValue(answer as never);
  const file: ProjectFile = { path, size: 1, main: false, optOut: true };
  workspace.files = [{ ...file, ...{ liftable: true }, ...marks }];
  const host = render(Files, {});
  host
    .querySelector(`[data-path="${path}"]`)
    ?.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true }));
  flushSync();
  click(document.querySelector('[data-el="files.resync"]') as Element);
  expect(resync).toHaveBeenCalled();
  await new Promise((resolve) => setTimeout(resolve, 0));
  return show.mock.calls;
}

const texts = (calls: unknown[][]) => calls.map(([text]) => text);
const key = (k: string, name = "n.md") =>
  (t as unknown as (k: string, p: object) => string)(k, { name });

it("FM1A5-C3 FM1A5-3 « de nouveau synchronisé » is said only when a file was shared", async () => {
  expect(texts(await toastAfter("n.md", { shared: 1, folder: "" }))).toEqual([
    key("files.resync.done"),
  ]);
});

it("FM1A5-C4 FM1A5-3 a cancelled confirmation says nothing", async () => {
  expect(await toastAfter("n.md", undefined)).toEqual([]);
});

it("FM1A5-C5 FM1A5-3 when nothing is shared (a reader, say) the toast claims no sharing", async () => {
  const said = texts(await toastAfter("n.md", { shared: 0, folder: "" }));
  expect(said).toEqual([key("files.resync.lifted")]);
  expect(said[0]).not.toMatch(/synchronisé|partagé|importé/);
});

it("FM1A5-C7 FM1A5-3 after a folder's rule, the toast names the folder and says its files are synced again", async () => {
  const answer = { shared: 1, folder: "prive" };
  const said = texts(await toastAfter("prive/n.md", answer, { ruleFolder: "prive" }));
  expect(said).toEqual([key("files.resync.done.folder", "prive")]);
});

it("FM1A5-C8 FM1A5-6 a lift that fails is said as an error, and nothing says it is synced", async () => {
  const calls = await toastAfter("n.md", new Error("store failed"));
  expect(calls).toEqual([[key("files.resync.failed"), "alert"]]);
});
