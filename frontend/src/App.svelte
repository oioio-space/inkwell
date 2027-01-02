<script lang="ts">
import { next as A } from "@automerge/automerge";
import { Events, Flags, Stream, WailsSocket } from "@wailsio/runtime";
import { onMount, tick, untrack } from "svelte";
import { innerWidth } from "svelte/reactivity/window";
import { Session } from "../bindings/github.com/oioio-space/inkwell/internal/app/index";
import type { JoinRequest } from "../bindings/github.com/oioio-space/inkwell/internal/app/models";
import { flushAllTyped, typedWrites, whenWritten } from "./editor/amSync";
import { markExternal } from "./editor/external";
import {
  formatsOf,
  type InsertItem,
  insertsOf,
  noteInsertHost,
  openInsertStep,
} from "./editor/format";
import { rootPresence } from "./editor/sharedPresence";
import { activateStartup, registry, warmCommands } from "./extensions";
import {
  configure,
  installKeys,
  locationShows,
  menuOf,
  onEscape,
  panelsOf,
  statusOf,
} from "./extensions/commands";
import { setLive } from "./extensions/live.svelte";
import { oneAtATime } from "./extensions/loader";
import ViewerHost from "./extensions/ViewerHost.svelte";
import { t } from "./i18n";
import { LANGUAGE_TYPE } from "./language/client";
import { problemMarks } from "./language/marks";
import { resolveRange, toOffset, toPosition } from "./language/positions";
import { problems } from "./language/problems.svelte";
import { configureLanguage, language } from "./language/service";
import { links } from "./net/links.svelte";
import type { SocketLike } from "./net/WailsNetworkAdapter";
import { profileNativeStage } from "./perf/nativeDispatch";
import { toggleFullscreen } from "./present/fullscreen";
import PresentBanner from "./present/PresentBanner.svelte";
import PresentHost from "./present/PresentHost.svelte";
import { presentSession } from "./present/session.svelte";
import { exportPdf, jumpFromCursor, jumpFromPage, jumpToProblem } from "./preview/actions";
import { lastChangeSeconds } from "./preview/docTime";
import Preview from "./preview/Preview.svelte";
import { preview } from "./preview/preview.svelte";
import { entryPath } from "./store/fileIndex";
import { SaveError } from "./store/GoStorageAdapter";
import { textOf } from "./store/genesis";
import { settings } from "./store/settings.svelte";
import { zoom } from "./store/zoom.svelte";
import AboutDialog, { type BuildInfo } from "./ui/AboutDialog.svelte";
import ArrivalBanner from "./ui/ArrivalBanner.svelte";
import BannerHost from "./ui/banners/BannerHost.svelte";
import CommandDialogs from "./ui/command/CommandDialogs.svelte";
import { dialogShell } from "./ui/command/dialogs.svelte";
import FormatBar from "./ui/command/FormatBar.svelte";
import PanelSide from "./ui/command/PanelSide.svelte";
import { configurePanels } from "./ui/command/panelSelection.svelte";
import { prefetchSide } from "./ui/command/panels.svelte";
import ViewBar from "./ui/command/ViewBar.svelte";
import ExternalBanner from "./ui/ExternalBanner.svelte";
import ExternalChangeToast from "./ui/ExternalChangeToast.svelte";
import { session } from "./ui/editorSession.svelte";
import FileBanners from "./ui/FileBanners.svelte";
import HistoryBars, { keepCaret } from "./ui/history/HistoryBars.svelte";
import HistoryDialogs from "./ui/history/HistoryDialogs.svelte";
import { history } from "./ui/history/history.svelte";
import { inviteRequests } from "./ui/inviteRequests.svelte";
import JoinRequestBanner from "./ui/JoinRequestBanner.svelte";
import JoinWaiting from "./ui/JoinWaiting.svelte";
import LargeFileBanner from "./ui/LargeFileBanner.svelte";
import NoticeToast from "./ui/NoticeToast.svelte";
import { notice } from "./ui/notice.svelte";
import ProjectionBanner from "./ui/ProjectionBanner.svelte";
import AccessBanner from "./ui/people/AccessBanner.svelte";
import PeopleDialog from "./ui/people/PeopleDialog.svelte";
import Preferences from "./ui/prefs/Preferences.svelte";
import ReplacedToast from "./ui/ReplacedToast.svelte";
import ResyncDialog from "./ui/ResyncDialog.svelte";
import SealedBanner from "./ui/SealedBanner.svelte";
import ShareDialog from "./ui/ShareDialog.svelte";
import HeaderBar from "./ui/shell/HeaderBar.svelte";
import StatusBar from "./ui/shell/StatusBar.svelte";
import { openOverlay, overlaid, sidebarToggle, windowState } from "./ui/shell/windowState";
import { showStartupNotice } from "./ui/startupNotice";
import { ClosePage } from "./workspace/closePage";
import { nativeCloseProbe } from "./workspace/nativeCloseProbe";
import {
  observeDocText,
  observeHeads,
  observeLinks,
  observeTypedWrites,
} from "./workspace/observe";
import { OpenRequests } from "./workspace/openRequests";
import { readOnlyText } from "./workspace/readOnly";
import { offersTable, viewChoice } from "./workspace/viewChoice.svelte";
import { workspace } from "./workspace/workspace.svelte";

