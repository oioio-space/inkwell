// @vitest-environment node
import { blobContentString, blobNodeId } from "@inkwell/protocol";
import { afterEach, describe, expect, it } from "vitest";
import type { SimNet } from "../net/simnet";
import { writeNodes } from "../store/fileIndex";
import { ExternalEditError } from "../store/GoStorageAdapter";
import {
  alone,
  at,
  type Device,
  line,
  nodesOf,
  PROJECT,
  project,
  quiet,
  shutdownLive,
  startAgain,
  until,
} from "./ed1kit";
import type { FileView } from "./files.svelte";
import { MemoryStorage } from "./memoryStorage";
import { KEPT, keptOf } from "./outbox";

// FM1b-4m1 (docs/protocol/spec.md §4.10.1): what a missing right held back leaves when it comes back (FD-4,
// « Attente »), and « Prendre la leur » does what it says or says why, her keys kept in her file whatever Go answers
// (ED-14).

afterEach(shutdownLive);

/** She types `text` at the start of what `view` shows, in its document or before it has one. */
const key = (view: FileView, text: string) => view.pending?.edit([{ at: 0, remove: 0, put: text }]);
const kinds = (d: Device) => d.docs.banners.map((b) => b.kind);

/** `a` shows `path` holding `text`, a file nobody shared, its document built. */
async function opened(a: Device, path: string, text: string): Promise<FileView> {
  a.disk.files.set(path, text);
  const view = await a.docs.open(path, text);
  await view.pending?.ready();
  return view;
}
const rights = (a: Device, write: boolean) => {
  a.locked = !write;
  a.docs.rightsChanged();
};

describe("FD-4 « Attente » a first edit whose publication finds the right gone", () => {
  /** She types in `notes.md` while her right to write goes, before Go is asked for her file. */
  async function held(more: Parameters<typeof project>[1] = {}) {
    const p = await project(["a", "b"], { discover: true, held: () => true, ...more });
    const [a, b] = p.all as [Device, Device];
    const view = await opened(a, "notes.md", "x\n");
    key(view, "HERS ");
    rights(a, false);
    await quiet(p.net, p.all);
    expect([at(a, "notes.md"), nodesOf(a)], "nothing leaves without the right").toEqual(["x\n", 0]);
    return { ...p, a, b, view };
  }

  it("FM1b4m1-R1 her right comes back: what she typed is shared, without another key", async () => {
    const { net, all, a, b } = await held();
    rights(a, true);
    await until(net, all, () => [a, b].map((d) => at(d, "notes.md")), ["HERS x\n", "HERS x\n"]);
    expect(nodesOf(a)).toBe(1);
  });

  it("FM1b4m1-R2 meanwhile she is told that it waits, once, and no longer once it left", async () => {
    const { net, all, a } = await held();
    expect(a.docs.banners).toEqual([{ kind: "waiting", path: "notes.md" }]);
    rights(a, true);
    await until(net, all, () => at(a, "notes.md"), "HERS x\n");
    expect(a.docs.banners).toEqual([]);
  });

  it("FM1b4m1-R3 the same for a file she left for another one before the right came back", async () => {
    const { net, all, a, b } = await held();
    await opened(a, "other.md", "o\n");
    a.docs.release();
    await quiet(net, all);
    expect(a.docs.banners).toEqual([{ kind: "waiting", path: "notes.md" }]);
    rights(a, true);
    await until(net, all, () => at(b, "notes.md"), "HERS x\n");
    expect([at(b, "other.md"), nodesOf(a)], "a file only opened is not shared").toEqual([
      undefined,
      1,
    ]);
  });

  it("FM1b4m1-R4 the right goes and comes back while Go is asked: shared once", async () => {
    const { net, all, a, b } = await held();
    for (const write of [true, false, true]) rights(a, write);
    await until(net, all, () => at(b, "notes.md"), "HERS x\n");
    expect([nodesOf(a), a.docs.banners]).toEqual([1, []]);
  });

  it("FM1b4m1-R5 she starts again while she may not write: it leaves when the right returns", async () => {
    const storage = alone(new MemoryStorage());
    const { net, all, a: before, b, root } = await held({ storage });
    await before.repo.flush();
    const again = { discover: true, storage }; // as shipped: the pass is not held off her file
    const a = await startAgain(net, all, before, root, again, (next) => {
      next.locked = true;
    });
    await quiet(net, all);
    expect([at(b, "notes.md"), nodesOf(a)], "nothing leaves without the right").toEqual([
      undefined,
      0,
    ]);
    rights(a, true);
    await until(net, all, () => at(b, "notes.md"), "HERS x\n");
    expect([at(a, "notes.md"), nodesOf(a)]).toEqual(["HERS x\n", 1]);
  });
});

