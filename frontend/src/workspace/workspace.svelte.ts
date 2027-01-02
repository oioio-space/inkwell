import {
  type AutomergeUrl,
  type DocHandle,
  type DocumentId,
  type PeerId,
  Repo,
} from "@automerge/automerge-repo";
import { fromHex, mainNodeId, toHex } from "@inkwell/protocol";
import { Stream } from "@wailsio/runtime";
import { tick } from "svelte";
import {
  Projects,
  Session,
} from "../../bindings/github.com/oioio-space/inkwell/internal/app/index";
import type {
  ArrivalState,
  BlobStatus,
  JoinResult,
} from "../../bindings/github.com/oioio-space/inkwell/internal/app/models";
import { flushAllTyped } from "../editor/amSync";
import type { Span } from "../editor/external";
import { type FileType, type Opening, registry } from "../extensions";
import type { DeviceClaim } from "../history/log";
import type { Meta } from "../history/types";
import { t } from "../i18n";
import { errorCode } from "../i18n/errors";
import { links } from "../net/links.svelte";
import {
  AdmittedSet,
  bindScope,
  openScope,
  pullAdmitted,
  type RootRef,
  rootOf,
} from "../net/scope";
import { shareAdmitted } from "../net/sharing";
import {
  type GlobalSyncState,
  globalSyncState,
  isSlow,
  observePeers,
  type PeerSyncState,
  peerSyncState,
  SyncDisplay,
  sendingCount,
} from "../net/syncIndicator";
import { mayWrite, type SocketLike, WailsNetworkAdapter } from "../net/WailsNetworkAdapter";
import { markDocBuilt, markStep, OPEN_STEPS } from "../perf/openMarks";
import { type LeaveKind, markLeave } from "../restart/mark";
import type { ExternalSync, Notice } from "../store/externalSync";
import { entryPath, MAIN_PATH, movedFrom, renameNode } from "../store/fileIndex";
import type { FileInfo, ProjectFile } from "../store/files";
import { type Follower, Followers } from "../store/follow";
import { GoStorageAdapter } from "../store/GoStorageAdapter";
import {
  type FileDoc,
  type IndexDoc,
  indexGenesis,
  isFileDoc,
  openGenesis,
  textOf,
} from "../store/genesis";
import { SaveJournal } from "../store/journal";
import { type SizeTier, tooBigToEdit } from "../store/limits";
import type { PendingText } from "../store/pendingText";
import type { Projection } from "../store/projection";
import { safeGet, safeSet } from "../store/safeStorage";
import { settings } from "../store/settings.svelte";
import { mineOf, rememberActor } from "../store/visit";
import { openPanel, PANEL } from "../ui/command/panelSelection.svelte";
import { holdPlace } from "../ui/focusContent";
import { notice } from "../ui/notice.svelte";
import { accessOf, type Member, type Standing } from "../ui/people/roster";
import type { ToastLife } from "../ui/toastLife";
import { type Arrival, arrivalRow, arrivalSync } from "./arrival";
import {
  awaitCloseWaits,
  flushCloseBuffers,
  holdWaits,
  pauseClosePresence,
  resumeClosePresence,
} from "./closePage";
import { type CurrentFile, currentFile, type Shown, sameOrNext } from "./current";
import {
  type BlobActivity,
  type BlobToast,
  type BlobVersion,
  type FileBanner,
  type FileDisk,
  FileDocs,
  type OptOutResult,
  type Replaced,
  type Resynced,
  type ResyncQuestion,
} from "./files.svelte";
import { GoneLooks, LOOK_MS } from "./gone";
import { BootstrapLoader } from "./loader";
import { NoticeBoard } from "./notices.svelte";
import {
  heldForTest,
  observeCoverageStats,
  observePublished,
  observeSaveNow,
  observeSession,
  observeVariantHeads,
} from "./observe";
import { locks, readOnlyReason } from "./readOnly";
import { SizeWatch } from "./size.svelte";
import { watchSuperseded } from "./superseded";
import { usedByEntry } from "./usedByEntry";
import { viewChoice } from "./viewChoice.svelte";

/** The project's text, and what the history keeps beside it (named versions, variants, actors). */
export type Doc = { text: string; meta?: Meta };
export type Status =
  | "alone"
  | "connecting"
  | "checking"
  | "sending"
  | "behind"
  | "synced"
  | "suspended";

/**
 * What the header and the status bar say. Alone or connecting while nobody is listed; otherwise
 * the sync state the indicator shows (W33): never « synced » just because someone is connected.
 * A listed peer the indicator has not yet seen is being checked.
 */
export function statusOf(
  shown: GlobalSyncState,
  peerCount: number,
  joining: boolean,
): Exclude<Status, "suspended"> {
  if (peerCount === 0) return joining ? "connecting" : "alone";
  return shown === "offline" ? "checking" : shown;
}

/** Go's answer as the page reads it. */
function arrivalOf(s: BlobStatus): Arrival {
  return {
    awaited: (s.Awaited ?? []).map((f) => ({
      path: f.Path,
      hash: f.Hash,
      size: f.Size,
      held: f.Held,
      state: f.State as `${ArrivalState}` as Arrival["awaited"][number]["state"],
    })),
    files: s.Files,
    stored: s.Stored,
    bytes: s.Bytes,
    receivedBytes: s.ReceivedBytes,
    refused: s.Refused ?? [],
    sizeFaults: s.SizeFaults ?? [],
    limit: s.Limit,
    needsConfirmation: s.NeedsConfirmation,
  };
}

const NAME_KEY = "inkwell.name";

/** How long the lines taken from the disk stay marked in the gutter. */
const MARKS_MS = 60_000;

/** The open project and who is in it — the single source of UI state. */
/**
 * Fetches a project file from Go's asset handler. The page carries a per-launch token (a meta
 * tag Go fills in); the handler refuses a request without it. It travels in a header so it
 * never lands in a URL.
 */
export function assetFetch(url: string, method: "GET" | "HEAD" = "GET"): Promise<Response> {
  const token = document.querySelector<HTMLMetaElement>('meta[name="asset-token"]')?.content ?? "";
  return fetch(url, { method, headers: { "X-Inkwell-Token": token } });
}

/**
 * A file other than the main document, as it opens: how (its type and viewer, ADR 0027), its text
 * when Go read it as text, or that it could not be read.
 */
type Opened = {
  opening: Opening;
  text?: string;
  failed?: boolean;
  large?: boolean;
  /**
   * The text the file is known by once gone (GF-4): the last read from the disk for this view, or what the view of a
   * shared file showed when it left. None for a file with no text to type in.
   */
  read?: string | undefined;
  /** The file's own document (ED1): its view edits it, unless `readOnly` (a bound of ED-13, rights). */
  handle?: DocHandle<FileDoc>;
  /** Shown on its text, editable, its document built after the paint (OP1); `handle` once built. */
  pending?: PendingText<FileDoc>;
  readOnly?: boolean;
  /** FD-6: the file is not synced here: its view reads the disk, bound to no document. */
  optedOut?: boolean;
  /**
   * GF-4: the file is no longer on the disk: its view stays, read-only, and no other file takes its place. "replaced":
   * another file has its name by now.
   */
  gone?: "absent" | "replaced";
};
/** The answers of `Session.InvitationState` (PC1b, rule J-8). */
export type InvitationState = "open" | "used" | "expired";

/** At most how often the journal's baseline advances by a flush while a document changed (SAV-03b). */
const JOURNAL_FLUSH_MS = 10_000;

/** This tab's sessionStorage, if the page may use it (a denied one leaves the journal off). */
function webSession(): Storage | undefined {
  try {
    return globalThis.sessionStorage;
  } catch {
    return undefined;
  }
}

/** How long the page waits for its edits to be saved before it leaves for a project change (rule N-15). */
export const LEAVE_FLUSH_MS = 5000;
/** How long the page waits before it asks again for the document of a join (rule J-2). */
export const JOIN_RETRY_MS = 1000;

