// Independent review of the K items (ED1 §9), items 1 and 3: the per-file state of a follower
// (dirtiness, failed write, outside-edit question) has one owner, Followers, reactive, and leaves
// with the follower that raised it.
import { type DocHandle, Repo } from "@automerge/automerge-repo";
import { flushSync } from "svelte";
import { expect, it, vi } from "vitest";
import { watch } from "../i18n/testdata/watch.svelte";
import type { Notice } from "../store/externalSync";
import { Followers, type FollowOptions } from "../store/follow";
import { FakeDisk } from "./fakeDisk";

type Doc = { text: string };
const repo = new Repo({ isEphemeral: true });

function options(
  handle: DocHandle<Doc>,
  name: string,
  disk: FakeDisk,
  board: Map<string, Notice | null>,
  manual = false,
): FollowOptions {
  return {
    handle,
    name,
    storage: disk,
    policy: () => "ask",
    manual: () => manual,
    saveDelayMs: () => 0,
    known: manual ? handle.doc().text : undefined,
    onNotice: (notice) => board.set(name, notice),
    onDirty: () => {},
    onFailed: () => {},
  };
}

it("ED1 K review 1: a failed write and a typed change show as unsaved at once, read from the one reactive owner", async () => {
  const disk = new FakeDisk();
  const board = new Map<string, Notice | null>();
  const followers = new Followers();
  // Manual saving: typing makes main.typ dirty; the template reading it must re-render.
  const text = repo.create<Doc>({ text: "= T\n" });
  disk.files.set("main.typ", "= T\n");
  disk.records.set("main.typ", { recorded: "= T\n", point: undefined });
  followers.follow(options(text, "main.typ", disk, board, true));
  const dirty = watch(() => followers.dirty("main.typ"));
  flushSync();
  expect(dirty.value).toBe(false);
  text.change((d) => {
    d.text = "= T2\n";
  });
  flushSync();
  expect(dirty.value, "typing re-renders the unsaved dot").toBe(true);
  dirty.stop();
  // Automatic saving: the disk refuses the write (not owned: a disk full, no permission).
  const notes = repo.create<Doc>({ text: "n\n" });
  const failed = watch(() => followers.failed("notes.md") !== undefined);
  flushSync();
  expect(failed.value).toBe(false);
  const f = followers.follow(options(notes, "notes.md", disk, board));
  await f.projection.flush();
  flushSync();
  expect(failed.value, "a failed write re-renders the unsaved dot").toBe(true);
  // A later successful write takes it back.
  disk.records.set("notes.md", { recorded: "", point: undefined });
  disk.files.set("notes.md", "");
  await f.projection.flush(true);
  flushSync();
  expect(failed.value).toBe(false);
  failed.stop();
  followers.stop();
});

it("ED1 K review 3: an outside-edit question leaves with the follower that raised it, so the next follower of that path never answers it", async () => {
  const disk = new FakeDisk();
  const board = new Map<string, Notice | null>();
  const followers = new Followers();
  const ask = async (name: string, handle: DocHandle<Doc>) => {
    disk.files.set(name, handle.doc().text);
    disk.records.set(name, { recorded: handle.doc().text, point: undefined });
    const f = followers.follow(options(handle, name, disk, board));
    await f.projection.flush();
    disk.edit(name, "edited outside\n");
    followers.notify(name);
    await vi.waitFor(() => expect(board.get(name)?.kind).toBe("ask"));
    return f;
  };
  // Unfollowed (unplaced, or moved to another path): its question goes with it.
  const loser = await ask("notes.md", repo.create<Doc>({ text: "mine\n" }));
  followers.unfollow(loser);
  expect(board.get("notes.md") ?? null, "unplaced: its question is withdrawn").toBeNull();
  // Replaced at its path (ED-14: the winner takes the plain path): the loser's question does not
  // stay on the path, where answering it would act on the winner's sync.
  await ask("data.md", repo.create<Doc>({ text: "hers\n" }));
  followers.follow(options(repo.create<Doc>({ text: "winner\n" }), "data.md", disk, board));
  expect(board.get("data.md") ?? null, "replaced: its question is withdrawn").toBeNull();
  followers.stop();
});
