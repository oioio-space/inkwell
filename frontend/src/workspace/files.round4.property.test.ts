// @vitest-environment node
import { next as A } from "@automerge/automerge";
import { expect, it } from "vitest";
import { rng, SimNet } from "../net/simnet";
import { materialize, writeTextNode } from "../store/fileIndex";
import { type FileDoc, fileGenesis, type IndexDoc } from "../store/genesis";
import { fold } from "../store/names";
import { type Device, devices, openFile, PROJECT, shutdown, type } from "./ed1kit";

const ids = ["a", "b", "c"];
const paths = ["f.md", "F.md", "g.csv"];
const names = ["CON.md", "a:b.md", "f.md", "F.md", "x.", "ok.md", "g.csv"];

async function quiet(net: SimNet, all: Device[]) {
  for (let i = 0; i < 4; i++) {
    await net.settle();
    await Promise.all(all.map((d) => d.docs.settled()));
  }
}

/** The paths of `d`'s last tree, in order (duplicates kept: the fake Go's map would hide them). */
const lastTree = (d: Device) =>
  (d.disk.log.findLast(([op]) => op === "tree")?.[1] ?? "").split(",").filter((p) => p !== "");

/** What a device has placed, sent and written: two equal snapshots mean nothing changed. */
const snapshot = (d: Device) =>
  JSON.stringify({
    inspect: d.docs.inspect(),
    tree: lastTree(d),
    files: [...d.disk.files].sort(),
    banners: d.docs.banners,
  });

/**
 * The invariants at a quiescent point (ED1 round 4, P2):
 * - no two documents share a path in a device's tree, case folded;
 * - a bound document keeps a path only where the wanted placement puts it;
 * - a reconciliation run twice in a row changes nothing;
 * - with G the same everywhere, every node no device's own file touches has the same path on every
 *   device that sends it.
 */
async function check(seed: number, step: number, all: Device[]) {
  const where = `seed ${seed} step ${step}`;
  for (const d of all) {
    const tree = lastTree(d).map(fold);
    expect([where, d.id, new Set(tree).size]).toEqual([where, d.id, tree.length]);
    const { bound, placed } = d.docs.inspect();
    const at = new Map(placed);
    for (const [url, path] of bound)
      if (path !== "") expect([where, d.id, path, at.get(path)]).toEqual([where, d.id, path, url]);
    const before = snapshot(d);
    await d.docs.refresh();
    await d.docs.refresh();
    expect([where, d.id, snapshot(d)]).toEqual([where, d.id, before]);
  }
  const heads = new Set(all.map((d) => JSON.stringify(d.index.heads())));
  if (heads.size !== 1) return;
  // Nodes in a group where some device keeps a file of its own (a banner) may differ: ED-14.
  const touched = new Set(
    all.flatMap((d) => d.docs.banners.filter((x) => x.kind === "homonym").map((x) => fold(x.path))),
  );
  const plain = new Map(
    materialize(all[0]?.index.doc(), undefined).map((p) => [p.url, fold(p.plain)]),
  );
  const pathOf = all.map((d) => new Map([...d.disk.tree].map(([path, url]) => [url, path])));
  for (const [url] of pathOf[0] ?? []) {
    if (touched.has(plain.get(url) ?? "")) continue;
    const seen = pathOf.map((m) => m.get(url));
    if (seen.some((p) => p === undefined)) continue;
    expect([where, url, new Set(seen).size]).toEqual([where, url, 1]);
  }
}

/** A file document as a writer publishes it (K10): imported from its genesis, never `repo.create`. */
function genesisDoc(d: Device, path: string, text: string) {
  const g = fileGenesis(PROJECT, path, text);
  if (!Object.hasOwn(d.repo.handles, g.documentId))
    d.repo.import<FileDoc>(g.change, { docId: g.documentId });
  return g;
}

