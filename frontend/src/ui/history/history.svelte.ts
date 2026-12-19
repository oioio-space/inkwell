import { next as A } from "@automerge/automerge";
import type {
  AutomergeUrl,
  DocHandle,
  DocHandleChangePayload,
  Repo,
} from "@automerge/automerge-repo";
import { Session as Backend } from "../../../bindings/github.com/oioio-space/inkwell/internal/app/index";
import { flushTyped, typingWaits } from "../../editor/amSync";
import {
  type Analysis,
  type Analyzer,
  inlineAnalyzer,
  type WorkerLike,
  workerAnalyzer,
} from "../../history/analysis";
import { type Filters, filterSessions, NO_FILTER } from "../../history/filters";
import { buildGraph, type Row } from "../../history/graph";
import { sinceHeads } from "../../history/gutter";
import {
  authorActor,
  type DeviceClaim,
  oneEntryPerFix,
  type Session,
  textAt,
} from "../../history/log";
import { fixCause, headingWatch } from "../../history/normalize";
import {
  type Author,
  authorBook,
  claimActor,
  type Directory,
  sessionAuthor,
} from "../../history/people";
import type { HDoc, Heads, Variant, Version } from "../../history/types";
import {
  abandonVariant,
  fork,
  type Merged,
  mergeVariant,
  nameVersion,
  previewUndo,
  type Reverted,
  reopenVariant,
  revertTo,
  TooBig,
  undoChange,
  undoRevert,
  whatChanged,
} from "../../history/versions";
import { t } from "../../i18n";
import { documentOf } from "../../net/scope";
import { textOf } from "../../store/genesis";
import { tooBigToEdit } from "../../store/limits";
import type { Skip } from "../../store/merge";
import { settings } from "../../store/settings.svelte";
import {
  lastVisit,
  type Mine,
  mineFrom,
  mineOf,
  rememberActor,
  saveVisit,
} from "../../store/visit";
import { observeClaims } from "../../workspace/observe";
import { workspace } from "../../workspace/workspace.svelte";
import { PANEL, selectPanel } from "../command/panelSelection.svelte";

/**
 * Whether a variant's address is one admission can admit, the one rule (DU-2, spec §9.2.4; D5): the history lists, and
 * fetches, nothing the admitted set never admits.
 */
const listable = (variant: { url?: unknown }): boolean => documentOf(variant.url) !== undefined;

export type ColorBy = "type" | "person";

/** What the differences window shows: two texts, and the history that explains them. */
export interface DiffRequest {
  title: string;
  /** The older text and the newer one. */
  before: string;
  after: string;
  /** The entry being looked at, when it is one entry (its author is every stretch's author). */
  session?: Session;
  /** Who wrote the stretches: the document's own history (compared with now), or nobody. */
  attributed: boolean;
  /** The moment the text is compared with, for « Revenir » and « Annuler ». */
  revert?: { heads: Heads; label: string };
  undo?: { session: Session };
}

/** A change waiting for a yes: shown with its result first (the preview). */
export interface ApplyRequest {
  kind: "revert" | "undo";
  title: string;
  /** The text now and the text it would become. */
  before: string;
  after: string;
  confirm: () => void;
}

/** The rows a person can pick, with whatever they carry. */
export type RowKey = string;

/** Height of one row of the history list (the list is virtual). */
export const ROW_HEIGHT = 64;

/**
 * The listbox keyboard of the history's lists (the text entries, a binary file's versions): ↓ and ↑ give the row after
 * or before the one at `at` (the first when none is selected, -1), clamped to the list, and take the key; any other
 * key gives undefined and is left alone.
 */
export function arrowStep<T>(e: KeyboardEvent, rows: readonly T[], at: number): T | undefined {
  if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return undefined;
  e.preventDefault();
  return rows[Math.min(rows.length - 1, Math.max(0, at + (e.key === "ArrowDown" ? 1 : -1)))];
}

/** Past this many characters, a failed worker is not replaced by work on the page. */
const INLINE_MAX_CHARS = 100_000;

/** How long a person pauses after an edit before the device says in the document who it is. */
const CLAIM_PAUSE_MS = 2_000;

const HIDDEN = new Set(["version", "variant", "merge", "claim"]);

/** The sessions that are entries of their own: no bookkeeping, and one entry per heading correction. */
const entriesOf = (sessions: readonly Session[]): Session[] =>
  oneEntryPerFix(sessions.filter((s) => !s.claimOnly && !(s.action && HIDDEN.has(s.action.kind))));

