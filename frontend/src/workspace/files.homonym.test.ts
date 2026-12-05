// @vitest-environment node
import { next as A } from "@automerge/automerge";
import { afterEach, expect, it } from "vitest";
import { fileGenesis } from "../store/genesis";
import {
  type Device,
  nodesOf,
  openFile,
  PROJECT,
  project,
  publish,
  quiet,
  shutdownLive,
  type,
  until,
} from "./ed1kit";

afterEach(shutdownLive);

it("ED1-T13 ED-14 her own file keeps the plain path; the winning node is suffixed with the id's hex only; the banner is raised", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  // Bob's own file at the same path (never adopted) keeps the path on his device.
  b.disk.files.set("notes.md", "bob\n");
  const ga = await publish(net, all, a, "notes.md", "alice\n");
  const gb = fileGenesis(PROJECT, "notes.md", "bob\n");
  // The title is frozen in gates/ED1.toml; since the second review the suffix is the id's hex
  // alone, never a member's name (ADR 0023, ED-14: the member list is each device's own view).
  const tag = (g: typeof ga) => `notes (${g.nodeId.slice(0, 6)}).md`;
  await until(net, all, () => b.disk.files.get(tag(ga)), "!alice\n");
  expect(b.disk.files.get("notes.md")).toBe("bob\n");
  expect(b.docs.banners).toContainEqual({
    kind: "homonym",
    path: "notes.md",
    theirs: tag(ga),
  });
  // Bob publishes his: each device keeps its own at the plain path and the other suffixed.
  await openFile(b, "notes.md");
  type(b, "notes.md", "?");
  const winner = ga.nodeId < gb.nodeId ? a : b;
  const loser = winner === a ? b : a;
  const [wg, lg] = winner === a ? [ga, gb] : [gb, ga];
  await until(
    net,
    all,
    () => [loser.disk.files.get("notes.md"), winner.disk.files.get("notes.md")],
    [loser === a ? "!alice\n" : "?bob\n", winner === a ? "!alice\n" : "?bob\n"],
  );
  expect(loser.disk.files.get(tag(wg))).toBe(winner === a ? "!alice\n" : "?bob\n");
  expect(winner.disk.files.get(tag(lg))).toBe(loser === a ? "!alice\n" : "?bob\n");
  expect(loser.docs.banners.some((x) => x.kind === "homonym" && x.path === "notes.md")).toBe(true);
});

it("ED1-T14 ED-14 « Prendre la leur » swaps both files under the hash check; no byte lost", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  b.disk.files.set("notes.md", "bob\n");
  const ga = await publish(net, all, a, "notes.md", "alice\n");
  const gb = await publish(net, all, b, "notes.md", "bob\n");
  const winner = ga.nodeId < gb.nodeId ? a : b;
  const loser = winner === a ? b : a;
  const [wg, lg] = winner === a ? [ga, gb] : [gb, ga];
  const [wText, lText] = winner === a ? ["!alice\n", "!bob\n"] : ["!bob\n", "!alice\n"];
  const theirs = `notes (${wg.nodeId.slice(0, 6)}).md`;
  const hers = `notes (${lg.nodeId.slice(0, 6)}).md`;
  await until(net, all, () => loser.disk.files.get(theirs), wText);
  // An outside edit of her file makes the swap wait: nothing moves.
  loser.disk.edit("notes.md", `${lText}edited\n`);
  await loser.docs.takeTheirs("notes.md");
  expect(loser.disk.files.get("notes.md")).toBe(`${lText}edited\n`);
  expect(loser.disk.files.get(theirs)).toBe(wText);
  expect(loser.docs.banners.some((x) => x.kind === "homonym")).toBe(true);
  // Once merged, asked again, the swap goes through: the winner at the plain path, hers at her suffix.
  loser.docs.notify("notes.md");
  await until(net, all, () => loser.disk.files.get("notes.md"), `${lText}edited\n`);
  await until(net, all, () => loser.docs.handleAt("notes.md")?.doc()?.text, `${lText}edited\n`);
  await loser.docs.takeTheirs("notes.md");
  await until(net, all, () => loser.disk.files.get(hers), `${lText}edited\n`);
  await until(net, all, () => loser.disk.files.get("notes.md"), wText);
  const texts = [...loser.disk.files.values()];
  expect(texts).toContain(wText);
  expect(texts).toContain(`${lText}edited\n`);
});

it("ED1-T14b ED-14 « Prendre la leur » on her open never-adopted file: her file moved aside, her editor shows the shared version at the path, a keystroke after the move publishes nothing", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  b.disk.files.set("notes.md", "bob\n");
  const ga = await publish(net, all, a, "notes.md", "alice\n");
  const mine = await openFile(b, "notes.md");
  await until(net, all, () => b.docs.banners.some((x) => x.kind === "homonym"), true);
  await b.docs.takeTheirs("notes.md");
  await quiet(net, all);
  expect(b.disk.files.get("notes (ma version).md")).toBe("bob\n");
  expect(b.disk.files.get("notes.md")).toBe("!alice\n");
  const view = await openFile(b, "notes.md");
  expect(view.handle?.documentId).toBe(ga.documentId);
  // A keystroke into the moved file's old view publishes nothing.
  const claims = b.disk.log.filter(([op]) => op === "claim").length;
  // Its document left the repo with the view; a keystroke that still reached it changes nothing shared.
  if (mine.handle?.isReady()) mine.handle.change((d) => A.splice(d, ["text"], 0, 0, "late"));
  await quiet(net, all);
  expect(b.disk.log.filter(([op]) => op === "claim").length).toBe(claims);
  expect(nodesOf(a)).toBe(1);
  expect(nodesOf(b)).toBe(1);
});

it("ED1-T15 ED-15 her unchanged file with a published genesis is adopted in place, never suffixed", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  b.disk.files.set("data.csv", "1,2\n");
  const g = await publish(net, all, a, "data.csv", "1,2\n");
  await until(net, all, () => b.disk.files.get("data.csv"), "!1,2\n");
  expect([...b.disk.files.keys()]).toEqual(["data.csv"]);
  expect(b.docs.banners).toEqual([]);
  expect(b.docs.handleAt("data.csv")?.documentId).toBe(g.documentId);
  expect(nodesOf(b)).toBe(1);
});