let languageMounted = $state(false);
let sharing = $state(false);
let people = $state(false);
let preferences = $state(false);
let about = $state(false);
/** The button that opened About, when it is not the main menu: it gets the focus back. */
let aboutOpener = $state<HTMLElement | undefined>();
let buildInfo = $state.raw<BuildInfo | undefined>();
const me = $derived({ id: workspace.myId, name: workspace.myName });

// The text editor and Typst's grammar: the main document opens with them.
activateStartup();
/** K1, the one « current file »: everything below follows it, never a pick of its own. */
const file = $derived(workspace.file);
/**
 * The file is shown on its text and edited through its pending document (OP1), also once that
 * document is built, so the view is never remade under the person; a variant opened shows the
 * variant's document.
 */
const viaPending = $derived(
  file.pending !== undefined && (file.handle === undefined || file.handle === file.own),
);
/** A Typst file (a chapter, or the entry): it shows the entry's preview and offers Present (MF-8). */
const typst = $derived(file.isEntry || file.kind?.id === LANGUAGE_TYPE);
/** How the open file opens (ADR 0027): the entry is text; another file as Go read it. */
const opening = $derived(
  file.isEntry
    ? registry.open(file.path, {
        choice: viewChoice.typeFor(workspace.project, file.path),
        content: "text",
      })
    : file.opening,
);
/** The view shown: the one the person switched to (the text of a table), else the default. */
const shown = $derived(
  opening &&
    (opening.alternatives.find(
      (v) => v.id === viewChoice.viewerFor(workspace.project, workspace.current),
    ) ??
      opening.viewer),
);
const textEditor = registry.essentialViewer("text");
/** A viewer that draws its own status bar (the grid, `ownStatus`): the shell's and the preview stand aside. */
const viewerStatus = $derived(shown?.ownStatus === true);
/** The file's formatting language: its grammar's format entry (EX0c3); undefined is plain text. */
const lang = $derived(registry.format(opening?.type.grammar));
/**
 * The text of a file read from the disk, one object per opening and text (a grid keeps its session by it): what else
 * changes in the current file (GF-4: why it is read-only) must not make its view anew, which would lose the keyboard.
 */
const diskText = $derived(file.text);
const openedText = $derived.by(() => {
  void workspace.viewId; // another file may hold the same text
  return diskText !== undefined ? { text: diskText } : undefined;
});

/**
 * After a switch of view, the keyboard goes to the view just shown (UX-EX0-4): the editor, or
 * the grid, once it is in the page (its code and its parse may take a few frames).
 */
function focusShown() {
  const until = performance.now() + 3000;
  const step = () => {
    const target =
      shown === textEditor ? session.view : document.querySelector<HTMLElement>("[role=grid]");
    if (target) target.focus();
    else if (performance.now() < until) requestAnimationFrame(step);
  };
  void tick().then(() => requestAnimationFrame(step));
}

async function openJoinRequests() {
  sharing = true;
  await tick();
  await tick();
  const section = document.querySelector<HTMLElement>('[data-testid="join-requests"]');
  section?.scrollIntoView?.({ block: "nearest" });
  section?.querySelector<HTMLElement>("button")?.focus();
}

/** A text file that reads as a table is offered as one (never the main document, so not at start). */
const offerTable = $derived(
  !file.isEntry &&
    file.opening !== undefined &&
    offersTable(file.opening, file.text ?? file.pending?.text() ?? textOf(file.handle?.doc())),
);
/** Opens the current file as a table from now on, on this device. */
function openAsTable() {
  viewChoice.openAsTable(workspace.project, workspace.current);
  void workspace.openFile(workspace.current);
}

/** Back to the file's default view (the grid) from another one, on the cell under the caret. */
function showDefault() {
  viewChoice.show(
    workspace.project,
    workspace.current,
    undefined,
    session.state?.selection.main.head,
  );
  focusShown();
}
/** The text view of the file, the caret at `offset`. */
function showText(offset: number) {
  viewChoice.show(workspace.project, workspace.current, textEditor.id, offset);
  focusShown();
}
/**
 * A file whose formats show an item of the `format` location has a bar (L-6); csv, bib, txt none.
 * It depends on the language, not on the main file: a Markdown note has its bar too (ED1).
 */
