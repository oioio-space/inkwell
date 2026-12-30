// E2E3d (docs/plans/2026-12-03-e2e3d-own-actor.md): my own typing is never someone else's. The real stack,
// only time and the paint are held: a real EditorView with amSync, a real HistoryState, a real DocHandle,
// real Automerge. `requestAnimationFrame` is a queue the test releases (a typed key waits for it), and the
// clock is fake, so the race of one frame is exactly reproduced: the claim timer ends while a key waits.
import { next as A } from "@automerge/automerge";
import { type DocHandle, Repo } from "@automerge/automerge-repo";
import { EditorView } from "@codemirror/view";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { amSync, reconcileAnnotationType, typingWaits } from "../../editor/amSync";
import { changeMarks } from "../../history/gutter";
import { authorActor } from "../../history/log";
import { type HDoc, parseAction } from "../../history/types";
import { workspace } from "../../workspace/workspace.svelte";
import { PAINT_DEADLINE_MS } from "../afterPaint";
import { history } from "./history.svelte";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: { Members: async () => [] },
}));

/** The pause of history.svelte.ts (CLAIM_PAUSE_MS), restated: the rules OA-2 and C-3 are about this number. */
const PAUSE = 2_000;
/** A key typed just before the pause ends, the paint held, and when its deadline writes it: it waits as the pause ends. */
const TYPED = PAUSE - PAINT_DEADLINE_MS / 2;
const WRITTEN = TYPED + PAINT_DEADLINE_MS;

type History = typeof history;
const HistoryState = history.constructor as new () => History;

let t0 = 0;
const now = () => Date.now() - t0;
const at = (ms: number) => vi.advanceTimersByTimeAsync(ms - now());

/** The paint, held: what a typed key waits for. */
const frames: FrameRequestCallback[] = [];
/** The paint happens: the waiting keys are written (after the frame, one timer later). */
async function paint(): Promise<void> {
  for (const cb of frames.splice(0)) cb(now());
  await vi.advanceTimersByTimeAsync(0);
}

/** What CodeMirror's DOM input path does for a typed character (as amSync.test.ts). */
function typeKey(view: EditorView, text: string): void {
  const head = view.state.doc.length;
  view.dispatch({ selection: { anchor: head } });
  const insert = () =>
    view.state.update({
      changes: { from: head, insert: text },
      selection: { anchor: head + text.length },
      userEvent: "input.type",
    });
  if (!view.state.facet(EditorView.inputHandler).some((h) => h(view, head, head, text, insert)))
    view.dispatch(insert());
}

interface Rig {
  handle: DocHandle<HDoc>;
  view: EditorView;
  history: History;
  /** The actor of this device. */
  actor: string;
  /** When each claim of this device was written, in ms since the start of the test. */
  claims: number[];
  /** Every change of this device (its actor or an actor derived from it), in order of writing. */
  written: { at: number; actor: string; claim: boolean }[];
  /** The actors of the changes the device received with the document (its creator's). */
  received: ReadonlySet<string>;
  /** The actors of the changes written since the device received the document, as Automerge wrote them. */
  actors(): Set<string>;
}

const open: Rig[] = [];

/** A device that received the document, with its editor and its history; `historyFirst`: the history attaches before the editor. */
function rig(historyFirst = false): Rig {
  const first = new Repo({}).create<HDoc>({ text: "", meta: { versions: [], variants: [] } });
  const handle = new Repo({}).import<HDoc>(A.save(first.doc()));
  const actor = A.getActorId(handle.doc());
  const received = new Set(A.getChangesMetaSince(handle.doc(), []).map((m) => m.actor));
  const h = new HistoryState();
  const mountView = () =>
    new EditorView({
      parent: document.body,
      doc: handle.doc().text,
      extensions: [amSync({ handle: handle as DocHandle<{ text: string }>, path: ["text"] })],
    });
  let view: EditorView;
  if (historyFirst) {
    h.attach(handle);
    view = mountView();
  } else {
    view = mountView();
    h.attach(handle);
  }
  h.useInline();
  const r: Rig = {
    handle,
    view,
    history: h,
    actor,
    received,
    claims: [],
    written: [],
    actors: () =>
      new Set(
        A.getChangesMetaSince(handle.doc(), [])
          .map((m) => m.actor)
          .filter((a) => !received.has(a)),
      ),
  };
  handle.on("change", ({ patchInfo }) => {
    for (const m of A.getChangesMetaSince(patchInfo.after, A.getHeads(patchInfo.before))) {
      if (authorActor(m.actor) !== actor) continue;
      const claim = parseAction(m.message)?.kind === "claim";
      r.written.push({ at: now(), actor: m.actor, claim });
      if (claim) r.claims.push(now());
    }
  });
  open.push(r);
  return r;
}