class Workspace {
  peers = $state<string[]>([]);
  /** True while an invitation is being followed, until the inviting person's project is open. */
  joining = $state(false);
  /** The sync state the header shows, after the hold of D-SI5; see {@link refreshSync}. */
  syncShown = $state<GlobalSyncState>("offline");
  /** n of « Envoi en cours (n) », as shown: frozen with its label (DS-4). */
  syncSending = $state(0);
  /** True while a link holds a message for more than 2 s (« Lien lent »). */
  syncSlow = $state(false);
  /** Each connected person's own state, for the people popover, by device. */
  peerSync = $state<Record<string, PeerSyncState>>({});
  #hooked = new WeakSet<object>();
  #display = new SyncDisplay((shown, n) => {
    this.syncShown = shown;
    this.syncSending = n;
  });
  /**
   * Who this start waits for: the person whose invitation was accepted, while the document of
   * the join has not arrived (PC1b, rule J-2); "" when no name is known for that person (the
   * sentence then names nobody); undefined when nothing is waited for.
   */
  waitingFor = $state<string | undefined>();
  /** Go's last answer about the files on their way (AR-1), kept until the next one (AR-2). */
  #arrival = $state.raw<Arrival | undefined>();
  /** No answer yet to a question asked after the last tree sent (AR-6). */
  #arrivalStale = $state(true);
  /** A change of G has not given its tree to Go yet (AR-6). */
  #treeDue = $state(false);
  /** Go has answered for the last tree, and no change of G awaits its own (AR-6). */
  #answered = $derived(!this.#arrivalStale && !this.#treeDue);
  /** What the rows, the views and the status item read; undefined before Go's first answer. */
  arrival = $derived<Arrival | undefined>(
    this.#arrival && { ...this.#arrival, stale: !this.#answered },
  );
  /** The questions asked to Go, the last one answered, and the first one that counts for the last tree. */
  #arrivalAsks = 0;
  #arrivalAnswered = 0;
  #arrivalFloor = 1;
  /** AR-8: « Plus tard » was said, until the project is opened again. */
  quotaLater = $state(false);
  /** Follows `peers` and the indicator, so the header and the people count cannot disagree. */
  status = $derived<Status>(
    this.access === "suspended"
      ? "suspended"
      : // Never « Seul » while the document of a join is waited for (PC1b, J-2).
        statusOf(this.syncShown, this.peers.length, this.joining || this.waitingFor !== undefined),
  );
  myId = $state("");
  myName = $state(safeGet(NAME_KEY) ?? "");
  /** The invitation text to give to the person joining: opaque, copied and pasted as is. */
  invitation = $state("");
  /**
   * What became of {@link invitation}, as Go says (PC1b, rule J-8): it works ("open") until its
   * ticket is redeemed ("used", whether or not that person then connects) or reaches its end
   * ("expired"). Only an open invitation is offered to copy.
   */
  invitationState = $state<InvitationState>("open");
  /** Display names of present people, by peer id (from presence). */
  names = $state<Record<string, string>>({});
  /** The G node each present person announced (PF-1), by peer id. */
  #peerNodes = $state<Record<string, string>>({});
  /** The path of each G node this device knows, rebuilt once per change of FileDocs or of the root (PF-3). */
  #nodePaths = $derived.by(() => {
    void this.#filesRevision;
    const out = new Map(this.#fileDocs?.pathsByNode());
    if (this.handle) out.set(toHex(mainNodeId(this.handle.url)), entryPath());
    return out;
  });
  /**
   * Where each present person is, by peer id, as paths resolved through this device's G (PF-3): a
   * person whose node is unknown here, or who announced none, is online without a place.
   */
  peerFiles = $derived.by(() => {
    const out: Record<string, string> = {};
    for (const [peer, node] of Object.entries(this.#peerNodes)) {
      const path = this.pathOfNode(node);
      if (path !== undefined) out[peer] = path;
    }
    return out;
  });
  /** Every name heard since the start, kept when the person goes quiet (UX-S7-3). */
  #heard: Record<string, string> = {};
  error = $state("");
  /** What each file was told about outside Inkwell, by path (K3a). */
  #notices = new NoticeBoard();
  /** What happened to the file shown outside Inkwell, for the toast or banner; null if nothing. */
  get notice(): Notice | null {
    return this.#notices.of(this.current);
  }
  /** Its ED-13 bound when `path` opened read-only at one (FileDocs' banner). */
  #boundOf(path: string): "nodes" | "chars" | "ranks" | undefined {
    for (const b of this.fileBanners) if (b.kind === "bound" && b.path === path) return b.bound;
    return undefined;
  }
  /** Sets the shown file's notice (what its follower reports; tests). */
  set notice(notice: Notice | null) {
    this.#notices.set(this.current, notice);
  }
  /** The outside-edit questions of the files not shown, oldest first: listed by the banner host. */
  get questions(): { path: string; notice: Notice }[] {
    return this.#notices.questionsBesides(this.current);
  }
  /** The lines the last outside edit brought in, for the gutter; cleared after a while. */
  marks = $state.raw<{ id: number; spans: Span[] } | null>(null);
  /**
   * K2, the one « unsaved » predicate, per file: saving waits for Ctrl+S and the file differs from
   * its disk copy, or its write failed, or the disk holds something else until she answers (deleted,
   * changed in « Demander » mode, no longer text: every notice but a done merge, UX-3-2). The header dot, the status item
   * and the tab title read it. Each term is read from its one reactive owner (the followers, the
   * notice board), so a write that fails re-renders them like a keystroke (ED1 K review 1).
   */
  unsavedOf(path: string): boolean {
    return (
      (settings.saveMode === "manual" && this.#followers.dirty(path)) ||
      this.#followers.failed(path) !== undefined ||
      (this.#notices.of(path)?.kind ?? "merged") !== "merged"
    );
  }
  /** True while the file shown cannot be written (disk full, no permission...). */
  get projectionFailed(): boolean {
    return this.#followers.failed(this.current) !== undefined;
  }
  /** Why it cannot be written, as a code the banner says in the language in force (L-9). */
  get projectionReason(): string {
    const err = this.#followers.failed(this.current);
    return err instanceof Error ? errorCode(err) : "";
  }
  /** Counts the reports of the members' roles from Go, so that what depends on rights recomputes. */
  rolesVersion = $state(0);
  /** The people of the project with their roles and suspensions, as Go reports them. */
  roster = $state.raw<Member[]>([]);
  /**
   * Whether the member list names this device, as Go says (`Session.Standing`); undefined until
   * Go has answered. Asked again whenever the roles event arrives.
   */
  get standing(): Standing | undefined {
    return this.#standing;
  }
  set standing(value: Standing | undefined) {
    if (value === this.#standing) return;
    this.#standing = value;
    this.#rightsMoved();
  }
  #standing = $state<Standing | undefined>();
  /**
   * Whether Go can take a document over here (`Session.CanTakeOver`): only where Inkwell can
   * restart itself (PC1, residual R-8). Asked with the standing.
   */
  canTakeOver = $state(false);
  /**
   * True from a successful join until the member list names this device: in a copy of the project
   * the list arrives by sync (seconds, more on a bad network), and the banner says so meanwhile.
   */
  listPending = $state(false);
  #standingTicket = 0;
  /** True once the member list is full: this device signs no more, so edits stay local. */
  get sealed(): boolean {
    return this.#sealed;
  }
  set sealed(value: boolean) {
    if (value === this.#sealed) return;
    this.#sealed = value;
    this.#rightsMoved();
  }
  #sealed = $state(false);

  /**
   * What `rightsKnown` and `locked` are read from changed: FileDocs judges her rights again (the banner of a text that
   * waits for them, and the publication of it, FD-4). The roles event says it too; the standing, the sealed list and a
   * close or a project change given up change apart from it.
   */
  #rightsMoved(): void {
    this.#fileDocs?.rightsChanged();
  }
  handle = $state.raw<DocHandle<Doc> | undefined>();
  /** The variants open instead of their file (B2), by the path of the file each was forked from. */
  #variants = $state.raw<ReadonlyMap<string, DocHandle<Doc>>>(new Map());
  /** The variant open for the file shown; set to open one for it (or undefined to close it). */
  get variant(): DocHandle<Doc> | undefined {
    return this.#variants.get(this.current);
  }
  set variant(handle: DocHandle<Doc> | undefined) {
    const next = new Map(this.#variants);
    if (handle) next.set(this.current, handle);
    else next.delete(this.current);
    this.#variants = next;
    this.#size.follow(this.file.handle);
  }
  /**
   * K1, the one « current file »: its path, node, kind, whether it is the compile entry, the
   * document shown (its variant, else its own, the root for the entry) and its read-only reason.
   */
  get file(): CurrentFile<Doc> {
    this.#file = sameOrNext(this.#file, this.#currentFile());
    return this.#file;
  }
  /** The last current file handed out: kept while its values do not change (see `sameOrNext`). */
  #file: CurrentFile<Doc> | undefined;
  #currentFile(): CurrentFile<Doc> {
    const path = this.current;
    const shown = this.opened as Shown<Doc> | undefined;
    const own = shown?.handle;
    const malformed = own?.isReady() === true && !isFileDoc(own.doc());
    return currentFile<Doc>({
      path,
      entry: entryPath(),
      root: this.handle,
      shown,
      variants: this.#variants,
      node: this.nodeOf(path),
      kind: this.fileTypeOf(path),
      readOnly: readOnlyReason({
        rightsKnown: this.rightsKnown,
        access: this.access,
        sealed: this.sealed,
        malformed,
        bound: this.#boundOf(path),
        tooBig: this.big !== undefined,
        optedOut: this.opened?.optedOut === true,
        gone: this.opened?.gone === "absent",
        replaced: this.opened?.gone === "replaced",
      }),
    });
  }
  /** Asked before Ctrl+Z undoes; the first to return true has used the key (see `undoWithKey`). */
  keyUndoHooks: (() => boolean)[] = [];
  /**
   * A text too big to enter a document (ADR 0028): read from the disk as one plain string, shown
   * read-only, in no Automerge document. An object, so each text is its own key.
   */
  big = $state.raw<{ text: string } | undefined>();
  /** How big the document shown is (K3b): "large" earns a discreet notice (ADR 0028 D1). */
  #size = new SizeWatch();
  get tier(): SizeTier {
    return this.#size.tier;
  }
  #current = $state(entryPath());
  /** The file shown in the editor. */
  get current(): string {
    return this.#current;
  }
  /** Another file is shown: the merge report of the one left goes with it (UX-5-2). */
  set current(path: string) {
    if (path !== this.#current) this.#notices.leave(this.#current);
    this.#current = path;
  }
  opened = $state.raw<Opened>();
  #openTicket = 0;
  /** Polls the open file (not main.typ, which Go watches) while it is shown. */
  #watch: ReturnType<typeof setInterval> | undefined;
  /** The version the open file had when last read (its ETag). */
  #version: string | null | undefined;
  /** GF-4: the looks of the view at the open file, and whether she was told that it is gone. */
  readonly #looks = new GoneLooks();
  #goneSaid = false;
  #checking = false;

  /**
   * Shows `result`. A file shown on its text gets its document once built (OP1): the history, the
   * presence and the K1 readers see it from then on; its view stays mounted on the same text.
   */
  #show(result: Opened): void {
    this.opened = result;
    const { pending } = result;
    const shown = (handle?: DocHandle<Doc>): undefined => {
      if (!pending || this.opened?.pending !== pending) return;
      const { handle: _, ...rest } = this.opened;
      this.opened = handle ? { ...rest, handle } : rest;
    };
    this.#unshow?.();
    const stops = [
      markDocBuilt(result),
      pending?.onReady(shown),
      pending?.onTakenBack(() => shown()),
    ];
    this.#unshow = () => {
      for (const stop of stops) stop?.();
    };
  }

  #unshow: (() => void) | undefined;

  /** Only the latest file click may install its projection. */
  async openFile(path: string): Promise<void> {
    // A file on its way or refused has a row and no file yet: it opens on where it stands (AR-7).
    if (!this.files.some((file) => file.path === path) && !arrivalRow(this.arrival, path)) return;
    await this.#openAt(path, path === entryPath() ? undefined : this.nodeOf(path));
  }

  /** The node of the file shown, and a number that changes at each opening, never at a rename (FO-9). */
  #node: string | undefined;
  viewId = $state(0);

  /** MF-5: opens the file of a node, wherever it is now. */
  async openNode(node: string): Promise<void> {
    const path = this.pathOfNode(node);
    if (path === undefined) {
      notice.showLive(() => t("file.absent"));
      return;
    }
    await this.#openAt(path, path === entryPath() ? undefined : node);
  }

  /** The node whose document `url` is, once bound here: FileDocs' answer. */
  nodeOfDocument(url: string | undefined): string | undefined {
    return this.#fileDocs?.nodeOfUrl(url);
  }

  /** FO-9: the view follows its node; a file just published gives its view a node. Called when FileDocs changed. */
  followNode(): void {
    if (this.current === entryPath()) return;
    // The document shown says it first: a file not shared may have become a node's elsewhere, its old name another's.
    // Of a file gone (GF-4), the node under its name is another file's.
    if (!this.opened?.gone)
      this.#node ??= this.nodeOfDocument(this.opened?.handle?.url) ?? this.nodeOf(this.current);
    if (this.#node === undefined) return;
    const path = this.pathOfNode(this.#node);
    if (path === undefined || path === this.current) return;
    if (!this.opened?.handle) {
      void this.#openAt(path, this.#node);
      return;
    }
    this.current = path;
    this.#version = undefined;
  }

  /** The rename that FM1c-3's interface will make (instrumented builds). */
  renameFile(path: string, name: string): void {
    const node = this.nodeOf(path);
    if (!node) throw new Error(`no node at ${path}`);
    if (this.#indexHandle) renameNode(this.#indexHandle, node, name);
  }
  #indexHandle: DocHandle<IndexDoc> | undefined;

  /** `seen`: the version and the text of `at` just read, not read a second time. */
  async #openAt(
    at: string,
    node: string | undefined,
    seen?: { version: string; read: { text: string } },
  ): Promise<void> {
    let path = at;
    const ticket = ++this.#openTicket;
    clearInterval(this.#watch);
    this.#goneSaid = false;
    if (path === entryPath()) {
      this.current = path;
      this.#node = undefined;
      this.viewId++;
      this.opened = undefined;
      // A file shown on its text: its document is not built for nothing (OP1).
      this.#fileDocs?.leave();
      void tick().then(() => this.#fileDocs?.release());
      this.#size.follow(this.file.handle);
      const big = this.#bigs.get(path);
      this.big = big === undefined ? undefined : { text: big };
      void this.refreshInfo();
      return;
    }
    // The file shown stays whole until the new one is read: the name and the content change
    // together, so no frame shows no file (the status bar's caret, words and language blinked).
    let version = seen ? seen.version : await this.#versionOf(path);
    let result = await this.#view(path, seen?.read);
    for (;;) {
      if (ticket !== this.#openTicket) return;
      const now = (node && this.pathOfNode(node)) ?? path;
      if (now === path) break;
      path = now;
      version = await this.#versionOf(path);
      result = await this.#view(path);
    }
    this.current = path;
    this.#node = node;
    // GF-1: the very text shown already (a first edit came back to its file, or was shared meanwhile) keeps its view.
    const was = this.opened;
    const same = result.pending
      ? result.pending === was?.pending
      : result.handle !== undefined && result.handle === was?.handle;
    if (!same) this.viewId++;
    // The editor mounted on her pending text stays bound to it.
    this.#show(same && was?.pending ? { ...result, pending: was.pending } : result);
    this.#version = version;
    if (typeof version === "string") this.#looks.look(path, true);
    this.#size.follow(this.file.handle);
    const big = this.#bigs.get(path);
    this.big = big === undefined ? undefined : { text: big };
    // Polled for an outside edit or a deletion; a published file's edits are merged instead (ED-8).
    this.#watch = setInterval(() => void this.#checkOpened(ticket), LOOK_MS);
    this.#refreshFiles();
    void this.refreshInfo();
    // The new view is mounted after this tick: a closed unpublished file's document can go.
    void tick().then(() => this.#fileDocs?.release());
  }

  /**
   * How path opens: read (see {@link #load}), then, for a text file that fits a document, on its
   * own document, editable (ED-12); opening shares nothing (ED-2). A text too big for a document
   * keeps the read-only path of ADR 0026/0028.
   */
  async #view(path: string, seen?: { text: string }): Promise<Opened> {
    const loaded = await this.#load(path, seen);
    const docs =
      loaded.text !== undefined && !tooBigToEdit(loaded.text.length) ? this.#fileDocs : undefined;
    if (docs) await docs.ready;
    // The text read once (OP1): FileDocs opens on it, never reads the file again.
    const view = docs && loaded.text !== undefined ? await docs.open(path, loaded.text) : undefined;
    const { opening, read } = loaded;
    if (view?.pending) return { opening, read, pending: view.pending, readOnly: view.readOnly };
    if (view?.handle) return { opening, handle: view.handle, readOnly: view.readOnly };
    if (view?.optedOut) return { ...loaded, readOnly: true, optedOut: true };
    return view ? { ...loaded, readOnly: true } : loaded;
  }

  /**
   * Reads path for its view. Its type comes from its name; a type kept as bytes is not read here
   * (its viewer reads what it needs), anything else is read as text, and what Go finds in the
   * bytes decides how it opens (ADR 0027 rule 6).
   */
  async #load(path: string, seen?: { text: string }): Promise<Opened> {
    const choice = viewChoice.typeFor(this.project, path);
    if (!registry.needsContent(path, { choice }))
      return { opening: registry.open(path, { choice }) };
    const read = seen ?? (await this.#readText(path));
    markStep(OPEN_STEPS.read);
    if (typeof read === "object") {
      const firstLine = read.text.slice(0, 512).split("\n", 1)[0];
      const opening = registry.open(path, { choice, content: "text", firstLine });
      this.#learn(path, opening);
      return { opening, text: read.text, read: read.text };
    }
    const opening = registry.open(path, { choice, content: "binary" });
    if (read === "binary") this.#learn(path, opening);
    if (read === "large") return { opening, large: true };
    return read === "binary" ? { opening } : { opening, failed: true };
  }

  /**
   * What Go found reading a project file as text: the text, "binary" when its bytes are not text,
   * "large" when a text is over what a document holds, undefined when it cannot be read.
   */
  async #readText(path: string): Promise<{ text: string } | "binary" | "large" | undefined> {
    try {
      const response = await assetFetch(`/project-text?path=${encodeURIComponent(path)}`);
      if (response.status === 415) return "binary";
      if (response.status === 413) return "large";
      return response.ok ? { text: await response.text() } : undefined;
    } catch {
      return undefined;
    }
  }

  /** The types Go's reading gave to names no type claims (a README is text once read). */
  #known = $state.raw<ReadonlyMap<string, string>>(new Map());

  #learn(path: string, opening: Opening): void {
    if (registry.typeOf(path) || this.#known.get(path) === opening.type.id) return;
    this.#known = new Map(this.#known).set(path, opening.type.id);
  }

  /**
   * The type of a project file: the person's choice for it, else what its name says, else what
   * reading it showed. Undefined for an unknown name not yet read (the generic icon).
   */
  fileTypeOf(path: string): FileType | undefined {
    const choice = viewChoice.typeFor(this.project, path);
    return registry.typeOf(path, { choice }) ?? registry.fileType(this.#known.get(path) ?? "");
  }

  /** An image of the project as a data URL (Go serves only its closed list of image types). */
  async readImage(path: string): Promise<string | undefined> {
    try {
      const response = await assetFetch(`/project-image?path=${encodeURIComponent(path)}`);
      return response.ok ? await response.text() : undefined;
    } catch {
      return undefined;
    }
  }

  /** The version Go reports for path: null once it is gone, undefined when it cannot tell. */
  async #versionOf(path: string): Promise<string | null | undefined> {
    try {
      const response = await assetFetch(`/project-text?path=${encodeURIComponent(path)}`, "HEAD");
      if (response.status === 404) return null;
      return response.ok ? (response.headers.get("ETag") ?? undefined) : undefined;
    } catch {
      return undefined;
    }
  }

  /**
   * Follows the open file: a new version is read again. A file deleted or renamed outside Inkwell stays in view, and
   * the keyboard with it (GF-4): what she types on never lands in another file. Judged at each look: one shared here
   * keeps its document, where her words go; any other is read-only from this call on, until it is back or she opens
   * another file.
   */
  async #checkOpened(ticket: number): Promise<void> {
    if (this.#checking || document.hidden) return; // nobody reads it: looked at again once it is shown
    this.#checking = true;
    try {
      const path = this.current;
      // Seen before Go is asked: its copy may be written, and its row go, before the answer is judged.
      const coming = arrivalRow(this.arrival, path);
      const version = await this.#versionOf(path);
      if (ticket !== this.#openTicket) return;
      // A file on its way, or refused, has a row and no file yet (AR-2, AR-10): it is not gone.
      if (version === null && (coming ?? arrivalRow(this.arrival, path))) return;
      if (path !== this.current) return;
      if (version === null) {
        // Moving: its new path comes with the tree.
        const doc = this.#indexHandle?.doc();
        if (this.#node && movedFrom(doc, this.handle?.url, this.#node, path)) return;
        if (!this.#looks.look(path, false)) return;
        const shared = this.#fileDocs?.paths.includes(path) === true;
        // The other file under its name left too: the view says of hers what it said first.
        if (this.opened?.gone === "replaced") this.#show({ ...this.opened, gone: "absent" });
        else if (!shared && !this.opened?.gone) this.#holdGone(path);
        this.#version = null; // back, even as it was, it is a new version
        // Said once: of a shared one, the banner of its document says it, with « Recréer ».
        if (this.#goneSaid) return;
        this.#goneSaid = true;
        if (!shared) notice.showLive(() => t("file.gone", { name: path }));
        await this.refreshFiles();
        return;
      }
      if (version === undefined) return;
      this.#looks.look(path, true);
      this.#goneSaid = false;
      if (version === this.#version) return;
      if (this.opened?.gone) await this.#knowAgain(ticket, path, version);
      // Published: Go reports the edit and FileDocs merges it (ED-8), nothing is read here.
      else if (this.#fileDocs?.paths.includes(path)) this.#version = version;
      else {
        const result = await this.#view(path);
        if (ticket !== this.#openTicket) return;
        this.#version = version;
        this.#show(result);
      }
    } finally {
      this.#checking = false;
    }
  }
  /**
   * GF-4: a new `version` under the name of the view of a file gone. Its text is read, once: the file is back when it
   * holds the text the view knows it by, or the very text the view shows, and opens again. Any other is another file,
   * which only her own gesture opens. No text, no answer: nothing is decided, and it is looked at again.
   */
  async #knowAgain(ticket: number, path: string, version: string): Promise<void> {
    const known = this.opened?.read;
    const read = known === undefined ? undefined : await this.#readText(path);
    if (ticket !== this.#openTicket || !this.opened?.gone) return;
    if (known !== undefined && read === undefined) return;
    const now = typeof read === "object" ? read : undefined;
    if (known !== undefined && now?.text !== known && now?.text !== this.opened.text) {
      this.#version = version;
      if (this.opened.gone !== "replaced") this.#show({ ...this.opened, gone: "replaced" });
      return;
    }
    await this.#openAgain(path, now && { version, read: now });
  }
  /** Opens the file `path`, gone, in the view that stayed: her place stays too, unless she left meanwhile (GF-4). */
  async #openAgain(
    path: string,
    seen?: { version: string; read: { text: string } },
  ): Promise<void> {
    const restore = holdPlace();
    const opened = this.#openAt(path, this.nodeOf(path), seen);
    const ticket = this.#openTicket;
    await opened;
    if (ticket === this.#openTicket) await restore();
  }
  /** GF-4: the view of the file `path`, gone: its text as it is now, read-only; her unsaved keys go to her outbox. */
  #holdGone(path: string): void {
    const was = this.opened;
    if (!was) return;
    const doc = was.handle?.isReady() ? was.handle.doc() : undefined;
    const text = was.pending?.text() ?? (isFileDoc(doc) ? doc.text.toString() : was.text);
    const { handle: _, pending: __, ...rest } = was;
    // Shared, what was read when it opened is old by now: the file is known by what its view shows.
    const read = this.#node ? text : (was.read ?? text);
    const restore = holdPlace();
    this.#show({
      ...rest,
      ...(text !== undefined && { text }),
      read,
      readOnly: true,
      gone: "absent",
    });
    void restore();
    void this.#fileDocs?.fileGone(path);
  }
  /** FD-4 « Fichier parti »: « Recréer »: the file `path` is made again with the text of hers that waits for it. */
  async recreateGone(path: string): Promise<"made" | "taken"> {
    try {
      const made = (await this.#fileDocs?.recreateGone(path)) ?? "made";
      // Her gesture: the file made again opens, whatever it holds (several texts may have been joined).
      if (made === "made" && path === this.current && this.opened?.gone)
        await this.#openAgain(path);
      return made;
    } finally {
      await this.refreshFiles();
    }
  }
  /** FD-4 « Fichier parti »: « Oublier ce texte »: the `text` of hers that waits for the file `path` is erased. */
  async forgetGone(path: string, text: string): Promise<void> {
    await this.#fileDocs?.forgetGone(path, text);
  }
  /** The project's files, for the sidebar and the Insert menu. */
  files = $state.raw<ProjectFile[]>([]);
  /** The question « Resynchroniser » asks before a folder rule shares files (FM1A5-3), while it is open. */
  resyncAsk = $state.raw<(ResyncQuestion & { answer(yes: boolean): void }) | undefined>();
  /** How the current file is stored on disk; undefined until Go has written it. */
  fileInfo = $state.raw<FileInfo | undefined>();

  #rosterTicket = 0;
  /** ED1: the project's text files, each its own document; undefined before a root opens. */
  #fileDocs = $state.raw<FileDocs | undefined>();
  /** The banners of the files (ED-13, ED-14, ED-17), for FileBanners. */
  fileBanners = $state.raw<FileBanner[]>([]);
  /**
   * Bumped each time FileDocs changes (`onChange`). FileDocs binds and places nodes outside Svelte state, so what
   * reads its nodes (`nodeOf`, `pathOfNode`) reads this too, to follow a bind or a placement (PF-2, PF-3).
   */
  #filesRevision = $state(0);
  /** BN-11: the replacement of a file published from her disk, which « Annuler » takes back (toast). */
  replaced = $state.raw<Replaced | undefined>();
  /** BN-13, BN-14: what the toast of a blob file tells besides {@link replaced}. */
  blobToast = $state.raw<BlobToast | undefined>();
  /** The life of {@link blobToast}: its toast holds it while hovered or focused. */
  toastLife = $state.raw<ToastLife | undefined>();
  /** The life of {@link replaced}'s « Annuler » offer, held the same way. */
  undoLife = $state.raw<ToastLife | undefined>();
  /** BN-14: the blob files another device replaced, lines of « Activité », newest first. */
  blobActivity = $state.raw<readonly BlobActivity[]>([]);
  /** The paths of the project's blob files (BN-12), as FileDocs placed them. */
  blobPaths = $state.raw<ReadonlySet<string>>(new Set());
  /** BN-12: the versions of the file shown when it is a blob file, newest first. */
  #shownVersions = $state.raw<{ path: string; list: BlobVersion[] } | undefined>();
  /** Who added the file shown, for its history (ED1, decision 7); undefined for main.typ. */
  genesisAuthor = $state.raw<{ hash: string; claim: DeviceClaim | undefined } | undefined>();
  #admitted = new AdmittedSet();
  /** The scope the sync indicator counts documents of: the admitted set, or a test's own. */
  #scope: AdmittedSet = this.#admitted;
  #loader: BootstrapLoader | undefined;
  #offAdmission: (() => void) | undefined;
  #repo: Repo | undefined;
  get repo(): Repo | undefined {
    return this.#repo;
  }

  #adapter: WailsNetworkAdapter | undefined;
  #storage: GoStorageAdapter | undefined;
  /**
   * The followed files of this page: main.typ's and each ED1 file's projection and merge, one
   * mechanism for all (store/follow.ts), and the outside-edit reports for a file not yet followed.
   */
  #followers = new Followers();
  #main: Follower | undefined;
  get #projection(): Projection | undefined {
    return this.#main?.projection;
  }
  /** The files grown too big to take in (ADR 0028), by path, read from the disk. */
  #bigs = new Map<string, string>();
  #marksTimer: ReturnType<typeof setTimeout> | undefined;
  #offPageGone: (() => void) | undefined;

  #projectWaits = new Set<() => void>();
  #generation = 0;
  #offScope: (() => void) | undefined;

  /**
   * True from the confirmation of a project change until the page has left, or until its edits
   * could not be saved: the text is read-only meanwhile (PC1, rule N-15).
   */
  leaving = $state(false);
  closing = $state(false);
  authorizeProjectLeave: (() => Promise<boolean> | undefined) | undefined;
  #closeFocus: HTMLElement | undefined;
  #storeStarted = false;
  /**
   * The accepted invitation Go holds until the person confirms (PC1b, J-2): the joined document
   * and the folder it gets, as Go named them, and the folder of the text open now, "" when the
   * person has no text of their own (a first launch). Undefined when nothing is held.
   */
  joinOffer = $state<{ title: string; folder: string; current: string } | undefined>();
  /**
   * True once a held invitation was dropped, until the next « Rejoindre »: an invitation is used
   * once, so its text is of no use any more and the page asks for a new one (PC1b, J-2).
   */
  joinCancelled = $state(false);
  /**
   * Whether the document open before the join that made this folder can be returned to: on the
   * waiting page while the join waits (PC1b, J-2), in the main menu once it completed (J-9).
   */
  canReturn = $state(false);

  /**
   * Leaves this page for the one at `to` before a project change is asked of Go (PC1, rule N-15):
   * the text becomes read-only, the edits and the pending file write are saved (at most
   * {@link LEAVE_FLUSH_MS}), the repo is closed (the same time at most), then the page is replaced. This page asks Go for
   * nothing: the next one does. When the edits cannot be saved in time, nothing is sent, the text
   * is unlocked and the person is told; the answer is then false. Best effort: what makes sure no
   * write is lost or misapplied is Go's drain (rule N-16).
   */
  async leave(
    to: string,
    kind: LeaveKind = "takeOver",
    navigate: (url: string) => void = (url) => location.replace(url),
  ): Promise<boolean> {
    if (this.leaving || this.closing) return false;
    const nativeApproval = this.authorizeProjectLeave?.();
    if (nativeApproval && !(await nativeApproval)) return false;
    this.leaving = true;
    if (!nativeApproval && !(await this.flushBeforeRestart())) {
      this.leaving = false;
      this.#rightsMoved(); // what her right was thought gone for is shared now (FD-4)
      notice.showLive(() => t("change.flushFailed"), "alert");
      return false;
    }
    await this.closeBeforeRestart();
    markLeave(kind); // the next page asks Go only after this confirmed leave (rule N-9)
    navigate(to);
    return true;
  }

  private async flushBeforeRestart(): Promise<boolean> {
    let timer: ReturnType<typeof setTimeout> | undefined;
    try {
      await Promise.race([
        Promise.all([this.#repo?.flush(), this.#autoProjectionFlush()]),
        new Promise<never>((_, reject) => {
          timer = setTimeout(() => reject(new Error("flush deadline")), LEAVE_FLUSH_MS);
        }),
      ]);
      return true;
    } catch {
      return false;
    } finally {
      clearTimeout(timer);
    }
  }

  /** Writes the file now unless saving waits for Ctrl+S, where a departure leaves it as it is. */
  #autoProjectionFlush(): Promise<void> | undefined {
    // Every file of the project: what a close or a project change keeps (WC1 W-2).
    return settings.saveMode === "manual" ? undefined : this.writeAll();
  }

  private async closeBeforeRestart(): Promise<void> {
    // The navigation goes ahead once the close is bounded. Go drains the bridge as well.
    let closing: ReturnType<typeof setTimeout> | undefined;
    await Promise.race([
      this.stop().catch(() => undefined),
      new Promise<void>((resolve) => {
        closing = setTimeout(resolve, LEAVE_FLUSH_MS);
      }),
    ]);
    clearTimeout(closing);
  }

  /**
   * Saves what was typed, now: the keys still waiting for the paint into their documents, then every
   * changed document to the store, without automerge-repo's save pause, so that a page that goes
   * right after a keystroke loses nothing (SAV-03b). Runs as the page goes (pagehide, or hidden).
   * Native close uses {@link saveForClose}, which propagates an unconfirmed write.
   */
  async saveNow(): Promise<void> {
    flushAllTyped();
    this.#keepUnstored();
    const repo = this.#repo;
    if (repo)
      await (this.#journal ? this.#journal.flush(repo) : repo.flush()).catch(() => undefined);
  }

  /**
   * The one page-end step of both saves (`saveNow` on pagehide or when hidden, `saveForClose` at
   * the window's close, WC1), synchronous: what Go may not have stored yet of the documents goes to
   * the journal first (store/journal.ts, SAV-03b), then the keystrokes whose document is not built
   * yet to their safety copies (FO-3), which take the room left in the tab's session. The flush that
   * follows starts in the same tick, in the event's own microtasks (E2E1).
   */
  #keepUnstored(): void {
    if (this.#repo) this.#journal?.write(this.#repo);
    this.#fileDocs?.writeNow();
  }

  /**
   * A page that never started its store can confirm an empty editing cut. `pendingNames`, when given, holds the names of
   * the waits not settled yet (`flush`, `writes`, `projection`): the native walk's probe reads it when the save
   * outlasts its bound (block DW1).
   */
  async saveForClose(signal: AbortSignal, pendingNames?: Set<string>): Promise<boolean> {
    const repo = this.#repo;
    const storage = this.#storage;
    this.closing = true;
    const focus = document.activeElement;
    this.#closeFocus = focus instanceof HTMLElement ? focus : undefined;
    this.#closeFocus?.blur(); // finish a native input-method composition
    document.body.inert = true;
    if (!this.#storeStarted) return false;
    if (!repo || !storage) throw new Error("workspace is not ready to save");
    await tick();
    signal.throwIfAborted();
    await flushCloseBuffers();
    signal.throwIfAborted();
    flushAllTyped(true);
    this.#keepUnstored();
    const ready = Object.values(repo.handles)
      .filter((handle) => handle.isReady())
      .map((handle) => handle.documentId);
    // In automatic saving the file is part of what a close keeps (WC1 W-2). Its write never
    // rejects: a refused one keeps its banner, and the next open writes the stored text again.
    // `writes` awaits every write in flight, an aborted hold's included; a document save another
    // save of the same document superseded is excused there (GoStorageAdapter.pendingWrites, WC1h).
    // A rejection names its wait, and is passed on even when the hold was aborted meanwhile, so
    // that ClosePage logs it under its own attempt.
    await awaitCloseWaits(
      holdWaits(
        () => storage.pendingWrites(),
        () => repo.flush(ready),
        () => this.#autoProjectionFlush(),
      ),
      pendingNames,
    );
    signal.throwIfAborted();
    return true;
  }

  async goodbyeForClose(attempt: number, signal: AbortSignal): Promise<void> {
    if (!this.#adapter) throw new Error("presence stream unavailable");
    pauseClosePresence();
    await this.#adapter.flushPresence(attempt, signal);
  }

  resumeAfterClose(): void {
    resumeClosePresence();
    this.closing = false;
    document.body.inert = false;
    this.#closeFocus?.focus();
    this.#closeFocus = undefined;
    this.#rightsMoved();
  }

  async stop(): Promise<void> {
    this.#offPageGone?.();
    this.#offPageGone = undefined;
    this.#generation++;
    this.#openTicket++;
    clearInterval(this.#watch);
    for (const cancel of this.#projectWaits) cancel();
    this.#offScope?.();
    this.#offScope = undefined;
    // No root will be read any more: what is held is judged, never held for good (AH-5).
    this.#admitted.settle(this.#admitted.epoch);
    this.#offAdmission?.();
    this.#offAdmission = undefined;
    this.#size.stop();
    this.#loader = undefined;
    clearTimeout(this.#marksTimer);
    this.#followers.stop();
    this.#main = undefined;
    clearInterval(this.#journalTimer);
    this.#journal = undefined;
    this.resyncAsk?.answer(false); // the question is about the files that are left
    this.#fileDocs?.stop();
    // Edits typed before their file's document was built are written before the repo shuts down.
    const written = this.#fileDocs?.written().catch(() => undefined);
    this.#fileDocs = undefined;
    const repo = this.#repo;
    this.#repo = undefined;
    this.#adapter = undefined;
    const storage = this.#storage;
    this.#storage = undefined;
    this.handle = undefined;
    this.#arrival = undefined;
    this.#arrivalStale = true;
    this.#arrivalFloor = this.#arrivalAsks + 1;
    this.#treeDue = false;
    this.quotaLater = false;
    this.#display.reset();
    this.syncSlow = false;
    this.peerSync = {};
    this.waitingFor = undefined;
    this.canReturn = false;
    this.joinCancelled = false;
    try {
      await written;
      await repo?.shutdown();
    } finally {
      storage?.close();
    }
  }

  async start(): Promise<void> {
    const generation = ++this.#generation;
    const id = await Session.LocalPeer();
    if (generation !== this.#generation) return;
    this.myId = id;
    void this.refreshStanding();
    if (!this.myName) this.setName(this.#neutralName());

    const adapter = new WailsNetworkAdapter(() => Stream("net") as unknown as SocketLike, {
      admitted: this.#admitted.has,
      known: () => this.#admitted.known,
      ready: (id) =>
        Object.hasOwn(this.#repo?.handles ?? {}, id) &&
        !!this.#repo?.handles[id as DocumentId]?.inState(["ready", "requesting", "unavailable"]),
      load: (id) => this.#loader?.ensure(id),
      onDrop: (reason) => console.warn("bridge: dropped frame:", reason),
      fileAnchor: (doc) => {
        const docs = this.#fileDocs;
        return docs?.isFileDocument(doc)
          ? { actor: docs.genesisActor, isGenesis: (c) => docs.isGenesis(doc, c) }
          : undefined;
      },
    });
    adapter.onLinks((list) => {
      links.set(list);
      this.refreshSync();
    });
    links.syncCounts = (peer) => adapter.syncCounts(peer);
    adapter.onSealed(() => {
      this.sealed = true;
    });
    const storage = new GoStorageAdapter(() => Stream("store") as unknown as SocketLike);
    // A blob path's notice is FileDocs' (its state is asked, BN-8, §14.8); any other is its follower's.
    storage.onExternal((name) =>
      this.#fileDocs ? this.#fileDocs.notify(name) : this.#followers.notify(name),
    );
    // Go took a project change while this page still wrote: the write is refused, never lost in
    // silence (PC1, rule N-16).
    storage.onLeaving(() => notice.showLive(() => t("change.flushFailed"), "alert"));
    // A newer page took the store: this one stays down and says so, once (ADR 0020, RT1 rule C-2).
    watchSuperseded(storage);
    this.#storage = storage;
    this.#storeStarted = true;
    // AR-1: asked at the start, after each tree and after each push, never on a timer.
    storage.onProgress(() => void this.#askArrival());
    void this.#askArrival();
    const repo = new Repo({
      peerId: id as PeerId,
      network: [adapter],
      storage,
      isEphemeral: true,
      shareConfig: shareAdmitted(this.#admitted),
    });
    this.attach(adapter, repo);
    // The page may go at any time after a keystroke (a reload, a navigation): its writes start now,
    // before the page's timers die. The writes run in the event's microtasks, so they are sent.
    const gone = (e: Event) => {
      if (e.type === "pagehide" || document.visibilityState === "hidden") void this.saveNow();
    };
    this.#offPageGone?.();
    window.addEventListener("pagehide", gone);
    document.addEventListener("visibilitychange", gone);
    this.#offPageGone = () => {
      window.removeEventListener("pagehide", gone);
      document.removeEventListener("visibilitychange", gone);
    };

    this.#loader = new BootstrapLoader(this.#repo as Repo, this.#admitted, () => adapter.drain());
    // First: a scope change restarts the sessions and judges what is held before the repo shares
    // anew or the loader starts (AH-2, AH-6).
    const offBind = bindScope(this.#admitted, adapter);
    const offShare = this.#admitted.onChange(() => {
      const repo = this.#repo;
      if (repo) pullAdmitted(repo, this.#admitted.ids, (id) => this.#loader?.ensure(id));
    });
    this.#offScope = () => {
      offBind();
      offShare();
    };

    observeSaveNow(() => this.saveNow());
    observeVariantHeads(
      () => this.handle,
      () => this.#repo,
    );
    observeCoverageStats(() => adapter.coverageStats);
    observeSession(
      () => Session.StartupID(),
      () => ({ signers: adapter.attestedSigners, peers: [...this.peers] }),
    );
    await this.openStart(generation);
  }

  /**
   * Opens the document this start shows: the one of the join the folder waits for (PC1b), else
   * the recorded one, else a fresh one. While a join waits, no document is ever created: the
   * joined list would get a root that is not the inviter's (rule J-2).
   */
  async openStart(generation = this.#generation): Promise<void> {
    const repo = this.#repo;
    if (!repo) throw new Error("workspace not started");
    // Each exit that opens no root settles this epoch, so held messages are judged (AH-5); a root
    // opened meanwhile is a newer epoch, which this never settles.
    const epoch = this.#admitted.epoch;
    const openNone = () => this.#admitted.settle(epoch);
    const pending = await Session.PendingJoin();
    if (generation !== this.#generation) return;
    // The way back to the document open before the join, waiting or not (PC1b, J-2 and J-9).
    this.canReturn = pending.canReturn ?? false;
    if (pending.waiting) {
      // No root until the join is complete: known and empty meanwhile; the join's root is a new
      // epoch, whose sessions start over (AH-6).
      openNone();
      return this.#resumeJoin(pending, generation);
    }
    const saved = (await Projects.Current()).RootURL;
    if (generation !== this.#generation) return;
    // DU-3 (spec §9.2.4): a recorded root outside DU-1 is no root; A-1 below decides what replaces it.
    const savedRoot = rootOf(saved);
    if (savedRoot) {
      try {
        await this.open(savedRoot);
        return;
      } catch {
        // A failed load says nothing of storage: only Go, which holds it, can tell (rule A-1).
      }
    }
    // An empty root has no document to lose; any other is replaced only once Go proves it absent.
    const state = saved ? await Projects.RootState().catch(() => "unknown") : "absent";
    if (generation !== this.#generation) return;
    // The saved document is still stored, or Go cannot tell: nothing is written (rule A-4).
    const unreadable = () => notice.show(t("start.rootUnreadable"), "alert");
    if (state !== "absent") {
      openNone();
      unreadable();
      return;
    }
    const created = rootOf(repo.create<Doc>({ text: "" }).url);
    if (!created) throw new Error("automerge-repo made a root outside DU-1");
    const fresh = created.url;
    if (saved) {
      try {
        await Projects.ReplaceMissingRoot(saved, fresh); // before open() records it (rule A-3)
      } catch {
        // Go refused: the root stays, and the document made to replace it goes with its chunks.
        repo.delete(fresh);
        openNone();
        unreadable();
        return;
      }
    }
    await this.open(created);
  }

  /**
   * Waits for the document of the join this folder was made for, for as long as needed, then
   * opens it (PC1b, rules J-1 and J-2). The root is the one the invitation stated, else the one
   * the inviter announces, and nobody else's: nothing signed states the root yet, and the first
   * one recorded binds the project for good, so another member of the joined list is not
   * listened to (Go refuses it too). Go is asked to consume the record
   * (`Session.CompleteJoin`) only once the repo holds the document and its flush returned: Go
   * records the root then, and before that no root is recorded at all. Whatever fails (the
   * inviter is away, Go does not hold the document yet) is tried again after
   * {@link JOIN_RETRY_MS}; meanwhile {@link waitingFor} names who is waited for.
   */
  async #resumeJoin(
    pending: { root: string; inviter: string; name: string; folder?: string; canReturn?: boolean },
    generation: number,
  ): Promise<void> {
    const inviter = pending.inviter as PeerId;
    // Never the neutral « Personne 12D3 »: every device id starts alike, it would name nobody.
    this.waitingFor = pending.name || this.knownName(inviter) || "";
    // The root, once known: kept from one try to the next. A recorded root outside DU-1 is none: the
    // inviter's announcement binds, as Go reads it too (DU-3, spec §9.2.4).
    let root = rootOf(pending.root);
    for (;;) {
      const repo = this.#repo;
      if (!repo || generation !== this.#generation) return;
      try {
        root ??= await this.#announcedRoot(inviter);
        // The project is announced before the root's epoch restarts the sessions (AH-6).
        this.#adapter?.setProject(root.url);
        this.#admitted.setRoot(root);
        const handle = await repo.find<Doc>(root.url);
        await repo.flush([handle.documentId]);
        await Session.CompleteJoin(root.url, inviter);
        break;
      } catch {
        if (generation !== this.#generation) return;
        await new Promise((resolve) => setTimeout(resolve, JOIN_RETRY_MS));
      }
    }
    // The record is consumed, once: what follows is an ordinary start on the recorded root.
    if (!root || generation !== this.#generation) return;
    // The folder is named when it is not the one the person read before the restart.
    const folder = pending.folder;
    notice.queueLive(() => (folder ? t("join.doneFolder", { folder }) : t("join.done")));
    try {
      await this.open(root);
    } finally {
      this.waitingFor = undefined;
    }
  }

  /**
   * SAV-03b: replays the edits the last page of this tab lost when it went (store/journal.ts),
   * before any view opens, then journals this page's edits from now on: a flush every 10 s at
   * most while a document changed, and the journal written in `pagehide`.
   */
  async #startJournal(repo: Repo, projectId: string): Promise<void> {
    const session = webSession();
    await SaveJournal.replay(repo, session, projectId).catch(() => 0);
    const storage = this.#storage;
    this.#journal = new SaveJournal({
      storage: session,
      project: projectId,
      ...(storage ? { pending: () => storage.pendingWrites() } : {}),
    });
    this.#journal.watch(repo);
    clearInterval(this.#journalTimer);
    this.#journalTimer = setInterval(() => {
      const r = this.#repo;
      const j = this.#journal;
      if (r && j?.changed(r)) void j.flush(r).catch(() => undefined);
    }, JOURNAL_FLUSH_MS);
  }
  #journal: SaveJournal | undefined;
  #journalTimer: ReturnType<typeof setInterval> | undefined;

  async open(root: RootRef): Promise<void> {
    if (!this.#repo) throw new Error("workspace not started");
    const url = root.url;
    const repo = this.#repo;
    this.#offAdmission?.();
    this.#offAdmission = undefined;
    // The project is announced before the root's epoch restarts the sessions (AH-6).
    this.#adapter?.setProject(url);
    const generation = this.#generation;
    // ED1: G, computed from the project id with no network (ADR 0030 §3); none without a project.
    const projectId = await Promise.resolve()
      .then(() => Session.ProjectID())
      .catch(() => "");
    const index = /^[0-9a-f]{64}$/.test(projectId)
      ? indexGenesis(fromHex(projectId), url)
      : undefined;
    // G is in the repo before it is admitted: the loader's find of it then returns it at once,
    // instead of asking the network for a document every device computes.
    const indexHandle = index ? await openGenesis<IndexDoc>(repo, index, this.#storage) : undefined;
    if (projectId) await this.#startJournal(repo, projectId);
    const handle = await openScope(
      this.#admitted,
      root,
      (at) => repo.find<Doc>(at),
      index?.documentId,
    );
    if (!handle || generation !== this.#generation) return;
    this.#openTicket++;
    clearInterval(this.#watch);
    this.current = entryPath();
    this.opened = undefined;
    const refresh = () => this.#admitted.refresh(handle.doc());
    handle.on("change", refresh);
    this.#offAdmission = () => handle.off("change", refresh);
    this.#variants = new Map();
    if (this.#main) this.#followers.unfollow(this.#main);
    this.#main = undefined;
    this.#notices.clear();
    this.handle = handle;
    this.big = undefined;
    this.#size.follow(this.file.handle);
    await Projects.SetRootURL(url);
    if (generation !== this.#generation) return;
    const storage = this.#storage;
    if (!storage) return;
    // Saving with Ctrl+S: the file keeps what it holds until asked, so dirty is known from it.
    const known =
      settings.saveMode === "manual"
        ? await storage.readProjection(entryPath()).catch(() => undefined)
        : undefined;
    this.#main = this.#followers.follow({
      ...this.#followOptions(entryPath(), storage),
      handle,
      known,
      legacyKey: `inkwell.sync.${url}.${MAIN_PATH}`,
      onDirty: () => {},
    });
    this.resyncAsk?.answer(false); // the question is about the files that are left
    this.#fileDocs?.stop();
    this.#fileDocs = undefined;
    if (indexHandle) this.#startFiles(repo, storage, url, fromHex(projectId), indexHandle);
  }

  /**
   * What following any project file reports to this page (main.typ and every ED1 file): its
   * outside-edit notice, its failed write (ProjectionBanner) and a text grown too big to take in
   * (ADR 0028), each for the file shown.
   */
  #followOptions(path: string, storage: GoStorageAdapter) {
    return {
      name: path,
      storage,
      policy: () => settings.externalPolicy,
      manual: () => settings.saveMode === "manual",
      saveDelayMs: () => settings.saveDelay * 1000,
      onNotice: (notice: Notice | null) => {
        // Kept by path (K3a): a hidden file's question is listed, and shown when the file opens.
        // The report of a merge is the moment's: none for a file not shown (UX-5-2).
        this.#notices.set(path, notice?.kind === "merged" && path !== this.current ? null : notice);
        if (path === this.current) this.#mark(notice);
      },
      onFailed: (err: unknown) => this.#fileFailed(path, err),
      onBig: (text: string | undefined) => {
        if (text === undefined) this.#bigs.delete(path);
        else this.#bigs.set(path, text);
        if (path === this.current) this.big = text === undefined ? undefined : { text };
      },
    };
  }

  /**
   * A file's write failed (or, with undefined, succeeded). The failure itself is kept by its
   * follower (Followers, K2), which ProjectionBanner and {@link unsavedOf} read; this only logs it.
   */
  #fileFailed(_path: string, err: unknown): void {
    if (err !== undefined)
      console.warn("projection:", err instanceof Error ? err.message : "failed");
  }

  /** ED1: G is imported and every text file of the project gets its own document. */
  #startFiles(
    repo: Repo,
    storage: GoStorageAdapter,
    root: AutomergeUrl,
    projectId: Uint8Array,
    index: DocHandle<IndexDoc>,
  ): void {
    const generation = this.#generation;
    const session = webSession();
    const disk: FileDisk = {
      readText: (path) => this.readFile(path),
      there: async (path) => {
        const version = await this.#versionOf(path);
        return version === undefined ? undefined : version !== null;
      },
      listPaths: async () => (await storage.listFiles()).map((f) => f.path),
      readProjection: (name) => storage.readProjection(name),
      writeProjection: (name, text, point) => storage.writeProjection(name, text, point),
      setSyncPoint: (name, point) => storage.setSyncPoint(name, point),
      readSyncPoint: (name) => storage.readSyncPoint(name),
      acknowledge: (name, point) => storage.acknowledge(name, point),
      claimText: (name, point, sum, doc, free) => storage.claimText(name, point, sum, doc, free),
      adoptInPlace: (name, point, sum, doc, aside, asideSum) =>
        storage.adoptInPlace(name, point, sum, doc, aside, asideSum),
      markNodeWritten: (name, doc) => storage.markNodeWritten(name, doc),
      settleClaim: (name, doc, outcome) => storage.settleClaim(name, doc, outcome),
      pendingClaims: () => storage.pendingClaims(),
      storeBlob: (path) => storage.storeBlob(path),
      claimBlob: (path, id, hash, size) => storage.claimBlob(path, id, hash, size),
      putBlob: (path, replace, ifBase) => storage.putBlob(path, replace, ifBase),
      blobState: (path) => storage.blobState(path),
      setReferenced: (hashes) => storage.setReferenced(hashes),
      writeBack: (name, sum, text) => storage.writeBack(name, sum, text),
      setOptOut: (name, set, folder) => storage.setOptOut(name, set, folder),
      liftPreview: (name, folder) => storage.liftPreview(name, folder),
      listFiles: () => storage.listFiles(),
      read: async (path) => {
        const read = await this.#readText(path);
        return typeof read === "object"
          ? read
          : read === "binary" || read === "large"
            ? read
            : undefined;
      },
      onListed: (cb) => storage.onListed(cb),
      onStored: (cb) => storage.onStored(cb),
      onDisplaced: (cb) => storage.onDisplaced(cb),
      ackDisplaced: (path, seq) => storage.ackDisplaced(path, seq),
      sendTree: async (entries) => {
        // The tree of a stopped project (a reconciliation that outlived stop) says nothing of the one open now.
        if (generation !== this.#generation) return storage.sendTree(entries);
        this.#arrivalFloor = Number.POSITIVE_INFINITY; // no answer counts while Go has not taken the tree
        this.#arrivalStale = true;
        this.refreshSync();
        try {
          return await storage.sendTree(entries);
        } finally {
          if (generation === this.#generation) {
            this.#arrivalFloor = this.#arrivalAsks + 1;
            void this.#askArrival();
          }
        }
      },
      setAside: (name, to, sum) => storage.setAside(name, to, sum),
      undoAside: (name, to, sum) => storage.undoAside(name, to, sum),
      reviveBlob: (hash) => storage.reviveBlob(hash),
      blobsHeld: (hashes) => storage.blobsHeld(hashes),
      owned: async (path) => (await storage.fileInfo(path).catch(() => undefined))?.owned === true,
    };
    const docs = new FileDocs({
      repo,
      projectId,
      me: this.myId,
      name: () => this.myName,
      actors: {
        has: (actor) => mineOf(index.url).has(actor),
        add: (actor) => rememberActor(index.url, actor),
      },
      people: () => ({
        present: this.names,
        nameOfPeer: (peer) =>
          this.roster.find((m) => m.devices.some((d) => d.peer === peer))?.name || undefined,
      }),
      root,
      disk,
      onTreeDue: (due) => {
        this.#treeDue = due;
        this.refreshSync();
      },
      // The files whose type is bytes are published as blob nodes (BN-6).
      usedByEntry: (path) => usedByEntry(textOf(this.handle?.doc()) ?? "", path),
      isBlob: (path) =>
        !registry.needsContent(path, { choice: viewChoice.typeFor(this.project, path) }),
      ...(this.#storage ? { storage: this.#storage } : {}),
      ...(session ? { session } : {}),
      onSeeded: (id, heads) => this.#journal?.known(id, heads),
      admitted: this.#admitted,
      locked: () => this.locked,
      // A close or a project change locks the files for a moment and takes no right from her.
      rightsKnown: () => this.rightsKnown && !this.closing && !this.leaving,
      manual: () => settings.saveMode === "manual",
      saveDelayMs: () => settings.saveDelay * 1000,
      policy: () => settings.externalPolicy,
      onChange: () => this.#refreshFiles(),
      onNotice: (path, notice) => this.#followOptions(path, storage).onNotice(notice),
      onFailed: (path, err) => this.#fileFailed(path, err),
      onBig: (path, text) => this.#followOptions(path, storage).onBig(text),
      held: heldForTest,
      onPublished: observePublished(),
      followers: this.#followers,
      // GF-4: a file gone has nothing to open: its view keeps its text, and the looks open it again once it is back.
      onReopen: (path) => {
        if (!this.opened?.gone || path !== this.current) void this.openFile(path);
      },
      ensure: (id) => this.#loader?.ensure(id),
    });
    this.#fileDocs = docs;
    this.#indexHandle = index;
    docs.start(index);
  }

  /** FO-9: she closed the banner that says where her text is. */
  dismissElsewhere(path: string): void {
    void this.#fileDocs?.dismissElsewhere(path);
  }

  /** Reads the files' banners and unsaved flags again (FileDocs changed). */
  #refreshFiles(): void {
    const docs = this.#fileDocs;
    this.#filesRevision++;
    this.followNode();
    this.fileBanners = docs?.banners ?? [];
    this.replaced = docs?.replaced;
    this.blobToast = docs?.toast;
    this.toastLife = docs?.toastLife;
    this.undoLife = docs?.undoLife;
    this.blobActivity = docs?.activity.slice() ?? [];
    this.blobPaths = docs?.blobPaths ?? new Set();
    const list = docs?.blobVersions(this.current);
    this.#shownVersions = list && { path: this.current, list };
    this.genesisAuthor = docs?.genesisAuthor(this.opened?.handle?.url);
  }

  /** BN-11 « Annuler » on the toast of a replacement published from her disk. */
  undoReplace(): Promise<void> {
    return this.#fileDocs?.undoReplace() ?? Promise.resolve();
  }
  /** Whether `path` is a blob file of the project, whose versions « Historique » lists (BN-12). */
  isBlobPath(path: string | undefined): boolean {
    return path !== undefined && this.blobPaths.has(path);
  }
  /** BN-12: the versions of the blob file `path` when it is the file shown, newest first; undefined otherwise. */
  blobVersions(path: string | undefined): BlobVersion[] | undefined {
    const shown = this.#shownVersions;
    return shown?.path === path ? shown?.list : undefined;
  }
  /** BN-12 « Versions précédentes »: the blob file `path` opens, with « Relire › Historique » on its versions. */
  async showVersions(path: string): Promise<void> {
    await this.openFile(path);
    openPanel(PANEL.history);
  }
  /** FM1b-6b: how many times Go's store said it gained a blob; the versions list asks `blobsHeld` again when it rises. */
  get blobsStored(): number {
    return this.#fileDocs?.stored ?? 0;
  }
  /** BN-12: which of these blobs (hex hashes, at most 256) this device's store holds, in one request. */
  blobsHeld(hashes: readonly string[]): Promise<boolean[]> {
    return this.#fileDocs?.blobsHeld(hashes) ?? Promise.resolve(hashes.map(() => false));
  }
  /** BN-13 « Revenir à cette version ». */
  restoreVersion(path: string, version: BlobVersion): Promise<boolean> {
    return this.#fileDocs?.restoreVersion(path, version) ?? Promise.resolve(false);
  }
  /** The toast of a blob file is closed (BN-13, BN-14). */
  closeBlobToast(): void {
    this.#fileDocs?.closeToast();
  }
  /** ED-14 « Garder le mien ». */
  keepMine(path: string): Promise<void> {
    return this.#fileDocs?.keepMine(path) ?? Promise.resolve();
  }
  /** ED-14 « Prendre la leur ». */
  takeTheirs(path: string): Promise<void> {
    return this.#fileDocs?.takeTheirs(path) ?? Promise.resolve();
  }
  /** ED-17 « Restaurer la version partagée ». */
  restoreShared(path: string): Promise<void> {
    return this.#fileDocs?.restore(path) ?? Promise.resolve();
  }
  /**
   * FD-6 « Ne pas synchroniser » on a file or a folder of this device: `{ok: false}` when the file
   * is already shared (IG-5: its new changes keep syncing). The file list is read again.
   */
  async optOut(path: string, folder = false): Promise<OptOutResult> {
    const result: OptOutResult = (await this.#fileDocs?.optOut(path, folder)) ?? {
      ok: false,
      reason: "shared",
    };
    await this.refreshFiles();
    return result;
  }
  /**
   * FD-6 « Resynchroniser »: lifts the rules covering `path`, asking through {@link resyncAsk} before a folder's
   * shares files ({@link FileDocs.resync}). Resolves to undefined when the person cancels. The listing is read
   * again even after a failure: a lift may have removed some rules.
   */
  async resync(path: string, folder = false): Promise<Resynced | undefined> {
    try {
      return await this.#fileDocs?.resync(path, folder, (ask) => this.#askResync(ask));
    } finally {
      await this.refreshFiles();
    }
  }
  #askResync(question: ResyncQuestion): Promise<boolean> {
    this.resyncAsk?.answer(false); // one question at a time: an older one is left without a yes
    return new Promise((resolve) => {
      const ask = {
        ...question,
        answer: (yes: boolean) => {
          if (this.resyncAsk === ask) this.resyncAsk = undefined;
          resolve(yes);
        },
      };
      this.resyncAsk = ask;
    });
  }
  /** ED-17 « Garder la mienne (non partagée) ». */
  keepUnshared(path: string): void {
    this.#fileDocs?.keep(path);
  }
  /** ED-17 « Partager ma version ». */
  shareMine(path: string): Promise<void> {
    return this.#fileDocs?.share(path) ?? Promise.resolve();
  }

  /** The lines an outside edit of the file shown brought in, marked in the gutter for a while. */
  #mark(notice: Notice | null): void {
    if (notice?.kind !== "merged" || notice.ranges.length === 0) return;
    this.marks = { id: notice.id, spans: notice.ranges };
    clearTimeout(this.#marksTimer);
    this.#marksTimer = setTimeout(() => {
      this.marks = null;
    }, MARKS_MS);
  }

  /** Writes the file now (Ctrl+S): in automatic saving too, at once instead of after the pause. */
  async save(): Promise<void> {
    // The file shown, deleted outside, is written again through its own follower (I-1).
    if (this.notice?.kind === "deleted") await this.#currentSync()?.recreate();
    // ED-10: Ctrl+S writes every changed file.
    await this.writeAll();
  }

  /** K2, the one « write all files »: every followed file's projection, the root's among them. */
  writeAll(): Promise<void> {
    return this.#followers.writeAll();
  }

  /** The save settings changed: apply them to what is waiting (manual to automatic writes at once). */
  saveSettingsChanged(): void {
    this.#projection?.reschedule();
    this.#fileDocs?.reschedule();
  }

  /** The outside-edit merge of the file shown: its follower's, the entry's as any other (K1). */
  #currentSync(): ExternalSync | undefined {
    return this.#followers.at(this.current)?.sync;
  }

  /** Takes the last outside edit back: only what it brought in, not what others typed since. */
  undoExternal(): void {
    if (this.locked) return; // a user action that writes: nothing while the rights are unknown (N-3)
    this.#currentSync()?.undo();
    clearTimeout(this.#marksTimer);
    this.marks = null;
  }

  /** Ctrl+Z: takes the outside edit back if it is the last thing that happened to the text. */
  undoWithKey(): boolean {
    if (this.keyUndoHooks.some((hook) => hook())) return true;
    if (!this.#currentSync()?.canKeyUndo || this.locked) return false;
    this.undoExternal();
    return true;
  }

  /** "Ask" answered with "Integrate". */
  integrateExternal(): Promise<void> {
    if (this.locked) return Promise.resolve(); // writes the outside text in: not while locked (N-3)
    return this.#currentSync()?.integrateAsked() ?? Promise.resolve();
  }

  /** « Garder la version du projet »: the file is written from the document (at the next save in manual mode). */
  keepOurs(): Promise<void> {
    return this.#currentSync()?.keepOurs() ?? Promise.resolve();
  }

  /** The file was deleted outside: write it again from the document. */
  recreate(): Promise<void> {
    return this.#currentSync()?.recreate() ?? Promise.resolve();
  }

  /** Closes the toast or banner; what it said stays done. */
  dismissNotice(): void {
    this.#notices.set(this.current, null);
  }

  /** The key a project's remembered layout is filed under. */
  get project(): string {
    return this.handle?.url ?? "";
  }

  /** Reloads the file list; the main document always shows, even before its first write. */
  async refreshFiles(): Promise<void> {
    if (!this.#storage) return;
    try {
      const files = await this.#storage.listFiles();
      this.files = files.some((f) => f.path === entryPath())
        ? files
        : [{ path: entryPath(), size: 0, main: true }, ...files];
    } catch (err) {
      console.warn("files:", err instanceof Error ? err.message : "failed");
    }
  }

  /** AR-1: asks Go about the files on their way. A file that stopped being awaited is listed before its row goes. */
  async #askArrival(): Promise<void> {
    const ask = ++this.#arrivalAsks;
    const generation = this.#generation;
    const late = () => generation !== this.#generation || ask < this.#arrivalAnswered;
    try {
      const next = arrivalOf(await Projects.BlobProgress());
      if (late()) return;
      const coming = new Set(next.awaited.map((f) => f.path));
      if (this.#arrival?.awaited.some((f) => !coming.has(f.path))) await this.refreshFiles();
      if (late()) return;
      this.#arrivalAnswered = ask;
      this.#arrival = next;
      this.#arrivalStale = ask < this.#arrivalFloor;
      this.refreshSync();
    } catch (err) {
      console.warn("arrival:", err instanceof Error ? err.message : "failed");
    }
  }

  /** AR-8 « Recevoir le reste »: the files over the quota are brought in. */
  async receiveRest(): Promise<void> {
    try {
      await Projects.ConfirmBlobs();
    } catch (err) {
      console.warn("arrival:", err instanceof Error ? err.message : "failed");
      notice.showLive(() => t("quota.receiveFailed"), "alert");
      return;
    }
    await this.#askArrival();
  }

  /** Reloads how the current file is stored (encoding, line ending). */
  async refreshInfo(): Promise<void> {
    if (!this.#storage) return;
    // Every file has its own encoding and line ending on this device (K1: the status bar follows
    // the file shown).
    const path = this.current;
    let info: FileInfo | undefined;
    try {
      info = await this.#storage.fileInfo(path);
    } catch {
      info = undefined;
    }
    // Another file may have been opened meanwhile: its own info stands.
    if (this.current === path) this.fileInfo = info;
  }

  /**
   * The document of the file at `path` on this device (K1): the root for the compile entry, its own
   * bound document for any other file; undefined for a file without one (read from the disk).
   */
  documentAt(path: string): DocHandle<FileDoc> | undefined {
    if (path === entryPath()) return this.handle as DocHandle<FileDoc> | undefined;
    return this.#fileDocs?.handleAt(path);
  }

  /** The text of a project file as UTF-8 with LF; undefined if absent, too large or not text. */
  async readFile(path: string): Promise<string | undefined> {
    const read = await this.#readText(path);
    return typeof read === "object" ? read.text : undefined;
  }

  /**
   * Whether `peer` may pilot a presentation: a writer or an admin of the signed member list, not
   * suspended. A device the list does not name may not. This is the check every device makes on
   * what it receives, so that a reader's messages never move anyone's slides.
   */
  canPilot(peer: string): boolean {
    void this.rolesVersion;
    return mayWrite(this.#adapter?.roleOf(peer));
  }

  /**
   * Why this device cannot edit: "notNamed" or "removed" (the member list does not name it, W58),
   * "reader" (its role), or "suspended" (an admin disconnected it); undefined when it can, or while
   * Go has not yet said.
   */
  get access(): "reader" | "suspended" | "notNamed" | "removed" | undefined {
    void this.rolesVersion;
    const me = this.#adapter?.roleOf(this.myId);
    return accessOf(me?.role, me?.suspended ?? false, this.standing);
  }

  /**
   * Whether the rights of this device are known: Go has said its standing and, for a member, has
   * reported its role (a device the list does not name gets no role, and none is waited for).
   */
  get rightsKnown(): boolean {
    void this.rolesVersion;
    if (this.standing === undefined) return false;
    if (this.standing !== "member") return true;
    return this.#adapter?.roleOf(this.myId) !== undefined;
  }

  /**
   * Whether the text cannot be changed now (W58a, N-3): until the rights are known, for every
   * project, so nothing typed before Go answers is saved or sent; then for whoever has an
   * {@link access} reason, and while the page leaves for a project change (PC1, N-15). A locked
   * editor still shows, selects and copies its text.
   */
  get locked(): boolean {
    // K8: a rights reason or a sealed list locks every file, main.typ too (ED-11).
    const reason = readOnlyReason({
      rightsKnown: this.rightsKnown,
      access: this.access,
      sealed: this.sealed,
    });
    return this.closing || this.leaving || locks(reason);
  }

  /**
   * What the invitation controls show: "loading" until Go has reported this device's role, then
   * "admin", "nonAdmin", or "notMember" (the list does not name this device, and no role will
   * come).
   */
  get inviteState(): "loading" | "admin" | "nonAdmin" | "notMember" {
    void this.rolesVersion;
    if (this.standing === "notNamed" || this.standing === "removed") return "notMember";
    const me = this.#adapter?.roleOf(this.myId);
    if (me === undefined) return "loading";
    return me.role === "admin" && !me.suspended ? "admin" : "nonAdmin";
  }

  /** Whether this device may make an invitation: only once Go has reported an admin who is not disconnected. */
  get mayInvite(): boolean {
    return this.inviteState === "admin";
  }

  /** Asks Go whether the member list names this device; the latest answer wins. */
  async refreshStanding(): Promise<void> {
    const ticket = ++this.#standingTicket;
    try {
      const [standing, canTakeOver] = await Promise.all([
        Session.Standing() as Promise<Standing>,
        Session.CanTakeOver(),
      ]);
      if (ticket !== this.#standingTicket) return;
      this.standing = standing;
      this.canTakeOver = canTakeOver;
      if (standing === "member") this.listPending = false;
    } catch {
      // Go does not answer (no project yet): the standing stays as it was.
    }
  }

  /** Asks Go for the people of the project (it changes when an admin acts, here or elsewhere). */
  async refreshRoster(): Promise<void> {
    const ticket = ++this.#rosterTicket;
    try {
      const list = ((await Session.Members()) ?? []) as unknown as Member[];
      // Answers can cross: only the latest question may set the list.
      if (ticket === this.#rosterTicket) this.roster = list;
    } catch {
      // Go does not answer (no project yet): the list stays as it was.
    }
  }

  /** Whether this device knows its role at all (Go has reported the member list). */
  get rolesKnown(): boolean {
    void this.rolesVersion;
    return this.#adapter?.roleOf(this.myId) !== undefined;
  }

  /** The name to show for a device: the one it announced, else a neutral one. */
  nameOf(peer: string): string {
    return this.knownName(peer) ?? `Personne ${peer.slice(0, 4)}`;
  }

  /**
   * The G node of the file at `path` (PF-1): the entry's is `mainNodeId(rootUrl)`, any other file's is the node
   * it is bound or placed at. Undefined while the file has none (PF-2: opted out, or not yet published).
   */
  nodeOf(path: string): string | undefined {
    if (path === entryPath()) return this.handle ? toHex(mainNodeId(this.handle.url)) : undefined;
    void this.#filesRevision; // follows a bind or a placement
    return this.#fileDocs?.nodeOfPath(path);
  }

  /** The path of the file whose G node is `node` on this device (PF-3), if G has it. */
  pathOfNode(node: string): string | undefined {
    return this.#nodePaths.get(node);
  }

  /** The name a device announced, now or earlier: someone let back in is not renamed. */
  knownName(peer: string): string | undefined {
    return this.names[peer] || this.#heard[peer] || undefined;
  }

  /**
   * The people present, from presence: a name once heard is remembered when they leave. « Where
   * each person is » is the root's presence alone (each person announces the path shown on the
   * root, K1): a file document's presence carries cursors only, so its list, `from` another
   * document, never replaces the project's (ED1 K review 2).
   */
  hearNames(
    /** `file` is a G node id (PF-1), not a path. */
    people: readonly { peerId: string; name: string; file?: string }[],
    from: DocHandle<unknown> | undefined,
  ): void {
    if (from !== this.handle) return;
    this.names = Object.fromEntries(people.map((p) => [p.peerId, p.name]));
    this.#peerNodes = Object.fromEntries(
      people.flatMap((p) => (p.file ? [[p.peerId, p.file] as const] : [])),
    );
    for (const p of people) if (p.name) this.#heard[p.peerId] = p.name;
  }

  /** The neutral name given at first start: every device id starts alike, so it names nobody. */
  #neutralName(): string {
    return `Personne ${this.myId.slice(0, 4)}`;
  }

  /** The name this person chose: empty while it is still the neutral one (what others read as « no name »). */
  get chosenName(): string {
    return this.myName === this.#neutralName() ? "" : this.myName;
  }

  setName(name: string): void {
    this.myName = name.trim().slice(0, 40);
    safeSet(NAME_KEY, this.myName);
  }

  /**
   * Wires the sync indicator to the network adapter and the repo: who is connected, what they
   * report, and (through `refreshSync`) the heads of my own documents. `start` calls it; tests
   * call it with their own pair and scope.
   */
  attach(adapter: WailsNetworkAdapter, repo: Repo, admitted: AdmittedSet = this.#admitted): void {
    this.#adapter = adapter;
    this.#repo = repo;
    this.#scope = admitted;
    adapter.onRoles(() => {
      this.rolesVersion++;
      this.#fileDocs?.rightsChanged();
      void this.refreshRoster();
      void this.refreshStanding();
      void this.refreshInvitation();
    });
    adapter.on("peer-candidate", ({ peerId }) => {
      this.peerUp(peerId);
      this.refreshSync();
    });
    adapter.on("peer-disconnected", ({ peerId }) => {
      this.peers = this.peers.filter((p) => p !== peerId);
      this.refreshSync();
    });
    adapter.onSync(() => this.refreshSync());
  }

  /**
   * Derives the sync state from what this device observes (W33): the heads heard from each
   * connected peer, my documents, the links. Called whenever one of them changes.
   */
  refreshSync(): void {
    const adapter = this.#adapter;
    const repo = this.#repo;
    // This version of automerge-repo emits no event for a new handle: hook the ones met here, and
    // follow their heads (a local edit must leave « Synchronisé » at once).
    for (const handle of Object.values(repo?.handles ?? {})) {
      if (this.#hooked.has(handle)) continue;
      this.#hooked.add(handle);
      handle.on("heads-changed", () => this.refreshSync());
      // A handle turns ready after the heads-changed that delivered its content: no event follows.
      void handle
        .whenReady()
        .then(() => this.refreshSync())
        .catch(() => {}); // deleted or timed out: nothing to show for it
    }
    const observed =
      adapter && repo
        ? observePeers(
            adapter,
            (id) => {
              const handle = Object.hasOwn(repo.handles, id)
                ? repo.handles[id as DocumentId]
                : undefined;
              return handle?.isReady() ? handle.doc() : undefined;
            },
            (peer) => links.of(peer),
            this.#scope.has,
          )
        : new Map();
    const states = new Map([...observed].map(([peer, o]) => [peer, peerSyncState(o)] as const));
    const list = [...states.values()];
    this.peerSync = Object.fromEntries(states);
    this.syncSlow = isSlow([...observed.values()]);
    const truth = arrivalSync(globalSyncState(list), this.#arrival, this.#answered);
    this.#display.update(truth, sendingCount(observed.values()));
  }

  /** Lists a connected person; the invitation may be what let them in, so Go is asked about it. */
  peerUp(peerId: string): void {
    if (!this.peers.includes(peerId)) this.peers = [...this.peers, peerId];
    void this.refreshInvitation();
  }

  /**
   * Asks Go what became of the invitation shown (PC1b, rule J-8): « Partager » calls it when it
   * opens, and so do a change of the member list (the person invited is admitted) and a new
   * connection. The answer about another invitation than the one now shown is ignored.
   */
  async refreshInvitation(): Promise<void> {
    const text = this.invitation;
    if (!text) return;
    try {
      const state = (await Session.InvitationState(text)) as InvitationState;
      if (text === this.invitation) this.invitationState = state;
    } catch {
      // Go does not answer (no project, or leaving): the state stays as it was.
    }
  }

  /** Makes a fresh invitation, replacing the last one (used or not). */
  async host(): Promise<void> {
    this.error = "";
    try {
      const made = await Session.Invite("writer");
      if (made.refused) {
        // A refusal is a result with a stable key: the sentence is ours, never Go's text (N-2).
        this.error = t(
          made.refused === "notMember" ? "share.host.notMember" : "share.host.adminOnly",
        );
        return;
      }
      this.invitation = made.text;
      this.invitationState = "open";
    } catch {
      this.error = t("error.host");
    }
  }

  /**
   * Uses the invitation text. Into another document than the open one, Go only holds the answer
   * (PC1b, rules J-1 and J-2): the page asks the person ({@link joinOffer}), and nothing restarts
   * before {@link confirmJoin}. Into the open document (a copy of it on a device the list did
   * not name, rule J-5) nothing restarts: the page follows the inviting person's document.
   */
  async join(invitation: string): Promise<void> {
    this.error = "";
    this.joinCancelled = false;
    this.joining = true;
    try {
      const joined = await Session.Join(invitation.trim());
      await this.followJoin(joined);
    } catch {
      this.listPending = false;
      this.error = t("error.join");
    } finally {
      this.joining = false;
    }
  }

  /** Follows an accepted invitation or Ask with the same project-change and document-open path. */
  followJoin = async (joined: JoinResult): Promise<void> => {
    if (joined.restart) {
      this.joinOffer = {
        title: joined.title ?? "",
        folder: joined.folder ?? "",
        current: textOf(this.handle?.doc())?.trim() ? (joined.current ?? "") : "",
      };
      return;
    }
    try {
      const peer = joined.peer as PeerId;
      await this.refreshStanding();
      this.listPending = this.standing !== "member";
      await this.open(await this.#announcedRoot(peer, 10_000));
    } catch (e) {
      this.listPending = false;
      throw e;
    }
  };

  /**
   * « Redémarrer et ouvrir »: the page leaves as for any project change ({@link leave}) and the
   * restart page asks Go to finish the held join; when the edits cannot be saved in time the
   * held invitation is dropped and nothing changes (rule N-15).
   */
  async confirmJoin(): Promise<void> {
    if (!this.joinOffer) return;
    if (!(await this.leave("restart.html", "join"))) await this.cancelJoin();
  }

  /**
   * « Annuler »: Go drops the invitation it holds; nothing was written, nothing changes. The
   * invitation is used all the same: the person who invites admitted this device.
   */
  async cancelJoin(): Promise<void> {
    this.joinCancelled = true;
    this.joinOffer = undefined;
    await Session.CancelChange().catch(() => undefined);
  }

  /**
   * « Revenir à mon document », while a join waits (PC1b, J-2) or after it (J-9): the page leaves,
   * and the restart page asks Go to restart Inkwell on the document that was open before. A join
   * that waits keeps waiting in its own folder.
   */
  async returnToPrevious(): Promise<void> {
    await this.leave("restart.html", "return");
  }

  /**
   * The root {@link #announced} gives, parsed: admission let only a DU-1 projectUrl through (spec §9.2.4), so a
   * refusal here is a broken invariant, never a peer's doing.
   */
  async #announcedRoot(peer: PeerId, timeoutMs?: number): Promise<RootRef> {
    const url = await this.#announced(peer, timeoutMs);
    const root = rootOf(url);
    if (!root) throw new Error(`announced project ${url} is not a document URL (DU-1)`);
    return root;
  }

  /**
   * Resolves with the project `peer` announced, and no other peer's, waiting for a handshake if
   * needed: for `timeoutMs` when given, else until the page stops.
   */
  #announced(peer: PeerId, timeoutMs?: number): Promise<AutomergeUrl> {
    const adapter = this.#adapter;
    if (!adapter) return Promise.reject(new Error("workspace not started"));
    const known = adapter.projectOf(peer);
    if (known) return Promise.resolve(known);
    return new Promise((resolve, reject) => {
      const cleanup = () => {
        clearTimeout(timer);
        off();
        this.#projectWaits.delete(cancel);
      };
      const cancel = () => {
        cleanup();
        reject(new Error("workspace stopped"));
      };
      const timer =
        timeoutMs === undefined
          ? undefined
          : setTimeout(() => {
              cleanup();
              reject(new Error("no project announced"));
            }, timeoutMs);
      const off = adapter.onProject((url, from) => {
        if (from !== peer) return;
        cleanup();
        resolve(url);
      });
      this.#projectWaits.add(cancel);
    });
  }
}

export const workspace = new Workspace();
