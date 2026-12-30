import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import ResyncDialogTestHarness from "./ResyncDialogTestHarness.svelte";
import { box, cleanup, click, render } from "./testkit.svelte";

// happy-dom closes a dialog synchronously and moves no focus. A browser gives the focus back to the element that had
// it and sends `close` as a later task: the two facts the component depends on. An error thrown by that task's
// handler is uncaught, which fails the run.
const openers = new WeakMap<HTMLDialogElement, Element | null>();
const task = () => new Promise<void>((done) => setImmediate(done));

beforeEach(() => {
  vi.spyOn(HTMLDialogElement.prototype, "showModal").mockImplementation(function (
    this: HTMLDialogElement,
  ) {
    openers.set(this, document.activeElement);
    this.open = true;
    this.querySelector("button")?.focus();
  });
  vi.spyOn(HTMLDialogElement.prototype, "close").mockImplementation(function (
    this: HTMLDialogElement,
    value?: string,
  ) {
    if (!this.open) return;
    this.open = false;
    if (value !== undefined) this.returnValue = value;
    if (this.isConnected) (openers.get(this) as HTMLElement | null)?.focus();
    setImmediate(() => this.dispatchEvent(new Event("close")));
  });
});

afterEach(() => {
  vi.restoreAllMocks();
  cleanup();
});

type Slot = Parameters<typeof question>[0];

/** A question that leaves `slot` once answered, as the workspace's does. */
function question(slot: { value: unknown }) {
  const answers: boolean[] = [];
  let heard = () => {};
  const answered = new Promise<void>((done) => {
    heard = done;
  });
  const ask = {
    folder: "prive",
    count: 1,
    answer: (yes: boolean) => {
      answers.push(yes);
      if (slot.value === ask) slot.value = undefined;
      heard();
    },
  };
  return { ask, answers, answered };
}

/** The dialog shown over a focused opener. */
function open() {
  const opener = document.createElement("button");
  document.body.append(opener);
  opener.focus();
  const slot: Slot = box<unknown>(undefined);
  const first = question(slot);
  slot.value = first.ask;
  const target = render(ResyncDialogTestHarness, { slot });
  const find = <T extends Element>(selector: string) => target.querySelector<T>(selector) as T;
  return { opener, slot, first, find };
}

async function settle() {
  await task();
  flushSync();
  await task();
}

it.each([
  { name: "Resynchroniser", el: "files.resync-confirm", want: true },
  { name: "Annuler", el: "files.resync-cancel", want: false },
  { name: "Escape", el: undefined, want: false },
])("$name answers once and gives the focus back", async (c) => {
  const { opener, first, find } = open();
  if (c.el) click(find(`[data-el="${c.el}"]`));
  else find<HTMLDialogElement>("dialog").close(); // what Escape does
  await settle();
  expect(first.answers).toEqual([c.want]);
  expect(document.activeElement).toBe(opener);
});

it("a yes does not answer a question asked right after it", async () => {
  const { slot, first, find } = open();
  click(find('[data-el="files.resync-confirm"]'));
  await first.answered;
  flushSync();
  const second = question(slot);
  slot.value = second.ask;
  flushSync();
  await settle();
  expect(first.answers).toEqual([true]);
  expect(second.answers).toEqual([]);
  expect(find<HTMLDialogElement>("dialog").open).toBe(true);
});

it("a yes does not answer a question asked before its close event", async () => {
  const { slot, first, find } = open();
  click(find('[data-el="files.resync-confirm"]'));
  const second = question(slot);
  slot.value = second.ask;
  flushSync();
  await settle();
  expect(first.answers).toEqual([true]);
  expect(second.answers).toEqual([]);
  expect(find<HTMLDialogElement>("dialog").open).toBe(true);
});
