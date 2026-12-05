// @vitest-environment node
import { expect, it } from "vitest";
import { rng, SimNet } from "../net/simnet";
import { admittedUrls } from "../store/fileIndex";
import { type Device, devices, openFile, shutdown, type, until } from "./ed1kit";

const ids = ["a", "b", "c"];
const paths = ["f.md", "g.csv"];
const inits = ["one\n", "two\n"];

async function quiet(net: SimNet, all: Device[]) {
  for (let i = 0; i < 4; i++) {
    await net.settle();
    await Promise.all(all.map((d) => d.docs.settled()));
  }
}

/**
 * One run of the FileDocs model (docs/protocol/tla/FileDocs.tla) on three real repos over simnet:
 * random adoption (open, then a first change), edits, outside edits, partitions and re-links. At the
 * end, with every link up: G and every published document converge on every device, every bound
 * path holds its document's text, no typed or merged piece is lost, no document is duplicated.
 */
async function run(seed: number): Promise<void> {
  const random = rng(seed);
  const pick = <T>(xs: readonly T[]): T => xs[Math.floor(random() * xs.length)] as T;
  const net = new SimNet(seed);
  const { all } = await devices(net, ids);
  try {
    for (const d of all)
      for (const path of paths) if (random() < 0.6) d.disk.files.set(path, pick(inits));
    for (const [i, x] of ids.entries()) for (const y of ids.slice(i + 1)) net.link(x, y);
    await quiet(net, all);
    const typed: string[] = [];
    const outside: string[] = [];
    for (let step = 0; step < 24; step++) {
      const d = pick(all);
      const path = pick(paths);
      const token = `<${d.id}${step}>`;
      const r = random();
      if (r < 0.45) {
        if (!d.disk.files.has(path)) continue;
        const view = await openFile(d, path);
        if (!view.handle) continue;
        type(d, path, token);
        typed.push(token);
      } else if (r < 0.65) {
        const bound = d.docs.paths.filter((p) => p === path);
        if (bound.length === 0) continue;
        await d.docs.settled();
        const text = d.disk.files.get(path);
        if (text === undefined) continue;
        d.disk.edit(path, `${text}${token}\n`);
        d.docs.notify(path);
        outside.push(token);
      } else if (r < 0.8) {
        const [x, y] = [pick(ids), pick(ids)];
        if (x !== y) net.partition(x, y);
      } else {
        for (const [i, x] of ids.entries()) for (const y of ids.slice(i + 1)) net.link(x, y);
      }
      if (random() < 0.5) await quiet(net, all);
    }
    for (const [i, x] of ids.entries()) for (const y of ids.slice(i + 1)) net.link(x, y);
    await until(
      net,
      all,
      () => {
        const g = all.map((d) => JSON.stringify(d.index.heads()));
        const urls = admittedUrls(all[0]?.index.doc(), undefined);
        const texts = urls.map((u) =>
          all.map((d) => d.repo.handles[u.slice(10) as never]?.doc()?.text),
        );
        const disks = all.flatMap((d) =>
          d.docs.paths
            .filter((p) => d.disk.files.get(p) !== d.docs.handleAt(p)?.doc()?.text)
            .map(
              (p) =>
                `${seed} ${d.id} ${p}: disk ${JSON.stringify(d.disk.files.get(p))}, doc ${JSON.stringify(d.docs.handleAt(p)?.doc()?.text)}, log ${JSON.stringify(d.disk.log.slice(-6))}`,
            ),
        );
        return {
          g: new Set(g).size,
          docs: texts.every((t) => new Set(t).size === 1),
          disks,
        };
      },
      { g: 1, docs: true, disks: [] as string[] },
    );
    // No piece typed into a published document, nor merged from a disk, is lost.
    const published = admittedUrls(all[0]?.index.doc(), undefined)
      .map((u) => all[0]?.repo.handles[u.slice(10) as never]?.doc()?.text ?? "")
      .join("");
    const local = all.flatMap((d) =>
      paths.map((p) => d.docs.handleAt(p)?.doc()?.text ?? d.disk.files.get(p) ?? ""),
    );
    for (const token of [...typed, ...outside])
      expect(published.includes(token) || local.some((t) => t.includes(token))).toBe(true);
    // One document per (path, content): never a text duplicated inside a document.
    for (const t of published.split("\n")) expect(t.split(/one|two/).length).toBeLessThanOrEqual(2);
  } finally {
    await shutdown(all);
  }
}

it("ED1-P1 ED-1..ED-8 three repos over simnet, random adopt, edit, sync and disk-edit steps, ten seeds: the FileDocs invariants hold and all converge", async () => {
  for (let seed = 1; seed <= 10; seed++) await run(seed);
}, 120_000);
