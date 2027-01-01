import { next as A } from "@automerge/automerge";
import { Repo } from "@automerge/automerge-repo";
import { expect, it, vi } from "vitest";
import { type FileDoc, fileGenesis, seedGenesis } from "./genesis";
import { type Idle, PendingText } from "./pendingText";

// FM1b-4k (docs/protocol/spec.md §4.10.1, FD-4 « Quitter le document »): a pending text takes itself back from a document
// that will not be the file's. One call reads that document for the last time and lets go of it.

type Doc = { text: string };
const now: Idle = (run) => {
  run();
  return () => {};
};
const put = (at: number, text: string) => [{ at, remove: 0, put: text }];

/** Documents of `text`, and a pending text on the first one. */
async function onDocument(text = "x\n") {
  const repo = new Repo({ isEphemeral: true });
  const made = (t: string) => {
    const handle = repo.create<Doc>({ text: t });
    return { handle, base: A.getHeads(handle.doc()) };
  };
  const first = made(text);
  const p = new PendingText<Doc>(text, async () => first, now, 0);
  await p.ready();
  return { p, made, first: first.handle };
}

it("FM1b4k-P1 FD-4 the text taken back is the document's at that instant, and the next keys wait for the next document", async () => {
  const { p, made, first } = await onDocument();
  p.edit(put(0, "a"));
  let land: (next: ReturnType<typeof made>) => void = () => {};
  const next = new Promise<ReturnType<typeof made>>((resolve) => {
    land = resolve;
  });
  const back = p.takeBack(() => next);
  expect(back).toBe("ax\n");
  p.edit(put(1, "b")); // in the very next step: no wait before it
  expect([first.doc().text, p.text(), p.waiting, p.handle]).toEqual([
    "ax\n",
    "abx\n",
    1,
    undefined,
  ]);
  const second = made(back);
  land(second);
  expect(await p.ready()).toBe(second.handle);
  expect([first.doc().text, second.handle.doc().text, p.waiting]).toEqual(["ax\n", "abx\n", 0]);
});

it("FM1b4k-P2 FD-4 what an editor still held reaches the document before its last reading, and each document is told", async () => {
  const { p, made, first } = await onDocument();
  const told = vi.fn();
  p.onReady(told);
  p.onTakenBack(() => {
    p.handle?.change((d) => {
      d.text = `held ${d.text}`;
    });
  });
  const back = p.takeBack(async () => made("held x\n"));
  expect([back, first.doc().text]).toEqual(["held x\n", "held x\n"]);
  const second = await p.ready();
  expect(told.mock.calls.map(([h]) => h)).toEqual([first, second]);
});

it("FM1b4k-P3 FD-4 a key typed after a build that ended with nothing asks for another document", async () => {
  const { p, made } = await onDocument();
  let builds = 0;
  p.takeBack(async () => (++builds === 1 ? undefined : made("x\n")));
  expect(await p.ready()).toBeUndefined();
  p.edit(put(0, "late "));
  expect((await p.ready())?.doc().text).toBe("late x\n");
  expect(builds).toBe(2);
});

it("FM1b4k-P4 FD-6 a text closed on its document gives what it holds, and neither takes another key", async () => {
  const { p, first } = await onDocument();
  p.edit(put(0, "a"));
  // What an editor still held (FD-7, « Prendre la leur »).
  p.onTakenBack(() => {
    p.handle?.change((d) => {
      d.text = `held ${d.text}`;
    });
  });
  expect(p.close()).toBe("held ax\n");
  p.edit(put(0, "never "));
  expect([p.text(), first.doc().text, p.closed]).toEqual(["held ax\n", "held ax\n", true]);
});

it("FM1b4k-P5 FD-4 an anchor is its document's: one of a document left is refused, before and after the next is there", async () => {
  const repo = new Repo({ isEphemeral: true });
  // As the page founds them: one author for every genesis, so each anchor of one document names a character of the next.
  const made = async (text: string) => {
    const g = fileGenesis(new Uint8Array(32), "t.md", text);
    return { handle: seedGenesis<FileDoc>(repo, g), base: [g.hash] };
  };
  const p = new PendingText<FileDoc>("0123", () => made("0123"), now, 0);
  const early = p.cursor(2); // before its document is there
  await p.ready();
  p.edit(put(0, "ab"));
  const left = [early, p.cursor(4)];
  expect(left.map((a) => p.resolve(a))).toEqual([4, 4]);
  const back = p.takeBack(() => made("ab0123"));
  const between = p.cursor(4);
  const refused = () => {
    for (const a of left) expect(() => p.resolve(a), a).toThrow();
  };
  refused();
  await p.ready();
  refused();
  p.edit(put(0, "cd"));
  expect([back, p.resolve(between)]).toEqual(["ab0123", 6]);
});

it("FM1b4k-P6 FD-4 a document not in place yet held none of the waiting keys: they wait on, and it never comes", async () => {
  const { made } = await onDocument();
  const first = made("x\n");
  const p = new PendingText<Doc>("x\n", async () => first, now, 0);
  p.edit(put(0, "a"));
  const second = made("x\n");
  expect([p.takeBack(async () => second), p.text(), p.waiting]).toEqual(["x\n", "ax\n", 1]);
  expect(await p.ready()).toBe(second.handle);
  expect([first.handle.doc().text, second.handle.doc().text]).toEqual(["x\n", "ax\n"]);
});

it("FM1b4k-P7 FD-4 a build that threw gave nothing: the next key asks for another document", async () => {
  const { made } = await onDocument();
  vi.spyOn(console, "warn").mockImplementationOnce(() => {});
  let builds = 0;
  const p = new PendingText<Doc>(
    "x\n",
    async () => {
      if (++builds === 1) throw new Error("no room");
      return made("x\n");
    },
    now,
    0,
  );
  expect(await p.ready()).toBeUndefined();
  p.edit(put(0, "late "));
  expect((await p.ready())?.doc().text).toBe("late x\n");
});
