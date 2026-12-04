// X04b HW-6 (docs/plans/2026-12-03-x04b-heading-watch.md): the heading correction, armed by the history's
// `attach`, on the real stack of own-actor.test.ts: a real EditorView with amSync, a real HistoryState, a
// real DocHandle, real Automerge; only the paint and the clock are held.
import { next as A } from "@automerge/automerge";
import { type DocHandle, Repo } from "@automerge/automerge-repo";
import { EditorView } from "@codemirror/view";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { amSync } from "../../editor/amSync";
import {
  ChangeIndex,
  deleteTargets,
  fixMessage,
  headingWatch,
  judgeHeadings,
} from "../../history/normalize";
import { type HDoc, parseAction } from "../../history/types";
import { t } from "../../i18n";
import { workspace } from "../../workspace/workspace.svelte";
import { history } from "./history.svelte";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: { Members: async () => [] },
}));

type History = typeof history;
const HistoryState = history.constructor as new () => History;

const BASE = "intro\n= Titre\ncorps\n";
const AT = 6;
const TEXT = ["text"];
/** The peer's actor: smaller than any actor a repo draws, so the peer's level is the one kept. */
const PEER = "00";

const frames: FrameRequestCallback[] = [];
async function paint(): Promise<void> {
  for (const cb of frames.splice(0)) cb(0);
  await vi.advanceTimersByTimeAsync(0);
}

/** What CodeMirror's DOM input path does for a typed character, at `at`. */
function typeKeyAt(view: EditorView, at: number, text: string): void {
  view.dispatch({ selection: { anchor: at } });
  const insert = () =>
    view.state.update({
      changes: { from: at, insert: text },
      selection: { anchor: at + text.length },
      userEvent: "input.type",
    });
  if (!view.state.facet(EditorView.inputHandler).some((h) => h(view, at, at, text, insert)))
    view.dispatch(insert());
}

const open: { history: History; view: EditorView }[] = [];

/** A device that received `doc`, with its editor and its history attached in the order asked. */
function rig(doc: A.Doc<HDoc>, historyFirst: boolean) {
  const handle = new Repo({}).import<HDoc>(A.save(doc));
  const h = new HistoryState();
  const mount = () =>
    new EditorView({
      parent: document.body,
      doc: handle.doc().text,
      extensions: [amSync({ handle: handle as DocHandle<{ text: string }>, path: ["text"] })],
    });
  let view: EditorView;
  if (historyFirst) {
    h.attach(handle);
    view = mount();
  } else {
    view = mount();
    h.attach(handle);
  }
  open.push({ history: h, view });
  return { handle, view, history: h };
}

const base = () =>
  new Repo({}).create<HDoc>({ text: BASE, meta: { versions: [], variants: [] } }).doc();
/** The peer's copy of `from` with the heading made level 3. */
const peerLevel3 = (from: A.Doc<HDoc>) =>
  A.change(A.clone(from, { actor: PEER }), (d) => A.splice(d, TEXT, AT, 0, "=="));