/**
 * K3c: `handle`'s heading watch is held from now while this device may write, released while it is
 * locked (a reader writes no fix, ED1 K review 7); returns the release.
 */
function holdWhileWriting(handle: DocHandle<HDoc>): () => void {
  let release = workspace.locked ? undefined : headingWatch.hold(handle);
  const stop = $effect.root(() => {
    $effect(() => {
      if (workspace.locked) {
        release?.();
        release = undefined;
      } else release ??= headingWatch.hold(handle);
    });
  });
  return () => {
    stop();
    release?.();
  };
}

class HistoryState {
  open = $state(false);
  colorBy = $state<ColorBy>("type");
  showWho = $state(false);
  showAbandoned = $state(false);
  filters = $state<Filters>({ ...NO_FILTER });
  selected = $state<RowKey | undefined>();
  analysis = $state.raw<Analysis | undefined>();
  /** The document the analysis was made from, and its heads. */
  doc = $state.raw<A.Doc<HDoc> | undefined>();
  analysisHeads = $state.raw<Heads>([]);
  busy = $state(false);
  /** The point changes are counted from, and when the person left. */
  since = $state.raw<Heads>([]);
  sinceAt = $state<number | undefined>();
  members = $state.raw<{ name: string; role: string; self: boolean; peers: string[] }[]>([]);
  diff = $state.raw<DiffRequest | undefined>();
  apply = $state.raw<ApplyRequest | undefined>();
  /** Set while a person is naming a version or a variant. */
  naming = $state<{ kind: "version" | "variant"; heads: Heads } | undefined>();
  error = $state("");
  /** What the last action could not do, in words (too big, held back by a locked zone, not found). */
  notice = $state("");
  /**
   * Whether a stretch of the text is in a locked zone (ADR 0022): going back, undoing and merging
   * leave those stretches alone. Set by the locks (B3) once they exist; none until then.
   */
  skip: Skip | undefined;
  /** The variant being edited in the editor, by name; empty for the main document. */
  variantName = $state("");
  /** The address of the variant being merged; empty when none is. */
  merging = $state("");

  #handle: DocHandle<HDoc> | undefined;
  #analyzer: Analyzer | undefined;
  #seq = 0;
  #timer: ReturnType<typeof setTimeout> | undefined;
  #claimTimer: ReturnType<typeof setTimeout> | undefined;
  /** What this device last said about itself in the open document. */
  #claimed: DeviceClaim | undefined;
  /** This device's actor wrote in the open document and its claim there is not right yet (CL1). */
  #owed = false;
  /** No analysis of this opening has been read yet: what this actor wrote before it is not known. */
  #opening = false;
  #stop: (() => void)[] = [];
  #lastRevert: Reverted | undefined;
  /** The pending merge's own token: its end speaks only while it is still the pending one. */
  #pending: object | undefined;

  get handle(): DocHandle<HDoc> | undefined {
    return this.#handle;
  }

  #previewWasOpen = false;

