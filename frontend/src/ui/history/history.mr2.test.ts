// MR2: merging a variant says at once that it is merging, and says how every way it ends
// (docs/plans/2026-12-19-mr2-merge-status.md §2, tests MR2-1..10).
import { next as A } from "@automerge/automerge";
import { type DocHandle, Repo } from "@automerge/automerge-repo";
import { flushSync } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import "../../extensions";
import type { HDoc, Variant } from "../../history/types";
import { fork } from "../../history/versions";
import { workspace } from "../../workspace/workspace.svelte";
import PanelSide from "../command/PanelSide.svelte";
import { loadSide } from "../command/panels.svelte";
import { cleanup, render } from "../testkit.svelte";
import { history } from "./history.svelte";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {
    Members: async () => [{ name: "Moi", role: "writer", self: true, devices: [{ peer: "me" }] }],
  },
}));

const MERGING = "Fusion de la variante…";
const MISSING = "Cette variante est introuvable pour l'instant.";
const ALREADY = "Cette variante est déjà fusionnée.";
const UNAVAILABLE = "La fusion n'est pas possible pour l'instant.";
const READONLY = /Vous pouvez lire et comparer, pas modifier/;

const live = vi.hoisted(() => ({ access: undefined as "reader" | undefined }));

/** A `repo.find` held until the test settles it. */
function held() {
  let resolve!: (h: DocHandle<HDoc>) => void;
  let reject!: (e: unknown) => void;
  const promise = new Promise<DocHandle<HDoc>>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

interface Opened {
  repo: Repo;
  main: DocHandle<HDoc>;
  variant: Variant;
  theirs: DocHandle<HDoc>;
}

/** A main document with one open variant that holds text of its own, attached to the history. */
async function opened(): Promise<Opened> {
  const repo = new Repo({});
  vi.spyOn(Object.getPrototypeOf(workspace), "repo", "get").mockReturnValue(repo);
  const main = repo.create<HDoc>({ text: "Commun.\n", meta: { versions: [], variants: [] } });
  const { variant, handle: theirs } = fork(repo, main, "procédure courte");
  theirs.change((d) => A.splice(d, ["text"], 8, 0, "Dans la variante.\n"));
  workspace.myId = "me";
  history.attach(main);
  history.useInline();
  await history.refresh();
  return { repo, main, variant, theirs };
}

const entry = (main: DocHandle<HDoc>, v: Variant) =>
  main.doc()?.meta?.variants?.find((x) => x.url === v.url);

beforeEach(() => {
  vi.spyOn(Object.getPrototypeOf(workspace), "access", "get").mockImplementation(() => {
    void workspace.rolesVersion;
    return live.access;
  });
  vi.spyOn(Object.getPrototypeOf(workspace), "rightsKnown", "get").mockReturnValue(true);
  live.access = undefined;
  history.notice = "";
  history.error = "";
});
afterEach(() => {
  vi.restoreAllMocks();
  history.detach();
  history.open = false;
  cleanup();
});

describe("merging a variant says what it does", () => {
  it("MR2-1 the notice and `merging` are set before repo.find settles", async () => {
    const { repo, variant } = await opened();
    const find = held();
    vi.spyOn(repo, "find").mockReturnValue(find.promise as never);
    const done = history.merge(variant);
    expect(history.merging).toBe(variant.url);
    expect(history.notice).toBe(MERGING);
    find.reject(new Error("gone"));
    await done;
  });

  it("MR2-2 a found variant is merged: its text in the main document, notice and `merging` cleared", async () => {
    const { repo, main, variant, theirs } = await opened();
    vi.spyOn(repo, "find").mockResolvedValue(theirs as never);
    await history.merge(variant);
    expect(main.doc()?.text).toContain("Dans la variante.");
    expect(entry(main, variant)?.state).toBe("merged");
    expect(history.notice).toBe("");
    expect(history.merging).toBe("");
  });

  it("MR2-3 a rejected find says the variant cannot be found, and clears `merging`", async () => {
    const { repo, main, variant } = await opened();
    vi.spyOn(repo, "find").mockRejectedValue(new Error("aborted"));
    await history.merge(variant);
    expect(history.notice).toBe(MISSING);
    expect(history.merging).toBe("");
    expect(entry(main, variant)?.state).toBe("open");
  });

  it("MR2-4 a second merge while one is pending starts no second find", async () => {
    const { repo, variant, theirs } = await opened();
    const find = held();
    const spy = vi.spyOn(repo, "find").mockReturnValue(find.promise as never);
    const first = history.merge(variant);
    const second = history.merge(variant);
    expect(spy).toHaveBeenCalledTimes(1);
    find.resolve(theirs);
    await Promise.all([first, second]);
    expect(spy).toHaveBeenCalledTimes(1);
    expect(history.merging).toBe("");
  });

  it("MR2-5 while pending, « Fusionner » and « Abandonner » are disabled and the status line says « Fusion… »", async () => {
    const { repo, main, variant, theirs } = await opened();
    history.open = true;
    await loadSide("end");
    const host = render(PanelSide, { side: "end" });
    history.selected = `b:${variant.url}`;
    flushSync();
    const button = (text: string) =>
      [...host.querySelectorAll("button")].find((b) => b.textContent?.trim() === text);
    expect(button("Fusionner")?.disabled).toBe(false);
    expect(button("Abandonner")?.disabled).toBe(false);
    const find = held();
    vi.spyOn(repo, "find").mockReturnValue(find.promise as never);
    const done = history.merge(variant);
    flushSync();
    expect(button("Fusionner")?.disabled).toBe(true);
    expect(button("Abandonner")?.disabled).toBe(true);
    expect(host.querySelector("[data-testid=history-notice][role=status]")?.textContent).toBe(
      MERGING,
    );
    // Abandoning is refused while a merge is pending, and the status stays.
    history.abandon(variant);
    expect(entry(main, variant)?.state).toBe("open");
    expect(history.notice).toBe(MERGING);
    find.resolve(theirs);
    await done;
  });

  it("MR2-6 merging a variant already merged says so, and clears `merging`", async () => {
    const { repo, main, variant, theirs } = await opened();
    vi.spyOn(repo, "find").mockResolvedValue(theirs as never);
    await history.merge(variant);
    expect(entry(main, variant)?.state).toBe("merged");
    const heads = A.getHeads(main.doc() as A.Doc<HDoc>);
    await history.merge(variant);
    expect(history.notice).toBe(ALREADY);
    expect(history.merging).toBe("");
    expect(A.getHeads(main.doc() as A.Doc<HDoc>), "nothing written").toEqual(heads);
  });

  it("MR2-7 the early exits say why: read-only starts no find; with no open document, merging is not possible", async () => {
    const { repo, variant } = await opened();
    const spy = vi.spyOn(repo, "find");
    live.access = "reader";
    workspace.rolesVersion++;
    expect(history.readOnly).toBe(true);
    await history.merge(variant);
    expect(history.notice).toMatch(READONLY);
    expect(history.merging).toBe("");
    live.access = undefined;
    workspace.rolesVersion++;
    history.detach();
    await history.merge(variant);
    expect(history.notice).toBe(UNAVAILABLE);
    expect(history.merging).toBe("");
    expect(spy).not.toHaveBeenCalled();
  });

  it("MR2-8 an unexpected error is reported, cleans up, and rejects; the next merge clears it", async () => {
    const { repo, main, variant, theirs } = await opened();
    const find = vi.spyOn(repo, "find").mockResolvedValue(theirs as never);
    const doc = vi.spyOn(theirs, "doc").mockImplementation(() => {
      throw new Error("boom");
    });
    await expect(history.merge(variant)).rejects.toThrow("boom");
    expect(history.merging).toBe("");
    expect(history.notice).toBe("");
    expect(history.error).toBe("boom");
    doc.mockRestore();
    const later = held();
    find.mockReturnValue(later.promise as never);
    const next = history.merge(variant);
    expect(history.error, "a new merge clears the alert").toBe("");
    later.resolve(theirs);
    await next;
    expect(history.error).toBe("");
    expect(entry(main, variant)?.state).toBe("merged");
  });

  it("MR2-9 a file switched while pending: `merging` cleared at once; the merge lands in its own document, the new view untouched", async () => {
    const { repo, main, variant, theirs } = await opened();
    const find = held();
    vi.spyOn(repo, "find").mockReturnValue(find.promise as never);
    const done = history.merge(variant);
    history.detach();
    expect(history.merging).toBe("");
    const other = repo.create<HDoc>({ text: "Autre.\n", meta: { versions: [], variants: [] } });
    history.attach(other);
    history.useInline();
    await history.refresh();
    history.notice = "kept";
    const error = history.error;
    find.resolve(theirs);
    await done;
    expect(main.doc()?.text).toContain("Dans la variante.");
    expect(entry(main, variant)?.state).toBe("merged");
    expect(other.doc()?.text).toBe("Autre.\n");
    expect(history.notice).toBe("kept");
    expect(history.error).toBe(error);
    expect(history.merging).toBe("");

    // A → B → A: a merge started back in A is not ended by the earlier merge's end.
    const second = fork(repo, main, "deuxième");
    const third = fork(repo, main, "troisième");
    history.detach();
    history.attach(main);
    const findA = held();
    const findB = held();
    vi.spyOn(repo, "find")
      .mockReturnValueOnce(findA.promise as never)
      .mockReturnValueOnce(findB.promise as never);
    const first = history.merge(second.variant);
    history.detach();
    history.attach(other);
    history.detach();
    history.attach(main);
    const next = history.merge(third.variant);
    expect(history.merging).toBe(third.variant.url);
    findA.resolve(second.handle);
    await first;
    expect(history.merging, "the later merge is still pending").toBe(third.variant.url);
    expect(history.notice).toBe(MERGING);
    findB.resolve(third.handle);
    await next;
    expect(history.merging).toBe("");
    expect(entry(main, third.variant)?.state).toBe("merged");
  });

  it("MR2-10 an analysis while pending keeps the « Fusion… » notice and `merging`", async () => {
    const { repo, variant, theirs } = await opened();
    const find = held();
    vi.spyOn(repo, "find").mockReturnValue(find.promise as never);
    const done = history.merge(variant);
    await history.refresh();
    expect(history.analysis).toBeDefined();
    expect(history.notice).toBe(MERGING);
    expect(history.merging).toBe(variant.url);
    find.resolve(theirs);
    await done;
  });
});