const hasBar = $derived(locationShows("format", { formats: formatsOf(lang) }));
const barVisible = $derived(hasBar && !workspace.big && settings.toolbarVisible(workspace.project));
/** The window state (spec §3.4, E2E4g): below 900 px the files side and the drawer are overlays. */
const wstate = $derived(windowState(innerWidth.current ?? 1280));
const overlay = $derived(overlaid(wstate));
/** The files overlay is a session state, closed on entering `narrow`; the person's setting is for 900 px and up. */
let filesOverlay = $state(false);
$effect(() => {
  if (!overlay) filesOverlay = false;
});
/** Opening the drawer below 900 px closes the files overlay (one at a time). */
$effect(() => {
  if (history.open && overlay)
    filesOverlay = openOverlay(
      { files: untrack(() => filesOverlay), drawer: true },
      "drawer",
      untrack(() => wstate),
    ).files;
});
const sidebarOpen = $derived(overlay ? filesOverlay : settings.sidebarVisible(workspace.project));
const previewOpen = $derived(settings.previewVisible(workspace.project));
/** The entry is presented, from any Typst file: its pages are the slides (Present is Typst's). */
const canPresent = $derived(typst);
/** The presentation takes the preview's place: it is the one that asks Go for pages. */
const presenting = $derived(presentSession.current !== undefined);

function present(how: "start" | "here" | "public") {
  if (!canPresent || presentSession.current) return;
  if (how === "public") presentSession.start("public");
  else presentSession.start("presenter", how === "here" ? { page: preview.currentPage || 1 } : {});
}

/** Back from a presentation: the caret goes to the slide that was on. */
function leftPresentation(page: number) {
  if (page > 0) void jumpFromPage(page, 0, 0);
}

function toggleToolbar() {
  settings.setToolbarVisible(workspace.project, !settings.toolbarVisible(workspace.project));
  session.focus();
}

/** Opens the files side where the window state puts it: its setting, or the overlay that closes the drawer. */
function openFiles() {
  if (sidebarToggle(wstate) === "setting") {
    settings.setSidebarVisible(workspace.project, true);
    return;
  }
  const next = openOverlay({ files: filesOverlay, drawer: history.open }, "files", wstate);
  filesOverlay = next.files;
  history.open = next.drawer;
}

/** Closes the files side where the window state puts it: its setting, or the overlay. */
function closeFiles() {
  if (sidebarToggle(wstate) === "setting") settings.setSidebarVisible(workspace.project, false);
  else filesOverlay = false;
}

function toggleSidebar() {
  if (sidebarOpen) closeFiles();
  else openFiles();
}

/** The header button that toggles an overlay: where the focus goes when Escape closes it (APG disclosure). */
function toggleOf(which: "files" | "drawer"): HTMLElement | null {
  const shown = (e: HTMLElement | null) => (e && e.getClientRects().length > 0 ? e : null);
  const bar = document.querySelector("header.hb");
  if (which === "files")
    return shown(bar?.querySelector<HTMLElement>('[data-cmd="app.sidebar"]') ?? null);
  return (
    shown(bar?.querySelector<HTMLElement>('[data-cmd="app.review"]') ?? null) ??
    bar?.querySelector<HTMLElement>('[data-el="menu.main"]') ??
    null
  );
}

// Escape closes the overlay that holds the focus (one Escape closes one thing: a menu inside it goes first).
onMount(() =>
  onEscape(() => {
    // Below 900 px only: from 900 px the drawer overlays the panes but is no dismissable overlay (§3.4).
    if (!overlay) return;
    // From inside the overlay or from the header that toggles it (UX-E2E4g-1).
    const holder = document.activeElement?.closest<HTMLElement>("aside.overlay, header.hb");
    // The capture listener runs before a menu's own: an open menu closes first.
    if (!holder || holder.querySelector('[aria-expanded="true"]')) return;
    const which = holder.matches("aside")
      ? holder.dataset.side === "start"
        ? "files"
        : "drawer"
      : filesOverlay
        ? "files"
        : history.open
          ? "drawer"
          : undefined;
    if (which === undefined) return;
    if (which === "files") filesOverlay = false;
    else history.open = false;
    void tick().then(() => toggleOf(which)?.focus());
  }),
);

// Below 900 px the focus moving to what an overlay covers closes it, as a collapsed `AdwOverlaySplitView` does when
// the content takes the focus: a Tab past its end, or a problem chosen in the drawer that sends the focus to the text,
// lands on what is then seen (UX-E2E4g-2). The header, the overlay itself and the top layer (dialogs, menus) keep it.
onMount(() => {
  const away = (e: FocusEvent) => {
    if (!overlay || !(filesOverlay || history.open)) return;
    const at = e.target instanceof Element ? e.target : null;
    if (
      !at ||
      at.closest("aside.overlay, header.hb, dialog, [role=dialog], [role=menu], [popover]")
    )
      return;
    filesOverlay = false;
    history.open = false;
  };
  document.addEventListener("focusin", away);
  return () => document.removeEventListener("focusin", away);
});

