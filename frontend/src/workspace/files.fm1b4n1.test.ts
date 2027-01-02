// @vitest-environment node
import { afterEach, expect, it } from "vitest";
import { ExternalEditError } from "../store/GoStorageAdapter";
import {
  alone,
  clock,
  type Device,
  nodesOf,
  project,
  quiet,
  shutdownLive,
  startAgain,
} from "./ed1kit";
import { MemoryStorage } from "./memoryStorage";
import { KEPT } from "./outbox";

// FM1b-4n1 (docs/protocol/spec.md §4.10.1, FD-4 « Fichier parti »; docs/design/spec.md §5.7, GF-4): the keys of a view
// whose file is gone wait for that file, never for another one under its name, and she is told as long as they wait.

afterEach(shutdownLive);

/** What she reads of the texts that wait for a file gone: the file, the text, and whether its name is free. */
const waiting = (d: Device) => d.docs.banners.filter((b) => (b.kind as string) === "waitingGone");
const waits = (free: boolean, text = "HERS x\n") => [
  { kind: "waitingGone", path: "notes.md", text, free },
];
/** What FileDocs gains in this block. */
interface Gone {
  fileGone?(path: string): Promise<void>;
  recreateGone(path: string): Promise<"made" | "taken">;
  forgetGone(path: string, text: string): Promise<void>;
}
const gone = (d: Device) => d.docs as unknown as Gone;

/**
 * She opens notes.md, which nobody shares yet; the file leaves under her first keys. `held`: no pass publishes it.
 * `taken`: the text of another file that takes its name at once.
 */
async function typedThenGone(held = () => true, taken?: string) {
  const options = { discover: true, held, storage: alone(new MemoryStorage()) };
  const p = await project(["a", "b"], options);
  const [a] = p.all as [Device, Device];
  a.disk.files.set("notes.md", "x\n");
  const view = await a.docs.open("notes.md", "x\n");
  a.disk.files.delete("notes.md");
  view.pending?.edit([{ at: 0, remove: 0, put: "HERS " }]);
  const told = gone(a).fileGone?.("notes.md");
  if (taken !== undefined) a.disk.files.set("notes.md", taken);
  await told;
  await quiet(p.net, p.all);
  /** The disk as it is now, and one pass over it. */
  const pass = async (files: Record<string, string>) => {
    for (const [path, text] of Object.entries(files)) a.disk.files.set(path, text);
    await a.docs.discover();
    await quiet(p.net, p.all);
  };
  return { ...p, a, options, pass };
}

it("FM1b4n1-G1 FD-11 GF-4 her keys come back with the file, and to nobody; they do not make it again", async () => {
  const { a, pass } = await typedThenGone();
  expect(nodesOf(a), "no document takes the place of a file that is gone").toBe(0);
  expect(a.disk.files.has("notes.md"), "nor does the file come back by her keys").toBe(false);
  await pass({ "notes.md": "x\n" });
  await pass({});
  expect(a.disk.files.get("notes.md")).toBe("HERS x\n");
  expect(waiting(a)).toEqual([]);
});

it("FM1b4n1-G2 FD-4 another file under the name: no word of hers goes into it, and she is told", async () => {
  const { a, net, all, root, options, pass } = await typedThenGone();
  expect(waiting(a)).toEqual(waits(true));
  await pass({ "notes.md": "Another letter\n" });
  await pass({});
  expect(a.disk.files.get("notes.md")).toBe("Another letter\n");
  expect(waiting(a), "no « Recréer »: the name is taken").toEqual(waits(false));
  const again = await startAgain(net, all, a, root, options);
  await again.docs.discover();
  await quiet(net, all);
  expect(a.disk.files.get("notes.md"), "nor at the next start").toBe("Another letter\n");
  expect(waiting(again)).toEqual(waits(false));
});

it("FM1b4n1-G3 FD-4 renamed for good: told while it waits; « Recréer » makes it again with her text", async () => {
  const { a, pass } = await typedThenGone();
  await pass({ "idees.md": "x\n" });
  await pass({});
  expect(waiting(a)).toEqual(waits(true));
  expect(await gone(a).recreateGone("notes.md")).toBe("made");
  expect(a.disk.files.get("notes.md")).toBe("HERS x\n");
  expect(waiting(a)).toEqual([]);
});

