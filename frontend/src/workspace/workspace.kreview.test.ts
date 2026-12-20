// Independent review of the K items (ED1 §9): what the workspace owns.
import { Repo } from "@automerge/automerge-repo";
import { mainNodeId, toHex } from "@inkwell/protocol";
import { afterEach, expect, it, vi } from "vitest";
import { loadLocale, megabytesOf } from "../i18n";
import { entryPath } from "../store/fileIndex";
import { readOnlyText } from "./readOnly";
import { workspace } from "./workspace.svelte";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
  PreviewService: {},
}));

type Doc = { text: string };
const repo = new Repo({ isEphemeral: true });

afterEach(() => {
  workspace.handle = undefined;
  workspace.hearNames([], undefined);
});

it("ED1 K review 2: Alice on main.typ is shown to Bob on notes.md: where each person is comes from the root's presence, a file document's presence carries cursors only", () => {
  const root = repo.create<Doc>({ text: "= Root\n" });
  const notes = repo.create<Doc>({ text: "n\n" });
  workspace.handle = root;
  // Alice announces the entry's G node (PF-1); Bob resolves it through his G (PF-3).
  const entry = toHex(mainNodeId(root.url));
  workspace.hearNames([{ peerId: "alice", name: "Alice", file: entry }], root);
  expect(workspace.peerFiles).toEqual({ alice: entryPath() });
  // A file document's presence (notes.md's, with Alice's cursor) never replaces that list.
  workspace.hearNames([{ peerId: "alice", name: "Alice", file: entry }], notes);
  workspace.hearNames([], notes);
  expect(workspace.peerFiles).toEqual({ alice: entryPath() });
  expect(workspace.names).toEqual({ alice: "Alice" });
  // A node this device does not know, or none announced: online, without a place (PF-3).
  workspace.hearNames(
    [
      { peerId: "alice", name: "Alice", file: "f".repeat(32) },
      { peerId: "bob", name: "Bob" },
    ],
    root,
  );
  expect(workspace.peerFiles).toEqual({});
  expect(workspace.names).toEqual({ alice: "Alice", bob: "Bob" });
});

it("ED1 K review 4: the too-big sentence names the file's real size", async () => {
  await loadLocale("fr");
  const chars = 3 * 2 ** 20;
  const text = readOnlyText("tooBig", "big.md", chars);
  expect(text).toContain(`(${megabytesOf(chars)} Mo)`);
  expect(text).not.toMatch(/\(\s*Mo\)/);
});

it("ED1 sheet root cause: the current file keeps its identity while nothing in it changes, so a viewer reading `file.handle` or `file.path` is not reopened by an unrelated refresh", () => {
  const root = repo.create<Doc>({ text: "= Root\n" });
  workspace.handle = root;
  const before = workspace.file;
  // Every edit of a file marks it dirty, and FileDocs' refresh hands the workspace a new (empty)
  // list of banners: the shell passes `file.handle` and `file.path` to the viewer as getters on
  // `file`, so a new object here reopened the grid, which went back to its first cell (sheet.spec).
  workspace.fileBanners = [];
  expect(workspace.file).toBe(before);
  // What does change still gives a new current file.
  const other = repo.create<Doc>({ text: "= Other\n" });
  workspace.handle = other;
  const moved = workspace.file;
  expect(moved).not.toBe(before);
  expect(moved.handle).toBe(other);
});