function togglePreview() {
  settings.setPreviewVisible(workspace.project, !previewOpen);
}

/** Not in the file yet: shown when saving with Ctrl+S, or when a write failed or has no file to go to. */
const unsaved = $derived(workspace.unsavedOf(file.path));
/** K8: the one sentence of the file's read-only reason, which the editor and the grid show. */
const readOnlyMessage = $derived(
  file.readOnly === undefined
    ? undefined
    : readOnlyText(file.readOnly, file.path, workspace.big?.text.length),
);

$effect(() => {
  document.title = `${unsaved ? "● " : ""}${t("app.title")} — ${workspace.current}`;
});

// The saving settings change while a write may be waiting (manual to automatic writes at once).
$effect(() => {
  void settings.saveMode;
  void settings.saveDelay;
  workspace.saveSettingsChanged();
});

// The lines brought in from the disk are tinted in the editor; the toast's "View" goes to them.
$effect(() => {
  const marks = workspace.marks;
  const view = session.view;
  if (view) markExternal(view, marks?.spans ?? null);
});

$effect(() => {
  const view = session.view;
  const path = file.path;
  const entries = problems.entries;
  if (!view) return;
  const handle = file.handle;
  // Anchors are places in the document: resolved once the keys typed since the paint are in it.
  const mark = () => {
    if (view !== session.view) return;
    const doc = handle?.doc();
    const text = view.state.doc.toString();
    const marks = entries
      .filter((d) => d.file === path && !d.stale)
      .map((d) => ({
        ...d,
        ...(doc && d.anchor
          ? resolveRange(doc, d.anchor)
          : d.position
            ? { from: toOffset(text, d.position.start), to: toOffset(text, d.position.end) }
            : {}),
      }));
    view.dispatch({ effects: problemMarks.of(marks) });
  };
  if (handle) whenWritten(handle, mark);
  else mark();
});

$effect(() => {
  const diagnostics = preview.diagnostics;
  const revision = preview.diagnosticRevision;
  const hashes = preview.sourceHashes;
  untrack(() => void problems.compilerVerified(diagnostics, revision, hashes));
});

// « Where each person is » is announced on the root's presence, whatever file is shown (K1; ED1
// K review 2): the root's editor does it when the root is the document shown, else this does; a
// file document's presence carries only its cursors (editor/presence.ts). The presence is one per
// document and peer, shared through leases (editor/sharedPresence.ts): the name goes through
// presenceName (PF-4: hidden characters stripped, 128 bytes at most), and `file` is the file's G node
// id (PF-1), absent while it has none (PF-2: an opted-out file).
$effect(() => {
  const handle = workspace.handle;
  const node = file.node;
  const name = workspace.myName;
  if (!handle || file.handle === handle) return;
  return rootPresence(handle, { name, node }, (people) => workspace.hearNames(people, handle));
});

// The commands of the registry (ext/app, ext/typst) act through the shell: what the header bar,
// the main menu and the window's keys did by hand before EX0b1. One key listener runs them all.
/** How many times `app.save` ran (EX0b1-E1: a held Ctrl+S saves once), for the end-to-end tests only. */
let saves = 0;
configure({
  shell: {
    save: () => {
      saves++;
      void workspace.save();
    },
    toggleToolbar,
    togglePreview,
    toggleSidebar,
    toggleReview: () => history.toggle(),
    markSeen: () => history.markSeen(),
    // An Insert item with a step: the bar is shown first if the person hid it (its setting).
    step: (item) => {
      settings.setToolbarVisible(workspace.project, true);
      openInsertStep(item as InsertItem);
    },
    share: () => (sharing = true),
    people: () => (people = true),
    exportPdf: () => void exportPdf(),
    preferences: () => (preferences = true),
    about: () => {
      aboutOpener = undefined;
      about = true;
    },
    returnToPrevious: () => void workspace.returnToPrevious(),
    problem: (reverse) => problems.next(reverse),
    zoom: (step) => {
      zoom[step](workspace.project);
      void keepCaret();
    },
    present,
    jumpToPreview: () => {
      if (!previewOpen) togglePreview();
      void jumpFromCursor();
    },
    fullscreen: () => void toggleFullscreen(document),
    ...dialogShell,
  },
  // What was typed is in the document before any command acts on it (a save keeps the last letter).
  beforeCommand: () => flushAllTyped(),
  announce: (text) => notice.show(text, "status"),
  blocked: () => workspace.closing || presenting,
});

// A side opens on a panel (`openPanel`): the files by their setting, the drawer as the counter's
// Shift+click always opened it (no preview swap: that is the toggle's).
configurePanels({
  start: () => openFiles(),
  end: () => (history.open = true),
});

// A step asked for from the palette belongs to this file and this bar (EX0c3 review).
$effect(() => noteInsertHost({ file: file.path, bar: !!barVisible }));