it("FM1b4n1-G4 FD-4 her device shares the other file, as any new one: no word of hers in it anywhere", async () => {
  let held = true;
  const { a, all, pass } = await typedThenGone(() => held);
  held = false;
  await pass({ "notes.md": "Another letter\n" });
  await pass({});
  await pass({});
  const b = all[1] as Device;
  expect(a.disk.files.get("notes.md")).toBe("Another letter\n");
  expect(waiting(a)).toEqual(waits(false));
  expect(b.disk.files.get("notes.md"), "the other person has that file").toBe("Another letter\n");
  // That file leaves the disk too: its name is still the one of a shared document, where her text would go.
  a.disk.files.delete("notes.md");
  await pass({});
  expect(waiting(a), "no « Recréer »").toEqual(waits(false));
  expect(await gone(a).recreateGone("notes.md")).toBe("taken");
  expect(a.disk.files.has("notes.md")).toBe(false);
});

it("FM1b4n1-G5 FD-4 her file is back, changed by another editor: told until she forgets the text", async () => {
  const { a, net, all, root, options, pass } = await typedThenGone();
  await pass({ "notes.md": "x\nby the other editor\n" });
  expect(waiting(a)).toEqual(waits(false));
  await pass({ "notes.md": "HERS x\nby the other editor\n" }); // her words, put there by hand
  expect(waiting(a), "nothing but her says it is over").toEqual(waits(false));
  const again = await startAgain(net, all, a, root, options);
  await again.docs.discover();
  await quiet(net, all);
  expect(waiting(again), "nor does a restart").toEqual(waits(false));
  await gone(again).forgetGone("notes.md", "what she was shown before");
  expect(waiting(again), "only the text she was asked about").toEqual(waits(false));
  await gone(again).forgetGone("notes.md", "HERS x\n");
  expect(waiting(again)).toEqual([]);
  const last = await startAgain(net, all, again, root, options);
  await last.docs.discover();
  await quiet(net, all);
  expect(waiting(last)).toEqual([]);
  expect(a.disk.files.get("notes.md")).toBe("HERS x\nby the other editor\n");
});

/** A start that finds `notes.md` absent, and the text she typed in it in the outbox; `tick` lets time go by. */
async function foundAbsent() {
  const storage = new MemoryStorage();
  const timers = clock();
  let now = 0;
  const options = {
    discover: true,
    storage: alone(storage),
    later: timers.later,
    now: () => now,
  };
  /** The record `n` of the outbox: `text`, typed on `read`. */
  const keep = (n: string, read: string, text: string) => {
    const kept = JSON.stringify({ path: "notes.md", read, text });
    return storage.save([KEPT, "typed", n], new TextEncoder().encode(kept));
  };
  await keep("1", "x\n", "HERS x\n");
  const p = await project(["a", "b"], options);
  const a = p.all[0] as Device;
  /** Go cannot tell whether the file is there, as when a network folder does not answer. */
  const silent = (on: boolean) => {
    const { unanswered } = a.disk as unknown as { unanswered?: Set<string> };
    if (on) unanswered?.add("notes.md");
    else unanswered?.delete("notes.md");
  };
  const tick = async (ms: number) => {
    now += ms;
    timers.tick(ms);
    await quiet(p.net, p.all);
  };
  const pass = async () => {
    await a.docs.discover();
    await quiet(p.net, p.all);
  };
  return { a, storage, keep, silent, tick, pass };
}

it("FM1b4n1-G6 GF-4 an editor saves while the outbox looks: her words join it, and nothing is said", async () => {
  const { a, tick, pass } = await foundAbsent();
  await pass(); // again at once: the same instant, not a second look
  expect(waiting(a)).toEqual([]);
  a.disk.files.set("notes.md", "x\nby the other editor\n");
  await tick(1000);
  expect(a.disk.files.get("notes.md")).toBe("HERS x\nby the other editor\n");
  expect(waiting(a)).toEqual([]);
});

it("FM1b4n1-G7 GF-4 the outbox finds no file at two looks: told, without another event of the disk", async () => {
  const { a, tick } = await foundAbsent();
  expect(waiting(a), "one look").toEqual([]);
  await tick(1000);
  expect(waiting(a)).toEqual(waits(true));
});

it("FM1b4n1-G8 FD-4 « Recréer » while another file takes the name: not written over, and she is told", async () => {
  const { a } = await typedThenGone();
  a.disk.files.set("notes.md", "Another letter\n"); // no pass has seen it
  expect(waiting(a)).toEqual(waits(true));
  expect(await gone(a).recreateGone("notes.md")).toBe("taken");
  expect(a.disk.files.get("notes.md")).toBe("Another letter\n");
  expect(waiting(a)).toEqual(waits(false));
});

it("FM1b4n1-G9 FD-4 typed in two views of the file: the banner and « Recréer » have both texts", async () => {
  const { a, pass } = await typedThenGone();
  a.disk.files.set("notes.md", "x\n"); // back, opened and typed in again before any pass
  const view = await a.docs.open("notes.md", "x\n");
  view.pending?.edit([{ at: 1, remove: 0, put: " TWICE" }]);
  a.disk.files.delete("notes.md");
  await gone(a).fileGone?.("notes.md");
  await pass({});
  expect(waiting(a)).toEqual(waits(true, "HERS x\n\nx TWICE\n"));
  await gone(a).recreateGone("notes.md");
  await pass({});
  expect(a.disk.files.get("notes.md")).toBe("HERS x TWICE\n");
  expect(waiting(a)).toEqual([]);
});