/** The key is typed and the paint happens: it is in the document. */
async function typeAndPaint(r: Rig, text: string): Promise<void> {
  typeKey(r.view, text);
  await paint();
}

/** The changes of the document that are not claims, and the claims, in causal order. */
function changesOf(r: Rig) {
  const metas = A.getChangesMetaSince(r.handle.doc(), []);
  const claims = metas.filter((m) => parseAction(m.message)?.kind === "claim");
  const keys = metas.filter((m) => parseAction(m.message)?.kind !== "claim");
  return { metas, claims, keys };
}

function close(): void {
  for (const r of open.splice(0)) {
    r.history.detach();
    r.view.destroy();
  }
}

beforeEach(() => {
  vi.useFakeTimers();
  t0 = Date.now();
  frames.length = 0;
  vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => frames.push(cb));
  vi.spyOn(Object.getPrototypeOf(workspace), "access", "get").mockReturnValue(undefined);
  vi.spyOn(Object.getPrototypeOf(workspace), "rightsKnown", "get").mockReturnValue(true);
  workspace.myId = "me";
  workspace.myName = "Alice";
});
afterEach(() => {
  close();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe("E2E3d my own typing is never someone else's (OA-1..OA-3)", () => {
  it("E2E3d-R1 the pause ends while a key waits: no isolated actor, the claim lands a pause after the key's write, the typing is mine and named", async () => {
    const r = rig();
    await typeAndPaint(r, "a"); // t = 0: arms the pause
    await at(TYPED);
    typeKey(r.view, "b"); // waits for the paint, which is held
    await at(PAUSE + 1); // the pause has ended, the key's deadline has not
    expect(r.handle.doc().text, "precondition: the key is not in the document").toBe("a");
    expect(r.view.state.doc.toString()).toBe("ab");
    await at(WRITTEN); // the key's deadline
    expect(r.handle.doc().text).toBe("ab");
    expect(r.actors(), "no actor but this device's").toEqual(new Set([r.actor]));
    await at(WRITTEN + PAUSE - 1);
    expect(r.claims, "no claim before a pause after the key's write").toEqual([]);
    await at(WRITTEN + PAUSE);
    expect(r.claims, "the claim lands a pause after the key's write").toEqual([WRITTEN + PAUSE]);
    await at(now() + 1_000); // the history follows
    const a = r.history.analysis;
    expect(a).toBeDefined();
    if (!a) return;
    expect(a.sessions.filter((s) => !r.received.has(s.actor) && !s.claimOnly)).toHaveLength(1);
    for (const s of a.sessions.filter((x) => !r.received.has(x.actor))) {
      expect(r.history.author(s.actor)).toMatchObject({ mine: true, name: "Alice", known: true });
    }
    expect(
      changeMarks(r.handle.doc() as A.Doc<{ text: string }>, a.blame, 0, r.history.author),
    ).toEqual([]);
  });

  it("E2E3d-T2 OA-2 nothing is written when the pause ends while a key waits or a rebase is in flight; the claim lands CLAIM_PAUSE_MS after the key's write", async () => {
    const r = rig();
    await typeAndPaint(r, "a"); // t = 0
    await at(TYPED);
    typeKey(r.view, "b");
    const heads = A.getHeads(r.handle.doc());
    await at(PAUSE);
    expect(typingWaits(r.handle), "precondition: the key waits").toBe(true);
    expect(A.getHeads(r.handle.doc()), "nothing written when the pause ends").toEqual(heads);
    expect(r.claims).toEqual([]);
    await at(WRITTEN); // the key's deadline writes it
    expect(r.handle.doc().text).toBe("ab");
    await at(WRITTEN + PAUSE - 1);
    expect(r.claims).toEqual([]);
    await at(WRITTEN + PAUSE);
    expect(r.claims, "the claim lands a pause after the key's write").toEqual([WRITTEN + PAUSE]);
    expect(r.actors()).toEqual(new Set([r.actor]));

    // A rebase in flight is typing too: a peer's change while a key waits, read from a change
    // listener before the handle runs the write.
    close();
    const p = rig();
    await typeAndPaint(p, "a");
    typeKey(p.view, "b");
    const seen: boolean[] = [];
    p.handle.on("change", () => seen.push(typingWaits(p.handle)));
    const peer = A.change(A.merge(A.init<HDoc>(), p.handle.doc()), (d) =>
      A.splice(d, ["text"], 0, 0, ">"),
    );
    p.handle.update((d) => A.merge(d, peer));
    expect(seen[0], "typing waits while the rebase is in flight").toBe(true);
    expect(typingWaits(p.handle), "and no longer once it is written").toBe(false);
    expect(p.handle.doc().text).toBe(">ab");
  });

  it("E2E3d-T2b OA-2 a waiting key that cannot be written still leaves the owed claim written a pause later", async () => {
    const errors = vi.spyOn(console, "error").mockImplementation(() => {});
    const r = rig();
    await typeAndPaint(r, "a"); // t = 0: a claim is owed
    await at(500);
    // The editor ahead of the document by text the document never had: the key lands past its end.
    r.view.dispatch({
      changes: { from: 1, insert: "zz" },
      annotations: reconcileAnnotationType.of({}),
    });
    await at(TYPED);
    typeKey(r.view, "d");
    const written = r.written.length;
    await at(PAUSE);
    expect(typingWaits(r.handle), "precondition: the key waits when the pause ends").toBe(true);
    expect(r.claims).toEqual([]);
    await at(WRITTEN); // the key's deadline: it cannot be written
    expect(errors, "precondition: the key could not be written").toHaveBeenCalled();
    expect(typingWaits(r.handle)).toBe(false);
    expect(r.written.length).toBe(written);
    await at(2 * PAUSE - 1);
    expect(r.claims).toEqual([]);
    await at(2 * PAUSE);
    expect(r.claims, "the owed claim lands a pause after the first one ended").toEqual([2 * PAUSE]);
  });

  it("TY1-T5 TY1-5 a key in a window that stops painting is claimed a pause after the deadline", async () => {
    const r = rig();
    typeKey(r.view, "a"); // t = 0; the paint never comes
    await at(PAINT_DEADLINE_MS - 1);
    expect(frames.length, "precondition: a frame is held").toBeGreaterThan(0);
    expect(r.handle.doc().text, "precondition: the key is not in the document").toBe("");
    await at(PAINT_DEADLINE_MS + PAUSE - 1);
    expect(r.claims).toEqual([]);
    await at(PAINT_DEADLINE_MS + PAUSE);
    expect(r.claims).toEqual([PAINT_DEADLINE_MS + PAUSE]);
  });

  describe("E2E3d-T3", () => {
    type Leave = "pagehide" | "detach" | "rename";
    async function leaving(how: Leave, historyFirst: boolean): Promise<void> {
      workspace.myName = "Alice";
      const r = rig(historyFirst);
      await typeAndPaint(r, "a"); // t = 0: a claim is owed
      if (how === "rename") {
        await at(PAUSE); // the claim is written: only a claim already made is brought up to date
        expect(r.claims).toEqual([PAUSE]);
        await at(PAUSE + 1_000); // a new claim stamps a new time: written at the same millisecond it would be no change
        workspace.myName = "Bob";
      } else await at(500);
      typeKey(r.view, "b"); // waits for the paint, which is held
      expect(r.handle.doc().text, "precondition: the key is not in the document").toBe("a");
      if (how === "pagehide") window.dispatchEvent(new Event("pagehide"));
      else if (how === "detach") r.history.detach();
      else r.history.renamed();
      const { claims, keys } = changesOf(r);
      expect(r.handle.doc().text).toBe("ab");
      expect(r.actors(), `${how}: no isolated actor`).toEqual(new Set([r.actor]));
      const claim = claims.at(-1);
      const key = keys.at(-1);
      expect(claim?.deps.includes(key?.hash ?? ""), `${how}: the claim's deps reach the key`).toBe(
        true,
      );
    }

    it("E2E3d-T3 OA-3 leaving the page, leaving the document or renaming with a key waiting writes the key first, then the claim, whatever the listener order", async () => {
      for (const historyFirst of [false, true]) {
        for (const how of ["pagehide", "detach", "rename"] as const) {
          await leaving(how, historyFirst);
          close();
          frames.length = 0;
          t0 = Date.now();
        }
      }
    });
  });

  it("E2E3d-T7 OA-1 C-1 an isolated change this device writes re-arms the claim pause", async () => {
    const r = rig();
    const edit = (text: string) => (d: HDoc) => A.splice(d, ["text"], 0, 0, text);
    r.handle.update((doc) => A.changeAt(doc, A.getHeads(doc), edit("a")).newDoc); // t = 0
    const stale = A.getHeads(r.handle.doc());
    r.handle.update((doc) => A.changeAt(doc, A.getHeads(doc), edit("b")).newDoc); // not in `stale`
    await at(1_000);
    // Robustness case, not reached by the app today: the app writes as of past heads with writeAt,
    // on a clone (ES1). The library's changeAt in place leaves `before` stale and the event also
    // reports this device's own latest change, so a raw actor comparison re-arms there by accident
    // (see the next test). On a copy the event says what Automerge wrote and nothing else: M4 guards
    // that path, should a write ever reach the history this way.
    r.handle.update((doc) => A.changeAt(A.clone(doc, { actor: r.actor }), stale, edit("c")).newDoc);
    const at1000 = r.written.filter((w) => w.at === 1_000);
    expect(at1000, "precondition: the event holds the isolated change alone").toHaveLength(1);
    expect(at1000[0]?.actor).toBe(`13b22309${"01"}${r.actor}`);
    await at(1_000 + PAUSE - 1);
    expect(
      r.claims,
      "the isolated change re-armed the pause: not claimed at the first one's",
    ).toEqual([]);
    await at(1_000 + PAUSE);
    expect(r.claims).toEqual([1_000 + PAUSE]);
  });

  it("E2E3d-T7b OA-1 C-1 an isolated change written in place by the library's changeAt re-arms the pause", async () => {
    const r = rig();
    const edit = (text: string) => (d: HDoc) => A.splice(d, ["text"], 0, 0, text);
    r.handle.update((doc) => A.changeAt(doc, A.getHeads(doc), edit("a")).newDoc); // t = 0
    const stale = A.getHeads(r.handle.doc());
    r.handle.update((doc) => A.changeAt(doc, A.getHeads(doc), edit("b")).newDoc);
    await at(1_000);
    r.handle.update((doc) => A.changeAt(doc, stale, edit("c")).newDoc);
    expect(
      [...r.actors()].some((a) => a === `13b22309${"01"}${r.actor}`),
      "precondition: the change is isolated",
    ).toBe(true);
    await at(1_000 + PAUSE - 1);
    expect(r.claims).toEqual([]);
    await at(1_000 + PAUSE);
    expect(r.claims, "the claim lands CLAIM_PAUSE_MS after that change").toEqual([1_000 + PAUSE]);
  });
});