  /**
   * Opens or closes the drawer. It takes the place of the preview (both live on the right): the
   * preview comes back when the drawer closes, so the text keeps its room.
   */
  toggle(): void {
    const project = workspace.project;
    this.open = !this.open;
    if (this.open) {
      this.#previewWasOpen = settings.previewVisible(project);
      if (this.#previewWasOpen) settings.setPreviewVisible(project, false);
    } else if (this.#previewWasOpen) {
      settings.setPreviewVisible(project, true);
      this.#previewWasOpen = false;
    }
  }

  /**
   * This device's person only reads, or is disconnected. It follows the live role of the signed list
   * (reactive through the workspace), never the `members` snapshot loaded at attach: that one goes
   * stale at the first demotion.
   */
  get readOnly(): boolean {
    return workspace.locked;
  }

  /** Which actors are mine in the open document (store/visit, kept on this device only). */
  mine = $state.raw<Mine>(mineFrom([]));
  /** The actor of this device now. */
  myActor = "";

  directory: Directory = $derived({
    mine: this.mine,
    nameOfPeer: (peer) => this.members.find((m) => m.peers.includes(peer))?.name || undefined,
    present: workspace.names,
    ...(workspace.genesisAuthor ? { genesis: workspace.genesisAuthor } : {}),
  });

  author = $derived(authorBook(this.analysis?.claims, this.directory));

  /** Starts following a document: its history, the marks since the last visit, the headings rule. */
  attach(handle: DocHandle<HDoc>): void {
    this.detach();
    this.#handle = handle;
    const doc = handle.doc();
    if (!doc) return;
    this.doc = doc;
    this.#actorIs(handle, A.getActorId(doc));
    this.#owed = false;
    this.#opening = true;
    // First opening: the last visit is now, nothing is marked (HIS-01).
    const visit = lastVisit(handle.url);
    this.since = sinceHeads(doc, visit);
    this.sinceAt = visit && this.since === visit.heads ? visit.at : Date.now();
    if (!visit) saveVisit(handle.url, this.since);

    this.#analyzer = makeAnalyzer();
    // The device says who it is once its person pauses after an edit, never while they type:
    // opening a document writes nothing, and the claim never lands in the middle of typing. Only a
    // change this device wrote arms the pause (CL1 C-1): automerge-repo emits `change` with the same
    // `source` for a peer's change and a load, so the document itself says who wrote.
    const onChange = ({ patchInfo }: DocHandleChangePayload<HDoc>) => {
      // Read at each event, never kept from the opening: a clone writes under a new actor (C-6).
      const actor = A.getActorId(patchInfo.after);
      if (actor !== this.myActor) this.#actorIs(handle, actor);
      if (this.#wroteHere(patchInfo)) {
        this.#owed = true;
        this.#armClaim();
      }
      this.#schedule();
    };
    handle.on("change", onChange);
    this.#stop.push(
      () => handle.off("change", onChange),
      holdWhileWriting(handle),
      observeClaims(handle),
    );
    const leave = (e: Event) => {
      if (e.type !== "pagehide" && document.visibilityState !== "hidden") return;
      // The next session writes under another actor: a claim owed now could never be written then.
      this.#settle("hidden");
      this.#remember();
    };
    window.addEventListener("pagehide", leave);
    document.addEventListener("visibilitychange", leave);
    this.#stop.push(() => {
      window.removeEventListener("pagehide", leave);
      document.removeEventListener("visibilitychange", leave);
    });
    const hook = () => this.undoKey();
    workspace.keyUndoHooks.push(hook);
    this.#stop.push(() => {
      workspace.keyUndoHooks = workspace.keyUndoHooks.filter((h) => h !== hook);
    });
    void this.loadMembers();
    void this.refresh();
  }

  detach(): void {
    this.#settle("detach");
    this.#remember();
    for (const stop of this.#stop.splice(0)) stop();
    clearTimeout(this.#timer);
    clearTimeout(this.#claimTimer);
    this.#analyzer?.dispose();
    this.#analyzer = undefined;
    this.#handle = undefined;
    this.analysis = undefined;
    this.doc = undefined;
    this.#seq++;
    // A pending merge goes on into its own document; the next view starts with none in progress.
    if (this.mergePending) this.notice = "";
    this.merging = "";
    this.#pending = undefined;
  }

  /** This device now writes under `actor` in `handle`: it is one of mine, and nothing is claimed for it yet. */
  #actorIs(handle: DocHandle<HDoc>, actor: string): void {
    this.myActor = actor;
    rememberActor(handle.url, actor);
    this.mine = mineOf(handle.url);
    this.#claimed = undefined;
  }

  /** Whether the event brings a change this device's actor wrote, by whatever call wrote it. */
  #wroteHere({ before, after }: DocHandleChangePayload<HDoc>["patchInfo"]): boolean {
    const me = authorActor(this.myActor);
    return A.getChangesMetaSince(after, A.getHeads(before)).some(
      (m) => authorActor(m.actor) === me,
    );
  }

  /** Starts the pause again: the claim owed is settled once it ends. */
  #armClaim(): void {
    clearTimeout(this.#claimTimer);
    this.#claimTimer = setTimeout(() => this.#settle("pause"), CLAIM_PAUSE_MS);
  }

  /**
   * Writes the claim that is owed, if the device may write now (CL1 C-5): at the pause, and without
   * waiting for it when the document or the page is left. A claim that could not be written (rights
   * unknown, no identity yet) is tried again a pause later, for as long as the document is open: no
   * change is needed to wake it.
   *
   * - OA-2 (C-3 made exact, E2E3d) A key waiting in an editor of the handle is typing: when the pause
   *   ends while one waits, nothing is written and the pause restarts; the key's own write re-arms it,
   *   so the claim lands `CLAIM_PAUSE_MS` after the key's write. A claim written at the key's heads
   *   would make the editor write the key concurrently with it, under an actor Automerge derives.
   * - OA-3 A claim written without a pause (leaving the document or the page, a new name) writes the
   *   waiting typing first (`#claim`): its heads hold every key typed before it, whatever the order of
   *   the listeners.
   */
  #settle(when: "pause" | "detach" | "hidden"): void {
    clearTimeout(this.#claimTimer);
    if (!this.#owed) return;
    if (when === "pause" && this.#handle && typingWaits(this.#handle)) {
      this.#armClaim(); // typing waits: the pause starts again
      return;
    }
    this.#claim(true);
    if (!this.#owed || when === "detach") return;
    this.#armClaim(); // owed and not written: retried
  }

  /**
   * The first analysis of an opening: the document already holds a change this device's actor wrote
   * and no claim names that actor, so a claim is owed (U12: every author of the history is named).
   * That is the device that has just created the document, a change made before the history
   * followed it, and a claim that could not be written when the document was left. A device whose
   * actor wrote nothing owes nothing: reading or receiving never claims (C-2).
   */
  #owedFrom(result: Analysis): void {
    if (!this.#opening) return;
    this.#opening = false;
    const actor = authorActor(this.myActor);
    const wrote = result.sessions.some((s) => s.actor === actor);
    if (this.#owed || !wrote || result.claims[actor]) return;
    this.#owed = true;
    this.#armClaim();
  }

  /**
   * Says in the document who this device is (once per actor and name); readers write nothing.
   * Without `create`, only a claim already made is brought up to date (a new name).
   */
  #claim(create = false): void {
    const handle = this.#handle;
    // A document too big to edit is only read: nothing is written into it (ADR 0026).
    const text = textOf(handle?.doc());
    // Nor into a document that is not text (ED1 round 4, B2).
    if (
      !handle ||
      this.readOnly ||
      !workspace.myId ||
      text === undefined ||
      tooBigToEdit(text.length)
    )
      return;
    const known = this.#claimed ?? this.analysis?.claims[authorActor(this.myActor)];
    if (!known && !create) return;
    flushTyped(handle);
    claimActor(handle, { id: workspace.myId, name: workspace.myName }, known);
    this.#claimed = { name: workspace.myName, peer: workspace.myId };
    this.#owed = false;
  }

  /** The name changed: the document says it. */
  renamed(): void {
    this.#claim();
  }

  /** Writes down where this device left the document: the next visit counts changes from here. */
  #remember(): void {
    const handle = this.#handle;
    const doc = handle?.doc();
    if (handle && doc) saveVisit(handle.url, A.getHeads(doc));
  }

  async loadMembers(): Promise<void> {
    try {
      const people = (await Backend.Members()) ?? [];
      this.members = people.map((p) => ({
        name: p.name,
        role: p.role,
        self: p.self,
        peers: (p.devices ?? []).map((d) => d.peer),
      }));
    } catch {
      this.members = [];
    }
  }

  /** The person has seen what changed: counting starts again from now. */
  markSeen(): void {
    const handle = this.#handle;
    const doc = handle?.doc();
    if (!handle || !doc) return;
    this.since = A.getHeads(doc);
    this.sinceAt = Date.now();
    saveVisit(handle.url, this.since);
    void this.refresh();
  }

  #schedule(): void {
    clearTimeout(this.#timer);
    this.#timer = setTimeout(() => void this.refresh(), 300);
  }

  async refresh(): Promise<void> {
    const handle = this.#handle;
    const analyzer = this.#analyzer;
    const doc = handle?.doc();
    if (!handle || !analyzer || !doc || textOf(doc) === undefined) return;
    const seq = ++this.#seq;
    this.busy = true;
    try {
      const result = await analyzer.analyze(doc, this.since, this.mine);
      if (seq !== this.#seq) return;
      this.analysis = result;
      this.doc = doc;
      this.analysisHeads = A.getHeads(doc);
      this.error = "";
      this.#owedFrom(result);
    } catch (err) {
      if (seq !== this.#seq) return;
      // The worker failed: a small document is analysed here, in slices, rather than leave the
      // screen empty. A big one that did not finish in time is not tried again on the page.
      if (this.#analyzer === analyzer && doc.text.length < INLINE_MAX_CHARS) {
        analyzer.dispose();
        this.#analyzer = inlineAnalyzer();
        this.#schedule();
      }
      this.error = err instanceof Error ? err.message : "";
    } finally {
      if (seq === this.#seq) this.busy = false;
    }
  }

  // The list ---------------------------------------------------------------------------------

  /** The sessions that are entries of their own (not the bookkeeping of versions and variants). */
  get entries(): Session[] {
    return entriesOf(this.analysis?.sessions ?? []);
  }

  filtered = $derived.by(() => {
    const doc = this.doc;
    const a = this.analysis;
    if (!doc || !a) return { shown: [] as Session[], total: 0 };
    return filterSessions(entriesOf(a.sessions), this.filters, {
      author: this.author,
      now: Date.now(),
      doc,
      fileOf: () => workspace.current,
    });
  });

  get filtering(): boolean {
    const f = this.filters;
    return (
      f.person !== undefined ||
      f.period !== "all" ||
      f.section !== undefined ||
      f.file !== undefined
    );
  }

  rows = $derived.by((): Row[] => {
    const a = this.analysis;
    const doc = this.doc;
    if (!a || !doc) return [];
    const narrowed = this.filtering;
    return buildGraph({
      order: a.order,
      sessions: this.filtered.shown,
      versions: narrowed ? [] : (doc.meta?.versions ?? []).filter((v) => !v.auto),
      variants: narrowed ? [] : (doc.meta?.variants ?? []).filter(listable),
      showAbandoned: this.showAbandoned,
    });
  });

  /** The people who wrote something, for the person filter. */
  get people(): string[] {
    const names = new Set<string>();
    for (const s of this.entries) names.add(this.whoMade(s).name);
    return [...names].sort((x, y) => x.localeCompare(y));
  }

  /** The sections of the current text, for the section filter. */
  sections = $derived.by((): string[] => {
    const text = textOf(this.doc) ?? "";
    const out: string[] = [];
    for (const m of text.matchAll(/^(?:={1,6}|#{1,6})[ \t]+(.+?)\s*$/gm)) {
      const title = (m[1] as string).replace(/\s*<[^<>\s]+>\s*$/, "").trim();
      if (title && !out.includes(title)) out.push(title);
    }
    return out;
  });

  rowOf(key: RowKey | undefined): Row | undefined {
    return key ? this.rows.find((r) => r.key === key) : undefined;
  }

  /** Opens the drawer on one entry (a click on a coloured passage of the text). */
  show(sessionId: string): void {
    if (!this.open) this.toggle();
    selectPanel(PANEL.history);
    this.filters = { ...NO_FILTER };
    this.selected = `s:${sessionId}`;
  }

  // What a row can do -------------------------------------------------------------------------

  textAtHeads(heads: Heads): string {
    const doc = this.doc;
    return doc ? textAt(doc, heads) : "";
  }

  /** « Voir les changements » of one entry. */
  viewEntry(session: Session): void {
    this.diff = {
      title: this.entryTitle(session),
      before: this.textAtHeads(session.before),
      after: this.textAtHeads(session.after),
      session,
      attributed: false,
      revert: { heads: session.after, label: this.entryTitle(session) },
      undo: { session },
    };
  }

  /** « Comparer avec maintenant » for the point reached at `heads`. */
  compareWithNow(heads: Heads, label: string): void {
    this.diff = {
      title: t("history.compare.title", { name: label }),
      before: this.textAtHeads(heads),
      after: textOf(this.doc) ?? "",
      attributed: true,
      revert: { heads, label },
    };
  }

  /** The main document and a variant, side by side. */
  async compareVariant(variant: Variant): Promise<void> {
    const handle = await this.#variantHandle(variant);
    if (!handle || !this.doc) return;
    this.diff = {
      title: t("history.compare.variant", { name: variant.name }),
      before: textOf(this.doc) ?? "",
      after: textOf(handle.doc()) ?? "",
      attributed: false,
    };
  }

  entryTitle(s: Session): string {
    const a = this.whoMade(s);
    if (s.action) return this.actionTitle(s);
    return a.mine ? t("history.you") : a.name;
  }

  actionTitle(s: Session): string {
    const label = s.action?.label ?? "";
    switch (s.action?.kind) {
      case "revert":
        return t("history.row.revert", { name: label });
      case "undo":
        return t("history.row.undo");
      case "fix": {
        // X04b HW-4: the entry names the person whose level was kept.
        const kept = fixCause(label);
        if (!kept) return label;
        const a = this.author(kept.actor);
        return a.mine
          ? t("history.heading.fixed.mine")
          : t("history.heading.fixed", { name: a.name });
      }
      default:
        return label;
    }
  }

  // Naming, going back, variants --------------------------------------------------------------

  startNaming(kind: "version" | "variant", heads: Heads): void {
    this.naming = { kind, heads };
  }

  confirmNaming(name: string): void {
    const handle = this.#handle;
    const naming = this.naming;
    const label = name.trim();
    this.naming = undefined;
    if (!handle || !naming || !label) return;
    if (naming.kind === "version") nameVersion(handle, label, naming.heads);
    else if (workspace.repo) {
      const { variant } = fork(workspace.repo, handle, label, naming.heads);
      this.selected = `b:${variant.url}`;
    }
    void this.refresh();
  }

  /** « Revenir à ce moment »: shows what the text would become, applies on a yes. */
  askRevert(heads: Heads, label: string): void {
    const handle = this.#handle;
    if (!handle || this.readOnly) return;
    const now = textOf(handle.doc());
    if (now === undefined || tooBigToEdit(now.length)) {
      this.notice = t("history.refused");
      return;
    }
    const after = textAt(handle.doc(), heads);
    this.apply = {
      kind: "revert",
      title: t("history.revert.title", { name: label }),
      before: now,
      after,
      confirm: () => {
        this.#try(() => {
          const done = revertTo(handle, heads, label, this.#guarded());
          if (done) this.#lastRevert = done;
          return done?.held ?? 0;
        });
        this.apply = undefined;
        this.diff = undefined;
        void this.refresh();
      },
    };
  }

  /** « Annuler cette modification »: the targeted inverse, previewed. */
  askUndo(session: Session): void {
    const handle = this.#handle;
    const now = textOf(handle?.doc());
    if (!handle || this.readOnly || now === undefined) return;
    const done = whatChanged(handle, session.before, session.after);
    if (!done) return;
    const label = this.entryTitle(session);
    this.apply = {
      kind: "undo",
      title: t("history.undo.title", { name: label }),
      before: now,
      after: previewUndo(handle, done, this.#guarded()),
      confirm: () => {
        this.#try(() => undoChange(handle, done, label, this.#guarded()));
        this.apply = undefined;
        this.diff = undefined;
        void this.refresh();
      },
    };
  }

  #guarded(): { skip?: Skip } {
    return this.skip ? { skip: this.skip } : {};
  }

  /** Runs a write; says in words when the size limits refused it, or a locked zone held some back. */
  #try(write: () => number): void {
    this.notice = "";
    this.notice = writeNotice(write);
  }

  /** The document of a variant ({@link findVariant}); says so when it cannot be found. */
  async #variantHandle(variant: Variant): Promise<DocHandle<HDoc> | undefined> {
    const repo = workspace.repo;
    if (!repo) return undefined;
    const found = await findVariant(repo, variant);
    if (!found) this.notice = t("history.variant.missing");
    return found;
  }

  /** Ctrl+Z takes back a « Revenir » when it was the last thing that happened. */
  undoKey(): boolean {
    const handle = this.#handle;
    const done = this.#lastRevert;
    if (!handle || !done) return false;
    const ok = undoRevert(handle, done);
    if (ok) {
      this.#lastRevert = undefined;
      void this.refresh();
    }
    return ok;
  }

  /**
   * Merges a variant into the open document, saying so at once and saying how it ended (MR2). The
   * returned promise rejects on an unexpected error, once the status is cleaned up.
   */
  async merge(variant: Variant): Promise<void> {
    if (this.mergePending) return;
    this.error = "";
    const handle = this.#handle;
    const repo = workspace.repo;
    if (this.readOnly) {
      this.notice = t("history.readonly");
      return;
    }
    if (!handle || !repo) {
      this.notice = t("history.merge.unavailable");
      return;
    }
    const token = {};
    this.#pending = token;
    this.merging = variant.url;
    this.notice = t("history.merging");
    // A file switched meanwhile: the merge still lands in `handle`, but says nothing to the new view.
    const here = () => this.#pending === token;
    try {
      const theirs = await findVariant(repo, variant);
      const notice = theirs
        ? mergeNotice(handle, theirs, variant, this.#guarded())
        : t("history.variant.missing");
      if (here()) {
        this.notice = notice;
        void this.refresh();
      }
    } catch (err) {
      if (here()) {
        this.notice = "";
        this.error = err instanceof Error ? err.message : String(err);
      }
      throw err;
    } finally {
      if (here()) {
        this.merging = "";
        this.#pending = undefined;
      }
    }
  }

  /** A merge is pending: no variant is merged or abandoned until it ends. */
  get mergePending(): boolean {
    return this.merging !== "";
  }

  abandon(variant: Variant): void {
    const handle = this.#handle;
    if (!handle || this.readOnly || this.mergePending) return;
    abandonVariant(handle, variant.url);
    void this.refresh();
  }

  reopen(variant: Variant): void {
    const handle = this.#handle;
    if (!handle || this.readOnly) return;
    reopenVariant(handle, variant.url);
    void this.refresh();
  }

  /** Edits a variant in the editor instead of the main document. */
  async editVariant(variant: Variant): Promise<void> {
    const handle = await this.#variantHandle(variant);
    if (!handle) return;
    claimActor(handle, { id: workspace.myId, name: workspace.myName }, undefined);
    workspace.variant = handle as never;
    this.variantName = variant.name;
  }

  backToMain(): void {
    workspace.variant = undefined;
    this.variantName = "";
  }

  /** Whether the doc is the one on screen (for the overlays that use positions). */
  isCurrent(): boolean {
    const doc = this.#handle?.doc();
    return !!doc && A.getHeads(doc).join() === this.analysisHeads.join();
  }

  /** The colour slot of a person by name, for the legend of « Qui a écrit quoi ». */
  legendIndex(name: string): number {
    const s = this.entries.find((e) => this.whoMade(e).name === name);
    return s ? this.whoMade(s).index : 1;
  }

  /** Who made an entry: a heading correction is Inkwell's own, whichever device wrote it (X04b). */
  /** Who made a session: its actor, or for a file's genesis alone, who added the file (ED1). */
  whoMade(s: Session): Author {
    return sessionAuthor(this.author, s, this.directory);
  }

  authorOf(session: Session): Author {
    const a = this.whoMade(session);
    return session.action?.kind === "fix"
      ? { ...a, name: t("history.app"), mine: false, known: true, peer: undefined }
      : a;
  }

  versionBy(v: Version): Author {
    return this.author(v.by);
  }

  /** Used by the specs: heads fixed by hand, no worker. */
  useInline(): void {
    this.#analyzer?.dispose();
    this.#analyzer = inlineAnalyzer();
  }
}

/**
 * The document of a variant, or undefined when it cannot be had. Its address was written by a peer:
 * it is checked before anything is fetched, and the wait is bounded.
 */
async function findVariant(repo: Repo, variant: Variant): Promise<DocHandle<HDoc> | undefined> {
  if (!listable(variant)) return undefined;
  try {
    return await repo.find<HDoc>(variant.url as AutomergeUrl, {
      signal: AbortSignal.timeout(15_000),
    });
  } catch {
    return undefined;
  }
}

/**
 * What a write did, in words: changes held back by a locked zone, a size the limits refused, or
 * nothing to say. Any other error is the caller's.
 */
function writeNotice(write: () => number): string {
  try {
    const held = write();
    return held > 0 ? t("history.held", { count: held }) : "";
  } catch (err) {
    if (err instanceof TooBig) return t("history.refused");
    throw err;
  }
}

/** Merges and says how it went ({@link writeNotice}), or why nothing was written. */
function mergeNotice(
  main: DocHandle<HDoc>,
  theirs: DocHandle<HDoc>,
  variant: Variant,
  opts: { skip?: Skip },
): string {
  let why: Merged["why"];
  const notice = writeNotice(() => {
    const done = mergeVariant(main, theirs, variant, opts);
    why = done.why;
    return done.held.length;
  });
  if (why === "merged") return t("history.merge.already");
  return why === "missing" ? t("history.variant.missing") : notice;
}

function makeAnalyzer(): Analyzer {
  if (typeof Worker === "undefined") return inlineAnalyzer();
  return workerAnalyzer(
    () =>
      new Worker(new URL("../../history/analysis.worker.ts", import.meta.url), {
        type: "module",
      }) as unknown as WorkerLike,
  );
}

export const history = new HistoryState();