it("FM1b4n1-G10 FD-4 another file takes the name before her keys reach the outbox: they still wait", async () => {
  const { a, pass } = await typedThenGone(() => true, "Another letter\n");
  await pass({});
  expect(a.disk.files.get("notes.md")).toBe("Another letter\n");
  expect(waiting(a)).toEqual(waits(false));
});

it("FM1b4n1-G11 FD-4 the file leaves while her words are written back: they do not make it again", async () => {
  const { a, tick } = await foundAbsent();
  const write = a.disk.writeBack.bind(a.disk);
  a.disk.writeBack = async () => {
    a.disk.writeBack = write;
    a.disk.files.delete("notes.md"); // changed since it was read, then removed
    throw new ExternalEditError();
  };
  a.disk.files.set("notes.md", "x\n");
  await tick(1000);
  expect(a.disk.files.has("notes.md")).toBe(false);
});

it("FM1b4n1-G12 GF-4 no answer is no look: a folder that does not answer says nothing of the file", async () => {
  const { a, silent, tick, pass } = await foundAbsent();
  silent(true);
  await tick(5000);
  await pass();
  expect(waiting(a)).toEqual([]);
  silent(false);
  await pass();
  expect(waiting(a)).toEqual(waits(true));
});

it("FM1b4n1-G21 GF-4 missed once, then found: a later look that misses it is a first one again", async () => {
  const { a, keep, tick, pass } = await foundAbsent();
  a.disk.files.set("notes.md", "x\n");
  await tick(1000);
  expect(a.disk.files.get("notes.md")).toBe("HERS x\n");
  await keep("2", "HERS x\n", "HERS x\nAGAIN\n");
  a.disk.files.delete("notes.md"); // an editor saves
  await tick(5000);
  await pass();
  expect(waiting(a), "one look").toEqual([]);
  a.disk.files.set("notes.md", "by the other editor\nHERS x\n");
  await tick(1000);
  expect(a.disk.files.get("notes.md")).toBe("by the other editor\nHERS x\nAGAIN\n");
});

it("FM1b4n1-G22 GF-4 the project closes between two looks: its page judges nothing any more", async () => {
  const { a, storage, tick } = await foundAbsent();
  const before = await storage.load([KEPT, "typed", "1"]);
  a.docs.stop();
  await tick(1000);
  expect(await storage.load([KEPT, "typed", "1"])).toEqual(before);
});

/** She types in notes.md, just gone from the disk; then the page goes, or she opens another file, before a look. */
async function leftAtOnce(how: "closed" | "other file" | "other file, later") {
  const storage = new MemoryStorage();
  const timers = clock();
  let now = 0;
  const options = {
    discover: true,
    storage: alone(storage),
    later: timers.later,
    now: () => now,
  };
  const p = await project(["a", "b"], options);
  const settle = () => quiet(p.net, p.all);
  let a = p.all[0] as Device;
  a.disk.files.set("notes.md", "x\n");
  const view = await a.docs.open("notes.md", "x\n");
  a.disk.files.delete("notes.md");
  view.pending?.edit([{ at: 0, remove: 0, put: "HERS " }]);
  if (how === "other file, later") await settle(); // its publication has failed, and no look was taken
  if (how.startsWith("other file")) {
    a.disk.files.set("other.md", "o\n");
    await a.docs.open("other.md", "o\n");
    a.docs.release();
  }
  await settle();
  const again = async () => {
    a = await startAgain(p.net, p.all, a, p.root, options);
    await settle();
    return a;
  };
  if (how === "closed") await again();
  const look = async () => {
    await a.docs.discover();
    await settle();
    now += 1000;
    timers.tick(1000);
    await settle();
  };
  await look();
  await look();
  return { a: () => a, b: p.all[1] as Device, look, again };
}

for (const [n, how] of [
  [13, "closed"],
  [14, "other file"],
  [20, "other file, later"],
] as const)
  it(`FM1b4n1-G${n} FD-4 ${how} before two looks: told all the same, and no other file gets her words`, async () => {
    const { a, b, look, again } = await leftAtOnce(how);
    expect(waiting(a())).toEqual(waits(true));
    a().disk.files.set("notes.md", "Another letter\n");
    await look();
    await again();
    await look();
    await look();
    expect(a().disk.files.get("notes.md")).toBe("Another letter\n");
    expect(b.disk.files.get("notes.md")).toBe("Another letter\n");
    expect(waiting(a())).toEqual(waits(false));
  });

