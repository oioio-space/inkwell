import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { type Idle, PendingText } from "../../store/pendingText";
import { workspace } from "../../workspace/workspace.svelte";
import { cleanup, fakeWidth, render } from "../testkit.svelte";
import Sheet from "./Sheet.svelte";

// FM1b-4m1 (docs/design/spec.md §5.7, GF-2): a table put in place of what she had (« Prendre la leur ») takes the
// keyboard if nothing holds it, as the text editor does (editor/setup.ts).

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

const never: Idle = () => () => {};
let restore = () => {};
beforeEach(() => {
  restore = fakeWidth(900); // happy-dom lays nothing out
  vi.spyOn(workspace, "locked", "get").mockReturnValue(false);
});
afterEach(() => {
  cleanup();
  restore();
  document.body.innerHTML = "";
  vi.restoreAllMocks();
});

/** A table comes on the screen: what has the keyboard then. */
async function mounted() {
  render(Sheet, {
    pending: new PendingText("h,v\na,0\n", async () => undefined, never, 0),
    me: { id: "me", name: "Moi" },
    path: "t.csv",
    table: { delimiter: ",", fixed: false },
    onshowtext: () => {},
  });
  for (let i = 0; i < 20; i++) await Promise.resolve();
  flushSync();
  expect(document.querySelectorAll('[role="grid"]')).toHaveLength(1);
  return document.activeElement;
}

it("FM1b4m1-G1 GF-2 nothing holds the keyboard: the table that comes takes it", async () => {
  expect((await mounted())?.getAttribute("role")).toBe("grid");
});

it("FM1b4m1-G2 GF-2 the row she opened it from with Space keeps the keyboard", async () => {
  const row = document.body.appendChild(document.createElement("button"));
  row.focus();
  expect(await mounted()).toBe(row);
});