describe("ED-14 « Prendre la leur » on her file that nobody shared", () => {
  /** Bob shared `notes.md`; hers, of the same name, has other bytes: she is asked. */
  async function asked(more: Parameters<typeof project>[1] = {}) {
    const p = await project(["a", "b"], { discover: true, held: () => true, ...more });
    const [a, b] = p.all as [Device, Device];
    const view = await opened(a, "notes.md", "x\n");
    key(await opened(b, "notes.md", "bob\n"), "B ");
    await until(p.net, p.all, () => kinds(a), ["homonym"]);
    return { ...p, a, b, view };
  }
  /** Runs `then` when Go is asked to move her file aside, in place of its answer if it gives one. */
  type SetAside = Device["disk"]["setAside"];
  function atTheMove(a: Device, then: (move: () => ReturnType<SetAside>) => ReturnType<SetAside>) {
    const go = a.disk.setAside.bind(a.disk);
    a.disk.setAside = (...args) => {
      a.disk.setAside = go;
      return then(() => go(...args));
    };
  }

  it("FM1b4m1-T1 FD-4 Go refuses the move, a key typed meanwhile: it is shared without another one", async () => {
    const { net, all, a, b, view } = await asked();
    atTheMove(a, async () => {
      key(view, "LATE ");
      return { outcome: "notHers", name: "" };
    });
    await a.docs.takeTheirs("notes.md");
    expect(a.docs.banners).toMatchObject([{ kind: "homonym", aside: { outcome: "notHers" } }]);
    await until(net, all, () => [...b.disk.files.values()].sort(), ["B bob\n", "LATE x\n"]);
  });

  it("FM1b4m1-T2 FD-4 a stop right after Go moved her file: her keys are in hers, never in theirs", async () => {
    const storage = new MemoryStorage();
    const wire = line();
    const first = { storage: (id: string) => (id === "a" ? wire.wrap(storage) : undefined) };
    const p = await asked(first);
    const { net, all, b, view } = p;
    // Go cannot take her file for now: her keys are still in a document nobody else has.
    p.a.disk.onClaim = () => {
      p.a.disk.onClaim = undefined;
      throw new Error("not now");
    };
    key(view, "HERS ");
    await p.a.docs.settled();
    await p.a.repo.flush();
    await new Promise<void>((gone) => {
      atTheMove(p.a, async (move) => {
        await move();
        wire.cut(0);
        gone();
        return new Promise(() => {});
      });
      void p.a.docs.takeTheirs("notes.md");
    });
    const again = { discover: true, held: () => true, storage: alone(storage) };
    const a = await startAgain(net, all, p.a, p.root, again);
    const texts = () => [at(a, a.disk.rules[0]?.path ?? ""), at(a, "notes.md"), at(b, "notes.md")];
    await until(net, all, texts, ["HERS x\n", "B bob\n", "B bob\n"]);
  });

  /** Her keys are in a document nobody else has: Go could not take her file. */
  async function stuck(a: Device, view: FileView, text: string) {
    a.disk.onClaim = () => {
      a.disk.onClaim = undefined;
      throw new Error("not now");
    };
    key(view, text);
    await a.docs.settled();
    await a.repo.flush();
  }
  const ours = { discover: true, held: () => true };
  /** What waits in the outbox of `storage`. */
  const waiting = async (storage: MemoryStorage) =>
    (await storage.loadRange([KEPT])).map(({ data }) => keptOf(data)?.text);
  const shownAside = (a: Device) => a.docs.banners.find((b) => b.kind === "homonym");

  it("FM1b4m1-T6 GF-3 the disk refuses her text: the question stays and says why", async () => {
    const { a, view } = await asked();
    await stuck(a, view, "HERS ");
    a.disk.writeBack = () => Promise.reject(new Error("disk full"));
    await a.docs.takeTheirs("notes.md").catch(() => {});
    await a.docs.settled();
    expect([at(a, "notes.md"), shownAside(a)]).toMatchObject([
      "x\n",
      { aside: { outcome: "failed" } },
    ]);
  });

  it("FM1b4m1-T12 GF-3 the move refused once, her text back in her file: the next click moves it", async () => {
    const { net, all, a, view } = await asked();
    await stuck(a, view, "HERS ");
    atTheMove(a, async () => ({ outcome: "taken", name: "notes (ma version).md" }));
    await a.docs.takeTheirs("notes.md");
    expect(shownAside(a)).toMatchObject({ aside: { outcome: "taken" } });
    await a.docs.takeTheirs("notes.md");
    await quiet(net, all);
    expect([...a.disk.files.values()].sort()).toEqual(["B bob\n", "HERS x\n"]);
    expect(kinds(a)).toEqual(["moved"]);
  });

  for (const typed of ["", "HERS "])
    it(`FM1b4m1-T15 GF-3 hers changed outside, typed « ${typed} »: told, then the next click moves it`, async () => {
      const again: string[] = [];
      const { net, all, a, view } = await asked({ onReopen: (path) => again.push(path) });
      if (typed) await stuck(a, view, typed);
      a.disk.edit("notes.md", "x\noutside\n");
      again.length = 0;
      await a.docs.takeTheirs("notes.md");
      await a.docs.settled();
      expect(shownAside(a)).toMatchObject({ aside: { outcome: "changed" } });
      expect(at(a, "notes.md")).toBe(`${typed}x\noutside\n`);
      expect(again, "its view opens again on what the file holds").toEqual(["notes.md"]);
      await a.docs.takeTheirs("notes.md");
      await quiet(net, all);
      expect([...a.disk.files.values()].sort()).toEqual(["B bob\n", `${typed}x\noutside\n`]);
      expect(kinds(a)).toEqual(["moved"]);
    });

  it("FM1b4m1-T21 GF-3 hers is not text any more: nothing moves, and the reason is not that it changed", async () => {
    const { a, net, all } = await asked();
    const text = a.disk.readText.bind(a.disk);
    a.disk.readText = async (path) => (path === "notes.md" ? undefined : text(path));
    for (const outcome of ["changed", "failed", "failed"]) {
      await a.docs.takeTheirs("notes.md");
      await quiet(net, all);
      expect(shownAside(a)).toMatchObject({ aside: { outcome } });
    }
  });

  it("FM1b4m1-T7 FD-4 her text cannot reach her file: nothing moves, shown or not, and it is hers alone", async () => {
    const storage = new MemoryStorage();
    const p = await asked({ storage: (id: string) => (id === "a" ? storage : undefined) });
    const { net, all, b, view } = p;
    await stuck(p.a, view, "HERS ");
    const write = p.a.disk.writeBack.bind(p.a.disk);
    // Another program keeps saving it, this page gone too.
    p.a.disk.writeBack = () => Promise.reject(new ExternalEditError());
    await p.a.docs.takeTheirs("notes.md");
    expect(shownAside(p.a)).toMatchObject({ aside: { outcome: "changed" } });
    expect(at(p.a, "notes.md")).toBe("x\n");
    const a = await startAgain(net, all, p.a, p.root, { ...ours, storage: alone(storage) });
    await until(net, all, () => kinds(a), ["homonym"]);
    await a.docs.takeTheirs("notes.md"); // no view of it is open on this page
    expect([shownAside(a), at(a, "notes.md")]).toMatchObject([
      { aside: { outcome: "changed" } },
      "x\n",
    ]);
    a.disk.writeBack = write;
    await a.docs.takeTheirs("notes.md");
    await until(net, all, () => at(a, "notes.md"), "B bob\n");
    expect([...a.disk.files.values()].sort()).toEqual(["B bob\n", "HERS x\n"]);
    expect([...b.disk.files.values()]).toEqual(["B bob\n"]);
  });

  it("FM1b4m1-T20 FD-4 the other program is done with her file: the next click of the same page moves it", async () => {
    const { net, all, a, view } = await asked({ storage: alone(new MemoryStorage()) });
    await stuck(a, view, "HERS ");
    const write = a.disk.writeBack.bind(a.disk);
    a.disk.writeBack = () => Promise.reject(new ExternalEditError());
    await a.docs.takeTheirs("notes.md");
    expect(shownAside(a)).toMatchObject({ aside: { outcome: "changed" } });
    a.disk.writeBack = write;
    await a.docs.takeTheirs("notes.md");
    await quiet(net, all);
    expect([...a.disk.files.values()].sort()).toEqual(["B bob\n", "HERS x\n"]);
  });

  /** What she types in `view()` during the move of her file, the page gone before Go's answer. */
  function lateKey(a: Device, storage: MemoryStorage, cut: () => void, view: () => FileView) {
    return new Promise<void>((gone) => {
      atTheMove(a, async (move) => {
        key(view(), "LATE ");
        await move();
        a.docs.writeNow();
        for (let i = 0; i < 50 && !(await waiting(storage)).length; i++) await Promise.resolve();
        cut();
        gone();
        return new Promise(() => {});
      });
    });
  }
  /** `asked`, on a storage that outlives the page of `a`, whose line can be cut. */
  function lasting() {
    const storage = new MemoryStorage();
    const wire = line();
    const more = { storage: (id: string) => (id === "a" ? wire.wrap(storage) : undefined) };
    return { storage, more, cut: () => wire.cut(0) };
  }

  it("FM1b4m1-T8 FD-4 a key typed during the move, the page gone before the answer: it is in hers", async () => {
    const { storage, more, cut } = lasting();
    const p = await asked(more);
    const { net, all, b, view } = p;
    const gone = lateKey(p.a, storage, cut, () => view);
    void p.a.docs.takeTheirs("notes.md");
    await gone;
    const a = await startAgain(net, all, p.a, p.root, { ...ours, storage: alone(storage) });
    const texts = () => [at(a, a.disk.rules[0]?.path ?? ""), at(a, "notes.md"), at(b, "notes.md")];
    await until(net, all, texts, ["LATE x\n", "B bob\n", "B bob\n"]);
    expect(await waiting(storage)).toEqual([]);
  });

  it("FM1b4m1-T19 FD-4 the same beside an older file set aside: her key is never in that one", async () => {
    const { storage, more, cut } = lasting();
    const p = await asked(more);
    const { net, all, b, view } = p;
    const older = "notes (ma version).md";
    p.a.disk.files.set(older, "older\n");
    p.a.disk.rules.push({ path: older, folder: false });
    const gone = lateKey(p.a, storage, cut, () => view);
    void p.a.docs.takeTheirs("notes.md");
    await gone;
    const a = await startAgain(net, all, p.a, p.root, { ...ours, storage: alone(storage) });
    const texts = () => [at(a, older), at(a, a.disk.rules[1]?.path ?? ""), at(b, "notes.md")];
    await until(net, all, () => [at(a, "notes.md")], ["B bob\n"]);
    await quiet(net, all);
    expect(texts()).toEqual(["older\n", "LATE x\n", "B bob\n"]);
  });

  for (const built of [true, false])
    it(`FM1b4m1-T18 FD-4 her view on the bytes his began with (built: ${built}): her key is never in his`, async () => {
      const { storage, more, cut } = lasting();
      let view: FileView | undefined;
      // As the page does: a view asked for again is read from the disk and opened.
      const onReopen = async (path: string) => {
        view = await her.docs.open(path, her.disk.files.get(path) ?? "");
      };
      const idle = built ? {} : { idle: () => () => {} };
      const p = await project(["a", "b"], { ...ours, ...more, ...idle, onReopen });
      const { net, all } = p;
      const [her, b] = all as [Device, Device];
      her.disk.files.set("notes.md", "bob\n");
      view = await her.docs.open("notes.md", "bob\n");
      if (built) await view.pending?.ready();
      her.disk.files.set("notes.md", "bob\nhers\n"); // another program, and her page has not read it yet
      key(await opened(b, "notes.md", "bob\n"), "B ");
      await until(net, all, () => kinds(her), ["homonym"]);
      const gone = lateKey(her, storage, cut, () => view as FileView);
      if (!built) {
        // No document yet, so no node took it over (FO-9): her view is still on the bytes of his.
        await Promise.race([gone, her.docs.takeTheirs("notes.md")]);
        expect(shownAside(her)).toMatchObject({ aside: { outcome: "changed" } });
        await quiet(net, all);
      }
      void her.docs.takeTheirs("notes.md");
      await gone;
      const a = await startAgain(net, all, her, p.root, { ...ours, storage: alone(storage) });
      const aside = () => at(a, a.disk.rules[0]?.path ?? "");
      const texts = () => [aside(), at(a, "notes.md"), at(b, "notes.md")];
      await until(net, all, texts, ["LATE bob\nhers\n", "B bob\n", "B bob\n"]);
    });

  it("FM1b4m1-T9 FD-4 she renamed her file outside, theirs took its name: her text waits", async () => {
    const storage = new MemoryStorage();
    const p = await asked({ storage: (id: string) => (id === "a" ? storage : undefined) });
    const { net, all, b, view } = p;
    await stuck(p.a, view, "HERS ");
    const again = { ...ours, storage: alone(storage) };
    let a = p.a;
    for (let start = 0; start < 2; start++) {
      a = await startAgain(net, all, a, p.root, again, (next) => {
        if (start > 0) return;
        next.disk.files.set("mine.md", next.disk.files.get("notes.md") ?? "");
        next.disk.files.delete("notes.md");
      });
      await until(net, all, () => at(a, "notes.md"), "B bob\n");
      await quiet(net, all);
    }
    expect([at(a, "notes.md"), at(b, "notes.md")]).toEqual(["B bob\n", "B bob\n"]);
    expect(await waiting(storage)).toEqual(["HERS x\n"]);
  });

  it("FM1b4m1-T10 FD-4 the same on an open page: what she types next is never in theirs", async () => {
    const storage = new MemoryStorage();
    const p = await asked({ storage: (id: string) => (id === "a" ? storage : undefined) });
    const { net, all, a, b, view } = p;
    a.disk.files.set("mine.md", a.disk.files.get("notes.md") ?? "");
    a.disk.files.delete("notes.md");
    key(await opened(b, "other.md", "o\n"), "O "); // the tree changes: theirs takes the free name
    await until(net, all, () => at(a, "notes.md"), "B bob\n");
    key(view, "HERS ");
    await quiet(net, all);
    expect([at(a, "notes.md"), at(b, "notes.md")]).toEqual(["B bob\n", "B bob\n"]);
    expect(await waiting(storage)).toEqual(["HERS x\n"]);
  });

  it("FM1b4m1-T11 FD-4 the file at her path is theirs, its document not here yet: her text waits", async () => {
    const storage = new MemoryStorage();
    const wire = line();
    const p = await asked({
      storage: (id: string) => (id === "a" ? wire.wrap(storage) : undefined),
    });
    const { net, all, b, view } = p;
    await stuck(p.a, view, "HERS ");
    wire.cut(0);
    const theirs = b.docs.handleAt("notes.md")?.documentId as string;
    await storage.removeRange([theirs]);
    p.a.disk.files.set("mine.md", "x\n");
    p.a.disk.files.set("notes.md", "B bob\n");
    p.a.disk.records.set("notes.md", { recorded: "B bob\n", point: undefined });
    net.partition("a", "b");
    const a = await startAgain(net, all, p.a, p.root, { ...ours, storage: alone(storage) });
    await quiet(net, all);
    expect(at(a, "notes.md")).toBe("B bob\n");
    net.link("a", "b");
    await quiet(net, all);
    expect([at(a, "notes.md"), at(b, "notes.md")]).toEqual(["B bob\n", "B bob\n"]);
  });

  it("FM1b4m1-T5 FD-4 she may not write, her keys wait: her answer puts them in her file, private", async () => {
    const { net, all, a, b, view } = await asked();
    key(view, "HERS ");
    rights(a, false);
    await quiet(net, all);
    expect(kinds(a).sort(), "both are told at once").toEqual(["homonym", "waiting"]);
    await a.docs.takeTheirs("notes.md");
    await quiet(net, all);
    expect(kinds(a)).toEqual(["moved"]);
    rights(a, true);
    await quiet(net, all);
    expect([...a.disk.files.values()].sort()).toEqual(["B bob\n", "HERS x\n"]);
    expect([...b.disk.files.values()], "set aside is not shared").toEqual(["B bob\n"]);
  });
});