it("FM1b4n1-G15 FO-4 her text waits for a file gone: another file, shared by Bob too, is one file", async () => {
  let held = true;
  const { a, all, net, pass } = await typedThenGone(() => held);
  await a.docs.open("other.md", "o\n");
  await pass({ "other.md": "o\n", "notes.md": "Another letter\n" });
  held = false;
  const b = all[1] as Device;
  b.disk.files.set("notes.md", "Another letter\n");
  await b.docs.discover();
  await quiet(net, all);
  await pass({});
  await pass({});
  expect([...a.disk.files.keys()].sort()).toEqual(["notes.md", "other.md"]);
  expect(a.docs.banners).toEqual(waits(false));
});

it("FM1b4n1-G16 FD-4 « Recréer » fails, the disk is full: she is told, and her text still waits", async () => {
  const { a } = await typedThenGone();
  a.disk.writeBack = async () => {
    throw new Error("no space left");
  };
  await expect(gone(a).recreateGone("notes.md")).rejects.toThrow("no space left");
  expect(waiting(a)).toEqual(waits(true));
});

it("FM1b4n1-G17 FD-4 « Oublier ce texte » forgets all it showed: both texts, at the next start too", async () => {
  const { a, net, all, root, options } = await typedThenGone();
  a.disk.files.set("notes.md", "x\n");
  const view = await a.docs.open("notes.md", "x\n");
  view.pending?.edit([{ at: 1, remove: 0, put: " TWICE" }]);
  a.disk.files.delete("notes.md");
  await gone(a).fileGone?.("notes.md");
  await gone(a).forgetGone("notes.md", "HERS x\n\nx TWICE\n");
  expect(waiting(a)).toEqual([]);
  const again = await startAgain(net, all, a, root, options);
  await again.docs.discover();
  await quiet(net, all);
  expect(waiting(again)).toEqual([]);
});

it("FM1b4n1-G18 FD-4 « Oublier ce texte » cannot erase it: she is told, and it is still said and kept", async () => {
  const { a, options } = await typedThenGone();
  const storage = options.storage("a") as MemoryStorage;
  storage.removeRange = async () => {
    throw new Error("no space left");
  };
  await expect(gone(a).forgetGone("notes.md", "HERS x\n")).rejects.toThrow("no space left");
  expect(waiting(a)).toEqual(waits(true));
});

it("FM1b4n1-G19 FD-4 a file goes while she leaves another: that one's words still join its file", async () => {
  const storage = new MemoryStorage();
  const p = await project(["a", "b"], {
    discover: true,
    held: () => true,
    storage: alone(storage),
  });
  const [a] = p.all as [Device, Device];
  a.disk.files.set("notes.md", "x\n");
  a.disk.files.set("other.md", "o\n");
  // The build of other.md's document stops at its mark, and fails while notes.md is being told gone.
  const save = storage.save.bind(storage);
  let fail: (() => void) | undefined;
  let marked = () => {};
  const atMark = new Promise<void>((resolve) => {
    marked = resolve;
  });
  storage.save = (key, data) => {
    if (key[1] === undefined || data.length > 0 || fail) return save(key, data);
    return new Promise((_, reject) => {
      fail = () => reject(new Error("no space left"));
      marked();
    });
  };
  const second = await a.docs.open("other.md", "o\n");
  second.pending?.edit([{ at: 0, remove: 0, put: "TYPED " }]);
  await atMark;
  const first = await a.docs.open("notes.md", "x\n");
  a.disk.files.delete("notes.md");
  first.pending?.edit([{ at: 0, remove: 0, put: "HERS " }]);
  await first.pending?.ready(); // its document is built: telling notes.md gone takes several steps
  const there = a.disk.there.bind(a.disk);
  a.disk.there = async (path) => {
    a.disk.there = there;
    fail?.();
    await new Promise((resolve) => setTimeout(resolve, 0));
    a.disk.files.set("other.md", "o\nsaved by another editor\n");
    return there(path);
  };
  await gone(a).fileGone?.("notes.md");
  await quiet(p.net, p.all);
  expect(a.disk.files.get("other.md")).toBe("TYPED o\nsaved by another editor\n");
});

it("FM1b4n1-G23 GF-4 Go does not answer at the next start: nothing is said of what has the name", async () => {
  const { a, net, all, root, options } = await typedThenGone();
  (a.disk as unknown as { unanswered: Set<string> }).unanswered.add("notes.md");
  const again = await startAgain(net, all, a, root, options);
  await again.docs.discover();
  await quiet(net, all);
  expect(waiting(again)).toEqual([
    { kind: "waitingGone", path: "notes.md", text: "HERS x\n", free: undefined },
  ]);
});
