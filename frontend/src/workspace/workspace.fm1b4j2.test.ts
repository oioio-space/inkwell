// FM1b4j-A4c (spec §9.5 PF-2, PF-3): what resolves a node (nodeOf, pathOfNode, so `file.node` and the people list's
// places) is recomputed when FileDocs reports a change (a file bound or placed after the view opened). FileDocs
// reports through `onChange`, which ends in the workspace's `#refreshFiles`; here the same call is made by opening a
// file, and the e2e test e2e/fm1b4j2-place.spec.ts drives a real bind through two instances.
import { Repo } from "@automerge/automerge-repo";
import { flushSync } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import { watch } from "../i18n/testdata/watch.svelte";
import { workspace } from "./workspace.svelte";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
  PreviewService: {},
}));

afterEach(() => {
  workspace.handle = undefined;
  workspace.files = [];
});

it("FM1b4j-A4c nodeOf and pathOfNode follow what FileDocs reports: a change after the view opened reaches what reads them", async () => {
  const repo = new Repo({ isEphemeral: true });
  workspace.handle = repo.create<{ text: string }>({ text: "= Root\n" });
  workspace.files = [{ path: "pic.png", size: 1, main: false }];
  const node = watch(() => workspace.nodeOf("pic.png"));
  const place = watch(() => workspace.pathOfNode("f".repeat(32)));
  flushSync();
  const before = [node.runs, place.runs];
  await workspace.openFile("pic.png"); // ends in #refreshFiles, as FileDocs' onChange does after a bind
  await vi.waitFor(() => {
    expect(node.runs).toBeGreaterThan(before[0] as number);
    expect(place.runs).toBeGreaterThan(before[1] as number);
  });
  node.stop();
  place.stop();
});
