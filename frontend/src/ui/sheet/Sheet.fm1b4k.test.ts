import { next as A } from "@automerge/automerge";
import { Repo } from "@automerge/automerge-repo";
import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { type FileDoc, fileGenesis, seedGenesis } from "../../store/genesis";
import { type Idle, PendingText } from "../../store/pendingText";
import { workspace } from "../../workspace/workspace.svelte";
import { cleanup, fakeWidth, render } from "../testkit.svelte";
import Sheet from "./Sheet.svelte";
import { sessions } from "./sessions";

// FM1b-4k (docs/protocol/spec.md §4.10.1, FD-4 « Quitter le document »), with the real grid, on documents as the page
// founds them: every genesis of a project has the same author, so an anchor of one names a character of the next.

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

const PROJECT = Uint8Array.from({ length: 32 }, (_, i) => 255 - i);
const now: Idle = (run) => {
  run();
  return () => {};
};
let restore = () => {};
beforeEach(() => {
  restore = fakeWidth(900); // happy-dom lays nothing out
  vi.spyOn(workspace, "locked", "get").mockReturnValue(false); // she may write
});
afterEach(() => {
  cleanup();
  restore();
  vi.restoreAllMocks();
});

/** The grid of `t.csv`, on its first document; a row was added above since, and the 1 of row `c` set to 0. */
async function grid() {
  const repo = new Repo({ isEphemeral: true });
  const made = (text: string) => {
    const g = fileGenesis(PROJECT, "t.csv", text);
    return { handle: seedGenesis<FileDoc>(repo, g), base: [g.hash] };
  };
  const read = "h,v\na,0\nb,0\nc,1\nd,0\n";
  const first = made(read);
  const alone = listeners(first.handle); // the repo's own
  const pending = new PendingText<FileDoc>(read, async () => first, now, 0);
  render(Sheet, {
    pending,
    me: { id: "me", name: "Moi" },
    path: "t.csv",
    table: { delimiter: ",", fixed: false },
    onshowtext: () => {},
  });
  await pending.ready();
  flushSync();
  const sheet = sessions.get(pending);
  if (!sheet) throw new Error("no grid");
  sheet.doc.perform([{ pos: 4, del: 0, ins: "z,9\n" }], 0);
  const at = sheet.model.text.indexOf("c,1") + 2;
  sheet.doc.perform([{ pos: at, del: 1, ins: "0" }], 1);
  const text = "h,v\nz,9\na,0\nb,0\nc,0\nd,0\n";
  expect(pending.text()).toBe(text);
  /** Her file goes another way: the document that will be the file's is another one. */
  const next = async (during = () => {}) => {
    const second = made(pending.takeBack(async () => made(text)));
    during();
    await pending.ready();
    flushSync();
    return second.handle;
  };
  return { pending, sheet, first: first.handle, alone, text, next };
}
/** Who listens to a document: its changes, and the presence held on it. */
const listeners = (h: { listenerCount: (event: "change" | "ephemeral-message") => number }) => [
  h.listenerCount("change"),
  h.listenerCount("ephemeral-message"),
];

it("FM1b4k-G1 FD-4 the grid and its presence leave the document in the call that reads it last, for the next one", async () => {
  const { sheet, first, alone, text, next } = await grid();
  const held = listeners(first);
  expect(held.map((n, i) => n > (alone[i] as number))).toEqual([true, true]);
  const second = await next(() => expect(listeners(first)).toEqual(alone));
  expect(listeners(second)).toEqual(held);
  first.change((d) => {
    d.text = "gone\n";
  });
  expect(sheet.model.text).toBe(text);
});

it("FM1b4k-G2 FD-4 an undo that needs the document left is refused once the next one is there: no other cell changes", async () => {
  const { pending, sheet, text, next } = await grid();
  await next();
  expect([sheet.doc.undo(), pending.text()]).toEqual([false, text]);
});

it("FM1b4k-G3 FD-4 a cell open while the document changes is written in its own row", async () => {
  const { pending, sheet, next } = await grid();
  sheet.select(4, 1); // row d, below a row the next document holds from the start
  sheet.startEdit("7");
  await next();
  pending.handle?.change((d) => A.splice(d, ["text"], 4, 0, "y,8\n")); // someone adds a row above meanwhile
  sheet.commitEdit();
  expect(pending.text()).toBe("h,v\ny,8\nz,9\na,0\nb,0\nc,0\nd,7\n");
});