// What `when` clauses read (extensions/when.ts): the open file and the panels.
$effect(() => {
  setLive({
    fileType: opening?.type.id ?? "",
    formats: formatsOf(lang),
    inserts: insertsOf(lang),
    // A big file opens read-only (ADR 0028): the format and Insert commands say so.
    readOnly: !(file.handle || file.pending) || file.readOnly !== undefined || workspace.locked,
    hasToolbar: hasBar,
    toolbarVisible: barVisible,
    previewOpen,
    sidebarOpen,
    reviewOpen: history.open,
    canPresent,
    canReturn: workspace.canReturn && !workspace.leaving,
    main: file.isEntry,
    text: file.isEntry || file.text !== undefined || !!file.handle || !!file.pending,
  });
});

async function refresh() {
  await Promise.all([workspace.refreshFiles(), workspace.refreshInfo()]);
}

// The file list and the encoding come from the project folder, which other programs change too.
$effect(() => {
  void workspace.notice;
  void refresh();
});

// The preview dates the document by the last change the document itself records, so that every
// person sees the same date; Go compiles after the text has been written to the project folder.
$effect(() => {
  const handle = workspace.handle;
  if (!handle) return;
  const note = () => {
    if (import.meta.env.VITE_PERF_NATIVE === "1") {
      // Same work, split into labelled stages for the native attribution table only.
      profileNativeStage("app-change-note", () => {
        const doc = handle.doc();
        if (!doc) return;
        profileNativeStage("preview-noteEdit", () => preview.noteEdit(lastChangeSeconds(doc)));
        const text = profileNativeStage("automerge-doc-text", () => doc.text);
        profileNativeStage("language-didChange", () => language.open(entryPath(), text));
        profileNativeStage("problems-edit", () => problems.edit(text));
      });
      return;
    }
    const doc = handle.doc();
    if (doc) preview.noteEdit(lastChangeSeconds(doc));
    if (doc) {
      language.open(entryPath(), doc.text);
      problems.edit(doc.text);
    }
  };
  untrack(note);
  handle.on("change", note);
  return () => handle.off("change", note);
});

// Another Typst file shown (a chapter): the language service follows its text, from its own
// document as it changes, else as read from the disk.
$effect(() => {
  const path = file.path;
  if (file.isEntry || file.kind?.id !== LANGUAGE_TYPE) return;
  const handle = file.handle;
  if (!handle) {
    const text = file.text ?? file.pending?.text();
    if (text !== undefined) language.open(path, text);
    return;
  }
  const note = () => {
    const doc = handle.doc();
    if (doc) language.open(path, doc.text);
  };
  untrack(note);
  handle.on("change", note);
  return () => handle.off("change", note);
});

$effect(() => {
  const project = workspace.project;
  if (!languageMounted || !project) return;
  untrack(() => {
    problems.reset();
    language.reset();
    const doc = workspace.handle?.doc();
    if (doc) language.open(entryPath(), doc.text);
  });
  return () => language.stop();
});

