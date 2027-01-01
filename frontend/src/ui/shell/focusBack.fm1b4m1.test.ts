import { afterEach, expect, it, vi } from "vitest";
import { session } from "../editorSession.svelte";
import { focusBack } from "./focusBack";

// FM1b-4m1 (docs/design/spec.md §5.7, GF-2): after a menu the keyboard is in what the window shows, text or table.

const TABLE = '<div role="grid" tabindex="0"></div>';
const on = () => document.activeElement?.getAttribute("role") ?? document.activeElement?.tagName;

afterEach(() => {
  session.view = undefined;
  document.body.innerHTML = "";
  vi.restoreAllMocks();
});

it("FM1b4m1-F1 GF-2 over a table, the focus goes back to its grid", () => {
  document.body.innerHTML = TABLE;
  focusBack();
  expect(on()).toBe("grid");
});

it("FM1b4m1-F2 GF-2 an open overlay covers the table as it covers the text: the focus stays in it", () => {
  document.body.innerHTML = `<aside class="overlay"><button>x</button></aside>${TABLE}`;
  focusBack();
  expect(on()).toBe("BUTTON");
});

it("FM1b4m1-F3 GF-2 a text shown takes it, even with a grid elsewhere in the window", () => {
  document.body.innerHTML = TABLE;
  const text = vi.fn();
  session.view = { focus: text } as never;
  focusBack();
  expect([text.mock.calls.length, on()]).toEqual([1, "BODY"]);
});
