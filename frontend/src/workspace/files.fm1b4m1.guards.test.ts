// @vitest-environment node
import { afterEach, describe, expect, it } from "vitest";
import {
  alone,
  at,
  type Device,
  nodesOf,
  project,
  quiet,
  shutdownLive,
  startAgain,
  until,
} from "./ed1kit";
import type { FileView } from "./files.svelte";
import { MemoryStorage } from "./memoryStorage";

// FM1b-4m1 (docs/protocol/spec.md §4.10.1): the sister paths of the tests of files.fm1b4m1.test.ts, each the one test
// of a guard of FD-4 or ED-14.

afterEach(shutdownLive);

const key = (view: FileView, text: string) => view.pending?.edit([{ at: 0, remove: 0, put: text }]);
const kinds = (d: Device) => d.docs.banners.map((b) => b.kind);

/** Bob shared `notes.md`; hers, of the same name, has other bytes: she is asked. */
async function asked(more: Parameters<typeof project>[1] = {}) {
  const p = await project(["a", "b"], { discover: true, held: () => true, ...more });
  const [a, b] = p.all as [Device, Device];
  const open = async (d: Device, text: string) => {
    d.disk.files.set("notes.md", text);
    const view = await d.docs.open("notes.md", text);
    await view.pending?.ready();
    return view;
  };
  const view = await open(a, "x\n");
  key(await open(b, "bob\n"), "B ");
  await until(p.net, p.all, () => kinds(a), ["homonym"]);
  return { ...p, a, b, view };
}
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

describe("FD-4 « Attente » keys that no document holds yet", () => {
  it("FM1b4m1 she is told they wait, before their document is built and after", async () => {
    const turns: (() => void)[] = []; // the page is idle when the test says so
    const idle = (run: () => void) => {
      turns.push(run);
      return () => {};
    };
    const { net, all } = await project(["a"], { discover: true, held: () => true, idle });
    const [a] = all as [Device];
    a.disk.files.set("notes.md", "x\n");
    const view = await a.docs.open("notes.md", "x\n");
    key(view, "HERS ");
    a.locked = true;
    a.docs.rightsChanged();
    expect(a.docs.banners).toEqual([{ kind: "waiting", path: "notes.md" }]);
    for (const run of turns.splice(0)) run();
    await quiet(net, all);
    expect(a.docs.banners).toEqual([{ kind: "waiting", path: "notes.md" }]);
  });
});

describe("ED-14 « Prendre la leur » on her file that nobody shared", () => {
  it("FM1b4m1 GF-3 she deleted hers outside: it does not come back with what she typed", async () => {
    const { net, all, a, view } = await asked();
    await stuck(a, view, "HERS ");
    a.disk.files.delete("notes.md");
    await a.docs.takeTheirs("notes.md");
    await quiet(net, all);
    // The path is free: his file takes it. Hers stays deleted.
    expect([...a.disk.files.values()]).toEqual(["B bob\n"]);
    expect(nodesOf(a), "and nothing of hers was shared").toBe(1);
  });

  it("FM1b4m1 FD-4 her file still there beside an older one of the same bytes: her keys go to hers", async () => {
    const storage = new MemoryStorage();
    const p = await asked({ storage: (id: string) => (id === "a" ? storage : undefined) });
    const { net, all, view } = p;
    await stuck(p.a, view, "HERS ");
    const older = "notes (ma version).md";
    const again = { discover: true, held: () => true, storage: alone(storage) };
    const a = await startAgain(net, all, p.a, p.root, again, (next) => {
      next.disk.files.set(older, "x\n");
      next.disk.rules.push({ path: older, folder: false });
    });
    await until(net, all, () => [at(a, "notes.md"), at(a, older)], ["HERS x\n", "x\n"]);
  });
});

/** Two people each typed in a `notes.md` of their own, both shared: one of them is asked which keeps the name. */
async function bothShared() {
  const p = await project(["a", "b"], { discover: true, held: () => true });
  const [a, b] = p.all as [Device, Device];
  for (const [d, text, put] of [
    [a, "x\n", "HERS "],
    [b, "bob\n", "B "],
  ] as const) {
    d.disk.files.set("notes.md", text);
    key(await d.docs.open("notes.md", text), put);
  }
  const question = (d: Device) => d.docs.banners.find((x) => x.kind === "homonym");
  await until(p.net, p.all, () => p.all.some((d) => question(d)), true);
  const she = p.all.find((d) => question(d)) as Device;
  return { ...p, she, theirs: (question(she) as { theirs: string }).theirs };
}

describe("ED-14 « Prendre la leur » on her shared file", () => {
  it("FM1b4m1-X9 a file Go did not move keeps its name in what Go is told: the next click moves both", async () => {
    const { net, all, she } = await bothShared();
    const sent: string[][] = [];
    const send = she.disk.sendTree.bind(she.disk);
    // A file appears outside under the name hers was to take, just before Go moves it: Go leaves hers where it is.
    let outside = "";
    she.disk.sendTree = (tree) => {
      const free = tree.find(
        (e) => e.path !== "" && e.path !== "main.typ" && !she.disk.files.has(e.path),
      );
      if (free && outside === "") {
        outside = free.path;
        she.disk.files.set(outside, "someone else's\n");
      }
      sent.push(tree.map((e) => e.path));
      return send(tree);
    };
    await she.docs.takeTheirs("notes.md");
    expect(she.docs.banners).toMatchObject([{ kind: "homonym", aside: { outcome: "changed" } }]);
    expect(she.disk.files.get(outside)).toBe("someone else's\n");
    expect(sent.at(-1), "the last tree Go was given names her file where it is").toContain(
      "notes.md",
    );
    she.disk.files.delete(outside);
    await she.docs.takeTheirs("notes.md");
    await quiet(net, all);
    expect(she.docs.banners).toEqual([]);
  });

  it("FM1b4m1-X1 a key arrives while her file is read back: both files move, nothing is said to have failed", async () => {
    const { net, all, she, theirs } = await bothShared();
    const read = she.disk.readText.bind(she.disk);
    she.disk.readText = async (path) => {
      const text = await read(path);
      if (path === theirs) {
        she.disk.readText = read;
        she.docs.handleAt(path)?.change((d: { text: string }) => {
          d.text = `LIVE ${d.text}`;
        });
      }
      return text;
    };
    await she.docs.takeTheirs("notes.md");
    await quiet(net, all);
    expect(she.docs.banners).toEqual([]);
    expect(at(she, "notes.md"), "his file has the name").toContain("LIVE ");
  });
});

describe("ED-14 « Garder le mien » after a « Prendre la leur » Go refused", () => {
  it("FM1b4m1-X10 the reason goes with the question she answered", async () => {
    const { net, all, a, b } = await asked();
    a.disk.setAside = async () => ({ outcome: "notHers", name: "" });
    await a.docs.takeTheirs("notes.md");
    await quiet(net, all);
    expect(a.docs.banners).toMatchObject([{ kind: "homonym", aside: { outcome: "notHers" } }]);
    await a.docs.keepMine("notes.md");
    b.disk.files.set("o.md", "o\n");
    key(await b.docs.open("o.md", "o\n"), "O ");
    await until(net, all, () => at(a, "o.md"), "O o\n"); // the tree changed: she is asked again
    expect(a.docs.banners).toMatchObject([{ kind: "homonym" }]);
    expect(a.docs.banners[0]).not.toHaveProperty("aside");
  });
});