describe("ED-14 « Prendre la leur » on her shared file", () => {
  /** Both shared a `notes.md`; the last key of hers is not in the file on the disk yet. */
  async function keyFirst() {
    const p = await project(["a", "b"], { discover: true, held: () => true });
    const [a, b] = p.all as [Device, Device];
    const view = await opened(a, "notes.md", "x\n");
    key(await opened(b, "notes.md", "bob\n"), "B ");
    await until(p.net, p.all, () => kinds(a), ["homonym"]);
    a.manual = true;
    key(view, "HERS ");
    await until(p.net, p.all, () => nodesOf(a), 2);
    return { ...p, a, b, view };
  }
  const take = async (net: SimNet, all: Device[], a: Device) => {
    await a.docs.takeTheirs("notes.md");
    await quiet(net, all);
  };

  it("FM1b4m1-T3 a key typed right before: one answer is enough, hers moves with that key", async () => {
    const { net, all, a } = await keyFirst();
    await take(net, all, a);
    expect(at(a, "notes.md")).toBe("B bob\n");
    expect([...a.disk.files.values()].sort()).toEqual(["B bob\n", "HERS x\n"]);
    expect(a.docs.banners.filter((x) => x.kind === "homonym")).toEqual([]);
  });

  it("FM1b4m1-T4 her file cannot be moved: the question stays and says why", async () => {
    const { net, all, a } = await keyFirst();
    a.disk.writeProjection = async () => {
      throw new Error("disk full");
    };
    await take(net, all, a);
    expect(a.docs.banners).toMatchObject([{ kind: "homonym", aside: { outcome: "failed" } }]);
  });

  for (const [what, now] of [
    ["changed", "b outside\n"],
    ["deleted", undefined],
  ] as const)
    it(`FM1b4m1-T13 GF-3 the other file was ${what} outside: nothing moves nor comes back, it is named`, async () => {
      const { net, all, a } = await keyFirst();
      const q = a.docs.banners.find((b) => b.kind === "homonym");
      const theirs = q?.kind === "homonym" ? q.theirs : "";
      if (now === undefined) {
        a.disk.files.delete(theirs);
        a.followers.notify(theirs); // she is asked about it: it does not come back unasked
        await quiet(net, all);
      } else a.disk.files.set(theirs, now);
      await a.docs.settled();
      await a.docs.takeTheirs("notes.md");
      expect(at(a, theirs)).toBe(now);
      expect(a.docs.banners).toMatchObject([
        { kind: "homonym", path: "notes.md", aside: { outcome: "changed", file: theirs } },
      ]);
      await quiet(net, all);
    });
});

