// @vitest-environment node
import { next as A } from "@automerge/automerge";
import type { DocHandle } from "@automerge/automerge-repo";
import { afterEach, describe, expect, it } from "vitest";
import type { SimNet } from "../net/simnet";
import { RefusedError } from "../store/GoStorageAdapter";
import { type FileDoc, fileGenesis, type IndexDoc, seedGenesis } from "../store/genesis";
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
  startAll,
  until,
} from "./ed1kit";
import type { FakeDisk } from "./fakeDisk";
import { type FileView, HELD_MARK, KEPT } from "./files.svelte";
import { MemoryStorage } from "./memoryStorage";

// FM1b-4k (docs/protocol/spec.md §4.10, FD-4 and FO-10): what is typed while a first edit goes back to its file. A
// view leaves a document only for an owner that will write what comes next, in the call that reads the document last.
// The person here types on, one key at each answer the page waits for, in whatever the page gives her to type in.

afterEach(shutdownLive);

/** Keys typed without a stop: enough to cover every wait of a return, the view's own change included. */
const KEYS = 40;

/** A person at the page of a device: one file shown, what she types in it, and the workspace's way to open it again. */
class Typist {
  d!: Device;
  view: FileView | undefined;
  /** Each key the page took: its view was not read-only. */
  readonly typed: string[] = [];
  /** Keys still to type by herself, one at each answer of Go or of the storage. */
  left = 0;
  /** How many keys she had typed when the view shown now was put in place. */
  before = 0;
  #busy = false;