beforeEach(() => {
  vi.useFakeTimers();
  frames.length = 0;
  vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => frames.push(cb));
  vi.spyOn(Object.getPrototypeOf(workspace), "access", "get").mockReturnValue(undefined);
  vi.spyOn(Object.getPrototypeOf(workspace), "rightsKnown", "get").mockReturnValue(true);
  workspace.myId = "me";
  workspace.myName = "Alice";
});
afterEach(() => {
  for (const r of open.splice(0)) {
    r.history.detach();
    r.view.destroy();
  }
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe("X04b the history arms the heading correction (HW-6)", () => {
  it("X04b-T6 HW-6 an open history corrects a peer's concurrent level with a key waiting above, in both listener orders, corrects a document opened in conflict, and stops once detached", async () => {
    for (const historyFirst of [false, true]) {
      const b0 = base();
      // A peer's level arrives while this device's own level is in and a key waits above the heading.
      const r = rig(b0, historyFirst);
      r.handle.change((d) => A.splice(d, TEXT, AT, 0, "="));
      typeKeyAt(r.view, 2, "k");
      r.handle.update((d) => A.merge(d, peerLevel3(b0)));
      await paint();
      expect(r.handle.doc().text, `history first: ${historyFirst}`).toBe(
        "inktro\n=== Titre\ncorps\n",
      );
      expect(r.view.state.doc.toString()).toBe(r.handle.doc().text);

      // A document opened in conflict is corrected at attach.
      const mine = A.change(A.clone(b0, { actor: "ffff" }), (d) => A.splice(d, TEXT, AT, 0, "="));
      const conflicted = A.merge(mine, peerLevel3(b0));
      expect(conflicted.text, "precondition: in conflict").toBe("intro\n==== Titre\ncorps\n");
      const o = rig(conflicted, historyFirst);
      await paint();
      expect(o.handle.doc().text).toBe("intro\n=== Titre\ncorps\n");

      // Detached: nothing is corrected any more.
      const d = rig(b0, historyFirst);
      d.handle.change((x) => A.splice(x, TEXT, AT, 0, "="));
      d.history.detach();
      d.handle.update((x) => A.merge(x, peerLevel3(b0)));
      await paint();
      expect(d.handle.doc().text).toBe("intro\n==== Titre\ncorps\n");
    }
  });
  it("ED1 K review 7: a reader's open history writes no heading fix: a file opened in a merged conflict stays as merged", async () => {
    vi.spyOn(Object.getPrototypeOf(workspace), "access", "get").mockReturnValue("reader");
    expect(workspace.locked, "precondition: a reader is locked").toBe(true);
    const b0 = base();
    const mine = A.change(A.clone(b0, { actor: "ffff" }), (d) => A.splice(d, TEXT, AT, 0, "="));
    const conflicted = A.merge(mine, peerLevel3(b0));
    const r = rig(conflicted, true);
    await paint();
    expect(r.handle.doc().text).toBe("intro\n==== Titre\ncorps\n");
    expect(headingWatch.holders(r.handle as never)).toBe(0);
  });
  it("X04b-T11 HW-4 the fix entry names whose level was kept: this device's person as « your level », another by name, a label of another form as it is", () => {
    const r = rig(base(), false);
    const mine = A.getActorId(r.handle.doc());
    const title = (label: string) =>
      r.history.actionTitle({ action: { kind: "fix", label } } as unknown as Parameters<
        History["actionTitle"]
      >[0]);
    const label = (actor: string) =>
      parseAction(fixMessage({ targets: [], causes: [{ kept: { change: "c", actor }, lost: [] }] }))
        ?.label as string;
    expect(title(label(mine))).toBe(t("history.heading.fixed.mine"));
    expect(title(label(PEER))).toBe(t("history.heading.fixed", { name: t("history.someone") }));
    expect(title("Niveau de titre remis d'accord")).toBe("Niveau de titre remis d'accord");
  });
  it("X04b-T15 UX-X04b-2 the correction each device wrote is one entry of the history, made by Inkwell", async () => {
    const b0 = base();
    const r = rig(b0, false);
    r.history.useInline();
    r.handle.change((d) => A.splice(d, TEXT, AT, 0, "="));
    const mine = A.clone(r.handle.doc()); // a copy: the handle's own document moves on
    const peer = peerLevel3(b0);
    r.handle.update((d) => A.merge(d, peer)); // this device corrects
    // The peer corrects the same state on its side, then its correction arrives.
    const seen = A.merge(A.clone(peer, { actor: PEER }), mine);
    const f = judgeHeadings(seen, new ChangeIndex());
    if (!f) throw new Error("precondition: the peer sees the conflict");
    const fixedThere = A.change(seen, { message: fixMessage(f) }, (d) =>
      deleteTargets(d, f.targets),
    );
    r.handle.update((d) => A.merge(d, fixedThere));
    const fixes = A.getChangesMetaSince(r.handle.doc(), []).filter(
      (m) => parseAction(m.message)?.kind === "fix",
    );
    expect(fixes.map((m) => m.actor).sort(), "precondition: both devices wrote it").toEqual(
      [A.getActorId(r.handle.doc()), PEER].sort(),
    );
    await r.history.refresh();
    const entries = r.history.entries.filter((s) => s.action?.kind === "fix");
    expect(entries).toHaveLength(1);
    const entry = entries[0] as (typeof entries)[number];
    expect(r.history.authorOf(entry)).toMatchObject({ name: t("history.app"), mine: false });
    expect(r.history.filtered.shown.filter((s) => s.action?.kind === "fix")).toHaveLength(1);
  });
});