describe("ED-14 « Garder le mien » on an image", () => {
  for (const [what, refuse, told] of [
    [
      "the project has no room for it",
      (a: Device) => {
        a.disk.quota = 0;
      },
      [{ kind: "held" }, { kind: "notShared", files: [{ path: "a.png", reason: "quota" }] }],
    ],
    [
      "Go did not find it held at that moment",
      (a: Device) => {
        a.disk.putBlob = async () => ({ ok: false, reason: "owned" });
        a.disk.blobState = async () => ({ state: "held", sum: new Uint8Array(32) });
      },
      [{ kind: "held", aside: { outcome: "changed" } }],
    ],
    [
      "the disk fails",
      (a: Device) => {
        a.disk.putBlob = () => Promise.reject(new Error("disk"));
      },
      [{ kind: "held", aside: { outcome: "failed" } }],
    ],
  ] as const)
    it(`FM1b4m1-T14 GF-3 ${what}: nothing changes and she is told`, async () => {
      const { net, all } = await project(["a"], { isBlob: (p) => p.endsWith(".png") });
      const [a] = all as [Device];
      const hash = "ab".repeat(32);
      const nodeId = blobNodeId(PROJECT, hash, 3, "a.png");
      const content = blobContentString({ hash, size: 3 });
      writeNodes(a.index, PROJECT, [], [{ path: "a.png", nodeId, content }], {
        name: "A",
        peer: "a",
      });
      await quiet(net, all);
      a.disk.blobs.set("a.png", new Uint8Array([1, 2]));
      a.docs.notify("a.png");
      await until(net, all, () => kinds(a), ["held"]);
      refuse(a);
      await a.docs.keepMine("a.png");
      await a.docs.settled();
      expect(a.docs.banners).toMatchObject(told);
    });
});