  /** What a view takes its keys to: the same one is no change for her. */
  #source(v: FileView | undefined) {
    return v?.pending ?? v?.handle;
  }

  /** What she types in: the document of the view, or the text shown before it has one. Nothing once read-only. */
  key(): boolean {
    const v = this.view;
    if (!v || v.readOnly || v.pending?.closed) return false;
    const k = `k${this.typed.length} `;
    const handle = v.pending ? v.pending.handle : v.handle;
    this.typed.push(k);
    try {
      if (handle) handle.change((doc) => A.splice(doc as A.Doc<FileDoc>, ["text"], 0, 0, k));
      else v.pending?.edit([{ at: 0, remove: 0, put: k }]);
    } catch {
      // A document that left the repo takes nothing: the key is on her screen and nowhere else.
    }
    return true;
  }
  #tick(): void {
    if (this.left > 0 && this.key()) this.left--;
  }

  /** The page shows `path` as the workspace does (App, `#openAt`): read, opened, and only then put in place. */
  async show(path: string): Promise<void> {
    const text = (await this.d.disk.readText(path)) ?? "";
    this.#tick();
    const view = await this.d.docs.open(path, text);
    this.#tick();
    await new Promise((r) => setTimeout(r, 0)); // the tick in which the view is mounted
    this.view?.pending?.shown();
    if (this.#source(view) !== this.#source(this.view)) this.before = this.typed.length;
    this.view = view;
    view.pending?.shown();
    await new Promise((r) => setTimeout(r, 0));
    this.d.docs.release();
  }
  reopen(path: string): void {
    this.#tick();
    if (this.#busy) return;
    this.#busy = true;
    void this.show(path).finally(() => {
      this.#busy = false;
    });
  }

  /** `target`, each answer of which finds her typing. */
  wrap<T extends object>(target: T): T {
    return new Proxy(target, {
      get: (t, name) => {
        const v = Reflect.get(t, name, t) as unknown;
        if (typeof v !== "function") return v;
        if (String(name).startsWith("on")) return v.bind(t);
        return (...args: unknown[]) => {
          const r = v.apply(t, args) as unknown;
          if (!(r instanceof Promise)) return r;
          return r.finally(() => this.#tick());
        };
      },
    });
  }
}

/** Devices whose discovery runs; a typist at the first one's page, on `notes.md` holding `x\n`. */
async function typing(ids = ["a"], text = "x\n", more: Parameters<typeof project>[1] = {}) {
  const she = new Typist();
  const storage = new MemoryStorage();
  const wire = line();
  const store = line();
  let hers: FakeDisk | undefined; // the first device is made first
  const mine = {
    discover: true,
    storage: (id: string) => (id === "a" ? she.wrap(store.wrap(storage)) : undefined),
    wire: (disk: FakeDisk) => {
      hers ??= disk;
      return disk === hers ? she.wrap(wire.wrap(disk)) : disk;
    },
    onReopen: (path: string) => she.reopen(path),
    ...more,
  };
  const p = await project(ids, { ...mine, start: false });
  she.d = p.all[0] as Device;
  startAll(p.all);
  await quiet(p.net, p.all);
  const a = she.d;
  if (text !== "") {
    a.disk.files.set("notes.md", text);
    await she.show("notes.md");
    await quiet(p.net, p.all);
  }
  return { ...p, a, b: p.all[1] as Device, she, storage, wire, store };
}

/** How often each key is in `text`, and whether the text she started from is still there. */
const held = (text: string | undefined, typed: readonly string[]) => ({
  lost: typed.filter((k) => !(text ?? "").includes(k)),
  twice: typed.filter((k) => (text ?? "").split(k).length > 2),
});
const ALL = { lost: [], twice: [] };

async function everyKeyIn(net: SimNet, all: Device[], a: Device, she: Typist, path = "notes.md") {
  await until(net, all, () => held(at(a, path), she.typed), ALL, { maxRounds: 60 });
  expect(at(a, path)).toContain("x\n");
}

/** Go refuses the first claim of `notes.md` with `reason`. */
function refuseOnce(a: Device, reason: "retired" | "owned" | "optedOut"): void {
  a.disk.onClaim = () => {
    a.disk.onClaim = undefined;
    throw new RefusedError(reason);
  };
}

/** The document the file `notes.md` holding `x\n` founds (rank 1). */
const FIRST = fileGenesis(PROJECT, "notes.md", "x\n");

/** `b` writes (or takes back) a node in G, which `a` learns at the last moment: her claim marked, her node not written. */
function atTheLastMoment(net: SimNet, a: Device, b: Device, write: () => void): void {
  net.partition("a", "b");
  write();
  a.disk.afterMark = () => {
    a.disk.afterMark = undefined;
    a.index.merge(b.index);
  };
}
const node = (type: "dir" | "text", name: string, url?: string) => ({
  type: new A.ImmutableString(type),
  name: new A.ImmutableString(name),
  parent: null,
  ...(url ? { url: new A.ImmutableString(url) } : {}),
});

describe("FD-4 a first edit ends without its node while she types on: every key the page took is in her file", () => {
  for (const reason of ["retired", "owned"] as const)
    it(`FM1b4k-A1 FD-4 Go refuses her file (${reason})`, async () => {
      const { net, all, a, she } = await typing();
      refuseOnce(a, reason);
      she.left = KEYS;
      she.key();
      await everyKeyIn(net, all, a, she);
      expect(she.typed, "no key was refused").toHaveLength(KEYS + 1);
    });

  it("FM1b4k-A2 FO-10 someone else takes the id of her file by its key alone", async () => {
    const { net, all, a, b, she } = await typing(["a", "b"], "");
    a.disk.files.set("notes.md", "x\n");
    await she.show("notes.md");
    atTheLastMoment(net, a, b, () =>
      b.index.change((g) => {
        g.nodes[FIRST.nodeId] = node("dir", "evil") as never;
      }),
    );
    she.left = KEYS;
    she.key();
    await everyKeyIn(net, all, a, she);
    expect(a.disk.log.map(([op]) => op)).toContain("settle:taken");
    expect(she.typed).toHaveLength(KEYS + 1);
    net.link("a", "b");
    await until(net, all, () => at(b, "notes.md"), at(a, "notes.md"));
  });

  it("FM1b4k-A3 FD-4 FO-10 her file's node was made and removed elsewhere", async () => {
    const { net, all, a, b, she } = await typing(["a", "b"], "");
    a.disk.files.set("notes.md", "x\n");
    await she.show("notes.md");
    atTheLastMoment(net, a, b, () => {
      b.index.change((g) => {
        g.nodes[FIRST.nodeId] = node("text", "notes.md", FIRST.url) as never;
      });
      b.index.change((g) => {
        delete g.nodes[FIRST.nodeId];
      });
    });
    she.left = KEYS;
    she.key();
    await everyKeyIn(net, all, a, she);
    expect(a.disk.log.map(([op]) => op)).toContain("settle:retired");
    expect(she.typed).toHaveLength(KEYS + 1);
  });

  it("FM1b4k-A4 FD-4 the keystrokes of an earlier view shared her file, which another program had changed", async () => {
    const { net, all, a, she } = await typing(["a"], "");
    a.disk.files.set("notes.md", "x\n");
    a.disk.files.set("other.md", "o\n");
    she.view = await a.docs.open("notes.md", "x\n");
    she.key(); // its document is not built yet
    a.disk.edit("notes.md", "x\nmine\n");
    await a.docs.open("other.md", "o\n"); // another file and back, before it is
    she.view = await a.docs.open("notes.md", "x\nmine\n");
    she.view.pending?.shown();
    await quiet(net, all);
    const own = (she.view.pending?.handle ?? she.view.handle)?.documentId;
    expect([own === undefined, own === FIRST.documentId], "a document apart").toEqual([
      false,
      false,
    ]);
    expect(
      a.docs.inspect().bound.map(([, path]) => path),
      "the file is shared",
    ).toContain("notes.md");
    she.left = KEYS;
    she.key();
    await everyKeyIn(net, all, a, she);
    expect(at(a, "notes.md")).toContain("mine\n");
    expect(she.typed).toHaveLength(KEYS + 2);
  });

  it("FM1b4k-A5 FD-6 she asks that her file not be shared", async () => {
    const { net, all, a, b, she } = await typing(["a", "b"], "");
    a.disk.files.set("notes.md", "x\n");
    await she.show("notes.md");
    // Go cannot take her file for now: what she typed waits for her next key (FM1b-3).
    a.disk.onClaim = () => {
      a.disk.onClaim = undefined;
      throw new Error("not now");
    };
    she.key();
    await quiet(net, all);
    she.left = KEYS;
    expect(await a.docs.optOut("notes.md")).toEqual({ ok: true });
    await everyKeyIn(net, all, a, she);
    expect(she.view?.optedOut).toBe(true);
    expect([nodesOf(b), at(b, "notes.md")]).toEqual([0, undefined]);
  });

  it("FM1b4k-A6 FD-6 FD-11 Go says her file is not to be shared", async () => {
    const { net, all, a, b, she } = await typing(["a", "b"], "");
    a.disk.files.set("notes.md", "x\n");
    await she.show("notes.md");
    a.disk.rules.push({ path: "notes.md", folder: false });
    she.left = KEYS;
    she.key();
    await everyKeyIn(net, all, a, she);
    expect(she.view?.optedOut).toBe(true);
    expect([nodesOf(b), at(b, "notes.md")]).toEqual([0, undefined]);
  });

  it("FM1b4k-A7 FD-6 she asks that her file not be shared before she typed in it, its document not built, then types", async () => {
    const { net, all, a, b, she } = await typing(["a", "b"], "", { idle: () => () => {} });
    a.disk.files.set("notes.md", "x\n");
    await she.show("notes.md");
    const view = she.view?.pending;
    const rule = a.disk.setOptOut.bind(a.disk);
    let closed: boolean | undefined;
    a.disk.setOptOut = (...args) => {
      closed = view?.closed;
      return rule(...args);
    };
    she.left = KEYS;
    expect(await a.docs.optOut("notes.md")).toEqual({ ok: true });
    expect(closed, "no key is taken from before Go has the rule").toBe(true);
    she.key();
    await everyKeyIn(net, all, a, she);
    expect(she.view?.optedOut).toBe(true);
    expect([nodesOf(b), at(b, "notes.md")]).toEqual([0, undefined]);
    expect(a.disk.log.filter(([op]) => op.startsWith("claim"))).toEqual([]); // it asked Go for nothing she refused
  });

  it("FM1b4k-A8 ED-14 she takes the other file of that name while she types in hers: hers moved aside holds every key", async () => {
    const { net, all, a, b, she } = await typing(["a", "b"], "", { held: () => true });
    a.disk.files.set("notes.md", "x\n");
    b.disk.files.set("notes.md", "bob\n");
    await b.docs.discover();
    const view = await b.docs.open("notes.md", "bob\n");
    view.pending?.edit([{ at: 0, remove: 0, put: "!" }]);
    await until(net, all, () => a.docs.banners.map((x) => x.kind), ["homonym"]);
    await she.show("notes.md");
    await she.view?.pending?.ready();
    she.left = KEYS;
    await a.docs.takeTheirs("notes.md");
    await until(net, all, () => at(a, "notes.md")?.endsWith("!bob\n"), true);
    const aside = [...a.disk.files.keys()].find((p) => a.disk.rules.some((r) => r.path === p));
    const hers = she.typed.slice(0, she.before); // the next ones are typed in the other file, shown by then
    expect(hers.length).toBeGreaterThan(0);
    await until(net, all, () => held(at(a, aside ?? ""), hers), ALL);
    expect(hers.filter((k) => at(b, "notes.md")?.includes(k))).toEqual([]);
  });

  for (const after of [0, 1, 2])
    it(`FM1b4k-A9 FD-4 the page goes ${after} requests into the return, a key just typed: each key is in her file once, two starts later`, async () => {
      const p = await typing(["a"], "");
      const { net, all, storage, wire, store, she } = p;
      const first = p.a;
      first.disk.files.set("notes.md", "x\n");
      await she.show("notes.md");
      first.disk.onClaim = () => {
        first.disk.onClaim = undefined;
        wire.hold(after);
        throw new RefusedError("retired");
      };
      she.key();
      for (let i = 0; i < 20; i++) await new Promise((r) => setTimeout(r, 0));
      she.key();
      first.docs.writeNow(); // the page is hidden, then gone: what it saved as it left is stored
      wire.cut(0);
      await first.repo.flush();
      store.cut(0);
      she.view = undefined;
      for (let i = 0; i < 2; i++) {
        const again = { discover: true, storage: alone(storage) };
        await startAgain(net, all, all[0] as Device, p.root, again);
        await quiet(net, all);
      }
      await until(net, all, () => held(at(all[0] as Device, "notes.md"), she.typed), ALL);
      expect(she.typed).toHaveLength(2);
      expect([...storage.data.keys()].filter((k) => k.startsWith(KEPT))).toEqual([]);
    });

  it("FM1b4k-A10 FD-4 the return fails: her view has its document back, and her next keys publish it", async () => {
    const { net, all, a, she } = await typing();
    refuseOnce(a, "owned");
    const write = a.disk.writeBack.bind(a.disk);
    a.disk.writeBack = async () => {
      a.disk.writeBack = write;
      throw new Error("disk full");
    };
    she.left = KEYS;
    she.key();
    await everyKeyIn(net, all, a, she);
    expect(a.disk.writeBack, "the return was tried").toBe(write);
    expect(she.typed).toHaveLength(KEYS + 1);
    expect(nodesOf(a), "shared, once").toBe(1);
  });

  /**
   * She types in `notes.md`, clicks `b.md`, then `c.md` before `b.md` is in place: the editor of `notes.md` stays on
   * the screen, its file no longer the one opened last, and she types in it after `ending` ended her edit.
   */
  async function clicksTwice(
    p: Awaited<ReturnType<typeof typing>>,
    ending: (a: Device) => Promise<unknown>,
  ) {
    const { a, she } = p;
    for (const [path, text] of [
      ["notes.md", "x\n"],
      ["b.md", "b\n"],
      ["c.md", "c\n"],
    ] as const)
      a.disk.files.set(path, text);
    await she.show("notes.md");
    await she.view?.pending?.ready();
    const hers = a.docs.open("b.md", "b\n");
    she.key();
    await hers;
    await ending(a);
    for (let i = 0; i < 3; i++) await new Promise((r) => setTimeout(r, 0));
    she.key();
    const c = await a.docs.open("c.md", "c\n");
    c.pending?.shown();
    await c.pending?.ready();
    she.view = c;
    a.docs.release();
  }
  /** Go cannot take her file for now: what she typed stays in its document until the next key (FM1b-3). */
  const notNow = (a: Device) => {
    a.disk.onClaim = () => {
      a.disk.onClaim = undefined;
      throw new Error("not now");
    };
  };

  it("FM1b4k-A11 FD-4 the editor of her file is still on the screen after two clicks: its late key is in her file", async () => {
    const p = await typing(["a"], "");
    const { net, all, a, she } = p;
    await clicksTwice(p, async () => refuseOnce(a, "owned"));
    expect(she.typed).toHaveLength(2);
    await everyKeyIn(net, all, a, she);
  });

  it("FM1b4k-A12 FD-6 she asks that her file not be shared while its editor is only still on the screen", async () => {
    const p = await typing(["a", "b"], "");
    const { net, all, a, b, she } = p;
    notNow(a);
    await clicksTwice(p, () => a.docs.optOut("notes.md"));
    expect(she.typed.length, "what she typed before she asked").toBeGreaterThan(0);
    await everyKeyIn(net, all, a, she);
    expect(at(b, "notes.md")).toBeUndefined();
  });

  it("FM1b4k-A13 ED-14 she takes the other file of that name while the editor of hers is only still on the screen", async () => {
    const p = await typing(["a", "b"], "", { held: () => true });
    const { net, all, a, b, she } = p;
    a.disk.files.set("notes.md", "x\n");
    b.disk.files.set("notes.md", "bob\n");
    await b.docs.discover();
    const view = await b.docs.open("notes.md", "bob\n");
    view.pending?.edit([{ at: 0, remove: 0, put: "!" }]);
    await until(net, all, () => a.docs.banners.map((x) => x.kind), ["homonym"]);
    notNow(a);
    await clicksTwice(p, () => a.docs.takeTheirs("notes.md"));
    await until(net, all, () => at(a, "notes.md"), "!bob\n");
    const aside = [...a.disk.files.keys()].find((f) => a.disk.rules.some((r) => r.path === f));
    await until(net, all, () => held(at(a, aside ?? ""), she.typed), ALL);
    expect(she.typed.length, "what she typed before she took theirs").toBeGreaterThan(0);
  });

  for (const when of ["still on the screen", "gone"])
    it(`FM1b4k-A14 FD-4 a pass shares her file, its editor ${when}, and its node is removed at once`, async () => {
      const p = await typing(["a", "b"], "");
      const { net, all, a, b, she } = p;
      const pass = async () => {
        atTheLastMoment(net, a, b, () => {
          b.index.change((g) => {
            g.nodes[FIRST.nodeId] = node("text", "notes.md", FIRST.url) as never;
          });
          b.index.change((g) => {
            delete g.nodes[FIRST.nodeId];
          });
        });
        await a.docs.discover();
      };
      notNow(a);
      await clicksTwice(p, when === "gone" ? async () => {} : pass);
      if (when === "gone") {
        await quiet(net, all);
        await pass();
      }
      expect(a.disk.log.map(([op]) => op)).toContain("settle:retired");
      expect(she.typed).toHaveLength(2);
      await everyKeyIn(net, all, a, she);
    });
});

/** The storage is slow to take the mark of her first file's document: she can click the next file meanwhile. */
function slowMark(storage: MemoryStorage) {
  const save = storage.save.bind(storage);
  let asked = () => {};
  let go = () => {};
  const marking = new Promise<void>((r) => {
    asked = r;
  });
  const slow = new Promise<void>((r) => {
    go = r;
  });
  storage.save = async (key, data) => {
    if (key.join("/") === [HELD_MARK, FIRST.documentId].join("/")) {
      asked();
      await slow;
    }
    return save(key, data);
  };
  return { marking, go };
}

it("FM1b4k-A15 FD-4 the document of a file she left, a key typed in it, is built once the next file is shown: both are shared", async () => {
  const { net, all, a, she, storage } = await typing(["a"], "");
  a.disk.files.set("notes.md", "x\n");
  a.disk.files.set("c.md", "c\n");
  const { marking, go } = slowMark(storage);
  await she.show("notes.md");
  she.key();
  await marking;
  await she.show("c.md");
  await she.view?.pending?.ready();
  expect(she.view?.pending?.handle, "the next file has its document first").toBeDefined();
  go();
  await everyKeyIn(net, all, a, she);
  she.key();
  await until(net, all, () => at(a, "c.md"), "k1 c\n");
});

it("FM1b4k-A16 FO-4 a file she left untouched while its document was built is taken for the one someone shares there", async () => {
  const { net, all, a, b, she, storage } = await typing(["a", "b"], "", { held: () => true });
  a.disk.files.set("notes.md", "x\n");
  a.disk.files.set("c.md", "c\n");
  const { marking, go } = slowMark(storage);
  await she.show("notes.md");
  void she.view?.pending?.ready();
  await marking;
  await she.show("c.md");
  go();
  await quiet(net, all);
  await she.show("c.md");
  await quiet(net, all);
  // Another program writes the same new version on both devices, and Bob shares it.
  a.disk.files.set("notes.md", "y\n");
  b.disk.files.set("notes.md", "y\n");
  const his = await b.docs.open("notes.md", "y\n");
  his.pending?.edit([{ at: 0, remove: 0, put: "bob " }]);
  await until(net, all, () => at(a, "notes.md"), "bob y\n");
  expect([[...a.disk.files.keys()].sort(), a.docs.banners]).toEqual([["c.md", "notes.md"], []]);
});

it("FM1b4k-A17 FD-6 FD-11 she excludes a folder while the editor of a file she left, its document not built, takes a key", async () => {
  const p = await typing(["a", "b"], "", { idle: () => () => {} });
  const { net, all, a, b, she } = p;
  a.disk.files.set("d/one.md", "1\n");
  a.disk.files.set("d/two.md", "2\n");
  await she.show("d/one.md");
  await a.docs.open("d/two.md", "2\n"); // not in place yet: her editor is still the one of d/one.md
  const excluded = a.docs.optOut("d", true);
  she.key();
  expect(await excluded).toEqual({ ok: true });
  await until(net, all, () => at(a, "d/one.md"), "k0 1\n");
  expect([nodesOf(b), at(b, "d/one.md")]).toEqual([0, undefined]);
});

for (const click of ["main.typ", "a shared file"] as const)
  it(`FM1b4k-A18 FO-4 she clicks ${click} while Go judges her file, which it refuses: nothing holds her file`, async () => {
    const { net, all, a, b, she } = await typing(["a", "b"], "", { held: () => true });
    a.disk.files.set("notes.md", "x\n");
    await she.show("notes.md");
    await she.view?.pending?.ready();
    if (click === "a shared file") {
      b.disk.files.set("s.md", "s\n");
      (await b.docs.open("s.md", "s\n")).pending?.edit([{ at: 0, remove: 0, put: "S " }]);
      await until(net, all, () => at(a, "s.md"), "S s\n");
    }
    refuseOnce(a, "owned");
    if (click === "main.typ") {
      const refuse = a.disk.onClaim;
      a.disk.onClaim = (path) => {
        a.docs.leave();
        she.view = undefined;
        setTimeout(() => a.docs.release(), 0);
        refuse?.(path);
      };
      she.key();
    } else {
      // Her editor stays until the shared file is in place: a key typed as it opens.
      const shared = a.docs.open("s.md", "S s\n");
      for (let i = 0; i < 12; i++) await Promise.resolve();
      she.key();
      await shared;
      await new Promise((r) => setTimeout(r, 0));
      a.docs.release();
    }
    await quiet(net, all);
    // Another program writes the same new version on both devices, and Bob shares it.
    a.disk.files.set("notes.md", "y\n");
    b.disk.files.set("notes.md", "y\n");
    const his = await b.docs.open("notes.md", "y\n");
    his.pending?.edit([{ at: 0, remove: 0, put: "bob " }]);
    await until(net, all, () => at(a, "notes.md"), "bob y\n");
    expect(a.docs.banners).toEqual([]);
  });

it("FM1b4k-A19 FD-4 an earlier view's keys bind her file: the view that takes its text back is left, no document is built for it", async () => {
  const { net, all, a, she } = await typing(["a"], "");
  a.disk.files.set("notes.md", "x\n");
  a.disk.files.set("other.md", "o\n");
  she.view = await a.docs.open("notes.md", "x\n");
  she.key();
  a.disk.edit("notes.md", "x\nmine\n");
  await a.docs.open("other.md", "o\n");
  she.view = await a.docs.open("notes.md", "x\nmine\n");
  she.view.pending?.shown();
  await quiet(net, all);
  she.key();
  await until(net, all, () => held(at(a, "notes.md"), she.typed), ALL);
  await she.show("notes.md");
  await quiet(net, all);
  // Her file's document, the project's tree and the one of the earlier view: none more for the view left.
  expect(Object.keys(a.repo.handles)).toHaveLength(3);
});

it("FM1b4k-A20 FD-4 the page is hidden during the return, a key just typed, and goes on: its safety copy leaves", async () => {
  const { net, all, a, she, storage } = await typing(["a"], "");
  a.disk.files.set("notes.md", "x\n");
  await she.show("notes.md");
  const write = a.disk.writeBack.bind(a.disk);
  a.disk.writeBack = async (...args) => {
    a.disk.writeBack = write;
    she.key();
    a.docs.writeNow(); // hidden, not gone
    return write(...args);
  };
  refuseOnce(a, "owned");
  she.key();
  await everyKeyIn(net, all, a, she);
  await quiet(net, all);
  expect([...storage.data.keys()].filter((k) => k.startsWith(KEPT))).toEqual([]);
});

/** Her file holds the bytes of a file removed from the project, on a device Go has no record of it: G alone tells. */
async function removedThenPutBack(after: (removed: DocHandle<FileDoc>) => void = () => {}) {
  const p = await typing(["a", "b"], "");
  const { net, all, a, b } = p;
  const handle = seedGenesis<FileDoc>(b.repo, FIRST);
  b.index.change((g) => {
    g.nodes[FIRST.nodeId] = node("text", "notes.md", FIRST.url) as never;
  });
  after(handle);
  await until(net, all, () => nodesOf(a), 1);
  b.index.change((g) => {
    delete g.nodes[FIRST.nodeId];
  });
  await until(net, all, () => nodesOf(a), 0);
  a.disk.files.set("notes.md", "x\n");
  a.disk.records.delete("notes.md");
  a.disk.retired.delete("notes.md");
  a.disk.log.length = 0;
  return p;
}

describe("FD-1 FD-4 a file with the bytes of one removed from the project, opened and typed in", () => {
  for (const when of ["before its document is built", "once its document is built"] as const)
    it(`FM1b4k-C1 FO-2 what she types ${when} is in her file, which is shared as a new one`, async () => {
      const { net, all, a, b, she } = await removedThenPutBack();
      await she.show("notes.md");
      if (when.startsWith("once")) await she.view?.pending?.ready();
      await quiet(net, all);
      const asked = a.disk.log.map(([op]) => op).filter((op) => op.startsWith("claim"));
      expect([asked, nodesOf(a)], "opened only, it is not shared again").toEqual([[], 0]);
      she.key();
      await until(net, all, () => [a, b].map((d) => at(d, "notes.md")), ["k0 x\n", "k0 x\n"]);
      expect(Object.keys(a.index.doc().nodes), "never the removed node again").not.toContain(
        FIRST.nodeId,
      );
    });

  it("FM1b4k-C2 FO-2 what the removed file held after those bytes is never in hers", async () => {
    const { net, all, a, she } = await removedThenPutBack((removed) => {
      removed.change((d) => A.splice(d, ["text"], 0, 0, "BOB "));
    });
    await she.show("notes.md");
    await she.view?.pending?.ready();
    she.key();
    await everyKeyIn(net, all, a, she);
    expect(at(a, "notes.md")).toBe("k0 x\n");
  });

  it("FM1b4k-C3 FO-2 FO-4 someone else put the same file back first, and its document is still loading here: one file", async () => {
    const { net, all, a, b, she } = await removedThenPutBack();
    a.disk.files.delete("notes.md");
    net.partition("a", "b");
    b.disk.files.set("notes.md", "x\n");
    b.disk.records.delete("notes.md");
    b.disk.retired.delete("notes.md");
    const his = await b.docs.open("notes.md", "x\n");
    his.pending?.edit([{ at: 0, remove: 0, put: "bob " }]);
    await until(net, [b], () => nodesOf(b), 1);
    a.disk.files.set("notes.md", "x\n");
    a.index.merge(b.index); // the tree reached her, not his document
    await she.show("notes.md");
    she.key();
    for (let i = 0; i < 20; i++) await new Promise((r) => setTimeout(r, 0));
    await a.docs.settled();
    net.link("a", "b");
    await until(net, all, () => at(a, "notes.md") === at(b, "notes.md"), true);
    expect([nodesOf(a), [...a.disk.files.keys()]]).toEqual([1, ["notes.md"]]);
    expect(at(a, "notes.md")).toMatch(/^(k0 bob |bob k0 )x\n$/);
  });

  it("FM1b4k-C4 FO-3 FO-4 the file there had another name at her last opening, its document loading since: one file", async () => {
    const { net, all, a, b, she } = await typing(["a", "b"], "");
    net.partition("a", "b"); // the tree will reach her, not his document
    b.disk.files.set("notes.md", "x\n");
    const his = await b.docs.open("notes.md", "x\n");
    his.pending?.edit([{ at: 0, remove: 0, put: "bob " }]);
    await until(net, [b], () => nodesOf(b), 1);
    const named = async (name: string) => {
      b.index.change((g) => {
        (g.nodes[FIRST.nodeId] as { name: unknown }).name = new A.ImmutableString(name);
      });
      await quiet(net, [b]);
      a.index.merge(b.index);
      await a.docs.settled();
    };
    await named("old.md");
    a.disk.files.set("notes.md", "x\n");
    a.disk.files.set("c.md", "c\n");
    await she.show("notes.md"); // the rank of his file is taken, under another name: passed
    await she.view?.pending?.ready();
    await she.show("c.md");
    await named("notes.md");
    await she.show("notes.md");
    she.key();
    for (let i = 0; i < 20; i++) await new Promise((r) => setTimeout(r, 0));
    await a.docs.settled();
    net.link("a", "b");
    await until(net, all, () => at(a, "notes.md") === at(b, "notes.md"), true);
    expect([...a.disk.files.keys()].sort(), "no second file").toEqual(["c.md", "notes.md"]);
    expect(at(a, "notes.md")).toMatch(/^(k0 bob |bob k0 )x\n$/);
  });
});

describe("FD-4 ED-11 what she typed waits for the right to write, and the page says so", () => {
  const waits = (d: Device) => d.docs.banners.filter((x) => x.kind === "waiting");
  /** Her file is shared, and a page that went left « HERS » in the outbox, in `records`; the next one may not write. */
  async function readerWaits(more: Parameters<typeof project>[1] = {}, records = 1) {
    const p = await typing(["a"], "");
    const { net, all, storage } = p;
    p.a.disk.files.set("notes.md", "x\n");
    p.a.disk.emitListed();
    await until(net, all, () => nodesOf(p.a), 1);
    p.a.docs.stop();
    await p.a.repo.flush();
    const kept = { path: "notes.md", read: "x\n", text: "HERS x\n" };
    for (let i = 0; i < records; i++)
      await storage.save(
        [KEPT, `opening${i}`, "00"],
        new TextEncoder().encode(JSON.stringify(kept)),
      );
    const again = { discover: true, storage: alone(storage), ...more };
    const a = await startAgain(net, all, p.a, p.root, again, (d) => {
      d.locked = true;
    });
    await quiet(net, all);
    return { ...p, a };
  }

  it("FM1b4k-D1 FD-4 ED-11 a reader is told that her text waits, and no longer once it is in the file", async () => {
    const { net, all, a } = await readerWaits();
    expect(at(a, "notes.md")).toBe("x\n");
    expect(waits(a)).toEqual([{ kind: "waiting", path: "notes.md" }]);
    a.locked = false;
    a.docs.rightsChanged();
    await until(net, all, () => at(a, "notes.md"), "HERS x\n");
    expect(waits(a)).toEqual([]);
  });

  it("FM1b4k-D5 FD-4 what waits for one file is said once, under the name the file has now, and no longer once it is removed", async () => {
    const { net, all, a } = await readerWaits({}, 2);
    expect(waits(a)).toEqual([{ kind: "waiting", path: "notes.md" }]);
    const g = (change: (nodes: IndexDoc["nodes"]) => void) =>
      a.index.change((d) => change(d.nodes));
    g((nodes) => {
      (nodes[FIRST.nodeId] as { name: unknown }).name = new A.ImmutableString("plan.md");
    });
    await until(net, all, () => waits(a), [{ kind: "waiting", path: "plan.md" }]);
    g((nodes) => {
      delete nodes[FIRST.nodeId];
    });
    await until(net, all, () => waits(a), []); // no promise: that text will not join a file that is gone
  });

  it("FM1b4k-D4 FD-4 nothing is said while her rights are only not known yet, then a reader is told", async () => {
    let known = false;
    const { net, all, a } = await readerWaits({ rightsKnown: () => known });
    expect(waits(a)).toEqual([]);
    known = true;
    a.docs.rightsChanged();
    await quiet(net, all);
    expect(waits(a)).toEqual([{ kind: "waiting", path: "notes.md" }]);
  });

  it("FM1b4k-D2 FD-4 a writer whose text goes back at once is told nothing", async () => {
    const { net, all, a, she } = await typing();
    refuseOnce(a, "retired");
    she.left = KEYS;
    she.key();
    const said = new Set<string>();
    for (let i = 0; i < 20; i++) {
      for (const x of waits(a)) said.add(x.kind);
      await new Promise((r) => setTimeout(r, 0));
    }
    await quiet(net, all);
    expect([...said, ...waits(a)]).toEqual([]);
  });
});