/** A writer's change to G (Byzantine: any name, any url, any parent). */
function byzantine(d: Device, random: () => number, step: number): void {
  const pick = <T>(xs: readonly T[]): T => xs[Math.floor(random() * xs.length)] as T;
  const hex = () =>
    Array.from({ length: 32 }, () => Math.floor(random() * 16).toString(16)).join("");
  const texts = Object.entries((d.index.doc() as IndexDoc | undefined)?.nodes ?? {}).filter(
    ([, n]) => (n as { type?: unknown }).type?.toString() === "text",
  );
  const r = random();
  if (r < 0.35 && texts.length > 1) {
    // Rename a node: a refused name, a homonym, a case-folded one.
    const [id] = pick(texts.slice(1));
    d.index.change((g) => {
      (g.nodes[id] as { name: unknown }).name = new A.ImmutableString(pick(names));
    });
  } else if (r < 0.55 && texts.length > 1) {
    // Repoint a node to a document nobody holds.
    const [id] = pick(texts.slice(1));
    d.index.change((g) => {
      (g.nodes[id] as { url: unknown }).url = new A.ImmutableString(
        fileGenesis(PROJECT, `r${step}.md`, `${step}`).url,
      );
    });
  } else if (r < 0.75) {
    // A chain of 40 folders, a text node at its end: a file document from its genesis (K10).
    const doc = genesisDoc(d, "deep.md", `deep ${step}\n`);
    d.index.change((g) => {
      let parent: string | null = null;
      for (let i = 0; i < 40; i++) {
        const id = hex();
        g.nodes[id] = {
          type: new A.ImmutableString("dir"),
          name: new A.ImmutableString("d"),
          parent: parent === null ? null : new A.ImmutableString(parent),
        };
        parent = id;
      }
      g.nodes[doc.nodeId] = {
        type: new A.ImmutableString("text"),
        name: new A.ImmutableString("deep.md"),
        parent: new A.ImmutableString(parent as string),
        url: new A.ImmutableString(doc.url),
      };
    });
  } else {
    // A homonym of a published path, case folded, for a document of its own.
    const name = pick(["F.md", "f.md", "G.CSV"]);
    const doc = genesisDoc(d, name, `${name} ${step}\n`);
    writeTextNode(d.index, PROJECT, name, doc.nodeId, doc.url, { peer: d.id, name: d.id });
  }
}

async function run(seed: number): Promise<void> {
  const random = rng(seed);
  let checks = 0;
  let asides = 0;
  const pick = <T>(xs: readonly T[]): T => xs[Math.floor(random() * xs.length)] as T;
  const net = new SimNet(seed);
  const { all } = await devices(net, ids);
  const link = () => {
    for (const [i, x] of ids.entries()) for (const y of ids.slice(i + 1)) net.link(x, y);
  };
  try {
    // Her own files, never adopted, on some devices.
    for (const d of all)
      for (const path of paths) if (random() < 0.5) d.disk.files.set(path, `${d.id} ${path}\n`);
    link();
    await quiet(net, all);
    for (let step = 0; step < 18; step++) {
      const d = pick(all);
      const r = random();
      if (r < 0.3) {
        const path = pick(paths);
        if (!d.disk.files.has(path)) continue;
        const view = await openFile(d, path);
        if (!view.handle || view.readOnly) continue;
        type(d, path, `<${d.id}${step}>`);
      } else if (r < 0.55) {
        byzantine(d, random, step);
      } else if (r < 0.65) {
        const told = d.docs.banners.find((x) => x.kind === "homonym" && !x.aside);
        if (told) {
          asides++;
          await d.docs.takeTheirs(told.path);
        }
      } else if (r < 0.72) {
        // This device's Go reads some name otherwise than the webview (another Unicode version).
        d.disk.refuseAsName.add(pick(["ok.md", "g.csv"]));
      } else if (r < 0.82) {
        const [x, y] = [pick(ids), pick(ids)];
        if (x !== y) net.partition(x, y);
      } else {
        link();
      }
      if (random() < 0.5) {
        await quiet(net, all);
        await check(seed, step, all);
        checks++;
      }
    }
    link();
    await quiet(net, all);
    await check(seed, 99, all);
    const kinds = all.flatMap((d) => d.docs.banners.map((x) => x.kind));
    process.stderr.write(
      `ED1 round 4 P2: seed ${seed}: ${checks} checks, banners ${JSON.stringify(kinds)}, refused ${all.map((d) => d.disk.refused)}, sides ${asides}\n`,
    );
  } finally {
    await shutdown(all);
  }
}

const SEEDS = [1, 2, 3, 4, 5, 6];

it("ED1 round 4 P2: three devices, Byzantine names, her own files, « Prendre la leur » and Go's refusals: one path per document, nothing kept outside the placement, idempotent reconciliation, the same tree for shared nodes", async () => {
  for (const seed of SEEDS) {
    process.stderr.write(`ED1 round 4 P2: seed ${seed}\n`);
    await run(seed);
  }
}, 240_000);