onMount(() => {
  let requestEvents = 0;
  const stopJoinRequests = Events.On("invite:requests", (event: { data: JoinRequest[] }) => {
    requestEvents++;
    inviteRequests.replace(event.data);
  });
  const stopJoinExpired = Events.On("invite:expired", (event: { data: JoinRequest }) =>
    inviteRequests.expired(event.data),
  );
  void Session.Requests()
    .then((rows) => {
      if (requestEvents === 0) inviteRequests.replace(rows);
    })
    .catch(() => undefined);
  observeDocText(() => session.state?.doc.toString());
  observeTypedWrites(typedWrites);
  observeHeads(() => workspace.handle?.heads());
  observeLinks(
    () => links.view(),
    () => workspace.status,
  );
  if (import.meta.env.VITE_E2E_OBSERVE === "1") {
    (
      globalThis as typeof globalThis & { __inkwellLanguageVersion?: () => number }
    ).__inkwellLanguageVersion = () => language.version(workspace.current);
    (
      globalThis as typeof globalThis & { __inkwellOwnWords?: typeof Session.OwnWords }
    ).__inkwellOwnWords = () => Session.OwnWords();
    (
      globalThis as typeof globalThis & { __inkwellLanguageReady?: () => boolean }
    ).__inkwellLanguageReady = () => language.ready;
    (
      globalThis as typeof globalThis & {
        __inkwellLanguageRequest?: (method: string, offset: number) => Promise<unknown>;
      }
    ).__inkwellLanguageRequest = (method, offset) => {
      if (
        !["textDocument/completion", "textDocument/signatureHelp", "textDocument/hover"].includes(
          method,
        ) ||
        !Number.isInteger(offset)
      )
        return Promise.resolve(undefined);
      const text = session.state?.doc.toString();
      return text === undefined
        ? Promise.resolve(undefined)
        : language.request(method, workspace.current, toPosition(text, offset));
    };

    (globalThis as typeof globalThis & { __inkwellSelection?: () => string }).__inkwellSelection =
      () =>
        session.state
          ? session.state.doc.sliceString(
              session.state.selection.main.from,
              session.state.selection.main.to,
            )
          : "";
    // A bound call made by the page itself, to prove what crosses the real bridge (W58, N-2).
    (
      globalThis as typeof globalThis & {
        __inkwellInvite?: (role: string) => Promise<{ refused?: string }>;
      }
    ).__inkwellInvite = (role) => Session.Invite(role);
    (globalThis as typeof globalThis & { __inkwellSaves?: () => number }).__inkwellSaves = () =>
      saves;
    // What a location shows now, by the registry (EX0c1-E1, E2): its items, or the status bar's.
    (
      globalThis as typeof globalThis & {
        __inkwellLocation?: (location: string, target?: string) => string[];
      }
    ).__inkwellLocation = (location, target?: string) =>
      location === "status"
        ? statusOf().map((x) => x.id)
        : menuOf(location, {}, (target && document.querySelector(target)) || undefined).flatMap(
            (g) => g.items.map((c) => c.id),
          );
    (
      globalThis as typeof globalThis & { __inkwellRename?: (path: string, name: string) => void }
    ).__inkwellRename = (path, name) => workspace.renameFile(path, name);
    // A side's panels now, by the registry (EX0c2-E1).
    (
      globalThis as typeof globalThis & { __inkwellPanels?: (side: "start" | "end") => string[] }
    ).__inkwellPanels = (side) => panelsOf(side).map((p) => p.id);
  }
  preview.start(() => Stream("preview") as unknown as SocketLike);
  configureLanguage(
    () => Stream("lsp") as unknown as SocketLike,
    (file, version, items) => problems.publish(file, version, items),
    () => workspace.current,
  );
  languageMounted = true;
  const removeKeys = installKeys();
  warmCommands();
  // The drawer's code at idle after the first paint: its first opening waits on nothing (EX0c2).
  prefetchSide("end");
  let nativePerfStop: (() => void) | undefined;
  let mounted = true;
  const closeWalk =
    import.meta.env.VITE_E2E_OBSERVE === "1" &&
    new URLSearchParams(location.search).get("wc1Native");
  // The native walk checks the Ctrl+S mode, and automatic saving where its mode says so.
  if (closeWalk) settings.setSaveMode(closeWalk === "auto" ? "auto" : "manual");
  let nativeProbe: ReturnType<typeof nativeCloseProbe> | undefined;
  const closePage = new ClosePage({
    save: (signal) => workspace.saveForClose(signal),
    goodbye: async (attempt, signal) => {
      await workspace.goodbyeForClose(attempt, signal);
      await nativeProbe?.waitForSelectionClear(signal);
    },
    restore: () => workspace.resumeAfterClose(),
    describe: (error) => {
      if (!(error instanceof SaveError)) return {};
      return {
        ...(error.message === "disk-full" ? { reason: "disk-full" } : {}),
        ...(error.document && error.document === workspace.handle?.documentId
          ? { files: [entryPath()] }
          : {}),
      };
    },
  });
  let desktopClose = false;
  try {
    desktopClose = Flags.GetFlag("inkwellClose") === true;
  } catch {
    // The browser transport can start without the native bootstrap flags.
  }
  const allowed = desktopClose ? closePage.ready : Promise.resolve();
  const started = allowed.then(() => {
    if (mounted) return workspace.start().then(refresh);
  });
  if (closeWalk) nativeProbe = nativeCloseProbe(closeWalk, started);
  if (desktopClose)
    workspace.authorizeProjectLeave = () => closePage.requestProject() ?? Promise.resolve(false);
  if (import.meta.env.VITE_E2E_OBSERVE === "1") {
    (
      globalThis as typeof globalThis & { __inkwellPrepareDeparture?: () => Promise<void> }
    ).__inkwellPrepareDeparture = async () => {
      const signal = AbortSignal.timeout(5000);
      try {
        await workspace.saveForClose(signal);
        await workspace.goodbyeForClose(1, signal);
      } catch (error) {
        workspace.resumeAfterClose();
        throw error;
      }
    };
  }
  // After a take-over restarted Inkwell: how it ended, once, and the focus in the text (PC1a, N-12).
  void showStartupNotice(
    () => {
      if (mounted) session.focus();
    },
    started.then(() => tick()),
  );
  // What the desktop asked Inkwell to open (« Ouvrir avec », a second launch): Go raised the window.
  const openLog: { n: number; show?: string }[] = [];
  if (import.meta.env.VITE_E2E_OBSERVE === "1")
    (
      globalThis as typeof globalThis & { __inkwellOpenApplied?: typeof openLog }
    ).__inkwellOpenApplied = openLog;
  const openRequests = new OpenRequests(
    () => Stream("open") as unknown as SocketLike,
    {
      ready: started,
      closePage,
      prepare: async (signal) => {
        viewChoice.arrive();
        await workspace.refreshFiles(); // a file just made outside Inkwell may not be listed yet
        signal.throwIfAborted();
      },
      show: async (path, signal) => {
        signal.throwIfAborted(); // the stream was superseded: Go sends the request again
        await workspace.openFile(path);
        // A file the project does not list (hidden, temporary) is not shown: say so (R19).
        return workspace.current === path;
      },
      toast: (text, role) => notice.queue(text, role),
    },
    1000,
    (r, n) => openLog.push(r.show === undefined ? { n } : { n, show: r.show }),
  );
  openRequests.start();
  if (import.meta.env.VITE_PERF_NATIVE === "1") {
    void started
      .then(() => tick())
      .then(async () => {
        if (!mounted) return;
        if (new URLSearchParams(location.search).has("typing-check")) {
          // Typing checks (scripts/perf/typing_checks.py): no measurement in this mode.
          const { startTypingCheck } = await oneAtATime(() => import("./perf/typingCheck"));
          const { readOnlyFacets } = await oneAtATime(() => import("./editor/setup"));
          if (!mounted) return;
          nativePerfStop = startTypingCheck({
            open: () => Stream("typing-check") as unknown as SocketLike,
            view: () => session.view,
            readOnly: readOnlyFacets,
          });
          return;
        }
        const { startNativePerf } = await oneAtATime(() => import("./perf/native"));
        if (!mounted) return;
        nativePerfStop = startNativePerf({
          open: () => Stream("native-perf") as unknown as SocketLike,
          streams: WailsSocket.prototype,
          view: () => session.view,
          revision: () => {
            const doc = workspace.file.handle?.doc();
            return doc ? A.getHeads(doc).join(",") : "";
          },
          foreignChange: (before, after) => {
            const doc = workspace.file.handle?.doc();
            if (!doc || !before || !after) return undefined;
            try {
              return A.diff(doc, before.split(","), after.split(",")).map((p) => p.path.join("/"));
            } catch {
              return undefined;
            }
          },
        });
      });
  }
  // The About dialog just stays without a version if Go does not answer.
  Session.AppVersion()
    .then((info) => (buildInfo = info))
    .catch(() => undefined);
  const timer = setInterval(() => {
    if (!document.hidden) void refresh();
  }, 4000);
  return () => {
    mounted = false;
    stopJoinRequests();
    stopJoinExpired();
    removeKeys();
    workspace.authorizeProjectLeave = undefined;
    openRequests.stop();
    nativeProbe?.stop();
    nativePerfStop?.();
    clearInterval(timer);
    preview.stop();
    language.stop();
    void workspace.stop();
  };
});
</script>

