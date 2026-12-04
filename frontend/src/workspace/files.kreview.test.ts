// Independent review of the K items (ED1 §9): what FileDocs owns, on the real Repo.
import { afterEach, expect, it } from "vitest";
import { fileGenesis } from "../store/genesis";
import { type Device, PROJECT, project, publish, quiet, shutdownLive, until } from "./ed1kit";

afterEach(shutdownLive);

it("ED1 K review 5: a document never bound (not a file document) is not reconciled again at each of its edits", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  net.partition("a", "b");
  await publish(net, all, a, "bad.md", "z");
  const bad = a.docs.handleAt("bad.md");
  bad?.change((d) => {
    (d as unknown as { text: unknown }).text = [1, 2];
  });
  await quiet(net, all);
  net.link("a", "b");
  await until(
    net,
    all,
    () => b.docs.banners.some((x) => x.kind === "invalid" && x.path === "bad.md"),
    true,
  );
  await quiet(net, all);
  const trees = () => b.disk.log.filter(([op]) => op === "tree").length;
  const before = trees();
  // Alice keeps editing the document, still not `{text: string}`: Bob has nothing to redo.
  for (let i = 0; i < 5; i++) {
    bad?.change((d) => {
      (d as unknown as { text: number[] }).text.push(i);
    });
    await quiet(net, all);
  }
  expect(trees() - before, "reconciliations Bob ran for edits of a refused document").toBe(0);
  // Once it is a file document again, it is bound: the listener still notices that.
  bad?.change((d) => {
    (d as unknown as { text: unknown }).text = "fixed\n";
  });
  await until(net, all, () => b.disk.files.get("bad.md"), "fixed\n");
});

it("ED1 K review 8: a variant list naming the predictable genesis id of a future file, the root's or a file's, never keeps that file from being projected", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  await publish(net, all, a, "notes.md", "n\n");
  // A writer lists, before anyone publishes them, the genesis ids of two future files: one as a
  // variant of the root, one as a variant of notes.md.
  const early = fileGenesis(PROJECT, "early.md", "soon\n");
  const later = fileGenesis(PROJECT, "later.md", "later\n");
  for (const d of all) d.set.refresh({ meta: { variants: [{ url: early.url }] } });
  a.docs.handleAt("notes.md")?.change((d) => {
    const doc = d as { meta?: { variants?: { url: string }[] } };
    doc.meta ??= {};
    doc.meta.variants = [{ url: later.url }];
  });
  await quiet(net, all);
  for (const d of all) expect(d.set.isBase(later.documentId), "precondition: listed").toBe(true);
  // Those files are published: G names each under the node id derived from its document.
  await publish(net, all, a, "early.md", "soon\n");
  await publish(net, all, a, "later.md", "later\n");
  await until(net, all, () => [b.disk.files.get("early.md"), b.disk.files.get("later.md")], [
    "!soon\n",
    "!later\n",
  ]);
  for (const d of all) expect(d.docs.isFileDocument(later.documentId)).toBe(true);
});