describe("FD-6 a file excluded here whose exclusion this page had not read yet", () => {
  for (const order of ["before", "while", "after"] as const)
    it(`FM1b4m1-T16 read ${order} its document is built: its view opens again, read-only`, async () => {
      const again: string[] = [];
      const turns: (() => void)[] = []; // the page is idle when the test says so
      const { net, all } = await project(["a"], {
        discover: true,
        onReopen: (path) => again.push(path),
        idle: (run) => {
          turns.push(run);
          return () => {};
        },
      });
      const [a] = all as [Device];
      await quiet(net, all);
      a.disk.files.set("Thumbs.db", "litter\n");
      const open = () => a.docs.open("Thumbs.db", "litter\n");
      const first = await open(); // she clicks before the pass of that file
      expect(first.readOnly, "nothing says it is excluded yet").toBe(false);
      if (order === "while") for (const run of turns.splice(0)) run();
      if (order === "after") await first.pending?.ready();
      a.disk.emitListed();
      await quiet(net, all);
      expect(again).toEqual(["Thumbs.db"]);
      expect(await open()).toMatchObject({ readOnly: true, optedOut: true });
      await quiet(net, all);
      again.length = 0;
      a.disk.emitListed();
      await quiet(net, all);
      expect(again, "what it shows is right: the next pass leaves it alone").toEqual([]);
      expect([at(a, "Thumbs.db"), nodesOf(a)]).toEqual(["litter\n", 0]);
    });

  for (const when of ["right behind it", "later"] as const)
    it(`FM1b4m1-T17 the rule lifted ${when}: its view is editable again, and what she types is shared`, async () => {
      const again: string[] = [];
      const onReopen = (path: string) => again.push(path);
      const { net, all } = await project(["a", "b"], {
        discover: true,
        held: () => true,
        onReopen,
      });
      const [a, b] = all as [Device, Device];
      await quiet(net, all);
      await opened(a, "notes.md", "x\n");
      a.disk.rules.push({ path: "notes.md", folder: false });
      a.disk.emitListed();
      if (when === "later") {
        await quiet(net, all);
        expect((await a.docs.open("notes.md", "x\n")).optedOut).toBe(true);
      }
      again.length = 0;
      await a.docs.resync("notes.md");
      await quiet(net, all);
      expect(again).toContain("notes.md");
      const view = await a.docs.open("notes.md", "x\n");
      expect(view.readOnly).toBe(false);
      key(view, "HERS ");
      await until(net, all, () => [a, b].map((d) => at(d, "notes.md")), ["HERS x\n", "HERS x\n"]);
    });
});