<!-- A presentation covers the window: what is under it neither takes keys nor focus. -->
<div class="window" inert={presenting}>
  {#if sidebarOpen && !overlay}
    <PanelSide side="start" />
  {/if}
  <div class="column">
    <HeaderBar
      windowState={wstate}
      title={t("app.title")}
      subtitle={workspace.current}
      {unsaved}
      status={workspace.status}
      sending={workspace.syncSending}
      slow={workspace.syncSlow}
      {me}
      peers={workspace.peers}
    />
    <!-- After the header in the order, so that Tab goes from its button into it (UX-E2E4g-2). -->
    {#if sidebarOpen && overlay}
      <div class="scrim files" data-el="shell.scrim" role="presentation" onpointerdown={() => (filesOverlay = false)}></div>
      <PanelSide side="start" overlay takeFocus />
    {/if}
    {#if barVisible && session.state && lang}
      <FormatBar
        {lang}
        editorState={session.state}
        target={session.view?.dom}
        run={session.run}
        files={workspace.files}
        currentFile={workspace.current}
        readFile={(path) => workspace.readFile(path)}
      />
    {/if}
    <SealedBanner />
    <ArrivalBanner />
    <AccessBanner onAsk={() => (sharing = true)} />
    <JoinRequestBanner onOpen={openJoinRequests} />
    <ViewBar
      offer={offerTable}
      onoffer={openAsTable}
      defaultViewer={opening?.viewer}
      {shown}
      ondefault={showDefault}
    />
    <ProjectionBanner />
    <LargeFileBanner />
    <ExternalBanner />
    <FileBanners />
    <PresentBanner />
    <BannerHost />
    <HistoryBars />
    <main data-el="shell.main">
      {#if history.open && overlay}
        <div class="scrim" data-el="shell.drawer-scrim" role="presentation" onpointerdown={() => (history.open = false)}></div>
      {/if}
      <div class="pane side-source" class:projection={!file.isEntry}>
        {#if workspace.waitingFor !== undefined && file.isEntry}
          <JoinWaiting />
        {:else}
          {#key `${workspace.viewId}|${viaPending ? "pending" : (file.handle?.url ?? "")}|${workspace.big ? "big" : ""}`}
            {#if workspace.big && opening && shown}
              <!-- A file grown too big to take in (ADR 0028): read from the disk, read-only. -->
              <ViewerHost
                viewer={shown}
                {opening}
                path={file.path}
                {lang}
                {me}
                big={workspace.big}
                startOffset={viewChoice.offset}
                onshowtext={showText}
                readImage={(path) => workspace.readImage(path)}
              />
            {:else if (file.handle || viaPending) && opening && shown}
              <!-- The file's document (the root for the entry, its variant if one is open): editable
                   unless it has a read-only reason (K8). -->
              <ViewerHost
                viewer={shown}
                {opening}
                path={file.path}
                {lang}
                {me}
                handle={viaPending ? undefined : file.handle}
                pending={viaPending ? file.pending : undefined}
                readOnly={file.readOnly !== undefined || workspace.locked}
                readOnlyReason={readOnlyMessage}
                startOffset={viewChoice.offset}
                onshowtext={showText}
                readImage={(path) => workspace.readImage(path)}
              />
            {:else if !file.isEntry && opening && shown}
              <!-- Shown without a document: too big for one (ADR 0028), at a bound, or not text. -->
              <ViewerHost
                viewer={shown}
                {opening}
                path={file.path}
                {lang}
                {me}
                big={openedText}
                readOnly
                readOnlyReason={readOnlyMessage}
                failed={file.failed}
                large={file.large}
                startOffset={viewChoice.offset}
                onshowtext={showText}
                readImage={(path) => workspace.readImage(path)}
              />
            {:else if !file.isEntry}
              <div data-el="shell.file-loading" class="file-view" tabindex="-1" role="status"><h2>{file.path}</h2><p>{t("file.loading")}</p></div>
            {/if}
          {/key}
        {/if}
      </div>
      <!-- While the document of a join is waited for there is nothing to preview (PC1b, J-2). -->
      {#if typst && previewOpen && !viewerStatus && !presenting && !workspace.big && workspace.waitingFor === undefined}
        <div class="pane side-preview">
          <Preview
            onSourceJump={jumpFromPage}
            onDetails={(from) => {
              aboutOpener = from;
              about = true;
            }}
          />
        </div>
      {/if}
      {#if history.open}<PanelSide side="end" overlay={wstate !== "wide"} takeFocus={overlay} />{/if}
    </main>
    {#if !viewerStatus}
      <StatusBar
        {lang}
        status={workspace.status}
        peerCount={workspace.peers.length}
        editorState={session.state}
        info={workspace.fileInfo}
        onProblem={jumpToProblem}
        problemsNav
        {unsaved}
      />
    {/if}
  </div>
  <HistoryDialogs />
</div>
<PresentHost onExit={leftPresentation} />
<ShareDialog bind:open={sharing} />
<PeopleDialog bind:open={people} />
<Preferences bind:open={preferences} />
<NoticeToast />
{#if workspace.resyncAsk}
  {#key workspace.resyncAsk}<ResyncDialog ask={workspace.resyncAsk} />{/key}
{/if}
<AboutDialog bind:open={about} info={buildInfo} opener={aboutOpener} />
<CommandDialogs />
<ExternalChangeToast />
<ReplacedToast />

<style>
 .projection { display: flex; flex-direction: column; }
 .file-view { flex: 1; min-height: 0; overflow: auto; padding: 24px; color: var(--fg-dim); background: var(--view-bg); }
  .window {
    display: flex;
    height: 100vh;
    overflow: hidden;
  }
  .column {
    display: flex;
    flex: 1;
    flex-direction: column;
    min-width: 0;
    container-type: inline-size;
  }
  /* A press outside an overlay: a transparent layer under it takes it alone (its dialogs are in the top layer). */
  .scrim {
    position: absolute;
    inset: 0;
    z-index: 9;
  }
  .scrim.files {
    inset-block-start: var(--hb-h);
  }
  main {
    position: relative;
    display: flex;
    flex: 1;
    min-height: 0;
    container-type: inline-size;
  }
  .pane {
    min-width: 0;
    min-height: 0;
    /* What the panes stack inside (the find bar, the grid) stays under the drawer. */
    isolation: isolate;
  }
  .side-source {
    flex: 1 1 0;
    min-width: 280px;
  }
  .side-preview {
    flex: 1 1 0;
    min-width: 260px;
    max-width: 55%;
  }
  /* Too narrow for two panes: the preview covers the source until it is hidden. */
  @container (max-width: 560px) {
    .side-preview {
      position: absolute;
      inset: 0;
      max-width: none;
      z-index: 5;
    }
  }
</style>
